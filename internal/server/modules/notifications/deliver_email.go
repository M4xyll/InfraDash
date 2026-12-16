package notifications

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

// SMTP delivery for email channels. Implicit TLS on 465, STARTTLS otherwise
// (mandatory: credentials and bodies must not cross a plaintext connection).
// Authentication happens only when a password is set.
const (
	smtpImplicitTLSPort = 465
	smtpTimeout         = 15 * time.Second
	smtpDefaultPort     = "587"
)

// deliverEmail sends msg over SMTP with up to attempts tries. The returned
// error, if any, is a *deliveryError.
func (s *sender) deliverEmail(ctx context.Context, ch *runtimeChannel, msg *Message, inst instanceInfo, attempts int) error {
	d, err := buildEmail(ch, msg, inst)
	if err != nil {
		return &deliveryError{msg: err.Error()}
	}
	var last *deliveryError
	for attempt := 1; attempt <= attempts; attempt++ {
		last = s.smtpAttempt(ctx, ch, d)
		if last == nil {
			return nil
		}
		if !last.retryable || attempt == attempts || ctx.Err() != nil {
			break
		}
		if err := s.sleep(ctx, s.backoff<<(attempt-1)); err != nil {
			break
		}
	}
	return last
}

// emailDelivery is one message ready to be sent.
type emailDelivery struct {
	host string // SMTP server host, safe to show in errors
	addr string // host:port
	from string
	to   []string
	msg  []byte
}

// buildEmail prepares the envelope and the message from the channel config.
func buildEmail(ch *runtimeChannel, msg *Message, inst instanceInfo) (*emailDelivery, error) {
	host := ch.configString(keySMTPHost)
	if host == "" {
		return nil, errMissingSecret
	}
	port := ch.configString(keySMTPPort)
	if port == "" {
		port = smtpDefaultPort
	}
	from := ch.configString(keyEmailFrom)
	to := splitEmailList(ch.configString(keyEmailTo))
	if from == "" || len(to) == 0 {
		return nil, errMissingSecret
	}
	return &emailDelivery{
		host: host,
		addr: net.JoinHostPort(host, port),
		from: from,
		to:   to,
		msg:  buildEmailMessage(from, to, msg, inst),
	}, nil
}

// buildEmailMessage renders the RFC 5322 headers and the text body.
func buildEmailMessage(from string, to []string, msg *Message, inst instanceInfo) []byte {
	var h strings.Builder
	fmt.Fprintf(&h, "From: InfraDash <%s>\r\n", from)
	fmt.Fprintf(&h, "To: %s\r\n", strings.Join(to, ", "))
	fmt.Fprintf(&h, "Subject: %s\r\n", mimeHeader(msg.HeadTitle()))
	fmt.Fprintf(&h, "Date: %s\r\n", msg.At.UTC().Format(time.RFC1123Z))
	fmt.Fprintf(&h, "MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n")
	return append([]byte(h.String()), formatEmail(msg, inst)...)
}

// mimeHeader encodes a subject with non-ASCII characters (emoji) as
// RFC 2047 B-encoding; ASCII subjects are sent as-is.
func mimeHeader(s string) string {
	needsEncoding := false
	for _, r := range s {
		if r > 126 || r < 32 {
			needsEncoding = true
			break
		}
	}
	if !needsEncoding {
		return strings.ReplaceAll(s, "\r\n", " ")
	}
	return mimeBEncode("UTF-8", s)
}

// mimeBEncode B-encodes a UTF-8 string per RFC 2047, in chunks small enough
// for the 75-character line limit.
func mimeBEncode(charset, s string) string {
	maxChunk := 75 - 8 - len(charset) // "=?UTF-8?B?" and "?=" minus charset
	raw := []byte(s)
	parts := make([]string, 0, len(raw)/maxChunk+1)
	for start := 0; start < len(raw); {
		end := min(start+maxChunk, len(raw))
		for end > start+1 && end < len(raw) && (raw[end]&0xC0) == 0x80 {
			end-- // never split a UTF-8 sequence
		}
		parts = append(parts, fmt.Sprintf("=?%s?B?%s?=", charset,
			base64.StdEncoding.EncodeToString(raw[start:end])))
		start = end
	}
	return strings.Join(parts, "\r\n ")
}

