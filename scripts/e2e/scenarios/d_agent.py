"""D. Real agent: enrollment token → `infradash-agent enroll` → `run` in the
background; host facts, interfaces, filesystems, metrics, live metrics,
bandwidth, Docker containers, online → offline (status engine), single-use
token, revocation."""

import ipaddress
import json
import os
import re
import shutil
import socket
import stat
import subprocess
import time

from e2elib import notify
from e2elib.check import wait_until
from scenarios import d_downloads


def run(ctx):
    d_downloads.run(ctx)
    rec, c = ctx.rec, ctx.admin
    agent_bin = os.path.abspath(ctx.args.agent_bin)
    if not os.access(agent_bin, os.X_OK):
        rec.ok(False, f"agent binary {agent_bin} is executable", fatal=True)
    host_ip = _primary_ip()
    if host_ip:
        net = ipaddress.ip_network(f"{host_ip}/24", strict=False)
        r = c.post("/api/v1/ipam/subnets", {"cidr": str(net), "name": "e2e-agent-lan"})
        rec.status(r, (201, 409), "declare the agent host's /24 so its address gets assigned")

    tok = c.post("/api/v1/agents/enrollment-tokens", {"name": "e2e-agent", "max_uses": 1, "expires_in_hours": 1,
                                                      "location_id": ctx.ids["location2"]})
    rec.status(tok, 201, "create enrollment token", fatal=True)
    secret = tok.body["secret"]
    ctx.secrets_to_hide = getattr(ctx, "secrets_to_hide", []) + [secret]
    rec.ok(secret.startswith("ide_") and len(secret) == 44, "enrollment secret format ide_ + 40")
    inst = tok.body["install"]
    # The secret goes through stdin, never argv (no process list or sudo log exposure).
    rec.eq(inst["command"], f"(echo INFRADASH_ENROLL_TOKEN={secret}; curl -fsSL {ctx.base}/install.sh) | sudo bash -s",
           "install command")
    rec.eq(inst["premium_command"], inst["command"] + " -- --premium", "premium command")
    rec.eq(tok.body["token"]["state"], "active", "token state active")

    cfg_dir = os.path.join(ctx.tmp, "agent1")
    shutil.rmtree(cfg_dir, ignore_errors=True)  # a reused workdir must not hold an old enrollment
    os.makedirs(cfg_dir)
    cfg = os.path.join(cfg_dir, "agent.yaml")
    enr = _enroll(ctx, agent_bin, cfg, secret)
    rec.ok(enr.returncode == 0, "agent enroll succeeds", enr.stdout + enr.stderr)
    if enr.returncode != 0:
        return
    rec.eq(stat.S_IMODE(os.stat(cfg).st_mode), 0o600, "agent.yaml written with mode 0600")
    text = open(cfg).read()
    agent_token = re.search(r"agent_token:\s*(\S+)", text).group(1).strip("'\"")
    ctx.agent_token = agent_token
    ctx.secrets_to_hide.append(agent_token)
    asset_id = re.search(r"asset_id:\s*(\S+)", text).group(1).strip("'\"")
    agent_id = re.search(r"agent_id:\s*(\S+)", text).group(1).strip("'\"")
    ctx.ids.update(agent_asset=asset_id, agent=agent_id)
    _set_state_file(cfg, os.path.join(cfg_dir, "state.json"))

    again = _enroll(ctx, agent_bin, os.path.join(cfg_dir, "again.yaml"), secret)
    out = (again.stdout + again.stderr).lower()
    rec.ok(again.returncode != 0 and ("401" in out or "invalid" in out),
           "second enroll with a single-use token fails (401)", out)
    direct = ctx.client().post("/api/agent/v1/enroll", {"token": secret, "protocol_version": 1,
                                                        "host": {"hostname": "x"}})
    rec.eq((direct.status, direct.code), (401, "invalid_token"), "reused enrollment token → 401 invalid_token")
    toks = c.get("/api/v1/agents/enrollment-tokens?include_inactive=true").body["items"]
    rec.eq(next((t["state"], t["use_count"]) for t in toks if t["id"] == tok.body["token"]["id"]), ("exhausted", 1),
           "token exhausted after one use")
    r = c.post("/api/v1/backups/targets", {"name": "e2e-agent-root", "type": "server", "capacity_source": "agent",
                                           "asset_id": asset_id, "mountpoint": "/"})
    rec.status(r, 201, "agent-measured backup target on the agent's asset")
    ctx.ids["agent_root_target"] = r.body.get("id")

    proc = ctx.spawn("agent1", [agent_bin, "run", "--config", cfg])
    ctx.agent_proc, ctx.agent_cfg, ctx.agent_started = proc, cfg, time.monotonic()
    online = wait_until(lambda: _agent(c, agent_id).get("online"), 30)
    rec.ok(online, "agent online after starting", fatal=True)
    r = c.patch(f"/api/v1/agents/{agent_id}", {"report_interval_seconds": 5})
    rec.ok(r.status == 200 and r.body["report_interval_seconds"] == 5, "PATCH agent report interval", r)
    rec.eq(c.patch(f"/api/v1/agents/{agent_id}", {"report_interval_seconds": 2}).status, 422, "interval < 5 refused")
    _check_inventory(ctx, asset_id, host_ip)
    _check_metrics(ctx, asset_id, cfg)


