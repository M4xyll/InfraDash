"""F. Monitoring: ICMP/TCP/HTTP monitors against local targets, a failing
monitor going down after its threshold (asset degraded, then down),
check-now, results/uptime, SSRF targets rejected, status summary/events."""

import socket
import time
import urllib.parse

from e2elib.check import wait_until

MONITOR_KEYS = {"id", "asset", "name", "type", "target", "port", "interval_seconds", "timeout_ms", "failure_threshold",
                "http_method", "expected_status", "http_keyword", "verify_tls", "enabled", "status",
                "consecutive_failures", "last_checked_at", "last_latency_ms", "last_error", "status_changed_at",
                "uptime_24h", "uptime_7d", "created_at", "updated_at"}


def closed_port():
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    return port


def run(ctx):
    rec, c = ctx.rec, ctx.admin
    port = urllib.parse.urlsplit(ctx.base).port or 80
    host = c.post("/api/v1/assets", {"kind": "server", "name": "e2e-mon-host"}).body["id"]
    lone = c.post("/api/v1/assets", {"kind": "server", "name": "e2e-mon-lone"}).body["id"]
    ctx.ids.update(mon_host=host, mon_lone=lone)
    _validation(ctx, host)

    icmp = _create(ctx, {"asset_id": host, "name": "e2e-ping", "type": "icmp", "target": "127.0.0.1",
                         "interval_seconds": 10, "timeout_ms": 2000, "failure_threshold": 1, "port": 80})
    rec.eq(icmp["port"], None, "port dropped for icmp")
    tcp = _create(ctx, {"asset_id": host, "name": "e2e-tcp", "type": "tcp", "target": "127.0.0.1", "port": port,
                        "interval_seconds": 10, "timeout_ms": 2000})
    http = _create(ctx, {"asset_id": host, "name": "e2e-http", "type": "http",
                         "target": f"{ctx.base}/healthz", "expected_status": "200-204", "http_keyword": "ok",
                         "http_method": "GET", "interval_seconds": 10, "timeout_ms": 3000})
    rec.eq(set(http.keys()), MONITOR_KEYS, "Monitor has exactly the contract keys")
    bad_kw = _create(ctx, {"name": "e2e-http-keyword-miss", "type": "http", "target": f"{ctx.base}/healthz",
                           "http_keyword": "definitely-not-there", "interval_seconds": 60, "timeout_ms": 3000})

    for m, what in ((tcp, "tcp"), (http, "http")):
        r = c.post(f"/api/v1/monitors/{m['id']}/check")
        rec.ok(r.status == 200 and r.body["ok"] is True and r.body["latency_ms"] is not None,
               f"check-now {what} ok", r)
    r = c.post(f"/api/v1/monitors/{tcp['id']}/check")
    rec.eq(r.status, 429, "check-now rate limited (1 per 5 s per monitor)")
    r = c.post(f"/api/v1/monitors/{icmp['id']}/check")
    if r.status == 200 and r.body["ok"]:
        rec.ok(True, "check-now icmp 127.0.0.1 ok")
    else:
        rec.note(f"ICMP check failed here ({r.raw[:200]!r}): unprivileged ping needs "
                 "net.ipv4.ping_group_range to include the server's GID, or CAP_NET_RAW")
        ctx.icmp_unavailable = True
    r = c.post(f"/api/v1/monitors/{bad_kw['id']}/check")
    rec.ok(r.status == 200 and r.body["ok"] is False and "keyword" in r.body["error"].lower(),
           "http keyword missing → failed check with a clear error", r)

    up = wait_until(lambda: c.get(f"/api/v1/assets/{host}").body["status"] == "up", 30, 1)
    rec.ok(up, "asset with passing monitors is up")
    fail = _create(ctx, {"asset_id": host, "name": "e2e-closed-port", "type": "tcp", "target": "127.0.0.1",
                         "port": closed_port(), "interval_seconds": 10, "timeout_ms": 1000, "failure_threshold": 2})
    ctx.ids["failing_monitor"] = fail["id"]
    t0 = time.monotonic()
    went_down = wait_until(lambda: c.get(f"/api/v1/monitors/{fail['id']}").body["status"] == "down", 45, 1)
    rec.ok(went_down, f"failing monitor down after its threshold ({time.monotonic() - t0:.0f}s)")
    m = c.get(f"/api/v1/monitors/{fail['id']}").body
    rec.ok(m["consecutive_failures"] >= 2 and m["last_error"], "consecutive_failures and last_error", m)
    deg = wait_until(lambda: c.get(f"/api/v1/assets/{host}").body["status"] == "degraded", 15, 1)
    rec.ok(deg, "asset with one down monitor among up ones → degraded")
    lone_mon = _create(ctx, {"asset_id": lone, "name": "e2e-lone-closed", "type": "tcp", "target": "127.0.0.1",
                             "port": closed_port(), "interval_seconds": 10, "timeout_ms": 1000,
                             "failure_threshold": 1})
    ctx.ids["lone_monitor"] = lone_mon["id"]
    down = wait_until(lambda: c.get(f"/api/v1/assets/{lone}").body["status"] == "down", 30, 1)
    rec.ok(down, "asset whose only monitor is down → down")
    r = c.patch(f"/api/v1/assets/{lone}", {"maintenance": True})
    rec.ok(r.status == 200 and wait_until(lambda: c.get(f"/api/v1/assets/{lone}").body["status"] == "maintenance",
                                          15, 1), "maintenance=true → status maintenance")
    c.patch(f"/api/v1/assets/{lone}", {"maintenance": False})
    rec.ok(wait_until(lambda: c.get(f"/api/v1/assets/{lone}").body["status"] == "down", 15, 1),
           "maintenance off → back to down")
    _results(ctx, tcp, fail)
    _summary_events(ctx, host, fail)
    r = c.patch(f"/api/v1/monitors/{fail['id']}", {"enabled": False})
    rec.ok(r.status == 200 and r.body["status"] == "paused", "pausing a monitor → paused", r)
    back = wait_until(lambda: c.get(f"/api/v1/assets/{host}").body["status"] == "up", 15, 1)
    rec.ok(back, "paused monitor ignored: asset back up")
    c.delete(f"/api/v1/monitors/{bad_kw['id']}")


