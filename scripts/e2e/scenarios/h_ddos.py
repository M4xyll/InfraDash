"""H. Integrations & anti-DDoS: type catalog, generic HTTP provider against a
local JSON server (sync → events active, then ended), signed webhook
(valid/invalid/stale), summary/timeline/IPs, Proxmox test against an
unreachable URL (clean error, no secret)."""

import datetime
import hashlib
import hmac
import json
import time

from e2elib import notify
from e2elib.sinks import JSONServer
from scenarios.f_monitoring import closed_port

WEBHOOK_SECRET = "e2e-ddos-webhook-secret-0123456789abcdef"
PVE_SECRET = "e2e-pve-token-secret-1234-5678-9abc"
HEADER_SECRET = "e2e-generic-api-key-zyxwvut"


def run(ctx):
    rec, c = ctx.rec, ctx.admin
    types = {t["type"]: t for t in c.get("/api/v1/integrations/types").body["items"]}
    rec.eq(sorted(types), sorted(["proxmox", "ddos_ovh", "ddos_generic_http", "ddos_webhook"]), "integration types")
    rec.ok(types.get("ddos_webhook", {}).get("supports_webhook") and types["ddos_generic_http"]["supports_sync"],
           "type capabilities")
    rec.ok(any(f["key"] == "token_secret" and f["secret"] for f in types["proxmox"]["fields"]),
           "proxmox token_secret is a secret field")
    _config_validation(ctx)
    _generic(ctx)
    _webhook(ctx)
    _summary(ctx)
    _proxmox(ctx)


def _config_validation(ctx):
    """Malformed provider configurations are rejected when saved (422 keyed
    by field), not only at the first test/sync; header values never echo."""
    rec, c = ctx.rec, ctx.admin
    cases = [
        ("ddos_webhook short signing secret", {"type": "ddos_webhook", "secrets": {"signing_secret": "x"}},
         "secrets.signing_secret"),
        ("ddos_generic_http malformed header line",
         {"type": "ddos_generic_http", "config": {"url": "https://api.example.net/a"},
          "secrets": {"headers": "e2e-leaky-header-value"}}, "secrets.headers"),
        ("ddos_generic_http bad items_path",
         {"type": "ddos_generic_http", "config": {"url": "https://api.example.net/a", "items_path": "a..b"}},
         "config.items_path"),
        ("ddos_generic_http credentials in URL",
         {"type": "ddos_generic_http", "config": {"url": "https://u:p@api.example.net/a"}}, "config.url"),
        ("ddos_ovh invalid ip_blocks",
         {"type": "ddos_ovh", "config": {"application_key": "k", "ip_blocks": ["not-a-cidr"]},
          "secrets": {"application_secret": "s", "consumer_key": "c"}}, "config.ip_blocks"),
    ]
    for label, body, field in cases:
        r = c.post("/api/v1/integrations", dict(body, name="e2e-invalid"))
        details = (r.body or {}).get("error", {}).get("details", {}) if isinstance(r.body, dict) else {}
        rec.ok(r.status == 422 and field in details, f"{label} → 422 on {field}", (r.status, details))
        rec.ok(b"e2e-leaky-header-value" not in r.raw, f"{label}: no header value echoed")
    # PATCH runs the same checks against the stored configuration.
    r = c.post("/api/v1/integrations", {"type": "ddos_webhook", "name": "e2e-webhook-patch",
                                        "secrets": {"signing_secret": "p" * 24}})
    rec.status(r, 201, "create webhook integration for PATCH validation", fatal=True)
    iid = r.body["id"]
    p = c.patch(f"/api/v1/integrations/{iid}", {"secrets": {"signing_secret": "short"}})
    rec.ok(p.status == 422 and "secrets.signing_secret" in p.body.get("error", {}).get("details", {}),
           "PATCH short signing secret → 422", p.status)
    rec.status(c.patch(f"/api/v1/integrations/{iid}", {"name": "e2e-webhook-patched"}), 200,
               "PATCH without touching secrets still valid")
    rec.status(c.delete(f"/api/v1/integrations/{iid}"), 204, "delete PATCH validation integration")


def _iso(dt):
    return dt.strftime("%Y-%m-%dT%H:%M:%SZ")


