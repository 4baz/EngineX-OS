/*
 * EngineX OS — platter motion from a timecode carrier, on the audio thread (#333, #506)
 *
 * Every timecode record is a steady tone whose left and right channels are a quarter turn apart, so the angle of
 * (left, right) turns once per carrier cycle: forwards with the record, backwards against it. dvs_motion_sample()
 * follows that angle sample by sample and returns how far the record moved, in carrier cycles. It knows nothing about
 * the bits on the record; which record it is (carrier frequency, direction) and where the needle stands comes from
 * enginex-dvsd. Original EngineX code, no xwax/Mixxx in here.
 *
 *   high-pass (rumble, hum, offset) -> angle -> step since the last sample -> mean over one carrier cycle at playing
 *   speed (cancels everything the bits, uneven channels and cartridge angle add) -> second-order tracker
 *
 * The tracker is position-locked: its output adds up to exactly the measured turn, so a scratch loses no groove and a
 * steady record runs at its true speed; only quick changes are rounded off, by about DVS_MOTION_HZ.
 *
 * A record that is spun back by hand turns up to fifteen times as fast as it plays, and the tone of a Traktor record (2000 and
 * 2500 Hz) is then more than a sound input can carry (#333). Just above half the sampling rate it is heard mirrored, turning the
 * other way: no hand turns a record round within a sample, so it is taken for what it is. Above that it is gone, and the
 * record goes on at the speed it had until its tone is back. It was faster than that in between; by how much follows from how fast
 * it slows down now, and is made up for while it still spins. A tone that comes back slowly or the other way round is another
 * groove: the needle was lifted.
 *
 * The capture tap pushes one value per captured sample into a queue and Engine's scratch code takes one per sample it
 * renders. A deck that comes back to its record a moment after the record started plays what it missed five times as fast:
 * the platter stands where the record stands again. Audio-thread safe: no allocation, lock, wait, I/O or libc call.
 *
 * SPDX-License-Identifier: GPL-3.0-or-later
 */
#ifndef ENGINEX_DVS_MOTION_H
#define ENGINEX_DVS_MOTION_H

#include <stdint.h>

#define DVS_MOTION_BOX 128u          /* longest mean: 96 kHz / 1000 Hz */
#define DVS_MOTION_QUEUE 8192u       /* power of two */
#define DVS_MOTION_LATE (DVS_MOTION_QUEUE - 1024u) /* 160 ms: how late a deck may come back and still catch up */
#define DVS_MOTION_REST 4096u        /* a record this long without a movement stood still */
#define DVS_MOTION_CATCH_UP 5.0
#ifndef DVS_MOTION_HZ
#define DVS_MOTION_HZ 60.0f          /* tracker bandwidth */
#endif
#define DVS_MOTION_HIGHPASS_HZ 80.0f
#define DVS_MOTION_FLOOR 64.0f       /* quietest carrier followed, in 16-bit sample steps */
#define DVS_MOTION_REL 0.025f        /* and as a part of the record's own level: a record this slow stands still */
#define DVS_MOTION_FAST 0.3f         /* turns a sample, 13 kHz: from here on the tone may go out of hearing with the needle in the groove */
#define DVS_MOTION_TOP 0.6f          /* and no input carries more than this */
#define DVS_MOTION_ROUGH 0.17f       /* how far the steps lie from their mean: 0.25 in noise, 0.1 at the most in a record's tone */
#define DVS_MOTION_BLIND_MS 1000u    /* so long a spin may be out of hearing; then the needle was lifted */
#define DVS_MOTION_SLOWS 0.04f       /* s: how fast a record gains or loses speed is seen over this long */
#define DVS_MOTION_MORE 0.75f        /* it was never faster in the middle of it than this much more, as a mean */
#define DVS_MOTION_PAY 0.5f          /* what is made up for, as a part of the speed: in a spin nobody hears it */
#define DVS_MOTION_PAID 0.1f         /* turns a sample: slower than this the rest is left alone */
#define DVS_DEGREES_PER_SECOND 200.0f /* 33 1/3 rpm */

struct dvs_motion_coef {
    unsigned rate, box;
    int carrier;
    float highpass, power, decay, alpha, beta, per_box, rough, slow;
    unsigned blind, slows;
};

