"""Anti-DDoS: live attack through the signed webhook (realtime update without
reload), event details, filters, protected IPs."""

from __future__ import annotations

import re
import time
from datetime import datetime, timedelta, timezone

from playwright.sync_api import Page, expect

from harness import ui
from harness.session import Ctx, admin_page, check_i18n, settle, visit
from harness.steps import run_steps
from harness.watch import Watch
from scenarios.seed import _iso, send_ddos_webhook


def in_progress(n: int) -> str:
    return "1 attack in progress" if n == 1 else f"{n} attacks in progress"


def end_stale_attacks(ctx: Ctx, integ: str, secret: str) -> None:
    """End live attacks an interrupted earlier run left open, so the counts
    this run expects start from a known state."""
    active = ctx.api().get("/api/v1/ddos/events?status=active&limit=100")["items"]
    stale = [e for e in active if e["external_id"].startswith("atk-live")]
    if stale:
        now = _iso(datetime.now(timezone.utc))
        send_ddos_webhook(ctx, integ, secret, {"events": [{"id": e["external_id"], "ip": e["ip"], "status": "ended", "vector": e["vector"], "peak_bps": e["peak_bps"], "started_at": e["started_at"], "ended_at": now} for e in stale]})


def live_attack(ctx: Ctx, page: Page, watch: Watch) -> None:
    integ = ctx.state["ids"]["integration:webhook"]
    secret = ctx.state["ddos_secret"]
    end_stale_attacks(ctx, integ, secret)
    before = ctx.api().get("/api/v1/ddos/summary")["active_attacks"]
    visit(ctx, page, watch, "/ddos")
    # A new provider id per run: the same id would update the old event
    # instead of starting a new attack.
    ext = f"atk-live-{int(time.time())}"
    started = datetime.now(timezone.utc) - timedelta(minutes=1)
    send_ddos_webhook(ctx, integ, secret, {"events": [{"id": ext, "ip": "51.210.42.1", "status": "active", "vector": "ACK flood", "peak_bps": 42_000_000_000, "started_at": _iso(started)}]})
    # The realtime feed must refresh the page and raise a toast, no reload.
    ui.toast(page, re.compile("51\\.210\\.42\\.1"))
    expect(page.get_by_text(in_progress(before + 1))).to_be_visible(timeout=10_000)
    check_i18n(page, watch)
    ctx.shot(page, "ddos-live-attack")
    send_ddos_webhook(ctx, integ, secret, {"events": [{"id": ext, "ip": "51.210.42.1", "status": "ended", "vector": "ACK flood", "peak_bps": 42_000_000_000, "started_at": _iso(started), "ended_at": _iso(datetime.now(timezone.utc))}]})
    expect(page.get_by_text(in_progress(before))).to_be_visible(timeout=10_000)
    # The dashboard reflects the highest peak.
    visit(ctx, page, watch, "/")
    expect(page.get_by_text(in_progress(before)).first).to_be_visible()


def details_and_filters(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/ddos")
    page.get_by_role("row").filter(has_text="DNS amplification").first.click()
    dlg = ui.dialog(page)
    expect(dlg).to_contain_text("51.210.42.1")
    check_i18n(page, watch)
    ctx.shot(page, "ddos-event-details")
    page.keyboard.press("Escape")
    ui.expect_closed(page)
    page.get_by_role("button", name=re.compile("^Ongoing")).first.click()
    settle(page)
    rows = page.locator("table").first.locator("tbody tr")
    active = ctx.api().get("/api/v1/ddos/summary")["active_attacks"]
    watch.check(rows.count() == active, page.url, f"ongoing filter rows: {rows.count()}, {active} active")
    page.get_by_role("button", name=re.compile("^All$")).first.click()
    page.get_by_placeholder("Filter by IP").fill("51.210.42.0/31")
    settle(page, 1200)
    texts = rows.all_inner_texts()
    # 51.210.42.0/31 holds .0 and .1: the seeded attack and the live ones.
    watch.check(len(texts) >= 2 and all("51.210.42.1" in t for t in texts), page.url, f"CIDR filter rows: {texts}")
    page.get_by_role("button", name=re.compile("^Today$")).first.click()
    settle(page)
    check_i18n(page, watch)
    ctx.shot(page, "ddos-filtered")
    page.get_by_role("button", name=re.compile("^Under attack$")).first.click()
    settle(page)
    ips = page.locator("table").last.locator("tbody tr")
    watch.check(ips.count() == 1 and "51.210.42.2" in ips.first.inner_text(), page.url, f"under attack IPs: {ips.all_inner_texts()}")


def run(ctx: Ctx, watch: Watch) -> None:
    page = admin_page(ctx, watch)
    run_steps(ctx, page, watch, "ddos", [live_attack, details_and_filters])
    page.context.close()
