/*
 * EngineX OS — Real-Time DVS Capture Tap & Zero-Leakage Mute (#333)
 *
 * Audio-thread safe header (zero allocation, zero locks, zero waits, zero I/O,
 * zero libc calls including memset/memcpy). Verified under #pragma GCC poison
 * in test_rt_budget.c and test_dvs_rt.c, and under linker wrapping in
 * test_rt_callback.c.
 *
 * Per-model stock ALSA capture layout:
 *  - Standalone players (JP07, JP08, JP13, JP14): no audio input -> DVS_BOARD_NONE.
 *  - JP21 (SC LIVE 4): hw:0 capture is 2ch S32_LE @ 48 kHz carrying packed
 *    upper-16b AUX L/R and lower-16b MIC1/MIC2. Extract upper 16 bits for DVS
 *    and mask (sample & 0x0000FFFFu) to mute AUX while preserving MIC1/MIC2.
 *  - PRIME 4 / PRIME 4+ (JC11 / JC11S): the internal "PRIME 4 Audio" PCM is
 *    eight-channel S32_LE; by default Deck N reads contiguous stereo pair N-1.
 *    The r2 field test on a PRIME 4 showed CH4 timecode in pair 2, so each deck
 *    can be routed to any two capture channels (ring->route) and every channel
 *    reports its own peak. Other
 *    all-in-ones use their internal hw:<card>,0 stereo capture
 *    (S32_LE / S16_LE / S24_3LE). Extract every active pair and mute each one
 *    in place so timecode never reaches Engine's mixer or any output.
 *
 * SPDX-License-Identifier: GPL-3.0-or-later
 */

#ifndef ENGINEX_DVS_RT_H
#define ENGINEX_DVS_RT_H

#include <stddef.h>
#include <stdint.h>

enum {
    DVS_BOARD_NONE = 0,
    DVS_BOARD_STEREO = 1,
    DVS_BOARD_PACKED_AUX_MIC = 2
};

enum {
    DVS_RT_SLOTS = 32u,
    DVS_RT_MAX_FRAMES = 512u,
    DVS_RT_PAIR_INVALID = 0xffu,
    DVS_RT_MAX_CHANNELS = 8u
};

/* Mirror of ALSA snd_pcm_format_t values used in phono_output.h. */
enum {
    DVS_ALSA_FMT_S16_LE = 2,
    DVS_ALSA_FMT_S24_LE = 6,
    DVS_ALSA_FMT_S32_LE = 10,
    DVS_ALSA_FMT_FLOAT_LE = 14,
    DVS_ALSA_FMT_S24_3LE = 32
};

struct dvs_rt_slot {
    uint32_t frames;
    uint32_t rate;
    int16_t pcm[4][DVS_RT_MAX_FRAMES * 2u];
    uint16_t pair_peak[4]; /* max absolute sample per physical stereo pair in this block */
    uint16_t chan_peak[DVS_RT_MAX_CHANNELS]; /* max absolute sample per physical capture channel */
};

struct dvs_rt_ring {
    struct dvs_rt_slot slots[DVS_RT_SLOTS];
    uint32_t head;         /* producer advances (release) */
    uint32_t tail;         /* consumer advances (release) */
    uint32_t dropped;      /* overrun count (relaxed) */
    uint32_t active_mask;  /* bit i = deck i+1 active (0..3); published by poller */
    uint32_t sample_rate;  /* most recent capture sample rate */
    int packed_aux_mic;    /* 1 on JP21 (upper 16b AUX | lower 16b MIC), else 0 */
    /* Per-deck capture channels (#333 r2 JC11 field test: CH4 timecode arrived
     * in the stream that Deck 3 decodes). 0 = default contiguous pair
     * (Deck N -> channels 2N-2, 2N-1); otherwise dvs_rt_route_encode(l, r).
     * Published by the off-RT poller, read once per block by the RT tap. */
    uint32_t route[4];
    uint32_t dup_frames;   /* mmap frames already tapped by an earlier begin (relaxed) */
};

static inline int dvs_rt_ascii_eq_ci(const char *a, const char *b) {
    if (!a || !b) return 0;
    while (*a && *b) {
        unsigned char ca = (unsigned char)*a++;
        unsigned char cb = (unsigned char)*b++;
        if (ca >= 'A' && ca <= 'Z') ca = (unsigned char)(ca + ('a' - 'A'));
        if (cb >= 'A' && cb <= 'Z') cb = (unsigned char)(cb + ('a' - 'A'));
        if (ca != cb) return 0;
    }
    return *a == '\0' && *b == '\0';
}

