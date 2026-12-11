/* Tests of ECHO (cfx_echo.h) on the shared tape core: conformance, control curves, delay-time accuracy at every rate, tail length
 * versus feedback, ring-out after COLOR returns to the centre, time glide (pitch bend without clicks), hold over ten minutes
 * of audio, stability beyond unity feedback, stereo independence, mono, extremes, CPU, listening renders (CFX_LISTEN_DIR). */
#define _POSIX_C_SOURCE 200809L
#include "test_cfx_edj_common.h"

static const struct cfx_t_ev base_none[1] = {{0, CFX_P_COLOR, 0.5f}};
static const struct edj_cfg cfg = {CFX_ECHO, "echo", base_none, 1u, 1.5};

static double echo_seconds(float param) { return (double)cfx_pwl(cfx_echo_time_xy, 5u, param); }

/* An impulse comes back at the delay time, at every rate, for the whole PARAM range. */
static void test_time_accuracy(void) {
    static const unsigned rates[] = {22050u, 44100u, 48000u, 88200u, 96000u};
    static const float params[] = {0.0f, 0.1f, 0.25f, 0.5f, 0.75f, 0.9f, 1.0f};
    double worst = 0.0;
    for (unsigned r = 0; r < 5u; ++r) {
        for (unsigned k = 0; k < sizeof params / sizeof params[0]; ++k) {
            unsigned n = rates[r] * 2u;
            memset(edj_in[0], 0, (size_t)n * sizeof(float));
            memset(edj_in[1], 0, (size_t)n * sizeof(float));
            edj_in[0][100] = 0.5f;
            edj_in[1][100] = 0.5f;
            struct cfx_t_ev ev[3] = {{0, CFX_P_COLOR, 1.0f}, {0, CFX_P_PARAM, params[k]}, {0, CFX_P_FEEDBACK, 0.0f}};
            edj_run(CFX_ECHO, rates[r], ev, 3u, n, 512u);
            unsigned at = 0;
            float best = 0.0f;
            for (unsigned i = 200; i < n; ++i) {
                float v = fabsf(edj_out[0][i] - edj_in[0][i]);
                if (v > best) { best = v; at = i; }
            }
            double want = echo_seconds(params[k]) * (double)rates[r] + 100.0;
            double err = (double)at - want;
            if (fabs(err) > worst) worst = fabs(err);
            CFX_T_CHECK(fabs(err) <= 2.0, "echo %u Hz PARAM %.2f: first repeat at %u, expected %.1f (error %.1f samples)", rates[r], (double)params[k], at, want, err);
        }
    }
    printf("echo delay time accuracy: worst |error| %.1f samples over 5 rates x 7 times (peak of the filtered repeat, loop filter group delay included)\n", worst);
}

