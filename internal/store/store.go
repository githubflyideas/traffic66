// Package store keeps flows in DuckDB: the current hour in a table, older
// hours as Parquet files, plus small rollup tables for long time ranges.
package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	duckdb "github.com/duckdb/duckdb-go/v2"
)

// Row is one stored flow slice (one flow, one minute).
type Row struct {
	TS        time.Time
	Src, Dst  string
	SPort     uint16
	DPort     uint16
	Proto     uint8
	Client    string
	Server    string
	Cli4      uint32
	Srv4      uint32
	SvcPort   uint16
	App       string
	Bytes     uint64
	Wire      uint64
	Pkts      uint64
	Flows     uint32
	Exporter  string
	SrcType   uint8
	InIf      uint32
	OutIf     uint32
	VLAN      uint16
	Encap     uint8
	Dir       uint8
	PeerCC    string
	PeerASN   uint32
	PeerOrg   string
	Segment   string
	Threat    string
	TCPFlags  uint8
	Mult      float32
	SampKnown bool
	Dup       bool
	CliInt    bool
	SrvInt    bool
}

// Direction values stored in Row.Dir.
const (
	DirOutbound = 1 // internal client, external server
	DirInbound  = 2 // external client, internal server
	DirInternal = 3
	DirTransit  = 4
)

const flowCols = `ts TIMESTAMP, src VARCHAR, dst VARCHAR, sport USMALLINT, dport USMALLINT, proto UTINYINT,
	client VARCHAR, server VARCHAR, cli4 UINTEGER, srv4 UINTEGER, svc_port USMALLINT, app VARCHAR,
	bytes UBIGINT, wire UBIGINT, pkts UBIGINT, flows UINTEGER, exporter VARCHAR, src_type UTINYINT,
	in_if UINTEGER, out_if UINTEGER, vlan USMALLINT, encap UTINYINT, dir UTINYINT,
	peer_cc VARCHAR, peer_asn UINTEGER, peer_org VARCHAR, segment VARCHAR, threat VARCHAR,
	tcp_flags UTINYINT, mult FLOAT, samp_known BOOLEAN, dup BOOLEAN, cli_int BOOLEAN, srv_int BOOLEAN`

var schema = []string{
	`CREATE TABLE IF NOT EXISTS hot (` + flowCols + `)`,
	`CREATE TABLE IF NOT EXISTS segments (path VARCHAR PRIMARY KEY, min_ts TIMESTAMP, max_ts TIMESTAMP, rows UBIGINT)`,
	`CREATE TABLE IF NOT EXISTS r_ts (ts TIMESTAMP, app VARCHAR, bytes UBIGINT, wire UBIGINT, pkts UBIGINT, flows UBIGINT)`,
	`CREATE TABLE IF NOT EXISTS r_host (ts TIMESTAMP, ip VARCHAR, role UTINYINT, internal BOOLEAN, bytes UBIGINT, wire UBIGINT, pkts UBIGINT, flows UBIGINT)`,
	`CREATE TABLE IF NOT EXISTS r_dim (ts TIMESTAMP, dim VARCHAR, val VARCHAR, bytes UBIGINT, wire UBIGINT, pkts UBIGINT, flows UBIGINT)`,
	`CREATE TABLE IF NOT EXISTS ifc (ts TIMESTAMP, exporter VARCHAR, ifindex UINTEGER, speed UBIGINT, in_oct UBIGINT, out_oct UBIGINT, in_pkts UBIGINT, out_pkts UBIGINT)`,
	`CREATE TABLE IF NOT EXISTS meta (k VARCHAR PRIMARY KEY, v VARCHAR)`,
	// findings of the detection rules, and what the rules have seen before
	`CREATE SEQUENCE IF NOT EXISTS finding_seq`,
	`CREATE TABLE IF NOT EXISTS findings (id BIGINT PRIMARY KEY, kind VARCHAR, sev UTINYINT, src VARCHAR, dst VARCHAR, port VARCHAR,
		first_ts TIMESTAMP, last_ts TIMESTAMP, hits INTEGER, ev VARCHAR, status VARCHAR, updated TIMESTAMP)`,
	`CREATE TABLE IF NOT EXISTS seen (kind VARCHAR, a VARCHAR, b VARCHAR, port USMALLINT, first_ts TIMESTAMP, last_ts TIMESTAMP, PRIMARY KEY (kind, a, b, port))`,
}

