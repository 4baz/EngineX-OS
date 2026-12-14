/* Track Gain on Load (HF_TRACK_GAIN): the pure logic of trackgain.h, the hook's poll and register code with a
 * fake fader, the settings line, and (armhf) the BL stub itself. With the path of an Engine as argument (the SC LIVE 4's,
 * Build ID 1e672e73..., or the Gen-1 5.4.0's, cc223c87...; the build is picked by the Build ID in the file) it also
 * checks the build table's offsets and guard bytes against the real binary. Run it once per Engine.
 *
 *   native (aarch64 / x86):
 *     gcc -std=gnu11 -O2 -Wall -Wextra -Werror -fsanitize=address,undefined tools/ui-mod/test_trackgain.c -ldl -lpthread -lm -o test_trackgain
 *     ./test_trackgain
 *   armhf (on the build host; elsewhere run with qemu-arm -L /usr/arm-linux-gnueabihf):
 *     arm-linux-gnueabihf-gcc -std=gnu11 -O2 -Wall -Wextra -Werror tools/ui-mod/test_trackgain.c -ldl -lpthread -lm -o test_trackgain_arm
 *     ./test_trackgain_arm [path to the 5.4.0 SC LIVE 4 Engine, sha256 3e6342d9..., or to the Gen-1 5.4.0 Engine, sha256 a7f9b5ce...]
 */
#define _GNU_SOURCE
#define ENGINE_UI_HOOK_TEST
int hook_test_engine = 1;
#define SC_TG_APPLIED_PATH "/tmp/test-trackgain-applied"
#include "engine_ui_hook.c"
#include <assert.h>
#include <math.h>
#include <stdio.h>
#include <stdlib.h>

/* The same cases as TestTrackGainDB in pkg/analyzer/trackgain_test.go. */
static void test_gain_cases(void) {
    struct { int level; float lufs, peak; int known; int ok; float want; } c[] = {
        {0, -14, -6, 1, 1, 5}, {0, -14, -0.5f, 1, 1, 5}, {0, -20, -3, 1, 1, 9.1f}, {0, -6, 0, 1, 1, -3},
        {-6, -14, -6, 1, 1, -1}, {-3, -14, -6, 1, 1, 2}, {0, -25, 0, 0, 1, 6}, {0, -12, 0, 0, 1, 3},
        {0, 20, 0, 1, 1, -24},
        {SC_TG_OFF, -14, -6, 1, 0, 0},
    };
    for (unsigned i = 0; i < sizeof c / sizeof *c; i++) {
        struct sc_tg_record r = {.flags = SC_TG_VALID | (c[i].known ? SC_TG_PEAK_KNOWN : 0), .lufs = c[i].lufs, .peak_db = c[i].peak};
        float db = 99;
        int ok = sc_tg_gain_db(&r, c[i].level, 6.1f, &db);
        assert(ok == c[i].ok);
        if (ok) assert(fabsf(db - c[i].want) < 1e-4f);
    }
    struct sc_tg_record r = {.flags = SC_TG_VALID, .lufs = -14};
    float db;
    assert(sc_tg_gain_db(&r, 0, 6.1f, &db));
    r.flags |= SC_TG_LINE;
    assert(!sc_tg_gain_db(&r, 0, 6.1f, &db));           /* Line/Phono: no gain */
    r.flags = 0;
    assert(!sc_tg_gain_db(&r, 0, 6.1f, &db));           /* not analysed */
    r.flags = SC_TG_VALID;
    r.lufs = NAN;
    assert(!sc_tg_gain_db(&r, 0, 6.1f, &db));
    r.lufs = -300;
    assert(!sc_tg_gain_db(&r, 0, 6.1f, &db));
    r.lufs = -14; r.flags = SC_TG_VALID | SC_TG_PEAK_KNOWN; r.peak_db = -1000;
    assert(sc_tg_gain_db(&r, 0, 6.1f, &db) && db <= SC_TG_ABS_MAX_DB);  /* a damaged peak never lifts past +36 */
    r.peak_db = NAN;
    assert(sc_tg_gain_db(&r, 0, 6.1f, &db) && db == 5.0f);              /* an unusable peak counts as unknown: +6 cap, 5 wanted */
}

/* The record the hook publishes for the deck badge: the dB it applied, with the ceiling it held to. */
static void test_applied_make(void) {
    struct sc_tg_applied a;
    struct sc_tg_record r = {.flags = SC_TG_VALID | SC_TG_PEAK_KNOWN, .channel = 3, .serial = 41, .lufs = -14, .peak_db = -6};
    sc_tg_applied_make(2, &r, 0, 6.1f, &a);
    assert(a.flags == SC_TG_AP_ACTIVE && a.channel == 3 && a.serial == 41 && a.applied_db == 5.0f && a.lufs == -14 && fabsf(a.cap_db - 12.1f) < 1e-4f);
    r.peak_db = -0.5f;                                   /* the peak ceiling holds the wish: +5 wanted, 6.6 allowed -> not limited */
    sc_tg_applied_make(0, &r, 0, 6.1f, &a);
    assert(a.flags == SC_TG_AP_ACTIVE && a.applied_db == 5.0f);
    r.lufs = -20; r.peak_db = -3;                        /* wish +11, ceiling 6.1 + 3 = 9.1: limited, the applied value is 9.1 */
    sc_tg_applied_make(0, &r, 0, 6.1f, &a);
    assert(a.flags == (SC_TG_AP_ACTIVE | SC_TG_AP_LIMITED) && fabsf(a.applied_db - 9.1f) < 1e-4f && fabsf(a.cap_db - 9.1f) < 1e-4f);
    r.lufs = 20;                                         /* the floor: -24 dB */
    sc_tg_applied_make(0, &r, 0, 6.1f, &a);
    assert(a.flags == (SC_TG_AP_ACTIVE | SC_TG_AP_LIMITED) && a.applied_db == SC_TG_MIN_DB);
    r.lufs = -14; r.flags |= SC_TG_LINE;                 /* a line: no gain, but the serial says the hook saw this post */
    sc_tg_applied_make(0, &r, 0, 6.1f, &a);
    assert(a.flags == 0 && a.serial == 41 && a.applied_db == 0);
    r.flags = 0;                                         /* not analysed */
    sc_tg_applied_make(0, &r, 0, 6.1f, &a);
    assert(a.flags == 0 && a.serial == 41);
    r.flags = SC_TG_VALID;
    sc_tg_applied_make(0, &r, SC_TG_OFF, 6.1f, &a);      /* Off */
    assert(a.flags == 0 && a.serial == 0);
    sc_tg_applied_make(1, NULL, 0, 6.1f, &a);            /* no record */
    assert(a.flags == 0 && a.serial == 0 && a.channel == 2);
    struct sc_tg_applied b = a;
    assert(sc_tg_applied_same(&a, &b));
    b.seq = 99;                                          /* the sequence is the writer's */
    assert(sc_tg_applied_same(&a, &b));
    b.applied_db = 0.1f;
    assert(!sc_tg_applied_same(&a, &b));
    /* the same dB as sc_tg_gain_db, everywhere */
    for (float lufs = -40; lufs <= 10; lufs += 0.7f)
        for (int level = -6; level <= 0; level += 3)
            for (int known = 0; known < 2; known++) {
                struct sc_tg_record q = {.flags = SC_TG_VALID | (known ? SC_TG_PEAK_KNOWN : 0), .lufs = lufs, .peak_db = -2.0f};
                float db = 0;
                int ok = sc_tg_gain_db(&q, level, 6.1f, &db);
                sc_tg_applied_make(0, &q, level, 6.1f, &a);
                assert(ok == !!(a.flags & SC_TG_AP_ACTIVE) && (!ok || a.applied_db == db));
            }
}

