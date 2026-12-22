/* #333: PRIME 4 DVS deck -> capture channel routing and mmap single tap, through the
 * hook's own ALSA wrappers (snd_pcm_mmap_begin / snd_pcm_mmap_commit) and
 * dvs_refresh_deck_bindings, with a fake ALSA underneath. No Engine or device.
 *
 *   gcc -std=gnu11 -O2 -Wall -Wextra -Itools/ui-mod tools/ui-mod/test_dvs_route.c \
 *       -ldl -lpthread -lm -o test-dvs-route && ./test-dvs-route
 *   Also armhf: arm-linux-gnueabihf-gcc -mthumb -march=armv7-a -mfpu=neon -mfloat-abi=hard.
 *
 * Proves:
 *  1. Every capture channel reports its own peak (a turntable whose left and
 *     right land in different stereo pairs is visible).
 *  2. /data/enginex/dvs-channel-map "deck4=5,6" on JC11 feeds Deck 4's decoder
 *     from capture channels 5,6 and mutes exactly those channels; channels it
 *     does not name keep their audio. Invalid lines and other boards keep the
 *     contiguous default, and a route past the opened channels is refused.
 *  3. Engine's mmap capture offering the same frames to two snd_pcm_mmap_begin
 *     calls (commit of fewer frames than begin offered) reaches the decoder once:
 *     no repeated timeline and no muted zeros (fails on the r2 hook, which fed
 *     1024 frames with 256 zeros for 768 captured).
 *
 * SPDX-License-Identifier: GPL-3.0-or-later WITH EngineX-exception (see LICENSE-EXCEPTION)
 */
#define _GNU_SOURCE
#define ENGINE_UI_HOOK_TEST
int hook_test_engine = 1;
#include "engine_ui_hook.c"

#include <assert.h>

enum { CH = 8, RING_FRAMES = 1024 };
static int32_t fake_hw[RING_FRAMES * CH];
static struct alsa_channel_area fake_areas[CH];
static unsigned long fake_appl;  /* frames Engine committed so far */
static unsigned long fake_offer; /* frames the next begin offers */
static int fake_pcm;

static int fake_mmap_begin(void *pcm, const void *areas, unsigned long *offset, unsigned long *frames) {
    (void)pcm;
    for (unsigned c = 0; c < CH; c++) {
        fake_areas[c].addr = fake_hw;
        fake_areas[c].first = c * 32u;
        fake_areas[c].step = CH * 32u;
    }
    *(const struct alsa_channel_area **)(uintptr_t)areas = fake_areas;
    *offset = fake_appl % RING_FRAMES;
    unsigned long room = RING_FRAMES - *offset;
    *frames = fake_offer < room ? fake_offer : room;
    return 0;
}

static long fake_mmap_commit(void *pcm, unsigned long offset, unsigned long frames) {
    (void)pcm;
    assert(offset == fake_appl % RING_FRAMES);
    fake_appl += frames;
    return (long)frames;
}

static void write_file(const char *path, const char *text) {
    FILE *f = fopen(path, "w");
    assert(f && fputs(text, f) >= 0 && fclose(f) == 0);
}

/* Channel c of frame i carries (c + 1) * 0x800 + i in its upper 16 bits. */
static int32_t marker(unsigned frame, unsigned channel) {
    return (int32_t)((uint32_t)(((channel + 1u) * 0x0800u + frame) & 0x7fffu) << 16);
}

static void fill_hw(void) {
    for (unsigned i = 0; i < RING_FRAMES; i++)
        for (unsigned c = 0; c < CH; c++) fake_hw[i * CH + c] = marker(i, c);
}

static void drain(void) {
    static int16_t s[4][DVS_RT_MAX_FRAMES * 2u];
    uint32_t nf, r;
    while (dvs_rt_pop_with_streams(&dvs_ring, s, &nf, &r, NULL)) {}
}

static void bind_jc11(const char *dir, const char *map_text, int deck4_mode) {
    char product[256], map[256];
    snprintf(product, sizeof product, "%s/product-code", dir);
    snprintf(map, sizeof map, "%s/dvs-channel-map", dir);
    write_file(product, "JC11\n");
    if (map_text) write_file(map, map_text);
    else unlink(map);
    product_code_path = strdup(product);
    dvs_channel_map_path = strdup(map);
    memset(dvs_requested_modes, 0, sizeof dvs_requested_modes);
    dvs_requested_modes[3] = deck4_mode;
    dvs_refresh_deck_bindings("JC11", 4u);
    dvs_pcm_record_capture(&fake_pcm, "hw:0", 48000u, CH, DVS_ALSA_FMT_S32_LE, 32u, 3, 0);
    assert(__atomic_load_n(&dvs_capture_pcm, __ATOMIC_ACQUIRE) == (uintptr_t)&fake_pcm);
}

