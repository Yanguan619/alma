#!/usr/bin/env python3
"""ship-local.py — the local finish line for this fork: sync, verify, push, package.

Run it from anywhere (Git Bash, cmd, PowerShell); it works on Windows, macOS and
Linux and only needs python 3, git, go, pnpm and node (pnpm/node only for the
pack step):

    python scripts/ship-local.py                    # everything, on the current branch
    python scripts/ship-local.py --skip-tests       # skip build/vet/test
    python scripts/ship-local.py --no-pack          # don't build the installer
    python scripts/ship-local.py --no-push          # touch no remote
    python scripts/ship-local.py --branch feat/x    # work on another branch
    python scripts/ship-local.py --skip-sync        # don't fetch/rebase
    python scripts/ship-local.py --no-self-test     # almapack without -self-test
    python scripts/ship-local.py --dry-run          # print the plan, run nothing

Steps, in this order; the first one that fails stops the run:

  1. sync     git fetch upstream; fast-forward main to upstream/main; rebase the
              branch onto upstream/main. A conflict stops here: the rebase is
              aborted again (nothing is auto-resolved), the conflicted files are
              printed, and the tree is left clean for you to resolve by hand.
  2. verify   in desktop-native: go build ./..., go vet ./internal/app/,
              go test ./internal/app/ -run 'TestTb|TestRcHostBar|TestSidebar'
              -count=1, go test ./internal/i18n/ -count=1
  3. push     git push --force-with-lease origin <branch>, then git push origin
              main (the fork's mirror of upstream/main)
  4. pack     pnpm build:server at the repo root, then
              go run ./cmd/almapack -repo <repo> -vendor repo [-self-test], then
              copy the NSIS installer and latest.yml into dist/

Why -vendor repo instead of almapack's default -vendor fetch: fetch downloads
bun, uv, rtk and lark-cli from GitHub release URLs, which this machine cannot
reach. repo uses the checkout's vendor/ as it is; when a tool is missing there,
the script copies it from an installed Alma (or an earlier package under
desktop-native/build/package/app) and checks its --version against the versions
almapack pins in cmd/almapack/k2_vendor.go, so a stale binary cannot slip in
silently. Set ALMA_INSTALL_DIR to point at a different Alma install.

The whole run is tee'd to dist/ship-local-<timestamp>.log (dist/ is gitignored).

This script belongs to the fork (origin: Yanguan619/alma). It never pushes to
yetone/alma and never creates a release tag, so yetone/alma-releases — which
belongs to upstream anyway — is never triggered.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import shutil
import subprocess
import sys
import time
from dataclasses import dataclass, field
from pathlib import Path
from typing import Callable, Optional, Sequence

WINDOWS = os.name == "nt"

# vendor/ folder name of the windows/amd64 target (cmd/almapack/k2_vendor.go:
# k2VendorPlatform).
PLATFORM_DIR = "win32-x64"

# The binaries each vendor tool needs for windows/amd64, as the installed Alma
# ships them (cmd/almapack/stage.go copies vendor/<tool>/<platform> whole).
VENDOR_TOOLS = {
    "bun": ["bun.exe"],
    "uv": ["uv.exe", "uvx.exe"],
    "rtk": ["rtk.exe"],
    "lark-cli": ["lark-cli.exe"],
}

# The test selection the board work is verified by.
TB_TESTS = "TestTb|TestRcHostBar|TestSidebar"


class Fail(Exception):
    """A step failed; the message is what the user needs to read."""


class Log:
    def __init__(self) -> None:
        self.path: Optional[Path] = None
        self.fh = None

    def open(self, path: Path) -> None:
        self.path = path
        path.parent.mkdir(parents=True, exist_ok=True)
        self.fh = path.open("w", encoding="utf-8")

    def line(self, msg: str = "") -> None:
        print(msg, flush=True)
        if self.fh is not None:
            self.fh.write(msg + "\n")
            self.fh.flush()

    def close(self) -> None:
        if self.fh is not None:
            self.fh.close()
            self.fh = None


# --------------------------------------------------------------------------- #
# running commands


def _resolve(argv: Sequence[str]) -> list:
    """Expand argv[0] to the full path the shell would have picked.

    On Windows `pnpm` is a .cmd shim and CreateProcess only appends `.exe` when
    searching PATH, so a bare `pnpm` would not be found.
    """
    out = [str(a) for a in argv]
    found = shutil.which(out[0])
    if found:
        out[0] = found
    return out


def _is_batch(path: str) -> bool:
    return WINDOWS and path.lower().endswith((".cmd", ".bat"))


def _spawn(cmd: list, cwd: Path, log: Log, env: Optional[dict] = None) -> tuple:
    """Run cmd, streaming its output into the log; return (rc, tail lines)."""
    kwargs = dict(
        cwd=str(cwd),
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        text=True,
        encoding="utf-8",
        errors="replace",
        bufsize=1,
    )
    if env:
        full = os.environ.copy()
        full.update(env)
        kwargs["env"] = full
    try:
        proc = subprocess.Popen(cmd, **kwargs)
    except OSError:
        if not _is_batch(cmd[0]):
            raise
        proc = subprocess.Popen([os.environ.get("COMSPEC", "cmd.exe"), "/c", *cmd], **kwargs)
    tail: list = []
    for line in proc.stdout:
        line = line.rstrip("\r\n")
        log.line(line)
        tail.append(line)
        if len(tail) > 40:
            tail.pop(0)
    return proc.wait(), tail


def _cmdline(argv: Sequence[str]) -> str:
    """argv as a shell would want to see it, for the log and --dry-run."""
    out = []
    for a in argv:
        a = str(a)
        out.append(f'"{a}"' if any(c in a for c in ' \t"|&<>^()') else a)
    return " ".join(out)


def run(argv: Sequence[str], cwd: Path, log: Log, env: Optional[dict] = None) -> None:
    """Run a command the run depends on; raise Fail when it exits non-zero."""
    cmd = _resolve(argv)
    log.line(f"$ {_cmdline(argv)}")
    t0 = time.time()
    rc, tail = _spawn(cmd, cwd, log, env)
    if rc != 0:
        hint = "\n".join("    " + l for l in tail[-8:])
        raise Fail(f"{argv[0]} exited {rc}\n{hint}")
    log.line(f"  ok, {time.time() - t0:.1f}s")


def capture(argv: Sequence[str], cwd: Path) -> tuple:
    """Run a plumbing command and return (rc, combined output), not the log."""
    cmd = _resolve(argv)
    try:
        proc = subprocess.run(
            cmd, cwd=str(cwd), stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
            text=True, encoding="utf-8", errors="replace",
        )
    except OSError:
        if not _is_batch(cmd[0]):
            raise
        proc = subprocess.run(
            [os.environ.get("COMSPEC", "cmd.exe"), "/c", *cmd], cwd=str(cwd),
            stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True,
            encoding="utf-8", errors="replace",
        )
    return proc.returncode, (proc.stdout or "")


def git(ctx: "Ctx", *args: str) -> None:
    run(["git", *args], ctx.repo, ctx.log)


def git_out(ctx: "Ctx", *args: str) -> str:
    rc, out = capture(["git", *args], ctx.repo)
    if rc != 0:
        raise Fail(f"git {' '.join(args)} failed: {out.strip()}")
    return out.strip()


# --------------------------------------------------------------------------- #
# context


@dataclass
class Ctx:
    repo: Path
    branch: str
    version: str
    log: Log
    self_test: bool = True
    head: str = ""
    pushed: str = ""
    tests_seconds: float = 0.0
    installer: Optional[Path] = None
    vendor_copies: list = field(default_factory=list)


# --------------------------------------------------------------------------- #
# step 1: sync upstream


def step_sync(ctx: Ctx) -> None:
    log = ctx.log
    git(ctx, "fetch", "upstream")

    # Fast-forward main without checking it out: `git pull --ff-only` would have
    # to switch branches, and main may be checked out elsewhere.
    left, right = git_out(ctx, "rev-list", "--left-right", "--count", "main...upstream/main").split()
    if left != "0":
        raise Fail(
            f"local main has {left} commit(s) that upstream/main does not; "
            f"refusing to move it (only a fast-forward is allowed)"
        )
    if right == "0":
        log.line("  main is already upstream/main")
    else:
        git(ctx, "branch", "-f", "main", "upstream/main")
        log.line(f"  main fast-forwarded to upstream/main ({right} new commit(s))")

    rc, out = capture(["git", "rebase", "upstream/main"], ctx.repo)
    if rc != 0:
        conflicts = capture(["git", "diff", "--name-only", "--diff-filter=U"], ctx.repo)[1].split()
        capture(["git", "rebase", "--abort"], ctx.repo)
        listed = "\n".join("    " + f for f in conflicts) or "    (no unmerged paths reported)"
        raise Fail(
            "rebase onto upstream/main conflicted; aborted it, the tree is clean again.\n"
            f"  conflicted files:\n{listed}\n"
            "  resolve them by hand (git rebase upstream/main), then re-run with --skip-sync"
        )
    last = out.strip().splitlines()[-1] if out.strip() else "rebased"
    log.line(f"  {last}")


# --------------------------------------------------------------------------- #
# step 2: verify


def step_verify(ctx: Ctx) -> None:
    dn = ctx.repo / "desktop-native"
    t0 = time.time()
    run(["go", "build", "./..."], dn, ctx.log)
    run(["go", "vet", "./internal/app/"], dn, ctx.log)
    run(["go", "test", "./internal/app/", "-run", TB_TESTS, "-count=1"], dn, ctx.log)
    run(["go", "test", "./internal/i18n/", "-count=1"], dn, ctx.log)
    ctx.tests_seconds = time.time() - t0


# --------------------------------------------------------------------------- #
# step 3: push


def step_push(ctx: Ctx) -> None:
    git(ctx, "push", "--force-with-lease", "origin", ctx.branch)
    git(ctx, "push", "origin", "main")
    rc, out = capture(["git", "ls-remote", "origin", f"refs/heads/{ctx.branch}"], ctx.repo)
    if rc == 0 and out.strip():
        ctx.pushed = out.split()[0][:9]
    ctx.log.line(f"  origin/{ctx.branch} is at {ctx.pushed or '?'}")


# --------------------------------------------------------------------------- #
# step 4: pack


def vendor_pins(repo: Path) -> dict:
    """The versions almapack pins in cmd/almapack/k2_vendor.go, by tool name."""
    src = repo / "desktop-native" / "cmd" / "almapack" / "k2_vendor.go"
    try:
        text = src.read_text(encoding="utf-8")
    except OSError:
        return {}
    return dict(re.findall(r'name:\s*"([^"]+)",\s*version:\s*"([^"]+)"', text))


def _candidate_roots(repo: Path) -> list:
    """Where an installed Alma (or one of our earlier packages) keeps the tools."""
    roots = []
    env = os.environ.get("ALMA_INSTALL_DIR")
    if env:
        roots.append(Path(env))
    roots.append(repo / "desktop-native" / "build" / "package" / "app")
    local = os.environ.get("LOCALAPPDATA")
    if local:
        roots.append(Path(local) / "Programs" / "Alma")
    for drive in ("C", "D", "E"):
        roots.append(Path(f"{drive}:/Program Files/Alma"))
    roots.append(Path.home() / "Applications" / "Alma.app" / "Contents" / "Resources")
    roots.append(Path("/opt/alma"))
    return roots


def _tool_dir(root: Path, tool: str, files: Sequence[str]) -> Optional[Path]:
    """The folder holding tool's binaries under root, package layout or app dir."""
    for rel in (
        Path("alma-server") / "resources" / tool,
        Path("resources") / tool,
        Path("Contents") / "Resources" / "alma-server" / "resources" / tool,
        Path(tool),
    ):
        d = root / rel
        if all((d / f).is_file() for f in files):
            return d
    return None


