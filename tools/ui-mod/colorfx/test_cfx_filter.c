/* Filter tests: conformance, neutral band, cutoff and resonance curves, slope, an independent double-precision oracle on a fast
 * knob move, stability (spectral radius and random control sequences at 22.05 to 96 kHz), clicks, stereo independence, CPU and the
 * listening renders (set CFX_LISTEN_DIR to write them). */
#define _POSIX_C_SOURCE 200809L
#include "test_cfx_fcaudio.h"

static double dpwl(const float *xy, unsigned n, double x) {
    if (x <= xy[0]) return xy[1];
    for (unsigned i = 1; i < n; ++i)
        if (x <= xy[2u * i]) {
            double x0 = xy[2u * (i - 1u)], x1 = xy[2u * i];
            double t = (x - x0) / (x1 - x0);
            return xy[2u * (i - 1u) + 1u] + (xy[2u * i + 1u] - xy[2u * (i - 1u) + 1u]) * t;
        }
    return xy[2u * (n - 1u) + 1u];
}
static double dsmooth(double x) { x = x < 0 ? 0 : (x > 1 ? 1 : x); return x * x * (3.0 - 2.0 * x); }
static float code_f(int code) { return (float)code / 255.0f; }

static void test_conformance(void) {
    struct cfx_t_opts o = cfx_t_opts_default();
    o.neutral_centre = 1;
    o.neutral_tol = 0.0f; /* the neutral band is the dry input, bit for bit */
    o.mono_matches_left = 1;
    o.peak_limit = 4.0f;
    cfx_t_conformance(CFX_FILTER, &o);
}

static void test_neutral(void) {
    unsigned rate = 48000u, n = rate;
    cfx_t_gen_noise(cfx_t_in[0], n, 0.5f, 21u);
    cfx_t_gen_noise(cfx_t_in[1], n, 0.5f, 22u);
    const float *in[2] = {cfx_t_in[0], cfx_t_in[1]};
    float *out[2] = {cfx_t_out[0][0], cfx_t_out[0][1]};
    /* hard excursions, then back into the band: settled output is bit-exact dry */
    struct cfx_processor *p = cfx_t_make(CFX_FILTER, 0, rate, 2u);
    struct cfx_t_ev ev[] = {{0, CFX_P_COLOR, code_f(0)}, {4800, CFX_P_COLOR, code_f(255)}, {9600, CFX_P_PARAM, 1.0f}, {14400, CFX_P_COLOR, code_f(128)}};
    cfx_t_render(p, in, out, n, 333u, ev, 4u, 0, 0);
    float d = 0.0f;
    unsigned settle = 14400u + rate / 4u;
    for (unsigned i = settle; i < n; ++i) d = fmaxf(d, fmaxf(fabsf(cfx_t_out[0][0][i] - cfx_t_in[0][i]), fabsf(cfx_t_out[0][1][i] - cfx_t_in[1][i])));
    CFX_T_CHECK(d == 0.0f, "neutral band after excursions is not bit-exact dry (%.3g)", (double)d);
    unsigned exact = n;
    for (unsigned i = 14400u; i < n; ++i)
        if (cfx_t_out[0][0][i] == cfx_t_in[0][i]) { exact = i; break; }
    printf("neutral: dry exact %.1f ms after the knob returns to the band (excursion to code 255 with resonance 1)\n", (double)(exact - 14400u) * 1000.0 / rate);
    /* the band edges: codes 127 and 128 are dry, 126 and 129 are not */
    for (int code = 124; code <= 131; ++code) {
        struct cfx_processor *q = cfx_t_make(CFX_FILTER, 1, rate, 2u);
        struct cfx_t_ev e1[1] = {{0, CFX_P_COLOR, code_f(code)}};
        cfx_t_render(q, in, out, n / 2u, 512u, e1, 1u, 0, 0);
        float dd = 0.0f;
        for (unsigned i = n / 4u; i < n / 2u; ++i) dd = fmaxf(dd, fabsf(cfx_t_out[0][0][i] - cfx_t_in[0][i]));
        int in_band = code == 127 || code == 128;
        CFX_T_CHECK(in_band ? dd == 0.0f : dd > 0.0f, "code %d: difference to dry %.3g (band is 127..128)", code, (double)dd);
        printf("  code %3d: max |out - dry| = %.4f on noise 0.5\n", code, (double)dd);
    }
}

