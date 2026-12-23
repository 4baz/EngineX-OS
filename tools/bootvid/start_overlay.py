"""The version for the start film (start_film.h start_over_load): two small pictures with their times, laid over the clip on the unit.

The clip is the same for every release, the digits are not. They come from the pictures the UI pack has for the same moments of Engine's splash:
version_new.png (the digits that slide in beside the official "5.4.0") and version.png (the badge of the finale).

File: "EXSTART1", count, then for each: x, y, w, h, fade in from, to, fade out from, to (ms, 0 0: stays), w * h times (luma, coverage).
All numbers are 32 bits, little endian."""
import importlib.util
import json
import struct
import tempfile
from pathlib import Path

REPO = Path(__file__).resolve().parents[2]
SPEC = REPO / "tools/ui-mod/icons/splash/1280x800/spec.json"


def _read_png(data):
    spec = importlib.util.spec_from_file_location("splash_tool", REPO / "tools/splash/splash_tool.py")
    st = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(st)
    with tempfile.NamedTemporaryFile(suffix=".png") as f:
        f.write(data)
        f.flush()
        return st.read_png(f.name)


def _sprite(png, x, y, times, left=0):
    w, h, px = _read_png(png)
    keep = [(i, j) for j in range(h) for i in range(left, w) if px[4 * (j * w + i) + 3]]
    if not keep:
        raise ValueError("the version picture is empty")
    x0, x1 = min(i for i, _ in keep), max(i for i, _ in keep) + 1
    y0, y1 = min(j for _, j in keep), max(j for _, j in keep) + 1
    out = bytearray()
    for j in range(y0, y1):
        for i in range(x0, x1):
            r, g, b, a = px[4 * (j * w + i):4 * (j * w + i) + 4]
            out += bytes((round(16 + 219 / 255 * (0.2126 * r + 0.7152 * g + 0.0722 * b)), a))
    return struct.pack("<8I", x + x0, y + y0, x1 - x0, y1 - y0, *times) + bytes(out)


def build(version_new_png, version_png):
    spec = json.loads(SPEC.read_text())
    vt, cover, fin = spec["prologue"]["version_transition"], spec["prologue"]["fly"]["version_cover"]["anim"], spec["finale"]["version"]
    ms = lambda s: round(s * 1000)
    w, h, _ = _read_png(version_png)
    sprites = [
        # As in the splash: only what is right of the official digits' new place, for they are in the clip already.
        _sprite(version_new_png, vt["box"]["x"], vt["box"]["y"], (ms(vt["from_s"]), ms(vt["to_s"]), ms(cover["from_s"]), ms(cover["to_s"])),
                left=vt["new_clip_x"] - vt["box"]["x"]),
        _sprite(version_png, spec["stage"]["width"] - w, spec["stage"]["height"] - h, (ms(fin["start_s"]), ms(fin["start_s"] + fin["duration_s"]), 0, 0)),
    ]
    return b"EXSTART1" + struct.pack("<I", len(sprites)) + b"".join(sprites)