static void test_boards(void) {
    /* Every enabled board with its own ceiling: (PK - 1) - trim at the "0" mark, from the silk screen (5.4.0-sclive4). */
    struct { const char *code; float ceiling; } rows[] = {
        {"JP21", 6.1f}, {"JP20", 6.1f}, {"JC11S", 11.57f}, {"JP11S", 5.94f}, {"NH08S", 3.94f}, {"NH10", 3.94f},
    };
    for (unsigned i = 0; i < sizeof rows / sizeof *rows; i++) {
        const struct sc_tg_board *b = sc_tg_board_find(rows[i].code);
        assert(b && fabsf(sc_tg_board_ceiling(b) - rows[i].ceiling) < 1e-4f);
    }
    assert(sizeof sc_tg_boards / sizeof *sc_tg_boards == sizeof rows / sizeof *rows);
    /* Gen-1 (5.4.0 Engine) is OFF until somebody tries it on a deck: the rows exist, no board code finds them. */
    assert(SC_TG_GEN1_ENABLED == 0);
    assert(sizeof sc_tg_boards_gen1 / sizeof *sc_tg_boards_gen1 == 4);
    for (const char *g1[] = {"JC11", "JC16", "JP11", "NH08"}, **g = g1; g < g1 + 4; g++) {
        assert(!sc_tg_board_find(*g));
        assert(sc_tg_table_find(sc_tg_boards_gen1, 4, *g));
        assert(!sc_tg_table_find(sc_tg_boards, sizeof sc_tg_boards / sizeof *sc_tg_boards, *g));
    }
    /* The ready rows: a deduced mark at 1 o'clock never lets the ceiling above its Gen-2 sibling's (12 o'clock):
     * T[76] + trimAdjustDb - 8 with the trim curve's +1.625 dB at 1 o'clock. */
    const struct sc_tg_board *j11 = sc_tg_table_find(sc_tg_boards_gen1, 4, "JC11");
    assert(fabsf(j11->trim_zero_db - (1.625f - 6.9f - 8.0f)) < 1e-3f && fabsf(sc_tg_board_ceiling(j11) - 10.005f) < 1e-4f);
    for (const char *g1[] = {"JC16", "JP11", "NH08"}, **g = g1; g < g1 + 3; g++)
        assert(fabsf(sc_tg_table_find(sc_tg_boards_gen1, 4, *g)->trim_zero_db - (1.625f - 8.0f)) < 1e-3f);
    assert(sc_tg_board_ceiling(j11) < sc_tg_board_ceiling(sc_tg_board_find("JC11S")));
    assert(sc_tg_board_ceiling(sc_tg_table_find(sc_tg_boards_gen1, 4, "JP11")) < sc_tg_board_ceiling(sc_tg_board_find("JP11S")));
    assert(sc_tg_board_ceiling(sc_tg_table_find(sc_tg_boards_gen1, 4, "NH08")) < sc_tg_board_ceiling(sc_tg_board_find("NH08S")));
    /* Everything else is off: the AZ04 boards (no sites yet), the standalone players (no trim), look-alikes. */
    for (const char *other[] = {"JP24", "RMZ2", "JP07", "JP08", "JP13", "JP14", "JP13X", "JC20", "JS03", "JP21X", "jp21", "JP2", "", "JP21 ", "NH08SX", "NH09", "JP22", "JP23"}, **o = other; o < other + 18; o++)
        assert(!sc_tg_board_find(*o));
    assert(!sc_tg_board_find(NULL));
    /* A board with a lower ceiling caps an unknown peak lower than +6 dB and a known one by its own ceiling. */
    struct sc_tg_record r = {.flags = SC_TG_VALID, .lufs = -25};
    float db;
    assert(sc_tg_gain_db(&r, 0, 3.94f, &db) && fabsf(db - 3.94f) < 1e-5f);
    assert(sc_tg_gain_db(&r, 0, 11.57f, &db) && fabsf(db - 6.0f) < 1e-5f);   /* no peak: never above +6 */
    r.flags |= SC_TG_PEAK_KNOWN; r.peak_db = -2;
    assert(sc_tg_gain_db(&r, 0, 3.94f, &db) && fabsf(db - 5.94f) < 1e-5f);
    assert(sc_tg_gain_db(&r, 0, 11.57f, &db) && fabsf(db - 13.57f) < 1e-4f);  /* -25 LUFS wants +16, the ceiling gives 13.57 */
}

static void test_db_to_lin(void) {
    double worst = 0;
    for (float db = -48; db <= 48; db += 0.01f) {
        double want = pow(10.0, db / 20.0), got = sc_tg_db_to_lin(db);
        double e = fabs(got / want - 1);
        if (e > worst) worst = e;
    }
    assert(worst < 5e-6);
    assert(sc_tg_db_to_lin(0) == 1.0f);
    assert(fabsf(sc_tg_db_to_lin(6.0206f) - 2.0f) < 1e-4f);
    assert(fabsf(sc_tg_db_to_lin(-20) - 0.1f) < 1e-6f);
    assert(sc_tg_db_to_lin(NAN) == 1.0f && sc_tg_db_to_lin(1e9f) < 300.0f && sc_tg_db_to_lin(-1e9f) > 0.0f);
}

