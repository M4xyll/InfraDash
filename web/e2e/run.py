#!/usr/bin/env python3
"""Runs the InfraDash browser end-to-end scenarios against a live server.

Usage (see README.md):
    python run.py --base-url http://127.0.0.1:18091 --server-log /tmp/server.log [scenario ...]
"""

from __future__ import annotations

import argparse
import importlib
import json
import sys
import time
import traceback
from pathlib import Path

from playwright.sync_api import sync_playwright

from harness.session import Ctx
from harness.watch import Watch

# Order matters: setup creates the admin, seed creates the data the page
# scenarios rely on, auth enables 2FA late so earlier logins stay simple.
SCENARIOS = [
    "setup",
    "seed",
    "crawl",
    "inventory",
    "ipam",
    "storage",
    "monitoring",
    "topology",
    "ddos",
    "integrations",
    "agents",
    "admin",
    "a11y",
    "tv",
    "contract",
    "auth",
]


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--base-url", default="http://127.0.0.1:18091")
    parser.add_argument("--server-log", type=Path, help="server log, read for the setup token")
    parser.add_argument("--out", type=Path, default=Path("/tmp/e2e-web"), help="screenshots, state and report")
    parser.add_argument("--headed", action="store_true")
    parser.add_argument("--agent-bin", type=Path, help="infradash-agent binary for the enrollment scenario")
    parser.add_argument("scenarios", nargs="*", default=SCENARIOS)
    args = parser.parse_args()

    unknown = [s for s in args.scenarios if s not in SCENARIOS]
    if unknown:
        parser.error(f"unknown scenarios: {', '.join(unknown)} (known: {', '.join(SCENARIOS)})")

    report: dict[str, list[str]] = {}
    with sync_playwright() as pw:
        browser = pw.chromium.launch(headless=not args.headed)
        ctx = Ctx(
            pw=pw,
            browser=browser,
            base_url=args.base_url.rstrip("/"),
            out_dir=args.out / "shots",
            state_file=args.out / "state.json",
            server_log=args.server_log,
        )
        ctx.load_state()
        if args.agent_bin:
            ctx.state["agent_bin"] = str(args.agent_bin)
        for name in args.scenarios:
            watch = Watch(name)
            print(f"== {name}")
            started = time.monotonic()
            try:
                importlib.import_module(f"scenarios.{name}").run(ctx, watch)
            except Exception as exc:  # noqa: BLE001 - report and continue with the next scenario
                watch.add("crash", "", f"{type(exc).__name__}: {exc}")
                traceback.print_exc()
            ctx.save_state()
            report[name] = [str(i) for i in watch.issues]
            print(f"   {len(watch.issues)} issue(s) in {time.monotonic() - started:.1f}s")
        ctx.reset_api()
        browser.close()

    args.out.mkdir(parents=True, exist_ok=True)
    (args.out / "report.json").write_text(json.dumps(report, indent=2))
    total = sum(len(v) for v in report.values())
    print(f"\n{total} issue(s); report: {args.out / 'report.json'}")
    return 1 if total else 0


if __name__ == "__main__":
    sys.exit(main())
