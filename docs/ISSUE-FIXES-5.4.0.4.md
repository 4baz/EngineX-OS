# EngineX OS 5.4.0.4 Release and Issue Fix Record

<!-- Skeleton written by the docs lane before the build. Fill every TBD at release (release-workflow steps 4-6, 9),
     resolve the docs lane's pending markers with the lead's merged / missed list, and give every wave-2 lane its
     renumbered checklist rows in section 1 (test_docs_5403_labels.test_fix_record_cites_every_new_regression_row
     fails until every row from 600 up is cited by a change in this record or the 5.4.0.3 one). -->

- **Release tag in the manifest**: `v5.4.0.4` (new version; `newerVersion` sees `5.4.0.4` as newer than `5.4.0.3` and every `v5.4.0.3-rN`).
- **Scope**: `v5.4.0.3-r5` → `v5.4.0.4`. `v5.4.0.3-r5` was the beta of 5.4.0.4, so 5.4.0.4 also carries every r5 change for decks that skipped r5 (see `docs/ISSUE-FIXES-5.4.0.3.md`, section 1a, "5.4.0.3 r5").
- **Build commit**: `TBD`, built in a clean directory (`build-release.sh 5.4.0.4 … none …`, `build-installer.sh`, `sign-release.sh`).
- **Rollback point**: tag `v5.4.0.3-r5` (`b0aab47d429a572817ad8e80d5c8926d859d6a6a`).
- **Artifacts**: 20 release artifacts (`16 *-Update.img` [8 Gen-1 + 8 Gen-2] + `4 EngineX-Installer-5.4.0.4-*`), plus `RELEASE-TAG.txt`, `SHA256SUMS.txt` and `SHA256SUMS.txt.sig` (23 files).
- **Signature**: `TBD` (`sign-release.sh` on the build host; after the upload, the published `SHA256SUMS.txt` and `.sig` downloaded again and checked with `enginex-sign --verify`).
- **Upgrade gates** (old image: `release-5.4.0.3-r5`): Gen-1 SC5000 JP07 `TBD`, SC6000 JP13 `TBD`, PRIME 4 JC11 `TBD`; Gen-2 SC LIVE 4 JP21 `TBD`, SYSTEM ONE RMZ2 `TBD`. Engine patches applied and DSP guards: `TBD` (r5: 23 / 23 / 30, 35, 27; DSP 21). Record why if a count moved.
- **Real-deck impact**: `TBD`. Known at the time of writing: the rebuilt `libengine-ui-hook.so` and UI pack load on first boot; the new settings start at the stock behaviour (`Tap waveform to preview` off, `SoundSwitch Quick Access` off); Performance Mode keeps its level; settings, library and music are kept.
- **Issues**: `TBD` (drafts in the lead's release folder: `REPLIES.md`).

---

## 1. Change & Issue Fix Summary (`v5.4.0.3-r5` → `v5.4.0.4`)

The user-visible text is in the GitHub Release notes for `v5.4.0.4`. Row numbers refer to the integrated regression checklist. Wave-1 rows are as renumbered on `integrate/5404` (`27d5c1fc4`); wave-2 rows are given at the final renumbering.

| Topic / Issue | Scope | Regression row | Commit | Real-deck status |
| --- | --- | --- | --- | --- |
| **#490 Tap waveform to preview (opt-in)** | `build_packs.py`, `pkg/webui` (`tap_waveform_preview`), `i18n.tsv` | 721 | `TBD` (lane head `705d99cb5`) | real-Engine helper path on JP07 / JC11; touch on a deck not checked |
| **#489 SoundSwitch quick access (opt-in, follows Lighting)** | `build_packs.py` (inline top-bar button), `pkg/webui`, `i18n.tsv` | 722 | `TBD` (lane head `610b935cf`) | JC11 sandbox on / off / tap; real lighting backend not checked |
| **Performance Mode confirm, paused hints, Layer A/B stepper, translated prompt buttons** | `build_packs.py`, `pkg/webui/index.html`, `i18n.tsv` | 723 | `TBD` (lane head `c89a5693a`) | JP07 probes in four languages |
| **B2B USB preparation gate and Instant Double timer guard** | `build_packs.py`, `pkg/bridge`, `internal/cli` | 720 | `TBD` (lane head `06fef5b05`) | JC11 / JP21 real-Engine probes; the original freeze not reproduced |
| **#492 PQTZ-only constant grids collapse to two anchors** | `pkg/enginedb` | 718 | `TBD` (lane head `3024a21c2`) | - |
| **#491 Dynamic PQT2 grids use a bounded global fit; on-demand wait capped at 75 ms** | `pkg/enginedb`, `pkg/bridge`, `rekordbox_stage.h` | 719 | `TBD` (lane head `3024a21c2`) | deck BPM read not checked (sandbox stalls before `SongLoaded` on main too) |
| **Startup film (AAA), reviewed seams, version badge** | `tools/ui-mod` (bootvid), `build_packs.py`, `build-release.sh` | 717, plus the film lane's row (PENDING) | `TBD` | `TBD` |
| **PR #495 (sklempert) and UI-scale lane: deck header keeps title and artist** | `build_packs.py` (shadow Loader) | PENDING: two rows of the UI-scale lane | `TBD` | `TBD` |
| **Color FX hand-over and start on all mixer models** | `engine_ui_hook.c`, `build_packs.py`, `i18n.tsv` | PENDING: two rows of the Color FX lane | `TBD` | `TBD` |
| **#481 FX Off on Track Load on one-button FX boards; #475 SC LIVE 4 pad levels** | `build_packs.py` (controller QML) | PENDING: two rows of the SC LIVE 4 LED lane | `TBD` | `TBD` |
| **#451 cold-boot sign-in, log export, Engine exit lines** | `engine-ui-guard`, `build_packs.py`, `pkg/webui/logs*.go`, `internal/cli` | PENDING: three rows of the cold-boot sign-in lane | `TBD` | `TBD` |
| **#451 AZ04 Mode C sizing, unchanged files kept, bounded UI-pack staging, copy fallback** | `cmd/enginex-installer`, `internal/installer/ext4`, `build-data-bundle.py`, `release-gate-gen2.sh` | PENDING: five rows of the AZ04 space lane | `TBD` | `TBD` |

## 1b. Deferred to the next update

- **#493 microphone reverb on SC LIVE 2 / SC LIVE 4**: the armhf Engine has the Mic FX classes but does not construct the processor on JP20 / JP21; an injected stock assignment does not create it. No change shipped (`docs/issue493-micreverb.md` on `lane/5404-micreverb`).
- **#494 SSH password login**: waiting for the maintainer's decision.
- Every wave-2 lane that misses the build: one line here with the reason.

---

## 2. Verification & Release Gate Results

### 2.1 Automated suites

`TBD` (final tree: `test_ui_mod.py`, Go `-race ./...`, `unittest discover -s tools/az01-packer` and `-s tools/stems`, `tests/test_rootfs_overlay.sh`, the C suites, RT budget and callback with zero misses, Gen-2 bootstraps).

### 2.2 Regression checklist walk

`TBD` (every automated and sandbox row of `docs/REGRESSION-CHECKLIST.md`; Appendix A).

### 2.3 Upgrade gates (`v5.4.0.3-r5` → `v5.4.0.4`)

`TBD`

### 2.4 Final images and splash

`TBD`. The preview `docs/assets/boot-splash-enginex.png` was rendered from the official SC5000 5.4.0 splash with `splash_tool.py render --preset enginex --version 5.4.0.4` (sha256 `7fe3a5f3…0094`). If the startup film is in the build, its splash changes go with it: render the preview again from the merged tree's `splash_tool.py` and check that the three Gen-1 firmware splashes and the UI-pack `SplashScreen.png` match what workflow step 4 expects.

## 3. Release Artifacts SHA-256 (`v5.4.0.4`, 20 Artifacts + `RELEASE-TAG.txt`)

`TBD`

## 4. Physical verification scope

`TBD`

## 5. Issues commented or closed

`TBD`

## 6. Build-host cleanup

`TBD` (lab baseline `release-5.4.0.4` replaces `release-5.4.0.3-r5`).

## Appendix A. Regression checklist walk, per row

`TBD`
