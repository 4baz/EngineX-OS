"""A needle put down on the record (#506), in the real Engine: the lead-in is the start of the track, and the first beat can be scrubbed there.

    SBX_ASK=tools/az01-packer/dvs-start-check.py tools/az01-packer/dvs-sandbox.sh <dir> serato_2a

One record, put down in five places, with a hand on it in between. Looked at is where the track is against where the record is, both read in the same moment:
between two needle drops that must not change, however busy the host.
"""
import time

import numpy as np
from dvs_ask import RATE, UP, ramp, steady

LEAD = 10.0  # s of a control vinyl before the track begins


def run(ask):
    d = ask.deck
    ask.song(d, 120)
    ask.seek(d, 60); time.sleep(0.3)
    t = np.arange(RATE) / RATE
    ask.record("serato_2a", [
        (100.0, steady(1, 3)), (UP, 1),                                                                      # 0
        (1.0, steady(1, 2)), (UP, 1),                                                                        # 4: the outside edge
        (6.0, np.concatenate([steady(1, 0.3), steady(0, 0.9), 0.9 * np.sin(2 * np.pi * 4 * t), steady(1, 1),   # 7: in the lead-in, held, scrubbed, 1 s on
                              steady(-1, 3), steady(0, 0.3), steady(1, 3), steady(0, 0.5)])), (UP, 1),       # 10.2: 3 s back over the start, and on again
        (40.0, steady(1, 2)), (UP, 1),                                                                       # 18
        (26.0, np.concatenate([steady(1, 1.5), ramp(1, -4, 0.15), steady(-4, 4.5), ramp(-4, 1, 0.15), steady(1, 3)])), (UP, 1)])  # 21; spun back 22.5 to 27.3
    code = '(function () { const s = pack().scDvsSnap[%d] || {}; return [ms(%d, "TrackPosition") / 1000, s.locked ? s.positionMs / 1000 : null, s.needleSeq || 0] })()' % (d, d)
    seq0 = ask.js(code)[2]
    ask.start()
    rows = []
    while ask.heard() < 30.2:
        a = ask.heard(); pos, rec, seq = ask.js(code)
        rows.append((a, ask.heard(), pos, rec, seq - seq0))
    ask.stop()

    def part(a, b):
        return [r for r in rows if r[0] >= a and r[1] <= b]

    def apart(a, b):
        return [r[2] - r[3] for r in part(a, b) if r[3] is not None]

    def told(v):
        return "%d readings, %.2f to %.2f" % (len(v), min(v), max(v)) if v else "no reading"
    first = part(1.5, 3.0)
    n = first[-1][4] if first else 0  # a record that stood somewhere else in the last take is a needle drop from there
    v = apart(1.5, 3.0)
    ask.check(n > 0 or (v and abs(np.median(v) + 40) < 0.9), "the first record starts where the deck stands (track - record: %s; about -40)" % told(v))
    for a, b, name, want, tol, drops in ((4.7, 6.0, "needle at the outside edge, 1 s: the track goes to its start", -1.1, 0.25, 1),
                                         (7.5, 17.4, "needle at 6 s, held, scrubbed, 1 s on, 3 s back over the start, 3 s on: the track stays with it", -6.1, 0.35, 2),
                                         (18.7, 20.0, "needle at 40 s: the track is %d s behind" % LEAD, -LEAD, 0.25, 3),
                                         (21.7, 22.5, "needle at 26 s: the same", -LEAD, 0.25, 4),
                                         (28.0, 30.2, "spun back by hand to 8.6 s of the record and on: the same, no jump to the start", -LEAD, 0.35, 4)):
        v, seqs = apart(a, b), {r[4] - n for r in part(a, b)}
        ask.check(v and abs(np.median(v) - want) < tol and seqs == {drops}, "%s (track - record: %s; %.1f), needle drops %s" % (name, told(v), want, sorted(seqs)))
    still = [r[2] for r in part(7.6, 8.2)]
    ask.check(not still or (min(still) > -0.05 and max(still) < 0.45), "held in the lead-in the track stands at %s s" % told(still))
    ask.check(min(r[2] for r in part(12.0, 14.0)) < -1.0, "turned back, the track goes %.2f s before its start" % min(r[2] for r in part(12.0, 14.0)))
    ask.js('tr("/Engine/Deck%d/Track/SetSongPosition").value = -5000 / ms(%d, "TrackLength")' % (d, d)); time.sleep(0.5)
    ask.say("Engine asked for 5 s before the start: the deck stands at %.2f s" % (ask.js('ms(%d, "TrackPosition")' % d) / 1000))
