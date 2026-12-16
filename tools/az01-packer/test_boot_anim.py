"""Regression tests for the 60 fps ŽITO v2.1 startup animation, static splash renders, and website brand mark.

Fails on the old static start screen (integrate/1216):
  - SplashScreen.qml had only a static Image (no EngineX_BootAnimation / render-thread Animators).
  - tools/ui-mod/splash_anim.py and tools/ui-mod/icons/splash/{1280x800,800x1280}/spec.json did not exist.
  - tools/splash/splash_tool.py rendered flat #0a0a0a black art instead of ŽITO v2.1 landscape + portrait.
  - docs/index.html showed text ("EngineX OS") in .brand and lacked PNG favicons, apple-touch-icon,
    manifest PNG icons, and the 1280x640 social image.
"""

from __future__ import annotations

import importlib.util
import json
import pathlib
import re
import struct
import subprocess
import sys
import tarfile
import tempfile
import unittest

REPO_ROOT = pathlib.Path(__file__).resolve().parents[2]
SPLASH_ANIM = REPO_ROOT / "tools/ui-mod/splash_anim.py"
SPLASH_DIR = REPO_ROOT / "tools/ui-mod/icons/splash"
LANDSCAPE_SPEC = SPLASH_DIR / "1280x800/spec.json"
PORTRAIT_SPEC = SPLASH_DIR / "800x1280/spec.json"
BUILD_PACKS = REPO_ROOT / "tools/ui-mod/build_packs.py"
SPLASH_TOOL = REPO_ROOT / "tools/splash/splash_tool.py"

sys.path.insert(0, str(REPO_ROOT / "tools/az01-packer"))
import legacy_names as legacy  # noqa: E402


def _load_mod(name: str, path: pathlib.Path):
    spec = importlib.util.spec_from_file_location(name, path)
    assert spec and spec.loader is not None
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


def _image_size(path: pathlib.Path) -> tuple[int, int]:
    data = path.read_bytes()
    if data[:8] == b"\x89PNG\r\n\x1a\n" and data[12:16] == b"IHDR":
        return struct.unpack(">II", data[16:24])
    if data[:2] == b"\xff\xd8":
        i = 2
        while i + 9 < len(data):
            if data[i] != 0xFF:
                break
            marker = data[i + 1]
            i += 2
            if marker in (0xC0, 0xC1, 0xC2):
                h, w = struct.unpack(">HH", data[i + 3 : i + 7])
                return w, h
            seg_len = struct.unpack(">H", data[i : i + 2])[0]
            i += seg_len
    raise AssertionError(f"{path} is neither a valid PNG nor JPEG")