// Options configure a Store.
type Options struct {
	Dir            string
	MemoryFraction float64 // share of physical memory DuckDB may use
	Threads        int
	RawDays        int // flow detail retention
	RollupDays     int
	// Version is the traffic66 version opening the store, recorded in it
	// so that an older version can tell it apart (see checkFormat).
	Version string
}

// Store owns the DuckDB database and the Parquet directory.
type Store struct {
	opt  Options
	conn *duckdb.Connector
	DB   *sql.DB

	// the first full hour from which r_dim holds minute rows (dimmin.go)
	minuteDimFrom minuteMark

	wmu     sync.Mutex // guards appenders and sealing
	wconn   driver.Conn
	appHot  *duckdb.Appender
	appTS   *duckdb.Appender
	appHost *duckdb.Appender
	appDim  *duckdb.Appender
	appIfc  *duckdb.Appender

	segMu    sync.RWMutex
	segCache []segment

	archMu  sync.RWMutex
	archDir string // where expired flow files are moved to; empty deletes them

	// the summaries by device and interface (views.go): ready once the
	// flow files sealed before they existed are summarised too
	viewsReady atomic.Bool
	closing    atomic.Bool
	holds      atomic.Int32 // snapshots being copied (HoldExpiry)
	bg         sync.WaitGroup
	vmu        sync.Mutex
	vStop      context.CancelFunc // stops the build in progress, nil when none

	// the conversation summaries (fold.go): the watermark up to which
	// hot rows are folded, and whether the flow files sealed before
	// the summaries existed have been summarised too
	foldWM    atomic.Int64 // UnixNano, zero before the first fold
	convReady atomic.Bool
	cStop     context.CancelFunc // stops the backfill in progress
	foldStop  context.CancelFunc // stops the background folder
	ifLast    time.Time          // the last 5-minute mark the interface buckets were folded to
	foldWG    sync.WaitGroup

	// the billing summaries (billfold.go): folded under the same
	// watermark as the conversation summaries, ready once the flow
	// files sealed before they existed have been summarised too
	billReady atomic.Bool
	bill5     atomic.Int64       // see bill5Key
	bStop     context.CancelFunc // stops the backfill in progress

	// the priced objects whose 5-minute samples are materialised
	// (billsamples.go), keyed "product:<name>" or "pool:<name>"
	billMu   sync.RWMutex
	billObjs map[string][]netip.Addr

	dsMu sync.Mutex // guards the cached start of the data
	dsAt time.Time  // when dsTS was read
	dsTS time.Time
	ddMu sync.Mutex // guards the cached start of the flow records
	ddAt time.Time  // when ddTS was read
	ddTS time.Time
}

type segment struct {
	path     string
	min, max time.Time
}

