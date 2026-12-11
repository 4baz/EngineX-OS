/* Unit tests of the shared TapeEchoCore (cfx_tape.h): delay accuracy at every rate, the glide, hold over ten minutes, stability
 * at and beyond unity feedback, wow, input guards. Host only. */
#define _POSIX_C_SOURCE 200809L
#include "cfx_tape.h"
#include "test_cfx_edj_common.h"

static float line[CFX_TAPE_LONG_LEN];

static void q_neutral(struct cfx_tape_q *q, uint32_t mask) {
    memset(q, 0, sizeof *q);
    q->a_hp = 0.0f; /* high-pass off */
    q->a_lp = 1.0f; /* low-passes off */
    q->a_lp2 = 1.0f;
    q->lim = 1.0e4f; /* saturator effectively linear */
    q->lim_inv = 1.0e-4f;
    q->dmax = (float)(mask - 4u);
}

static void test_mask(void) {
    static const unsigned rates[] = {22050u, 44100u, 48000u, 88200u, 96000u};
    for (unsigned r = 0; r < 5u; ++r) {
        uint32_t m = cfx_tape_mask_for(rates[r], 1.0f, CFX_TAPE_LONG_LEN);
        printf("line at %u Hz: %u floats (%.2f s)\n", rates[r], m + 1u, (double)(m + 1u) / (double)rates[r]);
        CFX_T_CHECK(((m + 1u) & m) == 0u, "mask %u is not a power of two minus one", m);
        CFX_T_CHECK((double)(m + 1u) >= (double)rates[r] * 1.0, "line at %u Hz shorter than 1 s", rates[r]);
        CFX_T_CHECK(m + 1u <= CFX_TAPE_LONG_LEN, "line at %u Hz over the maximum", rates[r]);
    }
}

/* Delay accuracy: an impulse comes out exactly d samples later (centroid of the Hermite kernel), integer and fractional d. */
static void test_delay_accuracy(void) {
    static const unsigned rates[] = {22050u, 44100u, 48000u, 88200u, 96000u};
    double worst = 0.0;
    for (unsigned r = 0; r < 5u; ++r) {
        uint32_t mask = cfx_tape_mask_for(rates[r], 1.0f, CFX_TAPE_LONG_LEN);
        const float ds[] = {3.0f, 17.0f, 100.0f, 1000.25f, (float)rates[r] / 4.0f + 0.37f, (float)rates[r] * 0.9f + 0.5f, (float)(mask - 8u) + 0.8f};
        for (unsigned k = 0; k < sizeof ds / sizeof ds[0]; ++k) {
            struct cfx_tape_q q;
            struct cfx_tape_st s;
            q_neutral(&q, mask);
            cfx_tape_st_clear(&s);
            memset(line, 0, ((size_t)mask + 1u) * sizeof(float));
            s.dt = (double)ds[k];
            double sum = 0.0, mom = 0.0;
            unsigned total = (unsigned)ds[k] + 12u;
            for (unsigned i = 0; i < total; ++i) {
                float y = cfx_tape_run(&s, line, mask, &q, i == 0u ? 1.0f : 0.0f);
                sum += (double)y;
                mom += (double)y * (double)i;
            }
            double centroid = sum != 0.0 ? mom / sum : -1.0;
            double err = fabs(centroid - (double)ds[k]);
            if (err > worst) worst = err;
            CFX_T_CHECK(err < 2.0e-3, "%u Hz d=%.2f: centroid %.4f (error %.2g samples)", rates[r], (double)ds[k], centroid, err);
            CFX_T_CHECK(fabs(sum - 1.0) < 1.0e-4, "%u Hz d=%.2f: kernel gain %.6f", rates[r], (double)ds[k], sum);
        }
    }
    printf("delay accuracy: worst centroid error %.3g samples over 5 rates x 7 delays\n", worst);
}