struct dvs_motion {
    float in[2], out[2];             /* high-pass state */
    float power, ref;                /* carrier power now, and the highest heard lately */
    float phase;                     /* last angle, in turns */
    float box[DVS_MOTION_BOX], sum, fresh;
    unsigned at;
    float speed, lag;                /* tracker: turns per sample, and turns still owed */
    int moving;
    float rough, held, slow;         /* how uneven the steps are, the last speed they were even at, and that speed DVS_MOTION_SLOWS ago */
    unsigned blind;                  /* samples since a spinning record went out of hearing; 0 = it is heard */
    uint32_t left;                   /* how often it was not heard again, for the needle had gone */
    unsigned gone, after;            /* how long it was out of hearing the last time, and the samples since then that are still to come */
    float from, back, rise, owed;    /* the speed when it went and when it came back, how fast it rose; turns that are still to be made up for */
    /* Is this a turning record, at any speed, or something else with a level? A record turns one way for a while; music
     * goes to and fro, and a mono signal only jumps by half a turn. */
    float bit, net, all;             /* movement in 32 samples; in 256, with its sign and without */
    unsigned ticks;
    int run, way;                    /* samples in a row that turned one way */
    uint32_t turned;                 /* counts up every 256 samples while it has turned one way for 23 ms; read off-RT */
};

static inline void dvs_motion_coef_set(struct dvs_motion_coef *k, unsigned rate, int carrier) {
    if (rate < 8000u || rate > 192000u) rate = 44100u;
    unsigned hz = (unsigned)(carrier < 0 ? -carrier : carrier);
    if (hz < 500u || hz > 6000u) hz = 1000u;
    k->rate = rate;
    k->carrier = carrier;
    k->box = (rate + hz / 2u) / hz;
    if (k->box > DVS_MOTION_BOX) k->box = DVS_MOTION_BOX;
    if (k->box < 1u) k->box = 1u;
    float dt = 1.0f / (float)rate, w = 6.2831853f * DVS_MOTION_HZ * dt;
    k->highpass = 1.0f - 6.2831853f * DVS_MOTION_HIGHPASS_HZ * dt;
    k->power = 1000.0f * dt;         /* 1 ms */
    k->decay = 1.0f - 0.1f * dt;     /* 10 s */
    k->alpha = 2.0f * w;
    k->beta = w * w;
    k->per_box = 1.0f / (float)k->box;
    k->rough = 700.0f * dt;          /* 1.4 ms */
    k->blind = rate / 1000u * DVS_MOTION_BLIND_MS;
    k->slow = dt / DVS_MOTION_SLOWS;
    k->slows = (unsigned)(2.0f * DVS_MOTION_SLOWS * (float)rate);
}

/* atan2(y, x) in turns, (-0.5, 0.5], within 2e-6. x and y must not both be 0. */
static inline float dvs_motion_turn(float y, float x) {
    float ax = x < 0.0f ? -x : x, ay = y < 0.0f ? -y : y;
    int steep = ay > ax;
    float q = steep ? ax / ay : ay / ax, s = q * q;
    float a = q * (0.15915133f + s * (-0.05293867f + s * (0.03080340f + s * (-0.01853087f + s * (0.00838004f + s * -0.00186549f)))));
    if (steep) a = 0.25f - a;
    if (x < 0.0f) a = 0.5f - a;
    return y < 0.0f ? -a : a;
}

static inline void dvs_motion_stand(struct dvs_motion *m) {
    for (unsigned i = 0u; i < DVS_MOTION_BOX; i++) *(volatile float *)&m->box[i] = 0.0f; /* volatile: never a memset call */
    m->sum = m->fresh = m->speed = m->lag = m->rough = m->held = m->slow = m->owed = 0.0f;
    m->at = m->blind = m->after = 0u;
    m->moving = 0;
    m->bit = m->net = m->all = 0.0f;
    m->ticks = 0u;
    m->run = 0;
}

static inline void dvs_motion_judge(struct dvs_motion *m, float d) {
    float size = d < 0.0f ? -d : d;
    if (size > 0.4f) m->all += size;
    else m->bit += d;
    if (++m->ticks & 31u) return;
    m->net += m->bit;
    m->all += m->bit < 0.0f ? -m->bit : m->bit;
    m->bit = 0.0f;
    if (m->ticks & 255u) return;
    float net = m->net < 0.0f ? -m->net : m->net;
    int way = m->net < 0.0f ? -1 : 1, good = m->all > 0.05f && net > 0.8f * m->all;
    m->run = !good ? 0 : way == m->way ? m->run + 256 : 256;
    m->way = way;
    m->net = m->all = 0.0f;
    if (m->run > 65536) m->run = 65536;
    if (m->run >= 1024) __atomic_store_n(&m->turned, m->turned + 1u, __ATOMIC_RELAXED);
}