def _create(ctx, body):
    r = ctx.admin.post("/api/v1/monitors", body)
    ctx.rec.status(r, 201, f"create monitor {body['name']}", fatal=True)
    return r.body


def _validation(ctx, host):
    rec, c = ctx.rec, ctx.admin
    cases = [
        ({"name": "x", "type": "icmp", "target": "169.254.169.254"}, "metadata IP (icmp)"),
        ({"name": "x", "type": "tcp", "target": "169.254.169.254", "port": 80}, "metadata IP (tcp)"),
        ({"name": "x", "type": "http", "target": "http://169.254.169.254/latest/meta-data/"}, "metadata URL"),
        ({"name": "x", "type": "tcp", "target": "fe80::1", "port": 22}, "link-local IPv6"),
        ({"name": "x", "type": "http", "target": "http://[fe80::1]/"}, "link-local IPv6 URL"),
        ({"name": "x", "type": "icmp", "target": "fd00:ec2::254"}, "AWS IMDS IPv6"),
        ({"name": "x", "type": "http", "target": "http://metadata.google.internal/"}, "metadata hostname"),
        ({"name": "x", "type": "icmp", "target": "0.0.0.0"}, "unspecified address"),
        ({"name": "x", "type": "tcp", "target": "127.0.0.1"}, "tcp without port"),
        ({"name": "x", "type": "http", "target": "ftp://x"}, "non-http URL"),
        ({"name": "x", "type": "http", "target": "http://x", "http_method": "HEAD", "http_keyword": "a"},
         "HEAD with keyword"),
        ({"name": "x", "type": "icmp", "target": "127.0.0.1", "interval_seconds": 10, "timeout_ms": 20000},
         "timeout > interval"),
        ({"name": "x", "type": "icmp", "target": "127.0.0.1", "interval_seconds": 5}, "interval < 10"),
        ({"name": "x", "type": "http", "target": "http://x", "expected_status": "abc"}, "bad expected_status"),
        ({"name": "x", "type": "smtp", "target": "x"}, "unknown type"),
    ]
    for body, what in cases:
        r = c.post("/api/v1/monitors", body)
        rec.eq((r.status, r.code), (422, "validation_failed"), f"monitor rejects {what}")