def finish(ctx):
    """Runs after the other scenarios so the agent reports for a while (and
    the views see a live host): then offline detection and revocation."""
    rec, c = ctx.rec, ctx.admin
    if not getattr(ctx, "agent_proc", None):
        rec.ok(False, "agent was not started by scenario D")
        return
    asset_id, agent_id = ctx.ids["agent_asset"], ctx.ids["agent"]
    left = ctx.args.agent_run_seconds - (time.monotonic() - ctx.agent_started)
    if left > 0:
        time.sleep(left)
    ran = time.monotonic() - ctx.agent_started
    rec.ok(ctx.agent_proc.poll() is None, f"agent still running after {ran:.0f}s")
    pts = c.get(f"/api/v1/metrics/assets/{asset_id}?range=1h").body["points"]
    # The 1h series has 10 s buckets: one point per bucket while reporting.
    rec.ok(len(pts) >= ran / 10 - 2, f"metric samples keep flowing ({len(pts)} points in {ran:.0f}s)")
    _online_offline(ctx, os.path.abspath(ctx.args.agent_bin), ctx.agent_cfg, asset_id, agent_id)


def _enroll(ctx, agent_bin, cfg, secret):
    env = dict(os.environ, INFRADASH_ENROLL_TOKEN=secret)
    return subprocess.run([agent_bin, "enroll", "--server", ctx.base, "--insecure-http", "--config", cfg,
                           "--proxmox=false"], env=env, capture_output=True, text=True, timeout=60)


def _set_state_file(cfg, path):
    """The default state path (/var/lib/...) is not writable by a test user."""
    text = open(cfg).read()
    text = re.sub(r"(?m)^state_file:.*$", f"state_file: {path}", text)
    fd = os.open(cfg, os.O_WRONLY | os.O_TRUNC)
    os.write(fd, text.encode())
    os.close(fd)


def _primary_ip():
    try:
        s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
        s.connect(("192.0.2.1", 9))  # no packet is sent for UDP connect
        ip = s.getsockname()[0]
        s.close()
        return None if ip.startswith("127.") else ip
    except OSError:
        return None


def _agent(c, agent_id):
    r = c.get(f"/api/v1/agents/{agent_id}")
    return r.body if r.status == 200 else {}


