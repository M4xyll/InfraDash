"""IPAM: create a subnet, allocate the next free address, assign from the grid,
edit and release an address, delete the subnet."""

from __future__ import annotations

import re

from playwright.sync_api import Page, expect

from harness import ui
from harness.session import Ctx, admin_page, check_i18n, settle, visit
from harness.steps import run_steps
from harness.watch import Watch

CIDR = "172.16.50.0/26"


def subnet_id(ctx: Ctx) -> str | None:
    items = ctx.api().get("/api/v1/ipam/subnets?q=172.16.50")["items"]
    return items[0]["id"] if items else None


def create_subnet(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/ipam?create=1")
    sheet = ui.dialog(page)
    ui.fill(sheet, "Network (CIDR)", "172.16.50.7/26")
    ui.fill(sheet, "Name", "E2E lab net")
    ui.fill(sheet, "Gateway", "172.16.50.1")
    ui.fill(sheet, "VLAN ID", "50")
    ui.add_tags(sheet, "DNS servers", ["172.16.50.2"])
    ui.pick(sheet, "Location", "Paris", root=page)
    ui.pick(sheet, "Routed to", "pve-01", root=page)
    check_i18n(page, watch)
    ctx.shot(page, "ipam-subnet-create")
    ui.submit(sheet, "Add subnet")
    ui.expect_closed(page)
    sid = subnet_id(ctx)
    if not watch.check(sid is not None, page.url, "subnet not created"):
        return
    s = ctx.api().get(f"/api/v1/ipam/subnets/{sid}")
    watch.check(s["cidr"] == CIDR, page.url, f"cidr not normalised: {s['cidr']}")
    watch.check(s["vlan_id"] == 50 and s["gateway"] == "172.16.50.1", page.url, f"vlan/gateway: {s['vlan_id']} {s['gateway']}")
    watch.check(s["dns_servers"] == ["172.16.50.2"], page.url, f"dns: {s['dns_servers']}")
    watch.check((s["routed_to"] or {}).get("name") == "pve-01", page.url, f"routed_to: {s['routed_to']}")


def allocate_next(ctx: Ctx, page: Page, watch: Watch) -> None:
    sid = subnet_id(ctx)
    visit(ctx, page, watch, f"/ipam/subnets/{sid}")
    ctx.shot(page, "ipam-subnet-new")
    page.get_by_role("button", name=re.compile("^Allocate next free")).first.click()
    dlg = ui.dialog(page)
    ui.pick(dlg, "Asset", "web-02", root=page)
    ui.fill(dlg, "DNS name", "api.example.test")
    check_i18n(page, watch)
    ui.submit(dlg, "Allocate")
    ui.toast(page, re.compile(r"172\.16\.50\.2 allocated|172\.16\.50\.3 allocated"))
    settle(page)
    addrs = ctx.api().get(f"/api/v1/ipam/addresses?subnet_id={sid}")["items"]
    # .1 is the gateway; .2 is only a DNS server, still free.
    watch.check([a["address"] for a in addrs] == ["172.16.50.2"], page.url, f"allocated: {[a['address'] for a in addrs]}")


def assign_from_grid(ctx: Ctx, page: Page, watch: Watch) -> None:
    sid = subnet_id(ctx)
    visit(ctx, page, watch, f"/ipam/subnets/{sid}")
    cell = page.get_by_role("gridcell", name=re.compile(r"^172\.16\.50\.10\b"))
    # A free cell opens the assign dialog directly ("Free: click to assign").
    cell.click()
    dlg = ui.dialog(page)
    expect(dlg).to_be_visible()
    ctx.shot(page, "ipam-grid-assign-dialog")
    expect(dlg).to_contain_text("172.16.50.10")
    ui.pick(dlg, "Asset", "db-replica", root=page)
    ui.fill(dlg, "Interface", "ens18")
    ui.fill(dlg, "MAC address", "52:54:00:12:34:56")
    check_i18n(page, watch)
    ui.submit(dlg, "Save address")
    ui.expect_closed(page)
    settle(page)
    a = ctx.api().get("/api/v1/ipam/addresses?q=172.16.50.10")["items"]
    if watch.check(len(a) == 1, page.url, "grid assignment not saved"):
        watch.check((a[0]["asset"] or {}).get("name") == "db-replica" and a[0]["mac"] == "52:54:00:12:34:56", page.url, f"assigned row: {a[0]}")
    # Keyboard: the grid is navigable with arrows and Enter opens the editor.
    cell = page.get_by_role("gridcell", name=re.compile(r"^172\.16\.50\.10\b"))
    cell.focus()
    page.keyboard.press("ArrowRight")
    page.keyboard.press("Enter")
    dlg = ui.dialog(page)
    if watch.check(dlg.count() > 0 and "172.16.50.11" in dlg.inner_text(), page.url, "Enter on a free cell did not open the assign dialog for .11"):
        page.keyboard.press("Escape")
        ui.expect_closed(page)
    # List view of the map.
    page.get_by_role("button", name="List").first.click()
    settle(page)
    check_i18n(page, watch)
    ctx.shot(page, "ipam-map-list")
    page.get_by_role("button", name="Grid").first.click()


def edit_and_release(ctx: Ctx, page: Page, watch: Watch) -> None:
    sid = subnet_id(ctx)
    visit(ctx, page, watch, f"/ipam/subnets/{sid}")
    page.get_by_role("gridcell", name=re.compile(r"^172\.16\.50\.10\b")).click()
    if not page.get_by_role("dialog").count():
        ctx.shot(page, "ipam-grid-selected-assigned")
        page.get_by_role("button", name="Edit").first.click()
    dlg = ui.dialog(page)
    ui.fill(dlg, "Description", "edited from the grid")
    ui.submit(dlg, "Save changes")
    ui.expect_closed(page)
    a = ctx.api().get("/api/v1/ipam/addresses?q=172.16.50.10")["items"][0]
    watch.check(a["description"] == "edited from the grid", page.url, f"edit: {a['description']!r}")
    page.get_by_role("gridcell", name=re.compile(r"^172\.16\.50\.10\b")).click()
    if page.get_by_role("dialog").count():
        page.keyboard.press("Escape")
        ui.expect_closed(page)
    page.get_by_role("button", name=re.compile("^Release")).first.click()
    ui.alert_dialog(page).get_by_role("button", name=re.compile("^Release")).last.click()
    settle(page)
    watch.check(not ctx.api().get("/api/v1/ipam/addresses?q=172.16.50.10")["items"], page.url, "address not released")


def addresses_tab(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/ipam")
    page.get_by_role("tab", name=re.compile("^Addresses")).click()
    settle(page)
    page.get_by_role("button", name=re.compile("^Add address")).first.click()
    dlg = ui.dialog(page)
    ui.fill(dlg, "Address", "10.10.0.77")
    ui.select(dlg, "Status", re.compile("^Reserved"), root=page) if dlg.get_by_role("combobox", name=ui.rx("Status")).count() else dlg.get_by_role("radio", name=re.compile("^Reserved")).click()
    ui.fill(dlg, "Description", "reserved via the addresses tab")
    ui.submit(dlg, "Save address")
    ui.expect_closed(page)
    a = ctx.api().get("/api/v1/ipam/addresses?q=10.10.0.77")["items"]
    if watch.check(len(a) == 1 and a[0]["status"] == "reserved", page.url, f"address tab create: {a}"):
        ctx.api().delete(f"/api/v1/ipam/addresses/{a[0]['id']}")
    # Filters on the addresses table.
    for chip in ("Assigned", "Reserved", "DHCP"):
        btn = page.get_by_role("button", name=re.compile(f"^{chip}")).or_(page.get_by_role("radio", name=re.compile(f"^{chip}")))
        if btn.count():
            btn.first.click()
            settle(page)
    check_i18n(page, watch)
    ctx.shot(page, "ipam-addresses-filtered")


def delete_subnet(ctx: Ctx, page: Page, watch: Watch) -> None:
    sid = subnet_id(ctx)
    visit(ctx, page, watch, f"/ipam/subnets/{sid}")
    page.get_by_role("button", name=re.compile("^More")).first.click()
    page.get_by_role("menuitem", name=re.compile("^Delete")).click()
    confirm = ui.alert_dialog(page)
    check_i18n(page, watch)
    typed = confirm.locator("input")
    if typed.count():
        typed.first.fill(CIDR)
    confirm.get_by_role("button", name=re.compile("^Delete")).last.click()
    page.wait_for_url(re.compile(r"/ipam$|/ipam\?"))
    watch.check(subnet_id(ctx) is None, page.url, "subnet not deleted")


def run(ctx: Ctx, watch: Watch) -> None:
    page = admin_page(ctx, watch)
    run_steps(ctx, page, watch, "ipam", [create_subnet, allocate_next, assign_from_grid, edit_and_release, addresses_tab, delete_subnet])
    page.context.close()
