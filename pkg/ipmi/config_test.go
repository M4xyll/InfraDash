package ipmi

import (
	"strings"
	"testing"
	"time"
)

func TestValidate(t *testing.T) {
	ok := Config{Address: "10.0.0.5:623", Username: "admin", Password: "p"}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid config: %v", err)
	}
	for _, c := range []Config{
		{Address: "[fe80::1]:623", Username: strings.Repeat("u", 16), Password: strings.Repeat("p", 20), CipherSuite: 17},
		{Address: "bmc.example:1", CipherSuite: 3, Timeout: time.Minute, Retries: -5},
	} {
		if err := c.Validate(); err != nil {
			t.Errorf("%+v: %v", c, err)
		}
	}

	secret := "very-secret-password-too-long"
	bad := map[string]Config{
		"no port":       {Address: "10.0.0.5"},
		"empty host":    {Address: ":623"},
		"port zero":     {Address: "h:0"},
		"port range":    {Address: "h:70000"},
		"port name":     {Address: "h:ipmi"},
		"long user":     {Address: "h:623", Username: strings.Repeat("u", 17)},
		"nul user":      {Address: "h:623", Username: "ad\x00min"},
		"long password": {Address: "h:623", Password: secret},
		"suite":         {Address: "h:623", CipherSuite: 1},
		"neg timeout":   {Address: "h:623", Timeout: -time.Second},
		"huge timeout":  {Address: "h:623", Timeout: time.Hour},
		"retries":       {Address: "h:623", Retries: 11},
	}
	for name, c := range bad {
		err := c.Validate()
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("%s: error leaks the password", name)
		}
	}
}

func TestConfigDefaults(t *testing.T) {
	var c Config
	if c.timeout() != 2*time.Second || c.attempts() != 3 || c.dialer() == nil {
		t.Fatal("zero-value defaults")
	}
	c.Retries = -1
	if c.attempts() != 1 {
		t.Fatal("negative retries must mean a single attempt")
	}
	c.Retries, c.Timeout = 4, time.Second
	if c.attempts() != 5 || c.timeout() != time.Second {
		t.Fatal("explicit values")
	}
	if s := (Config{}).suites(); len(s) != 2 || s[0].id != 17 || s[1].id != 3 {
		t.Fatal("auto must try 17 then 3")
	}
	if s := (Config{CipherSuite: 3}).suites(); len(s) != 1 || s[0].id != 3 {
		t.Fatal("explicit suite 3")
	}
}
