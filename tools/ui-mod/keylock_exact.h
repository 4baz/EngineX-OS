/* Key Lock without a resampler behind it.
 *
 * With Key Lock on, Engine's time stretcher (Elastique) takes blocks of 512 samples (256 below 32 kHz, 1024 from 64, 2048 from 176) and gives back
 * a whole number of samples for each. The length that a tempo asks for is no whole number: 501.96 at +2 %. The library can put the difference into the pitch or into the length. Engine
 * asks for the length to be exact, so the library makes 501 out of it (it always rounds down), stretches by that, and turns the pitch by the rest,
 * 0.99809, with a short curve through four samples. That curve leaves a false tone beside every real one: 84 Hz away and only 14 dB below at
 * 15 kHz, so the treble of a song goes up and down by 3 dB, 84 times a second. At 0 % there is no rest and no such tone. The official 5.0.4, 5.3.0
 * and 5.4.0 all do this.
 *
 * Here the library is asked for the exact pitch instead, and the length is a whole number by our own choice: a while 501, a while 502. The remainder is
 * carried from block to block, so the song is never further than two or three samples (0.05 ms) from where the tempo has it, after five minutes as after
 * one. Engine's own look at the place every 4096 samples stays as it is; it corrects from five samples on and finds nothing to do.
 *
 * Only for a pitch of exactly 1. A shifted key needs the resampler and stays with the official call. Audio thread rules: no allocation, no lock. */
#ifndef SC_KEYLOCK_EXACT_H
#define SC_KEYLOCK_EXACT_H

#include <stdint.h>

#ifndef SC_KEYLOCK_FAR
#define SC_KEYLOCK_FAR 2.0 /* of 512 samples, 0.05 ms: how far off the song may be before the length changes */
#endif
#define SC_KEYLOCK_STRETCHERS 32 /* four decks have at most a handful alive; the others are gone */

struct sc_keylock {
    void *stretcher;  /* NULL: free */
    unsigned tick;    /* the output block it was used in last */
    int on;           /* the pitch is exact, `length` is what the library was given last */
    int refused;      /* the library did not take a length: the official call, until the next start */
    int block;        /* samples it takes at a time; it says so before every one. 0: not asked yet */
    int length;       /* samples out for the next block */
    int in;           /* samples in for the block that is at it */
    double want;      /* the stretch Engine asked for */
    double ahead;     /* samples given out so far, more than `want` says */
    int64_t total;    /* samples in since the start */
    double behind;    /* how far the library's own place is behind `total`, the average of so many looks: */
    int looks;
};

static double sc_keylock_far(const struct sc_keylock *k) { return SC_KEYLOCK_FAR * k->block / 512; }

/* The length of the next block: one of the two whole numbers beside the one that is wanted. Every change costs a kick or a hat that falls into that
 * moment some of its attack, so it stays what it is until the song is SC_KEYLOCK_FAR samples off (half of that in a song of 22 kHz, twice in one of 88). */
static int sc_keylock_next(const struct sc_keylock *k) {
    const double x = k->want * k->block;
    const double far = sc_keylock_far(k);
    const int low = (int)(x + 1e-4), high = x - low < 1e-4 ? low : low + 1;
    if (k->length == low && k->ahead > -far) return low;
    if (k->length == high && k->ahead < far) return high;
    return k->length == low ? high : k->length == high ? low : (int)(x - k->ahead + 0.5) > low ? high : low;
}

/* What the library has to be asked for to give that length: a quarter above it, since it rounds down. */
static float sc_keylock_ask(const struct sc_keylock *k, int length) { return ((float)length + 0.25f) / (float)k->block; }

/* Whether the library took it: it gives back what it really uses. */
static int sc_keylock_took(const struct sc_keylock *k, int length, float stretch) {
    const double off = (double)stretch * k->block - length;
    return off < 0.01 && off > -0.01;
}

/* How much the library says it takes next: that is its block. */
static void sc_keylock_block(struct sc_keylock *k, int need) {
    if (need == k->block) return;
    k->block = need;
    k->ahead = 0;
}

/* A block has gone out. */
static void sc_keylock_out(struct sc_keylock *k, int out) {
    k->ahead += out - k->want * k->in;
    if (k->ahead > sc_keylock_far(k) + 2 || k->ahead < -sc_keylock_far(k) - 2) k->ahead = 0; /* not our doing: Engine's own correction has it */
}

/* The stretch can be served: Engine keeps to these limits itself (0.45 is a tempo of +122 %). */
static int sc_keylock_can(float stretch, float pitch) { return pitch == 1.0f && stretch >= 0.05f && stretch <= 20.0f; }

/* A start or a jump: the library begins anew. */
static void sc_keylock_start(struct sc_keylock *k) {
    k->on = k->refused = k->length = k->in = k->looks = 0;
    k->ahead = k->behind = 0;
    k->total = 0;
}

/* Engine asks for another stretch, or for the same one again. */
static void sc_keylock_want(struct sc_keylock *k, float stretch) {
    if (k->want != stretch) k->looks = 0;
    k->want = stretch;
}

/* Where the library says it is in the song, made steady. It reckons what it still holds in samples of the song by the length of the block that is at
 * it, so its place jumps by up to 8 samples whenever the length changes, while the sound does not. Engine would take that for a drift, and correct
 * it by making the song faster or slower. The average is right, and there is time for one: Engine looks after 4096 samples, eight blocks. */
static int64_t sc_keylock_place(struct sc_keylock *k, int64_t says) {
    const double now = (double)(k->total - says);
    if (k->looks < 128) k->looks++;
    k->behind += (now - k->behind) / k->looks;
    return k->total - (int64_t)(k->behind + (k->behind < 0 ? -0.5 : 0.5));
}

/* The state of a stretcher: one thread uses it at a time, the deck's. NULL: not one of ours. */
static struct sc_keylock *sc_keylock_find(struct sc_keylock *all, const void *stretcher, unsigned tick) {
    for (int i = 0; i < SC_KEYLOCK_STRETCHERS; i++)
        if (__atomic_load_n(&all[i].stretcher, __ATOMIC_ACQUIRE) == stretcher) {
            __atomic_store_n(&all[i].tick, tick, __ATOMIC_RELAXED);
            return &all[i];
        }
    return NULL;
}
/* The same, and a place for a new one: that of the stretcher that was not used for longest. Engine deletes them without a word to us, and a new one
 * at an old address starts with a reset, which clears its state. */
static struct sc_keylock *sc_keylock_take(struct sc_keylock *all, void *stretcher, unsigned tick) {
    for (int tries = 0; tries < 3; tries++) {
        struct sc_keylock *k = sc_keylock_find(all, stretcher, tick), *old = &all[0];
        if (k) return k;
        for (int i = 0; i < SC_KEYLOCK_STRETCHERS && old->stretcher; i++)
            if (!all[i].stretcher || tick - __atomic_load_n(&all[i].tick, __ATOMIC_RELAXED) > tick - __atomic_load_n(&old->tick, __ATOMIC_RELAXED)) old = &all[i];
        void *before = __atomic_load_n(&old->stretcher, __ATOMIC_RELAXED);
        if (!__atomic_compare_exchange_n(&old->stretcher, &before, stretcher, 0, __ATOMIC_ACQ_REL, __ATOMIC_RELAXED)) continue; /* another deck was quicker */
        __atomic_store_n(&old->tick, tick, __ATOMIC_RELAXED);
        sc_keylock_start(old);
        old->want = 0;
        return old;
    }
    return NULL;
}

#endif