/* One captured sample (16-bit steps). Returns the record's movement in carrier turns. */
static inline float dvs_motion_sample(struct dvs_motion *m, const struct dvs_motion_coef *k, float l, float r) {
    float yl = k->highpass * (m->out[0] + l - m->in[0]), yr = k->highpass * (m->out[1] + r - m->in[1]);
    m->in[0] = l; m->in[1] = r; m->out[0] = yl; m->out[1] = yr;
    m->power += k->power * (yl * yl + yr * yr - m->power);
    m->ref = m->power > m->ref ? m->power : m->ref * k->decay;
    float still = m->ref * (DVS_MOTION_REL * DVS_MOTION_REL);
    if (still < DVS_MOTION_FLOOR * DVS_MOTION_FLOOR) still = DVS_MOTION_FLOOR * DVS_MOTION_FLOOR;
    if (!m->moving) {
        if (!(m->power > 2.0f * still)) return 0.0f;
        m->moving = 1;
        m->phase = dvs_motion_turn(yl, yr);
        return 0.0f;
    }
    const int heard = m->power > still, fast = m->held > DVS_MOTION_FAST ? 1 : m->held < -DVS_MOTION_FAST ? -1 : 0;
    if (!heard && !fast) {
        dvs_motion_stand(m);
        return 0.0f;
    }
    float phase = yl * yl + yr * yr > 1.0f ? dvs_motion_turn(yl, yr) : m->phase, d = phase - m->phase;
    m->phase = phase;
    if (d > 0.5f) d -= 1.0f;
    else if (d <= -0.5f) d += 1.0f;
    if (fast) {                      /* the mirrored tone: it goes on where it was */
        if (d - m->held > 0.5f) d -= 1.0f;
        else if (d - m->held < -0.5f) d += 1.0f;
    }
    if (heard && !m->blind) dvs_motion_judge(m, d);
    if (m->at >= k->box) m->at = 0u;
    m->sum += d - m->box[m->at];
    m->box[m->at] = d;
    m->fresh += d;
    if (++m->at == k->box) {         /* start over from the exact sum once per turn: no rounding builds up */
        m->sum = m->fresh;
        m->fresh = 0.0f;
        m->at = 0u;
    }
    const float mean = m->sum * k->per_box, off = d - mean;
    m->rough += k->rough * ((off < 0.0f ? -off : off) - m->rough);
    if (fast && (m->blind || !heard || m->rough > DVS_MOTION_ROUGH)) {
        if (++m->blind < k->blind) {
            if (!(m->power > 2.0f * still) || m->rough > 0.8f * DVS_MOTION_ROUGH) return m->held;
            if (mean * (float)fast > 0.6f * DVS_MOTION_FAST && mean * (float)fast < DVS_MOTION_TOP) { /* the same spin */
                m->gone = m->after ? m->gone + m->blind : m->blind;
                if (!m->after) {
                    m->from = m->held;
                    m->rise = (m->held - m->slow) * k->slow;
                }
                m->after = k->slows;
                m->speed = m->held = m->slow = m->back = mean;
                m->lag = 0.0f;
                m->blind = 0u;
                return mean;
            }
        }
        m->left++;
        dvs_motion_stand(m);
        return 0.0f;
    }
    float error = m->lag + mean - m->speed, step = m->speed + k->alpha * error;
    m->lag += mean - step;
    m->speed += k->beta * error;
    if (m->rough < 0.8f * DVS_MOTION_ROUGH) m->held += 0.6f * k->power * (m->speed - m->held);
    m->slow += k->slow * (m->held - m->slow);
    if (m->after && --m->after == 0u) { /* it rose on evenly, and then slowed down as evenly as it does now */
        const float way = m->back < 0.0f ? -1.0f : 1.0f, out = (float)m->gone, most = DVS_MOTION_MORE * way * m->from, more = way * (m->back - m->from);
        const float fall = way * (m->slow - m->held) * k->slow * 1.16f, rise = way * m->rise; /* two times SLOWS later it is seen to 86 % */
        float mean = fall > 0.0f && rise > 0.0f ? 0.5f * ((fall * out + more) / (1.0f + fall / rise) + more) : 0.0f;
        m->owed = out * (mean < 0.0f ? 0.0f : mean > most ? most : mean);
    }
    if (m->owed > 0.0f) {
        const float size = m->speed < 0.0f ? -m->speed : m->speed;
        float pay = DVS_MOTION_PAY * size;
        if (size < DVS_MOTION_PAID) pay = m->owed = 0.0f;
        if (pay > m->owed) pay = m->owed;
        m->owed -= pay;
        step += m->speed < 0.0f ? -pay : pay;
    }
    return step;
}