def _generic(ctx):
    rec, c = ctx.rec, ctx.admin
    now = datetime.datetime.now(datetime.timezone.utc)
    attacks = [
        {"ref": "atk-1", "target": "10.77.0.10", "state": "ONGOING", "begin": _iso(now - datetime.timedelta(minutes=5)),
         "kind": "UDP flood", "bps": 8_000_000_000, "pps": 1_200_000},
        {"ref": "atk-2", "target": "203.0.113.50", "state": "ongoing", "begin": int(now.timestamp()) - 60,
         "kind": "SYN flood", "bps": 1_000_000_000},
    ]
    srv = JSONServer({"result": {"attacks": attacks}})
    ctx.on_cleanup(srv.stop)
    r = c.post("/api/v1/integrations", {
        "type": "ddos_generic_http", "name": "e2e-generic", "sync_interval_seconds": 3600,
        "config": {"url": srv.url + "/attacks", "method": "GET", "items_path": "result.attacks", "id_field": "ref",
                   "ip_field": "target", "status_field": "state", "active_value": "ongoing",
                   "started_field": "begin", "ended_field": "end", "vector_field": "kind", "bps_field": "bps",
                   "pps_field": "pps"},
        "secrets": {"headers": f"X-Api-Key: {HEADER_SECRET}"}})
    rec.status(r, 201, "create ddos_generic_http integration", fatal=True)
    integ = r.body
    ctx.ids["ddos_generic"] = integ["id"]
    rec.ok(HEADER_SECRET not in r.raw.decode() and integ["secret_fields_set"] == ["headers"],
           "headers secret not returned")
    rec.eq(integ["webhook_url"], None, "no webhook_url for a polling type")
    s = c.post(f"/api/v1/integrations/{integ['id']}/sync")
    rec.ok(s.status == 200 and s.body["ok"], "sync ok", s)
    rec.ok(srv.hits and srv.hits[-1]["headers"].get("X-Api-Key") == HEADER_SECRET, "configured header sent")
    evs = c.get(f"/api/v1/ddos/events?integration_id={integ['id']}").body
    rec.eq((evs["total"], {e["status"] for e in evs["items"]}), (2, {"active"}), "two active events after sync")
    e1 = next((e for e in evs["items"] if e["external_id"] == "atk-1"), {})
    rec.eq((e1.get("ip"), e1.get("vector"), e1.get("peak_bps"), e1.get("peak_pps"), (e1.get("asset") or {}).get("id")),
           ("10.77.0.10", "UDP flood", 8_000_000_000, 1_200_000, ctx.ids.get("srv1")),
           "event mapped fields + asset resolved from IPAM")
    rec.ok(e1.get("duration_seconds", 0) >= 290 and e1.get("ended_at") is None, "active event duration", e1)
    one = c.get(f"/api/v1/ddos/events/{e1.get('id')}")
    rec.ok(one.status == 200 and one.body["integration"]["type"] == "ddos_generic_http", "GET /ddos/events/{id}")
    rec.eq(c.get("/api/v1/ddos/events?status=active&ip=10.77.0.0/24").body["total"], 1, "ip filter accepts a CIDR")
    rec.eq(c.get(f"/api/v1/ddos/events?asset_id={ctx.ids['srv1']}").body["total"], 1, "asset filter")
    ips = c.get(f"/api/v1/ddos/ips?integration_id={integ['id']}&under_attack=true").body
    rec.ok(ips["total"] == 2 and all(i["mitigation"] == "unknown" for i in ips["items"]),
           "protected IPs under attack", ips)
    got = c.get(f"/api/v1/integrations/{integ['id']}").body
    rec.ok(got["status"] == "ok" and got["last_sync_at"], "integration status ok after sync", got)
    if ctx.ws:
        rec.ok(ctx.ws.wait_event(lambda m: m["event"] == "ddos.event_started" and m["data"]["external_id"] == "atk-1",
                                 5), "WebSocket ddos.event_started")
    if getattr(ctx, "sink", None):
        got = notify.wait_event(ctx.sink, "ddos.started", 20, lambda d: d.get("external_id") == "atk-1")
        rec.ok(got and notify.signature_ok(got), "ddos.started notification delivered (signed)")
    # atk-1 ends explicitly, atk-2 disappears from the feed.
    attacks[0]["state"], attacks[0]["end"] = "finished", _iso(now)
    srv.set({"result": {"attacks": attacks[:1]}})
    rec.ok(c.post(f"/api/v1/integrations/{integ['id']}/sync").body.get("ok"), "second sync ok")
    evs = c.get(f"/api/v1/ddos/events?integration_id={integ['id']}").body["items"]
    rec.eq(sorted((e["external_id"], e["status"], e["ended_at"] is not None) for e in evs),
           [("atk-1", "ended", True), ("atk-2", "ended", True)], "events ended (explicitly and by disappearance)")
    rec.eq(c.get(f"/api/v1/ddos/ips?integration_id={integ['id']}&under_attack=true").body["total"], 0,
           "no IP under attack any more")
    if ctx.ws:
        rec.ok(ctx.ws.wait_event(lambda m: m["event"] == "ddos.event_ended", 5), "WebSocket ddos.event_ended")
    srv.set({"result": {"attacks": "not-a-list"}})
    bad = c.post(f"/api/v1/integrations/{integ['id']}/sync")
    rec.ok(bad.status == 200 and bad.body["ok"] is False, "malformed provider answer → ok=false", bad)
    st = c.get(f"/api/v1/integrations/{integ['id']}").body
    rec.ok(st["status"] == "error" and st["last_error"] and HEADER_SECRET not in st["last_error"],
           "integration error recorded without secrets", st)
    rec.eq(c.get(f"/api/v1/ddos/events?integration_id={integ['id']}&status=ended").body["total"], 2,
           "a failed sync does not touch events")


