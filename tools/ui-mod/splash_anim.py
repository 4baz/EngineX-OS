#!/usr/bin/env python3
"""Data-driven 60 fps Qt Quick boot-splash animation generator for EngineX OS.

Reads tools/ui-mod/icons/splash/{1280x800,800x1280}/spec.json (ŽITO v2.1) at
UI-pack build time and emits pure scene-graph QML:
  - Dual native components selected by PlanckGUI.views.isPortrait via a Loader
    so landscape decks (15 models, 1280x800) never load portrait textures and
    SYSTEM ONE (RMZ2, 800x1280 portrait) never loads landscape textures.
  - Flat top-level render-thread *Animator nodes with Easing.Bezier timelines
    (zero Canvas, zero JS Timer, zero PauseAnimation, zero SequentialAnimation),
    so QSGRenderThread advances the entire animation smoothly while EMain is
    blocked compiling Engine's QML tree.
  - Delayed looping layers start at opacity 0.001 on Frame 0 (forcing GPU
    texture upload before EMain blocks), immediately drop to 0.0 so Qt's batch
    renderer culls them during the main drive, then open at loop.start in exact
    phase lock with their cyclically phase-shifted looping animators.
"""
from __future__ import annotations

import json
import math
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve().parent
DEFAULT_SPLASH_DIR = HERE / "icons" / "splash"
DEFAULT_LANDSCAPE_SPEC = DEFAULT_SPLASH_DIR / "1280x800" / "spec.json"
DEFAULT_PORTRAIT_SPEC = DEFAULT_SPLASH_DIR / "800x1280" / "spec.json"
DEFAULT_VIDEO_SENTINEL_URL = "file:///tmp/enginex-bootvid-surface.png"
DEFAULT_VIDEO_DURATION_MS = 10000
DEFAULT_VIDEO_HANDOVER_MS = 1500

# Normalized cubic Bezier control points (p1x, p1y, p2x, p2y) on [0, 1]^2.
# Linear, InQuad, OutQuad, InCubic, OutCubic are mathematically exact cubic elevations.
_BEZIER_EASINGS: dict[str, tuple[float, float, float, float]] = {
    "Linear": (1.0 / 3.0, 1.0 / 3.0, 2.0 / 3.0, 2.0 / 3.0),
    "InQuad": (1.0 / 3.0, 0.0, 2.0 / 3.0, 1.0 / 3.0),
    "OutQuad": (1.0 / 3.0, 2.0 / 3.0, 2.0 / 3.0, 1.0),
    "InOutQuad": (0.45, 0.0, 0.55, 1.0),
    "InCubic": (1.0 / 3.0, 0.0, 2.0 / 3.0, 0.0),
    "OutCubic": (1.0 / 3.0, 1.0, 2.0 / 3.0, 1.0),
    "InOutCubic": (0.65, 0.0, 0.35, 1.0),
    "InSine": (0.47, 0.0, 0.745, 0.715),
    "OutSine": (0.39, 0.575, 0.565, 1.0),
    "InOutSine": (0.37, 0.0, 0.63, 1.0),
    "OutBack": (0.34, 1.56, 0.64, 1.0),
}

_CYCLE_EPS: dict[str, float] = {
    "OpacityAnimator": 0.001,
    "ScaleAnimator": 0.001,
    "XAnimator": 0.01,
    "YAnimator": 0.01,
    "RotationAnimator": 0.01,
}


def _num(val: Any, name: str) -> float:
    if isinstance(val, bool) or not isinstance(val, (int, float)) or not math.isfinite(val):
        raise ValueError(f"splash_anim: {name} must be a finite number, got {val!r}")
    return float(val)


def _fmt(val: float) -> str:
    if abs(val - round(val)) < 1e-6:
        return str(int(round(val)))
    return f"{val:.3f}".rstrip("0").rstrip(".")


def _fmt_curve(val: float) -> str:
    if abs(val) < 1e-7:
        return "0"
    if abs(val - 1.0) < 1e-7:
        return "1"
    s = f"{val:.6f}".rstrip("0").rstrip(".")
    return "0" if s in ("", "-0") else s


def _qstr(val: str) -> str:
    return json.dumps(val, ensure_ascii=False)


def _check_rel_asset(asset_dir: Path, rel: str) -> None:
    if "/" in rel or "\\" in rel or ".." in rel:
        raise ValueError(f"splash_anim: unsafe asset filename {rel!r}")
    if not (asset_dir / rel).is_file():
        raise ValueError(f"splash_anim: missing asset {asset_dir / rel}")