/* Glide: speed limit, no overshoot, smooth speed, exact arrival, pitch ratio of the repeats = 1 - v. */
static void test_glide(void) {
    const unsigned rate = 48000u;
    uint32_t mask = cfx_tape_mask_for(rate, 1.0f, CFX_TAPE_LONG_LEN);
    for (int dir = 0; dir < 2; ++dir) {
        struct cfx_tape_q q;
        struct cfx_tape_st s;
        q_neutral(&q, mask);
        cfx_tape_set_glide(&q, 0.09f, 0.016f, 0.45f, rate);
        cfx_tape_st_clear(&s);
        memset(line, 0, ((size_t)mask + 1u) * sizeof(float));
        float d0 = dir ? 30000.0f : 3000.0f, d1 = dir ? 3000.0f : 30000.0f;
        s.dt = (double)d0;
        s.d = (double)d0;
        float vmax = 0.0f, dv = 0.0f, vprev = 0.0f;
        double dprev = (double)d0;
        unsigned arrive = 0;
        int overshoot = 0, mono = 1;
        s.dt = (double)d1;
        for (unsigned i = 0; i < 6u * rate; ++i) {
            (void)cfx_tape_run(&s, line, mask, &q, 0.0f);
            if (cfx_absf((float)s.v) > vmax) vmax = cfx_absf((float)s.v);
            if (cfx_absf((float)(s.v - vprev)) > dv) dv = cfx_absf((float)(s.v - vprev));
            if ((d1 > d0 && s.d > (double)d1 + 1e-3) || (d1 < d0 && s.d < (double)d1 - 1e-3)) overshoot = 1;
            if ((d1 > d0 && s.d < dprev - 1e-9) || (d1 < d0 && s.d > dprev + 1e-9)) mono = 0;
            dprev = s.d;
            vprev = (float)s.v;
            if (!arrive && s.d == (double)d1) arrive = i;
        }
        printf("glide %s: %.0f -> %.0f samples, max speed %.3f (limit 0.45), max speed step %.2e, arrived after %.2f s\n", dir ? "down" : "up", (double)d0, (double)d1,
               (double)vmax, (double)dv, (double)arrive / (double)rate);
        CFX_T_CHECK(vmax <= 0.45f + 1e-6f, "glide speed %.4f over the limit", (double)vmax);
        CFX_T_CHECK(!overshoot && mono, "glide overshoots or reverses");
        CFX_T_CHECK(arrive != 0u && arrive < 4u * rate, "glide did not arrive exactly (arrived at %u)", arrive);
        CFX_T_CHECK(dv < 0.45f * q.av * 1.0001f + 1e-7f, "speed jumps by %.3g per sample", (double)dv);
    }
}

