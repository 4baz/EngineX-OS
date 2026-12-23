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

## 1b. Deferred to the next update

Found while every earlier "not possible" was checked again; none of it is a regression:

- **#113 A USB sound card on the deck** was closed as done, but `enginex-usb-audio route-dac` never carried sound on any unit, and no page offers it any more. The path of the DJM-450 Mod (`usb-4ch-mixer`) could serve any class-compliant sound card; its input would also give the players a way to DVS.
- **#295 AUX and microphones in the PRIME GO's headphones** while they play for the audience: the software gets the finished mix, so our own part could be taken out of it, about 30 ms late. It needs measurements on a real PRIME GO first. Hearing them before the audience does stays impossible.
- **A notice on the deck that a new version exists** (today the deck shows it only on About / Update).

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

No real unit has run 5.4.0.5. Two turntables on CH3 and CH4 (row 1017) are confirmed on a real PRIME 4 with `v5.4.0.4-r5` (`#506`, 2026-12-23 10:17 UTC). Rows 1 to 1018 and the new rows 1019 to 1041 that need a real deck stay open; what only a unit can show for the new ones is in entries 86 to 93 of the checklist's list of open deck checks. Rows 1030 to 1032 and 1038 are tests only, and row 1040 cannot be provoked on a deck.

## 5. Issues commented or closed

| Issue | Action |
| --- | --- |

## 6. Build-host cleanup

Pending.

---

## Appendix A. Regression checklist walk, per row

| Row | Status | Evidence in this run (final tree) | Notes |
| --- | --- | --- | --- |