/* -3 dB point and slope per code at resonance 0 (the Butterworth setting). */
static double find_fc(unsigned rate, float colour, float param, int *ok) {
    double prev_g = 0.0, prev_f = 0.0, result = 0.0;
    int low = colour < 0.5f;
    *ok = 0;
    double f0 = 20.0, f1 = 0.45 * rate;
    int steps = 160;
    for (int k = 0; k <= steps; ++k) {
        double f = f0 * pow(f1 / f0, (double)k / steps);
        double g = cfx_fa_gain(CFX_FILTER, rate, colour, param, f, 0.05f);
        if (k > 0) {
            double target = 0.70710678;
            if ((low && prev_g >= target && g < target) || (!low && prev_g < target && g >= target)) {
                double t = (target - prev_g) / (g - prev_g);
                result = exp(log(prev_f) + t * (log(f) - log(prev_f)));
                *ok = 1;
                break;
            }
        }
        prev_g = g; prev_f = f;
    }
    return result;
}
static void test_curves(void) {
    const unsigned rate = 48000u;
    static const int lp_codes[] = {126, 120, 110, 95, 80, 60, 40, 20, 0};
    static const int hp_codes[] = {129, 135, 150, 165, 190, 215, 240, 255};
    double last = 1e9;
    printf("Filter cutoff (-3 dB, resonance 0) at %u Hz, low-pass side:\n", rate);
    for (unsigned k = 0; k < sizeof lp_codes / sizeof lp_codes[0]; ++k) {
        int code = lp_codes[k], ok;
        float u = (float)(127 - code) / 127.0f;
        double want = 20.0 * pow(2.0, cfx_pwl(cfx_flt_lp_tab, CFX_FLT_LP_N, u));
        if (want > 0.45 * rate) want = 0.45 * rate;
        double got = find_fc(rate, code_f(code), 0.0f, &ok);
        printf("  code %3d: table %8.1f Hz, measured %8.1f Hz\n", code, want, got);
        if (code >= 120) continue; /* wet share still ramping near the band; the cutoff is checked from code 110 on */
        CFX_T_CHECK(ok && fabs(got / want - 1.0) < 0.08, "LP code %d: cutoff %.1f vs table %.1f", code, got, want);
        CFX_T_CHECK(got < last, "LP cutoff not falling with the knob at code %d", code);
        last = got;
        double g2 = cfx_fa_gain(CFX_FILTER, rate, code_f(code), 0.0f, got * 2.0, 0.05f);
        if (got * 2.0 < 0.4 * rate) CFX_T_CHECK(g2 < 0.1, "LP code %d: gain at 2 fc is %.1f dB, not 24 dB/oct", code, 20.0 * log10(g2));
    }
    last = 0.0;
    printf("high-pass side:\n");
    for (unsigned k = 0; k < sizeof hp_codes / sizeof hp_codes[0]; ++k) {
        int code = hp_codes[k], ok;
        float u = (float)(code - 128) / 127.0f;
        double want = 20.0 * pow(2.0, cfx_pwl(cfx_flt_hp_tab, CFX_FLT_HP_N, u));
        double got = find_fc(rate, code_f(code), 0.0f, &ok);
        printf("  code %3d: table %8.1f Hz, measured %8.1f Hz\n", code, want, got);
        if (code < 150) continue;
        CFX_T_CHECK(ok && fabs(got / want - 1.0) < 0.08, "HP code %d: cutoff %.1f vs table %.1f", code, got, want);
        CFX_T_CHECK(got > last, "HP cutoff not rising with the knob at code %d", code);
        last = got;
        double g2 = cfx_fa_gain(CFX_FILTER, rate, code_f(code), 0.0f, got * 0.5, 0.05f);
        CFX_T_CHECK(g2 < 0.1, "HP code %d: gain at fc/2 is %.1f dB, not 24 dB/oct", code, 20.0 * log10(g2));
    }
    /* rate independence: the same code gives the same cutoff in Hz at 96 kHz (and 44.1 kHz, where it is within the clamp) */
    for (unsigned r = 0; r < 2u; ++r) {
        unsigned rt = r ? 96000u : 44100u;
        int ok;
        double a = find_fc(rt, code_f(60), 0.0f, &ok), b = find_fc(rt, code_f(190), 0.0f, &ok);
        printf("  rate %u: code 60 -> %.1f Hz, code 190 -> %.1f Hz\n", rt, a, b);
        double wa = 20.0 * pow(2.0, cfx_pwl(cfx_flt_lp_tab, CFX_FLT_LP_N, (127.0f - 60.0f) / 127.0f)), wb = 20.0 * pow(2.0, cfx_pwl(cfx_flt_hp_tab, CFX_FLT_HP_N, 62.0f / 127.0f));
        CFX_T_CHECK(fabs(a / wa - 1.0) < 0.08 && fabs(b / wb - 1.0) < 0.08, "cutoff is not rate independent at %u Hz", rt);
    }
}

