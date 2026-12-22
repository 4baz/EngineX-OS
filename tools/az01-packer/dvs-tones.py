#!/usr/bin/env python3
"""Which capture channels each mixer channel's LINE input plays, from an SBX_TONES=1 run of dvs-sandbox.sh (#333, #506).

    python3 dvs-tones.py tones.txt
"""
import re
import sys

section, seen, line = "boot", {}, {}
for row in open(sys.argv[1], errors="replace"):
    m = re.search(r"select=(\w+)", row)
    if m:
        section = m[1]
        continue
    m = re.search(r"TONES line=(\S+?)\|", row)
    if m:
        line[section] = m[1]
        continue
    m = re.search(r"TONES\|t=\d+\|out=(\d/\d)\|(.*?)\|", row)
    if m:
        for ch, db in re.findall(r"C(\d)=(-?\d+)", m[2]):
            key = (section, m[1], int(ch))
            seen[key] = max(seen.get(key, -120), int(db))
if not seen:
    sys.exit("no tone levels in the log")
for s in ("0", "1", "2", "3", "4"):
    name = "every channel on its deck" if s == "0" else f"channel {s} on LINE"
    outs = sorted({k[1] for k in seen if k[0] == s})
    heard = {o: [f"capture {c} ({seen[(s, o, c)]} dB)" for c in range(1, 9) if seen.get((s, o, c), -120) > -60] for o in outs}
    print(f"{name} (Line state {line.get(s, '?')}):")
    for o in outs:
        print(f"   output {o}: {', '.join(heard[o]) or 'none of them'}")
