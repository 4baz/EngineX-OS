# Bugs of the official Engine software that EngineX repairs

EngineX runs on top of the official Engine DJ software. Some of what we repair is not ours: the bug is in the official program, and
EngineX corrects it while that program runs. This page keeps those repairs in one place, for two reasons.

1. **inMusic may repair the same bug one day.** Two repairs of one bug can add up to a new one. With every new official version each
   entry below is checked before ours is carried over.
2. **If a repair of ours ever does harm, it can be taken back alone.** Every entry names its switch and its place in the code.

## What happens with a new official version

- A repair never travels by itself. Each one is tied to the exact official program it was made for: the hook compares the program's build
  number and the instructions at the place it changes. On any other program it does nothing.
- For a new version, first run the entry's check on the **official** program, without our repair.
  - **The bug is still there:** find the new places, fill in the table of that build, run the entry's test.
  - **The bug is gone:** leave the places of that build empty, note the version under "Repaired officially in", and say so in the release
    notes. Older official versions keep the repair.
- To see whether a complaint comes from one of these repairs, switch it off on the unit: Web Console, **Help and system → EngineX
  features**, then restart Engine. The name of the switch is given with each entry.

## 1. Synced decks land one sound block late (#543)

| | |
| --- | --- |
| What the DJ hears | Two decks in SYNC, on one unit or on two linked players, are a few milliseconds apart: 9.4 ms on the players, 11.6 ms on the Mixstreams. With the same song on both decks it sounds hollow. It stays until SYNC is pressed again |
| When | After a beat jump, a hot cue or a loop on the leading deck. After a plain press of SYNC now and then: 14 of 204 with 5.4.0, 5 of 57 with 5.3.0, only 2 of 95 with 5.0.4, and those by less than 3 ms |
| Official versions | **5.0.3, 5.0.4, 5.3.0 and 5.4.0**, each measured in the sound of the official SC5000 software on 2026-12-24 (5.4.0 also on Mixstream Pro). Late after jumps of the leading deck: 46 of 46 with 5.0.4, 9 of 9 with 5.3.0; with 5.0.3 a beat jump 9.3 ms and a hot cue 7.2 ms. The instructions at that place are the same in all of them, so older versions and all models should have it too. It was first noted here as a bug of 5.4.0 only; that was wrong |
| Cause | All synced decks follow one beat clock. Engine sets that clock to the place the leading deck had one block of sound ago |
| Our repair | Since 5.4.0.5 r2: the clock gets the place of the moment. `tools/ui-mod/sync_phase.h`, `install_sync_phase()` in `tools/ui-mod/engine_ui_hook.c`; checklist row 1143; switch `sync-phase` |
| Is it still in a new version? | In the sound: `SFX_STOCK=1 SFX_DRIVER=$PWD/tools/az01-packer/sync-land-driver.py bash tools/az01-packer/stem-fx-sandbox.sh <work-dir> JP07 NH08`. **FAIL** with jumps 9 to 12 ms late: still there. **PASS**: repaired officially. In the code: `tools/ui-mod/test_sync_phase.c` runs the clock of the official program itself and says whether it ends one block behind |
| To take ours out | Leave `sync_step_slot` and the four addresses after it at 0 for that build |
| Repaired officially in | - |

## 2. The loudest hits are missing in the large waveform from the second load on

| | |
| --- | --- |
| What the DJ sees | Gaps at the loudest hits of the large waveform. One song looks different on two linked players, or after it is loaded again |
| When | Every load but the first; most of all in music whose beat is a whole number of drawing blocks (126 BPM) |
| Official versions | 5.4.0, all three programs. Older ones not checked |
| Cause | A block whose value comes out a hair above 1 is taken for damaged and drawn as silence. The loudest hit divided by itself is 1 or 1.0000001, as the rounding falls |
| Our repair | Since 5.4.0.5 r2: `wf_keep_loudest()` in `tools/ui-mod/engine_ui_hook.c`; checklist row 1144; part of the switch `rb-bridge` |
| Is it still in a new version? | `tools/shadow-twin/check_shadow_waves.py` without the call: blocks "differ" between the first and the second load |
| To take ours out | Remove the call in `waveform_job_run()` for that build |
| Repaired officially in | - |

## 3. Songs do not sound clean at a changed tempo (#544)

First noted as "the sound of 5.4 is harsher than that of earlier versions". Measured on 2026-12-24 with the official software of three versions; the repair is being tested.

| | |
| --- | --- |
| What the DJ hears | High notes sound slightly harsh, not clean |
| When | **Key Lock on:** as soon as the tempo is not at 0. **Key Lock off:** whenever the song has to be converted: every tempo but 0; 44.1 kHz songs on SC5000 and SC6000 and 48 kHz songs on the other models even at 0 |
| Official versions | 5.0.4, 5.3.0 and 5.4.0 alike (SC5000, PRIME 4 and Mixstream Pro software). New in 5.4.0: a clean converter for songs of another sample rate with Key Lock on, and a better last conversion on the players, 48 to 96 kHz (`Output Resampler` chooses, #464, rows 509 and 1035). It no longer softens the treble (at 16 kHz 1.5 dB louder than 5.3.0 with Key Lock off, 3.5 dB with Key Lock on) and lets the false tones of the step before it through 1 to 3 dB louder. So SC5000 and SC6000 do sound harsher with 5.4.0 than with 5.3.0 |
| Cause | **Key Lock on:** Engine asks its time stretcher for an exact length and gets a rounded pitch (at +2 % 14,971 Hz instead of 15,000), which the stretcher takes back with a short curve: a second tone 84 Hz beside each high one, 14 dB below it at 15 kHz, so that its level goes up and down. **Key Lock off:** the song is read with a curve through four samples: 15 kHz comes out 1.7 dB too quiet with a false tone 14 dB below it |
| Our repair | Being tested, not in a release yet |
| Repaired officially in | - |

## Older repairs

These have their description, test and place in [`REGRESSION-CHECKLIST.md`](./REGRESSION-CHECKLIST.md) under the row given.

| Bug of the official software | Seen in | Row | Switch | Repaired officially in |
| --- | --- | --- | --- | --- |
| An auto loop slowly leaves the beat of a synced deck, or falls back from beat to tempo sync | 5.0.4, 5.3.0, 5.4.0 | 435 | `dsp-guards` | - |
| A set recording to a USB drive stops with "drive speed is too slow" after a pause of a few seconds in the drive | 5.0.4, 5.3.0, 5.4.0 | 434 | `dsp-guards` | - |
| Some FLAC files lose pieces, or go silent for good after a seek | 5.3.0, 5.4.0 | 438 | `dsp-guards` | - |
| A unit started on its battery stays at the brightness meant for mains power (PRIME GO, PRIME GO+, Mixstream Pro Go) | 5.4.0 | 614 | none, for that build only by its table | - |

A repair that is missing here belongs here: add it with the next change that touches it.
