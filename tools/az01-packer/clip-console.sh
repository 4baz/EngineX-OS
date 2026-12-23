#!/bin/bash
# Sandbox only, build host, never ships: films the Web Console on a phone (390 x 844 CSS pixels, two screen pixels each) for the website and
# the READMEs. The page and the service behind it are the real ones of this checkout; the streaming account is clip_service.py with our songs.
#
#   bash tools/az01-packer/clip-console.sh <enginex-suite for this host> <songs folder, see clip_service.py> <out dir> [arguments of clip_console.py]
#
#   CLIP_FONTS=<dir>   fonts of a phone (Roboto), used where the page asks for the system's own font
#
# Needs root, chromium, python3 with websockets, openssl. Everything runs in mount, network and PID namespaces of its own: the host's /data,
# /etc/enginex and /media are not touched, and there is no way out to the internet.
set -euo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
if [ "${1:-}" != --inner ]; then
    suite=$(realpath "${1:?enginex-suite required}") songs=$(realpath "${2:?songs folder required}") out=$(realpath -m "${3:?out dir required}")
    shift 3
    mkdir -p "$out"
    exec unshare -m -n -p -u -i -f --kill-child bash "$0" --inner "$suite" "$songs" "$out" "$@"
fi
suite=$2 songs=$3 out=$4
shift 4
mount --make-rprivate /
mount -t proc proc /proc
hostname prime4
ip link set lo up
ip link add d0 type dummy; ip addr add 192.168.1.50/24 dev d0; ip link set d0 up
new=/tmp/clip-console-root
mkdir -p "$new"
mount -t tmpfs tmpfs "$new"
mkdir -p "$new"/{up,wk,root}
mount -t overlay overlay -o "lowerdir=/,upperdir=$new/up,workdir=$new/wk" "$new/root"
R=$new/root
for d in proc dev sys; do mount --rbind "/$d" "$R/$d"; done
mkdir -p "$R$out" "$R$songs" "$R/data" "$R/media" "$R/etc/enginex"
mount --bind "$out" "$R$out"; mount --bind -o ro "$songs" "$R$songs"
for d in data media tmp run sys/firmware; do mount -t tmpfs tmpfs "$R/$d"; done
mkdir -p "$R/sys/firmware/devicetree/base" "$R/data/enginex/ui" "$R/data/enginex/state" "$R/media/STICK/Engine Library" "$R/tmp/fake"
printf JC11 > "$R/sys/firmware/devicetree/base/inmusic,product-code"
printf 'inmusic,jc11\0rockchip,rk3288\0' > "$R/sys/firmware/devicetree/base/compatible"
cp "$HERE/../../rootfs-overlay/etc/enginex/version.txt" "$R/etc/enginex/version.txt"
printf 'lang=en\nsources=tidal,netease,spotify,deezer,soundcloud,beatport,applemusic\nknown=tidal,netease,spotify,deezer,soundcloud,beatport,applemusic\nscope=soundcloud\n' > "$R/data/enginex/ui/settings.conf"
printf '{"UserID":5405001,"Username":"Harbour Nights"}' > "$R/data/enginex/state/soundcloud-owner.json"
# Machine commands are stand-ins: the page must never reach the host's.
for c in reboot poweroff shutdown systemctl kexec timedatectl hwclock rfkill iw connmanctl bluetoothctl busctl; do
    printf '#!/bin/sh\nexit 0\n' > "$R/tmp/fake/$c"; chmod 755 "$R/tmp/fake/$c"
done
openssl req -x509 -newkey rsa:2048 -nodes -days 30 -subj /CN=clip -addext 'subjectAltName=DNS:i1.sndcdn.com' -keyout "$R/tmp/key.pem" -out "$R/tmp/cert.pem" 2>/dev/null
printf '127.0.0.1 localhost i1.sndcdn.com ipv4.connman.inmusicbrands.com\n' > "$R/tmp/hosts"
mount --bind "$R/tmp/hosts" "$R/etc/hosts"
cp "$suite" "$R/tmp/enginex-suite"
if [ -n "${CLIP_FONTS:-}" ]; then
    cp -r "$CLIP_FONTS" "$R/tmp/fonts"
    printf '<?xml version="1.0"?><!DOCTYPE fontconfig SYSTEM "fonts.dtd"><fontconfig><include>/etc/fonts/fonts.conf</include><dir>/tmp/fonts</dir>%s</fontconfig>' \
        "$(for f in system-ui sans-serif; do printf '<match target="pattern"><test name="family"><string>%s</string></test><edit name="family" mode="prepend" binding="strong"><string>Roboto</string></edit></match>' $f; done)" > "$R/tmp/fonts.conf"
fi
in_root() { chroot "$R" /usr/bin/env -i PATH=/tmp/fake:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin HOME=/tmp LANG=C.UTF-8 SSL_CERT_FILE=/tmp/cert.pem ${CLIP_FONTS:+FONTCONFIG_FILE=/tmp/fonts.conf} "$@"; }
cp "$HERE/clip_service.py" "$HERE/clip_console.py" "$R/tmp/"
in_root python3 /tmp/clip_service.py 9130 "$songs" "$out/service.log" /tmp/cert.pem /tmp/key.pem 2> "$out/service.err" &
in_root setpriv --bounding-set=-sys_time,-sys_boot,-sys_module,-sys_rawio -- /tmp/enginex-suite stream-sync --listen :8080 --https-listen "" --access-token clip-code-0001 \
    --state-dir /data/enginex/state --downloads /data/enginex/Stream --disable-guard --relay-url "" --soundcloud-url http://127.0.0.1:9130/sc > "$out/stream-sync.log" 2>&1 &
for _ in $(seq 200); do ! curl -s -o /dev/null http://127.0.0.1:8080/ || break; sleep 0.1; done
rc=0
in_root python3 /tmp/clip_console.py --url http://192.168.1.50:8080 --token clip-code-0001 --out "$out" "$@" || rc=$?
exit $rc
