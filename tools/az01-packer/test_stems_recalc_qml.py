import json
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
import build_packs as bp

BUILD_PACKS = REPO / "tools/ui-mod/build_packs.py"
QRC_540 = Path(os.environ.get("ENGINEX_QRC", "/root/build/sc5000-lab/5.4.0/qrc"))


def extract_fn(src: str, name: str) -> str:
    m = re.search(rf"\tfunction {re.escape(name)}\([^\)]*\) \{{", src)
    assert m is not None, f"missing function {name}"
    start = m.start()
    depth = 0
    i = m.end() - 1
    while i < len(src):
        ch = src[i]
        if ch == "{":
            depth += 1
        elif ch == "}":
            depth -= 1
            if depth == 0:
                return src[start : i + 1]
        i += 1
    raise AssertionError(f"unterminated function {name}")


class StemsRecalcAndDeleteQmlTest(unittest.TestCase):
    def test_settings_entry_and_four_language_i18n(self):
        self.assertIn('property string scStemsClickAction: "ask"', bp.SERVICES_MAIN)
        self.assertIn('text: "Stems Click Action"', bp.QUALITY_ENTRY)
        self.assertIn('ids: ["ask", "recalculate", "off"]', bp.QUALITY_ENTRY)
        self.assertIn('values: ["Ask", "Recalculate", "Off"]', bp.QUALITY_ENTRY)

        tsv_lines = (REPO / "tools/ui-mod/i18n.tsv").read_text(encoding="utf-8").splitlines()
        table = {}
        for line in tsv_lines:
            if not line or line.startswith("#"):
                continue
            parts = line.split("\t")
            if len(parts) >= 4:
                table[parts[0]] = parts[1:4]

        for key in (
            "Stems Click Action",
            "Ask",
            "Recalculate",
            "Manage Stems",
            "Delete Stems",
            "Current engine:",
            "Next engine:",
            "Stock / Unknown",
            "Track is currently playing on Deck %1. Pause the deck before recalculating or deleting stems.",
        ):
            self.assertIn(key, table, f"i18n.tsv missing {key!r}")
            for tr in table[key]:
                self.assertTrue(tr.strip(), f"empty translation for {key!r}")

    @unittest.skipUnless(shutil.which("node"), "Node is required")
    def test_built_540_qml_hooks_parse_and_leave_live_stem_pads_untouched(self):
        if not QRC_540.is_dir():
            self.skipTest(f"{QRC_540} not found")
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "packs"
            built = subprocess.run(
                ["python3", str(BUILD_PACKS), "--qrc", str(QRC_540), "--out", str(out)],
                capture_output=True,
                text=True,
            )
            self.assertEqual(built.returncode, 0, built.stderr)

            # 1. Live stem pad muting QML must NEVER be altered with recalculate/delete hooks.
            for pad_rel in (
                "ControlSurfaceModules/ControlSurfaceModules/StemsOverrides.qml",
                "ControlSurfaceModules/ControlSurfaceModules/StemsLevel.qml",
                "ControlSurfaceModules/ControlSurfaceModules/ActionPads.qml",
            ):
                p = out / "en" / pad_rel
                if p.exists():
                    txt = p.read_text(encoding="utf-8")
                    self.assertNotIn("scStemOnExisting", txt, pad_rel)
                    self.assertNotIn("removeStemsFromDrive", txt, pad_rel)
                    self.assertNotIn("EngineXManageStems", txt, pad_rel)

            # 2. Verify StemsIcon, ArtistSong Deck_StemsIcon, and SwipeLeft/SwipeRight hooks across all 4 languages.
            for lang in bp.LANGUAGES:
                with self.subTest(lang=lang):
                    views = out / lang / "Skins/Embedded/Views"
                    icon_qml = (views / "BrowseView/Components/Components/StemsIcon.qml").read_text(encoding="utf-8")
                    self.assertIn('objectName: "EngineX_StemsIconTap"', icon_qml)
                    self.assertIn("root.scStemOnExisting(row)", icon_qml)
                    self.assertIn('root.scStemsClickAction !== "off"', icon_qml)

                    deck_as = (out / lang / "Skins/EngineOS/UI/CompositeControls/Deck/DeckItem/ArtistSong.qml").read_text(encoding="utf-8")
                    self.assertIn('objectName: "EngineX_DeckStemsIconTap"', deck_as)
                    self.assertIn("root.scStemOnDeckIcon(artistSong.deckIndex, artistSong.songName, artistSong.artistName)", deck_as)
                    self.assertIn("artistSong.scLastStemTap", deck_as)

                    for side in ("Left", "Right"):
                        swipe_qml = (views / f"BrowseView/Components/Components/Swipe{side}Item.qml").read_text(encoding="utf-8")
                        self.assertIn("root.scStemOnExisting(row)", swipe_qml)
                        self.assertIn("!/remove/i.test(", swipe_qml)

            # 3. Verify SwipeLeftItem onCommit runtime behavior in Node on real built 5.4.0 QML:
            #    - unstemmed row (stems: 0) -> startRenderTracks
            #    - stemmed row (stems: 3) -> root.scStemOnExisting(row) (never silently no-op startRenderTracks)
            #    - stock "Remove Stems" action -> falls through to stock trigger()
            swipe_qml = (out / "en/Skins/Embedded/Views/BrowseView/Components/Components/SwipeLeftItem.qml").read_text(encoding="utf-8")
            commit = swipe_qml.split("onCommit: (actionIndex, viaButton) => {", 1)[1].split("swipedLeft(", 1)[0]
            swipe_script = f"""
const assert = require('node:assert/strict');
function runCase({{stemsState, stockLabels, actionIndex, onExistingRet = true}}) {{
    const calls = [];
    let scStemBusy = false;
    let textCommitValid = '';
    const scDeck = 0;
    const row = {{index: 5, stemState: stemsState, modelData: {{trackId: 42, stems: stemsState}}, isStreamingTrack: false, streamingProviderName: ''}};
    const trackList = {{pCurrentIndex: {{translator: {{unnormalized: -1}}}}}};
    const leftActions = stockLabels.map((label, i) => ({{
        display: {{label, commitMessage: label}},
        trigger: idx => calls.push(['stockTrigger', label, idx]),
    }}));
    const actionCommitMessages = [...stockLabels, 'Stems'];
    const root = {{
        scStemOnExisting: r => {{ calls.push(['onExisting', r.modelData.trackId]); return onExistingRet; }},
        scStemStream: id => {{ calls.push(['stream', id]); return false; }},
    }};
    const Planck = {{
        librarianController: {{
            stemsQueueManager: {{ startRenderTracks: id => calls.push(['render', id]) }},
            collectionController: {{ getTrackUrisFromUniversalIds: () => 'file:///media/USB/song.mp3?trackId=42' }},
        }},
        getProperty: () => ({{translator: {{state: false}}}}),
    }};
    {commit}
    return {{calls, scStemBusy, textCommitValid}};
}}

// Unstemmed track -> normal render
const r0 = runCase({{stemsState: 0, stockLabels: ['Deck 1', 'Prepare'], actionIndex: 2}});
assert.deepEqual(r0.calls, [['stream', 42], ['render', '42']]);

// Already-stemmed track -> routes to scStemOnExisting, does NOT bypass into startRenderTracks
const r3 = runCase({{stemsState: 3, stockLabels: ['Deck 1', 'Prepare'], actionIndex: 2}});
assert.deepEqual(r3.calls, [['onExisting', 42]]);

// Already-stemmed track while playing -> sets scStemBusy=true
const r3Busy = runCase({{stemsState: 3, stockLabels: ['Deck 1', 'Prepare'], actionIndex: 2, onExistingRet: 'busy'}});
assert.equal(r3Busy.scStemBusy, true);

// Stock "Remove Stems" action -> NOT hijacked by /^stems?$/i; runs stock trigger
const rRem = runCase({{stemsState: 3, stockLabels: ['Deck 1', 'Remove Stems'], actionIndex: 1}});
assert.deepEqual(rRem.calls, [['stockTrigger', 'Remove Stems', 5]]);
"""
            chk = subprocess.run(["node", "--check"], input=swipe_script, capture_output=True, text=True)
            self.assertEqual(chk.returncode, 0, chk.stderr)
            res = subprocess.run(["node", "-e", swipe_script], capture_output=True, text=True)
            self.assertEqual(res.returncode, 0, res.stderr)

    @unittest.skipUnless(shutil.which("node"), "Node is required")
    def test_recalculate_delete_playing_guard_and_command_drain_in_node(self):
        fns = [
            "scStemPostEvent",
            "scStemNotifyCompleted",
            "scStemNoteQueued",
            "scStemNormalizePath",
            "scStemTargetLabel",
            "scStemPlayingDeckFor",
            "scStemShowPlayingBlocked",
            "scStemExtractMeta",
            "scStemHandleRemoved",
            "scStemFlushFallback",
            "scStemGatewayDelete",
            "scStemExecuteAction",
            "scStemDeleteNow",
            "scStemRecalculateNow",
            "scStemOpenManagePrompt",
            "scStemPromptManage",
            "scStemOnExisting",
            "scStemOnDeckIcon",
            "scStemDrainCommands",
            "scParseSettingsConf",
        ]
        extracted = "\n".join(extract_fn(bp.SERVICES_MAIN, fn) for fn in fns)
        # Syntax-check the extracted JS cleanly with `node --check`.
        chk = subprocess.run(["node", "--check"], input=extracted, capture_output=True, text=True)
        self.assertEqual(chk.returncode, 0, chk.stderr)

        harness = extracted + r"""
const assert = require('node:assert/strict');
String.prototype.arg = function(n) { return this.replace('%1', String(n)); };

// Shared mocks
const Prompt = {Info: 1, Warning: 2, Ok: 4, RejectRole: 10, DestructiveRole: 11, AcceptRole: 12};
let playStates = {1: false, 2: false};
let deckUris = {1: 'file:///media/USB/Music/Song.flac', 2: ''};
let prompts = [];
let xhrLog = [];
let nextInfoResp = {found: true, file: {engine: 'hpss', engineLabel: 'On Deck (hpss)', playing: false}};
let nextCommandsResp = {commands: []};
let queueCalls = [];

class XMLHttpRequest {
    open(method, url) { this.method = method; this.url = url; this.readyState = 1; }
    setRequestHeader() {}
    send(body) {
        xhrLog.push({method: this.method, url: this.url, body: body || ''});
        this.readyState = 4;
        if (this.url.includes('/v1/enginex/stems/info')) {
            this.status = 200;
            this.responseText = JSON.stringify(nextInfoResp);
        } else if (this.url.includes('/v1/enginex/stems/commands') && this.method === 'GET') {
            this.status = 200;
            this.responseText = JSON.stringify(nextCommandsResp);
        } else {
            this.status = 200;
            this.responseText = JSON.stringify({ok: true, internalTrackId: 77});
        }
        if (typeof this.onreadystatechange === 'function') this.onreadystatechange();
    }
}

const Planck = {
    getProperty: path => {
        const mp = /^\/Engine\/Deck(\d+)\/PlayState$/.exec(path);
        if (mp) return {translator: {state: !!playStates[+mp[1]]}};
        const mu = /^\/Engine\/Deck(\d+)\/Track\/TrackUri$/.exec(path);
        if (mu) return {translator: {string: deckUris[+mu[1]] || ''}};
        return {translator: {state: false, string: ''}};
    },
    librarianController: {
        collectionController: {
            getTrackUrisFromUniversalIds: ids => 'file:///media/USB/Music/Song.flac?databaseUuid=uuid-usb-1&trackId=' + ids[0],
        },
    },
};

const PlanckGUI = {
    views: {
        prompts: {
            post: cfg => {
                const entry = {cfg, message: '', cb: null, finished: {connect: fn => { entry.cb = fn; }}};
                prompts.push(entry);
                return entry;
            },
        },
    },
};

const scStemRecalcFallback = {running: false, restart() { this.running = true; }, stop() { this.running = false; }};
const scStemQueue = {
    removeStemsFromDrive: id => queueCalls.push(['remove', id]),
    startRenderTracks: id => queueCalls.push(['render', id]),
    continueStemsFileRemoval: ok => queueCalls.push(['continueRemoval', ok]),
};

var scStemActiveIdents = [];
var scStemRecalcPending = {};
var scStemDraining = false;

const noop = () => {};
const root = {
    scIsPlayerBoard: false,
    scStemsTarget: 'lan',
    scStemsClickAction: 'ask',
    scLanStemsInfo: {hostname: 'studio-mac.local', backend: 'htdemucs'},
    scDeckList: () => [1, 2],
    scT: s => s,
    scStemQueue,
    scStemRecalcPending,
    scHintSecondsOf: () => 15,
    scHintSizeOf: () => 1,
    scFxMsApply: noop,
    scPadModeSlotAll: ['Default'],
    scMixstreamFxAll: ['Echo'],
};
// Bind all extracted functions onto root as QML does.
for (const fn of [
    scStemPostEvent, scStemNotifyCompleted, scStemNoteQueued, scStemNormalizePath,
    scStemTargetLabel, scStemPlayingDeckFor, scStemShowPlayingBlocked, scStemExtractMeta,
    scStemHandleRemoved, scStemFlushFallback, scStemGatewayDelete, scStemExecuteAction,
    scStemDeleteNow, scStemRecalculateNow, scStemOpenManagePrompt, scStemPromptManage,
    scStemOnExisting, scStemOnDeckIcon, scStemDrainCommands, scParseSettingsConf,
]) {
    root[fn.name] = fn;
}
function scT(s) { return s; }
const scFxMsApply = () => {};
let scLang = "en", scWave = "denon", scQuality = "flac", scNeteaseMode = "official", scSpotifySource = "auto",
    scMasterLimiter = false, scAutoGain = false, scAIBeatgrid = false, scAutoAnalyze = false, scFourDeck = false,
    scFourDeckRole = "auto", scShadowMode = "auto", scProlinkWaveform = true, scUpfaderEcho = false,
    scTracklistWaveform = true, scCueCountdown = true, scBpmDecimals = 2, scTransitionHints = true,
    scHintSeconds = 15, scHintSize = 1, scSwapLoopOrder = false, scStemsEqMode = false, scHotCueParameterStems = false,
    scBeatJumpPads = false, scPitchBendBeatJump = false, scFineTempoMode = false, scFineTempoRange = 4,
    scDeckBarAction = "slip", scRollHideTriplets = false, scLedBrightness = 100, scUIScale = 100,
    scPioneerFx = "off", scColorFxSlot = "all", scStreamSortRole = "default", scStreamSortOrder = "asc",
    scOmniSource = false, scBrowserDualColumn = false, scSyncGuardPct = 0, scStagelinqTimeout = 5,
    scRestoreBpmOnUnsync = false, scEngineLighting = false, scPlayhead = 0.5, scProlinkShare = false,
    scProlinkExport = false, scRemoteLoad = false, scConsoleLineView = false, scConsoleDecks = false,
    scShareDecks = false, scScope = "deezer", scSources = [];

const sampleRow = {
    absolutePath: '/media/USB/Music/Song.flac',
    modelData: {trackId: 42, stems: 3, title: 'Around the World', artist: 'Daft Punk'},
};

// 1. settings.conf parsing for stems_click_action
scParseSettingsConf('stems_click_action=recalculate\n');
assert.equal(root.scStemsClickAction, 'recalculate');
scParseSettingsConf('stems_click_action=off\n');
assert.equal(root.scStemsClickAction, 'off');
scParseSettingsConf('stems_click_action=invalid\n');
assert.equal(root.scStemsClickAction, 'ask');

root.scStemsTarget = "lan";
// 2. Playing deck safety guard MUST block recalculate & delete
playStates[1] = true;
prompts = []; queueCalls = [];
assert.equal(scStemOnExisting(sampleRow), 'busy');
assert.equal(queueCalls.length, 0);
assert.equal(prompts.length, 1);
assert.equal(prompts[0].cfg.id, 'EngineXStemsPlayingBlocked');
assert.match(prompts[0].message, /Deck 1/);

// 3. Paused track in 'ask' mode: shows current engine + next engine; AcceptRole triggers remove -> tracksRemoved -> render
playStates[1] = false;
prompts = []; queueCalls = []; xhrLog = [];
assert.equal(scStemOnExisting(sampleRow), true);
assert.equal(prompts.length, 1);
assert.equal(prompts[0].cfg.id, 'EngineXManageStems');
assert.match(prompts[0].message, /On Deck \(hpss\)/);
assert.match(prompts[0].message, /LAN Computer \(studio-mac\.local\)/);
assert.equal(prompts[0].cfg.options.length, 3);

// User chooses Recalculate (AcceptRole)
prompts[0].cb(Prompt.AcceptRole);
assert.deepEqual(queueCalls, [['remove', '42']]);
assert.equal(scStemRecalcFallback.running, true);
// Engine completes RemoveStemsJob -> emits tracksRemoved([42])
scStemHandleRemoved([42]);
assert.deepEqual(queueCalls, [['remove', '42'], ['render', '42']]);
assert.equal(scStemRecalcFallback.running, false);
assert.ok(xhrLog.some(x => x.url.includes('/v1/enginex/stems/render-event') && x.body.includes('"removed"')));

// 4. Delete Stems (DestructiveRole) removes WITHOUT re-rendering
prompts = []; queueCalls = [];
scStemOnExisting(sampleRow);
prompts[0].cb(Prompt.DestructiveRole);
assert.deepEqual(queueCalls, [['remove', '42']]);
scStemHandleRemoved([42]);
assert.deepEqual(queueCalls, [['remove', '42']]); // NO render!

// 5. Race guard: if user starts playing while dialog is open, pressing AcceptRole is STILL blocked!
prompts = []; queueCalls = [];
scStemOnExisting(sampleRow);
playStates[1] = true;
prompts[0].cb(Prompt.AcceptRole);
assert.deepEqual(queueCalls, []);
assert.equal(prompts[1].cfg.id, 'EngineXStemsPlayingBlocked');

// 6. Direct 'recalculate' mode skips confirmation dialog when paused, still blocks when playing
playStates[1] = false;
root.scStemsClickAction = 'recalculate';
prompts = []; queueCalls = [];
assert.equal(scStemOnExisting(sampleRow), true);
assert.equal(prompts.length, 0);
assert.deepEqual(queueCalls, [['remove', '42']]);
scStemHandleRemoved([42]);
assert.deepEqual(queueCalls, [['remove', '42'], ['render', '42']]);

// 7. 'off' mode is a no-op
root.scStemsClickAction = 'off';
queueCalls = []; prompts = [];
assert.equal(scStemOnExisting(sampleRow), false);
assert.equal(queueCalls.length, 0);

// 8. Deck header icon tap (scStemOnDeckIcon) blocks when playing, prompts when paused
root.scStemsClickAction = 'ask';
playStates[1] = true;
prompts = [];
assert.equal(scStemOnDeckIcon(1, 'Around the World', 'Daft Punk'), 'busy');
assert.equal(prompts[0].cfg.id, 'EngineXStemsPlayingBlocked');
playStates[1] = false;
prompts = [];
assert.equal(scStemOnDeckIcon(1, 'Around the World', 'Daft Punk'), true);
assert.equal(prompts[0].cfg.id, 'EngineXManageStems');

// 9. WebUI command drain skips playing track and executes idle recalculate + acks
playStates[1] = true;
queueCalls = []; xhrLog = [];
nextCommandsResp = {
    commands: [
        {id: 'cmd-playing', action: 'recalculate', trackId: 42, trackPath: '/media/USB/Music/Song.flac', title: 'Around the World', artist: 'Daft Punk'},
        {id: 'cmd-idle', action: 'recalculate', trackId: 55, trackPath: '/media/USB/Music/Other.flac', title: 'Other', artist: 'Artist'},
    ],
};
scStemDrainCommands();
assert.deepEqual(queueCalls, [['remove', '55'], ['render', '55']]);
const ackCall = xhrLog.find(x => x.url.includes('/v1/enginex/stems/commands/ack'));
assert.ok(ackCall, 'expected ack POST');
assert.deepEqual(JSON.parse(ackCall.body).ids, ['cmd-idle']);
"""
        res = subprocess.run(["node", "-e", harness], capture_output=True, text=True)
        self.assertEqual(res.returncode, 0, res.stderr)


if __name__ == "__main__":
    unittest.main()