/* Classify board product code for DVS capture. Fail closed on unknown boards
 * and standalone media players (no line/phono audio input). */
static inline int dvs_rt_board_mode(const char *board_code) {
    if (!board_code || !board_code[0]) return DVS_BOARD_NONE;
    if (dvs_rt_ascii_eq_ci(board_code, "JP21")) return DVS_BOARD_PACKED_AUX_MIC;
    static const char *const stereo_boards[] = {
        "JC11", "JC11S", "JC16", "JP11", "JP11S", "JP20",
        "NH08", "NH08S", "NH10", "JP24", "RMZ2"
    };
    for (size_t i = 0; i < sizeof stereo_boards / sizeof *stereo_boards; i++) {
        if (dvs_rt_ascii_eq_ci(board_code, stereo_boards[i]))
            return DVS_BOARD_STEREO;
    }
    return DVS_BOARD_NONE;
}

/* Parse dvs_deckN= setting value to integer mode (matches dvs_mode_t 0..4). */
static inline int dvs_rt_parse_mode(const char *val) {
    if (!val) return 0;
    char buf[16];
    size_t n = 0;
    while (val[n] && val[n] != '\n' && val[n] != '\r' && val[n] != ' ' && val[n] != '\t' && n < sizeof buf - 1u) {
        buf[n] = val[n];
        n++;
    }
    buf[n] = '\0';
    if (dvs_rt_ascii_eq_ci(buf, "auto")) return 1;
    if (dvs_rt_ascii_eq_ci(buf, "serato")) return 2;
    if (dvs_rt_ascii_eq_ci(buf, "traktor")) return 3;
    if (dvs_rt_ascii_eq_ci(buf, "pioneer")) return 4;
    return 0;
}

/* Engine's JC11/JC11S internal capture is four contiguous stereo inputs in the
 * eight-channel interleaved stream: channel N uses pair N-1. */
static inline unsigned dvs_rt_capture_pair_for_deck(unsigned deck) {
    return deck >= 1u && deck <= 4u ? deck - 1u : 0u;
}

/* Engine routing from the read-only 5.4 RE library: JC11/JC11S expose four
 * contiguous logical stereo inputs (Deck N -> pair N-1). The other listed
 * all-in-one profiles construct one stereo input path; Engine presents it to
 * the first logical mixer channel, so only Deck 1 can bind pair 0 there.
 * Relevant constructors: FUN_01667084 (JC11), FUN_016694c0 (JP11/Prime Go),
 * FUN_016707f8/FUN_01670d58 (NH08/NH08S), and FUN_01806f6c (JP24/RMZ2).
 * ALSACombinedDevice::start/allocateBuffers FUN_0178457c is the shared
 * deinterleave path; its 0x01785728 four-input branch is only the PRIME 4 path. */
static inline unsigned dvs_rt_capture_pair_for_board(const char *board_code, unsigned deck) {
    if (!board_code || deck < 1u || deck > 4u) return DVS_RT_PAIR_INVALID;
    if (dvs_rt_ascii_eq_ci(board_code, "JC11") || dvs_rt_ascii_eq_ci(board_code, "JC11S"))
        return deck - 1u;
    if (dvs_rt_board_mode(board_code) != DVS_BOARD_NONE && deck == 1u)
        return 0u;
    return DVS_RT_PAIR_INVALID;
}

static inline int dvs_rt_is_prime4_capture_name(const char *board_code, const char *name) {
    if (!board_code || !name) return 0;
    if (!(dvs_rt_ascii_eq_ci(board_code, "JC11") || dvs_rt_ascii_eq_ci(board_code, "JC11S"))) return 0;
    return dvs_rt_ascii_eq_ci(name, "hw:0") || dvs_rt_ascii_eq_ci(name, "plughw:0") ||
           dvs_rt_ascii_eq_ci(name, "hw:0,0") || dvs_rt_ascii_eq_ci(name, "plughw:0,0") ||
           dvs_rt_ascii_eq_ci(name, "hw:PRIME 4 Audio") ||
           dvs_rt_ascii_eq_ci(name, "plughw:PRIME 4 Audio");
}