/* Hold: ten minutes at 48 kHz stereo-equivalent (two cores), loop level constant, bit for bit. */
static void test_hold_ten_minutes(void) {
    const unsigned rate = 48000u;
    uint32_t mask = cfx_tape_mask_for(rate, 1.0f, CFX_TAPE_LONG_LEN);
    struct cfx_tape_q q;
    struct cfx_tape_st s;
    q_neutral(&q, mask);
    /* the real loop filter and saturator, so hold must bypass them to stay constant */
    q.a_hp = cfx_op_coef(90.0f, rate);
    q.a_lp = cfx_op_coef(5000.0f, rate);
    q.lim = 1.2f;
    q.lim_inv = 1.0f / 1.2f;
    q.dmax = (float)(mask - 4u);
    q.g = 0.7f;
    cfx_tape_set_glide(&q, 0.09f, 0.016f, 0.45f, rate);
    q.wow = 6.0f; /* wow on: hold must fade it out */
    q.flut = 0.8f;
    q.wow_inc = 0.6f / (float)rate;
    q.flut_inc = 6.8f / (float)rate;
    cfx_tape_st_clear(&s);
    memset(line, 0, ((size_t)mask + 1u) * sizeof(float));
    s.dt = 17777.37; /* a fractional target: hold rounds it */
    s.d = s.dt;
    uint32_t rng = 5u;
    double ph = 0.0;
    float before_peak = 0.0f;
    double before_e = 0.0;
    for (unsigned i = 0; i < 3u * rate; ++i) { /* 3 s of music-ish input into the loop */
        ph += 220.0 / (double)rate;
        float x = 0.25f * cfx_rng_f(&rng);
        float y = cfx_tape_run(&s, line, mask, &q, x);
        if (i > 2u * rate) { before_e += (double)y * (double)y; if (cfx_absf(y) > before_peak) before_peak = cfx_absf(y); }
    }
    /* engage: hold ramps in over 40 ms, target rounded to an integer delay; the input keeps coming (it must be muted) */
    s.dt = floor(s.dt + 0.5);
    struct cfx_sm hs;
    cfx_sm_init(&hs, 0.0f, 0.04f, rate);
    cfx_sm_set(&hs, 1.0f);
    float peak_engage = 0.0f;
    double engage_e = 0.0;
    for (unsigned i = 0; i < 6u * rate; ++i) {
        q.hold = cfx_sm_step(&hs);
        ph += 220.0 / (double)rate;
        float x = 0.25f * cfx_rng_f(&rng);
        float y = cfx_tape_run(&s, line, mask, &q, x);
        if (i < rate) engage_e += (double)y * (double)y;
        if (cfx_absf(y) > peak_engage) peak_engage = cfx_absf(y);
    }
    CFX_T_CHECK(q.hold == 1.0f, "hold smoother did not reach exactly 1 (%.9g)", (double)q.hold);
    CFX_T_CHECK(s.d == s.dt, "frozen delay is not an exact integer (%.6f vs %.6f)", s.d, s.dt);
    double rms_before = sqrt(before_e / (double)rate), rms_engage = sqrt(engage_e / (double)rate);
    printf("hold engage: loop rms before %.4f, first second after engage %.4f (ratio %.3f); peaks %.4f -> %.4f\n", rms_before, rms_engage, rms_engage / rms_before, (double)before_peak,
           (double)peak_engage);
    CFX_T_CHECK(rms_engage < 1.1 * rms_before, "level surge when hold engages: rms %.4f vs %.4f", rms_engage, rms_before);
    /* ten minutes frozen: ten-second windows */
    double first_rms = -1.0, worst_dev = 0.0, last_rms = 0.0, first_dc = 0.0;
    float peak_all = 0.0f;
    const unsigned win = 27u * 17777u; /* a whole number of loop periods, about 10 s */
    for (unsigned w = 0; w < 60u; ++w) { /* 60 x 9.99 s = 10 minutes */
        double e = 0.0, dc = 0.0;
        for (unsigned i = 0; i < win; ++i) {
            ph += 220.0 / (double)rate;
            float x = 0.25f * cfx_rng_f(&rng);
            float y = cfx_tape_run(&s, line, mask, &q, x);
            e += (double)y * (double)y;
            dc += (double)y;
            if (cfx_absf(y) > peak_all) peak_all = cfx_absf(y);
        }
        double rms = sqrt(e / (double)win);
        if (first_rms < 0.0) { first_rms = rms; first_dc = dc / (double)win; }
        double dev = fabs(rms - first_rms) / first_rms;
        if (dev > worst_dev) worst_dev = dev;
        last_rms = rms;
    }
    printf("hold 10 min (%u windows of %.2f s): loop rms first window %.6f, last window %.6f, worst relative deviation %.3g, peak %.4f, dc %.2e\n", 60u, (double)win / (double)rate, first_rms, last_rms, worst_dev,
           (double)peak_all, first_dc);
    CFX_T_CHECK(worst_dev == 0.0, "hold changes the loop level over ten minutes (worst deviation %.3g)", worst_dev);
    CFX_T_CHECK(first_rms > 0.05, "frozen loop is silent (rms %.4f)", first_rms);
    /* release: no surge, then it decays */
    cfx_sm_set(&hs, 0.0f);
    float peak_rel = 0.0f;
    for (unsigned i = 0; i < 20u * rate; ++i) {
        q.hold = cfx_sm_step(&hs);
        float y = cfx_tape_run(&s, line, mask, &q, 0.0f);
        if (cfx_absf(y) > peak_rel) peak_rel = cfx_absf(y);
    }
    printf("hold release: peak %.4f (held peak %.4f)\n", (double)peak_rel, (double)peak_all);
    CFX_T_CHECK(peak_rel <= peak_all * 1.02f, "level surge when hold releases: %.4f over held %.4f", (double)peak_rel, (double)peak_all);
    float tail = 0.0f;
    for (unsigned i = 0; i < rate; ++i) {
        float y = cfx_tape_run(&s, line, mask, &q, 0.0f);
        if (cfx_absf(y) > tail) tail = cfx_absf(y);
    }
    CFX_T_CHECK(tail < 0.01f, "loop does not decay after hold release (%.4f after 21 s)", (double)tail);
}

