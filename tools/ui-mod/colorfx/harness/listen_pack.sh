#!/bin/sh
# Renders the listening pack on the harness music signal: for every effect (or the ones named), 48 kHz, 8 s, 16-bit stereo WAV.
#   sh harness/listen_pack.sh OUTDIR [effect ...]          e.g.  sh harness/listen_pack.sh /tmp/pack echo
# Files per effect: <effect>-centre.wav (colour 0.5), -min (0), -max (1), -sweep (colour 0 -> 1 -> 0 over the clip, 4 s per leg),
# -sweep-slow (one slow leg 0 -> 1 through the centre over the whole clip), -param-min and -param-max (param 0 and 1, colour 0.8).
# Plus music-dry.wav and README.md. Set CFX_COMMIT to the commit being rendered (it goes into the README). Builds cfx_render with gcc
# into a temp directory: run it on a build host, never on the Mac.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
[ $# -ge 1 ] || { echo "usage: listen_pack.sh OUTDIR [effect ...]" >&2; exit 2; }
out=$1; shift
mkdir -p "$out"
tmp=$(mktemp -d /tmp/cfx-pack-XXXXXX)
trap 'rm -rf "$tmp"' EXIT
CC=${CC:-gcc} OUT="$tmp" sh "$here/build.sh" cfx_render >/dev/null
R="$tmp/cfx_render"
if [ $# -gt 0 ]; then effects="$*"; else effects=$($R --list | grep -v '^_\|^none$'); fi
commit=${CFX_COMMIT:-unknown}
COMMON="--rate 48000 --channels 2 --gen music --duration 8 --block 512 --format pcm16 --quiet"
$R --effect none $COMMON --out "$out/music-dry.wav"
{
cat <<MD
# ColorFX listening pack

Source: harness commit \`$commit\`. All files: 48 kHz, 8 s, 16-bit stereo WAV, rendered by \`harness/listen_pack.sh\` from the
deterministic \`cfx_music\` signal (124 BPM house/techno, peak -3 dBFS, RMS -14 dBFS, a sparse breakdown from about 3.9 s to 6.8 s so
tails and gates are audible). Block size 512; every other control stays at its default (0.5, hold off).

- \`music-dry.wav\`: the unprocessed signal.

| file | what it is | parameters |
| --- | --- | --- |
MD
for e in $effects; do
cat <<MD
| \`$e-centre.wav\` | $e at the neutral centre | color 0.5 |
| \`$e-min.wav\` | $e at the minimum colour | color 0 |
| \`$e-max.wav\` | $e at the maximum colour | color 1 |
| \`$e-sweep.wav\` | colour swept 0 -> 1 -> 0 over the clip (4 s per leg), crossing the centre at 2 s and 6 s | color ramp 0@0, 1@4, 0@8 |
| \`$e-sweep-slow.wav\` | one slow leg through the centre | color ramp 0@0, 1@8 |
| \`$e-param-min.wav\` | second control at the minimum | color 0.8, param 0 |
| \`$e-param-max.wav\` | second control at the maximum | color 0.8, param 1 |
MD
done
} > "$out/README.md"
for e in $effects; do
    $R --effect "$e" $COMMON --set color=0.5 --out "$out/$e-centre.wav"
    $R --effect "$e" $COMMON --set color=0 --out "$out/$e-min.wav"
    $R --effect "$e" $COMMON --set color=1 --out "$out/$e-max.wav"
    $R --effect "$e" $COMMON --auto "color:ramp:0@0,1@4,0@8" --out "$out/$e-sweep.wav"
    $R --effect "$e" $COMMON --auto "color:ramp:0@0,1@8" --out "$out/$e-sweep-slow.wav"
    $R --effect "$e" $COMMON --set color=0.8 --set param=0 --out "$out/$e-param-min.wav"
    $R --effect "$e" $COMMON --set color=0.8 --set param=1 --out "$out/$e-param-max.wav"
    echo "rendered $e"
done
echo "pack: $out ($(ls "$out" | wc -l | tr -d ' ') files)"