/* Deck -> capture channel routing (#333). A route names the two physical
 * capture channels (0-based) that carry a deck's timecode. The default route
 * is the contiguous pair Deck N -> channels 2N-2, 2N-1. */
static inline uint32_t dvs_rt_route_encode(unsigned left, unsigned right) {
    if (left >= DVS_RT_MAX_CHANNELS || right >= DVS_RT_MAX_CHANNELS || left == right) return 0u;
    return (uint32_t)(left + 1u) | ((uint32_t)(right + 1u) << 8);
}

/* Resolve a published route word for deck index 0..3 into channels. */
static inline void dvs_rt_route_channels(uint32_t route, unsigned deck_index,
                                         unsigned *left, unsigned *right) {
    unsigned l = route & 0xffu, r = (route >> 8) & 0xffu;
    if (l >= 1u && l <= DVS_RT_MAX_CHANNELS && r >= 1u && r <= DVS_RT_MAX_CHANNELS && l != r) {
        *left = l - 1u;
        *right = r - 1u;
    } else {
        *left = deck_index * 2u;
        *right = deck_index * 2u + 1u;
    }
}

/* Only the four-input PRIME 4 / PRIME 4+ capture can be re-routed; every other
 * board keeps its fixed single stereo input. */
static inline int dvs_rt_board_allows_route(const char *board_code) {
    return dvs_rt_ascii_eq_ci(board_code, "JC11") || dvs_rt_ascii_eq_ci(board_code, "JC11S");
}

/* Parse one line of /data/enginex/dvs-channel-map: "deckN=L,R" with N 1..4 and
 * L, R the 1-based capture channels 1..8 (L != R). Blank lines and '#'
 * comments return 0. Returns 1 and fills 1-based deck and 0-based channels. */
static inline int dvs_rt_parse_channel_map_line(const char *line, unsigned *deck,
                                                unsigned *left, unsigned *right) {
    if (!line || !deck || !left || !right) return 0;
    while (*line == ' ' || *line == '\t') line++;
    if (!((line[0] == 'd' || line[0] == 'D') && (line[1] == 'e' || line[1] == 'E') &&
          (line[2] == 'c' || line[2] == 'C') && (line[3] == 'k' || line[3] == 'K')))
        return 0;
    line += 4;
    if (*line < '1' || *line > '4') return 0;
    unsigned d = (unsigned)(*line++ - '0');
    while (*line == ' ' || *line == '\t') line++;
    if (*line++ != '=') return 0;
    while (*line == ' ' || *line == '\t') line++;
    if (*line < '1' || *line > '8') return 0;
    unsigned l = (unsigned)(*line++ - '0');
    while (*line == ' ' || *line == '\t') line++;
    if (*line++ != ',') return 0;
    while (*line == ' ' || *line == '\t') line++;
    if (*line < '1' || *line > '8') return 0;
    unsigned r = (unsigned)(*line++ - '0');
    while (*line == ' ' || *line == '\t') line++;
    if (*line && *line != '\n' && *line != '\r' && *line != '#') return 0;
    if (l == r) return 0;
    *deck = d;
    *left = l - 1u;
    *right = r - 1u;
    return 1;
}

/* Engine's mmap capture can hand the same frames to snd_pcm_mmap_begin twice:
 * when it commits fewer frames than begin offered, or calls begin again before
 * committing. The tap runs at begin (it must mute before Engine reads), so
 * without this cursor the decoder received those frames a second time, already
 * muted to zero, and the timeline repeated (#333 lock loss hypothesis). The
 * cursor remembers the begin window that was tapped and not yet committed.
 * Audio-thread only; plain fields, no atomics needed. */
struct dvs_rt_mmap_cursor {
    uintptr_t pcm;
    unsigned long offset;   /* ring offset of the first tapped, uncommitted frame */
    unsigned long frames;   /* tapped frames not yet committed */
};

/* Returns how many leading frames of the begin window were already tapped. */
static inline unsigned long dvs_rt_mmap_begin_skip(struct dvs_rt_mmap_cursor *c, uintptr_t pcm,
                                                   unsigned long offset, unsigned long frames) {
    if (!c) return 0u;
    unsigned long skip = 0u;
    if (c->pcm == pcm && c->frames && c->offset == offset)
        skip = c->frames < frames ? c->frames : frames;
    c->pcm = pcm;
    c->offset = offset;
    c->frames = frames > skip ? frames : skip;
    return skip;
}

