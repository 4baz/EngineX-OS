# Pitch parameters

The module quantises controls to the reference 8-bit range before applying these curves.

| ID | Meaning | Range | Centre code | Default | Smoothing |
| --- | --- | --- | --- | --- | --- |
| `CFX_P_COLOR` | Bipolar pitch shift | -12 to +12 semitones, piecewise linear at 0, 0.1, 0.25, 0.5, 0.75 and 1.0 of travel | 127 and 128 are neutral | 0 semitones | 4 ms to 500 ms from `CFX_P_PARAM` |
| `CFX_P_PARAM` | Glide time | 4 ms to 500 ms, exponential | n/a | 44.7 ms | Applies to the shift target |

The wet path uses a two-head, WSOLA-aligned resampler with 22 ms grains and a +/-10 ms alignment search. The dry path has the same fixed latency, 21.1 ms at 48 kHz, so returning the colour control to the neutral band releases to a delayed, bit-exact dry signal. Single tones from 55 Hz through 1 kHz stay within 12 cents at the tested +/-1, +/-3, +/-7 and +/-12 semitone shifts. At 41.2 Hz, the +/-1 semitone case can remain within about 100 cents because its half-period exceeds the 10 ms alignment search.

The time-domain overlap can smear unrelated simultaneous notes. The checked chord-plus-bass render reaches a fitted partial SDR of at least 10 dB at the tested shifts. A transient can be phase-dependent, with the measured click peak loss reaching about 35 dB at -12 semitones. Returning the colour to centre can briefly produce a wet/dry phase dip of up to about 7 dB while the release fade completes.