static void test_setting_line(void) {
    int level = 7;
    assert(!sc_tg_setting_line("auto_gain=1\n", &level) && level == 7);
    assert(sc_tg_setting_line("track_gain=0\n", &level) && level == 0);
    assert(sc_tg_setting_line("track_gain=-3\n", &level) && level == -3);
    assert(sc_tg_setting_line("track_gain=-6", &level) && level == -6);
    assert(sc_tg_setting_line("track_gain=-6\r\n", &level) && level == -6);
    for (const char *bad[] = {"track_gain=off\n", "track_gain=\n", "track_gain=-9\n", "track_gain=3\n", "track_gain=-3dB\n", "track_gain=00\n", "track_gain=-30\n"}, **b = bad; b < bad + 7; b++) {
        level = 0;
        assert(sc_tg_setting_line(*b, &level) && level == SC_TG_OFF);
    }
}

static void test_bl_target(void) {
    /* The real instruction at 0xde6a8c of the SC LIVE 4 Engine: bl 0x1cddaa8. */
    assert(sc_tg_bl_target(0xeb3bdc05u, 0xde6a8c) == 0x1cddaa8);
    /* The Gen-1 5.4.0 Engine's: bl 0x1c5002c at 0xe010dc. */
    assert(sc_tg_bl_target(0xeb393bd2u, 0xe010dc) == 0x1c5002c);
    assert(sc_tg_bl_target(0xea3bdc05u, 0xde6a8c) == 0);        /* b, not bl */
    assert(sc_tg_bl_target(0xe51b30acu, 0xde6a90) == 0);
    assert(sc_tg_bl_target(0xebfffffeu, 0x1000) == 0x1000);      /* bl . */
    assert(sc_tg_bl_target(0xebffffffu, 0x1000) == 0x1004);
}

static void test_seqlock(void) {
    static struct sc_tg_record feed[SC_TG_CHANNELS];
    struct sc_tg_record out;
    assert(!sc_tg_read(feed, 0, &out));                        /* never written */
    feed[1] = (struct sc_tg_record){.seq = 4, .flags = SC_TG_VALID, .channel = 2, .serial = 9, .lufs = -12};
    assert(sc_tg_read(feed, 1, &out) && out.lufs == -12 && out.serial == 9);
    feed[1].seq = 5;                                           /* the writer is in it */
    assert(!sc_tg_read(feed, 1, &out));
    feed[1].seq = 6; feed[1].channel = 1;                      /* a record that belongs to another channel */
    assert(!sc_tg_read(feed, 1, &out));
    assert(!sc_tg_read(feed, SC_TG_CHANNELS, &out));
}

static void test_chan_update(void) {
    struct sc_tg_chan c = {0};
    int f1, f2;
    assert(!sc_tg_chan_update(&c, NULL, 2.0f));                /* no fader yet */
    assert(!sc_tg_chan_update(&c, &f1, 1.0f));                 /* a new fader is at 1.0: nothing to write */
    assert(sc_tg_chan_update(&c, &f1, 2.0f));
    assert(!sc_tg_chan_update(&c, &f1, 2.0f));                 /* once per change */
    assert(sc_tg_chan_update(&c, &f1, 1.0f));                  /* Off: back to 1.0 */
    assert(sc_tg_chan_update(&c, &f1, 0.5f));
    assert(!sc_tg_chan_update(&c, &f2, 1.0f) && c.applied == 1.0f); /* Engine rebuilt the channel */
}

/* --- the hook's side, with a fake fader ----------------------------------------------------------------------- */
#define F_VALUE 56
#define F_EXTRA 64
#define F_TARGET 20
static struct { char b[104]; } fake_fader[SC_TG_CHANNELS];
static struct { float target; int calls; void *smoother; } smoother_log[SC_TG_CHANNELS];
static void fake_set_target(void *smoother, float target) {
    for (int i = 0; i < SC_TG_CHANNELS; i++)
        if (smoother == fake_fader[i].b + 8) { smoother_log[i].target = target; smoother_log[i].calls++; smoother_log[i].smoother = smoother; memcpy(fake_fader[i].b + F_TARGET, &target, 4); return; }
    assert(!"set_target on something that is not a fader's smoother");
}
static float fextra(int i) { float v; memcpy(&v, fake_fader[i].b + F_EXTRA, 4); return v; }
static void fset_value(int i, float v) { memcpy(fake_fader[i].b + F_VALUE, &v, 4); }
/* Engine's setPosition: stores the value and sets the target from the extra gain it reads. */
static void fknob(int i, float v) { fset_value(i, v); float e = fextra(i), t = v * e; memcpy(fake_fader[i].b + F_TARGET, &t, 4); }
static float ftarget(int i) { float t; memcpy(&t, fake_fader[i].b + F_TARGET, 4); return t; }
static struct sc_tg_record mapped[SC_TG_CHANNELS];

static uint64_t post_clock = 2000;                              /* the writer's CLOCK_MONOTONIC, after tg_epoch_ns (1000) */
static void publish(unsigned ch, unsigned flags, float lufs, float peak) {
    struct sc_tg_record *r = &mapped[ch];
    uint32_t seq = r->seq + 1;
    __atomic_store_n(&r->seq, seq | 1u, __ATOMIC_RELEASE);
    r->flags = flags; r->channel = ch + 1; r->serial++; r->lufs = lufs; r->peak_db = peak; r->posted_ns = ++post_clock;
    __atomic_store_n(&r->seq, (seq | 1u) + 1, __ATOMIC_RELEASE);
}

/* One record of the applied-gain file, as the console reads it: whole (even sequence), or 0. */
static int rd_applied(unsigned ch, struct sc_tg_applied *o) {
    int fd = open(SC_TG_APPLIED_PATH, O_RDONLY);
    if (fd < 0) return 0;
    ssize_t n = pread(fd, o, sizeof *o, (off_t)ch * SC_TG_RECORD_SIZE);
    close(fd);
    return n == (ssize_t)sizeof *o && o->seq && !(o->seq & 1u) && o->channel == ch + 1;
}