// Open creates or opens the store in opt.Dir.
func Open(opt Options) (*Store, error) {
	if opt.MemoryFraction <= 0 {
		opt.MemoryFraction = 0.10
	}
	if opt.Threads <= 0 {
		// Leave a core for collection on bigger machines; collection needs
		// well under one core at the design rate, so two threads is safe.
		opt.Threads = runtime.NumCPU() - 1
		if opt.Threads < 2 {
			opt.Threads = min(2, runtime.NumCPU())
		}
	}
	if opt.RawDays <= 0 {
		opt.RawDays = 7
	}
	if opt.RollupDays <= 0 {
		opt.RollupDays = 180
	}
	if err := os.MkdirAll(filepath.Join(opt.Dir, "raw"), 0o755); err != nil {
		return nil, err
	}
	// DuckDB spills large queries to tmp; it must exist and be writable
	// before the first connection sets temp_directory.
	tmp := filepath.Join(opt.Dir, "tmp")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return nil, fmt.Errorf("cannot create the database's temporary directory %s: %w", tmp, err)
	}
	memMB := int64(float64(totalMemory()) * opt.MemoryFraction / (1 << 20))
	if memMB < 256 {
		memMB = 256
	}
	// temp_directory is not set here: this runs on every new connection, and
	// DuckDB refuses to switch the directory once a query has spilled into
	// it, so every connection opened after that failed and every request
	// that needed one was answered 503 (see TestNewConnectionsAfterSpilling).
	// It is part of the connection string, which is read once.
	init := func(ex driver.ExecerContext) error {
		for _, q := range []string{
			fmt.Sprintf("SET memory_limit='%dMB'", memMB),
			fmt.Sprintf("SET threads=%d", opt.Threads),
			"SET preserve_insertion_order=false",
		} {
			if _, err := ex.ExecContext(context.Background(), q, nil); err != nil {
				return fmt.Errorf("database setup failed (%s): %w", q, err)
			}
		}
		return nil
	}
	// Everything DuckDB needs is linked in: never download or load
	// extensions, and keep DuckDB's home in the data directory so it does not
	// look up the user's home (which a static build cannot do reliably).
	dsn := filepath.Join(opt.Dir, "traffic66.duckdb") + "?" + url.Values{
		"autoinstall_known_extensions": {"false"},
		"autoload_known_extensions":    {"false"},
		"home_directory":               {opt.Dir},
		"temp_directory":               {tmp},
	}.Encode()
	c, err := duckdb.NewConnector(dsn, init)
	if err != nil {
		if databaseInUse(err) {
			return nil, fmt.Errorf("the data directory %s is in use by another traffic66 (%w): %w", opt.Dir, err, ErrInUse)
		}
		return nil, fmt.Errorf("cannot open the database in %s: %w", opt.Dir, err)
	}
	s := &Store{opt: opt, conn: c, DB: sql.OpenDB(c)}
	for _, q := range append(append(append(append(append(schema, viewSchema...), convSchema...), billSchema...), bill5Schema...), if5Schema...) {
		if _, err := s.DB.Exec(q); err != nil {
			return nil, fmt.Errorf("schema: %w", err)
		}
	}
	if err := s.checkFormat(); err != nil {
		s.DB.Close()
		c.Close()
		return nil, err
	}
	s.loadMinuteMark()
	if err := s.openAppenders(); err != nil {
		return nil, fmt.Errorf("cannot open the database for writing: %w", err)
	}
	if err := s.relocateSegments(); err != nil {
		log.Printf("store: %v", err)
	}
	if err := s.loadSegments(); err != nil {
		return nil, err
	}
	if err := s.repairWrapped(); err != nil {
		log.Printf("store: %v", err)
	}
	// the summaries are ready at once where there is nothing to summarise
	// first (they were built before, or there are no flow files yet), and
	// built in the background otherwise
	s.segMu.RLock()
	nsegs := len(s.segCache)
	s.segMu.RUnlock()
	switch {
	case s.Meta(viewsDone) != "":
		s.viewsReady.Store(true)
	case nsegs == 0:
		if err := s.SetMeta(viewsDone, time.Now().UTC().Format(time.RFC3339)); err != nil {
			return nil, err
		}
		s.viewsReady.Store(true)
	default:
		s.startViews()
	}
	// the conversation summaries, the same shape: ready at once where
	// there is nothing to summarise first, built in the background
	// otherwise; the folder keeps them current from here on
	s.loadFoldWatermark()
	switch {
	case s.Meta(convKey) != "":
		s.convReady.Store(true)
	case nsegs == 0:
		if err := s.SetMeta(convKey, time.Now().UTC().Format(time.RFC3339)); err != nil {
			return nil, err
		}
		s.convReady.Store(true)
	default:
		s.startConv()
	}
	// the billing summaries, the same shape again
	switch {
	case s.Meta(billKey) != "":
		s.billReady.Store(true)
	case nsegs == 0:
		if err := s.SetMeta(billKey, time.Now().UTC().Format(time.RFC3339)); err != nil {
			return nil, err
		}
		s.billReady.Store(true)
	default:
		s.startBill()
	}
	if err := s.loadBill5(); err != nil {
		return nil, err
	}
	s.startFold()
	log.Printf("store: %s, DuckDB memory limit %d MB, %d threads", opt.Dir, memMB, opt.Threads)
	return s, nil
}

func sqlPath(p string) string { return strings.ReplaceAll(filepath.ToSlash(p), "'", "''") }

