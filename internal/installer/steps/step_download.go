package steps

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

const (
	maxChecksumsBytes = 1 << 20
	maxBinaryBytes    = 512 << 20
	downloadTimeout   = 10 * time.Minute
)

func downloadStep() Step {
	return Step{
		ID:     StepDownload,
		Title:  "Download & verify agent",
		Weight: 4,
		Describe: func(c *Context) string {
			return fmt.Sprintf("Download infradash-agent for linux/%s and verify its SHA-256 checksum", c.Env.Arch)
		},
		Run: runDownload,
	}
}

func downloadURL(base, arch, binary string) string {
	return base + protocol.PathDownload + "/linux/" + arch + "/" + binary
}

func checksumsURL(base string) string { return base + protocol.PathDownload + "/checksums.txt" }

func runDownload(ctx context.Context, c *Context) error {
	if err := c.requireHTTP(); err != nil {
		return err
	}
	c.Progress(0, "Fetching checksums.txt")
	sums, err := fetchChecksums(ctx, c)
	if err != nil {
		return err
	}
	name := ArtifactName("linux", c.Env.Arch, BinaryName)
	want, ok := sums[name]
	if !ok {
		return Hintf("The server does not publish this architecture; check INFRADASH_DIST_DIR on the server.",
			"checksums.txt has no entry for %s", name)
	}
	c.ExpectedSHA = want

	if same, _ := fileDigestEquals(c.Sys.FS, c.Paths.Binary, want); same {
		c.UpToDate = true
		c.Note("already up to date")
		c.Logf("installed binary already matches %s", shortDigest(want))
		return nil
	}

	path, err := downloadVerified(ctx, c, downloadURL(c.Options.ServerURL, c.Env.Arch, BinaryName), want)
	if err != nil {
		return err
	}
	c.DownloadPath = path
	c.Note("sha256 %s verified", shortDigest(want))
	return nil
}

func fetchChecksums(ctx context.Context, c *Context) (Checksums, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := httpGet(ctx, c, checksumsURL(c.Options.ServerURL))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxChecksumsBytes+1))
	if err != nil {
		return nil, networkError(c.Options.ServerURL, err)
	}
	if len(data) > maxChecksumsBytes {
		return nil, errors.New("checksums.txt is unexpectedly large")
	}
	return ParseChecksums(data)
}

// downloadVerified streams the binary to a temporary file next to the
// target (same filesystem, so the later rename is atomic), hashing on the
// fly, and deletes it unless the digest matches.
func downloadVerified(ctx context.Context, c *Context, url string, want [32]byte) (path string, err error) {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	dir := filepath.Dir(c.Paths.Binary)
	if err := c.Sys.FS.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	resp, err := httpGet(ctx, c, url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.ContentLength > maxBinaryBytes {
		return "", fmt.Errorf("agent binary is unexpectedly large (%d bytes)", resp.ContentLength)
	}

	tmp, err := c.Sys.FS.CreateTemp(dir, "."+BinaryName+".download-*")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = c.Sys.FS.Remove(tmp.Name())
		}
	}()

	hasher := sha256.New()
	body := newProgressReader(io.LimitReader(resp.Body, maxBinaryBytes+1), resp.ContentLength, c.Sys.Clock,
		func(t Transfer) {
			c.emit(StepProgress{ID: c.current, Fraction: t.Fraction(), Message: "Downloading " + BinaryName, Transfer: &t})
		})
	n, copyErr := io.Copy(io.MultiWriter(tmp, hasher), body)
	if copyErr == nil {
		copyErr = tmp.Sync()
	}
	if closeErr := tmp.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		return "", networkError(c.Options.ServerURL, copyErr)
	}
	if n > maxBinaryBytes {
		return "", errors.New("agent binary exceeds the maximum allowed size")
	}

	var got [32]byte
	copy(got[:], hasher.Sum(nil))
	if !DigestEqual(got, want) {
		return "", Hintf("The download was corrupted or tampered with. Nothing was installed. Retry; if it persists, check the binaries in the server's dist directory.",
			"checksum mismatch: expected %s, got %s", hex.EncodeToString(want[:]), hex.EncodeToString(got[:]))
	}
	c.Logf("downloaded %d bytes, sha256 %s ok", n, hex.EncodeToString(got[:]))
	return tmp.Name(), nil
}

func httpGet(ctx context.Context, c *Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, networkError(c.Options.ServerURL, err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, Hintf("Check that the server has agent binaries in its dist directory (INFRADASH_DIST_DIR).",
			"GET %s: %s", url, resp.Status)
	}
	return resp, nil
}

// fileDigestEquals hashes an existing file and compares it to want.
func fileDigestEquals(fsys FS, path string, want [32]byte) (bool, error) {
	f, err := fsys.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, maxBinaryBytes)); err != nil {
		return false, err
	}
	var got [32]byte
	copy(got[:], h.Sum(nil))
	return DigestEqual(got, want), nil
}

func shortDigest(d [32]byte) string { return hex.EncodeToString(d[:6]) + "…" }
