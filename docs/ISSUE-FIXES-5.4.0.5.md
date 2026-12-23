# EngineX OS 5.4.0.5 Release and Issue Fix Record

- **Published**: not published yet.
- **Release tag in the manifest**: `v5.4.0.5` (new version; `newerVersion` sees `5.4.0.5` as newer than `5.4.0.4` and every `v5.4.0.4-rN`).
- **Scope**: `v5.4.0.4-r5` → `v5.4.0.5`. For decks on an earlier 5.4.0.4 build it also carries every r2 to r5 change (see `docs/ISSUE-FIXES-5.4.0.4.md`).
- **Build commit**: pending.
- **Rollback point**: tag `v5.4.0.4-r5` (`955aa9e09a8ce10644e9eb13054474c4fa839416`).
- **Artifacts**: 20 release artifacts (`16 *-Update.img` [8 Gen-1 + 8 Gen-2] + `4 EngineX-Installer-5.4.0.5-*`), plus `RELEASE-TAG.txt`, `SHA256SUMS.txt` and `SHA256SUMS.txt.sig` (23 files).
- **Signature**: pending.

---

## 1. Change & Issue Fix Summary (`v5.4.0.4-r5` → `v5.4.0.5`)

The user-visible text is in the GitHub Release notes for `v5.4.0.5`. Row numbers refer to the integrated regression checklist.

