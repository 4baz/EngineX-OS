/* STUB (passthrough): replaced by the Pitch and Auto Tune group. Keep struct cfx_pitch (first member `base`), cfx_pitch_create() and the
 * vtable; everything else is yours. See cfx.h for the contract and cfx_test.h for the conformance suite. */
#ifndef CFX_PITCH_H
#define CFX_PITCH_H

#include "cfx_prim.h"

struct cfx_pitch {
    struct cfx_processor base;
};

static int cfx_pitch_prepare(struct cfx_processor *p, unsigned rate, unsigned max_block, unsigned channels) {
    return cfx_base_prepare(p, rate, max_block, channels);
}
static void cfx_pitch_reset(struct cfx_processor *p) { cfx_base_reset(p); }
static void cfx_pitch_set_parameter(struct cfx_processor *p, int id, float v) { (void)cfx_base_set(p, id, v); }
static void cfx_pitch_process(struct cfx_processor *p, const float *const *in, float *const *out, unsigned frames) {
    cfx_copy_through(p, in, out, frames);
    p->tick += frames;
}
static unsigned cfx_pitch_latency(const struct cfx_processor *p) {
    (void)p;
    return 0u;
}
static const struct cfx_vtbl cfx_pitch_vtbl = {CFX_PITCH, "pitch", sizeof(struct cfx_pitch), cfx_pitch_prepare, cfx_pitch_reset,
                                          cfx_pitch_set_parameter, cfx_pitch_process, cfx_pitch_latency};

static inline struct cfx_processor *cfx_pitch_create(void *mem, size_t mem_size) {
    if (!mem || mem_size < sizeof(struct cfx_pitch)) return NULL;
    struct cfx_pitch *e = (struct cfx_pitch *)mem;
    cfx_base_attach(&e->base, &cfx_pitch_vtbl);
    return &e->base;
}

#endif /* CFX_PITCH_H */