def _find_installed(repo: Path, tool: str, files: Sequence[str]) -> Optional[Path]:
    for root in _candidate_roots(repo):
        if not root.is_dir():
            continue
        # build/package/app holds one folder per target (windows-amd64, ...).
        roots = [root] + ([p for p in root.iterdir() if p.is_dir()] if root.name == "app" else [])
        for candidate in roots:
            d = _tool_dir(candidate, tool, files)
            if d is not None:
                return d
    return None


def _tool_version(path: Path) -> str:
    rc, out = capture([str(path), "--version"], path.parent)
    return (out.splitlines()[0] if out.strip() else "").strip() if rc == 0 else ""


def ensure_vendor(ctx: Ctx) -> None:
    """Make sure vendor/<tool>/win32-x64 holds the binaries almapack expects."""
    pins = vendor_pins(ctx.repo)
    for tool, files in VENDOR_TOOLS.items():
        dest = ctx.repo / "vendor" / tool / PLATFORM_DIR
        missing = [f for f in files if not (dest / f).is_file()]
        if missing:
            src = _find_installed(ctx.repo, tool, files)
            if src is None:
                raise Fail(
                    f"vendor/{tool}/{PLATFORM_DIR} is missing {', '.join(missing)} and no installed "
                    f"Alma has it.\n"
                    f"  install Alma, or point ALMA_INSTALL_DIR at one, or run `pnpm download-vendors` "
                    f"somewhere with network access and copy the result into vendor/{tool}/{PLATFORM_DIR}"
                )
            dest.mkdir(parents=True, exist_ok=True)
            for f in files:
                shutil.copy2(src / f, dest / f)
            ctx.vendor_copies.append(f"{tool} <- {src}")
            ctx.log.line(f"  copied vendor/{tool}/{PLATFORM_DIR} from {src}")

        got = _tool_version(dest / files[0])
        want = pins.get(tool)
        if want and want.lstrip("v").lower() not in got.lower():
            raise Fail(
                f"vendor/{tool}/{PLATFORM_DIR} is not the pinned version: "
                f"almapack pins {want} (cmd/almapack/k2_vendor.go), the binary says {got!r}.\n"
                f"  copy the right build into vendor/{tool}/{PLATFORM_DIR} (or update k2_vendor.go)"
            )
        ctx.log.line(f"  vendor/{tool}: {got or 'no --version output'}" + (f" (pinned {want})" if want else ""))