| Topic / Issue | Scope | Regression row | Commit | Real-deck status |
| --- | --- | --- | --- | --- |
| **#333, #506 PRIME 4 / PRIME 4+ CH3: the raised level only while the mixer hardware is known to need it** | `mixer_inputs.h`, `engine_ui_hook.c` | 1019 | `977cb4bc5`, `1fa5e0752`, `8eb7d0f40`, `9b6da5d7d` | levels while CH3 comes and goes on a unit |
| **#333, #506 Zone on: Deck 4 stays on the Zone output, CH3 waits** | `mixer_inputs.h`, DVS status (`pkg/webui`, `tools/dvs`) | 1020 | `665b1a9e0` (real-Engine case `61546b28d`) | Zone and master sockets of a PRIME 4 / PRIME 4+ |
| **#333, #64 Auto-Gain rests while DVS uses CH3** | `mixer_inputs.h`, `engine_ui_hook.c` | 1021 | `2430eb54c` | the sound with Auto-Gain on |
| **#333, #506 A deck playing from its record goes on when DVS is switched for another deck** | `mixer_inputs.h`, `engine_ui_hook.c` | 1022 | `724ec0ebf` (real-Engine case `02fae62c2`) | two turntables: Deck 4 keeps its place |
| **#333 The light of the chosen effect survives DVS going off** | `engine_ui_hook.c` | 1023 | `b7182028b` | the button light on the unit |
| **#333, #506 The Web Console and the journal say why CH3 is not used** | `engine_ui_hook.c`, `pkg/webui`, `tools/dvs` | 1024 | `17816d219`, `b332436d0` | nothing beyond the text on a unit |
| **#513, #511 An EQ knob on Stems leaves the pad's echo** | `engine_ui_hook.c` (32-bit mixers) | 1025 | `f6f99b665`; at a load `616114591`; counted in what was heard `0dd84b503`; a slow turn stays a fade `5e8b4b91f` | the echo by ear with real knobs |
| **#513 An EQ knob takes its part out in time on slow storage too** | `engine_ui_hook.c` (32-bit mixers) | 1039 | `5e8b4b91f`, `20e9e2834` | slow real storage |
| **#513 No deck is used while Engine quits** (never seen on a deck) | `engine_ui_hook.c` | 1040 | `5e8b4b91f` | none (cannot be provoked) |
| **#513 A Stems pad takes its part out in time on PRIME 4 G2 and SYSTEM ONE** | `engine_ui_hook.c` (64-bit) | 1026 | `a70d15292` | slow real storage; SYSTEM ONE not run |
| **#466 A Mac (APFS) rekordbox drive has its tracks with Always read-only** | `edisksd_hook.c` | 1027 | `99768ab33` | a real Mac drive on a deck |
| **#485 Hot Cue comments are saved on a write-protected rekordbox drive** | `pkg/webui/hotcues.go`, `build_packs.py` | 1028 | `11e50c653` | editing in Track Info on a deck |
| **#475 The start-up film can be switched off** | `pkg/webui`, `bootvid_hook.h`, `splash_anim.py`, `enginex-bootvid.service` | 1029 | `eec73ea24`, `bba793c1c`, `0227ac355`, `1105b761c` | time saved and the still picture on real panels |
| **Tests: Pro DJ Link and DBServer port tests use loopback addresses of their own** | `pkg/webui` tests only | 1030 | `37076db99` | none (tests only) |
| **Tests: the server-close test counts only its own server's goroutines** | `pkg/webui` tests only | 1031 | `37076db99` | none (tests only) |
| **Tests: the SMB copy test waits for the copy instead of a fixed 10 s** | `pkg/webui` tests only | 1032 | `c29a92238` | none (tests only) |
| **Stock fault: a Playlist Bank button with a drive on it leaves the Prepare list** (Engine forum 72007) | `build_packs.py` | 1033 | `404397a7c` | the bank buttons on a deck |
| **Stock fault: a list sorted by Comment shows the comment** (Engine forum 72065) | `build_packs.py` | 1034 | `eb1aa8db2`; first line only `d05f0441e` | readability on a deck screen |
| **#508 Switching off during a Wi-Fi Music Drop upload leaves no half file** | `pkg/webui/drop.go` | 1041 | `ed04f97dd` | none beyond the row's own step |
| **#464 48 kHz straight out on SC5000, SC5000M, SC6000 and SC6000M** (`Output Resampler` → `48 kHz Direct`, off by default) | `src_mode.h`, `engine_ui_hook.c`, `master_limiter.h`, `pkg/webui`, `build_packs.py` | 1035 | `c59b27438`; not copied to other players `349810e0a` | S/PDIF, converters and Computer Mode at 48 kHz |
| **#333, #506 DVS model by model: two turntables on PRIME 4 G2, AUX on SYSTEM ONE, no setting where no turntable is heard** | `dvs_rt.h`, `engine_ui_hook.c`, `pkg/webui`, `build_packs.py` | 1036 | `9513f4ccc`; hint `ed5792461` | turntables on a real PRIME 4 G2 and SYSTEM ONE, and SYSTEM ONE's motor platters meanwhile |
| **#390 Live stream on SC LIVE 2 and the Mixstreams keeps the music while somebody speaks** | `engine_ui_hook.c` | 1037 | `64ded1506` | the stream of a real unit |
| **#530 Release check: a Mod of the registry never hides a line of ours unnoticed** | `test_mods_hide_screens.py` only | 1038 | `bd7b0ebba` | none (tests only) |
| **#499 A whole evening of browsing and loading as a test, and what grows in it** | sandbox tools only (`soak-evening.sh`, `browse_soak.py`, `soak_compare.py`) | none | `ee54b8108` to `99114e98b` | none (tests only) |
| **#381 Hot cue changes are written back also on tracks with a loop or cue past their end** | `pkg/enginedb/display.go` | 1042 | `2bac040d2` | the change seen in rekordbox |
| **#333 DVS rows only for decks with a turntable input (SC LIVE 4, SYSTEM ONE: Deck 1)** | `pkg/webui`, `build_packs.py` | 1043 | `87773fd1a` | the rows on the units |
| **#49 A hot cue on a streamed track no longer reloads it on the linked player** | `pkg/webui/shadow_analysis.go` | 1044 | `3d163b2fb` | two linked players with streaming |
| **SoundCloud, Beatport and Spotify logins survive a cancelled renewal** | `pkg/providers` | 1045 | `189674f9f` | an evening on a slow line |
| **#413 Second mode of a pad mode button on PRIME 4 G2 and SYSTEM ONE beside a reassigned one** | `build_packs.py` | 1046 | `442500d3c` | the buttons on the units |
| **A load goes on after a short loss of the network or a busy server** | `pkg/deemixclient`, `pkg/providers`, `pkg/webui/jobs.go` | 1047 | `31b350f41`; after a second reading `6dee7ac17` | a real access point change |
| **The Web Console is silent while hidden** | `pkg/webui/index.html` | 1048 | `b7f5563b9` | none |
| **#413 SYSTEM ONE pad displays in Beat Jump mode** | `build_packs.py` | 1049 | `38d017296` | the pad displays |
| **#52 Fader FX starts off on PRIME 4 G2 and SYSTEM ONE** | `build_packs.py`, `pkg/webui` | 1050 | `d747c9d3c` | the button lights |
| **The lit pad mode button leaves the Beat Jump bank to its own mode** | `build_packs.py` | 1051 | `cd692f22f` | the pad mode buttons |
| **A streaming search that got no answer says so** | `pkg/webui/tidal_gateway.go` | 1052 | `2de8d2520` | a search on a slow line |
| **#508 A finger on the track list is browsing too** | `build_packs.py` | 1053 | `e815287f9` | flinging a long list during a loudness run |
| **ALAC tracks on rekordbox sticks use rekordbox's own large waveform, not calculated again at each load** | `pkg/compat` | 1054 | `786c5b325` | an ALAC track on a unit |
| **A song analysed again draws its small waveform once, not a thousand times** | `engine_ui_hook.c` | 1055 | `fb3ba2967` | loading songs with an older analysis |
| **A track of the DJ's own TIDAL account shows on the linked player** | `pkg/webui/shadow.go`, `shadow_display.go` | 1056 | `da889d7f3`, `8213db7e7`, `29edb36c6` | two linked players with a real TIDAL account |
| **The names of our own streaming lists follow the language** | `pkg/webui/list_names.go`, `pkg/providers` | 1057 | `e1e462051`, `513ec6a92` | the names on the units |
| **#55 The song a deck waits for is analysed as fast as on the official software** | `engine_ui_hook.c` | 1058 | `e37714d9a`; one watch with the small stack `6b3abd579` | the time of an analysis on a unit under load |
| **#533 The screen shows what the pads do in Beat Jump** | `build_packs.py` | 1059 | `8decd7d54` | the pads and the screen of a Mixstream Pro Go |
| **Swap Loop / Beat Jump and Pitch Bend → Beat Jump work at once** | `build_packs.py` | 1060 | `b05df0a0e` | the knob right after the switch |
| **#305, #438 A streamed row shows its own service, tempo and key on Engine 5.4.0** | `build_packs.py` | 1061 | `6ccb3a31a`, `3567b27e9` | lists with real accounts |
| **A playing deck and the pitch fader cost no more than what is seen** | `build_packs.py` | 1062 | `2f1b72062`, `b6ceab373`, `111777d30` | the feel on a busy unit |
| **#381 A long cue comment stays whole in rekordbox** | `pkg/bridge/writeback.go` | 1063 | `87cbdf6a7` | the comment seen in rekordbox |
| **#336 One busy answer of TIDAL's login server does not end the login** | `pkg/webui/tidal_auth.go` | 1064 | `0215fc1d8`; after a second reading `1ca558780` | an evening on a poor line |
| **The Beat Jump bank's note names SYSTEM ONE's own button** | `build_packs.py`, `i18n.tsv` | 1065 | `f52734364` | the note and the button on a SYSTEM ONE |
| **#321 A write-back that cannot be finished leaves no hidden copies on the stick** | `pkg/bridge/writeback_files.go` | 1066 | `d20da0449` | a full stick on a unit |
| **Invisible files and a server's own folders are not songs and playlists over WebDAV** | `pkg/providers/selfhosted.go` | 1067 | `6f0ffb61a` | a NAS that a Mac has copied songs to |
| **The Stems EQ knobs work after every load** | `build_packs.py` | 1068 | `5e358441c`, `56e3fa17d` | sixteen loads in a row with Stems EQ Mode on |
| **#468 FX Off on Track Load is offered only where a channel has its own effect** | `pkg/webui`, `build_packs.py` | 1069 | `b5e72ee5e` | the row on SYSTEM ONE, none on a PRIME 4 |
| **A load with Track Gain on does not read through the whole library** | `pkg/webui/track_gain.go` | 1070 | `a15746806` | loads from a stick with some ten thousand songs |
| **#536 A tap in the streaming downloads never takes the playing song off a deck** | `build_packs.py` | 1071 | `1c8245978` | a playing deck with Lock Playing Deck on, D1 in the Offline Library |

