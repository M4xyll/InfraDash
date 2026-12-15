"""JSON contract, both ways: live responses against web/src/api/types.

For every GET the SPA makes, the payload of the seeded instance is compared
with the TypeScript interface the SPA reads it as:
  - a key the server sends that the interface does not declare;
  - a required key the server omits (docs/api.md: nullable is `null`,
    never omitted);
  - `null` where the interface does not allow it (lists are never null).
Nested objects and list elements are checked against their own interface.
"""

from __future__ import annotations

import re
from typing import Any

from harness import ts_types
from harness.session import Ctx
from harness.watch import Watch

# (path, envelope, interface): envelope "list" = {items, total, ...},
# "items" = {items}, "object" = the interface itself. Paths with {name}
# are filled from the first item of an earlier list.
ENDPOINTS: list[tuple[str, str, str]] = [
    ("/auth/me", "object", "Me"),
    ("/auth/sessions", "items", "Session"),
    ("/setup/status", "object", "SetupStatus"),
    ("/settings", "object", "Settings"),
    ("/settings/public", "object", "PublicSettings"),
    ("/overview", "object", "Overview"),
    ("/status/summary", "object", "StatusSummary"),
    ("/status/events?limit=20", "list", "StatusEvent"),
    ("/locations", "list", "Location"),
    ("/assets?limit=100", "list", "Asset"),
    ("/assets/{asset}", "object", "AssetDetail"),
    ("/assets/{agent_asset}", "object", "AssetDetail"),
    ("/assets/tree", "object", "AssetTree"),
    ("/assets/tags", "items", "AssetTagCount"),
    ("/metrics/live", "items", "LiveMetrics"),
    ("/metrics/assets/{agent_asset}?range=1h", "object", "MetricSeries"),
    ("/bandwidth/summary", "object", "BandwidthSummary"),
    ("/bandwidth/history?range=24h", "object", "BandwidthHistory"),
    ("/ipam/summary", "object", "IpamSummary"),
    ("/ipam/subnets", "list", "Subnet"),
    ("/ipam/subnets/{subnet}", "object", "Subnet"),
    ("/ipam/subnets/{subnet}/slots?limit=64", "list", "SubnetSlot"),
    ("/ipam/addresses", "list", "IPAddress"),
    ("/storage/summary", "object", "StorageSummary"),
    ("/storage/pools", "list", "StoragePool"),
    ("/storage/pools/{pool}", "object", "StoragePool"),
    ("/storage/allocations", "list", "StorageAllocation"),
    ("/backups/targets", "list", "BackupTarget"),
    ("/backups/jobs", "list", "BackupJob"),
    ("/monitors", "list", "Monitor"),
    ("/monitors/{monitor}", "object", "Monitor"),
    ("/monitors/{monitor}/results?range=24h", "object", "MonitorResults"),
    ("/notifications/channels", "items", "NotificationChannel"),
    ("/integrations", "items", "Integration"),
    ("/integrations/types", "items", "IntegrationType"),
    ("/ddos/summary", "object", "DDoSSummary"),
    ("/ddos/events", "list", "DDoSEvent"),
    ("/ddos/events/{ddos_event}", "object", "DDoSEvent"),
    ("/ddos/ips", "list", "ProtectedIP"),
    ("/topology/graph", "object", "TopologyGraph"),
    ("/topology/layouts", "items", "TopologyLayout"),
    ("/search?q=pve", "items", "SearchResult"),
    ("/agents", "list", "Agent"),
    ("/agents/{agent}", "object", "Agent"),
    ("/agents/enrollment-tokens?include_inactive=true", "items", "EnrollmentToken"),
    ("/agents/install-info", "object", "InstallInfo"),
    ("/users", "list", "User"),
    ("/roles", "items", "Role"),
    ("/permissions", "items", "Permission"),
    ("/tokens", "items", "ApiToken"),
    ("/audit?limit=50", "list", "AuditEntry"),
]

