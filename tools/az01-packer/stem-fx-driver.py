#!/usr/bin/env python3
"""Sandbox only (stem-fx-sandbox.sh), never shipped: the DJ of the #511 run. It works the real Engine through stem-fx-probe.qml, presses the
pads, and measures each of the four known parts (stem-fx-parts.go) in what the sound card was given. Writes PASS / FAIL lines.

--js runs one expression in the probe of a held sandbox and prints its value; --serve only serves the probe.
"""
import argparse
import glob
import json
import os
import queue
import shutil
import sys
import threading
import time
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
p.add_argument("--port", type=int, default=9120)
p.add_argument("--js", help="run one expression in the probe and print its value")
p.add_argument("--serve", action="store_true")
p.add_argument("--board", default="")
p.add_argument("--root", default="", help="the sandbox's root directory")
p.add_argument("--out", default=".")
p.add_argument("--channels", type=int, default=8)
p.add_argument("--engine", type=int, default=0)
p.add_argument("cases", nargs="*")
a = p.parse_args()
BASE = "http://127.0.0.1:%d" % a.port
if a.js:
    with urllib.request.urlopen(urllib.request.Request(BASE + "/run", data=a.js.encode()), timeout=70) as r:
        print(json.dumps(json.load(r), ensure_ascii=False))
    sys.exit(0)

waiting, answers, seen = queue.Queue(), {}, [0.0]
number = iter(range(1, 1 << 30))


def run(code, seconds=60):
    """One command in the probe: its answer {value} or {error}."""
    i, box = next(number), queue.Queue()
    answers[i] = box
    waiting.put({"id": i, "js": code})
    try:
        return box.get(timeout=seconds)
    except queue.Empty:
        return {"error": "no answer in %d s" % seconds}
    finally:
        answers.pop(i, None)


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def answer(self, value):
        b = json.dumps(value).encode()
        self.send_response(200)
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def do_GET(self):
        seen[0] = time.time()
        try:
            self.answer(waiting.get(timeout=1.0))
        except queue.Empty:
            self.answer({})

    def do_POST(self):
        body = self.rfile.read(int(self.headers.get("Content-Length") or 0)).decode()
        if self.path == "/run":
            return self.answer(run(body))
        v = json.loads(body)
        if v["id"] in answers:
            answers[v["id"]].put(v)
        self.answer({})


ThreadingHTTPServer.allow_reuse_address = True
server = ThreadingHTTPServer(("127.0.0.1", a.port), Handler)
threading.Thread(target=server.serve_forever, daemon=True).start()
if a.serve:
    while True:
        time.sleep(3600)

import numpy as np  # noqa: E402  (the measuring half only)

failures = 0


def say(kind, text, detail=""):
    global failures
    failures += kind == "FAIL"
    line = "%s %s %s%s" % (kind, a.board, text, " | " + str(detail) if detail != "" else "")
    print(line, flush=True)
    with open(a.out + "/results.txt", "a") as f:
        f.write(line + "\n")


def check(ok, text, detail=""):
    say("PASS" if ok else "FAIL", text, detail)
    return bool(ok)


def js(code):
    v = run(code)
    if v.get("error"):
        raise RuntimeError("%s: %s" % (code[:80], v["error"]))
    return v.get("value")


def until(get, ok, seconds, every=0.2):
    end = time.time() + seconds
    while True:
        v = get()
        if ok(v) or time.time() > end:
            return v
        time.sleep(every)


PCM = a.root + "/tmp/pcm.raw"


def frames():
    return os.path.getsize(PCM) // (4 * a.channels)


main_pair = 0


def pcm(start, count, pair=None):
    """What an output pair played (the main one if none is named), as floats: [frames, 2]."""
    pair = main_pair if pair is None else pair
    with open(PCM, "rb") as f:
        f.seek(start * 4 * a.channels)
        x = np.frombuffer(f.read(count * 4 * a.channels), dtype="<i4").reshape(-1, a.channels)
    return x[:, pair * 2:pair * 2 + 2].astype(np.float64) / 2147483648.0


ROWS = "find(o => o.objectName === 'EmbeddedTracklistRowDelegate' && shown(o))"
BEAT = 22704  # stem-fx-parts.go
HZ = {"vocal": 1400.0, "melody": 523.0, "bass": 100.0, "drums": 5000.0}
PARTS = list(HZ)  # in the order of pads 1-4
FIRST, NEXT = 0.80, 0.58  # stem_fx.h: the first repeat, and each following one of the one before
rate = 48000


def rows():
    return js(ROWS + ".map(r => [String(r.modelData.trackId), r.modelData.stems])")


def browse():
    js("(tr('/GUI/ShowBrowseView').state = true, tapText('Playlists'))")
    time.sleep(0.7)
    js("tapText('Collection')")
    return until(rows, bool, 10)