## 1b. Deferred to the next update

Found while every earlier "not possible" was checked again; none of it is a regression:

- **#113 A USB sound card on the deck** was closed as done, but `enginex-usb-audio route-dac` never carried sound on any unit, and no page offers it any more. The path of the DJM-450 Mod (`usb-4ch-mixer`) could serve any class-compliant sound card; its input would also give the players a way to DVS.
- **#295 AUX and microphones in the PRIME GO's headphones** while they play for the audience: the software gets the finished mix, so our own part could be taken out of it, about 30 ms late. It needs measurements on a real PRIME GO first. Hearing them before the audience does stays impossible.
- **A notice on the deck that a new version exists** (today the deck shows it only on About / Update).

Found by the simulated DJ sets of 2026-12-23, none of it new in this version:

- **Second-generation units start 2 to 4 s later than with the official software**: the official Engine starts first and takes its time to stop. A first version exists and was left out: an Engine that is ended too early may be writing.
- **A rekordbox stick filled to its last megabytes shows no rekordbox tracks**, and **tracks without a beat grid get no hot cues and loops**.
- **Songs of SoundCloud, Beatport, NetEase and the DJ's own server have to be here whole before they play**; a WebDAV server is read one folder deep; the lists saved on the deck are not found again after a restart.
- **DVS: the BPM and speed numbers of the deck do not follow the record** (they show the song's tempo and the pitch fader).
- **The echo of a Stems FX pad outlives a pause of less than half a second** on models with longer sound blocks.
- **A steady track from an older rekordbox stick has a tempo that flickers** by some hundredths of a BPM (the smoothing of row 718 does not run when tracks are read on demand).
- **A Mod that brings a screen file of its own hides our newer lines in it**; tiles of their own for Mods would end that (#534).

---

## 2. Verification & Release Gate Results

### 2.1 Automated suites

| Suite | Result | Notes |
| --- | --- | --- |

### 2.2 Regression checklist walk

Pending; per row in Appendix A.

### 2.3 Upgrade gates (`v5.4.0.4-r5` → `v5.4.0.5`)

| Gate | Model | Result | Notes |
| --- | --- | --- | --- |

### 2.4 Final images and splash

| Check | Result |
| --- | --- |

---

## 3. Release Artifacts SHA-256 (`v5.4.0.5`, 20 Artifacts + `RELEASE-TAG.txt`)

| File | SHA-256 |
| --- | --- |

---

## 4. Physical verification scope

No real unit has run 5.4.0.5. Two turntables on CH3 and CH4 (row 1017) are confirmed on a real PRIME 4 with `v5.4.0.4-r5` (`#506`, 2026-12-23 10:17 UTC). Rows 1 to 1018 and the new rows 1019 to 1071 that need a real deck stay open; what only a unit can show for the new ones is in entries 86 to 94 of the checklist's list of open deck checks. Rows 1030 to 1032 and 1038 are tests only, and row 1040 cannot be provoked on a deck.

## 5. Issues commented or closed

| Issue | Action |
| --- | --- |

## 6. Build-host cleanup

Pending.

---

## Appendix A. Regression checklist walk, per row

| Row | Status | Evidence in this run (final tree) | Notes |
| --- | --- | --- | --- |