/* Tail length versus feedback: sine burst, peak of each repeat, ratio to the next, time to -60 dB. */
static void test_tail_vs_feedback(void) {
    const unsigned rate = 48000u, n = 40u * rate;
    static const float fbs[] = {0.25f, 0.5f, 0.7f, 0.8f};
    const float tp = 0.25f; /* delay time 0.19 s .. use PARAM 0.5 -> 0.375 s */
    (void)tp;
    const double T = echo_seconds(0.5);
    double prev_t60 = 0.0;
    for (unsigned k = 0; k < sizeof fbs / sizeof fbs[0]; ++k) {
        for (unsigned i = 0; i < n; ++i) edj_in[0][i] = edj_in[1][i] = 0.0f;
        for (unsigned i = 0; i < rate / 10u; ++i) edj_in[0][i] = edj_in[1][i] = 0.1f * (float)sin(6.283185307179586 * 300.0 * (double)i / (double)rate);
        struct cfx_t_ev ev[4] = {{0, CFX_P_COLOR, 0.0f}, {0, CFX_P_PARAM, 0.5f}, {0, CFX_P_FEEDBACK, fbs[k]}, {0, CFX_P_X1, 0.5f}};
        edj_run(CFX_ECHO, rate, ev, 4u, n, 512u);
        double g = (double)cfx_pwl(cfx_echo_fb_xy, 4u, fbs[k]);
        double p1 = 0, ratio_sum = 0.0;
        unsigned t60 = 0, nr = 0;
        double first = 0.0;
        for (unsigned r = 1; r < 400u; ++r) {
            unsigned a = (unsigned)((double)r * T * rate) - rate / 100u, b = a + (unsigned)(0.12 * rate);
            if (b >= n) break;
            double pk = 0.0;
            for (unsigned i = a; i < b; ++i) {
                double v = fabs((double)edj_out[0][i] - (double)edj_in[0][i]);
                if (v > pk) pk = v;
            }
            if (r == 1u) first = pk;
            else if (p1 > 0.0 && r <= 6u) { ratio_sum += pk / p1; ++nr; }
            if (!t60 && r > 1u && pk < first * 0.001) t60 = r;
            p1 = pk;
        }
        double ratio = nr ? ratio_sum / (double)nr : 0.0;
        double t60s = t60 ? (double)t60 * T : 1e9;
        double pred = g < 1.0 ? -3.0 / log10(g) * T : 1e9;
        printf("echo tail: FEEDBACK %.2f -> loop gain %.3f, repeat ratio %.3f (expected about %.3f), -60 dB after %.1f s (ideal %.1f s)\n", (double)fbs[k], g, ratio, g, t60s, pred);
        CFX_T_CHECK(fabs(ratio - g) < 0.06, "echo FEEDBACK %.2f: repeat ratio %.3f vs loop gain %.3f", (double)fbs[k], ratio, g);
        CFX_T_CHECK(t60s > prev_t60, "echo: tail does not lengthen with feedback (%.1f s after %.1f s)", t60s, prev_t60);
        CFX_T_CHECK(t60s < 1.25 * pred + 2.0 * T && t60s > 0.7 * pred - 2.0 * T, "echo FEEDBACK %.2f: -60 dB after %.1f s, ideal %.1f s", (double)fbs[k], t60s, pred);
        prev_t60 = t60s;
    }
}

/* COLOR back to the centre: the repeats ring out and decay, then it is dry; a reset clears it at once. */
static void test_ring_out(void) {
    const unsigned rate = 48000u, n = 14u * rate;
    cfx_t_gen_noise(edj_in[0], n, 0.5f, 55u);
    cfx_t_gen_noise(edj_in[1], n, 0.5f, 56u);
    for (unsigned i = rate; i < n; ++i) edj_in[0][i] = edj_in[1][i] = 0.0f; /* 1 s of noise, then silence */
    struct cfx_t_ev ev[4] = {{0, CFX_P_COLOR, 0.9f}, {0, CFX_P_PARAM, 0.5f}, {0, CFX_P_FEEDBACK, 0.5f}, {rate, CFX_P_COLOR, 0.5f}};
    edj_run(CFX_ECHO, rate, ev, 4u, n, 300u);
    double r1 = edj_rms(edj_out[0], rate + rate / 10u, rate + rate / 2u), r2 = edj_rms(edj_out[0], 2u * rate, 3u * rate), r3 = edj_rms(edj_out[0], 5u * rate, 6u * rate);
    float last = edj_peak(edj_out[0], 12u * rate, n);
    printf("echo ring-out: rms 0.1-0.5 s after COLOR returns %.4f, 1-2 s %.5f, 4-5 s %.6f, peak after 11 s %.2g\n", r1, r2, r3, (double)last);
    CFX_T_CHECK(r1 > 0.02, "echo: the repeats are cut when COLOR returns to the centre (rms %.4f)", r1);
    CFX_T_CHECK(r2 < r1 && r3 < r2, "echo: the tail does not decay");
    CFX_T_CHECK(last == 0.0f || last < 1.0e-6f, "echo: not dry after the tail (%.3g)", (double)last);
    /* the first sample after the colour moves is continuous: no cut of the running repeat */
    float step = fabsf(edj_out[0][rate + 1] - edj_out[0][rate]);
    CFX_T_CHECK(step < 0.3f, "echo: step %.3f when COLOR returns to the centre", (double)step);
}

