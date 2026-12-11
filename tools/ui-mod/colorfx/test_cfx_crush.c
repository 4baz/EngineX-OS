/* Crush tests: conformance, the integer quantizer (exact levels, idempotence, symmetry), measured bit depth and sample-and-hold
 * ratio against the control code, neutral band, engage without level jump or click, amount sweep monotonic in distortion,
 * determinism fingerprint (compare between armhf and arm64), stereo independence, CPU and the listening renders. */
#define _POSIX_C_SOURCE 200809L
#include "test_cfx_fcaudio.h"

static float code_f(int code) { return (float)code / 255.0f; }

static void test_conformance(void) {
    struct cfx_t_opts o = cfx_t_opts_default();
    o.neutral_centre = 1;
    o.neutral_tol = 0.0f;
    o.mono_matches_left = 1;
    o.peak_limit = 1.5f;
    cfx_t_conformance(CFX_CRUSH, &o);
}

/* ---- the quantizer, in integers ---- */
static void test_quantizer(void) {
    for (unsigned bits = 1; bits <= 16u; ++bits) {
        unsigned step = 1u << (16u - bits);
        int distinct = 0;
        int32_t prev = -1000000, worst_asym = 0;
        int mono = 1, idem = 1, exact = 1;
        for (int32_t i = -32768; i <= 32768; ++i) {
            int32_t q = cfx_crs_mask(i, bits);
            if (q != prev) { ++distinct; if (q < prev) mono = 0; }
            prev = q;
            if (cfx_crs_mask(q, bits) != q) idem = 0;
            /* independent reference: nearest multiple of `step` on the offset axis, ties up, computed with floor division in 64 bits */
            int64_t u = (int64_t)i + 32768, ref = ((u + (int64_t)step / 2) / (int64_t)step) * (int64_t)step - 32768;
            if (bits == 16u) ref = i;
            if (ref != q) exact = 0;
            int32_t a = cfx_crs_mask(-i, bits) + q;
            if (a < 0) a = -a;
            if (a > worst_asym) worst_asym = a;
        }
        CFX_T_CHECK(distinct == (int)(65536u / step) + 1, "%u bits: %d distinct levels, expected %u", bits, distinct, 65536u / step + 1u);
        CFX_T_CHECK(mono && idem && exact, "%u bits: monotonic %d idempotent %d equals integer reference %d", bits, mono, idem, exact);
        CFX_T_CHECK((unsigned)worst_asym <= step, "%u bits: asymmetry %d over one step %u", bits, worst_asym, step);
    }
    CFX_T_CHECK(cfx_crs_quant(0.0f, 2u) == 0.0f && cfx_crs_quant(1.0f, 2u) == 1.0f && cfx_crs_quant(-1.0f, 2u) == -1.0f, "zero and full scale are levels");
    CFX_T_CHECK(cfx_crs_quant(5.0f, 3u) == 1.0f && cfx_crs_quant((float)NAN, 3u) == -1.0f, "clamp and NaN");
    CFX_T_CHECK(cfx_crs_quant(1.0e30f, 8u) == 1.0f && cfx_crs_quant(-1.0e30f, 8u) == -1.0f, "huge values clamp to full scale");
    printf("quantizer: exact levels, idempotent, monotonic and equal to the integer reference at 1..16 bits\n");
}

