/* Tests of DUB ECHO (cfx_dub_echo.h): conformance, control curves, delay-time accuracy at every rate and type, tail length versus
 * feedback per type, darkening of the repeats, distinct characters, pre / post filter and HF control, controlled self-oscillation,
 * ring-out, time glide, hold over ten minutes per type, stereo independence, mono, extremes, CPU, listening renders. */
#define _POSIX_C_SOURCE 200809L
#include "test_cfx_edj_common.h"

static const struct cfx_t_ev base_none[1] = {{0, CFX_P_COLOR, 0.5f}};
static const struct edj_cfg cfg = {CFX_DUB_ECHO, "dub_echo", base_none, 1u, 1.5};
static const char *const type_name[3] = {"digital", "tape", "analog"};
static const float type_val[3] = {0.0f, 0.5f, 1.0f};

static double dub_seconds(float param) { return (double)cfx_pwl(cfx_dub_time_xy, 5u, param); }

/* Magnitude of the loop's linear filters at f (one-pole high-pass and one or two low-passes), for the expected repeat ratio. */
static double loop_response(unsigned ty, double f, unsigned rate, double tilt) {
    const struct cfx_dub_voice *v = &cfx_dub_voices[ty];
    double a1 = 1.0 - exp(-6.283185307179586 * v->lp_hz * tilt / (double)rate), a2 = 1.0 - exp(-6.283185307179586 * v->lp2_hz * tilt / (double)rate);
    double ah = 1.0 - exp(-6.283185307179586 * v->hp_hz / (double)rate);
    double w = 6.283185307179586 * f / (double)rate;
    /* a one-pole y += a (x - y) has H = a / (1 - (1 - a) e^{-jw}); the high-pass is 1 - H */
    double re1 = 1.0 - (1.0 - a1) * cos(w), im1 = (1.0 - a1) * sin(w);
    double re2 = 1.0 - (1.0 - a2) * cos(w), im2 = (1.0 - a2) * sin(w);
    double reh = 1.0 - (1.0 - ah) * cos(w), imh = (1.0 - ah) * sin(w);
    double lp1 = a1 / sqrt(re1 * re1 + im1 * im1), lp2 = a2 / sqrt(re2 * re2 + im2 * im2);
    double dh = reh * reh + imh * imh; /* H = ah (reh + j imh) / dh ... (1/(reh - j imh)) */
    double hre = ah * reh / dh, him = -ah * imh / dh;
    double hp = sqrt((1.0 - hre) * (1.0 - hre) + him * him);
    return lp1 * lp2 * hp;
}

/* An impulse comes back at the delay length, at every rate and every type, for the whole range. */
static void test_time_accuracy(void) {
    static const unsigned rates[] = {22050u, 44100u, 48000u, 88200u, 96000u};
    static const float params[] = {0.0f, 0.1f, 0.25f, 0.5f, 0.75f, 0.9f, 1.0f};
    double worst[3] = {0, 0, 0};
    for (unsigned ty = 0; ty < 3u; ++ty) {
        for (unsigned r = 0; r < 5u; ++r) {
            for (unsigned k = 0; k < sizeof params / sizeof params[0]; ++k) {
                unsigned n = rates[r] * 2u;
                memset(edj_in[0], 0, (size_t)n * sizeof(float));
                memset(edj_in[1], 0, (size_t)n * sizeof(float));
                edj_in[0][100] = 0.5f;
                edj_in[1][100] = 0.5f;
                struct cfx_t_ev ev[4] = {{0, CFX_P_COLOR, 1.0f}, {0, CFX_P_PARAM, params[k]}, {0, CFX_P_FEEDBACK, 0.0f}, {0, CFX_P_TYPE, type_val[ty]}};
                edj_run(CFX_DUB_ECHO, rates[r], ev, 4u, n, 512u);
                unsigned at = 0;
                float best = 0.0f;
                for (unsigned i = 200; i < n; ++i) {
                    float v = fabsf(edj_out[0][i] - edj_in[0][i]);
                    if (v > best) { best = v; at = i; }
                }
                double want = dub_seconds(params[k]) * (double)rates[r] + 100.0;
                double err = (double)at - want;
                double allow = (ty == 0 ? 2.5 : (ty == 1 ? 5.0 : 11.0)) * (double)rates[r] / 48000.0 + 1.0 /* group delay of the loop poles */
                               + (cfx_dub_voices[ty].wow_ms + cfx_dub_voices[ty].flut_ms) * 0.001 * (double)rates[r]; /* wow and flutter swing the delay */
                if (fabs(err) > worst[ty]) worst[ty] = fabs(err);
                CFX_T_CHECK(fabs(err) <= allow, "dub %s %u Hz LENGTH %.2f: first repeat at %u, expected %.1f (error %.1f, allowed %.1f)", type_name[ty], rates[r], (double)params[k], at, want, err, allow);
            }
        }
        printf("dub delay time accuracy, %s: worst |error| %.1f samples over 5 rates x 7 lengths (peak of the filtered repeat, loop filter group delay included)\n", type_name[ty], worst[ty]);
    }
}

