"""Servers, VMs, containers and locations: create/edit/delete through the UI."""

from __future__ import annotations

import re

from playwright.sync_api import Page, expect

from harness import ui
from harness.session import Ctx, admin_page, check_i18n, settle, visit
from harness.steps import run_steps
from harness.watch import Watch

GiB = 1024**3


def eventually(cond, timeout_s: float = 5.0) -> bool:
    """Poll `cond` (debounced searches settle a moment after the network)."""
    import time

    end = time.monotonic() + timeout_s
    while time.monotonic() < end:
        if cond():
            return True
        time.sleep(0.2)
    return cond()


def find_asset(ctx: Ctx, name: str) -> dict | None:
    items = ctx.api().get(f"/api/v1/assets?q={name}&limit=50")["items"]
    return next((a for a in items if a["name"] == name), None)


def create_location(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/locations")
    page.get_by_role("button", name=re.compile("^Add location")).first.click()
    sheet = ui.dialog(page)
    ui.fill(sheet, "Name", "Frankfurt FRA-2")
    ui.select(sheet, "Kind", "Colocation", root=page)
    ui.fill(sheet, "Provider", "Interxion")
    ui.fill(sheet, "City", "Frankfurt")
    ui.fill(sheet, "Country", "DE")
    check_i18n(page, watch)
    ctx.shot(page, "inv-location-create")
    ui.submit(sheet, re.compile("^(Create|Add)"))
    ui.expect_closed(page)
    expect(page.get_by_text("Frankfurt FRA-2").first).to_be_visible()
    loc = next(l for l in ctx.api().get("/api/v1/locations?q=Frankfurt")["items"])
    watch.check(loc["kind"] == "colocation" and loc["country_code"] == "DE", page.url, f"location saved wrong: {loc}")
    ctx.state.setdefault("ids", {})["loc:Frankfurt FRA-2"] = loc["id"]


def create_server(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/servers?create=1")
    sheet = ui.dialog(page)
    expect(sheet).to_be_visible()
    ui.fill(sheet, "Name", "fra-dedi-1")
    ui.fill(sheet, "Hostname", "fra-dedi-1.example.test")
    ui.select(sheet, "Type", "Dedicated", root=page)
    ui.pick(sheet, "Location", "Frankfurt", root=page)
    ui.fill(sheet, "CPU cores", "16")
    ui.fill(sheet, "CPU model", "Intel Xeon E-2388G")
    ui.fill(sheet, "Memory", "64")
    ui.fill(sheet, "Disk", "2")
    sheet.get_by_role("combobox", name="Unit").nth(1).click()
    page.get_by_role("option", name="TiB").click()
    ui.fill(sheet, "Operating system", "Debian 13")
    ui.fill(sheet, "Provider", "Hetzner")
    ui.fill(sheet, "Uplink capacity", "1000")
    ui.fill(sheet, "Management URL", "https://fra-dedi-1.example.test")
    ui.fill(sheet, "Monthly cost", "49.90")
    ui.select(sheet, "Currency", "EUR", root=page)
    ui.add_tags(sheet, "Tags", ["prod", "Fra"])
    sheet.get_by_role("button", name="Add entry").click()
    sheet.get_by_placeholder("rack").last.fill("contract")
    sheet.get_by_placeholder("B12-U24").last.fill("HZ-12345")
    ui.fill(sheet, "Description", "Created by the browser E2E test.")
    check_i18n(page, watch)
    ctx.shot(page, "inv-server-create-filled")
    ui.submit(sheet, "Create")
    ui.expect_closed(page)
    watch.check("create=1" not in page.url, page.url, "?create=1 kept after the sheet closed")
    settle(page)
    a = find_asset(ctx, "fra-dedi-1")
    if not watch.check(a is not None, page.url, "server fra-dedi-1 not created"):
        return
    expected = {
        "kind": "server",
        "subtype": "dedicated",
        "cpu_cores": 16,
        "memory_bytes": 64 * GiB,
        "disk_bytes": 2 * 1024**4,
        "bandwidth_capacity_mbps": 1000,
        "monthly_cost_cents": 4990,
        "currency": "EUR",
        "tags": ["fra", "prod"],
        "attributes": {"contract": "HZ-12345"},
    }
    for k, v in expected.items():
        got = sorted(a[k]) if isinstance(v, list) else a[k]
        watch.check(got == v, page.url, f"server {k}: expected {v!r}, got {a[k]!r}")
    watch.check((a["location"] or {}).get("name") == "Frankfurt FRA-2", page.url, f"server location: {a['location']}")


def create_vm_and_container(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/vms")
    page.get_by_role("button", name=re.compile("^Add (VM|virtual machine)", re.I)).first.click()
    sheet = ui.dialog(page)
    ui.fill(sheet, "Name", "fra-vm-1")
    ui.select(sheet, "Type", "VPS", root=page)
    ui.pick(sheet, "Host server", "fra-dedi", root=page)
    ui.fill(sheet, "Memory", "4")
    check_i18n(page, watch)
    ui.submit(sheet, "Create")
    ui.expect_closed(page)
    vm = find_asset(ctx, "fra-vm-1")
    if watch.check(vm is not None, page.url, "vm not created"):
        watch.check((vm["parent"] or {}).get("name") == "fra-dedi-1", page.url, f"vm parent: {vm['parent']}")
        watch.check((vm["location"] or {}).get("name") == "Frankfurt FRA-2", page.url, f"vm inherited location: {vm['location']}")

    visit(ctx, page, watch, "/containers?create=1")
    sheet = ui.dialog(page)
    ui.fill(sheet, "Name", "fra-nginx")
    ui.pick(sheet, "Host", "fra-vm", root=page)
    ui.fill(sheet, "Image", "nginx:1.29-alpine")
    ui.submit(sheet, "Create")
    ui.expect_closed(page)
    c = find_asset(ctx, "fra-nginx")
    if watch.check(c is not None, page.url, "container not created"):
        watch.check(c["image"] == "nginx:1.29-alpine", page.url, f"container image: {c['image']}")


def filters(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/servers")
    search = page.get_by_placeholder(re.compile("Search servers"))
    search.fill("rbx")
    rows = page.locator("tbody tr")
    eventually(lambda: rows.count() == 2)
    watch.check(rows.count() == 2, page.url, f"search 'rbx' shows {rows.count()} rows, expected 2")
    search.fill("")
    # The search is debounced: wait for it to leave the URL before filtering.
    eventually(lambda: "q=" not in page.url)
    settle(page)
    page.get_by_role("radio", name=re.compile("^Up")).first.click() if page.get_by_role("radio", name=re.compile("^Up")).count() else page.get_by_role("button", name=re.compile("^Up")).first.click()
    settle(page)
    watch.check("status=up" in page.url, page.url, "status chip does not reach the URL")
    eventually(lambda: rows.count() >= 1 and all("Up" in t for t in rows.all_inner_texts()))
    texts = rows.all_inner_texts()
    watch.check(all("Up" in t for t in texts) and len(texts) >= 1, page.url, f"status filter rows: {texts}")
    ctx.shot(page, "inv-servers-filter-up")
    # Tag filter through the URL, as links from tags do.
    visit(ctx, page, watch, "/servers?tag=hypervisor")
    eventually(lambda: rows.count() == 2)
    watch.check(rows.count() == 2, page.url, f"tag filter shows {rows.count()} rows, expected 2")
    # Views: cards and tree.
    for view in ("Cards", "Tree", "Table"):
        btn = page.get_by_role("radio", name=re.compile(view, re.I))
        if btn.count():
            btn.first.click()
            settle(page)
            check_i18n(page, watch)
            ctx.shot(page, f"inv-servers-view-{view}")


def edit_and_maintenance(ctx: Ctx, page: Page, watch: Watch) -> None:
    a = find_asset(ctx, "fra-dedi-1")
    if not a:
        return
    visit(ctx, page, watch, f"/assets/{a['id']}")
    page.get_by_role("button", name=re.compile("^Edit$")).first.click()
    sheet = ui.dialog(page)
    ui.fill(sheet, "Description", "Edited by the browser E2E test.")
    ui.fill(sheet, "CPU cores", "24")
    ui.submit(sheet, re.compile("^Save"))
    ui.expect_closed(page)
    settle(page)
    a2 = find_asset(ctx, "fra-dedi-1")
    watch.check(a2["cpu_cores"] == 24 and a2["description"].startswith("Edited"), page.url, f"edit not saved: {a2['cpu_cores']} {a2['description']!r}")
    watch.check(a2["location_id"] == a["location_id"], page.url, "edit changed the location")
    page.get_by_role("button", name=re.compile("^Start maintenance")).first.click()
    settle(page)
    confirm = page.get_by_role("alertdialog")
    if confirm.count():
        confirm.get_by_role("button", name=re.compile("maintenance", re.I)).last.click()
        settle(page)
    expect(page.get_by_role("button", name=re.compile("^End maintenance")).first).to_be_visible()
    ctx.shot(page, "inv-server-maintenance")
    page.get_by_role("button", name=re.compile("^End maintenance")).first.click()
    settle(page)
    confirm = page.get_by_role("alertdialog")
    if confirm.count():
        confirm.get_by_role("button", name=re.compile("maintenance", re.I)).last.click()
        settle(page)


def delete_assets(ctx: Ctx, page: Page, watch: Watch) -> None:
    a = find_asset(ctx, "fra-dedi-1")
    if not a:
        return
    visit(ctx, page, watch, f"/assets/{a['id']}")
    page.get_by_role("button", name=re.compile("^(More actions|More)$")).first.click()
    page.get_by_role("menuitem", name=re.compile("^Delete")).click()
    confirm = page.get_by_role("alertdialog")
    expect(confirm).to_be_visible()
    check_i18n(page, watch)
    ctx.shot(page, "inv-server-delete-confirm")
    # Deleting a server with children asks to type its name.
    typed = confirm.locator("input")
    if typed.count():
        typed.first.fill("fra-dedi-1")
    confirm.get_by_role("button", name=re.compile("^Delete")).last.click()
    page.wait_for_url(re.compile(r"/servers"))
    settle(page)
    for name in ("fra-dedi-1", "fra-vm-1", "fra-nginx"):
        watch.check(find_asset(ctx, name) is None, page.url, f"{name} still exists after deleting its server")


def delete_location(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/locations")
    r = ui.row(page, "Frankfurt FRA-2")
    if not r.count():
        r = page.locator("li, article, [data-row]").filter(has_text="Frankfurt FRA-2").first
    r.get_by_role("button", name=re.compile("(actions|More)", re.I)).first.click()
    page.get_by_role("menuitem", name=re.compile("^Delete")).click()
    ui.alert_dialog(page).get_by_role("button", name=re.compile("^Delete")).last.click()
    settle(page)
    watch.check(not ctx.api().get("/api/v1/locations?q=Frankfurt")["items"], page.url, "location not deleted")


def run(ctx: Ctx, watch: Watch) -> None:
    page = admin_page(ctx, watch)
    run_steps(ctx, page, watch, "inv", [create_location, create_server, create_vm_and_container, filters, edit_and_maintenance, delete_assets, delete_location])
    page.context.close()
