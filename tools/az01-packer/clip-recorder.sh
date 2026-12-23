#!/bin/bash
# Sandbox only, build host (aarch64 that also runs armhf), never ships: films the real Engine 5.4.0 with this checkout's UI hook, UI pack
# and services, for the website and the READMEs. The films are the screen itself, 60 pictures a second, with the sound of the master output.
#
#   bash tools/az01-packer/clip-recorder.sh <work-dir> <board> <scene> ...        (root, under the host's `enginex-run sandbox -- ...`)
#
# Boards: JC11 (PRIME 4), JP21 (SC LIVE 4), JP07 (SC5000). Scenes: the functions scene_* of clip_recorder.py (dvs, fourdecks, stems, ...).
# Result: <work-dir>/<board>/<scene>.mkv (lossless picture, PCM sound), <scene>.log, <scene>.png (a contact sheet); clip_export.sh makes
# the web files of it.
#
# How it can be smooth although the host needs 50 ms and more to draw a picture: Engine lives in a slower time while it is filmed
# (clip-clock.c). One second of its clock takes CLIP_SLOW real seconds, for its clocks and waits, for enginex-dvsd and for the stand-in
# sound card, which plays exactly one second of sound in it. The driver looks at the log of refreshes and sound: a film with a refresh that
# came too late or a gap in the sound is reported.
#
#   CLIP_STICK=<dir>     the drive: its content is copied to /media/STICK (music/*.wav|mp3|m4a|flac; "Engine Library" of an earlier run)
#   CLIP_SLOW=8          how much slower the filmed part runs
#   CLIP_SETTINGS='key=value\n...'  extra settings.conf lines
#   CLIP_ROOTFS=<ext2>   another root file system than the stock 5.4.0 one of the lab
#   CLIP_PREPARE=1       only build and unpack (needs no place in the host's queue)
#   CLIP_HOLD=1          after the scenes: keep the sandbox until <work-dir>/<board>/stop exists; `clip_recorder.py --js '<expression>'` from inside
#                        its network namespace talks to it
#   CLIP_SECONDS=1500    caps one run
set -euo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
REPO=${CLIP_REPO:-$(cd "$HERE/../.." && pwd)}
. "${ENGINEX_MIGRATION:-$REPO/rootfs-overlay/usr/libexec/enginex-migration}"
LAB=${ENGINEX_LAB:-$legacy_lab}
W=$(realpath -m "${1:?work directory required}")
PORT=9120

# kind, image, sound card name, its outputs and inputs, the panel's MIDI client, screen
board_spec() {
    case "$1" in
        JP07) echo 'gen1|fw-5.4.0/SC5000|JP07|4|2||1280x800' ;;
        JC11) echo 'gen1|fw-5.4.0/PRIME4|PRIME 4 Audio|8|8|PRIME 4 Control Surface|1280x800' ;;
        JP21) echo 'gen2|fw-5.4.0/SCLIVE4|JP21|8|2||1280x800' ;;
        *) echo "unsupported board $1" >&2; return 1 ;;
    esac
}

