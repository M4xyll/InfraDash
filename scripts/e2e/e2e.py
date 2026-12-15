#!/usr/bin/env python3
"""InfraDash backend end-to-end scenarios (stdlib only).

Drives a running server through its real API, the real agent binary and
local helper servers (webhook sink, fake anti-DDoS provider), then prints a
summary and exits non-zero on any failed check.

The server must be fresh (setup not done) or already set up with the e2e
admin account. scripts/e2e/run.sh starts a throwaway PostgreSQL + server and
calls this script; to target an existing server:

  python3 scripts/e2e/e2e.py --server http://127.0.0.1:18090 \\
      --setup-token "$INFRADASH_SETUP_TOKEN" --agent-bin bin/infradash-agent \\
      --server-log /path/to/server.log [--only A,B] [-v]

Scenarios (letters as in the test plan): K starts a WebSocket client first,
then A inventory, B IPAM, C storage/backups, D real agent, E simulated
Proxmox, F monitoring, G notifications, H integrations/anti-DDoS, I views,
J security, K realtime assertions. J's rate-limit checks run last because
they exhaust the per-IP login/enroll budgets.
"""

import argparse
import os
import sys
import tempfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from e2elib.check import CheckFailed, Recorder  # noqa: E402
from e2elib.context import Context  # noqa: E402
from scenarios import (  # noqa: E402
    a_inventory,
    b_ipam,
    c_storage,
    d_agent,
    e_proxmox,
    f_monitoring,
    g_notifications,
    h_ddos,
    i_views,
    j_security,
    k_realtime,
    setup,
)

PLAN = [
    ("setup", setup.run),
    ("K0 realtime connect", k_realtime.start),
    ("A inventory", a_inventory.run),
    ("B ipam", b_ipam.run),
    ("C storage & backups", c_storage.run),
    ("D agent", d_agent.run),
    ("E proxmox", e_proxmox.run),
    ("F monitoring", f_monitoring.run),
    ("G notifications", g_notifications.run),
    ("H integrations & ddos", h_ddos.run),
    ("I views", i_views.run),
    ("D2 agent offline & revoke", d_agent.finish),
    ("J security", j_security.run),
    ("K realtime", k_realtime.finish),
    ("J rate limits", j_security.rate_limits),
]


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--server", default=os.environ.get("E2E_SERVER", "http://127.0.0.1:18090"))
    ap.add_argument("--setup-token", default=os.environ.get("E2E_SETUP_TOKEN", ""))
    ap.add_argument("--agent-bin", default=os.environ.get("E2E_AGENT_BIN", "bin/infradash-agent"))
    ap.add_argument("--server-log", default=os.environ.get("E2E_SERVER_LOG", ""))
    ap.add_argument("--workdir", default=os.environ.get("E2E_WORKDIR") or tempfile.mkdtemp(prefix="infradash-e2e-"))
    ap.add_argument("--agent-run-seconds", type=int, default=int(os.environ.get("E2E_AGENT_RUN_SECONDS", "120")),
                    help="minimum time the agent reports before it is stopped")
    ap.add_argument("--only", default="", help="comma-separated scenario letters (setup and A, which creates the "
                    "shared fixtures, always run)")
    ap.add_argument("--pg-container", default=os.environ.get("E2E_PG_CONTAINER", ""),
                    help="Docker container of the server's throwaway PostgreSQL (run.sh sets it): lets a scenario "
                    "fast-forward server-side timers; without it those checks are skipped")
    ap.add_argument("-v", "--verbose", action="store_true")
    args = ap.parse_args()

    only = {s.strip().upper() for s in args.only.split(",") if s.strip()}
    rec = Recorder(verbose=args.verbose)
    ctx = Context(args, rec)
    print(f"workdir: {args.workdir}")
    try:
        for name, fn in PLAN:
            letter = name.split()[0][0].upper()
            if only and name != "setup" and letter not in only | {"A"}:
                continue
            rec.begin(name)
            try:
                fn(ctx)
            except CheckFailed:
                if name == "setup":
                    break
            except Exception as exc:  # keep going: report every scenario
                rec.crashed(exc)
                if name == "setup":
                    break
    finally:
        ctx.cleanup()
    sys.exit(0 if rec.summary() else 1)


if __name__ == "__main__":
    main()
