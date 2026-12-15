"""Storage pools (+ allocations on the pool page) and backup targets/jobs."""

from __future__ import annotations

import re

from playwright.sync_api import Page, expect

from harness import ui
from harness.session import Ctx, admin_page, check_i18n, settle, visit
from harness.steps import run_steps
from harness.watch import Watch

GiB = 1024**3
TiB = 1024**4


def pool(ctx: Ctx, name: str) -> dict | None:
    return next((p for p in ctx.api().get(f"/api/v1/storage/pools?q={name}")["items"] if p["name"] == name), None)


def create_pool(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/storage")
    page.get_by_role("button", name=re.compile("^Add pool")).first.click()
    dlg = ui.dialog(page)
    ui.fill(dlg, "Name", "e2e-nvme")
    ui.select(dlg, "Type", "ZFS", root=page)
    ui.fill(dlg, "Total capacity", "3.5")
    dlg.get_by_role("combobox", name="Unit").first.click()
    page.get_by_role("option", name="TiB").click()
    ui.fill(dlg, "Used", "900")
    ui.add_tags(dlg, "Content", ["images", "rootdir"])
    ui.pick(dlg, "Host", "pve-02", root=page)
    ui.fill(dlg, "Notes", "mirror of 2 x 3.84 TB")
    check_i18n(page, watch)
    ctx.shot(page, "storage-pool-create")
    ui.submit(dlg, "Add pool")
    ui.expect_closed(page)
    p = pool(ctx, "e2e-nvme")
    if watch.check(p is not None, page.url, "pool not created"):
        watch.check(p["total_bytes"] == int(3.5 * TiB) and p["used_bytes"] == 900 * GiB, page.url, f"pool sizes {p['total_bytes']} {p['used_bytes']}")
        watch.check(sorted(p["content"]) == ["images", "rootdir"], page.url, f"pool content {p['content']}")
        watch.check((p["asset"] or {}).get("name") == "pve-02", page.url, f"pool asset {p['asset']}")


def pool_page(ctx: Ctx, page: Page, watch: Watch) -> None:
    p = pool(ctx, "e2e-nvme")
    visit(ctx, page, watch, f"/storage/pools/{p['id']}", shot="storage-pool-detail")
    page.get_by_role("button", name=re.compile("^Add allocation")).first.click()
    dlg = ui.dialog(page)
    ui.fill(dlg, "Name", "vm-200-disk-0")
    ui.pick(dlg, "Used by", "ci-runner", root=page)
    ui.fill(dlg, "Size", "250")
    check_i18n(page, watch)
    ui.submit(dlg, re.compile("^(Add allocation|Add|Create)$"))
    ui.expect_closed(page)
    settle(page)
    allocs = ctx.api().get(f"/api/v1/storage/allocations?pool_id={p['id']}")["items"]
    watch.check(len(allocs) == 1 and allocs[0]["size_bytes"] == 250 * GiB, page.url, f"allocations: {allocs}")
    expect(page.get_by_text("vm-200-disk-0").first).to_be_visible()
    ctx.shot(page, "storage-pool-with-allocation")
    # Edit the pool from its page (More menu).
    page.get_by_role("button", name=re.compile("^More")).first.click()
    page.get_by_role("menuitem", name=re.compile("^Edit")).click()
    dlg = ui.dialog(page)
    ui.fill(dlg, "Notes", "edited")
    ui.submit(dlg, re.compile("^Save"))
    ui.expect_closed(page)
    p2 = pool(ctx, "e2e-nvme")
    watch.check(p2["notes"] == "edited", page.url, f"pool notes {p2['notes']!r}")
    # Delete the allocation through its row menu.
    ui.row(page, "vm-200-disk-0").get_by_role("button", name=re.compile("Actions", re.I)).click()
    page.get_by_role("menuitem", name=re.compile("^Delete")).click()
    ui.confirm(page, re.compile("^Delete"))
    settle(page)
    watch.check(not ctx.api().get(f"/api/v1/storage/allocations?pool_id={p['id']}")["items"], page.url, "allocation not deleted")


def delete_pool(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/storage")
    page.get_by_role("button", name="Actions for e2e-nvme").click()
    page.get_by_role("menuitem", name=re.compile("^Delete")).click()
    ui.confirm(page, re.compile("^Delete"), typed="e2e-nvme")
    settle(page)
    watch.check(pool(ctx, "e2e-nvme") is None, page.url, "pool not deleted")


def backups(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/backups")
    page.get_by_role("button", name=re.compile("^Add target")).first.click()
    dlg = ui.dialog(page)
    ui.fill(dlg, "Name", "E2E SFTP box")
    ui.select(dlg, "Type", "SFTP", root=page)
    ui.fill(dlg, "Endpoint", "sftp://backup.example.test:22/srv")
    ui.fill(dlg, "Total capacity", "2")
    dlg.get_by_role("combobox", name="Unit").first.click()
    page.get_by_role("option", name="TiB").click()
    ui.fill(dlg, "Used", "1500")
    check_i18n(page, watch)
    ctx.shot(page, "backups-target-create")
    ui.submit(dlg, re.compile("^(Add target|Create)$"))
    ui.expect_closed(page)
    targets = [t for t in ctx.api().get("/api/v1/backups/targets?q=E2E")["items"] if t["name"] == "E2E SFTP box"]
    if not watch.check(len(targets) == 1, page.url, "backup target not created"):
        return
    t = targets[0]
    watch.check(t["type"] == "sftp" and t["total_bytes"] == 2 * TiB and t["used_bytes"] == 1500 * GiB, page.url, f"target {t}")

    page.get_by_role("button", name=re.compile("^Add job")).first.click()
    dlg = ui.dialog(page)
    ui.fill(dlg, "Name", "E2E nightly")
    ui.select(dlg, "Target", re.compile("^E2E SFTP box"), root=page)
    ui.pick(dlg, "Protects", "mail", root=page)
    ui.fill(dlg, "Schedule", "30 1 * * *")
    ui.fill(dlg, "Retention", "keep-last=7")
    check_i18n(page, watch)
    ctx.shot(page, "backups-job-create")
    ui.submit(dlg, re.compile("^(Add job|Create)$"))
    ui.expect_closed(page)
    jobs = [j for j in ctx.api().get(f"/api/v1/backups/jobs?target_id={t['id']}")["items"]]
    if watch.check(len(jobs) == 1, page.url, f"job not created under target: {jobs}"):
        j = jobs[0]
        watch.check(j["schedule"] == "30 1 * * *" and (j["asset"] or {}).get("name") == "mail", page.url, f"job {j}")
        ctx.api().post(f"/api/v1/backups/jobs/{j['id']}/report", {"status": "warning", "size_bytes": 3 * GiB, "message": "1 file skipped"})
    settle(page, 1500)
    page.reload()
    settle(page)
    ctx.shot(page, "backups-after-report")
    # Status chips.
    page.get_by_role("button", name="Failed").first.click()
    settle(page)
    watch.check("status=failed" in page.url, page.url, "failed chip not in URL")
    check_i18n(page, watch)
    # Delete the target (cascades to its jobs).
    page.get_by_role("button", name="Actions for E2E SFTP box").click()
    page.get_by_role("menuitem", name=re.compile("^Delete")).click()
    check_i18n(page, watch)
    ui.confirm(page, re.compile("^Delete"), typed="E2E SFTP box")
    settle(page)
    watch.check(not [x for x in ctx.api().get("/api/v1/backups/targets?q=E2E")["items"] if x["name"] == "E2E SFTP box"], page.url, "target not deleted")


def run(ctx: Ctx, watch: Watch) -> None:
    page = admin_page(ctx, watch)
    run_steps(ctx, page, watch, "storage", [create_pool, pool_page, delete_pool, backups])
    page.context.close()
