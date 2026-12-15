"""E. Simulated Proxmox node: crafted agent reports (pkg/protocol) with qemu
and LXC guests, disks, storages (one shared), Docker containers; second
report with removals; incomplete flags; then an in-guest agent auto-linked
to its discovered VM by MAC address (and another one by hostname)."""

from e2elib.check import wait_until
from scenarios import e_reports as R

GiB = R.GiB
MAC_WEB, MAC_DB, MAC_CT = "BC:24:11:00:01:01", "bc:24:11:00:01:02", "bc:24:11:00:02:01"


def _guests_v1():
    return [
        R.guest("qemu", 101, "e2e-web01", macs=[MAC_WEB], ips=["10.88.0.11", "fe80::be24:11ff:fe00:101", "127.0.0.1"],
                disks=[R.disk("local-lvm:vm-101-disk-0", "local-lvm", "scsi0", 32 * GiB),
                       R.disk("cephpool:vm-101-disk-1", "cephpool", "scsi1", 100 * GiB, shared=True)]),
        # No QEMU guest agent: MAC known from the config, no IP.
        R.guest("qemu", 102, "e2e-db01", macs=[MAC_DB], disks=[R.disk("local-lvm:vm-102-disk-0", "local-lvm",
                                                                       "scsi0", 64 * GiB)]),
        R.guest("lxc", 201, "e2e-ct-dns", macs=[MAC_CT], ips=["10.88.0.21"],
                disks=[R.disk("local-lvm:subvol-201-disk-0", "local-lvm", "rootfs", 8 * GiB)]),
        R.guest("qemu", 103, "e2e-gone-soon", state="stopped"),
        R.guest("qemu", 104, "e2e-dbhost", macs=["bc:24:11:00:01:04", "bc:24:11:00:01:05"], legacy=True),
        R.guest("qemu", 9000, "e2e-template", template=True),
    ]


def run(ctx):
    rec, c = ctx.rec, ctx.admin
    c.post("/api/v1/ipam/subnets", {"cidr": "10.88.0.0/24", "name": "e2e-pve-lan"})
    tok = c.post("/api/v1/agents/enrollment-tokens", {"name": "e2e-pve", "location_id": ctx.ids["location"]})
    rec.status(tok, 201, "enrollment token for the simulated node", fatal=True)
    anon = ctx.client()
    enr = anon.post("/api/agent/v1/enroll", R.enroll_body(tok.body["secret"], R.NODE, macs=["aa:aa:aa:00:00:02"]))
    rec.status(enr, 201, "simulated node enrolls", fatal=True)
    node = ctx.ids["pve_node"] = enr.body["asset_id"]
    agent = ctx.client(bearer=enr.body["agent_token"])
    ctx.pve_agent = agent
    ctx.secrets_to_hide = getattr(ctx, "secrets_to_hide", []) + [enr.body["agent_token"], tok.body["secret"]]

    inv = R.inventory(_guests_v1(), [R.container("a" * 64, "e2e-dock-a"), R.container("b" * 64, "e2e-dock-b")])
    r = agent.post("/api/agent/v1/report", R.report(inv, guests_live=[
        {"external_ref": R.guest_ref("qemu", 101), "state": "running", "cpu_percent": 35.5,
         "memory_used": 2 * GiB, "memory_total": 4 * GiB, "net_rx_bps": 1000, "net_tx_bps": 2000}]), gz=True)
    rec.status(r, 200, "report #1 with a Proxmox inventory (gzip)", fatal=True)
    rec.ok(r.body["config"]["report_interval_seconds"] == 10 and "server_time" in r.body, "ReportResponse", r)
    kids = {a["name"]: a for a in c.get(f"/api/v1/assets?parent_id={node}&limit=100").body["items"]}
    rec.eq(sorted(kids), sorted(["e2e-db01", "e2e-dbhost", "e2e-dock-a", "e2e-dock-b", "e2e-gone-soon",
                                 "e2e-web01", "e2e-ct-dns"]),
           "guests + containers under the node (template skipped)")
    web, ct = kids.get("e2e-web01", {}), kids.get("e2e-ct-dns", {})
    ctx.ids.update(pve_web=web.get("id"), pve_db=kids.get("e2e-db01", {}).get("id"),
                   pve_gone=kids.get("e2e-gone-soon", {}).get("id"), pve_dbhost=kids.get("e2e-dbhost", {}).get("id"))
    rec.eq((web.get("kind"), web.get("subtype"), web.get("source"), web.get("external_ref"), web.get("cpu_cores"),
            web.get("memory_bytes"), web.get("discovered_state"), web.get("os"), web.get("location_id")),
           ("vm", "vm", "proxmox", R.guest_ref("qemu", 101), 2, 4 * GiB, "running", "Linux", ctx.ids["location"]),
           "qemu guest fields")
    rec.eq((ct.get("subtype"), ct.get("os")), ("lxc", "Debian"), "lxc guest fields")
    dock = kids.get("e2e-dock-a", {})
    rec.eq((dock.get("kind"), dock.get("subtype"), dock.get("source"), dock.get("image")),
           ("container", "docker", "agent", "nginx:latest"), "docker container fields")
    n = c.get(f"/api/v1/assets/{node}").body
    rec.eq((n["hypervisor"], n["external_ref"], n["hostname"], n["cpu_cores"], n["os"]),
           ("proxmox", f"pve:{R.CLUSTER}:node:{R.NODE}", R.NODE, 64, "debian 13.1"), "node host facts")
    nics = {i["name"]: i["mac"] for i in c.get(f"/api/v1/assets/{ctx.ids['pve_db']}").body["interfaces"]}
    rec.eq(nics, {"net0": MAC_DB}, "agentless VM interfaces = its configured NICs (MAC known without IP)")
    legacy = {i["name"]: i["mac"] for i in c.get(f"/api/v1/assets/{ctx.ids['pve_dbhost']}").body["interfaces"]}
    rec.eq(legacy, {"nic0": "bc:24:11:00:01:04", "nic1": "bc:24:11:00:01:05"}, "older agents: MACs → nicN")
    _ips_and_storage(ctx, node)
    _live(ctx)
    _read_only(ctx, node)
    _second_report(ctx, node, agent)
    _incomplete(ctx, node, agent)
    _auto_link(ctx)


