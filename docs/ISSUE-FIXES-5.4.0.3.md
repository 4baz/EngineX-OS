# EngineX OS 5.4.0.3 Release and Issue Fix Record

> **5.4.0.3**: The deck feedback below came from RC1. The validation record distinguishes automated results from physical checks.

- **Release tag in the manifest**: `v5.4.0.3`
- **Scope**: `v5.4.0.2` → `v5.4.0.3`, from a clean archive of local build commit `6924e85911b17a913767cef95b1dbde8aa5a7bd9`.

- **Rollback point**: tag `v5.4.0.2` (`f684428c`)
- **Artifacts**: 20 release artifacts (`16 *-Update.img` [8 Gen-1 + 8 Gen-2] + `4 EngineX-Installer-5.4.0.3-*`), plus `RELEASE-TAG.txt`, `SHA256SUMS.txt` and `SHA256SUMS.txt.sig` (23 files total)
- **Signature**: `SHA256SUMS.txt` signed on the build host (`sign-release.sh`) and verified with `enginex-sign --verify --tag v5.4.0.3`: PASS (all 21 entries)
- **Real-deck impact**: the first boot purges the shared Qt/Mesa shader and QML caches (48 MiB cap, then rebuilt on `/data`); `libengine-ui-hook.so` is rebuilt (new hook sites: link TCP keepalive, recording guard, Mesa redirect, `lc6000-usb-hub`, battery brightness); the UI pack gains `.pack.bin` with fallback to loose files; the boot splash shows `5.4.0.3`. New settings start at the stock behaviour (`Analysis Engine` = `Engine`, `Color FX Engine` = `Classic`). Settings, library and music are kept.

---

## 1. Change & Issue Fix Summary (`v5.4.0.2` → `v5.4.0.3`)

The reasons and user-visible text are in `docs/release-notes-5.4.0.3.md`. The row numbers refer to the integrated regression checklist (600–651 for this release).

