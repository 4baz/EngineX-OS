# EngineX OS 5.4.0.3

Built on **official Engine OS 5.4.0** across all 16 Denon DJ, Numark, and Rane standalone units, licensed under **GPL-3.0-or-later** (with a Section 7 exception for Engine-side hooks).

> **Upgrading from EngineX OS 5.4.0.2 / 5.4.0.1 / 5.3.0.x**: Connect to Wi-Fi or Ethernet and tap **Settings → About / Update → Update** (music, library, and settings are kept).

---

## What's New in 5.4.0.3

### Boot, Recording & Stability
- **Faster, steadier boot (Phase 1, 2A, 2B)**: Keeps a persistent Qt/Mesa shader cache on `/data` (48 MiB cap, purged on crash, safe mode, upgrade and UI-pack change), loads the UI pack through a single memory-mapped index (`.pack.bin`) with transparent fallback to loose files, trims forks from the warm-boot guard, SD high-speed and prepare services, hashes the read-only suite archive once per boot, lazily constructs hidden modals (Offline Library overlay, login popup), strips dead waveform code from the shadow-deck layers, and pins deterministic 4-deck QML timestamps so compiled QML survives reboots. Guards, hashes and repair paths are unchanged. *(real-deck check pending)* for the wall-clock saving.
- **Slow FAT32 USB recording hang fixed**: Restores stock `vm.dirty_background_bytes` / `vm.dirty_expire_centisecs`, caps dirty memory and sets per-device write limits on removable drives, breaks a stock `RecorderDsp` stop/overrun livelock that could block Stop, Force Eject and Power Off, defers background Rekordbox import pacing, cue write-back and `.prolink-cache` cleanup while a recording is open, and shows `STOPPING...` / `SLOW DRIVE...` feedback with a 15 s Power Off watchdog.
- **Engine Link TCP hardening (#360)**: Bounded keepalive and user-timeout on Engine's `connect`/`accept` sockets so a linked player no longer wedges or crashes after the other player's network drops (kill-switch `link-tcp`). *(real-deck check pending)*
- **Beatport boot refresh no longer stalls Offline Library or login (#451)**: Token refresh no longer holds the state lock across the network call; a 15 s watchdog clears a hung Offline Library load.
- **Beatport switch crash (#435)** *(real-deck check pending)*: Avoids a double `StackView` invalidate when switching from another streaming source to Beatport on PRIME 4 G2.
- **Battery-boot screen brightness (#350)** *(real-deck check pending)*: Syncs Engine's cached AC-power state at start-up so a cold boot on battery uses the Battery brightness profile (a stock Engine issue, verified in a sandbox on a Mixstream Pro Go image).

### Beatgrid, Analysis & Library
<!-- DRAFT(analyzer): finalise after lane/analyzer-app + lane/analyzer-choice merge (and the waveform-parity and speed fixes); verify the menu path, the all-formats list, the first-load behaviour with BeatGridX selected and what imports use in Engine mode; delete this marker. If the lanes do not merge, restore the "on by default" wording from git history. -->
- **BeatGridX AI beatgrid, now optional (PR #445)**: Replaces the experimental `Beat This!` `v2s2` model with the frozen 156 KB INT8 `DiagSSM` BeatGridX model (`model.bgxw`), Solver v1.3, zero-cgo ARM NEON streaming kernels, `enginex-avdec` all-format decode (multi-hour sets in O(1) memory) and AudioTimeline offset alignment, as an alternative to Engine's own analyzer. **Engine is the default analyzer and BeatGridX is opt-in**: choose it under `Profile → Library → Analysis Engine` (`Engine` / `BeatGridX`) or in the `:8080` Web Console `Deck display & audio` card. The choice only applies to tracks that have no analysis yet, switching re-analyzes nothing, and locked or hand-edited grids, rekordbox tracks, cues and loops are never touched. The 5.4.0.2 opt-in `v2s2` description no longer applies.
- **Constant-BPM Rekordbox beatgrid compression (PR #441)**: Collapses quantized constant-BPM 4/4 PQT2 grids into minimal straight runs (interpolation error bounded to 100 µs), removing BPM display jitter, with a galloping probe so long jittered tracks no longer stall.
- **Analyze tracks from folder browsing (#290)**: `Files` shows an `Analyze` button for any external drive folder; the Web Console `Extras → Analyze library tracks` queues paths. Locked grids, Hot Cues and Loops are preserved, and the job waits while Engine holds the library. *(real-deck check pending)*
<!-- DRAFT(analyzer): exists only once lane/analyzer-app merges; if it does not, delete this bullet and restore "WAV, FLAC, MP3 and OGG are supported" in the #290 bullet above; delete this marker. -->
- **Analyze every format Engine plays, and Analyze Playlist (#290)**: `Analyze` (in `Files` folders and in the Web Console) now accepts WAV, FLAC, MP3, OGG, AAC/M4A, ALAC and AIFF in any letter case. Selecting a playlist on an external drive shows an `Analyze Playlist` button on the deck, and the console card takes a drive path plus a playlist name or its Engine playlist id; every never-analyzed track in it is analyzed in the background with the analyzer chosen in `Analysis Engine`, and streaming rows are skipped and counted. *(real-deck check pending)*
- **Streaming playlist sort and tempo/key (#438)**: The sort menu now actually re-sorts streaming playlists, liked tracks, albums and server lists, and streamed rows show tempo and key (bounded ReccoBeats batches, Deezer ISRC lookup). *(real-deck check pending)*
- **Read-only APFS on 32-bit Gen-2 decks (PR #370)**: `SC LIVE 4`, `SC LIVE 2`, `PRIME 4+`, `PRIME GO+`, `Mixstream Pro+` and `Mixstream Pro Go` mount Mac `APFS` drives read-only through the same static `apfs-fuse` as Gen-1. `PRIME 4 G2` and `SYSTEM ONE` are not supported (their kernel has no FUSE). Also adds the 5.4.0 firmware lab to the build-host container and fixes the prepare-test free-space floor.

### Sources, Streaming & Stems
- **OneDrive and Google Drive without SSH (#348, #349)**: Paste your own OAuth app settings in the Web Console (`Music → Cloud Storage`) or `/data/enginex/cloud.env`; settings are stored `0600`, the Google client secret is write-only, and no shared secrets ship in firmware.
- **Deezer Family plans (#442)**: Lists the Family sub-profiles behind your `ARL`, shows public and private playlists, and keeps the saved `ARL` when you switch profile.
- **Rekordbox Pro DJ Link folders, cues and waveforms (#434)**: The rekordbox source opens one level at a time (`▸` folders, `← Back` row) instead of walking the whole tree, and cues and waveforms are read the way a CDJ asks for them when rekordbox 7.3 does not answer the coloured lists. *(real-deck check pending)* (not exercised against a live rekordbox 7.3).
- **Official Engine DJ Stems worker (PR #440)**: LAN and remote workers support Switch Mode and can use the four-stem processor from your own Engine DJ Desktop install (the `engine` / `official` backend). EngineX does not supply the processor. A worker that briefly returns no audio while preparing the next block can now finish the track without the deck redoing that work. If the worker stops short, the deck processes the missing audio; a worker error is no longer mistaken for a clean exit.
- **Stalled streaming loads (#336)**: TIDAL requests and track lookups now time out if the service stops responding. Missing cover art need not hold up the music. A download that stops sending audio data times out after 30 seconds without progress; a slower download that keeps sending data can continue.
- **NetEase swipe-left Stems and Download**: A healthy LAN `htdemucs` server no longer drops to local separation when `aac2` fails to verify, and swipe-left Download works on NetEase in both FLAC and MP3 320k modes.
- **Stems Manager in the Web Console**: In `Library → Stems Manager`, search or filter by drive and source, select tracks, then choose `Delete` or `Recalculate`. Engine DJ Desktop Stems get a warning for either action. If two connected drives have the same library ID, their tracks stay visible but cannot be changed here. Recalculate reports “Stems deleted, analysis started” when Engine queues the new render, not when the new file is finished. If Engine does not start it, the Console says so. *(real-deck check pending)*
- **`Analyze Again?` on the deck**: Tap `Stems` on a local track that already has Stems to cancel or recalculate them. EngineX checks again at the removal warning: if the track has since loaded on a deck, or its loaded state is unknown, it leaves the Stems alone. Streamed tracks keep their stock behaviour. *(real-deck check pending)*

### Deck UI, FX & Hardware
- **Fine Tempo Mode needs `Shift` + `-` & `+` (PR #452, #449)**: Unshifted `-` / `+` return to stock Nudge / Beat Jump; stale releases are ignored.
- **Hide Roll Triplets applies after an Engine restart prompt (#448)**.
- **Sync Guard Tolerance is enforced (#447)**: Sync is refused above the chosen 10/15/20 % difference (harmonic ratios `x1/2`, `x2`, `x1/4`, `x4` considered; never blocks UnSync, unloaded or Master decks).
- **LC6000 behind a USB hub (#436)** *(real-deck check pending)*: Bypasses the stock "rear USB ports 3 or 4" restriction (hook feature `lc6000-usb-hub`).
- **PRIME 4 + dual SC5000 four-deck display (#433)**: Single-deck roles `3` and `4` (nine `Deck Role` choices in `4 Decks`), `Line In` card hiding, third-host `net://` waveforms, dual-NIC failover.
- **Pioneer-style FX on 32-bit DJFx decks (#342)**: `Jet Flanger (PX)` and the other PX effects on `PRIME GO` / `GO+` and the other armhf DJFx consoles. *(real-deck check pending)*
<!-- DRAFT(colorfx): finalise after lane/colorfx merges (round 2 verdict pending); keep it to this one line; delete this marker. -->
- **Color FX at the measured render rate**: `Dub Echo`, `Space` and `Filter` now scale their delay lengths, filter corners and LFO to the deck's measured render rate, so one knob position gives the same Hz and milliseconds at 44.1, 48 and 96 kHz. The `Filter` is a continuous resonant filter, open at the centre with a small dead band, whose resonance rises smoothly toward both ends of the knob; it engages from the stock centre band, so crossing from low-pass to high-pass, the first turn and fast knob moves do not click. *(real-deck check pending)*
<!-- DRAFT(mixstream): finalise after lane/air-port merges (NH08 Touch FX + 6 Sweep FX, hook change); confirm the model list against the lane; delete this marker. -->
- **Mixstream Touch FX and six Sweep FX**: on `Mixstream Pro`, `Pro+` and `Pro Go` the touch-screen FX choice now offers Touch FX and the six Sweep FX instead of Engine's limited set. The `sweep-fx` switch in the `:8080` Web Console feature list turns this off, and the FX choice then falls back to the four stock effects; long FX names no longer run under the `-` / `+` buttons of the selector on the `Mixstream Pro` screen. *(real-deck check pending)*
- **Shadow copy workers are cancelled and joined on shutdown**: `Server.Close` waits for shadow copy workers instead of leaving them running.
- **Community Mod `splash-manager` v1.0.3 (#170)**: Static Go helper with a `:8081` Web UI to manage the start-up splash (author DJ MR. BROWN, `@Frequenzbetrieb`).

### Packaging & Mod Hub
- **SoundCloud web client ID refresh and `dbhealer` busy warning (rest of PR #392)**: the cached SoundCloud public web client ID is aged out after 24 h, and `dbhealer` reports a busy WAL checkpoint as a warning (the repair itself still succeeds). A fixture-free installer test now checks the SIGPIPE policy. When two SoundCloud refreshes overlap, the most recently started one that succeeds supplies the public client ID, even if the older request finishes last.
- **Mod Hub validator parity**: the Mod Hub browser validator accepts and rejects exactly what the deck installer does.
- **Installer and data bundle ship `legacy_names.py` (PR #439)**: standalone `az01_packer.py` and the bundle helper no longer crash from an unpacked installer. The packer also checks that the data-migration helper defines the required function as valid shell code; a valid function can span several lines.

**Community credits**: PR #452 (Fine Tempo `Shift` chord) by Lewinator56 (Lewis Dixon), PR #439 (`legacy_names.py` packaging) by syntrociety (Syntrociety), PR #370 (Gen-2 32-bit APFS) by Mikefluff (Mikhail Savchenko), and the SoundCloud web-ID cache and `dbhealer` busy warning from PR #392 by Djpd66. Thanks also to everyone who reported #350, #433, #434, #435, #436, #438, #442, #447, #448, #451 and #290.

---

## How to Install & Update

- **Already running EngineX OS (all 16 models, including all 8 Gen-2 units)**: Connect to Wi-Fi or Ethernet and tap `Settings → About / Update → Update` (music, library, and settings are kept).
- **First-time install on a 1st-gen unit** (`SC5000`, `SC5000M`, `SC6000`, `SC6000M`, `PRIME 4`, `PRIME 2`, `PRIME GO`, `Mixstream Pro`): Copy your model's `*-Update.img` unrenamed to the root of a FAT32/exFAT USB drive and select it in `Settings → About / Update → Firmware Update Mode → Options`.
- **First-time install on a stock 2nd-gen unit** (`SC LIVE 4`, `SC LIVE 2`, `PRIME 4+`, `PRIME GO+`, `Mixstream Pro+`, `Mixstream Pro Go`, `PRIME 4 G2`, `SYSTEM ONE`): Update to official Engine OS `5.4.0+` first, back up internal data, and run `EngineX-Installer-5.4.0.3-*`.
- **Restoring stock official Engine OS**: Boot `5.4.0.3` once, shut down normally, then run `Restore-Official-Firmware.*` (`enginex-installer --restore-stock`).

---

## Verification Summary

The Gen-2 release check tested a 5.4.0.2 update to the 5.4.0.3 candidate in a sandbox: SC LIVE 4 passed 200 checks and SYSTEM ONE passed 156. The SYSTEM ONE screen and live controls were not tested. These are candidate image checks, not physical-deck or final-release results.

**PLACEHOLDER: fill from the real build (keep the 5.4.0.2 layout):**
- Build commit: `<sha>`
- Full Go test suite (race, count=1, all packages): `<n>/<n>` packages
- ARM QRC / packer suite (`tools/az01-packer` against real `5.4.0/qrc`): `<n>/<n>`
- Rootfs overlay suite (`tests/test_rootfs_overlay.sh`): `<n>/<n>`
- C hook, DSP and sanitizer tests (`rt_budget`, `rt_callback`, `link_socket`, `battery_brightness`, `lc6000_usb_hub`, `qml_cache`, `recording_usb_guard`, ...): `<result>`
- Gen-2 `5.4.0` bootstraps (`SCLIVE4`, `PRIME4PLUS` `JC11S`, `PRIME4G2` `AZ04` + `SYSTEMONE`): `<n>/3`
- 3-board `release-gate.sh` (`5.4.0.2 → 5.4.0.3`): `SC5000` `<x>`, `SC6000` `<x>`, `PRIME4` `<x>`
- Boot splash: 3 Gen-1 decoded splashes and 4 Gen-2 `SplashScreen.png` match `docs/assets/boot-splash-enginex.png` (`<sha256>`)
- Signature: `SHA256SUMS.txt` signed with the Ed25519 release key and verified via `enginex-sign --verify --tag v5.4.0.3`

---

## SHA-256 Checksums (20 Release Artifacts + `RELEASE-TAG.txt`)

**Artifact count: 20** (16 `*-Update.img` + 4 `EngineX-Installer`); `*-Data-Bundle.tar.gz` were retired in 5.4.0.1 (#215). 23 files are uploaded: 20 artifacts + `RELEASE-TAG.txt` + `SHA256SUMS.txt` + `SHA256SUMS.txt.sig`.

> **PLACEHOLDER: replace every `<sha256>` below with the values from the final signed `SHA256SUMS.txt` of the build.** The release must not be published while any placeholder remains.

| File | SHA-256 |
| --- | --- |
| `MIXSTREAMPRO-5.4.0.3-EngineX-OS-Numark-Mixstream-Pro-NH08-Update.img` | `<sha256>` |
| `MIXSTREAMPROGO-5.4.0.3-EngineX-OS-Numark-Mixstream-Pro-Go-NH10-Update.img` | `<sha256>` |
| `MIXSTREAMPROPLUS-5.4.0.3-EngineX-OS-Numark-Mixstream-Pro-Plus-NH08S-Update.img` | `<sha256>` |
| `PRIME2-5.4.0.3-EngineX-OS-Denon-PRIME-2-JC16-Update.img` | `<sha256>` |
| `PRIME4-5.4.0.3-EngineX-OS-Denon-PRIME-4-JC11-Update.img` | `<sha256>` |
| `PRIME4G2-5.4.0.3-EngineX-OS-Denon-PRIME-4-G2-JP24-Update.img` | `<sha256>` |
| `PRIME4PLUS-5.4.0.3-EngineX-OS-Denon-PRIME-4-Plus-JC11S-Update.img` | `<sha256>` |
| `PRIMEGO-5.4.0.3-EngineX-OS-Denon-PRIME-GO-JP11-Update.img` | `<sha256>` |
| `PRIMEGOPLUS-5.4.0.3-EngineX-OS-Denon-PRIME-GO-Plus-JP11S-Update.img` | `<sha256>` |
| `SC5000-5.4.0.3-EngineX-OS-Denon-SC5000-Prime-JP07-Update.img` | `<sha256>` |
| `SC5000M-5.4.0.3-EngineX-OS-Denon-SC5000M-Prime-JP08-Update.img` | `<sha256>` |
| `SC6000-5.4.0.3-EngineX-OS-Denon-SC6000-Prime-JP13-Update.img` | `<sha256>` |
| `SC6000M-5.4.0.3-EngineX-OS-Denon-SC6000M-Prime-JP14-Update.img` | `<sha256>` |
| `SCLIVE2-5.4.0.3-EngineX-OS-Denon-SC-LIVE-2-JP20-Update.img` | `<sha256>` |
| `SCLIVE4-5.4.0.3-EngineX-OS-Denon-SC-LIVE-4-JP21-Update.img` | `<sha256>` |
| `SYSTEMONE-5.4.0.3-EngineX-OS-Rane-SYSTEM-ONE-RMZ2-Update.img` | `<sha256>` |
| `EngineX-Installer-5.4.0.3-linux-amd64.tar.gz` | `<sha256>` |
| `EngineX-Installer-5.4.0.3-macos-amd64.zip` | `<sha256>` |
| `EngineX-Installer-5.4.0.3-macos-arm64.zip` | `<sha256>` |
| `EngineX-Installer-5.4.0.3-windows-amd64.zip` | `<sha256>` |
| `RELEASE-TAG.txt` | `<sha256>` |

(Gen-1 images in the same group share one hash: SC5000/SC5000M/PRIMEGO, SC6000/SC6000M, PRIME4/PRIME2/MIXSTREAMPRO.)
