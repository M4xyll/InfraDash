"""A. Inventory: locations, assets of every kind with all fields, tree, tags,
list filters/sorts/pagination, PATCH rules and delete cascade."""

ASSET_KEYS = {
    "id", "kind", "subtype", "parent_id", "location_id", "name", "hostname", "description", "tags", "provider", "os",
    "cpu_model", "cpu_cores", "memory_bytes", "disk_bytes", "bandwidth_capacity_mbps", "hypervisor", "image",
    "source", "external_ref", "discovered_state", "status", "status_reason", "status_changed_at", "maintenance",
    "monthly_cost_cents", "currency", "management_url", "attributes", "primary_ip", "agent", "parent", "location",
    "children_count", "live", "created_at", "updated_at",
}
DETAIL_KEYS = ASSET_KEYS | {"ancestors", "children", "interfaces", "filesystems"}


def run(ctx):
    rec, c = ctx.rec, ctx.admin
    loc = c.post("/api/v1/locations", {"name": "E2E DC Paris", "kind": "datacenter", "provider": "Scaleway",
                                       "address": "1 rue du Test", "city": "Paris", "country_code": "FR",
                                       "notes": "e2e"})
    rec.status(loc, 201, "create location", fatal=True)
    loc_id = ctx.ids["location"] = loc.body["id"]
    rec.eq(loc.body["asset_count"], 0, "new location has asset_count 0")
    rec.eq(c.post("/api/v1/locations", {"name": "x", "kind": "moon"}).status, 422, "location kind validated")
    loc2 = c.post("/api/v1/locations", {"name": "E2E Homelab", "kind": "homelab"})
    rec.status(loc2, 201, "create second location")
    ctx.ids["location2"] = loc2.body["id"]

    srv = c.post("/api/v1/assets", {
        "kind": "server", "subtype": "dedicated", "location_id": loc_id, "name": "e2e-srv1",
        "hostname": "srv1.e2e.test", "description": "primary host", "tags": ["Prod", "e2e"], "provider": "OVH",
        "os": "Debian 13", "cpu_model": "EPYC", "cpu_cores": 32, "memory_bytes": 128 << 30, "disk_bytes": 4 << 40,
        "bandwidth_capacity_mbps": 1000, "hypervisor": "proxmox", "image": "", "maintenance": False,
        "monthly_cost_cents": 9900, "currency": "eur", "management_url": "https://ipmi.e2e.test",
        "attributes": {"rack": "A1"}})
    rec.status(srv, 201, "create server with all fields", fatal=True)
    s = srv.body
    srv1 = ctx.ids["srv1"] = s["id"]
    rec.eq(set(s.keys()), DETAIL_KEYS, "AssetDetail has exactly the contract keys")
    rec.eq(s["tags"], ["prod", "e2e"], "tags lower-cased")
    rec.eq(s["currency"], "EUR", "currency upper-cased")
    rec.eq((s["source"], s["status"], s["external_ref"], s["agent"], s["live"], s["primary_ip"]),
           ("manual", "unknown", None, None, None, None), "manual defaults and nulls")
    rec.eq(s["location"], {"id": loc_id, "name": "E2E DC Paris"}, "location ref")
    rec.eq((s["interfaces"], s["filesystems"], s["children"], s["ancestors"]), ([], [], [], []), "empty lists not null")

    srv2 = ctx.ids["srv2"] = _create(ctx, {"kind": "server", "name": "e2e-srv2", "tags": ["e2e", "edge"],
                                           "bandwidth_capacity_mbps": 500})
    vm1 = ctx.ids["vm1"] = _create(ctx, {"kind": "vm", "subtype": "vps", "parent_id": srv1, "name": "e2e-vm1",
                                         "tags": ["e2e"], "cpu_cores": 4, "memory_bytes": 8 << 30})
    ct1 = ctx.ids["ct1"] = _create(ctx, {"kind": "container", "subtype": "docker", "parent_id": vm1,
                                         "name": "e2e-ct1", "image": "nginx:1.27"})
    ct2 = ctx.ids["ct2"] = _create(ctx, {"kind": "container", "parent_id": srv1, "name": "e2e-ct2"})
    vm = c.get(f"/api/v1/assets/{vm1}").body
    rec.eq(vm["location_id"], loc_id, "VM inherits the location of its root server")
    rec.eq([a["id"] for a in c.get(f"/api/v1/assets/{ct1}").body["ancestors"]], [srv1, vm1], "ancestors root first")
    rec.eq(c.get(f"/api/v1/assets/{srv1}").body["children_count"], 2, "children_count")

    _validation(ctx, srv1, vm1, ct1)
    _tree(ctx, loc_id, srv1, srv2, vm1, ct1, ct2)
    _tags(ctx)
    _lists(ctx, loc_id, srv1, srv2, vm1)
    _patch(ctx, srv1, srv2, vm1, ct1, ct2, loc_id)
    _delete_cascade(ctx)