/* One writer (capture) and one reader (the deck). */
struct dvs_motion_queue {
    float v[DVS_MOTION_QUEUE];
    uint32_t w, r;
    uint32_t still, begin;           /* writer: samples without a movement; where the record last started from rest, or 0 */
    uint32_t first;                  /* writer: how many of the first samples of a start are still to come, */
    float early;                     /* and the movement in them */
    int fresh, late;                 /* reader: the deck was off the record; it is catching up */
    float hold;                      /* reader: the last speed, for a block the capture has not delivered yet */
    double part;                     /* reader: how much of `hold` is still to be played, 0..1 */
    uint32_t spare, span;            /* reader: movement that was never needed in this half second */
};

static inline void dvs_motion_push(struct dvs_motion_queue *q, uint32_t *w, float v) {
    if (v == 0.0f) {
        if (q->still < DVS_MOTION_REST) q->still++;
    } else {
        if (q->still == DVS_MOTION_REST) {
            __atomic_store_n(&q->begin, *w ? *w : 1u, __ATOMIC_RELAXED);
            q->first = 128u;
            q->early = 0.0f;
        }
        q->still = 0u;
    }
    /* A whole carrier turn within 3 ms is no start but a needle put down on a turning record: the follower seeks there. */
    if (q->first) {
        q->early += v;
        if (--q->first == 0u && (q->early > 1.0f || q->early < -1.0f)) __atomic_store_n(&q->begin, 0u, __ATOMIC_RELAXED);
    }
    q->v[(*w)++ & (DVS_MOTION_QUEUE - 1u)] = v;
}

/* The deck is not on the record. */
static inline void dvs_motion_skip(struct dvs_motion_queue *q) {
    q->fresh = 1;
    q->hold = 0.0f;
    q->part = 0.0;
    q->spare = UINT32_MAX;
    q->span = 0u;
}

/* Writes n speeds in platter degrees per deck sample and returns their sum. scale: degrees per carrier turn, with sign.
 * The capture may run at another rate than the deck (48 kHz against 44.1 kHz): each deck sample takes its exact share of
 * the captured movement. */
static inline double dvs_motion_take(struct dvs_motion_queue *q, double *out, uint32_t n, float scale,
                                     unsigned deck_rate, unsigned capture_rate) {
    double step = deck_rate && capture_rate && deck_rate != capture_rate ? (double)capture_rate / (double)deck_rate : 1.0;
    uint32_t r = q->r, have = __atomic_load_n(&q->w, __ATOMIC_ACQUIRE) - r;
    if (q->fresh || have > DVS_MOTION_LATE) { /* Engine asks only while the deck is held: it was off the record */
        /* The record started from rest just now: from its first movement on. Else with the present. */
        uint32_t begin = __atomic_load_n(&q->begin, __ATOMIC_RELAXED), since = r + have - begin;
        q->late = begin && since <= DVS_MOTION_LATE && (int32_t)(begin - r) >= 0;
        uint32_t now = q->late ? since : (uint32_t)((double)n * step) + 1u;
        if (now > have) now = have;
        r += have - now;
        have = now;
        q->part = 0.0;
        q->fresh = 0;
    }
    double sum = 0.0;
    for (uint32_t i = 0u; i < n; i++) {
        double left = step, turn = 0.0;
        if (q->late) {
            if ((double)have > (double)(n - i) * step + 1.0) left *= DVS_MOTION_CATCH_UP;
            else q->late = 0;
        }
        while (left > q->part) {
            turn += (double)q->hold * q->part;
            left -= q->part;
            q->part = 1.0;
            if (have) {
                q->hold = q->v[r++ & (DVS_MOTION_QUEUE - 1u)];
                have--;
            }
        }
        turn = (turn + (double)q->hold * left) * (double)scale;
        q->part -= left;
        out[i] = turn;
        sum += turn;
    }
    /* What stayed unused through half a second is only delay: drop it. */
    if (have < q->spare) q->spare = have;
    if ((q->span += n) >= deck_rate / 2u) {
        if (q->spare != UINT32_MAX) r += q->spare;
        q->spare = UINT32_MAX;
        q->span = 0u;
    }
    __atomic_store_n(&q->r, r, __ATOMIC_RELAXED);
    return sum;
}

#endif /* ENGINEX_DVS_MOTION_H */
