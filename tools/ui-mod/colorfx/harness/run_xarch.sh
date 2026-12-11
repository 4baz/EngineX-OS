#!/bin/sh
# Cross-architecture check: builds cfx_render natively and for armhf (-ffp-contract=off both), renders a standard scenario set for
# every effect of the registry (plus the harness test effect) and compares the output hashes, printing which effects agree bit for bit.
#   sh harness/run_xarch.sh [effect ...]        (needs gcc and arm-linux-gnueabihf-gcc on the host: Oracle-Bogota-arm, Oracle-Batam-arm)
# Exit 0 when everything agrees, 1 on any difference (XARCH_SOFT=1: always 0, print only).
# Scenarios: S1 48 kHz stereo music, 225-frame blocks, colour ramp through the centre, hold, parameters, a reset, 2 s tail;
#            S2 44.1 kHz mono sweep, 64-frame blocks, steps on colour and param, a rate switch to 48 kHz at 3 s;
#            S3 96 kHz stereo noise, 1000-frame blocks, colour at the minimum, param at the maximum, feedback and time high, a reset in the tail.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
OUT=${OUT:-/tmp/cfx-xarch-$$}
ARM_CC=${ARM_CC:-arm-linux-gnueabihf-gcc}
ARM_EXTRA="-mthumb -march=armv7-a -mfpu=neon -mfloat-abi=hard"
mkdir -p "$OUT"
CC=${NATIVE_CC:-gcc} EXTRA= OUT="$OUT/native" sh "$here/build.sh" cfx_render >/dev/null
CC="$ARM_CC" EXTRA="$ARM_EXTRA" OUT="$OUT/armhf" sh "$here/build.sh" cfx_render >/dev/null
N="$OUT/native/cfx_render"; A="$OUT/armhf/cfx_render"
if [ $# -gt 0 ]; then effects="$*"; else effects=$($N --list | grep -v '^none$'); fi

scen() { # scen <binary> <effect> <n>
    b=$1; e=$2
    case $3 in
    1) "$b" --quiet --hash --effect "$e" --gen music --rate 48000 --channels 2 --duration 8 --tail 2 --block 225 \
           --set color=0.8 --set param=0.7 --set time=0.6 --set feedback=0.6 \
           --auto "color:ramp:0.5@0,0@2,1@5,0.5@7.5; hold:1@3,0@4" --reset-at 6.5 ;;
    2) "$b" --quiet --hash --effect "$e" --gen sweep --rate 44100 --channels 1 --duration 5 --tail 1 --block 64 \
           --auto "color:0.2@0,0.5@1,0.9@2,0.1@4; param:0.3@0.5,0.9@3.5" --rate-switch 3.0:48000 ;;
    3) "$b" --quiet --hash --effect "$e" --gen noise:0.3 --rate 96000 --channels 2 --duration 3 --tail 2 --block 1000 \
           --set color=0 --set param=1 --set time=0.9 --set feedback=0.9 --reset-at 4.2 ;;
    esac | sed 's/^hash=\([0-9a-f]*\).*/\1/'
}
bad=0; total=0
printf '%-12s %-9s %-9s %-9s\n' effect S1 S2 S3
for e in $effects; do
    row=""
    for s in 1 2 3; do
        total=$((total + 1))
        hn=$(scen "$N" "$e" $s) || hn=ERR
        ha=$(scen "$A" "$e" $s) || ha=ERR
        if [ "$hn" = "$ha" ] && [ "$hn" != ERR ]; then r=MATCH; else r=DIFF; bad=$((bad + 1)); echo "  $e S$s: native=$hn armhf=$ha" >> "$OUT/diffs.txt"; fi
        row="$row $(printf '%-9s' $r)"
    done
    printf '%-12s%s\n' "$e" "$row"
done
echo "$((total - bad)) of $total scenario renders agree bit for bit between native and armhf"
[ -f "$OUT/diffs.txt" ] && cat "$OUT/diffs.txt"
rm -rf "$OUT"
[ "$bad" -eq 0 ] || [ "${XARCH_SOFT:-0}" = 1 ]