def _check_inventory(ctx, asset_id, host_ip):
    rec, c = ctx.rec, ctx.admin
    a = wait_until(lambda: (lambda d: d if d.get("interfaces") and d.get("cpu_cores") else None)(
        c.get(f"/api/v1/assets/{asset_id}").body), 30)
    rec.ok(a, "agent inventory reached the asset", fatal=True)
    rec.eq((a["kind"], a["source"], a["location_id"]), ("server", "agent", ctx.ids["location2"]),
           "enrolled asset kind/source/location from the token")
    rec.ok(a["hostname"] and a["os"] and a["cpu_model"] and a["memory_bytes"] and a["disk_bytes"],
           "host facts filled", {k: a[k] for k in ("hostname", "os", "cpu_model", "memory_bytes", "disk_bytes")})
    rec.ok(a["agent"] and a["agent"]["online"] and a["agent"]["status"] == "active", "asset embeds AgentBrief")
    rec.ok(any(i["is_uplink"] for i in a["interfaces"]), "an uplink interface is reported")
    rates = wait_until(lambda: any(i["rx_bps"] or i["tx_bps"] for i in
                                   c.get(f"/api/v1/assets/{asset_id}").body["interfaces"]), 30)
    rec.ok(rates, "interface rates filled from live metrics")
    rec.ok(any(f["mountpoint"] == "/" for f in a["filesystems"]), "root filesystem reported")
    rec.ok(not any(f["fstype"] in ("tmpfs", "proc", "sysfs", "overlay") for f in a["filesystems"]),
           "pseudo filesystems excluded")
    if host_ip:
        ips = c.get(f"/api/v1/ipam/addresses?asset_id={asset_id}").body["items"]
        rec.ok(any(x["address"] == host_ip and x["source"] == "agent" and x["status"] == "assigned" for x in ips),
               "host address inside a declared subnet assigned (source=agent)", ips)
        rec.ok(all(x["source"] == "agent" for x in ips), "only addresses inside known subnets are recorded")
    tgt = ctx.ids.get("agent_root_target")
    if tgt:
        t = c.get(f"/api/v1/backups/targets/{tgt}").body
        rec.ok(t["total_bytes"] > 0 and t["capacity_updated_at"], "agent fills the agent-measured backup target", t)
    if _docker_readable():
        n = _docker_count()
        kids = wait_until(lambda: [x for x in c.get(f"/api/v1/assets?parent_id={asset_id}&kind=container&limit=500")
                                   .body["items"]] if n else [], 20)
        rec.ok(n == 0 or len(kids or []) == n, f"Docker containers discovered ({n} on this host)", len(kids or []))
        if kids:
            k = kids[0]
            rec.ok(k["subtype"] == "docker" and k["source"] == "agent" and k["external_ref"].startswith(f"agent:{asset_id}:docker:")
                   and k["image"], "container asset fields", k)
            ctx.ids["docker_children"] = len(kids)
    else:
        ctx.rec.note("docker socket not readable by this user: container discovery not exercised")


def _docker_readable():
    return os.access("/var/run/docker.sock", os.R_OK | os.W_OK)


def _docker_count():
    try:
        out = subprocess.run(["docker", "ps", "-aq"], capture_output=True, text=True, timeout=20).stdout
        return len(out.split())
    except (OSError, subprocess.SubprocessError):
        return 0


def _check_metrics(ctx, asset_id, cfg):
    rec, c = ctx.rec, ctx.admin
    live = wait_until(lambda: next((x for x in c.get("/api/v1/metrics/live").body["items"]
                                    if x["asset_id"] == asset_id), None), 20)
    rec.ok(live and live["cpu_pct"] is not None and live["mem_total"], "live metrics for the agent's asset", live)
    series = wait_until(lambda: (lambda b: b if len(b["points"]) >= 2 else None)(
        c.get(f"/api/v1/metrics/assets/{asset_id}?range=1h").body), 30)
    rec.ok(series, "metric samples stored (≥2 points in 1h)")
    if series:
        rec.eq((series["range"], series["asset_id"]), ("1h", asset_id), "series envelope")
        p = series["points"][-1]
        rec.ok(p["cpu_pct"] is not None and p["mem_used"] and p["disk_total"], "metric point fields", p)
    for rng in ("6h", "24h", "7d", "30d"):
        rec.status(c.get(f"/api/v1/metrics/assets/{asset_id}?range={rng}"), 200, f"metrics range {rng}")
    rec.eq(c.get(f"/api/v1/metrics/assets/{asset_id}?range=2y").status, 422, "invalid range → 422")
    bw = c.get("/api/v1/bandwidth/summary").body
    mine = next((x for x in bw["assets"] if x["asset"]["id"] == asset_id), None)
    rec.ok(mine is not None, "bandwidth summary lists the agent's server", bw)
    rec.ok(bw["total"]["rx_bps"] >= (mine or {}).get("rx_bps", 0), "bandwidth total includes the server")
    h = c.get(f"/api/v1/bandwidth/history?asset_id={asset_id}&range=1h").body
    rec.ok(h["points"] and set(h["stats"].keys()) == {"rx_avg", "tx_avg", "rx_max", "tx_max", "rx_p95", "tx_p95",
                                                      "rx_bytes", "tx_bytes"}, "bandwidth history + stats", h)
    total = c.get("/api/v1/bandwidth/history?range=1h").body
    rec.ok(total["asset_id"] is None and total["points"], "total bandwidth history", total)
    st = subprocess.run([os.path.abspath(ctx.args.agent_bin), "status", "--config", cfg, "--json"],
                        capture_output=True, text=True, timeout=20)
    try:
        sj = json.loads(st.stdout)
    except ValueError:
        sj = {}
    rec.ok(st.returncode == 0 and sj.get("enrolled") and sj.get("last_success") and sj.get("asset_id") == asset_id,
           "agent status --json reports a successful report", st.stdout + st.stderr)


