/* When the sound with Key Lock off (song_reader.h, #464) has to do with less. No unit was there to try it on, so it looks after itself.
 *
 * Once per block, on the audio thread, with what the whole callback took: everything Engine and the hook compute for that block. The steps:
 * 0 the full filter, 1 the short one (32 taps), 2 Engine's own curve. Down when
 *  - the sound card reported a gap while a deck was read this way, or
 *  - SONG_GUARD_FULL / SONG_GUARD_HEAVY = 4 blocks close together took more than seven eighths of their time. The filter's own share is a few per cent
 *    and can grow by less than a tenth of a block at once (four decks with their Stems, all scratched in one moment): that much has to be free.
 *    Not more: Engine alone needs about four fifths of the time of the oldest units with four decks, Stems and effects, and gets along. A single late
 *    block says nothing: the card has more than one block in hand, and a load or a new page costs one now and then.
 * After a step it waits SONG_GUARD_HOLD blocks (a third of a second), to see what that one brought. Up again only with the next load, so that it does not
 * go to and fro within a song. The reader fades every step (SR_FADE). */
#ifndef ENGINEX_SONG_GUARD_H
#define ENGINEX_SONG_GUARD_H

#include <stdint.h>

enum { SONG_GUARD_HEAVY = 4, SONG_GUARD_FULL = 16, SONG_GUARD_HOLD = 64, SONG_GUARD_LAST = 2 };
enum { SONG_GUARD_NO_REASON, SONG_GUARD_TIME, SONG_GUARD_GAP };

struct song_guard {
    unsigned step, heat, hold, loads, percent; /* percent: of its time that the block took which made the last step */
    int why;
    uint64_t gaps;
};

/* used: a deck was read by the filter in this block. gaps, loads: counters. Returns the step for the next block. */
static inline unsigned song_guard_block(struct song_guard *g, int used, uint64_t took_ns, uint64_t block_ns, uint64_t gaps, unsigned loads)
{
    const int gap = gaps != g->gaps;
    g->gaps = gaps;
    if (loads != g->loads) {
        g->loads = loads;
        g->step = g->heat = g->hold = 0;
        g->why = SONG_GUARD_NO_REASON;
    }
    if (!used || !block_ns) {
        g->heat = 0;
        return g->step;
    }
    if (took_ns > block_ns - block_ns / 8) g->heat += SONG_GUARD_HEAVY;
    else if (g->heat) g->heat--;
    if (g->hold) {
        g->hold--;
        g->heat = 0;
        return g->step;
    }
    if ((gap || g->heat >= SONG_GUARD_FULL) && g->step < SONG_GUARD_LAST) {
        const uint64_t percent = took_ns / (block_ns / 100 + 1);
        g->step++;
        g->heat = 0;
        g->hold = SONG_GUARD_HOLD;
        g->why = gap ? SONG_GUARD_GAP : SONG_GUARD_TIME;
        g->percent = percent > 9999 ? 9999 : (unsigned)percent;
    }
    return g->step;
}

#endif
