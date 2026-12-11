/* STUB (passthrough): replaced by the Echo, Dub Echo and Jet group. Keep struct cfx_jet (first member `base`), cfx_jet_create() and the
 * vtable; everything else is yours. See cfx.h for the contract and cfx_test.h for the conformance suite. */
#ifndef CFX_JET_H
#define CFX_JET_H

#include "cfx_prim.h"

struct cfx_jet {
    struct cfx_processor base;
};

static int cfx_jet_prepare(struct cfx_processor *p, unsigned rate, unsigned max_block, unsigned channels) {
    return cfx_base_prepare(p, rate, max_block, channels);
}
static void cfx_jet_reset(struct cfx_processor *p) { cfx_base_reset(p); }
static void cfx_jet_set_parameter(struct cfx_processor *p, int id, float v) { (void)cfx_base_set(p, id, v); }
static void cfx_jet_process(struct cfx_processor *p, const float *const *in, float *const *out, unsigned frames) {
    cfx_copy_through(p, in, out, frames);
    p->tick += frames;
}
static unsigned cfx_jet_latency(const struct cfx_processor *p) {
    (void)p;
    return 0u;
}
static const struct cfx_vtbl cfx_jet_vtbl = {CFX_JET, "jet", sizeof(struct cfx_jet), cfx_jet_prepare, cfx_jet_reset,
                                          cfx_jet_set_parameter, cfx_jet_process, cfx_jet_latency};

static inline struct cfx_processor *cfx_jet_create(void *mem, size_t mem_size) {
    if (!mem || mem_size < sizeof(struct cfx_jet)) return NULL;
    struct cfx_jet *e = (struct cfx_jet *)mem;
    cfx_base_attach(&e->base, &cfx_jet_vtbl);
    return &e->base;
}

#endif /* CFX_JET_H */