func (s *Store) openAppenders() error {
	var err error
	s.wconn, err = s.conn.Connect(context.Background())
	if err != nil {
		return err
	}
	open := func(t string) *duckdb.Appender {
		if err != nil {
			return nil
		}
		var a *duckdb.Appender
		a, err = duckdb.NewAppenderFromConn(s.wconn, "", t)
		return a
	}
	s.appHot, s.appTS, s.appHost, s.appDim, s.appIfc = open("hot"), open("r_ts"), open("r_host"), open("r_dim"), open("ifc")
	return err
}

// AppendRows writes flow slices.
func (s *Store) AppendRows(rows []Row) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	if len(rows) > 0 {
		first := rows[0].TS
		for i := range rows {
			if rows[i].TS.Before(first) {
				first = rows[i].TS
			}
		}
		s.noteData(first.UTC())
	}
	for i := range rows {
		r := &rows[i]
		if err := s.appHot.AppendRow(r.TS.UTC(), r.Src, r.Dst, r.SPort, r.DPort, r.Proto, r.Client, r.Server, r.Cli4, r.Srv4,
			r.SvcPort, r.App, r.Bytes, r.Wire, r.Pkts, r.Flows, r.Exporter, r.SrcType, r.InIf, r.OutIf, r.VLAN, r.Encap, r.Dir,
			r.PeerCC, r.PeerASN, r.PeerOrg, r.Segment, r.Threat, r.TCPFlags, r.Mult, r.SampKnown, r.Dup, r.CliInt, r.SrvInt); err != nil {
			return err
		}
	}
	return s.appHot.Flush()
}

// Counters is one rollup accumulator.
type Counters struct{ Bytes, Wire, Pkts, Flows uint64 }

func (c *Counters) Add(o Counters) {
	c.Bytes = satAdd(c.Bytes, o.Bytes)
	c.Wire = satAdd(c.Wire, o.Wire)
	c.Pkts = satAdd(c.Pkts, o.Pkts)
	c.Flows = satAdd(c.Flows, o.Flows)
}

// satAdd adds without wrapping around past the largest value.
func satAdd(a, b uint64) uint64 {
	if a+b < a {
		return ^uint64(0)
	}
	return a + b
}

type TSKey struct {
	TS  time.Time
	App string
}
type HostKey struct {
	TS       time.Time
	IP       string
	Role     uint8
	Internal bool
}
type DimKey struct {
	TS       time.Time
	Dim, Val string
}

// AppendRollups writes partial rollup rows; queries sum duplicates.
func (s *Store) AppendRollups(ts map[TSKey]*Counters, host map[HostKey]*Counters, dim map[DimKey]*Counters) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	for k, c := range ts {
		if err := s.appTS.AppendRow(k.TS.UTC(), k.App, c.Bytes, c.Wire, c.Pkts, c.Flows); err != nil {
			return err
		}
	}
	for k, c := range host {
		if err := s.appHost.AppendRow(k.TS.UTC(), k.IP, k.Role, k.Internal, c.Bytes, c.Wire, c.Pkts, c.Flows); err != nil {
			return err
		}
	}
	for k, c := range dim {
		if err := s.appDim.AppendRow(k.TS.UTC(), k.Dim, k.Val, c.Bytes, c.Wire, c.Pkts, c.Flows); err != nil {
			return err
		}
	}
	for _, a := range []*duckdb.Appender{s.appTS, s.appHost, s.appDim} {
		if err := a.Flush(); err != nil {
			return err
		}
	}
	return nil
}

// AppendCounter stores one interface counter snapshot.
func (s *Store) AppendCounter(ts time.Time, exporter string, ifindex uint32, speed, inOct, outOct, inPkts, outPkts uint64) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	if err := s.appIfc.AppendRow(ts.UTC(), exporter, ifindex, speed, inOct, outOct, inPkts, outPkts); err != nil {
		return err
	}
	return s.appIfc.Flush()
}

