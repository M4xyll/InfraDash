package snmp

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

const (
	testCommunity = "c0mmunity-s3cret"
	testAuthPass  = "auth-pa55word"
	testPrivPass  = "priv-pa55word"
)

func validV3() Config {
	return Config{
		Address: "192.0.2.10:161", Version: V3, Username: "pdu-reader",
		AuthProtocol: AuthSHA256, AuthPassword: testAuthPass,
		PrivProtocol: PrivAES, PrivPassword: testPrivPass,
	}
}

func TestValidate(t *testing.T) {
	v2 := Config{Address: "pdu.example.net:161", Version: V2c, Community: testCommunity}
	if err := v2.Validate(); err != nil {
		t.Errorf("valid v2c: %v", err)
	}
	if err := validV3().Validate(); err != nil {
		t.Errorf("valid v3: %v", err)
	}
	ipv6 := v2
	ipv6.Address = "[2001:db8::1]:1161"
	if err := ipv6.Validate(); err != nil {
		t.Errorf("ipv6: %v", err)
	}
	noAuth := Config{Address: "10.0.0.1:161", Version: V3, Username: "u"}
	if err := noAuth.Validate(); err != nil {
		t.Errorf("noAuthNoPriv: %v", err)
	}
	authNoPriv := validV3()
	authNoPriv.PrivProtocol, authNoPriv.PrivPassword = PrivNone, ""
	if err := authNoPriv.Validate(); err != nil {
		t.Errorf("authNoPriv: %v", err)
	}

	bad := map[string]func(*Config){
		"version 1":          func(c *Config) { c.Version = 1 },
		"no address":         func(c *Config) { c.Address = "" },
		"no port":            func(c *Config) { c.Address = "10.0.0.1" },
		"no host":            func(c *Config) { c.Address = ":161" },
		"named port":         func(c *Config) { c.Address = "10.0.0.1:snmp" },
		"port 0":             func(c *Config) { c.Address = "10.0.0.1:0" },
		"port 70000":         func(c *Config) { c.Address = "10.0.0.1:70000" },
		"negative timeout":   func(c *Config) { c.Timeout = -1 },
		"no user":            func(c *Config) { c.Username = "" },
		"long user":          func(c *Config) { c.Username = strings.Repeat("u", 33) },
		"unknown auth":       func(c *Config) { c.AuthProtocol = "md5" },
		"unknown priv":       func(c *Config) { c.PrivProtocol = "des" },
		"short auth pass":    func(c *Config) { c.AuthPassword = "1234567" },
		"short priv pass":    func(c *Config) { c.PrivPassword = "1234567" },
		"priv without auth":  func(c *Config) { c.AuthProtocol, c.AuthPassword = AuthNone, "" },
		"v2c without comm.":  func(c *Config) { c.Version = V2c },
		"v2c empty comm.":    func(c *Config) { c.Version, c.Community = V2c, "" },
		"case-sensitive sha": func(c *Config) { c.AuthProtocol = "SHA" },
	}
	for name, mutate := range bad {
		c := validV3()
		mutate(&c)
		err := c.Validate()
		if !errors.Is(err, errInvalidConfig) {
			t.Errorf("%s: err = %v, want invalid config", name, err)
			continue
		}
		assertNoSecrets(t, err.Error())
	}
	long := validV3()
	long.Username = strings.Repeat("u", 32)
	if err := long.Validate(); err != nil {
		t.Errorf("32-octet user: %v", err)
	}
}

func TestConfigDefaults(t *testing.T) {
	var c Config
	if c.timeout() != DefaultTimeout || c.attempts() != 2 {
		t.Errorf("defaults: timeout %v attempts %d", c.timeout(), c.attempts())
	}
	c.Retries = -1
	if c.attempts() != 1 {
		t.Errorf("negative retries: %d attempts", c.attempts())
	}
	c.Retries = 3
	if c.attempts() != 4 {
		t.Errorf("3 retries: %d attempts", c.attempts())
	}
}

func TestConfigStringRedacts(t *testing.T) {
	c := validV3()
	c.Community = testCommunity
	for _, s := range []string{c.String(), fmt.Sprintf("%v", c), fmt.Sprintf("%+v", c), fmt.Sprintf("%#v", c), fmt.Sprint(struct{ C Config }{c})} {
		assertNoSecrets(t, s)
		if !strings.Contains(s, "pdu-reader") || !strings.Contains(s, "[REDACTED]") {
			t.Errorf("unexpected rendering %q", s)
		}
	}
}

// assertNoSecrets fails if s contains any of the test secrets.
func assertNoSecrets(t *testing.T, s string) {
	t.Helper()
	for _, secret := range []string{testCommunity, testAuthPass, testPrivPass} {
		if strings.Contains(s, secret) {
			t.Errorf("secret leaked in %q", s)
		}
	}
}
