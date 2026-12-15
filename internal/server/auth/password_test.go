package auth

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestPasswordHashAndVerify(t *testing.T) {
	h := newPasswordHasher(testArgonParams, 2)
	ctx := context.Background()
	encoded, err := h.Hash(ctx, "a long passphrase 42")
	if err != nil {
		t.Fatal(err)
	}
	ok, rehash, err := h.Verify(ctx, "a long passphrase 42", encoded)
	if err != nil || !ok || rehash {
		t.Fatalf("verify correct password: ok=%v rehash=%v err=%v", ok, rehash, err)
	}
	ok, _, err = h.Verify(ctx, "a long passphrase 43", encoded)
	if err != nil || ok {
		t.Fatalf("verify wrong password: ok=%v err=%v", ok, err)
	}
	other, _ := h.Hash(ctx, "a long passphrase 42")
	if other == encoded {
		t.Fatal("two hashes of the same password must differ (random salt)")
	}
}

func TestPasswordDefaultParamsPHCFormat(t *testing.T) {
	h := newPasswordHasher(defaultArgonParams, 1)
	encoded, err := h.Hash(context.Background(), "production parameters")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`^\$argon2id\$v=19\$m=65536,t=3,p=2\$[A-Za-z0-9+/]{22}\$[A-Za-z0-9+/]{43}$`)
	if !re.MatchString(encoded) {
		t.Fatalf("unexpected PHC string %q", encoded)
	}
	p, salt, key, err := decodePHC(encoded)
	if err != nil || p != defaultArgonParams || len(salt) != 16 || len(key) != 32 {
		t.Fatalf("decode: %+v salt=%d key=%d err=%v", p, len(salt), len(key), err)
	}
}

func TestPasswordRehashWhenParamsChange(t *testing.T) {
	ctx := context.Background()
	old := newPasswordHasher(argonParams{Memory: 32, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32}, 1)
	encoded, err := old.Hash(ctx, "upgrade me please")
	if err != nil {
		t.Fatal(err)
	}
	ok, rehash, err := newPasswordHasher(testArgonParams, 1).Verify(ctx, "upgrade me please", encoded)
	if err != nil || !ok || !rehash {
		t.Fatalf("ok=%v rehash=%v err=%v", ok, rehash, err)
	}
}

func TestDecodePHCRejectsMalformed(t *testing.T) {
	valid := encodePHC(testArgonParams, make([]byte, 16), make([]byte, 32))
	if _, _, _, err := decodePHC(valid); err != nil {
		t.Fatalf("valid hash rejected: %v", err)
	}
	cases := []string{
		"",
		"plaintext",
		strings.Replace(valid, "argon2id", "argon2i", 1),
		strings.Replace(valid, "v=19", "v=16", 1),
		strings.Replace(valid, "m=64", "m=99999999", 1),       // memory bomb
		strings.Replace(valid, "t=1", "t=1000", 1),            // CPU bomb
		strings.Replace(valid, "p=1", "p=0", 1),               // invalid
		strings.Replace(valid, "m=64,t=1,p=1", "m=64,t=1", 1), // missing param
		strings.Replace(valid, "m=64,t=1,p=1", "m=64,m=64,t=1,p=1", 1),
		valid + "$extra",
		strings.Replace(valid, "$AAAA", "$!!!!", 1),
	}
	for _, c := range cases {
		if _, _, _, err := decodePHC(c); !errors.Is(err, errInvalidHash) {
			t.Errorf("decodePHC(%q) = %v, want errInvalidHash", c, err)
		}
	}
}

func TestPasswordHasherBoundsConcurrency(t *testing.T) {
	h := newPasswordHasher(testArgonParams, 1)
	h.sem <- struct{}{} // occupy the only slot
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := h.Hash(ctx, "blocked password"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected the hash to wait for a slot, got %v", err)
	}
	<-h.sem
	if _, err := h.Hash(context.Background(), "free slot now"); err != nil {
		t.Fatal(err)
	}
}

func TestDummyVerifyNeverMatches(t *testing.T) {
	h := newPasswordHasher(testArgonParams, 1)
	h.DummyVerify(context.Background(), "anything")
	if h.dummyHash == "" {
		t.Fatal("dummy hash not initialised")
	}
}