static void test_resonance(void) {
    const unsigned rate = 48000u;
    static const float ps[] = {0.0f, 0.25f, 0.5f, 0.75f, 1.0f};
    for (int side = 0; side < 2; ++side) {
        int code = side ? 190 : 60;
        double fc = side ? 20.0 * pow(2.0, cfx_pwl(cfx_flt_hp_tab, CFX_FLT_HP_N, 62.0f / 127.0f)) : 20.0 * pow(2.0, cfx_pwl(cfx_flt_lp_tab, CFX_FLT_LP_N, 67.0f / 127.0f));
        double last = -100.0;
        printf("Filter resonance, %s code %d (fc %.0f Hz): peak gain by PARAM\n", side ? "HP" : "LP", code, fc);
        for (unsigned k = 0; k < 5u; ++k) {
            double peak = 0.0;
            for (int j = -30; j <= 30; ++j) {
                double f = fc * pow(2.0, (double)j / 30.0 * 0.8);
                double g = cfx_fa_gain(CFX_FILTER, rate, code_f(code), ps[k], f, 0.02f);
                if (g > peak) peak = g;
            }
            double db = 20.0 * log10(peak);
            printf("  param %.2f: peak %+.1f dB\n", (double)ps[k], db);
            CFX_T_CHECK(db >= last - 0.01, "resonance not monotonic at param %.2f", (double)ps[k]);
            last = db;
            if (k == 0) CFX_T_CHECK(db < 0.7, "param 0 is not flat (+%.2f dB)", db);
            CFX_T_CHECK(db < 16.0, "peak %+.1f dB too high at param %.2f", db, (double)ps[k]);
        }
        CFX_T_CHECK(last > 6.0, "full resonance only %+.1f dB", last);
    }
    /* the loud case: full-scale input at full resonance stays bounded by the limiters */
    struct cfx_processor *p = cfx_t_make(CFX_FILTER, 0, rate, 1u);
    unsigned n = rate;
    cfx_t_gen_sweep(cfx_t_in[0], n, 30.0, 8000.0, rate, 1.0f);
    const float *in[2] = {cfx_t_in[0], NULL};
    float *out[2] = {cfx_t_out[0][0], NULL};
    struct cfx_t_ev ev[] = {{0, CFX_P_COLOR, code_f(70)}, {0, CFX_P_PARAM, 1.0f}};
    cfx_t_render(p, in, out, n, 256u, ev, 2u, 0, 0);
    float pk = cfx_t_maxabs(cfx_t_out[0][0], n);
    printf("full-scale sweep, code 70, resonance 1: output peak %.3f\n", (double)pk);
    CFX_T_CHECK(pk < 2.6f, "resonant peak %.3f beyond the limiter ceiling", (double)pk);
}