static void settings(const char *text) {
    static char path[] = "/tmp/trackgain-XXXXXX";
    static int made;
    if (!made) { int fd = mkstemp(path); assert(fd >= 0); close(fd); made = 1; }
    FILE *f = fopen(path, "w");
    assert(f);
    fputs(text, f);
    fclose(f);
    four_deck_settings = path;
    lim_poll_once();
}

static void test_hook_side(void) {
    memset(&tg, 0, sizeof tg);
    memset(tg_fader, 0, sizeof tg_fader);
    memset(tg_chan, 0, sizeof tg_chan);
    tg_feed = mapped;
    tg_epoch_ns = 1000;
    tg.installed = 1;
    tg.fader_vtable = 0x1234500;
    tg.mcc_index = 0xe8; tg.trim_fader = 0x50; tg.fader_smoother = 8; tg.fader_value = F_VALUE; tg.fader_extra = F_EXTRA; tg.fader_target = F_TARGET;
    tg.set_target = fake_set_target;
    tg.ceiling_db = 6.1f;
    for (int i = 0; i < SC_TG_CHANNELS; i++) {
        float one = 1.0f;
        memcpy(fake_fader[i].b + F_EXTRA, &one, 4);
        *(uintptr_t *)fake_fader[i].b = tg.fader_vtable;
        fknob(i, 0.5f);
    }

    /* register: right object, wrong vtable, bad index, null. */
    char mcc[0x100] = {0}, trim[0x60] = {0};
    *(uint32_t *)(mcc + 0xe8) = 1;
    *(void **)(trim + 0x50) = fake_fader[1].b;
    track_gain_register(trim, mcc);
    assert(tg_fader[1] == fake_fader[1].b && !tg_fader[0]);
    *(uint32_t *)(mcc + 0xe8) = 0;
    *(void **)(trim + 0x50) = fake_fader[0].b;
    *(uintptr_t *)fake_fader[0].b = 0xdead;                     /* not a Fader<TrimCurveProvider> */
    track_gain_register(trim, mcc);
    assert(!tg_fader[0]);
    *(uintptr_t *)fake_fader[0].b = tg.fader_vtable;
    *(uint32_t *)(mcc + 0xe8) = 4;                              /* channel 5 does not exist */
    track_gain_register(trim, mcc);
    assert(!tg_fader[0] && !tg_fader[2] && !tg_fader[3]);
    track_gain_register(NULL, mcc);
    track_gain_register(trim, NULL);
    *(uint32_t *)(mcc + 0xe8) = 0;
    track_gain_register(trim, mcc);
    assert(tg_fader[0] == fake_fader[0].b);

    /* Off (the default): nothing is written to any channel. */
    settings("master_limiter=1\n");
    assert(tg_level == SC_TG_OFF && smoother_log[0].calls == 0 && fextra(0) == 1.0f);
    assert(track_gain_wake_ms() == 0);

    /* On at 0 dB, no record yet: still 1.0. */
    settings("track_gain=0\n");
    assert(tg_level == 0 && track_gain_wake_ms() == 250);
    assert(smoother_log[0].calls == 0);
    unlink(SC_TG_APPLIED_PATH);
    track_gain_poll();
    assert(access(SC_TG_APPLIED_PATH, F_OK) != 0);              /* nothing applied, nothing published: no file yet */

    /* A feed that outlives Engine: records posted before this process started (posted_ns before the epoch, or none)
     * are a past session's tracks. They must not reach the faders, nor the badge, until stream-sync posts again. */
    for (int i = 0; i < 3; i++) {
        publish(0, SC_TG_VALID | SC_TG_PEAK_KNOWN, -14, -6);
        mapped[0].posted_ns = i == 0 ? 999 : i == 1 ? 0 : 1;    /* before the epoch; no time at all; long before */
        track_gain_poll();
        assert(fextra(0) == 1.0f && smoother_log[0].calls == 0);
        assert(access(SC_TG_APPLIED_PATH, F_OK) != 0);          /* and the badge hears nothing either */
    }
    memset(&mapped[0], 0, sizeof mapped[0]);                    /* the console's first post of this session replaces it */

    /* A record for channel 1: -14 LUFS, peak -6: +5 dB. The knob value 0.5 times the gain is the new target. */
    publish(0, SC_TG_VALID | SC_TG_PEAK_KNOWN, -14, -6);
    track_gain_poll();
    float lin = sc_tg_db_to_lin(5.0f);
    assert(fabsf(fextra(0) - lin) < 1e-6f && smoother_log[0].calls == 1 && fabsf(smoother_log[0].target - 0.5f * lin) < 1e-6f);
    track_gain_poll();
    assert(smoother_log[0].calls == 1);                         /* no change, no call */
    assert(smoother_log[1].calls == 0 && fextra(1) == 1.0f);    /* channel 2 has no record */
    /* The badge's record: the dB the hook applied (+5), the feed record's serial, written once. */
    struct sc_tg_applied ap, ap2;
    assert(rd_applied(0, &ap) && ap.flags == SC_TG_AP_ACTIVE && ap.applied_db == 5.0f && ap.serial == mapped[0].serial && ap.lufs == -14);
    track_gain_poll();
    assert(rd_applied(0, &ap2) && ap2.seq == ap.seq);           /* no change, no write */
    assert(!rd_applied(1, &ap2));                               /* channel 2 never had a record */

    /* The knob moves: Engine stores the new value and sets its own target from extra; a re-poll leaves it. */
    fknob(0, 0.25f);
    track_gain_poll();
    assert(smoother_log[0].calls == 1);

    /* The race: the knob moves at the instant the hook applies. Engine read the old extra (1.0), we stored the new
     * one, and Engine set its target after our set_target: the target carries the old gain. The next poll
     * re-targets (once), and a poll after that leaves it. */
    {
        float e = fextra(0), v = 0.4f;
        fset_value(0, v);
        memcpy(fake_fader[0].b + F_TARGET, &(float){v * 1.0f}, 4); /* old gain: no extra */
        assert(fabsf(ftarget(0) - v * e) > 0.01f);
        track_gain_poll();
        assert(smoother_log[0].calls == 2 && fabsf(ftarget(0) - v * e) < 1e-6f && fabsf(smoother_log[0].target - v * e) < 1e-6f);
        track_gain_poll();
        assert(smoother_log[0].calls == 2);
        /* a target that is not a number is also put right; a tolerance-sized difference is not */
        float nan_ = __builtin_nanf("");
        memcpy(fake_fader[0].b + F_TARGET, &nan_, 4);
        track_gain_poll();
        assert(smoother_log[0].calls == 3 && fabsf(ftarget(0) - v * e) < 1e-6f);
        float near = v * e * (1 + 5e-5f);
        memcpy(fake_fader[0].b + F_TARGET, &near, 4);
        track_gain_poll();
        assert(smoother_log[0].calls == 3);
        fknob(0, 0.25f);
        smoother_log[0].calls = 1;                                  /* back to the state the test continues from */
    }

    /* A level change reaches the faders at once (lim_poll_step ends with a poll): -6 lowers the gain by 6 dB. */
    settings("track_gain=-6\n");
    assert(fabsf(fextra(0) - sc_tg_db_to_lin(-1.0f)) < 1e-6f && smoother_log[0].calls == 2 &&
           fabsf(smoother_log[0].target - 0.25f * sc_tg_db_to_lin(-1.0f)) < 1e-6f);
    assert(rd_applied(0, &ap2) && ap2.applied_db == -1.0f && ap2.seq == ap.seq + 2 && ap2.serial == ap.serial);

    /* Line/Phono: back to 1.0; then the load's gain returns. */
    publish(0, SC_TG_VALID | SC_TG_PEAK_KNOWN | SC_TG_LINE, -14, -6);
    track_gain_poll();
    assert(fextra(0) == 1.0f && smoother_log[0].calls == 3);
    assert(rd_applied(0, &ap2) && ap2.flags == 0 && ap2.serial == mapped[0].serial);   /* the hook answered: no gain on a line */
    publish(0, SC_TG_VALID | SC_TG_PEAK_KNOWN, -14, -6);
    track_gain_poll();
    assert(fabsf(fextra(0) - sc_tg_db_to_lin(-1.0f)) < 1e-6f);

    /* Two channels are independent: channel 2 is a loud track with no peak, attenuated. */
    publish(1, SC_TG_VALID, -6, 0);
    track_gain_poll();
    assert(fabsf(fextra(1) - sc_tg_db_to_lin(-9.0f)) < 1e-6f && fabsf(smoother_log[1].target - 0.5f * sc_tg_db_to_lin(-9.0f)) < 1e-6f);
    assert(rd_applied(1, &ap2) && ap2.applied_db == -9.0f && !(ap2.flags & SC_TG_AP_LIMITED));
    /* A quiet track with a hot peak on channel 3: the ceiling holds the +15 dB wish at 6.1 + 0, and the badge says so. */
    *(uint32_t *)(mcc + 0xe8) = 2;
    *(void **)(trim + 0x50) = fake_fader[2].b;
    track_gain_register(trim, mcc);
    assert(tg_fader[2] == fake_fader[2].b);
    publish(2, SC_TG_VALID | SC_TG_PEAK_KNOWN, -30, 0);
    track_gain_poll();
    assert(rd_applied(2, &ap2) && ap2.flags == (SC_TG_AP_ACTIVE | SC_TG_AP_LIMITED) && fabsf(ap2.applied_db - 6.1f) < 1e-4f);
    /* A record the writer is in (seq odd): the last published record stays. */
    mapped[2].seq |= 1u;
    track_gain_poll();
    assert(rd_applied(2, &ap2) && fabsf(ap2.applied_db - 6.1f) < 1e-4f);
    mapped[2].seq++;

    /* Off puts every channel back to 1.0, at once. */
    settings("auto_gain=1\n");
    assert(tg_level == SC_TG_OFF && fextra(0) == 1.0f && fextra(1) == 1.0f && track_gain_wake_ms() == 0);
    assert(rd_applied(0, &ap2) && ap2.flags == 0 && ap2.serial == 0);   /* Off is published too: the badge hides */
    assert(rd_applied(2, &ap2) && ap2.flags == 0);
    unlink(SC_TG_APPLIED_PATH);
    assert(fabsf(smoother_log[0].target - 0.25f) < 1e-6f);      /* the target is the plain knob value again */

    /* The feature switched off by hook-disable (hf_on false) leaves the setting ignored. */
    tg.installed = 0;
    settings("track_gain=0\n");
    track_gain_poll();
    assert(tg_level == 0 && track_gain_wake_ms() == 0);        /* not installed: nothing to wake for */
    tg.installed = 1;
    settings("track_gain=off\n");
    assert(tg_level == SC_TG_OFF);
}

