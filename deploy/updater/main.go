// Command updater is the optional sidecar behind InfraDash's in-app update
// button. It runs in its own container (the app image is distroless and never
// sees the Docker socket) and does exactly one thing: on an authenticated
// request, pin the requested image in the deploy/.env file and roll the
// infradash service with docker compose, streaming the command output back.
//
//	POST /v1/update    {"image": "ghcr.io/m4xyll/infradash:3.2.0"} → 202 {id}
//	GET  /v1/jobs/{id} → {id, image, status, log, started_at, finished_at, error}
//	GET  /healthz      → 200 (liveness, unauthenticated)
//
// Both /v1 endpoints require "Authorization: Bearer $UPDATER_TOKEN", shared
// with the app. Only images under IMAGE_PREFIX with a strict semver tag are
// accepted, one update runs at a time.
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	defaultListen   = ":8081"
	defaultDir      = "/deploy"
	defaultPrefix   = "ghcr.io/m4xyll/infradash"
	defaultService  = "infradash"
	pullTimeout     = 20 * time.Minute
	upTimeout       = 5 * time.Minute
	maxLogBytes     = 256 << 10 // per job
	maxJobsKept     = 5
	jobsPrefix      = "/v1/jobs/"
	updateTimeout   = 10 * time.Second
	fileWritePerm   = 0o600
	jobIDBytes      = 12
	maxRequestBytes = 4 << 10
)

// tagRE is the semver shape of a release tag, without the leading "v".
var tagRE = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$`)

// job is one update attempt. The API shape is jobSnapshot.
type job struct {
	ID         string
	Image      string
	Status     string // running | done | failed
	Log        []string
	Error      string
	StartedAt  time.Time
	FinishedAt *time.Time

	mu        sync.Mutex
	truncated bool
}

func (j *job) appendLog(lines ...string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, l := range lines {
		if j.truncated {
			return
		}
		if j.size()+len(l)+1 > maxLogBytes {
			j.truncated = true
			j.Log = append(j.Log, "… (output truncated)")
			return
		}
		j.Log = append(j.Log, l)
	}
}

func (j *job) size() int {
	n := 0
	for _, l := range j.Log {
		n += len(l) + 1
	}
	return n
}

// jobSnapshot is the API representation of a job.
type jobSnapshot struct {
	ID         string     `json:"id"`
	Image      string     `json:"image"`
	Status     string     `json:"status"`
	Log        []string   `json:"log"`
	Error      string     `json:"error,omitempty"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

func (j *job) snapshot() jobSnapshot {
	j.mu.Lock()
	defer j.mu.Unlock()
	return jobSnapshot{
		ID:         j.ID,
		Image:      j.Image,
		Status:     j.Status,
		Log:        append([]string(nil), j.Log...),
		Error:      j.Error,
		StartedAt:  j.StartedAt,
		FinishedAt: j.FinishedAt,
	}
}