static inline void dvs_rt_mmap_commit(struct dvs_rt_mmap_cursor *c, uintptr_t pcm,
                                      unsigned long offset, unsigned long committed) {
    if (!c || c->pcm != pcm) return;
    if (offset != c->offset || committed >= c->frames) {
        c->frames = 0u;
        c->offset = 0u;
        return;
    }
    c->offset = offset + committed;
    c->frames -= committed;
}

static inline void dvs_rt_mmap_forget(struct dvs_rt_mmap_cursor *c) {
    if (!c) return;
    c->pcm = 0u;
    c->offset = 0u;
    c->frames = 0u;
}

static inline int16_t dvs_rt_extract_sample(const uint8_t *p, int format, int packed_aux_mic) {
    if (format == DVS_ALSA_FMT_S16_LE) {
        uint16_t u = (uint16_t)p[0] | ((uint16_t)p[1] << 8);
        return (int16_t)u;
    }
    if (format == DVS_ALSA_FMT_S32_LE) {
        /* Both standard S32_LE (left-aligned) and JP21 packed AUX<<16|MIC
         * store the 16-bit audio sample in the upper 16 bits. */
        (void)packed_aux_mic;
        uint32_t u = (uint32_t)p[0] | ((uint32_t)p[1] << 8) |
                     ((uint32_t)p[2] << 16) | ((uint32_t)p[3] << 24);
        return (int16_t)(u >> 16);
    }
    if (format == DVS_ALSA_FMT_S24_LE) {
        uint32_t u = (uint32_t)p[0] | ((uint32_t)p[1] << 8) | ((uint32_t)p[2] << 16);
        return (int16_t)(u >> 8);
    }
    if (format == DVS_ALSA_FMT_S24_3LE) {
        uint32_t u = (uint32_t)p[0] | ((uint32_t)p[1] << 8) | ((uint32_t)p[2] << 16);
        return (int16_t)(u >> 8);
    }
    if (format == DVS_ALSA_FMT_FLOAT_LE) {
        union { uint32_t u; float f; } cv;
        cv.u = (uint32_t)p[0] | ((uint32_t)p[1] << 8) |
               ((uint32_t)p[2] << 16) | ((uint32_t)p[3] << 24);
        float v = cv.f * 32767.0f;
        if (v > 32767.0f) v = 32767.0f;
        if (v < -32768.0f) v = -32768.0f;
        return (int16_t)v;
    }
    return 0;
}

static inline unsigned dvs_rt_sample_bytes(int format) {
    switch (format) {
    case DVS_ALSA_FMT_S16_LE:   return 2u;
    case DVS_ALSA_FMT_S24_3LE:  return 3u;
    case DVS_ALSA_FMT_S24_LE:
    case DVS_ALSA_FMT_S32_LE:
    case DVS_ALSA_FMT_FLOAT_LE: return 4u;
    default:                    return 0u;
    }
}

static inline uint16_t dvs_rt_abs_sample(int16_t v) {
    int32_t x = v;
    if (x < 0) x = -x;
    return (uint16_t)(x > 65535 ? 65535 : x);
}

/* Push stereo frames into the SPSC ring and mute the timecode input in place.
 * Stream d of each slot carries deck d+1's routed channels (ring->route).
 * Returns 1 if DVS is active (and muted the capture buffer), 0 if DVS is off.
 * STRICT RT: no allocations, locks, waits, I/O, or libc calls. */