def step_pack(ctx: Ctx) -> None:
    log = ctx.log
    ensure_vendor(ctx)

    run(["pnpm", "build:server"], ctx.repo, log)

    # mygo writes the NSIS installer into the app dir and the packer picks it
    # up with a glob that wants exactly one *-setup-*-amd64.exe; a leftover
    # from an older version would fail that, so start from a clean app dir.
    pkg = ctx.repo / "desktop-native" / "build" / "package"
    for stale in ("app", "runtime"):
        p = pkg / stale
        if p.is_dir():
            shutil.rmtree(p)
            log.line(f"  removed {p}")

    args = ["go", "run", "./cmd/almapack", "-repo", str(ctx.repo), "-vendor", "repo"]
    if ctx.self_test:
        args.append("-self-test")
    run(args, ctx.repo / "desktop-native", log)

    rel = pkg / "release"
    exe = rel / f"alma-{ctx.version}-win-x64.exe"
    if not exe.is_file():
        found = sorted(rel.glob("alma-*-win-x64.exe"), key=lambda p: p.stat().st_mtime)
        if not found:
            raise Fail(f"almapack wrote no installer into {rel}")
        exe = found[-1]
        log.line(f"  package.json says {ctx.version}, the installer is {exe.name}")

    dist = ctx.repo / "dist"
    dist.mkdir(parents=True, exist_ok=True)
    dst = dist / exe.name
    shutil.copy2(exe, dst)
    yml = rel / "latest.yml"
    if yml.is_file():
        shutil.copy2(yml, dist / "latest.yml")
    ctx.installer = dst
    log.line(f"  {dst} ({dst.stat().st_size / 1e6:.1f} MB)")