/* Time glide: the repeats bend in pitch (down when the time grows, up when it shrinks), smoothly, then settle. */
static void test_glide_pitch(void) {
    const unsigned rate = 48000u, n = 9u * rate;
    for (int dir = 0; dir < 2; ++dir) {
        float p0 = dir ? 0.70f : 0.30f, p1 = dir ? 0.30f : 0.70f;
        cfx_t_gen_sine(edj_in[0], n, 1000.0, rate, 0.2f);
        cfx_t_gen_sine(edj_in[1], n, 1000.0, rate, 0.2f);
        struct cfx_t_ev ev[5] = {{0, CFX_P_COLOR, 1.0f}, {0, CFX_P_FEEDBACK, 0.0f}, {0, CFX_P_PARAM, p0}, {4u * rate, CFX_P_PARAM, p1}, {0, CFX_P_X1, 0.5f}};
        /* events must be sorted */
        struct cfx_t_ev s[5] = {ev[0], ev[1], ev[2], ev[4], ev[3]};
        edj_run(CFX_ECHO, rate, s, 5u, n, 225u);
        for (unsigned i = 0; i < n; ++i) edj_aux[0][i] = edj_out[0][i] - edj_in[0][i];
        double fmin_ = 1e9, fmax_ = 0.0;
        double worst_click = 0.0;
        for (unsigned w = 4u * rate; w + 4800u < 8u * rate; w += 2400u) {
            double f = edj_freq(edj_aux[0], w, w + 4800u, rate);
            if (f > 0.0 && f < fmin_) fmin_ = f;
            if (f > fmax_) fmax_ = f;
            double cr = edj_click_ratio(edj_aux[0], w, w + 4800u, dir ? 1000.0 * (1.0 + CFX_ECHO_VMAX) : 1000.0, rate);
            if (cr > worst_click) worst_click = cr;
        }
        double fsettled = edj_freq(edj_aux[0], 8u * rate, 9u * rate, rate);
        double fbefore = edj_freq(edj_aux[0], 3u * rate, 4u * rate - 2400u, rate);
        printf("echo time glide %s (%.2f s -> %.2f s): repeat pitch before %.1f Hz, during %.1f .. %.1f Hz, settled %.2f Hz, worst click ratio %.2f\n", dir ? "shorter" : "longer",
               echo_seconds(p0), echo_seconds(p1), fbefore, fmin_, fmax_, fsettled, worst_click);
        CFX_T_CHECK(fabs(fbefore - 1000.0) < 1.0 && fabs(fsettled - 1000.0) < 1.0, "echo glide: pitch not restored (%.2f, %.2f)", fbefore, fsettled);
        if (dir == 0) CFX_T_CHECK(fmin_ < 800.0, "echo glide: no pitch bend down (min %.1f Hz)", fmin_);
        else CFX_T_CHECK(fmax_ > 1250.0, "echo glide: no pitch bend up (max %.1f Hz)", fmax_);
        CFX_T_CHECK(worst_click < 1.2, "echo glide: click ratio %.2f (re the highest pitch reached)", worst_click);
    }
}

