"""C. Storage & backups: pools, allocations, summary/overcommit, backup
targets and jobs, job reports with an API token (failed → backup.failed
notification)."""

from e2elib import notify

GiB = 1 << 30
POOL_KEYS = {"id", "asset", "location", "name", "type", "total_bytes", "used_bytes", "free_bytes", "allocated_bytes",
             "usage_pct", "overcommit_pct", "shared", "content", "enabled", "source", "external_ref", "notes",
             "allocation_count", "created_at", "updated_at"}
TARGET_KEYS = {"id", "name", "type", "asset", "location", "provider", "endpoint", "capacity_source", "mountpoint",
               "total_bytes", "used_bytes", "free_bytes", "usage_pct", "warn_threshold_pct", "jobs_count",
               "failed_jobs", "capacity_updated_at", "notes", "created_at", "updated_at"}
JOB_KEYS = {"id", "target", "asset", "name", "schedule", "retention", "enabled", "last_run_at", "last_status",
            "last_size_bytes", "last_message", "notes", "created_at", "updated_at"}


def run(ctx):
    rec, c = ctx.rec, ctx.admin
    sink, _ = notify.ensure_sink(ctx)
    before = c.get("/api/v1/storage/summary").body
    p1 = c.post("/api/v1/storage/pools", {"name": "e2e-zfs", "type": "zfs", "asset_id": ctx.ids["srv1"],
                                          "total_bytes": 100 * GiB, "used_bytes": 40 * GiB, "shared": False,
                                          "content": ["Images", "rootdir", "images"], "enabled": True,
                                          "notes": "tank"})
    rec.status(p1, 201, "create pool", fatal=True)
    pool = p1.body
    rec.eq(set(pool.keys()), POOL_KEYS, "StoragePool has exactly the contract keys")
    rec.eq((pool["free_bytes"], pool["usage_pct"], pool["content"], pool["source"], pool["external_ref"]),
           (60 * GiB, 40.0, ["images", "rootdir"], "manual", None), "pool computed fields")
    rec.eq(pool["location"], {"id": ctx.ids["location"], "name": "E2E DC Paris"}, "pool location inherited from asset")
    hot = c.post("/api/v1/storage/pools", {"name": "e2e-nfs-hot", "type": "nfs", "total_bytes": 10 * GiB,
                                           "used_bytes": 9 * GiB, "shared": True})
    rec.status(hot, 201, "create a 90% full shared pool")
    ctx.ids["hot_pool"] = hot.body["id"]
    for body, what in [({"name": "x", "type": "floppy", "total_bytes": 1}, "unknown type"),
                       ({"name": "x", "type": "zfs"}, "missing total_bytes"),
                       ({"name": "x", "type": "zfs", "total_bytes": 10, "used_bytes": 11}, "used > total"),
                       ({"name": "x", "type": "zfs", "total_bytes": -1}, "negative size"),
                       ({"name": "", "type": "zfs", "total_bytes": 1}, "empty name")]:
        rec.eq(c.post("/api/v1/storage/pools", body).status, 422, f"pool rejects {what}")

    vm1 = ctx.ids["vm1"]
    allocs = []
    for i, size in enumerate((50 * GiB, 40 * GiB, 30 * GiB)):
        r = c.post("/api/v1/storage/allocations", {"pool_id": pool["id"], "asset_id": vm1, "name": f"disk-{i}",
                                                   "size_bytes": size, "notes": ""})
        rec.status(r, 201, f"allocation {i}")
        allocs.append(r.body)
    rec.eq(c.post("/api/v1/storage/allocations", {"pool_id": pool["id"]}).status, 422, "allocation needs size_bytes")
    p = c.get(f"/api/v1/storage/pools/{pool['id']}").body
    rec.eq((p["allocated_bytes"], p["overcommit_pct"], p["allocation_count"]), (120 * GiB, 120.0, 3),
           "pool overcommit = allocated / total")
    r = c.patch(f"/api/v1/storage/allocations/{allocs[2]['id']}", {"size_bytes": 10 * GiB, "name": "disk-2b"})
    rec.ok(r.status == 200 and r.body["size_bytes"] == 10 * GiB, "PATCH allocation", r)
    rec.status(c.delete(f"/api/v1/storage/allocations/{allocs[1]['id']}"), 204, "delete allocation")
    la = c.get(f"/api/v1/storage/allocations?pool_id={pool['id']}").body
    rec.eq((la["total"], sum(a["size_bytes"] for a in la["items"])), (2, 60 * GiB), "allocations list by pool")
    rec.eq(c.get(f"/api/v1/storage/allocations?asset_id={vm1}").body["total"], 2, "allocations list by asset")
    rec.eq([x["name"] for x in c.get(f"/api/v1/storage/pools?asset_id={ctx.ids['srv1']}").body["items"]],
           ["e2e-zfs"], "pools by asset")
    rec.eq(c.get("/api/v1/storage/pools?type=nfs").body["total"], 1, "pools by type")
    rec.eq(c.patch(f"/api/v1/storage/pools/{pool['id']}", {"used_bytes": 200 * GiB}).status, 422,
           "PATCH used > total refused")

    sm = c.get("/api/v1/storage/summary").body
    rec.eq((sm["total_bytes"] - before["total_bytes"], sm["used_bytes"] - before["used_bytes"],
            sm["allocated_bytes"] - before["allocated_bytes"], sm["pools"] - before["pools"]),
           (110 * GiB, 49 * GiB, 60 * GiB, 2), "summary totals")
    if before["pools"] == 0:
        rec.eq((sm["usage_pct"], sm["overcommit_pct"], sm["free_bytes"]),
               (round(49 * 100 / 110, 2), round(60 * 100 / 110, 2), 61 * GiB), "summary percentages")
    rec.ok(any(w["pool_id"] == hot.body["id"] and w["usage_pct"] == 90 for w in sm["warnings"]),
           "summary warns about the 90% pool", sm["warnings"])
    rec.ok({"zfs", "nfs"} <= {t["type"] for t in sm["by_type"]}, "summary by_type")
    _backups(ctx, sink)


