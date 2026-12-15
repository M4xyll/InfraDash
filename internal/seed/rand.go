package seed

import (
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"time"
)

// rng is a deterministic random source. Every component derives its own
// stream from (seed, label), so adding entities to one part of the plan
// never shifts the values generated for another.
type rng struct{ *rand.Rand }

func newRNG(seed uint64, label string) rng {
	return rng{rand.New(rand.NewPCG(seed, hash64(label)))}
}

// hash64 is a stable 64-bit hash of s (FNV-1a).
func hash64(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return h.Sum64()
}

// between returns a uniform float in [lo, hi).
func (r rng) between(lo, hi float64) float64 { return lo + r.Float64()*(hi-lo) }

// intn returns a uniform int in [lo, hi].
func (r rng) intn(lo, hi int) int { return lo + r.IntN(hi-lo+1) }

// logUniform returns a value whose logarithm is uniform in [log lo, log hi):
// attack sizes, file sizes... are spread over orders of magnitude.
func (r rng) logUniform(lo, hi float64) float64 {
	return math.Exp(r.between(math.Log(lo), math.Log(hi)))
}

// duration returns a uniform duration in [lo, hi).
func (r rng) duration(lo, hi time.Duration) time.Duration {
	return lo + time.Duration(r.Int64N(int64(hi-lo)))
}

// hex returns n random hexadecimal characters.
func (r rng) hex(n int) string {
	b := make([]byte, (n+1)/2)
	for i := range b {
		b[i] = byte(r.UintN(256))
	}
	return hex.EncodeToString(b)[:n]
}

// mac returns a MAC address with the given 3-byte vendor prefix ("bc:24:11").
func (r rng) mac(prefix string) string {
	return fmt.Sprintf("%s:%02x:%02x:%02x", prefix, r.UintN(256), r.UintN(256), r.UintN(256))
}

// pick returns a random element of list.
func pick[T any](r rng, list []T) T { return list[r.IntN(len(list))] }

// noise is a deterministic value in [-1, 1] for (key, step): the same
// inputs always give the same value, which lets history and live mode
// produce the exact same curve without sharing state.
func noise(key uint64, step int64) float64 {
	x := key ^ uint64(step)*0x9E3779B97F4A7C15
	x ^= x >> 30
	x *= 0xBF58476D1CE4E5B9
	x ^= x >> 27
	x *= 0x94D049BB133111EB
	x ^= x >> 31
	return float64(x>>11)/float64(1<<52) - 1
}

// smoothNoise interpolates noise between steps of width period, giving a
// slowly wandering value in [-1, 1].
func smoothNoise(key uint64, t time.Time, period time.Duration) float64 {
	pos := float64(t.UnixNano()) / float64(period)
	i := math.Floor(pos)
	f := pos - i
	f = f * f * (3 - 2*f) // smoothstep
	a, b := noise(key, int64(i)), noise(key, int64(i)+1)
	return a + (b-a)*f
}
