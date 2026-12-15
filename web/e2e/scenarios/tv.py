"""TV view: with the admin session, then as a kiosk from a token URL in a
fresh browser (token moved out of the address bar, live refresh, no access
to the rest of the app)."""

from __future__ import annotations

import re

from playwright.sync_api import Page, expect

from harness.session import Ctx, admin_page, check_i18n, settle
from harness.steps import run_steps
from harness.watch import Watch


def session_tv(ctx: Ctx, page: Page, watch: Watch) -> None:
    page.goto("/tv")
    settle(page, 1500)
    expect(page.get_by_text("E2E Lab").first).to_be_visible()
    check_i18n(page, watch)
    ctx.shot(page, "tv-session", full_page=False)
    page.set_viewport_size({"width": 1920, "height": 1080})
    settle(page, 800)
    ctx.shot(page, "tv-session-1080p", full_page=False)
    page.set_viewport_size({"width": 1440, "height": 900})


def kiosk_tv(ctx: Ctx, page: Page, watch: Watch) -> None:
    token = ctx.state.get("kiosk_token")
    if not watch.check(bool(token), page.url, "no kiosk token (run the admin scenario first)"):
        return
    kiosk = ctx.new_page(watch, width=1920, height=1080)
    try:
        kiosk.goto(f"/tv#token={token}")
        settle(kiosk, 1500)
        watch.check("token=" not in kiosk.url, kiosk.url, "kiosk token left in the address bar")
        expect(kiosk.get_by_text("E2E Lab").first).to_be_visible()
        stored = kiosk.evaluate("() => Object.keys(sessionStorage).filter(k => k.includes('kiosk'))")
        watch.check(bool(stored), kiosk.url, "kiosk token not kept in sessionStorage")
        watch.check(not kiosk.context.cookies(), kiosk.url, f"kiosk got cookies: {kiosk.context.cookies()}")
        check_i18n(kiosk, watch)
        ctx.shot(kiosk, "tv-kiosk", full_page=False)
        # A reload keeps working from sessionStorage.
        kiosk.reload()
        settle(kiosk, 1500)
        expect(kiosk.get_by_text("E2E Lab").first).to_be_visible()
        # Live: a new problem appears without reload (realtime with bearer ticket).
        ids = ctx.state["ids"]
        mon = ctx.api().post("/api/v1/monitors", {"name": "TV live probe", "type": "tcp", "target": "127.0.0.1", "port": 1, "failure_threshold": 1, "asset_id": ids["asset:rpi-gateway"]})
        try:
            ctx.api().post(f"/api/v1/monitors/{mon['id']}/check")
            expect(kiosk.get_by_text("rpi-gateway").first).to_be_visible(timeout=30_000)
            ctx.shot(kiosk, "tv-kiosk-live-problem", full_page=False)
        finally:
            ctx.api().delete(f"/api/v1/monitors/{mon['id']}")
        # The kiosk cannot open the rest of the app.
        kiosk.goto("/servers")
        settle(kiosk)
        watch.check("/login" in kiosk.url, kiosk.url, "kiosk reached /servers without signing in")
    finally:
        kiosk.context.close()


def run(ctx: Ctx, watch: Watch) -> None:
    page = admin_page(ctx, watch)
    run_steps(ctx, page, watch, "tv", [session_tv, kiosk_tv])
    page.context.close()
