"""5.4.0.3 docs name only settings the deck actually shows (issue #3 of the docs check).

The menu paths and setting names in the READMEs, the website and the manual are checked
against the screen labels that tools/ui-mod/build_packs.py builds and their translations
in tools/ui-mod/i18n.tsv.
"""

import pathlib
import re
import unittest

REPO_ROOT = pathlib.Path(__file__).resolve().parents[2]
BUILD_PACKS = (REPO_ROOT / "tools/ui-mod/build_packs.py").read_text(encoding="utf-8")
CURRENT_DOCS = ("README.md", "README.zh-CN.md", "README.zh-TW.md", "docs/release-notes-5.4.0.3.md")


def i18n():
    rows = {}
    for line in (REPO_ROOT / "tools/ui-mod/i18n.tsv").read_text(encoding="utf-8").splitlines():
        if line.startswith("#") or "\t" not in line:
            continue
        cols = line.split("\t")
        rows[cols[0]] = cols
    return rows


def website_current():
    # Everything before the archived history (5.3.0.5 r2 and older) describes the current screens.
    text = (REPO_ROOT / "docs/site/content.js").read_text(encoding="utf-8")
    return text[: text.index('id: "r2-official"')]


def manual_section2():
    text = (REPO_ROOT / "docs/manual/01-feature-inventory-and-ui-spec.md").read_text(encoding="utf-8")
    start = text.index("## 2. ")
    return text[start : text.index("\n## 3.", start)]


def menu_leaves(text):
    for m in re.finditer(r"`([^`\n]*? → [^`\n]*)`", text):
        yield m.group(1), m.group(1).split("→")[-1].strip()


class Docs5403LabelsTest(unittest.TestCase):
    def docs(self):
        out = {name: (REPO_ROOT / name).read_text(encoding="utf-8") for name in CURRENT_DOCS}
        out["docs/site/content.js (current part)"] = website_current()
        out["manual section 2"] = manual_section2()
        return out

    def test_no_menu_path_ends_in_the_retired_color_fx_style_row(self):
        # Since 5.4.0.2 the row is "Global Color FX Style" (plus one "Color FX: <button>" row per button);
        # the screens no longer show a row called "Color FX Style" in any language.
        self.assertNotIn('text: "Color FX Style"', BUILD_PACKS)
        self.assertIn('text: "Global Color FX Style"', BUILD_PACKS)
        retired = set(i18n()["Color FX Style"][:3])
        for name, text in self.docs().items():
            for path, leaf in menu_leaves(text):
                self.assertNotIn(leaf, retired, f"{name}: `{path}` names a row the deck no longer shows")

    def test_5403_highlights_do_not_call_the_style_list_color_fx_style(self):
        retired = i18n()["Color FX Style"]
        for name, text in self.docs().items():
            for label in retired[:3]:
                self.assertNotIn(f"`{label}` 列表", text, name)
                self.assertNotIn(f"`{label}` 清單", text, name)
                self.assertNotIn(f"`{label}` list", text, name)

    def test_manual_lists_the_5403_settings_with_their_screen_names(self):
        sec2 = manual_section2()
        rows = i18n()
        for label in ("Analysis Engine", "Color FX Engine", "Global Color FX Style"):
            self.assertIn(f'text: "{label}"', BUILD_PACKS, label)
            self.assertIn(f"`{label}`", sec2, f"manual section 2 is missing {label}")
            for translation in rows[label][1:3]:
                self.assertIn(translation, sec2, f"manual section 2 is missing {translation}")
        self.assertIn("`official`", sec2)  # stemsTarget default (scStemsTarget: "official")

    def test_chinese_5403_highlights_use_the_chinese_screen_names(self):
        rows = i18n()
        for name, col in (("README.zh-CN.md", 1), ("README.zh-TW.md", 2)):
            text = (REPO_ROOT / name).read_text(encoding="utf-8")
            section = text[text.index("### 5.4.0.3") : text.index("### 5.4.0.2")]
            for english in ("Hide Roll Triplets (1/4T, 1/2T)", "Sync Guard Tolerance", "Analyze"):
                label = rows[english][col].split("（")[0]
                self.assertIn(f"`{label}`", section, f"{name}: 5.4.0.3 highlights should name {english!r} as {label!r}")

    def test_no_pending_merge_marker_is_left_in_the_release_docs(self):
        # The docs lane wrote PENDING-MERGE(lane/...) markers for lanes that were not merged yet;
        # the final integration deletes each one once its lane is in. None may ship.
        for name in CURRENT_DOCS + ("docs/site/content.js", "docs/manual/01-feature-inventory-and-ui-spec.md"):
            text = (REPO_ROOT / name).read_text(encoding="utf-8")
            lines = [n for n, line in enumerate(text.splitlines(), 1) if "PENDING-MERGE" in line]
            self.assertEqual(lines, [], f"{name}: PENDING-MERGE marker left on line(s) {lines}")


if __name__ == "__main__":
    unittest.main()