/* ---- the double-precision oracle: the same law, per sample, libm, no limiter ---- */
struct osm { double y, t, e, k; };
static void osm_set(struct osm *s, double t) { s->e += s->t - t; s->t = t; }
static double osm_step(struct osm *s) { s->e *= s->k; s->y = s->t + s->e; return s->y; }
struct osvf { double a1, a2, a3, k, c1, c2; };
static void osvf_set(struct osvf *s, double g, double q) { s->k = 1.0 / q; s->a1 = 1.0 / (1.0 + g * (g + s->k)); s->a2 = g * s->a1; s->a3 = g * s->a2; }
static double osvf_run(struct osvf *s, double x, int high) {
    double v3 = x - s->c2, v1 = s->a1 * s->c1 + s->a2 * v3, v2 = s->c2 + s->a2 * s->c1 + s->a3 * v3;
    s->c1 = 2.0 * v1 - s->c1;
    s->c2 = 2.0 * v2 - s->c2;
    return high ? x - s->k * v1 - v2 : v2;
}
static void oracle_targets(int code, double param, double *olp, double *ohp, double *mix) {
    (void)param;
    double b = 0.0;
    if (code < 127) b = -(double)(127 - code) / 127.0; else if (code > 128) b = (double)(code - 128) / 127.0;
    double u = fabs(b);
    *olp = 9.966; *ohp = 0.0;
    if (b < 0) *olp = dpwl(cfx_flt_lp_tab, CFX_FLT_LP_N, u); else if (b > 0) *ohp = dpwl(cfx_flt_hp_tab, CFX_FLT_HP_N, u);
    *mix = dsmooth(u / 0.06);
}
static void oracle_run(const float *x, double *y, unsigned n, unsigned rate, const struct cfx_t_ev *ev, unsigned nev, int code0, double p0) {
    struct osm olp, ohp, res, mix;
    double k_cut = exp(-1.0 / (CFX_FLT_TAU_CUT * rate)), k_res = exp(-1.0 / (CFX_FLT_TAU_RES * rate)), k_mix = exp(-1.0 / (CFX_FLT_TAU_MIX * rate));
    double a, b, m;
    oracle_targets(code0, p0, &a, &b, &m);
    olp = (struct osm){a, a, 0, k_cut}; ohp = (struct osm){b, b, 0, k_cut}; mix = (struct osm){m, m, 0, k_mix}; res = (struct osm){p0, p0, 0, k_res};
    int code = code0;
    double param = p0;
    struct osvf l1 = {0}, l2 = {0}, h1 = {0}, h2 = {0};
    unsigned e = 0;
    for (unsigned i = 0; i < n; ++i) {
        while (e < nev && ev[e].at <= i) {
            if (ev[e].id == CFX_P_COLOR) code = cfx_ctl8(ev[e].v); else if (ev[e].id == CFX_P_PARAM) param = ev[e].v;
            oracle_targets(code, param, &a, &b, &m);
            osm_set(&olp, a); osm_set(&ohp, b); osm_set(&mix, m); osm_set(&res, param);
            ++e;
        }
        double o1 = osm_step(&olp), o2 = osm_step(&ohp), r = osm_step(&res), mx = osm_step(&mix);
        double q2 = dpwl(cfx_flt_q_tab, CFX_FLT_Q_N, r), ex = q2 - CFX_FLT_Q_BUTTER;
        double act_lp = 1.0 - dsmooth(o1 - 8.6), act_hp = dsmooth((o2 - 0.3) / 1.2);
        double s_lp = CFX_FLT_BASS_FLOOR + (1.0 - CFX_FLT_BASS_FLOOR) * fmin(fmax(o1 / CFX_FLT_BASS_OCT, 0.0), 1.0);
        double s_hp = CFX_FLT_BASS_FLOOR + (1.0 - CFX_FLT_BASS_FLOOR) * fmin(fmax(o2 / CFX_FLT_BASS_OCT, 0.0), 1.0);
        double q1_lp = CFX_FLT_Q1_BASE + CFX_FLT_Q1_RISE * r * act_lp, q1_hp = CFX_FLT_Q1_BASE + CFX_FLT_Q1_RISE * r * act_hp;
        double e_lp = ex * act_lp * s_lp, e_hp = ex * act_hp * s_hp;
        double top = 0.45 * rate;
        double f1 = fmin(20.0 * pow(2.0, o1), top), f2 = fmin(20.0 * pow(2.0, o2), top);
        double g1 = tan(3.14159265358979323846 * f1 / rate), g2 = tan(3.14159265358979323846 * f2 / rate);
        osvf_set(&l1, g1, q1_lp); osvf_set(&l2, g1, CFX_FLT_Q_BUTTER + e_lp); osvf_set(&h1, g2, q1_hp); osvf_set(&h2, g2, CFX_FLT_Q_BUTTER + e_hp);
        double gc = 1.0 / (1.0 + CFX_FLT_COMP * fmax(e_lp, e_hp));
        double v = osvf_run(&l1, x[i], 0);
        v = osvf_run(&l2, v, 0);
        v = osvf_run(&h1, v, 1);
        v = osvf_run(&h2, v, 1);
        y[i] = x[i] + mx * (v * gc - x[i]);
    }
}
static double oracle_buf[CFX_T_MAXN];
static void test_oracle(void) {
    static const unsigned rates[] = {44100u, 48000u, 96000u};
    for (unsigned r = 0; r < 3u; ++r) {
        unsigned rate = rates[r], n = rate * 6u / 5u;
        uint32_t s = 7u;
        for (unsigned i = 0; i < n; ++i) cfx_t_in[0][i] = 0.04f * cfx_rng_f(&s) + 0.03f * (float)sin(6.283185307179586 * 180.0 * (double)i / rate);
        struct cfx_t_ev ev[] = {
            {rate / 5u, CFX_P_COLOR, code_f(5)},    {rate * 35u / 100u, CFX_P_COLOR, code_f(126)}, {rate / 2u, CFX_P_COLOR, code_f(250)},
            {rate * 62u / 100u, CFX_P_COLOR, code_f(140)}, {rate * 62u / 100u, CFX_P_PARAM, 0.8f},  {rate * 80u / 100u, CFX_P_COLOR, code_f(128)},
            {rate * 85u / 100u, CFX_P_COLOR, code_f(40)},  {rate * 90u / 100u, CFX_P_COLOR, code_f(200)}, {rate * 95u / 100u, CFX_P_COLOR, code_f(90)},
            {rate * 95u / 100u + 1u, CFX_P_PARAM, 0.1f},
        };
        unsigned nev = sizeof ev / sizeof ev[0];
        struct cfx_processor *p = cfx_t_make(CFX_FILTER, 0, rate, 1u);
        const float *in[2] = {cfx_t_in[0], NULL};
        float *out[2] = {cfx_t_out[0][0], NULL};
        struct cfx_t_ev first[2] = {{0, CFX_P_COLOR, code_f(100)}, {0, CFX_P_PARAM, 0.5f}};
        cfx_set_parameter(p, CFX_P_COLOR, code_f(100));
        (void)first;
        cfx_t_render(p, in, out, n, 97u, ev, nev, 0, 0);
        oracle_run(cfx_t_in[0], oracle_buf, n, rate, ev, nev, 100, 0.5);
        double worst = 0.0, rms = 0.0;
        float pk = 0.0f;
        for (unsigned i = 0; i < n; ++i) {
            double d = fabs((double)cfx_t_out[0][0][i] - oracle_buf[i]);
            if (d > worst) worst = d;
            rms += oracle_buf[i] * oracle_buf[i];
            if (fabsf(cfx_t_out[0][0][i]) > pk) pk = fabsf(cfx_t_out[0][0][i]);
        }
        rms = sqrt(rms / n);
        printf("oracle %u Hz: fast knob moves, max |filter - oracle| = %.3g (signal rms %.3g, peak %.3f)\n", rate, worst, rms, (double)pk);
        CFX_T_CHECK(pk < 0.95f, "oracle input is not below the limiter (%.3f)", (double)pk);
        CFX_T_CHECK(worst < 2.0e-4, "%u Hz: output differs from the per-sample oracle by %.3g", rate, worst);
    }
}