// updater holds the configuration and the running job (at most one).
type updater struct {
	token    string
	dir      string
	prefix   string // image namespace, no trailing colon
	service  string
	files    []string // compose -f arguments, resolved once at startup
	mu       sync.Mutex
	running  *job
	finished []*job
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	u := &updater{
		token:   os.Getenv("UPDATER_TOKEN"),
		dir:     envOr("COMPOSE_DIR", defaultDir),
		prefix:  strings.TrimRight(envOr("IMAGE_PREFIX", defaultPrefix), ":"),
		service: envOr("SERVICE", defaultService),
	}
	if u.token == "" {
		slog.Error("UPDATER_TOKEN is required")
		os.Exit(1)
	}
	if len(u.token) < 16 {
		slog.Error("UPDATER_TOKEN must be at least 16 characters (openssl rand -hex 32)")
		os.Exit(1)
	}

	files, err := resolveComposeFiles(u.dir, os.Getenv("COMPOSE_FILES"))
	if err != nil {
		slog.Error("compose files", "err", err)
		os.Exit(1)
	}
	u.files = files
	if _, err := os.Stat(filepath.Join(u.dir, ".env")); err != nil {
		slog.Error("no .env in the deploy directory", "dir", u.dir)
		os.Exit(1)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("POST /v1/update", u.handleUpdate)
	mux.HandleFunc("GET /v1/jobs/{id}", u.handleJob)

	slog.Info("updater listening", "listen", envOr("LISTEN", defaultListen),
		"dir", u.dir, "prefix", u.prefix, "service", u.service, "files", strings.Join(u.files, " "))
	server := &http.Server{
		Addr:              envOr("LISTEN", defaultListen),
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := server.ListenAndServe(); err != nil {
		slog.Error("updater stopped", "err", err)
		os.Exit(1)
	}
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// resolveComposeFiles turns COMPOSE_FILES (space separated) into -f arguments,
// defaulting to docker-compose.yml plus any docker-compose.*.yml overrides.
func resolveComposeFiles(dir, raw string) ([]string, error) {
	if raw != "" {
		var files []string
		for _, f := range strings.Fields(raw) {
			if !safeName(f) {
				return nil, fmt.Errorf("invalid compose file name %q", f)
			}
			files = append(files, f)
		}
		return files, nil
	}
	entries, err := filepath.Glob(filepath.Join(dir, "docker-compose*.yml"))
	if err != nil || len(entries) == 0 {
		return nil, errors.New("no docker-compose*.yml found in the deploy directory")
	}
	files := make([]string, 0, len(entries))
	for _, e := range entries {
		files = append(files, filepath.Base(e))
	}
	return files, nil
}

// safeName rejects path separators and hidden files: compose file names stay
// inside the deploy directory.
func safeName(f string) bool {
	return f != "" && !strings.HasPrefix(f, ".") && !strings.ContainsAny(f, "/\\")
}

func (u *updater) auth(r *http.Request) bool {
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return ok && subtle.ConstantTimeCompare([]byte(got), []byte(u.token)) == 1
}

// handleUpdate starts an update job: 202 with the job id, 409 while one is
// already running, 422 for a rejected image.
func (u *updater) handleUpdate(w http.ResponseWriter, r *http.Request) {
	if !u.auth(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	if err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	var req struct {
		Image string `json:"image"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if err := u.validateImage(req.Image); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}

	u.mu.Lock()
	if u.running != nil {
		u.mu.Unlock()
		http.Error(w, "an update is already running", http.StatusConflict)
		return
	}
	j := &job{ID: newJobID(), Image: req.Image, Status: "running", StartedAt: time.Now().UTC()}
	u.running = j
	u.mu.Unlock()

	go u.run(j)
	writeJSON(w, http.StatusAccepted, map[string]string{"id": j.ID})
}

// validateImage pins the image to the configured namespace and a strict
// semver tag: this endpoint must never be able to run arbitrary images.
func (u *updater) validateImage(image string) error {
	allowed := u.prefix + ":"
	if !strings.HasPrefix(image, allowed) {
		return fmt.Errorf("image must be under %s", allowed)
	}
	tag := strings.TrimPrefix(image, allowed)
	if !tagRE.MatchString(tag) || len(image) > 200 {
		return fmt.Errorf("tag %q is not a release version", tag)
	}
	return nil
}

// run rewrites .env with the new image, then pulls and rolls the service.
// It runs in the background: the app container may be recreated mid-request.
func (u *updater) run(j *job) {
	fail := func(err error) {
		j.appendLog("update failed: " + err.Error())
		now := time.Now().UTC()
		j.mu.Lock()
		j.Status, j.Error, j.FinishedAt = "failed", err.Error(), &now
		j.mu.Unlock()
	}

	if err := u.pinImage(j); err != nil {
		fail(err)
		return
	}

	pull, cancelPull := u.composeCmd(j, pullTimeout, "pull", u.service)
	if err := runStep(j, pull); err != nil {
		cancelPull()
		fail(err)
		return
	}
	cancelPull()

	up, cancelUp := u.composeCmd(j, upTimeout, "up", "-d", u.service)
	if err := runStep(j, up); err != nil {
		cancelUp()
		fail(err)
		return
	}
	cancelUp()

	j.appendLog("update complete: the app container is restarting with " + j.Image)
	now := time.Now().UTC()
	j.mu.Lock()
	j.Status, j.FinishedAt = "done", &now
	j.mu.Unlock()

	// Archive only after the terminal state is visible to job readers.
	u.mu.Lock()
	u.running = nil
	u.finished = append(u.finished, j)
	if len(u.finished) > maxJobsKept {
		u.finished = u.finished[len(u.finished)-maxJobsKept:]
	}
	u.mu.Unlock()
}

// pinImage rewrites INFRADASH_IMAGE in deploy/.env (atomic replace).
func (u *updater) pinImage(j *job) error {
	path := filepath.Join(u.dir, ".env")
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var (
		b        strings.Builder
		replaced bool
	)
	for _, l := range strings.Split(strings.TrimRight(string(raw), "\n"), "\n") {
		if strings.HasPrefix(l, "INFRADASH_IMAGE=") {
			b.WriteString("INFRADASH_IMAGE=" + j.Image + "\n")
			replaced = true
		} else {
			b.WriteString(l + "\n")
		}
	}
	if !replaced {
		b.WriteString("INFRADASH_IMAGE=" + j.Image + "\n")
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), fileWritePerm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// composeCmd builds `docker compose -f … pull|up` with a per-step timeout.
func (u *updater) composeCmd(j *job, timeout time.Duration, args ...string) (*exec.Cmd, context.CancelFunc) {
	cctx, cancel := context.WithTimeout(context.Background(), timeout)
	full := []string{"compose"}
	for _, f := range u.files {
		full = append(full, "-f", f)
	}
	full = append(full, args...)
	cmd := exec.CommandContext(cctx, "docker", full...)
	cmd.Dir = u.dir
	cmd.Stdout = &logWriter{j: j}
	cmd.Stderr = &logWriter{j: j}
	return cmd, cancel
}

func runStep(j *job, cmd *exec.Cmd) error {
	j.appendLog("$ docker " + strings.Join(cmd.Args[1:], " "))
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker %s: %w", strings.Join(cmd.Args[1:], " "), err)
	}
	return nil
}

// logWriter pipes command output into the job log.
type logWriter struct {
	j *job
}

func (w *logWriter) Write(p []byte) (int, error) {
	for _, line := range strings.Split(strings.TrimRight(string(p), "\n"), "\n") {
		if line != "" {
			w.j.appendLog(line)
		}
	}
	return len(p), nil
}

// handleJob returns a job snapshot.
func (u *updater) handleJob(w http.ResponseWriter, r *http.Request) {
	if !u.auth(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	id := r.PathValue("id")
	u.mu.Lock()
	var found *job
	if u.running != nil && u.running.ID == id {
		found = u.running
	} else {
		for _, j := range u.finished {
			if j.ID == id {
				found = j
				break
			}
		}
	}
	u.mu.Unlock()
	if found == nil {
		http.Error(w, "unknown job", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, found.snapshot())
}

func newJobID() string {
	b := make([]byte, jobIDBytes)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
