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
 * frequencies and in rt_hf seconds at f_ref Hz. Gives the DC gain g of the loop and the pole p of the one-pole damping
 * filter y = (1 - p) x + p y (DC gain 1) whose gain at f_ref is the right fraction of the DC gain, so the damping is the
 * same in Hz at every sample rate (it is NOT tied to the Nyquist frequency). */
static inline void cfx_rs_loop_design(float ls, float rt, float rt_hf, unsigned rate, float f_ref, float *g, float *p) {
    if (rt_hf > rt) rt_hf = rt;
    float lg = -9.9657843f * ls; /* 3 log2(10) Ls: loop gain 10^(-3 Ls / RT) = 2^(lg / RT) */
    float gd = cfx_exp2f(lg / rt);
    float r = cfx_exp2f(lg * (1.0f / rt_hf - 1.0f / rt)); /* gain at f_ref relative to DC, <= 1 */
    if (gd > 0.9995f) gd = 0.9995f;
    *g = gd;
    float r2 = r * r, c = cfx_cos_turns(cfx_minf(f_ref / (float)rate, 0.49f));
    float om = 1.0f - r2;
    if (om < 1.0e-6f) {
        *p = 0.0f;
        return;
    }
    /* |1 - p| / |1 - p e^{-jw}| = r  =>  p = (a - sqrt(a^2 - (1 - r^2)^2)) / (1 - r^2), a = 1 - r^2 cos(w) */
    float a = 1.0f - r2 * c;
    float disc = r2 * (1.0f - c) * (2.0f - r2 * (1.0f + c));
    float pp = (a - cfx_sqrtf(disc)) / om;
    *p = cfx_clampf(pp, 0.0f, 0.999f);
}

#endif /* CFX_REVSPACE_H */