// Seal moves every hot row older than the current hour (with a grace
// period for late records) into a Parquet file.
func (s *Store) Seal(now time.Time) error {
	boundary := now.UTC().Add(-5 * time.Minute).Truncate(time.Hour)
	s.wmu.Lock()
	defer s.wmu.Unlock()
	if err := s.appHot.Flush(); err != nil {
		return err
	}
	var n int64
	var mn, mx sql.NullTime
	if err := s.DB.QueryRow(`SELECT count(*), min(ts), max(ts) FROM hot WHERE ts < ?`, boundary).Scan(&n, &mn, &mx); err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	name := fmt.Sprintf("%s_%d.parquet", mx.Time.UTC().Format("2006-01-02T15"), now.UnixNano())
	path := filepath.Join(s.opt.Dir, "raw", mx.Time.UTC().Format("2006-01-02"), name)
	os.MkdirAll(filepath.Dir(path), 0o755)
	q := fmt.Sprintf(`COPY (SELECT * FROM hot WHERE ts < ? ORDER BY ts, client) TO '%s' (FORMAT parquet, COMPRESSION zstd, ROW_GROUP_SIZE 122880)`, sqlPath(path))
	if _, err := s.DB.Exec(q, boundary); err != nil {
		return fmt.Errorf("seal: %w", err)
	}
	// the file, the summaries of what is in it and the rows leaving the hot
	// table change together, so no query counts them twice or not at all
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO segments VALUES (?, ?, ?, ?)`, path, mn.Time, mx.Time, n); err != nil {
		return err
	}
	if err := sealViews(tx, boundary); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM hot WHERE ts < ?`, boundary); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := s.loadSegments(); err != nil {
		return err
	}
	// The conversation summaries of the hours this seal touched are
	// rebuilt from the records, the file above among them: a record
	// that arrived after its minute was folded is counted here, where
	// the folder could not see it in time. The watermark is moved past
	// those hours first and written down before the rebuild, so a stop
	// in between leaves it ahead of the summaries, never behind them;
	// the recovery pass after an unclean stop rebuilds the recent
	// hours either way.
	if end := mx.Time.UTC().Truncate(time.Hour).Add(time.Hour); end.After(s.foldWatermark()) {
		if err := s.SetMeta(foldKey, end.Format(time.RFC3339Nano)); err != nil {
			return err
		}
		s.foldWM.Store(end.UnixNano())
	}
	if err := s.rebuildConvHours(mn.Time, mx.Time); err != nil {
		return err
	}
	if err := s.rebuildBillHours(mn.Time, mx.Time); err != nil {
		return err
	}
	// the hours sealed now are complete: their partial summary rows are
	// folded into one per key (at most two days back, for late rows)
	from := mn.Time.UTC()
	if lim := boundary.Add(-48 * time.Hour); from.Before(lim) {
		from = lim
	}
	if err := s.compactSummaries(from, boundary); err != nil {
		return err
	}
	// and the remote addresses of each are bounded
	for h := from.Truncate(time.Hour); h.Before(boundary); h = h.Add(time.Hour) {
		if err := s.trimHostHour(h); err != nil {
			return err
		}
	}
	s.DB.Exec(`CHECKPOINT`)
	log.Printf("store: sealed %d rows into %s", n, filepath.Base(path))
	return nil
}

// relocateSegments points the rows of the segment list at this data
// directory. A row names its flow file by its full path, so a data
// directory that was restored somewhere else, or moved, names files in
// the old place: they were not found, and the flow detail of the whole
// directory was not shown, though every file was there. A row whose file
// is missing and whose day folder and name are found under raw/ here is
// moved to that file; a missing file of the archive whose day folder and
// name are found under archive/ here (an S3 restore with its archive) is
// moved to that file, and one that is not is left as it is.
func (s *Store) relocateSegments() error {
	rows, err := s.DB.Query(`SELECT path FROM segments`)
	if err != nil {
		return err
	}
	var gone []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return err
		}
		if _, err := os.Stat(p); err != nil {
			gone = append(gone, p)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	moved := 0
	for _, p := range gone {
		// the path may have been written on another system: split on both
		parts := strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' })
		if len(parts) < 3 {
			continue
		}
		// a flow file of raw/ restored to raw/; one of the archive, which
		// an S3 backup with -s3-archive restores to archive/ here
		top := "archive"
		if parts[len(parts)-3] == "raw" {
			top = "raw"
		}
		here := filepath.Join(s.opt.Dir, top, parts[len(parts)-2], parts[len(parts)-1])
		if _, err := os.Stat(here); err != nil {
			continue
		}
		if _, err := s.DB.Exec(`UPDATE segments SET path = ? WHERE path = ?`, here, p); err != nil {
			return fmt.Errorf("relocate %s: %w", filepath.Base(here), err)
		}
		moved++
	}
	if moved > 0 {
		log.Printf("store: %d flow files are now read from %s (the data directory was moved or restored)", moved, s.opt.Dir)
	}
	return nil
}

