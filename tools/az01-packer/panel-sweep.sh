#!/bin/bash
# Sandbox only, build host (native armhf): every button, knob and fader of a board's own panel in the real 5.4.0 Engine, without
# and with Shift, with a track on two decks, once with the stock QML files and once with the UI pack. Engine loads the board's controller file as on a
# deck (fx-led-sandbox.sh, panel_identity.py). PASS: Engine lives to the end both times and the run with the pack has no message
# that the run with the stock files does not have. About three minutes a board.
#   bash tools/az01-packer/panel-sweep.sh <new-private-dir> [board ...]        (default: every board below that the lab has an image of)
# Not JP14: its panel also reports the firmware of the platter motor, which the stand-in does not, and Engine quits to update it.
# Not the 64-bit boards: the panel stand-in is a 32-bit library.
# Run it before a release and after a change of a file under ControlSurfaceModules/ or airAssignments/, in the build host's
# enginex-run sandbox slot. PANEL_SWEEP_PACKS=<build_packs output> takes a pack that is already built.
. "${ENGINEX_MIGRATION:-$(git rev-parse --show-toplevel)/rootfs-overlay/usr/libexec/enginex-migration}"
ENGINEX_LAB=${ENGINEX_LAB:-$legacy_lab}
export ENGINEX_LAB
set -euo pipefail
REPO=$(cd "$(dirname "$0")/../.." && pwd)
W=$(realpath -m "${1:?new private sandbox directory required}")
shift
[ ! -e "$W" ] || { echo "refusing existing $W" >&2; exit 1; }
boards=("$@")
if [ $# = 0 ]; then
    boards=(JC11 JC16 NH08 JP07 JP08 JP11 JP13 JP20 JP21)
    for b in JC11S:PRIME4PLUS JP11S:PRIMEGOPLUS NH08S:MIXSTREAMPROPLUS NH10:MIXSTREAMPROGO; do
        [ ! -f "$ENGINEX_LAB/fw-5.4.0-gen2/${b#*:}-5.4.0-Update.img" ] || boards+=("${b%%:*}")
    done
fi
mkdir -p "$W"
packs=${PANEL_SWEEP_PACKS:-}
if [ -z "$packs" ]; then
    packs=$W/packs
    python3 "$REPO/tools/ui-mod/build_packs.py" --qrc "$ENGINEX_LAB/5.4.0/qrc" --out "$packs" > "$W/packs.log"
fi
# What Engine said about QML, without times, lines and numbers. Pictures that EngineX's service would hand out are not there.
kinds() {
    grep -aE 'ControlSurfaceModules|airAssignments|AssignmentFiles|Skins/|TypeError|ReferenceError|Error:|is not defined|binding loop|Unable to assign' "$1" \
        | grep -av 'SWEEP\|QML QQuickImage: ' \
        | sed -E 's/ +\[20[0-9-]+T.*//; s/^\[.\] //; s/\.qml:[0-9:]+/.qml/; s/0x[0-9a-f]+/0xN/g; s/[0-9]+(\.[0-9]+)?/N/g' | sort -u || true
}
bad=0
for b in "${boards[@]}"; do
    case "$b" in JC11 | JC11S) card="PRIME 4 Audio" ;; JP08 | JP13 | JP14) card=JP07 ;; JP11S) card=JP11 ;; NH08S) card=NH08 ;; *) card=$b ;; esac
    rootfs=
    for arm in stock pack; do
        (
            if [ "$arm" = stock ]; then export FXLED_STOCK=1; fi
            FXLED_BOARD=$b FXLED_CARD=$card FXLED_PACKS=$packs FXLED_ROOTFS=$rootfs FXLED_SECONDS=300 \
                bash "$REPO/tools/az01-packer/fx-led-sandbox.sh" "$W/$b-$arm" "$REPO/tools/az01-packer/panel-sweep-probe.qml" > "$W/$b-$arm.log" 2>&1
        ) || { tail -3 "$W/$b-$arm.log"; }
        rootfs=$W/$b-stock/rootfs.ext2
        kinds "$W/$b-$arm/run/engine.log" > "$W/$b-$arm.kinds" 2>/dev/null
    done
    new=$(comm -13 "$W/$b-stock.kinds" "$W/$b-pack.kinds")
    end=$(grep -alF 'SWEEP DONE|' "$W/$b-stock/run/engine.log" "$W/$b-pack/run/engine.log" 2>/dev/null | wc -l || true)
    sent=$(grep -ac ' OUT ' "$W/$b-pack/run/trace.log" 2>/dev/null || true)
    # A panel Engine did not take gets a handful of identity requests and nothing else.
    if [ "$end" = 2 ] && [ -z "$new" ] && [ "${sent:-0}" -gt 60 ]; then
        echo "PANEL SWEEP PASS|$b|$(wc -l < "$W/$b-stock.kinds") kinds of messages, all of them stock's|panel messages=$sent|$(grep -aoE 'strip mode changes=[0-9]+' "$W/$b-pack/run/engine.log")|"
    else
        bad=1
        echo "PANEL SWEEP FAIL|$b|runs that reached the end=$end of 2|panel messages=${sent:-0}|"
        [ -z "$new" ] || printf '    only with the pack: %s\n' "$new"
    fi
    rm -f "$W/$b-stock/rootfs.ext2" "$W/$b-pack/rootfs.ext2"
done
exit $bad