| Topic / Issue | Scope | Regression row | Commit | Real-deck status |
| --- | --- | --- | --- | --- |
| **Boot speed Phase 1/2A/2B, `.pack.bin` loader, Mesa/QML cache** | `engine_ui_hook.c`, `build_packs.py`, `rootfs-overlay/` | 610, 611 | `a63b1d1661`, `ba5a1c0171`, `55951c3275` | `[NO AUTOMATED TEST]` wall-clock saving |
| **Slow FAT32 USB recording hang, Stop/Force Eject/Power Off** | `rootfs-overlay/`, hook, `pkg/` | 609 | `dc86a1d658`, `83b6a72203` | pending real deck |
| **#434 rekordbox Pro DJ Link folders, cues, waveforms** | `pkg/prolink`, `pkg/webui` | 602, 603 | `01456724ae`, `d74129f908` | not exercised against live rekordbox 7.3 |
| **#442 Deezer Family profiles** | `pkg/providers` | 604 | `9f3e5eb8e9` | - |
| **#438 streaming sort and tempo/key** | `pkg/webui` | 601 | `3e818f9bf3`, `a1b4caa8f2` | pending real deck |
| **#433 roles 3/4, Line In hiding, dual-NIC failover** | `pkg/webui`, `build_packs.py` | 605 | `3eab73f647`, `5849ea6e8f` | - |
| **#348/#349 OneDrive and Google Drive config** | `pkg/providers`, `pkg/webui` | 600 | `23b873672f`, `a0633db208` | - |
| **#342 PX effects on 32-bit DJFx decks** | `tools/ui-mod/` | 606 | `f011033a94`, `04321f5776` | pending real deck |
| **#360 Engine Link TCP hardening** | `engine_ui_hook.c` | 607 | `f011033a94`, `04321f5776` | pending real deck |
| **#290 Analyze from folder browsing** | `pkg/analyzer`, `pkg/webui`, `Files.qml` | 608 | `f011033a94`, `1bc3cd4afd` | pending real deck |
| **#448 Hide Roll Triplets restart prompt** | `build_packs.py` | 612 | `d017a76e07` | pending real deck |
| **#447 Sync Guard Tolerance enforced** | `build_packs.py`, `pkg/webui` | 613 | `774ff96316`, `a2b810a4c4` | pending real deck |
| **#350 battery-boot brightness** | `engine_ui_hook.c` | 614 | `35f70d3c31`, `a2b810a4c4` | pending real deck |
| **#435 Beatport switch crash** | `build_packs.py` | 615 | `278ca81a7c` | pending real deck |
| **#451 Beatport token refresh stall** | `pkg/providers` | 616 | `081a6ee2c7`, `a2b810a4c4` | pending real deck |
| **PR #452 Fine Tempo `Shift` chord (Lewinator56)** | `build_packs.py` | (Fine Tempo tests) | `714cc6eea2` | pending real deck |
| **PR #441 PQT2 constant-BPM compression** | `pkg/enginedb` | 617 | `af7570f427` | - |
| **PR #439 installer packaging and migration check (syntrociety)** | `tools/az01-packer`: require a migration function that parses in the selected shell; accept valid multiline layouts | - | `4a5be82471`, `39e5942d04` | packaging check, not a deck update test |
| **#436 LC6000 behind a USB hub** | `engine_ui_hook.c`, `hook_features.h` | 618 | `12dedf1ed3` | pending real deck |
| **PR #445 BeatGridX** | `pkg/beatgrid`, `cmd/` | 619 | `bc2852397d` | pending real deck |
| **PR #370 Gen-2 32-bit APFS (Mikefluff)** | `tools/az01-packer`, buildhost | 620 | `6b3da4a7d9` | pending real deck; AZ04 unsupported |
| **PR #440 official Engine DJ Stems worker** | `tools/stems`, `internal/stems`, `internal/stemsproc`: brief gaps in worker output no longer trigger local processing; preserve the processor's exit status and count preparation time when reconnecting on the LAN | 621 | `6557aaae5a`, `63972cc537`, `471d197ad1` | host fixtures only; vendor processor and physical deck not tested |
| **NetEase swipe-left Stems and Download** | `internal/stems`, `pkg/providers` | 622 | `ac811515cd` | pending real deck |
| **Shadow copy workers joined on shutdown** | `pkg/webui` | - | `3035cc7dc7`, `39e5942d04` | - |
| **PR #392 SoundCloud web client ID and database repair warning (Djpd66)** | `pkg/providers`, `pkg/dbhealer`: refresh the public ID after 24 h; the latest-started successful refresh wins, and a failed newer refresh does not erase an older success. A busy checkpoint remains a warning | - | `97f723407e`, `28afba3749`, `d783805f3d` | no live SoundCloud session in the supplied reports |
| **Mod Hub validator parity** | `docs/mods`, `pkg/mods` | - | `6ac34787eb`, `88c5dfcaea` | - |
| **Stems Manager (Web Console) and deck `Analyze Again?` prompt** | `internal/stems`, `pkg/webui`, `build_packs.py`: recheck the loaded track at the warning, distinguish a queued render from a refusal, and name refused requests in the Console language | 626–634, 645–646; gaps 36–37 | `6504523835`, `ae5be79ef6` | real-deck acceptance open (see section 1c) |
| **Boot splash never reuses a stock glyph slot for a different digit (stock 5.4.0 printed `5.4.0.4`)** | `tools/splash/splash_tool.py` | 623 | `bff3a6113d` | All three decoded RC1 splashes show 5.4.0.3 |
| **Analysis engine choice: Engine (default) or BeatGridX, first-load hand-off, `Analyze Playlist`, every format Engine plays (PR #445, #290)** | `pkg/analyzer` (one analyzer per request, float32 band peaks, overview bins published once, playlist identity and order), `engine_ui_hook.c` (first-load takeover client: split CR/LF reads, one time budget from the track length, stall watchdog, fall back to Engine), `build_packs.py` (`Profile → Library → Analysis Engine`, `Analyze Playlist`), `pkg/webui`, `i18n.tsv`; BeatGridX MP3 decode about 1.1× WAV (was 4×) | 644 (also 608, 619) | `3eefacc5fa`, `a6cf8512b8` | sandbox: first-load proof 24/24 with the real Engine on Gen-1 `JP07` and SC LIVE 4; `PRIME 4 G2` / `SYSTEM ONE` static only; real deck pending (first load, audio continuity, waveform and key parity) |
| **BeatGridX checks the recording and respects existing grids on first load** | `pkg/webui/analyzer_service.go` | 647–648 | `e7cc8336c2` | Ambiguous downloads are refused; locked and analyzed rows keep their grids. |
| **Stems Manager verifies the same track at hand-off, removal and render** | `pkg/webui/stems_manager.go`, `tools/ui-mod/build_packs.py` | 649 | `760291f932` | USB and SD actions still need the physical retest in gap 37. |
| **BeatGridX R3 P1: a late helper buffer cannot return as success** | `pkg/analyzer/avdec.go`: caller-side Tick-only deadline check after a successful helper read | 650 | `b18e9644fd`, `0e40b8a7de` | ARM race tests passed; no physical-deck timing measurement |
| **BeatGridX R3 P1: an installed decoder restart failure is not beatless** | `pkg/analyzer/local.go`, `pkg/webui/jobs.go`: preserve the helper's actual failure while keeping missing/unsupported decoder answers distinct | 651 | `b18e9644fd` | ARM race tests passed; no physical-deck failure-display check |
| **Color FX: `Color FX Engine` `Classic` / `New`, twelve recreated processors, nine new styles; `Classic` at the measured render rate with a continuous resonant `Filter` and click-free fast moves** | `tools/ui-mod/colorfx/` (portable processors and conformance suite), `engine_ui_hook.c` (bank handover, 30 ms style crossfade, bounded callback copy), `build_packs.py` (`Profile → Playback → Color FX Engine`), `pkg/webui` (setting, Settings Copy), `i18n.tsv` | 637 (also 501, 539) | `dd32bc74e8`, `a212f6ec9b`, `59bf384c04` | RT, Color FX, PX golden and JC11 render pass; real all-in-one listening check pending (44.1, 48 and 96 kHz) |
| **MIXSTREAM PRO family `Reverb` Sweep FX is created again (`NH08`, `NH08S`, `NH10`)** | `engine_ui_hook.c`: one board-gated Engine edit per 32-bit Engine build in the `EDIT_MIXSTREAM_FX` group, exact model plus its own Engine profile, the whole group left stock on any unknown byte; Gen-2 gate expected counts per product | 530 | `8b54ec5e59` | real `Mixstream Pro` / `Pro+` / `Pro Go` listening check pending |
| **#453 SYSTEM ONE settings fit the portrait screen; every EngineX settings page checked at the smallest and largest UI Scale** | `build_packs.py` (the `Layout` view row takes two lines when it does not fit; rows stack their control when it has no room), `tools/az01-packer/doc-shots.sh` and the layout probe | 635, 636; gap 38 | `d5a3d5d78f`, `fc25154275`, `35e31847cc` | real-Engine render matrix `bad=0` (PRIME 4 image at 800×1280 and 1280×800, SC5000, UI Scale 75 % / 110 %, en / zh-Hans / zh-Hant / es); real SYSTEM ONE pending |
| **Player-side Stems: `Re-analyze` / `Delete Stems` in the `Stems` list, `Profile → Library → Stems Processing`, Stems source label** | `build_packs.py`, `pkg/webui` (`/v1/enginex/stems/sources` cached source map, request list), `internal/stems`, `i18n.tsv` | 638–643; gap 39 | `15a4911f1b`, `ae5be79ef6` | tests for the last change set still owed by the lane; real deck pending (SC5000 and PRIME 4 with stemmed tracks) |
| **#336 stalled streaming requests (S24)** | TIDAL requests: 20 s for headers, 45 s overall. First manifest lookup: 50 s. Optional cover: 8 s. Media download: 30 s without progress, not 30 s per track | 625 | `6930caafb0` | no live stalled service or physical deck tested |
| **Gen-2 candidate update checks: SC LIVE 4 and SYSTEM ONE** | `release-gate-gen2.sh`: checks update and restart against each model's image; no change to deck controls | 624 | `1f44fe84c8`, `5fb59fa00a` | sandbox only; SYSTEM ONE live UI not covered |

---

## 1a. Changes since RC1

- **#458, refresh** (`f4e85d46a0`): when a rekordbox export drops a file or reuses a track number, a native Engine playlist or Prepare list can still need the original track. Keep that row and its memberships. In a synthetic refresh with 497 native playlists, the old logic emptied 75 lists by removing 918 memberships; the corrected refresh retained all 1,340 memberships and every ordering link on two mounts. This is a separate reproduction, not a reconstruction of the reporting drive. It does not restore entries already removed.
- **Exact playlist selection** (`008bd52657`, `de7d9db424`): use the complete hierarchy for a repeated title. On an SC5000 sandbox with 24 shared files, the selected playlist kept two analyzed tracks and processed 22. The other two lists then kept all 24. The dynamic Stems view is not offered as a playlist analysis target.

Commits: `7477f6f246` (header), `d43c556059` (analysis), `4e82e3ae14` (Console translations), `f9ede89c7f` (player Stems).

| Change | Source | Checklist row |
| --- | --- | --- |
| **Playlist header spacing**: the back control and title leave room for the current Analyze Playlist label. | `tools/ui-mod/build_packs.py` | 652 |
| **Playlist and folder Analyze (#290, #445)**: both buttons skip protected tracks and report when there is nothing to analyze. If Engine holds the library open, switch sources without ejecting the drive. The job retries for up to two minutes. | `pkg/analyzer`, `pkg/webui`, `tools/ui-mod` | 653–654 |
| **Console analysis messages (#290)**: track and drive errors appear in the selected language. | `pkg/webui/index.html` | 655 |
| **Player Stems**: the three shortcuts select the native list. Local stemmed tracks show Re-analyze and the player checks deck occupancy and verifies silent removals. | `tools/ui-mod/build_packs.py`, `pkg/webui/stems_manager.go` | 656–659 |
| **Mixed Engine and rekordbox drives (#458)**: [per-drive consent, backup and opt-out](REKORDBOX-MIXED-DRIVES.md), with native playlist and Prepare protection. This does not recover entries already lost. | `pkg/bridge`, `pkg/enginedb`, `internal/cli` | 660–662 |

## 1b. Deferred to 5.4.0.4

- **Stems Click Action setting, provenance map and queue-based Stems Manager (lane D, branch `lane/d-stems-manager`)** was removed from 5.4.0.3 (reverts of the round 2 and round 3 merges). It failed three cross-family reviews, with P1 findings on delete and recalculate safety, and needs real-deck verification before it ships. Its checklist row and Automated Test Gaps entry were dropped; rows 622-624 were renumbered to 621-623.

## 1c. Included in the candidate: simple Stems Manager and `Analyze Again?`

- **SC5000 field corrections (656–659)**: nested Stems shortcuts select the drive's native list. The swipe label on local tracks with Stems is `Re-analyze` in all playlists. A loaded track can have only a network path. The player checks that path as well, refuses uncertain or loaded targets, and verifies the selected output and original audio when Engine omits the removal event.

- **What changed**: `Library → Stems Manager` and the deck's `Analyze Again?` prompt work on one track at a time. The deck rechecks the track before accepting the removal warning. A loaded track or an unknown deck state blocks removal; duplicate library IDs and linked library databases stay visible but are not actionable. The Console warns before deleting **or** recalculating Engine DJ Desktop Stems. `Delete` does not start a render. For `Recalculate`, “Stems deleted, analysis started” means Engine queued the render, not that it finished. If Engine does not queue it, the message says the old Stems were deleted and new analysis did not start.
- **Review rounds (rows 645–646 and 649)**: rows on a read-only drive and Stems files named after an origin that two tracks of one library carry are listed with their reason and no actions, like twin and linked libraries, tracks with missing audio and drives the deck cannot identify. The Console names the same Stems maker as the deck, flags unconfirmed requests after a restart, and says when the deck has not asked for requests for two minutes; all in English, Simplified Chinese, Traditional Chinese and Spanish.
- **Tests**: `pkg/webui/stems_manager_test.go` (listing, exact-identity requests, cross-origin refusal), `tools/az01-packer/test_stems_manager_qml.py` and `test_stems_reanalyze_qml.py` (the deck flow on mocks), and the real-Engine smoke sandbox `stems-reanalyze-sandbox.sh`.
- **Review status**: The two previously English-only refusal reasons (“track not identified” and “already queued”) have messages in English, Simplified Chinese, Traditional Chinese and Spanish. Host tests do not establish how a real deck times its removal warning, identifies the track or signals that removal finished. Acceptance still needs stemmed tracks on SC5000, PRIME 4 and, when available, an AZ04 deck (checklist gap 37).

## 1d. Late lanes in the candidate: what is proven and what is not

- **Analysis engine choice (PR #445, #290)**: Engine stays the default and an explicit `Analyze` with `Engine` selected is answered with Engine's own analysis. The first-load proof (24 checks: BPM, grid, overview, `isAnalyzed`, deck BPM and stored trackData equal to the service's) passes 24 of 24 on Gen-1 `JP07` and SC LIVE 4 with the real Engine; before the fix one check failed on every combination, because trackData band peaks were written as float64 and Engine stores float32. At a deck-class CPU cap (18 % of one core) BeatGridX's final result takes 8.0 s (30.9 s before the incremental overview); uncapped 1.8 s (6.8 s). A stream that stops or exceeds its time budget hands the track back to Engine. One load in about 36 once ended with `bgx-replayed` and `isAnalyzed=0` on an older hook and service and did not recur: the real-deck check watches for it. `PRIME 4 G2` / `SYSTEM ONE`: static checks and the hook installing in the real OfflineAnalyzer only, since that Engine does not start in the sandbox.
- **Color FX**: the twelve processors pass the conformance suite (block-size invariance, reset, rate change, mono and stereo, hostile input, no allocation, lock or I/O), the two-thread handover test under ThreadSanitizer, the RT budget and callback tests, and the PX golden set. `Classic` is the default and is never written to the settings file. When the output sample rate changes, `New` can fade to dry audio until the wet signal returns, normally within one 80 ms check (250 ms on the fallback check). A worker prepares the effect outside the audio callback; resets clear some buffers and mark others empty until new samples overwrite them. Not proven: the sound on a real all-in-one.
- **MIXSTREAM PRO `Reverb` Sweep FX**: proven on the real Engine binaries (edit sites and surrounding bytes pinned; group left stock on one unknown byte; model and profile must match). Expected applied counts: Gen-1 `NH08` 33; Gen-2 `NH08S` / `NH10` 35, `JP21` 36, `JC11S` / `JP11S` / `JP20` 33. Not proven: that the effect is audible on a real unit (the sandbox has no FX audio path).
- **#453**: stock's own Layout row fits 800 px; ours (five views plus `Save View`) was 948 px and widened the whole page. The fix keeps stock's look on landscape at 100 % and below. Not proven: a physical SYSTEM ONE (the render uses the PRIME 4 image's 32-bit Engine at SYSTEM ONE's size).
- **Player-side Stems**: the actions use the same guards as `Analyze Again?` (exact track pinned when the question opens and compared again before removal and before rendering, refused while loaded on any deck, one at a time). Only the queue event that names this very track confirms a render. Not proven: Engine's real queue-name forms and timing on a deck (gap 39).

---

## 2. Verification & Release Gate Results

### 2.1 Automated suites
**RC1 checks:** On the merged code, `gofmt -l .` was clean, `go vet ./...` and the armhf cross-build passed. A fresh `go test -race -count=1 -timeout 40m` passed all tests in `internal/stems/...`, `pkg/analyzer/...` and `pkg/webui/`. The UI suite passed 553/553 with both Chromium relay cases. Of 194 docs, Console and Stems tests, one flagged missing reasons for disabled actions. The updated release notes and test now cover missing audio and drives that cannot be identified; 194/194 passed on rerun, plus three mods tests. Only documentation and the docs regression test changed between the race run and the build.

**Earlier integration evidence:** The following broader suites ran during Phase A. Later checks supersede them where indicated.
- **Go:** `gofmt -l .` clean; `go vet` clean on all packages. The full `-race` run (80 min limit): 62 of 63 packages passed on the first run. `pkg/bridge` `TestIssue394ExclusiveJoinsCleanerOnReplacedStick` failed 1 time in 30 on this tree and 2 in 30 on `origin/main`: a test that checked the watcher lock a moment too early. The test now retries for up to a second. A mutation that really holds the lock across the join still fails it 3 of 3 times, and 200 of 200 race runs pass. After the fix, the whole of `pkg/bridge` passes `-race`.
- **Packer suite** (`python3 -m unittest discover -s tools/az01-packer`): 1123 tests, 7 skipped, 1 error. The three Web Console node tests passed the page's whole translation table to `node -e`, which is now over Linux's 128 KiB single-argument limit; they now feed the same script to `node` on stdin. `test_ui_mod` alone on the final tree (with the screenshot tools merged): 547 tests OK, 2 skipped.
- **Other Python:** `tools/ui-mod` (real 5.4.0 QRC) 84 OK; `tools/stems` 79 OK (1 skipped); `tools/splash` 14 OK; `docs/mods/test_mods.py` 3 OK; `tools/dev/test_renumber_checklist.py` 13 OK, with `renumber_checklist.py --check` changing 0 files; `test_regression_checklist_shape`, `test_docs_audit`, `test_rename234_names` and `test_docs_5403_labels` OK.
- **`tests/test_rootfs_overlay.sh`:** 57 of 57 PASS.
- **C tests in release-workflow section 2:**
  - `test_dsp_smooth` passes plain, with ASan/UBSan and with TSan.
  - `test_rt_budget` and `test_rt_callback` (plus `selftest`) pass native and armhf.
  - `test_az04_hook` passes against the SYSTEM ONE 5.4.0 Engine.
  - `test_stems_feature` (armhf) passes against the SC5000, SC LIVE 4 and PRIME 4+ 5.4.0 Engines (77 PASS lines).
  - `test_edisksd_hook` passes, plus `--mounts` under `unshare -m`.
- **Other C tests the checklist names**, each built as its file header says (native and/or armhf, sanitizers where named), against the stock 5.4.0 gen1, sclive4 and az04 Engines. All pass:
  - Color FX module `run_tests.sh` (native and armhf) and the hook-side Color FX tests (13 runs);
  - `test_fx_selector.sh` (Pioneer FX, DSP, Jet Flanger, flanger scope, reverb time, PX golden);
  - `battery_brightness`, `bt_out`, `gen2_img`, `hide_title_stems`, `hook_features`, `lc6000_usb_hub`, `link_socket`, `mic_live`, `mixstream_hook`, `perf_optimizations`, `phono_output`, `profile_sso`, `recording_usb_guard`, `rekordbox_browse`, `roll_triplets`;
  - `s8`, `s9`, `s12` and `s13`;
  - `sclive_aux`, `shadow_analysis`, `shadow_master`, `shadow_position_follow`, `stagelinq_wlan`, `stems_encode`, `stems_folder_row`, `stems_import_only`, `tap4_hook`, `uuid_overview_hook`, `waveform_guard`.
- **Three of those failed first, all in test code; each is fixed and rerun native and armhf:**
  - `test_mic_live` and `test_phono_output` read the build host's own sound cards. A host with a loopback card has card 0 "Loopback", which the board gate rightly rejects; these failed on `origin/main` too. They now start on a missing sysfs root.
  - `test_roll_triplets` still expected the Mixstream gate to accept every Mixstream model on any Engine profile. This release made it exact (NH08 on 5.4.0, NH08S and NH10 on 5.4.0-sclive4). The test now checks each model on its own profile, plus the swapped pairs.
- **Gen-2 5.4.0 bootstraps:**
  - SC LIVE 4: PASS (33 edits, UI pack loaded).
  - PRIME 4+ `JC11S`: PASS (33 edits).
  - PRIME 4 G2 / SYSTEM ONE `AZ04=1`: PASS (28 edits).
- **Deck plugin library:** The Phase A hook was replaced after the Color FX changes. Two clean armhf builds matched, SHA-256 `2af051b639899e8534261b023ebf46871a9c51302a364ea5187a4e1941374cdc`. RC1 uses those same bytes. Phase B passed native, armhf and ASan/UBSan module runs, 18 plugin variants, and both RT tests on native and armhf.
- **Layout check (#453, repeated with the round 4 probe in Phase B)** with the real Engine (`doc-shots.sh` overlap probe, 4 languages):
  - SC5000 `JP07`: 50 rows across 27 measured views;
  - PRIME 4 `JC11`: 61 rows across 32 measured views;
  - both: `bad=0 uncovered=0 lost=0`, no QML parse error.
- **Sandbox and deployment scripts:** all PASS.
  - Scripts: `test_boot_safety.sh`, `test_battery_power_opt.sh`, `test_backend.sh`, `test_backend_private_flag.sh`, `test_tier2_arch_guard.sh`, `test_build_release_only_group.sh`, `test_sclive_rootfs_layout.sh`, `test_rekordbox_unwind.sh` and `tools/dev/test_integrate.sh`.
  - Official Mods in the SC LIVE 4 and SYSTEM ONE 5.4.0 rootfs (`test_mods_chroot.sh`).
  - The analyzer client's conformance with the Go service (`test_analyzer_conformance.sh`).
  - The Color FX harness, native and armhf.
  - The gate's ELF loader audit (`test_elf_loader_audit.sh`) on the three 5.4.0 base rootfs.
  - Controller-side QML compile in each board's stock 5.4.0 Engine (`test_controller_qml_compile.sh`): 14 boards; 137 of 142 files compile with the pack, the same as stock.
  - The Beat Jump pads sandbox.
- **Fixed on the way:**
  - `test_backend.sh` still expected the one-click installer's old `--stems` texts. The official Engine Stems mode (#440) changed them, and no listed suite runs this script.
  - The QML compile check booted the lab's 5.3.0 images, whose qrc the pack builder refuses. It now runs on the 5.4.0 base.

### 2.2 Regression checklist walk
Rows `600`–`651` are new in this release:
- `600`–`611`: earlier 5.4.0.3 rows;
- `612` #448; `613` #447; `614` #350; `615` #435; `616` #451;
- `617` PR #441; `618` #436; `619` BeatGridX runtime; `620` Gen-2 APFS;
- `621` official Stems worker (PR #440); `622` NetEase swipe-left; `623` boot-splash glyph fix; `624` Gen-2 release gate; `625` stalled streaming loads (#336 S24);
- `626`–`634`: Stems Manager and `Analyze Again?`; `635`–`636`: #453; `637`: Color FX Engine; `638`–`643`: player-side Stems; `644`: analysis engine choice; `645`–`646`: Stems Manager review rounds; `647`–`648`: analyzer recording identity and first load; `649`: Stems Manager track identity; `650`–`651`: helper deadlines and decoder restart failures.

Row `530` gained the MIXSTREAM PRO `Reverb` construction.

**Walk: 642 rows — 534 PASS, 107 WARN, 0 FAIL, 1 DECK only.** All 52 rows from 600 through 651 passed their automated checks. The walk matched the tests and files named by each row to suite logs. It used merged-code reruns where available and earlier integration evidence for unchanged areas. A passing suite does not establish physical-deck behavior.

- 69 warnings cite missing or renamed checks, 24 name no automated test and 14 more lack runnable coverage. Reasons appear in Appendix A, including retired 5.3.0 sandboxes, unavailable systemd or release fixtures and files outside the recorded suites.
- The JP07 full-storage sandbox passed 169 checks on RC1. The first inventory stopped before assertions because a copied filesystem could not open the encrypted Offline Streaming cache. The harness now records metadata there and keeps the protected-file checksums. No image changes were needed.
- 108 rows include a manual step. The maintainer's test sheet covers those steps; section 4 lists the release-specific hardware work.

### 2.3 RC1 upgrade gates (5.4.0.2 → 5.4.0.3)

| Model | Board | Exit | Passed | Failed | Engine edits |
| --- | --- | --- | --- | --- | --- |
| SC5000 | JP07 | 0 | 218 | 0 | 22 |
| SC6000 | JP13 | 0 | 218 | 0 | 22 |
| PRIME 4 | JC11 | 0 | 218 | 0 | 31 |
| SC LIVE 4 | JP21 | 0 | 200 | 0 | 36 |
| SYSTEM ONE | RMZ2 | 0 | 156 | 0 | 28 |

All five sandbox gates passed on RC1, with 1,010 checks and zero failed checks. Each Gen-1 static audit also listed ten warnings for optional commands and systemd references. No expected counts were overridden. With the actual PRIME 4+ image names, the gate selector chose JC11S, 33 Engine edits and 21 DSP guards. This checks the product mapping, not a sixth upgrade.

On SYSTEM ONE the sandbox lacks the deck's OP-TEE secure element. The hook, patch counts, services and endpoints were checked. Engine stopped before the UI, so the live screen, Engine liveness, offline analysis scheduling, UI bytecode generation and UI-ready safe-mode behavior remain unverified.

### 2.4 RC1 images and splash

- SC5000, SC6000 and PRIME 4 unpacked with `"verified": true`. Each reported version `5.4.0.3`, release tag `v5.4.0.3` and the rebuilt hook at both installed paths.
- Each Gen-1 group shares one image digest: SC5000/SC5000M/PRIMEGO, SC6000/SC6000M and PRIME4/PRIME2/MIXSTREAMPRO.
- The three decoded boot pictures, all four JP07 UI packs and all 32 Gen-2 language packs match `docs/assets/boot-splash-enginex.png` byte for byte. The picture is upright and reads `5.4.0.3` at bottom right. PNG SHA-256: `b55a5a38c4bcee05a753f818ea4c3e418b930544cc0784fbae81f4e33e7a0044`.

---

## 3. Release Artifacts SHA-256 (`v5.4.0.3`, 20 Artifacts + `RELEASE-TAG.txt`)

| File | SHA-256 |
| --- | --- |
| `MIXSTREAMPRO-5.4.0.3-EngineX-OS-Numark-Mixstream-Pro-NH08-Update.img` | `17a6775776f17b4cade64f3f7d83aa5c183de737f59195b926d8c8498bcadf2f` |
| `MIXSTREAMPROGO-5.4.0.3-EngineX-OS-Numark-Mixstream-Pro-Go-NH10-Update.img` | `197403e01d42d4e1148b0592b198a83df5b85313f7ec15147ec82fce75790c6d` |
| `MIXSTREAMPROPLUS-5.4.0.3-EngineX-OS-Numark-Mixstream-Pro-Plus-NH08S-Update.img` | `3e3e34fa0eff6c29bfedbb4900cb14d46cdd123f1c8b8b40c8968780446b2682` |
| `PRIME2-5.4.0.3-EngineX-OS-Denon-PRIME-2-JC16-Update.img` | `17a6775776f17b4cade64f3f7d83aa5c183de737f59195b926d8c8498bcadf2f` |
| `PRIME4-5.4.0.3-EngineX-OS-Denon-PRIME-4-JC11-Update.img` | `17a6775776f17b4cade64f3f7d83aa5c183de737f59195b926d8c8498bcadf2f` |
| `PRIME4G2-5.4.0.3-EngineX-OS-Denon-PRIME-4-G2-JP24-Update.img` | `4474abfe0fad9182da168476df2b02eabbb1fe555faec42f1cce3d5aa38746c5` |
| `PRIME4PLUS-5.4.0.3-EngineX-OS-Denon-PRIME-4-Plus-JC11S-Update.img` | `db95ba0953711c1fc1e694d133b8e6d5169fde735b2d29c8631138929caee898` |
| `PRIMEGO-5.4.0.3-EngineX-OS-Denon-PRIME-GO-JP11-Update.img` | `86bc322a41fb3ab9b331598330c4057d9348b4877dcd557a38e2b2211151bb1a` |
| `PRIMEGOPLUS-5.4.0.3-EngineX-OS-Denon-PRIME-GO-Plus-JP11S-Update.img` | `f4b793b12c3580021cecc62a45ec6487e4f44c7a96e9ef4befbe7ba6db68bf31` |
| `SC5000-5.4.0.3-EngineX-OS-Denon-SC5000-Prime-JP07-Update.img` | `86bc322a41fb3ab9b331598330c4057d9348b4877dcd557a38e2b2211151bb1a` |
| `SC5000M-5.4.0.3-EngineX-OS-Denon-SC5000M-Prime-JP08-Update.img` | `86bc322a41fb3ab9b331598330c4057d9348b4877dcd557a38e2b2211151bb1a` |
| `SC6000-5.4.0.3-EngineX-OS-Denon-SC6000-Prime-JP13-Update.img` | `eeaefa95ed3f4a2978233b49ad35f5fb4a4b9a01626317d0c17c5c4771c7fccd` |
| `SC6000M-5.4.0.3-EngineX-OS-Denon-SC6000M-Prime-JP14-Update.img` | `eeaefa95ed3f4a2978233b49ad35f5fb4a4b9a01626317d0c17c5c4771c7fccd` |
| `SCLIVE2-5.4.0.3-EngineX-OS-Denon-SC-LIVE-2-JP20-Update.img` | `c42fbffb29ea780a2cc67c5b04ddba2a8c2bc8fcd6f48a091c52bd3ecf0efb17` |
| `SCLIVE4-5.4.0.3-EngineX-OS-Denon-SC-LIVE-4-JP21-Update.img` | `f99c40ee6cfe18f98e9cb19ed82528d1f9fddf46167ccf67613c2aaaf0254835` |
| `SYSTEMONE-5.4.0.3-EngineX-OS-Rane-SYSTEM-ONE-RMZ2-Update.img` | `4f890697a7594134a5a1b77ac2e6a32a930a49ec223c9d05992b5be4d14e1363` |
| `EngineX-Installer-5.4.0.3-linux-amd64.tar.gz` | `3f15bebee9f8a7015fc66a553d0d4456c093bbbe601dd536a17f1c2ec5c6976c` |
| `EngineX-Installer-5.4.0.3-macos-amd64.zip` | `3d13a83f788175fd948311b0e8ec7a0b2fd95aefbb2da2c18bb04f4e08579a00` |
| `EngineX-Installer-5.4.0.3-macos-arm64.zip` | `861104ad64492a652aa05f8d5edc7e8a0b82d1e76b6d90cd9617ff1aa4199e58` |
| `EngineX-Installer-5.4.0.3-windows-amd64.zip` | `c1e2966318e8bcf7ff5eb5fa64d0b99f841b79cf89c996066f4fbed7e68171c5` |
| `RELEASE-TAG.txt` | `6a9d26bea9162acdea1b84472e6ce79719334b5542c9b0b7bb82a43420fd7922` |


---

## 4. Real-deck verification notes (pending before `--latest` promotion)
- Boot-time saving, slow-USB recording Stop/Eject/Power Off, Engine Link drop (#360), battery-boot brightness (#350), Beatport switch (#435) and offline library (#451).
- Fine Tempo `Shift` chord (PR #452), Hide Roll Triplets prompt (#448), Sync Guard (#447), LC6000 behind a hub (#436), PX effects on PRIME GO (#342).
- APFS read-only on a real 32-bit Gen-2 deck (PR #370), BeatGridX import (PR #445), NetEase swipe-left (row 622).
- Stems Manager and `Analyze Again?`: with Stems made by Engine DJ Desktop, the deck and EngineX, check the source labels, the Desktop warning for both actions, and loading the track while a warning is open. Check that Delete only removes, and that Recalculate removes the selected track's Stems and actually starts a new render. Compare the Console status with the deck; “analysis started” is not proof of a completed file (SC5000, PRIME 4 and, when available, AZ04).
- Analysis engine: with `Profile → Library → Analysis Engine` = `BeatGridX` on `JP07`, SC LIVE 4 and, when available, `SYSTEM ONE`, load a never-analyzed track from USB: no stock grid flashes, no audible interruption, the progress-bar waveform grows from the start, BPM / grid / key land and `isAnalyzed` is set; with `Engine` the result is stock. `Analyze Playlist` on an external drive.
- Color FX (all-in-one only): `Classic` and `New` by ear, `Dub Echo`, `Space` and `Filter` fast moves and a `Filter` → `Space` change; each new style once; back to `Classic`. MIXSTREAM PRO `Reverb` Sweep FX audible on `NH08` (and `NH08S` / `NH10` if at hand), other Sweep FX and Beat FX unchanged.
- #453: a physical SYSTEM ONE `Layout` page at UI Scale 75 % and 110 %.
- Player-side Stems: both swipes in the `Stems` list on a stemmed track, the refusal while it is loaded, the source label for Stems made by EngineX, the deck and Engine DJ Desktop, and the Stems job-name journal line (gap 39).
- Boot picture: after flashing the final image, the boot splash shows `5.4.0.3` (a deck push does not replace the splash partition).
- Standard `[NO AUTOMATED TEST]` items: manual dual-deck `MASTER` handoff, stock `LOAD` streaming playback, physical LED check.

## 5. Issues commented or closed
No issue notifications or closures in the RC1 run.

## 6. Build-host cleanup

Only RC1 run scratch is removed. The signed candidate and previous release baselines are retained.

---

## Appendix A. Regression checklist walk, per row (RC1)

Evidence: `go:` a Go package that passed `-race`; `py:` a Python test file whose suite passed; `suite:` a whole `unittest discover` suite; C and shell tests by file name. Notes: why a row is WARN; `gate (RC1)` where the row also counts the release gate; `+ deck step` where the row also has a `[NO AUTOMATED TEST]` real-deck step.

| Row | Status | Evidence in this run | Notes |
| --- | --- | --- | --- |
| 1 | PASS | py:test_ui_mod.py | + deck step |
| 2 | PASS | go:pkg/webui, py:test_ui_mod.py, test_shadow_master.c | - |
| 3 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 4 | PASS | py:test_ui_mod.py | - |
| 5 | PASS | py:test_ui_mod.py | - |
| 6 | PASS | go:pkg/providers, go:pkg/webui, test_rootfs_overlay.sh, test_stems_feature.c | gate (RC1); + deck step |
| 7 | PASS | test_rootfs_overlay.sh, test_stems_feature.c | gate (RC1) |
| 8 | PASS | test_rootfs_overlay.sh | - |
| 9 | PASS | suite:tools/az01-packer, py:test_ui_mod.py | - |
| 10 | PASS | py:test_ui_mod.py | - |
| 11 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 12 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 13 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 14 | PASS | go:pkg/enginedb, go:pkg/webui | - |
| 15 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 16 | WARN | go:pkg/webui, py:test_ui_mod.py, test_rootfs_overlay.sh | no py DeckTabs |
| 17 | PASS | py:test_rootfs_audit.py | gate (RC1) |
| 18 | WARN | go:pkg/webui, py:test_az01_packer.py, py:test_data_bundle.py, test_gen2_systemd_activate.sh:needs a real systemd container (podman --systemd); not run | test_gen2_systemd_activate.sh needs a real systemd container (podman --systemd); not run; gate (RC1) |
| 19 | PASS | py:test_ui_mod.py, test_rootfs_overlay.sh | - |
| 20 | PASS | py:test_ui_mod.py | gate (RC1) |
| 21 | WARN | go:pkg/webui, py:test_ui_mod.py | no py SplashScreen; gate (RC1) |
| 22 | PASS | py:test_ui_mod.py, test_az04_hook.c | + deck step |
| 23 | WARN | test_fx_selector_native.c:harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run, test_pioneer_selector.c | test_fx_selector_native.c harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run |
| 24 | PASS | test_sclive4_bootstrap.sh, test_sclive_aux.c | - |
| 25 | PASS | go:cmd/enginex-installer, py:test_data_bundle.py, test_sclive4_bootstrap.sh, test_stems_feature.c | - |
| 26 | PASS | go:pkg/enginedb, go:pkg/prolink, go:pkg/rekordbox, test_rootfs_overlay.sh, test_edisksd_hook.c | gate (RC1) |
| 27 | PASS | go:pkg/mods, go:pkg/webui, py:test_mods.py | - |
| 28 | WARN | go:pkg/webui, py:test_fx_ms_ui.py, test_fx_selector_sandbox.sh:harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run, test_fx_selector.sh, test_px_off_golden.c | no py test_master_golden; test_fx_selector_sandbox.sh harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run |
| 29 | PASS | py:test_ui_mod.py | - |
| 30 | PASS | py:test_ui_mod.py, test_az04_hook.c, test_stems_feature.c | gate (RC1) |
| 31 | WARN | go:internal/cli, go:pkg/webui, py:test_az01_packer.py, py:test_data_bundle.py, py:test_ui_mod.py, test_rootfs_overlay.sh, test_gen2_systemd_activate.sh:needs a real systemd container (podman --systemd); not run, test_timesync_sandbox.sh:harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run | test_gen2_systemd_activate.sh needs a real systemd container (podman --systemd); not run; test_timesync_sandbox.sh harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run |
| 32 | PASS | go:internal/testlibrary, py:test_ui_mod.py, test_rootfs_overlay.sh | gate (RC1); + deck step |
| 33 | PASS | go:pkg/webui, py:test_ui_mod.py, test_boot_safety.sh, test_rootfs_overlay.sh | gate (RC1) |
| 34 | WARN | go:internal/audioheader, go:pkg/bridge, go:pkg/compat, go:pkg/enginedb | no Go TestIssue178MP3OffsetClassesAndExistingLibraryResync |
| 35 | PASS | suite:tools/az01-packer, py:test_ui_mod.py | - |
| 36 | PASS | test_rootfs_overlay.sh, test_stems_feature.c | - |
| 37 | PASS | go:pkg/mods, py:test_mods.py, test_mods_chroot.sh | - |
| 38 | PASS | py:test_ui_mod.py, test_az04_hook.c, test_stems_feature.c | gate (RC1); + deck step |
| 39 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 40 | WARN | - | no automated test named |
| 41 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 42 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 43 | PASS | go:docs/mods/src/dmx-studio, go:pkg/mods, go:pkg/webui, py:test_ui_mod.py, test_mods_chroot.sh | + deck step |
| 44 | PASS | test_edisksd_hook.c | - |
| 45 | PASS | go:pkg/webui, test_edisksd_hook.c | - |
| 46 | WARN | suite:tools/az01-packer, go:pkg/bridge, go:pkg/webui, py:test_ui_mod.py | no Go TestLibraryStatusEndpointAndSkeletonRejection; no Go TestHasPopulatedLibrary |
| 47 | PASS | test_edisksd_hook.c | - |
| 48 | PASS | test_edisksd_hook.c | - |
| 49 | WARN | go:pkg/bridge | no Go TestLargeLibraryGetsItsCuesLoopsAndGridOnTheNextMount; no Go TestLargeMountIncrementalSyncAddsNewTracksAndPlaylists_GL011; no Go TestLargeLibraryResumesAndHealsAnOldStamp |
| 50 | PASS | suite:tools/az01-packer, py:test_ui_mod.py | gate (RC1) |
| 51 | PASS | go:pkg/broadcast, go:pkg/webui | - |
| 52 | PASS | go:pkg/prolink | - |
| 53 | PASS | go:pkg/prolink, go:pkg/webui | - |
| 54 | PASS | go:pkg/prolink, go:pkg/webui, py:test_ui_mod.py | + deck step |
| 55 | PASS | go:pkg/webui, py:test_ui_mod.py | gate (RC1) |
| 56 | PASS | go:pkg/providers, go:pkg/webui | + deck step |
| 57 | PASS | go:cmd/enginex-installer, go:pkg/webui, test_sclive4_bootstrap.sh | - |
| 58 | PASS | suite:tools/splash, py:test_splash_tool.py | - |
| 59 | PASS | go:pkg/deemixclient | - |
| 60 | PASS | go:internal/stems | - |
| 61 | PASS | go:cmd/enginex-relay, go:internal/stems | - |
| 62 | PASS | go:internal/stems, go:pkg/webui | - |
| 63 | PASS | suite:tools/stems, py:test_worker.py | - |
| 64 | PASS | go:pkg/providers | - |
| 65 | PASS | go:pkg/providers | - |
| 66 | PASS | go:pkg/prolink | - |
| 67 | PASS | go:internal/stems, go:pkg/webui, py:test_worker.py | - |
| 68 | PASS | py:test_ui_mod.py | + deck step |
| 69 | PASS | py:test_ui_mod.py, test_stems_feature.c | gate (RC1); + deck step |
| 70 | PASS | test_edisksd_hook.c | - |
| 71 | PASS | test_edisksd_hook.c | - |
| 72 | PASS | go:pkg/enginedb, go:pkg/webui | - |
| 73 | PASS | go:pkg/enginedb | - |
| 74 | PASS | go:pkg/webui | - |
| 75 | PASS | go:pkg/webui | - |
| 76 | PASS | go:pkg/webui | - |
| 77 | PASS | go:pkg/webui, test_rootfs_overlay.sh | - |
| 78 | PASS | go:pkg/webui | - |
| 79 | PASS | go:pkg/webui, py:test_data_bundle.py | - |
| 80 | PASS | go:pkg/webui | gate (RC1) |
| 81 | PASS | go:pkg/broadcast | - |
| 82 | PASS | go:pkg/dbhealer | - |
| 83 | PASS | test_rootfs_overlay.sh | - |
| 84 | PASS | py:test_data_bundle.py | - |
| 85 | PASS | go:pkg/broadcast | - |
| 86 | PASS | py:test_data_bundle.py, test_gen2_img.c | - |
| 87 | PASS | go:cmd/enginex-installer | - |
| 88 | PASS | go:cmd/enginex-installer, py:test_data_bundle.py | - |
| 89 | PASS | py:test_data_bundle.py | - |
| 90 | PASS | test_edisksd_hook.c | - |
| 91 | PASS | test_stems_feature.c | - |
| 92 | PASS | py:test_data_bundle.py | - |
| 93 | PASS | go:cmd/enginex-installer | - |
| 94 | PASS | go:cmd/enginex-installer | - |
| 95 | PASS | test_gen2_img.c | - |
| 96 | PASS | test_rootfs_overlay.sh | - |
| 97 | PASS | py:test_data_bundle.py | - |
| 98 | PASS | test_az04_hook.c | - |
| 99 | PASS | go:pkg/broadcast | - |
| 100 | PASS | go:pkg/broadcast, test_rootfs_overlay.sh | - |
| 101 | PASS | go:pkg/dbhealer | - |
| 102 | PASS | go:pkg/enginedb | - |
| 103 | PASS | go:pkg/webui | - |
| 104 | PASS | go:pkg/webui, test_rootfs_overlay.sh | - |
| 105 | PASS | test_edisksd_hook.c | - |
| 106 | PASS | test_edisksd_hook.c | - |
| 107 | PASS | test_edisksd_hook.c | - |
| 108 | PASS | test_edisksd_hook.c | - |
| 109 | WARN | go:pkg/bridge, go:pkg/enginedb | no Go TestConvertAtMountAppliesQueuedEdits |
| 110 | PASS | test_edisksd_hook.c | - |
| 111 | PASS | go:pkg/enginedb | - |
| 112 | PASS | go:pkg/webui | - |
| 113 | PASS | go:pkg/webui | - |
| 114 | PASS | go:pkg/webui | - |
| 115 | PASS | go:pkg/webui | - |
| 116 | PASS | suite:tools/az01-packer, py:test_docs_audit.py | - |
| 117 | PASS | suite:tools/az01-packer, py:test_docs_audit.py | - |
| 118 | PASS | suite:tools/az01-packer, py:test_docs_audit.py | - |
| 119 | PASS | suite:tools/az01-packer, py:test_docs_audit.py | - |
| 120 | PASS | go:internal/stems, go:pkg/webui | - |
| 121 | PASS | go:internal/stemsproc | - |
| 122 | PASS | go:internal/stems, go:pkg/webui | - |
| 123 | PASS | go:internal/stems | - |
| 124 | PASS | go:internal/stems | - |
| 125 | PASS | go:internal/stemsd | - |
| 126 | PASS | go:internal/stems | - |
| 127 | PASS | go:internal/stemsproc | - |
| 128 | PASS | suite:tools/stems, py:test_bh2_a9.py | - |
| 129 | PASS | suite:tools/stems, py:test_bh2_a9.py | - |
| 130 | PASS | go:pkg/webui | - |
| 131 | PASS | go:cmd/enginex-relay | - |
| 132 | PASS | go:pkg/webui | - |
| 133 | PASS | go:pkg/webui | - |
| 134 | PASS | suite:tools/az01-packer, py:test_docs_audit.py | - |
| 135 | PASS | go:pkg/webui | - |
| 136 | PASS | go:pkg/webui | - |
| 137 | PASS | go:internal/deezer | - |
| 138 | WARN | go:pkg/bridge | no Go TestSmallLibraryDeferredMountWritesPendingAndResumes |
| 139 | WARN | go:pkg/enginedb | no Go TestPlaylistHashIgnoresFastAndDatabaseDir |
| 140 | PASS | go:pkg/enginedb | - |
| 141 | PASS | go:pkg/webui | - |
| 142 | PASS | go:internal/deemixd | - |
| 143 | PASS | go:pkg/rekordbox | - |
| 144 | PASS | go:pkg/providers | - |
| 145 | PASS | go:pkg/providers | - |
| 146 | PASS | py:test_ui_mod.py | - |
| 147 | PASS | go:pkg/dbhealer | - |
| 148 | PASS | go:pkg/dbhealer | - |
| 149 | PASS | test_edisksd_hook.c | - |
| 150 | PASS | test_edisksd_hook.c | - |
| 151 | PASS | test_edisksd_hook.c | - |
| 152 | PASS | go:pkg/broadcast | - |
| 153 | PASS | go:pkg/broadcast | - |
| 154 | WARN | - | no Go TestLiveMP3DropsAListenerThatStoppedReading; no Go TestLiveMP3UsesExternalEncoder |
| 155 | PASS | go:pkg/broadcast | - |
| 156 | PASS | test_rootfs_overlay.sh | - |
| 157 | PASS | go:pkg/broadcast | - |
| 158 | PASS | go:pkg/broadcast | - |
| 159 | PASS | py:test_az01_packer.py | - |
| 160 | PASS | py:test_data_bundle.py | - |
| 161 | PASS | py:test_data_bundle.py | - |
| 162 | PASS | go:cmd/enginex-installer | - |
| 163 | PASS | go:pkg/webui | - |
| 164 | PASS | go:pkg/webui | - |
| 165 | PASS | py:test_ui_mod.py | - |
| 166 | PASS | go:pkg/rekordbox | - |
| 167 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 168 | WARN | go:pkg/webui, py:test_ui_mod.py | no py test_prepare_state_lifecycle |
| 169 | WARN | go:internal/testfixture, go:pkg/compat | no Go TestIssue233ReconcileCanceledLeavesLibraryUntouched; no Go TestIssue233ArtworkDeadlineCommitsProgressAndRetries; no Go TestIssue233StampBypassDoesNotReloadMigratedArtwork; no Go TestIssue233ExpiredIncrementalBudgetDoesNotReadEveryNewMP3; no Go TestIssue233LargeIncrementalExportDefersNewTracks |
| 170 | WARN | - | no Go TestIssue233CompletedV2LibraryReexportKeepsFinishedTracks; no Go TestIssue233LargeLegacyOffsetMigrationResumes; no Go TestIssue178MP3OffsetClassesAndExistingLibraryResync; no Go TestIssue233LargeSkeletonAndEngineAnalyzedResume; no Go TestIssue233UninspectedExistingOffsetStaysPending |
| 171 | PASS | suite:tools/az01-packer, py:test_ui_mod_bh2.py | - |
| 172 | PASS | suite:tools/az01-packer, py:test_ui_mod_bh2.py | - |
| 173 | PASS | suite:tools/az01-packer, py:test_ui_mod_bh2.py | - |
| 174 | PASS | suite:tools/az01-packer, py:test_ui_mod_bh2.py | - |
| 175 | PASS | suite:tools/az01-packer, py:test_ui_mod_bh2.py | - |
| 176 | PASS | suite:tools/az01-packer, py:test_ui_mod_bh2.py | - |
| 177 | PASS | suite:tools/az01-packer, py:test_ui_mod_bh2.py | - |
| 178 | PASS | suite:tools/az01-packer, py:test_ui_mod_bh2.py | - |
| 179 | PASS | suite:tools/az01-packer, py:test_ui_mod_bh2.py | - |
| 180 | PASS | go:pkg/webui, py:test_ui_mod.py, test_rootfs_overlay.sh | + deck step |
| 181 | PASS | py:test_fx_ms_ui.py, test_stems_feature.c | - |
| 182 | PASS | go:pkg/webui | - |
| 183 | PASS | go:pkg/webui, py:test_shadow_review.py, py:test_ui_mod.py | + deck step |
| 184 | PASS | go:pkg/webui | - |
| 185 | PASS | py:test_ui_mod.py | + deck step |
| 186 | PASS | py:test_ui_mod.py, test_rootfs_overlay.sh | + deck step |
| 187 | PASS | go:pkg/webui, test_bt_out.c, test_stems_feature.c | + deck step |
| 188 | PASS | py:test_ui_mod.py | + deck step |
| 189 | WARN | go:pkg/bridge, go:pkg/enginedb | no Go TestIssue264LargeExportWithMissingFilesResumesAndFinishes; no Go TestIssue264ResumeNeverDeadlocksOnExpiredDeadline |
| 190 | PASS | py:test_fx_ms_ui.py, test_rootfs_overlay.sh, test_ms_master_hook.c | + deck step |
| 191 | WARN | go:pkg/bridge, go:pkg/enginedb, go:pkg/webui | no Go TestBridgeDetailsBelongToLibraryPathAndDuration; no Go TestIssue272BridgeAnalysisCappedAndResumed; no Go TestIssue272BridgeAnalysisSizeCapped |
| 192 | PASS | go:pkg/webui | + deck step |
| 193 | PASS | go:pkg/webui | + deck step |
| 194 | PASS | py:test_ui_mod.py | - |
| 195 | WARN | go:pkg/enginedb, py:test_ui_mod.py | missing pkg/bridge/overview_maxima_test.go; missing pkg/enginedb/overview_progress_test.go; no Go TestOverviewProgressOutlastsOnlyAnImportThatKeepsIt; no Go TestFillOverviewMaximaCompletesEveryZeroTrailer; no Go TestImportByAnEarlierBuildIsCompletedAtTheNextInsert; no Go TestResumedImportCompletesOldOverviews; no Go TestOverviewBackfillCutShortGoesOnAtTheNextInsert; no Go TestOverviewBackfillGoesOnAfterTheRecordedTrack; no Go TestStampBypassCompletesOldOverviewsOnce; no Go TestOverviewBackfillStopsOnReadError; no Go TestFillOverviewMaximaKeepsWhatItCompletedBeforeTheDeadline; no Go TestOwnImportDoesNotScanACompletedLibraryAgain; no Go TestFillOverviewMaximaGoesOnWhereTheLastMountStopped; no Go TestOwnImportKeepsThePlaceOfTheBackfill; no Go TestFillOverviewMaximaReadsABatchAgainWhenItsPlaceWasNotRecorded; no Go TestOverviewProgressWithoutAGenerationGoesRound; no Go TestOwnImportDoesNotVouchForAPlaceRecordedWithoutAGeneration |
| 196 | PASS | go:pkg/enginedb, go:pkg/prolink | + deck step |
| 197 | WARN | go:pkg/broadcast, go:pkg/webui | no Go TestSavedShoutcastConfigDoesNotPushAndSaysSo; no Go TestUpdateMetadataSkipsAShoutcastTarget; no Go TestBroadcastAPIHasNoBitrateAndIgnoresOldClients; no Go TestConsoleIsFullyTrilingual; no Go TestConsoleBroadcastCardIsWAVOnly; + deck step |
| 198 | PASS | go:pkg/webui, py:test_shadow_review.py | + deck step |
| 199 | PASS | py:test_shadow_review.py | + deck step |
| 200 | PASS | py:test_ui_mod.py | - |
| 201 | PASS | py:test_data_bundle.py, py:test_ui_mod.py, test_rootfs_overlay.sh, test_qml_cache.c | + deck step |
| 202 | PASS | py:test_ui_mod.py, test_rootfs_overlay.sh | - |
| 203 | WARN | go:pkg/enginedb | missing pkg/bridge/overview_maxima_test.go; no Go TestOverviewsDoNotWaitForAnImportThatDoesNotFinish; no Go TestFillOverviewMaximaCompletesEveryZeroTrailer; no Go TestBackfillCompletesTheTracksEngineHasLoaded; + deck step |
| 204 | PASS | py:test_ui_mod.py | - |
| 205 | WARN | go:pkg/webui, py:test_ui_mod.py | no Go TestConsoleIsFullyTrilingual; + deck step |
| 206 | WARN | go:pkg/webui, py:test_ui_mod.py | no Go TestConsoleIsFullyTrilingual |
| 207 | WARN | go:internal/cli, go:pkg/bridge, go:pkg/enginedb, py:test_data_bundle.py, test_rootfs_overlay.sh | no Go TestConvertAtMountMP3GridsShareReadBudget; no Go TestConvertAtMountFixesEngineXMP3Grids; gate (RC1) |
| 208 | PASS | go:internal/stemsd, py:test_ui_mod.py, py:test_worker.py | + deck step |
| 209 | PASS | test_edisksd_hook.c | - |
| 210 | PASS | go:pkg/webui, py:test_settings_copy_ui.py | + deck step |
| 211 | WARN | go:internal/cli | no Go TestStagedLibrariesShareOneBudgetOfTheDrive; no Go TestStagingNeverCopiesADeckOfOurs; no Go TestStagingDropsLongUnseenPlayersForRoom; no Go TestStagingRemovesWhatNoImportCanUse; + deck step |
| 212 | PASS | py:test_ui_mod.py | + deck step |
| 213 | PASS | go:pkg/webui | + deck step |
| 214 | WARN | - | missing pkg/bridge/import_recreate_test.go; no Go TestLegacyImportMissingSourceRecordsUsesOwnedPaths; no Go TestLegacyImportPreservesEngineRowsAndEdits; + deck step |
| 215 | PASS | go:cmd/enginex-installer, go:cmd/enginex-sign, go:internal/releasesig, go:pkg/webui, py:test_release_manifest.py, py:test_ui_mod.py | + deck step |
| 216 | WARN | go:cmd/enginex-installer, py:test_data_bundle.py | no Go TestActivationFilesAcceptEitherAlsaName; + deck step |
| 217 | PASS | go:cmd/enginex-installer, py:test_data_bundle.py | - |
| 218 | WARN | go:cmd/enginex-installer, py:test_data_bundle.py | no py test_release_scripts_emit_28_artifacts_and_sha256sums; + deck step |
| 219 | WARN | - | missing pkg/bridge/overview_maxima_test.go; no Go TestOverviewsDoNotWaitForAnImportThatDoesNotFinish; no Go TestConvertAtMountMP3GridsShareReadBudget; no Go TestOverviewsDoNotWaitForAnExportThatIsStillBeingRead; no Go TestConvertAtMountKeepsOverviewDeadlineWhenImportFails; + deck step |
| 220 | PASS | test_boot_safety.sh | - |
| 221 | PASS | test_rootfs_overlay.sh | - |
| 222 | PASS | go:internal/stems | + deck step |
| 223 | PASS | go:pkg/broadcast, go:pkg/webui | - |
| 224 | PASS | py:test_az01_packer.py, py:test_data_bundle.py, test_rootfs_overlay.sh | + deck step |
| 225 | PASS | py:test_ui_mod_bh2.py | - |
| 226 | PASS | go:pkg/webui | - |
| 227 | PASS | py:test_ui_mod.py | - |
| 228 | PASS | go:pkg/broadcast | - |
| 229 | PASS | test_rt_budget.c | - |
| 230 | PASS | test_rt_callback.c | - |
| 231 | PASS | py:test_az01_packer.py, py:test_data_bundle.py, py:test_rename234_names.py, py:test_upgrade_contract.py | - |
| 232 | PASS | go:cmd/enginex-installer, go:internal/leave, go:pkg/webui, py:test_data_bundle.py | - |
| 233 | WARN | go:docs/mods/src/minimal-club-mode | no Go TestRename234PauseSavedUnderAnotherReleasesUnitIsUndone |
| 234 | PASS | go:pkg/broadcast, go:pkg/webui | - |
| 235 | PASS | py:test_az01_packer.py | gate (RC1) |
| 236 | PASS | go:pkg/webui, py:test_upgrade_contract.py | - |
| 237 | PASS | go:pkg/webui, py:test_ui_mod.py | + deck step |
| 238 | PASS | py:test_ui_mod.py | - |
| 239 | PASS | go:pkg/webui | - |
| 240 | WARN | go:pkg/bridge, go:pkg/enginedb, go:pkg/webui | no Go TestBridgeDetailsBelongToLibraryPathAndDuration; no Go TestEndToEndPDBAnalysisNFDIncrementalSmartMatch; no Go TestBridgeAnalysisRowsAreCompressedAndLossless; no Go TestUnpackAnalysisReadsPlainRowsAndBoundsSize; no Go TestPooledAnalysisWritersKeepRowsIndependent |
| 241 | WARN | go:pkg/bridge, go:pkg/enginedb | no Go TestLegacyIdentityDoesNotReadAnalysisPayload; no Go TestRepeatImportDoesNotReadUnneededAnalysis253; no Go TestLargePDBRepeatMountTimings253; no Go TestLargePDBPreparationProgress253 |
| 242 | PASS | go:pkg/webui | gate (RC1); + deck step |
| 243 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 244 | PASS | go:internal/stems, go:internal/stemsproc | - |
| 245 | PASS | go:internal/stems | + deck step |
| 246 | WARN | py:test_ui_mod.py | no py test_ui_mod_bh2; no py test_ui_perf |
| 247 | PASS | py:test_ui_mod.py | - |
| 248 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 249 | PASS | py:test_ui_mod.py | - |
| 250 | PASS | py:test_ui_mod.py | - |
| 251 | PASS | py:test_ui_mod.py | - |
| 252 | PASS | go:pkg/webui, py:test_data_bundle.py, py:test_ui_mod.py, test_rootfs_overlay.sh | - |
| 253 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 254 | PASS | go:pkg/webui | - |
| 255 | PASS | go:cmd/enginex-relay, go:pkg/providers, go:pkg/webui, py:test_ui_mod.py, py:test_ui_perf.py | - |
| 256 | PASS | py:test_az01_packer.py | gate (RC1) |
| 257 | PASS | py:test_ui_mod.py | - |
| 258 | PASS | test_rootfs_overlay.sh | - |
| 259 | PASS | go:pkg/deemixclient, go:pkg/webui | - |
| 260 | PASS | go:pkg/webui | - |
| 261 | PASS | go:pkg/webui, py:test_ui_mod.py, py:test_ui_mod_shift_view.py | - |
| 262 | WARN | - | no Go TestIssue272CompactLegacyAndBounds; no Go TestIssue272CompactConsumerFields; no Go TestIssue272CompactRowSize; no Go TestIssue272CompactPWV5FallbackAndEmpty; no Go TestBridgeDetailsReadCompactRows; no Go TestIssue272CompactLibraryFitsCap |
| 263 | WARN | - | no automated test named |
| 264 | WARN | - | no automated test named |
| 265 | PASS | py:test_ui_mod.py | - |
| 266 | WARN | go:pkg/rekordbox, go:pkg/webui | no Go TestWriteBackCuesPullOutMidWriteLeavesOriginalIntact; no Go TestWriteBackCuesEndToEndAndBridgeFastReinsert |
| 267 | WARN | go:pkg/enginedb, go:pkg/webui | no Go TestFillOverviewMaximaSlowWriteProgressesAcrossMountBudgets |
| 268 | WARN | test_reverb_sandbox.sh:harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run, test_reverb_time.c, test_stems_feature.c | test_reverb_sandbox.sh harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run; gate (RC1); + deck step |
| 269 | PASS | go:pkg/webui, py:test_ui_mod.py, test_jet_flanger.c | + deck step |
| 270 | PASS | py:test_ui_mod_shift_view.py | - |
| 271 | PASS | go:docs/mods/src/minimal-club-mode, go:docs/mods/src/sampler-sequencer, py:test_mods.py | + deck step |
| 272 | PASS | py:test_ui_mod.py, test_overview_maxima.c | - |
| 273 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 274 | PASS | py:test_spotify_review.py, py:test_ui_mod.py, py:test_ui_mod_bh2.py | - |
| 275 | PASS | py:test_ui_mod.py | - |
| 276 | WARN | go:pkg/webui, py:test_ui_mod.py | no py test_device_tab_and_jog_wheel_patches_on_530_and_504_compat |
| 277 | PASS | py:test_shadow_review.py, py:test_ui_mod.py | - |
| 278 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 279 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 280 | PASS | go:cmd/enginex-installer, py:test_data_bundle.py | - |
| 281 | PASS | py:test_data_bundle.py, test_rootfs_overlay.sh, test_edisksd_hook.c | - |
| 282 | PASS | go:pkg/webui | - |
| 283 | WARN | go:pkg/webui | no Go TestRekordboxCacheSharesTheDrivesStagingBudget |
| 284 | PASS | go:pkg/webui | - |
| 285 | PASS | py:test_mods.py | - |
| 286 | PASS | go:pkg/webui, py:test_data_bundle.py, test_gen2_ssh_password.sh | - |
| 287 | WARN | py:test_ui_mod.py | no py test_a_tap_with_every_deck_playing_says_so; no py test_busy_message_shows_on_the_swipe_that_found_every_deck_playing |
| 288 | PASS | py:test_data_bundle.py, test_edisksd_hook.c | - |
| 289 | PASS | py:test_ui_mod.py | - |
| 290 | PASS | py:test_ui_mod.py | - |
| 291 | PASS | py:test_ui_mod.py | - |
| 292 | PASS | py:test_ui_mod.py | - |
| 293 | PASS | py:test_ui_mod.py | - |
| 294 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 295 | PASS | go:pkg/providers, go:pkg/webui | - |
| 296 | WARN | go:internal/cli, go:pkg/bridge, go:pkg/webui, py:test_ui_mod.py | no Go TestIssue301FirstImportPastTheMountWindowFinishesInTheBackground; no Go TestIssue301SkeletonChangedDuringTheImportIsKept; no Go TestLibraryStatusEndpointAndSkeletonRejection; no Go TestMountImportPreservesConcurrentEngineWrite; no Go TestHasPopulatedLibrary; no Go TestIssue301LargeFirstImportRepeatMounts253; no Go TestIssue301StageDroppedForALibraryOfItsOwn; no Go TestIssue301EjectOrKillKeepsTheFinishedPasses; no py test_eject_stops_the_background_import |
| 297 | WARN | go:pkg/bridge, go:pkg/enginedb | no Go TestIssue301TrustPathsSkipsTheLookup; no Go TestMountPastItsReadBudgetStillImportsPlaylists; no Go TestIssue301BulkFastImportIsTheOrdinaryLibrary; no Go TestIssue301FastCuesFromTheExportDatabase; no Go TestSmallLibraryDeferredMountWritesPendingAndResumes; no Go TestLargeLibraryGetsItsCuesLoopsAndGridOnTheNextMount; no Go TestLargeLibraryResumesAndHealsAnOldStamp; no Go TestIssue301LargeFirstImportRepeatMounts253; no Go TestIssue301BulkRefusesTheLiveLibrary |
| 298 | WARN | go:pkg/bridge | no Go TestIssue301FirstImportPastTheMountWindowFinishesInTheBackground; no Go TestDefaultMountCompressionThroughputDelta; no Go TestIssue301UpdateLeavesALibraryEngineChanged; no Go TestIssue301UpdateCarriesWhatEngineWroteMeanwhile; no Go TestIssue301EjectOrKillKeepsTheFinishedPasses |
| 299 | WARN | go:internal/cli, py:test_ui_mod.py | no py test_only_an_eject_marks_the_stick; no py test_removal_detaches_a_view_in_use |
| 300 | PASS | go:docs/mods/src/cpu-ram-monitor, go:pkg/mods, py:test_mods.py | - |
| 301 | PASS | go:internal/cli, go:pkg/prolink, py:test_ui_mod.py | + deck step |
| 302 | PASS | go:pkg/prolink, go:pkg/webui | + deck step |
| 303 | WARN | py:test_ui_mod.py | no py test_grid_is_fitted_above_the_bottom_row_on_5_3_0_only |
| 304 | WARN | go:pkg/webui, py:test_fx_ms_ui.py, test_colorfx_native.c:harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run, test_color_fx_hook.c, test_ms_master_hook.c, test_rt_callback.c | test_colorfx_native.c harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run; + deck step |
| 305 | PASS | go:cmd/enginex-installer, test_backend.sh | - |
| 306 | PASS | go:pkg/prolink, go:pkg/webui, py:test_rekordbox_rows.py, test_rekordbox_unwind.sh | - |
| 307 | PASS | py:test_ui_mod.py | - |
| 308 | PASS | py:test_ui_mod.py | - |
| 309 | WARN | - | no automated test named |
| 310 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 311 | PASS | go:pkg/providers, go:pkg/webui | - |
| 312 | WARN | go:pkg/dbhealer, test_rootfs_overlay.sh | no Go TestDebloatRuntimeLeavesIRQsAndSetsWiFiAndEthernet; + deck step |
| 313 | PASS | py:test_ui_mod.py | - |
| 314 | PASS | go:internal/cli, go:pkg/prolink, go:pkg/webui, py:test_ui_mod.py | - |
| 315 | PASS | py:test_settings_copy_ui.py | - |
| 316 | PASS | py:test_ui_mod.py | + deck step |
| 317 | PASS | py:test_ui_mod.py | - |
| 318 | WARN | go:pkg/wifi, test_rootfs_overlay.sh | no Go TestDebloatUsesSuiteOnlyWhenStockIWMissing; no Go TestWiFiPowerSaveWaitsForUpAndAppliesOnce |
| 319 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 320 | PASS | test_profile_sso.c | - |
| 321 | PASS | go:pkg/webui | - |
| 322 | PASS | go:cmd/enginex-installer | - |
| 323 | PASS | py:test_ui_mod.py | - |
| 324 | PASS | go:pkg/webui, py:test_ui_mod.py | + deck step |
| 325 | PASS | go:pkg/prolink, go:pkg/webui, py:test_rekordbox_analysis.py, test_rekordbox_analysis.c | + deck step |
| 326 | PASS | py:test_rekordbox_analysis.py, test_rekordbox_analysis.c | + deck step |
| 327 | PASS | go:pkg/webui, test_shadow_analysis.c, test_stems_feature.c | - |
| 328 | PASS | py:test_ui_mod.py | - |
| 329 | PASS | py:test_ui_mod.py | + deck step |
| 330 | PASS | go:pkg/mods, py:test_mods.py | + deck step |
| 331 | PASS | test_boot_safety.sh | - |
| 332 | WARN | py:test_hook_feature_coverage.py | no py test_analysis_dispatch |
| 333 | WARN | - | no Go TestAACGridMigratesAnUnchangedV2Export; no Go TestRekordboxLinkAnalysisIsRbBridgesForTheSameTrack |
| 334 | PASS | go:pkg/prolink, go:pkg/webui | - |
| 335 | PASS | go:pkg/webui | - |
| 336 | PASS | test_rekordbox_analysis.c | - |
| 337 | WARN | go:internal/audioheader, go:pkg/webui | no Go TestInfoLavcLinkOffsetKeepsUSBCorrectionSeparate |
| 338 | PASS | py:test_ui_mod.py, py:test_ui_perf.py | - |
| 339 | WARN | - | no automated test named |
| 340 | PASS | go:pkg/webui | - |
| 341 | PASS | go:pkg/webui | - |
| 342 | PASS | test_rekordbox_analysis.c | - |
| 343 | PASS | test_rekordbox_analysis.c | - |
| 344 | PASS | test_shadow_analysis.c | - |
| 345 | PASS | test_hook_features.c, test_shadow_position_follow.c, test_stems_feature.c | - |
| 346 | WARN | go:internal/audioheader, go:pkg/bridge, go:pkg/enginedb, go:pkg/webui | missing pkg/bridge/one_offset_rule_test.go; no Go TestIssue178MP3OffsetClassesAndExistingLibraryResync; no Go TestRekordboxLinkAnalysisIsRbBridgesForTheSameTrack |
| 347 | PASS | go:pkg/enginedb, go:pkg/webui | - |
| 348 | PASS | go:pkg/webui | - |
| 349 | PASS | go:internal/installer/usb | - |
| 350 | WARN | - | no automated test named |
| 351 | PASS | test_edisksd_hook.c | - |
| 352 | PASS | test_dsp_smooth.c | - |
| 353 | WARN | go:pkg/bridge | no Go TestUpdateKeepsTheTracksOfAStickListedFromItsExport; no Go TestUpdateStillRemovesWhatIsGone; no Go TestUpdateKeepsTheTracksWhoseFilesCannotBeFound |
| 354 | PASS | py:test_ui_mod.py | - |
| 355 | PASS | go:pkg/webui, py:test_fx_ms_ui.py | - |
| 356 | WARN | go:pkg/bridge | no Go TestUpdatePublishComparesOnlyTheTracksEngineWrote; no Go TestOneOffsetRuleStagedUpdateCorrectsARowEngineHasLoaded; no Go TestUpdatePublishComparesEveryTrackOfALibraryWithoutDates; no Go TestUpdatePublishOnADeckWhoseClockIsBehindTheLibrary; no Go TestIssue301UpdateCarriesWhatEngineWroteMeanwhile |
| 357 | PASS | py:test_ui_mod.py | - |
| 358 | PASS | go:pkg/webui | - |
| 359 | WARN | go:pkg/bridge | no Go TestLargeReexportKeepsDeckCueWhenBridgeAnalysisCapped |
| 360 | PASS | go:pkg/webui | - |
| 361 | PASS | go:pkg/webui | - |
| 362 | WARN | go:pkg/bridge, go:pkg/enginedb | no Go TestRGBOverview |
| 363 | PASS | py:test_ui_mod.py | - |
| 364 | PASS | go:pkg/prolink | - |
| 365 | PASS | go:pkg/webui | - |
| 366 | PASS | go:pkg/webui | - |
| 367 | PASS | py:test_ui_mod.py | - |
| 368 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 369 | PASS | go:pkg/webui | - |
| 370 | PASS | py:test_ui_mod.py | - |
| 371 | WARN | go:pkg/bridge, go:pkg/enginedb, go:pkg/webui | no Go TestWriteBackCuesFailureBeforeSecondRenameLeavesStickUntouched; no Go TestWriteBackTrackMetadataToPDBAndOneLibrary |
| 372 | PASS | py:test_ui_mod.py | + deck step |
| 373 | WARN | go:internal/cli, go:pkg/bridge, go:pkg/rekordbox, go:pkg/webui, test_edisksd_hook.c | no Go TestIssue321EditIsFoundAndOnlyItIsRead; no Go TestIssue321AMarkLineThroughASymbolicLinkStaysInsideTheMount; no Go TestIssue321OneLogLinePerPass; no Go TestIssue321AStickThatHangsAtInsertHoldsOnlyItself; no Go TestIssue321TheNextInsertRemovesStagedCopies; no Go TestIssue321WatcherWritesAQuietTimeAfterEnginesLastWrite; no Go TestIssue321WatcherWaitsForAConversionAndLeavesAnEjectToItsPass; no Go TestIssue321AnExportPutBackFromItsOriginalIsWrittenAgain; no Go TestIssue321ReplacedFileStaysAllocatedUntilTheNewEntryIsSynced; no Go TestIssue321AStickWithStaleEntriesIsNotWrittenUntilADiskCheck; no Go TestWriteBackCuesRestoresMP3RekordboxOffsetAndSkipsUntouched; no Go TestIssue321UntouchedTracksAreNotRead; no Go TestWriteBackCuesDetectsActiveLoopDeactivation; no Go TestIssue321BackupDirectoriesAreMadeBeforeTheMark; no Go TestIssue321AStagedFilesDirectoryIsSyncedBeforeTheFile; no Go TestIssue321ARefusedFirstPassLeavesTheStickAsItWas; no Go TestIssue321WatcherPassCutAtEveryWriteStep; no Go TestIssue321EjectDuringTheFinalPassFailsVisiblyAndTheNextOneWorks; no Go TestIssue321ARenameCutThatLeftATargetMissingIsPutBack; no Go TestWriteBackCuesDotPioneerMacOSStickAndExactPadSlots; no Go TestIssue321AStagedCopyCutAnywhereIsNotPutBack; no Go TestIssue321WatcherPassCutAtEveryWriteStepOfExportPDB; + deck step |
| 374 | PASS | go:pkg/webui | - |
| 375 | PASS | py:test_ui_mod.py | - |
| 376 | WARN | go:pkg/bridge, go:pkg/enginedb, go:pkg/webui | no Go TestWriteBackCuesFailureBeforeSecondRenameLeavesStickUntouched; no Go TestWriteBackTrackMetadataToPDBAndOneLibrary |
| 377 | PASS | go:pkg/webui, test_rootfs_overlay.sh | - |
| 378 | PASS | py:test_ui_mod.py | + deck step |
| 379 | PASS | py:test_ui_mod.py | + deck step |
| 380 | PASS | go:pkg/webui | - |
| 381 | PASS | py:test_ui_mod.py | - |
| 382 | WARN | go:pkg/bridge, go:pkg/enginedb, go:pkg/rekordbox, go:pkg/webui | no Go TestIssue253StateRowNamesTheANLZFilesInsteadOfCopyingTheWaveform; no Go TestIssue253PacedReadsLeaveTheRestOfTheFileUnread; no Go TestIssue253FastPublishStartsTheBackgroundUpdate; no Go TestIssue253MountReadsNoANLZFileForTheWaveformCopies; no Go TestIssue253CutInPlaceUpdate; no Go TestIssue253GateIsTheDetailReader; no Go TestIssue253StateStaysWithinAPerTrackBudget; no Go TestIssue253QuickUpdateLeavesAMovedTrackToTheUpdate; no Go TestIssue253ReexportShowsItsPlaylistsAndNewTracksAtTheMount; no Go TestIssue253SmallUpdateOfALargeLibraryIsReadInPlace; no Go TestIssue253ReexportTooLargeForTheMountPublishesItsListFirst; no Go TestIssue253GateReadsTheFileAsTheDisplayDoes; no Go TestIssue253QuickUpdateThatDoesNotFitWritesNothing; no Go TestIssue253QuickUpdateEstimateIsTheDecks; no Go TestIssue253CutListFirstUpdate; no Go TestIssue253UpdateLeavesTheWaveformCopiesBehind; no Go TestIssue253CutStagedUpdate; no Go TestIssue253ChecksArePacedAndStopCleanly; no Go TestIssue253CutMountOnlyUpdate; no Go TestIssue253ImportLeavesTheEXTWaveformsUnread; no Go TestIssue253BrokenANLZKeepsItsWaveformRow |
| 383 | WARN | go:pkg/bridge | no Go TestIssue253QuickUpdateEstimateIsTheDecks; no Go TestIssue253StateStaysWithinAPerTrackBudget; + deck step |
| 384 | WARN | - | no automated test named |
| 385 | WARN | - | no automated test named |
| 386 | WARN | - | no automated test named |
| 387 | WARN | - | no automated test named |
| 388 | WARN | - | no automated test named |
| 389 | WARN | - | no automated test named |
| 390 | WARN | - | no automated test named |
| 391 | WARN | - | no automated test named |
| 392 | PASS | go:pkg/webui | - |
| 393 | PASS | py:test_ui_mod.py | - |
| 394 | WARN | test_colorfx_property.c:harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run, test_fx_selector_sandbox.sh:harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run, test_color_fx_hook.c | test_colorfx_property.c harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run; test_fx_selector_sandbox.sh harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run |
| 395 | WARN | py:test_ui_mod.py, test_led_brightness_sandbox.sh:harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run, test_az04_hook.c | test_led_brightness_sandbox.sh harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run |
| 396 | WARN | - | no automated test named |
| 397 | WARN | - | no automated test named |
| 398 | PASS | go:docs/mods/src/jog-logo-studio, go:docs/mods/src/midi-controller-mapper, go:docs/mods/src/minimal-club-mode | - |
| 399 | WARN | go:pkg/webui, py:test_ui_mod.py, test_console_link_sandbox.sh:harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run | test_console_link_sandbox.sh harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run; + deck step |
| 400 | WARN | go:pkg/webui, py:test_ui_mod.py, test_console_link_sandbox.sh:harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run | test_console_link_sandbox.sh harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run; + deck step |
| 401 | WARN | py:test_ui_mod.py | no py test_the_offline_playlist_mark_follows_the_selected_service_on_530_only; + deck step |
| 402 | PASS | py:test_ui_mod.py | + deck step |
| 403 | PASS | py:test_ui_mod.py | - |
| 404 | PASS | go:pkg/webui | - |
| 405 | PASS | py:test_ui_mod.py | - |
| 406 | PASS | go:pkg/dbhealer, go:pkg/enginedb | - |
| 407 | PASS | go:pkg/webui, py:test_az01_packer.py, test_rootfs_overlay.sh, test_data_full_sandbox.sh | - |
| 408 | PASS | py:test_ui_mod.py | - |
| 409 | PASS | go:pkg/webui, py:test_ui_mod.py, py:test_ui_mod_shift_view.py, py:test_layout_notes.py, test_beatjump_pads_sandbox.sh, test_controller_qml_compile.sh | - |
| 410 | WARN | go:pkg/bridge | no Go TestQuickUpdateAndFullUpdateKeepStableIDsAndUUIDWhenSourceIDsShift; no Go TestStripShiftedForeignCuesPreservesOwnDeckCues; no Go TestIssue321AnalysisOnlyChangeSkipsExportDecrypt; no Go TestMergeEngineCuesPreservesLegacyMP3OffsetDrift; no Go TestImportedRecordChangedTreatsOpaqueFingerprintAsChanged; no Go TestResolveRekordboxTrackUsesPathBeforeShiftedID; no Go TestTrackRekordboxOffsetRejectsUnreadableMP3AndMP4; no Go TestResolveRekordboxTrackRejectsIDWithDifferentPath; no Go TestWriteBackStampReason; no Go TestInvalidateUnsyncedEditsKeepsWrittenAndDropsEdited; no Go TestWriteBackAnalysisOnlyBeatDataChangeSkipsDecrypt; no Go TestIssue321AStickThatHangsAtInsertHoldsOnlyItself; no Go TestMergeEngineCuesClampAtZeroPreserved |
| 411 | WARN | go:pkg/bridge, go:pkg/enginedb | no Go TestMigrateArtworkUsesCoveringHashIndex; no Go TestRGBVerifiedCacheAndCountMissing; no Go TestConvertAtMountKeepsOverviewDeadlineWhenImportFails; no Go TestConvertAtMountHandsOffBeforeHookKillWhenPruneConsumesBudget; no Go TestPruneRGBOverviewsRespectsMountBudget; no Go TestStageImportAndUpdateKeepOverviewProgressAndFastIndex |
| 412 | WARN | go:pkg/bridge | no Go TestReconcileOwnedContextRejectsMismatchedIDOwnership; no Go TestReconcileOwnedContextDoesNotWalkKnownTrackDirectories; no Go TestQuickUpdateFoldsSecondaryCaseSpelling |
| 413 | WARN | go:pkg/bridge | no Go TestDualExportDropsGhostEmptyRootPlaylistsAbsentFromPDB |
| 414 | WARN | go:pkg/bridge, go:pkg/enginedb, go:pkg/rekordbox, go:pkg/webui, py:test_ui_mod.py | no Go TestBackgroundPassOptionsIdleVsPlaying; no Go TestConfirmedRefsSkipsPacingWhenIdleAndPacesWhenPlaying; no Go TestPriorityImportsTargetTrackFirstInBackground; no Go TestPublishGeneratesAndPreservesRGBOverviews; no Go TestRGBVerifiedCacheAndCountMissing; no Go TestImportInBackgroundConsumesAndAcksPriority; no Go TestPublishRemovesRGBOverviewsOfAnotherTrack; no Go TestOrderTracksForPreparePriorityThenPathSorted; no Go TestPruneRGBOverviewsAgainstThePreviousLibrary |
| 415 | WARN | test_boot_safety.sh, test_issue311_firstboot.sh:needs the v5.3.0.5-r1 release assets (ISSUE311_RELEASE_ASSETS); not run, test_rootfs_overlay.sh, test_sclive4_bootstrap.sh | test_issue311_firstboot.sh needs the v5.3.0.5-r1 release assets (ISSUE311_RELEASE_ASSETS); not run |
| 416 | PASS | go:pkg/rbstate, py:test_rekordbox_analysis.py, py:test_rekordbox_stage.py, test_rekordbox_stage.c, test_stems_feature.c | + deck step |
| 417 | PASS | py:test_ui_mod.py, py:test_ui_mod_shift_view.py, test_beatjump_pads_sandbox.sh, test_controller_qml_compile.sh | - |
| 418 | PASS | go:pkg/webui, test_integrate.sh, test_shadow_analysis.c | - |
| 419 | PASS | go:pkg/webui, py:test_ui_mod.py, test_shadow_analysis.c, test_stems_feature.c | - |
| 420 | PASS | go:pkg/webui, py:test_ui_mod.py | + deck step |
| 421 | PASS | go:pkg/webui | - |
| 422 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 423 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 424 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 425 | WARN | go:internal/cli, go:pkg/webui, go:pkg/wifi | no Go TestWiFiPowerSaveReappliesAfterDownUp; no Go TestWiFiPowerSaveRetriesAfterTransientError; no Go TestWiFiPowerSaveReappliesOnInterfaceIndexChange; no Go TestWiFiPowerSaveReappliesWhenKernelResetsPowerSaveOn; no Go TestWiFiPowerSaveUsesStockIW; no Go TestWiFiPowerSaveWaitsForUpAndAppliesOnce; + deck step |
| 426 | PASS | go:pkg/dbhealer | - |
| 427 | PASS | go:pkg/dbhealer, test_uuid_overview_hook.c | - |
| 428 | WARN | go:internal/cli, go:pkg/bridge, go:pkg/dbhealer, go:pkg/enginedb | no Go TestArtworkIsServedToOtherDecks; no Go TestHealedArtworkKeepsBridgeDeduplication |
| 429 | PASS | go:internal/cli, go:pkg/dbhealer | - |
| 430 | PASS | go:pkg/dbhealer, test_edisksd_hook.c | - |
| 431 | PASS | py:test_rename234_names.py, py:test_ui_mod.py, py:test_ui_perf.py, test_controller_qml_compile.sh | + deck step |
| 432 | PASS | go:pkg/webui, py:test_hook_feature_coverage.py, py:test_ui_mod.py, test_rootfs_overlay.sh, test_sclive4_bootstrap.sh, test_az04_hook.c, test_hook_features.c, test_stems_feature.c | + deck step |
| 433 | PASS | test_hide_title_stems.c | - |
| 434 | PASS | test_az04_hook.c, test_hook_features.c, test_rt_budget.c, test_rt_callback.c, test_s12_recorder_buffer.c | - |
| 435 | PASS | test_s9_autoloop_sync.c | - |
| 436 | PASS | test_hook_features.c, test_waveform_guard.c | - |
| 437 | PASS | test_dsp_smooth.c, test_rt_budget.c, test_rt_callback.c, test_s13_audio_guards.c | - |
| 438 | PASS | test_az04_hook.c, test_hook_features.c, test_rt_budget.c, test_rt_callback.c, test_s8_flac_guard.c | - |
| 439 | PASS | go:internal/cli, go:pkg/bridge, go:pkg/dbhealer, go:pkg/enginedb, go:pkg/rbstate, go:pkg/webui | - |
| 448 | WARN | py:test_ui_mod.py | no Go TestEvent |
| 449 | PASS | go:pkg/compat, go:pkg/providers, go:pkg/webui, py:test_ui_mod.py | - |
| 450 | PASS | go:pkg/webui | - |
| 451 | WARN | go:pkg/webui, py:test_fx_ms_ui.py, py:test_settings_click_e4.py, py:test_ui_mod.py, py:test_ui_perf.py, test_controller_qml_compile.sh, test_fx_selector_sandbox.sh:harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run, test_led_brightness_sandbox.sh:harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run, test_settings_click_restart_sandbox.sh:harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run, test_settings_click_sandbox.sh:harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run | test_fx_selector_sandbox.sh harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run; test_led_brightness_sandbox.sh harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run; test_settings_click_restart_sandbox.sh harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run; test_settings_click_sandbox.sh harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run |
| 452 | WARN | go:pkg/webui, py:test_docs_audit.py, py:test_rename234_names.py, py:test_search_fields.py, py:test_settings_click_e4.py, py:test_ui_mod.py, py:test_ui_perf.py, test_controller_qml_compile.sh, test_search_fields_sandbox.sh:harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run | test_search_fields_sandbox.sh harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run; + deck step |
| 453 | PASS | go:pkg/dbhealer, go:pkg/enginedb | - |
| 454 | PASS | go:internal/cli, go:pkg/dbhealer, go:pkg/enginedb, go:pkg/rbstate | + deck step |
| 455 | PASS | go:pkg/webui, py:test_ui_mod.py, test_controller_qml_compile.sh | - |
| 456 | PASS | go:pkg/webui, test_rootfs_overlay.sh, test_rt_callback.c, test_s13_audio_guards.c | - |
| 457 | PASS | go:internal/cli, go:internal/deemixd, go:internal/stemsproc, go:pkg/resourceguard, go:pkg/webui, py:test_data_bundle.py, test_rootfs_overlay.sh | - |
| 458 | PASS | go:pkg/webui, py:test_ui_mod.py, py:test_phase_meter.py | - |
| 459 | PASS | go:pkg/bridge | - |
| 460 | PASS | go:pkg/bridge | - |
| 461 | PASS | go:internal/cli, go:pkg/bridge, go:pkg/webui | - |
| 462 | PASS | go:internal/cli, go:pkg/dbhealer | - |
| 463 | WARN | - | no automated test named |
| 464 | WARN | - | no automated test named |
| 465 | PASS | go:internal/cli, go:pkg/dbhealer, go:pkg/enginedb, go:pkg/rbstate | - |
| 466 | PASS | go:pkg/bridge, go:pkg/dbhealer, go:pkg/enginedb, go:pkg/rbstate | + deck step |
| 467 | PASS | go:internal/stemsproc | - |
| 468 | PASS | py:test_instant_double.py | + deck step |
| 469 | PASS | py:test_instant_double.py | + deck step |
| 470 | PASS | go:cmd/stems-probe, go:internal/stems, go:internal/stemsproc, py:test_readahead.py | - |
| 471 | PASS | go:internal/datagrow, go:internal/leave, go:pkg/webui, py:test_data_bundle.py, py:test_data_bundle_backstop.py | - |
| 472 | PASS | go:pkg/webui, test_boot_safety.sh | - |
| 473 | PASS | go:cmd/enginex-installer, go:internal/installer/proto/azupdate | - |
| 474 | PASS | go:pkg/bridge, go:pkg/prolink, go:pkg/rbstate, test_rekordbox_browse.c | - |
| 475 | PASS | go:internal/cli, go:pkg/bridge, test_edisksd_hook.c | - |
| 476 | PASS | go:pkg/deemixclient, go:pkg/webui | - |
| 477 | PASS | go:pkg/webui | + deck step |
| 478 | PASS | go:internal/cli, go:pkg/bridge, go:pkg/enginedb, go:pkg/rbstate, go:pkg/rekordbox, go:pkg/webui | - |
| 479 | PASS | py:test_instant_double.py | + deck step |
| 480 | PASS | py:test_instant_double.py | + deck step |
| 481 | PASS | py:test_instant_double.py | + deck step |
| 482 | PASS | go:pkg/bridge, py:test_eject_dialog.py, test_edisksd_hook.c | - |
| 483 | PASS | test_edisksd_hook.c | - |
| 484 | PASS | go:pkg/bridge, go:pkg/dbhealer | - |
| 485 | PASS | go:internal/stems, py:test_engine_aac.py, test_stems_encode.sh | + deck step |
| 486 | PASS | go:internal/stems, go:internal/stemsd, py:test_engine_aac.py, py:test_worker.py, test_stems_encode.c | + deck step |
| 487 | PASS | go:internal/stems, py:test_engine_aac.py | + deck step |
| 488 | WARN | - | no automated test named |
| 489 | PASS | go:pkg/webui, py:test_ui_mod.py, py:test_row_art.py | - |
| 490 | PASS | go:pkg/bridge | - |
| 491 | PASS | py:test_dual_column.py, py:test_layout_notes.py | - |
| 492 | WARN | py:test_layer_switch_sandbox.py, py:test_ui_mod.py, py:test_ui_perf.py, py:test_instant_double.py, py:test_layer_switch_fast.py, py:test_perf_telemetry.py | missing tools/az01-packer/test_az04_hook.c |
| 493 | PASS | py:test_fx_assign_badge.py | + deck step |
| 494 | PASS | py:test_ui_mod.py | - |
| 495 | PASS | go:pkg/broadcast, go:pkg/webui, py:test_data_bundle.py, test_elf_loader_audit.sh | - |
| 496 | WARN | go:pkg/bridge, go:pkg/webui, py:test_ui_mod.py | no Go TestUiSettingsRoundTripAndValidation |
| 497 | PASS | go:pkg/webui, py:test_ui_mod.py, py:test_show_linked_player.py | + deck step |
| 498 | PASS | go:pkg/webui | - |
| 499 | PASS | go:internal/audioheader, go:pkg/bridge, go:pkg/compat, go:pkg/enginedb, py:test_rekordbox_stage.py, test_rootfs_overlay.sh | - |
| 500 | DECK | - | - |
| 501 | PASS | test_rootfs_overlay.sh, test_color_fx_hook.c, test_pioneer_selector.c | - |
| 502 | PASS | py:test_az01_packer.py, py:test_data_bundle.py, py:test_rootfs_audit.py, test_boot_safety.sh, test_rootfs_overlay.sh | + deck step |
| 503 | PASS | go:pkg/dbhealer, go:pkg/prolink, go:pkg/webui, test_battery_power_opt.sh | - |
| 504 | PASS | py:test_ui_perf.py, test_perf_optimizations.c | - |
| 505 | PASS | go:internal/cli, go:pkg/bridge, go:pkg/webui, py:test_data_bundle.py, test_rootfs_overlay.sh, test_data_full_sandbox.sh | - |
| 506 | WARN | go:pkg/webui, py:test_phono_response.py(no suite runs this file in this walk), py:test_ui_mod.py, test_phono_output.c | + deck step |
| 507 | WARN | go:pkg/webui, py:test_ui_mod.py, test_rootfs_overlay.sh, test_colorfx_property.c:harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run, test_az04_hook.c, test_color_fx_hook.c, test_rt_budget.c, test_rt_callback.c | test_colorfx_property.c harness boots the retired 5.3.0 Engine (library has 5.4.0 profiles only); not run; + deck step |
| 508 | WARN | - | no automated test named |
| 509 | PASS | go:pkg/webui, py:test_docs_audit.py | - |
| 510 | PASS | test_rt_budget.c | - |
| 511 | PASS | go:pkg/prolink, go:pkg/webui | - |
| 512 | PASS | go:internal/cli, go:pkg/webui, test_rootfs_overlay.sh | - |
| 513 | PASS | suite:tools/stems, go:internal/stems, test_rootfs_overlay.sh | - |
| 514 | WARN | - | no automated test named |
| 515 | PASS | go:pkg/bridge, go:pkg/compat, go:pkg/rbstate | - |
| 516 | PASS | go:pkg/webui, py:test_ui_mod.py, test_stems_import_only.c | - |
| 517 | PASS | test_edisksd_hook.c | - |
| 518 | PASS | py:test_ui_mod.py | - |
| 519 | PASS | go:internal/cli | - |
| 520 | PASS | go:pkg/webui | - |
| 521 | PASS | go:pkg/bridge, py:test_ui_mod.py | - |
| 522 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 523 | PASS | go:pkg/analyzer, go:pkg/dbhealer, go:pkg/enginedb | - |
| 524 | PASS | go:pkg/webui, test_rekordbox_analysis.c | - |
| 525 | PASS | go:pkg/deemixclient, go:pkg/webui, py:test_ui_mod.py, test_shadow_analysis.c | - |
| 526 | PASS | test_phono_output.c | - |
| 527 | WARN | py:test_ui_mod.py | no py test_bug3_hot_cue_loop_in_cues_mode_and_leds |
| 528 | PASS | py:test_ui_mod.py, py:test_shadow_loops.py | - |
| 529 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 530 | PASS | go:pkg/webui, py:test_ui_mod.py, test_mixstream_hook.c, test_roll_triplets.c, test_stems_feature.c | - |
| 531 | PASS | go:pkg/webui, test_roll_triplets.c | - |
| 532 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 533 | PASS | go:pkg/webui | - |
| 534 | PASS | go:pkg/bridge, go:pkg/rekordbox, go:pkg/webui | - |
| 535 | PASS | py:test_data_bundle.py | - |
| 536 | PASS | go:internal/baseupgrade, py:test_data_bundle.py | - |
| 537 | PASS | go:pkg/webui, py:test_ui_mod.py, test_color_fx_hook.c | - |
| 538 | PASS | py:test_ui_mod.py | - |
| 539 | PASS | test_rootfs_overlay.sh, test_color_fx_hook.c, test_fx_selector.sh | - |
| 541 | PASS | py:test_ui_mod.py, doc-shots.sh | - |
| 542 | PASS | go:internal/cli, go:pkg/bridge | - |
| 543 | PASS | go:pkg/webui | - |
| 544 | PASS | go:pkg/webui | - |
| 545 | PASS | go:pkg/providers | - |
| 546 | PASS | go:pkg/lighting | - |
| 547 | PASS | go:pkg/history | - |
| 548 | PASS | go:pkg/enginedb | - |
| 549 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 550 | PASS | go:pkg/webui, py:test_perf_telemetry.py | - |
| 551 | PASS | go:pkg/enginedb | - |
| 552 | PASS | go:pkg/bridge | - |
| 553 | PASS | py:test_ui_mod.py | - |
| 554 | PASS | go:pkg/mods, go:pkg/webui | - |
| 555 | PASS | go:pkg/bridge | - |
| 556 | PASS | go:pkg/bridge | - |
| 557 | PASS | go:pkg/webui | - |
| 558 | PASS | go:pkg/mods | - |
| 559 | PASS | go:pkg/mods, py:test_mods.py | + deck step |
| 560 | PASS | py:test_engine_choice.py, py:test_shift_windows.py | - |
| 561 | PASS | go:internal/stemsproc, go:pkg/webui, test_az04_hook.c | - |
| 562 | PASS | go:pkg/bridge, go:pkg/enginedb | + deck step |
| 563 | PASS | go:pkg/mods, py:test_az01_packer.py, py:test_data_bundle.py, test_rootfs_overlay.sh | + deck step |
| 564 | WARN | go:pkg/webui | no Go TestTidalDirectPairingPayloadNormalization |
| 565 | WARN | - | no automated test named |
| 566 | WARN | - | no automated test named |
| 567 | PASS | py:test_mods.py | - |
| 568 | PASS | py:test_ui_mod.py, test_color_fx_hook.c | - |
| 569 | PASS | py:test_ui_mod.py | + deck step |
| 570 | PASS | go:cmd/enginex-relay | - |
| 571 | PASS | go:pkg/webui | - |
| 572 | PASS | py:test_ui_mod.py | - |
| 573 | PASS | test_bt_out.c | - |
| 574 | WARN | - | no automated test named |
| 575 | PASS | test_mic_live.c | + deck step |
| 576 | PASS | suite:tools/splash | - |
| 577 | PASS | py:test_ui_mod.py | - |
| 578 | PASS | go:pkg/webui, py:test_stagelinq_timeout_ui.py, test_stagelinq_wlan.c | - |
| 579 | PASS | go:pkg/webui, py:test_remote_hint_ui.py | - |
| 580 | PASS | py:test_data_bundle.py | - |
| 581 | PASS | py:test_ui_mod.py | - |
| 582 | PASS | py:test_sc6000_touch.py, test_rootfs_overlay.sh | - |
| 583 | PASS | py:test_ui_mod.py | - |
| 584 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 585 | PASS | go:docs/mods/src/usb-4ch-mixer, go:pkg/mods, go:pkg/webui, py:test_mods.py, test_rootfs_overlay.sh, test_tap4_hook.c | - |
| 586 | PASS | go:internal/audioheader, go:pkg/analyzer, go:pkg/enginedb | - |
| 587 | PASS | go:pkg/offsetengine, go:pkg/webui | - |
| 588 | PASS | go:pkg/offsetengine | - |
| 589 | PASS | go:pkg/analyzer, go:pkg/offsetengine | - |
| 590 | PASS | py:test_ui_mod.py, py:test_mixstream_fx_amount.py | - |
| 591 | PASS | go:pkg/webui | - |
| 592 | PASS | go:pkg/bridge | - |
| 593 | PASS | go:pkg/providers, go:pkg/webui | - |
| 594 | PASS | go:pkg/webui | - |
| 595 | PASS | go:pkg/webui | - |
| 596 | PASS | go:pkg/webui | - |
| 597 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 598 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 599 | PASS | py:test_mods.py, test_mods_chroot.sh | + deck step |
| 600 | PASS | go:pkg/providers, go:pkg/webui, py:test_data_bundle.py, test_rootfs_overlay.sh | - |
| 601 | PASS | go:pkg/providers, go:pkg/webui, py:test_ui_mod.py, py:test_wifi_suppression.py | + deck step |
| 602 | PASS | go:pkg/webui, py:test_ui_mod.py | + deck step |
| 603 | PASS | go:pkg/prolink, go:pkg/webui | + deck step |
| 604 | PASS | go:pkg/providers, go:pkg/webui | - |
| 605 | PASS | go:pkg/webui, py:test_ui_mod.py, py:test_show_linked_player.py, test_rootfs_overlay.sh, test_stems_feature.c | - |
| 606 | PASS | go:pkg/webui, py:test_ui_mod.py, test_flanger_scope.c | + deck step |
| 607 | PASS | go:pkg/webui, test_link_socket.c | - |
| 608 | PASS | go:pkg/analyzer, go:pkg/webui, py:test_ui_mod.py | - |
| 609 | PASS | py:test_recording_ui_escape.py, test_battery_power_opt.sh, test_boot_safety.sh, test_rootfs_overlay.sh, test_edisksd_hook.c, test_recording_usb_guard.c, test_s12_recorder_buffer.c | + deck step |
| 610 | PASS | py:test_az01_packer.py, test_rootfs_overlay.sh | + deck step |
| 611 | PASS | py:test_ui_mod.py, py:test_ui_perf.py, test_rootfs_overlay.sh, test_qml_cache.c | + deck step |
| 612 | PASS | go:pkg/webui, py:test_ui_mod.py | - |
| 613 | PASS | py:test_ui_mod.py | - |
| 614 | PASS | test_rootfs_overlay.sh, test_battery_brightness.c | - |
| 615 | PASS | py:test_ui_mod.py | - |
| 616 | PASS | go:pkg/providers, go:pkg/webui, py:test_ui_mod.py | - |
| 617 | PASS | go:pkg/enginedb | - |
| 618 | PASS | go:pkg/webui, test_lc6000_usb_hub.c, test_rt_budget.c | + deck step |
| 619 | PASS | go:pkg/webui, py:test_data_bundle.py | + deck step |
| 620 | PASS | py:test_az01_packer.py, py:test_data_bundle.py, test_sclive4_bootstrap.sh | + deck step |
| 621 | PASS | py:test_official_backend.py, py:test_bh2_a9.py, py:test_score.py, py:test_readahead.py, py:test_engine_aac.py, py:test_engine_choice.py, py:test_worker.py, py:test_shift_windows.py, go:cmd/enginex-relay, go:internal/stems, go:pkg/webui, py:test_docs_audit.py, py:test_ui_mod.py, py:test_official_backend.py | + deck step |
| 622 | PASS | py:test_official_backend.py, py:test_bh2_a9.py, py:test_score.py, py:test_readahead.py, py:test_engine_aac.py, py:test_engine_choice.py, py:test_worker.py, py:test_shift_windows.py, go:internal/stems, go:pkg/webui | - |
| 623 | PASS | suite:tools/splash, py:test_splash_tool.py | - |
| 624 | PASS | py:test_gen2_gate_guards.py, py:test_gen2_gate_tool.py, py:test_gen2_gate_guards.py | gate (RC1) |
| 625 | PASS | go:pkg/deemixclient, go:pkg/webui | - |
| 626 | PASS | py:test_stems_console_page.py | gate (RC1) |
| 627 | PASS | py:test_stems_manager_qml.py, py:test_stems_reanalyze_qml.py | - |
| 628 | PASS | py:test_stems_manager_qml.py, py:test_stems_reanalyze_qml.py | - |
| 629 | PASS | py:test_stems_manager_qml.py, py:test_stems_reanalyze_qml.py | + deck step |
| 630 | PASS | go:internal/stems, go:pkg/webui, py:test_stems_console_page.py | - |
| 631 | PASS | go:pkg/webui, py:test_stems_console_page.py | - |
| 632 | PASS | go:pkg/webui, py:test_stems_console_page.py, py:test_stems_manager_qml.py, py:test_stems_reanalyze_qml.py | gate (RC1) |
| 633 | PASS | go:internal/stems | - |
| 634 | PASS | go:internal/stems | - |
| 635 | PASS | py:test_ui_mod.py, doc-shots.sh | + deck step |
| 636 | PASS | py:test_ui_mod.py, doc-shots.sh | + deck step |
| 637 | PASS | go:pkg/webui, py:test_ui_mod.py, test_color_fx_hook.c, test_color_fx_new.c, test_color_fx_rate.c, test_rt_budget.c, test_rt_callback.c | + deck step |
| 638 | PASS | py:test_stems_deck_list_qml.py, py:test_stems_manager_qml.py, py:test_stems_reanalyze_qml.py | - |
| 639 | PASS | py:test_stems_deck_list_qml.py | - |
| 640 | PASS | py:test_stems_deck_list_qml.py | - |
| 641 | PASS | py:test_stems_identity_qml.py | - |
| 642 | PASS | go:pkg/webui, py:test_stems_identity_qml.py | - |
| 643 | PASS | go:pkg/webui, py:test_stems_console_page.py | gate (RC1) |
| 644 | PASS | go:pkg/analyzer, go:pkg/webui, py:test_ui_mod.py, test_analyzer_conformance.sh | + deck step |
| 645 | PASS | go:pkg/webui, py:test_stems_console_page.py, py:test_stems_manager_qml.py | - |
| 646 | PASS | go:pkg/webui, py:test_stems_console_page.py, py:test_stems_manager_qml.py | - |
| 647 | PASS | go:pkg/webui | - |
| 648 | PASS | go:pkg/webui | - |
| 649 | PASS | go:pkg/webui, py:test_stems_console_page.py, py:test_stems_console_pin_qml.py, py:test_stems_identity_qml.py | - |
| 650 | PASS | go:pkg/analyzer | - |
| 651 | PASS | go:pkg/webui | - |
