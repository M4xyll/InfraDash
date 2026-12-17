package energy

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/M4xyll/InfraDash/pkg/ipmi"
	"github.com/M4xyll/InfraDash/pkg/proxmox"
	"github.com/M4xyll/InfraDash/pkg/redfish"
	"github.com/M4xyll/InfraDash/pkg/snmp"
)

// Timeouts of one reading.
const (
	readTimeout    = 25 * time.Second
	redfishTimeout = 15 * time.Second
	snmpTimeout    = 3 * time.Second
	ipmiTimeout    = 2 * time.Second
)

// pduTarget is a PDU with its decrypted secrets.
type pduTarget struct {
	row     pduRow
	secrets map[string]string
}

// reader turns a source into watts. It keeps a Redfish client per source
// (the client caches where the BMC exposes its reading).
type reader struct {
	dial func(ctx context.Context, network, address string) (net.Conn, error)

	mu      sync.Mutex
	redfish map[string]redfishEntry
}

type redfishEntry struct {
	version time.Time // updated_at of the source the client was built for
	client  *redfish.Client
}

func newReader() *reader {
	return &reader{dial: guardedDial, redfish: map[string]redfishEntry{}}
}

// readSource reads the current draw of a source. outlets and pdus are only
// used by "pdu" sources.
func (r *reader) readSource(ctx context.Context, s sourceRow, cfg sourceConfig, sec map[string]string,
	outlets []outletRow, pdus map[string]pduTarget) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	switch s.Type {
	case TypeManual:
		if cfg.manual == nil {
			return 0, errors.New("invalid manual source")
		}
		return cfg.manual.Watts, nil
	case TypeRedfish:
		return r.readRedfish(ctx, s, cfg.redfish, sec["password"])
	case TypeIPMI:
		return r.readIPMI(ctx, cfg.ipmi, sec["password"])
	case TypePDU:
		return r.readPDUSource(ctx, outlets, pdus)
	}
	return 0, fmt.Errorf("unknown source type %q", s.Type)
}

func (r *reader) readRedfish(ctx context.Context, s sourceRow, c *redfishConfig, password string) (float64, error) {
	if c == nil {
		return 0, errors.New("invalid Redfish source")
	}
	client, err := r.redfishClient(s, c, password)
	if err != nil {
		return 0, err
	}
	reading, err := client.ReadPower(ctx)
	if err != nil {
		return 0, describeTLSError(err)
	}
	return reading.Watts, nil
}

// redfishClient returns the cached client of a source, rebuilt whenever the
// source changed.
func (r *reader) redfishClient(s sourceRow, c *redfishConfig, password string) (*redfish.Client, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e, ok := r.redfish[s.AssetID]; ok && e.version.Equal(s.UpdatedAt) {
		return e.client, nil
	}
	hc, err := r.redfishHTTPClient(c)
	if err != nil {
		return nil, err
	}
	client, err := redfish.New(redfish.Config{
		BaseURL: c.URL, Username: c.Username, Password: password, ChassisID: c.ChassisID, HTTPClient: hc,
	})
	if err != nil {
		return nil, err
	}
	r.redfish[s.AssetID] = redfishEntry{version: s.UpdatedAt, client: client}
	return client, nil
}

// forget drops the cached state of sources that no longer exist.
func (r *reader) forget(keep map[string]bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id := range r.redfish {
		if !keep[id] {
			delete(r.redfish, id)
		}
	}
}

// redfishHTTPClient builds the HTTP client of a BMC: guarded dials, no
// proxy, no redirect (the password travels with every request), and either
// normal certificate verification or a pinned certificate.
func (r *reader) redfishHTTPClient(c *redfishConfig) (*http.Client, error) {
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if c.TLSFingerprintSHA256 != "" {
		pin, err := proxmox.ParseFingerprint(c.TLSFingerprintSHA256)
		if err != nil {
			return nil, err
		}
		// VerifyConnection runs on every handshake, resumed ones included,
		// even with InsecureSkipVerify (which only skips the CA chain).
		tlsCfg.InsecureSkipVerify = true //nolint:gosec // replaced by the pin check below
		tlsCfg.VerifyConnection = func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("the BMC presented no certificate")
			}
			got := sha256.Sum256(cs.PeerCertificates[0].Raw)
			if subtle.ConstantTimeCompare(got[:], pin) != 1 {
				return fmt.Errorf("TLS certificate fingerprint mismatch (the BMC presented %s)",
					proxmox.FormatFingerprint(got[:]))
			}
			return nil
		}
	}
	tr := &http.Transport{
		DialContext:           r.dial,
		TLSClientConfig:       tlsCfg,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: redfishTimeout,
		MaxIdleConns:          2,
		IdleConnTimeout:       90 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	return &http.Client{
		Transport: tr,
		Timeout:   redfishTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirects are not followed")
		},
	}, nil
}

