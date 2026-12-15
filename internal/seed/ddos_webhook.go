package seed

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// maxWebhookBatch is the server's limit of events per webhook request.
const maxWebhookBatch = 500

// WebhookSender posts signed attack notifications the way a scrubbing
// provider would. It uses its own HTTP client: the endpoint is public and
// must not receive the admin session cookie.
type WebhookSender struct {
	URL    string
	Secret string
	hc     *http.Client
	now    func() time.Time
}

// NewWebhookSender targets POST /api/hooks/ddos/{integrationID}.
func NewWebhookSender(base, integrationID, secret string) *WebhookSender {
	return &WebhookSender{URL: base + "/api/hooks/ddos/" + integrationID, Secret: secret,
		hc: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}}, now: time.Now}
}

// SignWebhook returns the X-InfraDash-Signature value for body sent at ts:
// sha256=<hex HMAC-SHA256(secret, ts + "." + body)> (docs/api.md).
func SignWebhook(secret string, ts int64, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(strconv.FormatInt(ts, 10) + "."))
	m.Write(body)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

// Send posts events in batches the endpoint accepts and returns how many
// were accepted. A 429 is retried once after Retry-After.
func (w *WebhookSender) Send(ctx context.Context, events []WebhookEvent) (int, error) {
	accepted := 0
	for start := 0; start < len(events); start += maxWebhookBatch {
		batch := events[start:min(start+maxWebhookBatch, len(events))]
		body, err := json.Marshal(map[string]any{"events": batch})
		if err != nil {
			return accepted, err
		}
		n, err := w.post(ctx, body)
		if err != nil {
			return accepted, err
		}
		accepted += n
	}
	return accepted, nil
}

func (w *WebhookSender) post(ctx context.Context, body []byte) (int, error) {
	for attempt := 1; ; attempt++ {
		ts := w.now().Unix()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(body))
		if err != nil {
			return 0, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "infradash-seed (demo scrubbing provider)")
		req.Header.Set("X-InfraDash-Timestamp", strconv.FormatInt(ts, 10))
		req.Header.Set("X-InfraDash-Signature", SignWebhook(w.Secret, ts, body))
		resp, err := w.hc.Do(req)
		if err != nil {
			return 0, fmt.Errorf("ddos webhook: %w", err)
		}
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests && attempt < 3 {
			if err := sleepCtx(ctx, retryAfter(resp.Header.Get("Retry-After"))); err != nil {
				return 0, err
			}
			continue
		}
		if resp.StatusCode != http.StatusAccepted {
			return 0, decodeAPIError(http.MethodPost, "/api/hooks/ddos/…", resp.StatusCode, data)
		}
		var out struct {
			Accepted int `json:"accepted"`
		}
		_ = json.Unmarshal(data, &out)
		return out.Accepted, nil
	}
}
