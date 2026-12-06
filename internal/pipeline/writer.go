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

// maxPending is the number of jobs Run may have waiting; past it, the
// database is not keeping up and Run writes the oldest itself, so records
// wait on the queue (and past it, are dropped and counted) rather than pile
// up here. One job at a time: writing them all stopped the intake for
// seconds.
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
		p.drainTo(maxPending)
		return
	}
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// drain writes every job waiting, in order; it returns when none is left.
func (p *Pipeline) drain() { p.drainTo(0) }

// drainTo writes the oldest jobs until no more than n are waiting.
func (p *Pipeline) drainTo(n int) {
	p.wmu.Lock()
	defer p.wmu.Unlock()
	for {
		p.mu.Lock()
		if len(p.pending) <= n {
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
