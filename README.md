<div align="center">

<img src="./docs/assets/hero-banner.svg" alt="EngineX OS 5.4.0.5" width="100%">

<br>

<a href="./README.md"><img src="https://img.shields.io/badge/English-00e676?style=for-the-badge" alt="English"></a>
<a href="./README.zh-CN.md"><img src="https://img.shields.io/badge/%E7%AE%80%E4%BD%93%E4%B8%AD%E6%96%87-30363d?style=for-the-badge" alt="简体中文"></a>
<a href="./README.zh-TW.md"><img src="https://img.shields.io/badge/%E7%B9%81%E9%AB%94%E4%B8%AD%E6%96%87-30363d?style=for-the-badge" alt="繁體中文"></a>

<br>

**[Features](#features)** · **[What's New](#whats-new)** · **[Download & Install](#install)** · **[Sponsor](#sponsor)**

**Website & User Guide**: <https://enginexdj.com> · **Mod Hub**: <https://enginexdj.com/#mods>

</div>

<br>

**EngineX OS 5.4.0.5** is an open-source custom system on Engine OS 5.4.0 for 16 Denon DJ, Numark, and Rane standalone units.

| Generation | Models | Install |
| :--- | :--- | :--- |
| Gen 1 (8 models) | `SC5000` · `SC5000M` · `SC6000` · `SC6000M` · `PRIME 4` · `PRIME 2` · `PRIME GO` · `Mixstream Pro` | USB stick (`*-Update.img`) |
| Gen 2 · 32-bit (6 models) | `SC LIVE 4` · `SC LIVE 2` · `PRIME 4+` · `PRIME GO+` · `Mixstream Pro+` · `Mixstream Pro Go` | Unlock once, then USB or Wi-Fi |
| Gen 2 · 64-bit (2 models) | `PRIME 4 G2` · `Rane SYSTEM ONE` | Unlock once, then USB or Wi-Fi |

---

<a id="features"></a>
<a id="gallery"></a>

## Features

<table>
<tr>
<td width="50%" align="center" valign="top">
<img src="./docs/assets/screenshots/en/01-deck-stems-official-pads.png" width="100%" alt="4-Part Stems"><br>
<b>Real-Time 4-Part Stems</b><br>
<sub>Swipe left on any track to separate Vocals, Melody, Bass, and Drums for pad or EQ control.</sub>
</td>
<td width="50%" align="center" valign="top">
<img src="./docs/assets/screenshots/en/03-sources-5-streaming-platforms.png" width="100%" alt="7 Streaming Services"><br>
<b>7 Streaming Services & QR Login</b><br>
<sub>Sign in with your phone to browse TIDAL, NetEase, Spotify (matched playback), Deezer, SoundCloud, Beatport, and Apple Music, plus WebDAV/NAS.</sub>
</td>
</tr>
<tr>
<td width="50%" align="center" valign="top">
<img src="./docs/assets/screenshots/en/29-rekordbox-folder-stems.png" width="100%" alt="Rekordbox USB & Pro DJ Link"><br>
<b>Rekordbox USB & Pro DJ Link</b><br>
<sub>Plug in rekordbox 5/6/7 sticks for instant playlists, cues, and grids, or link over Ethernet with CDJ-3000 and XDJ-AZ.</sub>
</td>
<td width="50%" align="center" valign="top">
<img src="./docs/assets/screenshots/en/12-4deck-shadow.png" width="100%" alt="Linked 4-Deck View"><br>
<b>Linked 4-Deck & Paired Views</b><br>
<sub>View live waveforms from a linked player on screen, with 5 saved layout presets and UI scale.</sub>
</td>
</tr>
<tr>
<td width="50%" align="center" valign="top">
<img src="./docs/assets/screenshots/en/33-profile-playback-color-fx.png" width="100%" alt="Color FX"><br>
<b>17 Pioneer-Style Color FX, Track Gain & Audio Guards</b><br>
<sub>Pick from 17 Color FX styles, balance track loudness on load across all 16 models, and protect your master output with soft clipping and drive-removal protection.</sub>
</td>
<td width="50%" align="center" valign="top">
<img src="./docs/assets/screenshots/en/08-control-center.png" width="100%" alt="Control Center"><br>
<b>Control Center & 4 Languages</b><br>
<sub>Toggle waveform styles and Smart Sync in one tap, and switch live between English, Simplified Chinese, Traditional Chinese, and Spanish.</sub>
</td>
</tr>
<tr>
<td width="50%" align="center" valign="top">
<img src="./docs/assets/screenshots/en/14-webui-console.png" width="100%" alt="Web Console"><br>
<b>Web Console, Wi-Fi Drop & Read-Only USB</b><br>
<sub>Drop tracks over Wi-Fi, stream live, manage Stems, install Mods, or turn on Read-only media so borrowed USB drives stay untouched.</sub>
</td>
<td width="50%" align="center" valign="top">
<img src="./docs/assets/screenshots/en/06-preferences-enginex-github-update.png" width="100%" alt="On-Screen Update"><br>
<b>One-Tap On-Screen Updates</b><br>
<sub>Connect to Wi-Fi and update EngineX straight from Settings → About / Update — no computer required.</sub>
</td>
</tr>
</table>

<a id="benchmarks"></a>

| Measured on SC5000 | Stock / Earlier | `EngineX OS 5.4.0.5` |
| :--- | :--- | :--- |
| **Rekordbox USB open time** | ~8 min first plug, 15–24 s re-plug | **`< 2 s` first plug**, **`0.03 s` re-plug** |
| **Free RAM (out of 2 GB)** | ~680–780 MB | **`1,042 MB` free** |
| **Wired Ethernet** | 100 Mbps | **`1 Gbps`** |

---

<a id="whats-new"></a>

## What's New in 5.4.0.5

### 5.4.0.5

New functions and fixes, and everything that came with 5.4.0.4 r2 to r5. Decks on 5.4.0.4 or older update in `Settings → About / Update → Update`; music, library and settings are kept.

<!-- NEW-IN-5.4.0.5: add one "- **...**: ..." line per new fix directly below this comment, in all three READMEs -->
- **DVS works on PRIME 4 G2 and SYSTEM ONE**: PRIME 4 G2 takes two turntables, on CH3 and CH4, SYSTEM ONE takes one, on AUX. Until now DVS listened to the microphone inputs on these two, so it could not work. Not yet tried on a real unit.
- **DVS on CH3 of PRIME 4 and PRIME 4+ has far fewer limits**: a deck that follows a record goes on when you switch DVS on or off for another deck, and `Auto-Gain` can stay on. **ZONE** works too: while it is on, DVS uses CH4 only. While a deck other than Deck 4 uses DVS, the decks still play 6 dB quieter.
- **DVS only where it can work**: the setting is gone on PRIME GO, PRIME GO+, PRIME 2, SC LIVE 2 and the Mixstreams. No turntable signal reaches their software by itself, and on PRIME GO, PRIME GO+ and PRIME 2 a switched-on DVS silenced recordings and the live stream. We had said it works there, and that was wrong. A setting that is still on is ignored.
- **48 kHz straight out on SC5000 and SC6000**: `Profile → Playback → Output Resampler` has a third choice, `48 kHz Direct`. Engine works at 48 kHz inside, and with this choice nothing is converted on the way to the outputs. It is off by default and restarts Engine. No real player has run it yet: if the sound is missing, slow or noisy, choose `5.4 Sinc` again.
- **Echo on the EQ knobs**: with `Profile → Playback → Stems EQ Mode` and `Stems FX Pads` both on, an EQ knob turned down quickly takes its part out and leaves its echo on the beat, as the pads do: high for the vocals, mid for melody and bass, low for the drums. A slow turn is a plain fade. Turn it up and the part is back at once (32-bit models with a mixer).
- **Stems pads in time on PRIME 4 G2 and SYSTEM ONE too**: when Stems loaded slowly from a stick or card, a pad could go dark while its part was still heard. r5 fixed this on the other models.
- **The start-up film can be switched off**: Web Console → **Deck → Library, network & system → Start-up film**. Off, the deck shows the still start picture and goes on as soon as Engine is ready. It is on by default and counts from the next start; a touch still skips the film.
- **Live stream on SC LIVE 2 and the Mixstreams**: while somebody spoke into the microphone, listeners heard the voice without the music. Now they hear both.
- **rekordbox drives under `Always read-only`**: hot cue comments can be saved (they are kept on the deck), and Mac (APFS) drives now show their tracks, cues and waveforms. The drive itself is never written.
- **Two small faults of the original Engine fixed**: a list sorted by Comment gives the comment the room it needs, and on second-generation models a button A / B / C with a drive on it no longer stays on the Prepare list.
- **Wi-Fi Music Drop**: switching the deck off or restarting it while a file is still uploading no longer leaves a hidden, half-written file on the drive.

Included from 5.4.0.4 r2 to r5:

- **Folders open much faster**: in our tests a folder of 632 tracks needs 5 seconds the first time after a start; the official version needs 56.
- **No more restart when you switch USB drives**, also after a filter in Search or when a drive is pulled while its folder is open.
- **rekordbox sticks come as you made them**: waveforms, grid, cues and hot cues are there with the first load and nothing is analysed again, also on linked players and from write-protected cards.
- **rekordbox 7.3 on Windows over Pro DJ Link** loads tracks instead of showing "Track download failed".
- **Linked players follow without delay**, also in loops, scratches and reverse. Update linked players together.
- **DVS follows the record**: every timecode record is recognised, the input is found by itself, and PRIME 4 and PRIME 4+ take two turntables.
- **Stems for streaming tracks**: TIDAL (your own login), SoundCloud, Apple Music and Amazon Music, and the list shows which tracks already have them. Protected streams are left alone.
- **PX effects work again**: they are audible on SC LIVE 4 and follow the Beats, Feedback and Frequency knobs.
- **Traktor import**: hot cues, loops, grid and key that Traktor saved inside your MP3 files (off by default, in the Web Console under **Extras**).
- **New, off by default**: `Settings → Mixer → Output EQ` on all-in-ones, `Settings → Mic / Aux → Mic FX` on SC LIVE 4 / SC LIVE 2, and `Profile → Playback → Stems FX Pads` on the 32-bit models.

### 5.4.0.4 r5

Decks already on any 5.4.0.4 update in `Settings → About / Update → Update`; the version still reads 5.4.0.4, and music, library and settings are kept.

- **Folders open much faster**: the first opening of a folder after a start took up to a minute, longer still in the official version; in our tests 632 tracks now need 5 seconds instead of 33.
- **DVS recognises every timecode record**, however you begin and after a change of record; r4 took first-generation Traktor records for second-generation ones and the deck stood still.
- **DVS on PRIME 4 / PRIME 4+ takes two turntables, on CH3 and CH4**; until now only CH4 worked. While a deck other than Deck 4 has DVS on, the decks play 6 dB quieter.
- **The Traktor import reads real files**: hot cues, loops and grids that Traktor stored in your MP3 files are imported instead of being skipped.
- **The browser stays where you are** after a start on second-generation models that are signed in to a streaming service.
- **PRIME 4 / PRIME 4+**: a channel's level meter no longer keeps its last lights when you switch the channel from LINE back to USB.
- **Streaming tracks show their Stems** in the list, with what made them and the right title; a Stems pad takes its part out in time when they load slowly (not yet on PRIME 4 G2 and SYSTEM ONE).
- **A Mac as the Stems computer** downloads its models also with Python from python.org.

### 5.4.0.4 r4

Decks already on any 5.4.0.4 update in `Settings → About / Update → Update`; the version still reads 5.4.0.4, and music, library and settings are kept. Update linked players together.

- **No more restart when you switch USB drives**: Engine could restart after a filter in Search, or when a drive was ejected or pulled while its folder was open (since 5.4.0.3 r5). Fixed with every similar fault we found; the library lists work exactly as in the official version again.
- **rekordbox sticks are never analysed again**: waveforms, grid, cues and loops come from the stick with the first load, also on linked players and from write-protected cards; faults that could remove cues from a stick are fixed.
- **Linked players follow without delay**, also in loops, scratches and reverse; tracks appear there sooner.
- **Stems on official streaming rows**: TIDAL (your own login), SoundCloud, Apple Music and Amazon Music, with any `Stems Processing` choice; protected streams are left alone.
- **Settings are tap buttons again**; where `- / +` is left, `+` always means more.
- **New, off by default**: `Settings → Mixer → Output EQ` on all-in-ones, `Settings → Mic / Aux → Mic FX` on SC LIVE 4 / SC LIVE 2, and `Profile → Playback → Stems FX Pads` on the 32-bit models.
- **Effects and DVS**: Beats, Feedback and Frequency change every PX effect again, Space (PX) is audible; DVS decks follow the record directly and find their input by themselves.
- **More**: faster lists, about 100 MB more free memory, `Profile → Library → Analyze Playlist` is off by default and uses Engine's own analysis, Track Info opens the keyboard again, a touch skips the opening film, and theme Mods no longer hang the deck.

### 5.4.0.4 r3

Decks already on 5.4.0.4 or 5.4.0.4 r2 update in `Settings → About / Update → Update`; the version still reads 5.4.0.4, and music, library and settings are kept.

- **PX effects are audible again** on SC LIVE 4 and the other boards that share one FX unit (in r2 they were nearly silent).
- **rekordbox 7.3 on Windows over Pro DJ Link**: tracks load instead of "Track download failed"; the **rekordbox music folder** field takes several folders separated by `;`.
- **Stems**: on **Official (Engine)**, the swipe-left **Stems** on stock streaming rows (SoundCloud for Go+, Apple Music, Amazon Music) and real TIDAL rows runs Engine's own Stems again; Web Console **Deck → Stems quality** adds **High** (`htdemucs_ft`) for a LAN Computer or Server that has it.
- **FX lists**: all 10 Touch FX on Mixstream Pro / Pro+ / Pro Go; hide the Beat FX you never use in Web Console **Deck → Beat FX in the effects list**.
- **Library**: Track Gain readings are also kept on the library's USB drive or SD card; Web Console **Extras → Import Traktor cues from MP3 files** imports the hot cues, loops, grid and key Traktor saved inside MP3 files (off by default).
- **More**: the screen rests while the deck view is covered and still, **Deck language** in the Web Console switches without restarting Engine (except in `Ultra`), and the installer asks again after a blank stock-version answer.

### 5.4.0.4 r2

Decks already on 5.4.0.4 update in `Settings → About / Update → Update`; the version still reads 5.4.0.4, and music, library and settings are kept.

- **rekordbox hot cues are back**: tracks from a freshly plugged rekordbox stick load with their hot cues again, and the overview waveform comes from the stick's rekordbox data again (fixes a 5.4.0.4 regression).
- **Access code and QR code hidden**: `Settings → About / Update` shows the console access code and QR code only after a tap on **Tap to show**; they hide again on a second tap, when you leave the page, when the screen saver starts, or after a minute.
- **SSH password on first-gen decks**: set a root password (only its hash is kept) or add a public key in the Web Console under **Remote & live → SSH access**; **Remove password** takes it away. A fresh install keeps SSH off until you add one.
- **Big folders list at once again**, on decks signed in to no EngineX streaming service.
- **4-deck view, deck header and screen saver**: stock text sizes for the 4-deck title and artist, no cut-off header text at `UI Scale` above 100 %, and the stock screen saver dims the whole screen.
- **EQ/Stems badges are optional**: off by default; turn them on in `Profile → Playback → Show EQ/Stems Mode Badges`.
- **A LINE switch keeps the deck's track** on PRIME 4 / PRIME 4+ (and `Line In` on SC LIVE 4 / PRIME 4 G2); **DVS on the all-in-ones** takes the right input, and the Web Console shows it and its level.
- **PX effects on SC LIVE 4** play the selected effect, and a held Beat FX `Reverb` no longer crackles.
- **More**: the opening film plays in full (touch the screen to skip, works since r4), the deck language changes at once, the Web Console says when a setting applies in safe mode or on full storage, crash logs are kept, and Factory Reset on second-gen decks matches the stock reset.

### 5.4.0.4

- **Tap waveform to preview**: turn on `Profile → Library → Tap waveform to preview` (off by default), then tap a track's waveform in any list to hear it from that point, even when the row is not selected.
- **SoundSwitch quick access**: turn on `Settings → Services → SoundSwitch Quick Access` (off by default) for a lighting button next to the clock while Lighting is on; one tap opens SoundSwitch.
- **Performance Mode asks first**: `Club`, `Minimal` and `Ultra` now show what they pause before switching (deck and Web Console), and paused features say why; `Layer A Output` / `Layer B Output` use the `- / +` stepper on players.
- **rekordbox grids & B2B sticks**: rekordbox Dynamic grids no longer make the BPM change on almost every beat, and constant-tempo grids load as one straight grid you can shift; while a freshly plugged rekordbox stick is being prepared, only that stick waits and the other drives and streaming stay usable.
- **rekordbox playlists added after a re-export appear again**: a playlist you add in rekordbox (at the top level or inside a folder) and re-export now shows up on the deck in its original folders, instead of the old tree coming back as duplicate `Folder (rekordbox)` branches (fixes a 5.4.0.3 r5 regression).
- **Track title and artist are back in the deck header**: fixes the 5.4.0.3 r5 bug that left only time, key and BPM in the header, often seen after changing `UI Scale` (fix by `@sklempert`).
- **DVS decks without timecode leave the platter to you**: with a `DVS Deck` row on and no timecode coming in, the platter scratches and lets go as on stock again, and the MIXSTREAM PRO level meters follow their own decks (fixes a 5.4.0.3 r5 bug on all-in-ones).
- **New startup animation**: a short film plays while the deck starts, ending on the EngineX logo.
- **Color FX takes over at once**: on every mixer model the chosen Color FX starts the moment the knob leaves the centre, with no stock filter cutting in first; per-button rows now read `Filter Button`, `Echo Button` and so on.
- **FX LED and pad brightness on SC LIVE**: `FX Off on Track Load` now switches the effect off exactly like the FX button, so the LED stops flashing (SC LIVE 4, SC LIVE 2, PRIME GO); on SC LIVE 4 every `Pad LED Brightness` step is visibly different.
- **Beatport after a cold start & fuller logs (PRIME 4 G2, SYSTEM ONE)**: Beatport and the other EngineX services stay signed in when the deck starts with the network already up, and **Download logs** in the Web Console now keeps the whole session plus the previous one.
- **Second-gen updates need less space**: on-screen updates keep unchanged files instead of copying them, and the PC installer sizes its USB transfer image to the update, so it can no longer run out of room on PRIME 4 G2 and SYSTEM ONE.

### 5.4.0.3 r5 (beta of 5.4.0.4)

- **Performance Mode (`Settings → Device → Performance Mode`)**: built-in `Standard`, `Club`, `Minimal`, and `Ultra` modes (replacing the Minimal Club Mode Mod) alongside faster default browsing on Gen-1 decks.
- **Instant Stems on every deck & Track Gain on Load**: turn on `Settings → Services → Instant Stems` (and Web Console) with multi-deck buffer sizing across all 16 models; balance loudness on load via `Profile → Playback → Track Gain on Load` and `Analyze loudness`.
- **On-deck Read-only media, AZ04 APFS & Load Profile Prompt**: `Profile → Library → Read-only media` (`Ask when inserted` with a 10 s insert popup, `Always read-only`, `Always normal`), `Profile → Library → APFS drives (read-only, experimental)` on `PRIME 4 G2` / `SYSTEM ONE`, and `Settings → Device → Load Profile Prompt` (`Ask Every Time`, `Always Yes`, `Always No`).
- **DVS timecode, player audio & jog tuning**: `Profile → Playback → DVS Deck 1–4` on PRIME 4, PRIME 4+, PRIME 4 G2, SC LIVE 4 and SYSTEM ONE; `Profile → Playback → Layer A Output` / `Layer B Output` (`Line 1.228 V`, `Line 0.316 V`), `Output Resampler` (`5.4 Sinc` / `5.3 Cubic`), and `Settings → Device → Jog Nudge Curve` / `Jog Max Bend` on players; `Profile → Playback → Reverb Off Tail` and wired PX Beat FX knobs on 32-bit consoles; smoother `±8%` pitch-fader steps.
- **Hot Cue comments, 5% steppers, SoundCloud Go+ & live tracklist**: edit **Hot Cue Comments** (`Hot Cue 1`–`8`) directly in **Track Info**; 5% `- / +` steppers for Sampler and Bluetooth volume in **Control Center**; stock Engine `SoundCloud` restored for Go+ beside `SoundCloud (EngineX)`; `Settings → Services → Auto Tracklist on Record` (plus shared set tracklist on linked players); RGB → 3-Band overview fix, SC LIVE 4 FX LED alignment, and `LC6000` Deck 3/4 on `PRIME 4 G2`.
- **New official Mods**: **Dual OS Switch** (`dual-os-switch`), **Russian Keyboard** & **Hebrew Keyboard** (`Settings → Device → Keyboard Layout`), and opt-in **Akai LPD8** control (`rmx-lpd8`).

### 5.4.0.3

- **Faster startup & safe slow-USB recording**: quicker boot and smooth stop, eject, and power-off when recording to slower USB drives.
- **Optional BeatGridX analyzer**: choose `Engine` (default) or `BeatGridX` under `Profile → Library → Analysis Engine`, plus batch `Analyze` for folders and playlists.
- **Stems Manager & on-deck actions**: manage all `.stems` files in the Web Console, or swipe left to re-analyze and right to delete Stems in the on-deck Stems list.
- **17 Color FX styles & Mixstream Reverb**: choose from 17 Pioneer-style Color FX under `Profile → Playback → Global Color FX Style`, assign per Sweep FX button, and use `Reverb` on Mixstream Pro models.
- **Read-only USB & Mac APFS**: protect borrowed sticks in Web Console (**Settings → Media / Library → Read-only media**) or per rekordbox drive with an empty `ENGINEX-RB-OFF` folder beside `PIONEER` (an on-deck setting and insert prompt arrive in 5.4.0.3 r5); 32-bit Gen-2 decks now read Mac `APFS` drives too.
- **More controls & streaming**: `Hide Roll Triplets`, enforced `Sync Guard Tolerance`, OneDrive / Google Drive / Deezer Family support, portrait layout fit on `SYSTEM ONE`, and `LC6000` over a USB hub.

Full changelog and release assets: [GitHub Releases](https://github.com/Cd1s/EngineX-OS/releases)

---

<a id="install"></a>

## Download & Install

### 1. Desktop Installer (required once on stock Gen-2 decks)

- [Windows 10/11 x64](https://github.com/Cd1s/EngineX-OS/releases/latest/download/EngineX-Installer-5.4.0.5-windows-amd64.zip)
- [macOS Apple Silicon](https://github.com/Cd1s/EngineX-OS/releases/latest/download/EngineX-Installer-5.4.0.5-macos-arm64.zip)
- [macOS Intel](https://github.com/Cd1s/EngineX-OS/releases/latest/download/EngineX-Installer-5.4.0.5-macos-amd64.zip)
- [Linux x86_64](https://github.com/Cd1s/EngineX-OS/releases/latest/download/EngineX-Installer-5.4.0.5-linux-amd64.tar.gz)

Update stock Gen-2 decks to official Engine OS `5.4.0+` first, unplug USB/SD drives, and back up internal music (first-time USB unlock erases internal storage). Unzip and run `Install-EngineX.bat` / `.command` / `./install-enginex.sh`. On `PRIME 4 G2` and `SYSTEM ONE`, power off and back on when writing finishes.

### 2. First-Generation Models — Direct USB Stick (`*-Update.img`)

Copy the matching file unrenamed to the root of a FAT32/exFAT USB stick and open **Settings → About / Update → Firmware Update Mode → Options → USB/SD**:

- **Denon DJ SC5000 Prime**: [`SC5000-5.4.0.5-EngineX-OS-Denon-SC5000-Prime-JP07-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/SC5000-5.4.0.5-EngineX-OS-Denon-SC5000-Prime-JP07-Update.img)
- **Denon DJ SC5000M Prime**: [`SC5000M-5.4.0.5-EngineX-OS-Denon-SC5000M-Prime-JP08-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/SC5000M-5.4.0.5-EngineX-OS-Denon-SC5000M-Prime-JP08-Update.img)
- **Denon DJ SC6000 Prime**: [`SC6000-5.4.0.5-EngineX-OS-Denon-SC6000-Prime-JP13-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/SC6000-5.4.0.5-EngineX-OS-Denon-SC6000-Prime-JP13-Update.img)
- **Denon DJ SC6000M Prime**: [`SC6000M-5.4.0.5-EngineX-OS-Denon-SC6000M-Prime-JP14-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/SC6000M-5.4.0.5-EngineX-OS-Denon-SC6000M-Prime-JP14-Update.img)
- **Denon DJ PRIME 4**: [`PRIME4-5.4.0.5-EngineX-OS-Denon-PRIME-4-JC11-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/PRIME4-5.4.0.5-EngineX-OS-Denon-PRIME-4-JC11-Update.img)
- **Denon DJ PRIME 2**: [`PRIME2-5.4.0.5-EngineX-OS-Denon-PRIME-2-JC16-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/PRIME2-5.4.0.5-EngineX-OS-Denon-PRIME-2-JC16-Update.img)
- **Denon DJ PRIME GO**: [`PRIMEGO-5.4.0.5-EngineX-OS-Denon-PRIME-GO-JP11-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/PRIMEGO-5.4.0.5-EngineX-OS-Denon-PRIME-GO-JP11-Update.img)
- **Numark Mixstream Pro**: [`MIXSTREAMPRO-5.4.0.5-EngineX-OS-Numark-Mixstream-Pro-NH08-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/MIXSTREAMPRO-5.4.0.5-EngineX-OS-Numark-Mixstream-Pro-NH08-Update.img)

### 3. Second-Generation Models — USB Stick or On-Screen Update (`*-Update.img`)

Once unlocked with `EngineX-Installer`, update from a USB stick below or tap **Settings → About / Update → Update** on the deck:

- **Denon DJ SC LIVE 4**: [`SCLIVE4-5.4.0.5-EngineX-OS-Denon-SC-LIVE-4-JP21-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/SCLIVE4-5.4.0.5-EngineX-OS-Denon-SC-LIVE-4-JP21-Update.img)
- **Denon DJ SC LIVE 2**: [`SCLIVE2-5.4.0.5-EngineX-OS-Denon-SC-LIVE-2-JP20-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/SCLIVE2-5.4.0.5-EngineX-OS-Denon-SC-LIVE-2-JP20-Update.img)
- **Denon DJ PRIME 4+**: [`PRIME4PLUS-5.4.0.5-EngineX-OS-Denon-PRIME-4-Plus-JC11S-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/PRIME4PLUS-5.4.0.5-EngineX-OS-Denon-PRIME-4-Plus-JC11S-Update.img)
- **Denon DJ PRIME GO+**: [`PRIMEGOPLUS-5.4.0.5-EngineX-OS-Denon-PRIME-GO-Plus-JP11S-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/PRIMEGOPLUS-5.4.0.5-EngineX-OS-Denon-PRIME-GO-Plus-JP11S-Update.img)
- **Numark Mixstream Pro+**: [`MIXSTREAMPROPLUS-5.4.0.5-EngineX-OS-Numark-Mixstream-Pro-Plus-NH08S-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/MIXSTREAMPROPLUS-5.4.0.5-EngineX-OS-Numark-Mixstream-Pro-Plus-NH08S-Update.img)
- **Numark Mixstream Pro Go**: [`MIXSTREAMPROGO-5.4.0.5-EngineX-OS-Numark-Mixstream-Pro-Go-NH10-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/MIXSTREAMPROGO-5.4.0.5-EngineX-OS-Numark-Mixstream-Pro-Go-NH10-Update.img)
- **Denon DJ PRIME 4 G2**: [`PRIME4G2-5.4.0.5-EngineX-OS-Denon-PRIME-4-G2-JP24-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/PRIME4G2-5.4.0.5-EngineX-OS-Denon-PRIME-4-G2-JP24-Update.img)
- **Rane SYSTEM ONE**: [`SYSTEMONE-5.4.0.5-EngineX-OS-Rane-SYSTEM-ONE-RMZ2-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/SYSTEMONE-5.4.0.5-EngineX-OS-Rane-SYSTEM-ONE-RMZ2-Update.img)

**Return to Official Engine OS**: On Gen-2 decks, click **Revert to Stock** in the `:8080` Web Console. On Gen-1 decks, run `Restore-Official-Firmware` from the installer folder. Step-by-step guides: <https://enginexdj.com>

---

<a id="sponsor"></a>

## Sponsor & Support

<table>
<tr>
<td width="33%" align="center" valign="top">
<img src="./docs/assets/sponsor-wechat.jpg" height="260" alt="WeChat Appreciation QR Code"><br>
<b>WeChat Pay</b><br>
<sub>Scan with WeChat</sub>
</td>
<td width="33%" align="center" valign="top">
<img src="./docs/assets/sponsor-binance-pay.jpg" height="260" alt="Binance Pay QR Code"><br>
<b>Binance Pay</b><br>
<sub>Binance ID: <code>565380652</code> (0 fee)</sub>
</td>
<td width="33%" align="center" valign="top">
<img src="./docs/assets/sponsor-evm-usdt.jpg" height="260" alt="USDT EVM QR Code"><br>
<b>USDT / USDC (EVM Chains)</b><br>
<sub><code>0x35e0c53dd887b37cd5db0064291f7c5a7442bc91</code></sub>
</td>
</tr>
</table>

<div align="center">
<sub>GPL-3.0-or-later · EngineX OS is an independent open-source project not affiliated with inMusic Brands, Denon DJ, Numark, or Rane. No stock firmware binaries are distributed in this repository.</sub>
</div>
