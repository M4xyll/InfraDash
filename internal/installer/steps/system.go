package steps

import (
	"context"
	"io"
	"io/fs"
	"net/http"
	"os"
	"runtime"
	"time"
)

// FS is the filesystem seen by the engine. Every path is absolute and
// resolved against the implementation's root, so tests and demo mode can run
// the real steps inside a temporary directory.
type FS interface {
	Stat(name string) (fs.FileInfo, error)
	ReadFile(name string) ([]byte, error)
	Open(name string) (io.ReadCloser, error)
	// WriteFileAtomic writes data to a temporary file in the same directory,
	// fsyncs it, applies perm and renames it over name.
	WriteFileAtomic(name string, data []byte, perm fs.FileMode) error
	// CreateTemp creates a new file in dir (see os.CreateTemp). The returned
	// file's Name() is the absolute path as seen through this FS.
	CreateTemp(dir, pattern string) (TempFile, error)
	OpenAppend(name string, perm fs.FileMode) (io.WriteCloser, error)
	Rename(oldName, newName string) error
	Remove(name string) error
	RemoveAll(name string) error
	MkdirAll(name string, perm fs.FileMode) error
	Chmod(name string, perm fs.FileMode) error
	Chown(name string, uid, gid int) error
}

// TempFile is a file created by [FS.CreateTemp].
type TempFile interface {
	io.Writer
	Name() string
	Sync() error
	Close() error
}

// Command describes a child process. Arguments are passed as a list (never
// through a shell). Env entries are appended to a sanitized environment and
// are the only channel allowed for secrets: they are never logged.
type Command struct {
	Path string
	Args []string
	Env  []string
	// OnLine, when set, receives every stdout/stderr line as it is produced.
	OnLine func(line string)
}

// CmdResult is the captured output of a finished command.
type CmdResult struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

// Runner executes commands.
type Runner interface {
	// Run starts the command and waits for it. A non-zero exit status is
	// returned as *ExitError together with the captured output.
	Run(ctx context.Context, c Command) (CmdResult, error)
	// LookPath resolves a program name in PATH.
	LookPath(name string) (string, error)
}

// Clock abstracts time so polling and speed computations are testable.
type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

// System bundles every side-effecting dependency of the engine.
type System struct {
	FS     FS
	Runner Runner
	Clock  Clock
	// Transport, when non-nil, replaces the default TLS-pinning transport
	// (used by tests and demo mode).
	Transport http.RoundTripper
	EUID      func() int
	GOOS      string
	GOARCH    string
	Hostname  func() (string, error)
}

// NewOSSystem returns the production system rooted at "/".
func NewOSSystem() *System {
	return &System{
		FS:       OSFS{Root: "/"},
		Runner:   OSRunner{},
		Clock:    RealClock{},
		EUID:     os.Geteuid,
		GOOS:     runtime.GOOS,
		GOARCH:   runtime.GOARCH,
		Hostname: os.Hostname,
	}
}

// RealClock is the wall clock.
type RealClock struct{}

// Now returns time.Now().
func (RealClock) Now() time.Time { return time.Now() }

// After returns time.After(d).
func (RealClock) After(d time.Duration) <-chan time.Time { return time.After(d) }
