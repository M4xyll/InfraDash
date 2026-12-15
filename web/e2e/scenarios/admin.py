"""Access management and settings: roles, users (restricted sign-in, forced
password change, profile), API and kiosk tokens, audit log, settings."""

from __future__ import annotations

import re

from playwright.sync_api import Page, expect

from harness import ui
from harness.session import Ctx, admin_page, check_i18n, login_ui, settle, visit
from harness.steps import run_steps
from harness.watch import Watch

USER = {"username": "olivia.ops", "email": "olivia@example.test", "display_name": "Olivia Ops"}
FIRST_PASSWORD = "temporary pass phrase 2026"
NEW_PASSWORD = "olivia picks a better phrase"


def role(ctx: Ctx, name: str) -> dict | None:
    return next((r for r in ctx.api().get("/api/v1/roles")["items"] if r["name"] == name), None)


def user(ctx: Ctx, username: str) -> dict | None:
    return next((u for u in ctx.api().get(f"/api/v1/users?q={username}")["items"] if u["username"] == username), None)


def roles(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/admin/roles")
    page.get_by_role("button", name=re.compile("^New role")).first.click()
    dlg = ui.dialog(page)
    ui.fill(dlg, "Name", "noc-readonly")
    ui.fill(dlg, "Description", "NOC screens: read inventory and monitoring")
    dlg.get_by_role("checkbox", name="Read access to Overview").click()
    dlg.get_by_role("checkbox", name="Read access to Inventory").click()
    mon = dlg.get_by_role("checkbox", name=re.compile("^Read access to Monitoring"))
    if mon.count():
        mon.first.click()
    check_i18n(page, watch)
    ctx.shot(page, "admin-role-create")
    ui.submit(dlg, re.compile("^(Create role|Create|Save)"))
    ui.expect_closed(page)
    r = role(ctx, "noc-readonly")
    if watch.check(r is not None, page.url, "role not created"):
        watch.check({"overview:read", "assets:read"} <= set(r["permissions"]), page.url, f"role permissions {r['permissions']}")
    # System roles cannot be edited: the UI must not offer it, or show why.
    page.get_by_role("button", name="admin", exact=True).click()
    settle(page)
    check_i18n(page, watch)
    ctx.shot(page, "admin-role-system")
    page.keyboard.press("Escape")


def users(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/admin/users")
    page.get_by_role("button", name=re.compile("^Add user")).first.click()
    dlg = ui.dialog(page)
    ui.fill(dlg, "Display name", USER["display_name"])
    ui.fill(dlg, "Username", USER["username"])
    ui.fill(dlg, "Email", USER["email"])
    ui.select(dlg, "Role", "noc-readonly", root=page)
    ui.fill(dlg, "Initial password", FIRST_PASSWORD)
    box = dlg.get_by_role("checkbox", name=re.compile("^Require a new password"))
    if box.get_attribute("aria-checked") != "true":
        box.click()
    check_i18n(page, watch)
    ctx.shot(page, "admin-user-create")
    ui.submit(dlg, "Create user")
    ui.expect_closed(page)
    u = user(ctx, USER["username"])
    if not watch.check(u is not None, page.url, "user not created"):
        return
    watch.check(u["role"]["name"] == "noc-readonly" and u["must_change_password"], page.url, f"user {u}")
    page.get_by_role("combobox", name="Role").click()
    page.get_by_role("option", name="noc-readonly").click()
    settle(page)
    rows = page.locator("tbody tr")
    watch.check(rows.count() == 1 and USER["display_name"] in rows.first.inner_text(), page.url, "role filter")


def restricted_session(ctx: Ctx, page: Page, watch: Watch) -> None:
    """Sign in as the restricted user in a fresh browser: forced password
    change, hidden admin entries, 403 screens, own profile."""
    p = ctx.new_page(watch)
    try:
        login_ui(ctx, p, USER["username"], FIRST_PASSWORD)
        dlg = ui.dialog(p)
        expect(dlg).to_contain_text("Choose a new password")
        check_i18n(p, watch)
        ctx.shot(p, "admin-restricted-force-password")
        ui.fill(dlg, "Current password", FIRST_PASSWORD)
        ui.fill(dlg, "New password", NEW_PASSWORD)
        ui.fill(dlg, "Confirm new password", NEW_PASSWORD)
        ui.submit(dlg, "Change password")
        ui.expect_closed(p)
        settle(p)
        nav = p.get_by_role("navigation").first
        for hidden in ("Agents", "Integrations", "Settings", "Users"):
            watch.check(nav.get_by_role("link", name=re.compile(f"^{hidden}")).count() == 0, p.url, f"restricted user sees nav entry {hidden}")
        ctx.shot(p, "admin-restricted-dashboard")
        visit(ctx, p, watch, "/servers")
        watch.check(p.get_by_role("button", name=re.compile("^Add server")).count() == 0, p.url, "read-only user sees Add server")
        visit(ctx, p, watch, "/settings", shot="admin-restricted-403")
        expect(p.get_by_text(re.compile("permission|access", re.I)).first).to_be_visible()
        visit(ctx, p, watch, "/profile", shot="admin-restricted-profile")
        ui.fill(p, "Display name", "Olivia (NOC)")
        p.get_by_role("button", name=re.compile("^Save")).first.click()
        settle(p)
        watch.check(user(ctx, USER["username"])["display_name"] == "Olivia (NOC)", p.url, "profile display name not saved")
    finally:
        p.context.close()


def manage_user(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/admin/users")
    r = ui.row(page, USER["email"])
    r.get_by_role("button", name=re.compile("^Actions", re.I)).click()
    check_i18n(page, watch)
    ctx.shot(page, "admin-user-menu", full_page=False)
    page.get_by_role("menuitem", name=re.compile("^Deactivate")).click()
    ui.confirm(page, re.compile("^Deactivate"))
    settle(page)
    watch.check(not user(ctx, USER["username"])["is_active"], page.url, "user not deactivated")
    # The admin cannot deactivate itself (last admin): the menu must say so.
    ui.row(page, "admin@example.test").get_by_role("button", name=re.compile("^Actions", re.I)).click()
    deact = page.get_by_role("menuitem", name=re.compile("^Deactivate"))
    watch.check(
        deact.count() == 0 or deact.first.get_attribute("aria-disabled") == "true" or deact.first.get_attribute("data-disabled") is not None,
        page.url,
        "admin may deactivate itself",
    )
    page.keyboard.press("Escape")
    r = ui.row(page, USER["email"])
    r.get_by_role("button", name=re.compile("^Actions", re.I)).click()
    page.get_by_role("menuitem", name=re.compile("^Delete")).click()
    ui.confirm(page, re.compile("^Delete"), typed=USER["username"])
    settle(page)
    watch.check(user(ctx, USER["username"]) is None, page.url, "user not deleted")
    visit(ctx, page, watch, "/admin/roles")
    page.get_by_role("button", name="noc-readonly", exact=True).click()
    page.get_by_role("button", name=re.compile("^Delete")).first.click()
    ui.confirm(page, re.compile("^Delete"), typed="noc-readonly")
    settle(page)
    watch.check(role(ctx, "noc-readonly") is None, page.url, "role not deleted")


def tokens(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/admin/tokens")
    page.get_by_role("button", name=re.compile("^New token")).first.click()
    dlg = ui.dialog(page)
    ui.fill(dlg, "Name", "Lobby TV")
    dlg.get_by_role("radio", name=re.compile("^TV kiosk")).click()
    check_i18n(page, watch)
    ui.submit(dlg, re.compile("^(Create token|Create)"))
    expect(dlg.get_by_text(re.compile("idt_")).first).to_be_visible()
    m = re.search(r"(idt_[A-Za-z0-9]+)", dlg.inner_text())
    check_i18n(page, watch)
    ctx.shot(page, "admin-token-kiosk-created")
    if watch.check(m is not None, page.url, "kiosk secret not shown"):
        ctx.state["kiosk_token"] = m.group(1)
    # The secret step is not dismissible with Escape: only the explicit button closes it.
    page.keyboard.press("Escape")
    expect(dlg).to_be_visible()
    dlg.get_by_role("button", name="I've saved it").click()
    ui.expect_closed(page)
    page.get_by_role("button", name=re.compile("^New token")).first.click()
    dlg = ui.dialog(page)
    ui.fill(dlg, "Name", "Backup script")
    dlg.get_by_role("checkbox", name=re.compile("^Write access to Storage")).first.click()
    ui.submit(dlg, re.compile("^(Create token|Create)"))
    expect(dlg.get_by_text(re.compile("idt_")).first).to_be_visible()
    dlg.get_by_role("button", name="I've saved it").click()
    ui.expect_closed(page)
    toks = {t["name"]: t for t in ctx.api().get("/api/v1/tokens")["items"]}
    if watch.check("Backup script" in toks, page.url, "api token not created"):
        watch.check(toks["Backup script"]["kind"] == "api" and "storage:write" in toks["Backup script"]["permissions"], page.url, f"api token {toks['Backup script']}")
        r = ui.row(page, "Backup script")
        r.get_by_role("button", name=re.compile("(Revoke|Actions)", re.I)).first.click()
        item = page.get_by_role("menuitem", name=re.compile("^Revoke"))
        if item.count():
            item.click()
        ui.confirm(page, re.compile("^Revoke"))
        settle(page)
        revoked = next(t for t in ctx.api().get("/api/v1/tokens")["items"] if t["name"] == "Backup script")
        watch.check(revoked["revoked_at"] is not None, page.url, "token not revoked")


def audit(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/admin/audit", shot="admin-audit")
    rows = page.locator("tbody tr")
    watch.check(rows.count() > 5, page.url, f"audit rows: {rows.count()}")
    page.get_by_role("combobox", name="Target type").click()
    page.get_by_role("option", name=re.compile("user", re.I)).first.click()
    settle(page)
    watch.check("target_type=" in page.url, page.url, "audit target filter not in URL")
    rows.first.click()
    settle(page)
    check_i18n(page, watch)
    ctx.shot(page, "admin-audit-entry")
    page.keyboard.press("Escape")


def settings(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/settings")
    # New values differ from the saved ones, so reruns still make changes.
    before = ctx.api().get("/api/v1/settings")
    warn = 81 if before["alerts.storage_warn_pct"] == 80 else 80
    raw = 96 if before["metrics.raw_retention_hours"] == 72 else 72
    ui.fill(page, "Storage warning", str(warn))
    ui.fill(page, "Raw metrics", "5")
    page.get_by_role("button", name=re.compile("^Save")).first.click()
    settle(page)
    check_i18n(page, watch)
    ctx.shot(page, "settings-out-of-range")
    watch.check(ctx.api().get("/api/v1/settings")["metrics.raw_retention_hours"] == before["metrics.raw_retention_hours"], page.url, "out-of-range retention saved")
    ui.fill(page, "Raw metrics", str(raw))
    page.get_by_role("button", name=re.compile("^Save")).first.click()
    settle(page)
    s = ctx.api().get("/api/v1/settings")
    watch.check(s["alerts.storage_warn_pct"] == warn and s["metrics.raw_retention_hours"] == raw, page.url, f"settings saved: {s}")
    # Leaving with unsaved changes asks first.
    ui.fill(page, "Instance name", "E2E Lab (unsaved)")
    page.get_by_role("navigation").first.get_by_role("link", name=re.compile("^Dashboard")).click()
    dlg = page.get_by_role("alertdialog")
    expect(dlg).to_be_visible()
    check_i18n(page, watch)
    ctx.shot(page, "settings-leave-guard")
    dlg.get_by_role("button", name="Stay").click()
    expect(dlg).to_have_count(0)
    watch.check(page.url.endswith("/settings"), page.url, "Stay left the settings page")
    # Discard restores the saved values and hides the bar (typing the old
    # value back would make the form pristine too, without testing Discard).
    page.get_by_role("region", name="Unsaved changes").get_by_role("button", name="Discard").click()
    expect(page.get_by_role("region", name="Unsaved changes")).to_have_count(0)
    expect(ui.field(page, "Instance name")).to_have_value("E2E Lab")


def run(ctx: Ctx, watch: Watch) -> None:
    page = admin_page(ctx, watch)
    run_steps(ctx, page, watch, "admin", [roles, users, restricted_session, manage_user, tokens, audit, settings])
    page.context.close()