def _ips_and_storage(ctx, node):
    rec, c = ctx.rec, ctx.admin
    web, ctdns = ctx.ids["pve_web"], None
    ips = c.get(f"/api/v1/ipam/addresses?asset_id={web}").body["items"]
    rec.eq([(x["address"], x["status"], x["source"], x["mac"]) for x in ips],
           [("10.88.0.11", "assigned", "agent", MAC_WEB.lower())], "guest IP inside the subnet assigned to the VM")
    rec.eq(c.get(f"/api/v1/ipam/addresses?q=10.88.0.21").body["items"][0]["asset"]["name"], "e2e-ct-dns",
           "LXC IP assigned")
    rec.eq([x["address"] for x in c.get(f"/api/v1/ipam/addresses?asset_id={node}").body["items"]], ["10.88.0.2"],
           "node interface address assigned")
    pools = {p["name"]: p for p in c.get("/api/v1/storage/pools?source=proxmox&limit=100").body["items"]}
    lvm, ceph = pools.get("local-lvm", {}), pools.get("cephpool", {})
    rec.eq((lvm.get("asset") or {}).get("id"), node, "node storage attached to the node")
    rec.eq((ceph.get("asset"), ceph.get("shared"), ceph.get("external_ref")),
           (None, True, R.storage_ref("cephpool", True)), "shared storage has no asset")
    rec.eq((lvm.get("allocated_bytes"), lvm.get("allocation_count")), (104 * GiB, 3), "disks → allocations (lvm)")
    rec.eq(ceph.get("allocated_bytes"), 100 * GiB, "disks → allocations (shared ceph)")
    ctx.ids.update(pve_pool=lvm.get("id"))
    al = c.get(f"/api/v1/storage/allocations?asset_id={web}").body["items"]
    rec.ok(len(al) == 2 and all(a["source"] == "proxmox" for a in al), "VM allocations are discovered", al)
    ctx.ids["pve_alloc"] = al[0]["id"] if al else None


def _live(ctx):
    rec, c = ctx.rec, ctx.admin
    live = {x["asset_id"]: x for x in c.get("/api/v1/metrics/live").body["items"]}
    g = live.get(ctx.ids["pve_web"])
    rec.ok(g and g["cpu_pct"] == 35.5 and g["mem_total"] == 4 * GiB, "guest live metrics mapped to the VM", g)
    node_live = live.get(ctx.ids["pve_node"])
    rec.ok(node_live and node_live["net_rx_bps"] == 4_000_000, "node live metrics", node_live)
    up = wait_until(lambda: c.get(f"/api/v1/assets/{ctx.ids['pve_web']}").body["status"] == "up", 15)
    rec.ok(up, "running discovered guest without agent → up (discovery signal)")
    down = wait_until(lambda: c.get(f"/api/v1/assets/{ctx.ids['pve_gone']}").body["status"] == "down", 15)
    rec.ok(down, "stopped discovered guest → down")