/* ---- stability ---- */
static void test_stability(void) {
    static const unsigned rates[] = {22050u, 32000u, 44100u, 48000u, 88200u, 96000u};
    double worst = 0.0;
    unsigned cases = 0;
    for (unsigned r = 0; r < 6u; ++r)
        for (int ci = 0; ci <= 80; ++ci) {
            double fc = 20.0 * pow(0.45 * rates[r] / 20.0, ci / 80.0);
            float g = cfx_tan_pi((float)(fc / rates[r]));
            for (int qi = 0; qi <= 24; ++qi) {
                double q = 0.4 * pow(40.0 / 0.4, qi / 24.0);
                struct cfx_flt_co c;
                cfx_flt_co_set(&c, g, (float)q);
                /* the state matrix of the TPT SVF with x = 0 */
                double m00 = 2.0 * c.a1 - 1.0, m01 = -2.0 * c.a2, m10 = 2.0 * c.a2, m11 = 2.0 * (1.0 - c.a3) - 1.0;
                double tr = m00 + m11, det = m00 * m11 - m01 * m10, disc = tr * tr - 4.0 * det, rad;
                if (disc < 0) rad = sqrt(det); else rad = fmax(fabs((tr + sqrt(disc)) / 2.0), fabs((tr - sqrt(disc)) / 2.0));
                if (rad > worst) worst = rad;
                ++cases;
            }
        }
    printf("stability: %u (cutoff x Q x rate) cases, largest pole radius %.9f\n", cases, worst);
    CFX_T_CHECK(worst < 1.0, "pole outside the unit circle (%.9f)", worst);
    /* random control sequences, hot input, every rate */
    for (unsigned r = 0; r < 6u; ++r) {
        unsigned rate = rates[r], n = rate * 2u;
        if (n > CFX_T_MAXN) n = CFX_T_MAXN;
        struct cfx_processor *p = cfx_t_make(CFX_FILTER, 0, rate, 2u);
        uint32_t s = 99u + r;
        for (unsigned i = 0; i < n; ++i) { cfx_t_in[0][i] = cfx_rng_f(&s) * 2.0f; cfx_t_in[1][i] = (i & 1023u) < 512u ? 1.0f : -1.0f; }
        float *out[2] = {cfx_t_out[0][0], cfx_t_out[0][1]};
        const float *in[2] = {cfx_t_in[0], cfx_t_in[1]};
        static struct cfx_t_ev ev[2000];
        unsigned nev = 0;
        for (unsigned at = 0; at < n && nev + 2u < 2000u; at += 1u + (cfx_rng_next(&s) % 900u)) {
            ev[nev++] = (struct cfx_t_ev){at, CFX_P_COLOR, (float)(cfx_rng_next(&s) & 255u) / 255.0f};
            ev[nev++] = (struct cfx_t_ev){at, CFX_P_PARAM, (float)(cfx_rng_next(&s) & 255u) / 255.0f};
        }
        cfx_t_render(p, in, out, n, 100u + r * 37u, ev, nev, 0, 0);
        for (unsigned ch = 0; ch < 2u; ++ch) {
            struct cfx_t_stat st = cfx_t_stat_of(cfx_t_out[0][ch], n);
            CFX_T_CHECK(st.nonfinite == 0u && st.denormal == 0u && st.peak < 5.0f, "random sequence %u Hz ch%u: %u non-finite, %u denormal, peak %.2f", rate, ch,
                        st.nonfinite, st.denormal, (double)st.peak);
        }
    }
    /* absurd inputs: NaN, infinity, 1e30, then normal audio again must come out clean */
    struct cfx_processor *p = cfx_t_make(CFX_FILTER, 0, 48000u, 2u);
    unsigned n = 4800u;
    for (unsigned i = 0; i < n; ++i) { cfx_t_in[0][i] = 0.3f * (float)sin(i * 0.05); cfx_t_in[1][i] = cfx_t_in[0][i]; }
    cfx_t_in[0][100] = (float)NAN; cfx_t_in[0][101] = INFINITY; cfx_t_in[0][102] = -INFINITY; cfx_t_in[0][200] = 1.0e30f; cfx_t_in[1][300] = -3.0e38f;
    float *out[2] = {cfx_t_out[0][0], cfx_t_out[0][1]};
    const float *in[2] = {cfx_t_in[0], cfx_t_in[1]};
    struct cfx_t_ev ev[2] = {{0, CFX_P_COLOR, code_f(40)}, {0, CFX_P_PARAM, 1.0f}};
    cfx_t_render(p, in, out, n, 480u, ev, 2u, 0, 0);
    unsigned bad = 0;
    for (unsigned ch = 0; ch < 2u; ++ch) for (unsigned i = 1000; i < n; ++i) if (!isfinite(cfx_t_out[0][ch][i]) || fabsf(cfx_t_out[0][ch][i]) > 3.0f) ++bad;
    CFX_T_CHECK(bad == 0u, "%u bad samples after NaN / inf / huge input", bad);
}