static inline int dvs_rt_capture_tap_and_mute(struct dvs_rt_ring *ring,
                                              void *buffer,
                                              uint32_t frames,
                                              int format,
                                              unsigned channels,
                                              unsigned frame_bytes,
                                              unsigned rate) {
    if (!ring || !buffer || !frames) return 0;
    uint32_t active = __atomic_load_n(&ring->active_mask, __ATOMIC_ACQUIRE);
    if (!active) return 0;

    unsigned bps = dvs_rt_sample_bytes(format);
    int packed = __atomic_load_n(&ring->packed_aux_mic, __ATOMIC_RELAXED);
    unsigned ch_l[4], ch_r[4];
    for (unsigned d = 0u; d < 4u; d++)
        dvs_rt_route_channels(__atomic_load_n(&ring->route[d], __ATOMIC_ACQUIRE), d, &ch_l[d], &ch_r[d]);
    unsigned nch = channels < DVS_RT_MAX_CHANNELS ? channels : DVS_RT_MAX_CHANNELS;

    if (bps > 0u && channels >= 2u && frame_bytes >= bps * channels) {
        if (rate) __atomic_store_n(&ring->sample_rate, rate, __ATOMIC_RELAXED);
        const uint8_t *src = (const uint8_t *)buffer;
        uint32_t done = 0u;
        while (done < frames) {
            uint32_t chunk = frames - done;
            if (chunk > DVS_RT_MAX_FRAMES) chunk = DVS_RT_MAX_FRAMES;

            uint32_t head = __atomic_load_n(&ring->head, __ATOMIC_RELAXED);
            uint32_t tail = __atomic_load_n(&ring->tail, __ATOMIC_ACQUIRE);
            if ((uint32_t)(head - tail) < DVS_RT_SLOTS) {
                struct dvs_rt_slot *slot = &ring->slots[head & (DVS_RT_SLOTS - 1u)];
                slot->frames = chunk;
                slot->rate = rate;
                for (unsigned p = 0u; p < 4u; p++) slot->pair_peak[p] = 0u;
                for (unsigned c = 0u; c < DVS_RT_MAX_CHANNELS; c++) slot->chan_peak[c] = 0u;
                for (uint32_t i = 0u; i < chunk; i++) {
                    const uint8_t *fp = src + (size_t)(done + i) * frame_bytes;
                    for (unsigned c = 0u; c < nch; c++) {
                        uint16_t pk = dvs_rt_abs_sample(dvs_rt_extract_sample(fp + (size_t)c * bps, format, packed));
                        if (pk > slot->chan_peak[c]) slot->chan_peak[c] = pk;
                    }
                    for (unsigned d = 0u; d < 4u; d++) {
                        int16_t l = 0, r = 0;
                        if (ch_l[d] < channels && ch_r[d] < channels) {
                            l = dvs_rt_extract_sample(fp + (size_t)ch_l[d] * bps, format, packed);
                            r = dvs_rt_extract_sample(fp + (size_t)ch_r[d] * bps, format, packed);
                        }
                        slot->pcm[d][i * 2u + 0u] = l;
                        slot->pcm[d][i * 2u + 1u] = r;
                    }
                }
                unsigned pair_count = nch / 2u;
                for (unsigned p = 0u; p < pair_count && p < 4u; p++) {
                    uint16_t a = slot->chan_peak[p * 2u], b = slot->chan_peak[p * 2u + 1u];
                    slot->pair_peak[p] = a > b ? a : b;
                }
                __atomic_store_n(&ring->head, head + 1u, __ATOMIC_RELEASE);
            } else {
                __atomic_fetch_add(&ring->dropped, 1u, __ATOMIC_RELAXED);
            }
            done += chunk;
        }
    }

    /* Mute timecode in place before Engine reads the buffer (explicit volatile
     * stores avoid plt-bound memset on the RT audio thread). */
    uint32_t zeroed = 0u;
    if (packed && format == DVS_ALSA_FMT_S32_LE && channels == 2u && frame_bytes == 8u &&
        (((uintptr_t)buffer) & 3u) == 0u) {
        volatile uint32_t *w = (volatile uint32_t *)buffer;
        uint32_t total_words = frames * 2u;
        for (uint32_t i = 0u; i < total_words; i++) {
            w[i] = w[i] & 0x0000FFFFu; /* silence upper-16b AUX, preserve lower-16b MIC */
        }
        zeroed = active & 1u;
    } else if (frame_bytes > 0u && bps > 0u && frame_bytes >= bps * channels) {
        volatile uint8_t *b = (volatile uint8_t *)buffer;
        for (uint32_t i = 0u; i < frames; i++) {
            volatile uint8_t *fp = b + (size_t)i * frame_bytes;
            for (unsigned d = 0u; d < 4u; d++) {
                if ((active & (UINT32_C(1) << d)) == 0u) continue;
                if (ch_l[d] >= channels || ch_r[d] >= channels) continue;
                volatile uint8_t *ch = fp + (size_t)ch_l[d] * bps;
                for (unsigned j = 0u; j < bps; j++) ch[j] = 0u;
                ch = fp + (size_t)ch_r[d] * bps;
                for (unsigned j = 0u; j < bps; j++) ch[j] = 0u;
                zeroed |= UINT32_C(1) << d;
            }
        }
    }

    return zeroed == active;
}