# Where the {placeholders} come from: (list path, filter on the item).
SOURCES = {
    "asset": ("/assets?kind=server&limit=1", None),
    "agent": ("/agents?status=active", "id"),
    "agent_asset": ("/agents?status=active", "asset.id"),
    "subnet": ("/ipam/subnets", None),
    "pool": ("/storage/pools", None),
    "monitor": ("/monitors", None),
    "ddos_event": ("/ddos/events", None),
}

# Checked by the agents scenario while its real agent is online and
# reporting, so the live fields are filled in.
AGENT_ENDPOINTS = [e for e in ENDPOINTS if "{agent" in e[0] or e[0] in ("/agents", "/metrics/live", "/bandwidth/summary")]

MAX_ELEMENTS = 25


def compare(types: dict[str, ts_types.Interface], name: str, value: Any, path: str, out: list[str]) -> None:
    iface = types.get(name)
    if iface is None:
        out.append(f"{path}: no TS interface {name}")
        return
    if not isinstance(value, dict):
        out.append(f"{path}: expected an object ({name}), got {type(value).__name__}")
        return
    for key in value:
        if key not in iface.fields:
            out.append(f"{path}.{key}: sent by the server, not in TS {name}")
    for key, f in iface.fields.items():
        if key not in value:
            if not f.optional:
                out.append(f"{path}.{key}: required by TS {name}, omitted by the server")
            continue
        v = value[key]
        if v is None:
            if not f.nullable and not f.optional:
                out.append(f"{path}.{key}: null, but TS {name} declares {f.type_text}")
            continue
        if f.is_array and not isinstance(v, list):
            out.append(f"{path}.{key}: expected a list ({f.type_text}), got {type(v).__name__}")
            continue
        ref = f.ref
        if ref and ref in types:
            for i, item in enumerate(v[:MAX_ELEMENTS] if f.is_array else [v]):
                compare(types, ref, item, f"{path}.{key}[{i}]" if f.is_array else f"{path}.{key}", out)


def _envelope(kind: str, body: Any, path: str, out: list[str]) -> list[Any]:
    if kind == "object":
        return [body]
    if not isinstance(body, dict) or not isinstance(body.get("items"), list):
        out.append(f"{path}: expected {{items: [...]}}, got {str(body)[:120]}")
        return []
    extra = set(body) - ({"items"} if kind == "items" else {"items", "total", "limit", "offset"})
    if extra:
        out.append(f"{path}: unexpected envelope keys {sorted(extra)}")
    return body["items"][:MAX_ELEMENTS]


def _ids(api: Any) -> dict[str, str]:
    ids: dict[str, str] = {}
    for name, (path, attr) in SOURCES.items():
        items = api.get(f"/api/v1{path}").get("items", [])
        for item in items:
            value: Any = item
            for part in (attr or "id").split("."):
                value = value.get(part) if isinstance(value, dict) else None
            if value:
                ids[name] = value
                break
    # Without an enrolled agent (the agents scenario deletes it), any asset
    # still answers the detail and metrics routes.
    if "asset" in ids:
        ids.setdefault("agent_asset", ids["asset"])
    return ids


def check(ctx: Ctx, watch: Watch, endpoints: list[tuple[str, str, str]]) -> None:
    types = ts_types.load()
    api = ctx.api()
    ids = _ids(api)
    for path, kind, name in endpoints:
        try:
            url = path.format(**ids)
        except KeyError as missing:
            watch.add("contract", path, f"no fixture for {missing} (seed or agents scenario not run?)")
            continue
        body = api.get(f"/api/v1{url}")
        found: list[str] = []
        for i, item in enumerate(_envelope(kind, body, url, found)):
            compare(types, name, item, f"GET {path} {name}" + (f"[{i}]" if kind != "object" else ""), found)
        # Elements share a shape: report each distinct problem once.
        seen: set[str] = set()
        for issue in found:
            key = re.sub(r"\[\d+\]", "[]", issue)
            if key not in seen:
                seen.add(key)
                watch.add("contract", url, issue)


def run(ctx: Ctx, watch: Watch) -> None:
    # Agent routes are checked live by the agents scenario.
    check(ctx, watch, [e for e in ENDPOINTS if "{agent" not in e[0]])