// describeTLSError adds the certificate fingerprint to a verification
// failure, so the user can pin a BMC's self-signed certificate.
func describeTLSError(err error) error {
	var cve *tls.CertificateVerificationError
	if errors.As(err, &cve) && len(cve.UnverifiedCertificates) > 0 {
		return fmt.Errorf("%w (certificate fingerprint %s: pin it with tls_fingerprint_sha256 if you trust it)",
			err, proxmox.CertificateFingerprint(cve.UnverifiedCertificates[0]))
	}
	return err
}

func (r *reader) readIPMI(ctx context.Context, c *ipmiConfig, password string) (float64, error) {
	if c == nil {
		return 0, errors.New("invalid IPMI source")
	}
	reading, err := ipmi.GetPowerReading(ctx, ipmi.Config{
		Address:     net.JoinHostPort(c.Host, strconv.Itoa(c.Port)),
		Username:    c.Username,
		Password:    password,
		CipherSuite: c.CipherSuite,
		Privilege:   ipmiPrivileges[c.Privilege],
		Timeout:     ipmiTimeout,
		Dial:        r.dial,
	})
	if err != nil {
		return 0, err
	}
	return float64(reading.Current), nil
}

// readPDUSource sums the outlets feeding a server (several for dual PSUs,
// possibly on two PDUs). One SNMP request is made per PDU.
func (r *reader) readPDUSource(ctx context.Context, outlets []outletRow, pdus map[string]pduTarget) (float64, error) {
	if len(outlets) == 0 {
		return 0, errors.New("no PDU outlet is mapped to this server")
	}
	byPDU := map[string][]int{}
	order := []string{}
	for _, o := range outlets {
		if _, seen := byPDU[o.PDUID]; !seen {
			order = append(order, o.PDUID)
		}
		byPDU[o.PDUID] = append(byPDU[o.PDUID], o.Outlet)
	}
	var total float64
	for _, id := range order {
		p, ok := pdus[id]
		if !ok {
			return 0, errors.New("a mapped PDU no longer exists")
		}
		watts, err := r.readOutlets(ctx, p, byPDU[id])
		if err != nil {
			return 0, err
		}
		for _, w := range watts {
			total += w
		}
	}
	return total, nil
}

// readOutlets reads the active power of outlets of one PDU.
func (r *reader) readOutlets(ctx context.Context, p pduTarget, outlets []int) ([]float64, error) {
	oids := make([]string, len(outlets))
	for i, o := range outlets {
		oids[i] = outletOID(p.row.Profile, p.row.OIDTemplate, o)
	}
	vbs, err := snmp.Get(ctx, snmpConfig(p, r.dial), oids)
	if err != nil {
		return nil, fmt.Errorf("PDU %s: %w", p.row.Name, err)
	}
	out := make([]float64, len(outlets))
	for i, vb := range vbs {
		n, ok := vb.Number()
		if !ok {
			return nil, fmt.Errorf("PDU %s outlet %d: no power value at %s (check the profile and the outlet number)",
				p.row.Name, outlets[i], oids[i])
		}
		if w := n * p.row.Multiplier; w >= 0 {
			out[i] = w
		} else {
			return nil, fmt.Errorf("PDU %s outlet %d: negative power value", p.row.Name, outlets[i])
		}
	}
	return out, nil
}

// snmpConfig builds the SNMP settings of a PDU.
func snmpConfig(p pduTarget, dial func(context.Context, string, string) (net.Conn, error)) snmp.Config {
	cfg := snmp.Config{
		Address: net.JoinHostPort(p.row.Host, strconv.Itoa(p.row.Port)),
		Timeout: snmpTimeout,
		Retries: 1,
		Dial:    dial,
	}
	if p.row.SNMPVersion == "v3" {
		cfg.Version = snmp.V3
		cfg.Username = p.row.V3Username
		cfg.AuthProtocol = snmp.AuthProtocol(p.row.V3AuthProtocol)
		cfg.AuthPassword = p.secrets["auth_password"]
		cfg.PrivProtocol = snmp.PrivProtocol(p.row.V3PrivProtocol)
		cfg.PrivPassword = p.secrets["priv_password"]
	} else {
		cfg.Version = snmp.V2c
		cfg.Community = p.secrets["community"]
	}
	return cfg
}