// smtpAttempt performs one delivery.
func (s *sender) smtpAttempt(ctx context.Context, ch *runtimeChannel, d *emailDelivery) *deliveryError {
	ctx, cancel := context.WithTimeout(ctx, smtpTimeout)
	defer cancel()
	conn, err := (&net.Dialer{Timeout: smtpTimeout}).DialContext(ctx, "tcp", d.addr)
	if err != nil {
		return smtpTransportError(d.host, err)
	}
	c, closeErr := smtpClient(ctx, conn, d.host, ch)
	if closeErr != nil {
		_ = conn.Close()
		return smtpTransportError(d.host, closeErr)
	}
	defer c.Close()
	if err := c.Mail(d.from); err != nil {
		return smtpCommandError(d.host, "MAIL FROM", err)
	}
	for _, rcpt := range d.to {
		if err := c.Rcpt(rcpt); err != nil {
			return smtpCommandError(d.host, "RCPT TO", err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return smtpCommandError(d.host, "DATA", err)
	}
	if _, err := w.Write(d.msg); err != nil {
		_ = w.Close()
		return smtpCommandError(d.host, "DATA", err)
	}
	if err := w.Close(); err != nil {
		return smtpCommandError(d.host, "DATA", err)
	}
	_ = c.Quit()
	return nil
}

// smtpClient wraps conn in a client, negotiating TLS: implicit on 465,
// STARTTLS otherwise (mandatory). It authenticates when a password is set.
func smtpClient(ctx context.Context, conn net.Conn, host string, ch *runtimeChannel) (*smtp.Client, error) {
	port := portOf(conn.RemoteAddr().String())
	if port == strconv.Itoa(smtpImplicitTLSPort) {
		tlsConn := tls.Client(conn, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			return nil, fmt.Errorf("TLS handshake with %s failed: %w", host, err)
		}
		conn = tlsConn
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return nil, err
	}
	if port != strconv.Itoa(smtpImplicitTLSPort) {
		ok, _ := c.Extension("STARTTLS")
		if !ok {
			_ = c.Close()
			return nil, errors.New(host + " does not offer STARTTLS: refusing to send mail in clear text; use port 465 (implicit TLS) or enable STARTTLS on the server")
		}
		if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			_ = c.Close()
			return nil, fmt.Errorf("STARTTLS with %s failed: %w", host, err)
		}
	}
	if pass := ch.Secrets[keySMTPPassword]; pass != "" {
		user := ch.configString(keySMTPUsername)
		auth := smtp.PlainAuth("", orFallback(user, fromLocalPart(ch)), pass, host)
		if ok, _ := c.Extension("AUTH"); ok {
			if err := c.Auth(auth); err != nil {
				_ = c.Close()
				return nil, errors.New("authentication with " + host + " failed: " + sanitizeSMTPError(err))
			}
		}
	}
	return c, nil
}

// fromLocalPart derives the AUTH username from the sender address when no
// username is configured (the common relay convention).
func fromLocalPart(ch *runtimeChannel) string {
	from := ch.configString(keyEmailFrom)
	if i := strings.IndexByte(from, '@'); i > 0 {
		return from[:i]
	}
	return from
}

// sanitizeSMTPError strips the server reply's raw bytes: replies can echo
// addresses or credentials typed by mistake.
func sanitizeSMTPError(err error) string {
	msg := err.Error()
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = msg[:i]
	}
	return truncate(strings.TrimSpace(msg), 120)
}

// smtpTransportError describes a failed connection or TLS negotiation
// without the URL (net.OpError embeds the address, which is fine here: the
// SMTP host is configuration, not a secret).
func smtpTransportError(host string, err error) *deliveryError {
	var netErr net.Error
	switch {
	case errors.As(err, &netErr) && netErr.Timeout():
		return &deliveryError{msg: "connection to " + host + " timed out after " + formatDuration(smtpTimeout), retryable: true}
	case errors.Is(err, context.DeadlineExceeded):
		return &deliveryError{msg: "connection to " + host + " timed out after " + formatDuration(smtpTimeout), retryable: true}
	case errors.Is(err, context.Canceled):
		return &deliveryError{msg: "connection to " + host + " was cancelled"}
	case strings.Contains(err.Error(), "first record does not look like a TLS handshake"):
		return &deliveryError{msg: host + " answered in clear text: use the implicit-TLS port (465) or STARTTLS", retryable: false}
	}
	return &deliveryError{msg: truncate("connection to "+host+" failed: "+err.Error(), maxErrorLength), retryable: true}
}

// smtpCommandError turns a rejected SMTP command into a delivery error.
// A 4xx reply is transient; anything else is a permanent rejection.
func smtpCommandError(host, command string, err error) *deliveryError {
	msg := truncate(command+" rejected by "+host+": "+sanitizeSMTPError(err), maxErrorLength)
	retryable := false
	var protoErr *textproto.Error
	if errors.As(err, &protoErr) && protoErr.Code >= 400 && protoErr.Code < 500 {
		retryable = true
	}
	return &deliveryError{msg: msg, retryable: retryable}
}

// portOf extracts the port from a host:port address.
func portOf(addr string) string {
	if _, p, err := net.SplitHostPort(addr); err == nil {
		return p
	}
	return ""
}