def load_spec(spec_path: Path | None = None, verify_assets: bool = True) -> dict[str, Any]:
    path = spec_path or DEFAULT_LANDSCAPE_SPEC
    data = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(data, dict):
        raise ValueError(f"splash_anim: {path} must be a JSON object")
    stage = data.get("stage") or {}
    sw = _num(stage.get("width", 0), "stage.width")
    sh = _num(stage.get("height", 0), "stage.height")
    if sw <= 0 or sh <= 0:
        raise ValueError(f"splash_anim: invalid stage size {sw}x{sh} in {path}")
    layers = data.get("layers")
    if not isinstance(layers, list) or not layers:
        raise ValueError(f"splash_anim: {path} must define non-empty layers[]")
    asset_dir = path.parent
    if verify_assets:
        for lyr in layers:
            if lyr.get("type") == "external":
                continue
            _check_rel_asset(asset_dir, str(lyr["image"]))
            for ch in lyr.get("children") or []:
                _check_rel_asset(asset_dir, str(ch["image"]))
    return data


# ------------------------------------------------ Bezier curve helpers

# Segment representation: (t0, v0, c1t, c1v, c2t, c2v, t1, v1) in raw (time_s, value) units.
Seg = tuple[float, float, float, float, float, float, float, float]


def _make_seg(t0: float, v0: float, t1: float, v1: float, ease: str) -> Seg:
    dt = t1 - t0
    dv = v1 - v0
    ek = "Linear" if abs(dv) < 1e-9 else str(ease or "Linear")
    if ek not in _BEZIER_EASINGS:
        raise ValueError(f"splash_anim: unsupported easing {ek!r}")
    p1x, p1y, p2x, p2y = _BEZIER_EASINGS[ek]
    return (t0, v0, t0 + dt * p1x, v0 + dv * p1y, t0 + dt * p2x, v0 + dv * p2y, t1, v1)


def _solve_cubic_u(x0: float, c1x: float, c2x: float, x1: float, target_x: float) -> float:
    lo, hi = 0.0, 1.0
    for _ in range(48):
        u = 0.5 * (lo + hi)
        om = 1.0 - u
        x = om * om * om * x0 + 3.0 * om * om * u * c1x + 3.0 * om * u * u * c2x + u * u * u * x1
        if x < target_x:
            lo = u
        else:
            hi = u
    return 0.5 * (lo + hi)


def _split_seg(seg: Seg, t_cut: float) -> tuple[Seg, Seg]:
    """Exact de Casteljau subdivision of cubic Bezier segment at time t_cut."""
    x0, y0, x1, y1, x2, y2, x3, y3 = seg
    u = _solve_cubic_u(x0, x1, x2, x3, t_cut)
    om = 1.0 - u
    # Level 1
    x01, y01 = om * x0 + u * x1, om * y0 + u * y1
    x12, y12 = om * x1 + u * x2, om * y1 + u * y2
    x23, y23 = om * x2 + u * x3, om * y2 + u * y3
    # Level 2
    x012, y012 = om * x01 + u * x12, om * y01 + u * y12
    x123, y123 = om * x12 + u * x23, om * y12 + u * y23
    # Level 3 (exact split point)
    xm, ym = om * x012 + u * x123, om * y012 + u * y123
    left = (x0, y0, x01, y01, x012, y012, t_cut, ym)
    right = (t_cut, ym, x123, y123, x23, y23, x3, y3)
    return left, right


def _keys_to_segs(keys: list[dict[str, Any]], total_s: float) -> list[Seg]:
    """Convert [{t, v, ease}] keyframes (in seconds) into contiguous cubic segments covering [0, total_s]."""
    segs: list[Seg] = []
    t0 = _num(keys[0]["t"], "keys[0].t")
    v0 = _num(keys[0]["v"], "keys[0].v")
    if t0 > 1e-6:
        segs.append(_make_seg(0.0, v0, t0, v0, "Linear"))
    cur_t, cur_v = t0, v0
    for i in range(1, len(keys)):
        nt = _num(keys[i]["t"], f"keys[{i}].t")
        nv = _num(keys[i]["v"], f"keys[{i}].v")
        ease = str(keys[i].get("ease", "Linear"))
        if nt > cur_t + 1e-6:
            segs.append(_make_seg(cur_t, cur_v, nt, nv, ease))
            cur_t, cur_v = nt, nv
        elif abs(nv - cur_v) > 1e-6:
            # Instantaneous step -> 1 ms transition
            nt2 = min(total_s, cur_t + 0.001)
            if nt2 > cur_t + 1e-6:
                segs.append(_make_seg(cur_t, cur_v, nt2, nv, "Linear"))
                cur_t, cur_v = nt2, nv
    if total_s > cur_t + 1e-6:
        segs.append(_make_seg(cur_t, cur_v, total_s, cur_v, "Linear"))
    return segs


