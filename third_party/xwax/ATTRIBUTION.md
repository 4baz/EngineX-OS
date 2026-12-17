# Third-party attribution: xwax / Mixxx timecoder

The files in this directory are vendored from Mixxx's `lib/xwax` (originally
from Mark Hills' `xwax`, https://xwax.org/, with Mixxx's Kalman pitch
estimator, Traktor MK2 110-bit decoder, Pioneer Rekordbox vinyl, and
Algoriddim definitions, https://github.com/mixxxdj/mixxx/tree/main/lib/xwax).

- **Upstream copyright**: Copyright (C) 2021 Mark Hills <mark@xwax.org> and Mixxx contributors
- **Licence**: GNU General Public License, version 3 (GPL-3.0), compatible with EngineX OS (GPL-3.0-or-later)

## Upstream revision provenance

The import commit (`05e85f175`) and the DVS lane handoff preserve the source
family (Mixxx `lib/xwax`, originally xwax), but they do not preserve a Mixxx
release, xwax release, or upstream commit ID. The vendored files also contain
no revision marker beyond the 2021 copyright notices. An exact revision cannot
be reconstructed from the available repository history without guessing, so
the per-file records below deliberately say **not recoverable** rather than
claiming an unverified pin.

| Vendored file | Upstream revision |
| --- | --- |
| `complex.h` | Not recoverable from the imported history |
| `debug.h` | Not recoverable from the imported history |
| `filters.c` | Not recoverable from the imported history |
| `filters.h` | Not recoverable from the imported history |
| `fmatrix.c` | Not recoverable from the imported history |
| `fmatrix.h` | Not recoverable from the imported history |
| `lut.c` | Not recoverable from the imported history |
| `lut.h` | Not recoverable from the imported history |
| `lut_mk2.c` | Not recoverable from the imported history |
| `lut_mk2.h` | Not recoverable from the imported history |
| `pitch.h` | Not recoverable from the imported history |
| `pitch_kalman.c` | Not recoverable from the imported history |
| `pitch_kalman.h` | Not recoverable from the imported history |
| `ringbuffer.c` | Not recoverable from the imported history |
| `ringbuffer.h` | Not recoverable from the imported history |
| `timecoder.c` | Not recoverable from the imported history |
| `timecoder.h` | Not recoverable from the imported history |
| `timecoder_mk2.c` | Not recoverable from the imported history |
| `timecoder_mk2.h` | Not recoverable from the imported history |
| `types.h` | Not recoverable from the imported history |

## EngineX OS modifications

1. `timecoder.c`:
   - Added `pioneer_cd` (`seed=0x08d02`, `taps=0x2e89a`, `length=1020000`, `safe=1015000`) verified against Pioneer DJ's official `rekordbox_Control_Signal.wav`.
   - Added `virtualdj_cd` (`seed=0x39017`, `taps=0x3fffe`, `length=1048575`, `safe=1045000`) verified against Atomix VirtualDJ's official `timecode_vdj8cd.flac`.
   - Set `.threshold = (128 << 16)` on `algoriddim_a` / `algoriddim_b` for parity with the other 1000 Hz profiles.
   - Allowed `lut_dir_path == NULL` in `timecoder_find_definition()` to build Traktor MK2 LUTs in memory.
   - Added `timecoder_definition_count()`, `timecoder_definition_at()`, and `timecoder_free_definition_lookup()`, and fixed `timecoder_free_lookup()` to clear `def->lookup = false`.
   - Fixed undefined left-shift on negative `int16_t` samples in `timecoder_submit()` and `log10(0)` guard on digital silence.
2. `lut.c` and `lut_mk2.c`:
   - Free partial allocations on OOM and NULL pointers in `lut_clear*()`.
   - Call `munlock()` on LUT allocations under `#ifdef __linux__` so LUT memory is not pinned when loaded inside an `mlockall()` audio host.
3. `timecoder_mk2.c`:
   - Quoted local includes (`"debug.h"`, `"lut_mk2.h"`), removed non-static `inline` on `fwd_mk2`/`rev_mk2` for `-O0` linkage, and fixed `fclose(fp)` leak on `lut_load_mk2()` success path.
