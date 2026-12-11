# EngineX OS 5.4.0.3 Release and Issue Fix Record

> **SKELETON**: every `TBD` and `<...>` placeholder must be filled from the real build and gate runs before the release is published.

- **Date**: `<date of release>` (UTC+7)
- **Tag / Release**: `v5.4.0.3` (new version, no `-rN`), `https://github.com/Cd1s/EngineX-OS/releases/tag/v5.4.0.3`, published as `--latest` after the gates pass
- **Scope**: `v5.4.0.2` → `v5.4.0.3` (build commit `<sha>`, pushed to `origin/main` before the build)
- **Rollback point**: tag `v5.4.0.2` (`f684428c`)
- **Artifacts**: 20 release artifacts (`16 *-Update.img` [8 Gen-1 + 8 Gen-2] + `4 EngineX-Installer-5.4.0.3-*`), plus `RELEASE-TAG.txt`, `SHA256SUMS.txt` and `SHA256SUMS.txt.sig` (23 files total)
- **Signature**: `SHA256SUMS.txt` signed on the build host (`sign-release.sh`) and verified with `enginex-sign --verify --tag v5.4.0.3`: `<result>`
- **Real-deck impact**: the first boot purges the shared Qt/Mesa shader and QML caches (48 MiB cap, then rebuilt on `/data`); `libengine-ui-hook.so` is rebuilt (new hook sites: link TCP keepalive, recording guard, Mesa redirect, `lc6000-usb-hub`, battery brightness); the UI pack gains `.pack.bin` with fallback to loose files; the boot splash shows `5.4.0.3`. Settings, library and music are kept.

---

## 1. Change & Issue Fix Summary (`v5.4.0.2` → `v5.4.0.3`)