static void test_channel_peaks_and_route(const char *dir) {
    bind_jc11(dir, "# PRIME 4 field mapping\ndeck4 = 5, 6\n", 3);
    uint32_t route = __atomic_load_n(&dvs_ring.route[3], __ATOMIC_ACQUIRE);
    unsigned l = 9, r = 9;
    dvs_rt_route_channels(route, 3, &l, &r);
    assert(l == 4u && r == 5u);
    assert(dvs_ring.active_mask == 0x8u);
    assert(dvs_required_capture_channels() == 6u);

    drain();
    fill_hw();
    int32_t block[64 * CH];
    for (unsigned i = 0; i < 64; i++)
        for (unsigned c = 0; c < CH; c++) block[i * CH + c] = marker(i, c);
    assert(dvs_rt_capture_tap_and_mute(&dvs_ring, block, 64, DVS_ALSA_FMT_S32_LE, CH, CH * 4u, 48000u) == 1);
    static int16_t s[4][DVS_RT_MAX_FRAMES * 2u];
    uint32_t nf = 0, rate = 0;
    uint16_t pairs[4], chans[DVS_RT_MAX_CHANNELS];
    assert(dvs_rt_pop_with_channels(&dvs_ring, s, &nf, &rate, pairs, chans) == 1 && nf == 64u);
    for (unsigned i = 0; i < 64; i++) {
        assert(s[3][i * 2] == (int16_t)(marker(i, 4) >> 16));
        assert(s[3][i * 2 + 1] == (int16_t)(marker(i, 5) >> 16));
        for (unsigned c = 0; c < CH; c++) {
            if (c == 4u || c == 5u) assert(block[i * CH + c] == 0);
            else assert(block[i * CH + c] == marker(i, c)); /* only the routed input is muted */
        }
    }
    for (unsigned c = 0; c < CH; c++) assert(chans[c] == (uint16_t)((c + 1u) * 0x0800u + 63u));
    for (unsigned p = 0; p < 4; p++) assert(pairs[p] == chans[p * 2u + 1u]);

    /* Invalid lines keep the contiguous default. */
    bind_jc11(dir, "deck4=6,6\ndeck4=9,1\ndeck5=1,2\ndeck4=1,2 extra\n", 3);
    assert(__atomic_load_n(&dvs_ring.route[3], __ATOMIC_ACQUIRE) == 0u);
    dvs_rt_route_channels(0u, 3, &l, &r);
    assert(l == 6u && r == 7u);

    /* A route past the channels Engine opened is refused, like a missing pair. */
    write_file(dvs_channel_map_path, "deck2=7,8\n");
    memset(dvs_requested_modes, 0, sizeof dvs_requested_modes);
    dvs_requested_modes[1] = 2;
    dvs_refresh_deck_bindings("JC11", 2u);
    assert(dvs_deck_modes[1] == 0 && strstr(dvs_deck_refusal[1], "channels7,8-unavailable"));
    dvs_refresh_deck_bindings("JC11", 4u);
    assert(dvs_deck_modes[1] == 2 && !dvs_deck_refusal[1][0]);

    /* Boards with one stereo input ignore the file. */
    write_file(dvs_channel_map_path, "deck1=2,1\n");
    memset(dvs_requested_modes, 0, sizeof dvs_requested_modes);
    dvs_requested_modes[0] = 2;
    dvs_refresh_deck_bindings("JC16", 1u);
    assert(__atomic_load_n(&dvs_ring.route[0], __ATOMIC_ACQUIRE) == 0u && dvs_ring.active_mask == 1u);
    unlink(dvs_channel_map_path);
}