if [ "${2:-}" != --inner ]; then
    b=${2:?board required}
    shift 2
    spec=$(board_spec "$b")
    [ "$(uname -m)" = aarch64 ] || { echo 'native ARM build host (aarch64) required' >&2; exit 1; }
    mkdir -p "$W/bin"
    once() { [ -f "$W/$1.ok" ] || { "$@" > "$W/$1.log" 2>&1 && : > "$W/$1.ok"; }; }
    cc=arm-linux-gnueabihf-gcc
    pack() { rm -rf "$W/packs"; python3 "$REPO/tools/ui-mod/build_packs.py" --release --qrc "$LAB/5.4.0/qrc" --out "$W/packs"; }
    fixtures() { # what stands around Engine
        $cc -O2 -Wall -Wextra -Werror -shared -fPIC -o "$W/bin/clip-clock.so" "$HERE/clip-clock.c" -ldl
        $cc -O2 -Wall -Wextra -shared -fPIC -o "$W/bin/card.so" "$HERE/dvs-sandbox-fixture.c" -ldl -lm
        $cc -Os -Wall -Wextra -Werror -shared -fPIC -o "$W/bin/identity.so" "$HERE/cc-fit-identity.c" -ldl
        $cc -O2 -Wall -Wextra -Werror -shared -fPIC -o "$W/bin/ctlseq.so" "$HERE/controller-seq-fixture.c" -ldl -lpthread
        gcc -std=c11 -O2 -I"$REPO/third_party/xwax" "$REPO/tools/dvs/gen_record.c" "$REPO/third_party/xwax/"[a-z]*.c -lm -o "$W/gen_record"
    }
    hook() { CROSS=arm-linux-gnueabihf- OUT=$W/bin/libengine-ui-hook.so sh "$REPO/tools/ui-mod/build.sh"; }
    dvsd() { CROSS=arm-linux-gnueabihf- OUT=$W/bin/enginex-dvsd sh "$REPO/tools/dvs/build.sh"; }
    suite() { (. /etc/profile.d/buildtools.sh; cd "$REPO"; GOOS=linux CGO_ENABLED=0 GOARCH=arm GOARM=7 go build -buildvcs=false -trimpath -ldflags="-s -w" -o "$W/bin/enginex-suite" ./cmd/enginex-suite); }
    rootfs() {
        local kind image
        [ ! -f "$W/$b.ext2" ] || return 0
        [ -z "${CLIP_ROOTFS:-}" ] || { cp --reflink=auto "$CLIP_ROOTFS" "$W/$b.ext2"; return; }
        IFS='|' read -r kind image _ <<< "$spec"
        if [ "$kind" = gen1 ]; then
            rm -rf "$W/$b-image"
            python3 "$HERE/az01_packer.py" unpack "$LAB/$image-5.4.0-Update.img" --output "$W/$b-image" > "$W/$b-unpack.log"
            mv "$W/$b-image/rootfs.ext2" "$W/$b.ext2"
            rm -rf "$W/$b-image"
            return 0
        fi
        python3 - "$HERE" "$LAB/$image-5.4.0-Update.img" "$W/$b.part" <<'PY'
import gzip, importlib.util, lzma, subprocess, sys
from pathlib import Path
here, image, out = map(Path, sys.argv[1:])
spec = importlib.util.spec_from_file_location('az0x', here/'az0x_packer.py')
az0x = importlib.util.module_from_spec(spec); spec.loader.exec_module(az0x)
with open(image, 'rb') as f:
    r = next(r for r in az0x.parse_header(f.read(az0x.HEADER_SIZE))['records'] if r['name'] == 'rootfs')
    f.seek(r['offset']); payload = f.read(r['size'])
if payload.startswith(b'\xfd7zXZ\0'): data = lzma.decompress(payload)
elif payload.startswith(b'\x28\xb5\x2f\xfd'): data = subprocess.run(['zstd', '-dc'], input=payload, capture_output=True, check=True).stdout
else: data = gzip.decompress(payload)
out.write_bytes(data)
PY
        mv "$W/$b.part" "$W/$b.ext2"
    }
    jobs=()
    for f in pack fixtures hook dvsd suite; do (set -e; once $f) & jobs+=($!); done
    (set -e; rootfs) & jobs+=($!)
    for j in "${jobs[@]}"; do wait "$j" || { echo "FAIL preparing the sandbox (see $W/*.log)" >&2; tail -5 "$W"/{pack,fixtures,hook,dvsd,suite}.log >&2 || true; exit 1; }; done
    [ "${CLIP_PREPARE:-0}" != 1 ] || { echo "prepared $W"; exit 0; }
    [ $# -gt 0 ] || [ "${CLIP_HOLD:-0}" = 1 ] || { echo "a scene is required" >&2; exit 2; }
    mkdir -p "$W/$b"
    rm -f "$W/$b/stop"
    rc=0
    timeout --kill-after=10 "${CLIP_SECONDS:-1500}" unshare -m -n -p -f --kill-child bash "$0" "$W" --inner "$b" "$@" || rc=$?
    rm -rf --one-file-system "$W/$b/upper" "$W/$b/work" "$W/$b/root" "$W/$b/lower"
    exit $rc
fi

# ---- one board, in private mount, network and PID namespaces ----
b=${3:?board required}
shift 3
IFS='|' read -r kind _ card outs ins client screen < <(board_spec "$b")
O=$W/$b L=$W/$b/lower R=$W/$b/root
clock=44100; [ "$b" != JP07 ] || clock=48000 # the rate Engine opens the board's sound card with
mount --make-rprivate /
mount -t proc proc /proc
ip link set lo up
mkdir -p "$L" "$R" "$O/upper" "$O/work"
mount -o loop,ro "$W/$b.ext2" "$L"
mount -t overlay overlay -o "lowerdir=$L,upperdir=$O/upper,workdir=$O/work" "$R"
for d in tmp run dev data sys var mnt; do mkdir -p "$R/$d"; mount -t tmpfs tmpfs "$R/$d"; done
mkdir -p "$R/var/volatile/tmp" "$R/var/volatile/log" "$R/var/volatile/cache" "$R/var/lib/dbus" "$R/run/dbus" "$R/run/enginex" "$R/tmp/home" "$R/tmp/clip" "$R/tmp/shots" \
    "$R/dev/shm" "$R/dev/pts" "$R/dev/dri" "$R/sys/firmware/devicetree/base" "$R/sys/devices/system/cpu"
ln -sf volatile/tmp "$R/var/tmp"; ln -sf volatile/log "$R/var/log"; ln -sf ../run "$R/var/run"; ln -sf ../run/lock "$R/var/lock"
printf '1234567890abcdef1234567890abcdef\n' > "$R/var/lib/dbus/machine-id"
for n in null zero full random urandom; do touch "$R/dev/$n"; mount --bind "/dev/$n" "$R/dev/$n"; done
mount --bind /dev/dri "$R/dev/dri"
for d in class devices bus; do mkdir -p "$R/sys/$d"; mount --bind -o ro "/sys/$d" "$R/sys/$d"; done
mount -t tmpfs tmpfs "$R/sys/class/power_supply"
mkdir -p "$R/sys/class/sound"; mount -t tmpfs tmpfs "$R/sys/class/sound" 2>/dev/null || true
if [ "$b" = JC11 ]; then # card 0 is the sound card, card 1 the panel (#506)
    mkdir -p "$R/sys/class/sound/card0" "$R/sys/class/sound/card1"
    echo Audio > "$R/sys/class/sound/card0/id"; echo Surface > "$R/sys/class/sound/card1/id"
fi
lower=$(echo "$b" | tr A-Z a-z)
printf '%s\0' "$b" > "$R/sys/firmware/devicetree/base/inmusic,product-code"
second=; [ "$b" != JP21 ] || second='inmusic,az05\0'
printf "inmusic,$lower\0${second}rockchip,rk3288\0" > "$R/sys/firmware/devicetree/base/compatible"
mount -t proc proc "$R/proc"
printf '           CPU0\n 41:        100     GICv2  32 Level     ttyS0\n' > "$O/interrupts"
mount --bind "$O/interrupts" "$R/proc/interrupts"
mount -t tmpfs tmpfs "$R/proc/irq" # Engine writes affinities: never the host's
mkdir -p "$R/proc/irq/41"; printf 'f\n' > "$R/proc/irq/41/smp_affinity"; printf '0-3\n' > "$R/proc/irq/41/smp_affinity_list"
printf '{"device": "/dev/dri/%s", "headless": "%s", "hwcursor": false}\n' "${CLIP_DRM_CARD:-card0}" "$screen" > "$O/screen.json"
for c in "$R"/usr/Engine/ScreenConfiguration/{Default,"$b"}/ScreenConfiguration.json; do [ ! -f "$c" ] || mount --bind "$O/screen.json" "$c"; done

mkdir -p "$R/mnt/ex" "$R/usr/local/bin" "$R/data/enginex/ui/packs" "$R/data/enginex/state" "$R/data/enginex/cache/engine" "$R/data/enginex/bundle/bin" \
    "$R/data/enginex/stream-save" "$R/data/enginex/Stream" "$R/media"
mount -t tmpfs tmpfs "$R/media"; mkdir "$R/media/STICK"
[ -z "${CLIP_STICK:-}" ] || cp -a "$CLIP_STICK/." "$R/media/STICK/"
ln -s /media/STICK "$R/data/STICK"
cp "$W"/bin/* "$R/mnt/ex/"
cp -a "$W"/packs/* "$R/data/enginex/ui/packs/"; [ ! -d "$W/packs/icons" ] || mv "$R/data/enginex/ui/packs/icons" "$R/data/enginex/ui/"
cp "$REPO/rootfs-overlay/etc/enginex/version.txt" "$R/data/enginex/version.txt"
cp "$REPO/rootfs-overlay/etc/enginex/version.txt" "$R/data/enginex/ui/.pack-version"
for l in "$R"/data/enginex/ui/packs/*/; do
    mkdir -p "$l/Skins/Common/Items"
    sed "s/@PORT@/$PORT/" "$HERE/stem-fx-probe.qml" > "$l/Skins/Common/Items/QmlWarnings.qml" # the driver's hands and eyes
done
printf 'lang=en\nsources=deezer\nscope=\n%b' "${CLIP_SETTINGS:-}" > "$R/data/enginex/ui/settings.conf"
. "$REPO/tools/az01-packer/deck-root.sh"
chroot "$R" /usr/bin/dbus-daemon --system --fork --nopidfile > "$O/dbus.log" 2>&1 || true

# The film's clock starts as the real one; clip_recorder.py sets it.
python3 -I "$HERE/clip_recorder.py" --root "$R" --rate 1
mkfifo "$R/tmp/clip/video"
slow=(CLIP_CLOCK=/tmp/clip/clock CLIP_LOG=/tmp/clip/log CLIP_VIDEO=/tmp/clip/video CLIP_AUDIO=/tmp/clip/audio CLIP_CHANNELS="$outs")
# stream-sync is a static program and keeps the real time; enginex-dvsd, which it starts, takes the film's.
chroot "$R" /usr/bin/env -i PATH=/usr/local/bin:/usr/bin:/bin HOME=/tmp/home LD_LIBRARY_PATH=/usr/lib LD_PRELOAD=/mnt/ex/clip-clock.so "${slow[@]}" ENGINEX_DVSD_BIN=/mnt/ex/enginex-dvsd \
    /mnt/ex/enginex-suite stream-sync --listen :8080 --https-listen "" --state-dir /data/enginex/state --downloads /data/enginex/Stream \
    --cpu 3 --disable-guard --embed-prolink=false --relay-url "" > "$O/stream-sync.log" 2>&1 &
for _ in $(seq 100); do ! curl -sf -o /dev/null http://127.0.0.1:8080/v1/enginex/ui || break; sleep 0.2; done

preload=/mnt/ex/libengine-ui-hook.so:/mnt/ex/clip-clock.so:/mnt/ex/card.so:/mnt/ex/ctlseq.so
[ "$kind" = gen1 ] || preload=/mnt/ex/identity.so:$preload
panel=(CTLSEQ_IDENTITY="$(python3 -I "$HERE/panel_identity.py" "$R" "$b")" CTLSEQ_TRACE=/tmp/ctlseq.log)
if [ -n "$client" ]; then
    panel+=(CTLSEQ_MIXER_IDENTITY="$(python3 -I "$HERE/panel_identity.py" "$R" "$b" Mixer)" CTLSEQ_CLIENT_NAME="$client" CTLSEQ_PORT_NAME="$client MIDI 1"
        SBX_MIXER=1 SBX_SCENARIO_WAV=/tmp/record3.wav SBX_SCENARIO_PAIR3_WAV=/tmp/record4.wav SBX_TRIGGER_FILE=/tmp/records-turn)
fi
chroot "$R" /usr/bin/env -i PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin HOME=/tmp/home XDG_CACHE_HOME=/data/enginex/cache/engine \
    LD_LIBRARY_PATH=/usr/lib:/usr/qt/lib LD_PRELOAD="$preload" "${panel[@]}" "${slow[@]}" \
    SBX_CARD="$card" SBX_OUT="$outs" SBX_IN="$ins" SBX_CLOCK_HZ="$clock" SBX_HEADLESS_VSYNC=0 \
    QT_QPA_PLATFORM=eglfs QT_QPA_EGLFS_INTEGRATION=eglfs_kms LIBGL_ALWAYS_SOFTWARE=1 GALLIUM_DRIVER=llvmpipe LP_NUM_THREADS="${CLIP_GL_THREADS:-3}" \
    QML_IMPORT_PATH=:/airAssignments::/ControlSurfaceModules QML_DISABLE_DISK_CACHE=1 MALLOC_ARENA_MAX=1 ENGINEX_BOOTVID=0 \
    /usr/Engine/Engine -d0 -noSplashScreen -extraDriveDir=/media/STICK > "$O/engine.log" 2>&1 &
engine=$!
rc=0
python3 "$HERE/clip_recorder.py" --root "$R" --out "$O" --board "$b" --engine "$engine" --port $PORT --slow "${CLIP_SLOW:-8}" --screen "$screen" --rate-hz "$clock" \
    --gen-record "$W/gen_record" ${CLIP_HOLD:+--hold} "$@" || rc=1
cp "$R"/tmp/shots/*.png "$O/" 2>/dev/null || true
kill -0 "$engine" 2>/dev/null || { echo "FAIL Engine is gone"; rc=1; }
kill -TERM "$engine" 2>/dev/null || true; sleep 1; kill -KILL "$engine" 2>/dev/null || true
if [ -n "${CLIP_KEEP_STICK:-}" ]; then rm -rf "$CLIP_KEEP_STICK"; cp -a "$R/media/STICK" "$CLIP_KEEP_STICK"; fi
exit $rc
