package steps

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// maxCapturedOutput bounds how much of a child's stdout/stderr is kept.
const maxCapturedOutput = 1 << 20

// ExitError is returned by [Runner.Run] when a command exits non-zero.
type ExitError struct {
	Command  string
	ExitCode int
	Stderr   string
}

// Error implements error.
func (e *ExitError) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if i := strings.LastIndexByte(msg, '\n'); i >= 0 {
		msg = strings.TrimSpace(msg[i+1:])
	}
	if msg == "" {
		return fmt.Sprintf("%s exited with status %d", e.Command, e.ExitCode)
	}
	return fmt.Sprintf("%s exited with status %d: %s", e.Command, e.ExitCode, msg)
}

// OSRunner runs real processes with os/exec.
type OSRunner struct{}

// Run implements Runner.
func (OSRunner) Run(ctx context.Context, c Command) (CmdResult, error) {
	cmd := exec.CommandContext(ctx, c.Path, c.Args...)
	cmd.Env = append(sanitizedEnv(os.Environ()), c.Env...)
	cmd.WaitDelay = 3 * time.Second

	var stdout, stderr capBuffer
	lines := newLineSplitter(c.OnLine)
	cmd.Stdout = io.MultiWriter(&stdout, lines.writer())
	cmd.Stderr = io.MultiWriter(&stderr, lines.writer())

	err := cmd.Run()
	lines.flush()
	res := CmdResult{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	if err == nil {
		return res, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		res.ExitCode = exitErr.ExitCode()
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		return res, &ExitError{Command: c.Path, ExitCode: res.ExitCode, Stderr: string(res.Stderr)}
	}
	return res, err
}

// LookPath implements Runner.
func (OSRunner) LookPath(name string) (string, error) { return exec.LookPath(name) }

// sanitizedEnv drops variables that must never reach unrelated children
// (the installer may itself have received the token through the
// environment) and forces a stable locale so tool output stays parseable.
func sanitizedEnv(env []string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		switch key {
		case EnvEnrollToken, EnvProxmoxTokenSecret, "LC_ALL", "LANG", "LANGUAGE":
			continue
		}
		out = append(out, kv)
	}
	return append(out, "LC_ALL=C")
}

// capBuffer keeps at most maxCapturedOutput bytes.
type capBuffer struct{ buf bytes.Buffer }

func (b *capBuffer) Write(p []byte) (int, error) {
	if room := maxCapturedOutput - b.buf.Len(); room > 0 {
		if len(p) > room {
			b.buf.Write(p[:room])
		} else {
			b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *capBuffer) Bytes() []byte { return b.buf.Bytes() }

// lineSplitter forwards complete lines from both streams to a callback.
type lineSplitter struct {
	mu      sync.Mutex
	onLine  func(string)
	pending bytes.Buffer
}

func newLineSplitter(onLine func(string)) *lineSplitter { return &lineSplitter{onLine: onLine} }

func (l *lineSplitter) writer() io.Writer { return lineWriterFunc(l.write) }

func (l *lineSplitter) write(p []byte) (int, error) {
	if l.onLine == nil {
		return len(p), nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pending.Write(p)
	for {
		data := l.pending.Bytes()
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			break
		}
		line := string(bytes.TrimRight(data[:i], "\r"))
		l.pending.Next(i + 1)
		l.onLine(line)
	}
	if l.pending.Len() > maxCapturedOutput {
		l.pending.Reset()
	}
	return len(p), nil
}

func (l *lineSplitter) flush() {
	if l.onLine == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.pending.Len() > 0 {
		sc := bufio.NewScanner(&l.pending)
		for sc.Scan() {
			l.onLine(sc.Text())
		}
		l.pending.Reset()
	}
}

type lineWriterFunc func([]byte) (int, error)

func (f lineWriterFunc) Write(p []byte) (int, error) { return f(p) }
