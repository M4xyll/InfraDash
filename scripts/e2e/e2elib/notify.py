"""A signed webhook notification channel pointing at a local RecordingSink.

The sink and its channel are created once per run and shared by the
scenarios that assert on notifications (backups, monitoring, notifications).
"""

import hashlib
import hmac
import json

from .sinks import RecordingSink

SIGNING_SECRET = "e2e-webhook-signing-secret-0123456789"
EVENTS = ["asset.down", "asset.up", "asset.degraded", "monitor.down", "monitor.up", "agent.offline",
          "agent.online", "ddos.started", "ddos.ended", "storage.threshold", "backup.failed"]


def ensure_sink(ctx):
    """Return (sink, channel) creating them on first use."""
    if getattr(ctx, "sink", None):
        return ctx.sink, ctx.channel
    sink = RecordingSink()
    r = ctx.admin.post("/api/v1/notifications/channels", {
        "name": "e2e-webhook", "type": "webhook", "events": EVENTS, "enabled": True,
        "secrets": {"url": sink.url + "/hook", "signing_secret": SIGNING_SECRET},
    })
    ctx.rec.status(r, 201, "create webhook channel", fatal=True)
    ctx.sink, ctx.channel = sink, r.body
    ctx.on_cleanup(sink.stop)
    return sink, r.body


def signature_ok(req):
    want = "sha256=" + hmac.new(SIGNING_SECRET.encode(), req["body"], hashlib.sha256).hexdigest()
    got = {k.lower(): v for k, v in req["headers"].items()}.get("x-infradash-signature", "")
    return hmac.compare_digest(want, got)


def payload(req):
    try:
        return json.loads(req["body"])
    except ValueError:
        return {}


def _event_data(p, event):
    """Data of the `event` notifications carried by one payload: the payload
    itself, or the items of a burst summary (the server folds more than 10
    notifications within 10 s on one channel into one "summary")."""
    if p.get("event") == event:
        return [p.get("data") or {}]
    if p.get("event") == "summary":
        items = (p.get("data") or {}).get("items") or []
        return [it.get("data") or {} for it in items if it.get("event") == event]
    return []


def wait_event(sink, event, timeout, pred=None):
    """Wait for a delivered notification of type `event` (optionally matching
    pred(data)). Returns the request with "data" set to the matched data and
    "summarized" telling whether it arrived inside a burst summary."""
    found = {}

    def match(req):
        p = payload(req)
        for data in _event_data(p, event):
            if pred is None or pred(data):
                found.update(data=data, summarized=p.get("event") == "summary")
                return True
        return False
    req = sink.wait(match, timeout)
    return dict(req, **found) if req else None


def received(sink):
    """Event names delivered so far, oldest first (failure diagnostics)."""
    return [payload(r).get("event") for r in sink.snapshot()]