def _read_only(ctx, node):
    rec, c = ctx.rec, ctx.admin
    web = ctx.ids["pve_web"]
    for field, val in (("os", "Windows"), ("cpu_cores", 64), ("memory_bytes", 1), ("parent_id", ctx.ids["srv2"]),
                       ("subtype", "lxc"), ("hostname", "renamed")):
        r = c.patch(f"/api/v1/assets/{web}", {field: val})
        if field == "hostname" and r.status == 200:
            continue  # discovery left the hostname empty: a user may fill it once
        rec.eq(r.status, 422, f"discovered VM: {field} is read-only")
    r = c.patch(f"/api/v1/assets/{web}", {"description": "frontend", "tags": ["web"], "maintenance": False,
                                          "bandwidth_capacity_mbps": 100})
    rec.ok(r.status == 200 and r.body["description"] == "frontend", "discovered VM: user fields editable", r)
    pool = ctx.ids["pve_pool"]
    rec.eq(c.patch(f"/api/v1/storage/pools/{pool}", {"total_bytes": 1}).status, 422, "discovered pool size read-only")
    r = c.patch(f"/api/v1/storage/pools/{pool}", {"notes": "thin", "location_id": ctx.ids["location2"]})
    rec.ok(r.status == 200 and r.body["notes"] == "thin", "discovered pool notes/location editable", r)
    if ctx.ids.get("pve_alloc"):
        r = c.patch(f"/api/v1/storage/allocations/{ctx.ids['pve_alloc']}", {"size_bytes": 1})
        rec.status(r, (409, 422), "discovered allocation read-only")
    ip = c.get(f"/api/v1/ipam/addresses?asset_id={web}").body["items"][0]
    rec.eq(c.patch(f"/api/v1/ipam/addresses/{ip['id']}", {"description": "x"}).status, 422,
           "agent-sourced IP: edit needs source=manual")


def _second_report(ctx, node, agent):
    rec, c = ctx.rec, ctx.admin
    ip = c.get(f"/api/v1/ipam/addresses?asset_id={ctx.ids['pve_web']}").body["items"][0]
    r = c.patch(f"/api/v1/ipam/addresses/{ip['id']}", {"source": "manual", "description": "pinned"})
    rec.ok(r.status == 200 and r.body["source"] == "manual", "agent IP converted to manual", r)
    guests = [g for g in _guests_v1() if g["vmid"] != 103]
    guests[2]["ip_addresses"] = ["10.88.0.22"]  # the LXC got a new address
    guests[0]["state"] = "stopped"
    guests[0]["disks"] = guests[0]["disks"][:1]  # scsi1 on ceph detached
    inv = R.inventory(guests, [R.container("a" * 64, "e2e-dock-a", state="exited")])
    gone_before = c.get(f"/api/v1/assets/{ctx.ids['pve_gone']}").body.get("discovered_state")
    rec.status(agent.post("/api/agent/v1/report", R.report(inv)), 200, "report #2 (removals)")
    gone = c.get(f"/api/v1/assets/{ctx.ids['pve_gone']}").body
    # A guest absent from its node's list gets a grace period (a live migration
    # may not have reached the destination's inventory yet) before it is missing.
    rec.eq(gone.get("discovered_state"), gone_before, "absent guest kept unchanged during the absence grace")
    expired = ctx.sql("UPDATE assets SET absent_since = now() - interval '10 minutes' "
                      f"WHERE id = '{ctx.ids['pve_gone']}' AND absent_since IS NOT NULL")
    if expired is None:
        rec.note("no --pg-container: absent guest → missing after the grace not exercised")
    else:
        rec.ok(expired, "absence grace fast-forwarded in the database")
        rec.status(agent.post("/api/agent/v1/report", R.report(inv)), 200, "report #2 again after the grace")
        gone = c.get(f"/api/v1/assets/{ctx.ids['pve_gone']}").body
        rec.eq(gone.get("discovered_state"), "missing", "absent guest → discovered_state missing (kept)")
    names = {a["name"]: a for a in c.get(f"/api/v1/assets?parent_id={node}&kind=container").body["items"]}
    rec.eq(sorted(names), ["e2e-dock-a"], "absent docker container deleted")
    rec.eq(names.get("e2e-dock-a", {}).get("discovered_state"), "exited", "container state updated")
    rec.eq(c.get(f"/api/v1/assets/{ctx.ids['pve_web']}").body["discovered_state"], "stopped", "guest state updated")
    rec.eq(c.get(f"/api/v1/storage/allocations?asset_id={ctx.ids['pve_web']}").body["total"], 1,
           "detached disk allocation deleted")
    rec.eq(c.get(f"/api/v1/assets/{ctx.ids['pve_web']}").body["description"], "frontend",
           "user fields survive re-discovery")
    after = c.get(f"/api/v1/ipam/addresses/{ip['id']}").body
    rec.eq((after.get("source"), after.get("description")), ("manual", "pinned"), "manual IP never touched")
    ct_ips = [x["address"] for x in c.get("/api/v1/ipam/addresses?q=10.88.0.2").body["items"]
              if x["asset"] and x["asset"]["name"] == "e2e-ct-dns"]
    rec.eq(ct_ips, ["10.88.0.22"], "guest address change: old agent row deleted, new one assigned")