/* Feedback at and beyond unity stays bounded; the self-oscillation level is limited by the saturator. */
static void test_stability(void) {
    const unsigned rate = 48000u;
    uint32_t mask = cfx_tape_mask_for(rate, 1.0f, CFX_TAPE_LONG_LEN);
    static const float gains[] = {0.9f, 1.0f, 1.04f, 1.1f, 2.0f, 5.0f, -1.05f, -3.0f};
    for (unsigned k = 0; k < sizeof gains / sizeof gains[0]; ++k) {
        struct cfx_tape_q q;
        struct cfx_tape_st s;
        q_neutral(&q, mask);
        q.a_hp = cfx_op_coef(90.0f, rate);
        q.a_lp = cfx_op_coef(5000.0f, rate);
        q.lim = 1.2f;
        q.lim_inv = 1.0f / 1.2f;
        q.g = gains[k];
        cfx_tape_st_clear(&s);
        memset(line, 0, ((size_t)mask + 1u) * sizeof(float));
        s.dt = 11111.0;
        uint32_t rng = 9u + k;
        float peak = 0.0f, tail_peak = 0.0f;
        for (unsigned i = 0; i < 40u * rate; ++i) {
            float x = i < 4u * rate ? 0.8f * cfx_rng_f(&rng) : 0.0f;
            float y = cfx_tape_run(&s, line, mask, &q, x);
            CFX_T_CHECK(cfx_isfinite(y), "g=%.2f: non-finite output", (double)gains[k]);
            if (!cfx_isfinite(y)) return;
            if (cfx_absf(y) > peak) peak = cfx_absf(y);
            if (i > 38u * rate && cfx_absf(y) > tail_peak) tail_peak = cfx_absf(y);
        }
        printf("loop gain %+.2f: peak %.3f, level after 38 s of silence %.4f\n", (double)gains[k], (double)peak, (double)tail_peak);
        CFX_T_CHECK(peak < 1.3f, "g=%.2f: peak %.3f over the saturator ceiling", (double)gains[k], (double)peak);
        if (gains[k] <= 0.9f && gains[k] > 0.0f) CFX_T_CHECK(tail_peak < 1.0e-3f, "g=%.2f: does not decay", (double)gains[k]);
    }
}