/* Ten minutes of audio with hold on: the loop neither decays nor grows. */
static void test_hold_ten_minutes(void) {
    const unsigned rate = 48000u;
    struct cfx_processor *p = edj_make(CFX_ECHO, 0, rate, 2u);
    if (!p) return;
    const unsigned musicn = 8u * rate;
    edj_music(edj_in[0], edj_in[1], musicn, rate);
    cfx_set_parameter(p, CFX_P_COLOR, 0.8f);
    cfx_set_parameter(p, CFX_P_PARAM, 0.37f); /* a fractional delay: hold rounds it to whole samples */
    cfx_set_parameter(p, CFX_P_FEEDBACK, 0.6f);
    cfx_set_parameter(p, CFX_P_X1, 1.0f); /* wow and flutter on: hold must fade them out */
    const unsigned T = (unsigned)(echo_seconds(0.37) * rate + 0.5);
    const unsigned win = (unsigned)(10u * rate / T) * T; /* whole loop periods, about 10 s */
    unsigned pos = 0, done = 0;
    double rms_hist[64];
    unsigned nw = 0;
    double e = 0.0, level_before = 0.0, level_after = 0.0, worst_step = 0.0;
    float peak = 0.0f, prev_wet = 0.0f;
    const unsigned engage = 6u * rate, total = 60u * 10u * rate + 8u * rate;
    unsigned wcount = 0;
    float wetbuf[225];
    while (done < total) {
        if (done == engage) cfx_set_parameter(p, CFX_P_HOLD, 1.0f);
        unsigned blk = 225u;
        const float *in[2] = {edj_in[0] + pos, edj_in[1] + pos};
        float *out[2] = {edj_out[0], edj_out[1]};
        if (pos + blk > musicn) blk = musicn - pos;
        cfx_process(p, in, out, blk);
        for (unsigned i = 0; i < blk; ++i) {
            float wet = edj_out[0][i] - in[0][i];
            wetbuf[i % 225u] = wet;
            double a = fabs((double)(wet - prev_wet));
            prev_wet = wet;
            unsigned t = done + i;
            if (t >= engage - rate && t < engage) level_before += (double)wet * wet;
            if (t >= engage + rate / 2u && t < engage + rate / 2u + rate) level_after += (double)wet * wet;
            if (t >= engage + 8u * rate) { /* settled: whole-period windows */
                e += (double)wet * wet;
                if (cfx_absf(wet) > peak) peak = cfx_absf(wet);
                if (++wcount == win) {
                    if (nw < 64u) rms_hist[nw++] = sqrt(e / (double)win);
                    e = 0.0;
                    wcount = 0;
                }
            }
            if (t >= engage && t < engage + 2u * rate && a > worst_step) worst_step = a;
        }
        done += blk;
        pos += blk;
        if (pos >= musicn) pos = 0;
    }
    double dev = 0.0;
    for (unsigned w = 1; w < nw; ++w) {
        double d = fabs(rms_hist[w] - rms_hist[0]) / rms_hist[0];
        if (d > dev) dev = d;
    }
    double surge = sqrt(level_after / (double)rate) / sqrt(level_before / (double)rate);
    printf("echo hold: %u windows of %.2f s, wet rms first %.6f last %.6f, worst relative deviation %.3g, peak %.4f; level 0.5 s after engage / 1 s before: %.3f\n", nw,
           (double)win / (double)rate, rms_hist[0], rms_hist[nw - 1u], dev, (double)peak, surge);
    CFX_T_CHECK(nw >= 59u, "echo hold: only %u windows", nw);
    CFX_T_CHECK(dev < 1.0e-4, "echo hold changes the level over ten minutes (deviation %.3g)", dev);
    CFX_T_CHECK(rms_hist[0] > 0.01, "echo hold: frozen loop is silent (%.5f)", rms_hist[0]);
    CFX_T_CHECK(surge < 1.6 && surge > 0.4, "echo hold: level jumps by %.2f when hold engages", surge);
    (void)wetbuf;
    /* hold off again: no surge above the held level, then it decays */
    cfx_set_parameter(p, CFX_P_HOLD, 0.0f);
    float rel_peak = 0.0f;
    for (unsigned b = 0; b < 40u * rate / 225u; ++b) {
        float z[225] = {0};
        const float *zin[2] = {z, z};
        float *out[2] = {edj_aux[0], edj_aux[1]};
        cfx_process(p, zin, out, 225u);
        if (b < 3u * rate / 225u) {
            float m = cfx_t_maxabs(edj_aux[0], 225u);
            if (m > rel_peak) rel_peak = m;
        }
    }
    float tail_last = cfx_t_maxabs(edj_aux[0], 225u);
    printf("echo hold release: peak in the first 3 s %.4f (held peak %.4f), level after 40 s %.2g\n", (double)rel_peak, (double)peak, (double)tail_last);
    CFX_T_CHECK(rel_peak < 1.5f * peak, "echo hold release surges: %.4f vs held %.4f", (double)rel_peak, (double)peak);
    CFX_T_CHECK(tail_last < 1.0e-4f, "echo: tail does not decay after hold release (%.3g)", (double)tail_last);
}

