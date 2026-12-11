# Space

Design (clean room, from the report's "all-pass and comb network with sample-rate-specific coefficient tables and a smoothed
8-bit space control"): SPACE send -> low cut -> per channel 8 parallel damped feedback combs (prime lengths 17.9 .. 69.7 ms for
the left set, a different set 1.1 .. 1.5 ms longer for the right) -> 4 series all-passes (5 .. 15 ms, the last two modulated
+-0.3 ms at 0.3 .. 0.5 Hz) -> sum with the ducked dry. Lengths come from a static per-rate table (`cfx_sp_tables`: 44.1, 48, 88.2,
96 kHz, distinct primes, left and right); other rates scale the nearest base table (44.1 kHz below 66.15 kHz, else 88.2 kHz)
to the nearest prime. All numbers are in static const blocks at the top of `cfx_space.h`.

| id | meaning | range | centre code | default | smoothing |
| --- | --- | --- | --- | --- | --- |
| `CFX_P_COLOR` (the SPACE control) | size of the space, distance from the centre | 8-bit code | 127 and 128 (neutral band, exactly dry) | 0.5 | send and dry 20 ms, size 100 ms |
| `CFX_P_PARAM` | tail brightness (damping) | 8-bit code, bipolar | 127 and 128 = nominal | 0.5 | 60 ms |

## SPACE
`a = |cfx_bipolar8(code, 127, 128)|` (0 .. 1) is the size position x. Everything below follows x:
- RT60: log2 table (0, 0.45 s), (0.5, 3 s), (1, 14 s). Per comb `g = 10^(-3 L / RT60)`, so the decay is in seconds at every rate.
- Damping: RT60 at 6 kHz is `lerp(0.60, 0.22, x) x RT60` (darker as it grows), times 2^(1.5 PARAM) and 2^(0.6 side).
- Which combs are heard: comb i input weight `0.12 + max(0, 1 - 2.2 |x - i/7|)`, normalised to unit sum of squares and by
  `sqrt(1 - g^2)`. Small x: the three short combs (18 .. 29 ms); large x: the three long ones (51 .. 70 ms). The weights are
  smoothed gains on the comb INPUTS; no delay length ever changes with the control (no zipper), and silent combs keep their
  tails.
- Wet send pwl(a): (0,0), (0.1,0.12), (0.5,0.75), (1,1.3). Dry pwl(a): (0,1), (0.1,0.98), (0.5,0.72), (1,0.45).
- Wet low cut rises from 60 Hz to 220 Hz with x (keeps the bass from washing out).
- Side: below the centre the tail is darker (2^-0.6 on the 6 kHz ratio), above it airier (2^+0.6).
Measured low-band RT60 (design in brackets): code 130 0.47 s (0.48), 150 0.86 (0.87), 175 1.84 (1.83), 200 3.65 (3.69), 255 about 14 s.

## PARAM
Bipolar from 127/128: moves the 6 kHz decay ratio by 2^(+-1.5). Measured at colour 190: low band 2.81 / 2.82 s, high band 0.72 s
(PARAM 20) against 2.25 s (PARAM 235).

## Tail management and stability
As Reverb: only the wet input fades (20 ms) when the control returns to the centre, size / side / damping are frozen while the
control is neutral, the tail rings out, then below -120 dB for 0.2 s the state is cleared and process() is a bit exact copy.
Stereo input feeds each side's combs with 70 % own and 30 % opposite channel. Memory: struct 324352 bytes.