def _online_offline(ctx, agent_bin, cfg, asset_id, agent_id):
    rec, c = ctx.rec, ctx.admin
    wait_until(lambda: c.get(f"/api/v1/assets/{asset_id}").body["status"] == "up", 15)
    rec.eq(c.get(f"/api/v1/assets/{asset_id}").body["status"], "up", "asset up while the agent reports")
    ctx.stop(ctx.agent_proc)
    t0 = time.monotonic()
    off = wait_until(lambda: not _agent(c, agent_id).get("online"), 60, 1)
    rec.ok(off, "agent offline after it stopped", fatal=False)
    down = wait_until(lambda: c.get(f"/api/v1/assets/{asset_id}").body["status"] == "down", 30, 1)
    rec.ok(down, f"status engine marks the asset down ({time.monotonic() - t0:.0f}s after stop)")
    ev = c.get(f"/api/v1/status/events?asset_id={asset_id}").body["items"]
    rec.ok(any(e["to_status"] == "down" and e["from_status"] == "up" for e in ev), "status_events has up → down", ev)
    if ctx.ws:
        rec.ok(ctx.ws.wait_event(lambda m: m["event"] == "agent.connection_changed"
                                 and m["data"]["agent_id"] == agent_id and not m["data"]["online"], 5),
               "WebSocket agent.connection_changed online=false")
    if getattr(ctx, "sink", None):
        got = notify.wait_event(ctx.sink, "agent.offline", 25, lambda d: d.get("agent_id") == agent_id)
        rec.ok(got and notify.signature_ok(got), "agent.offline notification delivered (signed)")
    # Restart, then revoke: the agent must get 401 and stop reporting.
    proc = ctx.spawn("agent1-restart", [agent_bin, "run", "--config", cfg])
    rec.ok(wait_until(lambda: _agent(c, agent_id).get("online"), 30), "agent back online after restart")
    r = c.post(f"/api/v1/agents/{agent_id}/revoke")
    rec.ok(r.status == 200 and r.body["status"] == "revoked", "revoke agent", r)
    time.sleep(12)
    seen1 = _agent(c, agent_id).get("last_seen_at")
    time.sleep(12)
    seen2 = _agent(c, agent_id).get("last_seen_at")
    rec.eq(seen1, seen2, "revoked agent no longer accepted (last_seen_at frozen)")
    log = open(os.path.join(ctx.tmp, "agent1-restart.log"), errors="replace").read()
    rec.ok("401" in log or "unauthorized" in log.lower() or "revoked" in log.lower(), "agent logs the 401 loudly")
    rep = ctx.client(bearer=ctx.agent_token).post("/api/agent/v1/report", {"protocol_version": 1, "metrics": {}})
    rec.eq(rep.status, 401, "report with a revoked token → 401")
    rec.eq(_agent(c, agent_id).get("online"), False, "revoked agent shown offline")
    ctx.stop(proc)
    rec.status(c.delete(f"/api/v1/agents/{agent_id}"), 204, "delete agent")
    a = c.get(f"/api/v1/assets/{asset_id}")
    rec.ok(a.status == 200 and a.body["agent"] is None, "asset kept without agent after agent deletion", a)
