package steps

import (
	"io"
	"time"
)

// progressInterval throttles download progress events.
const progressInterval = 100 * time.Millisecond

// progressReader wraps a body and reports bytes, smoothed speed and ETA.
type progressReader struct {
	r       io.Reader
	clock   Clock
	total   int64
	done    int64
	start   time.Time
	lastAt  time.Time
	lastN   int64
	speed   float64 // bytes/s, exponentially smoothed
	report  func(Transfer)
	emitted bool
}

func newProgressReader(r io.Reader, total int64, clock Clock, report func(Transfer)) *progressReader {
	now := clock.Now()
	return &progressReader{r: r, clock: clock, total: total, start: now, lastAt: now, report: report}
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	now := p.clock.Now()
	if dt := now.Sub(p.lastAt); dt >= progressInterval || err == io.EOF {
		p.sample(now, dt)
		p.report(p.snapshot())
		p.emitted = true
	}
	return n, err
}

func (p *progressReader) sample(now time.Time, dt time.Duration) {
	if dt <= 0 {
		return
	}
	inst := float64(p.done-p.lastN) / dt.Seconds()
	if p.speed == 0 {
		p.speed = inst
	} else {
		// EWMA: reactive enough for a short download, smooth enough to
		// avoid a jittery ETA.
		p.speed = 0.3*inst + 0.7*p.speed
	}
	p.lastAt, p.lastN = now, p.done
}

func (p *progressReader) snapshot() Transfer {
	t := Transfer{Done: p.done, Total: p.total, BytesPerSec: p.speed}
	if p.total > 0 && p.speed > 0 && p.done < p.total {
		t.ETA = time.Duration(float64(p.total-p.done) / p.speed * float64(time.Second)).Round(time.Second)
	}
	return t
}

// Fraction returns completion in [0,1] or -1 when the size is unknown.
func (t Transfer) Fraction() float64 {
	if t.Total <= 0 {
		return -1
	}
	f := float64(t.Done) / float64(t.Total)
	if f > 1 {
		return 1
	}
	return f
}