#if defined(__arm__)
/* The BL stub with a fake constructor: it must run the constructor with the BL's arguments, call
 * track_gain_register(trim, mcc), return the constructor's value in r0 and run the displaced ldr r3,[r11,#-0xac]. */
static void *ctor_trim, *ctor_mcc;
static int ctor_r3;
static void *fake_ctor(void *trim, void *mcc, void *x, int one) {
    (void)x;
    ctor_trim = trim; ctor_mcc = mcc; ctor_r3 = one;
    return (char *)trim + 1; /* distinct from this: the stub must hand it back unchanged */
}
volatile uintptr_t obs_r0, obs_r3;
__attribute__((naked, noinline)) static void harness_resume(void) {
    __asm__ volatile(
        "ldr r2, =obs_r0\n"
        "str r0, [r2]\n"
        "ldr r2, =obs_r3\n"
        "str r3, [r2]\n"
        "add sp, sp, #256\n"
        "pop {r4-r11, pc}\n"
        ".ltorg\n");
}
__attribute__((naked, noinline)) static void harness(__attribute__((unused)) void *trim, __attribute__((unused)) void *mcc, __attribute__((unused)) void (*stub)(void)) {
    __asm__ volatile(
        "push {r4-r11, lr}\n"
        "sub sp, sp, #256\n"
        "add r11, sp, #200\n"
        "ldr r3, =0x4d4d\n"
        "str r3, [r11, #-0xac]\n"
        "mov r3, #1\n"
        "mov ip, r2\n"
        "mov r2, #0\n"
        "mov r4, #44\n"
        "mov r5, #55\n"
        "mov r6, #66\n"
        "bx ip\n"
        ".ltorg\n");
}
static void test_stub(void) {
    memset(&tg, 0, sizeof tg);
    memset(tg_fader, 0, sizeof tg_fader);
    tg.installed = 1;
    tg.fader_vtable = 0x1234500;
    tg.mcc_index = 0xe8; tg.trim_fader = 0x50;
    char mcc[0x100] = {0}, trim[0x60] = {0};
    *(uint32_t *)(mcc + 0xe8) = 2;
    *(void **)(trim + 0x50) = fake_fader[2].b;
    *(uintptr_t *)fake_fader[2].b = tg.fader_vtable;
    tg_stub_ctor = (uintptr_t)fake_ctor;
    tg_stub_return = (uintptr_t)harness_resume;
    harness(trim, mcc, track_gain_stub);
    assert(ctor_trim == trim && ctor_mcc == mcc && ctor_r3 == 1);
    assert(obs_r0 == (uintptr_t)trim + 1);
    assert(obs_r3 == 0x4d4d);
    assert(tg_fader[2] == fake_fader[2].b);
}
#endif

