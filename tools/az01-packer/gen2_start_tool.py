#!/usr/bin/env python3
"""Helpers of gen2-start-sandbox.sh: boot-activate.sh of a checkout, the official root file system out of its image, what a journal says
about a start, and whether everything in /data can still be read after one."""
import argparse
import importlib.util
import json
import re
import shutil
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path


def cmd_activate(a):
    """The boot-activate.sh that this checkout puts into a bundle."""
    repo = Path(a.repo)
    sys.path.insert(0, str(repo / "tools/az01-packer"))
    spec = importlib.util.spec_from_file_location("bdb", repo / "tools/az01-packer/build-data-bundle.py")
    bdb = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(bdb)
    ntp = (repo / "rootfs-overlay/etc/systemd/timesyncd.conf.d/10-enginex-ntp.conf").read_text()
    text = (bdb.BOOT_ACTIVATE.replace("@SWAP_UNDO@", bdb.SWAP_UNDO).replace("@MIGRATE_IF_DEFAULT@", bdb.MIGRATE_IF_DEFAULT)
            .replace("@SETTINGS_SCHEMA@", bdb.SETTINGS_SCHEMA).replace("@TIMESYNCD_DROPIN@", ntp))
    left = re.findall(r"@[A-Z_]{4,}@", text)
    if left:
        sys.exit(f"boot-activate.sh of {repo} has places this tool does not fill: {left}")
    sys.stdout.write(text)


def cmd_rootfs(a):
    """The root file system of an official second-generation image."""
    sys.path.insert(0, str(Path(__file__).resolve().parent))
    import az0x_packer
    with open(a.img, "rb") as f:
        head = f.read(az0x_packer.HEADER_SIZE)
        record = next(r for r in az0x_packer.parse_header(head)["records"] if r["name"] == "rootfs")
        f.seek(record["offset"])
        data = f.read(record["size"])
    how = {b"\xfd7zXZ\0": "xz", b"\x28\xb5\x2f\xfd": "zstd", b"\x1f\x8b": "gzip"}
    tool = next((t for magic, t in how.items() if data.startswith(magic)), None)
    with open(a.out + ".new", "wb") as out:
        subprocess.run([tool, "-dc"], input=data, stdout=out, check=True) if tool else out.write(data)
    Path(a.out + ".new").replace(a.out)


EVENTS = (  # name, pattern; the first line that matches counts, for the ones with "last" the last one
    ("systemd starts engine.service", r"systemd\[1\]: Starting (?:engine\.service|Engine)"),
    ("Qt opens the screen", r"(?:eglfs|KMS|Loading KMS)"),
    ("RunGuard", r"RunGuard|runguard"),
    ("our ALSA hook", r"ALSA one-shot boot hook triggered"),
    ("the official Engine ends for us", r"the official Engine makes room|makes way"),
    ("the official Engine goes on", r"the official Engine goes on"),
    ("restart is asked for", r"systemd\[1\]: Stopping (?:engine\.service|Engine)"),
    ("Engine has stopped", r"systemd\[1\]: Stopped (?:engine\.service|Engine)"),
    ("engine.service restarted by itself", r"engine\.service: Scheduled restart job"),
    ("engine.service failed", r"engine\.service: (?:Failed with result|Main process exited)"),
    ("our Engine: the hook", r"engine-ui-hook: Engine 5"),
    ("our Engine: the screens", r"engine-ui-hook: \S*packs/\S+: \d+ files"),
    ("the film player starts", r"enginex-bootvid|bootvid"),
    ("Powering off", r"Powering off|systemctl poweroff|Reached target.*[Pp]ower"),
)


def journal(path):
    first = None
    for line in Path(path).read_text(errors="replace").splitlines():
        m = re.match(r"\[\s*(\d+\.\d+)\] (.*)$", line)
        if not m:
            continue
        at = float(m[1])
        first = at if first is None else first
        yield at - first, m[2]


def cmd_events(a):
    seen = {}
    for at, text in journal(a.journal):
        for name, pattern in EVENTS:
            if name not in seen and re.search(pattern, text):
                seen[name] = at
    if a.json:
        print(json.dumps(seen))
        return
    for name, at in sorted(seen.items(), key=lambda x: x[1]):
        print(f"{at:8.2f}  {name}")


def cmd_check_data(a):
    """Every library opens and is whole, every JSON file parses, no half-written file is left."""
    bad, n = [], 0
    root = Path(a.data)
    for p in sorted(root.rglob("*")):
        if not p.is_file() or p.is_symlink() or p.relative_to(root).parts[:2] == ("enginex", "bundle"):
            continue
        name = str(p.relative_to(root))
        try:
            with p.open("rb") as f:
                head = f.read(16)
        except OSError:  # what Engine encrypts (Offline Streaming): no key here
            continue
        if head == b"SQLite format 3\0":
            with tempfile.TemporaryDirectory() as tmp:  # with its journal, as the next start opens it
                for q in p.parent.glob(p.name + "*"):
                    shutil.copy(q, tmp)
                try:
                    c = sqlite3.connect(f"{tmp}/{p.name}")
                    said = c.execute("PRAGMA integrity_check").fetchall()
                    c.execute("SELECT count(*) FROM sqlite_master").fetchone()
                    if said != [("ok",)]:
                        bad.append(f"{name}: {said[:2]}")
                except sqlite3.Error as e:
                    bad.append(f"{name}: {e}")
            n += 1
        elif p.suffix == ".json":
            try:
                json.loads(p.read_text())
            except ValueError as e:
                bad.append(f"{name}: {e}")
            n += 1
        elif p.stat().st_size == 0 and p.suffix in (".db", ".conf", ".state"):
            rest = p.with_name(p.name + "-journal")
            if p.suffix == ".db" and rest.exists() and rest.stat().st_size == 0 and abs(rest.stat().st_mtime - p.stat().st_mtime) < 0.01:
                print("being made for the first time when the plug was pulled:", name)
            else:
                bad.append(f"{name}: empty")
    for b in bad:
        print("BAD", b)
    print(f"{n} files read, {len(bad)} bad")
    sys.exit(1 if bad else 0)


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__)
    sub = ap.add_subparsers(required=True)
    p = sub.add_parser("activate"); p.add_argument("repo"); p.set_defaults(fn=cmd_activate)
    p = sub.add_parser("rootfs"); p.add_argument("img"); p.add_argument("out"); p.set_defaults(fn=cmd_rootfs)
    p = sub.add_parser("events"); p.add_argument("journal"); p.add_argument("--json", action="store_true"); p.set_defaults(fn=cmd_events)
    p = sub.add_parser("check-data"); p.add_argument("data"); p.set_defaults(fn=cmd_check_data)
    a = ap.parse_args(argv)
    a.fn(a)


if __name__ == "__main__":
    main()
