"""Bulk fixtures through the API (the page scenarios create more through the UI).

Idempotent: it stops early when the fixtures already exist. Ids of the
created rows are kept in the scenario state for the later scenarios.
"""

from __future__ import annotations

import hashlib
import hmac
import json
import time
from datetime import datetime, timedelta, timezone

from harness.session import Ctx
from harness.watch import Watch

GiB = 1024**3
TiB = 1024**4


def _iso(dt: datetime) -> str:
    return dt.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def run(ctx: Ctx, watch: Watch) -> None:
    api = ctx.api()
    if ctx.state.get("ids"):
        print("   fixtures present, skipping")
        return
    ids: dict[str, str] = {}

    locs = [
        ("Paris DC1", "datacenter", "Equinix", "Paris", "FR"),
        ("Roubaix RBX-7", "datacenter", "OVHcloud", "Roubaix", "FR"),
        ("Home lab", "homelab", "", "Lyon", "FR"),
    ]
    for name, kind, provider, city, cc in locs:
        loc = api.post("/api/v1/locations", {"name": name, "kind": kind, "provider": provider, "city": city, "country_code": cc})
        ids[f"loc:{name}"] = loc["id"]

    servers = [
        ("pve-01", "Paris DC1", "dedicated", 1000, ["prod", "hypervisor"]),
        ("pve-02", "Paris DC1", "dedicated", 1000, ["prod", "hypervisor"]),
        ("rbx-dedi-1", "Roubaix RBX-7", "dedicated", 10000, ["prod", "edge"]),
        ("rbx-dedi-2", "Roubaix RBX-7", "dedicated", 10000, ["staging"]),
        ("nas-home", "Home lab", "nas", 1000, ["home", "storage"]),
        ("rpi-gateway", "Home lab", "baremetal", 100, ["home"]),
    ]
    for name, loc, subtype, mbps, tags in servers:
        a = api.post(
            "/api/v1/assets",
            {
                "kind": "server",
                "subtype": subtype,
                "name": name,
                "hostname": f"{name}.example.test",
                "location_id": ids[f"loc:{loc}"],
                "tags": tags,
                "provider": "Equinix" if "pve" in name else "OVHcloud" if "rbx" in name else "",
                "os": "Debian 13",
                "cpu_model": "AMD EPYC 9354P",
                "cpu_cores": 32,
                "memory_bytes": 256 * GiB,
                "disk_bytes": 8 * TiB,
                "bandwidth_capacity_mbps": mbps,
                "monthly_cost_cents": 18900,
                "currency": "EUR",
                "management_url": f"https://{name}.example.test:8006",
                "attributes": {"rack": "R12", "serial": f"SN-{name.upper()}"},
            },
        )
        ids[f"asset:{name}"] = a["id"]

    vms = [
        ("web-01", "pve-01", "vm"),
        ("web-02", "pve-01", "vm"),
        ("db-primary", "pve-01", "vm"),
        ("db-replica", "pve-02", "vm"),
        ("ci-runner", "pve-02", "lxc"),
        ("mail", "pve-02", "vm"),
        ("edge-proxy", "rbx-dedi-1", "vps"),
        ("game-server", "rbx-dedi-1", "vds"),
        ("staging-app", "rbx-dedi-2", "vm"),
        ("homeassistant", "nas-home", "vm"),
    ]
    for name, parent, subtype in vms:
        a = api.post(
            "/api/v1/assets",
            {
                "kind": "vm",
                "subtype": subtype,
                "name": name,
                "hostname": f"{name}.example.test",
                "parent_id": ids[f"asset:{parent}"],
                "tags": ["prod"] if parent.startswith("pve") else [],
                "os": "Ubuntu 26.04",
                "cpu_cores": 4,
                "memory_bytes": 8 * GiB,
                "disk_bytes": 100 * GiB,
                "hypervisor": "Proxmox VE 9",
            },
        )
        ids[f"asset:{name}"] = a["id"]

    containers = [
        ("nginx", "web-01", "nginx:1.29"),
        ("app", "web-01", "ghcr.io/acme/app:4.2"),
        ("redis", "web-02", "redis:8"),
        ("postgres", "db-primary", "postgres:17"),
        ("traefik", "edge-proxy", "traefik:v3"),
        ("grafana", "staging-app", "grafana/grafana:12"),
        ("zigbee2mqtt", "homeassistant", "koenkk/zigbee2mqtt"),
        ("minecraft", "game-server", "itzg/minecraft-server"),
    ]
    for name, parent, image in containers:
        a = api.post(
            "/api/v1/assets",
            {"kind": "container", "subtype": "docker", "name": name, "parent_id": ids[f"asset:{parent}"], "image": image},
        )
        ids[f"asset:{name}"] = a["id"]

    # One asset in maintenance and one with a long description and many tags.
    api.patch(f"/api/v1/assets/{ids['asset:mail']}", {"maintenance": True})
    api.patch(
        f"/api/v1/assets/{ids['asset:rbx-dedi-2']}",
        {"description": "Staging box. " * 20, "tags": ["staging", "ovh", "rise-3", "nvme", "10g", "backup-target", "eu-west"]},
    )

    subnets = [
        ("10.10.0.0/24", "Paris prod LAN", "Paris DC1", "10.10.0.1", 110, False, "pve-01"),
        ("10.20.0.0/25", "Roubaix private", "Roubaix RBX-7", "10.20.0.1", 120, False, None),
        ("51.210.42.0/28", "OVH failover block", "Roubaix RBX-7", None, None, True, "rbx-dedi-1"),
        ("192.168.1.0/24", "Home LAN", "Home lab", "192.168.1.1", None, False, None),
        ("2001:db8:42::/64", "Paris IPv6", "Paris DC1", None, None, True, None),
    ]
    for cidr, name, loc, gw, vlan, public, routed in subnets:
        body = {
            "cidr": cidr,
            "name": name,
            "location_id": ids[f"loc:{loc}"],
            "is_public": public,
            "dns_servers": ["1.1.1.1", "9.9.9.9"] if ":" not in cidr else [],
            "tags": ["prod"] if "Paris" in name else [],
        }
        if gw:
            body["gateway"] = gw
        if vlan:
            body["vlan_id"] = vlan
        if routed:
            body["routed_to_asset_id"] = ids[f"asset:{routed}"]
        s = api.post("/api/v1/ipam/subnets", body)
        ids[f"subnet:{cidr}"] = s["id"]

    addresses = [
        ("10.10.0.11", "pve-01", True),
        ("10.10.0.12", "pve-02", True),
        ("10.10.0.21", "web-01", True),
        ("10.10.0.22", "web-02", True),
        ("10.10.0.31", "db-primary", True),
        ("10.10.0.32", "db-replica", True),
        ("51.210.42.1", "rbx-dedi-1", True),
        ("51.210.42.2", "edge-proxy", True),
        ("51.210.42.3", "game-server", True),
        ("10.20.0.10", "rbx-dedi-2", True),
        ("192.168.1.10", "nas-home", True),
        ("192.168.1.2", "rpi-gateway", True),
        ("2001:db8:42::10", "pve-01", False),
    ]
    for addr, asset, primary in addresses:
        api.post(
            "/api/v1/ipam/addresses",
            {"address": addr, "status": "assigned", "asset_id": ids[f"asset:{asset}"], "is_primary": primary, "dns_name": f"{asset}.example.test", "interface_name": "eth0"},
        )
    for addr in ("10.10.0.50", "10.10.0.51"):
        api.post("/api/v1/ipam/addresses", {"address": addr, "status": "reserved", "description": "Future load balancer"})
    api.post("/api/v1/ipam/addresses", {"address": "10.10.0.200", "status": "dhcp", "description": "DHCP lease"})

    pools = [
        ("local-zfs", "zfs", "pve-01", 4 * TiB, int(3.6 * TiB)),
        ("local-lvm", "lvm-thin", "pve-02", 2 * TiB, int(0.7 * TiB)),
        ("ceph-rbd", "ceph", None, 20 * TiB, 9 * TiB),
        ("nas-tank", "zfs", "nas-home", 16 * TiB, 5 * TiB),
    ]
    for name, ptype, asset, total, used in pools:
        body = {"name": name, "type": ptype, "total_bytes": total, "used_bytes": used, "content": ["images", "rootdir"], "shared": asset is None}
        if asset:
            body["asset_id"] = ids[f"asset:{asset}"]
        else:
            body["location_id"] = ids["loc:Paris DC1"]
        p = api.post("/api/v1/storage/pools", body)
        ids[f"pool:{name}"] = p["id"]
    for vm, pool, size in (("web-01", "local-zfs", 100), ("web-02", "local-zfs", 100), ("db-primary", "local-zfs", 500), ("db-replica", "local-lvm", 500), ("mail", "ceph-rbd", 200)):
        api.post("/api/v1/storage/allocations", {"pool_id": ids[f"pool:{pool}"], "asset_id": ids[f"asset:{vm}"], "name": f"vm-{vm}-disk-0", "size_bytes": size * GiB})

    targets = [
        ("PBS Paris", "pbs", "pve-02", "https://pbs.example.test:8007", 10 * TiB, 7 * TiB),
        ("Hetzner Storage Box", "storage_box", None, "u123456.your-storagebox.de", 5 * TiB, int(4.6 * TiB)),
        ("S3 offsite", "s3", None, "https://s3.eu-west-3.amazonaws.com/acme-backups", 0, 0),
    ]
    for name, ttype, asset, endpoint, total, used in targets:
        body = {"name": name, "type": ttype, "endpoint": endpoint, "capacity_source": "manual", "total_bytes": total, "used_bytes": used, "provider": "Hetzner" if "Hetzner" in name else ""}
        if asset:
            body["asset_id"] = ids[f"asset:{asset}"]
        t = api.post("/api/v1/backups/targets", body)
        ids[f"target:{name}"] = t["id"]
    jobs = [
        ("Nightly VMs", "PBS Paris", "pve-01", "0 2 * * *", "keep-daily=7", "success"),
        ("DB dumps", "Hetzner Storage Box", "db-primary", "0 */6 * * *", "14 days", "failed"),
        ("Home NAS sync", "S3 offsite", "nas-home", "0 4 * * 0", "4 weeks", None),
    ]
    for name, target, asset, sched, ret, status in jobs:
        j = api.post(
            "/api/v1/backups/jobs",
            {"target_id": ids[f"target:{target}"], "asset_id": ids[f"asset:{asset}"], "name": name, "schedule": sched, "retention": ret},
        )
        ids[f"job:{name}"] = j["id"]
        if status:
            api.post(f"/api/v1/backups/jobs/{j['id']}/report", {"status": status, "size_bytes": 42 * GiB, "message": "disk quota exceeded" if status == "failed" else "ok"})

    base = ctx.base_url
    monitors = [
        ("InfraDash health", "http", f"{base}/healthz", None, "web-01"),
        ("InfraDash TCP", "tcp", "127.0.0.1", int(base.rsplit(":", 1)[1]), "pve-01"),
        ("Closed port", "tcp", "127.0.0.1", 1, "db-primary"),
        ("Loopback ping", "icmp", "127.0.0.1", None, None),
    ]
    for name, mtype, target, port, asset in monitors:
        body = {"name": name, "type": mtype, "target": target, "interval_seconds": 30, "failure_threshold": 1}
        if port:
            body["port"] = port
        if asset:
            body["asset_id"] = ids[f"asset:{asset}"]
        m = api.post("/api/v1/monitors", body)
        ids[f"monitor:{name}"] = m["id"]

    # Anti-DDoS: an inbound webhook integration fed with signed events.
    secret = "e2e-webhook-signing-secret-0123456789"
    integ = api.post("/api/v1/integrations", {"type": "ddos_webhook", "name": "Edge scrubbing", "config": {}, "secrets": {"signing_secret": secret}})
    ids["integration:webhook"] = integ["id"]
    now = datetime.now(timezone.utc)
    events = {
        "events": [
            {"id": "atk-1", "ip": "51.210.42.2", "status": "active", "vector": "UDP flood", "peak_bps": 18_400_000_000, "peak_pps": 2_100_000, "started_at": _iso(now - timedelta(minutes=12))},
            {"id": "atk-2", "ip": "51.210.42.3", "status": "ended", "vector": "SYN flood", "peak_bps": 2_300_000_000, "peak_pps": 900_000, "started_at": _iso(now - timedelta(hours=5)), "ended_at": _iso(now - timedelta(hours=4, minutes=20))},
            {"id": "atk-3", "ip": "51.210.42.1", "status": "ended", "vector": "DNS amplification", "peak_bps": 6_100_000_000, "started_at": _iso(now - timedelta(days=3)), "ended_at": _iso(now - timedelta(days=3) + timedelta(minutes=45))},
        ]
    }
    send_ddos_webhook(ctx, integ["id"], secret, events)

    ctx.state["ids"] = ids
    ctx.state["ddos_secret"] = secret


def send_ddos_webhook(ctx: Ctx, integration_id: str, secret: str, payload: dict) -> None:
    body = json.dumps(payload).encode()
    ts = str(int(time.time()))
    sig = hmac.new(secret.encode(), ts.encode() + b"." + body, hashlib.sha256).hexdigest()
    res = ctx.pw.request.new_context().post(
        f"{ctx.base_url}/api/hooks/ddos/{integration_id}",
        data=body,
        headers={"Content-Type": "application/json", "X-InfraDash-Signature": f"sha256={sig}", "X-InfraDash-Timestamp": ts},
    )
    if res.status != 202:
        raise RuntimeError(f"ddos webhook -> {res.status}: {res.text()[:300]}")
