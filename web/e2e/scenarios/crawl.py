"""Visits every page in English/dark, French/light and on a 390 px phone.

On each page: console, network and CSP issues (Watch), raw i18n keys, every
tab of the page opened once, and horizontal overflow on the phone.
"""

from __future__ import annotations

import re

from playwright.sync_api import Page

from harness.session import Ctx, admin_page, check_i18n, settle, visit
from harness.watch import Watch


def routes(ctx: Ctx) -> list[tuple[str, str]]:
    ids = ctx.state.get("ids", {})
    pick = lambda key: ids.get(key, "00000000-0000-4000-8000-000000000000")  # noqa: E731
    return [
        ("dashboard", "/"),
        ("topology", "/topology"),
        ("servers", "/servers"),
        ("vms", "/vms"),
        ("containers", "/containers"),
        ("asset-server", f"/assets/{pick('asset:pve-01')}"),
        ("asset-vm", f"/assets/{pick('asset:web-01')}"),
        ("asset-container", f"/assets/{pick('asset:nginx')}"),
        ("locations", "/locations"),
        ("ipam", "/ipam"),
        ("ipam-subnet-v4", f"/ipam/subnets/{pick('subnet:10.10.0.0/24')}"),
        ("ipam-subnet-v6", f"/ipam/subnets/{pick('subnet:2001:db8:42::/64')}"),
        ("bandwidth", "/bandwidth"),
        ("ddos", "/ddos"),
        ("storage", "/storage"),
        ("storage-pool", f"/storage/pools/{pick('pool:local-zfs')}"),
        ("backups", "/backups"),
        ("monitoring", "/monitoring"),
        ("monitor-detail", f"/monitoring/{pick('monitor:InfraDash health')}"),
        ("monitoring-events", "/monitoring/events"),
        ("agents", "/agents"),
        ("integrations", "/integrations"),
        ("notifications", "/notifications"),
        ("admin-users", "/admin/users"),
        ("admin-roles", "/admin/roles"),
        ("admin-tokens", "/admin/tokens"),
        ("admin-audit", "/admin/audit"),
        ("settings", "/settings"),
        ("profile", "/profile"),
        ("not-found", "/this/does/not/exist"),
    ]


def open_tabs(ctx: Ctx, page: Page, watch: Watch, shot_prefix: str) -> None:
    """Click every tab of the page once (asset detail, storage, backups...)."""
    tabs = page.get_by_role("tab")
    for i in range(tabs.count()):
        tab = tabs.nth(i)
        if not tab.is_visible() or tab.get_attribute("aria-selected") == "true":
            continue
        label = (tab.inner_text() or f"tab{i}").strip().split("\n")[0]
        tab.click()
        settle(page, 200)
        check_i18n(page, watch)
        ctx.shot(page, f"{shot_prefix}-tab-{label}")


def check_overflow(page: Page, watch: Watch) -> None:
    overflow = page.evaluate(
        """() => {
          const w = window.innerWidth;
          if (document.documentElement.scrollWidth <= w + 1) return null;
          const culprits = [...document.querySelectorAll('body *')]
            .filter((el) => { const r = el.getBoundingClientRect(); return r.right > w + 1 && r.width > 0 && getComputedStyle(el).position !== 'fixed'; })
            .filter((el) => !el.closest('.overflow-x-auto, .overflow-auto, .overflow-x-scroll, [data-radix-scroll-area-viewport]'))
            .slice(0, 3)
            .map((el) => el.tagName.toLowerCase() + '.' + String(el.className).split(' ').slice(0, 4).join('.'));
          return document.documentElement.scrollWidth + 'px > ' + w + 'px: ' + culprits.join(' | ');
        }"""
    )
    if overflow:
        watch.add("layout", page.url, f"horizontal overflow {overflow}")


def switch_language(page: Page, lang: str) -> None:
    """Use the top bar language menu (also saves the locale to the profile)."""
    page.get_by_role("button", name=re.compile("^(Language|Langue)$")).first.click()
    page.get_by_role("menuitemradio", name="Français" if lang == "fr" else "English").click()
    page.wait_for_function(f"() => document.documentElement.lang === '{lang}'")
    settle(page)


def crawl(ctx: Ctx, page: Page, watch: Watch, suffix: str, *, tabs: bool, mobile: bool = False) -> None:
    for name, path in routes(ctx):
        visit(ctx, page, watch, path, shot=f"{name}-{suffix}")
        if mobile:
            check_overflow(page, watch)
        if tabs:
            open_tabs(ctx, page, watch, f"{name}-{suffix}")


def run(ctx: Ctx, watch: Watch) -> None:
    page = admin_page(ctx, watch)
    crawl(ctx, page, watch, "en-dark", tabs=True)

    # French in the light theme (theme toggle in the top bar).
    switch_language(page, "fr")
    page.get_by_role("button", name=re.compile("^(Thème|Theme)$")).first.click()
    light = page.get_by_role("menuitemradio", name=re.compile("^(Clair|Light)$"))
    if light.count():
        light.click()
    settle(page)
    crawl(ctx, page, watch, "fr-light", tabs=True)
    switch_language(page, "en")
    page.get_by_role("button", name=re.compile("^(Thème|Theme)$")).first.click()
    dark = page.get_by_role("menuitemradio", name=re.compile("^(Sombre|Dark)$"))
    if dark.count():
        dark.click()
    page.context.close()

    phone = admin_page(ctx, watch, width=390, height=844)
    crawl(ctx, phone, watch, "en-390", tabs=False, mobile=True)
    phone.context.close()
