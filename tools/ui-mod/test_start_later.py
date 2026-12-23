#!/usr/bin/env python3
"""Start speed: what a start need not show is not built before Engine takes commands.

Stock 5.4.0 builds the whole screen before its first picture: the waveforms of both directions, of all decks, and each of them twice.
These tests hold the rules of the places that wait (build_packs.later_loader) on the real QML of the firmware lab, and run them in node."""

from __future__ import annotations

import importlib.util
import re
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location("ui_mod_build_packs", ROOT / "tools/ui-mod/build_packs.py")
bp = importlib.util.module_from_spec(SPEC)
assert SPEC.loader is not None
SPEC.loader.exec_module(bp)
sys.path.insert(0, str(ROOT / "tools/az01-packer"))
import legacy_names as legacy  # noqa: E402

LAB = Path(legacy.LAB) / "5.4.0/qrc"
WAVES = "Skins/EngineOS/UI/CompositeControls/Waveforms/"
_EDITS = {}


def patched(rel: str) -> str:
    if not _EDITS:
        _EDITS.update(bp.edits(False))
    text = (LAB / rel).read_text(encoding="utf-8")
    for old, new in _EDITS.get(rel, []):
        text = bp.patch(text, old, new, rel)
    return text


@unittest.skipUnless(LAB.is_dir(), "needs the stock 5.4.0 QML of the firmware lab")
class StartLaterTest(unittest.TestCase):
    def test_the_waveform_of_the_other_direction_is_never_built(self):
        for name, direction in (("VerticalWaveforms", "Vertical"), ("HorizontalWaveforms", "Horizontal")):
            self.assertEqual(re.findall(r"waveformOrientation: (Qt\.\w+)", (LAB / (WAVES + name + ".qml")).read_text(encoding="utf-8")),
                             [f"Qt.{direction}"] * (2 if name[0] == "V" else 1), "a container's direction is a constant")
        text = patched("Skins/EngineOS/UI/CompositeControls/Waveform/Waveform.qml")
        self.assertEqual(re.findall(r"Loader \{\n            anchors\.fill: parent\n            active: waveform\.waveformOrientation === (Qt\.\w+)\n", text),
                         ["Qt.Horizontal", "Qt.Vertical"])
        self.assertNotIn("visible: waveform.waveformOrientation", text)
        self.assertEqual(text.count("{"), text.count("}"))


if __name__ == "__main__":
    unittest.main()