def _phase_shift_segs(segs: list[Seg], period_s: float, start_s: float) -> list[Seg]:
    """Cyclically shift periodic segments f(local) on [0, P] to g(u) = f((u - phase) mod P)
    where phase = start_s mod period_s, so g(start_s mod P) == f(0)."""
    phase = start_s % period_s
    if phase < 1e-5 or period_s - phase < 1e-5:
        return segs
    cut = period_s - phase  # local time at u = 0
    before: list[Seg] = []  # local in [0, cut]   -> maps to u in [phase, period_s]
    after: list[Seg] = []   # local in [cut, P]   -> maps to u in [0, phase]
    for seg in segs:
        t0, _, _, _, _, _, t1, _ = seg
        if t1 <= cut + 1e-7:
            before.append(seg)
        elif t0 >= cut - 1e-7:
            after.append(seg)
        else:
            left, right = _split_seg(seg, cut)
            before.append(left)
            after.append(right)

    def _shift(s: Seg, dt: float) -> Seg:
        t0, v0, c1t, c1v, c2t, c2v, t1, v1 = s
        return (t0 + dt, v0, c1t + dt, c1v, c2t + dt, c2v, t1 + dt, v1)

    out: list[Seg] = [_shift(s, -cut) for s in after]
    b_shifted = [_shift(s, phase) for s in before]

    # Handle discontinuity at u = phase (where local wraps P -> 0, e.g. offscreen reset).
    if out and b_shifted:
        v_end_1 = out[-1][7]
        v_start_2 = b_shifted[0][1]
        if abs(v_end_1 - v_start_2) > 1e-6:
            # Carve a 2 ms linear jump at u = phase (invisible: off-screen or opacity 0).
            eps = min(0.001, 0.25 * (out[-1][6] - out[-1][0]), 0.25 * (b_shifted[0][6] - b_shifted[0][0]))
            if eps > 1e-6:
                l_part, _ = _split_seg(out[-1], phase - eps)
                _, r_part = _split_seg(b_shifted[0], phase + eps)
                out[-1] = l_part
                out.append(_make_seg(phase - eps, l_part[7], phase + eps, r_part[1], "Linear"))
                b_shifted[0] = r_part
    out.extend(b_shifted)
    return out


def _emit_segs_animator(
    target_id: str,
    animator: str,
    segs: list[Seg],
    total_s: float,
    loops: bool = False,
    indent: str = "\t\t\t\t\t\t",
) -> list[str]:
    if not segs or total_s <= 0:
        return []
    all_v = [s[1] for s in segs] + [s[3] for s in segs] + [s[5] for s in segs] + [s[7] for s in segs]
    if max(all_v) - min(all_v) < 1e-6:
        return []

    dur_ms = max(1, int(round(total_s * 1000.0)))
    v0 = segs[0][1]
    v_end = segs[-1][7]
    if abs(v_end - v0) > 1e-6:
        to_val = v_end
        span = v_end - v0
    else:
        eps = _CYCLE_EPS.get(animator, 0.001)
        peak = max(all_v, key=lambda v: abs(v - v0))
        if peak < v0:
            eps = -eps
        to_val = v0 + eps
        span = eps

    nums: list[str] = []
    for i, (t0, sv0, c1t, c1v, c2t, c2v, t1, sv1) in enumerate(segs):
        x1 = max(0.0, min(1.0, c1t / total_s))
        x2 = max(0.0, min(1.0, c2t / total_s))
        xe = 1.0 if i == len(segs) - 1 else max(0.0, min(1.0, t1 / total_s))
        y1 = (c1v - v0) / span
        y2 = (c2v - v0) / span
        ye = 1.0 if i == len(segs) - 1 else (sv1 - v0) / span
        nums.extend((
            _fmt_curve(x1), _fmt_curve(y1),
            _fmt_curve(x2), _fmt_curve(y2),
            _fmt_curve(xe), _fmt_curve(ye),
        ))

    loop_prop = "; loops: Animation.Infinite" if loops else ""
    return [
        f"{indent}{animator} {{",
        f"{indent}\ttarget: {target_id}; from: {_fmt(v0)}; to: {_fmt(to_val)}; duration: {dur_ms}; running: scBootView.animActive{loop_prop}",
        f"{indent}\teasing.type: Easing.Bezier; easing.bezierCurve: [{', '.join(nums)}]",
        f"{indent}}}",
    ]


