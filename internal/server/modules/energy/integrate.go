package energy

import (
	"time"
)

// point is one power reading.
type point struct {
	ts    time.Time
	watts float64
}

// hourSlice is the part of an interval between two readings that falls in one
// UTC hour: the energy used and the seconds it accounts for.
type hourSlice struct {
	hour    time.Time
	wh      float64
	seconds float64
}

// maxGap is the longest interval between two readings that is integrated: a
// reading or two may be lost (a BMC busy for a moment), but a longer outage is
// not bridged with a straight line. The forecast extrapolates the uncovered
// time from the average power instead.
func maxGap(interval time.Duration) time.Duration {
	return 3*interval + 30*time.Second
}

// integrate returns the energy used between two consecutive readings, split
// over the UTC hours the interval spans, assuming the power varied linearly
// between them (trapezoid rule, exact for a linear ramp and the right answer
// for a constant draw). It returns nil when cur is not after prev or the gap
// is longer than limit.
func integrate(prev, cur point, limit time.Duration) []hourSlice {
	span := cur.ts.Sub(prev.ts)
	if span <= 0 || span > limit {
		return nil
	}
	total := span.Seconds()
	// powerAt interpolates the draw at t (prev.ts ≤ t ≤ cur.ts).
	powerAt := func(t time.Time) float64 {
		f := t.Sub(prev.ts).Seconds() / total
		return prev.watts + (cur.watts-prev.watts)*f
	}

	var out []hourSlice
	for a := prev.ts; a.Before(cur.ts); {
		hour := a.UTC().Truncate(time.Hour)
		b := hour.Add(time.Hour)
		if b.After(cur.ts) {
			b = cur.ts
		}
		secs := b.Sub(a).Seconds()
		joules := (powerAt(a) + powerAt(b)) / 2 * secs
		out = append(out, hourSlice{hour: hour, wh: joules / 3600, seconds: secs})
		a = b
	}
	return out
}
