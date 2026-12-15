"""B. IPAM: subnets (v4 /24 /29 /31 /32, v6 /64), nesting, slots, free,
allocation until full, concurrent allocation, addresses, primary uniqueness
and exact summary numbers."""

import ipaddress
from concurrent.futures import ThreadPoolExecutor

SUBNET_KEYS = {"id", "cidr", "version", "name", "description", "location", "routed_to", "vlan_id", "gateway",
               "dns_servers", "is_public", "tags", "parent_subnet_id", "usage", "created_at", "updated_at"}
ADDRESS_KEYS = {"id", "address", "version", "status", "subnet", "asset", "interface_name", "is_primary", "dns_name",
                "mac", "description", "reserved_until", "source", "created_at", "updated_at"}


def run(ctx):
    rec, c = ctx.rec, ctx.admin
    s24 = _subnet(ctx, {"cidr": "10.77.0.0/24", "name": "e2e-lan", "description": "LAN", "gateway": "10.77.0.1",
                        "vlan_id": 100, "dns_servers": ["1.1.1.1", "9.9.9.9"], "is_public": False,
                        "tags": ["e2e"], "location_id": ctx.ids["location"], "routed_to_asset_id": ctx.ids["srv1"]})
    rec.eq(set(s24.keys()), SUBNET_KEYS, "Subnet has exactly the contract keys")
    rec.eq((s24["location"]["id"], s24["routed_to"]["id"], s24["usage"]["size"], s24["usage"]["free"]),
           (ctx.ids["location"], ctx.ids["srv1"], "256", "253"), "subnet refs and usage (gateway reserved)")
    s29 = _subnet(ctx, {"cidr": "10.77.1.0/29", "name": "e2e-29", "is_public": True})
    s31 = _subnet(ctx, {"cidr": "10.77.2.0/31", "name": "e2e-31"})
    s32 = _subnet(ctx, {"cidr": "10.77.3.5/32", "name": "e2e-32"})
    s6 = _subnet(ctx, {"cidr": "2001:db8:77::/64", "name": "e2e-v6", "gateway": "2001:db8:77::1"})
    ctx.ids.update(subnet24=s24["id"], subnet29=s29["id"], subnet6=s6["id"])
    rec.eq((s31["usage"]["size"], s31["usage"]["free"]), ("2", "2"), "/31 has 2 usable (RFC 3021)")
    rec.eq((s32["usage"]["size"], s32["usage"]["free"]), ("1", "1"), "/32 has 1 usable")
    rec.eq(s6["usage"]["size"], str(2 ** 64), "/64 size as decimal string")

    _subnet_validation(ctx)
    _nesting(ctx)
    _slots_and_free(ctx, s24, s31, s32, s6)
    _allocate(ctx, s29, s24)
    _addresses(ctx, s24, s6)
    _summary(ctx)


def _subnet(ctx, body):
    r = ctx.admin.post("/api/v1/ipam/subnets", body)
    ctx.rec.status(r, 201, f"create subnet {body['cidr']}", fatal=True)
    return r.body


def _subnet_validation(ctx):
    rec, c = ctx.rec, ctx.admin
    r = c.post("/api/v1/ipam/subnets", {"cidr": "10.79.0.5/24"})
    rec.ok(r.status == 201 and r.body["cidr"] == "10.79.0.0/24", "cidr normalised to network address", r)
    rec.eq(c.post("/api/v1/ipam/subnets", {"cidr": "10.79.0.0/24"}).status, 409, "duplicate subnet → 409")
    c.delete(f"/api/v1/ipam/subnets/{r.body['id']}")
    for body, what in [({"cidr": "10.80.0.0/24", "gateway": "10.81.0.1"}, "gateway outside"),
                       ({"cidr": "10.80.0.0/24", "gateway": "10.80.0.0"}, "gateway = network address"),
                       ({"cidr": "10.0.0.0/7"}, "IPv4 shorter than /8"),
                       ({"cidr": "2001:db8::/31"}, "IPv6 shorter than /32"),
                       ({"cidr": "not-a-cidr"}, "garbage cidr"),
                       ({"cidr": "10.80.0.0/24", "vlan_id": 5000}, "vlan out of range"),
                       ({"cidr": "10.80.0.0/24", "dns_servers": ["nope"]}, "invalid DNS server")]:
        rec.eq(c.post("/api/v1/ipam/subnets", body).status, 422, f"subnet rejects {what}")
    s = c.get("/api/v1/ipam/subnets?q=e2e-").body
    rec.ok(s["total"] >= 5 and s["items"] == sorted(s["items"], key=lambda x: (x["version"], _net(x["cidr"]))),
           "subnets sorted by cidr", [x["cidr"] for x in s["items"]])
    rec.eq([x["cidr"] for x in c.get("/api/v1/ipam/subnets?version=6").body["items"]], ["2001:db8:77::/64"],
           "version filter")
    rec.eq([x["cidr"] for x in c.get("/api/v1/ipam/subnets?is_public=true").body["items"]], ["10.77.1.0/29"],
           "is_public filter")
    rec.eq([x["cidr"] for x in c.get(f"/api/v1/ipam/subnets?location_id={ctx.ids['location']}").body["items"]],
           ["10.77.0.0/24"], "location filter")
    sid = c.get("/api/v1/ipam/subnets?q=e2e-lan").body["items"][0]["id"]
    rec.eq(c.patch(f"/api/v1/ipam/subnets/{sid}", {"cidr": "10.77.0.0/23"}).status, 422, "cidr immutable")