def stemmed_deck():
    """The test track, analysed and with its Stems, on deck 1. The first run on a work directory makes it: Engine loses the analysis of a short
    track that is done before the deck has it, so fresh copies are loaded until one is analysed. Its drive is kept for the next runs."""
    until(lambda: os.path.exists(a.root + "/media/STICK/Engine Library/Database2/m.db"), bool, 60, 1)
    time.sleep(2)
    have = browse()
    if not any(r[1] == 3 for r in have):
        for n in range(1, 9):
            js("load('/media/STICK/music/parts-%d.wav', 1)" % n)
            v = until(lambda: js("deck(1)"), lambda v: abs((v["bpm"] or 0) - 126.85) < 0.1, 10, 0.5)
            if abs((v["bpm"] or 0) - 126.85) < 0.1:
                break
        if not check(abs((v["bpm"] or 0) - 126.85) < 0.1, "the test track is analysed", "copy %d, %s" % (n, v)):
            return False
        have = browse()
        track = max(have, key=lambda r: int(r[0]))[0] if have else ""  # the newest row
        js("render(%s)" % json.dumps(track))
        have = until(rows, lambda r: any(x[0] == track and x[1] == 3 for x in r), 120, 0.5)
        if not check(any(x[0] == track and x[1] == 3 for x in have), "its Stems are rendered", have):
            return False
    track = [r[0] for r in have if r[1] == 3][0]
    for _ in range(4):
        have = rows() or browse()
        at = [x[0] for x in have].index(track)
        js("(find(o => o.objectName === 'Browser_TrackList')[0].pCurrentIndex.translator.unnormalized = %d, 1)" % at)
        time.sleep(0.3)
        js("(tr('/Client/Librarian/LoadToDeck1').state = true, 1)")
        v = until(lambda: js("deck(1)"), lambda v: v["stemmed"] and v["loaded"], 8, 0.3)
        if v["stemmed"]:
            break
    if v["stemmed"]:
        open(a.out + "/stick.ok", "w").close()
    return check(v["stemmed"] and abs(v["bpm"] - 126.85) < 0.1, "deck 1 has the track with its Stems", v)


def analysed_deck():
    """The test track, analysed, on deck 1: all that Live Stems need. (No Stems are stored on the 64-bit boards here: their processor is on a partition
    that no image has.)"""
    until(lambda: os.path.exists(a.root + "/media/STICK/Engine Library/Database2/m.db"), bool, 60, 1)
    time.sleep(2)
    browse()
    for n in range(1, 9):
        js("load('/media/STICK/music/parts-%d.wav', 1)" % n)
        v = until(lambda: js("deck(1)"), lambda v: v["loaded"] and abs((v["bpm"] or 0) - 126.85) < 0.1, 20, 0.5)
        if v["loaded"] and abs((v["bpm"] or 0) - 126.85) < 0.1:
            break
    return check(v["loaded"] and abs((v["bpm"] or 0) - 126.85) < 0.1, "deck 1 has the test track", v)


def play(on=True):
    for _ in range(3):
        if js("deck(1)")["playing"] == on:
            return
        js("setPlay(%s)" % ("true" if on else "false"))
        until(lambda: js("deck(1)"), lambda v: v["playing"] == on, 3)


def pads_mode(name):
    js("(tr('/Engine/Deck1/Pads/View').string = %s, 1)" % json.dumps(name))


def ui(q):
    """A setting, as the deck's screen sends it. False: refused."""
    try:
        urllib.request.urlopen(urllib.request.Request("http://127.0.0.1:8080/v1/enginex/ui?" + q, method="POST"), timeout=10).read()
        return True
    except urllib.error.HTTPError as e:
        print("refused:", q, e.code, e.read()[:200], flush=True)
        return False


def setting(on):
    ui("stemsFx=%d" % on)
    v = until(lambda: js("[root.scStemsFxOn, globalConfig.scStemsFx]"), lambda v: v == [bool(on)] * 2, 15)
    time.sleep(2.5)  # the hook reads settings.conf at its own pace
    return v == [bool(on)] * 2


panel = a.board == "JP21"  # the board's own controller assignments get the note from controller-seq-fixture.c


def press(n, shift=False, how=None):
    """Pad n: down and up. Returns the recording's length just before it."""
    at = frames()
    if panel and how != "qml" and not shift:
        for vel in (127, 0):
            urllib.request.urlopen("http://127.0.0.1:8098/note?ch=4&note=%d&vel=%d" % (14 + n, vel), timeout=5).read()
    else:
        js("[pad(%d, 1.0, %s), pad(%d, 0.0, false)]" % (n, "true" if shift else "false", n))
    return at


def fx(part):
    """The FX pad of a part: pads 5-8, or Shift and its pad on a four-pad deck."""
    n = PARTS.index(part) + 1
    return press(n + 4) if js("Config.device.hardwarePadsCount") > 4 else press(n, True)


def all_on():
    for n, on in enumerate(js("parts()"), 1):
        if not on:
            press(n)
    until(lambda: js("parts()"), all, 3)
    time.sleep(0.3)


def level(x, hz, width=0.04):
    """How loud a tone is over time: one value every 5 ms."""
    n, hop = int(rate * width), rate // 200
    w = np.hanning(n)
    t = np.exp(-2j * np.pi * hz * np.arange(len(x)) / rate) * x
    return np.abs(np.array([np.dot(t[i:i + n], w) for i in range(0, len(x) - n, hop)])) * 2 / w.sum()