#if defined(__aarch64__)
static void set_board_az04(const char *code) {
    static char path[] = "/tmp/trackgain-board-az04-XXXXXX";
    static int made;
    if (!made) { int fd = mkstemp(path); assert(fd >= 0); close(fd); made = 1; }
    FILE *f = fopen(path, "w");
    assert(f);
    fprintf(f, "%s\n", code);
    fclose(f);
    product_code_path = path;
}
#endif

#if defined(__arm__)
/* Copies the Engine's PT_LOAD segments to anonymous memory (a stand-in for the loaded Engine) and runs
 * install_track_gain on it. */
static uintptr_t load_image(const unsigned char *d, uint32_t phoff, unsigned phentsize, unsigned phnum, size_t *span) {
    uint32_t top = 0;
    for (unsigned k = 0; k < phnum; k++) {
        const uint32_t *ph = (const uint32_t *)(d + phoff + k * phentsize);
        if (ph[0] == 1 && ph[2] + ph[5] > top) top = ph[2] + ph[5];
    }
    *span = (top + 0xfffu) & ~0xfffu;
    void *m = mmap(NULL, *span, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS | MAP_NORESERVE, -1, 0);
    assert(m != MAP_FAILED);
    for (unsigned k = 0; k < phnum; k++) {
        const uint32_t *ph = (const uint32_t *)(d + phoff + k * phentsize);
        if (ph[0] == 1) memcpy((char *)m + ph[2], d + ph[1], ph[4]);
    }
    return (uintptr_t)m;
}

static void set_board(const char *code) {
    static char path[] = "/tmp/trackgain-board-XXXXXX";
    static int made;
    if (!made) { int fd = mkstemp(path); assert(fd >= 0); close(fd); made = 1; }
    FILE *f = fopen(path, "w");
    assert(f);
    fprintf(f, "%s\n", code);
    fclose(f);
    product_code_path = path;
}

/* settings.conf for install_track_gain, which reads it once at Engine start (NULL: no file). */
static void set_conf(const char *text) {
    static char path[] = "/tmp/trackgain-conf-XXXXXX";
    static int made;
    if (!made) { int fd = mkstemp(path); assert(fd >= 0); close(fd); made = 1; }
    if (!text) { unlink(path); four_deck_settings = path; return; }
    FILE *f = fopen(path, "w");
    assert(f);
    fputs(text, f);
    fclose(f);
    four_deck_settings = path;
}

/* Everything install_track_gain may write: the bytes it patches, the hook's own state, the files under /run. */
static int stderr_has(const char *log, const char *needle) {
    FILE *f = fopen(log, "r");
    char buf[8192];
    size_t n = f ? fread(buf, 1, sizeof buf - 1, f) : 0;
    if (f) fclose(f);
    buf[n] = 0;
    return strstr(buf, needle) != NULL;
}