/* distinct output levels of a slow full-range sine at a static control code (printed for information) */
static unsigned count_levels(unsigned rate, int code, float param) {
    struct cfx_processor *p = cfx_t_make(CFX_CRUSH, 0, rate, 1u);
    unsigned n = rate;
    cfx_t_gen_sine(cfx_t_in[0], n, 31.0, rate, 0.98f);
    const float *in[2] = {cfx_t_in[0], NULL};
    float *out[2] = {cfx_t_out[0][0], NULL};
    struct cfx_t_ev ev[2] = {{0, CFX_P_COLOR, code_f(code)}, {0, CFX_P_PARAM, param}};
    cfx_t_render(p, in, out, n, 480u, ev, 2u, 0, 0);
    static unsigned char seen[65537];
    memset(seen, 0, sizeof seen);
    unsigned cnt = 0;
    for (unsigned i = n / 2u; i < n; ++i) {
        long v = lrintf(cfx_t_out[0][0][i] * 32768.0f) + 32768;
        if (v >= 0 && v <= 65536 && !seen[v]) { seen[v] = 1; ++cnt; }
    }
    return cnt;
}
/* effective bit depth from the signal-to-error ratio of a 3 Hz full-scale sine (so the input filter and the hold are
 * transparent): bits = (SNR - 1.76) / 6.02 */
static double effective_bits(unsigned rate, int code, float param) {
    struct cfx_processor *p = cfx_t_make(CFX_CRUSH, 0, rate, 1u);
    unsigned n = rate * 2u;
    cfx_t_gen_sine(cfx_t_in[0], n, 3.0, rate, 0.98f);
    const float *in[2] = {cfx_t_in[0], NULL};
    float *out[2] = {cfx_t_out[0][0], NULL};
    struct cfx_t_ev ev[2] = {{0, CFX_P_COLOR, code_f(code)}, {0, CFX_P_PARAM, param}};
    cfx_t_render(p, in, out, n, 480u, ev, 2u, 0, 0);
    double es = 0, ee = 0;
    for (unsigned i = n / 2u; i < n; ++i) {
        double x = cfx_t_in[0][i], e = (double)cfx_t_out[0][0][i] - x;
        es += x * x; ee += e * e;
    }
    return (10.0 * log10(es / ee) - 1.76) / 6.02;
}
static void test_depth(void) {
    const unsigned rate = 48000u;
    printf("Crush bit depth by code (param 0.5): design bits, effective bits from the SNR of a 3 Hz sine, distinct levels of a 31 Hz sine\n");
    static const int lcodes[] = {110, 90, 70, 50, 30, 15, 0};
    for (unsigned k = 0; k < sizeof lcodes / sizeof lcodes[0]; ++k) {
        int code = lcodes[k];
        float want = cfx_pwl(cfx_crs_bits_l, CFX_CRS_BITS_L_N, (float)(127 - code) / 127.0f);
        double eff = effective_bits(rate, code, 0.5f);
        printf("  left  code %3d: design %5.2f bits, effective %5.2f bits, %5u levels\n", code, (double)want, eff, count_levels(rate, code, 0.5f));
        if (want <= 8.5f) CFX_T_CHECK(fabs(eff - (double)want) < 0.8, "left code %d: effective %.2f bits for design %.2f", code, eff, (double)want);
    }
    static const int rcodes[] = {150, 180, 210, 235, 255};
    for (unsigned k = 0; k < sizeof rcodes / sizeof rcodes[0]; ++k) {
        int code = rcodes[k];
        float want = cfx_pwl(cfx_crs_bits_r, CFX_CRS_BITS_R_N, (float)(code - 128) / 127.0f);
        double eff = effective_bits(rate, code, 0.5f);
        printf("  right code %3d: design %5.2f bits, effective %5.2f bits, %5u levels\n", code, (double)want, eff, count_levels(rate, code, 0.5f));
        if (want <= 8.5f) CFX_T_CHECK(fabs(eff - (double)want) < 0.8, "right code %d: effective %.2f bits for design %.2f", code, eff, (double)want);
    }
    CFX_T_CHECK(count_levels(rate, 0, 0.5f) <= 6u, "left end stop: expected about 5 levels (2 bits)");
    CFX_T_CHECK(count_levels(rate, 255, 0.5f) <= 34u, "right end stop: expected about 33 levels (5 bits)");
}

