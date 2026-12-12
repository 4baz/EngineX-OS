# EngineX OS 5.4.0.3

Built on **official Engine OS 5.4.0** across all 16 Denon DJ, Numark, and Rane standalone units, licensed under **GPL-3.0-or-later** (with a Section 7 exception for Engine-side hooks).

> **Upgrading from EngineX OS 5.4.0.2 / 5.4.0.1 / 5.3.0.x**: Connect to Wi-Fi or Ethernet and tap **Settings → About / Update → Update** (music, library, and settings are kept).

---

## What's New in 5.4.0.3

### Engine and rekordbox on one drive (#458)

An existing Engine library stays separate by default when a rekordbox export is present. Previously managed drives continue to refresh. To disable the bridge on a drive, create an empty `ENGINEX-RB-OFF` folder at its root. To opt in to a mixed import, make a full backup, remove the OFF folder and create `ENGINEX-RB-MERGE`. Before merging, EngineX saves and verifies a separate copy of `m.db`. [Drive instructions](https://github.com/Cd1s/EngineX-OS/blob/v5.4.0.3/docs/REKORDBOX-MIXED-DRIVES.md).

Refreshing an export now preserves shared tracks used by native playlists and Prepare. A matching title alone cannot claim a populated Engine playlist. If entries were already lost, restore them from a backup made before the loss.

### Boot, Recording & Stability
- **Faster, steadier boot (Phase 1, 2A, 2B)**: Keeps a persistent Qt/Mesa shader cache on `/data` (48 MiB cap, purged on crash, safe mode, upgrade and UI-pack change), loads the UI pack through a single memory-mapped index (`.pack.bin`) with transparent fallback to loose files, trims forks from the warm-boot guard, SD high-speed and prepare services, hashes the read-only suite archive once per boot, lazily constructs hidden modals (Offline Library overlay, login popup), strips dead waveform code from the shadow-deck layers, and pins deterministic 4-deck QML timestamps so compiled QML survives reboots. Guards, hashes and repair paths are unchanged. *(real-deck check pending)* for the wall-clock saving.
- **Slow FAT32 USB recording hang fixed**: Restores stock `vm.dirty_background_bytes` / `vm.dirty_expire_centisecs`, caps dirty memory and sets per-device write limits on removable drives, breaks a stock `RecorderDsp` stop/overrun livelock that could block Stop, Force Eject and Power Off, defers background Rekordbox import pacing, cue write-back and `.prolink-cache` cleanup while a recording is open, and shows `STOPPING...` / `SLOW DRIVE...` feedback with a 15 s Power Off watchdog.
- **Engine Link TCP hardening (#360)**: Bounded keepalive and user-timeout on Engine's `connect`/`accept` sockets so a linked player no longer wedges or crashes after the other player's network drops (kill-switch `link-tcp`). *(real-deck check pending)*
- **Beatport boot refresh no longer stalls Offline Library or login (#451)**: Token refresh no longer holds the state lock across the network call; a 15 s watchdog clears a hung Offline Library load.
- **Beatport switch crash (#435)** *(real-deck check pending)*: Avoids a double `StackView` invalidate when switching from another streaming source to Beatport on PRIME 4 G2.
- **Battery-boot screen brightness (#350)** *(real-deck check pending)*: Syncs Engine's cached AC-power state at start-up so a cold boot on battery uses the Battery brightness profile (a stock Engine issue, verified in a sandbox on a Mixstream Pro Go image).

### Beatgrid, Analysis & Library
- **Choose the analyzer: Engine (default) or BeatGridX (PR #445)**: `Profile → Library → Analysis Engine` (`Engine` / `BeatGridX`; the same choice is in the `:8080` Web Console `Deck display & audio` card) picks who analyzes tracks that have no analysis yet. `Engine` is the default and gives exactly the stock result. With `BeatGridX`, the first time you load a never-analyzed track on the deck (from USB, SD, streaming, cloud, NAS or WebDAV) BeatGridX takes over: the small waveform can appear late on some decks (#460), and BPM, bar-1 downbeats, beatgrid and key go straight into the Engine library. The service gives BeatGridX one budget of max(20 seconds, 10% of the estimated track length + 20 seconds). A normal successful first load finishes when its BeatGridX pass finishes; if that pass fails or runs out of time, the player starts Engine analysis, so the track can take longer than with Engine alone. Switching re-analyzes nothing, and tracks already analyzed by Engine or rekordbox, locked or hand-edited grids, cues and loops are never touched. BeatGridX is a 156 KB `DiagSSM` model (`model.bgxw`, Solver v1.3, ARM NEON) that replaces the 5.4.0.2 `Beat This!` `v2s2` model; its key detection is at least as accurate as Engine's, it reads every format Engine plays (HE-AAC files go to Engine's own analysis), and MP3 now takes about 1.1× the time of WAV instead of 4×. The old `AI Beatgrid` switch of the 5.4.0.2 Web Console is replaced by `Profile → Library → Analysis Engine`, which starts on `Engine` after the upgrade (also if `AI Beatgrid` was on), so choose `BeatGridX` there to use it. *(real-deck check pending; the first-load hand-off is proven with the real Engine in the Gen-1 SC5000 and SC LIVE 4 sandboxes, not yet on PRIME 4 G2 / SYSTEM ONE)*
- **Constant-BPM Rekordbox beatgrid compression (PR #441)**: Collapses quantized constant-BPM 4/4 PQT2 grids into minimal straight runs (interpolation error bounded to 100 µs), removing BPM display jitter, with a galloping probe so long jittered tracks no longer stall.
- **Analyze tracks from folder browsing (#290)**: `Files` shows an `Analyze` button for any external drive folder; the Web Console `Extras → Analyze library tracks` queues paths. Locked grids, Hot Cues and Loops are preserved, and the job waits while Engine holds the library. *(real-deck check pending)*
- **Folder and playlist analysis (#290)**: `Analyze` (in `Files` folders and in the Web Console) now accepts WAV, FLAC, MP3, OGG, AAC/M4A, ALAC and AIFF in any letter case. Selecting a playlist on an external drive shows an `Analyze Playlist` button on the deck, and the console card takes a drive path plus a playlist name or its Engine playlist id; the deck analyzes eligible local tracks with the analyzer chosen in `Profile → Library → Analysis Engine`. It keeps existing analyses and protected grids. The button distinguishes empty lists, no new tracks, busy libraries, skipped tracks, errors and completed work. If asked to switch sources, leave the drive inserted. *(real-deck check pending)*
- **Streaming playlist sort and tempo/key (#438)**: The sort menu now actually re-sorts streaming playlists, liked tracks, albums and server lists, and streamed rows show tempo and key (bounded ReccoBeats batches, Deezer ISRC lookup). *(real-deck check pending)*
- **Read-only APFS on 32-bit Gen-2 decks (PR #370)**: `SC LIVE 4`, `SC LIVE 2`, `PRIME 4+`, `PRIME GO+`, `Mixstream Pro+` and `Mixstream Pro Go` mount Mac `APFS` drives read-only through the same static `apfs-fuse` as Gen-1. `PRIME 4 G2` and `SYSTEM ONE` are not supported (their kernel has no FUSE). Also adds the 5.4.0 firmware lab to the build-host container and fixes the prepare-test free-space floor.

### Sources, Streaming & Stems
- **OneDrive and Google Drive without SSH (#348, #349)**: Paste your own OAuth app settings in the Web Console (`Music → Cloud Storage`) or `/data/enginex/cloud.env`; settings are stored `0600`, the Google client secret is write-only, and no shared secrets ship in firmware.
- **Deezer Family plans (#442)**: Lists the Family sub-profiles behind your `ARL`, shows public and private playlists, and keeps the saved `ARL` when you switch profile.
- **Rekordbox Pro DJ Link folders, cues and waveforms (#434)**: The rekordbox source opens one level at a time (`▸` folders, `← Back` row) instead of walking the whole tree, and cues and waveforms are read the way a CDJ asks for them when rekordbox 7.3 does not answer the coloured lists. *(real-deck check pending)* (not exercised against a live rekordbox 7.3).
- **Official Engine DJ Stems worker (PR #440)**: LAN and remote workers support Switch Mode and can use the four-stem processor from your own Engine DJ Desktop install (the `engine` / `official` backend). EngineX does not supply the processor. A worker that briefly returns no audio while preparing the next block can now finish the track without the deck redoing that work. If the worker stops short, the deck processes the missing audio; a worker error is no longer mistaken for a clean exit.
- **Stalled streaming loads (#336)**: TIDAL requests and track lookups now time out if the service stops responding. Missing cover art need not hold up the music. A download that stops sending audio data times out after 30 seconds without progress; a slower download that keeps sending data can continue.
- **NetEase swipe-left Stems and Download**: A healthy LAN `htdemucs` server no longer drops to local separation when `aac2` fails to verify, and swipe-left Download works on NetEase in both FLAC and MP3 320k modes.
- **Stems Manager in the Web Console**: In `Library → Stems Manager`, search or filter by drive and source, select tracks, then choose `Delete` or `Recalculate`. Engine DJ Desktop Stems get a warning for either action. Stems that cannot be changed safely stay listed with the reason and no actions: two connected drives with the same library ID, a drive whose library database is a link to another library, a read-only drive, a drive the deck cannot identify, a track whose audio file is missing, or two tracks of one library sharing the same origin (for example, a Desktop track exported twice). Recalculate reports “Stems deleted, analysis started” when Engine queues the new render, not when the new file is finished. If Engine does not start it, the Console says so; it also flags requests whose outcome is unconfirmed after a restart and warns when the deck has not picked up requests for two minutes. *(real-deck check pending)*
- **`Analyze Again?` on the deck**: In any playlist, swipe a local track that already has Stems and tap `Re-analyze`: the deck asks `Analyze Again?`, and only on `Analyze Again` deletes the Stems and analyzes the track again. EngineX checks again at the removal warning: if the track has since loaded on a deck, or its loaded state is unknown, it leaves the Stems alone. Streamed tracks keep their stock behaviour. *(real-deck check pending)*
- **Stems list actions and a Stems source label on the deck**: the `Stems` shortcuts in Merged Library, Device Library and OneLibrary open the same list as the drive’s root. In that list, swipe a stemmed track left for `Re-analyze` or right for `Delete Stems`. Both ask first, refuse a track that is loaded on any deck, handle one track at a time and say when they are done or why they could not run; `Delete Stems` never analyzes again. `Profile → Library` gains `Stems Processing` in front of `Show Stems List` (the same setting as in `Settings → Services`). Each stemmed track's Stems icon carries a small label saying what made its Stems: `HTDemucs` or `HPSS` (EngineX separation), `Engine` (the official processor run through EngineX), `Deck` (the deck's own stock Stems) or `Desktop` (Engine DJ Desktop). *(real-deck check pending)*

### Deck UI, FX & Hardware
- **Fine Tempo Mode needs `Shift` + `-` & `+` (PR #452, #449)**: Unshifted `-` / `+` return to stock Nudge / Beat Jump; stale releases are ignored.
- **Hide Roll Triplets applies after an Engine restart prompt (#448)**.
- **Sync Guard Tolerance is enforced (#447)**: Sync is refused above the chosen 10/15/20 % difference (harmonic ratios `x1/2`, `x2`, `x1/4`, `x4` considered; never blocks UnSync, unloaded or Master decks).
- **LC6000 behind a USB hub (#436)** *(real-deck check pending)*: Bypasses the stock "rear USB ports 3 or 4" restriction (hook feature `lc6000-usb-hub`).
- **PRIME 4 + dual SC5000 four-deck display (#433)**: Single-deck roles `3` and `4` (nine `Deck Role` choices in `4 Decks`), `Line In` card hiding, third-host `net://` waveforms, dual-NIC failover.
- **Pioneer-style FX on 32-bit DJFx decks (#342)**: `Jet Flanger (PX)` and the other PX effects on `PRIME GO` / `GO+` and the other armhf DJFx consoles. *(real-deck check pending)*
- **Color FX: a recreated `New` engine and a smoother `Classic`**: `Profile → Playback → Color FX Engine` (also in the `:8080` Web Console) offers `Classic` (the default, the Color FX of earlier versions) and `New`. `New` plays twelve recreated effect processors on the channel `FILTER` knob and adds `Jet`, `Crush`, `Echo`, `Noise`, `Pitch`, `Reverb`, `Sweep`, `Gate Comp` and `Auto Tune` to the `Global Color FX Style` and per-button `Color FX: <button>` lists after `Spiral`, `Pitch Echo`, `Slip Roll`, `Dub Echo`, `Space` and `Filter`; switch back to `Classic` at any time. `Classic` improves too: it follows the deck's measured render rate (one knob position sounds the same at 44.1, 48 and 96 kHz), its `Filter` is a continuous resonant filter that engages from the stock centre band, and fast knob moves, the first turn and a change from `Filter` to `Space` no longer click or burst. All-in-one consoles with a mixer only. *(real-deck listening check pending)*
- **MIXSTREAM PRO family: the `Reverb` Sweep FX makes sound again**: on `Mixstream Pro`, `Mixstream Pro+` and `Mixstream Pro Go`, stock Engine never created the `Reverb` Sweep FX of the channel `FILTER` knob, so choosing it was silent. EngineX now creates it the way Engine does on other units, only on these three models and their own Engine builds; any unexpected byte leaves the stock code untouched. Other Sweep FX, Beat FX and other models are unchanged. *(listening check on a real MIXSTREAM PRO pending)*
- **SYSTEM ONE settings fit the portrait screen (#453)**: when the `View 1`–`View 5` row of the `Layout` page does not fit the 800×1280 portrait `SYSTEM ONE` screen it now takes two lines, so `Save View`, each row's switch and the `UI Scale` box stay on screen. Tabs, buttons and text on every EngineX settings page were checked at the smallest and largest `UI Scale` in all four languages; the Spanish PX row and the `Profile` tabs no longer overlap or clip. On landscape screens at 100 % and below the row looks exactly like stock. *(check on a real SYSTEM ONE pending)*
- **Shadow copy workers are cancelled and joined on shutdown**: `Server.Close` waits for shadow copy workers instead of leaving them running.
- **Community Mod `splash-manager` v1.0.3 (#170)**: Static Go helper with a `:8081` Web UI to manage the start-up splash (author DJ MR. BROWN, `@Frequenzbetrieb`).

### Packaging & Mod Hub
- **SoundCloud web client ID refresh and `dbhealer` busy warning (rest of PR #392)**: the cached SoundCloud public web client ID is aged out after 24 h, and `dbhealer` reports a busy WAL checkpoint as a warning (the repair itself still succeeds). A fixture-free installer test now checks the SIGPIPE policy. When two SoundCloud refreshes overlap, the most recently started one that succeeds supplies the public client ID, even if the older request finishes last.
- **Mod Hub validator parity**: the Mod Hub browser validator accepts and rejects exactly what the deck installer does.
- **Installer and data bundle ship `legacy_names.py` (PR #439)**: standalone `az01_packer.py` and the bundle helper no longer crash from an unpacked installer. The packer also checks that the data-migration helper defines the required function as valid shell code; a valid function can span several lines.

**Community credits**: PR #452 (Fine Tempo `Shift` chord) by Lewinator56 (Lewis Dixon), PR #439 (`legacy_names.py` packaging) by syntrociety (Syntrociety), PR #370 (Gen-2 32-bit APFS) by Mikefluff (Mikhail Savchenko), and the SoundCloud web-ID cache and `dbhealer` busy warning from PR #392 by Djpd66. Thanks also to everyone who reported #350, #433, #434, #435, #436, #438, #442, #447, #448, #451, #453 and #290.

---

## How to Install & Update

- **Already running EngineX OS (all 16 models, including all 8 Gen-2 units)**: Connect to Wi-Fi or Ethernet and tap `Settings → About / Update → Update` (music, library, and settings are kept).
- **First-time install on a 1st-gen unit** (`SC5000`, `SC5000M`, `SC6000`, `SC6000M`, `PRIME 4`, `PRIME 2`, `PRIME GO`, `Mixstream Pro`): Copy your model's `*-Update.img` unrenamed to the root of a FAT32/exFAT USB drive and select it in `Settings → About / Update → Firmware Update Mode → Options`.
- **First-time install on a stock 2nd-gen unit** (`SC LIVE 4`, `SC LIVE 2`, `PRIME 4+`, `PRIME GO+`, `Mixstream Pro+`, `Mixstream Pro Go`, `PRIME 4 G2`, `SYSTEM ONE`): Update to official Engine OS `5.4.0+` first, back up internal data, and run `EngineX-Installer-5.4.0.3-*`.
- **Restoring stock official Engine OS**: Boot `5.4.0.3` once, shut down normally, then run `Restore-Official-Firmware.*` (`enginex-installer --restore-stock`).

---

## Verification Summary

RC1 was built from a clean export of `6924e85911b17a913767cef95b1dbde8aa5a7bd9`. The Ed25519 signature was verified against the trusted release keys for `v5.4.0.3`, and all 21 checksums matched.

- On ARM, the complete Stems, analyzer and Web Console packages passed under the Go race detector. Formatting, repository-wide Go vet and the armhf cross-build passed. This round reran those three packages under the race detector; the repository-wide race run was earlier in integration.
- All 553 UI tests passed, including both Chromium relay tests. The final docs and Stems rerun passed 194 tests, plus three mods tests. Earlier integration covered the Color FX processor, plugin and real-time suites.
- SC5000, SC6000 and PRIME 4 unpacked and verified as 5.4.0.3. All Gen-1 groups had identical hashes within each group. The three decoded boot pictures and all 32 Gen-2 UI-pack splashes matched the upright 5.4.0.3 reference.
- The PRIME 4+ gate selected the expected 33 Engine edits and 21 DSP edits from the JC11S image names. This was a product-count check, not an update run.
- Physical-deck checks remain open, including USB and SD Stems actions, playback and the boot picture after flashing.

The JP07 full-storage sandbox passed 169 checks. The regression walk recorded 534 passes, 107 warnings, no failures and one deck-only row. All 52 rows added for this release passed their automated checks.

All five sandbox upgrades from 5.4.0.2 passed with exit 0 and no failed checks: SC5000 (JP07) 218; SC6000 (JP13) 218; PRIME 4 (JC11) 218; SC LIVE 4 (JP21) 200; SYSTEM ONE (RMZ2) 156. SYSTEM ONE's Engine stopped before the UI because the sandbox lacks the deck's OP-TEE hardware. Its screen and live controls still need a physical deck.

## SHA-256 Checksums (20 Release Artifacts + `RELEASE-TAG.txt`)

**Artifact count: 20** (16 `*-Update.img` + 4 `EngineX-Installer`); `*-Data-Bundle.tar.gz` were retired in 5.4.0.1 (#215). The signed candidate contains 23 files: 20 artifacts + `RELEASE-TAG.txt` + `SHA256SUMS.txt` + `SHA256SUMS.txt.sig`.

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

(Gen-1 images in the same group share one hash: SC5000/SC5000M/PRIMEGO, SC6000/SC6000M, PRIME4/PRIME2/MIXSTREAMPRO.)