def _net(cidr):
    return ipaddress.ip_network(cidr)


def _nesting(ctx):
    rec, c = ctx.rec, ctx.admin
    child = _subnet(ctx, {"cidr": "10.78.5.0/24", "name": "e2e-nest-child"})
    addr = c.post("/api/v1/ipam/addresses", {"address": "10.78.9.9", "status": "reserved"})
    rec.ok(addr.status == 201 and addr.body["subnet"] is None, "address outside any subnet has subnet=null", addr)
    parent = _subnet(ctx, {"cidr": "10.78.0.0/16", "name": "e2e-nest-parent"})
    rec.eq(parent["parent_subnet_id"], None, "top-level subnet has no parent")
    rec.eq(c.get(f"/api/v1/ipam/subnets/{child['id']}").body["parent_subnet_id"], parent["id"],
           "existing subnet re-linked under the new parent")
    a = c.get(f"/api/v1/ipam/addresses/{addr.body['id']}").body
    rec.eq((a["subnet"] or {}).get("id"), parent["id"], "existing address re-linked to the new subnet")
    inner_addr = c.post("/api/v1/ipam/addresses", {"address": "10.78.5.200", "status": "reserved"}).body
    rec.eq(inner_addr["subnet"]["id"], child["id"], "address goes to the most specific subnet")
    grand = _subnet(ctx, {"cidr": "10.78.5.128/25", "name": "e2e-nest-grand"})
    rec.eq(grand["parent_subnet_id"], child["id"], "new nested subnet parent = smallest container")
    rec.eq(c.get(f"/api/v1/ipam/addresses/{inner_addr['id']}").body["subnet"]["id"], grand["id"],
           "address re-linked to the newer more specific subnet")
    rec.status(c.delete(f"/api/v1/ipam/subnets/{child['id']}"), 204, "delete middle subnet")
    rec.eq(c.get(f"/api/v1/ipam/subnets/{grand['id']}").body["parent_subnet_id"], parent["id"],
           "grandchild re-linked to the remaining parent")
    rec.eq(c.get(f"/api/v1/ipam/addresses/{inner_addr['id']}").status, 200,
           "address of the grandchild survives deleting the middle subnet")
    p = c.get(f"/api/v1/ipam/subnets/{parent['id']}").body
    rec.eq((p["usage"]["reserved"], p["usage"]["size"]), (2, "65536"), "parent usage counts nested addresses")
    rec.status(c.delete(f"/api/v1/ipam/subnets/{parent['id']}"), 204, "delete parent subnet")
    rec.eq(c.get(f"/api/v1/ipam/addresses/{addr.body['id']}").status, 404, "delete cascades its addresses")
    rec.eq(c.get(f"/api/v1/ipam/subnets/{grand['id']}").body["parent_subnet_id"], None, "orphan becomes top-level")
    rec.eq(c.get(f"/api/v1/ipam/addresses/{inner_addr['id']}").status, 200,
           "addresses of a nested subnet are kept when the parent is deleted")
    c.delete(f"/api/v1/ipam/subnets/{grand['id']}")


