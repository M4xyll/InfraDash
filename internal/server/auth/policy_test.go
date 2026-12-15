package auth

import (
	"strings"
	"testing"
)

func TestCheckPasswordPolicy(t *testing.T) {
	cases := []struct {
		name, password, username, email string
		ok                              bool
	}{
		{"valid", "Blue-Kettle-Sings-9", "alice", "alice@example.com", true},
		{"unicode counts characters", "éééééééééééx", "alice", "a@b.c", true},
		{"too short", "short-pass1", "alice", "a@b.c", false},
		{"exactly 12", "abcdefghij12", "alice", "a@b.c", true},
		{"max length", strings.Repeat("ab", 128), "alice", "a@b.c", true},
		{"too long", strings.Repeat("ab", 128) + "c", "alice", "a@b.c", false},
		{"equals username", "SuperAdmin42", "superadmin42", "x@y.z", false},
		{"equals email", "Alice.Long@Example.com", "alice", "alice.long@example.com", false},
		{"common password", "Password1234", "alice", "a@b.c", false},
		{"common password lower", "qwerty123456", "alice", "a@b.c", false},
		{"repeated char", "zzzzzzzzzzzzzz", "alice", "a@b.c", false},
		{"control char", "abcdefghijk\x00l", "alice", "a@b.c", false},
		{"invalid utf8", "abcdefghijkl\xff", "alice", "a@b.c", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := CheckPasswordPolicy(c.password, c.username, c.email)
			if (err == nil) != c.ok {
				t.Fatalf("CheckPasswordPolicy(%q) = %v, want ok=%v", c.password, err, c.ok)
			}
		})
	}
}

func TestCommonPasswordListIsNormalised(t *testing.T) {
	for p := range commonPasswords {
		if p != strings.ToLower(p) {
			t.Errorf("common password %q must be lower-case", p)
		}
		if len([]rune(p)) < MinPasswordLength {
			t.Errorf("common password %q is shorter than the minimum length (useless)", p)
		}
	}
}
