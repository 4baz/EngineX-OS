#define _POSIX_C_SOURCE 200809L
/* Reverb tests: the conformance suite, then the effect's own checks with numbers (see cfx_rs_testkit.h). Set CFX_LISTEN_DIR to
 * write the 48 kHz listening renders. */
#include "cfx_rs_testkit.h"

int main(void) {
    struct rs_cfg c = {CFX_REVERB, "reverb", 255, 9.0f};
    struct cfx_t_opts o = cfx_t_opts_default();
    o.neutral_centre = 1;
    o.neutral_tol = 0.0f; /* bit exact */
    o.tail_seconds = 30.0f;
    o.tail_floor = 1.0e-5f;
    cfx_t_conformance(CFX_REVERB, &o);
    printf("reverb struct: %zu bytes\n", sizeof(struct cfx_reverb));

    rs_test_neutral(&c);
    rs_test_curve(&c);
    rs_test_clicks(&c);
    rs_test_tail(&c, (double)cfx_rv_rt60(0.5f));
    /* RT60 against PARAM (colour 130: the wet tone filters are all but open) */
    static const int params[] = {0, 64, 127, 191, 255};
    for (unsigned k = 0; k < 5u; ++k) rs_test_rt(&c, 130, params[k], (double)cfx_rv_rt60(rs_code(params[k])), 0.10, 0.04);
    rs_test_texture(&c, 130, 127, 0.55, 0.92);
    rs_test_channels(&c);
    rs_test_reset(&c);
    rs_test_stability(&c);
    rs_test_cpu(&c, "colour and PARAM at maximum, 8 modulated lines");
    const char *dir = getenv("CFX_LISTEN_DIR");
    static const struct rs_render extra[] = {{"param-lo", 200, 0}, {"param-hi", 200, 255}, {"left-mid", 40, 127}, {"right-mid", 215, 127}};
    rs_test_renders(&c, dir && *dir ? dir : NULL, extra, 4u);
    return cfx_t_done("test_cfx_reverb");
}
