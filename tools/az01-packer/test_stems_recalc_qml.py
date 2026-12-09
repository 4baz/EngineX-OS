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
sys.path.insert(0, str(REPO / "tools/az01-packer"))
import build_packs as bp
import legacy_names as legacy

BUILD_PACKS = REPO / "tools/ui-mod/build_packs.py"
QRC_540 = Path(os.environ.get("ENGINEX_QRC", str(Path(legacy.LAB) / "5.4.0/qrc")))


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
                        self.assertIn("scStemIsRemoveAction(", swipe_qml)
                self.assertIn("!/remove|delete|", swipe_qml)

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
            "scStemAnyDeckPlaying",
            "scStemIsRemoveAction",
            "scStemMapsTo",
            "scStemResolveUniversalId",
            "scStemAckCommand",
            "scStemPostVerify",
            "scStemPlayingDeckFor",
            "scStemShowPlayingBlocked",
            "scStemExtractMeta",
            "scStemHandleRemoved",
            "scStemRenderJob",
            "scStemCheckRendered",
            "scStemFlushFallback",
            "scStemGatewayDelete",
            "scStemExecuteAction",
            "scStemDeleteNow",
            "scStemRecalculateNow",
            "scStemOpenManagePrompt",
            "scStemPromptManage",
            "scStemOnExisting",
            "scStemOnDeckIcon",
            "scStemHasCmdJob",
            "scStemStartCommand",
            "scStemOnCommands",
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
let nextDeleteStatuses = [];
let queueCalls = [];
let ackStatus = 200;
let lookupRaw = null; // null: the default lookup that matches the asked id
let fakeNow = 1700000000000;
Date.now = () => fakeNow;
const Qt = { callLater: fn => fn() };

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
        } else if (this.url.includes('/stems/commands/ack')) {
            this.status = ackStatus;
            this.responseText = '{}';
            if (ackStatus === 200) {
                const ids = JSON.parse(body).ids;
                nextCommandsResp = {commands: nextCommandsResp.commands.filter(c => !ids.includes(c.id))};
            }
        } else if (this.url.includes('/v1/enginex/stems/delete') && nextDeleteStatuses.length) {
            const nxt = nextDeleteStatuses.shift();
            this.status = nxt.status;
            this.responseText = JSON.stringify(nxt.body);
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
            getTrackUrisFromUniversalIds: ids => lookupRaw !== null ? (typeof lookupRaw === 'function' ? lookupRaw(ids) : lookupRaw) : 'file:///media/USB/Music/Song.flac?databaseUuid=uuid-usb-1&trackId=' + ids[0],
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
const scStemRetryTimer = {running: false, restarts: 0, restart() { this.running = true; this.restarts++; }, stop() { this.running = false; }};
let renderThrows = false;
const scStemQueue = {
    totalRenderStemsQueueCount: 0,
    renderStemsQueueCount: 0,
    removeStemsFromDrive: id => queueCalls.push(['remove', id]),
    startRenderTracks: id => { if (renderThrows) throw new Error('boom'); queueCalls.push(['render', id]); },
    continueStemsFileRemoval: ok => queueCalls.push(['continueRemoval', ok]),
};

var scStemActiveIdents = [];
var scStemRecalcPending = {};
var scStemDraining = false;
var scStemVerifySent = {};
var scStemUnacked = {};
var scStemBackoff = {};
var scStemRetryJob = null;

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
    scStemTargetLabel, scStemAnyDeckPlaying, scStemIsRemoveAction, scStemMapsTo, scStemResolveUniversalId,
    scStemAckCommand, scStemPostVerify, scStemPlayingDeckFor, scStemShowPlayingBlocked, scStemExtractMeta,
    scStemHandleRemoved, scStemRenderJob, scStemCheckRendered, scStemFlushFallback, scStemGatewayDelete, scStemExecuteAction,
    scStemDeleteNow, scStemRecalculateNow, scStemOpenManagePrompt, scStemPromptManage,
    scStemOnExisting, scStemOnDeckIcon, scStemHasCmdJob, scStemStartCommand, scStemOnCommands, scStemDrainCommands, scParseSettingsConf,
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

// 9. Command queue: verify before unlink, serial run while idle, ACK only after Engine queued the render.
const acksOf = () => xhrLog.filter(x => x.url.includes('/commands/ack')).map(x => JSON.parse(x.body).ids[0]);
const verifiesOf = () => xhrLog.filter(x => x.url.includes('/commands/verify')).map(x => JSON.parse(x.body));
const resetQ = () => {
    queueCalls = []; xhrLog = []; ackStatus = 200; lookupRaw = null; renderThrows = false;
    for (const k of Object.keys(scStemRecalcPending)) delete scStemRecalcPending[k];
    for (const o of [scStemVerifySent, scStemUnacked, scStemBackoff]) for (const k of Object.keys(o)) delete o[k];
    scStemQueue.totalRenderStemsQueueCount = 0; scStemQueue.renderStemsQueueCount = 0;
    playStates = {1: false, 2: false, 3: false, 4: false};
    fakeNow += 1000000;
};
const rc = (id, extra = {}) => Object.assign({id, action: 'recalculate', phase: 'ready', trackId: 55, universalId: '55', databaseUuid: 'uuid-usb-1', trackPath: '/media/USB/Music/A.flac', title: 'A', artist: 'Art'}, extra);
const feed = cmds => { nextCommandsResp = {commands: cmds}; scStemDrainCommands(); };

// 9a. Four-deck coverage: deck 3 playing while decks 1/2 idle (the unit reports a two-deck list).
resetQ(); playStates[3] = true;
feed([rc('c1')]);
assert.deepEqual(queueCalls, [], 'drain must stay idle while deck 3 plays');
assert.equal(scStemAnyDeckPlaying(), 3);
// The verify step is a read-only lookup and is not held back by playback.
feed([rc('ci', {phase: 'intent', universalId: ''})]);
assert.deepEqual(verifiesOf(), [{id: 'ci', ok: true, universalId: '55'}]);
playStates[3] = false;

// 9b. Verification: only a lookup that names the same library AND local track maps.
for (const [label, raw] of [
    ['other library', 'f?databaseUuid=uuid-other&trackId=55'],
    ['other track', 'f?databaseUuid=uuid-usb-1&trackId=56'],
    ['no uuid', 'f?trackId=55'],
    ['empty lookup', ''],
]) {
    resetQ(); lookupRaw = raw;
    feed([rc('cv', {phase: 'intent', universalId: ''})]);
    assert.deepEqual(verifiesOf(), [{id: 'cv', ok: false, universalId: ''}], label);
}
resetQ(); lookupRaw = () => { throw new Error('lookup failed'); };
feed([rc('cv', {phase: 'intent', universalId: ''})]);
assert.deepEqual(verifiesOf(), [{id: 'cv', ok: false, universalId: ''}], 'a throwing lookup');
resetQ();
feed([rc('cv', {phase: 'intent', universalId: ''})]);
feed([rc('cv', {phase: 'intent', universalId: ''})]);
assert.equal(verifiesOf().length, 1, 'a verify is not re-sent within 10 s');
assert.deepEqual(queueCalls, [], 'an intent command touches nothing in Engine');

// 9c. Missing, empty or unrelated removal answers complete nothing; timers only retry; ACK needs Engine's queue.
resetQ();
feed([rc('c1')]);
assert.deepEqual(queueCalls, [['remove', '55']]);
scStemHandleRemoved(undefined);
scStemHandleRemoved([]);
scStemHandleRemoved([99]);
assert.deepEqual(queueCalls, [['remove', '55']]);
assert.deepEqual(acksOf(), []);
fakeNow += 3000;
scStemFlushFallback();   // retry timer: attempts the render, never completes it
assert.deepEqual(queueCalls, [['remove', '55'], ['render', '55']]);
assert.deepEqual(acksOf(), [], 'the timer must not acknowledge');
scStemQueue.totalRenderStemsQueueCount = 1;   // Engine queued it
scStemCheckRendered();
assert.deepEqual(acksOf(), ['c1']);

// 9d. A render Engine never queued is released after a while and retried later, still unacknowledged.
resetQ();
feed([rc('c1')]);
scStemHandleRemoved([55]);
assert.deepEqual(queueCalls, [['remove', '55'], ['render', '55']]);
fakeNow += 11000;
scStemFlushFallback();
assert.equal(scStemHasCmdJob(), false);
assert.deepEqual(acksOf(), []);
feed([rc('c1')]);
assert.deepEqual(queueCalls, [['remove', '55'], ['render', '55']], 'backoff: not retried at once');
fakeNow += 31000;
feed([rc('c1')]);
assert.deepEqual(queueCalls.slice(2), [['remove', '55']], 'retried after the backoff');

// 9e. An enqueue signal naming the track confirms it.
resetQ();
feed([rc('c1')]);
scStemHandleRemoved([55]);
scStemNoteQueued('/data/Engine Library/55 uuid-usb-1.stems');
assert.deepEqual(acksOf(), ['c1']);

// 9f. Playback starts after the removal: the job keeps a ready-to-render state, no ACK, no render.
resetQ();
feed([rc('c1')]);
playStates[2] = true;
scStemHandleRemoved([55]);
assert.deepEqual(queueCalls, [['remove', '55']]);
assert.deepEqual(acksOf(), []);
assert.equal(scStemRecalcPending['55'].state, 'render-ready');
feed([rc('c1')]);
assert.deepEqual(queueCalls, [['remove', '55']], 'still playing: still waiting');
playStates[2] = false;
feed([rc('c1')]);
assert.deepEqual(queueCalls, [['remove', '55'], ['render', '55']]);
scStemQueue.renderStemsQueueCount = 1;
scStemCheckRendered();
assert.deepEqual(acksOf(), ['c1']);

// 9g. A native call that throws leaves the command pending.
resetQ(); renderThrows = true;
feed([rc('c1')]);
scStemHandleRemoved([55]);
assert.deepEqual(acksOf(), []);
assert.equal(scStemRecalcPending['55'].state, 'render-ready');

// 9h. A lost ACK: the render is confirmed, the ACK fails, and the next poll only re-sends the ACK.
resetQ(); ackStatus = 500;
feed([rc('c1')]);
scStemHandleRemoved([55]);
scStemQueue.totalRenderStemsQueueCount = 1;
scStemCheckRendered();
assert.deepEqual(acksOf(), ['c1']);
assert.equal(scStemUnacked['c1'], true);
queueCalls = [];
feed([rc('c1')]);
assert.deepEqual(queueCalls, [], 'no second render for an already rendered command');
assert.deepEqual(acksOf(), ['c1', 'c1']);
ackStatus = 200;
feed([rc('c1')]);
assert.equal(scStemUnacked['c1'], undefined, 'a 200 clears the outstanding ACK');

// 9i. The stored universal ID must still map (a swapped stick): the command stays pending, nothing is touched.
resetQ(); lookupRaw = 'f?databaseUuid=uuid-swapped&trackId=55';
feed([rc('c1')]);
assert.deepEqual(queueCalls, []);
assert.deepEqual(acksOf(), []);

// 9j. Delete hints: dropped from Engine's cache once confirmed; an unmappable hint has nothing to drop.
resetQ();
feed([rc('h1', {action: 'delete'})]);
assert.deepEqual(queueCalls, [['remove', '55']]);
assert.deepEqual(acksOf(), []);
scStemHandleRemoved([55]);
assert.deepEqual(queueCalls, [['remove', '55']], 'a delete hint never renders');
assert.deepEqual(acksOf(), ['h1']);
resetQ(); lookupRaw = 'f?databaseUuid=uuid-other&trackId=55';
feed([rc('h2', {action: 'delete'})]);
assert.deepEqual(queueCalls, []);
assert.deepEqual(acksOf(), ['h2']);

// 9k. A UI-started job is not completed by an empty answer either.
resetQ();
scStemRecalcPending['42'] = {uid: '42', recalc: true, meta: {}, at: fakeNow};
scStemHandleRemoved([]);
assert.deepEqual(queueCalls, []);
assert.ok(scStemRecalcPending['42']);

// 10. P2-10: Gateway 409 open-FD schedules retry when deck is idle; 409 playing blocks immediately
prompts = []; queueCalls = []; scStemRetryTimer.restarts = 0; root.scStemRetryJob = null;
nextDeleteStatuses = [
    {status: 409, body: {error: 'stem file is currently open in Engine', reason: 'open'}},
    {status: 200, body: {ok: true, internalTrackId: 77}},
];
scStemGatewayDelete({absPath: '/media/USB/Music/Song.flac', localTrackId: 42, dbUuid: 'uuid-usb-1'}, true, '42', 0);
assert.equal(prompts.length, 0, 'open-FD 409 on idle deck should retry instead of showing playing prompt');
assert.equal(scStemRetryTimer.restarts, 1);
assert.ok(root.scStemRetryJob && root.scStemRetryJob.attempt === 1);
// Trigger retry -> gets 200 and starts render!
const retryJob = root.scStemRetryJob;
root.scStemRetryJob = null;
scStemGatewayDelete(retryJob.meta, retryJob.recalc, retryJob.fallbackUid, retryJob.attempt);
assert.deepEqual(queueCalls, [['render', '42']]);

// Genuinely playing 409 shows prompt immediately without retry
prompts = []; scStemRetryTimer.restarts = 0;
nextDeleteStatuses = [{status: 409, body: {error: 'track is currently playing on a deck', reason: 'playing'}}];
scStemGatewayDelete({absPath: '/media/USB/Music/Song.flac', localTrackId: 42, dbUuid: 'uuid-usb-1'}, true, '42', 0);
assert.equal(scStemRetryTimer.restarts, 0);
assert.equal(prompts.length, 1);
assert.equal(prompts[0].cfg.id, 'EngineXStemsPlayingBlocked');

// 11. P2-10: Multilingual & red-color Remove Stems detection
assert.equal(scStemIsRemoveAction({display: {label: 'Remove Stems', color: '#2ee6d6'}}), true);
assert.equal(scStemIsRemoveAction({display: {label: '删除 Stems', color: '#2ee6d6'}}), true);
assert.equal(scStemIsRemoveAction({display: {label: 'Eliminar Stems', color: '#2ee6d6'}}), true);
assert.equal(scStemIsRemoveAction({display: {label: 'Stems', color: '#d93025'}}), true);
assert.equal(scStemIsRemoveAction({display: {label: 'Stems', color: '#2ee6d6'}}), false);
"""
        res = subprocess.run(["node", "-e", harness], capture_output=True, text=True)
        self.assertEqual(res.returncode, 0, res.stderr)

    @unittest.skipUnless(shutil.which("node"), "Node is required")
    def test_command_job_is_never_completed_by_an_empty_answer_or_a_timer(self):
        # P1.3. Uses only helpers that exist on the round-2 tip too, so the same
        # test shows the fail-before behavior there.
        names = ["scStemPostEvent", "scStemAnyDeckPlaying", "scStemAckCommand", "scStemHandleRemoved", "scStemFlushFallback", "scStemRenderJob", "scStemCheckRendered"]
        parts = []
        for n in names:
            try:
                parts.append(extract_fn(bp.SERVICES_MAIN, n))
            except AssertionError:
                pass
        extracted = "\n".join(parts)
        harness = extracted + r"""
const assert = require('node:assert/strict');
let calls = [], acks = [], now = 1700000000000;
Date.now = () => now;
const Qt = {callLater: fn => { if (fn) fn(); }};
class XMLHttpRequest {
    open(m, u) { this.url = u; }
    setRequestHeader() {}
    send(b) { if (this.url.includes('/commands/ack')) acks.push(JSON.parse(b).ids[0]); this.readyState = 4; this.status = 200; if (this.onreadystatechange) this.onreadystatechange(); }
}
const Planck = {getProperty: () => ({translator: {state: false, string: ''}})};
const scStemQueue = {totalRenderStemsQueueCount: 0, renderStemsQueueCount: 0, startRenderTracks: id => calls.push(['render', id]), removeStemsFromDrive: id => calls.push(['remove', id])};
const scStemRecalcFallback = {restart() {}, stop() {}};
var scStemRecalcPending = {}, scStemActiveIdents = [], scStemUnacked = {}, scStemBackoff = {};
const root = {scStemQueue, scStemRecalcPending, scDeckList: () => [1, 2]};
for (const f of [scStemPostEvent, scStemAnyDeckPlaying, scStemAckCommand, scStemHandleRemoved, scStemFlushFallback,
                 typeof scStemRenderJob === 'function' ? scStemRenderJob : null, typeof scStemCheckRendered === 'function' ? scStemCheckRendered : null]) if (f) root[f.name] = f;
const job = () => ({uid: '55', recalc: true, fromCmd: true, cmdId: 'c1', state: 'removing', meta: {}, at: now});

// An empty or missing removal answer must not finish pending command jobs.
scStemRecalcPending['55'] = job();
scStemHandleRemoved([]);
scStemHandleRemoved(undefined);
assert.deepEqual(calls, [], 'an empty tracksRemoved answer started a render');
assert.deepEqual(acks, [], 'an empty tracksRemoved answer acknowledged a command');
assert.ok(scStemRecalcPending['55'], 'the job was dropped');

// The retry timer may attempt the render but must never acknowledge it.
now += 3000;
scStemFlushFallback();
assert.deepEqual(acks, [], 'the timer acknowledged a command that Engine never confirmed');
"""
        chk = subprocess.run(["node", "--check"], input=harness, capture_output=True, text=True)
        self.assertEqual(chk.returncode, 0, chk.stderr)
        res = subprocess.run(["node", "-e", harness], capture_output=True, text=True)
        self.assertEqual(res.returncode, 0, res.stderr)


if __name__ == "__main__":
    unittest.main()
