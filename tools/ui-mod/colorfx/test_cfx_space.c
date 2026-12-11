#define _POSIX_C_SOURCE 200809L
/* Space tests: the conformance suite, then the effect's own checks with numbers (see cfx_rs_testkit.h). Set CFX_LISTEN_DIR to
 * write the 48 kHz listening renders. */
#include "cfx_rs_testkit.h"

/* design RT60 of a colour code (the size is the distance from the centre band) */
static double sp_rt_of_code(int code) { return (double)cfx_sp_rt60(cfx_absf(cfx_bipolar8(code, 127, 128))); }

int main(void) {
    struct rs_cfg c = {CFX_SPACE, "space", 190, 14.0f};
    struct cfx_t_opts o = cfx_t_opts_default();
    o.neutral_centre = 1;
    o.neutral_tol = 0.0f;
    o.tail_seconds = 40.0f;
    o.tail_floor = 1.0e-5f;
    cfx_t_conformance(CFX_SPACE, &o);
    printf("space struct: %zu bytes\n", sizeof(struct cfx_space));

    /* the tables: lengths are primes and fit the pool */
    for (unsigned t = 0; t < 4u; ++t) {
        unsigned total = 0;
        for (unsigned ch = 0; ch < 2u; ++ch)
            for (unsigned i = 0; i < CFX_SP_COMBS; ++i) {
                unsigned l = cfx_sp_tables[t].comb[ch][i];
                total += l;
                CFX_T_CHECK(cfx_rs_next_prime(l) == l, "table %u: comb length %u is not prime", cfx_sp_tables[t].rate, l);
            }
        CFX_T_CHECK(total <= CFX_SP_POOL, "table %u: %u comb samples over the pool %u", cfx_sp_tables[t].rate, total, CFX_SP_POOL);
    }

    rs_test_neutral(&c);
    rs_test_curve(&c);
    rs_test_clicks(&c);
    rs_test_tail(&c, sp_rt_of_code(c.wet_color));
    /* RT60 against the colour code at the four table rates */
    static const int codes[] = {130, 150, 175, 200};
    for (unsigned k = 0; k < 4u; ++k) rs_test_rt(&c, codes[k], 127, sp_rt_of_code(codes[k]), 0.12, 0.05);
    /* size grows with the control: decay, wet level */
    {
        const unsigned rate = 48000u;
        double prev = 0.0;
        static const int cc[] = {132, 150, 180, 215, 255};
        for (unsigned k = 0; k < 5u; ++k) {
            unsigned n = RS_N;
            rs_impulse(CFX_SPACE, rate, cc[k], 127, n);
            double rt = rs_rt60(rs_ir[0], n, rate / 20u, rate, 0), e = 0.0;
            for (unsigned i = 0; i < n; ++i) e += (double)rs_ir[0][i] * rs_ir[0][i];
            printf("space size code %3d: broadband RT60 %.2f s, wet energy of the impulse response %.1f dB, design low-band RT60 %.2f s\n", cc[k], rt, 10.0 * log10(e),
                   sp_rt_of_code(cc[k]));
            CFX_T_CHECK(rt > prev, "space: decay does not grow with the control (code %d: %.2f s)", cc[k], rt);
            prev = rt;
        }
        CFX_T_CHECK(prev > 4.0, "space: the largest space decays in only %.2f s", prev);
    }
    /* Space is bigger and more washy than the Reverb at the same colour code, and ducks the dry */
    {
        const unsigned rate = 48000u;
        unsigned n = RS_N;
        rs_impulse(CFX_SPACE, rate, 255, 127, n);
        double rt_sp = rs_rt60(rs_ir[0], n, rate / 20u, rate, 0);
        rs_impulse(CFX_REVERB, rate, 255, 127, n);
        double rt_rv = rs_rt60(rs_ir[0], n, rate / 20u, rate, 0);
        printf("space against reverb at colour 255, PARAM centre: RT60 %.2f s against %.2f s\n", rt_sp, rt_rv);
        CFX_T_CHECK(rt_sp > 3.0 * rt_rv, "space is not clearly larger than reverb (%.2f s against %.2f s)", rt_sp, rt_rv);
        double dg[3];
        static const int dcodes[3] = {140, 190, 255};
        cfx_t_gen_noise(rs_x[0], 3000u, 0.3f, 5u);
        for (unsigned k = 0; k < 3u; ++k) {
            struct cfx_t_ev ev[1] = {{0, CFX_P_COLOR, rs_code(dcodes[k])}};
            rs_run(CFX_SPACE, rate, 2u, rs_x[0], rs_x[0], rs_y[0], rs_y[1], 3000u, ev, 1u);
            double sxy = 0.0, sxx = 0.0;
            for (unsigned i = 0; i < 500u; ++i) {
                sxy += (double)rs_y[0][i] * rs_x[0][i];
                sxx += (double)rs_x[0][i] * rs_x[0][i];
            }
            dg[k] = sxy / sxx;
        }
        printf("space dry gain at colour 140 / 190 / 255: %.3f %.3f %.3f\n", dg[0], dg[1], dg[2]);
        CFX_T_CHECK(dg[0] > dg[1] && dg[1] > dg[2] && dg[2] > 0.3 && dg[0] > 0.95, "space: the dry does not duck smoothly as the space grows");
    }
    /* PARAM shapes the tail brightness: high-band decay grows with PARAM, the low band stays */
    {
        const unsigned rate = 48000u;
        unsigned n = rate * 12u;
        double lo[2], hi[2];
        static const int pc[2] = {20, 235};
        for (unsigned k = 0; k < 2u; ++k) {
            rs_impulse(CFX_SPACE, rate, 190, pc[k], n);
            lo[k] = rs_rt60(rs_ir[0], n, rate / 20u, rate, 1);
            hi[k] = rs_rt60(rs_ir[0], n, rate / 20u, rate, 2);
        }
        printf("space PARAM 20 / 235 at colour 190: low band %.2f / %.2f s, high band %.2f / %.2f s\n", lo[0], lo[1], hi[0], hi[1]);
        CFX_T_CHECK(hi[1] > 1.5 * hi[0], "space: PARAM does not brighten the tail (%.2f s against %.2f s)", hi[1], hi[0]);
        CFX_T_CHECK(fabs(lo[1] / lo[0] - 1.0) < 0.1, "space: PARAM changes the low-band decay (%.2f s against %.2f s)", lo[1], lo[0]);
    }
    /* rates that are not in the tables scale a base table and keep the decay time */
    {
        static const unsigned odd[] = {22050u, 32000u, 64000u, 80000u};
        for (unsigned k = 0; k < 4u; ++k) {
            unsigned n = (unsigned)(odd[k] * 8.0);
            rs_impulse(CFX_SPACE, odd[k], 175, 127, n);
            double rt = rs_rt60(rs_ir[0], n, odd[k] / 20u, odd[k], 1), want = sp_rt_of_code(175);
            printf("space at %u Hz (scaled table): low-band RT60 %.2f s (design %.2f s)\n", odd[k], rt, want);
            CFX_T_CHECK(fabs(rt / want - 1.0) < 0.12, "space %u Hz: RT60 %.2f s against %.2f s", odd[k], rt, want);
        }
    }
    rs_test_texture(&c, 150, 127, 0.55, 0.92);
    rs_test_channels(&c);
    rs_test_reset(&c);
    rs_test_stability(&c);
    rs_test_cpu(&c, "colour and PARAM at maximum, 16 combs and 8 all-passes");
    const char *dir = getenv("CFX_LISTEN_DIR");
    static const struct rs_render extra[] = {{"param-dark", 200, 20}, {"param-bright", 200, 235}, {"left-mid", 40, 127}, {"right-mid", 215, 127}, {"small-room", 140, 127}};
    rs_test_renders(&c, dir && *dir ? dir : NULL, extra, 5u);
    return cfx_t_done("test_cfx_space");
}
