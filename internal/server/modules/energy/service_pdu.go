package energy

import (
	"context"
	"fmt"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// pduToAPI renders a PDU (secret values are never returned).
func pduToAPI(r pduRecord, sec map[string]string, outlets []PDUOutlet) PDU {
	if outlets == nil {
		outlets = []PDUOutlet{}
	}
	return PDU{
		ID: r.ID, Name: r.Name, Location: locationRef(r.LocationID, r.LocationName),
		Host: r.Host, Port: r.Port, SNMPVersion: r.SNMPVersion, V3Username: r.V3Username,
		V3AuthProtocol: r.V3AuthProtocol, V3PrivProtocol: r.V3PrivProtocol, Profile: r.Profile,
		OIDTemplate: r.OIDTemplate, Multiplier: r.Multiplier, SecretFieldsSet: secretFieldsSet(sec),
		Outlets: outlets, Notes: r.Notes, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// openPDU decrypts the secrets of a PDU; an undecryptable value (key
// rotated, row tampered with) reads as no secret at all.
func (m *Module) openPDU(r pduRow) map[string]string {
	sec, err := open(m.box, pduAAD(r.ID), r.SecretsEnc)
	if err != nil {
		m.log.Warn("energy: cannot decrypt PDU secrets", "pdu_id", r.ID)
	}
	return sec
}

func (m *Module) listPDUs(ctx context.Context) ([]PDU, error) {
	recs, err := listPDURecords(ctx, m.pool)
	if err != nil {
		return nil, err
	}
	outlets, err := listPDUOutlets(ctx, m.pool, nil)
	if err != nil {
		return nil, err
	}
	out := make([]PDU, 0, len(recs))
	for _, r := range recs {
		out = append(out, pduToAPI(r, m.openPDU(r.pduRow), outlets[r.ID]))
	}
	return out, nil
}

func (m *Module) getPDU(ctx context.Context, id string) (PDU, error) {
	r, err := getPDU(ctx, m.pool, id, false)
	if err != nil {
		return PDU{}, err
	}
	outlets, err := listPDUOutlets(ctx, m.pool, []string{id})
	if err != nil {
		return PDU{}, err
	}
	return pduToAPI(r, m.openPDU(r.pduRow), outlets[id]), nil
}

// createPDU validates and stores a PDU.
func (m *Module) createPDU(ctx context.Context, in *pduRequest) (PDU, error) {
	v := httpx.NewValidator()
	if in.Name == nil {
		v.Add("name", "is required")
	}
	if in.Host == nil {
		v.Add("host", "is required")
	}
	if in.SNMPVersion == nil {
		v.Add("snmp_version", "is required")
	}
	if in.Profile == nil {
		v.Add("profile", "is required")
	}
	row := pduRow{ID: uuid.NewString(), Port: defaultSNMPPort, Multiplier: 1}
	in.apply(&row)
	sec := mergeSecrets(nil, in.Secrets)
	validatePDU(v, &row, in.Secrets, sec)
	if err := v.Err(); err != nil {
		return PDU{}, err
	}
	enc, err := seal(m.box, pduAAD(row.ID), sec)
	if err != nil {
		return PDU{}, err
	}
	row.SecretsEnc = enc
	if err := insertPDU(ctx, m.pool, &row); err != nil {
		return PDU{}, err
	}
	m.auditPDU(ctx, "energy.pdu.create", row, map[string]any{"secret_fields": secretFieldsSet(in.Secrets)})
	m.poller.reload()
	return m.getPDU(ctx, row.ID)
}

// updatePDU applies a partial update under a row lock. Changing the SNMP
// version starts from empty secrets (they do not carry over); changing the
// host or port requires the stored secrets again (checkRetarget).
func (m *Module) updatePDU(ctx context.Context, id string, in *pduRequest) (PDU, error) {
	var changed []string
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		cur, err := getPDU(ctx, tx, id, true)
		if err != nil {
			return err
		}
		row := cur.pduRow
		in.apply(&row)
		v := httpx.NewValidator()
		stored := m.openPDU(cur.pduRow)
		base := stored
		if row.SNMPVersion != cur.SNMPVersion {
			base = nil
		} else if row.target() != cur.target() {
			checkRetarget(v, "host", stored, in.Secrets)
		}
		sec := mergeSecrets(base, in.Secrets)
		validatePDU(v, &row, in.Secrets, sec)
		if err := v.Err(); err != nil {
			return err
		}
		if row.SecretsEnc, err = seal(m.box, pduAAD(row.ID), sec); err != nil {
			return err
		}
		changed = pduChanges(cur.pduRow, row)
		if len(in.Secrets) > 0 {
			changed = append(changed, "secrets")
		}
		return updatePDU(ctx, tx, &row)
	})
	if err != nil {
		return PDU{}, err
	}
	m.auditPDU(ctx, "energy.pdu.update", pduRow{ID: id}, map[string]any{"fields": changed})
	m.poller.reload()
	return m.getPDU(ctx, id)
}

// pduChanges lists the plain fields that differ (for the audit log).
func pduChanges(a, b pduRow) []string {
	out := []string{}
	add := func(name string, differ bool) {
		if differ {
			out = append(out, name)
		}
	}
	add("name", a.Name != b.Name)
	add("location_id", ptrString(a.LocationID) != ptrString(b.LocationID))
	add("host", a.Host != b.Host)
	add("port", a.Port != b.Port)
	add("snmp_version", a.SNMPVersion != b.SNMPVersion)
	add("v3_username", a.V3Username != b.V3Username)
	add("v3_auth_protocol", a.V3AuthProtocol != b.V3AuthProtocol)
	add("v3_priv_protocol", a.V3PrivProtocol != b.V3PrivProtocol)
	add("profile", a.Profile != b.Profile)
	add("oid_template", a.OIDTemplate != b.OIDTemplate)
	add("multiplier", a.Multiplier != b.Multiplier)
	add("notes", a.Notes != b.Notes)
	sort.Strings(out)
	return out
}

func ptrString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (m *Module) deletePDU(ctx context.Context, id string) error {
	r, err := getPDU(ctx, m.pool, id, false)
	if err != nil {
		return err
	}
	if err := deletePDU(ctx, m.pool, id); err != nil {
		return err
	}
	m.auditPDU(ctx, "energy.pdu.delete", r.pduRow, nil)
	m.poller.reload()
	return nil
}

// testPDU reads one outlet of a stored PDU, without recording anything.
func (m *Module) testPDU(ctx context.Context, id string, outlet int) (TestResult, error) {
	if outlet < 1 || outlet > maxOutletNumber {
		return TestResult{}, httpx.FieldError("outlet", fmt.Sprintf("must be between 1 and %d", maxOutletNumber))
	}
	r, err := getPDU(ctx, m.pool, id, false)
	if err != nil {
		return TestResult{}, err
	}
	target := pduTarget{row: r.pduRow, secrets: m.openPDU(r.pduRow)}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	watts, err := m.reader.readOutlets(ctx, target, []int{outlet})
	res := testResult(watts, err)
	m.audit.Log(ctx, audit.Entry{
		Action: "energy.pdu.test", TargetType: "energy_pdu", TargetID: id, Failed: !res.OK,
		Metadata: map[string]any{"name": r.Name, "outlet": outlet},
	})
	return res, nil
}

// testResult renders the outcome of a test reading.
func testResult(watts []float64, err error) TestResult {
	if err != nil {
		return TestResult{OK: false, Message: truncateError(err.Error())}
	}
	var total float64
	for _, w := range watts {
		total += w
	}
	w := round(total, wattsDecimals)
	return TestResult{OK: true, Message: fmt.Sprintf("Read %.1f W", w), Watts: &w}
}

// loadPDUTargets loads every PDU with its decrypted secrets (for the poller).
func (m *Module) loadPDUTargets(ctx context.Context) (map[string]pduTarget, error) {
	recs, err := listPDURecords(ctx, m.pool)
	if err != nil {
		return nil, err
	}
	out := make(map[string]pduTarget, len(recs))
	for _, r := range recs {
		out[r.ID] = pduTarget{row: r.pduRow, secrets: m.openPDU(r.pduRow)}
	}
	return out, nil
}

func (m *Module) auditPDU(ctx context.Context, action string, r pduRow, meta map[string]any) {
	if meta == nil {
		meta = map[string]any{}
	}
	if r.Name != "" {
		meta["name"] = r.Name
	}
	m.audit.Log(ctx, audit.Entry{Action: action, TargetType: "energy_pdu", TargetID: r.ID, Metadata: meta})
}
