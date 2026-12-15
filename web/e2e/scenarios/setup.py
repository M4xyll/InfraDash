"""First-run setup wizard: token step (wrong then right), account, instance."""

from __future__ import annotations

import re

from playwright.sync_api import expect

from harness.session import ADMIN, Ctx, check_i18n, settle
from harness.watch import Watch


def run(ctx: Ctx, watch: Watch) -> None:
    page = ctx.new_page(watch)
    page.goto("/")
    settle(page)
    if "/setup" not in page.url:
        print("   already set up, skipping")
        page.context.close()
        return
    check_i18n(page, watch)
    ctx.shot(page, "setup-01-token")

    # A wrong token is refused by the server on the last step only (the token
    # is checked with the account creation), so give a wrong one first and
    # expect the wizard to send the user back with the error.
    page.get_by_label("Setup token").fill("not-the-right-token-0000")
    page.get_by_role("button", name="Continue").click()

    page.get_by_label("Email address").fill(ADMIN["email"])
    page.get_by_label("Username").fill(ADMIN["username"])
    page.get_by_label("Display name").fill(ADMIN["display_name"])
    page.get_by_label(re.compile(r"^Password")).fill(ADMIN["password"])
    page.get_by_label("Confirm password").fill(ADMIN["password"])
    check_i18n(page, watch)
    ctx.shot(page, "setup-02-account")
    page.get_by_role("button", name="Continue").click()

    page.get_by_label("Instance name").fill(ADMIN["instance_name"])
    check_i18n(page, watch)
    ctx.shot(page, "setup-03-instance")
    with watch.expect(401, "/api/v1/setup", "POST"):
        page.get_by_role("button", name="Create administrator").click()
        expect(page.get_by_text(re.compile("This token does not match"))).to_be_visible()
    ctx.shot(page, "setup-04-wrong-token")

    page.get_by_label("Setup token").fill(ctx.setup_token())
    page.get_by_role("button", name="Continue").click()
    page.get_by_role("button", name="Continue").click()
    page.get_by_role("button", name="Create administrator").click()

    expect(page.get_by_role("heading", name=re.compile(f"{ADMIN['instance_name']} is ready"))).to_be_visible()
    check_i18n(page, watch)
    ctx.shot(page, "setup-05-done")
    page.get_by_role("link", name="Open the dashboard").click()
    page.wait_for_url(re.compile(r"/$"))
    settle(page)
    ctx.shot(page, "setup-06-dashboard-empty")
    page.context.storage_state(path=str(ctx.out_dir / "admin-storage.json"))
    ctx.state["admin_password"] = ADMIN["password"]
    page.context.close()