static void test_install_on_image(const unsigned char *d, uint32_t phoff, unsigned phentsize, unsigned phnum, const struct engine_build *b) {
    /* Every enabled board installs on an Engine with verified sites (its ceiling is the board's, not the Engine's); the AZ04
     * boards, the standalone players (no trim), look-alikes and any corrupted guard leave the Engine stock. */
    struct { const char *board; int corrupt; int want; float ceiling; } cases[] = {
        {"JP21", 0, 1, 6.1f}, {"JP20", 0, 1, 6.1f}, {"JC11S", 0, 1, 11.57f}, {"JP11S", 0, 1, 5.94f}, {"NH08S", 0, 1, 3.94f}, {"NH10", 0, 1, 3.94f},
        {"JC11", 0, 0, 0}, {"JC16", 0, 0, 0}, {"JP11", 0, 0, 0}, {"NH08", 0, 0, 0}, /* Gen-1: ready, off until a deck test */
        {"JP24", 0, 0, 0}, {"RMZ2", 0, 0, 0}, {"JP21X", 0, 0, 0}, {"NH09", 0, 0, 0}, /* AZ04 boards, look-alikes */
        {"JP07", 0, 0, 0}, {"JP08", 0, 0, 0}, {"JP13", 0, 0, 0}, {"JP14", 0, 0, 0}, /* the players: no trim, excluded */
        {"JP21", 1, 0, 0}, {"JP21", 2, 0, 0}, {"JP21", 3, 0, 0}, {"JP21", 4, 0, 0}, {"JP21", 5, 0, 0}, {"JP21", 6, 0, 0}, {"JP21", 7, 0, 0},
    };
    char log[] = "/tmp/trackgain-log-XXXXXX";
    { int lfd = mkstemp(log); assert(lfd >= 0); close(lfd); }
    for (unsigned i = 0; i < sizeof cases / sizeof *cases; i++) {
        size_t span;
        uintptr_t base = load_image(d, phoff, phentsize, phnum, &span);
        /* corrupt one guard at a time: the BL, the instruction before it, the displaced one, the constructor,
         * setPosition, setTarget, and (7) the vtable slot */
        switch (cases[i].corrupt) {
        case 1: *(uint8_t *)(base + b->tg_bl_site + 3) ^= 1; break;
        case 2: *(uint8_t *)(base + b->tg_bl_site - 0x10) ^= 1; break;
        case 3: *(uint8_t *)(base + b->tg_bl_site + 4) ^= 1; break;
        case 4: *(uint8_t *)(base + b->tg_ctor_fn) ^= 1; break;
        case 5: *(uint8_t *)(base + b->tg_setpos_fn + 11) ^= 1; break;
        case 6: *(uint8_t *)(base + b->tg_settarget_fn + 5) ^= 1; break;
        case 7: *(uintptr_t *)(base + b->tg_fader_vtable) ^= 4; break; /* slot 0 no longer setPosition (before the relocation below) */
        }
        *(uintptr_t *)(base + b->tg_fader_vtable) += base; /* the one relocation the dynamic loader makes that matters here */
        uint32_t before[2];
        memcpy(before, (void *)(base + b->tg_bl_site), 8);
        memset(&tg, 0, sizeof tg);
        hf_reload();
        build = b;
        set_board(cases[i].board);
        set_conf("track_gain=0\n");
        fflush(stderr);
        int saved = dup(2);
        assert(freopen(log, "w", stderr));
        int r = install_track_gain(base, 4096);
        fflush(stderr);
        dup2(saved, 2);
        close(saved);
        uint32_t after[2];
        memcpy(after, (void *)(base + b->tg_bl_site), 8);
        assert(!stderr_has(log, "applied 0x")); /* the release gate counts those lines: this feature adds none */
        if (cases[i].want) {
            assert(r == TG_INSTALLED && tg.installed && fabsf(tg.ceiling_db - cases[i].ceiling) < 1e-4f && tg.set_target == (void (*)(void *, float))(base + b->tg_settarget_fn));
            assert(after[0] == 0xe51ff004u && after[1] == (uint32_t)(uintptr_t)track_gain_stub);
            assert(tg_stub_return == base + b->tg_bl_site + 8 && tg_stub_ctor == base + b->tg_ctor_fn);
            assert(hf_live_mask == UINT64_C(1) << HF_TRACK_GAIN);
        } else {
            assert(r == TG_NOT_AVAILABLE && !tg.installed && !memcmp(before, after, 8) && !hf_live_mask);
        }
        munmap((void *)base, span);
    }
    unlink(log);
    /* Off when Engine starts: nothing is installed, nothing is written, and the feature is still "available" (the console and
     * the deck offer a restart when the setting is turned on). The last track_gain= line wins, as in lim_poll_step. */
    struct { const char *conf; int on; } offs[] = {
        {NULL, 0}, {"", 0}, {"master_limiter=1\n", 0}, {"track_gain=off\n", 0}, {"track_gain=\n", 0}, {"track_gain=-9\n", 0},
        {"track_gain=0\ntrack_gain=off\n", 0}, {"track_gain=-3\n", 1}, {"track_gain=-6\r\n", 1}, {"track_gain=0", 1},
        {"track_gain=off\ntrack_gain=-6\n", 1}, {"master_limiter=1\ntrack_gain=0\nauto_gain=1\n", 1},
    };
    for (unsigned i = 0; i < sizeof offs / sizeof *offs; i++) {
        size_t span;
        uintptr_t base = load_image(d, phoff, phentsize, phnum, &span);
        *(uintptr_t *)(base + b->tg_fader_vtable) += base;
        uint8_t *snap = malloc(span);
        assert(snap);
        memcpy(snap, (void *)base, span);                /* the whole image, to prove nothing in it changed */
        memset(&tg, 0, sizeof tg);
        memset(tg_fader, 0, sizeof tg_fader);
        tg_feed = NULL;
        hf_reload();
        build = b;
        set_board(i & 1 ? "JC11S" : "JP21");              /* two Gen-2 boards */
        set_conf(offs[i].conf);
        unlink(SC_TG_APPLIED_PATH);
        int r = install_track_gain(base, 4096);
        if (offs[i].on) {
            assert(r == TG_INSTALLED && tg.installed && hf_live_mask);
        } else {
            assert(r == TG_WAITING && !tg.installed && !hf_live_mask && !tg.set_target);
            assert(!memcmp(snap, (void *)base, span));  /* no patch, no trampoline */
            /* the poll thread has nothing to do and touches no file */
            int fd = open(SC_TG_APPLIED_PATH, O_CREAT | O_WRONLY, 0644);
            assert(fd >= 0);
            close(fd);
            tg_applied_stale_gone = 0;
            tg_level = 0;
            track_gain_poll();
            assert(access(SC_TG_APPLIED_PATH, F_OK) == 0 && !tg_applied_stale_gone && !tg_feed && track_gain_wake_ms() == 0);
            unlink(SC_TG_APPLIED_PATH);
            tg_level = SC_TG_OFF;
        }
        free(snap);
        munmap((void *)base, span);
    }
    /* What the hook publishes: live=track-gain only when it patched the Engine. */
    {
        char state[] = "/tmp/trackgain-state-XXXXXX";
        int fd = mkstemp(state);
        assert(fd >= 0);
        close(fd);
        hf_state_path = state;
        size_t span;
        uintptr_t base = load_image(d, phoff, phentsize, phnum, &span);
        *(uintptr_t *)(base + b->tg_fader_vtable) += base;
        for (int on = 0; on < 2; on++) {
            memset(&tg, 0, sizeof tg);
            hf_reload();
            build = b;
            set_board("JP21");
            set_conf(on ? "track_gain=0\n" : "track_gain=off\n");
            assert(install_track_gain(base, 4096) == (on ? TG_INSTALLED : TG_WAITING));
            hf_publish();
            char text[512] = "";
            FILE *f = fopen(state, "r");
            assert(f);
            size_t n = fread(text, 1, sizeof text - 1, f);
            text[n] = 0;
            fclose(f);
            assert(!strstr(text, "track-gain,") && !strstr(text, "=track-gain\noff") && !strstr(text, "off=track-gain"));
            assert((strstr(text, "live=track-gain\n") != NULL) == on);
        }
        unlink(state);
        hf_state_path = HOOK_FEATURES_STATE_PATH;
        munmap((void *)base, span);
    }
    memset(&tg, 0, sizeof tg);
    hf_reload();
    product_code_path = "/sys/firmware/devicetree/base/inmusic,product-code";
    puts("install: every enabled board patched; Off at start, AZ04 boards, players and every corrupted guard left stock");
}
#endif

