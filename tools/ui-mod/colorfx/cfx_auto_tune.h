/* STUB (passthrough): replaced by the Pitch and Auto Tune group. Keep struct cfx_auto_tune (first member `base`), cfx_auto_tune_create() and the
 * vtable; everything else is yours. See cfx.h for the contract and cfx_test.h for the conformance suite. */
#ifndef CFX_AUTO_TUNE_H
#define CFX_AUTO_TUNE_H

#include "cfx_prim.h"

struct cfx_auto_tune {
    struct cfx_processor base;
};

static int cfx_auto_tune_prepare(struct cfx_processor *p, unsigned rate, unsigned max_block, unsigned channels) {
    return cfx_base_prepare(p, rate, max_block, channels);
}
static void cfx_auto_tune_reset(struct cfx_processor *p) { cfx_base_reset(p); }
static void cfx_auto_tune_set_parameter(struct cfx_processor *p, int id, float v) { (void)cfx_base_set(p, id, v); }
static void cfx_auto_tune_process(struct cfx_processor *p, const float *const *in, float *const *out, unsigned frames) {
    cfx_copy_through(p, in, out, frames);
    p->tick += frames;
}
static unsigned cfx_auto_tune_latency(const struct cfx_processor *p) {
    (void)p;
    return 0u;
}
static const struct cfx_vtbl cfx_auto_tune_vtbl = {CFX_AUTO_TUNE, "auto_tune", sizeof(struct cfx_auto_tune), cfx_auto_tune_prepare, cfx_auto_tune_reset,
                                          cfx_auto_tune_set_parameter, cfx_auto_tune_process, cfx_auto_tune_latency};

static inline struct cfx_processor *cfx_auto_tune_create(void *mem, size_t mem_size) {
    if (!mem || mem_size < sizeof(struct cfx_auto_tune)) return NULL;
    struct cfx_auto_tune *e = (struct cfx_auto_tune *)mem;
    cfx_base_attach(&e->base, &cfx_auto_tune_vtbl);
    return &e->base;
}

#endif /* CFX_AUTO_TUNE_H */