def _incomplete(ctx, node, agent):
    rec, c = ctx.rec, ctx.admin
    before = {a["id"]: a["discovered_state"] for a in c.get(f"/api/v1/assets?parent_id={node}").body["items"]}
    pools_before = c.get("/api/v1/storage/pools?source=proxmox").body["total"]
    inv = R.inventory([], [], storage=[], complete=False)
    rec.status(agent.post("/api/agent/v1/report", R.report(inv)), 200, "report #3 with *_complete=false")
    after = {a["id"]: a["discovered_state"] for a in c.get(f"/api/v1/assets?parent_id={node}").body["items"]}
    rec.eq(after, before, "incomplete guest/container lists change nothing")
    rec.eq(c.get("/api/v1/storage/pools?source=proxmox").body["total"], pools_before, "incomplete storage kept")


def _auto_link(ctx):
    rec, c = ctx.rec, ctx.admin
    anon = ctx.client()
    tok = c.post("/api/v1/agents/enrollment-tokens", {"name": "e2e-in-guest", "max_uses": 3}).body["secret"]
    ctx.secrets_to_hide.append(tok)
    bound = c.post("/api/v1/agents/enrollment-tokens", {"name": "e2e-bound", "asset_id": ctx.ids["pve_dbhost"]})
    rec.ok(bound.status == 201 and bound.body["token"]["asset"]["id"] == ctx.ids["pve_dbhost"],
           "token bound to an asset", bound)
    bound = bound.body
    ctx.secrets_to_hide.append(bound.get("secret", ""))
    # In-guest agent of e2e-db01: different hostname, its NIC MAC matches the
    # MAC Proxmox reported for the VM (which has no IP: no guest agent).
    r = anon.post("/api/agent/v1/enroll", R.enroll_body(tok, "db01.internal", macs=["02:42:ac:11:00:02", MAC_DB]))
    rec.status(r, 201, "in-guest agent enrolls")
    rec.eq(r.body.get("asset_id"), ctx.ids["pve_db"], "in-guest agent auto-linked to the VM by MAC")
    # Hostname fallback: e2e-dbhost has two NICs, the agent reports none of them.
    r = anon.post("/api/agent/v1/enroll", R.enroll_body(tok, "E2E-DBHOST", macs=["02:00:00:00:00:01"]))
    rec.status(r, 201, "second in-guest agent enrolls")
    rec.eq(r.body.get("asset_id"), ctx.ids["pve_dbhost"], "in-guest agent auto-linked to the VM by hostname")
    r = anon.post("/api/agent/v1/enroll", R.enroll_body(tok, "db01.internal", macs=[MAC_DB]))
    rec.ok(r.status == 201 and r.body["asset_id"] != ctx.ids["pve_db"],
           "a VM with an active agent is never linked twice (new asset created)", r)
    r = c.post("/api/v1/agents/enrollment-tokens", {"name": "e2e-bound2", "asset_id": ctx.ids["pve_db"]})
    rec.eq(r.status, 422, "no token can be bound to an asset that already has an active agent")
    r = anon.post("/api/agent/v1/enroll", R.enroll_body(bound["secret"], "whatever"))
    rec.eq((r.status, r.code), (409, "conflict"), "bound token whose asset got an agent meanwhile → 409")
    rev = c.post("/api/v1/agents/enrollment-tokens", {"name": "e2e-revoked"}).body
    rec.status(c.delete(f"/api/v1/agents/enrollment-tokens/{rev['token']['id']}"), 204, "revoke enrollment token")
    r = anon.post("/api/agent/v1/enroll", R.enroll_body(rev["secret"], "whatever"))
    rec.eq((r.status, r.code), (401, "invalid_token"), "revoked enrollment token → 401")
    ctx.secrets_to_hide.append(rev["secret"])
    vm = c.get(f"/api/v1/assets/{ctx.ids['pve_db']}").body
    rec.ok(vm["agent"] and vm["agent"]["status"] == "active" and vm["source"] == "proxmox",
           "linked VM keeps source=proxmox and shows its agent", vm.get("agent"))
