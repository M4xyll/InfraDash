"""I. Views: topology graph consistent with the inventory, layouts CRUD with
a single default, overview numbers consistent with the other endpoints,
search across types with permission filtering."""

KIND_TYPES = {"server": "server", "vm": "vm", "container": "container"}


def run(ctx):
    _topology(ctx)
    _layouts(ctx)
    _overview(ctx)
    _search(ctx)


def _all_assets(c):
    return c.get("/api/v1/assets?limit=500").body["items"]


def _topology(ctx):
    rec, c = ctx.rec, ctx.admin
    g = c.get("/api/v1/topology/graph?include=containers,backups,storage")
    rec.status(g, 200, "GET topology graph", fatal=True)
    nodes = {n["id"]: n for n in g.body["nodes"]}
    edges = g.body["edges"]
    rec.eq(len(nodes), len(g.body["nodes"]), "node ids unique")
    rec.eq(len({e["id"] for e in edges}), len(edges), "edge ids unique")
    rec.ok(all(e["source"] in nodes and e["target"] in nodes for e in edges), "every edge joins existing nodes")
    rec.ok(all(n["parent"] is None or n["parent"] in nodes for n in nodes.values()), "every parent exists")
    assets = _all_assets(c)
    for a in assets:
        nid = f"{KIND_TYPES[a['kind']]}:{a['id']}"
        n = nodes.get(nid)
        if not rec.ok(n is not None, f"graph has a node for {a['kind']} {a['name']}"):
            continue
        rec.eq((n["ref_id"], n["label"], n["status"]), (a["id"], a["name"], a["status"]), f"node data of {a['name']}")
        if a["kind"] == "server":
            rec.eq(n["parent"], f"location:{a['location_id']}" if a["location_id"] else None,
                   f"server {a['name']} grouped by its location")
            rec.ok(any(e["type"] == "uplink" and e["source"] == "internet" and e["target"] == nid for e in edges),
                   f"uplink edge internet → {a['name']}")
        else:
            ptype = next((KIND_TYPES[p["kind"]] for p in assets if p["id"] == a["parent_id"]), None)
            rec.ok(any(e["type"] == "hosts" and e["source"] == f"{ptype}:{a['parent_id']}" and e["target"] == nid
                       for e in edges), f"hosts edge parent → {a['name']}")
    kinds = {}
    for n in nodes.values():
        kinds[n["type"]] = kinds.get(n["type"], 0) + 1
    for k in ("server", "vm", "container"):
        rec.eq(kinds.get(k, 0), sum(1 for a in assets if a["kind"] == k), f"graph {k} count = inventory")
    locs = c.get("/api/v1/locations?limit=500").body["items"]
    rec.eq(kinds.get("location", 0), len(locs), "graph location count")
    jobs = c.get("/api/v1/backups/jobs?limit=500").body["items"]
    for j in jobs:
        if j["asset"]:
            rec.ok(any(e["type"] == "backup" and e["target"] == f"backup_target:{j['target']['id']}" for e in edges),
                   f"backup edge for job {j['name']}")
    pools = c.get("/api/v1/storage/pools?limit=500").body
    rec.eq(kinds.get("storage_pool", 0), pools["total"], "graph storage pool count")
    rec.eq(kinds.get("backup_target", 0), c.get("/api/v1/backups/targets?limit=500").body["total"],
           "graph backup target count")
    lean = c.get("/api/v1/topology/graph").body
    rec.ok(not any(n["type"] in ("container", "storage_pool", "backup_target") for n in lean["nodes"]),
           "without include: no containers/pools/targets")
    loc = c.get(f"/api/v1/topology/graph?location_id={ctx.ids['location']}").body
    rec.ok(all(n["type"] in ("internet", "location", "server", "vm") for n in loc["nodes"])
           and {n["ref_id"] for n in loc["nodes"] if n["type"] == "location"} == {ctx.ids["location"]},
           "graph filtered by location")
    if ctx.ids.get("agent_asset"):
        n = nodes.get(f"server:{ctx.ids['agent_asset']}", {})
        rec.ok(n.get("data", {}).get("agent_online") is True and "rx_bps" in n.get("data", {}),
               "agent server node carries live data", n)