# --------------------------------------------------------------------------- #
# the plan (--dry-run)


def plan(ctx: Ctx, args: argparse.Namespace) -> list:
    """The commands the run would execute, in order, as (step, cwd, argv)."""
    repo = ctx.repo
    dn = repo / "desktop-native"
    out: list = []
    if not args.skip_sync:
        out += [
            ("sync", repo, ["git", "fetch", "upstream"]),
            ("sync", repo, ["git", "rev-list", "--left-right", "--count", "main...upstream/main"]),
            ("sync", repo, ["git", "branch", "-f", "main", "upstream/main"]),
            ("sync", repo, ["git", "rebase", "upstream/main"]),
        ]
    if not args.skip_tests:
        out += [
            ("verify", dn, ["go", "build", "./..."]),
            ("verify", dn, ["go", "vet", "./internal/app/"]),
            ("verify", dn, ["go", "test", "./internal/app/", "-run", TB_TESTS, "-count=1"]),
            ("verify", dn, ["go", "test", "./internal/i18n/", "-count=1"]),
        ]
    if not args.no_push:
        out += [
            ("push", repo, ["git", "push", "--force-with-lease", "origin", ctx.branch]),
            ("push", repo, ["git", "push", "origin", "main"]),
        ]
    if not args.no_pack:
        pack = ["go", "run", "./cmd/almapack", "-repo", str(repo), "-vendor", "repo"]
        if ctx.self_test:
            pack.append("-self-test")
        out += [
            ("pack", repo, ["pnpm", "build:server"]),
            ("pack", dn, pack),
        ]
    return out