def _slots_and_free(ctx, s24, s31, s32, s6):
    rec, c = ctx.rec, ctx.admin
    a = c.post("/api/v1/ipam/addresses", {"address": "10.77.0.10", "status": "assigned",
                                          "asset_id": ctx.ids["srv1"], "interface_name": "eth0"})
    rec.status(a, 201, "assign 10.77.0.10 to srv1")
    first = c.get(f"/api/v1/ipam/subnets/{s24['id']}/slots").body
    rec.eq((first["total"], len(first["items"]), first["limit"]), (256, 256, 256), "slots default page = whole /24")
    st = {x["address"]: x["status"] for x in first["items"]}
    rec.eq((st["10.77.0.0"], st["10.77.0.1"], st["10.77.0.2"], st["10.77.0.10"], st["10.77.0.255"]),
           ("network", "gateway", "free", "assigned", "broadcast"), "slot statuses")
    rec.ok(first["items"][10]["ip"] and first["items"][10]["ip"]["asset"]["id"] == ctx.ids["srv1"],
           "assigned slot embeds the IPAddress")
    rec.eq(first["items"][2]["ip"], None, "free slot has ip=null")
    page = c.get(f"/api/v1/ipam/subnets/{s24['id']}/slots?offset=250&limit=10").body
    rec.eq([x["address"] for x in page["items"]], [f"10.77.0.{i}" for i in range(250, 256)], "slots paging tail")
    rec.eq(c.get(f"/api/v1/ipam/subnets/{s24['id']}/slots?limit=1025").status, 422, "slots limit ≤ 1024")
    rec.eq(c.get(f"/api/v1/ipam/subnets/{s6['id']}/slots").status, 422, "IPv6 slots → 422")
    s31slots = [x["status"] for x in c.get(f"/api/v1/ipam/subnets/{s31['id']}/slots").body["items"]]
    rec.eq(s31slots, ["free", "free"], "/31 slots have no network/broadcast")
    rec.eq([x["status"] for x in c.get(f"/api/v1/ipam/subnets/{s32['id']}/slots").body["items"]], ["free"], "/32 slot")

    def free(sid, q=""):
        return c.get(f"/api/v1/ipam/subnets/{sid}/free{q}").body["items"]

    rec.eq(free(s24["id"], "?limit=3"), ["10.77.0.2", "10.77.0.3", "10.77.0.4"], "free skips network+gateway")
    rec.eq(len(free(s24["id"])), 10, "free default limit 10")
    rec.eq(free(s31["id"]), ["10.77.2.0", "10.77.2.1"], "free /31")
    rec.eq(free(s32["id"]), ["10.77.3.5"], "free /32")
    rec.eq(free(s6["id"], "?limit=2"), ["2001:db8:77::2", "2001:db8:77::3"], "free v6 skips :: and the gateway")
    rec.eq(c.get(f"/api/v1/ipam/subnets/{s24['id']}/free?limit=257").status, 422, "free limit ≤ 256")


def _allocate(ctx, s29, s24):
    rec, c = ctx.rec, ctx.admin
    got = []
    for i in range(6):
        r = c.post(f"/api/v1/ipam/subnets/{s29['id']}/allocate", {"status": "reserved", "description": f"r{i}"})
        rec.status(r, 201, f"allocate #{i + 1} in /29")
        got.append(r.body["address"] if r.status == 201 else None)
    rec.eq(got, [f"10.77.1.{i}" for i in range(1, 7)], "allocation order = first free")
    full = c.post(f"/api/v1/ipam/subnets/{s29['id']}/allocate", {"status": "reserved"})
    rec.eq((full.status, full.code), (409, "conflict"), "allocate in a full subnet → 409")
    u = c.get(f"/api/v1/ipam/subnets/{s29['id']}").body["usage"]
    rec.eq((u["free"], u["reserved"], u["utilization_pct"]), ("0", 6, 100), "/29 usage when full")
    bad = c.post(f"/api/v1/ipam/subnets/{s29['id']}/allocate", {"status": "assigned"})
    rec.eq(bad.status, 422, "allocate assigned without asset → 422")

    def one(_):
        return c.post(f"/api/v1/ipam/subnets/{s24['id']}/allocate",
                      {"status": "assigned", "asset_id": ctx.ids["srv2"], "description": "parallel"})

    with ThreadPoolExecutor(max_workers=16) as ex:
        results = list(ex.map(one, range(40)))
    codes = [r.status for r in results]
    addrs = [r.body["address"] for r in results if r.status == 201]
    rec.eq(codes.count(201), 40, "40 concurrent allocations all succeed", codes)
    rec.eq(len(set(addrs)), len(addrs), "concurrent allocations never duplicate")
    rec.ok("10.77.0.10" not in addrs and "10.77.0.1" not in addrs, "allocations skip used and gateway addresses")
    ctx.ids["parallel_addrs"] = [r.body["id"] for r in results if r.status == 201]


