"""D (part 1). Public agent endpoints: /install.sh, version, downloads and
checksums (verified with sha256sum)."""

import os
import shutil
import subprocess

ARTIFACTS = [(arch, b) for arch in ("amd64", "arm64") for b in ("infradash-agent", "infradash-installer")]


def run(ctx):
    rec, anon = ctx.rec, ctx.client()
    r = anon.get("/install.sh")
    rec.status(r, 200, "GET /install.sh (public)")
    script = r.raw.decode()
    rec.ok("__INFRADASH_SERVER_URL__" not in script, "install.sh placeholder replaced")
    rec.ok(f"DEFAULT_SERVER='{ctx.base}'" in script, "install.sh embeds the public URL single-quoted")
    rec.ok(r.headers.get("Cache-Control") == "no-store", "install.sh not cached")
    if shutil.which("bash"):
        path = os.path.join(ctx.tmp, "install.sh")
        with open(path, "w") as f:
            f.write(script)
        syn = subprocess.run(["bash", "-n", path], capture_output=True, text=True)
        rec.ok(syn.returncode == 0, "install.sh is valid bash", syn.stderr)
    _unsafe_public_url(ctx)

    v = anon.get("/api/agent/v1/version")
    rec.ok(v.status == 200 and v.body["protocol_version"] == 1 and v.body["version"], "version endpoint", v)
    ck = anon.get("/api/agent/v1/download/checksums.txt")
    rec.status(ck, 200, "checksums.txt (public)")
    lines = ck.raw.decode().splitlines()
    names = {ln.split()[-1] for ln in lines if ln.strip()}
    rec.ok({f"linux-{a}-{b}" for a, b in ARTIFACTS} <= names, "checksums list every artifact", names)
    ddir = os.path.join(ctx.tmp, "downloads")
    os.makedirs(ddir, exist_ok=True)
    with open(os.path.join(ddir, "checksums.txt"), "wb") as f:
        f.write(ck.raw)
    for arch, binary in ARTIFACTS:
        d = anon.get(f"/api/agent/v1/download/linux/{arch}/{binary}")
        ok = rec.status(d, 200, f"download linux/{arch}/{binary}")
        if ok:
            with open(os.path.join(ddir, f"linux-{arch}-{binary}"), "wb") as f:
                f.write(d.raw)
    if shutil.which("sha256sum"):
        chk = subprocess.run(["sha256sum", "-c", "checksums.txt"], cwd=ddir, capture_output=True, text=True)
        rec.ok(chk.returncode == 0, "downloaded binaries verify with sha256sum -c", chk.stdout + chk.stderr)
    else:
        ctx.rec.note("sha256sum not installed: checksum verification skipped")
    for bad in ("/api/agent/v1/download/windows/amd64/infradash-agent",
                "/api/agent/v1/download/linux/mips/infradash-agent",
                "/api/agent/v1/download/linux/amd64/infradash-server",
                "/api/agent/v1/download/linux/amd64/..%2f..%2fetc%2fpasswd"):
        rec.eq(anon.get(bad).status, 404, f"download refuses {bad.rsplit('/download/', 1)[1]}")
    info = ctx.admin.get("/api/v1/agents/install-info")
    rec.ok(info.status == 200 and info.body["server_url"] == ctx.base
           and info.body["script_url"] == ctx.base + "/install.sh"
           and len(info.body["binaries"]) == 4 and all(len(b["sha256"]) == 64 for b in info.body["binaries"]),
           "install-info lists binaries with sha256", info)


def _unsafe_public_url(ctx):
    """A public URL that would break out of the script's quotes is refused."""
    rec, c = ctx.rec, ctx.admin
    evil = "http://evil.example/'$(id)'"
    r = c.patch("/api/v1/settings", {"instance.public_url": evil})
    if r.status == 422:
        rec.ok(True, "settings refuse a shell-unsafe public URL")
        return
    s = ctx.client().get("/install.sh")
    rec.ok(s.status != 200 or "$(id)" not in s.raw.decode(), "install.sh never embeds a shell-unsafe URL", s)
    c.patch("/api/v1/settings", {"instance.public_url": ""})