static double mean_run(const float *x, unsigned n) {
    unsigned runs = 1;
    for (unsigned i = 1; i < n; ++i) if (x[i] != x[i - 1u]) ++runs;
    return (double)n / (double)runs;
}
static void test_hold(void) {
    const unsigned rate = 48000u, n = rate;
    printf("Crush sample-and-hold (right side), noise at 0.8: mean length of an unchanged run, in samples\n");
    static const int codes[] = {129, 160, 190, 220, 255};
    double last = 0.0;
    for (unsigned k = 0; k < 5u; ++k) {
        struct cfx_processor *p = cfx_t_make(CFX_CRUSH, 0, rate, 1u);
        cfx_t_gen_noise(cfx_t_in[0], n, 0.8f, 33u);
        const float *in[2] = {cfx_t_in[0], NULL};
        float *out[2] = {cfx_t_out[0][0], NULL};
        struct cfx_t_ev ev[2] = {{0, CFX_P_COLOR, code_f(codes[k])}, {0, CFX_P_PARAM, 1.0f}};
        cfx_t_render(p, in, out, n, 480u, ev, 2u, 0, 0);
        double run = mean_run(cfx_t_out[0][0] + n / 2u, n / 2u);
        float a = (float)(codes[k] - 128) / 127.0f;
        double R = cfx_pwl(cfx_crs_rate_r, CFX_CRS_RATE_R_N, a);
        printf("  code %3d: design ratio %.2f, mean run %.2f\n", codes[k], R, run);
        CFX_T_CHECK(run >= R * 0.9 - 0.15, "code %d: runs of %.2f, design hold ratio %.2f", codes[k], run, R);
        CFX_T_CHECK(run >= last - 0.05, "hold length falls with the knob at code %d", codes[k]);
        last = run;
    }
    /* the left side never holds samples */
    struct cfx_processor *p = cfx_t_make(CFX_CRUSH, 0, rate, 1u);
    cfx_t_gen_noise(cfx_t_in[0], n, 0.8f, 33u);
    const float *in[2] = {cfx_t_in[0], NULL};
    float *out[2] = {cfx_t_out[0][0], NULL};
    struct cfx_t_ev ev[2] = {{0, CFX_P_COLOR, 0.0f}, {0, CFX_P_PARAM, 1.0f}};
    cfx_t_render(p, in, out, n, 480u, ev, 2u, 0, 0);
    printf("  left end stop, param 1: mean run %.2f\n", mean_run(cfx_t_out[0][0] + n / 2u, n / 2u));
}

