package pipeline

import (
	"time"

	"github.com/githubflyideas/traffic66/internal/flow"
	"github.com/githubflyideas/traffic66/internal/store"
)

// Writing to the database runs beside the intake. A write of 50,000 rows
// takes a few hundred milliseconds; done in Run, it stopped records from
// being taken off the queue for that long, and at high rates the queue
// overflowed while the database was busy. Run now hands what is to be
// written to the writer as jobs and goes on.

// wjob is one write: rows, the summaries of a minute, interface counters,
// or the hourly seal, written in the order they were queued.
type wjob struct {
	rows []store.Row
	ts   map[store.TSKey]*store.Counters
	host map[store.HostKey]*store.Counters
	dim  map[store.DimKey]*store.Counters
	ctrs []flow.IfCounters
	seal time.Time
}

// maxPending is the number of jobs Run may have waiting before it writes
// them itself: the database is not keeping up, and records wait on the
// queue (and past it, are carried; see owe) rather than piling up here.
const maxPending = 16

// queue adds a job; p.mu must be held.
func (p *Pipeline) queue(j wjob) { p.pending = append(p.pending, j) }

// queueRows moves the rows not written yet into a job; p.mu must be held.
func (p *Pipeline) queueRows() {
	if len(p.batch) > 0 {
		p.queue(wjob{rows: p.batch})
		p.batch = nil
	}
}

// queueRollups moves the summaries added up so far into a job; p.mu must
// be held.
func (p *Pipeline) queueRollups() {
	if len(p.rTS)+len(p.rHost)+len(p.rDim) > 0 {
		p.queue(wjob{ts: p.rTS, host: p.rHost, dim: p.rDim})
		p.rTS, p.rHost, p.rDim = map[store.TSKey]*store.Counters{}, map[store.HostKey]*store.Counters{}, map[store.DimKey]*store.Counters{}
	}
}

// submitJobs wakes the writer, or, when it is that far behind, writes the
// jobs before Run takes more records.
func (p *Pipeline) submitJobs() {
	p.mu.Lock()
	n := len(p.pending)
	p.mu.Unlock()
	if n > maxPending {
		p.drain()
		return
	}
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// drain writes every job waiting, in order; it returns when none is left.
func (p *Pipeline) drain() {
	p.wmu.Lock()
	defer p.wmu.Unlock()
	for {
		p.mu.Lock()
		if len(p.pending) == 0 {
			p.mu.Unlock()
			return
		}
		j := p.pending[0]
		p.pending[0] = wjob{}
		p.pending = p.pending[1:]
		p.mu.Unlock()
		p.write(j)
	}
}

func (p *Pipeline) write(j wjob) {
	if len(j.rows) > 0 {
		if err := p.st.AppendRows(j.rows); err != nil {
			p.fail(err)
		} else {
			p.Rows.Add(uint64(len(j.rows)))
		}
	}
	if len(j.ts)+len(j.host)+len(j.dim) > 0 {
		if err := p.st.AppendRollups(j.ts, j.host, j.dim); err != nil {
			p.fail(err)
		}
	}
	for _, c := range j.ctrs {
		if err := p.st.AppendCounter(c.Time, c.Exporter.Unmap().String(), c.IfIndex, c.Speed, c.InOctets, c.OutOctets, c.InPkts, c.OutPkts); err != nil {
			p.fail(err)
		}
	}
	if !j.seal.IsZero() {
		if err := p.st.Seal(j.seal); err != nil {
			p.fail(err)
		}
		if err := p.st.Retain(j.seal); err != nil {
			p.fail(err)
		}
	}
}

// Records that find the queue full are not processed. So that the totals
// stay right, they are counted against their exporter, and the next records
// of that exporter carry them: each stands for itself and up to maxCarry of
// those, as if the exporter had sampled more coarsely for that moment.
// The totals stay right on average; what is lost is detail. A debt older
// than debtLife is given up: the exporter's traffic has changed since.
const (
	maxCarry = 3
	debtLife = 30 * time.Second
	// maxDebtors bounds the exporters owed; the addresses come over UDP
	maxDebtors = 4096
)

type debt struct {
	n  uint64
	at time.Time
}

// owe counts dropped records against their exporters.
func (p *Pipeline) owe(recs []flow.Record) {
	now := time.Now()
	p.debtMu.Lock()
	defer p.debtMu.Unlock()
	for i := range recs {
		e := recs[i].Exporter.Unmap()
		d := p.debt[e]
		if d == nil {
			if len(p.debt) >= maxDebtors {
				continue
			}
			d = &debt{}
			p.debt[e] = d
		}
		d.n++
		d.at = now
	}
	p.owing.Store(true)
}

// carry gives records the weight of the ones of their exporter dropped
// before them.
func (p *Pipeline) carry(recs []flow.Record, now time.Time) {
	if !p.owing.Load() {
		return
	}
	p.debtMu.Lock()
	defer p.debtMu.Unlock()
	for i := range recs {
		r := &recs[i]
		e := r.Exporter.Unmap()
		d := p.debt[e]
		if d == nil {
			continue
		}
		if now.Sub(d.at) > debtLife {
			delete(p.debt, e)
			continue
		}
		k := min(d.n, maxCarry)
		r.Mult = max(r.Mult, 1) * float64(1+k)
		p.Carried.Add(k)
		if d.n -= k; d.n == 0 {
			delete(p.debt, e)
		}
	}
	p.owing.Store(len(p.debt) > 0)
}