/* ---- clicks and zipper ---- */
static void test_clicks(void) {
    const unsigned rate = 48000u, n = rate;
    const double amp = 0.5, f = 220.0;
    cfx_t_gen_sine(cfx_t_in[0], n, f, rate, (float)amp);
    double dry_step = amp * 6.283185307179586 * f / rate;
    const float *in[2] = {cfx_t_in[0], NULL};
    float *out[2] = {cfx_t_out[0][0], NULL};
    /* jump across the centre in both directions, hard stops to hard stops */
    static const float jumps[][2] = {{0.0f, 1.0f}, {1.0f, 0.0f}, {0.3f, 0.7f}, {0.49f, 0.51f}, {0.2f, 0.5f}, {0.5f, 0.85f}};
    double worst = 0.0;
    for (unsigned j = 0; j < sizeof jumps / sizeof jumps[0]; ++j) {
        struct cfx_processor *p = cfx_t_make(CFX_FILTER, 0, rate, 1u);
        struct cfx_t_ev ev[] = {{0, CFX_P_COLOR, jumps[j][0]}, {rate / 2u, CFX_P_COLOR, jumps[j][1]}};
        cfx_t_render(p, in, out, n, 512u, ev, 2u, 0, 0);
        double st = cfx_t_maxstep(cfx_t_out[0][0] + rate / 2u - 200u, 1200u);
        double rel_step = st / (dry_step / amp * cfx_t_maxabs(cfx_t_out[0][0] + rate / 2u - 200u, 1200u));
        double lim = (jumps[j][0] == 0.0f && jumps[j][1] == 1.0f) ? 2.2 : 1.5; /* stop to stop in one sample is the extreme */
        CFX_T_CHECK(rel_step < lim, "jump %.2f -> %.2f steps %.2fx a sine of its own peak (limit %.1f)", (double)jumps[j][0], (double)jumps[j][1], rel_step, lim);
        if (rel_step > worst) worst = rel_step;
        printf("  jump %.2f -> %.2f: largest step %.4f, %.2fx the step of a sine of the output's own peak\n", (double)jumps[j][0], (double)jumps[j][1], st, rel_step);
    }
    /* the knob as a real control path delivers it: one code per 4 ms across the whole range and back, on a sine */
    struct cfx_processor *p = cfx_t_make(CFX_FILTER, 0, rate, 1u);
    static struct cfx_t_ev ev[1200];
    unsigned nev = 0;
    for (unsigned k = 0; k < 1020u && (k * 192u) < n; ++k) {
        int code = k < 510u ? (int)(k >> 1) : 255 - (int)((k - 510u) >> 1);
        ev[nev++] = (struct cfx_t_ev){k * 192u, CFX_P_COLOR, code_f(code)};
    }
    cfx_t_render(p, in, out, n, 512u, ev, nev, 0, 0);
    double st = cfx_t_maxstep(cfx_t_out[0][0], n), own = dry_step / amp * cfx_t_maxabs(cfx_t_out[0][0], n);
    printf("  knob sweep by single codes: largest step %.4f, %.2fx the step of a sine of the output's own peak (%.3f)\n", st, st / own, cfx_t_maxabs(cfx_t_out[0][0], n));
    CFX_T_CHECK(st < 1.15 * own, "knob sweep by codes steps %.2fx a sine of its own peak", st / own);
    /* zipper: a sweep of the cutoff over noise has no step energy: second difference of the control-driven response is smooth.
     * Check the time response of a pure DC-free tone: out amplitude envelope must be continuous (no jump between samples). */
    cfx_t_gen_sine(cfx_t_in[0], n, 1000.0, rate, 0.4f);
    struct cfx_processor *q = cfx_t_make(CFX_FILTER, 1, rate, 1u);
    struct cfx_t_ev ev2[] = {{0, CFX_P_COLOR, code_f(120)}, {rate / 4u, CFX_P_COLOR, code_f(0)}, {rate / 2u, CFX_P_COLOR, code_f(120)}};
    cfx_t_render(q, in, out, n, 1u, ev2, 3u, 0, 0);
    double stz = cfx_t_maxstep(cfx_t_out[0][0], n), own1k = 6.283185307179586 * 1000.0 / rate * cfx_t_maxabs(cfx_t_out[0][0], n);
    printf("  1 kHz through a fast close/open (block 1): largest step %.4f, %.2fx a sine of the output's own peak\n", stz, stz / own1k);
    CFX_T_CHECK(stz < 1.15 * own1k, "close/open moves steps %.2fx a sine of its own peak", stz / own1k);
}

