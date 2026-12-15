"""Interactions with the design-system widgets, the way a user drives them."""

from __future__ import annotations

import re

from playwright.sync_api import Locator, Page, expect


def rx(text: str) -> re.Pattern[str]:
    """Case-insensitive pattern matching `text` at the start (labels end with ' *')."""
    return re.compile("^" + re.escape(text), re.I)


def field(page: Page | Locator, label: str) -> Locator:
    return page.get_by_label(rx(label)).first


def fill(page: Page | Locator, label: str, value: str) -> None:
    loc = field(page, label)
    loc.fill(value)


def select(page: Page | Locator, label: str, option: str | re.Pattern[str], root: Page | None = None) -> None:
    """Radix Select: open the trigger, click the option (rendered in a portal)."""
    page.get_by_role("combobox", name=rx(label)).first.click()
    (root or _page(page)).get_by_role("option", name=option).first.click()


def pick(page: Page | Locator, label: str, search: str, option: str | re.Pattern[str] | None = None, root: Page | None = None) -> None:
    """Searchable picker (location, asset, parent): open, type, choose."""
    page.get_by_role("combobox", name=rx(label)).first.click()
    p = root or _page(page)
    box = p.locator("[cmdk-input], [role=dialog] input[role=combobox], [data-radix-popper-content-wrapper] input").last
    box.fill(search)
    p.get_by_role("option", name=option or re.compile(re.escape(search), re.I)).first.click()


def add_tags(page: Page | Locator, label: str, tags: list[str]) -> None:
    box = field(page, label)
    for tag in tags:
        box.fill(tag)
        box.press("Enter")


def dialog(page: Page) -> Locator:
    """The open dialog or sheet."""
    return page.get_by_role("dialog").last


def alert_dialog(page: Page) -> Locator:
    return page.get_by_role("alertdialog").last


def confirm(page: Page, button: str | re.Pattern[str], typed: str | None = None) -> None:
    """Confirm the open alert dialog, typing the confirmation text when asked."""
    dlg = alert_dialog(page)
    expect(dlg).to_be_visible()
    box = dlg.locator("input")
    if typed is not None and box.count():
        box.first.fill(typed)
    dlg.get_by_role("button", name=button).last.click()
    expect(page.get_by_role("alertdialog")).to_have_count(0)


def submit(scope: Locator, name: str | re.Pattern[str]) -> None:
    scope.get_by_role("button", name=name).last.click()


def expect_closed(page: Page) -> None:
    expect(page.get_by_role("dialog")).to_have_count(0)


def toast(page: Page, text: str | re.Pattern[str]) -> None:
    expect(page.locator("[data-sonner-toast]").filter(has_text=text).first).to_be_visible()


def row(page: Page, text: str) -> Locator:
    return page.get_by_role("row").filter(has_text=text).first


def menu_action(page: Page, trigger: Locator, item: str | re.Pattern[str]) -> None:
    trigger.click()
    page.get_by_role("menuitem", name=item).first.click()


def _page(scope: Page | Locator) -> Page:
    return scope if isinstance(scope, Page) else scope.page