/* Tail length versus feedback per type: repeat ratio against loop gain times the loop filters' response, time to -60 dB. */
static void test_tail_vs_feedback(void) {
    const unsigned rate = 48000u, n = 40u * rate;
    static const float fbs[] = {0.25f, 0.5f, 0.7f, 0.8f};
    const double T = dub_seconds(0.5);
    for (unsigned ty = 0; ty < 3u; ++ty) {
        double prev_t60 = 0.0;
        for (unsigned k = 0; k < sizeof fbs / sizeof fbs[0]; ++k) {
            for (unsigned i = 0; i < n; ++i) edj_in[0][i] = edj_in[1][i] = 0.0f;
            for (unsigned i = 0; i < rate / 10u; ++i) edj_in[0][i] = edj_in[1][i] = 0.1f * (float)sin(6.283185307179586 * 300.0 * (double)i / (double)rate);
            struct cfx_t_ev ev[5] = {{0, CFX_P_COLOR, 0.0f}, {0, CFX_P_PARAM, 0.5f}, {0, CFX_P_FEEDBACK, fbs[k]}, {0, CFX_P_TYPE, type_val[ty]}, {0, CFX_P_TONE, 0.5f}};
            edj_run(CFX_DUB_ECHO, rate, ev, 5u, n, 512u);
            double g = (double)cfx_pwl(cfx_dub_fb_xy, 5u, fbs[k]);
            /* colour 0 tilts the low-pass by 2^-0.7: use the response at the tilted corners */
            double h = loop_response(ty, 300.0, rate, 0.6156); /* COLOR 0 tilts the loop low-passes by 2^-0.7 */
            double gl = g * h;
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
            double pred = gl < 1.0 ? -3.0 / log10(gl) * T : 1e9;
            printf("dub tail (%s): FEEDBACK %.2f -> loop gain %.3f x filters %.3f = %.3f, repeat ratio %.3f, -60 dB after %.1f s (ideal %.1f s)\n", type_name[ty], (double)fbs[k], g, h,
                   gl, ratio, t60s, pred);
            CFX_T_CHECK(fabs(ratio - gl) < 0.05, "dub %s FEEDBACK %.2f: repeat ratio %.3f vs expected %.3f", type_name[ty], (double)fbs[k], ratio, gl);
            CFX_T_CHECK(t60s > prev_t60, "dub %s: tail does not lengthen with feedback (%.1f s after %.1f s)", type_name[ty], t60s, prev_t60);
            CFX_T_CHECK(t60s < 1.3 * pred + 2.0 * T && t60s > 0.7 * pred - 2.0 * T, "dub %s FEEDBACK %.2f: -60 dB after %.1f s, ideal %.1f s", type_name[ty], (double)fbs[k], t60s, pred);
            prev_t60 = t60s;
        }
    }
}

