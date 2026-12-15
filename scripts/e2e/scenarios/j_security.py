"""J. Security spot checks: viewer 403 on every write route, scoped API
tokens, kiosk token, CSRF/Origin, security headers, body limit, audit trail,
no secrets in logs; rate limits last (they exhaust the per-IP budgets)."""

import os
import re
import time

from e2elib import ws as wslib
from e2elib.context import ADMIN

Z = "00000000-0000-4000-8000-000000000000"


def _write_routes(ids):
    g = lambda k: ids.get(k) or Z  # noqa: E731 - real ids when known, so a 403 is not a 404 in disguise
    return [
        ("POST", "/locations"), ("PATCH", f"/locations/{g('location')}"), ("DELETE", f"/locations/{g('location')}"),
        ("POST", "/assets"), ("PATCH", f"/assets/{g('srv1')}"), ("DELETE", f"/assets/{g('srv1')}"),
        ("POST", "/ipam/subnets"), ("PATCH", f"/ipam/subnets/{g('subnet24')}"),
        ("DELETE", f"/ipam/subnets/{g('subnet24')}"), ("POST", f"/ipam/subnets/{g('subnet24')}/allocate"),
        ("POST", "/ipam/addresses"), ("PATCH", f"/ipam/addresses/{Z}"), ("DELETE", f"/ipam/addresses/{Z}"),
        ("POST", "/storage/pools"), ("PATCH", f"/storage/pools/{g('hot_pool')}"),
        ("DELETE", f"/storage/pools/{g('hot_pool')}"), ("POST", "/storage/allocations"),
        ("PATCH", f"/storage/allocations/{Z}"), ("DELETE", f"/storage/allocations/{Z}"),
        ("POST", "/backups/targets"), ("PATCH", f"/backups/targets/{g('backup_target')}"),
        ("DELETE", f"/backups/targets/{g('backup_target')}"), ("POST", "/backups/jobs"),
        ("PATCH", f"/backups/jobs/{g('backup_job')}"), ("DELETE", f"/backups/jobs/{g('backup_job')}"),
        ("POST", f"/backups/jobs/{g('backup_job')}/report"),
        ("PATCH", f"/agents/{g('agent')}"), ("POST", f"/agents/{g('agent')}/revoke"),
        ("DELETE", f"/agents/{g('agent')}"), ("POST", "/agents/enrollment-tokens"),
        ("DELETE", f"/agents/enrollment-tokens/{Z}"),
        ("POST", "/monitors"), ("PATCH", f"/monitors/{g('failing_monitor')}"),
        ("DELETE", f"/monitors/{g('failing_monitor')}"), ("POST", f"/monitors/{g('failing_monitor')}/check"),
        ("POST", "/notifications/channels"), ("PATCH", f"/notifications/channels/{Z}"),
        ("DELETE", f"/notifications/channels/{Z}"), ("POST", f"/notifications/channels/{Z}/test"),
        ("POST", "/integrations"), ("PATCH", f"/integrations/{g('ddos_generic')}"),
        ("DELETE", f"/integrations/{g('ddos_generic')}"), ("POST", f"/integrations/{g('ddos_generic')}/test"),
        ("POST", f"/integrations/{g('ddos_generic')}/sync"),
        ("POST", "/topology/layouts"), ("PUT", f"/topology/layouts/{Z}"), ("DELETE", f"/topology/layouts/{Z}"),
        ("POST", "/users"), ("PATCH", f"/users/{g('admin_user')}"), ("DELETE", f"/users/{g('admin_user')}"),
        ("POST", f"/users/{g('admin_user')}/reset-password"), ("POST", f"/users/{g('admin_user')}/reset-2fa"),
        ("POST", "/roles"), ("PATCH", f"/roles/{Z}"), ("DELETE", f"/roles/{Z}"),
        ("PATCH", "/settings"),
        # Reads the viewer role does not grant.
        ("GET", "/settings"), ("GET", "/users"), ("GET", "/roles"), ("GET", "/audit"),
    ]


def run(ctx):
    rec, c = ctx.rec, ctx.admin
    v = ctx.viewer
    v.refresh_csrf()
    bad = []
    for method, path in _write_routes(ctx.ids):
        r = v.request(method, "/api/v1" + path, body={} if method != "GET" and method != "DELETE" else None)
        if (r.status, r.code) != (403, "forbidden"):
            bad.append((method, path, r.status, r.raw[:120]))
    rec.ok(not bad, f"viewer gets 403 forbidden on all {len(_write_routes(ctx.ids))} write/admin routes", bad)
    rec.ok(c.get(f"/api/v1/assets/{ctx.ids['srv1']}").status == 200, "nothing was changed by the viewer")
    _tokens(ctx)
    _kiosk(ctx)
    _csrf(ctx)
    _headers(ctx)
    _misc(ctx)
    _audit(ctx)
    _logs(ctx)


