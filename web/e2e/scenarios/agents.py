"""Agent enrollment wizard end to end with a real agent binary.

The command shown by the wizard
("(echo INFRADASH_ENROLL_TOKEN=ide_…; curl -fsSL …/install.sh) | sudo bash -s":
the token reaches the installer on stdin, never in argv) is adapted to this
machine: the same token is given to `infradash-agent enroll` through the same
INFRADASH_ENROLL_TOKEN variable against the local plain-HTTP server, then
`infradash-agent run` reports until the wizard sees the connection.
"""

from __future__ import annotations

import re
import subprocess
import tempfile
from pathlib import Path

from playwright.sync_api import Page, expect

from harness import ui
from harness.session import Ctx, admin_page, check_i18n, settle, visit
from harness.steps import run_steps
from harness.watch import Watch
from scenarios import contract

AGENT_NAME = "e2e-agent-host"
_proc: subprocess.Popen | None = None


def agent_bin(ctx: Ctx) -> str:
    path = ctx.state.get("agent_bin")
    if not path or not Path(path).exists():
        raise RuntimeError("pass --agent-bin PATH (an infradash-agent build for this machine)")
    return path


def start_agent(ctx: Ctx, token: str) -> None:
    global _proc
    work = Path(tempfile.mkdtemp(prefix="e2e-web-agent-"))
    config = work / "agent.yaml"
    subprocess.run(
        [agent_bin(ctx), "enroll", "--server", ctx.base_url, "--insecure-http", "--config", str(config), "--docker=false", "--proxmox", "false", "--name", AGENT_NAME],
        env={"INFRADASH_ENROLL_TOKEN": token, "PATH": "/usr/bin:/bin"},
        check=True,
        capture_output=True,
        timeout=30,
    )
    # The default state file lives under /var/lib; keep it in the work dir.
    text = config.read_text()
    text = re.sub(r"(?m)^state_file:.*$", f"state_file: {work / 'state.json'}", text)
    config.write_text(text)
    _proc = subprocess.Popen([agent_bin(ctx), "run", "--config", str(config)], stdout=(work / "agent.log").open("w"), stderr=subprocess.STDOUT)
    ctx.state["agent_work"] = str(work)


def stop_agent() -> None:
    global _proc
    if _proc and _proc.poll() is None:
        _proc.terminate()
        _proc.wait(timeout=10)
    _proc = None