def _create(ctx, body):
    r = ctx.admin.post("/api/v1/assets", body)
    ctx.rec.status(r, 201, f"create {body['kind']} {body['name']}", fatal=True)
    return r.body["id"]


def _validation(ctx, srv1, vm1, ct1):
    rec, c = ctx.rec, ctx.admin
    cases = [
        ({"kind": "server", "name": "x", "parent_id": srv1}, "server with a parent"),
        ({"kind": "vm", "name": "x"}, "vm without parent"),
        ({"kind": "vm", "name": "x", "parent_id": vm1}, "vm under a vm"),
        ({"kind": "container", "name": "x", "parent_id": ct1}, "container under a container"),
        ({"kind": "server", "name": ""}, "empty name"),
        ({"kind": "server", "name": "x" * 129}, "name > 128"),
        ({"kind": "server", "name": "x", "tags": ["bad tag!"]}, "invalid tag"),
        ({"kind": "server", "name": "x", "tags": [f"t{i}" for i in range(33)]}, "> 32 tags"),
        ({"kind": "server", "name": "x", "management_url": "ftp://x"}, "non-http management_url"),
        ({"kind": "server", "name": "x", "attributes": {f"k{i}": "v" for i in range(51)}}, "> 50 attributes"),
        ({"kind": "router", "name": "x"}, "unknown kind"),
        ({"kind": "server", "name": "x", "parent_id": "not-a-uuid"}, "malformed parent uuid"),
        ({"kind": "server", "name": "x", "cpu_cores": -1}, "negative cpu_cores"),
    ]
    for body, what in cases:
        r = c.post("/api/v1/assets", body)
        rec.eq((r.status, r.code), (422, "validation_failed"), f"POST asset rejects {what}")
    r = c.post("/api/v1/assets", {"kind": "server", "name": "x", "bogus": 1})
    rec.ok(r.status in (400, 422) and "bogus" in r.raw.decode(), "unknown JSON field rejected", r)
    r = c.post("/api/v1/assets", {"kind": "vm", "name": "x", "parent_id": "00000000-0000-4000-8000-000000000000"})
    rec.status(r, (404, 422), "unknown parent refused")
    rec.eq(c.get("/api/v1/assets/not-a-uuid").status, 404, "malformed path uuid → 404")
    rec.eq(c.get("/api/v1/assets/00000000-0000-4000-8000-000000000000").status, 404, "unknown asset → 404")


def _tree(ctx, loc_id, srv1, srv2, vm1, ct1, ct2):
    rec, c = ctx.rec, ctx.admin
    t = c.get("/api/v1/assets/tree")
    rec.status(t, 200, "GET tree")
    bucket = next((b for b in t.body["locations"] if b["location"]["id"] == loc_id), None)
    rec.ok(bucket, "tree has the location bucket")
    if bucket:
        roots = {n["id"]: n for n in bucket["assets"]}
        rec.ok(srv1 in roots, "srv1 under its location")
        kids = {n["id"]: n for n in roots.get(srv1, {}).get("children", [])}
        rec.ok(vm1 in kids and ct2 in kids, "srv1 children vm1 + ct2")
        rec.eq([n["id"] for n in kids.get(vm1, {}).get("children", [])], [ct1], "vm1 → ct1")
        rec.eq(bucket["location"]["asset_count"], 4, "location asset_count counts the subtree")
    rec.ok(any(n["id"] == srv2 for n in t.body["unassigned"]), "srv2 unassigned")
    t2 = c.get(f"/api/v1/assets/tree?location_id={loc_id}")
    rec.ok(t2.status == 200 and t2.body["unassigned"] == [] and len(t2.body["locations"]) == 1,
           "tree filtered by location", t2)


