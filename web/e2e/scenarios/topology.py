"""Topology: auto-arrange, drag a node, save as a layout, reload and check the
position persisted; node details panel; filters; layout menu."""

from __future__ import annotations

import re

from playwright.sync_api import Page, expect

from harness import ui
from harness.session import Ctx, admin_page, check_i18n, settle, visit
from harness.steps import run_steps
from harness.watch import Watch
from scenarios import contract

NODE = ".react-flow__node"


def node_pos(page: Page, node_id: str) -> tuple[float, float] | None:
    """Flow coordinates of a node, from its transform."""
    style = page.locator(f'{NODE}[data-id="{node_id}"]').get_attribute("style") or ""
    m = re.search(r"translate\(([-\d.]+)px,\s*([-\d.]+)px\)", style)
    return (float(m.group(1)), float(m.group(2))) if m else None


def wait_graph(page: Page) -> None:
    expect(page.locator(NODE).first).to_be_visible(timeout=20_000)
    settle(page, 800)


def layout_flow(ctx: Ctx, page: Page, watch: Watch) -> None:
    for l in ctx.api().get("/api/v1/topology/layouts")["items"]:
        if l["name"].startswith("E2E"):
            ctx.api().delete(f"/api/v1/topology/layouts/{l['id']}")
    visit(ctx, page, watch, "/topology")
    wait_graph(page)
    page.get_by_role("button", name="Auto-arrange").click()
    settle(page, 1200)
    ctx.shot(page, "topo-auto-arranged", full_page=False)

    server_id = f"server:{ctx.state['ids']['asset:pve-02']}"
    node = page.locator(f'{NODE}[data-id="{server_id}"]')
    before = node_pos(page, server_id)
    box = node.bounding_box()
    if not watch.check(box is not None and before is not None, page.url, "server node not rendered"):
        return
    page.mouse.move(box["x"] + box["width"] / 2, box["y"] + 12)
    page.mouse.down()
    page.mouse.move(box["x"] + box["width"] / 2 + 120, box["y"] + 90, steps=12)
    page.mouse.up()
    settle(page, 500)
    after = node_pos(page, server_id)
    watch.check(after is not None and after != before, page.url, f"drag did not move the node: {before} -> {after}")
    expect(page.get_by_text("Unsaved changes")).to_be_visible()

    page.get_by_role("button", name=re.compile("^Save layout")).click()
    dlg = ui.dialog(page)
    ui.fill(dlg, "Name", "E2E wall screen")
    check_i18n(page, watch)
    ctx.shot(page, "topo-save-dialog", full_page=False)
    ui.submit(dlg, "Save layout")
    ui.expect_closed(page)
    ui.toast(page, re.compile("E2E wall screen"))
    layouts = [l for l in ctx.api().get("/api/v1/topology/layouts")["items"] if l["name"] == "E2E wall screen"]
    if not watch.check(len(layouts) == 1, page.url, "layout not created"):
        return
    saved = layouts[0]["positions"].get(server_id)
    watch.check(saved is not None and after is not None and abs(saved["x"] - after[0]) < 1 and abs(saved["y"] - after[1]) < 1, page.url, f"saved position {saved} != rendered {after}")

    page.reload()
    wait_graph(page)
    menu = page.get_by_role("button", name=re.compile("^Layout:"))
    if "E2E wall screen" not in menu.inner_text():
        menu.click()
        page.get_by_role("menuitemradio", name=re.compile("E2E wall screen")).or_(page.get_by_role("menuitem", name=re.compile("E2E wall screen"))).first.click()
        settle(page, 800)
    reloaded = node_pos(page, server_id)
    watch.check(reloaded is not None and after is not None and abs(reloaded[0] - after[0]) < 1 and abs(reloaded[1] - after[1]) < 1, page.url, f"position not persisted after reload: {after} -> {reloaded}")
    ctx.shot(page, "topo-reloaded", full_page=False)

    # Set as default, then delete through the menu.
    page.get_by_role("button", name=re.compile("^Layout:")).click()
    # The first layout may already have been promoted to default.
    set_default = page.get_by_role("menuitem", name=re.compile("^Set as default"))
    if set_default.count():
        set_default.click()
    else:
        page.keyboard.press("Escape")
    settle(page)
    watch.check(ctx.api().get(f"/api/v1/topology/layouts/{layouts[0]['id']}")["is_default"], page.url, "set default failed")
    contract.check(ctx, watch, [("/topology/layouts", "items", "TopologyLayout"), (f"/topology/layouts/{layouts[0]['id']}", "object", "TopologyLayout")])
    page.get_by_role("button", name=re.compile("^Layout:")).click()
    page.get_by_role("menuitem", name=re.compile("^Delete layout")).click()
    check_i18n(page, watch)
    ui.confirm(page, re.compile("^Delete"))
    settle(page)
    watch.check(not [l for l in ctx.api().get("/api/v1/topology/layouts")["items"] if l["name"] == "E2E wall screen"], page.url, "layout not deleted")


def details_panel(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/topology")
    wait_graph(page)
    vm_id = f"vm:{ctx.state['ids']['asset:db-primary']}"
    page.locator(f'{NODE}[data-id="{vm_id}"]').click()
    settle(page)
    panel = page.get_by_role("complementary").or_(page.locator("aside")).last
    expect(panel).to_contain_text("db-primary")
    check_i18n(page, watch)
    ctx.shot(page, "topo-node-panel", full_page=False)
    page.keyboard.press("Escape")
    # Search highlights a node.
    page.get_by_role("searchbox", name="Find a node").fill("10.10.0.31")
    page.keyboard.press("Enter")
    settle(page)
    ctx.shot(page, "topo-search", full_page=False)
    # Filters: hide containers.
    page.get_by_role("button", name="Filters").click()
    check_i18n(page, watch)
    item = page.get_by_role("menuitemcheckbox", name=re.compile("Containers", re.I))
    if watch.check(item.count() > 0, page.url, "no containers filter"):
        before = page.locator(NODE).count()
        item.first.click()
        page.keyboard.press("Escape")
        settle(page, 800)
        watch.check(page.locator(NODE).count() < before, page.url, "hiding containers kept the same node count")
    page.get_by_role("button", name="Left to right").click()
    settle(page, 1000)
    page.get_by_role("button", name="Legend").click()
    check_i18n(page, watch)
    ctx.shot(page, "topo-legend-lr", full_page=False)
    page.keyboard.press("Escape")


def run(ctx: Ctx, watch: Watch) -> None:
    page = admin_page(ctx, watch)
    run_steps(ctx, page, watch, "topo", [layout_flow, details_panel])
    page.context.close()
