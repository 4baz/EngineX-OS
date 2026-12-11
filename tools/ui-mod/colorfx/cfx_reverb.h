/* STUB (passthrough): replaced by the Reverb and Space group. Keep struct cfx_reverb (first member `base`), cfx_reverb_create() and the
 * vtable; everything else is yours. See cfx.h for the contract and cfx_test.h for the conformance suite. */
#ifndef CFX_REVERB_H
#define CFX_REVERB_H

#include "cfx_prim.h"

struct cfx_reverb {
    struct cfx_processor base;
};

static int cfx_reverb_prepare(struct cfx_processor *p, unsigned rate, unsigned max_block, unsigned channels) {
    return cfx_base_prepare(p, rate, max_block, channels);
}
static void cfx_reverb_reset(struct cfx_processor *p) { cfx_base_reset(p); }
static void cfx_reverb_set_parameter(struct cfx_processor *p, int id, float v) { (void)cfx_base_set(p, id, v); }
static void cfx_reverb_process(struct cfx_processor *p, const float *const *in, float *const *out, unsigned frames) {
    cfx_copy_through(p, in, out, frames);
    p->tick += frames;
}
static unsigned cfx_reverb_latency(const struct cfx_processor *p) {
    (void)p;
    return 0u;
}
static const struct cfx_vtbl cfx_reverb_vtbl = {CFX_REVERB, "reverb", sizeof(struct cfx_reverb), cfx_reverb_prepare, cfx_reverb_reset,
                                          cfx_reverb_set_parameter, cfx_reverb_process, cfx_reverb_latency};

static inline struct cfx_processor *cfx_reverb_create(void *mem, size_t mem_size) {
    if (!mem || mem_size < sizeof(struct cfx_reverb)) return NULL;
    struct cfx_reverb *e = (struct cfx_reverb *)mem;
    cfx_base_attach(&e->base, &cfx_reverb_vtbl);
    return &e->base;
}

#endif /* CFX_REVERB_H */