static void test_neutral(void) {
    const unsigned rate = 48000u, n = rate;
    cfx_t_gen_noise(cfx_t_in[0], n, 0.5f, 41u);
    cfx_t_gen_noise(cfx_t_in[1], n, 0.5f, 42u);
    const float *in[2] = {cfx_t_in[0], cfx_t_in[1]};
    float *out[2] = {cfx_t_out[0][0], cfx_t_out[0][1]};
    struct cfx_processor *p = cfx_t_make(CFX_CRUSH, 0, rate, 2u);
    struct cfx_t_ev ev[] = {{0, CFX_P_COLOR, code_f(0)}, {4800, CFX_P_COLOR, code_f(255)}, {9600, CFX_P_PARAM, 0.0f}, {14400, CFX_P_COLOR, code_f(127)}};
    cfx_t_render(p, in, out, n, 333u, ev, 4u, 0, 0);
    float d = 0.0f;
    for (unsigned i = 14400u + rate / 4u; i < n; ++i) d = fmaxf(d, fmaxf(fabsf(cfx_t_out[0][0][i] - cfx_t_in[0][i]), fabsf(cfx_t_out[0][1][i] - cfx_t_in[1][i])));
    CFX_T_CHECK(d == 0.0f, "neutral band after excursions is not bit-exact dry (%.3g)", (double)d);
    /* engage: the error against the dry signal grows monotonically from the band outward and starts tiny. A 20 Hz sine is used so the
     * input filter's phase lag and the hold's delay stay far below the quantiser's own error, which then ranks the settings. */
    printf("Crush engage and amount sweep: signal-to-error ratio (dB) of a 20 Hz sine at 0.8 against the dry input, by code\n");
    const unsigned m = rate / 2u;
    cfx_t_gen_sine(cfx_t_in[0], m, 20.0, rate, 0.8f);
    for (int side = 0; side < 2; ++side) {
        double last = 999.0;
        for (int step = 0; step <= 127; step += (step < 12 ? 1 : 12)) {
            int code = side ? 128 + step : 127 - step;
            struct cfx_processor *q = cfx_t_make(CFX_CRUSH, 1, rate, 1u);
            const float *mi[2] = {cfx_t_in[0], NULL};
            float *mo[2] = {cfx_t_out[0][0], NULL};
            struct cfx_t_ev e2[2] = {{0, CFX_P_COLOR, code_f(code)}, {0, CFX_P_PARAM, 0.5f}};
            cfx_t_render(q, mi, mo, m, 480u, e2, 2u, 0, 0);
            double es = 0.0, ee = 0.0;
            for (unsigned i = m / 2u; i < m; ++i) { double x = cfx_t_in[0][i], e = (double)cfx_t_out[0][0][i] - x; es += x * x; ee += e * e; }
            double snr = ee > 0.0 ? 10.0 * log10(es / ee) : 200.0;
            printf("  %s code %3d: %6.1f dB\n", side ? "right" : "left ", code, snr);
            if (step == 1) CFX_T_CHECK(snr > 40.0, "first code beside the band already changes the sound (SNR %.1f dB)", snr);
            if (step == 0) CFX_T_CHECK(snr > 150.0, "the band is not dry");
            CFX_T_CHECK(snr <= last + 0.5, "%s distortion falls at code %d (%.1f dB after %.1f dB)", side ? "right" : "left", code, snr, last);
            last = snr;
        }
    }
}

static void test_clicks(void) {
    const unsigned rate = 48000u, n = rate;
    const double amp = 0.5, f = 220.0;
    cfx_t_gen_sine(cfx_t_in[0], n, f, rate, (float)amp);
    double dry_step = amp * 6.283185307179586 * f / rate;
    const float *in[2] = {cfx_t_in[0], NULL};
    float *out[2] = {cfx_t_out[0][0], NULL};
    /* level through an engage: the 10 ms RMS of out stays within a small factor of the dry sine's through a slow move out and back */
    struct cfx_processor *p = cfx_t_make(CFX_CRUSH, 0, rate, 1u);
    static struct cfx_t_ev ev[300];
    unsigned nev = 0;
    for (unsigned k = 0; k < 256u && k * 180u < n; ++k) ev[nev++] = (struct cfx_t_ev){k * 180u, CFX_P_COLOR, code_f(k < 128u ? 127 - (int)k : (int)k)};
    cfx_t_render(p, in, out, n, 512u, ev, nev, 0, 0);
    double lo = 9.0, hi = 0.0;
    for (unsigned w = 0; w + 480u <= n; w += 480u) {
        double acc = 0.0;
        for (unsigned i = w; i < w + 480u; ++i) acc += (double)cfx_t_out[0][0][i] * cfx_t_out[0][0][i];
        double r = sqrt(acc / 480.0) / (amp / sqrt(2.0));
        if (r < lo) lo = r;
        if (r > hi) hi = r;
    }
    printf("  level of a 220 Hz sine through a full left then right sweep: %.2f .. %.2fx the dry level\n", lo, hi);
    CFX_T_CHECK(lo > 0.7 && hi < 1.4, "level jumps while engaging: %.2f .. %.2f", lo, hi);
    /* engage from the centre to a few codes out: no step beyond the dry sine's own */
    double worst = 0.0;
    for (int code = 100; code <= 126; code += 13) {
        struct cfx_processor *q = cfx_t_make(CFX_CRUSH, 0, rate, 1u);
        struct cfx_t_ev e2[] = {{0, CFX_P_COLOR, 0.5f}, {rate / 2u, CFX_P_COLOR, code_f(code)}};
        cfx_t_render(q, in, out, n, 512u, e2, 2u, 0, 0);
        double st = cfx_t_maxstep(cfx_t_out[0][0] + rate / 2u - 100u, 900u) / dry_step;
        printf("  engage 128 -> %3d: largest step %.2fx the dry sine\n", code, st);
        if (st > worst) worst = st;
    }
    CFX_T_CHECK(worst < 1.6, "engaging steps %.2fx the dry sine", worst);
    /* jump across the centre: the amount passes through zero smoothly */
    struct cfx_processor *q = cfx_t_make(CFX_CRUSH, 0, rate, 1u);
    struct cfx_t_ev e3[] = {{0, CFX_P_COLOR, code_f(20)}, {rate / 2u, CFX_P_COLOR, code_f(235)}};
    cfx_t_render(q, in, out, n, 512u, e3, 2u, 0, 0);
    double dmin = 9.0;
    for (unsigned i = rate / 2u; i < rate / 2u + 2400u; i += 48u) {
        double acc = 0.0;
        for (unsigned j = i; j < i + 48u; ++j) { double e = (double)cfx_t_out[0][0][j] - cfx_t_in[0][j]; acc += e * e; }
        double r = sqrt(acc / 48.0);
        if (r < dmin) dmin = r;
    }
    printf("  jump 20 -> 235: the output passes within %.4f RMS of the dry signal on the way (dry transition)\n", dmin);
    CFX_T_CHECK(dmin < 0.02, "the jump across the centre never gets near dry (%.4f)", dmin);
}