def _tokens(ctx):
    rec, c = ctx.rec, ctx.admin
    r = c.post("/api/v1/tokens", {"name": "e2e-ro", "kind": "api", "permissions": ["assets:read"]})
    rec.status(r, 201, "create a scoped API token", fatal=True)
    sec = r.body["secret"]
    ctx.secrets_to_hide = getattr(ctx, "secrets_to_hide", []) + [sec]
    rec.ok(re.fullmatch(r"idt_[A-Za-z0-9]{40}", sec) and r.body["token"]["token_prefix"] and
           sec not in str(c.get("/api/v1/tokens").raw), "token format, secret shown once")
    t = ctx.client(bearer=sec)
    rec.eq(t.get("/api/v1/assets").status, 200, "token: granted read")
    rec.eq(t.post("/api/v1/assets", {"kind": "server", "name": "x"}).status, 403, "token: write denied")
    rec.eq(t.get("/api/v1/ipam/subnets").status, 403, "token: other module denied")
    rec.eq(t.post("/api/v1/tokens", {"name": "x", "kind": "api", "permissions": []}).status, 403,
           "tokens cannot create tokens")
    me = t.get("/api/v1/auth/me").body
    rec.ok(me["auth_method"] == "api_token" and me["permissions"] == ["assets:read"]
           and me["session_expires_at"] is None, "Me for a token", me)
    r = ctx.viewer.post("/api/v1/tokens", {"name": "x", "kind": "api", "permissions": ["assets:write"]})
    rec.status(r, (403, 422), "permissions must be a subset of the owner's")
    tid = c.get("/api/v1/tokens").body["items"]
    tid = next(x["id"] for x in tid if x["name"] == "e2e-ro")
    rec.ok(ctx.viewer.delete(f"/api/v1/tokens/{tid}").status in (403, 404), "viewer cannot revoke another's token")
    rec.status(c.delete(f"/api/v1/tokens/{tid}"), 204, "revoke token")
    rec.eq(t.get("/api/v1/assets").status, 401, "revoked token → 401")
    garbage = ctx.client(bearer="idt_" + "A" * 40)
    rec.eq(garbage.get("/api/v1/assets").status, 401, "unknown token → 401")
    both = ctx.client(bearer="idt_" + "B" * 40)
    both.jar = c.jar
    rec.eq(both.get("/api/v1/assets").status, 401, "a bad bearer is never upgraded to the cookie session")


def _kiosk(ctx):
    rec, c = ctx.rec, ctx.admin
    r = c.post("/api/v1/tokens", {"name": "e2e-tv", "kind": "kiosk", "permissions": ["assets:write"]})
    rec.status(r, 201, "create kiosk token", fatal=True)
    sec = r.body["secret"]
    ctx.secrets_to_hide.append(sec)
    rec.eq((r.body["token"]["permissions"], r.body["kiosk_url"]), (["overview:read"], f"/tv#token={sec}"),
           "kiosk token forced to overview:read, kiosk_url")
    k = ctx.client(bearer=sec)
    rec.eq(k.get("/api/v1/overview").status, 200, "kiosk: /overview")
    for path in ("/api/v1/assets", "/api/v1/ipam/summary", "/api/v1/status/summary", "/api/v1/metrics/live",
                 "/api/v1/topology/graph", "/api/v1/ddos/summary", "/api/v1/agents"):
        rec.eq(k.get(path).status, 403, f"kiosk denied {path}")
    rec.eq(k.post("/api/v1/assets", {"kind": "server", "name": "x"}).status, 403, "kiosk cannot write")
    try:
        w = wslib.connect(k, ctx.base, ("status", "metrics", "ddos", "inventory"))
        ok = w.wait_event(lambda m: m["event"] == "bandwidth.total", 12)
        time.sleep(1)
        topics = {m["topic"] for m in w.events()}
        w.close()
        rec.ok(ok, "kiosk WebSocket receives bandwidth.total")
        rec.ok("inventory" not in topics, "kiosk WebSocket gets no inventory events", topics)
    except wslib.WSError as e:
        rec.ok(False, "kiosk can open the realtime WebSocket", str(e))


def _csrf(ctx):
    rec, c = ctx.rec, ctx.admin
    body = {"kind": "server", "name": "csrf-test"}
    r = c.post("/api/v1/assets", body, csrf=False)
    rec.eq((r.status, r.code), (403, "forbidden"), "cookie POST without X-CSRF-Token → 403")
    r = c.post("/api/v1/assets", body, headers={"X-CSRF-Token": "forged"})
    rec.eq(r.status, 403, "wrong CSRF token → 403")
    r = c.post("/api/v1/assets", body, headers={"Origin": "http://evil.example"})
    rec.eq(r.status, 403, "foreign Origin → 403 even with the CSRF token")
    r = c.post("/api/v1/assets", body, headers={"Origin": ctx.base})
    rec.status(r, 201, "same Origin + CSRF accepted")
    if r.status == 201:
        c.delete(f"/api/v1/assets/{r.body['id']}")