static void test_independence(void) {
    const unsigned rate = 48000u, n = 4800u;
    struct cfx_processor *p = cfx_t_make(CFX_FILTER, 0, rate, 2u);
    cfx_t_gen_impulse(cfx_t_in[0], n, 10u, 0.9f);
    memset(cfx_t_in[1], 0, n * sizeof(float));
    const float *in[2] = {cfx_t_in[0], cfx_t_in[1]};
    float *out[2] = {cfx_t_out[0][0], cfx_t_out[0][1]};
    struct cfx_t_ev ev[2] = {{0, CFX_P_COLOR, code_f(30)}, {0, CFX_P_PARAM, 0.9f}};
    cfx_t_render(p, in, out, n, 256u, ev, 2u, 0, 0);
    CFX_T_CHECK(cfx_t_maxabs(cfx_t_out[0][1], n) == 0.0f, "an impulse on the left leaks into the right");
    CFX_T_CHECK(cfx_t_maxabs(cfx_t_out[0][0], n) > 0.01f, "no response on the left");
    CFX_T_CHECK(cfx_get_latency_samples(p) == 0u, "latency not 0");
}

static void test_cpu(void) {
    const unsigned rate = 48000u, blk = 225u, blocks = 4000u;
    struct cfx_processor *p = cfx_t_make(CFX_FILTER, 0, rate, 2u);
    static float a[2][225], b[2][225];
    uint32_t s = 5u;
    for (unsigned i = 0; i < blk; ++i) { a[0][i] = 0.5f * cfx_rng_f(&s); a[1][i] = 0.5f * cfx_rng_f(&s); }
    const float *in[2] = {a[0], a[1]};
    float *out[2] = {b[0], b[1]};
    double worst = 0.0, total = 0.0;
    for (unsigned k = 0; k < blocks; ++k) {
        /* worst case: the knob moves every block, so the coefficients are rebuilt every sample */
        cfx_set_parameter(p, CFX_P_COLOR, code_f(10 + (int)(k * 7u % 100u) + ((k & 1u) ? 130 : 0)));
        cfx_set_parameter(p, CFX_P_PARAM, 0.9f);
        double t0 = cfx_fa_now();
        cfx_process(p, in, out, blk);
        double dt = cfx_fa_now() - t0;
        total += dt;
        if (dt > worst) worst = dt;
    }
    double block_s = blk / (double)rate;
    printf("CPU (this host, native build, 48 kHz, 225 frames, stereo, knob moving every block): average %.1f us = %.2f %% of the block, worst %.1f us = %.2f %%\n",
           total / blocks * 1e6, total / blocks / block_s * 100.0, worst * 1e6, worst / block_s * 100.0);
    CFX_T_CHECK(total / blocks / block_s < 0.10, "average CPU %.2f %% over 10 %%", total / blocks / block_s * 100.0);
}

