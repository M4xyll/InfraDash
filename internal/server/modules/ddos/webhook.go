package ddos

import (
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/integrationsapi"
	"github.com/infradash/infradash/internal/server/ratelimit"
)

// maxWebhookBody bounds inbound webhook bodies.
const maxWebhookBody = 256 << 10

// webhookAccepted is the 202 response body.
type webhookAccepted struct {
	Accepted int `json:"accepted"`
}

// handleWebhook serves POST /api/hooks/ddos/{integration_id}. No auth
// middleware runs on root routes: the request is authenticated by its HMAC
// signature. Unknown, disabled or non-webhook integrations all answer the
// same bare 404 so the endpoint reveals nothing about other integrations.
func (m *Module) handleWebhook(w http.ResponseWriter, r *http.Request) error {
	if ok, wait := m.hooks.AllowOrRetry(ratelimit.ByClientIP(r)); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		return httpx.RateLimited()
	}
	id, err := uuid.Parse(chi.URLParam(r, "integration_id"))
	if err != nil {
		return httpx.NotFound("")
	}
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(strings.ToLower(ct), "application/json") {
		return httpx.NewError(http.StatusUnsupportedMediaType, httpx.CodeBadRequest, "Content-Type must be application/json")
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBody))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return httpx.NewError(http.StatusRequestEntityTooLarge, httpx.CodePayloadTooLarge, "Request body is too large")
		}
		return httpx.BadRequest("Could not read the request body")
	}

	ctx := r.Context()
	inst, err := integrationsapi.LoadInstance(ctx, m.db, m.secrets, id.String())
	if errors.Is(err, integrationsapi.ErrNotFound) {
		return httpx.NotFound("")
	}
	if err != nil {
		return err
	}
	if !inst.Enabled || inst.Type != TypeWebhook {
		return httpx.NotFound("")
	}
	actor := &audit.Actor{Type: "system", ID: inst.ID, Label: "ddos webhook: " + inst.Name}

	err = verifyWebhook(inst.Secret(webhookSecretKey), body,
		r.Header.Get(HeaderWebhookTimestamp), r.Header.Get(HeaderWebhookSignature), m.now())
	if err != nil {
		m.audit.Log(ctx, audit.Entry{
			Action: "ddos_event.ingest", TargetType: "integration", TargetID: inst.ID,
			Failed: true, Actor: actor, Metadata: map[string]any{"reason": err.Error()},
		})
		return httpx.Unauthorized("Invalid webhook signature")
	}

	payload, err := decodeWebhookPayload(body)
	if err != nil {
		return err
	}
	obs, err := payload.toObservations()
	if err != nil {
		return err
	}
	res, err := m.store.Apply(ctx, inst.ID, Batch{Events: obs, Protected: protectedFromEvents(obs), EndedIsFinal: true})
	if err != nil {
		return err
	}
	m.audit.Log(ctx, audit.Entry{
		Action: "ddos_event.ingest", TargetType: "integration", TargetID: inst.ID, Actor: actor,
		Metadata: map[string]any{
			"accepted": res.Accepted, "started": res.Started, "updated": res.Updated, "ended": res.Ended,
		},
	})
	if err := integrationsapi.RecordInboundDelivery(ctx, m.db, inst.ID); err != nil {
		// The events are stored: a stale status must not fail the delivery.
		m.log.WarnContext(ctx, "ddos: record webhook delivery failed", "integration_id", inst.ID, "err", err)
	}
	httpx.WriteJSON(w, http.StatusAccepted, webhookAccepted{Accepted: res.Accepted})
	return nil
}

// protectedFromEvents lists the attacked addresses as protected IPs of
// unknown mitigation (providers without an inventory of protected IPs).
func protectedFromEvents(obs []Observation) []ProtectedObservation {
	out := make([]ProtectedObservation, 0, len(obs))
	for _, o := range obs {
		out = append(out, ProtectedObservation{IP: o.IP, Mitigation: MitigationUnknown, UnderAttack: o.Active})
	}
	return out
}
