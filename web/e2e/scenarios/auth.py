"""Sign-in flows: logout, wrong password, 2FA enable from the profile, sign-in
with a TOTP code and with a recovery code, sessions, 2FA disable."""

from __future__ import annotations

import re
from urllib.parse import parse_qs, urlparse

from playwright.sync_api import Page, expect

from harness import ui
from harness.session import ADMIN, Ctx, admin_page, check_i18n, login_ui, settle, visit
from harness.steps import run_steps
from harness.totp import fresh_totp
from harness.watch import Watch


def logout(ctx: Ctx, page: Page) -> None:
    page.get_by_role("button", name=re.compile("^Account menu")).click()
    page.get_by_role("menuitem", name=re.compile("^Sign out")).click()
    page.wait_for_url(re.compile(r"/login"))
    settle(page)


def wrong_password(ctx: Ctx, page: Page, watch: Watch) -> None:
    logout(ctx, page)
    check_i18n(page, watch)
    ctx.shot(page, "auth-login")
    page.get_by_label(re.compile("^Email or username")).fill(ADMIN["username"])
    page.locator("input[type=password]").fill("definitely not the password")
    with watch.expect(401, "/api/v1/auth/login", "POST"):
        page.locator("form button[type=submit]").click()
        expect(page.get_by_text("Incorrect username or password.")).to_be_visible()
    ctx.shot(page, "auth-login-wrong")
    # ?next= brings the user back where they were going.
    page.goto("/login?next=%2Fipam")
    page.get_by_label(re.compile("^Email or username")).fill(ADMIN["email"])
    page.locator("input[type=password]").fill(ctx.admin_password)
    page.locator("form button[type=submit]").click()
    page.wait_for_url(re.compile(r"/ipam$"))
    # An open redirect attempt is ignored.
    logout(ctx, page)
    page.goto("/login?next=https%3A%2F%2Fevil.example%2F")
    page.get_by_label(re.compile("^Email or username")).fill(ADMIN["username"])
    page.locator("input[type=password]").fill(ctx.admin_password)
    page.locator("form button[type=submit]").click()
    page.wait_for_url(re.compile(r"^http://127\.0\.0\.1:\d+/$"))
    settle(page)


def enable_2fa(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/profile")
    page.get_by_role("button", name=re.compile("^Set up")).click()
    dlg = ui.dialog(page)
    # A desktop user types the setup key; the otpauth:// deep link is only
    # displayed on phones but must carry the same secret.
    key = dlg.get_by_role("group", name="Setup key").locator("code")
    expect(key).to_be_visible()
    secret = re.sub(r"\s+", "", key.inner_text())
    href = dlg.locator("a[href^='otpauth:']").get_attribute("href") or ""
    watch.check(parse_qs(urlparse(href).query).get("secret", [""])[0] == secret, page.url, "setup key and otpauth link disagree")
    check_i18n(page, watch)
    ctx.shot(page, "auth-2fa-setup")
    # A wrong code first: the input submits itself on the 6th digit, shows
    # the error and starts again on a fresh, focused input.
    with watch.expect(422, "/api/v1/auth/2fa/enable", "POST"), watch.expect(400, "/api/v1/auth/2fa/enable", "POST"), watch.expect(401, "/api/v1/auth/2fa/enable", "POST"):
        dlg.get_by_label("Digit 1 of 6").click()
        page.keyboard.type("000000")
        expect(dlg.get_by_role("alert").first).to_be_visible()
    check_i18n(page, watch)
    ctx.shot(page, "auth-2fa-wrong-code")
    dlg.get_by_label("Digit 1 of 6").click()
    page.keyboard.type(fresh_totp(secret, ctx.used_codes))
    codes = dlg.get_by_role("list", name="Recovery codes").locator("li > span:not([aria-hidden])")
    expect(codes.first).to_be_visible()
    recovery = [c.strip() for c in codes.all_inner_texts()]
    shaped = all(re.fullmatch(r"[a-z2-7]{4}-[a-z2-7]{4}-[a-z2-7]{2}", c) for c in recovery)
    watch.check(len(recovery) == 10 and shaped, page.url, f"recovery codes shown: {recovery}")
    check_i18n(page, watch)
    ctx.shot(page, "auth-2fa-recovery-codes")
    ctx.state["totp_secret"] = secret
    ctx.state["recovery_codes"] = recovery
    ctx.save_state()
    # The dialog stays until the user confirms the codes are stored.
    done = dlg.get_by_role("button", name="Done")
    expect(done).to_be_disabled()
    page.keyboard.press("Escape")
    expect(done).to_be_visible()
    dlg.get_by_role("checkbox", name=re.compile("^I have saved my recovery codes")).click()
    done.click()
    ui.expect_closed(page)
    me = page.request.get("/api/v1/auth/me").json()
    watch.check(me["user"]["totp_enabled"], page.url, "totp not enabled")


def login_totp(ctx: Ctx, page: Page, watch: Watch) -> None:
    logout(ctx, page)
    ctx.reset_api()
    login_ui(ctx, page, ADMIN["username"], ctx.admin_password, ctx.totp_secret)
    check_i18n(page, watch)
    ctx.shot(page, "auth-after-totp")
    page.context.storage_state(path=str(ctx.out_dir / "admin-storage.json"))
    # Recovery code path.
    logout(ctx, page)
    page.get_by_label(re.compile("^Email or username")).fill(ADMIN["username"])
    page.locator("input[type=password]").fill(ctx.admin_password)
    page.locator("form button[type=submit]").click()
    page.wait_for_url(re.compile(r"/login/2fa"))
    check_i18n(page, watch)
    ctx.shot(page, "auth-2fa-page")
    page.get_by_role("button", name="Use a recovery code").click()
    code = ctx.state["recovery_codes"].pop(0)
    page.get_by_label("Recovery code").fill(code)
    page.locator("form button[type=submit]").click()
    page.wait_for_url(re.compile(r"^(?!.*/login).*$"))
    settle(page)
    page.context.storage_state(path=str(ctx.out_dir / "admin-storage.json"))


def sessions_and_disable(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/profile")
    before = len(page.request.get("/api/v1/auth/sessions").json()["items"])
    page.get_by_role("button", name="Sign out other sessions").click()
    ui.confirm(page, re.compile("^Sign out"))
    settle(page)
    after = page.request.get("/api/v1/auth/sessions").json()["items"]
    watch.check(len(after) == 1 and after[0]["current"], page.url, f"sessions {before} -> {len(after)}")
    ctx.reset_api()
    # Turn 2FA off again (password + current code) so reruns start clean.
    page.get_by_role("button", name="Turn off").click()
    dlg = ui.dialog(page)
    ui.fill(dlg, "Current password", ctx.admin_password)
    ui.fill(dlg, "Authentication code", fresh_totp(ctx.totp_secret, ctx.used_codes))
    ctx.save_state()
    check_i18n(page, watch)
    ctx.shot(page, "auth-2fa-disable")
    dlg.get_by_role("button", name="Turn off").click()
    ui.expect_closed(page)
    settle(page)
    me = page.request.get("/api/v1/auth/me").json()
    if watch.check(not me["user"]["totp_enabled"], page.url, "2FA still enabled"):
        ctx.state.pop("totp_secret", None)
        ctx.state.pop("recovery_codes", None)
    page.context.storage_state(path=str(ctx.out_dir / "admin-storage.json"))


def run(ctx: Ctx, watch: Watch) -> None:
    page = admin_page(ctx, watch)
    run_steps(ctx, page, watch, "auth", [wrong_password, enable_2fa, login_totp, sessions_and_disable])
    page.context.close()
