package monitoring

import "time"

// maxPoints bounds the points returned by GET /monitors/{id}/results.
const maxPoints = 720

// bucketSeconds is the bucket width that fits rng into maxPoints buckets.
func bucketSeconds(rng time.Duration) float64 {
	return rng.Seconds() / maxPoints
}

// buildResults turns aggregated buckets into the API response: a bucket is
// ok only when every result in it is ok, its latency is the bucket average
// and its error the last error seen. uptime_pct and avg_latency_ms cover all
// raw results of the range (null without data).
func buildResults(buckets []resultBucket) ResultsResponse {
	out := ResultsResponse{Points: make([]MonitorResult, 0, len(buckets))}
	var total, okTotal, latN int
	var latSum float64
	for _, b := range buckets {
		if b.Count == 0 {
			continue
		}
		p := MonitorResult{TS: b.TS, OK: b.OKCount == b.Count}
		if b.LatencyN > 0 {
			p.LatencyMS = roundPtr(ptr(b.LatencySum/float64(b.LatencyN)), 2)
		}
		if !p.OK {
			p.Error = b.LastError
		}
		out.Points = append(out.Points, p)
		total += b.Count
		okTotal += b.OKCount
		latSum += b.LatencySum
		latN += b.LatencyN
	}
	if total > 0 {
		out.UptimePct = roundPtr(ptr(100*float64(okTotal)/float64(total)), 3)
	}
	if latN > 0 {
		out.AvgLatencyMS = roundPtr(ptr(latSum/float64(latN)), 2)
	}
	return out
}

func ptr[T any](v T) *T { return &v }
