/* Tests of JET (cfx_jet.h): conformance, control curves, the sweep (delay range, rate, stereo phase) measured with impulses at several
 * rates, regeneration and ring time, level on music, no clicks, deterministic phase after reset, stereo independence, mono, extremes,
 * stability, CPU, listening renders. */
#define _POSIX_C_SOURCE 200809L
#include "test_cfx_edj_common.h"

static const struct cfx_t_ev base_none[1] = {{0, CFX_P_COLOR, 0.5f}};
static const struct edj_cfg cfg = {CFX_JET, "jet", base_none, 1u, 1.6};

/* Impulses every 25 ms; the first peak 0.15 .. 14 ms after each is the comb's delay at that moment. Returns the number of readings. */
static unsigned measure_sweep(unsigned rate, float colour, float param, unsigned seconds, double *d_ms, unsigned maxn) {
    const unsigned n = seconds * rate, step = rate / 40u;
    memset(edj_in[0], 0, (size_t)n * sizeof(float));
    memset(edj_in[1], 0, (size_t)n * sizeof(float));
    for (unsigned i = step; i + step < n; i += step) edj_in[0][i] = edj_in[1][i] = 0.5f;
    struct cfx_t_ev ev[3] = {{0, CFX_P_COLOR, colour}, {0, CFX_P_PARAM, param}, {0, CFX_P_LEVEL, 1.0f}};
    edj_run(CFX_JET, rate, ev, 3u, n, 480u);
    unsigned k = 0;
    for (unsigned i = step; i + step < n && k < maxn; i += step) {
        unsigned a = i + (unsigned)(0.00015 * rate), b = i + (unsigned)(0.014 * rate);
        float best = 0.0f;
        unsigned at = a;
        for (unsigned j = a; j < b; ++j) {
            float v = fabsf(edj_out[0][j]);
            if (v > best) { best = v; at = j; }
        }
        d_ms[k++] = (double)(at - i) * 1000.0 / (double)rate;
    }
    return k;
}

static void test_sweep(void) {
    static double d[600];
    static const unsigned rates[] = {44100u, 48000u, 96000u};
    for (unsigned r = 0; r < 3u; ++r) {
        for (unsigned level = 0; level < 2u; ++level) {
            float colour = level ? 1.0f : 0.78f; /* max, and a moderate setting (|colour| about 0.5) */
            unsigned k = measure_sweep(rates[r], colour, 0.5f, 12u, d, 600u);
            double lo = 1e9, hi = 0.0, mean = 0.0;
            for (unsigned i = 0; i < k; ++i) { if (d[i] < lo) lo = d[i]; if (d[i] > hi) hi = d[i]; mean += d[i]; }
            mean /= (double)k;
            unsigned cross = 0;
            for (unsigned i = 1; i < k; ++i) if ((d[i - 1u] - 1.9) * (d[i] - 1.9) < 0.0) ++cross; /* around the geometric centre 1.9 ms */
            double hz = (double)cross / 2.0 / 12.0;
            double nn = level ? 1.0 : (double)(cfx_ctl8(colour) - 128) / 127.0;
            double oct = CFX_JET_OCT_MIN + CFX_JET_OCT_SPAN * nn;
            double elo = CFX_JET_DMID_MS * pow(2.0, -0.5 * oct), ehi = CFX_JET_DMID_MS * pow(2.0, 0.5 * oct);
            printf("jet sweep %u Hz, colour %.2f: delay %.2f .. %.2f ms (design %.2f .. %.2f), sweep %.2f Hz (design 0.49)\n", rates[r], (double)colour, lo, hi, elo, ehi, hz);
            CFX_T_CHECK(lo < elo + 0.08 + 0.4 * elo && lo > elo * 0.6 - 0.05, "jet %u Hz: shortest delay %.3f ms vs design %.3f", rates[r], lo, elo);
            CFX_T_CHECK(hi > ehi * 0.93 && hi < ehi * 1.05, "jet %u Hz: longest delay %.3f ms vs design %.3f", rates[r], hi, ehi);
            CFX_T_CHECK(fabs(hz - 0.49) < 0.12, "jet %u Hz: sweep rate %.3f Hz vs 0.49", rates[r], hz);
        }
    }
    /* the rate control: 0.75 -> 0.08 * 2^(5.23 * 0.75) = 1.2 Hz, 1.0 -> 3 Hz */
    static const float ps[2] = {0.75f, 1.0f};
    for (unsigned i = 0; i < 2u; ++i) {
        unsigned k = measure_sweep(48000u, 1.0f, ps[i], 12u, d, 600u);
        unsigned cross = 0;
        for (unsigned j = 1; j < k; ++j) if ((d[j - 1u] - 1.9) * (d[j] - 1.9) < 0.0) ++cross;
        double want = CFX_JET_RATE_MIN_HZ * pow(2.0, CFX_JET_RATE_OCT * (double)ps[i]);
        double hz = (double)cross / 2.0 / 12.0;
        printf("jet rate PARAM %.2f: %.2f Hz measured, %.2f Hz design (impulses every 25 ms resolve it up to about 10 Hz)\n", (double)ps[i], hz, want);
        CFX_T_CHECK(fabs(hz - want) < 0.25 * want + 0.15, "jet PARAM %.2f: rate %.2f Hz vs %.2f", (double)ps[i], hz, want);
    }
}