def _tags(ctx):
    rec = ctx.rec
    tags = {x["tag"]: x["count"] for x in ctx.admin.get("/api/v1/assets/tags").body["items"]}
    rec.eq((tags.get("e2e"), tags.get("prod"), tags.get("edge")), (3, 1, 1), "tag counts")


def _lists(ctx, loc_id, srv1, srv2, vm1):
    rec, c = ctx.rec, ctx.admin

    def names(q):
        r = c.get("/api/v1/assets?" + q)
        rec.status(r, 200, f"list ?{q}")
        return [a["name"] for a in r.body["items"]] if r.status == 200 else None

    rec.eq(names("kind=server&q=e2e-"), ["e2e-srv1", "e2e-srv2"], "kind filter, default sort by name")
    rec.eq(names("kind=server&q=e2e-&sort=-name"), ["e2e-srv2", "e2e-srv1"], "sort -name")
    rec.eq(names(f"parent_id={srv1}"), ["e2e-ct2", "e2e-vm1"], "parent_id filter")
    rec.ok("e2e-vm1" not in (names("parent_id=none&q=e2e-") or []), "parent_id=none → roots only")
    rec.eq(names(f"location_id={loc_id}&kind=server"), ["e2e-srv1"], "location_id filter")
    rec.eq(names("tag=edge"), ["e2e-srv2"], "tag filter")
    rec.eq(names("q=srv1.e2e"), ["e2e-srv1"], "q matches hostname")
    rec.eq(names("q=prod&kind=server"), ["e2e-srv1"], "q matches tags")
    rec.eq(names("source=manual&q=e2e-ct"), ["e2e-ct1", "e2e-ct2"], "source filter")
    rec.eq(names("status=unknown&q=e2e-srv"), ["e2e-srv1", "e2e-srv2"], "status filter")
    kinds = [a["kind"] for a in c.get("/api/v1/assets?sort=kind&q=e2e-").body["items"]]
    rec.eq(kinds, sorted(kinds, key=["server", "vm", "container"].index), "sort=kind groups server, vm, container")
    for s in ("status", "-status", "created_at", "-created_at", "kind"):
        rec.status(c.get("/api/v1/assets?sort=" + s), 200, f"sort={s} accepted")
    r = c.get("/api/v1/assets?sort=password")
    rec.eq(r.status, 422, "unknown sort → 422")
    p1 = c.get("/api/v1/assets?q=e2e-&limit=2&offset=0").body
    p2 = c.get("/api/v1/assets?q=e2e-&limit=2&offset=2").body
    rec.eq((p1["total"], p1["limit"], p1["offset"], len(p1["items"])), (5, 2, 0, 2), "pagination page 1")
    rec.eq((p2["total"], p2["offset"], len(p2["items"])), (5, 2, 2), "pagination page 2")
    rec.ok(not ({a["id"] for a in p1["items"]} & {a["id"] for a in p2["items"]}), "pages do not overlap")
    rec.eq(c.get("/api/v1/assets?limit=501").status, 422, "limit > 500 rejected")
    empty = c.get("/api/v1/assets?q=zzz-nothing")
    rec.eq(empty.body["items"], [], "empty list is [] not null")