def wizard(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/agents?create=1")
    dlg = ui.dialog(page)
    expect(dlg).to_contain_text("Where are you installing the agent?")
    dlg.get_by_role("radio", name=re.compile("^A new server")).click()
    ui.pick(dlg, "Location", "Home lab", root=page)
    ui.fill(dlg, "Token label", "e2e agent install")
    check_i18n(page, watch)
    ctx.shot(page, "agents-wizard-target")
    dlg.get_by_role("button", name="Next").click()
    check_i18n(page, watch)
    ctx.shot(page, "agents-wizard-options")
    dlg.get_by_role("button", name="Generate install command").click()
    code = dlg.locator("pre, code").filter(has_text="INFRADASH_ENROLL_TOKEN").first
    expect(code).to_be_visible()
    # The code block shows a "$" prompt before the command.
    command = code.inner_text().lstrip("$").strip()
    check_i18n(page, watch)
    ctx.shot(page, "agents-wizard-install")
    m = re.search(r"INFRADASH_ENROLL_TOKEN=(ide_[A-Za-z0-9]+)", command)
    shape_ok = f"; curl -fsSL {ctx.base_url.rstrip('/')}/install.sh) | sudo bash -s" in command and command.endswith(
        "| sudo bash -s"
    )
    if not watch.check(m is not None and shape_ok and "--token" not in command, page.url, f"unexpected install command: {command!r}"):
        return
    # The premium tab carries --premium.
    dlg.get_by_role("tab", name=re.compile("^Premium")).click()
    premium = dlg.locator("pre, code").filter(has_text="--premium")
    watch.check(premium.count() > 0 and premium.first.is_visible(), page.url, "premium command without --premium")
    dlg.get_by_role("button", name="I ran the command").click()
    check_i18n(page, watch)
    ctx.shot(page, "agents-wizard-waiting")
    start_agent(ctx, m.group(1))
    expect(dlg.get_by_text("The agent is enrolled and reporting.")).to_be_visible(timeout=45_000)
    # The success step names the asset once its entrance animation is over.
    expect(dlg.get_by_role("heading", level=3)).to_be_visible()
    settle(page, 900)
    check_i18n(page, watch)
    ctx.shot(page, "agents-wizard-connected")
    dlg.get_by_role("link", name="Open the asset").click()
    page.wait_for_url(re.compile(r"/assets/"))
    # Reruns leave the previous host's asset behind (deleting an agent keeps
    # its asset), so follow the asset the wizard links to, not the name.
    asset_id = re.search(r"/assets/([0-9a-f-]{36})", page.url).group(1)
    expect(page.get_by_role("heading", level=1)).to_contain_text(AGENT_NAME)
    # Live usage arrives through the realtime feed within a few reports.
    expect(page.get_by_text("No live metrics")).to_have_count(0, timeout=40_000)
    settle(page, 2000)
    check_i18n(page, watch)
    ctx.shot(page, "agents-asset-live")
    for tab in ("Metrics", "Network", "Storage"):
        page.get_by_role("tab", name=re.compile(f"^{tab}")).click()
        settle(page, 800)
        check_i18n(page, watch)
        ctx.shot(page, f"agents-asset-tab-{tab}")
    asset = ctx.api().get(f"/api/v1/assets/{asset_id}")
    watch.check((asset["location"] or {}).get("name") == "Home lab", page.url, f"enrolled asset location {asset['location']}")
    watch.check(asset["agent"] is not None and asset["agent"]["online"], page.url, f"asset agent {asset['agent']}")
    watch.check(asset["status"] == "up", page.url, f"asset status {asset['status']}")
    ctx.state.setdefault("ids", {})["asset:agent"] = asset["id"]


def manage_agent(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/agents")
    r = ui.row(page, AGENT_NAME)
    expect(r).to_contain_text(re.compile("Online", re.I))
    ctx.shot(page, "agents-list-online")
    r.get_by_role("button", name=re.compile("Actions", re.I)).click()
    page.get_by_role("menuitem", name=re.compile("^(Settings|Edit|Configure)")).first.click()
    dlg = ui.dialog(page)
    check_i18n(page, watch)
    ctx.shot(page, "agents-sheet")
    page.keyboard.press("Escape")
    ui.expect_closed(page)
    # Bandwidth and dashboard show the agent's live traffic.
    visit(ctx, page, watch, "/bandwidth")
    expect(page.get_by_text(AGENT_NAME).first).to_be_visible(timeout=20_000)
    ctx.shot(page, "bandwidth-with-agent")
    visit(ctx, page, watch, "/", shot="dashboard-with-agent")
    contract.check(ctx, watch, contract.AGENT_ENDPOINTS)
    # Stop the agent, then revoke and delete it from the UI.
    stop_agent()
    visit(ctx, page, watch, "/agents")
    r = ui.row(page, AGENT_NAME)
    r.get_by_role("button", name=re.compile("Actions", re.I)).click()
    page.get_by_role("menuitem", name=re.compile("^Revoke")).click()
    check_i18n(page, watch)
    # The dialogs name the agent by its host name (the machine's).
    host = ctx.api().get(f"/api/v1/agents?q={AGENT_NAME}")["items"][0]["hostname"] or AGENT_NAME
    ui.confirm(page, re.compile("^Revoke"), typed=host)
    settle(page)
    ag = next(a for a in ctx.api().get(f"/api/v1/agents?q={AGENT_NAME}")["items"])
    watch.check(ag["status"] == "revoked", page.url, f"agent status after revoke: {ag['status']}")
    page.get_by_role("button", name=re.compile("^Revoked|^All")).first.click() if page.get_by_role("button", name=re.compile("^Revoked")).count() else None
    settle(page)
    r = ui.row(page, AGENT_NAME)
    r.get_by_role("button", name=re.compile("Actions", re.I)).click()
    page.get_by_role("menuitem", name=re.compile("^Delete")).click()
    ui.confirm(page, re.compile("^Delete"), typed=host)
    settle(page)
    watch.check(not ctx.api().get(f"/api/v1/agents?q={AGENT_NAME}")["items"], page.url, "agent not deleted")
    asset_id = ctx.state["ids"]["asset:agent"]
    watch.check(any(a["id"] == asset_id for a in ctx.api().get(f"/api/v1/assets?q={AGENT_NAME}")["items"]), page.url, "deleting the agent removed its asset")


def tokens(ctx: Ctx, page: Page, watch: Watch) -> None:
    visit(ctx, page, watch, "/agents")
    tab = page.get_by_role("tab", name=re.compile("Enrollment", re.I))
    if tab.count():
        tab.first.click()
        settle(page)
    check_i18n(page, watch)
    ctx.shot(page, "agents-enrollment-tokens")


def run(ctx: Ctx, watch: Watch) -> None:
    page = admin_page(ctx, watch)
    try:
        run_steps(ctx, page, watch, "agents", [wizard, manage_agent, tokens])
    finally:
        stop_agent()
    page.context.close()