/* Repeats darken as they decay; the three types differ in colour and in saturation; HF control and filters do what they say. */
static double band_hf_ratio_db(const float *x, unsigned a, unsigned b, unsigned rate) {
    double bands[3];
    edj_bands(x + a, b - a, rate, bands);
    return bands[2] - bands[1];
}
static void test_character(void) {
    const unsigned rate = 48000u, n = 6u * rate;
    const double T = dub_seconds(0.5);
    double hf[3] = {0, 0, 0}, thd[3] = {0, 0, 0}, dark[3];
    for (unsigned ty = 0; ty < 3u; ++ty) {
        /* a noise burst; the HF share (above 3 kHz relative to the mid band) of repeat 1 .. 4 */
        for (unsigned i = 0; i < n; ++i) edj_in[0][i] = edj_in[1][i] = 0.0f;
        cfx_t_gen_noise(edj_in[0], rate / 20u, 0.3f, 1u);
        for (unsigned i = 0; i < rate / 20u; ++i) edj_in[1][i] = edj_in[0][i];
        struct cfx_t_ev ev[5] = {{0, CFX_P_COLOR, 0.8f}, {0, CFX_P_PARAM, 0.5f}, {0, CFX_P_FEEDBACK, 0.75f}, {0, CFX_P_TYPE, type_val[ty]}, {0, CFX_P_TONE, 0.5f}};
        edj_run(CFX_DUB_ECHO, rate, ev, 5u, n, 512u);
        double hfk[4];
        for (unsigned r = 1; r <= 4u; ++r) {
            unsigned a = (unsigned)((double)r * T * rate) - 100u;
            hfk[r - 1u] = band_hf_ratio_db(edj_out[0], a, a + rate / 10u, rate);
        }
        hf[ty] = hfk[0];
        dark[ty] = hfk[0] - hfk[3];
        printf("dub character %s: HF share (>3 kHz vs 0.3-3 kHz) of repeats 1..4: %.1f %.1f %.1f %.1f dB (darkens by %.1f dB over 3 repeats)\n", type_name[ty], hfk[0], hfk[1], hfk[2], hfk[3], dark[ty]);
        CFX_T_CHECK(dark[ty] > 2.5, "dub %s: repeats do not darken as they decay (%.1f dB)", type_name[ty], dark[ty]);
        /* saturation: a loud 440 Hz sine, third harmonic of the first repeat relative to the fundamental */
        cfx_t_gen_sine(edj_in[0], n, 440.0, rate, 0.9f);
        cfx_t_gen_sine(edj_in[1], n, 440.0, rate, 0.9f);
        for (unsigned i = rate / 2u; i < n; ++i) edj_in[0][i] = edj_in[1][i] = 0.0f;
        struct cfx_t_ev ev2[6] = {{0, CFX_P_COLOR, 1.0f}, {0, CFX_P_PARAM, 0.5f}, {0, CFX_P_FEEDBACK, 0.0f}, {0, CFX_P_TYPE, type_val[ty]}, {0, CFX_P_TONE, 1.0f}, {0, CFX_P_LEVEL, 1.0f}};
        edj_run(CFX_DUB_ECHO, rate, ev2, 6u, n, 512u);
        unsigned a = (unsigned)(T * rate) + rate / 10u, len = rate / 4u; /* inside the first repeat of the burst */
        double w1 = 6.283185307179586 * 440.0 / rate, w3 = 3.0 * w1, s1r = 0, s1i = 0, s3r = 0, s3i = 0;
        for (unsigned i = 0; i < len; ++i) {
            double v = (double)edj_out[0][a + i] - 0.0;
            s1r += v * cos(w1 * (a + i)); s1i += v * sin(w1 * (a + i));
            s3r += v * cos(w3 * (a + i)); s3i += v * sin(w3 * (a + i));
        }
        thd[ty] = 20.0 * log10(sqrt(s3r * s3r + s3i * s3i) / (sqrt(s1r * s1r + s1i * s1i) + 1e-12) + 1e-12);
        printf("dub character %s: 3rd harmonic of the first repeat of a loud sine %.1f dB re fundamental\n", type_name[ty], thd[ty]);
    }
    CFX_T_CHECK(hf[0] > hf[1] + 1.0 && hf[1] > hf[2] + 1.0, "dub types are not ordered digital > tape > analog in brightness (%.1f, %.1f, %.1f dB)", hf[0], hf[1], hf[2]);
    CFX_T_CHECK(thd[2] > thd[1] + 3.0 && thd[1] > thd[0] + 3.0, "dub types are not ordered digital < tape < analog in saturation (%.1f, %.1f, %.1f dB)", thd[0], thd[1], thd[2]);
}

