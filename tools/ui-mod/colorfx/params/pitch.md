# Pitch parameters

The module quantises controls to the reference 8-bit range before applying these curves.

| ID | Meaning | Range | Centre code | Default | Smoothing |
| --- | --- | --- | --- | --- | --- |
| `CFX_P_COLOR` | Bipolar pitch shift | -12 to +12 semitones, piecewise linear at 0, 0.1, 0.25, 0.5 and 1.0 of travel | 127 and 128 are neutral | 0 semitones | 4 ms to 500 ms from `CFX_P_PARAM` |
| `CFX_P_PARAM` | Glide time | 4 ms to 500 ms, exponential | n/a | 44.7 ms | Applies to the shift target |

The wet path uses a two-head, WSOLA-aligned resampler. The dry path has the same fixed latency so returning the colour control to the neutral band releases to a delayed, bit-exact dry signal.