# --------------------------------------------------------------------------- #
# preflight and reporting


def repo_root(arg: Optional[str]) -> Path:
    if arg:
        return Path(arg).resolve()
    here = Path(__file__).resolve()
    return here.parent.parent


def read_version(repo: Path) -> str:
    try:
        return json.loads((repo / "package.json").read_text(encoding="utf-8"))["version"]
    except Exception as exc:  # noqa: BLE001 — reported, not swallowed
        raise Fail(f"cannot read the version from {repo / 'package.json'}: {exc}")


def preflight(args: argparse.Namespace, repo: Path) -> Ctx:
    if not (repo / ".git").exists():
        raise Fail(f"{repo} is not a git checkout (no .git)")

    rc, out = capture(["git", "rev-parse", "--show-toplevel"], repo)
    if rc != 0:
        raise Fail(f"git rev-parse failed in {repo}: {out.strip()}")
    top = Path(out.strip()).resolve()
    if top != repo:
        raise Fail(f"{repo} is not the top of its checkout ({top} is)")

    dirty = capture(["git", "status", "--porcelain"], repo)[1].strip()
    if dirty:
        raise Fail(
            "the working tree has uncommitted changes; commit or stash them first:\n"
            + "\n".join("    " + l for l in dirty.splitlines())
        )

    current = capture(["git", "rev-parse", "--abbrev-ref", "HEAD"], repo)[1].strip()
    if current == "HEAD":
        raise Fail("HEAD is detached; check out a branch first")
    branch = args.branch or current
    if branch != current:
        rc, out = capture(["git", "rev-parse", "--verify", "--quiet", f"refs/heads/{branch}"], repo)
        if rc != 0:
            raise Fail(f"no local branch {branch!r}")
        rc, out = capture(["git", "checkout", branch], repo)
        if rc != 0:
            raise Fail(f"git checkout {branch} failed: {out.strip()}")

    needed = [("git", True), ("go", not args.skip_tests or not args.no_pack)]
    if not args.no_pack:
        needed += [("pnpm", True), ("node", True)]
    for name, want in needed:
        if want and shutil.which(name) is None:
            raise Fail(f"{name} is not on PATH")

    head = capture(["git", "rev-parse", "--short=9", "HEAD"], repo)[1].strip()
    return Ctx(repo=repo, branch=branch, version=read_version(repo), log=Log(),
               self_test=not args.no_self_test, head=head)


def mb(path: Optional[Path]) -> str:
    if path is None or not path.is_file():
        return "—"
    return f"{path.stat().st_size / 1e6:.1f} MB"