static void test_filters(void) {
    const unsigned rate = 48000u, n = 4u * rate;
    cfx_t_gen_noise(edj_in[0], n, 0.3f, 91u);
    cfx_t_gen_noise(edj_in[1], n, 0.3f, 92u);
    for (unsigned i = rate / 20u; i < n; ++i) edj_in[0][i] = edj_in[1][i] = 0.0f;
    cfx_t_gen_noise(edj_in[1], rate / 20u, 0.3f, 92u);
    const unsigned T = (unsigned)(dub_seconds(0.5) * rate);
    double base[3];
    /* knob settings: 0.5 off, 0.0 low-pass closed, 1.0 band-pass up high ; pre = X0, post = X1, HF = TONE */
    const struct { const char *label; int id; float v; } cases[] = {
        {"off", CFX_P_X0, 0.5f}, {"pre 0.0 (low-pass 250 Hz)", CFX_P_X0, 0.0f}, {"pre 1.0 (band-pass 4 kHz)", CFX_P_X0, 1.0f},
        {"post 0.0 (low-pass 250 Hz)", CFX_P_X1, 0.0f}, {"post 1.0 (band-pass 4 kHz)", CFX_P_X1, 1.0f}, {"HF control 0.0", CFX_P_TONE, 0.0f}, {"HF control 1.0", CFX_P_TONE, 1.0f}};
    for (unsigned c = 0; c < sizeof cases / sizeof cases[0]; ++c) {
        struct cfx_t_ev ev[5] = {{0, CFX_P_COLOR, 0.8f}, {0, CFX_P_PARAM, 0.5f}, {0, CFX_P_FEEDBACK, 0.4f}, {0, CFX_P_TYPE, 0.5f}, {0, cases[c].id, cases[c].v}};
        edj_run(CFX_DUB_ECHO, rate, ev, 5u, n, 512u);
        for (unsigned i = 0; i < n; ++i) edj_aux[0][i] = edj_out[0][i] - edj_in[0][i];
        double b[3];
        edj_bands(edj_aux[0] + T - 200u, T, rate, b);
        if (c == 0) memcpy(base, b, sizeof b);
        printf("dub filter %-28s: first repeat bands <300 %.1f / 300-3k %.1f / >3k %.1f dB (off: %.1f / %.1f / %.1f)\n", cases[c].label, b[0], b[1], b[2], base[0], base[1], base[2]);
        if (c == 1 || c == 3) CFX_T_CHECK(b[2] < base[2] - 10.0 && b[1] < base[1] - 3.0, "dub %s: no low-pass effect", cases[c].label);
        if (c == 2 || c == 4) CFX_T_CHECK(b[0] < base[0] - 10.0, "dub %s: lows not removed (%.1f vs %.1f)", cases[c].label, b[0], base[0]);
        if (c == 5) CFX_T_CHECK(b[2] < base[2] - 3.0, "dub HF control 0 does not darken the repeats");
        if (c == 6) CFX_T_CHECK(b[2] > base[2] + 2.0, "dub HF control 1 does not brighten the repeats");
    }
    /* a knob just off the centre is nearly transparent (the engagement is smooth) */
    struct cfx_t_ev ev[5] = {{0, CFX_P_COLOR, 0.8f}, {0, CFX_P_PARAM, 0.5f}, {0, CFX_P_FEEDBACK, 0.4f}, {0, CFX_P_TYPE, 0.5f}, {0, CFX_P_X0, 0.502f}};
    edj_run(CFX_DUB_ECHO, rate, ev, 5u, n, 512u);
    for (unsigned i = 0; i < n; ++i) edj_aux[0][i] = edj_out[0][i] - edj_in[0][i];
    double b[3];
    edj_bands(edj_aux[0] + T - 200u, T, rate, b);
    CFX_T_CHECK(fabs(b[2] - base[2]) < 1.0 && fabs(b[0] - base[0]) < 1.0, "dub pre-filter just off the centre changes the sound by %.2f / %.2f dB", b[0] - base[0], b[2] - base[2]);
}

/* Controlled self-oscillation: FEEDBACK at the top rings on with a bounded level in every type; below it decays. */
static void test_self_oscillation(void) {
    const unsigned rate = 48000u, n = 40u * rate;
    for (unsigned ty = 0; ty < 3u; ++ty) {
        for (unsigned fi = 0; fi < 3u; ++fi) {
            static const float fbv[3] = {0.85f, 0.95f, 1.0f};
            cfx_t_gen_noise(edj_in[0], n, 0.8f, 61u);
            cfx_t_gen_noise(edj_in[1], n, 0.8f, 62u);
            for (unsigned i = 4u * rate; i < n; ++i) edj_in[0][i] = edj_in[1][i] = 0.0f;
            struct cfx_t_ev ev[6] = {{0, CFX_P_COLOR, 1.0f}, {0, CFX_P_FEEDBACK, fbv[fi]}, {0, CFX_P_PARAM, 0.2f}, {0, CFX_P_LEVEL, 1.0f}, {0, CFX_P_TYPE, type_val[ty]}, {0, CFX_P_TONE, 0.5f}};
            edj_run(CFX_DUB_ECHO, rate, ev, 6u, n, 512u);
            struct cfx_t_stat s = cfx_t_stat_of(edj_out[0], n);
            float held = edj_peak(edj_out[0], 30u * rate, n);
            printf("dub %s FEEDBACK %.2f (loop gain %.2f): peak %.3f, level after 26 s of silence %.4f\n", type_name[ty], (double)fbv[fi], (double)cfx_pwl(cfx_dub_fb_xy, 5u, fbv[fi]), (double)s.peak, (double)held);
            CFX_T_CHECK(s.nonfinite == 0u && s.denormal == 0u, "dub %s: non-finite or denormal samples at FEEDBACK %.2f", type_name[ty], (double)fbv[fi]);
            CFX_T_CHECK(s.peak < 4.0f && held < 2.5f, "dub %s FEEDBACK %.2f: unbounded (peak %.3f, held %.3f)", type_name[ty], (double)fbv[fi], (double)s.peak, (double)held);
            if (fi == 0u) CFX_T_CHECK(held < 1.0e-3f, "dub %s FEEDBACK 0.85 does not decay (%.4f)", type_name[ty], (double)held);
            if (fi == 2u) CFX_T_CHECK(held > 0.02f, "dub %s FEEDBACK 1.0 does not self-oscillate (%.4f)", type_name[ty], (double)held);
        }
    }
}

