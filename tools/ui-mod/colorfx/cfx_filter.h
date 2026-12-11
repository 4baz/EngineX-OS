/* STUB (passthrough): replaced by the Filter and Crush group. Keep struct cfx_filter (first member `base`), cfx_filter_create() and the
 * vtable; everything else is yours. See cfx.h for the contract and cfx_test.h for the conformance suite. */
#ifndef CFX_FILTER_H
#define CFX_FILTER_H

#include "cfx_prim.h"

struct cfx_filter {
    struct cfx_processor base;
};

static int cfx_filter_prepare(struct cfx_processor *p, unsigned rate, unsigned max_block, unsigned channels) {
    return cfx_base_prepare(p, rate, max_block, channels);
}
static void cfx_filter_reset(struct cfx_processor *p) { cfx_base_reset(p); }
static void cfx_filter_set_parameter(struct cfx_processor *p, int id, float v) { (void)cfx_base_set(p, id, v); }
static void cfx_filter_process(struct cfx_processor *p, const float *const *in, float *const *out, unsigned frames) {
    cfx_copy_through(p, in, out, frames);
    p->tick += frames;
}
static unsigned cfx_filter_latency(const struct cfx_processor *p) {
    (void)p;
    return 0u;
}
static const struct cfx_vtbl cfx_filter_vtbl = {CFX_FILTER, "filter", sizeof(struct cfx_filter), cfx_filter_prepare, cfx_filter_reset,
                                          cfx_filter_set_parameter, cfx_filter_process, cfx_filter_latency};

static inline struct cfx_processor *cfx_filter_create(void *mem, size_t mem_size) {
    if (!mem || mem_size < sizeof(struct cfx_filter)) return NULL;
    struct cfx_filter *e = (struct cfx_filter *)mem;
    cfx_base_attach(&e->base, &cfx_filter_vtbl);
    return &e->base;
}

#endif /* CFX_FILTER_H */
