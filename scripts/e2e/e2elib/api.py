"""Minimal InfraDash API client (stdlib only).

Two authentication modes, matching docs/api.md: a cookie session (the client
keeps its own cookie jar and sends X-CSRF-Token on unsafe methods) or a bearer
token (API/kiosk/agent token, no CSRF).
"""

import gzip
import http.cookiejar
import json
import urllib.error
import urllib.request

UNSAFE = {"POST", "PUT", "PATCH", "DELETE"}


class Response:
    """An HTTP response with its decoded JSON body (None when not JSON)."""

    def __init__(self, status, headers, raw):
        self.status = status
        self.headers = headers
        self.raw = raw
        self.body = None
        ctype = headers.get("Content-Type", "") if headers else ""
        if raw and "json" in ctype:
            try:
                self.body = json.loads(raw)
            except ValueError:
                self.body = None

    @property
    def code(self):
        """The error code of an error body, or ''."""
        if isinstance(self.body, dict) and isinstance(self.body.get("error"), dict):
            return self.body["error"].get("code", "")
        return ""

    def __repr__(self):
        return f"<{self.status} {self.raw[:300]!r}>"


class Client:
    """One API caller: a browser-like session or a bearer token holder."""

    def __init__(self, base, bearer=None, origin=None, timeout=30):
        self.base = base.rstrip("/")
        self.bearer = bearer
        self.origin = origin
        self.timeout = timeout
        self.csrf = None
        self.jar = http.cookiejar.CookieJar()
        handlers = [urllib.request.HTTPCookieProcessor(self.jar), _NoRedirect()]
        self.opener = urllib.request.build_opener(*handlers)

    # -- transport ---------------------------------------------------------
    def request(self, method, path, body=None, headers=None, raw=None, csrf=True, gz=False):
        url = path if path.startswith("http") else self.base + path
        hdrs = {"Accept": "application/json"}
        data = raw
        if body is not None:
            data = json.dumps(body).encode()
            hdrs["Content-Type"] = "application/json"
        if gz and data is not None:
            data = gzip.compress(data)
            hdrs["Content-Encoding"] = "gzip"
        if self.bearer:
            hdrs["Authorization"] = "Bearer " + self.bearer
        elif csrf and self.csrf and method in UNSAFE:
            hdrs["X-CSRF-Token"] = self.csrf
        if self.origin:
            hdrs["Origin"] = self.origin
        hdrs.update(headers or {})
        req = urllib.request.Request(url, data=data, method=method, headers=hdrs)
        try:
            with self.opener.open(req, timeout=self.timeout) as r:
                return Response(r.status, r.headers, r.read())
        except urllib.error.HTTPError as e:
            return Response(e.code, e.headers, e.read())

    def get(self, path, **kw):
        return self.request("GET", path, **kw)

    def post(self, path, body=None, **kw):
        return self.request("POST", path, body=body, **kw)

    def patch(self, path, body=None, **kw):
        return self.request("PATCH", path, body=body, **kw)

    def put(self, path, body=None, **kw):
        return self.request("PUT", path, body=body, **kw)

    def delete(self, path, **kw):
        return self.request("DELETE", path, **kw)

    # -- session helpers ---------------------------------------------------
    def login(self, login, password):
        r = self.post("/api/v1/auth/login", {"login": login, "password": password})
        if r.status == 200 and r.body and r.body.get("me"):
            self.csrf = r.body["me"]["csrf_token"]
        return r

    def refresh_csrf(self):
        r = self.get("/api/v1/auth/me")
        if r.status == 200:
            self.csrf = r.body["csrf_token"]
        return r

    def cookie(self, name):
        for c in self.jar:
            if c.name == name:
                return c.value
        return None


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):  # noqa: D401 - keep 3xx visible
        return None