/* COLOR back to the centre: the repeats ring out and decay, then it is dry. */
static void test_ring_out(void) {
    const unsigned rate = 48000u, n = 14u * rate;
    cfx_t_gen_noise(edj_in[0], n, 0.5f, 55u);
    cfx_t_gen_noise(edj_in[1], n, 0.5f, 56u);
    for (unsigned i = rate; i < n; ++i) edj_in[0][i] = edj_in[1][i] = 0.0f;
    struct cfx_t_ev ev[4] = {{0, CFX_P_COLOR, 0.9f}, {0, CFX_P_PARAM, 0.5f}, {0, CFX_P_FEEDBACK, 0.5f}, {rate, CFX_P_COLOR, 0.5f}};
    edj_run(CFX_DUB_ECHO, rate, ev, 4u, n, 300u);
    double r1 = edj_rms(edj_out[0], rate + rate / 10u, rate + rate / 2u), r2 = edj_rms(edj_out[0], 2u * rate, 3u * rate), r3 = edj_rms(edj_out[0], 5u * rate, 6u * rate);
    float last = edj_peak(edj_out[0], 12u * rate, n);
    printf("dub ring-out: rms 0.1-0.5 s after COLOR returns %.4f, 1-2 s %.5f, 4-5 s %.6f, peak after 11 s %.2g\n", r1, r2, r3, (double)last);
    CFX_T_CHECK(r1 > 0.02, "dub: the repeats are cut when COLOR returns to the centre (rms %.4f)", r1);
    CFX_T_CHECK(r2 < r1 && r3 < r2, "dub: the tail does not decay");
    CFX_T_CHECK(last < 1.0e-6f, "dub: not dry after the tail (%.3g)", (double)last);
}

/* Time glide per type: pitch bend of the repeats, no clicks, pitch restored. */
static void test_glide_pitch(void) {
    const unsigned rate = 48000u, n = 9u * rate;
    for (unsigned ty = 0; ty < 3u; ++ty) {
        for (int dir = 0; dir < 2; ++dir) {
            float p0 = dir ? 0.70f : 0.30f, p1 = dir ? 0.30f : 0.70f;
            cfx_t_gen_sine(edj_in[0], n, 1000.0, rate, 0.2f);
            cfx_t_gen_sine(edj_in[1], n, 1000.0, rate, 0.2f);
            struct cfx_t_ev ev[7] = {{0, CFX_P_COLOR, 1.0f}, {0, CFX_P_FEEDBACK, 0.0f}, {0, CFX_P_PARAM, p0}, {0, CFX_P_TYPE, type_val[ty]}, {0, CFX_P_TONE, 1.0f},
                                     {0, CFX_P_X0, 0.5f}, {4u * rate, CFX_P_PARAM, p1}};
            edj_run(CFX_DUB_ECHO, rate, ev, 7u, n, 225u);
            for (unsigned i = 0; i < n; ++i) edj_aux[0][i] = edj_out[0][i] - edj_in[0][i];
            double fmin_ = 1e9, fmax_ = 0.0, worst_click = 0.0;
            for (unsigned w = 4u * rate; w + 4800u < 8u * rate; w += 2400u) {
                double f = edj_freq(edj_aux[0], w, w + 4800u, rate);
                if (f > 0.0 && f < fmin_) fmin_ = f;
                if (f > fmax_) fmax_ = f;
                double cr = edj_click_ratio(edj_aux[0], w, w + 4800u, dir ? 1000.0 * (1.0 + cfx_dub_voices[ty].vmax) : 1000.0, rate);
                if (cr > worst_click) worst_click = cr;
            }
            double fsettled = edj_freq(edj_aux[0], 8u * rate, 9u * rate, rate);
            printf("dub time glide %s %s (%.2f s -> %.2f s): repeat pitch %.1f .. %.1f Hz, settled %.2f Hz, worst click ratio %.2f\n", type_name[ty], dir ? "shorter" : "longer", dub_seconds(p0),
                   dub_seconds(p1), fmin_, fmax_, fsettled, worst_click);
            CFX_T_CHECK(fabs(fsettled - 1000.0) < 1.5, "dub glide: pitch not restored (%.2f)", fsettled);
            if (dir == 0) CFX_T_CHECK(fmin_ < 880.0, "dub %s glide: no pitch bend down (min %.1f Hz)", type_name[ty], fmin_);
            else CFX_T_CHECK(fmax_ > 1130.0, "dub %s glide: no pitch bend up (max %.1f Hz)", type_name[ty], fmax_);
            CFX_T_CHECK(worst_click < 1.2, "dub %s glide: click ratio %.2f (re the highest pitch reached)", type_name[ty], worst_click);
        }
    }
}