class BootAnimationPlumbingTest(unittest.TestCase):
    def test_dual_orientation_specs_and_layer_assets_valid(self):
        self.assertTrue(SPLASH_ANIM.is_file(), "tools/ui-mod/splash_anim.py missing")
        sa = _load_mod("test_splash_anim", SPLASH_ANIM)
        for spec_path, want_stage in ((LANDSCAPE_SPEC, (1280, 800)), (PORTRAIT_SPEC, (800, 1280))):
            self.assertTrue(spec_path.is_file(), f"missing {spec_path}")
            spec = sa.load_spec(spec_path, verify_assets=True)
            self.assertEqual((spec["stage"]["width"], spec["stage"]["height"]), want_stage)
            by_id = {l["id"]: l for l in spec["layers"]}
            self.assertIn("background", by_id)
            self.assertIn("formation", by_id)
            self.assertIn("car", by_id)
            self.assertIn("cloud_shadow", by_id)
            bw, bh = _image_size(spec_path.parent / by_id["background"]["image"])
            self.assertEqual((bw, bh), want_stage)
            car_kids = {ch["id"] for ch in by_id["car"].get("children") or []}
            for req in ("car_shadow", "brake_l", "brake_r", "hazard_fl", "hazard_fr", "hazard_rl", "hazard_rr", "exhaust_1", "exhaust_2"):
                self.assertIn(req, car_kids)
        self.assertTrue((SPLASH_DIR / "version.png").is_file())
        self.assertEqual(_image_size(SPLASH_DIR / "version.png"), (280, 140))

    def test_generated_qml_is_flat_gpu_bezier_only_and_dual_orientation(self):
        self.assertTrue(SPLASH_ANIM.is_file(), "tools/ui-mod/splash_anim.py missing")
        sa = _load_mod("test_splash_anim_qml", SPLASH_ANIM)
        qml = sa.build_splash_qml_snippet(LANDSCAPE_SPEC, PORTRAIT_SPEC)
        self.assertIn('objectName: "EngineX_BootAnimation"', qml)
        self.assertIn('objectName: "EngineX_BootStage"', qml)
        self.assertIn("scBootAnimLandscape", qml)
        self.assertIn("scBootAnimPortrait", qml)
        self.assertIn("(PlanckGUI.views.isPortrait || parent.height > parent.width) ? scBootAnimPortrait : scBootAnimLandscape", qml)
        # Flat render-thread Animators + Easing.Bezier only; zero GUI-thread timers/Sequential/Pause.
        self.assertIn("XAnimator", qml)
        self.assertIn("YAnimator", qml)
        self.assertIn("OpacityAnimator", qml)
        self.assertIn("ScaleAnimator", qml)
        self.assertIn("Easing.Bezier", qml)
        self.assertIn("loops: Animation.Infinite", qml)
        self.assertNotIn("Canvas {", qml)
        self.assertNotIn("Timer {", qml)
        self.assertNotIn("ShaderEffectSource", qml)
        self.assertNotIn("PauseAnimation", qml)
        self.assertNotIn("SequentialAnimation", qml)
        # Frees splash textures after startup and stops cleanly on unlock / confirmation dialog.
        self.assertIn("cache: false", qml)
        self.assertIn("visible: !(splashscreen.hasConfirmation && splashscreen.isReady)", qml)
        self.assertIn("active: scBootAnim.visible && splashscreenLoader.active", qml)
        self.assertIn("bgFailed", qml)
        self.assertIn("running: scBootView.animActive", qml)
        # Uniform scaling handles UI Scale 75-110% cleanly on both landscape and portrait.
        self.assertIn("Math.max(parent.width / 1280, parent.height / 800)", qml)
        self.assertIn("Math.max(parent.width / 800, parent.height / 1280)", qml)
        # Option C GPU-scaled YUV video item + 1.5 s early-ready cut + automatic fallback.
        self.assertIn('objectName: "EngineX_BootVideo"', qml)
        self.assertIn('objectName: "EngineX_BootVideoTex"', qml)
        self.assertIn("ShaderEffect {", qml)
        self.assertIn("file:///tmp/enginex-bootvid-surface.png", qml)
        self.assertIn("id: scBootVidHoldFade", qml)
        self.assertIn("id: scBootVidEarlyCut", qml)
        self.assertIn("target: scBootVid; to: 0; duration: 1500", qml)
        self.assertIn("running: scBootView.vidActive && scBootView.vidUnlocked", qml)
        self.assertIn("PlanckGUI.views.splashScreenController.viewModel.isUnlocked", qml)
        self.assertIn("file:///data/enginex/ui/icons/splash/bootvid.frag.qsb", qml)

    def test_option_c_placeholder_clips_and_opt_in_fbdev_service(self):
        # Qt 6 QShader v9 .qsb YUV->RGB fragment shader is valid and contains BT.709 GLSL ES 1.00.
        qsb = SPLASH_DIR / "bootvid.frag.qsb"
        self.assertTrue(qsb.is_file(), f"missing {qsb}")
        import zlib
        qsb_raw = qsb.read_bytes()
        qsb_body = zlib.decompress(qsb_raw[4:])
        self.assertEqual(struct.unpack(">I", qsb_raw[:4])[0], len(qsb_body))
        self.assertEqual(struct.unpack(">II", qsb_body[:8]), (9, 4))  # QShader v9 FragmentStage
        self.assertIn(b"#version 100", qsb_body)
        self.assertIn(b"1.7927411", qsb_body)
        # Both landscape (640x400@60fps) and portrait (400x640@60fps) placeholder clips are present and compact.
        for rel in ("1280x800/intro.mp4", "800x1280/intro.mp4"):
            p = SPLASH_DIR / rel
            self.assertTrue(p.is_file(), f"missing Option C placeholder clip {p}")
            size = p.stat().st_size
            self.assertGreater(size, 100_000, f"{p} suspiciously small ({size} B)")
            self.assertLess(size, 1_500_000, f"{p} exceeds placeholder budget ({size} B)")
            self.assertIn(b"ftyp", p.read_bytes()[:32], f"{p} is not an MP4 container")

        # Gen-1 optional /dev/fb0 early-boot service must be strictly opt-in and OFF by default.
        svc = REPO_ROOT / "rootfs-overlay/etc/systemd/system/enginex-bootvid.service"
        self.assertTrue(svc.is_file(), f"missing {svc}")
        txt = svc.read_text(encoding="utf-8")
        self.assertIn("ConditionPathExists=/data/enginex/early-bootvid.enabled", txt)
        self.assertIn("ConditionPathExists=!/data/enginex/ui/safe-mode", txt)
        self.assertIn("--fb /dev/fb0", txt)
        self.assertIn("--rot auto", txt)
        self.assertIn("--stop-file /run/enginex/bootvid.stop", txt)
        self.assertNotIn("/dev/dri/card", txt)
        # Never auto-enabled in multi-user.target.wants (must wait for real-deck verification).
        wants = REPO_ROOT / "rootfs-overlay/etc/systemd/system/multi-user.target.wants/enginex-bootvid.service"
        self.assertFalse(wants.exists() or wants.is_symlink(), "enginex-bootvid.service must NOT be enabled by default")

    def test_build_packs_wires_animated_splash_and_preserves_175(self):
        bp = _load_mod("test_bp_splash_anim", BUILD_PACKS)
        edits = dict(bp.edits(False))
        splash_edits = edits[bp.ROOT + "Items/SplashScreen.qml"]
        joined = "\n".join(new for _, new in splash_edits)
        self.assertIn("import QtQuick 2.15", joined)
        self.assertIn("anchors.fill: parent\n\t\t\tsource:", joined)
        self.assertIn("id: overlay\n\t\t\tanchors.fill: parent\n", joined)
        self.assertIn('objectName: "EngineX_BootAnimation"', joined)

    def test_built_540_pack_contains_dual_animated_splash_and_shared_layers(self):
        qrc = pathlib.Path(legacy.LAB) / "5.4.0" / "qrc"
        if not qrc.is_dir():
            self.skipTest(f"{qrc} not found (run on the build host)")
        with tempfile.TemporaryDirectory(prefix="bootanim-pack-") as tmp:
            out = pathlib.Path(tmp) / "packs"
            res = subprocess.run(
                [sys.executable, str(BUILD_PACKS), "--release", "--qrc", str(qrc), "--out", str(out)],
                capture_output=True,
                text=True,
            )
            self.assertEqual(res.returncode, 0, res.stderr)
            qml = (out / "en/Skins/Embedded/Items/SplashScreen.qml").read_text(encoding="utf-8")
            self.assertIn("import QtQuick 2.15", qml)
            self.assertIn('objectName: "EngineX_BootAnimation"', qml)
            self.assertIn("scBootAnimLandscape", qml)
            self.assertIn("scBootAnimPortrait", qml)
            self.assertIn("Easing.Bezier", qml)
            anim_block = qml.split("id: overlay", 1)[0]
            self.assertNotIn("PauseAnimation", anim_block)
            self.assertNotIn("SequentialAnimation", anim_block)
            self.assertNotIn("Canvas {", anim_block)
            self.assertNotIn("Timer {", anim_block)
            # Both static fallback PNGs (landscape + SYSTEM ONE portrait) shipped ONCE under packs/shared/,
            # never duplicated across per-language packs.
            self.assertEqual(_image_size(out / "shared/Skins/Embedded/img/SplashScreen.png"), (1280, 800))
            self.assertEqual(_image_size(out / "shared/Skins/Embedded/img/SplashScreen_portrait.png"), (800, 1280))
            # Shared once in packs/shared/ and icons/splash/, never duplicated per language pack.
            tar_path = out.with_suffix(".tar.gz")
            with tarfile.open(tar_path, "r:gz") as tf:
                names = set(tf.getnames())
            for req in (
                "packs/shared/Skins/Embedded/img/SplashScreen.png",
                "packs/shared/Skins/Embedded/img/SplashScreen_portrait.png",
                "icons/splash/bootvid.frag.qsb",
                "icons/splash/version.png",
                "icons/splash/1280x800/bg.jpg",
                "icons/splash/1280x800/formation.png",
                "icons/splash/1280x800/car.png",
                "icons/splash/1280x800/spec.json",
                "icons/splash/1280x800/intro.mp4",
                "icons/splash/800x1280/bg.jpg",
                "icons/splash/800x1280/formation.png",
                "icons/splash/800x1280/car.png",
                "icons/splash/800x1280/spec.json",
                "icons/splash/800x1280/intro.mp4",
            ):
                self.assertIn(req, names, f"missing {req} in pack tarball")
            self.assertFalse(any(n.startswith("packs/") and "icons/splash/" in n for n in names))
            for lang in ("en", "zh-Hans", "zh-Hant", "es"):
                self.assertNotIn(f"packs/{lang}/Skins/Embedded/img/SplashScreen.png", names)
                self.assertNotIn(f"packs/{lang}/Skins/Embedded/img/SplashScreen_portrait.png", names)
            # Real built 5.4.0 pack + realistic Gen-2 armhf (38 MiB + 1.2 MiB bootvid) and AZ04
            # (32 MiB + 1.7 MiB bootvid) binaries must fit inside the Mode-C 96 MiB ext4 budget with >= 8 MiB margin.
            bdb = _load_mod("test_bdb_budget", REPO_ROOT / "tools/az01-packer/build-data-bundle.py")
            ui_tar = bdb.ui_packs_tar(tar_path)
            for prefix, bin_mib, bv_kib in (("SCLIVE4", 38, 1250), ("PRIME4G2", 32, 1800), ("SYSTEMONE", 32, 1800)):
                alloc = bdb.check_mode_c_budget(
                    {
                        "bin/enginex-suite": (b"\0" * (bin_mib << 20), 0o755),
                        "bin/enginex-bootvid": (b"\0" * (bv_kib << 10), 0o755),
                        "ui-packs.tar": (ui_tar, 0o644),
                    },
                    prefix,
                )
                self.assertLessEqual(alloc, bdb.MODE_C_MAX_ALLOC_BYTES)