/* Ring time of the regeneration: T20 of the impulse response, moderate versus maximum. */
static void test_ringing(void) {
    const unsigned rate = 48000u, n = rate;
    double t20[2];
    static const float cols[2] = {0.78f, 1.0f};
    for (unsigned c = 0; c < 2u; ++c) {
        memset(edj_in[0], 0, (size_t)n * sizeof(float));
        memset(edj_in[1], 0, (size_t)n * sizeof(float));
        edj_in[0][rate / 4u] = edj_in[1][rate / 4u] = 0.5f;
        struct cfx_t_ev ev[3] = {{0, CFX_P_COLOR, cols[c]}, {0, CFX_P_PARAM, 0.0f}, {0, CFX_P_LEVEL, 1.0f}};
        edj_run(CFX_JET, rate, ev, 3u, n, 512u);
        double peak = 0.0;
        for (unsigned i = rate / 4u + 1u; i < n; ++i) if (fabs((double)edj_out[0][i]) > peak) peak = fabs((double)edj_out[0][i]);
        unsigned last = rate / 4u;
        for (unsigned i = rate / 4u + 1u; i < n; ++i) if (fabs((double)edj_out[0][i]) > 0.1 * peak) last = i;
        t20[c] = (double)(last - rate / 4u) * 1000.0 / (double)rate;
        printf("jet regeneration at colour %.2f: impulse response above -20 dB (re its largest echo) for %.1f ms\n", (double)cols[c], t20[c]);
    }
    CFX_T_CHECK(t20[0] < 40.0, "jet moderate setting rings for %.1f ms (metallic)", t20[0]);
    CFX_T_CHECK(t20[1] > 1.8 * t20[0] && t20[1] > 10.0, "jet maximum does not ring out into a strong whoosh (%.1f ms vs %.1f ms)", t20[1], t20[0]);
}

/* Output level on music stays near the input's at every setting (wet level is compensated). */
static void test_level(void) {
    const unsigned rate = 48000u, n = 8u * rate;
    edj_music(edj_in[0], edj_in[1], n, rate);
    double din = edj_db(edj_rms(edj_in[0], 0, n));
    static const float cols[] = {0.0f, 0.2f, 0.35f, 0.5f, 0.65f, 0.8f, 1.0f};
    printf("jet level on music (dry %.1f dB):", din);
    for (unsigned i = 0; i < sizeof cols / sizeof cols[0]; ++i) {
        struct cfx_t_ev ev[2] = {{0, CFX_P_COLOR, cols[i]}, {0, CFX_P_PARAM, 0.5f}};
        edj_run(CFX_JET, rate, ev, 2u, n, 225u);
        double dout = edj_db(edj_rms(edj_out[0], 0, n));
        float pk = cfx_t_maxabs(edj_out[0], n);
        printf(" %.2f:%+.1f", (double)cols[i], dout - din);
        CFX_T_CHECK(fabs(dout - din) < 4.0, "jet colour %.2f: level %+.1f dB against the input", (double)cols[i], dout - din);
        CFX_T_CHECK(pk < 1.6f, "jet colour %.2f: peak %.2f", (double)cols[i], (double)pk);
    }
    printf(" dB\n");
}

