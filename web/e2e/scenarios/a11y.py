"""Keyboard use of dialogs and menus: open with the keyboard, focus moves
in, Tab stays trapped, Escape closes, focus returns to the opener. Also the
command palette and the skip link."""

from __future__ import annotations

import re

from playwright.sync_api import Locator, Page, expect

from harness.session import Ctx, admin_page, check_i18n, settle, visit
from harness.steps import run_steps
from harness.watch import Watch

_FOCUS_IN_DIALOG = "() => !!document.activeElement && !!document.activeElement.closest('[role=dialog], [role=alertdialog]')"
_FOCUS_DESC = "() => { const e = document.activeElement; return e ? (e.getAttribute('aria-label') || e.textContent || e.tagName).trim().slice(0, 60) : 'none' }"


def tab_to(page: Page, target: Locator, max_tabs: int = 60) -> bool:
    """Press Tab until `target` has the focus."""
    handle = target.element_handle()
    for _ in range(max_tabs):
        page.keyboard.press("Tab")
        if page.evaluate("(el) => document.activeElement === el", handle):
            return True
    return False


def check_trap(page: Page, watch: Watch, what: str, presses: int = 30) -> None:
    for i in range(presses):
        page.keyboard.press("Tab" if i % 3 else "Shift+Tab")
        if not page.evaluate(_FOCUS_IN_DIALOG):
            watch.add("a11y", page.url, f"{what}: focus escaped the dialog to {page.evaluate(_FOCUS_DESC)!r}")
            return


def sheet_keyboard(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/servers")
    opener = page.get_by_role("button", name=re.compile("^Add server"))
    if not watch.check(tab_to(page, opener), page.url, "Add server not reachable with Tab"):
        return
    page.keyboard.press("Enter")
    expect(page.get_by_role("dialog")).to_be_visible()
    settle(page, 300)
    watch.check(page.evaluate(_FOCUS_IN_DIALOG), page.url, f"focus not moved into the sheet ({page.evaluate(_FOCUS_DESC)})")
    check_trap(page, watch, "server sheet")
    page.keyboard.press("Escape")
    expect(page.get_by_role("dialog")).to_have_count(0)
    settle(page, 300)
    watch.check(page.evaluate("(el) => document.activeElement === el", opener.element_handle()), page.url, f"focus not returned to Add server ({page.evaluate(_FOCUS_DESC)})")


def menu_and_confirm_keyboard(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/storage")
    # Keyboard only: a pointer resting where the menu opens would move the
    # focus to the item under it (Radix focuses items on pointer move).
    page.mouse.move(0, 0)
    trigger = page.get_by_role("button", name="Actions for nas-tank")
    if not watch.check(tab_to(page, trigger, 120), page.url, "row actions not reachable with Tab"):
        return
    page.keyboard.press("Enter")
    expect(page.get_by_role("menu")).to_be_visible()
    # Radix focuses the first item once the menu has mounted; a key pressed
    # before that lands on the trigger and is lost.
    expect(page.get_by_role("menu").get_by_role("menuitem").first).to_be_focused()
    page.keyboard.press("End")  # last item: Delete
    # Radix moves the focus a task after the keydown: wait for it.
    last = page.get_by_role("menu").get_by_role("menuitem").last
    try:
        expect(last).to_be_focused(timeout=2_000)
    except AssertionError:
        watch.add("a11y", page.url, f"End in the menu focused {page.evaluate(_FOCUS_DESC)!r}")
    page.keyboard.press("Enter")
    dlg = page.get_by_role("alertdialog")
    expect(dlg).to_be_visible()
    settle(page, 300)
    watch.check(page.evaluate(_FOCUS_IN_DIALOG), page.url, "focus not in the confirm dialog")
    check_i18n(page, watch)
    check_trap(page, watch, "delete pool confirm", 12)
    page.keyboard.press("Escape")
    expect(dlg).to_have_count(0)
    settle(page, 300)
    watch.check(page.evaluate("(el) => document.activeElement === el", trigger.element_handle()), page.url, f"focus not returned to the row menu trigger ({page.evaluate(_FOCUS_DESC)})")


def palette(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/")
    page.keyboard.press("Control+k")
    dlg = page.get_by_role("dialog")
    expect(dlg).to_be_visible()
    page.keyboard.type("db-pri")
    expect(dlg.get_by_role("option", name=re.compile("db-primary")).first).to_be_visible()
    check_i18n(page, watch)
    ctx.shot(page, "a11y-palette", full_page=False)
    pick_option(page, dlg, "db-primary")
    page.wait_for_url(re.compile(r"/assets/"))
    expect(page.get_by_role("heading", level=1)).to_contain_text("db-primary")
    # Palette command: switch language with the keyboard (saved to the
    # profile like the top bar menu, so a reload keeps it), then back.
    page.keyboard.press("Control+k")
    page.keyboard.type("fran")
    pick_option(page, page.get_by_role("dialog"), "Passer en français")
    page.wait_for_function("() => document.documentElement.lang === 'fr'")
    check_i18n(page, watch)
    page.reload()
    settle(page)
    watch.check(page.evaluate("() => document.documentElement.lang") == "fr", page.url, "language chosen in the palette lost on reload")
    page.keyboard.press("Control+k")
    page.keyboard.type("english")
    pick_option(page, page.get_by_role("dialog"), "Switch to English")
    page.wait_for_function("() => document.documentElement.lang === 'en'")


def pick_option(page: Page, dlg: Locator, label: str) -> None:
    """Arrow down to the option containing `label`, then Enter."""
    expect(dlg.get_by_role("option", name=re.compile(re.escape(label), re.I)).first).to_be_visible()
    for _ in range(15):
        sel = dlg.locator("[role=option][aria-selected=true]").first
        if sel.count() and label.lower() in sel.inner_text().lower():
            break
        page.keyboard.press("ArrowDown")
    page.keyboard.press("Enter")


def skip_link(ctx: Ctx, page: Page, watch: Watch) -> None:
    page.goto("/servers")
    settle(page)
    page.keyboard.press("Tab")
    first = page.evaluate(_FOCUS_DESC)
    watch.check(bool(re.search("skip|content", first, re.I)), page.url, f"first Tab stop is {first!r}, no skip link")


def run(ctx: Ctx, watch: Watch) -> None:
    page = admin_page(ctx, watch)
    run_steps(ctx, page, watch, "a11y", [sheet_keyboard, menu_and_confirm_keyboard, palette, skip_link])
    page.context.close()
