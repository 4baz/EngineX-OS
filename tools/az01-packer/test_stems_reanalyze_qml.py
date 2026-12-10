"""Deck-side "analyze again" for Stems (lane stems-reanalyze).

Tapping Stems on a track that already has them used to do nothing. The deck now asks, then uses Engine's own
removeStemsFromDrive -> tracksRemoved -> startRenderTracks for that one track. These tests run the generated QML
functions (extracted from tools/ui-mod/build_packs.py) in Node against mocks of Engine's properties, prompts and queue.
"""
import os
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

REPO = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(REPO / "tools/ui-mod"))
import build_packs as bp  # noqa: E402
import legacy_names as legacy  # noqa: E402

BUILD_PACKS = REPO / "tools/ui-mod/build_packs.py"
QRC_540 = Path(os.environ.get("ENGINEX_QRC", str(Path(legacy.LAB) / "5.4.0" / "qrc")))
FUNCS = ["scReUri", "scReNorm", "scReOccupancy", "scReNotice", "scReRoute", "scReCheck", "scReAsk",
         "scReConfirm", "scReBegin", "scReRemoved", "scReWarning"]


def extract_fn(src, name):
    m = re.search(rf"\tfunction {re.escape(name)}\([^\)]*\) \{{", src)
    assert m is not None, f"missing function {name}"
    depth, i = 0, m.end() - 1
    while i < len(src):
        if src[i] == "{":
            depth += 1
        elif src[i] == "}":
            depth -= 1
            if depth == 0:
                return src[m.start():i + 1]
        i += 1
    raise AssertionError(f"unterminated function {name}")


def timer_body(src):
    m = re.search(r"id: scReTimeout\n\t\tinterval: (\d+)\n\t\tonTriggered: \{\n(.*?)\n\t\t\}\n", src, re.S)
    assert m is not None, "missing scReTimeout timer"
    return m.group(2)


PRELUDE = r"""
const assert = require('node:assert/strict');
const Prompt = {Info: 1, Warning: 2, Ok: 4, RejectRole: 10, AcceptRole: 12};
let scReFlow = null;
let timerArmed = false;
const scReTimeout = {restart() { timerArmed = true; }, stop() { timerArmed = false; }};
const log = [];            // queue calls, in order
const prompts = [];        // posted prompts
const decks = {};          // d -> {loaded, loading, uri, id}; a missing deck has no properties
let listed = [1, 2];
let rowUri = 'file:///media/USB/Music/Song.flac';
let removeThrows = false, renderThrows = false;
function prop(v) { return {translator: {state: !!v, string: String(v === undefined ? '' : v)}}; }
const Planck = {
  getProperty(path) {
    const m = /^\/Engine\/Deck(\d)\/Track\/(\w+)$/.exec(path);
    const d = m && decks[m[1]];
    if (!d) return null;
    const k = m[2];
    if (k === 'SongLoaded') return prop(d.loaded);
    if (k === 'SongLoading') return prop(d.loading);
    if (k === 'TrackUri') return {translator: {string: d.uri}};
    if (k === 'TrackId') return {translator: {string: d.id}};
    return null;
  },
  librarianController: {collectionController: {
    getTrackUrisFromUniversalIds: ids => rowUri ? ('file:///x/m.db?databaseUuid=u&trackId=' + ids[0] + '&uri=' + rowUri + '#' + encodeURIComponent(rowUri)) : ''
  }},
};
const PlanckGUI = {views: {prompts: {post(msg) {
  const p = {msg, message: '', finished: {connect(fn) { p.cb = fn; }}};
  prompts.push(p);
  return p;
}}}};
const queue = {
  removeStemsFromDrive(ids) { log.push(['remove', ids]); if (removeThrows) throw new Error('boom'); },
  startRenderTracks(ids) { log.push(['render', ids]); if (renderThrows) throw new Error('boom'); },
  continueStemsFileRemoval(v) { log.push(['continue', v]); },
};
const root = {
  scStemQueue: queue,
  scDeckList: () => listed,
  scReConfirm: u => scReConfirm(u),
};
function scT(s) { return s; }
function idle() { for (const d of [1, 2, 3, 4]) decks[d] = {loaded: false, loading: false, uri: '', id: ''}; }
idle();
const row = (stems, extra) => Object.assign({index: 5, stemState: stems, isStreamingTrack: false, streamingProviderName: '',
  modelData: {trackId: 42, stems}}, extra || {});
const notices = () => prompts.filter(p => p.msg.options === Prompt.Ok).map(p => p.msg.message);
const asks = () => prompts.filter(p => p.msg.id === 'EngineXAnalyzeAgain');
"""