def _headers(ctx):
    rec = ctx.rec
    for path in ("/api/v1/auth/me", "/", "/assets/x"):
        h = ctx.client().get(path).headers
        csp = h.get("Content-Security-Policy", "")
        rec.ok("script-src 'self'" in csp and "frame-ancestors 'none'" in csp, f"CSP on {path}", csp)
        rec.eq((h.get("X-Content-Type-Options"), h.get("Referrer-Policy")), ("nosniff", "no-referrer"),
               f"nosniff + no-referrer on {path}")
        rec.ok(h.get("Permissions-Policy"), f"Permissions-Policy on {path}")
    a = ctx.client()
    r = a.login(ADMIN["username"], ADMIN["password"])
    sc = r.headers.get("Set-Cookie", "")
    rec.ok("infradash_session=" in sc and "HttpOnly" in sc and "Path=/" in sc and "SameSite=Lax" in sc,
           "session cookie HttpOnly, SameSite=Lax, Path=/", sc[:0])


def _misc(ctx):
    rec, c = ctx.rec, ctx.admin
    rec.eq(ctx.client().get("/api/v1/assets").status, 401, "anonymous → 401")
    big = {"kind": "server", "name": "x", "description": "a" * (1 << 20)}
    rec.eq(c.post("/api/v1/assets", big).status, 413, "body > 1 MiB → 413")
    r = c.get("/api/v1/settings").body
    rec.ok("instance.name" in r, "admin reads settings")


def _audit(ctx):
    rec, c = ctx.rec, ctx.admin
    want = ["asset.create", "asset.update", "asset.delete", "location.create", "agent.enroll", "auth.login"]
    r = c.get("/api/v1/audit?limit=500")
    rec.status(r, 200, "GET audit")
    actions = {e["action"] for e in r.body["items"]}
    only = {s.strip().upper() for s in ctx.args.only.split(",") if s.strip()}
    for a in want:
        if a == "agent.enroll" and only and "D" not in only and "E" not in only:
            continue
        rec.ok(any(x == a or x.startswith(a) for x in actions), f"audit has {a}", sorted(actions)[:40])
    rec.ok(not any(s in r.raw.decode() for s in getattr(ctx, "secrets_to_hide", [])), "no secret in audit metadata")


def _logs(ctx):
    rec = ctx.rec
    paths = [p for p in [ctx.args.server_log] if p and os.path.exists(p)]
    paths += [os.path.join(ctx.tmp, f) for f in os.listdir(ctx.tmp) if f.endswith(".log")]
    if not ctx.args.server_log:
        rec.note("--server-log not given: only agent logs scanned for secrets")
    pat = re.compile(r"\b(ida|ide|idt)_[A-Za-z0-9]{40}\b")
    secrets = [s for s in getattr(ctx, "secrets_to_hide", []) if s]
    secrets += ["E2E-admin-password-1", "E2E-viewer-password-1", "e2e-webhook-signing-secret-0123456789"]
    for p in paths:
        text = open(p, errors="replace").read()
        rec.ok(not pat.search(text), f"no ida_/ide_/idt_ token in {os.path.basename(p)}",
               pat.search(text).group(0)[:8] + "…" if pat.search(text) else "")
        leaked = [s[:6] + "…" for s in secrets if s in text]
        rec.ok(not leaked, f"no known secret in {os.path.basename(p)}", leaked)


def rate_limits(ctx):
    rec = ctx.rec
    anon = ctx.client()
    codes = [anon.post("/api/v1/auth/login", {"login": "nobody-e2e", "password": "wrong-password-123"}).status
             for _ in range(12)]
    rec.ok(codes[0] == 401 and 429 in codes, "login rate limited per IP (10/min)", codes)
    r = anon.post("/api/v1/auth/login", {"login": "nobody-e2e", "password": "x"})
    rec.ok(r.status == 429 and r.headers.get("Retry-After"), "429 carries Retry-After", r)
    codes = [anon.post("/api/agent/v1/enroll", {"token": "ide_" + "x" * 40, "protocol_version": 1,
                                                 "host": {"hostname": "x"}}).status for _ in range(12)]
    rec.ok(401 in codes and 429 in codes, "enroll rate limited per IP (10/min)", codes)
    fails = ctx.admin.get("/api/v1/audit?success=false&limit=100").body["items"]
    rec.ok(any("login" in e["action"] for e in fails), "failed logins are audited")
