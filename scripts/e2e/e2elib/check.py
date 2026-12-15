"""Assertion helpers that record results instead of aborting the whole run.

A failed check inside a scenario raises CheckFailed only when `fatal=True`;
otherwise it is recorded and the scenario continues, so one run reports every
defect at once.
"""

import time
import traceback


class CheckFailed(Exception):
    pass


class Recorder:
    def __init__(self, verbose=False):
        self.verbose = verbose
        self.scenario = "-"
        self.passed = 0
        self.failures = []  # (scenario, message)
        self.notes = []  # (scenario, message): environment limitations, skips

    def begin(self, name):
        self.scenario = name
        print(f"\n=== {name}", flush=True)

    def ok(self, cond, msg, detail=None, fatal=False):
        if cond:
            self.passed += 1
            if self.verbose:
                print(f"  ok   {msg}", flush=True)
            return True
        text = msg if detail is None else f"{msg}: {detail}"
        self.failures.append((self.scenario, text))
        print(f"  FAIL {text}", flush=True)
        if fatal:
            raise CheckFailed(text)
        return False

    def eq(self, got, want, msg, fatal=False):
        return self.ok(got == want, msg, f"got {got!r}, want {want!r}", fatal)

    def status(self, resp, want, msg, fatal=False):
        wants = want if isinstance(want, (tuple, list, set)) else (want,)
        return self.ok(resp.status in wants, msg, f"HTTP {resp.status} {resp.raw[:400]!r}", fatal)

    def note(self, msg):
        self.notes.append((self.scenario, msg))
        print(f"  note {msg}", flush=True)

    def crashed(self, exc):
        if isinstance(exc, CheckFailed):
            return
        self.failures.append((self.scenario, f"scenario crashed: {exc!r}"))
        traceback.print_exc()

    def summary(self):
        print(f"\n{self.passed} checks passed, {len(self.failures)} failed")
        for s, n in self.notes:
            print(f"  note [{s}] {n}")
        for s, f in self.failures:
            print(f"  FAIL [{s}] {f}")
        return not self.failures


def wait_until(fn, timeout, interval=0.5):
    """Poll fn() until it returns a truthy value or timeout seconds elapse."""
    deadline = time.monotonic() + timeout
    last = None
    while True:
        last = fn()
        if last:
            return last
        if time.monotonic() >= deadline:
            return last
        time.sleep(interval)