/* Consumer pop for the off-RT DVS decoder worker thread.
 * Returns 1 if a block was popped, 0 if the ring is empty. */
static inline int dvs_rt_pop_with_channels(struct dvs_rt_ring *ring,
                                           int16_t out_pcm[4][DVS_RT_MAX_FRAMES * 2u],
                                           uint32_t *out_frames,
                                           uint32_t *out_rate,
                                           uint16_t out_peaks[4],
                                           uint16_t out_chan_peaks[DVS_RT_MAX_CHANNELS]) {
    if (!ring || !out_pcm || !out_frames) return 0;
    uint32_t tail = __atomic_load_n(&ring->tail, __ATOMIC_RELAXED);
    uint32_t head = __atomic_load_n(&ring->head, __ATOMIC_ACQUIRE);
    if (tail == head) return 0;

    const struct dvs_rt_slot *slot = &ring->slots[tail & (DVS_RT_SLOTS - 1u)];
    uint32_t nf = slot->frames;
    if (nf > DVS_RT_MAX_FRAMES) nf = DVS_RT_MAX_FRAMES;
    for (unsigned p = 0u; p < 4u; p++) {
        for (uint32_t i = 0u; i < nf * 2u; i++) {
            out_pcm[p][i] = slot->pcm[p][i];
        }
    }
    *out_frames = nf;
    if (out_rate) *out_rate = slot->rate;
    if (out_peaks) {
        for (unsigned p = 0u; p < 4u; p++) out_peaks[p] = slot->pair_peak[p];
    }
    if (out_chan_peaks) {
        for (unsigned c = 0u; c < DVS_RT_MAX_CHANNELS; c++) out_chan_peaks[c] = slot->chan_peak[c];
    }
    __atomic_store_n(&ring->tail, tail + 1u, __ATOMIC_RELEASE);
    return 1;
}

static inline int dvs_rt_pop_with_streams(struct dvs_rt_ring *ring,
                                        int16_t out_pcm[4][DVS_RT_MAX_FRAMES * 2u],
                                        uint32_t *out_frames,
                                        uint32_t *out_rate,
                                        uint16_t out_peaks[4]) {
    return dvs_rt_pop_with_channels(ring, out_pcm, out_frames, out_rate, out_peaks, NULL);
}

static inline int dvs_rt_pop(struct dvs_rt_ring *ring,
                             int16_t *out_pcm,
                             uint32_t *out_frames,
                             uint32_t *out_rate) {
    int16_t streams[4][DVS_RT_MAX_FRAMES * 2u];
    int rc = dvs_rt_pop_with_streams(ring, streams, out_frames, out_rate, NULL);
    if (rc && out_pcm) {
        for (uint32_t i = 0u; i < *out_frames * 2u; i++) out_pcm[i] = streams[0][i];
    }
    return rc;
}


/* Wire header for streaming captured stereo frames from libengine-ui-hook.so's
 * off-RT feeder thread to the standalone GPL-3.0 enginex-dvsd process (#333). */
/* "DVS2": adds per-channel peaks, per-deck routes and ring counters (#333). The
 * hook and enginex-dvsd ship in the same image; a reader drops other magics. */
#define DVS_IPC_MAGIC              UINT32_C(0x44565332) /* "DVS2" */
#define DVS_IPC_FLAG_CAPTURE_BOUND UINT16_C(1)
#define DVS_IPC_SOCK_PATH          "/run/enginex-dvs.sock"
#define DVS_IPC_MAX_FRAMES         512u

struct dvs_ipc_hdr {
    uint32_t magic;
    uint32_t rate;
    uint16_t frames;
    uint16_t flags;
    uint8_t  modes[4];
    uint16_t pair_peak[4];
    uint16_t chan_peak[DVS_RT_MAX_CHANNELS];
    uint8_t  route_left[4];   /* 1-based capture channel per deck, 0 = unknown */
    uint8_t  route_right[4];
    uint32_t dropped;         /* ring overruns since the hook loaded */
    uint32_t dup_frames;      /* mmap frames skipped as already tapped */
};

#endif /* ENGINEX_DVS_RT_H */
