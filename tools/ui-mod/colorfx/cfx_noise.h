/* STUB (passthrough): replaced by the Noise and Sweep group. Keep struct cfx_noise (first member `base`), cfx_noise_create() and the
 * vtable; everything else is yours. See cfx.h for the contract and cfx_test.h for the conformance suite. */
#ifndef CFX_NOISE_H
#define CFX_NOISE_H

#include "cfx_prim.h"

struct cfx_noise {
    struct cfx_processor base;
};

static int cfx_noise_prepare(struct cfx_processor *p, unsigned rate, unsigned max_block, unsigned channels) {
    return cfx_base_prepare(p, rate, max_block, channels);
}
static void cfx_noise_reset(struct cfx_processor *p) { cfx_base_reset(p); }
static void cfx_noise_set_parameter(struct cfx_processor *p, int id, float v) { (void)cfx_base_set(p, id, v); }
static void cfx_noise_process(struct cfx_processor *p, const float *const *in, float *const *out, unsigned frames) {
    cfx_copy_through(p, in, out, frames);
    p->tick += frames;
}
static unsigned cfx_noise_latency(const struct cfx_processor *p) {
    (void)p;
    return 0u;
}
static const struct cfx_vtbl cfx_noise_vtbl = {CFX_NOISE, "noise", sizeof(struct cfx_noise), cfx_noise_prepare, cfx_noise_reset,
                                          cfx_noise_set_parameter, cfx_noise_process, cfx_noise_latency};

static inline struct cfx_processor *cfx_noise_create(void *mem, size_t mem_size) {
    if (!mem || mem_size < sizeof(struct cfx_noise)) return NULL;
    struct cfx_noise *e = (struct cfx_noise *)mem;
    cfx_base_attach(&e->base, &cfx_noise_vtbl);
    return &e->base;
}

#endif /* CFX_NOISE_H */
