/* A synced deck lands on the beat after the master jumps (feature sync-phase).
 *
 * Engine 5.4.0 keeps one beat clock for all synced decks; every deck in Sync is held on that clock, not on the master itself. The clock is
 * laid on the master's place when a deck asks for a phase reset: SYNC, MASTER, a jump of the master (hot cue, beat jump, the ends of a
 * loop). A place is only right for the block of sound it was taken in, and Engine uses it one block later in three cases:
 *  - a jump: the deck names its place before it plays that block; the clock takes it at the start of the next one, in place of its own step;
 *  - two resets in one block (SYNC and MASTER close together, two decks): the second waits, and is taken after the next block's step;
 *  - a new leader: another thread reads its place, some 30 ms after SYNC or MASTER, and leaves it with the clock as a reset that waits. Whether
 *    that is late is chance: about one SYNC in ten.
 * Every synced deck then plays one block late from there on: 9.4 ms on the players (450 frames at 48 kHz), 11.6 ms on the Mixstreams (512 at
 * 44.1 kHz). The official software has it too.
 *
 * So the clock gets the place the asking deck has at the moment the clock takes it.
 *
 * Runs on Engine's audio thread: no allocation, no lock, no wait, no I/O, no libm. Only sp_told() also runs on the other thread, which writes
 * nothing but `waits`; Engine itself guards the clock's two fields no better, and sp_now() lets no wrong deck through. */
#ifndef ENGINEX_SYNC_PHASE_H
#define ENGINEX_SYNC_PHASE_H

#include <stdint.h>
#include <string.h>

/* Offsets into Engine's objects. */
struct sp_layout {
    uint16_t clock_record, clock_rate, clock_frames, record_tempo; /* the clock: its place record (with the tempo), sample rate, frames of a block */
    uint16_t clock_waits, clock_place;                             /* a reset waits (one byte), and its place */
    uint16_t deck_source, source_place;                            /* TrackDeck -> its sync source, and the place in that which the clock is told */
    uint16_t deck_stack, stack_sync, sync_mirror;                  /* TrackDeck -> its PositionModifierStack; the SyncModifier in that, and its word that is 1 when the bar counts mirrored */
    uint16_t stack_beats, stack_slip, slip_on, slip_beats;         /* the deck's place in beats; while it slips, the place it would have */
};

static const struct sp_layout sp_at =
#if defined(__aarch64__)
    {.clock_record = 48, .clock_rate = 96, .clock_frames = 120, .record_tempo = 24, .clock_waits = 104, .clock_place = 112,
     .deck_source = 48, .source_place = 192, .deck_stack = 200, .stack_sync = 616, .sync_mirror = 224,
     .stack_beats = 80, .stack_slip = 448, .slip_on = 152, .slip_beats = 136};
#else
    {.clock_record = 28, .clock_rate = 56, .clock_frames = 80, .record_tempo = 24, .clock_waits = 64, .clock_place = 72,
     .deck_source = 32, .source_place = 104, .deck_stack = 120, .stack_sync = 416, .sync_mirror = 144,
     .stack_beats = 40, .stack_slip = 288, .slip_on = 120, .slip_beats = 104};
#endif

static inline double sp_f64(const char *p, unsigned at) { double v; memcpy(&v, p + at, sizeof v); return v; }
static inline const char *sp_ptr(const char *p, unsigned at) { const char *v; memcpy(&v, p + at, sizeof v); return v; }

/* How many beats one block is; 0 when the clock's numbers make no sense. */
static inline double sp_block(const struct sp_layout *at, const char *clock) {
    const char *record = sp_ptr(clock, at->clock_record);
    if (!record) return 0;
    const double tempo = sp_f64(record, at->record_tempo), rate = sp_f64(clock, at->clock_rate), frames = sp_f64(clock, at->clock_frames);
    if (!(tempo > 1 && tempo < 2000 && rate > 1000 && rate < 1e6 && frames > 0 && frames < 65536)) return 0;
    return tempo * frames / (rate * 60);
}

/* A deck's place in beats as Engine's sync reads it (TrackDeck's own request for a lead phase reset does it in these steps). */
static inline double sp_place(const struct sp_layout *at, const char *stack) {
    const char *slip = sp_ptr(stack, at->stack_slip);
    int32_t mirror;
    double beats = slip && slip[at->slip_on] ? sp_f64(slip, at->slip_beats) : sp_f64(stack, at->stack_beats);
    memcpy(&mirror, stack + at->stack_sync + at->sync_mirror, sizeof mirror);
    if (mirror == 1 && beats > -1e8 && beats < 1e8) {
        const double in_bar = beats - 4.0 * (int32_t)(beats / 4);
        beats = beats - in_bar + 4 - in_bar;
    }
    return beats;
}

/* The place of the deck of `stack` now, for the one it named when it asked. Since then it has gone on by one block or by none; anything else is
 * one more jump, and the named place stays. */
static inline double sp_now(const struct sp_layout *at, const char *stack, const char *clock, double named) {
    const double block = sp_block(at, clock);
    if (!stack || !(block > 0)) return named;
    const double now = sp_place(at, stack), on = now - named;
    return on > -1.5 * block && on < 1.5 * block ? now : named;
}

enum { SP_DECKS = 8 }; /* more than any unit has */

struct sync_phase {
    struct { const char *place, *stack; } asked[SP_DECKS]; /* a deck's sync source names its place there; the deck's position stack */
    const char *waits;                                     /* the stack behind the reset the clock was told last */
};

/* A deck asks for a phase reset. */
static inline void sp_ask(const struct sp_layout *at, struct sync_phase *s, const char *deck) {
    const char *source = sp_ptr(deck, at->deck_source), *stack = sp_ptr(deck, at->deck_stack);
    if (!source || !stack) return;
    unsigned i = 0;
    while (i < SP_DECKS - 1 && s->asked[i].stack && s->asked[i].stack != stack) i++;
    s->asked[i].place = source + at->source_place;
    __atomic_store_n(&s->asked[i].stack, stack, __ATOMIC_RELEASE);
}

/* The clock is told a reset (it may take it in this block, or in the next one): the place it is told instead. A deck's own request comes with
 * its source's address; the other thread's with a copy of its own, and then it is the deck that stands at that place. */
static inline double sp_told(const struct sp_layout *at, struct sync_phase *s, const char *clock, const void *place) {
    const double block = sp_block(at, clock);
    const char *from = NULL;
    double named, nearest = 1.5 * block;
    memcpy(&named, place, sizeof named);
    for (unsigned i = 0; i < SP_DECKS; i++) {
        const char *stack = __atomic_load_n(&s->asked[i].stack, __ATOMIC_ACQUIRE);
        if (!stack) break;
        if (s->asked[i].place == place) { from = stack; break; }
        const double off = sp_place(at, stack) - named, far = off < 0 ? -off : off;
        if (far < nearest) nearest = far, from = stack;
    }
    __atomic_store_n(&s->waits, from, __ATOMIC_RELEASE);
    return sp_now(at, from, clock, named);
}

/* A new block, before the clock's step: a reset still waiting is from the block before. */
static inline void sp_block_starts(const struct sp_layout *at, const struct sync_phase *s, char *clock) {
    if (!clock[at->clock_waits]) return;
    const double place = sp_now(at, __atomic_load_n(&s->waits, __ATOMIC_ACQUIRE), clock, sp_f64(clock, at->clock_place));
    memcpy(clock + at->clock_place, &place, sizeof place);
}

#endif
