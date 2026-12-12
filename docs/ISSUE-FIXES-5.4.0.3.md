# EngineX OS 5.4.0.3 Release and Issue Fix Record

> **SKELETON**: every `TBD` and `<...>` placeholder must be filled from the real build and gate runs before the release is published.

- **Date**: `<date of release>` (UTC+7)
- **Tag / Release**: `v5.4.0.3` (new version, no `-rN`), `https://github.com/Cd1s/EngineX-OS/releases/tag/v5.4.0.3`, published as `--latest` after the gates pass
- **Scope**: `v5.4.0.2` → `v5.4.0.3` (build commit `<sha>`, pushed to `origin/main` before the build)
- **Rollback point**: tag `v5.4.0.2` (`f684428c`)
- **Artifacts**: 20 release artifacts (`16 *-Update.img` [8 Gen-1 + 8 Gen-2] + `4 EngineX-Installer-5.4.0.3-*`), plus `RELEASE-TAG.txt`, `SHA256SUMS.txt` and `SHA256SUMS.txt.sig` (23 files total)
- **Signature**: `SHA256SUMS.txt` signed on the build host (`sign-release.sh`) and verified with `enginex-sign --verify --tag v5.4.0.3`: `<result>`
- **Real-deck impact**: the first boot purges the shared Qt/Mesa shader and QML caches (48 MiB cap, then rebuilt on `/data`); `libengine-ui-hook.so` is rebuilt (new hook sites: link TCP keepalive, recording guard, Mesa redirect, `lc6000-usb-hub`, battery brightness); the UI pack gains `.pack.bin` with fallback to loose files; the boot splash shows `5.4.0.3`. New settings start at the stock behaviour (`Analysis Engine` = `Engine`, `Color FX Engine` = `Classic`). Settings, library and music are kept.

---

## 1. Change & Issue Fix Summary (`v5.4.0.2` → `v5.4.0.3`)

The reasons and user-visible text are in `docs/release-notes-5.4.0.3.md`. The row numbers refer to `docs/REGRESSION-CHECKLIST.md` after the 600–648 renumbering of the integration; re-check them against the final tree before publishing. Rows 625–628 repeat rows 617–620 (PQT2, LC6000 hub, BeatGridX runtime, Gen-2 APFS) and must be merged before the release.