/* A type change in the middle of a delay-time glide must not step the glide dynamics: the delay's speed (state v) is the time derivative
 * of the delay, its change per sample the acceleration, and the jump of that acceleration the jerk. The old code set the glide time
 * constant and the speed lag the instant the type changed: the acceleration target jumped, a visible jerk spike. Now they move through
 * the same 60 ms smoother as every other voice value, so the largest jerk around the change stays at the glide's own level. */
static void test_type_change_during_glide(void) {
    const unsigned rate = 48000u, tmove = rate / 5u, total = 3u * rate;
    static const unsigned from_to[4][2] = {{1u, 2u}, {1u, 0u}, {2u, 0u}, {0u, 2u}};
    static const unsigned after_ms[4] = {160u, 160u, 160u, 90u}; /* the change comes this long after the delay move starts */
    /* measured once, jerk added by the change: smoothed 9e-8, 9e-8, 2e-7, 1.0e-6; the old immediate switch 3.0e-6, 1.4e-4, 4.5e-4, 1.2e-5 */
    static const double limit[4] = {4.0e-7, 4.0e-7, 6.0e-7, 2.5e-6};
    static double jerk_run[2][4800];
    for (unsigned k = 0; k < 4u; ++k) {
        const unsigned tswitch = tmove + after_ms[k] * (rate / 1000u);
        double vsw = 0.0, arrive = 0.0;
        for (unsigned run = 0; run < 2u; ++run) { /* run 0: the control, no type change; run 1: the type changes during the glide */
            struct cfx_processor *p = edj_make(CFX_DUB_ECHO, 0, rate, 2u);
            if (!p) return;
            const struct cfx_dub_echo *e = (const struct cfx_dub_echo *)p;
            cfx_set_parameter(p, CFX_P_COLOR, 1.0f);
            cfx_set_parameter(p, CFX_P_TYPE, type_val[from_to[k][0]]);
            cfx_set_parameter(p, CFX_P_PARAM, 0.50f);
            static float z[1];
            double vprev = 0.0, aprev = 0.0;
            for (unsigned i = 0; i < total; ++i) {
                if (i == tmove) cfx_set_parameter(p, CFX_P_PARAM, 0.52f);
                if (run == 1u && i == tswitch) cfx_set_parameter(p, CFX_P_TYPE, type_val[from_to[k][1]]);
                const float *in[2] = {z, z};
                float *out[2] = {edj_aux[0], edj_aux[1]};
                cfx_process(p, in, out, 1u);
                const double v = e->st[0].v, a = v - vprev;
                if (i >= tswitch - 2u && i < tswitch + 4800u - 2u) jerk_run[run][i - (tswitch - 2u)] = fabs(a - aprev);
                if (run == 1u && i == tswitch) vsw = v;
                vprev = v;
                aprev = a;
            }
            if (run == 1u) arrive = fabs(e->st[0].d - e->st[0].dt);
        }
        /* the glide's own jerk (control) is subtracted: what is left is what the type change added in the 100 ms after it */
        double added = 0.0, own = 0.0;
        for (unsigned i = 0; i < 4800u; ++i) {
            double d = fabs(jerk_run[1][i] - jerk_run[0][i]);
            if (d > added) added = d;
            if (jerk_run[0][i] > own) own = jerk_run[0][i];
        }
        printf("dub type change %s -> %s during a glide (speed %.4f at the change): jerk added by the change %.3g (the glide's own %.3g)\n", type_name[from_to[k][0]],
               type_name[from_to[k][1]], vsw, added, own);
        CFX_T_CHECK(fabs(vsw) > 0.02, "dub type change %u: the glide is not running at the change (speed %.4f)", k, vsw);
        CFX_T_CHECK(added < limit[k], "dub type change %s -> %s: glide acceleration steps (jerk added %.3g)", type_name[from_to[k][0]], type_name[from_to[k][1]], added);
        CFX_T_CHECK(arrive < 0.01, "dub type change %u: glide did not arrive (%.4f samples short)", k, arrive);
    }
}

