#!/usr/bin/env python3
"""Sandbox only (stem-fx-sandbox.sh with SFX_DRIVER), never shipped: Track Sound (#464) in the real Engine, Clean against Stock, with Key Lock off.

  python3 tools/az01-packer/track-sound-driver.py --songs <folder>
  SFX_NO_DRAW=1 SFX_SONGS=<folder> SFX_DRIVER=$PWD/tools/az01-packer/track-sound-driver.py SFX_CASES='sound loud moves' \\
      bash tools/az01-packer/stem-fx-sandbox.sh <work-dir> JC11

cases: sound   four tones at 0, +2 and -6 %: the level of each, and the strongest thing under 20 kHz that is not the tone
       loud    a hard-limited song: the highest sample, and how much of the sound stands at the limit
       moves   scratching, reverse, a loop, hot cue jumps, tempo, brake, with a low tone: what is heard above 6 kHz is a click
       loads   a hundred loads on every deck (TRACK_LOADS), song after song, with previews: how many places the hook has in use (its log)
       four    four decks with their Stems, Key Lock off, effects on, one deck scratched, TRACK_SECONDS each way: for a hook built with a trace
Everything is written to results.txt as a line of its own; the log of the hook is in engine.log."""
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
import numpy as np

TONES = (10000, 15000, 18000, 19000)


