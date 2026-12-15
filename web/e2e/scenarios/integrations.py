"""Integrations (schema-driven forms, test, edit with kept secrets, secrets
required again when the API URL changes, delete) and
notification channels (signed webhook delivered to a local receiver)."""

from __future__ import annotations

import hashlib
import hmac
import json
import re
import threading
from http.server import BaseHTTPRequestHandler, HTTPServer

from playwright.sync_api import Page, expect

from harness import ui
from harness.session import Ctx, admin_page, check_i18n, settle, visit
from harness.steps import run_steps
from harness.watch import Watch
from scenarios import contract

# Port 0: the OS picks a free port, so parallel stacks never collide.
RECEIVER_PORT = 0
SIGNING = "e2e-channel-signing-secret"


class _Receiver(BaseHTTPRequestHandler):
    received: list[tuple[dict, str, bytes]] = []

    def do_POST(self) -> None:  # noqa: N802 - http.server API
        body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        _Receiver.received.append((dict(self.headers), self.path, body))
        self.send_response(204)
        self.end_headers()

    def log_message(self, *_: object) -> None:
        pass


def integration(ctx: Ctx, name: str) -> dict | None:
    return next((i for i in ctx.api().get("/api/v1/integrations")["items"] if i["name"] == name), None)


def proxmox(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/integrations?create=1")
    page.get_by_role("button", name="Add Proxmox VE").click()
    dlg = ui.dialog(page)
    ui.fill(dlg, "Name", "E2E Proxmox")
    ui.fill(dlg, "API URL", "https://127.0.0.1:1")
    ui.fill(dlg, "API token ID", "infradash@pve!sync")
    ui.fill(dlg, "API token secret", "00000000-1111-2222-3333-444444444444")
    # verify_tls=false requires a fingerprint: the form must say so.
    dlg.get_by_role("switch", name="Verify the TLS certificate").click()
    with watch.expect(422, "/api/v1/integrations", "POST"):
        ui.submit(dlg, "Add integration")
        expect(dlg.get_by_text("can only be disabled when a certificate fingerprint is pinned")).to_be_visible()
    check_i18n(page, watch)
    ctx.shot(page, "integ-proxmox-fingerprint-required")
    watch.check(integration(ctx, "E2E Proxmox") is None, page.url, "verify_tls=false accepted without fingerprint")
    ui.fill(dlg, "Certificate fingerprint", ":".join(["AB"] * 32))
    ui.submit(dlg, "Add integration")
    ui.expect_closed(page)
    i = integration(ctx, "E2E Proxmox")
    if not watch.check(i is not None, page.url, "proxmox integration not created"):
        return
    watch.check(i["secret_fields_set"] == ["token_secret"] and "token_secret" not in i["config"], page.url, f"secrets: {i['secret_fields_set']} {i['config']}")
    # Test: the endpoint is unreachable, the UI shows the failure.
    card = page.locator("main li").filter(has_text="E2E Proxmox").first
    card.get_by_role("button", name=re.compile("Actions", re.I)).click()
    page.get_by_role("menuitem", name=re.compile("^Test")).click()
    dlg = ui.dialog(page)
    expect(dlg).to_contain_text(re.compile("failed|fail", re.I), timeout=20_000)
    check_i18n(page, watch)
    ctx.shot(page, "integ-proxmox-tested")
    dlg.get_by_role("button", name="Close").last.click()
    ui.expect_closed(page)
    # Edit the name; the secret must be kept.
    card.get_by_role("button", name=re.compile("Actions", re.I)).click()
    page.get_by_role("menuitem", name=re.compile("^Edit")).click()
    dlg = ui.dialog(page)
    # RF-02: another API URL makes the stored token secret required again (it
    # must not follow the integration to a new host); reverting restores it.
    ui.fill(dlg, "API URL", "https://127.0.0.2:1")
    expect(dlg.get_by_text(re.compile("enter this secret again")).first).to_be_visible()
    check_i18n(page, watch)
    ctx.shot(page, "integ-proxmox-reenter-secret")
    ui.fill(dlg, "API URL", "https://127.0.0.1:1")
    expect(dlg.get_by_text("Configured").first).to_be_visible()
    ui.fill(dlg, "Name", "E2E Proxmox renamed")
    ui.fill(dlg, "Sync interval", "120")
    ui.submit(dlg, re.compile("^Save"))
    ui.expect_closed(page)
    i = integration(ctx, "E2E Proxmox renamed")
    if watch.check(i is not None, page.url, "rename not saved"):
        watch.check(i["secret_fields_set"] == ["token_secret"] and i["sync_interval_seconds"] == 120, page.url, f"after edit: {i['secret_fields_set']} {i['sync_interval_seconds']}")
        watch.check(i["config"].get("tls_fingerprint_sha256", "").startswith("AB:AB"), page.url, f"config after edit: {i['config']}")
    card = page.locator("main li").filter(has_text="E2E Proxmox renamed").first
    card.get_by_role("switch").click()
    settle(page)
    watch.check(not integration(ctx, "E2E Proxmox renamed")["enabled"], page.url, "disable switch")
    card.get_by_role("button", name=re.compile("Actions", re.I)).click()
    page.get_by_role("menuitem", name=re.compile("^Delete")).click()
    ui.confirm(page, re.compile("^Delete"), typed="E2E Proxmox renamed")
    settle(page)
    watch.check(integration(ctx, "E2E Proxmox renamed") is None, page.url, "integration not deleted")


def generic_http(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/integrations")
    page.get_by_role("button", name=re.compile("^Add integration")).first.click()
    ui.dialog(page).get_by_role("button", name="Add Generic HTTP API").click()
    dlg = ui.dialog(page)
    check_i18n(page, watch)
    ctx.shot(page, "integ-generic-form")
    ui.fill(dlg, "Name", "E2E generic")
    ui.fill(dlg, "API URL", "http://127.0.0.1:9/attacks")
    ui.submit(dlg, "Add integration")
    if page.get_by_role("dialog").count():
        ctx.shot(page, "integ-generic-validation")
        check_i18n(page, watch)
        page.keyboard.press("Escape")
    i = integration(ctx, "E2E generic")
    if i:
        ctx.api().delete(f"/api/v1/integrations/{i['id']}")


def notifications(ctx: Ctx, page: Page, watch: Watch) -> None:
    server = HTTPServer(("127.0.0.1", RECEIVER_PORT), _Receiver)
    port = server.server_address[1]
    threading.Thread(target=server.serve_forever, daemon=True).start()
    try:
        visit(ctx, page, watch, "/notifications")
        page.get_by_role("button", name=re.compile("^Add channel")).first.click()
        dlg = ui.dialog(page)
        dlg.get_by_role("radio", name=re.compile("^Webhook")).click()
        ui.fill(dlg, "Name", "E2E receiver")
        ui.fill(dlg, "Endpoint URL", f"http://127.0.0.1:{port}/hook")
        ui.fill(dlg, "Signing secret", SIGNING)
        # Events: keep the defaults, make sure "Backup failed" is on.
        failed = dlg.get_by_role("checkbox", name="Backup failed")
        if failed.get_attribute("aria-checked") != "true":
            failed.click()
        check_i18n(page, watch)
        ctx.shot(page, "notif-create")
        ui.submit(dlg, "Add channel")
        ui.expect_closed(page)
        ch = next((c for c in ctx.api().get("/api/v1/notifications/channels")["items"] if c["name"] == "E2E receiver"), None)
        if not watch.check(ch is not None, page.url, "channel not created"):
            return
        watch.check(sorted(ch["secret_fields_set"]) == ["signing_secret", "url"], page.url, f"channel secrets {ch['secret_fields_set']}")
        watch.check("backup.failed" in ch["events"], page.url, f"channel events {ch['events']}")
        ui.row(page, "E2E receiver").get_by_role("button", name=re.compile("Actions", re.I)).click()
        page.get_by_role("menuitem", name=re.compile("^Send test")).click()
        settle(page, 1500)
        ctx.shot(page, "notif-tested")
        if watch.check(len(_Receiver.received) >= 1, page.url, "test notification not delivered"):
            headers, path, body = _Receiver.received[-1]
            sig = {k.lower(): v for k, v in headers.items()}.get("x-infradash-signature", "")
            want = "sha256=" + hmac.new(SIGNING.encode(), body, hashlib.sha256).hexdigest()
            watch.check(sig == want, page.url, f"bad signature header {sig!r}")
            payload = json.loads(body)
            watch.check(payload.get("event") == "test" and "at" in payload, page.url, f"payload {payload}")
        # A failing job triggers backup.failed through the event bus.
        job = ctx.state["ids"]["job:DB dumps"]
        before = len(_Receiver.received)
        ctx.api().post(f"/api/v1/backups/jobs/{job}/report", {"status": "failed", "message": "e2e failure"})
        page.wait_for_timeout(3000)
        watch.check(len(_Receiver.received) > before, page.url, "backup.failed not delivered to the channel")
        contract.check(ctx, watch, [("/notifications/channels", "items", "NotificationChannel")])
        ui.row(page, "E2E receiver").get_by_role("button", name=re.compile("Actions", re.I)).click()
        page.get_by_role("menuitem", name=re.compile("^Delete")).click()
        ui.confirm(page, re.compile("^Delete"), typed="E2E receiver")
        settle(page)
    finally:
        server.shutdown()
        server.server_close()


def run(ctx: Ctx, watch: Watch) -> None:
    page = admin_page(ctx, watch)
    run_steps(ctx, page, watch, "integ", [proxmox, generic_http, notifications])
    page.context.close()
