/* The two jobs that write a song's row in Engine's library take turns.
 *
 * Engine writes a row of its Track table whole. After an analysis two of its background jobs do that to the same row at about the same
 * time. "Saving track" writes the deck's song: key, beat grid, overview and the "analysed" mark. "Updating track BPM", which the deck's
 * new tempo starts, reads the row, puts the tempo in and writes all of it back. When the first one writes between the other one's
 * reading and its writing, the row from before the analysis comes back: the song counts as never analysed, its key is missing in every
 * list, and the next load analyses it again. The official Engine 5.4.0 loses 2 to 4 of 100 newly analysed songs like that.
 *
 * So each of the two waits while the other one is at it. A turn is the time it was taken, 0 while it is free. One older than
 * SC_TURN_LIMIT_NS is taken over: a job left by a C++ exception never gives its turn back, and no wait may be without an end.
 *
 * A job that waits keeps one of the eight threads all of Engine's jobs share, and a load is a job too. While one job is stuck at a drive
 * that is slow or gone, a few quick loads would leave every thread waiting and the next load with none. So SC_TURN_WAITING jobs wait at
 * most; one more goes on at once, as in the official Engine. */
#ifndef SC_TRACK_TURNS_H
#define SC_TRACK_TURNS_H

#include <stdint.h>
#include <time.h>

#ifndef SC_TURN_LIMIT_NS
#define SC_TURN_LIMIT_NS 10000000000ull
#endif
#define SC_TURN_WAITING 3
#define SC_TURN_PAUSE_NS 2000000 /* between two looks; a row takes a few ms to write, and nobody waits for these jobs */

static uint64_t sc_turn_now(void) {
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    return (uint64_t)t.tv_sec * 1000000000u + (uint64_t)t.tv_nsec;
}

// Waits for the turn, takes it and returns it for sc_turn_give.
static uint64_t sc_turn_take(uint64_t *turn) {
    for (;;) {
        uint64_t held = __atomic_load_n(turn, __ATOMIC_ACQUIRE);
        const uint64_t now = sc_turn_now(); // after the look, so a turn is never newer than this
        if ((!held || now - held > SC_TURN_LIMIT_NS) &&
            __atomic_compare_exchange_n(turn, &held, now, 0, __ATOMIC_ACQ_REL, __ATOMIC_RELAXED))
            return now;
        nanosleep(&(struct timespec){0, SC_TURN_PAUSE_NS}, NULL);
    }
}

// The same, or 0 at once when enough others wait. Only the wait is counted: an exception in the job itself cannot leave a count behind.
static uint64_t sc_turn_wait(uint64_t *turn, int *waiting) {
    uint64_t mine = 0;
    if (__atomic_fetch_add(waiting, 1, __ATOMIC_ACQ_REL) < SC_TURN_WAITING) mine = sc_turn_take(turn);
    __atomic_fetch_sub(waiting, 1, __ATOMIC_ACQ_REL);
    return mine;
}

// Free again, unless the turn was taken over in the meantime.
static void sc_turn_give(uint64_t *turn, uint64_t mine) {
    __atomic_compare_exchange_n(turn, &mine, 0, 0, __ATOMIC_RELEASE, __ATOMIC_RELAXED);
}

#endif