class StaticSplashZitoTest(unittest.TestCase):
    def test_splash_tool_renders_v21_zito_art_with_no_dark_corner_box(self):
        st = _load_mod("test_splash_tool_zito", SPLASH_TOOL)
        self.assertTrue(hasattr(st, "DEFAULT_ART"), "splash_tool missing DEFAULT_ART")
        self.assertTrue(hasattr(st, "DEFAULT_PORTRAIT_ART"), "splash_tool missing DEFAULT_PORTRAIT_ART")
        self.assertEqual(_image_size(pathlib.Path(st.DEFAULT_ART)), (1280, 800))
        self.assertEqual(_image_size(pathlib.Path(st.DEFAULT_PORTRAIT_ART)), (800, 1280))
        _, _, base_px = st.load_art()
        # Center wheat field is sunlit gold (old splash was flat #0a0a0a everywhere).
        o = (200 * 1280 + 640) * 4
        self.assertGreater(base_px[o], 120)
        self.assertGreater(base_px[o + 1], 90)
        # v2.1 has NO #0a0a0a dark box in the bottom-right corner (road/picture goes to the corner).
        vo = (750 * 1280 + 1200) * 4
        self.assertGreater(base_px[vo], 30)

    def test_gen1_build_release_keeps_unmodified_stock_splash_and_recovery(self):
        # Pre-Linux Gen-1 PART splash and PART recoverysplash must remain unmodified stock so
        # every model opens on its own stock Engine splash before the animation overlays "X".
        rel = (REPO_ROOT / "tools/az01-packer/build-release.sh").read_text(encoding="utf-8")
        repack_lines = [ln for ln in rel.splitlines() if "az01_packer.py repack" in ln or "--rootfs " in ln]
        joined = "\n".join(repack_lines)
        self.assertIn("az01_packer.py repack", joined)
        self.assertNotIn("--splash", joined)
        self.assertNotIn("--recoverysplash", joined)
        # Splash glyph validation for UI-pack PNGs + version badge remains wired.
        self.assertIn("tools/splash/splash_tool.py render --preset enginex --stock \"$WORK/stock-splash.bin\"", rel)