def loud(x, hz):
    return float(np.sqrt(np.mean(level(x, hz) ** 2))) if len(x) > rate // 10 else 0.0


DARK = [1.0, 0.72, 0.58, 0.49, 0.42, 0.37]  # stem_fx.h: each repeat's one-pole low-pass


def curve(hz):
    """How loud the first six repeats of a tone are, against the part (stem_fx.h)."""
    w = 2 * np.pi * hz / rate_track
    return [FIRST * NEXT ** m * float(abs(c / (1 - (1 - c) * np.exp(-1j * w)))) for m, c in enumerate(DARK)]


def heard_echo(x, hz, beat):
    """The press in the sound itself (how long it takes to be heard depends on how busy the host is): where the part went out, in beats from
    the start; how far that and the repeats' levels are from what was played; each repeat's level; and how many ms the repeats are beside the beat."""
    env, per = level(x, hz, 0.02 if hz > 500 else 0.05), beat / (rate // 200)
    t, first = np.arange(len(env)), env[:int(per)]

    def before(at):  # the part as it was, one beat long, again and again
        return np.interp(np.mod(at, per), np.arange(len(first)), first)
    was = before(t)
    on = was > 0.3 * was.max()

    def gain(o):
        m = np.floor((t - o) / per)
        return np.where(t < o, 1.0, np.where(m < 12, FIRST * NEXT ** np.maximum(m, 0), 0.0))
    tries = [(float(np.sqrt(np.mean((env[on] - gain(o)[on] * was[on]) ** 2))) / was.max(), o) for o in np.arange(0.9 * per, len(env) - 6 * per)]
    misfit, out = min(tries)
    out = float(np.median([o for m, o in tries if m < misfit + 0.004 and abs(o - out) < per]))  # between two hits of the drums any moment fits
    levels = []
    for m in range(6):
        s = (t >= out + m * per) & (t < out + (m + 1) * per)
        if hz == HZ["drums"]:  # 20 ms long: their height
            levels.append(float(env[s].max() / first.max()))
            continue
        s &= on & (t >= out + m * per + 8) & (t < out + (m + 1) * per - 8)
        levels.append(float(np.sum(env[s] * was[s]) / np.sum(was[s] ** 2)) if s.any() else 0.0)
    s = (t > out + 0.1 * per) & (t < out + 3 * per)
    beside = max(range(-40, 41), key=lambda k: float(np.corrcoef(env[s] / gain(out)[s], before(t[s] + k))[0, 1])) * 5 if hz in (1400.0, 5000.0) else 0
    return out / per, misfit, levels, -beside


def clicks(x):
    """The loudest 5 ms above 9 kHz, where the test track has nothing."""
    n = rate // 200
    y = x[:len(x) // n * n].reshape(-1, n) * np.hanning(n)
    f = np.abs(np.fft.rfft(y, axis=1))
    return float(f[:, int(9000 * n / rate) + 2:].max() / n)


def keep(name, start, count):
    """What the deck played, as a WAV for a person to listen to."""
    import wave
    x = np.clip(pcm(start, count) * 32767, -32768, 32767).astype("<i2")
    with wave.open("%s/%s.wav" % (a.out, name), "wb") as w:
        w.setnchannels(2)
        w.setsampwidth(2)
        w.setframerate(rate)
        w.writeframes(x.tobytes())


def db(x):
    return "%.1f dB" % (20 * np.log10(max(x, 1e-9)))


def seek(share):
    js("(tr('/Engine/Deck1/Track/SetSongPosition').value = %.4f, 1)" % share)
    time.sleep(0.3)


def fx_on():
    if not js("root.scStemsFxOn"):
        setting(1)


def ready():
    """Playing in the Stems pad mode with every part on, near the start of the track."""
    pads_mode("STEMS")
    play()
    all_on()
    seek(0.03)


def wait(beats, speed=1.0):
    """Until so many beats more were played: on a busy host that takes longer than they last."""
    end = frames() + int((beats * BEAT / speed) + rate / 4)
    until(frames, lambda n: n >= end, 60, 0.1)


rate_track = 48000
CASES = {}


def case(f):
    CASES[f.__name__[5:]] = f
    return f


@case
def case_ready():
    """Only the deck, playing, with its Stems pads: for a held sandbox."""
    ready()


@case
def case_off():
    """The setting off, as it is by default: pads 5-8 do nothing, pads 1-4 are plain mutes, the screen has four empty tiles."""
    ready()
    check(js("[root.scHasStemsFx, root.scStemsFx, globalConfig.scStemsFx, Planck.stemsFxFeature]") == [True, False, False, False], "off by default, and Engine's own is off")
    js("shot('off')")
    if js("Config.device.hardwarePadsCount") > 4:
        time.sleep(1.2)
        at = press(5)
        wait(2.5)
        x = pcm(at - 2 * BEAT, 4 * BEAT)[:, 0]
        ok = [abs(loud(x[2 * BEAT:], HZ[k]) / loud(x[:2 * BEAT], HZ[k]) - 1) < 0.2 for k in PARTS]
        check(all(ok) and js("parts()") == [True] * 4, "off: pad 5 does nothing", js("parts()"))
    seek(0.03)
    time.sleep(1)
    at = press(1)
    until(lambda: js("parts()"), lambda v: not v[0], 5, 0.05)
    wait(3)
    x = pcm(frames() - 2 * BEAT, 2 * BEAT)[:, 0]
    check(loud(x, 1400) < 0.003 * loud(x, 523) and loud(x, 523) > 0.003 and js("parts()") == [False, True, True, True], "off: pad 1 is a plain mute",
          "vocal %s, melody %s, %s" % (db(loud(x, 1400)), db(loud(x, 523)), js("parts()")))
    CASES["plain_click"] = clicks(pcm(at, frames() - at)[:, 0])
    press(1)
    all_on()


@case
def case_settings():
    """The row in Profile, Playback: where a DJ finds it, and a finger on it switches it."""
    setting(0)
    row = "find(o => o.text === 'Stems FX Pads' && 'font' in o)"
    if not check(until(lambda: js("openPlayback()"), lambda v: v == 1, 30, 1) == 1, "Profile, Playback has the row", js("texts().map(t => t[0]).slice(0, 40)")):
        js("(PlanckGUI.views.controlCenter.close(), 1)")
        return
    js("(function () { const f = PlanckGUI.views.controlCenter.currentFlickable, y = %s[0].mapToItem(scene, 0, 0).y;"
       " f.contentY = Math.max(0, Math.min(f.contentHeight - f.height, f.contentY + y - 400)); return y })()" % row)
    time.sleep(1)
    near = js("(function () { const y = %s[0].mapToItem(scene, 0, 0).y; return texts().filter(t => Math.abs(t[2] - y) < 130).map(t => t[0]) })()" % row)
    say("INFO", "the row and its neighbours", near)
    say("INFO", "a finger on its switch", js("tapSwitch('Stems FX Pads')"))
    v = until(lambda: js("[root.scStemsFxOn, globalConfig.scStemsFx]"), lambda v: v == [True, True], 10)
    check(v == [True, True], "a tap on the row switches it on", v)
    js("shot('settings')")
    time.sleep(1)
    say("INFO", "a finger on its switch", js("tapSwitch('Stems FX Pads')"))
    v = until(lambda: js("[root.scStemsFxOn, globalConfig.scStemsFx]"), lambda v: v == [False, False], 10)
    check(v == [False, False], "and another one off", v)
    js("(PlanckGUI.views.controlCenter.close(), 1)")
    time.sleep(1)


@case
def case_echo():
    """Every part: gone at the press, its echo on the beat and quieter each time, over after 12 beats, the other parts as loud as before."""
    check(setting(1), "the setting reaches the screen and the controller")
    ready()
    js("shot('on')")
    say("INFO", "lights of pads 1-8", js("[1,2,3,4,5,6,7,8].map(n => lights[n])"))
    if js("Config.device.hardwarePadsCount") > 4:
        v = js("[1,2,3,4,5,6,7,8].map(n => lights[n])")
        check(v[4:] == v[:4] and v[0] not in (None, "#000000", "black"), "pads 5-8 are lit like pads 1-4", v)
    labels = js("find(o => o.objectName === 'Deck_Pad_Label' && shown(o)).map(o => o.text)")
    say("INFO", "pad names on the screen", labels)
    if js("Config.device.hardwarePadsCount") > 4 and labels:
        check([x for x in labels if x.endswith(" FX")][:4] == ["Vocal FX", "Melody FX", "Bass FX", "Drums FX"], "the screen names the FX pads", labels)
    echoes("key lock", PARTS)
    check(js("parts()") == [True] * 4, "the normal pads bring the parts back", js("parts()"))


@case
def case_free():
    """The same without key lock, where Engine reads the deck in another way."""
    key_lock(False)
    echoes("no key lock", PARTS)
    key_lock(True)


def key_lock(on):
    js("(tr('/Engine/Deck1/Track/KeyLock').state = %s, 1)" % ("true" if on else "false"))
    time.sleep(0.5)


def echoes(how, parts):
    fx_on()
    for part in parts:
        ready()
        time.sleep(2)
        name, hz = "%s, %s" % (how, part), HZ[part]
        at = fx(part)
        out = until(lambda: js("parts()"), lambda v: not v[PARTS.index(part)], 5, 0.05)
        check(out == [p != part for p in PARTS], name + ": the pad takes out that part only", out)
        wait(14.5)
        start = at - 3 * BEAT
        x = pcm(start, frames() - start)
        keep("echo-%s-%s" % (how.split()[0], part), start, len(x))
        x = x[:, 0]
        o, misfit, got, beside = heard_echo(x, hz, BEAT)
        off, far = (0.2, 0.15) if part == "drums" else (0.10, 0.08)  # key lock does not keep the height of a hit exactly
        check(misfit < far and all(abs(g / c - 1) < off for g, c in zip(got, curve(hz))), name + ": the part goes out, and each repeat is as loud as it should be",
              "%s of the part, misfit %.3f, heard %.1f beats after the press" % (" ".join("%.3f" % g for g in got), misfit, o - 3))
        if part in ("vocal", "drums"):
            check(abs(beside) <= 10, name + ": the repeats are on the beat", "%d ms beside it" % beside)
        o = int(o * BEAT)
        tail = x[o + int(12.4 * BEAT):o + int(13.4 * BEAT)]
        check(loud(tail, hz) < 0.003 * loud(x[:2 * BEAT], hz) + 1e-6, name + ": silent after 12 beats", db(loud(tail, hz)))
        for other in PARTS:
            if other != part:
                was, during = loud(x[:2 * BEAT], HZ[other]), loud(x[o + BEAT:o + 7 * BEAT], HZ[other])
                if other == "drums":  # the height of its hits; how many fall into a window is chance
                    was, during = float(level(x[:2 * BEAT], 5000.0).max()), float(np.median([level(x[o + b * BEAT:o + (b + 1) * BEAT], 5000.0).max() for b in range(1, 7)]))
                text = "%.3f of its level" % (during / was)
                ok = abs(during / was - 1) < (0.03 if other in ("melody", "bass") else 0.12)
                if other in ("melody", "bass"):  # steady tones: a gap would show
                    e = level(x[o - BEAT:o + 8 * BEAT], HZ[other], 0.05)
                    ok = ok and e.min() > 0.95 * np.median(e)
                    text += ", never below %.2f of it" % (e.min() / np.median(e))
                check(ok, name + ": %s plays on" % other, text)
        c, plain = clicks(x[o - 4000:o + rate // 2]), CASES.get("plain_click")
        check(plain is None or c <= max(plain * 1.6, 0.002 * loud(x[:2 * BEAT], HZ["melody"])), name + ": no click beyond Engine's own mute", "%.2e, Engine's %.2e" % (c, plain or 0))
        press(PARTS.index(part) + 1)
        until(lambda: js("parts()"), all, 5, 0.05)


def quarters(x):
    """The vocal over time, against itself in the first beat: [(beat, share)], for every quarter beat it sings in."""
    env, per = level(x, 1400.0, 0.02), BEAT / (rate // 200)
    was = np.interp(np.mod(np.arange(len(env)), per), np.arange(int(per)), env[:int(per)])
    out = []
    for q in range(4, int(len(env) / per * 4)):
        s = slice(int(q * per / 4), int((q + 1) * per / 4))
        if was[s].mean() > 0.5 * was.max():
            out.append((q / 4, float(np.sum(env[s] * was[s]) / np.sum(was[s] ** 2))))
    return out


def ends_case(name, code, most, back=False):
    """The FX pad, and 1.6 beats later what should end its echo, both from inside Engine: the echo rang, and was over soon after."""
    fx_on()
    ready()
    time.sleep(2)
    n = 5 if js("Config.device.hardwarePadsCount") > 4 else 1
    at = frames()
    js("(pad(%d, 1.0, %s), pad(%d, 0.0, false), later(760, %s))" % (n, "true" if n == 1 else "false", n, json.dumps(code)))
    until(lambda: js("parts()"), lambda v: not v[0], 5, 0.05) if not back else None
    wait(11)
    x = pcm(at - 2 * BEAT, frames() - at + 2 * BEAT)
    keep("ends-" + name.replace(", ", "-").replace(" ", "-"), at - 2 * BEAT, len(x))
    x = x[:, 0]
    q = quarters(x)
    out = next((b for b, v in q if v < 0.9), None)
    if not check(out is not None, name + ": the part went out"):
        return
    rang = [v for b, v in q if out <= b < out + 3 and 0.35 < v < 0.9]
    check(len(rang) >= 2, name + ": the echo rang", " ".join("%.2f" % v for b, v in q if out - 0.5 <= b < out + 6))
    if back:
        came = next((b for b, v in q if b > out + 1 and v > 0.93), None)
        check(came is not None and came - out < most and all(abs(v - 1) < 0.07 for b, v in q if b > came + 0.25), name + ": the part is back as it was, without an echo on top",
              "%s beats later" % (came - out if came else None))
        return
    if "stop" in name:  # with key lock Engine has read 0.12 s ahead when the deck stops: that much, the echo in it too, is heard at the next Play
        m = level(x, 523.0, 0.05)
        still = np.flatnonzero(m < 0.01 * m.max())
        check(len(still) > 100, name + ": the deck stood still", "%.1f s" % (len(still) / 200))
        rest = x[int((still[-1] / 200 + 0.17) * rate):] if len(still) else x
        check(loud(rest, 1400) < 0.003 * loud(x[:BEAT], 1400), name + ": nothing goes on ringing", "%.4f of the part after Play" % (loud(rest, 1400) / loud(x[:BEAT], 1400)))
    else:
        last = max(b for b, v in q if v > 0.004)
        check(last - out < most, name + ": nothing goes on ringing", "the last of it %.2f beats after the part went out (12 if it is left alone)" % (last - out))
    check(loud(x[-2 * BEAT:], 523) > 0.003, name + ": the music plays on", db(loud(x[-2 * BEAT:], 523)))


@case
def case_ends():
    """What ends an echo: the pad mode, a stop, the pad itself, the setting, another track."""
    ends_case("leaving the Stems pads", "tr('/Engine/Deck1/Pads/View').string = 'CUES'", 3)
    pads_mode("STEMS")
    time.sleep(0.3)
    check(js("parts()") == [False, True, True, True], "leaving the Stems pads: the part stays out, as with the normal pad", js("parts()"))
    again = "setPlay(false); later(1500, 'setPlay(true)')"
    for lock in (True, False):
        key_lock(lock)
        ends_case("stop and play, key lock %s" % ("on" if lock else "off"), again, 3)
    key_lock(True)
    ends_case("the FX pad again", "pad(%s, 1.0, %s); pad(%s, 0.0, false)" % (("5", "false", "5") if js("Config.device.hardwarePadsCount") > 4 else ("1", "true", "1")), 6, True)
    ends_case("the normal pad", "pad(1, 1.0, false); pad(1, 0.0, false)", 6, True)
    ends_case("the setting off", "root.scCall('stemsFx=0')", 8)  # the hook looks at the settings once a second
    check(setting(1), "the setting on again")


@case
def case_load():
    """Another track while the echo rings, on a deck that plays on: nothing of the old one is heard in it."""
    fx_on()
    for lock in (True, False):
        key_lock(lock)
        ready()
        time.sleep(2)
        at = frames()
        js("(pad(5, 1.0, false), pad(5, 0.0, false), later(760, \"load('/media/STICK/music/other.wav', 1)\"))")
        until(lambda: js("deck(1)"), lambda v: v["loaded"] and not v["stemmed"], 10, 0.1)
        play()
        wait(9)
        x = pcm(at - 2 * BEAT, frames() - at + 2 * BEAT)
        keep("load-%s" % ("lock" if lock else "no"), at - 2 * BEAT, len(x))
        q = quarters(x[:, 0])
        out = next((b for b, v in q if v < 0.9), None)
        rang = [v for b, v in q if out is not None and out <= b < out + 3 and 0.35 < v < 0.9]
        new = level(x[:, 0], 300.0, 0.02)
        began = next((i for i, v in enumerate(new) if v > 0.3 * new.max()), None)
        check(len(rang) >= 2, "a new track, key lock %s: the echo rang" % ("on" if lock else "off"), " ".join("%.2f" % v for b, v in q[:16]))
        rest = x[int((began + 20) * (rate // 200)):, 0] if began else x[:0, 0]
        check(len(rest) > 4 * BEAT and loud(rest, 1400) < 0.003 * loud(rest, 300), "a new track, key lock %s: none of the old echo in it" % ("on" if lock else "off"),
              "%s, the new track %s, %.1f beats of it" % (db(loud(rest, 1400)), db(loud(rest, 300)), len(rest) / BEAT))
        for _ in range(3):
            js("load('/media/STICK/music/parts-1.wav', 1)")
            if until(lambda: js("deck(1)"), lambda v: v["stemmed"] and v["loaded"], 10, 0.3)["stemmed"]:
                break
    key_lock(True)


@case
def case_tempo():
    """A faster deck, with and without key lock: the echo keeps to the beat of what is heard."""
    fx_on()
    for lock in (True, False):
        key_lock(lock)
        ready()
        js("(tr('/Engine/Deck1/Speed').value = 0.9, 1)")
        time.sleep(2.5)
        bpm = js("deck(1)")["bpm"]
        beat = rate * 60 / bpm
        hz = 1400.0 if lock else 1400.0 * bpm / 126.846
        at = fx("vocal")
        until(lambda: js("parts()"), lambda v: not v[0], 5, 0.05)
        wait(14.5, bpm / 126.846)
        start = at - int(3 * beat)
        x = pcm(start, frames() - start)[:, 0]
        keep("tempo-%s" % ("lock" if lock else "no"), start, len(x))
        o, misfit, got, beside = heard_echo(x, hz, beat)
        check(misfit < 0.10 and abs(beside) <= 10 and all(abs(g / c - 1) < 0.15 for g, c in zip(got[:4], curve(1400.0))), "at %.1f BPM, key lock %s: one repeat a beat, on the beat" % (bpm, "on" if lock else "off"),
              "%s of the part, misfit %.3f, %d ms beside the beat" % (" ".join("%.3f" % g for g in got), misfit, beside))
        js("(tr('/Engine/Deck1/Speed').value = 0.5, 1)")
        all_on()
    key_lock(True)


@case
def case_loop():
    """In a four beat loop, with and without key lock: the echo stays on the beat of what is heard over the loop's seams, and is over after 12 beats."""
    fx_on()
    for lock in (True, False):
        key_lock(lock)
        ready()
        time.sleep(1)
        js("act('Track/AutoLoopEnable')")
        time.sleep(4.5)
        at = fx("vocal")
        until(lambda: js("parts()"), lambda v: not v[0], 5, 0.05)
        wait(14.5)
        start = at - 3 * BEAT
        x = pcm(start, frames() - start)[:, 0]
        keep("loop-%s" % ("lock" if lock else "no"), start, len(x))
        o, misfit, got, beside = heard_echo(x, 1400.0, BEAT)
        end = x[int((o + 12.4) * BEAT):int((o + 13.4) * BEAT)]
        check(misfit < 0.10 and abs(beside) <= 10 and all(abs(g / c - 1) < 0.15 for g, c in zip(got[:4], curve(1400.0))) and loud(end, 1400) < 0.003 * loud(end, 523), "in a loop, key lock %s: one repeat a beat, on the beat" % ("on" if lock else "off"),
              "%s of the part, misfit %.3f, %d ms beside the beat, then %s" % (" ".join("%.3f" % g for g in got), misfit, beside, db(loud(end, 1400))))
        js("act('Track/AutoLoopEnable')")
        all_on()
    key_lock(True)


def live_ready():
    """Whether deck 1 has Live Stems now (the index the hook reads, live_stems.h)."""
    try:
        with open(a.root + "/dev/shm/enginex-live-stems-index", "rb") as f:
            b = f.read(320)
    except OSError:
        return False
    return len(b) == 320 and int.from_bytes(b[4:8], "little") == 1


@case
def case_live():
    """Live Stems (a renderer in the LAN, no stored Stems): each pad takes its part out, with and without key lock. Goes last: the deck is left with
    a track that has no Stems of its own."""
    if not check(ui("stemsTarget=lan") and until(lambda: ui("instantStems=1"), bool, 20, 1), "Live Stems: the renderer in the LAN is taken"):
        return
    for n in range(2, 9):
        js("load('/media/STICK/music/parts-%d.wav', 1)" % n)
        there = lambda v: ("parts-%d.wav" % n) in v[1] and v[0]["loaded"] and abs((v[0]["bpm"] or 0) - 126.85) < 0.1  # not the track before
        if there(until(lambda: js("[deck(1), String(tr('/Engine/Deck1/Track/TrackNetworkPath').string)]"), there, 12, 0.5)):
            break
    time.sleep(1)
    play()
    seek(0.03)
    if not check(until(live_ready, bool, 30, 0.5) and not js("deck(1)")["stemmed"], "Live Stems: the deck has them, and no stored ones", js("deck(1)")):
        say("INFO", "what the screen tells stream-sync, and its answer", js("[root.scDeckClock, root.scFourDeckRole, root.scDeckClockOut, root.scLiveStemsMask]"))
        return
    time.sleep(3)
    pads_mode("STEMS")
    for lock in (True, False):
        key_lock(lock)
        seek(0.03)
        time.sleep(1)
        for part in PARTS:
            name, at = "Live Stems, %s, %s" % ("key lock" if lock else "no key lock", part), frames()
            press(PARTS.index(part) + 1)
            out = until(lambda: js("parts()"), lambda v: not v[PARTS.index(part)], 5, 0.05)
            check(out == [p != part for p in PARTS], name + ": the pad shows it", out)
            wait(4)
            x, y = pcm(at - 2 * BEAT, 2 * BEAT)[:, 0], pcm(frames() - 2 * BEAT, 2 * BEAT)[:, 0]
            keep("live-%s-%s" % ("lock" if lock else "no", part), at - 2 * BEAT, frames() - at + 2 * BEAT)
            size = lambda z, k: float(level(z, HZ[k]).max()) if k == "drums" else loud(z, HZ[k])
            check(size(y, part) < 0.03 * size(x, part), name + ": the pad takes it out", "%.4f of it is left" % (size(y, part) / size(x, part)))
            shares = {k: size(y, k) / size(x, k) for k in PARTS if k != part}
            check(all(abs(v - 1) < 0.05 for v in shares.values()), name + ": the others play on", {k: round(v, 3) for k, v in shares.items()})
            press(PARTS.index(part) + 1)
            until(lambda: js("parts()"), all, 5, 0.05)
            wait(1.5)
    key_lock(True)
    ui("instantStems=0"), ui("stemsTarget=local")


def cpu():
    """CPU time of Engine's threads so far, in ms."""
    t = {}
    for f in glob.glob(a.root + "/proc/%d/task/*/stat" % a.engine):
        try:
            with open(f) as i:
                name, rest = i.read().split("(", 1)[1].rsplit(")", 1)
        except OSError:
            continue
        v = rest.split()
        t[f.split("/")[-2]] = (name, (int(v[11]) + int(v[12])) * 1000.0 / os.sysconf("SC_CLK_TCK"))
    return t


@case
def case_cost():
    """What the setting costs while a deck just plays, every part on: Engine's CPU time for a second of music, and the threads that need more."""
    cost = {}
    for name, on, part in (("off", 0, None), ("on", 1, None), ("off, a part out", 0, 1), ("on, echo", 1, 5)):
        setting(on)
        ready()
        if part:
            press(part)
        time.sleep(3)
        n, was = frames(), cpu()
        until(frames, lambda v: v >= n + 12 * rate, 60, 0.2)
        n, now = (frames() - n) / rate, cpu()
        cost[name] = {k: (v[0], (v[1] - was[k][1]) / n) for k, v in now.items() if k in was}
        most = sorted(cost[name].items(), key=lambda x: -x[1][1])[:8]
        say("INFO", "Engine needs %.0f ms of CPU for a second of music, Stems FX %s" % (sum(v[1] for v in cost[name].values()), name),
            ", ".join("%s %.1f" % v for _, v in most))
    more = sorted(((v[1] - cost["off"][k][1], v[0]) for k, v in cost["on"].items() if k in cost["off"]), reverse=True)
    say("INFO", "switched on, these threads need more", ", ".join("%s %+.1f ms" % (n, d) for d, n in more[:5]))


@case
def case_probe():
    """With a trace library (SFX_PRELOAD), key lock off: what Engine reads for a mute, a loop, a beat jump, a stop and another pitch."""
    if not os.path.exists(a.root + "/tmp/sfxone.bin"):
        return say("INFO", "no trace library")
    pads_mode("STEMS")
    js("(tr('/Engine/Deck1/Track/KeyLock').state = false, 1)")
    play()
    seek(0.1)
    marks = []

    def mark(name, code, wait):
        marks.append((name, os.stat(a.root + "/tmp/sfxone.bin").st_mtime))
        say("INFO", name, js(code))
        time.sleep(wait)
    mark("play", "deck(1).playing", 1)
    press(1)
    mark("pad 1", "parts()", 1)
    mark("loop", "act('Track/AutoLoopEnable')", 4.5)
    mark("loop off", "act('Track/AutoLoopEnable')", 0.5)
    mark("jump", "act('Track/BeatJump/JumpForward')", 0.7)
    play(False)
    time.sleep(0.4)
    play()
    mark("played again", "deck(1).playing", 0.7)
    mark("faster", "(tr('/Engine/Deck1/Speed').value = 0.9, 1)", 1)
    mark("normal", "(tr('/Engine/Deck1/Speed').value = 0.5, 1)", 0.5)
    mark("key lock", "(tr('/Engine/Deck1/Track/KeyLock').state = true, 1)", 1)
    mark("key lock off", "(tr('/Engine/Deck1/Track/KeyLock').state = false, 1)", 1)
    press(1)
    mark("pad 1", "parts()", 1)


order = [c for c in CASES if c not in ("ready", "probe", "cost")]  # off, settings, echo, free, ends, load, tempo, loop, live
for name in a.cases:
    if name not in CASES:
        sys.exit("unknown case " + name)
if not until(lambda: seen[0], bool, 150, 1):
    say("FAIL", "Engine's UI did not come up")
    sys.exit(1)
try:
    time.sleep(2)
    js("dismiss()")
    if analysed_deck() if a.cases == ["live"] else stemmed_deck():
        play()
        time.sleep(1)
        time.sleep(2)
        track_beat, at, tones = BEAT, frames() - 90000, {}
        for main_pair in range(a.channels // 2):
            x = pcm(at, 90000)[:, 0]
            if np.abs(x).max() < 1e-5:
                continue
            for rate in (44100, 48000, 96000):  # of the recording: Engine renders at 44.1 kHz on consoles and 48 kHz on players
                tones[main_pair, rate] = min(loud(x, HZ["melody"]), loud(x, HZ["bass"])) / float(np.sqrt(np.mean(x ** 2)))
        if not tones:
            raise RuntimeError("the sound card gets silence")
        best = max(tones.values())
        main_pair, rate = next(k for k in sorted(tones) if tones[k] > 0.95 * best)  # the main outputs come first; others play the same
        BEAT, x = round(track_beat * rate / rate_track), pcm(at, 90000)[:, 0]
        if not check(tones[main_pair, rate] > 0.4, "the recording has the test tones where they belong",
                     "outputs %d and %d, %d Hz, melody %s, bass %s, all %s" % (2 * main_pair + 1, 2 * main_pair + 2, rate, db(loud(x, HZ["melody"])),
                                                                               db(loud(x, HZ["bass"])), db(float(np.sqrt(np.mean(x ** 2)))))):
            f = np.abs(np.fft.rfft(x * np.hanning(len(x)))) * 4 / len(x)
            say("INFO", "what is there instead", ["%.0f Hz %s" % (i * rate / len(x), db(f[i])) for i in np.argsort(f)[-12:]] + ["%d,%d: %.2f" % (k + (v,)) for k, v in tones.items()])
            raise RuntimeError("nothing can be measured")
        for name in a.cases or order:
            began = time.time()
            CASES[name]()
            say("INFO", "case %s took %d s" % (name, time.time() - began), js("get('/Engine/Deck1/Track/TrackPosition')"))
        check(os.path.exists(a.root + "/proc/%d" % a.engine), "Engine is still running")
except Exception as e:  # a board that hangs or crashes is a FAIL with its reason, not a traceback in a log nobody reads
    say("FAIL", "the run stopped", repr(e))
for f in glob.glob(a.root + "/tmp/sfx*.bin"):  # what a trace library wrote (SFX_PRELOAD)
    shutil.copy(f, a.out)
print("%d failure(s)" % failures)
sys.exit(1 if failures else 0)
