"""G. Notifications: a signed webhook channel pointing at a local sink gets
the test event and asset down/up events (HMAC verified); secrets are never
returned; validation and PATCH secret semantics."""

import urllib.parse

from e2elib import notify
from e2elib.check import wait_until
from e2elib.sinks import RecordingSink
from scenarios.f_monitoring import closed_port

CHANNEL_KEYS = {"id", "name", "type", "config", "secret_fields_set", "events", "enabled", "last_sent_at",
                "last_error", "created_at", "updated_at"}


def run(ctx):
    rec, c = ctx.rec, ctx.admin
    sink, ch = notify.ensure_sink(ctx)
    got = c.get(f"/api/v1/notifications/channels/{ch['id']}")
    rec.eq(set(got.body.keys()), CHANNEL_KEYS, "NotificationChannel has exactly the contract keys")
    rec.eq(sorted(got.body["secret_fields_set"]), ["signing_secret", "url"], "secret_fields_set names the secrets")
    for r in (got, c.get("/api/v1/notifications/channels")):
        rec.ok(notify.SIGNING_SECRET not in r.raw.decode() and sink.url not in r.raw.decode(),
               "channel secrets (URL, signing secret) never returned")

    t = c.post(f"/api/v1/notifications/channels/{ch['id']}/test")
    rec.ok(t.status == 200 and t.body["ok"] is True, "test endpoint delivers", t)
    req = notify.wait_event(sink, "test", 10)
    rec.ok(req, "sink received the test event")
    if req:
        rec.ok(notify.signature_ok(req), "test event HMAC signature verifies")
        hdrs = {k.lower(): v for k, v in req["headers"].items()}
        rec.eq(hdrs.get("x-infradash-event"), "test", "X-InfraDash-Event header")
        rec.ok(hdrs.get("content-type", "").startswith("application/json"), "JSON content type")
        p = notify.payload(req)
        rec.ok({"event", "data", "at", "instance"} <= set(p) and p["instance"]["name"] == "E2E",
               "webhook payload shape {event, data, at, instance}", p)
    if ctx.ids.get("mon_host"):
        deg = notify.wait_event(sink, "asset.degraded", 15, lambda d: d.get("asset_id") == ctx.ids["mon_host"])
        rec.ok(deg and notify.signature_ok(deg), "asset.degraded from scenario F was delivered and signed")
        md = notify.wait_event(sink, "monitor.down", 15, lambda d: d.get("monitor_id") == ctx.ids["failing_monitor"])
        rec.ok(md, "monitor.down from scenario F was delivered")
    _down_up(ctx, sink)
    _validation(ctx)
    _patch_secrets(ctx, ch)
    _failing_channel(ctx)
    _storage_threshold(ctx, sink)


def _down_up(ctx, sink):
    rec, c = ctx.rec, ctx.admin
    port = urllib.parse.urlsplit(ctx.base).port or 80
    a = c.post("/api/v1/assets", {"kind": "server", "name": "e2e-notify-host"}).body["id"]
    m = c.post("/api/v1/monitors", {"asset_id": a, "name": "e2e-notify-tcp", "type": "tcp", "target": "127.0.0.1",
                                    "port": closed_port(), "interval_seconds": 10, "timeout_ms": 1000,
                                    "failure_threshold": 1}).body
    down = notify.wait_event(sink, "asset.down", 40, lambda d: d.get("asset_id") == a)
    rec.ok(down, "asset.down notification delivered", notify.received(sink)[-20:])
    if down:
        rec.ok(notify.signature_ok(down), "asset.down HMAC verifies")
        d = down["data"]
        rec.ok(d.get("name") == "e2e-notify-host" and d.get("to") == "down" and d.get("kind") == "server",
               "asset.down data = AssetStatusChanged", d)
    c.patch(f"/api/v1/monitors/{m['id']}", {"port": port})
    c.post(f"/api/v1/monitors/{m['id']}/check")
    up = notify.wait_event(sink, "asset.up", 75, lambda d: d.get("asset_id") == a)
    rec.ok(up, "asset.up notification delivered (alone or in a burst summary)", notify.received(sink)[-20:])
    if up:
        rec.ok(notify.signature_ok(up), "asset.up HMAC verifies")
    ch = c.get(f"/api/v1/notifications/channels/{ctx.channel['id']}").body
    rec.ok(ch["last_sent_at"] and ch["last_error"] == "", "channel last_sent_at set, no error", ch)
    c.delete(f"/api/v1/monitors/{m['id']}")