/* Feedback far beyond unity: bounded, finite, the self-oscillation level is limited. */
static void test_stability(void) {
    const unsigned rate = 48000u, n = 40u * rate;
    cfx_t_gen_noise(edj_in[0], n, 0.8f, 61u);
    cfx_t_gen_noise(edj_in[1], n, 0.8f, 62u);
    for (unsigned i = 4u * rate; i < n; ++i) edj_in[0][i] = edj_in[1][i] = 0.0f;
    struct cfx_t_ev ev[4] = {{0, CFX_P_COLOR, 1.0f}, {0, CFX_P_FEEDBACK, 1.0f}, {0, CFX_P_PARAM, 0.2f}, {0, CFX_P_LEVEL, 1.0f}};
    edj_run(CFX_ECHO, rate, ev, 4u, n, 512u);
    struct cfx_t_stat s = cfx_t_stat_of(edj_out[0], n);
    float held = edj_peak(edj_out[0], 30u * rate, n);
    printf("echo feedback 1.0 (+colour 0.10 = loop gain %.2f): peak %.3f, self-oscillation level after 26 s of silence %.3f, rms %.3f\n", 1.04 + 0.10, (double)s.peak, (double)held,
           edj_rms(edj_out[0], 30u * rate, n));
    CFX_T_CHECK(s.nonfinite == 0u && s.denormal == 0u, "echo unity feedback: non-finite or denormal samples");
    CFX_T_CHECK(s.peak < 4.0f && held < 3.0f, "echo unity feedback: unbounded (peak %.3f, held %.3f)", (double)s.peak, (double)held);
}

static void render(const char *name, const struct cfx_t_ev *ev, unsigned nev) {
    const unsigned rate = 48000u, n = 8u * rate;
    edj_music(edj_in[0], edj_in[1], n, rate);
    edj_run(CFX_ECHO, rate, ev, nev, n, 225u);
    char label[64];
    snprintf(label, sizeof label, "echo-%s", name);
    edj_report(label, edj_out[0], edj_out[1], edj_in[0], n, rate);
    edj_wav(label, edj_out[0], edj_out[1], n, rate);
}