/* ---- listening renders ---- */
static void render_variant(const char *dir, const char *name, float colour, float param, int sweep) {
    unsigned rate = CFX_FA_MUSIC_RATE, n = CFX_FA_MUSIC_N;
    struct cfx_processor *p = cfx_t_make(CFX_FILTER, 0, rate, 2u);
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
    render_variant(dir, "filter-centre", 0.5f, 0.5f, 0);
    render_variant(dir, "filter-min", 0.0f, 0.5f, 0);
    render_variant(dir, "filter-max", 1.0f, 0.5f, 0);
    render_variant(dir, "filter-sweep", 0.5f, 0.5f, 1);
    render_variant(dir, "filter-min-res0", 0.0f, 0.0f, 0);
    render_variant(dir, "filter-min-res1", 0.0f, 1.0f, 0);
    render_variant(dir, "filter-lp-mid-res0", code_f(60), 0.0f, 0);
    render_variant(dir, "filter-lp-mid-res1", code_f(60), 1.0f, 0);
    render_variant(dir, "filter-hp-mid-res0", code_f(190), 0.0f, 0);
    render_variant(dir, "filter-hp-mid-res1", code_f(190), 1.0f, 0);
    render_variant(dir, "filter-max-res1", 1.0f, 1.0f, 0);
    render_variant(dir, "filter-sweep-res0", 0.5f, 0.0f, 1);
    render_variant(dir, "filter-sweep-res1", 0.5f, 1.0f, 1);
}

int main(void) {
    test_conformance();
    test_neutral();
    test_curves();
    test_resonance();
    test_oracle();
    test_stability();
    test_clicks();
    test_independence();
    test_cpu();
    test_listen();
    return cfx_t_done("test_cfx_filter");
}