def _layouts(ctx):
    rec, c = ctx.rec, ctx.admin
    body = {"name": "e2e-main", "is_default": True, "positions": {"internet": {"x": 0, "y": 0}},
            "viewport": {"x": 0, "y": 0, "zoom": 1}, "options": {"direction": "DOWN"}}
    a = c.post("/api/v1/topology/layouts", body)
    rec.status(a, 201, "create default layout", fatal=True)
    b = c.post("/api/v1/topology/layouts", {**body, "name": "e2e-alt"})
    rec.status(b, 201, "create second default layout")
    items = c.get("/api/v1/topology/layouts").body["items"]
    defaults = [x["id"] for x in items if x["is_default"]]
    rec.eq(defaults, [b.body["id"]], "only one default layout (the newest)")
    big = {f"server:{i}": {"x": i, "y": i} for i in range(10001)}
    rec.eq(c.put(f"/api/v1/topology/layouts/{a.body['id']}", {**body, "positions": big}).status, 422,
           "> 10 000 positions → 422")
    r = c.put(f"/api/v1/topology/layouts/{a.body['id']}", {**body, "positions": {"internet": {"x": 5, "y": 6}}})
    rec.ok(r.status == 200 and r.body["positions"] == {"internet": {"x": 5, "y": 6}} and r.body["is_default"],
           "PUT replaces the layout (and can take the default back)", r)
    items = c.get("/api/v1/topology/layouts").body["items"]
    rec.eq([x["id"] for x in items if x["is_default"]], [a.body["id"]], "default moved back")
    rec.eq(c.put(f"/api/v1/topology/layouts/{a.body['id']}", {"name": "x"}).status, 422, "PUT requires all fields")
    rec.status(c.delete(f"/api/v1/topology/layouts/{b.body['id']}"), 204, "delete layout")
    rec.eq(ctx.viewer.post("/api/v1/topology/layouts", body).status, 403, "viewer cannot save layouts")
    rec.status(ctx.viewer.get(f"/api/v1/topology/layouts/{a.body['id']}"), 200, "viewer reads layouts")


def _overview(ctx):
    rec, c = ctx.rec, ctx.admin
    o = c.get("/api/v1/overview")
    rec.status(o, 200, "GET overview", fatal=True)
    o = o.body
    assets = _all_assets(c)
    rec.eq(o["assets"]["total"], len(assets), "overview asset total")
    for k in ("server", "vm", "container"):
        rec.eq(o["assets"]["by_kind"][k], sum(1 for a in assets if a["kind"] == k), f"overview by_kind {k}")
    st = c.get("/api/v1/status/summary").body
    rec.eq(o["assets"]["by_status"], {k: v for k, v in st["assets"].items() if k != "total"},
           "overview by_status = status summary")
    rec.eq(o["agents"], st["agents"], "overview agents = status summary")
    rec.eq((o["monitors"]["total"], o["monitors"]["up"], o["monitors"]["down"]),
           (st["monitors"]["total"], st["monitors"]["up"], st["monitors"]["down"]), "overview monitors")
    ip = c.get("/api/v1/ipam/summary").body
    rec.eq((o["ipam"]["v4_free"], o["ipam"]["utilization_pct"], o["ipam"]["subnets"]),
           (ip["v4"]["free"], ip["v4"]["utilization_pct"], ip["subnets"]), "overview ipam = ipam summary")
    rec.eq(int(o["ipam"]["v4_used"]) + int(o["ipam"]["v4_free"]), int(o["ipam"]["v4_size"]), "v4 used + free = size")
    ss = c.get("/api/v1/storage/summary").body
    rec.eq((o["storage"]["total_bytes"], o["storage"]["used_bytes"], o["storage"]["allocated_bytes"],
            o["storage"]["usage_pct"]),
           (ss["total_bytes"], ss["used_bytes"], ss["allocated_bytes"], ss["usage_pct"]), "overview storage")
    rec.eq((o["backup"]["total_bytes"], o["backup"]["used_bytes"], o["backup"]["targets"]),
           (ss["backup"]["total_bytes"], ss["backup"]["used_bytes"], ss["backup"]["targets"]), "overview backup")
    failed = c.get("/api/v1/backups/jobs?status=failed").body["total"]
    rec.eq(o["backup"]["failed_jobs"], failed, "overview failed jobs")
    dd = c.get("/api/v1/ddos/summary").body
    rec.eq((o["ddos"]["active"], o["ddos"]["last_24h"]), (dd["active_attacks"], dd["attacks_24h"]), "overview ddos")
    rec.ok(len(o["recent_events"]) <= 10, "recent events ≤ 10")
    probs = {p["id"] for p in st["problems"]}
    rec.eq({p["id"] for p in o["problems"]}, probs, "overview problems = status summary problems")
    bw = c.get("/api/v1/bandwidth/summary").body
    rec.eq(o["bandwidth"]["capacity_mbps"], bw["total"]["capacity_mbps"], "overview bandwidth capacity")
    caps = sum(a["bandwidth_capacity_mbps"] or 0 for a in assets if a["kind"] == "server")
    rec.eq(bw["total"]["capacity_mbps"], caps, "capacity = sum of servers' capacities (setting 0)")
    rec.eq(o["instance_name"], "E2E", "instance name")