static void test_renders(void) {
    const unsigned rate = 48000u;
    printf("listening renders (8 s music-like input, 48 kHz):\n");
    {
        struct cfx_t_ev ev[1] = {{0, CFX_P_COLOR, 0.5f}};
        render("centre", ev, 1u);
        /* the centre render must be the input, bit for bit */
        float d = cfx_t_maxdiff(edj_out[0], edj_in[0], 8u * rate);
        CFX_T_CHECK(d == 0.0f, "echo centre render differs from the input by %.3g", (double)d);
    }
    { struct cfx_t_ev ev[1] = {{0, CFX_P_COLOR, 0.0f}}; render("min", ev, 1u); }
    { struct cfx_t_ev ev[1] = {{0, CFX_P_COLOR, 1.0f}}; render("max", ev, 1u); }
    {
        static struct cfx_t_ev ev[200];
        unsigned k = 0;
        for (unsigned i = 0; i < 160u; ++i) { /* 0 -> 1 -> 0 over 8 s */
            float t = (float)i / 159.0f;
            ev[k++] = (struct cfx_t_ev){(uint64_t)i * (8u * rate / 160u), CFX_P_COLOR, t < 0.5f ? 2.0f * t : 2.0f - 2.0f * t};
        }
        render("sweep", ev, k);
    }
    { struct cfx_t_ev ev[2] = {{0, CFX_P_COLOR, 0.85f}, {0, CFX_P_PARAM, 0.12f}}; render("param-short", ev, 2u); }
    { struct cfx_t_ev ev[2] = {{0, CFX_P_COLOR, 0.85f}, {0, CFX_P_PARAM, 0.92f}}; render("param-long", ev, 2u); }
    { struct cfx_t_ev ev[3] = {{0, CFX_P_COLOR, 0.15f}, {0, CFX_P_PARAM, 0.5f}, {0, CFX_P_FEEDBACK, 0.88f}}; render("dark-feedback", ev, 3u); }
    {
        static struct cfx_t_ev ev[100];
        unsigned k = 0;
        ev[k++] = (struct cfx_t_ev){0, CFX_P_COLOR, 0.8f};
        ev[k++] = (struct cfx_t_ev){0, CFX_P_PARAM, 0.5f};
        ev[k++] = (struct cfx_t_ev){(uint64_t)rate / 2u + 480u, CFX_P_HOLD, 1.0f}; /* just after the kick at 0.5 s: the transient is in the loop */
        ev[k++] = (struct cfx_t_ev){(uint64_t)5u * rate, CFX_P_HOLD, 0.0f};
        render("hold", ev, k);
        /* the held loop repeats the captured bar: the output must be periodic with the loop length */
        unsigned T = (unsigned)(echo_seconds(0.5) * rate + 0.5);
        double diff = 0.0, ref = 0.0;
        for (unsigned i = 2u * rate; i < 2u * rate + 20000u; ++i) {
            double wa = (double)edj_out[0][i] - (double)edj_in[0][i], wb = (double)edj_out[0][i + T] - (double)edj_in[0][i + T];
            diff += (wa - wb) * (wa - wb);
            ref += wa * wa;
        }
        printf("  hold render: wet periodic with the loop (relative difference one loop later %.2g)\n", sqrt(diff / (ref + 1e-30)));
        CFX_T_CHECK(sqrt(diff / (ref + 1e-30)) < 1.0e-3, "echo hold render is not periodic with the loop");
    }
    {
        static struct cfx_t_ev ev[100];
        unsigned k = 0;
        ev[k++] = (struct cfx_t_ev){0, CFX_P_COLOR, 0.85f};
        for (unsigned i = 0; i < 80u; ++i) ev[k++] = (struct cfx_t_ev){(uint64_t)i * (8u * rate / 80u), CFX_P_PARAM, 0.15f + 0.7f * (float)i / 79.0f};
        render("timebend", ev, k);
    }
    { struct cfx_t_ev ev[3] = {{0, CFX_P_COLOR, 0.85f}, {0, CFX_P_X1, 1.0f}, {0, CFX_P_X0, 0.9f}}; render("wow-spread", ev, 3u); }
}

int main(void) {
    printf("struct sizes: cfx_echo %zu bytes (two 1 s lines of %u floats + state); union cfx_any %zu bytes\n", sizeof(struct cfx_echo), CFX_TAPE_LONG_LEN, sizeof(union cfx_any));
    struct cfx_t_opts o = cfx_t_opts_default();
    o.neutral_centre = 1;
    o.neutral_tol = 0.0f; /* exactly dry: the send is 0 in the neutral band and the lines are empty */
    cfx_t_conformance(CFX_ECHO, &o);
    edj_t_curve(&cfg);
    edj_t_clicks(&cfg);
    edj_t_independence_mono(&cfg);
    edj_t_extremes(&cfg, 8.0f);
    edj_t_hostile_neutral(&cfg);
    test_time_accuracy();
    test_tail_vs_feedback();
    test_ring_out();
    test_glide_pitch();
    test_stability();
    test_hold_ten_minutes();
    test_renders();
    {
        struct cfx_t_ev w[8] = {{0, CFX_P_COLOR, 1.0f}, {0, CFX_P_FEEDBACK, 1.0f}, {0, CFX_P_PARAM, 0.9f}, {0, CFX_P_X1, 1.0f}, {0, CFX_P_X0, 1.0f}, {0, CFX_P_LEVEL, 1.0f}};
        edj_cpu(CFX_ECHO, w, 6u, "echo worst case (colour max, feedback max, wow, spread)", 10.0);
    }
    return cfx_t_done("test_cfx_echo");
}
