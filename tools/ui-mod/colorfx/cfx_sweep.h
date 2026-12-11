/* STUB (passthrough): replaced by the Noise and Sweep group. Keep struct cfx_sweep (first member `base`), cfx_sweep_create() and the
 * vtable; everything else is yours. See cfx.h for the contract and cfx_test.h for the conformance suite. */
#ifndef CFX_SWEEP_H
#define CFX_SWEEP_H

#include "cfx_prim.h"

struct cfx_sweep {
    struct cfx_processor base;
};

static int cfx_sweep_prepare(struct cfx_processor *p, unsigned rate, unsigned max_block, unsigned channels) {
    return cfx_base_prepare(p, rate, max_block, channels);
}
static void cfx_sweep_reset(struct cfx_processor *p) { cfx_base_reset(p); }
static void cfx_sweep_set_parameter(struct cfx_processor *p, int id, float v) { (void)cfx_base_set(p, id, v); }
static void cfx_sweep_process(struct cfx_processor *p, const float *const *in, float *const *out, unsigned frames) {
    cfx_copy_through(p, in, out, frames);
    p->tick += frames;
}
static unsigned cfx_sweep_latency(const struct cfx_processor *p) {
    (void)p;
    return 0u;
}
static const struct cfx_vtbl cfx_sweep_vtbl = {CFX_SWEEP, "sweep", sizeof(struct cfx_sweep), cfx_sweep_prepare, cfx_sweep_reset,
                                          cfx_sweep_set_parameter, cfx_sweep_process, cfx_sweep_latency};

static inline struct cfx_processor *cfx_sweep_create(void *mem, size_t mem_size) {
    if (!mem || mem_size < sizeof(struct cfx_sweep)) return NULL;
    struct cfx_sweep *e = (struct cfx_sweep *)mem;
    cfx_base_attach(&e->base, &cfx_sweep_vtbl);
    return &e->base;
}

#endif /* CFX_SWEEP_H */
