"""Monitors: create (HTTP, TCP, refused target), detail, check now, pause,
edit, delete; status events page with filters."""

from __future__ import annotations

import re

from playwright.sync_api import Page, expect

from harness import ui
from harness.session import Ctx, admin_page, check_i18n, settle, visit
from harness.steps import run_steps
from harness.watch import Watch


def monitor(ctx: Ctx, name: str) -> dict | None:
    return next((m for m in ctx.api().get(f"/api/v1/monitors?q={name}")["items"] if m["name"] == name), None)


def create_http(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/monitoring?create=1")
    dlg = ui.dialog(page)
    dlg.get_by_role("radio", name=re.compile("^HTTP")).click()
    ui.fill(dlg, "Name", "E2E HTTP health")
    ui.fill(dlg, "URL", f"{ctx.base_url}/healthz")
    ui.fill(dlg, "Expected status", "200")
    ui.fill(dlg, "Keyword", "ok")
    ui.fill(dlg, "Interval", "20")
    ui.fill(dlg, "Timeout", "3000")
    ui.pick(dlg, "Linked asset", "web-02", root=page)
    check_i18n(page, watch)
    ctx.shot(page, "mon-create-http")
    ui.submit(dlg, "Add monitor")
    ui.expect_closed(page)
    m = monitor(ctx, "E2E HTTP health")
    if watch.check(m is not None, page.url, "http monitor not created"):
        watch.check(m["type"] == "http" and m["http_keyword"] == "ok" and m["interval_seconds"] == 20 and m["timeout_ms"] == 3000, page.url, f"monitor saved: {m}")
        watch.check((m["asset"] or {}).get("name") == "web-02", page.url, f"monitor asset {m['asset']}")


def refused_target(ctx: Ctx, page: Page, watch: Watch) -> None:
    """The server refuses cloud-metadata targets; the form must show it on the field."""
    visit(ctx, page, watch, "/monitoring?create=1")
    dlg = ui.dialog(page)
    dlg.get_by_role("radio", name=re.compile("^TCP")).click()
    ui.fill(dlg, "Name", "Metadata probe")
    ui.fill(dlg, "Host", "169.254.169.254")
    ui.fill(dlg, "Port", "80")
    with watch.expect(422, "/api/v1/monitors", "POST"):
        ui.submit(dlg, "Add monitor")
        expect(dlg.locator("[id$=-error], [role=alert], .text-down").first).to_be_visible()
    check_i18n(page, watch)
    ctx.shot(page, "mon-create-refused")
    watch.check(monitor(ctx, "Metadata probe") is None, page.url, "metadata target accepted")
    # Fix it into a real TCP monitor on the server's own port.
    ui.fill(dlg, "Host", "127.0.0.1")
    ui.fill(dlg, "Port", ctx.base_url.rsplit(":", 1)[1])
    ui.fill(dlg, "Name", "E2E TCP self")
    ui.submit(dlg, "Add monitor")
    ui.expect_closed(page)
    watch.check(monitor(ctx, "E2E TCP self") is not None, page.url, "tcp monitor not created after fixing the target")


def detail_and_check(ctx: Ctx, page: Page, watch: Watch) -> None:
    m = monitor(ctx, "E2E HTTP health")
    visit(ctx, page, watch, f"/monitoring/{m['id']}")
    page.get_by_role("button", name=re.compile("^Check now")).first.click()
    expect(page.get_by_text(re.compile(r"Up · \d+"))).to_be_visible()
    settle(page, 1500)
    for rng in ("24h", "7d", "1h"):
        btn = page.get_by_role("radio", name=re.compile(rng)).or_(page.get_by_role("button", name=re.compile(f"^{rng}$")))
        if btn.count():
            btn.first.click()
            settle(page)
    check_i18n(page, watch)
    ctx.shot(page, "mon-detail-after-check")
    m2 = monitor(ctx, "E2E HTTP health")
    watch.check(m2["status"] == "up" and m2["last_latency_ms"] is not None, page.url, f"after check: {m2['status']} {m2['last_latency_ms']}")


def pause_edit_delete(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/monitoring")
    r = ui.row(page, "E2E TCP self")
    r.get_by_role("switch").click()
    settle(page)
    m = monitor(ctx, "E2E TCP self")
    watch.check(not m["enabled"] and m["status"] == "paused", page.url, f"pause: enabled={m['enabled']} status={m['status']}")
    ctx.shot(page, "mon-list-paused")
    r.get_by_role("button", name=re.compile("Actions", re.I)).click()
    page.get_by_role("menuitem", name=re.compile("^Edit")).click()
    dlg = ui.dialog(page)
    ui.fill(dlg, "Failures before down", "3")
    ui.submit(dlg, re.compile("^Save"))
    ui.expect_closed(page)
    watch.check(monitor(ctx, "E2E TCP self")["failure_threshold"] == 3, page.url, "edit failure_threshold not saved")
    for name in ("E2E TCP self", "E2E HTTP health"):
        ui.row(page, name).get_by_role("button", name=re.compile("Actions", re.I)).click()
        page.get_by_role("menuitem", name=re.compile("^Delete")).click()
        ui.confirm(page, re.compile("^Delete"), typed=name)
        settle(page)
        watch.check(monitor(ctx, name) is None, page.url, f"{name} not deleted")


def filters(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/monitoring")
    page.get_by_role("button", name=re.compile("^Down")).first.click()
    settle(page)
    rows = page.locator("tbody tr")
    watch.check(rows.count() == 1 and "Closed port" in rows.first.inner_text(), page.url, f"down filter rows: {rows.all_inner_texts()}")
    visit(ctx, page, watch, "/monitoring/events", shot="mon-events")
    # Filter the history by monitor.
    picker = page.get_by_role("combobox", name=re.compile("Monitor", re.I))
    if picker.count():
        picker.first.click()
        page.get_by_role("option", name=re.compile("Closed port")).first.click()
        settle(page)
        watch.check("monitor_id=" in page.url, page.url, "monitor filter not in URL")
        texts = page.locator("main li, main [role=listitem], main article").all_inner_texts()
        watch.check(all("Closed port" in t for t in texts if t.strip()), page.url, "events filter shows other monitors")
        check_i18n(page, watch)
        ctx.shot(page, "mon-events-filtered")


def run(ctx: Ctx, watch: Watch) -> None:
    page = admin_page(ctx, watch)
    run_steps(ctx, page, watch, "mon", [create_http, refused_target, detail_and_check, pause_edit_delete, filters])
    page.context.close()
