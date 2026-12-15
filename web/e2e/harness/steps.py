"""Runs the steps of a scenario, recording a failed step instead of aborting."""

from __future__ import annotations

from typing import Callable

from playwright.sync_api import Page

from .session import Ctx
from .watch import Watch

Step = Callable[[Ctx, Page, Watch], None]


def _summary(exc: Exception) -> str:
    lines = [ln.strip() for ln in str(exc).splitlines() if ln.strip()]
    waiting = next((ln for ln in lines if ln.startswith("- waiting for")), "")
    return f"{type(exc).__name__}: {lines[0] if lines else ''} {waiting}".strip()


def run_steps(ctx: Ctx, page: Page, watch: Watch, prefix: str, steps: list[Step]) -> None:
    for step in steps:
        print(f"   - {step.__name__}")
        try:
            step(ctx, page, watch)
        except Exception as exc:  # noqa: BLE001 - report the step, go on with the next
            watch.add("crash", page.url, f"{step.__name__}: {_summary(exc)}")
            ctx.shot(page, f"{prefix}-FAIL-{step.__name__}")
            for _ in range(2):
                page.keyboard.press("Escape")
