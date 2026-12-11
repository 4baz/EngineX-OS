/* STUB (passthrough): replaced by the Reverb and Space group. Keep struct cfx_space (first member `base`), cfx_space_create() and the
 * vtable; everything else is yours. See cfx.h for the contract and cfx_test.h for the conformance suite. */
#ifndef CFX_SPACE_H
#define CFX_SPACE_H

#include "cfx_prim.h"

struct cfx_space {
    struct cfx_processor base;
};

static int cfx_space_prepare(struct cfx_processor *p, unsigned rate, unsigned max_block, unsigned channels) {
    return cfx_base_prepare(p, rate, max_block, channels);
}
static void cfx_space_reset(struct cfx_processor *p) { cfx_base_reset(p); }
static void cfx_space_set_parameter(struct cfx_processor *p, int id, float v) { (void)cfx_base_set(p, id, v); }
static void cfx_space_process(struct cfx_processor *p, const float *const *in, float *const *out, unsigned frames) {
    cfx_copy_through(p, in, out, frames);
    p->tick += frames;
}
static unsigned cfx_space_latency(const struct cfx_processor *p) {
    (void)p;
    return 0u;
}
static const struct cfx_vtbl cfx_space_vtbl = {CFX_SPACE, "space", sizeof(struct cfx_space), cfx_space_prepare, cfx_space_reset,
                                          cfx_space_set_parameter, cfx_space_process, cfx_space_latency};

static inline struct cfx_processor *cfx_space_create(void *mem, size_t mem_size) {
    if (!mem || mem_size < sizeof(struct cfx_space)) return NULL;
    struct cfx_space *e = (struct cfx_space *)mem;
    cfx_base_attach(&e->base, &cfx_space_vtbl);
    return &e->base;
}

#endif /* CFX_SPACE_H */
