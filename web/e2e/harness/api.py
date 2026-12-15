"""Minimal JSON client for seeding data and checking results through the API.

It signs in with a session (like the SPA) so the same CSRF and Origin rules
apply; the browser flows themselves never use it.
"""

from __future__ import annotations

import json
from typing import Any

from playwright.sync_api import APIRequestContext, Playwright

from .totp import fresh_totp


class ApiError(RuntimeError):
    """Raised when the API answers with an unexpected status."""


class Api:
    """Session-authenticated client bound to one base URL."""

    def __init__(self, pw: Playwright, base_url: str) -> None:
        self.base_url = base_url.rstrip("/")
        self._ctx: APIRequestContext = pw.request.new_context(
            base_url=self.base_url,
            extra_http_headers={"Origin": self.base_url},
        )
        self.csrf = ""

    def login(self, login: str, password: str, totp_secret: str | None = None, used: set[str] | None = None) -> dict:
        res = self.call("POST", "/api/v1/auth/login", {"login": login, "password": password})
        if res["mfa_required"]:
            if not totp_secret:
                raise ApiError("two-factor authentication required but no secret given")
            self.call("POST", "/api/v1/auth/2fa/verify", {"code": fresh_totp(totp_secret, used)})
        me = self.call("GET", "/api/v1/auth/me")
        self.csrf = me["csrf_token"]
        return me

    def call(self, method: str, path: str, body: Any = None, expect: int | tuple[int, ...] = (200, 201, 202, 204)) -> Any:
        """Send a request; raise unless the status is one of `expect`."""
        expected = (expect,) if isinstance(expect, int) else expect
        headers = {"X-CSRF-Token": self.csrf} if self.csrf and method != "GET" else {}
        kwargs: dict[str, Any] = {"method": method, "headers": headers}
        if body is not None:
            kwargs["data"] = json.dumps(body)
            headers["Content-Type"] = "application/json"
        res = self._ctx.fetch(self.base_url + path, **kwargs)
        text = res.text()
        if res.status not in expected:
            raise ApiError(f"{method} {path} -> {res.status}: {text[:500]}")
        return json.loads(text) if text else None

    def get(self, path: str) -> Any:
        return self.call("GET", path)

    def post(self, path: str, body: Any = None, expect: int | tuple[int, ...] = (200, 201, 202, 204)) -> Any:
        return self.call("POST", path, body if body is not None else {}, expect)

    def patch(self, path: str, body: Any) -> Any:
        return self.call("PATCH", path, body)

    def put(self, path: str, body: Any) -> Any:
        return self.call("PUT", path, body)

    def delete(self, path: str) -> Any:
        return self.call("DELETE", path)

    def dispose(self) -> None:
        self._ctx.dispose()
