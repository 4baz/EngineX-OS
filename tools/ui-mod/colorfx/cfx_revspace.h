/* Helpers shared by Reverb and Space (own prefix cfx_rs_; the frozen primitive API in cfx_prim.h is untouched).
 * Candidates for promotion into cfx_prim.h later: cfx_rs_next_prime, cfx_rs_para, cfx_rs_hadamard8. */
#ifndef CFX_REVSPACE_H
#define CFX_REVSPACE_H

#include "cfx_prim.h"

/* Smallest prime >= n (n is a delay length in samples, at most a few tens of thousands). */
static inline uint32_t cfx_rs_next_prime(uint32_t n) {
    if (n < 3u) return 3u;
    if ((n & 1u) == 0u) ++n;
    for (;; n += 2u) {
        int prime = 1;
        for (uint32_t d = 3u; d * d <= n; d += 2u)
            if (n % d == 0u) { prime = 0; break; }
        if (prime) return n;
    }
}
/* Parabolic sine, phase in turns 0 <= ph < 1, -1 .. +1, continuous with a continuous slope: a cheap slow LFO. */
static inline float cfx_rs_para(float ph) {
    float p = 2.0f * ph - 1.0f;
    return 4.0f * p * (1.0f - cfx_absf(p));
}
/* Unnormalised 8-point Walsh-Hadamard transform in place (multiply by 1/sqrt(8) for an orthogonal matrix). */
static inline void cfx_rs_hadamard8(float *v) {
    for (unsigned i = 0; i < 8u; i += 2u) { float a = v[i], b = v[i + 1u]; v[i] = a + b; v[i + 1u] = a - b; }
    for (unsigned k = 0; k < 8u; k += 4u)
        for (unsigned i = k; i < k + 2u; ++i) { float a = v[i], b = v[i + 2u]; v[i] = a + b; v[i + 2u] = a - b; }
    for (unsigned i = 0; i < 4u; ++i) { float a = v[i], b = v[i + 4u]; v[i] = a + b; v[i + 4u] = a - b; }
}
/* Wet damping design shared by both effects: a loop of delay Ls seconds that must lose 60 dB in rt seconds at low
 * frequencies and in rt_hf seconds at the Nyquist frequency. Gives the DC gain g and the one-pole pole p of the loop
 * filter y = (1 - p) x + p y (DC gain 1, Nyquist gain (1 - p) / (1 + p)), so loop gain = g * filter. Rate independent. */
static inline void cfx_rs_loop_design(float ls, float rt, float rt_hf, float *g, float *p) {
    if (rt_hf > rt) rt_hf = rt;
    float lg = -9.9657843f * ls; /* 3 log2(10) Ls: loop gain 10^(-3 Ls / RT) = 2^(lg / RT) */
    float gd = cfx_exp2f(lg / rt);
    float r = cfx_exp2f(lg * (1.0f / rt_hf - 1.0f / rt)); /* Nyquist gain relative to DC gain, <= 1 */
    if (gd > 0.9995f) gd = 0.9995f;
    *g = gd;
    *p = (1.0f - r) / (1.0f + r);
}

#endif /* CFX_REVSPACE_H */