/* Reset puts the sweep back to phase 0: the render after a reset equals a fresh render (also compared after a different history). */
static void test_reset_phase(void) {
    const unsigned rate = 48000u, n = 2u * rate;
    cfx_t_gen_noise(edj_in[0], n, 0.4f, 3u);
    cfx_t_gen_noise(edj_in[1], n, 0.4f, 4u);
    struct cfx_t_ev ev[2] = {{0, CFX_P_COLOR, 0.9f}, {0, CFX_P_PARAM, 0.6f}};
    edj_run(CFX_JET, rate, ev, 2u, n, 512u);
    memcpy(edj_aux[0], edj_out[0], (size_t)n * sizeof(float));
    struct cfx_processor *p = edj_make(CFX_JET, 1, rate, 2u);
    if (!p) return;
    const float *in[2] = {edj_in[0], edj_in[1]};
    float *out[2] = {edj_out[0], edj_out[1]};
    cfx_t_render(p, in, out, rate / 3u + 17u, 300u, ev, 2u, 0, 0); /* some history */
    cfx_reset(p);
    cfx_t_render(p, in, out, n, 777u, ev, 2u, 0, 0);
    float d = cfx_t_maxdiff(edj_aux[0], edj_out[0], n);
    printf("jet reset: difference between a fresh render and a render after a reset %.3g\n", (double)d);
    CFX_T_CHECK(d == 0.0f, "jet: sweep phase is not deterministic after reset (%.3g)", (double)d);
    /* HOLD is not used by Jet: switching it changes nothing */
    struct cfx_t_ev ev2[3] = {{0, CFX_P_COLOR, 0.9f}, {0, CFX_P_PARAM, 0.6f}, {0, CFX_P_HOLD, 1.0f}};
    edj_run(CFX_JET, rate, ev2, 3u, n, 512u);
    CFX_T_CHECK(cfx_t_maxdiff(edj_aux[0], edj_out[0], n) == 0.0f, "jet: HOLD changes the sound");
}

/* Regeneration at the top with the FEEDBACK trim at its maximum: bounded. */
static void test_stability(void) {
    const unsigned rate = 48000u, n = 30u * rate;
    cfx_t_gen_noise(edj_in[0], n, 0.9f, 71u);
    cfx_t_gen_noise(edj_in[1], n, 0.9f, 72u);
    for (unsigned i = 10u * rate; i < n; ++i) edj_in[0][i] = edj_in[1][i] = 0.0f;
    for (unsigned s = 0; s < 2u; ++s) {
        struct cfx_t_ev ev[3] = {{0, CFX_P_COLOR, s ? 0.0f : 1.0f}, {0, CFX_P_FEEDBACK, 1.0f}, {0, CFX_P_PARAM, 0.9f}};
        edj_run(CFX_JET, rate, ev, 3u, n, 512u);
        struct cfx_t_stat st = cfx_t_stat_of(edj_out[0], n);
        float tail = edj_peak(edj_out[0], 11u * rate, n);
        printf("jet maximum regeneration (%s sign, FEEDBACK trim max): peak %.3f, after 1 s of silence %.2g\n", s ? "negative" : "positive", (double)st.peak, (double)tail);
        CFX_T_CHECK(st.nonfinite == 0u && st.denormal == 0u && st.peak < 6.0f, "jet unstable: peak %.3f, %u non-finite", (double)st.peak, st.nonfinite);
        CFX_T_CHECK(tail < 1.0e-3f, "jet regeneration does not die out in silence (%.3g)", (double)tail);
    }
}