def _sign(ts, body, secret=WEBHOOK_SECRET):
    return "sha256=" + hmac.new(secret.encode(), ts.encode() + b"." + body, hashlib.sha256).hexdigest()


def _webhook(ctx):
    rec, c = ctx.rec, ctx.admin
    r = c.post("/api/v1/integrations", {"type": "ddos_webhook", "name": "e2e-webhook", "config": {},
                                        "secrets": {"signing_secret": WEBHOOK_SECRET}})
    rec.status(r, 201, "create ddos_webhook integration", fatal=True)
    iid = r.body["id"]
    rec.ok(r.body["webhook_url"] and r.body["webhook_url"].endswith(f"/api/hooks/ddos/{iid}"), "webhook_url", r.body)
    path = f"/api/hooks/ddos/{iid}"
    anon = ctx.client()
    body = json.dumps({"events": [{"id": "wh-1", "ip": "10.77.0.202", "status": "active", "vector": "DNS amp",
                                   "peak_bps": 2_000_000_000}]}).encode()
    ts = str(int(time.time()))
    hdr = {"Content-Type": "application/json", "X-InfraDash-Timestamp": ts}
    ok = anon.post(path, raw=body, headers={**hdr, "X-InfraDash-Signature": _sign(ts, body)})
    rec.ok(ok.status == 202 and ok.body == {"accepted": 1}, "signed webhook → 202 accepted", ok)
    st = c.get(f"/api/v1/integrations/{iid}").body
    rec.ok(st["status"] == "ok" and st["last_sync_at"], "a verified delivery marks the webhook integration ok", st)
    bad = anon.post(path, raw=body, headers={**hdr, "X-InfraDash-Signature": _sign(ts, body, "wrong-secret")})
    rec.eq(bad.status, 401, "invalid signature → 401")
    old = str(int(time.time()) - 3600)
    stale = anon.post(path, raw=body, headers={**hdr, "X-InfraDash-Timestamp": old,
                                               "X-InfraDash-Signature": _sign(old, body)})
    rec.eq(stale.status, 401, "stale timestamp → 401 (replay window)")
    nosig = anon.post(path, raw=body, headers=hdr)
    rec.eq(nosig.status, 401, "missing signature → 401")
    tampered = body.replace(b"10.77.0.202", b"10.77.0.203")
    rec.eq(anon.post(path, raw=tampered, headers={**hdr, "X-InfraDash-Signature": _sign(ts, body)}).status, 401,
           "tampered body → 401")
    rec.eq(anon.post(path, raw=body, headers={"Content-Type": "text/plain", "X-InfraDash-Timestamp": ts,
                                              "X-InfraDash-Signature": _sign(ts, body)}).status, 415,
           "wrong content type → 415")
    rec.status(anon.post("/api/hooks/ddos/00000000-0000-4000-8000-000000000000", raw=body,
                         headers={**hdr, "X-InfraDash-Signature": _sign(ts, body)}), (401, 404),
               "unknown integration refused")
    ev = c.get(f"/api/v1/ddos/events?integration_id={iid}").body["items"]
    rec.ok(len(ev) == 1 and ev[0]["status"] == "active" and ev[0]["asset"] and ev[0]["asset"]["id"] == ctx.ids["srv2"],
           "webhook event stored with its asset (IPAM owner)", ev)
    end = json.dumps({"events": [{"id": "wh-1", "ip": "10.77.0.202", "status": "ended"}]}).encode()
    ts2 = str(int(time.time()))
    r = anon.post(path, raw=end, headers={"Content-Type": "application/json", "X-InfraDash-Timestamp": ts2,
                                          "X-InfraDash-Signature": _sign(ts2, end)})
    rec.status(r, 202, "webhook ends the event")
    ev = c.get(f"/api/v1/ddos/events?integration_id={iid}").body["items"]
    rec.ok(ev and ev[0]["status"] == "ended" and ev[0]["ended_at"], "webhook event ended", ev)
    rec.eq(c.post(f"/api/v1/integrations/{iid}/sync").status, 409, "sync on a webhook type → 409")
    ctx.ids["ddos_webhook"] = iid


