package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
)

// argonParams are the argon2id cost parameters encoded in every hash.
type argonParams struct {
	Memory  uint32 // KiB
	Time    uint32
	Threads uint8
	SaltLen uint32
	KeyLen  uint32
}

// defaultArgonParams follow the OWASP recommendation for argon2id
// (64 MiB, 3 iterations, parallelism 2).
var defaultArgonParams = argonParams{Memory: 64 * 1024, Time: 3, Threads: 2, SaltLen: 16, KeyLen: 32}

// maxConcurrentHashes bounds simultaneous argon2 computations: each one
// allocates Memory KiB, so 4 × 64 MiB is the worst case.
const maxConcurrentHashes = 4

// Bounds applied when decoding stored hashes so that a corrupted row can never
// make the server allocate unbounded memory or CPU.
const (
	maxArgonMemoryKiB = 1 << 20 // 1 GiB
	maxArgonTime      = 16
	maxArgonThreads   = 16
)

var errInvalidHash = errors.New("auth: invalid password hash")

// passwordHasher hashes and verifies passwords with argon2id.
type passwordHasher struct {
	params argonParams
	sem    chan struct{}

	dummyOnce sync.Once
	dummyHash string
}

func newPasswordHasher(p argonParams, concurrency int) *passwordHasher {
	if concurrency < 1 {
		concurrency = 1
	}
	return &passwordHasher{params: p, sem: make(chan struct{}, concurrency)}
}

func (h *passwordHasher) acquire(ctx context.Context) error {
	select {
	case h.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *passwordHasher) release() { <-h.sem }

// Hash returns the PHC string of password with a fresh random salt.
func (h *passwordHasher) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, h.params.SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("auth: read salt: %w", err)
	}
	if err := h.acquire(ctx); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, h.params.Time, h.params.Memory, h.params.Threads, h.params.KeyLen)
	h.release()
	return encodePHC(h.params, salt, key), nil
}

// Verify checks password against a PHC string in constant time. needsRehash
// is true when the password matched but was hashed with other parameters.
func (h *passwordHasher) Verify(ctx context.Context, password, encoded string) (ok, needsRehash bool, err error) {
	p, salt, want, err := decodePHC(encoded)
	if err != nil {
		return false, false, err
	}
	if err := h.acquire(ctx); err != nil {
		return false, false, err
	}
	got := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, uint32(len(want)))
	h.release()
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return false, false, nil
	}
	return true, p != h.params, nil
}

// DummyVerify spends the same time as a real verification. It is used when
// the account does not exist (or is locked) so response timing does not
// reveal which usernames exist.
func (h *passwordHasher) DummyVerify(ctx context.Context, password string) {
	h.dummyOnce.Do(func() {
		buf := make([]byte, 24)
		_, _ = rand.Read(buf)
		h.dummyHash, _ = h.Hash(context.Background(), base64.RawStdEncoding.EncodeToString(buf))
	})
	if h.dummyHash != "" {
		_, _, _ = h.Verify(ctx, password, h.dummyHash)
	}
}

// encodePHC formats "$argon2id$v=19$m=65536,t=3,p=2$<salt>$<hash>" with
// unpadded standard base64, as specified by the PHC string format.
func encodePHC(p argonParams, salt, key []byte) string {
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.Memory, p.Time, p.Threads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

// decodePHC parses and bounds-checks a PHC argon2id string.
func decodePHC(s string) (argonParams, []byte, []byte, error) {
	var p argonParams
	parts := strings.Split(s, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return p, nil, nil, errInvalidHash
	}
	if parts[2] != "v="+strconv.Itoa(argon2.Version) {
		return p, nil, nil, errInvalidHash
	}
	var seen [3]bool
	for _, kv := range strings.Split(parts[3], ",") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return p, nil, nil, errInvalidHash
		}
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			return p, nil, nil, errInvalidHash
		}
		switch {
		case k == "m" && !seen[0] && n >= 8 && n <= maxArgonMemoryKiB:
			p.Memory, seen[0] = uint32(n), true
		case k == "t" && !seen[1] && n >= 1 && n <= maxArgonTime:
			p.Time, seen[1] = uint32(n), true
		case k == "p" && !seen[2] && n >= 1 && n <= maxArgonThreads:
			p.Threads, seen[2] = uint8(n), true
		default:
			return p, nil, nil, errInvalidHash
		}
	}
	if !seen[0] || !seen[1] || !seen[2] {
		return p, nil, nil, errInvalidHash
	}
	salt, err := base64.RawStdEncoding.Strict().DecodeString(parts[4])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return p, nil, nil, errInvalidHash
	}
	key, err := base64.RawStdEncoding.Strict().DecodeString(parts[5])
	if err != nil || len(key) < 16 || len(key) > 64 {
		return p, nil, nil, errInvalidHash
	}
	p.SaltLen, p.KeyLen = uint32(len(salt)), uint32(len(key))
	return p, salt, key, nil
}