func (s *Store) loadSegments() error {
	rows, err := s.DB.Query(`SELECT path, min_ts, max_ts FROM segments ORDER BY min_ts`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var segs []segment
	for rows.Next() {
		var g segment
		if err := rows.Scan(&g.path, &g.min, &g.max); err != nil {
			return err
		}
		if _, err := os.Stat(g.path); err == nil {
			segs = append(segs, g)
		}
	}
	s.segMu.Lock()
	s.segCache = segs
	s.segMu.Unlock()
	return rows.Err()
}

// backfilling reports whether a summary backfill — the device and
// interface summaries, the conversation summaries or the billing
// summaries — is still reading the flow files. It starts at Open
// and only there, so a retention pass that finds one running is an
// upgrade's first pass, not a steady state.
func (s *Store) backfilling() bool {
	s.vmu.Lock()
	defer s.vmu.Unlock()
	return s.vStop != nil || s.cStop != nil || s.bStop != nil
}

// Retain deletes detail and rollups past their retention.
func (s *Store) Retain(now time.Time) error {
	rawCut := now.UTC().AddDate(0, 0, -s.opt.RawDays)
	rollCut := now.UTC().AddDate(0, 0, -s.opt.RollupDays)
	s.segMu.RLock()
	var old []segment
	// A backfill still reading the files finishes first: deleting a
	// file it has not summarised would leave a hole in the summaries
	// no later pass can fill — the billing summaries of a range are
	// the only copy of its figures once the records go. The next
	// pass takes the files then; nothing else in this one waits.
	// So does a snapshot still copying the files its segment list names.
	if !s.backfilling() && s.holds.Load() == 0 {
		raw := filepath.Join(s.opt.Dir, "raw") + string(filepath.Separator)
		for _, g := range s.segCache {
			// only files in the data directory expire: a file already
			// in the archive is never deleted by traffic66
			if g.max.Before(rawCut) && strings.HasPrefix(g.path, raw) {
				old = append(old, g)
			}
		}
	}
	s.segMu.RUnlock()
	archived := 0
	for _, g := range old {
		if dst, ok := s.archiveFile(g); ok {
			archived++
			if _, err := s.DB.Exec(`UPDATE segments SET path = ? WHERE path = ?`, dst, g.path); err != nil {
				// the file is in the archive, its row still names the old
				// path: put the file back rather than lose track of it
				log.Printf("store: archived %s but could not record it: %v", filepath.Base(g.path), err)
				os.Rename(dst, g.path)
			}
			continue
		}
		if s.ArchiveDir() != "" {
			// the archive could not take the file: keep it, say so, and
			// try again in the next pass; never delete what was meant
			// to be kept
			continue
		}
		os.Remove(g.path)
		// The file is already gone, so a failure here leaves a row naming
		// a path that is not there, which Source would then hand to a
		// query. Worth saying out loud; not worth abandoning the rest of
		// the pass, which the next one would have to redo anyway.
		if _, err := s.DB.Exec(`DELETE FROM segments WHERE path = ?`, g.path); err != nil {
			log.Printf("store: removed %s but its row stayed: %v", filepath.Base(g.path), err)
		}
	}
	if archived > 0 {
		log.Printf("store: moved %d expired segments to the archive", archived)
	}
	if len(old) > 0 {
		if s.ArchiveDir() == "" {
			log.Printf("store: removed %d expired segments", len(old))
		}
		s.loadSegments()
		s.forgetDetailStart()
	}
	s.wmu.Lock()
	defer s.wmu.Unlock()
	// Every write flushes its appender today, so there is nothing buffered
	// for a DELETE to miss. Flushing anyway is what the other three paths
	// that delete do, and it is what keeps retention correct the day
	// somebody adds a write that buffers.
	for _, a := range []*duckdb.Appender{s.appHot, s.appTS, s.appHost, s.appDim, s.appIfc} {
		if err := a.Flush(); err != nil {
			return fmt.Errorf("retain: flush: %w", err)
		}
	}
	var rows int64
	del := func(table string, cut time.Time) error {
		r, err := s.DB.Exec(`DELETE FROM `+table+` WHERE ts < ?`, cut)
		if err != nil {
			return fmt.Errorf("retain %s: %w", table, err)
		}
		n, _ := r.RowsAffected()
		rows += n
		return nil
	}
	// the minute rows of the summaries by dimension are kept as long as
	// the records they duplicate; before they go, one row for each hour
	if err := s.compactDimMinutes(rawCut); err != nil {
		return err
	}
	for _, t := range append([]string{"r_ts", "r_host", "r_dim"}, viewTables...) {
		if err := del(t, rollCut); err != nil {
			return err
		}
	}
	// The hourly conversation summaries are kept thirty days; a day's
	// daily summary is made from them before they go, and kept as
	// long as the other summaries.
	convCut := dayFloor(now.UTC().AddDate(0, 0, -convDays))
	if err := s.convDayRollup(convCut); err != nil {
		return err
	}
	if err := del("r_conv", convCut); err != nil {
		return err
	}
	if err := del("r_conv_day", rollCut); err != nil {
		return err
	}
	// the billing summaries are kept as long as the other summaries:
	// a bill is written for a month, and disputed for longer
	if err := del("r_bill", rollCut); err != nil {
		return err
	}
	// the 5-minute billing samples are kept thirteen months, so a
	// bill from a year ago can still be re-derived in a dispute
	if err := del("r_bill5", now.UTC().AddDate(-1, -1, 0)); err != nil {
		return err
	}
	if err := del("r_if5", now.UTC().AddDate(-1, -1, 0)); err != nil {
		return err
	}
	if err := del("ifc", rawCut); err != nil {
		return err
	}
	if err := del("hot", rawCut); err != nil {
		return err
	}
	// A delete leaves its blocks in the write-ahead log until a checkpoint
	// folds them into the database file. Sealing, the manual cleanup and
	// deleting by interface all end with one; this is the pass that runs
	// every day on its own, and it did not, so on an installation where
	// nobody ever opens the cleanup page the log grew for as long as the
	// installation ran.
	//
	// It does not shrink the file. DuckDB reuses freed blocks for new data
	// rather than handing them back to the operating system, and there is
	// no VACUUM. What it stops is paying for rows that are already gone.
	// The Parquet segments above are the opposite: os.Remove returns that
	// space immediately, and they are the bulk of what is stored.
	if rows > 0 {
		if _, err := s.DB.Exec(`CHECKPOINT`); err != nil {
			return fmt.Errorf("retain: checkpoint: %w", err)
		}
		log.Printf("store: retention removed %d rows", rows)
	}
	// the records' start just moved: the cached one is read again
	// rather than served for the rest of its minute
	s.ddMu.Lock()
	s.ddAt = time.Time{}
	s.ddMu.Unlock()
	return nil
}

// Source returns a SQL relation over all flow rows overlapping [from, to).
func (s *Store) Source(from, to time.Time) string {
	s.segMu.RLock()
	var files []string
	for _, g := range s.segCache {
		if g.max.Before(from.UTC()) || !g.min.Before(to.UTC()) {
			continue
		}
		files = append(files, "'"+sqlPath(g.path)+"'")
	}
	s.segMu.RUnlock()
	if len(files) == 0 {
		return "hot"
	}
	return fmt.Sprintf("(SELECT * FROM hot UNION ALL BY NAME SELECT * FROM read_parquet([%s]))", strings.Join(files, ","))
}

// DataStart is the time of the oldest stored row, raw or summarised, or
// zero when nothing is stored. It is read again at most once a minute, and
// moved back at once when older rows are written (noteData).
func (s *Store) DataStart() time.Time {
	s.dsMu.Lock()
	defer s.dsMu.Unlock()
	if !s.dsTS.IsZero() && time.Since(s.dsAt) < time.Minute {
		return s.dsTS
	}
	var t sql.NullTime
	s.DB.QueryRow(`SELECT min(m) FROM (SELECT min(ts) AS m FROM hot UNION ALL SELECT min(min_ts) FROM segments UNION ALL SELECT min(ts) FROM r_ts UNION ALL SELECT min(ts) FROM r_bill)`).Scan(&t)
	s.dsTS, s.dsAt = time.Time{}, time.Now()
	if t.Valid {
		s.dsTS = t.Time.UTC()
	}
	return s.dsTS
}

// DetailStart is the time of the oldest flow record itself — the hot
// table or a sealed file — or zero when there are no records. The
// summaries reach back further than the records (they are kept for
// months against the records' days), and a query that starts before
// DetailStart is answered from the summaries whole. Read again at
// most once a minute, like DataStart, and moved back at once by
// noteData.
func (s *Store) DetailStart() time.Time {
	s.ddMu.Lock()
	defer s.ddMu.Unlock()
	if !s.ddAt.IsZero() && time.Since(s.ddAt) < time.Minute {
		return s.ddTS
	}
	var t sql.NullTime
	s.DB.QueryRow(`SELECT min(m) FROM (SELECT min(ts) AS m FROM hot UNION ALL SELECT min(min_ts) FROM segments)`).Scan(&t)
	s.ddTS, s.ddAt = time.Time{}, time.Now()
	if t.Valid {
		s.ddTS = t.Time.UTC()
	}
	return s.ddTS
}

// noteData moves the start of the data back at once when older rows are
// written (a device sending what it held back), rather than up to a minute
// later: until then their rates were divided by a sliver of a bucket.
func (s *Store) noteData(t time.Time) {
	s.dsMu.Lock()
	if !s.dsAt.IsZero() && (s.dsTS.IsZero() || t.Before(s.dsTS)) {
		s.dsTS = t
	}
	s.dsMu.Unlock()
	s.ddMu.Lock()
	if !s.ddAt.IsZero() && (s.ddTS.IsZero() || t.Before(s.ddTS)) {
		s.ddTS = t
	}
	s.ddMu.Unlock()
}

// Usage reports stored rows and bytes on disk.
type Usage struct {
	HotRows     int64
	Segments    int
	SegmentRows int64
	DiskBytes   int64
	Oldest      time.Time
}

func (s *Store) Usage() Usage {
	var u Usage
	s.DB.QueryRow(`SELECT count(*) FROM hot`).Scan(&u.HotRows)
	var mn sql.NullTime
	s.DB.QueryRow(`SELECT count(*), coalesce(sum(rows),0), min(min_ts) FROM segments`).Scan(&u.Segments, &u.SegmentRows, &mn)
	if mn.Valid {
		u.Oldest = mn.Time
	} else {
		var h sql.NullTime
		s.DB.QueryRow(`SELECT min(ts) FROM hot`).Scan(&h)
		u.Oldest = h.Time
	}
	filepath.Walk(s.opt.Dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			u.DiskBytes += info.Size()
		}
		return nil
	})
	return u
}

// FlushWriters checks all buffered writes before marking a clean stop.
func (s *Store) FlushWriters() error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	var err error
	for _, a := range []*duckdb.Appender{s.appHot, s.appTS, s.appHost, s.appDim, s.appIfc} {
		if a != nil {
			err = errors.Join(err, a.Flush())
		}
	}
	return err
}

// Close flushes and closes everything.
func (s *Store) Close() error {
	s.closing.Store(true)
	s.stopFold()
	s.pauseBuilds()
	s.wmu.Lock()
	defer s.wmu.Unlock()
	var err error
	for _, a := range []*duckdb.Appender{s.appHot, s.appTS, s.appHost, s.appDim, s.appIfc} {
		if a != nil {
			err = errors.Join(err, a.Close())
		}
	}
	if s.wconn != nil {
		err = errors.Join(err, s.wconn.Close())
	}
	if err != nil {
		err = errors.Join(err, s.MarkClean(false))
	}
	return errors.Join(err, s.DB.Close(), s.conn.Close())
}

// TotalMemory is the machine's physical memory in bytes.
func TotalMemory() uint64 { return totalMemory() }

// RetentionDays is how many days of flow detail are kept.
func (s *Store) RetentionDays() int { return s.opt.RawDays }
