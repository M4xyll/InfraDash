"""Shared run context: configuration, API clients and the objects scenarios
create for later scenarios (ids, tokens, background processes)."""

import os
import signal
import subprocess

from .api import Client

ADMIN = {"username": "e2eadmin", "email": "admin@e2e.test", "password": "E2E-admin-password-1"}
VIEWER = {"username": "e2eviewer", "email": "viewer@e2e.test", "password": "E2E-viewer-password-1"}


class Context:
    def __init__(self, args, rec):
        self.args = args
        self.rec = rec
        self.base = args.server.rstrip("/")
        self.admin = Client(self.base)
        self.viewer = None
        self.ws = None  # realtime client subscribed to every topic (scenario K)
        self.ids = {}  # name -> uuid of objects created by earlier scenarios
        self.procs = []  # background processes to stop at the end
        self.cleanups = []  # callables run at the end (helper servers...)
        self.tmp = args.workdir
        os.makedirs(self.tmp, exist_ok=True)

    def client(self, bearer=None, origin=None):
        return Client(self.base, bearer=bearer, origin=origin)

    def spawn(self, name, argv, env=None):
        """Start a background process whose output goes to <workdir>/<name>.log."""
        log = open(os.path.join(self.tmp, name + ".log"), "ab")
        full_env = dict(os.environ)
        full_env.update(env or {})
        p = subprocess.Popen(argv, stdout=log, stderr=subprocess.STDOUT, env=full_env, start_new_session=True)
        p.e2e_name = name
        self.procs.append(p)
        return p

    def stop(self, p, sig=signal.SIGTERM, timeout=15):
        if p.poll() is None:
            p.send_signal(sig)
            try:
                p.wait(timeout)
            except subprocess.TimeoutExpired:
                p.kill()
                p.wait()
        if p in self.procs:
            self.procs.remove(p)

    def on_cleanup(self, fn):
        self.cleanups.append(fn)

    def sql(self, statement):
        """Run a statement in the throwaway database (docker exec psql), to fast-forward
        server-side timers the API cannot reach. Returns None without --pg-container."""
        name = getattr(self.args, "pg_container", "")
        if not name:
            return None
        res = subprocess.run(["docker", "exec", name, "psql", "-U", "postgres", "-d", "postgres", "-v",
                              "ON_ERROR_STOP=1", "-qAt", "-c", statement],
                             capture_output=True, text=True, timeout=30)
        return res.returncode == 0

    def cleanup(self):
        for p in list(self.procs):
            self.stop(p)
        for fn in reversed(self.cleanups):
            try:
                fn()
            except Exception as exc:  # cleanup must never mask the results
                print(f"cleanup error: {exc!r}")
        if self.ws:
            self.ws.close()