static void test_independence(void) {
    const unsigned rate = 48000u, n = 4800u;
    struct cfx_processor *p = cfx_t_make(CFX_CRUSH, 0, rate, 2u);
    cfx_t_gen_impulse(cfx_t_in[0], n, 10u, 0.9f);
    memset(cfx_t_in[1], 0, n * sizeof(float));
    const float *in[2] = {cfx_t_in[0], cfx_t_in[1]};
    float *out[2] = {cfx_t_out[0][0], cfx_t_out[0][1]};
    struct cfx_t_ev ev[2] = {{0, CFX_P_COLOR, code_f(30)}, {0, CFX_P_PARAM, 0.9f}};
    cfx_t_render(p, in, out, n, 256u, ev, 2u, 0, 0);
    CFX_T_CHECK(cfx_t_maxabs(cfx_t_out[0][1], n) == 0.0f, "an impulse on the left leaks into the right");
    CFX_T_CHECK(cfx_t_maxabs(cfx_t_out[0][0], n) > 0.01f, "no response on the left");
    /* silence in, silence out; NaN and huge inputs */
    struct cfx_processor *q = cfx_t_make(CFX_CRUSH, 1, rate, 2u);
    for (unsigned i = 0; i < n; ++i) { cfx_t_in[0][i] = 0.3f * (float)sin(i * 0.05); cfx_t_in[1][i] = cfx_t_in[0][i]; }
    cfx_t_in[0][100] = (float)NAN; cfx_t_in[0][101] = INFINITY; cfx_t_in[0][200] = 1.0e30f; cfx_t_in[1][300] = -3.0e38f;
    struct cfx_t_ev e2[2] = {{0, CFX_P_COLOR, code_f(250)}, {0, CFX_P_PARAM, 1.0f}};
    cfx_t_render(q, in, out, n, 480u, e2, 2u, 0, 0);
    unsigned bad = 0;
    for (unsigned ch = 0; ch < 2u; ++ch) for (unsigned i = 0; i < n; ++i) if (!isfinite(cfx_t_out[0][ch][i]) || fabsf(cfx_t_out[0][ch][i]) > 1.0f) ++bad;
    CFX_T_CHECK(bad == 0u, "%u bad samples after NaN / inf / huge input", bad);
    CFX_T_CHECK(cfx_get_latency_samples(p) == 0u, "latency not 0");
}