def _emit_gate_opacity(
    gate_id: str,
    start_s: float,
    fade_s: float = 0.03,
    indent: str = "\t\t\t\t\t\t",
) -> list[str]:
    """Start at 0.001 on Frame 0 (uploads texture before EMain blocks), drop to 0.0 on
    Frame 1 (culled by QSGBatchRenderer), then open cleanly at start_s."""
    t_cull = min(0.016, start_s * 0.25)
    t_open = max(t_cull + 0.002, start_s)
    t_end = t_open + max(0.016, fade_s)
    segs = [
        _make_seg(0.0, 0.001, t_cull, 0.0, "Linear"),
        _make_seg(t_cull, 0.0, t_open, 0.0, "Linear"),
        _make_seg(t_open, 0.0, t_end, 1.0, "OutQuad"),
    ]
    return _emit_segs_animator(gate_id, "OpacityAnimator", segs, total_s=t_end, loops=False, indent=indent)


def _emit_layer_anims(
    target_id: str,
    item: dict[str, Any],
    indent: str = "\t\t\t\t\t\t",
) -> tuple[list[str], float, float, float, float]:
    """Emit all property animators for one layer/child and return initial (x, y, scale, opacity)."""
    loop = item.get("loop")
    loop_start = _num(loop["start"], f"{target_id}.loop.start") if loop else 0.0
    loop_period = _num(loop["period"], f"{target_id}.loop.period") if loop else None

    def _init_val(prop: str, default: float) -> float:
        raw = item.get(prop)
        if isinstance(raw, list) and raw:
            return _num(raw[0]["v"], f"{target_id}.{prop}[0].v")
        if raw is not None:
            return _num(raw, f"{target_id}.{prop}")
        return default

    init_x = _init_val("x_keys", _num(item.get("x", 0.0), f"{target_id}.x"))
    init_y = _init_val("y_keys", _num(item.get("y", 0.0), f"{target_id}.y"))
    init_sc = _init_val("scale", 1.0)
    init_op = _init_val("opacity", 1.0)

    anims: list[str] = []
    for prop, anim_type in (
        ("x_keys", "XAnimator"),
        ("y_keys", "YAnimator"),
        ("scale", "ScaleAnimator"),
        ("opacity", "OpacityAnimator"),
    ):
        raw = item.get(prop)
        if not isinstance(raw, list) or len(raw) < 2:
            continue
        if loop_period is not None:
            segs = _keys_to_segs(raw, loop_period)
            segs = _phase_shift_segs(segs, loop_period, loop_start)
            anims.extend(_emit_segs_animator(target_id, anim_type, segs, total_s=loop_period, loops=True, indent=indent))
            # Update initial value to match u=0 of phase-shifted curve (for opacity, keep >= 0.001 on Frame 0).
            if prop == "x_keys":
                init_x = segs[0][1]
            elif prop == "y_keys":
                init_y = segs[0][1]
            elif prop == "scale":
                init_sc = segs[0][1]
            elif prop == "opacity":
                init_op = segs[0][1]
        else:
            total_s = _num(raw[-1]["t"], f"{target_id}.{prop}[-1].t")
            segs = _keys_to_segs(raw, total_s)
            if prop == "opacity" and segs and segs[0][1] <= 0.0:
                # Frame-0 upload + immediate cull until real fade-in (e.g. brake lights).
                t_cull = min(0.016, segs[0][6] * 0.25) if segs[0][6] > 0.002 else 0.001
                if segs[0][6] > t_cull + 1e-5:
                    _, rest = _split_seg(segs[0], t_cull)
                    segs = [_make_seg(0.0, 0.001, t_cull, 0.0, "Linear"), rest] + segs[1:]
                init_op = 0.001
            anims.extend(_emit_segs_animator(target_id, anim_type, segs, total_s=total_s, loops=False, indent=indent))

    # Ensure any animated opacity node has initial opacity >= 0.001 on Frame 0 so Qt uploads its texture.
    if isinstance(item.get("opacity"), list) and init_op < 0.001:
        init_op = 0.001

    return anims, init_x, init_y, init_sc, init_op


