#!/usr/bin/env python3
"""Sandbox only (clip-recorder.sh), never shipped: the hands of whoever is filmed, and the camera.

It works the real Engine through stem-fx-probe.qml (JavaScript in the running interface, real touches), sets the film's clock
(clip-clock.c) and joins pictures and sound. A scene prepares at normal speed and then hands `film` a list of (seconds, JavaScript):
the seconds are Engine's own, so a scene looks the same on a slow and on a fast host.
"""
import argparse
import json
import math
import mmap
import os
import queue
import re
import struct
import subprocess
import sys
import threading
import time
import urllib.request
import wave
from array import array
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

PAGE = "<4I3q"  # struct page of clip-clock.c


class Clock:
    """The page every filmed program takes its time from."""

    def __init__(self, path):
        if not os.path.exists(path) or os.path.getsize(path) < 4096:
            with open(path, "wb") as f:
                f.write(struct.pack(PAGE, 0, 1, 1, 0, *(2 * [time.monotonic_ns()]), time.time_ns() - time.monotonic_ns()).ljust(4096, b"\0"))
            os.chmod(path, 0o644)
        with open(path, "r+b") as f:
            self.page = mmap.mmap(f.fileno(), 4096)

    def read(self):
        return list(struct.unpack_from(PAGE, self.page))

    def shown(self, real=None):
        """The film's CLOCK_MONOTONIC, ns."""
        _, num, den, _, real0, shown0, _ = self.read()
        return shown0 + ((real if real is not None else time.monotonic_ns()) - real0) * num // den

    def set(self, slow=None, rec=None):
        seq, num, den, was, real0, shown0, date = self.read()
        struct.pack_into("<I", self.page, 0, seq + 1)
        real = time.monotonic_ns()
        shown = self.shown(real)
        if slow is not None:
            num, den = 100, round(100 * slow)
        struct.pack_into(PAGE, self.page, 0, seq + 1, num, den, was if rec is None else int(rec), real, shown, date)
        struct.pack_into("<I", self.page, 0, seq + 2)

    def sleep(self, seconds):
        end = self.shown() + int(seconds * 1e9)
        while self.shown() < end:
            time.sleep(0.02)


p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
p.add_argument("--port", type=int, default=9120)
p.add_argument("--js", help="run one expression in a held sandbox and print its value")
p.add_argument("--root", default="", help="the sandbox's root directory")
p.add_argument("--rate", type=float, help="only set the clock: this many times slower")
p.add_argument("--out", default=".")
p.add_argument("--board", default="JC11")
p.add_argument("--engine", type=int, default=0)
p.add_argument("--slow", type=float, default=8)
p.add_argument("--screen", default="1280x800")
p.add_argument("--rate-hz", type=int, default=44100)
p.add_argument("--gen-record", default="gen_record")
p.add_argument("--hold", action="store_true")
p.add_argument("scenes", nargs="*")


class Probe:
    """Commands for the interface, answered one at a time."""

    def __init__(self, port, root):
        waiting, answers = queue.Queue(), {}
        self.waiting, self.answers, self.number = waiting, answers, 0

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def answer(self, value):
                b = json.dumps(value).encode()
                try:
                    self.send_response(200)
                    self.send_header("Content-Length", str(len(b)))
                    self.end_headers()
                    self.wfile.write(b)
                except OSError:
                    pass

            def do_GET(self):
                if self.path == "/records":  # both turntables start
                    open(root + "/tmp/records-turn", "w").close()
                    return self.answer({})
                try:
                    self.answer(waiting.get(timeout=1.0))
                except queue.Empty:
                    self.answer({})

            def do_POST(self):
                body = self.rfile.read(int(self.headers.get("Content-Length") or 0)).decode()
                if self.path == "/run":
                    return self.answer(outer.run(body))
                v = json.loads(body)
                if v["id"] in answers:
                    answers[v["id"]].put(v)
                self.answer({})

        outer = self
        ThreadingHTTPServer.allow_reuse_address = True
        threading.Thread(target=ThreadingHTTPServer(("127.0.0.1", port), Handler).serve_forever, daemon=True).start()

    def run(self, code, seconds=60):
        self.number += 1
        i, box = self.number, queue.Queue()
        self.answers[i] = box
        self.waiting.put({"id": i, "js": code})
        try:
            return box.get(timeout=seconds)
        except queue.Empty:
            return {"error": "no answer in %d s" % seconds}
        finally:
            self.answers.pop(i, None)

    def js(self, code, seconds=60):
        v = self.run(code, seconds)
        if v.get("error"):
            raise RuntimeError("%s: %s" % (code[:100], v["error"]))
        return v.get("value")