class WebsiteBrandTest(unittest.TestCase):
    def test_header_has_mark_only_no_text(self):
        html = (REPO_ROOT / "docs/index.html").read_text(encoding="utf-8")
        m = re.search(r'<a\s+class="brand"[^>]*>(.*?)</a>', html, re.S)
        self.assertIsNotNone(m, "docs/index.html: missing .brand link")
        inner = m.group(1).strip()
        self.assertIn("<img", inner, ".brand must display the new mark image")
        visible_text = re.sub(r"<[^>]+>", "", inner).strip()
        self.assertEqual(visible_text, "", f".brand must be mark only (no text), got {visible_text!r}")

    def test_favicons_manifest_social_image_and_cache_bump(self):
        html = (REPO_ROOT / "docs/index.html").read_text(encoding="utf-8")
        self.assertRegex(html, r'<link rel="icon" href="site/favicon\.ico\?v=\d+" sizes="any"')
        self.assertRegex(html, r'<link rel="icon" type="image/svg\+xml" href="site/favicon\.svg\?v=\d+"')
        self.assertRegex(html, r'<link rel="icon" type="image/png" sizes="32x32" href="site/favicon-32\.png\?v=\d+"')
        self.assertRegex(html, r'<link rel="apple-touch-icon" sizes="180x180" href="site/apple-touch-icon\.png\?v=\d+"')
        self.assertRegex(html, r'<meta property="og:image" content="https://enginexdj\.com/site/social-1280x640\.png\?v=\d+"')
        self.assertIn('<meta property="og:image:width" content="1280">', html)
        self.assertIn('<meta property="og:image:height" content="640">', html)
        self.assertRegex(html, r'<meta name="twitter:image" content="https://enginexdj\.com/site/social-1280x640\.png\?v=\d+"')

        self.assertTrue((REPO_ROOT / "docs/site/favicon.ico").is_file())
        self.assertTrue((REPO_ROOT / "docs/site/favicon.svg").is_file())
        for rel, want in (
            ("docs/site/favicon-32.png", (32, 32)),
            ("docs/site/apple-touch-icon.png", (180, 180)),
            ("docs/site/icon-512.png", (512, 512)),
            ("docs/site/social-1280x640.png", (1280, 640)),
        ):
            p = REPO_ROOT / rel
            self.assertTrue(p.is_file(), f"missing {rel}")
            self.assertEqual(_image_size(p), want, f"{rel} wrong dimensions")

        mark_m = re.search(r'<img\b[^>]*class="brand-mark"[^>]*src="([^"?]+)', html)
        self.assertIsNotNone(mark_m, "missing .brand-mark img")
        self.assertTrue((REPO_ROOT / "docs" / mark_m.group(1)).is_file())

        manifest = json.loads((REPO_ROOT / "docs/site.webmanifest").read_text(encoding="utf-8"))
        srcs = {ic["src"] for ic in manifest.get("icons", [])}
        self.assertIn("/site/favicon-32.png", srcs)
        self.assertIn("/site/apple-touch-icon.png", srcs)
        self.assertIn("/site/icon-512.png", srcs)
        for src in srcs:
            self.assertTrue((REPO_ROOT / "docs" / src.lstrip("/")).is_file(), f"manifest icon missing: {src}")

        # Cache params bumped past v=43 / 2026121602.
        for asset, floor in (("style.css", 43), ("app.js", 43), ("mods.js", 43), ("content.js", 2026121602)):
            vm = re.search(rf'site/{re.escape(asset)}\?v=(\d+)', html)
            self.assertIsNotNone(vm, f"missing ?v= on {asset}")
            self.assertGreater(int(vm.group(1)), floor, f"{asset} ?v= must be bumped past {floor}")

        # app.js must guard #ver so removing header text never throws.
        app_js = (REPO_ROOT / "docs/site/app.js").read_text(encoding="utf-8")
        self.assertNotIn('$("#ver").textContent', app_js)


if __name__ == "__main__":
    unittest.main()
