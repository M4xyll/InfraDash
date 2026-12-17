package snmp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Interop test against a real net-snmp agent. It runs snmpd unprivileged on a
// free loopback port with a throwaway config and persistent directory.

const (
	sysUpTime   = "1.3.6.1.2.1.1.3.0"
	sysDescr    = "1.3.6.1.2.1.1.1.0"
	missingOID  = "1.3.6.1.2.1.1.99.0" // no such object in SNMPv2-MIB::system
	missingInst = "1.3.6.1.2.1.1.3.1"  // sysUpTime exists, instance .1 does not

	snmpdCommunity = "itest-community"
	snmpdSHAPass   = "itest-sha-auth"
	snmpdSHAPriv   = "itest-sha-priv"
	snmpd256Pass   = "itest-sha256-auth"
	snmpd256Priv   = "itest-sha256-priv"
	snmpdAuthOnly  = "itest-authonly"
)

type snmpdUser struct {
	name string
	cfg  Config
}

func TestNetSNMP(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test: skipped with -short")
	}
	snmpd, err := exec.LookPath("snmpd")
	if err != nil {
		t.Skip("snmpd not in PATH")
	}
	sha256 := netSNMPSupportsSHA256()
	addr := startSnmpd(t, snmpd, sha256)

	v2 := Config{Address: addr, Version: V2c, Community: snmpdCommunity, Timeout: time.Second}
	users := []snmpdUser{
		{"v2c", v2},
		{"v3 SHA+AES", Config{Address: addr, Version: V3, Username: "shauser", AuthProtocol: AuthSHA, AuthPassword: snmpdSHAPass, PrivProtocol: PrivAES, PrivPassword: snmpdSHAPriv, Timeout: time.Second}},
		{"v3 SHA authNoPriv", Config{Address: addr, Version: V3, Username: "authonly", AuthProtocol: AuthSHA, AuthPassword: snmpdAuthOnly, Timeout: time.Second}},
		{"v3 noAuthNoPriv", Config{Address: addr, Version: V3, Username: "noauthuser", Timeout: time.Second}},
	}
	if sha256 {
		users = append(users, snmpdUser{"v3 SHA-256+AES", Config{Address: addr, Version: V3, Username: "sha256user", AuthProtocol: AuthSHA256, AuthPassword: snmpd256Pass, PrivProtocol: PrivAES, PrivPassword: snmpd256Priv, Timeout: time.Second}})
	} else {
		t.Log("this net-snmp build has no SHA-256: SHA-256 sub-case skipped")
	}
	for _, u := range users {
		t.Run(u.name, func(t *testing.T) {
			vbs, err := Get(context.Background(), u.cfg, []string{sysUpTime, "." + sysDescr, missingOID, missingInst})
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			if vbs[0].OID != sysUpTime || vbs[0].Type != TimeTicks {
				t.Errorf("sysUpTime = %+v", vbs[0])
			}
			if n, ok := vbs[0].Number(); !ok || n <= 0 {
				t.Errorf("sysUpTime Number() = %v, %v", n, ok)
			}
			if d, ok := vbs[1].Value.([]byte); vbs[1].OID != sysDescr || vbs[1].Type != OctetString || !ok || len(d) == 0 {
				t.Errorf("sysDescr = %+v", vbs[1])
			}
			if vbs[2].Type != NoSuchObject || vbs[2].Value != nil {
				t.Errorf("missing object = %+v", vbs[2])
			}
			if vbs[3].Type != NoSuchInstance && vbs[3].Type != NoSuchObject {
				t.Errorf("missing instance = %+v", vbs[3])
			}
		})
	}

	failures := map[string]struct {
		mutate func(*Config)
		base   Config
		want   error
		name   string // report name expected in the message
	}{
		"wrong auth password": {func(c *Config) { c.AuthPassword = "wrong-" + snmpdSHAPass }, users[1].cfg, ErrAuthentication, "usmStatsWrongDigests"},
		"unknown user":        {func(c *Config) { c.Username = "nobody" }, users[1].cfg, ErrAuthentication, "usmStatsUnknownUserNames"},
		"priv on authNoPriv user": {func(c *Config) {
			c.PrivProtocol, c.PrivPassword = PrivAES, "itest-whatever"
		}, users[2].cfg, ErrAuthentication, "usmStatsUnsupportedSecLevels"},
		"wrong community": {func(c *Config) { c.Community = "wrong-" + snmpdCommunity }, v2, ErrTimeout, ""},
	}
	for name, tc := range failures {
		t.Run(name, func(t *testing.T) {
			cfg := tc.base
			tc.mutate(&cfg)
			cfg.Timeout, cfg.Retries = 400*time.Millisecond, -1
			_, err := Get(context.Background(), cfg, []string{sysUpTime})
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), tc.name) {
				t.Fatalf("err = %v, want %v %s", err, tc.want, tc.name)
			}
			assertNoSnmpdSecrets(t, err.Error())
		})
	}

	// net-snmp cannot tell a wrong privacy key from garbage: the decrypted
	// ScopedPDU fails to parse and the message is dropped without a report.
	t.Run("wrong priv password", func(t *testing.T) {
		cfg := users[1].cfg
		cfg.PrivPassword = "wrong-" + snmpdSHAPriv
		cfg.Timeout, cfg.Retries = 400*time.Millisecond, -1
		_, err := Get(context.Background(), cfg, []string{sysUpTime})
		if !errors.Is(err, ErrTimeout) && !errors.Is(err, ErrAuthentication) {
			t.Fatalf("err = %v", err)
		}
		t.Logf("wrong priv password -> %v", err)
		assertNoSnmpdSecrets(t, err.Error())
	})

	// net-snmp puts its clock in the discovery report, so a normal Get never
	// needs the usmStatsNotInTimeWindows resync. Skew the learned clock to
	// check the agent's authenticated report passes our HMAC check and the
	// single resync succeeds.
	t.Run("clock resync", func(t *testing.T) {
		for _, u := range users[1:] {
			if !u.cfg.usesAuth() {
				continue
			}
			conn, err := net.Dial("udp", addr)
			if err != nil {
				t.Fatal(err)
			}
			cc := &countingConn{Conn: conn}
			tr := &transport{ctx: context.Background(), conn: cc, cfg: u.cfg, buf: make([]byte, maxDatagram)}
			st, err := tr.discover()
			if err != nil {
				t.Fatalf("%s: discover: %v", u.name, err)
			}
			st.time += 100000 // far outside the 150 s window
			arcs, canon, _ := parseRequest([]string{sysUpTime})
			vbs, err := tr.getV3With(st, arcs, canon)
			_ = conn.Close()
			if err != nil || vbs[0].Type != TimeTicks {
				t.Fatalf("%s: %v", u.name, err)
			}
			if cc.writes != 3 {
				t.Errorf("%s: %d datagrams sent, want discovery + rejected + resynced", u.name, cc.writes)
			}
		}
	})

	// The authNoPriv user's VACM entry requires auth: at noAuthNoPriv the
	// agent answers, but with an error-status.
	t.Run("access denied by VACM", func(t *testing.T) {
		cfg := users[2].cfg
		cfg.AuthProtocol, cfg.AuthPassword = AuthNone, ""
		_, err := Get(context.Background(), cfg, []string{sysUpTime})
		var re *ResponseError
		if !errors.As(err, &re) || re.Status != 16 {
			t.Fatalf("err = %v, want authorizationError", err)
		}
	})
}