def run_node(body, funcs_src=None):
    src = funcs_src or "\n".join(extract_fn(bp.SERVICES_MAIN, f) for f in FUNCS)
    script = PRELUDE + src + "\n" + body
    chk = subprocess.run(["node", "--check", "-"], input=script, capture_output=True, text=True)
    assert chk.returncode == 0, chk.stderr
    return subprocess.run(["node", "-"], input=script, capture_output=True, text=True)


@unittest.skipUnless(shutil.which("node"), "Node is required")
class StemsReanalyzeLogicTest(unittest.TestCase):
    def js(self, body):
        res = run_node(body)
        self.assertEqual(res.returncode, 0, res.stderr[-3000:])

    def test_not_analyzed_track_is_left_to_the_stock_path(self):
        self.js(r"""
assert.equal(scReRoute(row(0), false), false);        // no Stems: nothing here, the stock render runs
assert.equal(scReRoute(row(1), false), false);        // queued
assert.equal(scReRoute(row(2), false), false);        // rendering
assert.equal(scReRoute(row(3), 'busy'), 'busy');      // an answered tap stays answered
assert.equal(scReRoute(row(3), true), true);
assert.equal(scReRoute(row(3, {isStreamingTrack: true}), false), false);       // streamed rows keep their own path
assert.equal(scReRoute(row(3, {streamingProviderName: 'TIDAL'}), false), false);
rowUri = 'streaming://TIDAL/Track/9';
assert.equal(scReRoute(row(3), false), false);
assert.deepEqual(log, []); assert.equal(prompts.length, 0); assert.equal(scReFlow, null);
""")

    def test_analyzed_track_asks_and_cancel_does_nothing(self):
        self.js(r"""
assert.equal(scReRoute(row(3), false), true);
assert.equal(asks().length, 1);
assert.deepEqual(log, []);                              // nothing removed before the user confirms
assert.equal(scReFlow, null);
asks()[0].cb(Prompt.RejectRole);
assert.deepEqual(log, []); assert.equal(scReFlow, null); assert.equal(timerArmed, false);
""")

    def test_confirm_removes_then_renders_only_on_the_exact_removed_id(self):
        self.js(r"""
scReRoute(row(3), false);
asks()[0].cb(Prompt.AcceptRole);
assert.deepEqual(log, [['remove', '42']]);
assert.deepEqual(scReFlow, {uid: '42', warned: false});
assert.equal(timerArmed, true);
// Unrelated or partial ids never advance the flow.
for (const ids of [[], [4], [2], [142], [420], ['4'], ['42x'], [43, 41], '42', 42, null, undefined, {length: 1}, [[42]]]) scReRemoved(ids);
assert.deepEqual(log, [['remove', '42']]);
assert.notEqual(scReFlow, null);
scReRemoved([7, 42]);                                   // Engine names this track
assert.deepEqual(log, [['remove', '42'], ['render', '42']]);
assert.equal(scReFlow, null); assert.equal(timerArmed, false);
scReRemoved([42]);                                      // a repeated signal does not render twice
assert.equal(log.filter(c => c[0] === 'render').length, 1);
assert.deepEqual(notices(), []);
""")

    def test_signal_without_a_flow_is_ignored(self):
        self.js(r"""
scReRemoved([42]);
scReWarning();
assert.deepEqual(log, []);
""")

    def test_loaded_on_any_deck_is_refused(self):
        self.js(r"""
const cases = [
  [1, {loaded: true, uri: 'file:///media/USB/Music/Song.flac'}],
  [2, {loaded: true, uri: 'file:///media/USB/Music/Song.flac'}],
  [3, {loaded: true, uri: 'file:///media/USB/Music/Song.flac'}],
  [4, {loaded: true, uri: 'file:///media/USB/Music/Song.flac'}],
  [4, {loaded: true, uri: 'file:///media/USB/Music/Song.flac', id: '7'}],
  [2, {loaded: true, uri: 'file:///media/USB/Music/Other.flac', id: '42'}],   // same local id: refuse
  [2, {loaded: true, uri: 'file%3A%2F%2F%2Fmedia%2FUSB%2FMusic%2FSong.flac'}], // another spelling of the same path
];
for (const [d, st] of cases) {
  idle(); Object.assign(decks[d], st);
  prompts.length = 0;
  assert.equal(scReRoute(row(3), false), true);
  assert.equal(asks().length, 0, JSON.stringify([d, st]));
  assert.equal(notices().length, 1);
  assert.match(notices()[0], /loaded on a deck/);
}
assert.deepEqual(log, []);
// The same refusal after the user confirmed (the track was loaded while the prompt was open).
idle(); prompts.length = 0;
scReRoute(row(3), false);
decks[3].loaded = true; decks[3].uri = 'file:///media/USB/Music/Song.flac';
asks()[0].cb(Prompt.AcceptRole);
assert.deepEqual(log, []); assert.equal(scReFlow, null);
assert.match(notices()[0], /loaded on a deck/);
""")

    def test_unknown_deck_state_fails_closed(self):
        self.js(r"""
const bad = [
  () => { delete decks[1]; },                                   // a listed deck without properties
  () => { decks[2].loading = true; },                           // a deck mid-load
  () => { decks[2].loaded = true; decks[2].uri = ''; },         // loaded, identity unreadable
  () => { rowUri = ''; },                                       // this track's own path cannot be read
  () => { listed = [1, 3]; delete decks[3]; },                  // four-deck role
];
for (const f of bad) {
  idle(); listed = [1, 2]; rowUri = 'file:///media/USB/Music/Song.flac';
  f();
  prompts.length = 0;
  assert.equal(scReRoute(row(3), false), true);
  assert.equal(asks().length, 0);
  assert.match(notices()[0], /unknown/);
}
assert.deepEqual(log, []);
// A deck the unit does not have reads as idle; another track loaded there is fine.
idle(); listed = [1, 2]; rowUri = 'file:///media/USB/Music/Song.flac'; delete decks[3]; delete decks[4];
decks[1].loaded = true; decks[1].uri = 'file:///media/USB/Music/Other.flac'; decks[1].id = '9';
prompts.length = 0;
assert.equal(scReRoute(row(3), false), true);
assert.equal(asks().length, 1);
""")

    def test_timeout_only_ends_with_a_message_and_never_renders(self):
        body = timer_body(bp.SERVICES_MAIN)
        self.assertNotIn("startRenderTracks", body)
        self.assertNotIn("scReRemoved", body)
        self.js(r"""
scReRoute(row(3), false); asks()[0].cb(Prompt.AcceptRole);
// root.scReNotice / scReFlow are properties of the QML root: bridge them to the globals.
const bridge = {get scReFlow() { return scReFlow; }, set scReFlow(v) { scReFlow = v; }, scReNotice};
(function() { const root = bridge; %s })();
""".replace("%s", body) + r"""
assert.equal(scReFlow, null);
assert.deepEqual(log, [['remove', '42']]);              // no render
assert.match(notices()[0], /did not finish/);
scReRemoved([42]);                                      // Engine answering late changes nothing
assert.deepEqual(log, [['remove', '42']]);
""")

    def test_removal_warning_is_accepted_only_for_this_flows_own_removal(self):
        self.js(r"""
scReWarning();                                          // nothing pending: someone else's removal
assert.deepEqual(log, []);
scReRoute(row(3), false); asks()[0].cb(Prompt.AcceptRole);
scReWarning(); scReWarning();                           // once per flow
assert.deepEqual(log, [['remove', '42'], ['continue', true]]);
scReRemoved([42]);
scReWarning();                                          // flow over: not accepted
assert.equal(log.filter(c => c[0] === 'continue').length, 1);
""")

    def test_render_that_cannot_start_leaves_a_plain_not_analyzed_track(self):
        self.js(r"""
scReRoute(row(3), false); asks()[0].cb(Prompt.AcceptRole);
renderThrows = true;
scReRemoved([42]);
assert.equal(scReFlow, null); assert.equal(timerArmed, false);
assert.match(notices().pop(), /could not start\. Tap Stems to analyze/);
// Engine's own state is now "no Stems": the next tap is the stock path.
assert.equal(scReRoute(row(0), false), false);
// The track was loaded on a deck between removal and render: no render, same message.
renderThrows = false; log.length = 0; prompts.length = 0;
scReRoute(row(3), false); asks()[0].cb(Prompt.AcceptRole);
decks[1].loaded = true; decks[1].uri = 'file:///media/USB/Music/Song.flac';
scReRemoved([42]);
assert.deepEqual(log, [['remove', '42']]);
assert.match(notices().pop(), /could not start/);
// A removal call that throws ends the flow at once.
idle(); log.length = 0; prompts.length = 0; removeThrows = true;
scReRoute(row(3), false); asks()[0].cb(Prompt.AcceptRole);
assert.equal(scReFlow, null); assert.equal(timerArmed, false);
assert.match(notices().pop(), /did not finish/);
""")

    def test_second_tap_while_a_flow_runs_is_refused(self):
        self.js(r"""
scReRoute(row(3), false); asks()[0].cb(Prompt.AcceptRole);
prompts.length = 0;
assert.equal(scReRoute(row(3, {modelData: {trackId: 43, stems: 3}}), false), true);
assert.equal(asks().length, 0);
assert.match(notices()[0], /already running/);
assert.deepEqual(log, [['remove', '42']]);
// A removal naming only the other track does not finish this one.
scReRemoved([43]);
assert.deepEqual(log, [['remove', '42']]);
assert.deepEqual(scReFlow, {uid: '42', warned: false});
""")

    def test_missing_native_api_is_refused_not_ignored(self):
        self.js(r"""
delete queue.removeStemsFromDrive;
assert.equal(scReRoute(row(3), false), true);
assert.equal(asks().length, 0);
assert.match(notices()[0], /not available/);
""")

    def test_every_new_string_is_translated_in_all_languages(self):
        keys = set(re.findall(r'scT\("([^"]+)"\)', "\n".join(extract_fn(bp.SERVICES_MAIN, f) for f in FUNCS)))
        keys |= set(re.findall(r'scReNotice\("([^"]+)"\)', bp.SERVICES_MAIN))
        keys |= set(re.findall(r'(?:p\.message = scT)\("([^"]+)"\)', bp.SERVICES_MAIN))
        self.assertGreaterEqual(len(keys), 9, keys)
        rows = {}
        for line in (REPO / "tools/ui-mod/i18n.tsv").read_text(encoding="utf-8").splitlines():
            parts = line.split("\t")
            if line and not line.startswith("#"):
                rows[parts[0]] = parts[1:]
        for k in keys | {"Analyze Again?", "Analyze Again"}:
            self.assertIn(k, rows, f"i18n.tsv misses {k!r}")
            self.assertEqual(len(rows[k]), 3, k)
            for lang, v in zip(("zh-Hans", "zh-Hant", "es"), rows[k]):
                self.assertTrue(v.strip() and (v != k or k == "Stems"), f"{k!r} untranslated in {lang}")

    def test_swipe_edit_wraps_only_the_stems_answer(self):
        src = BUILD_PACKS.read_text(encoding="utf-8")
        self.assertIn("const scReAsked = !scStemmed && !!root.scReRoute && !!root.scReRoute(row, false)", src)
        self.assertEqual(src.count("root.scReRoute(row, false)"), 1)  # the one swipe call site
        self.assertNotIn("EngineXManageStems", src)  # lane D's manager prompt is not part of this


