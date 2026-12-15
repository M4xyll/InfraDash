package demo

import (
	"context"
	"crypto/rand"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/infradash/infradash/internal/installer/steps"
)

// state is the simulated host state shared by the runner and transport.
type state struct {
	cfg   Config
	fs    *demoFS
	paths steps.Paths
	clock *scaledClock

	mu       sync.Mutex
	failed   map[string]bool // FailOnce already triggered
	started  time.Time       // service start time (zero = stopped)
	starts   int             // number of service starts
	pveUser  bool
	pveToken bool
}

// failNow reports (once) whether the configured failure should trigger.
func (s *state) failNow(what string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.FailOnce != what || s.failed[what] {
		return false
	}
	if s.failed == nil {
		s.failed = map[string]bool{}
	}
	s.failed[what] = true
	return true
}

// runner emulates host tools and the agent CLI.
type runner struct{ st *state }

// LookPath implements steps.Runner: every tool "exists" on the demo host.
func (r *runner) LookPath(name string) (string, error) { return "/usr/bin/" + name, nil }

// Run implements steps.Runner.
func (r *runner) Run(ctx context.Context, c steps.Command) (steps.CmdResult, error) {
	h := handler{ctx: ctx, st: r.st, c: c}
	switch filepath.Base(c.Path) {
	case "getent":
		return h.fail(2, "")
	case "groupadd":
		return h.after(250*time.Millisecond, func() error { return r.st.appendLine(r.st.paths.Group, c.Args[len(c.Args)-1]+":x:991:") })
	case "useradd":
		return h.after(350*time.Millisecond, func() error {
			return r.st.appendLine(r.st.paths.Passwd, c.Args[len(c.Args)-1]+":x:991:991:InfraDash agent:/nonexistent:/usr/sbin/nologin")
		})
	case "usermod":
		return h.after(200*time.Millisecond, func() error { return r.st.addMember(c.Args[1], c.Args[2]) })
	case "gpasswd", "userdel", "groupdel":
		return h.after(150*time.Millisecond, nil)
	case "pveversion":
		return h.output(20*time.Millisecond, "pve-manager/8.3.2/3e76eec21c4a14a7 (running kernel: 6.8.12-5-pve)\n")
	case "pveum":
		return r.pveum(h)
	case "systemctl":
		return r.systemctl(h)
	case steps.BinaryName:
		return r.agent(h)
	}
	return h.fail(127, c.Path+": command not found")
}

func (r *runner) pveum(h handler) (steps.CmdResult, error) {
	args := strings.Join(h.c.Args, " ")
	st := r.st
	switch {
	case strings.HasPrefix(args, "user add"):
		st.mu.Lock()
		exists := st.pveUser
		st.pveUser = true
		st.mu.Unlock()
		if exists {
			return h.fail(255, "create user failed: user 'infradash@pve' already exists")
		}
		return h.output(450*time.Millisecond, "")
	case strings.HasPrefix(args, "aclmod"):
		return h.output(300*time.Millisecond, "")
	case strings.HasPrefix(args, "user token list"):
		st.mu.Lock()
		exists := st.pveToken
		st.mu.Unlock()
		if exists {
			return h.output(200*time.Millisecond, `[{"tokenid":"agent","privsep":0,"expire":0}]`)
		}
		return h.output(200*time.Millisecond, "[]")
	case strings.HasPrefix(args, "user token add"):
		st.mu.Lock()
		st.pveToken = true
		st.mu.Unlock()
		return h.output(650*time.Millisecond, fmt.Sprintf(
			`{"full-tokenid":"infradash@pve!agent","info":{"privsep":"0"},"value":"%s"}`, uuid()))
	case strings.HasPrefix(args, "user token remove"):
		st.mu.Lock()
		existed := st.pveToken
		st.pveToken = false
		st.mu.Unlock()
		if !existed {
			return h.fail(255, "no such token 'agent' for user 'infradash@pve'")
		}
		return h.output(300*time.Millisecond, "")
	}
	return h.output(100*time.Millisecond, "")
}

func (r *runner) systemctl(h handler) (steps.CmdResult, error) {
	st := r.st
	switch h.c.Args[0] {
	case "is-active":
		st.mu.Lock()
		active := !st.started.IsZero()
		// FailOnce "verify": the first start crash-loops after a moment.
		if active && st.cfg.FailOnce == "verify" && st.starts == 1 && st.clock.Now().Sub(st.started) > 1500*time.Millisecond {
			active = false
		}
		st.mu.Unlock()
		if active {
			return h.output(0, "")
		}
		return h.fail(3, "")
	case "daemon-reload":
		return h.output(400*time.Millisecond, "")
	case "enable":
		res, err := h.output(800*time.Millisecond,
			"Created symlink /etc/systemd/system/multi-user.target.wants/infradash-agent.service → /etc/systemd/system/infradash-agent.service.\n")
		st.mu.Lock()
		st.started = st.clock.Now()
		st.starts++
		st.mu.Unlock()
		return res, err
	case "stop", "disable":
		st.mu.Lock()
		st.started = time.Time{}
		st.mu.Unlock()
		return h.output(450*time.Millisecond, "")
	}
	return h.output(100*time.Millisecond, "")
}

func uuid() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// handler bundles helpers for one simulated command.
type handler struct {
	ctx context.Context
	st  *state
	c   steps.Command
}

func (h handler) sleep(d time.Duration) error {
	if d <= 0 {
		return h.ctx.Err()
	}
	t := time.NewTimer(h.st.scaled(d))
	defer t.Stop()
	select {
	case <-h.ctx.Done():
		return h.ctx.Err()
	case <-t.C:
		return nil
	}
}

func (h handler) output(d time.Duration, out string) (steps.CmdResult, error) {
	if err := h.sleep(d); err != nil {
		return steps.CmdResult{}, err
	}
	if h.c.OnLine != nil && out != "" && !strings.HasPrefix(strings.TrimSpace(out), "{") && !strings.HasPrefix(out, "[") {
		for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
			h.c.OnLine(line)
		}
	}
	return steps.CmdResult{Stdout: []byte(out)}, nil
}

func (h handler) after(d time.Duration, fn func() error) (steps.CmdResult, error) {
	if err := h.sleep(d); err != nil {
		return steps.CmdResult{}, err
	}
	if fn != nil {
		if err := fn(); err != nil {
			return steps.CmdResult{ExitCode: 1}, err
		}
	}
	return steps.CmdResult{}, nil
}

func (h handler) fail(code int, stderr string) (steps.CmdResult, error) {
	if err := h.sleep(80 * time.Millisecond); err != nil {
		return steps.CmdResult{}, err
	}
	if h.c.OnLine != nil && stderr != "" {
		h.c.OnLine(stderr)
	}
	return steps.CmdResult{ExitCode: code, Stderr: []byte(stderr)},
		&steps.ExitError{Command: h.c.Path, ExitCode: code, Stderr: stderr}
}

func (s *state) appendLine(file, line string) error {
	data, _ := s.fs.ReadFile(file)
	return s.fs.WriteFileAtomic(file, append(data, []byte(line+"\n")...), 0o644)
}

func (s *state) addMember(group, user string) error {
	data, err := s.fs.ReadFile(s.paths.Group)
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, group+":") {
			sep := ","
			if strings.HasSuffix(l, ":") {
				sep = ""
			}
			lines[i] = l + sep + user
		}
	}
	return s.fs.WriteFileAtomic(s.paths.Group, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}
