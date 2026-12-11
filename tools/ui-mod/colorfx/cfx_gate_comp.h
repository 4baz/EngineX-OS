/* STUB (passthrough): replaced by the Gate Comp group. Keep struct cfx_gate_comp (first member `base`), cfx_gate_comp_create() and the
 * vtable; everything else is yours. See cfx.h for the contract and cfx_test.h for the conformance suite. */
#ifndef CFX_GATE_COMP_H
#define CFX_GATE_COMP_H

#include "cfx_prim.h"

struct cfx_gate_comp {
    struct cfx_processor base;
};

static int cfx_gate_comp_prepare(struct cfx_processor *p, unsigned rate, unsigned max_block, unsigned channels) {
    return cfx_base_prepare(p, rate, max_block, channels);
}
static void cfx_gate_comp_reset(struct cfx_processor *p) { cfx_base_reset(p); }
static void cfx_gate_comp_set_parameter(struct cfx_processor *p, int id, float v) { (void)cfx_base_set(p, id, v); }
static void cfx_gate_comp_process(struct cfx_processor *p, const float *const *in, float *const *out, unsigned frames) {
    cfx_copy_through(p, in, out, frames);
    p->tick += frames;
}
static unsigned cfx_gate_comp_latency(const struct cfx_processor *p) {
    (void)p;
    return 0u;
}
static const struct cfx_vtbl cfx_gate_comp_vtbl = {CFX_GATE_COMP, "gate_comp", sizeof(struct cfx_gate_comp), cfx_gate_comp_prepare, cfx_gate_comp_reset,
                                          cfx_gate_comp_set_parameter, cfx_gate_comp_process, cfx_gate_comp_latency};

static inline struct cfx_processor *cfx_gate_comp_create(void *mem, size_t mem_size) {
    if (!mem || mem_size < sizeof(struct cfx_gate_comp)) return NULL;
    struct cfx_gate_comp *e = (struct cfx_gate_comp *)mem;
    cfx_base_attach(&e->base, &cfx_gate_comp_vtbl);
    return &e->base;
}

#endif /* CFX_GATE_COMP_H */