def _emit_bootvid_overlay(
    spec: dict[str, Any],
    shader_url: str,
    sentinel_url: str = DEFAULT_VIDEO_SENTINEL_URL,
) -> list[str]:
    """Emit the Option C GPU-scaled Qt 6 QRhi (.qsb) YUV video item layered over the v2.1 finale,
    with a 1.5 s hand-over at video end or immediately on early Engine unlock, and
    automatic fallback to v2.1 layered playback if the sentinel surface is absent."""
    vcfg = spec.get("video") if isinstance(spec.get("video"), dict) else {}
    dur_ms = int(round(_num(vcfg.get("duration_ms", DEFAULT_VIDEO_DURATION_MS), "video.duration_ms")))
    hand_ms = int(round(_num(vcfg.get("handover_ms", DEFAULT_VIDEO_HANDOVER_MS), "video.handover_ms")))
    if dur_ms < 2000:
        dur_ms = 2000
    if hand_ms < 200:
        hand_ms = 200
    if hand_ms >= dur_ms:
        hand_ms = max(200, dur_ms // 2)

    dur_s = dur_ms / 1000.0
    hold_s = (dur_ms - hand_ms) / 1000.0
    # Slight 1.0 -> 0.999 drift across the hold phase keeps QSGRenderThread redrawing at 60 Hz
    # so glBindTexture uploads every decoded YUV frame even while EMain is blocked.
    hold_segs = [
        _make_seg(0.0, 1.0, hold_s, 0.999, "Linear"),
        _make_seg(hold_s, 0.999, dur_s, 0.0, "OutQuad"),
    ]
    nums: list[str] = []
    for i, (t0, sv0, c1t, c1v, c2t, c2v, t1, sv1) in enumerate(hold_segs):
        x1 = max(0.0, min(1.0, c1t / dur_s))
        x2 = max(0.0, min(1.0, c2t / dur_s))
        xe = 1.0 if i == len(hold_segs) - 1 else max(0.0, min(1.0, t1 / dur_s))
        # from: 1.0, to: 0.0 -> span = -1.0 -> normalized y = (1.0 - v)
        y1 = 1.0 - c1v
        y2 = 1.0 - c2v
        ye = 1.0 if i == len(hold_segs) - 1 else (1.0 - sv1)
        nums.extend((
            _fmt_curve(x1), _fmt_curve(y1),
            _fmt_curve(x2), _fmt_curve(y2),
            _fmt_curve(xe), _fmt_curve(ye),
        ))

    s_url = _qstr(sentinel_url)
    frag_url = _qstr(shader_url)
    return [
        "\t\t\t\t\tImage {",
        "\t\t\t\t\t\tid: scBootVidTex",
        "\t\t\t\t\t\tobjectName: \"EngineX_BootVideoTex\"",
        f"\t\t\t\t\t\tsource: scBootView.vidDone ? \"\" : {s_url}",
        "\t\t\t\t\t\tx: 0; y: 0; width: 2; height: 2; z: -10",
        "\t\t\t\t\t\topacity: scBootView.vidActive ? 0.001 : 0",
        "\t\t\t\t\t\tvisible: scBootView.vidActive",
        "\t\t\t\t\t\tcache: false; asynchronous: false; smooth: true",
        "\t\t\t\t\t}",
        "\t\t\t\t\tShaderEffect {",
        "\t\t\t\t\t\tid: scBootVid",
        "\t\t\t\t\t\tobjectName: \"EngineX_BootVideo\"",
        "\t\t\t\t\t\tanchors.fill: parent",
        "\t\t\t\t\t\tz: 50",
        "\t\t\t\t\t\tvisible: scBootView.vidActive",
        "\t\t\t\t\t\topacity: scBootView.vidReady ? 1 : 0",
        "\t\t\t\t\t\tproperty variant source: scBootVidTex",
        f"\t\t\t\t\t\tfragmentShader: {frag_url}",
        "\t\t\t\t\t}",
        "\t\t\t\t\tOpacityAnimator {",
        "\t\t\t\t\t\tid: scBootVidHoldFade",
        f"\t\t\t\t\t\ttarget: scBootVid; from: 1; to: 0; duration: {dur_ms}",
        "\t\t\t\t\t\trunning: scBootView.vidActive && !scBootView.vidUnlocked",
        f"\t\t\t\t\t\teasing.type: Easing.Bezier; easing.bezierCurve: [{', '.join(nums)}]",
        "\t\t\t\t\t\tonFinished: if (!scBootView.vidUnlocked) scBootView.vidDone = true",
        "\t\t\t\t\t}",
        "\t\t\t\t\tOpacityAnimator {",
        "\t\t\t\t\t\tid: scBootVidEarlyCut",
        f"\t\t\t\t\t\ttarget: scBootVid; to: 0; duration: {hand_ms}",
        "\t\t\t\t\t\trunning: scBootView.vidActive && scBootView.vidUnlocked",
        "\t\t\t\t\t\teasing.type: Easing.OutQuad",
        "\t\t\t\t\t\tonFinished: scBootView.vidDone = true",
        "\t\t\t\t\t}",
    ]


def _emit_scene_component(
    comp_id: str,
    spec: dict[str, Any],
    base_dir: str,
    version_url: str | None = None,
    shader_url: str | None = None,
) -> list[str]:
    stage = spec["stage"]
    sw = _num(stage["width"], "stage.width")
    sh = _num(stage["height"], "stage.height")
    backdrop = _qstr(str(stage.get("background", "#0a0a0a")))
    include_video = bool(shader_url)

    lines = [
        "\t\t\tComponent {",
        f"\t\t\t\tid: {comp_id}",
        "\t\t\t\tItem {",
        "\t\t\t\t\tid: scBootView",
        "\t\t\t\t\tanchors.fill: parent",
        "\t\t\t\t\treadonly property bool bgReady: scBootBg.status === Image.Ready",
        "\t\t\t\t\treadonly property bool bgFailed: scBootBg.status === Image.Error",
        "\t\t\t\t\treadonly property bool animActive: scBootAnim.visible && splashscreenLoader.active && bgReady",
        "\t\t\t\t\treadonly property bool vidUnlocked: PlanckGUI.views.splashScreenController.viewModel.isUnlocked",
        "\t\t\t\t\treadonly property bool vidReady: " + ("scBootVidTex.status === Image.Ready" if include_video else "false"),
        "\t\t\t\t\tproperty bool vidDone: false",
        "\t\t\t\t\treadonly property bool vidActive: animActive && vidReady && !vidDone",
        f"\t\t\t\t\tRectangle {{ anchors.fill: parent; color: {backdrop} }}",
        "\t\t\t\t\tItem {",
        "\t\t\t\t\t\tid: scBootStage",
        "\t\t\t\t\t\tobjectName: \"EngineX_BootStage\"",
        f"\t\t\t\t\t\twidth: {_fmt(sw)}; height: {_fmt(sh)}",
        "\t\t\t\t\t\tanchors.centerIn: parent",
        f"\t\t\t\t\t\tscale: Math.max(parent.width / {_fmt(sw)}, parent.height / {_fmt(sh)})",
    ]

    anims_all: list[str] = []
    for idx, lyr in enumerate(spec["layers"]):
        if lyr.get("type") == "external":
            continue
        lid = str(lyr.get("id", f"layer_{idx}"))
        img = str(lyr["image"])
        url = _qstr(base_dir + img)
        w = _num(lyr["w"], f"layers[{idx}].w")
        h = _num(lyr["h"], f"layers[{idx}].h")
        origin = str(lyr.get("transform_origin", "top_left"))
        qml_origin = "Item.Center" if origin.lower() == "center" else "Item.TopLeft"
        loop = lyr.get("loop")
        gate_start = _num(loop["start"], f"layers[{idx}].loop.start") if loop else 0.0

        if lid == "background":
            x = _num(lyr.get("x", 0.0), "background.x")
            y = _num(lyr.get("y", 0.0), "background.y")
            lines.extend([
                "\t\t\t\t\t\tImage {",
                "\t\t\t\t\t\t\tid: scBootBg",
                f"\t\t\t\t\t\t\tsource: {url}",
                f"\t\t\t\t\t\t\tx: {_fmt(x)}; y: {_fmt(y)}; width: {_fmt(w)}; height: {_fmt(h)}",
                "\t\t\t\t\t\t\tcache: false; asynchronous: false; smooth: scBootStage.scale !== 1",
                "\t\t\t\t\t\t}",
            ])
            continue

        nid = f"scLayer_{idx}"
        kids = lyr.get("children") or []
        l_anims, ix, iy, isc, iop = _emit_layer_anims(nid, lyr, indent="\t\t\t\t\t\t")
        anims_all.extend(l_anims)

        if kids:
            # Parent Item + child nodes (z < 0 under, main image z: 0, z >= 0 over).
            child_nodes: list[str] = []
            for c_idx, ch in enumerate(kids):
                cid = f"scChild_{idx}_{c_idx}"
                c_img = _qstr(base_dir + str(ch["image"]))
                cw = _num(ch["w"], f"{cid}.w")
                ch_h = _num(ch["h"], f"{cid}.h")
                cz = _num(ch.get("z", 0.0), f"{cid}.z")
                c_orig = "Item.Center" if str(ch.get("transform_origin", "top_left")).lower() == "center" else "Item.TopLeft"
                c_loop = ch.get("loop")
                c_gate_start = _num(c_loop["start"], f"{cid}.loop.start") if c_loop else 0.0
                c_anims, cx, cy, csc, cop = _emit_layer_anims(cid, ch, indent="\t\t\t\t\t\t")
                anims_all.extend(c_anims)

                if c_gate_start > 0.0:
                    gid = f"scChildGate_{idx}_{c_idx}"
                    child_nodes.extend([
                        "\t\t\t\t\t\t\tItem {",
                        f"\t\t\t\t\t\t\t\tid: {gid}",
                        f"\t\t\t\t\t\t\t\tz: {_fmt(cz)}; opacity: 0.001",
                        "\t\t\t\t\t\t\t\tImage {",
                        f"\t\t\t\t\t\t\t\t\tid: {cid}",
                        f"\t\t\t\t\t\t\t\t\tsource: {c_img}",
                        f"\t\t\t\t\t\t\t\t\tx: {_fmt(cx)}; y: {_fmt(cy)}; width: {_fmt(cw)}; height: {_fmt(ch_h)}",
                        f"\t\t\t\t\t\t\t\t\ttransformOrigin: {c_orig}; scale: {_fmt(csc)}; opacity: {_fmt(cop)}",
                        "\t\t\t\t\t\t\t\t\tcache: false; asynchronous: false; smooth: true",
                        "\t\t\t\t\t\t\t\t}",
                        "\t\t\t\t\t\t\t}",
                    ])
                    anims_all.extend(_emit_gate_opacity(gid, c_gate_start, fade_s=0.016))
                else:
                    child_nodes.extend([
                        "\t\t\t\t\t\t\tImage {",
                        f"\t\t\t\t\t\t\t\tid: {cid}",
                        f"\t\t\t\t\t\t\t\tsource: {c_img}",
                        f"\t\t\t\t\t\t\t\tz: {_fmt(cz)}; x: {_fmt(cx)}; y: {_fmt(cy)}; width: {_fmt(cw)}; height: {_fmt(ch_h)}",
                        f"\t\t\t\t\t\t\t\ttransformOrigin: {c_orig}; scale: {_fmt(csc)}; opacity: {_fmt(cop)}",
                        "\t\t\t\t\t\t\t\tcache: false; asynchronous: false; smooth: true",
                        "\t\t\t\t\t\t\t}",
                    ])

            lines.extend([
                "\t\t\t\t\t\tItem {",
                f"\t\t\t\t\t\t\tid: {nid}",
                f"\t\t\t\t\t\t\tobjectName: {_qstr('EngineX_BootLayer_' + lid)}",
                f"\t\t\t\t\t\t\tx: {_fmt(ix)}; y: {_fmt(iy)}; width: {_fmt(w)}; height: {_fmt(h)}",
                f"\t\t\t\t\t\t\ttransformOrigin: {qml_origin}; scale: {_fmt(isc)}; opacity: {_fmt(iop)}",
                *child_nodes,
                "\t\t\t\t\t\t\tImage {",
                f"\t\t\t\t\t\t\t\tsource: {url}",
                "\t\t\t\t\t\t\t\tz: 0; anchors.fill: parent",
                "\t\t\t\t\t\t\t\tcache: false; asynchronous: false; smooth: true",
                "\t\t\t\t\t\t\t}",
                "\t\t\t\t\t\t}",
            ])
        elif gate_start > 0.0:
            gid = f"scLayerGate_{idx}"
            lines.extend([
                "\t\t\t\t\t\tItem {",
                f"\t\t\t\t\t\t\tid: {gid}",
                f"\t\t\t\t\t\t\tobjectName: {_qstr('EngineX_BootLayer_' + lid)}",
                "\t\t\t\t\t\t\topacity: 0.001",
                "\t\t\t\t\t\t\tImage {",
                f"\t\t\t\t\t\t\t\tid: {nid}",
                f"\t\t\t\t\t\t\t\tsource: {url}",
                f"\t\t\t\t\t\t\t\tx: {_fmt(ix)}; y: {_fmt(iy)}; width: {_fmt(w)}; height: {_fmt(h)}",
                f"\t\t\t\t\t\t\t\ttransformOrigin: {qml_origin}; scale: {_fmt(isc)}; opacity: {_fmt(iop)}",
                "\t\t\t\t\t\t\t\tcache: false; asynchronous: false; smooth: true",
                "\t\t\t\t\t\t\t}",
                "\t\t\t\t\t\t}",
            ])
            anims_all.extend(_emit_gate_opacity(gid, gate_start, fade_s=0.05))
        else:
            smooth_expr = "scBootStage.scale !== 1" if lyr.get("static") else "true"
            lines.extend([
                "\t\t\t\t\t\tImage {",
                f"\t\t\t\t\t\t\tid: {nid}",
                f"\t\t\t\t\t\t\tobjectName: {_qstr('EngineX_BootLayer_' + lid)}",
                f"\t\t\t\t\t\t\tsource: {url}",
                f"\t\t\t\t\t\t\tx: {_fmt(ix)}; y: {_fmt(iy)}; width: {_fmt(w)}; height: {_fmt(h)}",
                f"\t\t\t\t\t\t\ttransformOrigin: {qml_origin}; scale: {_fmt(isc)}; opacity: {_fmt(iop)}",
                f"\t\t\t\t\t\t\tcache: false; asynchronous: false; smooth: {smooth_expr}",
                "\t\t\t\t\t\t}",
            ])

    lines.extend(anims_all)
    lines.append("\t\t\t\t\t}")
    if version_url:
        v_url = _qstr(version_url)
        lines.extend([
            "\t\t\t\t\tImage {",
            "\t\t\t\t\t\tid: scBootVersion",
            "\t\t\t\t\t\tobjectName: \"EngineX_BootVersion\"",
            f"\t\t\t\t\t\tsource: {v_url}",
            "\t\t\t\t\t\tanchors.right: parent.right",
            "\t\t\t\t\t\tanchors.bottom: parent.bottom",
            "\t\t\t\t\t\tz: 10",
            f"\t\t\t\t\t\treadonly property real vScale: Math.min(parent.width / {_fmt(sw)}, parent.height / {_fmt(sh)})",
            "\t\t\t\t\t\twidth: implicitWidth * vScale",
            "\t\t\t\t\t\theight: implicitHeight * vScale",
            "\t\t\t\t\t\tvisible: status === Image.Ready && scBootAnim.opacity > 0",
            "\t\t\t\t\t\tcache: false; asynchronous: false; smooth: vScale !== 1",
            "\t\t\t\t\t}",
        ])
    if shader_url:
        lines.extend(_emit_bootvid_overlay(spec, shader_url=shader_url))
    lines.extend([
        "\t\t\t\t}",
        "\t\t\t}",
    ])
    return lines


def build_splash_qml_snippet(
    landscape_spec_path: Path | None = None,
    portrait_spec_path: Path | None = None,
    include_version_overlay: bool = True,
    base_url: str = "file:///data/enginex/ui/icons/splash/",
    include_video: bool = True,
) -> str:
    """Return the dual-orientation QML Item block inserted into Skins/Embedded/Items/SplashScreen.qml."""
    l_spec = load_spec(landscape_spec_path or DEFAULT_LANDSCAPE_SPEC, verify_assets=True)
    p_spec = load_spec(portrait_spec_path or DEFAULT_PORTRAIT_SPEC, verify_assets=True)
    if not base_url.endswith("/"):
        base_url += "/"
    ver_url = (base_url + "version.png") if include_version_overlay else None
    sh_url = (base_url + "bootvid.frag.qsb") if include_video else None

    lines = [
        "\t\tItem {",
        "\t\t\tid: scBootAnim",
        "\t\t\tobjectName: \"EngineX_BootAnimation\"",
        "\t\t\tanchors.fill: parent",
        "\t\t\tclip: true",
        "\t\t\tvisible: !(splashscreen.hasConfirmation && splashscreen.isReady)",
        "\t\t\treadonly property bool bgFailed: scBootAnimLoader.status === Loader.Error || (scBootAnimLoader.item !== null && scBootAnimLoader.item.bgFailed)",
        "\t\t\topacity: scBootAnimLoader.item !== null && scBootAnimLoader.item.bgReady ? 1 : 0",
        "\t\t\tLoader {",
        "\t\t\t\tid: scBootAnimLoader",
        "\t\t\t\tanchors.fill: parent",
        "\t\t\t\tactive: scBootAnim.visible && splashscreenLoader.active",
        "\t\t\t\tsourceComponent: (PlanckGUI.views.isPortrait || parent.height > parent.width) ? scBootAnimPortrait : scBootAnimLandscape",
        "\t\t\t}",
        *_emit_scene_component("scBootAnimLandscape", l_spec, base_url + "1280x800/", version_url=ver_url, shader_url=sh_url),
        *_emit_scene_component("scBootAnimPortrait", p_spec, base_url + "800x1280/", version_url=ver_url, shader_url=sh_url),
        "\t\t}",
    ]
    return "\n".join(lines) + "\n"


if __name__ == "__main__":
    print(build_splash_qml_snippet())
