package ddos

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Webhook signature headers (docs/api.md §8).
const (
	HeaderWebhookSignature = "X-InfraDash-Signature"
	HeaderWebhookTimestamp = "X-InfraDash-Timestamp"
	// webhookTolerance bounds clock skew and the replay window.
	webhookTolerance = 300 * time.Second
	signaturePrefix  = "sha256="
)

var (
	errMissingSignature = errors.New("missing signature or timestamp")
	errBadTimestamp     = errors.New("invalid timestamp")
	errStaleTimestamp   = errors.New("timestamp outside the accepted window")
	errBadSignature     = errors.New("signature mismatch")
)

// SignWebhook returns the X-InfraDash-Signature value of body sent at
// timestamp (unix seconds, as sent in X-InfraDash-Timestamp).
func SignWebhook(secret, timestamp string, body []byte) string {
	return signaturePrefix + hex.EncodeToString(webhookMAC(secret, timestamp, body))
}

func webhookMAC(secret, timestamp string, body []byte) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	return mac.Sum(nil)
}

// verifyWebhook checks the timestamp window then the HMAC in constant time.
// The timestamp is part of the signed message, so an old request cannot be
// replayed with a fresh timestamp.
func verifyWebhook(secret string, body []byte, timestamp, signature string, now time.Time) error {
	timestamp, signature = strings.TrimSpace(timestamp), strings.TrimSpace(signature)
	if secret == "" || timestamp == "" || signature == "" {
		return errMissingSignature
	}
	if len(timestamp) > 12 || strings.TrimLeft(timestamp, "0123456789") != "" {
		return errBadTimestamp
	}
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return errBadTimestamp
	}
	skew := now.Sub(time.Unix(ts, 0))
	if skew > webhookTolerance || skew < -webhookTolerance {
		return errStaleTimestamp
	}
	if len(signature) <= len(signaturePrefix) || !strings.EqualFold(signature[:len(signaturePrefix)], signaturePrefix) {
		return errBadSignature
	}
	got, err := hex.DecodeString(signature[len(signaturePrefix):])
	if err != nil || len(got) != sha256.Size {
		return errBadSignature
	}
	if !hmac.Equal(got, webhookMAC(secret, timestamp, body)) {
		return errBadSignature
	}
	return nil
}