def summary(ctx: Ctx, done: list, failed: Optional[tuple] = None) -> None:
    log = ctx.log
    log.line("")
    log.line("─" * 60)
    log.line(f"branch     {ctx.branch} @ {ctx.head}"
             + (f" (origin: {ctx.pushed})" if ctx.pushed else ""))
    if done:
        log.line("steps      " + " · ".join(f"{name} {secs:.0f}s" for name, secs in done))
    if ctx.tests_seconds:
        log.line(f"tests      ok, {ctx.tests_seconds:.0f}s")
    if ctx.vendor_copies:
        log.line("vendor     " + "; ".join(ctx.vendor_copies))
    if ctx.installer:
        log.line(f"installer  {ctx.installer} ({mb(ctx.installer)})")
    if ctx.log.path:
        log.line(f"log        {ctx.log.path}")
    if failed:
        i, name, err = failed
        log.line(f"FAILED     step {i} ({name}): {err}")
    else:
        log.line("DONE")


def parse_args(argv: Optional[Sequence[str]]) -> argparse.Namespace:
    p = argparse.ArgumentParser(
        prog="ship-local.py",
        description="sync the branch with upstream, verify it, push it to the fork, pack the Windows installer",
        epilog="This script is for the fork (origin: Yanguan619/alma); it never pushes to yetone/alma.",
    )
    p.add_argument("--branch", help="branch to ship (default: the current one; checked out if needed)")
    p.add_argument("--repo", help="the Alma checkout (default: this script's repo)")
    p.add_argument("--skip-sync", action="store_true", help="do not fetch upstream, move main or rebase")
    p.add_argument("--skip-tests", action="store_true", help="skip go build/vet/test")
    p.add_argument("--no-push", action="store_true", help="do not push to origin")
    p.add_argument("--no-pack", action="store_true", help="do not build the installer")
    p.add_argument("--no-self-test", action="store_true", help="pack without almapack's -self-test")
    p.add_argument("--dry-run", action="store_true", help="print the plan and exit")
    return p.parse_args(argv)


def _console_safe() -> None:
    """Keep a child's output from killing the run on a console that cannot
    encode it: Windows python often gets cp936 or cp1252, and the tools this
    script runs print emoji and box drawing (pnpm does). The log file is UTF-8
    whatever the console is, so only the terminal loses the characters it has
    no glyph for."""
    for stream in (sys.stdout, sys.stderr):
        try:
            stream.reconfigure(errors="replace")
        except Exception:  # noqa: BLE001 — an old stdin-out has no reconfigure
            pass


def main(argv: Optional[Sequence[str]] = None) -> int:
    _console_safe()
    args = parse_args(argv)
    try:
        repo = repo_root(args.repo)
        ctx = preflight(args, repo)
    except Fail as exc:
        print(f"ship-local: {exc}", file=sys.stderr)
        return 1

    if args.dry_run:
        print(f"ship-local: plan for {ctx.branch} (version {ctx.version}), nothing is run\n")
        for step, cwd, cmd in plan(ctx, args):
            print(f"  [{step}] {_cmdline(cmd)}   ({cwd})")
        if not args.no_pack:
            print(f"  [pack] copy dist/alma-{ctx.version}-win-x64.exe + latest.yml from "
                  f"desktop-native/build/package/release")
        return 0

    ctx.log.open(repo / "dist" / f"ship-local-{time.strftime('%Y%m%d-%H%M%S')}.log")
    print(f"ship-local: {ctx.branch} at {ctx.head}, version {ctx.version}, repo {repo}")
    print(f"log: {ctx.log.path}\n")

    steps: list = []
    if not args.skip_sync:
        steps.append(("sync upstream", step_sync))
    if not args.skip_tests:
        steps.append(("verify", step_verify))
    if not args.no_push:
        steps.append(("push", step_push))
    if not args.no_pack:
        steps.append(("pack", step_pack))

    done: list = []
    for i, (name, fn) in enumerate(steps, 1):
        ctx.log.line(f"[{i}/{len(steps)}] {name}")
        t0 = time.time()
        try:
            fn(ctx)
        except Fail as exc:
            summary(ctx, done, failed=(i, name, str(exc)))
            return 1
        except KeyboardInterrupt:
            summary(ctx, done, failed=(i, name, "interrupted"))
            return 130
        done.append((name, time.time() - t0))
        ctx.log.line("")

    # the sha the summary prints is the one the run ended on
    ctx.head = capture(["git", "rev-parse", "--short=9", "HEAD"], repo)[1].strip() or ctx.head
    summary(ctx, done)
    return 0


if __name__ == "__main__":
    sys.exit(main())