def _results(ctx, tcp, fail):
    rec, c = ctx.rec, ctx.admin
    r = c.get(f"/api/v1/monitors/{tcp['id']}/results?range=1h").body
    rec.ok(r["points"] and r["uptime_pct"] == 100 and r["avg_latency_ms"] is not None, "results of a passing monitor",
           r)
    r = c.get(f"/api/v1/monitors/{fail['id']}/results?range=24h").body
    rec.ok(r["points"] and r["uptime_pct"] == 0 and not any(p["ok"] for p in r["points"]),
           "results of a failing monitor", r)
    m = c.get(f"/api/v1/monitors/{tcp['id']}").body
    rec.ok(m["uptime_24h"] == 100 and m["last_latency_ms"] is not None, "monitor uptime_24h", m)
    rec.eq(c.get(f"/api/v1/monitors/{tcp['id']}/results?range=1y").status, 422, "results range validated")
    lst = c.get(f"/api/v1/monitors?asset_id={ctx.ids['mon_host']}").body
    rec.eq(lst["total"], 4, "monitors filtered by asset")
    rec.eq([x["name"] for x in c.get("/api/v1/monitors?status=down&q=e2e-closed").body["items"]],
           ["e2e-closed-port"], "monitors filtered by status + q")
    rec.ok(all(x["type"] == "http" for x in c.get("/api/v1/monitors?type=http").body["items"]), "type filter")


def _summary_events(ctx, host, fail):
    rec, c = ctx.rec, ctx.admin
    s = c.get("/api/v1/status/summary").body
    assets = c.get("/api/v1/assets?limit=500").body
    counts = {}
    for a in assets["items"]:
        counts[a["status"]] = counts.get(a["status"], 0) + 1
    rec.eq({k: v for k, v in s["assets"].items() if k != "total"},
           {k: counts.get(k, 0) for k in ("up", "down", "degraded", "unknown", "maintenance")},
           "status summary asset counts = asset list")
    rec.eq(s["assets"]["total"], assets["total"], "status summary total")
    rec.ok(any(p["id"] == host and p["status"] == "degraded" and "duration_seconds" in p for p in s["problems"]),
           "problems list the degraded asset")
    mons = c.get("/api/v1/monitors?limit=500").body
    rec.eq(s["monitors"]["total"], mons["total"], "status summary monitor total")
    ev = c.get(f"/api/v1/status/events?monitor_id={fail['id']}").body["items"]
    rec.ok(any(e["to_status"] == "down" and e["monitor"]["id"] == fail["id"] for e in ev),
           "status event for the monitor transition", ev)
    ev = c.get(f"/api/v1/status/events?asset_id={host}").body["items"]
    rec.ok(any(e["to_status"] == "degraded" for e in ev) and any(e["monitor"] for e in ev),
           "asset events include its monitors' transitions", ev)
    if ctx.ws:
        rec.ok(ctx.ws.wait_event(lambda m: m["event"] == "monitor.status_changed"
                                 and m["data"]["monitor_id"] == fail["id"] and m["data"]["to"] == "down", 5),
               "WebSocket monitor.status_changed → down")
        rec.ok(ctx.ws.wait_event(lambda m: m["event"] == "asset.status_changed"
                                 and m["data"]["asset_id"] == host and m["data"]["to"] == "degraded", 5),
               "WebSocket asset.status_changed → degraded")