def _summary(ctx):
    rec, c = ctx.rec, ctx.admin
    s = c.get("/api/v1/ddos/summary").body
    rec.eq((s["active_attacks"], s["attacks_24h"], s["attacks_30d"], s["ips_under_attack"]), (0, 3, 3, 0),
           "ddos summary counters")
    rec.eq(s["max_peak_bps_30d"], 8_000_000_000, "max peak over 30 days")
    rec.ok(s["last_attack"] and s["last_attack"]["external_id"] in ("wh-1", "atk-1", "atk-2"), "last attack")
    rec.eq(len(s["timeline"]), 30, "timeline covers 30 days")
    today = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%d")
    rec.eq(next((d["attacks"] for d in s["timeline"] if d["day"] == today), None), 3, "timeline today")
    rec.ok({p["id"] for p in s["providers"]} >= {ctx.ids["ddos_generic"], ctx.ids["ddos_webhook"]}, "providers")
    rec.ok(s["protected_ips"] >= 3, "protected IPs counted", s["protected_ips"])


def _proxmox(ctx):
    rec, c = ctx.rec, ctx.admin
    url = f"https://127.0.0.1:{closed_port()}"
    bad = c.post("/api/v1/integrations", {"type": "proxmox", "name": "x", "config": {"base_url": url,
                                                                                    "token_id": "root@pam!x",
                                                                                    "verify_tls": False},
                                          "secrets": {"token_secret": PVE_SECRET}})
    rec.eq(bad.status, 422, "proxmox verify_tls=false without fingerprint → 422")
    r = c.post("/api/v1/integrations", {"type": "proxmox", "name": "e2e-pve-remote", "sync_interval_seconds": 3600,
                                        "config": {"base_url": url, "token_id": "infradash@pve!e2e",
                                                   "verify_tls": True},
                                        "secrets": {"token_secret": PVE_SECRET}})
    rec.status(r, 201, "create proxmox integration", fatal=True)
    rec.ok(PVE_SECRET not in r.raw.decode(), "proxmox token secret not returned")
    t = c.post(f"/api/v1/integrations/{r.body['id']}/test")
    rec.ok(t.status == 200 and t.body["ok"] is False and "details" in t.body, "test unreachable → ok=false", t)
    rec.ok(PVE_SECRET not in t.raw.decode() and "infradash@pve!e2e=" not in t.raw.decode(),
           "test error message has no secret", t.body.get("message"))
    rec.ok(len(t.body.get("message", "")) < 300 and "goroutine" not in t.raw.decode(), "clean error message")
    rec.eq(c.patch(f"/api/v1/integrations/{r.body['id']}", {"sync_interval_seconds": 5}).status, 422,
           "sync interval < 15 → 422")
    rec.status(c.delete(f"/api/v1/integrations/{r.body['id']}"), 204, "delete integration")
    rec.eq(c.post("/api/v1/integrations", {"type": "nope", "name": "x", "config": {}}).status, 422, "unknown type")
    ctx.secrets_to_hide = getattr(ctx, "secrets_to_hide", []) + [PVE_SECRET, HEADER_SECRET, WEBHOOK_SECRET]