static void test_mmap_single_tap(const char *dir) {
    bind_jc11(dir, NULL, 3); /* Deck 4 on its default channels 7,8 */
    alsa_mmap_begin_cache = (void *)fake_mmap_begin;
    alsa_mmap_commit_cache = (void *)fake_mmap_commit;
    fill_hw();
    drain();
    uint32_t dup_before = __atomic_load_n(&dvs_ring.dup_frames, __ATOMIC_RELAXED);
    fake_appl = 0;

    /* Engine pattern: begin offers 512, commits 256, begins again at 256. */
    const void *areas = NULL;
    unsigned long off = 0, frames = 0;
    fake_offer = 512;
    assert(snd_pcm_mmap_begin(&fake_pcm, &areas, &off, &frames) == 0 && off == 0 && frames == 512);
    assert(snd_pcm_mmap_commit(&fake_pcm, off, 256) == 256);
    assert(snd_pcm_mmap_begin(&fake_pcm, &areas, &off, &frames) == 0 && off == 256 && frames == 512);
    assert(snd_pcm_mmap_commit(&fake_pcm, off, 512) == 512);
    /* A begin that re-offers a window nothing has committed yet taps nothing new. */
    assert(snd_pcm_mmap_begin(&fake_pcm, &areas, &off, &frames) == 0 && off == 768 && frames == 256);
    assert(snd_pcm_mmap_begin(&fake_pcm, &areas, &off, &frames) == 0 && off == 768 && frames == 256);
    assert(snd_pcm_mmap_commit(&fake_pcm, off, 256) == 256);

    static int16_t s[4][DVS_RT_MAX_FRAMES * 2u];
    uint32_t nf = 0, rate = 0;
    unsigned got = 0;
    while (dvs_rt_pop_with_streams(&dvs_ring, s, &nf, &rate, NULL)) {
        for (uint32_t i = 0; i < nf; i++, got++) {
            assert(got < RING_FRAMES);
            /* The decoder sees every captured frame once, in order, never a muted zero. */
            assert(s[3][i * 2] == (int16_t)(marker(got, 6) >> 16));
            assert(s[3][i * 2 + 1] == (int16_t)(marker(got, 7) >> 16));
        }
    }
    assert(got == RING_FRAMES);
    assert(__atomic_load_n(&dvs_ring.dup_frames, __ATOMIC_RELAXED) - dup_before == 256u + 256u);
    for (unsigned i = 0; i < RING_FRAMES; i++) {
        assert(fake_hw[i * CH + 6] == 0 && fake_hw[i * CH + 7] == 0);  /* Deck 4 timecode muted */
        assert(fake_hw[i * CH + 4] == marker(i, 4));                    /* CH3 audio untouched */
    }

    /* A new capture epoch (Engine reopened the device) forgets the cursor. */
    fill_hw();
    fake_appl = 0;
    fake_offer = 128;
    assert(snd_pcm_mmap_begin(&fake_pcm, &areas, &off, &frames) == 0 && off == 0);
    __atomic_add_fetch(&dvs_capture_epoch, 1u, __ATOMIC_RELEASE);
    drain();
    uint32_t dup_reset = __atomic_load_n(&dvs_ring.dup_frames, __ATOMIC_RELAXED);
    assert(snd_pcm_mmap_begin(&fake_pcm, &areas, &off, &frames) == 0 && off == 0 && frames == 128);
    assert(dvs_rt_pop_with_streams(&dvs_ring, s, &nf, &rate, NULL) == 1 && nf == 128u);
    assert(__atomic_load_n(&dvs_ring.dup_frames, __ATOMIC_RELAXED) == dup_reset);
}

static void test_cursor_unit(void) {
    struct dvs_rt_mmap_cursor c = {0};
    assert(dvs_rt_mmap_begin_skip(&c, 1, 0, 512) == 0);
    dvs_rt_mmap_commit(&c, 1, 0, 512);
    assert(c.frames == 0);
    assert(dvs_rt_mmap_begin_skip(&c, 1, 512, 300) == 0);
    dvs_rt_mmap_commit(&c, 1, 512, 100);
    assert(dvs_rt_mmap_begin_skip(&c, 1, 612, 400) == 200);
    dvs_rt_mmap_commit(&c, 1, 999, 10); /* commit at an unexpected offset: start over */
    assert(dvs_rt_mmap_begin_skip(&c, 1, 612, 400) == 0);
    assert(dvs_rt_mmap_begin_skip(&c, 2, 612, 400) == 0); /* another device never skips */
}

int main(void) {
    char dir[] = "/tmp/test-dvs-route-XXXXXX";
    assert(mkdtemp(dir));
    char hf[300];
    snprintf(hf, sizeof hf, "%s/hook-disable.conf", dir);
    hf_path = strdup(hf);
    hf_reload();
    test_cursor_unit();
    test_channel_peaks_and_route(dir);
    test_mmap_single_tap(dir);
    char cmd[400];
    snprintf(cmd, sizeof cmd, "rm -rf -- '%s'", dir);
    assert(system(cmd) == 0);
    printf("PASS: test_dvs_route (per-channel peaks, JC11 channel map, mmap single tap)\n");
    return 0;
}
