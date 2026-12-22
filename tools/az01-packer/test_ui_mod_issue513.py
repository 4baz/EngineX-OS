"""#513 (Mixstream Pro Go, v5.4.0.4-r3): "on the very first track I tested I saw the stems option but it disappeared" (stock Apple Music
and TIDAL), and Stems offered on Engine's own offline TIDAL tracks, where the tap did nothing.

Stock 5.4.0 never offers Stems on a streamed row, so a streamed row may only carry EngineX's own action, and only where EngineX has the
audio. Runs the generated swipe code of both sides in Node."""

import importlib.util
import json
import re
import subprocess
import unittest
from pathlib import Path

REPO = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location("build_packs_issue513", REPO / "tools/ui-mod/build_packs.py")
bp = importlib.util.module_from_spec(spec)
spec.loader.exec_module(bp)


class StreamedRowStemsTest(unittest.TestCase):
    HARNESS = r"""
const {fn, stem, cases} = JSON.parse(require('node:fs').readFileSync(0, 'utf8')), out = {};
const names = ['row', 'trackList', 'root', 'Planck', 'CollectionCategoryOfflineLibrary'];
for (const [name, c] of Object.entries(cases)) {
    const Planck = {librarianController: {devicesController: {isCurrentDeviceNetworkDrive: false},
                                          collectionController: {getTrackUrisFromUniversalIds: () => ''}}};
    const env = [c.row, c.list, c.root, Planck, 'offline'];
    const keep = fn ? new Function(...names, fn + '; return scRowActions')(...env) : list => list;
    // 5.4.0 DefaultActionGroup on a board that renders Stems: Stem only when the row is not streamed and has none yet
    const stock = ['Deck 1', 'Prepare'].concat(!c.row.isStreamingTrack && !c.row.stemState ? ['Stem'] : []);
    const actions = keep(stock.map(label => ({display: {label}})));
    const own = new Function(...names, 'leftActions', 'rightActions', 'return ' + stem)(...env, actions, actions);
    out[name] = [actions.map(a => a.display.label), own];
}
console.log(JSON.stringify(out));
"""

    def run_side(self, side, cases):
        text = "\n".join(new for _, new in bp.edits(False)[bp.ROOT + f"Views/BrowseView/Components/Components/Swipe{side}Item.qml"])
        prop = lambda name: (re.search(r"readonly property bool " + name + r": (.*)\n", text) or [None, "false"])[1]
        fn = re.search(r"    function scRowActions\(list\) \{[\s\S]*?\n    \}\n", text)
        data = {"fn": fn[0] if fn else "", "stem": prop("scStem"), "cases": cases}
        r = subprocess.run(["node", "-e", self.HARNESS], input=json.dumps(data), capture_output=True, text=True)
        self.assertEqual(r.returncode, 0, r.stderr[-1500:])
        return json.loads(r.stdout)

    def test_streamed_rows_offer_stems_only_where_enginex_can_make_them(self):
        def row(uri="", provider="", flags=0, streaming=None, track=77, stems=0):
            return {"isStreamingTrack": bool(flags) if streaming is None else streaming, "streamingProviderName": provider, "stemState": stems,
                    "modelData": {"trackId": track, "uri": uri, "providerName": provider, "streamingFlags": flags, "stems": stems}}
        stream = {"isStemsList": False, "isStreamingCollection": True, "currentCollectionCategory": "streaming"}
        offline = {"isStemsList": False, "isStreamingCollection": False, "currentCollectionCategory": "offline"}
        local = {"isStemsList": False, "isStreamingCollection": False, "currentCollectionCategory": "collection"}
        root = lambda scope, signed_in=True, loaded=True: {"scStemsTarget": "official", "scScope": scope, "scTidalLoggedIn": signed_in, "scUiLoaded": loaded}
        tidal = row("streaming://TIDAL/Track/99", "TIDAL", 1)
        empty = {"isStreamingTrack": False, "streamingProviderName": "", "stemState": 0, "modelData": {}}
        stale = dict(row("streaming://AppleMusic/Track/5", "AppleMusic", 1), isStreamingTrack=False)
        cases = {
            # what the reporter saw
            "Apple Music row whose data is on its way": (empty, stream, root("deezer")),
            "Apple Music row that does not count as streamed yet": (stale, stream, root("deezer")),
            "Apple Music row": (row("streaming://AppleMusic/Track/5", "AppleMusic", 1), stream, root("deezer")),
            "real TIDAL row": (tidal, stream, root("tidal")),
            "real TIDAL row before the deck knows the account": (tidal, stream, root("tidal", False, False)),
            "Engine's offline TIDAL row after Apple Music (EngineX)": (tidal, offline, root("applemusic")),
            "Engine's offline TIDAL row in the TIDAL scope": (tidal, offline, root("tidal")),
            # must keep working
            "EngineX Deezer row": (tidal, stream, root("deezer")),
            "EngineX row, TIDAL not signed in": (tidal, stream, root("tidal", False)),
            "local track": (row(), local, root("tidal")),
            "local track that has Stems": (row(stems=3), local, root("tidal")),
        }
        ours = {"EngineX Deezer row", "EngineX row, TIDAL not signed in"}
        for side in ("Left", "Right"):
            got = self.run_side(side, {k: {"row": r, "list": t, "root": q} for k, (r, t, q) in cases.items()})
            for name, (stock, own) in got.items():
                with self.subTest(side=side, row=name):
                    self.assertEqual("Stem" in stock, name == "local track", stock)
                    self.assertEqual(stock[:2], ["Deck 1", "Prepare"], "only the Stems action may go")
                    if not name.startswith("local"):
                        self.assertEqual(own, name in ours)

    def test_the_stock_lines_are_patched_on_both_sides(self):
        for side in ("Left", "Right"):
            a = side.lower() + "Actions"
            pairs = dict(bp.edits(False)[bp.ROOT + f"Views/BrowseView/Components/Components/Swipe{side}Item.qml"])
            self.assertIn(f"scRowActions(actionProvider.{a}(row))", pairs[f"    property list<SwipeActionInterface> {a}: actionProvider.{a}(row)\n"])
            self.assertEqual(pairs[f"            {a} = actionProvider.{a}(row)\n"], f"            {a} = scRowActions(actionProvider.{a}(row))\n")


if __name__ == "__main__":
    unittest.main()