def _patch(ctx, srv1, srv2, vm1, ct1, ct2, loc_id):
    rec, c = ctx.rec, ctx.admin
    r = c.patch(f"/api/v1/assets/{srv1}", {"kind": "vm"})
    rec.eq(r.status, 422, "PATCH kind is immutable")
    r = c.patch(f"/api/v1/assets/{srv1}", {"kind": "server", "description": "edited"})
    rec.ok(r.status == 200 and r.body["description"] == "edited", "PATCH repeating the same kind is fine", r)
    rec.eq(c.patch(f"/api/v1/assets/{srv1}", {"parent_id": srv2}).status, 422, "server cannot get a parent")
    rec.eq(c.patch(f"/api/v1/assets/{vm1}", {"parent_id": vm1}).status, 422, "self-parent refused")
    rec.eq(c.patch(f"/api/v1/assets/{vm1}", {"parent_id": ct1}).status, 422, "vm under its own container refused")
    rec.eq(c.patch(f"/api/v1/assets/{ct2}", {"parent_id": ct1}).status, 422, "container under container refused")
    r = c.patch(f"/api/v1/assets/{vm1}", {"parent_id": srv2})
    rec.ok(r.status == 200 and r.body["parent_id"] == srv2, "re-parent vm to srv2", r)
    rec.eq(r.body.get("location_id") if r.status == 200 else "?", None, "re-parented vm follows srv2 (no location)")
    rec.eq(c.patch(f"/api/v1/assets/{vm1}", {"parent_id": None}).status, 422, "vm parent cannot be cleared")
    r = c.patch(f"/api/v1/assets/{vm1}", {"parent_id": srv1})
    rec.ok(r.status == 200 and r.body["location_id"] == loc_id, "re-parent back to srv1 → location inherited", r)
    r = c.patch(f"/api/v1/assets/{srv2}", {"memory_bytes": None, "cpu_cores": 8, "tags": [], "attributes": {}})
    rec.ok(r.status == 200 and r.body["cpu_cores"] == 8 and r.body["tags"] == [], "PATCH nullable/number/tags", r)
    r = c.patch(f"/api/v1/assets/{srv2}", {"tags": ["e2e", "edge"]})
    rec.status(r, 200, "restore tags")


def _delete_cascade(ctx):
    rec, c = ctx.rec, ctx.admin
    host = _create(ctx, {"kind": "server", "name": "e2e-doomed"})
    guest = _create(ctx, {"kind": "vm", "parent_id": host, "name": "e2e-doomed-vm"})
    box = _create(ctx, {"kind": "container", "parent_id": guest, "name": "e2e-doomed-ct"})
    a1 = c.post("/api/v1/ipam/addresses", {"address": "198.51.100.10", "status": "assigned", "asset_id": host})
    a2 = c.post("/api/v1/ipam/addresses", {"address": "198.51.100.11", "status": "assigned", "asset_id": box})
    a3 = c.post("/api/v1/ipam/addresses", {"address": "198.51.100.12", "status": "reserved", "asset_id": guest})
    for r in (a1, a2, a3):
        rec.status(r, 201, "create address bound to doomed assets")
    rec.eq(c.get(f"/api/v1/assets/{host}").body["primary_ip"], "198.51.100.10", "primary_ip = first IPv4")
    rec.status(c.delete(f"/api/v1/assets/{host}"), 204, "delete server")
    for aid in (host, guest, box):
        rec.eq(c.get(f"/api/v1/assets/{aid}").status, 404, "children deleted with the server")
    rec.eq(c.get(f"/api/v1/ipam/addresses/{a1.body['id']}").status, 404, "assigned IP of the server released")
    rec.eq(c.get(f"/api/v1/ipam/addresses/{a2.body['id']}").status, 404, "assigned IP of the grandchild released")
    kept = c.get(f"/api/v1/ipam/addresses/{a3.body['id']}")
    rec.ok(kept.status == 200 and kept.body["asset"] is None, "reserved IP kept, detached", kept)
    c.delete(f"/api/v1/ipam/addresses/{a3.body['id']}")
    tmp = c.post("/api/v1/locations", {"name": "E2E temp", "kind": "other"}).body["id"]
    tmp_srv = _create(ctx, {"kind": "server", "name": "e2e-temp-srv", "location_id": tmp})
    rec.status(c.delete(f"/api/v1/locations/{tmp}"), 204, "delete location")
    rec.eq(c.get(f"/api/v1/assets/{tmp_srv}").body["location_id"], None, "asset kept with location_id=null")
    c.delete(f"/api/v1/assets/{tmp_srv}")