def _addresses(ctx, s24, s6):
    rec, c = ctx.rec, ctx.admin
    srv2 = ctx.ids["srv2"]
    r = c.post("/api/v1/ipam/addresses", {"address": "10.77.0.200", "status": "assigned"})
    rec.eq(r.status, 422, "assigned requires asset_id")
    r = c.post("/api/v1/ipam/addresses", {"address": "10.77.0.10", "status": "reserved"})
    rec.eq(r.status, 409, "duplicate address → 409")
    r = c.post("/api/v1/ipam/addresses", {"address": "10.77.0.0/24", "status": "reserved"})
    rec.eq(r.status, 422, "CIDR is not an address")
    p1 = c.post("/api/v1/ipam/addresses", {"address": "10.77.0.201", "status": "assigned", "asset_id": srv2,
                                           "is_primary": True, "dns_name": "srv2.e2e.test", "mac": "AA:BB:CC:00:00:01",
                                           "interface_name": "eno1", "description": "main"})
    rec.status(p1, 201, "create primary address")
    rec.eq(set(p1.body.keys()), ADDRESS_KEYS, "IPAddress has exactly the contract keys")
    rec.eq((p1.body["subnet"]["id"], p1.body["source"], p1.body["mac"]), (s24["id"], "manual", "aa:bb:cc:00:00:01"),
           "subnet auto-detected, manual source, mac normalised")
    p2 = c.post("/api/v1/ipam/addresses", {"address": "10.77.0.202", "status": "assigned", "asset_id": srv2,
                                           "is_primary": True})
    rec.status(p2, 201, "second primary for the same asset")
    rec.eq(c.get(f"/api/v1/ipam/addresses/{p1.body['id']}").body["is_primary"], False,
           "previous primary unset (one primary per asset and family)")
    rec.eq(c.get(f"/api/v1/assets/{srv2}").body["primary_ip"], "10.77.0.202", "asset primary_ip follows")
    v6 = c.post("/api/v1/ipam/addresses", {"address": "2001:db8:77::50", "status": "assigned", "asset_id": srv2,
                                           "is_primary": True})
    rec.ok(v6.status == 201 and v6.body["is_primary"], "v6 primary coexists with the v4 primary", v6)
    rec.eq(c.get(f"/api/v1/ipam/addresses/{p2.body['id']}").body["is_primary"], True, "v4 primary kept")
    rec.eq(c.get(f"/api/v1/assets/{srv2}").body["primary_ip"], "10.77.0.202", "primary_ip prefers IPv4")
    up = c.patch(f"/api/v1/ipam/addresses/{p1.body['id']}", {"description": "edited", "status": "deprecated",
                                                            "asset_id": None})
    rec.ok(up.status == 200 and up.body["status"] == "deprecated" and up.body["asset"] is None,
           "PATCH address status/asset", up)
    rec.eq(c.patch(f"/api/v1/ipam/addresses/{p1.body['id']}", {"status": "assigned"}).status, 422,
           "PATCH to assigned without asset → 422")
    lst = c.get(f"/api/v1/ipam/addresses?asset_id={srv2}&version=4&status=assigned&limit=500").body
    rec.ok(lst["total"] >= 41 and all(x["asset"]["id"] == srv2 for x in lst["items"]), "address filters", lst["total"])
    rec.eq(c.get("/api/v1/ipam/addresses?q=srv2.e2e").body["total"], 1, "q matches dns_name")
    rec.eq(c.get(f"/api/v1/ipam/addresses?subnet_id={s6['id']}").body["total"], 1, "subnet filter")
    rec.status(c.delete(f"/api/v1/ipam/addresses/{p1.body['id']}"), 204, "delete (release) address")
    rec.eq(c.get(f"/api/v1/ipam/addresses/{p1.body['id']}").status, 404, "released address gone")


def _summary(ctx):
    rec, c = ctx.rec, ctx.admin
    sm = c.get("/api/v1/ipam/summary").body
    subs = c.get("/api/v1/ipam/subnets?limit=500").body["items"]
    tops = [s for s in subs if s["parent_subnet_id"] is None]
    for fam, key in ((4, "v4"), (6, "v6")):
        fam_subs = [s for s in tops if s["version"] == fam]
        size = sum(int(s["usage"]["size"]) for s in fam_subs)
        free = sum(int(s["usage"]["free"]) for s in fam_subs)
        assigned = sum(s["usage"]["assigned"] for s in fam_subs)
        reserved = sum(s["usage"]["reserved"] for s in fam_subs)
        rec.eq((sm[key]["size"], sm[key]["free"], sm[key]["assigned"], sm[key]["reserved"]),
               (str(size), str(free), assigned, reserved), f"summary {key} = sum of top-level subnets")
    # Exact numbers from what this scenario created: /24 (253 usable after the
    # gateway) holds 10.77.0.10 + 40 parallel + .202 = 42 assigned; /29 has 6
    # reserved; /31 and /32 are empty.
    exp_free = (253 - 42) + 0 + 2 + 1
    rec.eq((sm["v4"]["size"], sm["v4"]["free"], sm["v4"]["assigned"], sm["v4"]["reserved"]),
           ("267", str(exp_free), 42, 6), "summary v4 exact numbers")
    usable = 254 + 6 + 2 + 1
    rec.eq(sm["v4"]["utilization_pct"], round((usable - exp_free) * 100 / usable, 2), "summary v4 utilization")
    rec.eq(sm["public_v4_assigned"], 0, "public_v4_assigned (the public /29 only has reservations)")
    rec.eq(sm["subnets"], len(subs), "summary subnet count")
    total_addrs = c.get("/api/v1/ipam/addresses?limit=1").body["total"]
    rec.eq(sm["addresses"], total_addrs, "summary address count")