static void render(const char *name, const struct cfx_t_ev *ev, unsigned nev) {
    const unsigned rate = 48000u, n = 8u * rate;
    edj_music(edj_in[0], edj_in[1], n, rate);
    edj_run(CFX_JET, rate, ev, nev, n, 225u);
    char label[64];
    snprintf(label, sizeof label, "jet-%s", name);
    edj_report(label, edj_out[0], edj_out[1], edj_in[0], n, rate);
    edj_wav(label, edj_out[0], edj_out[1], n, rate);
}

static void test_renders(void) {
    const unsigned rate = 48000u;
    printf("listening renders (8 s music-like input, 48 kHz):\n");
    {
        struct cfx_t_ev ev[1] = {{0, CFX_P_COLOR, 0.5f}};
        render("centre", ev, 1u);
        float d = cfx_t_maxdiff(edj_out[0], edj_in[0], 8u * rate);
        CFX_T_CHECK(d == 0.0f, "jet centre render differs from the input by %.3g", (double)d);
    }
    { struct cfx_t_ev ev[1] = {{0, CFX_P_COLOR, 0.0f}}; render("min", ev, 1u); }
    { struct cfx_t_ev ev[1] = {{0, CFX_P_COLOR, 1.0f}}; render("max", ev, 1u); }
    {
        static struct cfx_t_ev ev[200];
        unsigned k = 0;
        for (unsigned i = 0; i < 160u; ++i) {
            float t = (float)i / 159.0f;
            ev[k++] = (struct cfx_t_ev){(uint64_t)i * (8u * rate / 160u), CFX_P_COLOR, t < 0.5f ? 2.0f * t : 2.0f - 2.0f * t};
        }
        render("sweep", ev, k);
    }
    { struct cfx_t_ev ev[2] = {{0, CFX_P_COLOR, 0.75f}, {0, CFX_P_PARAM, 0.15f}}; render("param-slow", ev, 2u); }
    { struct cfx_t_ev ev[2] = {{0, CFX_P_COLOR, 0.75f}, {0, CFX_P_PARAM, 0.9f}}; render("param-fast", ev, 2u); }
    { struct cfx_t_ev ev[2] = {{0, CFX_P_COLOR, 0.68f}, {0, CFX_P_PARAM, 0.5f}}; render("moderate-right", ev, 2u); }
    { struct cfx_t_ev ev[2] = {{0, CFX_P_COLOR, 0.32f}, {0, CFX_P_PARAM, 0.5f}}; render("moderate-left", ev, 2u); }
    {
        static struct cfx_t_ev ev[100];
        unsigned k = 0;
        ev[k++] = (struct cfx_t_ev){0, CFX_P_COLOR, 1.0f};
        for (unsigned i = 0; i < 80u; ++i) ev[k++] = (struct cfx_t_ev){(uint64_t)i * (8u * rate / 80u), CFX_P_PARAM, 0.1f + 0.8f * (float)i / 79.0f};
        render("rate-sweep", ev, k);
    }
}

int main(void) {
    printf("struct sizes: cfx_jet %zu bytes (two 2048-float lines + state); union cfx_any %zu bytes\n", sizeof(struct cfx_jet), sizeof(union cfx_any));
    struct cfx_t_opts o = cfx_t_opts_default();
    o.neutral_centre = 1;
    o.neutral_tol = 0.0f; /* exactly dry: mix is 0 in the neutral band */
    cfx_t_conformance(CFX_JET, &o);
    edj_t_curve(&cfg);
    edj_t_clicks(&cfg);
    edj_t_independence_mono(&cfg);
    edj_t_extremes(&cfg, 8.0f);
    edj_t_hostile_neutral(&cfg);
    test_sweep();
    test_ringing();
    test_level();
    test_reset_phase();
    test_stability();
    test_renders();
    {
        struct cfx_t_ev w[4] = {{0, CFX_P_COLOR, 1.0f}, {0, CFX_P_PARAM, 1.0f}, {0, CFX_P_FEEDBACK, 1.0f}, {0, CFX_P_LEVEL, 1.0f}};
        edj_cpu(CFX_JET, w, 4u, "jet worst case (colour max, fastest sweep)", 10.0);
    }
    return cfx_t_done("test_cfx_jet");
}
