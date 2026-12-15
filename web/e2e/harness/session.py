"""Browser contexts, sign-in and page visits shared by every scenario."""

from __future__ import annotations

import json
import os
import re
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

from playwright.sync_api import Browser, BrowserContext, Page, Playwright, expect

from .api import Api
from .i18n_scan import scan_label_in_name, scan_raw_keys
from .totp import fresh_totp
from .watch import Watch

ADMIN = {
    "email": "admin@example.test",
    "username": "admin",
    "display_name": "Ada Admin",
    "password": "correct horse battery staple 42",
    "instance_name": "E2E Lab",
}


@dataclass
class Ctx:
    """Everything a scenario needs: browser, API client, persisted state."""

    pw: Playwright
    browser: Browser
    base_url: str
    out_dir: Path
    state_file: Path
    server_log: Path | None
    state: dict[str, Any] = field(default_factory=dict)
    used_codes: set[str] = field(default_factory=set)
    _api: Api | None = None

    # -- state -----------------------------------------------------------
    def load_state(self) -> None:
        if self.state_file.exists():
            self.state = json.loads(self.state_file.read_text())
        self.used_codes = set(self.state.get("used_codes", []))

    def save_state(self) -> None:
        self.state["used_codes"] = sorted(self.used_codes)[-20:]
        self.state_file.parent.mkdir(parents=True, exist_ok=True)
        self.state_file.write_text(json.dumps(self.state, indent=2))

    @property
    def admin_password(self) -> str:
        return self.state.get("admin_password", ADMIN["password"])

    @property
    def totp_secret(self) -> str | None:
        return self.state.get("totp_secret")

    # -- API -------------------------------------------------------------
    def api(self) -> Api:
        """Admin API client (signed in once, re-used)."""
        if self._api is None:
            self._api = Api(self.pw, self.base_url)
            self._api.login(ADMIN["username"], self.admin_password, self.totp_secret, self.used_codes)
            self.save_state()
        return self._api

    def reset_api(self) -> None:
        if self._api is not None:
            self._api.dispose()
        self._api = None

    # -- browser ---------------------------------------------------------
    def new_context(
        self,
        *,
        width: int = 1440,
        height: int = 900,
        color_scheme: str = "dark",
        locale: str = "en-US",
        storage_state: str | None = None,
    ) -> BrowserContext:
        context = self.browser.new_context(
            base_url=self.base_url,
            viewport={"width": width, "height": height},
            color_scheme=color_scheme,  # type: ignore[arg-type]
            locale=locale,
            storage_state=storage_state,
            permissions=["clipboard-read", "clipboard-write"],
        )
        context.set_default_timeout(15_000)
        return context

    def new_page(self, watch: Watch, **kwargs: Any) -> Page:
        return watch.attach(self.new_context(**kwargs).new_page())

    def shot(self, page: Page, name: str, full_page: bool = True) -> None:
        self.out_dir.mkdir(parents=True, exist_ok=True)
        safe = re.sub(r"[^a-zA-Z0-9_.-]+", "_", name)
        page.screenshot(path=str(self.out_dir / f"{safe}.png"), full_page=full_page)

    def setup_token(self) -> str:
        token = os.environ.get("INFRADASH_E2E_SETUP_TOKEN")
        if token:
            return token
        if not self.server_log or not self.server_log.exists():
            raise RuntimeError("set INFRADASH_E2E_SETUP_TOKEN or --server-log")
        matches = re.findall(r"Setup token:\s+(\S+?)\"?$", self.server_log.read_text(), re.M)
        if not matches:
            raise RuntimeError("no setup token in the server log")
        return matches[-1]


def settle(page: Page, extra_ms: int = 300) -> None:
    """Wait until the SPA is idle: network quiet and no skeletons left."""
    try:
        page.wait_for_load_state("networkidle", timeout=10_000)
    except Exception:  # noqa: BLE001 - live pages may keep polling
        pass
    try:
        page.wait_for_function(
            "() => !document.querySelector('[data-slot=skeleton], .animate-pulse[aria-hidden]')",
            timeout=8_000,
        )
    except Exception:  # noqa: BLE001 - some pages keep a pulsing indicator
        pass
    page.wait_for_timeout(extra_ms)


def navigate(page: Page, path: str) -> None:
    """Client-side navigation, like a click on a link.

    A full reload per page would open a new realtime connection each time and
    soon hit the per-user ticket rate limit, which no real user does.
    """
    if not page.url.startswith("http") or "/login" in page.url or "/setup" in page.url:
        page.goto(path)
        return
    page.evaluate(
        "(p) => { window.history.pushState(null, '', p); window.dispatchEvent(new PopStateEvent('popstate')) }",
        path,
    )


def visit(ctx: Ctx, page: Page, watch: Watch, path: str, shot: str | None = None) -> None:
    """Open `path`, wait for it to settle, scan for raw i18n keys, screenshot."""
    navigate(page, path)
    settle(page)
    check_i18n(page, watch)
    if shot:
        ctx.shot(page, shot)


def check_i18n(page: Page, watch: Watch) -> None:
    """Raw i18n keys and label-in-name mismatches on the current page."""
    for raw in scan_raw_keys(page):
        watch.add("i18n", page.url, raw)
    for mismatch in scan_label_in_name(page):
        watch.add("a11y", re.sub(r"[0-9a-f-]{36}", ":id", page.url), mismatch)


def login_ui(ctx: Ctx, page: Page, login: str, password: str, totp_secret: str | None = None) -> None:
    """Sign in through the login page (and the 2FA page when enabled)."""
    page.goto("/login")
    page.get_by_label(re.compile("^(Email or username|E-mail ou nom d.utilisateur|Adresse e-mail ou nom d.utilisateur)", re.I)).fill(login)
    page.locator("input[type=password]").first.fill(password)
    page.locator("form button[type=submit]").click()
    if totp_secret:
        page.wait_for_url(re.compile(r"/login/2fa"))
        code = fresh_totp(totp_secret, ctx.used_codes)
        ctx.save_state()
        page.locator("input[autocomplete=one-time-code], input[inputmode=numeric]").first.click()
        page.keyboard.type(code)
        # The OTP input submits itself when the last digit is typed; click
        # the button only if it is still there.
        try:
            page.wait_for_url(re.compile(r"^(?!.*/login).*$"), timeout=5_000)
        except Exception:  # noqa: BLE001
            page.locator("form button[type=submit]").click()
    page.wait_for_url(re.compile(r"^(?!.*/login).*$"))
    settle(page)


def admin_page(ctx: Ctx, watch: Watch, **kwargs: Any) -> Page:
    """A signed-in admin page, re-using a saved browser session when possible."""
    state_path = ctx.out_dir / "admin-storage.json"
    page = ctx.new_page(watch, storage_state=str(state_path) if state_path.exists() else None, **kwargs)
    page.goto("/")
    settle(page)
    if "/login" in page.url:
        login_ui(ctx, page, ADMIN["username"], ctx.admin_password, ctx.totp_secret)
        page.context.storage_state(path=str(state_path))
    return page


def expect_heading(page: Page, text: str | re.Pattern[str]) -> None:
    expect(page.get_by_role("heading", level=1)).to_contain_text(text)
