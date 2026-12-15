"""K. Realtime: WebSocket clients subscribed before the other scenarios run,
then assertions on what they received (events, payload shapes, permission
filtering)."""

from e2elib import ws as wslib

TOPICS = ("status", "inventory", "metrics", "ddos")


def start(ctx):
    rec = ctx.rec
    bad = ctx.admin.post("/api/v1/realtime/ticket")
    rec.status(bad, 200, "admin gets a realtime ticket")
    try:
        ws = wslib.WSClient(f"{ctx.base.replace('http', 'ws', 1)}/api/v1/realtime/ws?ticket={bad.body['ticket']}")
        ws.close()
        replay = wslib.WSClient(f"{ctx.base.replace('http', 'ws', 1)}/api/v1/realtime/ws?ticket={bad.body['ticket']}")
        replay.close()
        rec.ok(False, "a realtime ticket is single-use")
    except wslib.WSError as e:
        rec.ok("401" in str(e), "a realtime ticket is single-use", str(e))
    try:
        wslib.connect(ctx.admin, ctx.base, TOPICS, origin="http://evil.example")
        rec.ok(False, "cross-origin WebSocket refused")
    except wslib.WSError as e:
        rec.ok("403" in str(e), "cross-origin WebSocket refused", str(e))
    ctx.ws = wslib.connect(ctx.admin, ctx.base, TOPICS)
    # The limited account (assets:read only) asks for every topic; it must
    # only ever receive inventory/status events.
    ctx.ws_limited = wslib.connect(ctx.limited, ctx.base, TOPICS)
    ctx.ws.send_json({"type": "ping"})
    pong = _wait_type(ctx.ws, "pong", 5)
    rec.ok(pong, "ping answered with pong")


def _wait_type(ws, typ, timeout):
    import time

    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        with ws.lock:
            if any(m.get("type") == typ for m in ws.messages):
                return True
        time.sleep(0.1)
    return False


EXPECTED = [
    ("inventory", "asset.created", ("asset_id", "kind")),
    ("inventory", "asset.updated", ("asset_id", "kind")),
    ("inventory", "asset.deleted", ("asset_id", "kind")),
    ("status", "asset.status_changed", ("asset_id", "kind", "name", "from", "to", "reason")),
    ("status", "monitor.status_changed", ("monitor_id", "asset_id", "name", "from", "to", "error")),
    ("status", "agent.connection_changed", ("agent_id", "asset_id", "online")),
    ("metrics", "metrics.live", ("asset_id", "ts", "cpu_pct", "mem_used", "mem_total", "disk_used", "disk_total",
                                 "net_rx_bps", "net_tx_bps", "load1")),
    ("metrics", "bandwidth.total", ("ts", "rx_bps", "tx_bps", "capacity_mbps", "usage_pct")),
    ("ddos", "ddos.event_started", ("id", "integration", "external_id", "ip", "status", "started_at")),
    ("ddos", "ddos.event_ended", ("id", "integration", "external_id", "ip", "status", "ended_at")),
]


def finish(ctx):
    rec = ctx.rec
    if not ctx.ws:
        rec.ok(False, "realtime client was not started")
        return
    only = {s.strip().upper() for s in ctx.args.only.split(",") if s.strip()}
    for topic, event, keys in EXPECTED:
        if only and not _relevant(event, only):
            continue
        got = ctx.ws.events(event, topic)
        if not rec.ok(got, f"WebSocket received {topic}/{event}"):
            continue
        data = got[-1]["data"]
        missing = [k for k in keys if k not in data]
        rec.ok(not missing, f"{event} payload has {keys}", f"missing {missing} in {data}")
        rec.ok(got[-1].get("at"), f"{event} envelope has 'at'")
    online = [e["data"]["online"] for e in ctx.ws.events("agent.connection_changed")]
    if not only or "D" in only:
        rec.ok(True in online and False in online, "agent went online then offline over the WebSocket", online)
    lim_topics = {m.get("topic") for m in ctx.ws_limited.events()}
    rec.ok(lim_topics <= {"inventory", "status"}, "assets:read-only client only receives inventory/status",
           lim_topics)
    rec.ok("inventory" in lim_topics, "assets:read-only client receives inventory events", lim_topics)
    rec.ok(not ctx.ws.closed, "admin WebSocket still open at the end")


def _relevant(event, only):
    owners = {"asset.status": "F", "asset.": "A", "monitor.": "F", "agent.": "D", "metrics.": "D",
              "bandwidth.": "D", "ddos.": "H"}
    for prefix, letter in owners.items():
        if event.startswith(prefix):
            return letter in only
    return True
