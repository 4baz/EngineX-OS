/* STUB (passthrough): replaced by the Filter and Crush group. Keep struct cfx_crush (first member `base`), cfx_crush_create() and the
 * vtable; everything else is yours. See cfx.h for the contract and cfx_test.h for the conformance suite. */
#ifndef CFX_CRUSH_H
#define CFX_CRUSH_H

#include "cfx_prim.h"

struct cfx_crush {
    struct cfx_processor base;
};

static int cfx_crush_prepare(struct cfx_processor *p, unsigned rate, unsigned max_block, unsigned channels) {
    return cfx_base_prepare(p, rate, max_block, channels);
}
static void cfx_crush_reset(struct cfx_processor *p) { cfx_base_reset(p); }
static void cfx_crush_set_parameter(struct cfx_processor *p, int id, float v) { (void)cfx_base_set(p, id, v); }
static void cfx_crush_process(struct cfx_processor *p, const float *const *in, float *const *out, unsigned frames) {
    cfx_copy_through(p, in, out, frames);
    p->tick += frames;
}
static unsigned cfx_crush_latency(const struct cfx_processor *p) {
    (void)p;
    return 0u;
}
static const struct cfx_vtbl cfx_crush_vtbl = {CFX_CRUSH, "crush", sizeof(struct cfx_crush), cfx_crush_prepare, cfx_crush_reset,
                                          cfx_crush_set_parameter, cfx_crush_process, cfx_crush_latency};

static inline struct cfx_processor *cfx_crush_create(void *mem, size_t mem_size) {
    if (!mem || mem_size < sizeof(struct cfx_crush)) return NULL;
    struct cfx_crush *e = (struct cfx_crush *)mem;
    cfx_base_attach(&e->base, &cfx_crush_vtbl);
    return &e->base;
}

#endif /* CFX_CRUSH_H */
