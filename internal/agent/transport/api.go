package transport

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// ServerVersion is the answer of GET /api/agent/v1/version.
type ServerVersion struct {
	Version         string `json:"version"`
	ProtocolVersion int    `json:"protocol_version"`
}

// Compatible reports whether the server speaks this agent's protocol version.
// The server accepts [MinSupportedVersion, Version] of its own build, which
// it does not publish, so only "server older than the agent" is detectable.
func (v *ServerVersion) Compatible() bool {
	return v.ProtocolVersion >= protocol.Version
}

// ServerVersion queries the public version endpoint (no credentials sent).
func (c *Client) ServerVersion(ctx context.Context) (*ServerVersion, error) {
	var out ServerVersion
	if err := c.do(ctx, request{method: http.MethodGet, path: PathVersion}, &out); err != nil {
		return nil, err
	}
	out.Version = sanitize(out.Version, 64)
	return &out, nil
}

// Enroll exchanges an enrollment token (in the body) for the agent secret.
// The enrollment token is never sent as a header.
func (c *Client) Enroll(ctx context.Context, req *protocol.EnrollRequest) (*protocol.EnrollResponse, error) {
	if req == nil {
		return nil, errors.New("transport: nil enroll request")
	}
	var out protocol.EnrollResponse
	if err := c.do(ctx, request{
		method: http.MethodPost, path: protocol.PathEnroll, body: req, maxBody: protocol.MaxReportBytes,
	}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Report sends a report with the agent token. A report whose JSON exceeds
// protocol.MaxReportBytes is refused locally with ErrPayloadTooLarge, exactly
// like a 413 from the server, so the caller's "resend without inventory" path
// covers both.
func (c *Client) Report(ctx context.Context, rep *protocol.Report) (*protocol.ReportResponse, error) {
	if rep == nil {
		return nil, errors.New("transport: nil report")
	}
	var out protocol.ReportResponse
	if err := c.do(ctx, request{
		method: http.MethodPost, path: protocol.PathReport, body: rep, auth: true, maxBody: protocol.MaxReportBytes,
	}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateCheck asks the server which agent build it distributes for goos/arch
// (GET /api/agent/v1/update, bearer agent token).
func (c *Client) UpdateCheck(ctx context.Context, goos, arch string) (*protocol.UpdateInfo, error) {
	var out protocol.UpdateInfo
	if err := c.do(ctx, request{
		method: http.MethodGet,
		path:   protocol.PathUpdate + "?os=" + url.QueryEscape(goos) + "&arch=" + url.QueryEscape(arch),
		auth:   true,
	}, &out); err != nil {
		return nil, err
	}
	out.Version = sanitize(out.Version, 64)
	return &out, nil
}
