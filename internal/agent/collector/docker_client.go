package collector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"time"
)

// Docker API limits.
const (
	dockerRequestTimeout = 5 * time.Second
	maxDockerListBytes   = 32 << 20 // 2000 containers with verbose port lists
	maxDockerStatsBytes  = 1 << 20
	maxDockerErrorBytes  = 4 << 10
)

// errDockerUnavailable is returned when the socket does not exist.
var errDockerUnavailable = errors.New("docker socket not found")

// dockerClient speaks the Docker Engine API over its unix socket with plain
// net/http (no SDK). The host part of request URLs is ignored by the dialer.
type dockerClient struct {
	socket string
	hc     *http.Client
}

func newDockerClient(socket string) *dockerClient {
	dialer := &net.Dialer{Timeout: 2 * time.Second}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socket)
		},
		MaxIdleConns:          4,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       30 * time.Second,
		ResponseHeaderTimeout: dockerRequestTimeout,
		DisableCompression:    true,
	}
	return &dockerClient{
		socket: socket,
		hc: &http.Client{
			Transport:     tr,
			Timeout:       dockerRequestTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// socketPresent reports whether the socket file exists (permission problems
// surface later as connection errors, which are real failures).
func (c *dockerClient) socketPresent() bool {
	info, err := os.Stat(c.socket)
	return err == nil && info.Mode()&os.ModeSocket != 0
}

// getJSON performs GET path?query and decodes the JSON answer into out,
// reading at most limit bytes.
func (c *dockerClient) getJSON(ctx context.Context, path string, query url.Values, limit int64, out any) error {
	u := url.URL{Scheme: "http", Host: "docker", Path: path, RawQuery: query.Encode()}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) && ue.Err != nil {
			err = ue.Err
		}
		return fmt.Errorf("docker GET %s: %w", path, err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, maxDockerErrorBytes))
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(msg, &body)
		return fmt.Errorf("docker GET %s: HTTP %d: %s", path, resp.StatusCode, sanitizeText(body.Message, 200))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return fmt.Errorf("docker GET %s: %w", path, err)
	}
	if int64(len(data)) > limit {
		return fmt.Errorf("docker GET %s: response larger than %d bytes", path, limit)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("docker GET %s: invalid JSON: %w", path, err)
	}
	return nil
}

// list returns every container, running or not.
func (c *dockerClient) list(ctx context.Context) ([]dockerContainer, error) {
	var out []dockerContainer
	err := c.getJSON(ctx, "/containers/json", url.Values{"all": {"1"}}, maxDockerListBytes, &out)
	return out, err
}

// stats returns a single stats sample without the daemon's 1 s pre-sample.
func (c *dockerClient) stats(ctx context.Context, id string) (*dockerStats, error) {
	if !validContainerID(id) {
		return nil, fmt.Errorf("docker: invalid container id")
	}
	var out dockerStats
	err := c.getJSON(ctx, "/containers/"+id+"/stats", url.Values{"stream": {"false"}, "one-shot": {"true"}}, maxDockerStatsBytes, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// version returns the engine version information.
func (c *dockerClient) version(ctx context.Context) (*dockerVersion, error) {
	var out dockerVersion
	if err := c.getJSON(ctx, "/version", nil, maxDockerStatsBytes, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *dockerClient) close() { c.hc.CloseIdleConnections() }

// validContainerID accepts the 64-hex full id (also used as the external
// reference), so a crafted id cannot alter the request path.
func validContainerID(id string) bool {
	if len(id) != 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !(c >= '0' && c <= '9') && !(c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
