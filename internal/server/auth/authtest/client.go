package authtest

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/infradash/infradash/internal/server/auth"
)

// Client drives a handler like a browser (session cookie + CSRF header) or
// like an API client (bearer token).
type Client struct {
	T       testing.TB
	Handler http.Handler
	Cookie  string // session token
	CSRF    string
	Bearer  string
	IP      string
}

// Response is a recorded response.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// NewClient returns an anonymous client.
func NewClient(t testing.TB, h http.Handler) *Client { return &Client{T: t, Handler: h} }

// Do sends a request; body (if not nil) is JSON encoded. The session cookie
// is updated from Set-Cookie like a browser would.
func (c *Client) Do(method, path string, body any) *Response {
	c.T.Helper()
	var buf bytes.Buffer
	if body != nil {
		if raw, ok := body.(string); ok {
			buf.WriteString(raw)
		} else if err := json.NewEncoder(&buf).Encode(body); err != nil {
			c.T.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Cookie != "" {
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: c.Cookie})
	}
	if c.CSRF != "" {
		req.Header.Set(auth.CSRFHeaderName, c.CSRF)
	}
	if c.Bearer != "" {
		req.Header.Set("Authorization", "Bearer "+c.Bearer)
	}
	if c.IP != "" {
		req.Header.Set(ClientIPHeader, c.IP)
	}
	rec := httptest.NewRecorder()
	c.Handler.ServeHTTP(rec, req)
	res := rec.Result()
	defer res.Body.Close()
	for _, ck := range res.Cookies() {
		if ck.Name != auth.SessionCookieName {
			continue
		}
		if ck.MaxAge < 0 || ck.Value == "" {
			c.Cookie = ""
		} else {
			c.Cookie = ck.Value
		}
	}
	return &Response{Status: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
}

// JSON decodes the response body into v.
func (r *Response) JSON(t testing.TB, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("decode response %q: %v", r.Body, err)
	}
}

// ErrorCode returns error.code of an error response ("" otherwise).
func (r *Response) ErrorCode() string {
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(r.Body, &e)
	return e.Error.Code
}

// Expect fails the test when the status differs.
func (r *Response) Expect(t testing.TB, status int) *Response {
	t.Helper()
	if r.Status != status {
		t.Fatalf("expected HTTP %d, got %d: %s", status, r.Status, r.Body)
	}
	return r
}

// UseMe stores the CSRF token of a Me response for subsequent requests.
func (c *Client) UseMe(me *auth.Me) {
	if me != nil {
		c.CSRF = me.CSRFToken
	}
}