/* --- the real Engine ------------------------------------------------------------------------------------------ */
/* The Build ID of an Engine file (the 20 bytes of its NT_GNU_BUILD_ID note), or NULL. */
static const unsigned char *elf_build_id(const unsigned char *d, long size) {
    static const unsigned char head[16] = {4, 0, 0, 0, 20, 0, 0, 0, 3, 0, 0, 0, 'G', 'N', 'U', 0};
    for (long i = 0; i + 36 <= size && i < 4096; i += 4)
        if (!memcmp(d + i, head, sizeof head)) return d + i + 16;
    return NULL;
}

static void check_engine(const char *path) {
    FILE *f = fopen(path, "rb");
    assert(f);
    fseek(f, 0, SEEK_END);
    long size = ftell(f);
    rewind(f);
    unsigned char *d = malloc((size_t)size);
    assert(d && fread(d, 1, (size_t)size, f) == (size_t)size);
    fclose(f);
    assert(!memcmp(d, "\x7f""ELF\x01", 5));
    uint32_t phoff = *(uint32_t *)(d + 0x1c);
    unsigned phentsize = *(uint16_t *)(d + 0x2a), phnum = *(uint16_t *)(d + 0x2c);
    const unsigned char *id = elf_build_id(d, size);
    assert(id);
    const struct engine_build *b = NULL;
    for (unsigned i = 0; i < sizeof engine_builds / sizeof *engine_builds; i++)
        if (!memcmp(engine_builds[i].id, id, 20)) b = &engine_builds[i];
    /* Only these two Engines have sites; the table must name each of them. */
    assert(b && b->tg_bl_site && (!strcmp(b->name, "5.4.0-sclive4") || !strcmp(b->name, "5.4.0")));
    /* Where the constructor stores 1.0f at fader+0x40, per Engine: `str rN,[rM,#64]` with rN = 1.0f. */
    const uint32_t one_site = !strcmp(b->name, "5.4.0") ? 0x1c50170u : 0x1cddc04u;
    const unsigned char one_insn[2][4] = {{0x40, 0xa0, 0x84, 0xe5} /* str r10,[r4,#64] */, {0x40, 0x90, 0x87, 0xe5} /* str r9,[r7,#64] */};
#define VA(va) ({ const unsigned char *p_ = NULL; for (unsigned k = 0; k < phnum; k++) { const uint32_t *ph = (const uint32_t *)(d + phoff + k * phentsize); \
        if (ph[0] == 1 && (va) >= ph[2] && (va) < ph[2] + ph[4]) p_ = d + ph[1] + ((va) - ph[2]); } assert(p_); p_; })
    assert(!memcmp(VA(b->tg_bl_site - 0x10), b->tg_site_words, 4));
    assert(!memcmp(VA(b->tg_bl_site), b->tg_site_words + 4, 8));
    assert(!memcmp(VA(b->tg_ctor_fn), b->tg_ctor_prefix, 8));
    assert(!memcmp(VA(b->tg_setpos_fn), b->tg_setpos_prefix, 12));
    assert(!memcmp(VA(b->tg_settarget_fn), b->tg_settarget_prefix, 12));
    assert(sc_tg_bl_target(*(const uint32_t *)VA(b->tg_bl_site), b->tg_bl_site) == b->tg_ctor_fn);
    assert(*(const uint32_t *)VA(b->tg_fader_vtable) == b->tg_setpos_fn); /* slot 0 of the vtable: setPosition */
    /* setPosition is the same code on both Engines, up to the literal pool address and the branch to setTarget (the last
     * word): it reads the extra gain with `vldr s0,[r3,#64]`, stores the value with `vstr s15,[r3,#56]` and multiplies
     * (`vmul.f32 s0,s15,s0`), then tail-calls setTarget with r0 = fader + 8. */
    {
        static const uint32_t want[] = {0xe5d02044, 0xe52db004, 0xedd07a0f, 0xe28db000, 0xe1a03000, 0xe3520000, 0x0a00000d,
                                        0xe59f2048, 0xe261107f, 0xe6ef1071, 0xe08f2002, 0xe0822101, 0xed927a00, 0xee677a87,
                                        0xed930a10, 0xe2830008, 0xedc37a0e, 0xee270a80, 0xe28bd000, 0xe49db004};
        assert(!memcmp(VA(b->tg_setpos_fn), want, sizeof want));
        assert(sc_tg_bl_target(0xeb000000u | (*(const uint32_t *)VA(b->tg_setpos_fn + 80) & 0xffffff), b->tg_setpos_fn + 80) == b->tg_settarget_fn);
        assert((*(const uint32_t *)VA(b->tg_setpos_fn + 80) >> 24) == 0xea); /* b setTarget */
    }
    /* The extra gain is 1.0f and written by the constructor only: `str r,[r,#0x40]` with r = 1.0f. */
    assert(!memcmp(VA(one_site), one_insn[!strcmp(b->name, "5.4.0") ? 0 : 1], 4));
    /* The BL is the one whose r3 is 1: the only other TrimControl construction, the sampler's, passes r3 = 5. */
    assert(*(const uint32_t *)VA(b->tg_bl_site - 0x10) == 0xe3a03001u);
#if defined(__arm__)
    test_install_on_image(d, phoff, phentsize, phnum, b);
#endif
    printf("engine build table matches %s (%s)\n", path, b->name);
}

#if defined(__aarch64__)
/* The 5.4.0-az04 Engine (JP24, RMZ2) has no verified sites: the feature is not available there and installs nothing,
 * whatever the board and the setting (the console and the deck hide it: hf_runtime_off, then featuresOff). */
static void test_az04_not_available(void) {
    static const char *boards[] = {"JP24", "RMZ2", "JP21", "JC11S"};
    for (unsigned i = 0; i < sizeof boards / sizeof *boards; i++) {
        memset(&tg, 0, sizeof tg);
        hf_reload();
        set_board_az04(boards[i]);
        assert(install_track_gain(0x100000, 4096) == TG_NOT_AVAILABLE && !tg.installed && !hf_live_mask);
    }
    puts("az04: Track Gain on Load not available, nothing installed");
}
#endif

int main(int argc, char **argv) {
    test_gain_cases();
    test_applied_make();
    test_boards();
    test_db_to_lin();
    test_setting_line();
    test_bl_target();
    test_seqlock();
    test_chan_update();
    test_hook_side();
#if defined(__aarch64__)
    test_az04_not_available();
#endif
#if defined(__arm__)
    test_stub();
    puts("stub ok");
#endif
    if (argc > 1) check_engine(argv[1]);
    puts("test_trackgain: ok");
    return 0;
}