@unittest.skipUnless(shutil.which("node"), "Node is required")
class StemsReanalyzeBuiltQmlTest(unittest.TestCase):
    def test_built_swipe_commit_keeps_the_stock_path_for_unanalyzed_tracks(self):
        if not QRC_540.is_dir():
            self.skipTest(f"{QRC_540} not found")
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "packs"
            built = subprocess.run([sys.executable, "-I", str(BUILD_PACKS), "--qrc", str(QRC_540), "--out", str(out)],
                                   capture_output=True, text=True)
            self.assertEqual(built.returncode, 0, built.stderr[-2000:])
            for side in ("Left", "Right"):
                qml = (out / "en/Skins/Embedded/Views/BrowseView/Components/Components" / f"Swipe{side}Item.qml").read_text(encoding="utf-8")
                self.assertIn("root.scReRoute(row, false)", qml)
            qml = (out / "en/Skins/Embedded/Views/BrowseView/Components/Components/SwipeLeftItem.qml").read_text(encoding="utf-8")
            commit = qml.split("onCommit: (actionIndex, viaButton) => {", 1)[1].split("swipedLeft(", 1)[0]
            body = r"""
const trackList = {pCurrentIndex: {translator: {unnormalized: -1}}};
let scStemBusy = false, textCommitValid = '';
const scDeck = 0;
const leftActions = [{display: {label: 'Prepare', commitMessage: 'p'}, trigger: i => log.push(['stock', i])}];
const actionCommitMessages = ['p', 'Stems'];
const streamCalls = [];
root.scStemStream = id => { streamCalls.push(id); return false; };
root.scReRoute = (r, base) => scReRoute(r, base);
Planck.librarianController.stemsQueueManager = queue;
function tap(row) { %s }
// Not analyzed: Engine's own render for the track, no prompt, no removal (byte-for-byte the stock calls).
const actionIndex = 1;
tap(row(0));
assert.deepEqual(streamCalls, [42]);
assert.deepEqual(log, [['render', '42']]);
assert.equal(prompts.length, 0);
// Analyzed: no render, no removal until confirmed; a prompt is shown.
log.length = 0; streamCalls.length = 0;
tap(row(3));
assert.deepEqual(log, []);
assert.equal(asks().length, 1);
asks()[0].cb(Prompt.AcceptRole);
assert.deepEqual(log, [['remove', '42']]);
""" % commit
            res = run_node(body)
            self.assertEqual(res.returncode, 0, (res.stderr or res.stdout)[-3000:])


if __name__ == "__main__":
    unittest.main()