def _validation(ctx):
    rec, c = ctx.rec, ctx.admin
    base = {"name": "x", "type": "webhook", "events": ["asset.down"]}
    cases = [
        ({**base, "secrets": {"url": "http://169.254.169.254/latest"}}, "metadata URL"),
        ({**base, "secrets": {"url": "http://[fe80::1]/x"}}, "link-local URL"),
        ({**base, "secrets": {"url": "ftp://example.com"}}, "non-http URL"),
        ({**base, "secrets": {}}, "missing url"),
        ({**base, "events": ["asset.exploded"], "secrets": {"url": "http://127.0.0.1:1/x"}}, "unknown event"),
        ({**base, "type": "pager", "secrets": {"url": "http://127.0.0.1:1/x"}}, "unknown type"),
        ({**base, "type": "discord", "secrets": {"webhook_url": "http://discord.com/api/webhooks/1/x"}},
         "discord over http"),
        ({**base, "type": "telegram", "config": {"chat_id": "x y"}, "secrets": {"bot_token": "1:a"}},
         "bad telegram chat_id"),
    ]
    for body, what in cases:
        rec.eq(c.post("/api/v1/notifications/channels", body).status, 422, f"channel rejects {what}")


def _patch_secrets(ctx, ch):
    rec, c = ctx.rec, ctx.admin
    tmp = RecordingSink()
    ctx.on_cleanup(tmp.stop)
    r = c.post("/api/v1/notifications/channels", {"name": "e2e-tmp", "type": "webhook", "events": ["asset.down"],
                                                  "secrets": {"url": tmp.url + "/a", "signing_secret": "s" * 32}})
    rec.status(r, 201, "create a second webhook channel")
    cid = r.body["id"]
    r = c.patch(f"/api/v1/notifications/channels/{cid}", {"name": "e2e-tmp2"})
    rec.eq(sorted(r.body.get("secret_fields_set", [])), ["signing_secret", "url"], "PATCH without secrets keeps them")
    r = c.patch(f"/api/v1/notifications/channels/{cid}", {"secrets": {"signing_secret": ""}})
    rec.eq(r.body.get("secret_fields_set"), ["url"], "PATCH secret '' clears it")
    c.post(f"/api/v1/notifications/channels/{cid}/test")
    req = tmp.wait(lambda q: True, 10)
    rec.ok(req and "x-infradash-signature" not in {k.lower() for k in req["headers"]},
           "unsigned channel sends no signature header")
    rec.status(c.delete(f"/api/v1/notifications/channels/{cid}"), 204, "delete channel")


def _failing_channel(ctx):
    rec, c = ctx.rec, ctx.admin
    url = f"http://127.0.0.1:{closed_port()}/secret-path-token-abc"
    r = c.post("/api/v1/notifications/channels", {"name": "e2e-dead", "type": "webhook", "events": ["asset.down"],
                                                  "secrets": {"url": url}})
    cid = r.body["id"]
    t = c.post(f"/api/v1/notifications/channels/{cid}/test")
    rec.ok(t.status == 200 and t.body["ok"] is False and "secret-path-token" not in t.body["message"],
           "failed test → 200 ok=false without leaking the URL", t)
    ch = wait_until(lambda: c.get(f"/api/v1/notifications/channels/{cid}").body["last_error"], 5)
    rec.ok(ch and "secret-path-token" not in ch, "last_error recorded without the URL", ch)
    codes = [c.post(f"/api/v1/notifications/channels/{cid}/test").status for _ in range(10)]
    rec.ok(429 in codes, "test endpoint rate limited (10/min)", codes)
    c.delete(f"/api/v1/notifications/channels/{cid}")


def _storage_threshold(ctx, sink):
    """The 90% pool of scenario C crosses alerts.storage_warn_pct (85): the
    storage watcher (60 s period) must notify once."""
    rec = ctx.rec
    if not ctx.ids.get("hot_pool"):
        return
    got = notify.wait_event(sink, "storage.threshold", 70, lambda d: d.get("pool_id") == ctx.ids["hot_pool"])
    rec.ok(got, "storage.threshold notification for the 90% pool")
    if got:
        rec.ok(got["data"].get("usage_pct") == 90, "storage.threshold usage_pct")