class Film:
    def __init__(self, a):
        self.a, self.R, self.O = a, a.root, a.out
        self.clock = Clock(a.root + "/tmp/clip/clock")
        self.probe = Probe(a.port, a.root)
        self.js = self.probe.js

    def say(self, *args):
        print(time.strftime("%H:%M:%S", time.gmtime()), *args, flush=True)

    def until(self, what, ok, seconds, every=0.3):
        """Engine's answer to `what` (JavaScript) once it is as wanted; an answer that never comes is an error."""
        end = time.time() + seconds
        v = None
        while time.time() < end:
            if self.a.engine and not os.path.exists("/proc/%d" % self.a.engine):
                raise RuntimeError("Engine is gone")
            v = self.js(what)
            if ok(v):
                return v
            time.sleep(every)
        raise RuntimeError("%s stayed %s" % (what[:100], json.dumps(v)[:300]))

    def shot(self, name):
        self.js("(shots = [], shot(%s))" % json.dumps(name))
        try:
            self.until("shots.length", bool, 20, 0.2)
        except RuntimeError as e:
            self.say("no picture", name, e)

    # ---- what a user does ----
    def ready(self):
        """Engine's interface is up and its first-start dialogs are closed."""
        self.until("PlanckGUI.views && PlanckGUI.views.performanceViewController ? 1 : 0", bool, 120, 1)
        time.sleep(4)
        for _ in range(3):
            self.js("dismiss()")
            time.sleep(1)

    def load(self, deck, path, bpm=None):
        self.js("load(%s, %d)" % (json.dumps(path), deck))
        want = (lambda v: v["loaded"] and v["analyzed"]) if bpm is None else (lambda v: v["loaded"] and abs((v["original"] or 0) - bpm) < 0.2)
        v = self.until("deck(%d)" % deck, want, 90, 0.5)
        self.say("deck", deck, path, v)
        return v

    def film(self, name, steps, tail=1.0, head=0.5):
        """steps: (seconds, JavaScript) in the film's time. `head` seconds of a still picture before, `tail` after."""
        clip = self.R + "/tmp/clip/"
        for f in ("log", "audio"):
            if os.path.exists(clip + f):
                os.unlink(clip + f)
        master = "%s/%s-picture.mkv" % (self.O, name)
        w, h = self.a.screen.split("x")
        camera = subprocess.Popen(["ffmpeg", "-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-f", "rawvideo", "-pixel_format", "rgba", "-video_size", w + "x" + h,
                                   "-framerate", "60", "-i", clip + "video", "-vf", "vflip", "-c:v", "libx264rgb", "-preset", "ultrafast", "-qp", "0", master])
        self.clock.set(slow=self.a.slow)
        time.sleep(0.5)
        t0 = time.time()
        self.clock.set(rec=True)
        self.js("(probe.Window.window.update(), 1)")
        self.clock.sleep(head)
        self.js("""(function (steps) {
            const t = Qt.createQmlObject("import QtQuick; Timer { interval: 4; repeat: true }", probe), from = Date.now()
            let i = 0
            shots = []
            t.triggered.connect(function () {
                while (i < steps.length && Date.now() - from >= steps[i][0] * 1000) {
                    try { eval(steps[i][1]) } catch (e) { console.warn("CLIP step " + i + ": " + e) }
                    i++
                }
                if (i >= steps.length) { t.destroy(); shots = ["done"] }
            })
            t.start()
            return from
        })(%s)""" % json.dumps(steps))
        last = steps[-1][0] if steps else 0
        self.clock.sleep(last)
        self.until("shots.length", bool, 120, 0.5)
        self.clock.sleep(tail)
        self.js("(probe.Window.window.update(), 1)")
        self.clock.sleep(0.1)
        self.clock.set(rec=False)
        self.js("(probe.Window.window.update(), 1)")
        try:
            camera.wait(timeout=60)
        except subprocess.TimeoutExpired:
            self.say("the camera did not stop")
            camera.kill()
        self.clock.set(slow=1)
        self.say("%s: filmed in %.0f s" % (name, time.time() - t0))
        return self.join(name, master)

    def join(self, name, master):
        """Picture and sound on the film's clock; the log says whether a unit would have shown the same."""
        clip = self.R + "/tmp/clip/"
        log = open(clip + "log").read()
        with open("%s/%s.log" % (self.O, name), "w") as f:
            f.write(log)
        first = int(re.search(r"VIDEO first refresh \d+ at (\d+) ns", log).group(1))
        sound = re.search(r"AUDIO first sound at (\d+) ns, rate (\d+)", log)
        refreshes = int(re.search(r"VIDEO last refresh (\d+)", log).group(1)) - int(re.search(r"VIDEO first refresh (\d+)", log).group(1)) + 1
        late, gaps = re.findall(r"VIDEO late refresh \d+ by (\d+)", log), re.findall(r"AUDIO gap", log)
        out = "%s/%s.mkv" % (self.O, name)
        args = ["ffmpeg", "-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-i", master]
        if sound:
            data = open(clip + "audio", "rb").read()
            rate, off = int(sound.group(2)), (first - int(sound.group(1))) * int(sound.group(2)) // 10 ** 9
            data = data[off * 4:] if off >= 0 else bytes(-off * 4) + data
            data = data[:refreshes * rate // 60 * 4]
            wav = "%s/%s-sound.wav" % (self.O, name)
            with wave.open(wav, "wb") as f:
                f.setnchannels(2); f.setsampwidth(2); f.setframerate(rate); f.writeframes(data)
            args += ["-i", wav, "-c:a", "copy"]
        subprocess.run(args + ["-c:v", "copy", out], check=True)
        os.unlink(master)
        self.say("%s: %.2f s, %d refreshes, %d of them late (%d pictures lost), %d gaps in the sound" % (
            name, refreshes / 60, refreshes, len(late), sum(map(int, late)), len(gaps)))
        subprocess.run(["ffmpeg", "-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-i", out, "-vf", "fps=2,scale=426:-1,tile=6x8", "-frames:v", "1", "%s/%s.png" % (self.O, name)], check=False)
        return out

    # ---- a record under a hand ----
    def record(self, deck, profile, start, moves, seconds):
        """The timecode record of CH3 or CH4. moves: [(seconds, speed or None (needle up) or a function of the time since then), ...]; between
        two numbers the hand or the motor takes 60 ms."""
        speeds, i, v = array("f"), -1, float("nan")
        moves = sorted(moves, key=lambda m: m[0])
        n = int(seconds * 44100)
        frm = v
        for k in range(n):
            t = k / 44100
            while i + 1 < len(moves) and t >= moves[i + 1][0]:
                i += 1
                frm = v
            if i < 0 or moves[i][1] is None:
                v = float("nan")
            else:
                to, x = moves[i][1], (t - moves[i][0]) / 0.06
                aim = to(t - moves[i][0]) if callable(to) else to
                v = aim if x >= 1 or math.isnan(frm) else frm + (aim - frm) * (0.5 - 0.5 * math.cos(math.pi * x))
            speeds.append(v)
        raw = "%s/record%d.f32" % (self.O, deck)
        with open(raw, "wb") as f:
            speeds.tofile(f)
        subprocess.run([self.a.gen_record, profile, str(start), raw, self.R + "/tmp/record%d.wav" % deck], check=True)


def motor(seconds=0.7):
    """A platter's start: a direct drive needs about that long."""
    return lambda t: min(1.0, t / seconds)


RECORDS = '(function () { const x = new XMLHttpRequest(); x.open("GET", server + "/records"); x.send() })()'


def tap_row(label, value):
    """A finger on `value` in the settings row called `label`."""
    return ("(function () { const l = find(o => o.text === %s && 'font' in o && shown(o))[0]; if (!l) throw new Error('no row %s'); const y = box(l).y + l.height / 2;"
            " const v = find(o => o.text === %s && 'font' in o && shown(o) && Math.abs(box(o).y + o.height / 2 - y) < 30)[0]; if (!v) throw new Error('no value'); tap(v) })()"
            % (json.dumps(label), label, json.dumps(value)))


def scene_look(f):
    """No film: the interface with two tracks, as a picture, and how fast this host draws it."""
    f.shot("look")


def main():
    a = p.parse_args()
    if a.js:
        with urllib.request.urlopen(urllib.request.Request("http://127.0.0.1:%d/run" % a.port, data=a.js.encode()), timeout=70) as r:
            print(json.dumps(json.load(r), ensure_ascii=False))
        return 0
    if a.rate is not None:
        Clock(a.root + "/tmp/clip/clock").set(slow=a.rate)
        return 0
    sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
    from clip_scenes import SCENES
    SCENES.setdefault("look", scene_look)
    f, rc = Film(a), 0
    try:
        f.ready()
        for name in a.scenes:
            f.say("scene", name)
            SCENES[name](f)
    except Exception as e:  # the picture says more than the error
        f.say("FAIL", type(e).__name__, e)
        rc = 1
        try:
            f.clock.set(slow=1, rec=False)
            f.shot("fail")
        except Exception:
            pass
    while a.hold and not os.path.exists(a.out + "/stop") and os.path.exists("/proc/%d" % a.engine):
        subprocess.run("cp -u %s/tmp/shots/*.png %s/ 2>/dev/null" % (a.root, a.out), shell=True, check=False)
        time.sleep(1)
    return rc


if __name__ == "__main__":
    sys.exit(main())
