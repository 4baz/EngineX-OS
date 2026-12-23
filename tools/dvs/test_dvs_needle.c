/*
 * EngineX OS — where a needle was put down, and what is no needle at all (#506).
 *
 * Every kind of record on a modelled turntable. A needle that goes up and comes down somewhere else is one needle drop, at that
 * place of the record, with the lead-in the record has (10 s on every vinyl, none on a CD). A hand on the record never is one:
 * spun back over the first seconds at up to six times the speed, scrubbed over the first beat, rocked slowly to a cue, stopped
 * and let go. Otherwise the track would jump to its start in the middle of a set.
 *
 *   test_dvs_needle [record] [-v]
 *
 * SPDX-License-Identifier: GPL-3.0-or-later
 */
#define _POSIX_C_SOURCE 200809L
#include "dvs_decoder.h"
#include "tc_synth.h"

#include <stdio.h>

enum { RATE = 44100, BLOCK = 256 };
static int failed, verbose;
#define CHECK(ok, ...) do { if (!(ok)) { failed++; printf("FAIL %d: ", __LINE__); printf(__VA_ARGS__); printf("\n"); } } while (0)

struct table {
    struct tc_synth s;
    struct tc_turntable t;
    struct dvs_decoder *dec;
    dvs_state_t st;
    double at, time, v;
    int16_t pcm[BLOCK * 2];
    int fill;
};

static void sample(struct table *k, int up) {
    int16_t f[2];
    if (up) for (int c = 0; c < 2; c++) f[c] = (int16_t)lrint(4.0 * tc_synth_noise(&k->t.rng));
    else tc_turntable_sample(&k->s, &k->t, k->at * k->s.def->resolution, k->v, k->time, f);
    memcpy(k->pcm + k->fill * 2, f, sizeof f);
    k->time += 1.0 / RATE;
    if (!up) k->at += k->v / RATE;
    if (k->at < 0.0) k->at = 0.0; /* the edge */
    if (++k->fill < BLOCK) return;
    k->fill = 0;
    dvs_decoder_process(k->dec, k->pcm, BLOCK, &k->st);
}

/* To speed `to` in `ramp` seconds, and on for `seconds` in all. */
static void turn(struct table *k, double to, double ramp, double seconds) {
    const double from = k->v;
    for (long i = 0; i < (long)(seconds * RATE); i++) {
        double x = ramp > 0.0 && i < ramp * RATE ? 0.5 - 0.5 * cos(M_PI * i / (ramp * RATE)) : 1.0;
        k->v = from + (to - from) * x;
        sample(k, 0);
    }
}
static void scrub(struct table *k, double hz, double size, double seconds) {
    for (long i = 0; i < (long)(seconds * RATE); i++) { k->v = size * sin(2.0 * M_PI * hz * i / RATE); sample(k, 0); }
    k->v = 0.0;
}
static void up(struct table *k, double seconds) { for (long i = 0; i < (long)(seconds * RATE); i++) sample(k, 1); }
static void down(struct table *k, double at) { k->at = at; k->v = 1.0; }

