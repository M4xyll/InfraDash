"""Collects everything a page should never produce during a flow.

A `Watch` is attached to every page of a scenario. It records console
errors and warnings (React warnings included when the dev server is used),
uncaught exceptions, CSP violations, failed requests and HTTP error answers
that the flow did not announce with `watch.expect(...)`.
"""

from __future__ import annotations

import re
from contextlib import contextmanager
from dataclasses import dataclass, field
from typing import Iterator

from playwright.sync_api import ConsoleMessage, Page, Request, Response

# Injected before any page script: surfaces CSP violations as console errors
# with a stable prefix, including the ones the browser reports only as events.
_CSP_LISTENER = """
document.addEventListener('securitypolicyviolation', (e) => {
  console.error('[csp-violation] ' + e.violatedDirective + ' blocked ' + (e.blockedURI || 'inline')
    + ' at ' + (e.sourceFile || '') + ':' + (e.lineNumber || 0));
});
"""

# Browser noise that says nothing about the application.
_IGNORED_CONSOLE = [
    re.compile(r"Download the React DevTools"),
    # Chromium logs every non-2xx fetch on its own; the response hook below
    # already decides whether that status was expected.
    re.compile(r"Failed to load resource: the server responded with a status of"),
    # Provoked by the harness itself: `session.navigate` changes the URL with
    # history.pushState (a full reload per page would exhaust the realtime
    # ticket limit), which React Router reports to pages holding a blocker.
    re.compile(r"You are trying to use a blocker on a POP navigation to a location that was not created by"),
]


@dataclass
class Issue:
    """One unexpected observation."""

    kind: str  # console | pageerror | csp | http | requestfailed | i18n | check
    url: str
    detail: str

    def __str__(self) -> str:
        return f"[{self.kind}] {self.url} :: {self.detail}"


@dataclass
class _Expectation:
    status: int
    pattern: re.Pattern[str]
    method: str | None


@dataclass
class Watch:
    """Issue collector shared by the pages of one scenario."""

    name: str
    issues: list[Issue] = field(default_factory=list)
    # Signed-out pages probe the session once; that 401 is the answer the
    # SPA relies on to show the sign-in form.
    _expected: list[_Expectation] = field(
        default_factory=lambda: [_Expectation(401, re.compile(r"/api/v1/auth/me$"), "GET")]
    )

    def attach(self, page: Page) -> Page:
        page.add_init_script(_CSP_LISTENER)
        page.on("console", lambda msg: self._on_console(page, msg))
        page.on("pageerror", lambda err: self.add("pageerror", page.url, str(err)))
        page.on("response", self._on_response)
        page.on("requestfailed", self._on_request_failed)
        return page

    def add(self, kind: str, url: str, detail: str) -> None:
        issue = Issue(kind, url, detail)
        if not any(str(i) == str(issue) for i in self.issues):
            self.issues.append(issue)
            print(f"    ! {issue}")

    def check(self, condition: bool, url: str, detail: str) -> bool:
        """Record a failed functional assertion without aborting the scenario."""
        if not condition:
            self.add("check", url, detail)
        return condition

    @contextmanager
    def expect(self, status: int, url_part: str, method: str | None = None) -> Iterator[None]:
        """Declare an HTTP error status the flow provokes on purpose."""
        exp = _Expectation(status, re.compile(re.escape(url_part)), method)
        self._expected.append(exp)
        try:
            yield
        finally:
            self._expected.remove(exp)

    def _on_console(self, page: Page, msg: ConsoleMessage) -> None:
        if msg.type not in ("error", "warning"):
            return
        text = msg.text
        if any(p.search(text) for p in _IGNORED_CONSOLE):
            return
        kind = "csp" if "[csp-violation]" in text or "Content Security Policy" in text else "console"
        loc = msg.location or {}
        where = f" ({loc.get('url', '')}:{loc.get('lineNumber', '')})" if loc.get("url") else ""
        self.add(kind, page.url, f"{msg.type}: {text[:600]}{where}")

    def _on_response(self, response: Response) -> None:
        if response.status < 400:
            return
        req = response.request
        for exp in self._expected:
            if (
                exp.status == response.status
                and exp.pattern.search(response.url)
                and (exp.method is None or exp.method == req.method)
            ):
                return
        body = ""
        try:
            body = response.text()[:300]
        except Exception:  # noqa: BLE001 - body may be gone after navigation
            pass
        self.add("http", req.frame.url if req.frame else "", f"{req.method} {response.url} -> {response.status} {body}")

    def _on_request_failed(self, request: Request) -> None:
        failure = request.failure or ""
        # Aborted requests are TanStack Query cancellations on unmount or
        # navigations; they are part of normal operation.
        if "ERR_ABORTED" in failure or "NS_BINDING_ABORTED" in failure:
            return
        self.add("requestfailed", request.url, f"{request.method} {failure}")