/* a fingerprint of a fixed render: compare the printed value between the armhf and the arm64 build */
static void test_fingerprint(void) {
    const unsigned rate = 48000u, n = rate;
    uint32_t h = 2166136261u;
    for (int side = 0; side < 2; ++side) {
        struct cfx_processor *p = cfx_t_make(CFX_CRUSH, 0, rate, 2u);
        cfx_t_gen_noise(cfx_t_in[0], n, 0.7f, 61u);
        cfx_t_gen_noise(cfx_t_in[1], n, 0.7f, 62u);
        const float *in[2] = {cfx_t_in[0], cfx_t_in[1]};
        float *out[2] = {cfx_t_out[0][0], cfx_t_out[0][1]};
        static struct cfx_t_ev ev[400];
        unsigned nev = 0;
        for (unsigned k = 0; k < 300u; ++k) ev[nev++] = (struct cfx_t_ev){k * 150u, CFX_P_COLOR, code_f(side ? 128 + (int)(k * 127u / 299u) : 127 - (int)(k * 127u / 299u))};
        ev[nev++] = (struct cfx_t_ev){0, CFX_P_PARAM, side ? 0.8f : 0.2f};
        cfx_t_render(p, in, out, n, 225u, ev, nev, 0, 0);
        for (unsigned ch = 0; ch < 2u; ++ch)
            for (unsigned i = 0; i < n; ++i) { uint32_t u; memcpy(&u, &cfx_t_out[0][ch][i], 4); h = (h ^ u) * 16777619u; }
    }
    printf("crush fingerprint (FNV-1a of two stereo renders): %08x\n", h);
}

static void test_cpu(void) {
    const unsigned rate = 48000u, blk = 225u, blocks = 4000u;
    struct cfx_processor *p = cfx_t_make(CFX_CRUSH, 0, rate, 2u);
    static float a[2][225], b[2][225];
    uint32_t s = 5u;
    for (unsigned i = 0; i < blk; ++i) { a[0][i] = 0.5f * cfx_rng_f(&s); a[1][i] = 0.5f * cfx_rng_f(&s); }
    const float *in[2] = {a[0], a[1]};
    float *out[2] = {b[0], b[1]};
    double worst = 0.0, total = 0.0;
    for (unsigned k = 0; k < blocks; ++k) {
        cfx_set_parameter(p, CFX_P_COLOR, code_f(140 + (int)(k * 3u % 110u)));
        cfx_set_parameter(p, CFX_P_PARAM, 0.9f);
        double t0 = cfx_fa_now();
        cfx_process(p, in, out, blk);
        double dt = cfx_fa_now() - t0;
        total += dt;
        if (dt > worst) worst = dt;
    }
    double block_s = blk / (double)rate;
    printf("CPU (this host, 48 kHz, 225 frames, stereo, knob moving every block, right side): average %.1f us = %.2f %% of the block, worst %.1f us = %.2f %%\n",
           total / blocks * 1e6, total / blocks / block_s * 100.0, worst * 1e6, worst / block_s * 100.0);
    CFX_T_CHECK(total / blocks / block_s < 0.10, "average CPU %.2f %% over 10 %%", total / blocks / block_s * 100.0);
}