def _search(ctx):
    rec, c = ctx.rec, ctx.admin

    def search(client, q, limit=25):
        r = client.get(f"/api/v1/search?q={q}&limit={limit}")
        rec.status(r, 200, f"search {q!r}")
        return r.body["items"] if r.status == 200 else []

    res = search(c, "e2e-srv1")
    hit = next((x for x in res if x["type"] == "asset" and x["id"] == ctx.ids["srv1"]), None)
    rec.ok(hit and hit["url"] == f"/assets/{ctx.ids['srv1']}", "search finds an asset with its SPA url", res)
    c.post("/api/v1/ipam/subnets", {"cidr": "10.99.0.0/24", "name": "e2e-search-net"})
    c.post("/api/v1/ipam/addresses", {"address": "10.99.0.5", "status": "assigned", "asset_id": ctx.ids["srv1"]})
    res = search(c, "10.99.0")
    types = {x["type"] for x in res}
    rec.ok({"subnet", "ip"} <= types, "search finds subnets and IPs", types)
    rec.ok(any(x["type"] == "monitor" for x in search(c, "e2e-http")) or not ctx.ids.get("mon_host"),
           "search finds monitors")
    rec.ok(any(x["type"] == "backup_target" for x in search(c, "e2e-pbs")) or not ctx.ids.get("backup_target"),
           "search finds backup targets")
    rec.ok(any(x["type"] == "location" for x in search(c, "Paris")), "search finds locations")
    rec.eq(c.get("/api/v1/search?q=a").status, 422, "q shorter than 2 chars → 422")
    rec.eq(c.get("/api/v1/search?q=e2e&limit=26").status, 422, "limit > 25 → 422")
    rec.ok(len(search(c, "e2e", 5)) <= 5, "limit respected")
    lim = ctx.limited
    for q in ("10.99.0", "e2e-http", "e2e-pbs", "e2e"):
        got = {x["type"] for x in search(lim, q)}
        rec.ok(got <= {"asset", "location"}, f"assets:read-only user sees only assets/locations for {q!r}", got)
    rec.ok(any(x["type"] == "asset" for x in search(lim, "e2e-srv")), "assets:read-only user still finds assets")
    v = {x["type"] for x in search(ctx.viewer, "10.99.0")}
    rec.ok({"subnet", "ip"} <= v, "viewer (ipam:read) finds IPAM objects", v)
    rec.eq(ctx.client().get("/api/v1/search?q=e2e").status, 401, "anonymous search → 401")