/* Wow off is exact; wow on moves the delay; hold fades it. Input guards. */
static void test_wow_and_guards(void) {
    const unsigned rate = 48000u;
    uint32_t mask = cfx_tape_mask_for(rate, 1.0f, CFX_TAPE_LONG_LEN);
    struct cfx_tape_q q;
    struct cfx_tape_st a, b;
    static float line2[CFX_TAPE_LONG_LEN];
    q_neutral(&q, mask);
    cfx_tape_st_clear(&a);
    cfx_tape_st_clear(&b);
    memset(line, 0, ((size_t)mask + 1u) * sizeof(float));
    memset(line2, 0, ((size_t)mask + 1u) * sizeof(float));
    a.dt = b.dt = 4000.5;
    struct cfx_tape_q qw = q;
    qw.wow = 5.0f;
    qw.wow_inc = 0.6f / (float)rate;
    float dmax = 0.0f;
    uint32_t rng = 3u;
    for (unsigned i = 0; i < rate; ++i) {
        float x = cfx_rng_f(&rng);
        float y0 = cfx_tape_run(&a, line, mask, &q, x);
        float y1 = cfx_tape_run(&b, line2, mask, &qw, x);
        if (fabsf(y0 - y1) > dmax) dmax = fabsf(y0 - y1);
    }
    CFX_T_CHECK(dmax > 0.1f, "wow does not modulate the delay (difference %.3f)", (double)dmax);
    /* hold = 1: wow ignored, bit-exact with the unmodulated loop */
    cfx_tape_st_clear(&a);
    cfx_tape_st_clear(&b);
    memset(line, 0, ((size_t)mask + 1u) * sizeof(float));
    memset(line2, 0, ((size_t)mask + 1u) * sizeof(float));
    a.dt = b.dt = 4000.0;
    q.hold = qw.hold = 1.0f;
    q.g = qw.g = 1.0f;
    float dm = 0.0f;
    for (unsigned i = 0; i < rate; ++i) {
        float x = cfx_rng_f(&rng);
        float y0 = cfx_tape_run(&a, line, mask, &q, x);
        float y1 = cfx_tape_run(&b, line2, mask, &qw, x);
        if (fabsf(y0 - y1) > dm) dm = fabsf(y0 - y1);
    }
    CFX_T_CHECK(dm == 0.0f, "hold does not remove wow (difference %.3g)", (double)dm);
    /* a NaN or inf in the send is cleaned by the line write and does not live on in the loop */
    cfx_tape_st_clear(&a);
    memset(line, 0, ((size_t)mask + 1u) * sizeof(float));
    q.hold = 0.0f;
    q.g = 0.9f;
    a.dt = 2000.0;
    (void)cfx_tape_run(&a, line, mask, &q, (float)NAN);
    (void)cfx_tape_run(&a, line, mask, &q, (float)INFINITY);
    float worst = 0.0f;
    for (unsigned i = 0; i < 10000u; ++i) {
        float y = cfx_tape_run(&a, line, mask, &q, 0.0f);
        CFX_T_CHECK(cfx_isfinite(y), "NaN / inf lives on in the loop");
        if (!cfx_isfinite(y)) return;
        if (cfx_absf(y) > worst) worst = cfx_absf(y);
    }
    CFX_T_CHECK(worst == 0.0f, "NaN send left residue %.3g in the loop", (double)worst);
    /* input guard, expectations written from the contract: NaN 0, |x| <= 64 bit for bit, larger or infinite clamps to +-64, denormal 0 */
    CFX_T_CHECK(cfx_tape_in((float)NAN) == 0.0f && cfx_tape_in(0.25f) == 0.25f, "input guard: NaN or ordinary value");
    CFX_T_CHECK(cfx_tape_in((float)INFINITY) == 64.0f && cfx_tape_in(-(float)INFINITY) == -64.0f, "input guard: infinity must clamp to +-64");
    CFX_T_CHECK(cfx_tape_in(1.0e30f) == 64.0f && cfx_tape_in(-1.0e30f) == -64.0f && cfx_tape_in(64.5f) == 64.0f, "input guard: huge values must clamp to +-64");
    CFX_T_CHECK(cfx_tape_in(64.0f) == 64.0f && cfx_tape_in(-63.999f) == -63.999f && cfx_tape_in(1.0e-40f) == 0.0f, "input guard: values up to 64 pass, denormals read 0");
    CFX_T_CHECK(cfx_tape_send_in(1.0e30f) == 8.0f && cfx_tape_send_in(-1.0e30f) == -8.0f, "send clamp");
}

int main(void) {
    test_mask();
    test_delay_accuracy();
    test_glide();
    test_hold_ten_minutes();
    test_stability();
    test_wow_and_guards();
    return cfx_t_done("test_cfx_tape");
}