static void record(const char *name, double lead) {
    struct table k;
    memset(&k, 0, sizeof k);
    if (!tc_synth_open(&k.s, name, 200.0)) { CHECK(0, "no record %s", name); return; }
    k.t = (struct tc_turntable){.level = 6000, .gain_r = 0.85, .azimuth_cyc = 0.01, .noise = 40, .rumble = 120, .hum = 20, .rng = 5u};
    k.dec = dvs_decoder_create(RATE, DVS_MODE_AUTO, NULL, false, NULL);
    k.v = 1.0; k.at = 100.0;
    turn(&k, 1.0, 0, 3.0);
    CHECK(k.st.locked && !strcmp(k.st.profile, name) && k.st.needle_seq == 0, "%s: the first record is no needle drop (%s, %u)", name, k.st.profile, k.st.needle_seq);
    CHECK(k.st.lead_ms == lead, "%s: lead-in %.0f ms, should be %.0f", name, k.st.lead_ms, lead);
    static const double places[] = {1.0, 5.0, 9.5, 11.0, 40.0, 1.5, 150.0};
    unsigned seq = 0;
    for (unsigned i = 0; i < sizeof places / sizeof *places; i++) {
        up(&k, 0.8);
        down(&k, places[i]);
        turn(&k, 1.0, 0, 0.6);
        const double off = k.st.needle_ms / 1000.0 - places[i]; /* it is known a moment after it came down */
        CHECK(k.st.needle_seq == ++seq && off > -0.02 && off < 0.35, "%s: needle put down at %.1f s: %u drops, %.3f s", name, places[i], k.st.needle_seq - seq + 1, k.st.needle_ms / 1000.0);
        if (verbose) printf("%-14s needle at %5.1f s: known %.0f ms later\n", name, places[i], off * 1000.0);
        seq = k.st.needle_seq;
    }
    static const double spins[] = {-1.0, -2.0, -4.0, -6.0};
    for (unsigned i = 0; i < sizeof spins / sizeof *spins; i++) { /* from 17 s back to 3 s, and on */
        if (k.s.def->resolution * -spins[i] > 16000.0) continue; /* a tone the input cannot follow (Traktor's CD, 18 kHz) */
        up(&k, 0.5);
        down(&k, 17.0);
        turn(&k, 1.0, 0, 1.0);
        seq = k.st.needle_seq;
        turn(&k, spins[i], 0.12, 14.0 / -spins[i]);
        const double back = k.at;
        turn(&k, 1.0, 0.15, 2.0);
        CHECK(k.st.needle_seq == seq && k.st.locked, "%s: spun back by hand at %.0f times the speed to %.1f s: %u needle drops, the last at %.1f s", name, -spins[i], back, k.st.needle_seq - seq, k.st.needle_ms / 1000.0);
        CHECK(fabs(k.st.position_ms / 1000.0 - k.at) < 0.05, "%s: and the position is %.2f s, should be %.2f", name, k.st.position_ms / 1000.0, k.at);
    }
    seq = k.st.needle_seq;
    scrub(&k, 4.0, 1.5, 4.0);        /* the first beat, */
    scrub(&k, 0.5, 0.6, 6.0);        /* slowly to its edge */
    turn(&k, 0.03, 0.1, 6.0);        /* a hand that pushes the record along, slower than the needle can read */
    turn(&k, 0.0, 0.05, 3.0);
    turn(&k, 1.0, 0.05, 1.5);
    CHECK(k.st.needle_seq == seq, "%s: pushed along slowly: %u needle drops, the last at %.2f s", name, k.st.needle_seq - seq, k.st.needle_ms / 1000.0);
    seq = k.st.needle_seq;
    turn(&k, 0.01, 0.05, 20.0);      /* so slowly that nothing is heard at all: 0.2 s of the record */
    turn(&k, 1.0, 0.05, 1.5);
    CHECK(k.st.needle_seq == seq, "%s: crept on unheard: %u needle drops, the last at %.2f s", name, k.st.needle_seq - seq, k.st.needle_ms / 1000.0);
    seq = k.st.needle_seq;
    scrub(&k, 5.0, 5.0, 3.0);        /* a hard scratch */
    turn(&k, 1.0, 0.05, 1.0);
    CHECK(k.st.needle_seq == seq, "%s: a hand on the record in the lead-in: %u needle drops, the last at %.2f s", name, k.st.needle_seq - seq, k.st.needle_ms / 1000.0);
    dvs_decoder_destroy(k.dec);
    dvs_decoder_free_all_luts();
    tc_synth_close(&k.s);
}

int main(int argc, char **argv) {
    static const struct { const char *name; double lead; } records[] = {
        {"serato_2a", 10000}, {"serato_2b", 10000}, {"serato_cd", 0}, {"traktor_a", 10000}, {"traktor_b", 10000}, {"traktor_mk2_a", 10000}, {"traktor_mk2_b", 10000},
        {"traktor_mk2_cd", 0}, {"mixvibes_v2", 10000}, {"pioneer_a", 10000}, {"pioneer_b", 10000}, {"pioneer_cd", 0}, {"virtualdj_cd", 0}, {"algoriddim_a", 10000}, {"algoriddim_b", 10000}};
    const char *only = argc > 1 && argv[1][0] != '-' ? argv[1] : "";
    verbose = argc > 1 && !strcmp(argv[argc - 1], "-v");
    for (unsigned i = 0; i < sizeof records / sizeof *records; i++)
        if (strstr(records[i].name, only)) record(records[i].name, records[i].lead);
    printf(failed ? "test_dvs_needle: %d FAILED\n" : "test_dvs_needle: OK\n", failed);
    return failed != 0;
}
