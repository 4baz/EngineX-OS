"""A needle put down on the record (#506), in the real Engine: the lead-in is the start of the track, and the first beat can be scrubbed there.

    SBX_ASK=tools/az01-packer/dvs-start-check.py tools/az01-packer/dvs-sandbox.sh <dir> serato_2a

All times are the record's own. One record, put down in five places, with a hand on it in between.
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
    scrub = 0.9 * np.sin(2 * np.pi * 4 * t)
    ask.record("serato_2a", [
        (100.0, steady(1, 3)), (UP, 1),                                                                      # 0
        (1.0, steady(1, 2)), (UP, 1),                                                                        # 4: the outside edge
        (6.0, np.concatenate([steady(1, 0.3), steady(0, 0.7), scrub, steady(1, 1), steady(0, 0.5),           # 7: in the lead-in, held, scrubbed, 1 s on
                              steady(-1, 3), steady(0, 0.5), steady(1, 3), steady(0, 0.5)])), (UP, 1),       # 10.5: 3 s back over the start, and on again
        (40.0, steady(1, 2)), (UP, 1),                                                                       # 18.5
        (26.0, np.concatenate([steady(1, 1.2), ramp(1, -4, 0.15), steady(-4, 4.5), ramp(-4, 1, 0.15), steady(1, 3)])), (UP, 1)])  # 21.5
    seq0 = ask.dvs().get("needleSeq", 0)
    ask.start()

    def at(s):
        ask.at(s)
        return ask.state()["pos"] / 1000, ask.dvs().get("needleSeq", 0) - seq0
    a, n = at(2.8)
    first = n  # a record that is another one than the last take's end is a needle drop from there
    if n == 0:
        ask.check(61.5 <= a <= 62.9, "the first record starts where the deck stands: 2.8 s later at %.2f s" % a)
    a, n = at(5.5)
    ask.check(0.9 <= a <= 1.6 and n == first + 1, "needle at the outside edge (1 s of the record): 1.5 s later the track is at %.2f s" % a)
    a, n = at(7.8)
    ask.check(0.0 <= a <= 0.35 and n == first + 2, "needle at 6 s, held after 0.3 s: the track stands at %.2f s" % a)
    b, n = at(10.4)
    ask.check(abs(b - a - 1.0) < 0.08, "scrubbed four times over the first beat, then let go for a second: from %.2f s to %.2f s" % (a, b))
    c, n = at(13.9)
    e, n = at(17.4)
    ask.check(n == first + 2, "3 s back by hand from there: %.2f s, and 3 s on: %.2f s; no needle drop" % (c, e))
    a, n = at(20.0)
    ask.check(abs(a - (41.5 - LEAD)) < 0.2 and n == first + 3, "needle at 40 s: 1.5 s later the track is at %.2f s" % a)
    a, n = at(22.6)
    ask.check(abs(a - (27.1 - LEAD)) < 0.2 and n == first + 4, "needle at 26 s: 1.1 s later at %.2f s" % a)
    b, n = at(27.3)
    c, n = at(30.0)
    ask.check(n == first + 4, "spun back by hand to 8.6 s of the record: %.2f s; and 2.5 s on: %.2f s; no needle drop" % (b, c))
    ask.stop()
    ask.js('tr("/Engine/Deck%d/Track/SetSongPosition").value = -5000 / ms(%d, "TrackLength")' % (d, d)); time.sleep(0.5)
    ask.say("Engine asked for 5 s before the start: the deck stands at %.2f s" % (ask.state()["pos"] / 1000))