def _backups(ctx, sink):
    rec, c = ctx.rec, ctx.admin
    t = c.post("/api/v1/backups/targets", {"name": "e2e-pbs", "type": "pbs", "provider": "Hetzner",
                                           "endpoint": "pbs.e2e.test:8007", "capacity_source": "manual",
                                           "total_bytes": 1000 * GiB, "used_bytes": 250 * GiB,
                                           "warn_threshold_pct": 80, "location_id": ctx.ids["location2"]})
    rec.status(t, 201, "create backup target", fatal=True)
    rec.eq(set(t.body.keys()), TARGET_KEYS, "BackupTarget has exactly the contract keys")
    rec.eq((t.body["free_bytes"], t.body["usage_pct"], t.body["jobs_count"]), (750 * GiB, 25.0, 0), "target capacity")
    tid = ctx.ids["backup_target"] = t.body["id"]
    for body, what in [({"name": "x", "type": "pbs"}, "missing capacity_source"),
                       ({"name": "x", "type": "pbs", "capacity_source": "agent"}, "agent target without asset"),
                       ({"name": "x", "type": "pbs", "capacity_source": "agent", "asset_id": ctx.ids["srv1"],
                         "mountpoint": "/backup", "total_bytes": 5}, "agent target with manual capacity"),
                       ({"name": "x", "type": "s3", "capacity_source": "manual",
                         "endpoint": "https://user:pw@s3.example"}, "endpoint with credentials")]:
        rec.eq(c.post("/api/v1/backups/targets", body).status, 422, f"target rejects {what}")
    agent_t = c.post("/api/v1/backups/targets", {"name": "e2e-local-backup", "type": "server",
                                                 "capacity_source": "agent", "asset_id": ctx.ids["srv1"],
                                                 "mountpoint": "/"})
    rec.status(agent_t, 201, "create agent-measured target")
    ctx.ids["agent_target"] = agent_t.body["id"]

    j = c.post("/api/v1/backups/jobs", {"target_id": tid, "asset_id": ctx.ids["vm1"], "name": "nightly-vm1",
                                        "schedule": "0 3 * * *", "retention": "7d", "enabled": True})
    rec.status(j, 201, "create backup job", fatal=True)
    rec.eq(set(j.body.keys()), JOB_KEYS, "BackupJob has exactly the contract keys")
    rec.eq((j.body["last_status"], j.body["last_run_at"], j.body["last_size_bytes"]), ("unknown", None, None),
           "new job state")
    jid = ctx.ids["backup_job"] = j.body["id"]

    tok = c.post("/api/v1/tokens", {"name": "e2e-backup-script", "kind": "api", "permissions": ["storage:write"],
                                    "expires_in_days": 1})
    rec.status(tok, 201, "create storage:write API token", fatal=True)
    bot = ctx.client(bearer=tok.body["secret"])
    ctx.secrets_to_hide = getattr(ctx, "secrets_to_hide", []) + [tok.body["secret"]]
    ok = bot.post(f"/api/v1/backups/jobs/{jid}/report", {"status": "success", "size_bytes": 12 * GiB,
                                                         "message": "done"})
    rec.ok(ok.status == 200 and ok.body["last_status"] == "success" and ok.body["last_size_bytes"] == 12 * GiB,
           "report success with the API token", ok)
    rec.eq(bot.get(f"/api/v1/backups/jobs/{jid}").status, 403, "storage:write token cannot read (scoped)")
    rec.eq(bot.post(f"/api/v1/backups/jobs/{jid}/report", {"status": "exploded"}).status, 422, "bad status → 422")
    rec.eq(bot.post(f"/api/v1/backups/jobs/{jid}/report",
                    {"status": "success", "finished_at": "2099-01-01T00:00:00Z"}).status, 422, "future finished_at")
    fail = bot.post(f"/api/v1/backups/jobs/{jid}/report", {"status": "failed", "message": "disk full",
                                                           "finished_at": "2026-01-01T03:00:00Z"})
    rec.ok(fail.status == 200 and fail.body["last_status"] == "failed" and fail.body["last_message"] == "disk full",
           "report failed", fail)
    rec.eq(fail.body.get("last_run_at"), "2026-01-01T03:00:00Z", "finished_at stored as last_run_at")
    got = notify.wait_event(sink, "backup.failed", 20, lambda d: d.get("job_id") == jid)
    rec.ok(got, "backup.failed notification delivered to the webhook")
    if got:
        rec.ok(notify.signature_ok(got), "backup.failed webhook signature verifies")
        rec.eq(got["data"].get("message"), "disk full", "backup.failed carries the message")
    tg = c.get(f"/api/v1/backups/targets/{tid}").body
    rec.eq((tg["jobs_count"], tg["failed_jobs"]), (1, 1), "target counts failed jobs")
    rec.eq(c.get("/api/v1/backups/jobs?status=failed").body["total"], 1, "jobs status filter")
    sm = c.get("/api/v1/storage/summary").body["backup"]
    rec.ok(sm["targets"] >= 2 and sm["total_bytes"] >= 1000 * GiB, "summary backup section", sm)
    tmp = c.post("/api/v1/backups/targets", {"name": "e2e-tmp", "type": "nfs", "capacity_source": "manual"}).body
    tj = c.post("/api/v1/backups/jobs", {"target_id": tmp["id"], "name": "tmp-job"}).body
    rec.status(c.delete(f"/api/v1/backups/targets/{tmp['id']}"), 204, "delete target")
    rec.eq(c.get(f"/api/v1/backups/jobs/{tj['id']}").status, 404, "deleting a target cascades to its jobs")