/* Ten minutes of audio with hold on, for each type: the loop neither decays nor grows. */
static void test_hold_ten_minutes(unsigned ty) {
    const unsigned rate = 48000u;
    struct cfx_processor *p = edj_make(CFX_DUB_ECHO, 0, rate, 2u);
    if (!p) return;
    const unsigned musicn = 8u * rate;
    edj_music(edj_in[0], edj_in[1], musicn, rate);
    cfx_set_parameter(p, CFX_P_COLOR, 0.8f);
    cfx_set_parameter(p, CFX_P_PARAM, 0.37f);
    cfx_set_parameter(p, CFX_P_FEEDBACK, 0.6f);
    cfx_set_parameter(p, CFX_P_TYPE, type_val[ty]);
    cfx_set_parameter(p, CFX_P_X0, 0.3f); /* pre-filter on */
    cfx_set_parameter(p, CFX_P_X1, 0.7f); /* post-filter on */
    const unsigned T = (unsigned)(dub_seconds(0.37) * rate + 0.5);
    const unsigned win = (unsigned)(10u * rate / T) * T;
    unsigned pos = 0, done = 0, nw = 0, wcount = 0;
    double rms_hist[64], e = 0.0, level_before = 0.0, level_after = 0.0;
    float peak = 0.0f;
    const unsigned engage = 6u * rate, total = 60u * 10u * rate + 8u * rate;
    while (done < total) {
        if (done == engage) cfx_set_parameter(p, CFX_P_HOLD, 1.0f);
        unsigned blk = 225u;
        const float *in[2] = {edj_in[0] + pos, edj_in[1] + pos};
        float *out[2] = {edj_out[0], edj_out[1]};
        if (pos + blk > musicn) blk = musicn - pos;
        cfx_process(p, in, out, blk);
        for (unsigned i = 0; i < blk; ++i) {
            float wet = edj_out[0][i] - in[0][i];
            unsigned t = done + i;
            if (t >= engage - rate && t < engage) level_before += (double)wet * wet;
            if (t >= engage + rate / 2u && t < engage + rate / 2u + rate) level_after += (double)wet * wet;
            if (t >= engage + 8u * rate) {
                e += (double)wet * wet;
                if (cfx_absf(wet) > peak) peak = cfx_absf(wet);
                if (++wcount == win) {
                    if (nw < 64u) rms_hist[nw++] = sqrt(e / (double)win);
                    e = 0.0;
                    wcount = 0;
                }
            }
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
    printf("dub hold (%s): %u windows of %.2f s, wet rms first %.6f last %.6f, worst relative deviation %.3g, peak %.4f; level after engage / before: %.3f\n", type_name[ty], nw,
           (double)win / (double)rate, rms_hist[0], rms_hist[nw - 1u], dev, (double)peak, surge);
    CFX_T_CHECK(nw >= 59u, "dub hold: only %u windows", nw);
    CFX_T_CHECK(dev < 1.0e-4, "dub %s hold changes the level over ten minutes (deviation %.3g)", type_name[ty], dev);
    CFX_T_CHECK(rms_hist[0] > 0.005, "dub %s hold: frozen loop is silent (%.5f)", type_name[ty], rms_hist[0]);
    CFX_T_CHECK(surge < 1.6 && surge > 0.3, "dub %s hold: level jumps by %.2f when hold engages", type_name[ty], surge);
    cfx_set_parameter(p, CFX_P_HOLD, 0.0f);
    float rel_peak = 0.0f, tail_last = 0.0f;
    for (unsigned b = 0; b < 40u * rate / 225u; ++b) {
        float z[225] = {0};
        const float *zin[2] = {z, z};
        float *out[2] = {edj_aux[0], edj_aux[1]};
        cfx_process(p, zin, out, 225u);
        float m = cfx_t_maxabs(edj_aux[0], 225u);
        if (b < 3u * rate / 225u && m > rel_peak) rel_peak = m;
        tail_last = m;
    }
    CFX_T_CHECK(rel_peak < 1.5f * peak, "dub %s hold release surges: %.4f vs held %.4f", type_name[ty], (double)rel_peak, (double)peak);
    CFX_T_CHECK(tail_last < 1.0e-4f, "dub %s: tail does not decay after hold release (%.3g)", type_name[ty], (double)tail_last);
}

static void render(const char *name, const struct cfx_t_ev *ev, unsigned nev) {
    const unsigned rate = 48000u, n = 8u * rate;
    edj_music(edj_in[0], edj_in[1], n, rate);
    edj_run(CFX_DUB_ECHO, rate, ev, nev, n, 225u);
    char label[64];
    snprintf(label, sizeof label, "dub_echo-%s", name);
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
        CFX_T_CHECK(d == 0.0f, "dub centre render differs from the input by %.3g", (double)d);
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
    for (unsigned ty = 0; ty < 3u; ++ty) {
        struct cfx_t_ev ev[4] = {{0, CFX_P_COLOR, 0.85f}, {0, CFX_P_TYPE, type_val[ty]}, {0, CFX_P_FEEDBACK, 0.6f}, {0, CFX_P_TIME, 0.5f}};
        char nm[32];
        snprintf(nm, sizeof nm, "type-%s", type_name[ty]);
        render(nm, ev, 4u);
    }
    { struct cfx_t_ev ev[3] = {{0, CFX_P_COLOR, 0.85f}, {0, CFX_P_PARAM, 0.12f}, {0, CFX_P_FEEDBACK, 0.5f}}; render("length-short", ev, 3u); }
    { struct cfx_t_ev ev[3] = {{0, CFX_P_COLOR, 0.85f}, {0, CFX_P_PARAM, 0.92f}, {0, CFX_P_FEEDBACK, 0.5f}}; render("length-long", ev, 3u); }
    { struct cfx_t_ev ev[3] = {{0, CFX_P_COLOR, 0.8f}, {0, CFX_P_FEEDBACK, 1.0f}, {0, CFX_P_TYPE, 1.0f}}; render("self-oscillation", ev, 3u); }
    {
        static struct cfx_t_ev ev[100];
        unsigned k = 0;
        ev[k++] = (struct cfx_t_ev){0, CFX_P_COLOR, 0.8f};
        ev[k++] = (struct cfx_t_ev){0, CFX_P_PARAM, 0.5f};
        ev[k++] = (struct cfx_t_ev){(uint64_t)rate / 2u + 480u, CFX_P_HOLD, 1.0f};
        ev[k++] = (struct cfx_t_ev){(uint64_t)5u * rate, CFX_P_HOLD, 0.0f};
        render("hold", ev, k);
        unsigned T = (unsigned)(dub_seconds(0.5) * rate + 0.5);
        double diff = 0.0, ref = 0.0;
        for (unsigned i = 2u * rate; i < 2u * rate + 20000u; ++i) {
            double wa = (double)edj_out[0][i] - (double)edj_in[0][i], wb = (double)edj_out[0][i + T] - (double)edj_in[0][i + T];
            diff += (wa - wb) * (wa - wb);
            ref += wa * wa;
        }
        printf("  hold render: wet periodic with the loop (relative difference one loop later %.2g)\n", sqrt(diff / (ref + 1e-30)));
        CFX_T_CHECK(sqrt(diff / (ref + 1e-30)) < 1.0e-3, "dub hold render is not periodic with the loop");
    }
    {
        static struct cfx_t_ev ev[400];
        unsigned k = 0;
        ev[k++] = (struct cfx_t_ev){0, CFX_P_COLOR, 0.85f};
        ev[k++] = (struct cfx_t_ev){0, CFX_P_FEEDBACK, 0.6f};
        for (unsigned i = 0; i < 160u; ++i) { /* the post filter sweeps down and back, the pre filter up and back */
            float t = (float)i / 159.0f, tri = t < 0.5f ? 2.0f * t : 2.0f - 2.0f * t;
            ev[k++] = (struct cfx_t_ev){(uint64_t)i * (8u * rate / 160u), CFX_P_X1, 0.5f - 0.5f * tri};
            ev[k++] = (struct cfx_t_ev){(uint64_t)i * (8u * rate / 160u), CFX_P_X0, 0.5f + 0.4f * tri};
        }
        render("filters-sweep", ev, k);
    }
    {
        static struct cfx_t_ev ev[100];
        unsigned k = 0;
        ev[k++] = (struct cfx_t_ev){0, CFX_P_COLOR, 0.85f};
        for (unsigned i = 0; i < 80u; ++i) ev[k++] = (struct cfx_t_ev){(uint64_t)i * (8u * rate / 80u), CFX_P_PARAM, 0.15f + 0.7f * (float)i / 79.0f};
        render("timebend", ev, k);
    }
}

int main(void) {
    printf("struct sizes: cfx_dub_echo %zu bytes (two 1 s lines of %u floats + state); union cfx_any %zu bytes\n", sizeof(struct cfx_dub_echo), CFX_TAPE_LONG_LEN, sizeof(union cfx_any));
    struct cfx_t_opts o = cfx_t_opts_default();
    o.neutral_centre = 1;
    o.neutral_tol = 0.0f;
    cfx_t_conformance(CFX_DUB_ECHO, &o);
    edj_t_curve(&cfg);
    edj_t_clicks(&cfg);
    edj_t_independence_mono(&cfg);
    edj_t_extremes(&cfg, 8.0f);
    edj_t_hostile_neutral(&cfg);
    test_time_accuracy();
    test_tail_vs_feedback();
    test_character();
    test_filters();
    test_self_oscillation();
    test_ring_out();
    test_glide_pitch();
    test_type_change_during_glide();
    for (unsigned ty = 0; ty < 3u; ++ty) test_hold_ten_minutes(ty);
    test_renders();
    {
        struct cfx_t_ev w[9] = {{0, CFX_P_COLOR, 1.0f}, {0, CFX_P_FEEDBACK, 1.0f}, {0, CFX_P_PARAM, 0.9f}, {0, CFX_P_TYPE, 1.0f}, {0, CFX_P_X0, 0.3f}, {0, CFX_P_X1, 0.8f}, {0, CFX_P_X3, 1.0f}, {0, CFX_P_LEVEL, 1.0f}};
        edj_cpu(CFX_DUB_ECHO, w, 8u, "dub_echo worst case (analog, both filters, feedback max, spread)", 10.0);
    }
    return cfx_t_done("test_cfx_dub_echo");
}