func assertNoSnmpdSecrets(t *testing.T, s string) {
	t.Helper()
	for _, secret := range []string{snmpdCommunity, snmpdSHAPass, snmpdSHAPriv, snmpd256Pass, snmpd256Priv, snmpdAuthOnly} {
		if strings.Contains(s, secret) {
			t.Errorf("secret leaked in %q", s)
		}
	}
}

// netSNMPSupportsSHA256 asks the net-snmp client tools which auth protocols
// the library was built with (5.8+ normally has SHA-256).
func netSNMPSupportsSHA256() bool {
	snmpget, err := exec.LookPath("snmpget")
	if err != nil {
		return false
	}
	out, _ := exec.Command(snmpget, "-h").CombinedOutput() // exits non-zero after printing usage
	return bytes.Contains(out, []byte("SHA-256"))
}

func startSnmpd(t *testing.T, snmpd string, sha256 bool) string {
	t.Helper()
	dir := t.TempDir()
	persist := filepath.Join(dir, "persist")
	if err := os.Mkdir(persist, 0o700); err != nil {
		t.Fatal(err)
	}
	conf := fmt.Sprintf(`rocommunity %s 127.0.0.1
createUser shauser SHA "%s" AES "%s"
createUser authonly SHA "%s"
createUser noauthuser
rouser shauser priv
rouser authonly auth
rouser noauthuser noauth
`, snmpdCommunity, snmpdSHAPass, snmpdSHAPriv, snmpdAuthOnly)
	if sha256 {
		conf += fmt.Sprintf("createUser sha256user SHA-256 \"%s\" AES \"%s\"\nrouser sha256user priv\n", snmpd256Pass, snmpd256Priv)
	}
	confPath := filepath.Join(dir, "snmpd.conf")
	if err := os.WriteFile(confPath, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	addr := fmt.Sprintf("127.0.0.1:%d", freeUDPPort(t))

	var logs bytes.Buffer
	cmd := exec.Command(snmpd, "-f", "-Lo", "-C", "-c", confPath, "-p", filepath.Join(dir, "snmpd.pid"), "udp:"+addr)
	// -C ignores the system config; the persistent dir (engine ID, boots,
	// localized user keys) and HOME stay inside the temp dir.
	cmd.Env = append(os.Environ(), "SNMP_PERSISTENT_DIR="+persist, "HOME="+dir)
	cmd.Stdout, cmd.Stderr = &logs, &logs
	if err := cmd.Start(); err != nil {
		t.Fatalf("start snmpd: %v", err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	// Registered after t.TempDir, so it runs first: the process is gone
	// before its directory is removed.
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-exited
		if t.Failed() {
			t.Logf("snmpd output:\n%s", logs.String())
		}
	})

	probe := Config{Address: addr, Version: V2c, Community: snmpdCommunity, Timeout: 200 * time.Millisecond, Retries: -1}
	deadline := time.Now().Add(15 * time.Second)
	for {
		select {
		case <-exited:
			t.Fatal("snmpd exited during startup")
		default:
		}
		if _, err := Get(context.Background(), probe, []string{sysUpTime}); err == nil {
			return addr
		} else if time.Now().After(deadline) {
			t.Fatalf("snmpd not ready: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// countingConn counts datagrams sent (used from a single goroutine).
type countingConn struct {
	net.Conn
	writes int
}

func (c *countingConn) Write(b []byte) (int, error) {
	c.writes++
	return c.Conn.Write(b)
}

func freeUDPPort(t *testing.T) int {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	return pc.LocalAddr().(*net.UDPAddr).Port
}