The reasons and user-visible text are in `docs/release-notes-5.4.0.3.md`. The row numbers refer to `docs/REGRESSION-CHECKLIST.md`.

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
| **PR #439 `legacy_names.py` packaging (syntrociety)** | `tools/az01-packer` | - | `TBD` | - |
| **#436 LC6000 behind a USB hub** | `engine_ui_hook.c`, `hook_features.h` | 618 | `TBD` | pending real deck |
| **PR #445 BeatGridX** | `pkg/beatgrid`, `cmd/` | 619 | `TBD` | pending real deck |
| **PR #370 Gen-2 32-bit APFS (Mikefluff)** | `tools/az01-packer`, buildhost | 620 | `TBD` | pending real deck; AZ04 unsupported |
| **PR #440 official Engine DJ Stems worker** | `tools/stems`, `internal/stemsproc` | 621 | `TBD` | needs the user's own Engine DJ Desktop |
| **NetEase swipe-left Stems and Download** | `internal/stems`, `pkg/providers` | 622 | `TBD` | pending real deck |
| **Shadow copy workers joined on shutdown** | `pkg/webui` | - | `TBD` | - |
| **PR #392 remainder: SoundCloud web client ID age, `dbhealer` busy warning (Djpd66)** | `pkg/providers`, `pkg/dbhealer` | - | `TBD` | - |
| **Mod Hub validator parity** | `docs/mods`, `pkg/mods` | - | `TBD` | - |
| **Stems Manager (Web Console) and deck `Analyze Again?` prompt** | `internal/stems`, `internal/stemsproc`, `pkg/webui`, `build_packs.py`, `i18n.tsv` | row owed (integration lane; see section 1b) | `TBD` | pending real deck (JP07 and one Gen-2 deck) |
| **Boot splash never reuses a stock glyph slot for a different digit (stock 5.4.0 printed `5.4.0.4`)** | `tools/splash/splash_tool.py` | 623 | `TBD` | `TBD` (decode of the three Gen-1 splashes on the final candidate) |
| **DRAFT(analyzer): analysis engine choice (Engine default, BeatGridX opt-in), Analyze Playlist, all formats (#290)** | `engine_ui_hook.c`, `pkg/analyzer`, `pkg/webui`, `build_packs.py`, `i18n.tsv` | new row (number assigned at merge) | `TBD` | pending real deck: first-load takeover, audio continuity, waveform parity |
| **DRAFT(colorfx): Color FX at the measured render rate, continuous resonant Filter** | `engine_ui_hook.c`, `pioneer_fx.h`, `test_color_fx_*.c` | (no new row) | `TBD` | pending real deck: sound at 44.1, 48 and 96 kHz |
| **DRAFT(mixstream): Mixstream Touch FX and six Sweep FX, `sweep-fx` gating** | `engine_ui_hook.c`, `build_packs.py`, `pkg/webui` | new row (number assigned at merge) | `TBD` | pending real deck (`NH08`, `NH08S`, `NH10`) |
| **DRAFT(streaming): bounded streaming stalls; SoundCloud refresh order (#336, #392)** | `pkg/webui`, `pkg/providers` | new row (number assigned at merge) | `TBD` | - |
| **DRAFT(gen2-gate): Gen-2 release gate (`release-gate-gen2.sh`), internal tooling, no user-visible change** | `tools/az01-packer`, `.claude/rules/release-workflow.md` | new row (number assigned at merge) | `TBD` | live-UI checks on `AZ04` are not covered by the sandbox |

---

## 1b. Deferred to 5.4.0.4

- **Stems Click Action setting, provenance map and queue-based Stems Manager (lane D, branch `lane/d-stems-manager`)** was removed from 5.4.0.3 (reverts of the round 2 and round 3 merges). It failed three cross-family reviews, with P1 findings on delete and recalculate safety, and needs real-deck verification before it ships. Its checklist row and Automated Test Gaps entry were dropped; rows 622-624 were renumbered to 621-623.

## 1c. Shipped instead: simple Stems Manager and `Analyze Again?`

- **What ships**: the Web Console `Library → Stems Manager` and the deck prompt `Analyze Again?` (merge of `lane/stems-manager`, which includes `lane/stems-reanalyze`). They follow the maintainer's rule "just delete the existing Stems and recalculate": no new setting and no provenance map. Both use Engine's own `removeStemsFromDrive` → `tracksRemoved` → `startRenderTracks` for one track at a time, matched by exact library UUID and track id, and refuse a track that is loaded on any deck or whose deck state is unknown. `Delete` never renders. Stems made by Engine DJ Desktop stay visible in the Manager and are replaced only after a console warning.
- **Tests**: `pkg/webui/stems_manager_test.go` (listing, exact-identity requests, cross-origin refusal), `tools/az01-packer/test_stems_manager_qml.py` and `test_stems_reanalyze_qml.py` (the deck flow on mocks), and the real-Engine smoke sandbox `stems-reanalyze-sandbox.sh`.
- **Open**: no review verdict is recorded yet; a real-deck run with Stems made by Engine DJ Desktop, by the deck and by EngineX (JP07 and one Gen-2 deck); the checklist row for this feature is owed by the integration lane.

---

## 2. Verification & Release Gate Results

### 2.1 Automated suites (`<sha>`)
- Go (`-race`, all packages): `TBD`
- Packer suite (`python3 -m unittest discover -s tools/az01-packer`, real 5.4.0 QRC): `TBD`
- `tests/test_rootfs_overlay.sh`: `TBD`
- C hook, DSP and sanitizer tests (`rt_budget`, `rt_callback`, `link_socket`, `battery_brightness`, `lc6000_usb_hub`, `qml_cache`, `recording_usb_guard`, `test_stems_feature` and `test_az04_hook` against the 5.4.0, 5.4.0-sclive4 and 5.4.0-az04 Engines): `TBD`
- Gen-2 `5.4.0` bootstraps (`SCLIVE4`, `PRIME4PLUS` `JC11S`, `PRIME4G2` `AZ04=1`): `TBD`

### 2.2 Regression checklist walk (rows 612–623 and earlier)
Rows `612`–`623` are new in this release: `612` #448, `613` #447, `614` #350, `615` #435, `616` #451, `617` PR #441, `618` #436, `619` BeatGridX, `620` Gen-2 APFS, `621` official Stems worker (PR #440), `622` NetEase swipe-left, `623` boot-splash glyph fix. Rows `600`–`611` (stack) are also walked, and so are the rows the late lanes add (analysis engine, Mixstream FX, streaming stalls, Gen-2 gate) plus the owed Stems Manager / `Analyze Again?` row, once the integration lane has numbered them. Result per row: `TBD`.

### 2.3 Mandatory release gates (`5.4.0.2 -> 5.4.0.3`)

| Image Group | Baseline (`5.4.0.2`) | Candidate (`5.4.0.3`) | Result | Key Checks |
| --- | --- | --- | --- | --- |
| **SC5000 (`JP07`)** | `<image>` | `<image>` | `TBD` | `TBD` |
| **SC6000 (`JP13`)** | `<image>` | `<image>` | `TBD` | `TBD` |
| **PRIME 4 (`JC11`)** | `<image>` | `<image>` | `TBD` | `TBD` |

`GATE_EXPECT_APPLIED` / `GATE_EXPECT_DSP` changes caused by the new hook sites: `<note or none>`.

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
- Stems Manager and `Analyze Again?`: with Stems made by Engine DJ Desktop, by the deck and by EngineX, check that the list labels each source, `Recalculate` removes then renders, `Delete` only removes, a loaded track is skipped, the console shows done, failed or skipped, and the Desktop warning appears before `Recalculate`; on the deck, tap `Stems` on a stemmed track and confirm `Analyze Again?` (JP07 and one Gen-2 deck).
- DRAFT(analyzer): `Profile → Library → Analysis Engine` with `BeatGridX` selected on JP07, SC LIVE 4 and SYSTEM ONE (first load of a never-analyzed track from USB, no stock grid flashing, no audible interruption, waveform and key parity with Engine); `Analyze Playlist` on an external drive.
- DRAFT(colorfx), DRAFT(mixstream): listen to Color FX `Dub Echo`, `Space` and `Filter` at 44.1, 48 and 96 kHz; Touch FX and the six Sweep FX on a `Mixstream Pro` with `sweep-fx` on and off.
- Standard `[NO AUTOMATED TEST]` items: manual dual-deck `MASTER` handoff, stock `LOAD` streaming playback, physical LED check.

## 5. Issues commented or closed
`TBD` (see the issue reply plan).

## 6. Build-host cleanup (workflow section 9)
`TBD`
