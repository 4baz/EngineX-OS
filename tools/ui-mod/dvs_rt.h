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
 *    eight-channel S32_LE; CH1..CH4 are contiguous stereo pairs 0..3. Other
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
    DVS_RT_PAIR_INVALID = 0xffu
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
};

struct dvs_rt_ring {
    struct dvs_rt_slot slots[DVS_RT_SLOTS];
    uint32_t head;         /* producer advances (release) */
    uint32_t tail;         /* consumer advances (release) */
    uint32_t dropped;      /* overrun count (relaxed) */
    uint32_t active_mask;  /* bit i = deck i+1 active (0..3); published by poller */
    uint32_t sample_rate;  /* most recent capture sample rate */
    int packed_aux_mic;    /* 1 on JP21 (upper 16b AUX | lower 16b MIC), else 0 */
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

    if (bps > 0u && channels >= 2u && frame_bytes >= bps * 2u) {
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
                unsigned pair_count = channels / 2u;
                if (pair_count > 4u) pair_count = 4u;
                for (uint32_t i = 0u; i < chunk; i++) {
                    const uint8_t *fp = src + (size_t)(done + i) * frame_bytes;
                    for (unsigned p = 0u; p < pair_count; p++) {
                        int16_t l = dvs_rt_extract_sample(fp + (size_t)(p * 2u) * bps, format, packed);
                        int16_t r = dvs_rt_extract_sample(fp + (size_t)(p * 2u + 1u) * bps, format, packed);
                        uint16_t lp = dvs_rt_abs_sample(l), rp = dvs_rt_abs_sample(r);
                        if (lp > slot->pair_peak[p]) slot->pair_peak[p] = lp;
                        if (rp > slot->pair_peak[p]) slot->pair_peak[p] = rp;
                        slot->pcm[p][i * 2u + 0u] = l;
                        slot->pcm[p][i * 2u + 1u] = r;
                    }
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
    } else if (frame_bytes > 0u) {
        volatile uint8_t *b = (volatile uint8_t *)buffer;
        unsigned pair_count = channels / 2u;
        if (pair_count > 4u) pair_count = 4u;
        for (uint32_t i = 0u; i < frames; i++) {
            volatile uint8_t *fp = b + (size_t)i * frame_bytes;
            for (unsigned p = 0u; p < pair_count; p++) {
                if ((active & (UINT32_C(1) << p)) == 0u)
                    continue;
                volatile uint8_t *ch = fp + (size_t)(p * 2u) * bps;
                for (unsigned j = 0u; j < bps; j++) ch[j] = 0u;
                ch += bps;
                for (unsigned j = 0u; j < bps; j++) ch[j] = 0u;
                zeroed |= UINT32_C(1) << p;
            }
        }
    }

    return zeroed == active;
}

/* Consumer pop for the off-RT DVS decoder worker thread.
 * Returns 1 if a block was popped, 0 if the ring is empty. */
static inline int dvs_rt_pop_with_streams(struct dvs_rt_ring *ring,
                                        int16_t out_pcm[4][DVS_RT_MAX_FRAMES * 2u],
                                        uint32_t *out_frames,
                                        uint32_t *out_rate,
                                        uint16_t out_peaks[4]) {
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
    __atomic_store_n(&ring->tail, tail + 1u, __ATOMIC_RELEASE);
    return 1;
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
#define DVS_IPC_MAGIC              UINT32_C(0x44565331) /* "DVS1" */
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
};

#endif /* ENGINEX_DVS_RT_H */