| Topic / Issue | Scope | Regression row | Commit | Real-deck status |
| --- | --- | --- | --- | --- |
| **Boot speed Phase 1/2A/2B, `.pack.bin` loader, Mesa/QML cache** | `engine_ui_hook.c`, `build_packs.py`, `rootfs-overlay/` | 610, 611 | `TBD` | `[NO AUTOMATED TEST]` wall-clock saving |
| **Slow FAT32 USB recording hang, Stop/Force Eject/Power Off** | `rootfs-overlay/`, hook, `pkg/` | 609 | `TBD` | pending real deck |
| **#434 rekordbox Pro DJ Link folders, cues, waveforms** | `pkg/prolink`, `pkg/webui` | 602, 603 | `TBD` | not exercised against live rekordbox 7.3 |
| **#442 Deezer Family profiles** | `pkg/providers` | 604 | `TBD` | - |
| **#438 streaming sort and tempo/key** | `pkg/webui` | 601 | `TBD` | pending real deck |
| **#433 roles 3/4, Line In hiding, dual-NIC failover** | `pkg/webui`, `build_packs.py` | 605 | `TBD` | - |
| **#348/#349 OneDrive and Google Drive config** | `pkg/providers`, `pkg/webui` | 600 | `TBD` | - |
| **#342 PX effects on 32-bit DJFx decks** | `tools/ui-mod/` | 606 | `TBD` | pending real deck |
| **#360 Engine Link TCP hardening** | `engine_ui_hook.c` | 607 | `TBD` | pending real deck |
| **#290 Analyze from folder browsing** | `pkg/analyzer`, `pkg/webui`, `Files.qml` | 608 | `TBD` | pending real deck |
| **#448 Hide Roll Triplets restart prompt** | `build_packs.py` | 612 | `TBD` | pending real deck |
| **#447 Sync Guard Tolerance enforced** | `build_packs.py`, `pkg/webui` | 613 | `TBD` | pending real deck |
| **#350 battery-boot brightness** | `engine_ui_hook.c` | 614 | `TBD` | pending real deck |
| **#435 Beatport switch crash** | `build_packs.py` | 615 | `TBD` | pending real deck |
| **#451 Beatport token refresh stall** | `pkg/providers` | 616 | `TBD` | pending real deck |
| **PR #452 Fine Tempo `Shift` chord (Lewinator56)** | `build_packs.py` | (Fine Tempo tests) | `TBD` | pending real deck |
| **PR #441 PQT2 constant-BPM compression** | `pkg/enginedb` | 617 | `TBD` | - |
| **PR #439 installer packaging and migration check (syntrociety)** | `tools/az01-packer`: require a migration function that parses in the selected shell; accept valid multiline layouts | - | `<sha:package installer helper>`, `<sha:validate migration helper syntax>` | packaging check, not a deck update test |
| **#436 LC6000 behind a USB hub** | `engine_ui_hook.c`, `hook_features.h` | 618 | `TBD` | pending real deck |
| **PR #445 BeatGridX** | `pkg/beatgrid`, `cmd/` | 619 | `TBD` | pending real deck |
| **PR #370 Gen-2 32-bit APFS (Mikefluff)** | `tools/az01-packer`, buildhost | 620 | `TBD` | pending real deck; AZ04 unsupported |
| **PR #440 official Engine DJ Stems worker** | `tools/stems`, `internal/stems`, `internal/stemsproc`: brief gaps in worker output no longer trigger local processing; preserve the processor's exit status and count preparation time when reconnecting on the LAN | 621 | `<sha:official Stems worker completion and reconnect>` | host fixtures only; vendor processor and physical deck not tested |
| **NetEase swipe-left Stems and Download** | `internal/stems`, `pkg/providers` | 622 | `TBD` | pending real deck |
| **Shadow copy workers joined on shutdown** | `pkg/webui` | - | `TBD` | - |
| **PR #392 SoundCloud web client ID and database repair warning (Djpd66)** | `pkg/providers`, `pkg/dbhealer`: refresh the public ID after 24 h; the latest-started successful refresh wins, and a failed newer refresh does not erase an older success. A busy checkpoint remains a warning | - | `<sha:SoundCloud client ID age>`, `<sha:SoundCloud refresh order>`, `<sha:dbhealer busy checkpoint warning>` | no live SoundCloud session in the supplied reports |
| **Mod Hub validator parity** | `docs/mods`, `pkg/mods` | - | `TBD` | - |
| **Stems Manager (Web Console) and deck `Analyze Again?` prompt** | `internal/stems`, `pkg/webui`, `build_packs.py`: recheck the loaded track at the warning, distinguish a queued render from a refusal, and name refused requests in the Console language | 630–638; gap 40 | `<sha:Stems recalculation and removal safeguards>`, `<sha:translate Stems refusal reasons>` | real-deck acceptance open (see section 1c) |
| **Boot splash never reuses a stock glyph slot for a different digit (stock 5.4.0 printed `5.4.0.4`)** | `tools/splash/splash_tool.py` | 623 | `TBD` | `TBD` (decode of the three Gen-1 splashes on the final candidate) |
| **Analysis engine choice: Engine (default) or BeatGridX, first-load hand-off, `Analyze Playlist`, every format Engine plays (PR #445, #290)** | `pkg/analyzer` (one analyzer per request, float32 band peaks, overview bins published once, playlist identity and order), `engine_ui_hook.c` (first-load takeover client: split CR/LF reads, one time budget from the track length, stall watchdog, fall back to Engine), `build_packs.py` (`Profile → Library → Analysis Engine`, `Analyze Playlist`), `pkg/webui`, `i18n.tsv`; BeatGridX MP3 decode about 1.1× WAV (was 4×) | 648 (also 608, 619) | `<sha:analysis engine choice and playlist Analyze>`, `<sha:BeatGridX first-load takeover>`, `<sha:BeatGridX MP3 speed>` | sandbox: first-load proof 24/24 with the real Engine on Gen-1 `JP07` and SC LIVE 4; `PRIME 4 G2` / `SYSTEM ONE` static only; real deck pending (first load, audio continuity, waveform and key parity) |
| **Color FX: `Color FX Engine` `Classic` / `New`, twelve recreated processors, nine new styles; `Classic` at the measured render rate with a continuous resonant `Filter` and click-free fast moves** | `tools/ui-mod/colorfx/` (portable processors and conformance suite), `engine_ui_hook.c` (bank handover, 30 ms style crossfade, bounded callback copy), `build_packs.py` (`Profile → Playback → Color FX Engine`), `pkg/webui` (setting, Settings Copy), `i18n.tsv` | 641 (also 501, 539) | `<sha:Color FX New engine>`, `<sha:Color FX Classic round 2>` | RT, Color FX, PX golden and JC11 render pass; real all-in-one listening check pending (44.1, 48 and 96 kHz) |
| **MIXSTREAM PRO family `Reverb` Sweep FX is created again (`NH08`, `NH08S`, `NH10`)** | `engine_ui_hook.c`: one board-gated Engine edit per 32-bit Engine build in the `EDIT_MIXSTREAM_FX` group, exact model plus its own Engine profile, the whole group left stock on any unknown byte; Gen-2 gate expected counts per product | 530 | `<sha:restore Mixstream Filter Reverb construction>`, `<sha:Gen-2 gate counts per product>` | real `Mixstream Pro` / `Pro+` / `Pro Go` listening check pending |
| **#453 SYSTEM ONE settings fit the portrait screen; every EngineX settings page checked at the smallest and largest UI Scale** | `build_packs.py` (the `Layout` view row takes two lines when it does not fit; rows stack their control when it has no room), `tools/az01-packer/doc-shots.sh` and the layout probe | 639, 640; gap 41 | `<sha:Layout view row fits portrait screens>`, `<sha:rows stack when the control has no room>` | real-Engine render matrix `bad=0` (PRIME 4 image at 800×1280 and 1280×800, SC5000, UI Scale 75 % / 110 %, en / zh-Hans / zh-Hant / es); real SYSTEM ONE pending |
| **Player-side Stems: `Analyze Again` / `Delete Stems` in the `Stems` list, `Profile → Library → Stems Processing`, Stems source label** | `build_packs.py`, `pkg/webui` (`/v1/enginex/stems/sources` cached source map, request list), `internal/stems`, `i18n.tsv` | 642–647; gap 42 | `<sha:Stems list actions and source label>`, `<sha:Stems question pins the track>`, `<sha:queue event names this very track>` | tests for the last change set still owed by the lane; real deck pending (SC5000 and PRIME 4 with stemmed tracks) |
| **#336 stalled streaming requests (S24)** | TIDAL requests: 20 s for headers, 45 s overall. First manifest lookup: 50 s. Optional cover: 8 s. Media download: 30 s without progress, not 30 s per track | 629 | `<sha:limit stalled streaming requests>` | no live stalled service or physical deck tested |
| **Gen-2 candidate update checks: SC LIVE 4 and SYSTEM ONE** | `release-gate-gen2.sh`: checks update and restart against each model's image; no change to deck controls | 624 | `<sha:Gen-2 candidate update checks>` | sandbox only; SYSTEM ONE live UI not covered |

---

## 1b. Deferred to 5.4.0.4

- **Stems Click Action setting, provenance map and queue-based Stems Manager (lane D, branch `lane/d-stems-manager`)** was removed from 5.4.0.3 (reverts of the round 2 and round 3 merges). It failed three cross-family reviews, with P1 findings on delete and recalculate safety, and needs real-deck verification before it ships. Its checklist row and Automated Test Gaps entry were dropped; rows 622-624 were renumbered to 621-623.

## 1c. Included in the candidate: simple Stems Manager and `Analyze Again?`

- **What changed**: `Library → Stems Manager` and the deck's `Analyze Again?` prompt work on one track at a time. The deck rechecks the track before accepting the removal warning. A loaded track or an unknown deck state blocks removal; duplicate library IDs and linked library databases stay visible but are not actionable. The Console warns before deleting **or** recalculating Engine DJ Desktop Stems. `Delete` does not start a render. For `Recalculate`, “Stems deleted, analysis started” means Engine queued the render, not that it finished. If Engine does not queue it, the message says the old Stems were deleted and new analysis did not start.
- **Tests**: `pkg/webui/stems_manager_test.go` (listing, exact-identity requests, cross-origin refusal), `tools/az01-packer/test_stems_manager_qml.py` and `test_stems_reanalyze_qml.py` (the deck flow on mocks), and the real-Engine smoke sandbox `stems-reanalyze-sandbox.sh`.
- **Review status**: The two previously English-only refusal reasons (“track not identified” and “already queued”) have messages in English, Simplified Chinese, Traditional Chinese and Spanish. Host tests do not establish how a real deck times its removal warning, identifies the track or signals that removal finished. Acceptance still needs stemmed tracks on SC5000, PRIME 4 and, when available, an AZ04 deck (checklist gap 35).

## 1d. Late lanes in the candidate: what is proven and what is not

- **Analysis engine choice (PR #445, #290)**: Engine stays the default and an explicit `Analyze` with `Engine` selected is answered with Engine's own analysis. The first-load proof (24 checks: BPM, grid, overview, `isAnalyzed`, deck BPM and stored trackData equal to the service's) passes 24 of 24 on Gen-1 `JP07` and SC LIVE 4 with the real Engine; before the fix one check failed on every combination, because trackData band peaks were written as float64 and Engine stores float32. At a deck-class CPU cap (18 % of one core) BeatGridX's final result takes 8.0 s (30.9 s before the incremental overview); uncapped 1.8 s (6.8 s). A stream that stops or exceeds its time budget hands the track back to Engine. One load in about 36 once ended with `bgx-replayed` and `isAnalyzed=0` on an older hook and service and did not recur: the real-deck check watches for it. `PRIME 4 G2` / `SYSTEM ONE`: static checks and the hook installing in the real OfflineAnalyzer only, since that Engine does not start in the sandbox.
- **Color FX**: the twelve processors pass the conformance suite (block-size invariance, reset, rate change, mono and stereo, hostile input, no allocation, lock or I/O), the two-thread handover test under ThreadSanitizer, the RT budget and callback tests, and the PX golden set. `Classic` is the default and is never written to the settings file. Not proven: the sound on a real all-in-one.
- **MIXSTREAM PRO `Reverb` Sweep FX**: proven on the real Engine binaries (edit sites and surrounding bytes pinned; group left stock on one unknown byte; model and profile must match). Expected applied counts: Gen-1 `NH08` 33; Gen-2 `NH08S` / `NH10` 35, `JP21` 36, `JC11S` / `JP11S` / `JP20` 33. Not proven: that the effect is audible on a real unit (the sandbox has no FX audio path).
- **#453**: stock's own Layout row fits 800 px; ours (five views plus `Save View`) was 948 px and widened the whole page. The fix keeps stock's look on landscape at 100 % and below. Not proven: a physical SYSTEM ONE (the render uses the PRIME 4 image's 32-bit Engine at SYSTEM ONE's size).
- **Player-side Stems**: the actions use the same guards as `Analyze Again?` (exact track pinned when the question opens and compared again before removal and before rendering, refused while loaded on any deck, one at a time). Only the queue event that names this very track confirms a render. Not proven: Engine's real queue-name forms and timing on a deck (gap 42).

---

## 2. Verification & Release Gate Results

### 2.1 Automated suites (`<sha>`)
- Go (`-race`, all packages): `TBD`
- Packer suite (`python3 -m unittest discover -s tools/az01-packer`, real 5.4.0 QRC): `TBD`
- `tests/test_rootfs_overlay.sh`: `TBD`
- C hook, DSP and sanitizer tests (`rt_budget`, `rt_callback`, `link_socket`, `battery_brightness`, `lc6000_usb_hub`, `qml_cache`, `recording_usb_guard`, `test_stems_feature` and `test_az04_hook` against the 5.4.0, 5.4.0-sclive4 and 5.4.0-az04 Engines): `TBD`
- Gen-2 `5.4.0` bootstraps (`SCLIVE4`, `PRIME4PLUS` `JC11S`, `PRIME4G2` `AZ04=1`): `TBD`

### 2.2 Regression checklist walk (rows 612–623 and earlier)
Rows `612`–`648` are new in this release: `612` #448, `613` #447, `614` #350, `615` #435, `616` #451, `617` PR #441, `618` #436, `619` BeatGridX runtime, `620` Gen-2 APFS, `621` official Stems worker (PR #440), `622` NetEase swipe-left, `623` boot-splash glyph fix, `624` Gen-2 release gate, `625`–`628` duplicates of `617`–`620` (to merge), `629` stalled streaming loads (#336 S24), `630`–`638` Stems Manager and `Analyze Again?` round, `639`–`640` #453, `641` Color FX Engine, `642`–`647` player-side Stems, `648` analysis engine choice. Row `530` gained the MIXSTREAM PRO `Reverb` construction. Also walk rows `600`–`611`. Final result per row: `TBD`.

### 2.3 Mandatory release gates (`5.4.0.2 -> 5.4.0.3`)

| Image Group | Baseline (`5.4.0.2`) | Candidate (`5.4.0.3`) | Result | Key Checks |
| --- | --- | --- | --- | --- |
| **SC5000 (`JP07`)** | `<image>` | `<image>` | `TBD` | `TBD` |
| **SC6000 (`JP13`)** | `<image>` | `<image>` | `TBD` | `TBD` |
| **PRIME 4 (`JC11`)** | `<image>` | `<image>` | `TBD` | `TBD` |

`GATE_EXPECT_APPLIED` / `GATE_EXPECT_DSP` changes caused by the new hook sites: `<note or none>`. Known so far: the Gen-2 gate's applied-edit count is per product (`JP21` 36, `NH08S` / `NH10` 35, `JC11S` / `JP11S` / `JP20` 33), and Gen-1 `NH08` expects 33.

**Gen-2 candidate sandbox run (not a final image sign-off):** SC LIVE 4: 200 passed, 0 failed. SYSTEM ONE: 156 passed, 0 failed. Its Engine stops before the UI in the sandbox; screen, live Engine and related checks are reported as not covered, not counted as passes. A same-version revision update also passed 156 checks in the sandbox. None of these runs used a physical deck.

### 2.4 Gen-1 spot-checks, splash verification and same-group hash parity
- Unpack verification for `SC5000`, `SC6000`, `PRIME4`: `"verified": true`, `/etc/enginex/version.txt == 5.4.0.3`: `TBD`
- 3 Gen-1 decoded splashes and the Gen-2 `SplashScreen.png` match `docs/assets/boot-splash-enginex.png` (sha256 `<sha256>`): `TBD`
- Same-group identity (`SC5000 == SC5000M == PRIMEGO`, `SC6000 == SC6000M`, `PRIME4 == PRIME2 == MIXSTREAMPRO`): `TBD`

---

## 3. Release Artifacts SHA-256 (`v5.4.0.3`, 20 Artifacts + `RELEASE-TAG.txt`)

PLACEHOLDER: copy the 20 rows plus `RELEASE-TAG.txt` from the signed `SHA256SUMS.txt`. The file names are listed in `docs/release-notes-5.4.0.3.md`.

| Artifact | SHA-256 |
| --- | --- |
| `<20 artifacts and RELEASE-TAG.txt>` | `<sha256>` |

---

## 4. Real-deck verification notes (pending before `--latest` promotion)
- Boot-time saving, slow-USB recording Stop/Eject/Power Off, Engine Link drop (#360), battery-boot brightness (#350), Beatport switch (#435) and offline library (#451).
- Fine Tempo `Shift` chord (PR #452), Hide Roll Triplets prompt (#448), Sync Guard (#447), LC6000 behind a hub (#436), PX effects on PRIME GO (#342).
- APFS read-only on a real 32-bit Gen-2 deck (PR #370), BeatGridX import (PR #445), NetEase swipe-left (row 622).
- Stems Manager and `Analyze Again?`: with Stems made by Engine DJ Desktop, the deck and EngineX, check the source labels, the Desktop warning for both actions, and loading the track while a warning is open. Check that Delete only removes, and that Recalculate removes the selected track's Stems and actually starts a new render. Compare the Console status with the deck; “analysis started” is not proof of a completed file (SC5000, PRIME 4 and, when available, AZ04).
- Analysis engine: with `Profile → Library → Analysis Engine` = `BeatGridX` on `JP07`, SC LIVE 4 and, when available, `SYSTEM ONE`, load a never-analyzed track from USB: no stock grid flashes, no audible interruption, the progress-bar waveform grows from the start, BPM / grid / key land and `isAnalyzed` is set; with `Engine` the result is stock. `Analyze Playlist` on an external drive.
- Color FX (all-in-one only): `Classic` and `New` by ear, `Dub Echo`, `Space` and `Filter` fast moves and a `Filter` → `Space` change; each new style once; back to `Classic`. MIXSTREAM PRO `Reverb` Sweep FX audible on `NH08` (and `NH08S` / `NH10` if at hand), other Sweep FX and Beat FX unchanged.
- #453: a physical SYSTEM ONE `Layout` page at UI Scale 75 % and 110 %.
- Player-side Stems: both swipes in the `Stems` list on a stemmed track, the refusal while it is loaded, the source label for Stems made by EngineX, the deck and Engine DJ Desktop, and the Stems job-name journal line (gap 42).
- Boot picture: after flashing the final image, the boot splash shows `5.4.0.3` (a deck push does not replace the splash partition).
- Standard `[NO AUTOMATED TEST]` items: manual dual-deck `MASTER` handoff, stock `LOAD` streaming playback, physical LED check.

## 5. Issues commented or closed
`TBD` (see the issue reply plan).

## 6. Build-host cleanup (workflow section 9)
`TBD`