static void render_variant(const char *dir, const char *name, float colour, float param, int sweep) {
    unsigned rate = CFX_FA_MUSIC_RATE, n = CFX_FA_MUSIC_N;
    struct cfx_processor *p = cfx_t_make(CFX_CRUSH, 0, rate, 2u);
    memcpy(cfx_fa_res[0], cfx_fa_mus[0], n * sizeof(float));
    memcpy(cfx_fa_res[1], cfx_fa_mus[1], n * sizeof(float));
    const float *in[2] = {cfx_fa_mus[0], cfx_fa_mus[1]};
    float *out[2] = {cfx_fa_res[0], cfx_fa_res[1]};
    static struct cfx_t_ev ev[4000];
    unsigned nev = 0;
    ev[nev++] = (struct cfx_t_ev){0, CFX_P_PARAM, param};
    if (!sweep) ev[nev++] = (struct cfx_t_ev){0, CFX_P_COLOR, colour};
    else {
        static const double kf[][2] = {{0, .5}, {0.5, .5}, {2.5, 0.0}, {3.0, 0.0}, {5.0, 1.0}, {5.5, 1.0}, {7.5, 0.5}, {8.0, 0.5}};
        for (unsigned at = 0; at < n; at += 128u) {
            double t = (double)at / rate, v = 0.5;
            for (unsigned k = 1; k < 8u; ++k) if (t <= kf[k][0]) { v = kf[k - 1][1] + (kf[k][1] - kf[k - 1][1]) * (t - kf[k - 1][0]) / (kf[k][0] - kf[k - 1][0]); break; }
            ev[nev++] = (struct cfx_t_ev){at, CFX_P_COLOR, (float)v};
        }
    }
    cfx_t_render(p, in, out, n, 225u, ev, nev, 0, 0);
    char path[512];
    snprintf(path, sizeof path, "%s/%s.wav", dir, name);
    CFX_T_CHECK(cfx_fa_wav(path, cfx_fa_res[0], cfx_fa_res[1], n, rate) == 0, "cannot write %s", path);
    float pk = fmaxf(cfx_t_maxabs(cfx_fa_res[0], n), cfx_t_maxabs(cfx_fa_res[1], n));
    printf("%s: peak %.3f\n", name, (double)pk);
    if (!sweep) cfx_fa_print_bands(name, cfx_fa_res[0], rate, n - 2u * rate, rate);
    else for (unsigned sec = 0; sec < 8u; sec += 1u) { char lab[40]; snprintf(lab, sizeof lab, "  sweep t=%us", sec); cfx_fa_print_bands(lab, cfx_fa_res[0], sec * rate, rate, rate); }
}
static void test_listen(void) {
    const char *dir = getenv("CFX_LISTEN_DIR");
    cfx_fa_music(cfx_fa_mus[0], cfx_fa_mus[1], CFX_FA_MUSIC_N, CFX_FA_MUSIC_RATE);
    printf("music input bands (L, whole file):\n");
    cfx_fa_print_bands("input", cfx_fa_mus[0], 0, CFX_FA_MUSIC_N, CFX_FA_MUSIC_RATE);
    if (!dir) { printf("CFX_LISTEN_DIR not set: renders skipped\n"); return; }
    render_variant(dir, "crush-centre", 0.5f, 0.5f, 0);
    render_variant(dir, "crush-min", 0.0f, 0.5f, 0);
    render_variant(dir, "crush-max", 1.0f, 0.5f, 0);
    render_variant(dir, "crush-sweep", 0.5f, 0.5f, 1);
    render_variant(dir, "crush-min-dark", 0.0f, 0.0f, 0);
    render_variant(dir, "crush-min-bright", 0.0f, 1.0f, 0);
    render_variant(dir, "crush-max-dark", 1.0f, 0.0f, 0);
    render_variant(dir, "crush-max-bright", 1.0f, 1.0f, 0);
    render_variant(dir, "crush-left-mid", code_f(60), 0.5f, 0);
    render_variant(dir, "crush-right-mid", code_f(200), 0.5f, 0);
    render_variant(dir, "crush-sweep-dark", 0.5f, 0.0f, 1);
    render_variant(dir, "crush-sweep-bright", 0.5f, 1.0f, 1);
}

int main(void) {
    test_conformance();
    test_quantizer();
    test_depth();
    test_hold();
    test_neutral();
    test_clicks();
    test_independence();
    test_fingerprint();
    test_cpu();
    test_listen();
    return cfx_t_done("test_cfx_crush");
}