def songs(folder):
    import wave
    os.makedirs(folder, exist_ok=True)

    def write(name, sr, x):
        q = np.clip(np.round(x * 8388607.0), -8388608, 8388607).astype("<i4")
        b = np.frombuffer(np.repeat(q[:, None], 2, 1).tobytes(), np.uint8).reshape(-1, 4)[:, :3].tobytes()
        with wave.open("%s/%s.wav" % (folder, name), "wb") as w:
            w.setnchannels(2), w.setsampwidth(3), w.setframerate(sr), w.writeframes(b)

    def drums(sr, n, level):  # a tempo for the analysis: a thump twice a second
        t = np.arange(int(0.12 * sr)) / sr
        hit, x = level * np.sin(2 * np.pi * 60 * t) * np.exp(-30 * t), np.zeros(n)
        for at in range(0, n - len(hit), sr // 2):
            x[at:at + len(hit)] += hit
        return x
    for sr in (44100, 48000):
        x = []
        for hz in TONES:  # twelve seconds each, the first and the last thing quiet
            t = np.arange(12 * sr) / sr
            x.append(0.4 * np.sin(2 * np.pi * hz * t) * np.minimum(1, np.minimum(t, 12 - t) * 100))
        x = np.concatenate(x)
        write("tones-%d" % sr, sr, x + drums(sr, len(x), 0.2))
    sr = 44100
    rng = np.random.default_rng(3)
    n = 60 * sr
    x = np.convolve(rng.standard_normal(n), np.sinc(np.arange(-40, 41) * 0.72) * np.hanning(81) * 0.72, "same") * 0.5 + drums(sr, n, 0.9)

    def true_peak(v):  # between the samples, eight places each
        f = np.fft.rfft(v)
        return 20 * np.log10(np.abs(np.fft.irfft(np.concatenate([f, np.zeros(len(v) * 4 - len(f) + 1)]), 8 * len(v))).max() * 8)
    write("extreme", sr, np.clip(2.5 * x, -1, 1))
    low_, high_ = 0.2, 2.5
    for _ in range(12):  # the highest a loud modern master has: +3.6 dB
        drive = (low_ + high_) / 2
        y = np.clip(drive * x[:20 * sr], -1, 1)
        low_, high_ = (drive, high_) if true_peak(y / np.abs(y).max()) < 3.6 else (low_, drive)
    y = np.clip(drive * x, -1, 1)
    print("the loud master: drive %.2f, true peak %+.1f dB in its first 20 s" % (drive, true_peak(y[:20 * sr])))
    write("master", sr, y / np.abs(y).max())
    t = np.arange(n) / sr
    write("low", sr, 0.4 * np.sin(2 * np.pi * 420 * t))


if "--songs" in sys.argv:
    songs(sys.argv[sys.argv.index("--songs") + 1])
    sys.exit(0)

head = open(os.path.join(HERE, "stem-fx-driver.py")).read()  # the probe, the sound card's recording, the panel, loading with Stems
mine, sys.argv[1:] = sys.argv[1:], [x for x in sys.argv[1:] if x not in ("sound", "loud", "moves", "loads", "four")]  # that driver has other cases
exec(compile(head[:head.index("if not until(lambda: seen[0], bool, 150, 1):")], "stem-fx-driver.py", "exec"), globals())
a.cases = [x for x in mine if x in ("sound", "loud", "moves", "loads", "four")]
DECKS = (1, 2, 3, 4) if a.board in ("JC11", "JC11S", "JP21", "JP24") else (1, 2)


def put(path, kind, value):
    if not js("(function(){const t=tr(%s);if(!t)return 0;t.%s=%s;return 1})()" % (json.dumps(path), kind, json.dumps(value))):
        raise RuntimeError("no property " + path)


def tempo(d, pct):
    js("(function(){const r=tr('/Engine/Deck%d/SpeedRange');tr('/Engine/Deck%d/Speed').value=0.5+%s/(2*parseFloat(r.string));return 1})()" % (d, d, pct))


def sound(name):
    ui("trackSound=" + name)
    until(lambda: js("root.scTrackSound"), lambda v: v == name, 10)
    time.sleep(3)  # the hook reads settings.conf at its own pace, and makes its tables the first time


def load_song(name, d=1):
    path = "/Engine/Deck%d/" % d
    js("load(%s, %d)" % (json.dumps("/media/STICK/music/" + name), d))
    ok = until(lambda: js("[tr('%sTrack/FileName').string,tr('%sTrack/SongAnalyzed').state].join()" % (path, path)), lambda v: name.rsplit(".", 1)[0] in v and v.endswith("true"), 40, 0.3)
    put(path + "Track/KeyLock", "state", False)
    return ok


def go_to(second, d=1):
    length, sr = js("[tr('/Engine/Deck%d/Track/TrackLength').unnormalized, tr('/Engine/Deck%d/Track/SampleRate').unnormalized || tr('/Engine/Deck%d/Track/SampleRate').value]" % (d, d, d))
    put("/Engine/Deck%d/Track/SetSongPosition" % d, "value", second * float(sr if (sr or 0) > 8000 else 44100) / float(length))


def card_rate():
    n, t = frames(), time.time()
    time.sleep(2)
    n = (frames() - n) / (time.time() - t)
    return min((44100, 48000, 96000), key=lambda r: abs(r - n))


def loudest_pair(x):
    return int(np.argmax([np.abs(x[:, 2 * k]).max() for k in range(x.shape[1] // 2)]))


def take(seconds):
    at, count = frames(), int(seconds * RATE)
    until(frames, lambda n: n >= at + count, seconds * 20 + 20, 0.05)
    with open(PCM, "rb") as f:
        f.seek(at * 4 * a.channels)
        x = np.frombuffer(f.read(count * 4 * a.channels), dtype="<i4").reshape(-1, a.channels) / 2147483648.0
    return x[:, 2 * loudest_pair(x)]


def spectrum(x):
    w = np.kaiser(len(x), 16)
    return np.abs(np.fft.rfft(x * w)) * 2 / w.sum()


def case_sound():
    for song in ("tones-44100", "tones-48000"):
        load_song(song + ".wav")
        for pct, bent in ((0, 0), (0, 1), (2, 0), (-6, 0)):
            line = []
            for name in ("stock", "clean"):
                sound(name)
                for k, hz in enumerate(TONES):
                    tempo(1, pct)
                    go_to(12 * k + 2)
                    play()
                    time.sleep(0.5)
                    if bent:  # bent and let go again: at 0 % the deck stands between two samples of the song from now on
                        tempo(1, 1 + 0.0313 * k)
                        time.sleep(0.3)
                        tempo(1, 0)
                        time.sleep(0.3)
                    x = take(1.5)
                    s, bin_ = spectrum(x), RATE / len(x)
                    f = hz * (1 + pct / 100.0)
                    at = int(round(f / bin_))
                    tone = at - 60 + int(np.argmax(s[at - 60:at + 61]))
                    rest = s.copy()
                    rest[:int(3000 / bin_)] = 0  # the drums
                    rest[tone - 40:tone + 41] = 0
                    rest[int(20000 / bin_):] = 0
                    worst = int(np.argmax(rest))
                    line.append("%s %d Hz: %.2f dB, beside it %.1f dB at %d Hz" % (name, hz, 20 * np.log10(s[tone] / 0.4), 20 * np.log10(rest[worst] / s[tone] + 1e-12), worst * bin_))
            say("INFO", "%s at %+d %%%s" % (song, pct, " after a bend" if bent else ""), "; ".join(line))
        play(False)
    tempo(1, 0)


def case_loud():
    for song, pct in (("master", 0), ("master", 2), ("master", 6), ("extreme", 0)):
        load_song(song + ".wav")
        for name, lock in (("stock", False), ("clean", False), ("stock", True)):  # with Key Lock on 5.4.0 converts the song's rate cleanly by itself
            sound(name)
            put("/Engine/Deck1/Track/KeyLock", "state", lock)
            tempo(1, pct)
            go_to(5)
            play()
            time.sleep(0.5)
            x = np.abs(take(4))
            top = x.max()
            say("INFO", "%s song at %+d %%, %s%s" % (song, pct, name, ", Key Lock on" if lock else ""), "highest sample %.3f of full level (%.2f dB), at or over 0.999: %d of %d, median of the highest 1000 %.3f" %
                (top, 20 * np.log10(top), int((x >= 0.999).sum()), len(x), float(np.median(np.sort(x)[-1000:]))))
    put("/Engine/Deck1/Track/KeyLock", "state", False)
    play(False)


def case_moves():
    load_song("low.wav")
    tempo(1, 0)
    got = {}

    def wheel():
        put("/Engine/Deck1/ExternalScratchWheelScratchEnable", "state", True)
        put("/Engine/Deck1/ExternalScratchWheelTouch", "state", True)
        for i in range(60):
            js("(tr('/Engine/Deck1/ExternalScratchWheelMove').%sValue(120,0,0,false,true,0),1)" % ("inc" if i // 6 % 2 else "dec"))
        put("/Engine/Deck1/ExternalScratchWheelTouch", "state", False)
    moves = {
        "nothing": lambda: time.sleep(1.0),
        "scratch": wheel,
        "tempo": lambda: [(tempo(1, z), time.sleep(0.1)) for z in (1, 3, 6, 3, -2, -6, 0)],
        "reverse": lambda: (put("/Engine/Deck1/Track/Bleep", "state", True), time.sleep(0.8), put("/Engine/Deck1/Track/Bleep", "state", False)),
        "stop and start": lambda: [(put("/Engine/Deck1/Play", "state", v), time.sleep(0.2)) for v in (False, True) * 10],  # where the tone is cut is chance: often
        "jump": lambda: [(go_to(10 + 0.7301 * i), time.sleep(0.3)) for i in range(12)],
        "key lock": lambda: [(put("/Engine/Deck1/Track/KeyLock", "state", v), time.sleep(0.4)) for v in (True, False, True, False)],
    }
    for name in ("stock", "clean"):
        sound(name)
        for move, do in moves.items():
            go_to(5)
            play()
            time.sleep(0.6)
            box = []
            t = threading.Thread(target=lambda: box.append(take(5.0)))
            t.start()
            time.sleep(0.3)
            do()
            t.join()
            x = box[0]
            s = np.abs(np.fft.rfft(x * np.hanning(len(x)))) * 2 / len(x)
            high = float(np.sqrt((s[int(6000 * len(x) / RATE):] ** 2).sum()))
            silent = int((np.abs(x) < 1e-7).sum())
            got[name, move] = high
            say("INFO", "%s, %s" % (move, name), "above 6 kHz %.1f dB, highest sample %.3f, silent samples %d" % (20 * np.log10(high + 1e-12), np.abs(x).max(), silent))
    for move in moves:
        check(got["clean", move] <= max(2 * got["stock", move], 1e-5), "%s: no clicks of its own" % move, "clean %.1f dB, stock %.1f dB" % tuple(20 * np.log10(got[n, move] + 1e-12) for n in ("clean", "stock")))
    play(False)


def log_lines(text):
    with open(a.out + "/engine.log", errors="replace") as f:
        return [l.strip() for l in f if text in l]


def preview():
    """A second of the song under the cursor of the list, in the headphones. 1: it played."""
    if not js("!!Config.audio.hasPreview"):  # the players have no headphones of their own
        return 0
    browse()
    js("(find(o => o.objectName === 'Browser_TrackList')[0].pCurrentIndex.translator.unnormalized = 1, 1)")
    time.sleep(0.5)
    js("(Planck.librarianController.previewController.togglePreview(), 1)")
    ok = until(lambda: js("Planck.librarianController.previewController.isPlaying"), bool, 5)
    time.sleep(1)
    js("(Planck.librarianController.previewController.stopPreview(), 1)")
    return bool(ok)


def case_loads():
    sound("clean")
    names = sorted(n for n in os.listdir(a.root + "/media/STICK/music") if n.endswith(".wav"))
    count = int(os.environ.get("TRACK_LOADS", "100"))
    for d in DECKS:
        put("/Engine/Deck%d/Track/KeyLock" % d, "state", False)
    previews = 0
    for i in range(count):
        for d in DECKS:
            js("load(%s, %d)" % (json.dumps("/media/STICK/music/" + names[(i + d) % len(names)]), d))
            time.sleep(0.25)
            js("(tr('/Engine/Deck%d/Play').state = true, tr('/Engine/Deck%d/Track/KeyLock').state = false, 1)" % (d, d))
        time.sleep(0.35)
        if i % 10 == 0:
            try:
                previews += preview()
            except RuntimeError as e:
                say("INFO", "no preview", repr(e)[:160])
        for d in DECKS:
            js("(tr('/Engine/Deck%d/Play').state = false, 1)" % d)
    say("INFO", "%d loads on each of %d decks, %d previews" % (count, len(DECKS), previews), log_lines("places in use")[-2:])
    check(os.path.exists(a.root + "/proc/%d" % a.engine), "Engine is still running")


def case_four():
    """The most a unit can be asked for. The hook prints its callback times by itself (a build with a trace)."""
    if not stemmed_deck():
        return
    for d in list(DECKS)[1:]:
        for _ in range(4):
            have = browse()
            at = [i for i, r in enumerate(have) if r[1] == 3][0]
            js("(find(o => o.objectName === 'Browser_TrackList')[0].pCurrentIndex.translator.unnormalized = %d, 1)" % at)
            time.sleep(0.3)
            js("(tr('/Client/Librarian/LoadToDeck%d').state = true, 1)" % d)
            v = until(lambda: js("deck(%d)" % d), lambda v: v["stemmed"] and v["loaded"], 8, 0.3)
            if v["stemmed"]:
                break
        check(v["stemmed"], "deck %d has the track with its Stems" % d)
    js("(tr('/GUI/ShowBrowseView').state = false, 1)")
    for d in DECKS:
        put("/Engine/Deck%d/Track/KeyLock" % d, "state", False)
        tempo(d, (1.7, -2.3, 3.1, -4.2)[d - 1])
        put("/Engine/Deck%d/Play" % d, "state", True)
        put("/Engine/Deck%d/Pads/View" % d, "string", "STEMS")
        time.sleep(0.5)
        for v in (True, False):  # one part out: now the deck plays its Stems, eight channels
            put("/Engine/Deck%d/Pads/Pad1/Action" % d, "state", v)
        time.sleep(0.3)
        say("INFO", "parts of deck %d that are heard" % d, js("[1,2,3,4].map(n => { const t = tr('/Engine/Deck%d/Pads/Pad' + n + '/BackgroundActive'); return !!(t && t.state) })" % d))
    for u in (1, 2):
        try:
            js("(tr('/Engine/Mixer/DJFxUnit%d/EffectIndex').unnormalized = %d, 1)" % (u, 78 * u))
            js("([1,2,3,4].map(n => { const t = tr('/Engine/Mixer/Channel' + n + '/FxSlot%d'); if (t) t.state = true }), 1)" % u)
            for v in (127, 0):
                urllib.request.urlopen("http://127.0.0.1:8098/note?ch=%d&note=6&vel=%d" % (5 + u, v), timeout=5).read()
            time.sleep(0.3)
            say("INFO", "effect unit %d is on" % u, js("get('/Engine/Mixer/DJFxUnit%d/Active')" % u))
        except Exception as e:
            say("INFO", "no effect unit %d" % u, repr(e)[:120])
    seconds = float(os.environ.get("TRACK_SECONDS", "20"))
    for name in ("stock", "clean", "stock", "clean"):
        sound(name)
        time.sleep(3)
        for how in ("play", "scratch"):
            mark = len(log_lines("callback"))
            end = time.time() + seconds
            if how == "scratch":
                put("/Engine/Deck1/ExternalScratchWheelScratchEnable", "state", True)
                put("/Engine/Deck1/ExternalScratchWheelTouch", "state", True)
            i = 0
            while time.time() < end:
                if how == "scratch":
                    js("(tr('/Engine/Deck1/ExternalScratchWheelMove').%sValue(260,0,0,false,true,0),1)" % ("inc" if i // 9 % 2 else "dec"))
                else:
                    time.sleep(0.2)
                i += 1
            put("/Engine/Deck1/ExternalScratchWheelTouch", "state", False)
            for l in log_lines("callback")[mark + 1:]:
                say("INFO", "%s, %s" % (name, how), l.split("engine-ui-hook: ")[-1])
    say("INFO", "readers", log_lines("places in use")[-1:])


ORDER = {"sound": case_sound, "loud": case_loud, "moves": case_moves, "loads": case_loads, "four": case_four}
if not until(lambda: seen[0], bool, 200, 1):
    say("FAIL", "Engine's UI did not come up")
    sys.exit(1)
time.sleep(2)
js("dismiss()")
until(lambda: os.path.exists(a.root + "/media/STICK/Engine Library/Database2/m.db"), bool, 60, 1)
until(lambda: os.path.exists(PCM), bool, 60, 0.5)
RATE = rate = card_rate()
for name in a.cases or ["sound", "loud", "moves"]:
    began = time.time()
    try:
        ORDER[name]()
    except Exception as e:
        say("FAIL", "case %s stopped" % name, repr(e)[:300])
    say("INFO", "case %s took %d s" % (name, time.time() - began))
for l in log_lines("decks without key lock"):
    say("INFO", "log", l[-160:])
sys.exit(1 if failures else 0)
