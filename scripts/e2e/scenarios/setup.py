"""First-run setup (or login), plus the viewer and limited accounts used by
the permission scenarios."""

from e2elib.context import ADMIN, VIEWER

LIMITED = {"username": "e2elimited", "email": "limited@e2e.test", "password": "E2E-limited-password-1"}


def run(ctx):
    rec, c = ctx.rec, ctx.admin
    st = c.get("/api/v1/setup/status")
    rec.status(st, 200, "setup status", fatal=True)
    if st.body["needs_setup"]:
        bad = c.post("/api/v1/setup", {**_setup_body(ctx), "setup_token": "wrong-token-wrong-token"})
        rec.eq((bad.status, bad.code), (401, "invalid_token"), "setup with a wrong token is refused")
        r = c.post("/api/v1/setup", _setup_body(ctx))
        rec.status(r, 201, "setup creates the admin", fatal=True)
        rec.ok(c.cookie("infradash_session"), "setup sets the session cookie")
        rec.ok(r.body["user"]["role"]["name"] == "admin" and r.body["csrf_token"], "setup returns Me (admin)", r)
        again = ctx.client().post("/api/v1/setup", _setup_body(ctx))
        rec.eq((again.status, again.code), (409, "setup_completed"), "second setup refused")
    ctx.admin = c = ctx.client()
    r = c.login(ADMIN["username"], ADMIN["password"])
    rec.status(r, 200, "admin login", fatal=True)
    me = c.get("/api/v1/auth/me")
    rec.status(me, 200, "GET /auth/me", fatal=True)
    rec.eq(me.body["permissions"], ["*"], "admin has *")
    ctx.ids["admin_user"] = me.body["user"]["id"]

    roles = {x["name"]: x["id"] for x in c.get("/api/v1/roles").body["items"]}
    ctx.viewer = _ensure_user(ctx, VIEWER, roles["viewer"])
    role = c.post("/api/v1/roles", {"name": "e2e-inventory-only", "description": "assets only",
                                    "permissions": ["assets:read"]})
    if role.status == 409:
        role_id = next(x["id"] for x in c.get("/api/v1/roles").body["items"] if x["name"] == "e2e-inventory-only")
    else:
        rec.status(role, 201, "create custom role")
        role_id = role.body["id"]
    ctx.limited = _ensure_user(ctx, LIMITED, role_id)


def _setup_body(ctx):
    return {
        "setup_token": ctx.args.setup_token,
        "email": ADMIN["email"],
        "username": ADMIN["username"],
        "display_name": "E2E Admin",
        "password": ADMIN["password"],
        "instance_name": "E2E",
        "locale": "en",
    }


def _ensure_user(ctx, acct, role_id):
    rec, c = ctx.rec, ctx.admin
    r = c.post("/api/v1/users", {"email": acct["email"], "username": acct["username"], "display_name": acct["username"],
                                 "password": acct["password"], "role_id": role_id})
    rec.status(r, (201, 409), f"create user {acct['username']}")
    u = ctx.client()
    rec.status(u.login(acct["username"], acct["password"]), 200, f"{acct['username']} login", fatal=True)
    return u
