/* STUB (passthrough): replaced by the Echo, Dub Echo and Jet group. Keep struct cfx_echo (first member `base`), cfx_echo_create() and the
 * vtable; everything else is yours. See cfx.h for the contract and cfx_test.h for the conformance suite. */
#ifndef CFX_ECHO_H
#define CFX_ECHO_H

#include "cfx_prim.h"

struct cfx_echo {
    struct cfx_processor base;
};

static int cfx_echo_prepare(struct cfx_processor *p, unsigned rate, unsigned max_block, unsigned channels) {
    return cfx_base_prepare(p, rate, max_block, channels);
}
static void cfx_echo_reset(struct cfx_processor *p) { cfx_base_reset(p); }
static void cfx_echo_set_parameter(struct cfx_processor *p, int id, float v) { (void)cfx_base_set(p, id, v); }
static void cfx_echo_process(struct cfx_processor *p, const float *const *in, float *const *out, unsigned frames) {
    cfx_copy_through(p, in, out, frames);
    p->tick += frames;
}
static unsigned cfx_echo_latency(const struct cfx_processor *p) {
    (void)p;
    return 0u;
}
static const struct cfx_vtbl cfx_echo_vtbl = {CFX_ECHO, "echo", sizeof(struct cfx_echo), cfx_echo_prepare, cfx_echo_reset,
                                          cfx_echo_set_parameter, cfx_echo_process, cfx_echo_latency};

static inline struct cfx_processor *cfx_echo_create(void *mem, size_t mem_size) {
    if (!mem || mem_size < sizeof(struct cfx_echo)) return NULL;
    struct cfx_echo *e = (struct cfx_echo *)mem;
    cfx_base_attach(&e->base, &cfx_echo_vtbl);
    return &e->base;
}

#endif /* CFX_ECHO_H */
