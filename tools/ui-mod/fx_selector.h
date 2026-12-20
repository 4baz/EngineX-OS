/* Bounded, nonblocking selector routes. Control/event writers publish only
 * atomic words; an audio callback exclusively owns its DSP bank via one CAS.
 * An absent/ambiguous/stale binding always leaves the carrier untouched.
 *
 * Route state machine (docs/fx-selector.md has the full table). Every route
 * flag changes only in this header; engine_ui_hook.c supplies the native
 * operations through struct sc_pfx_native and forwards what these functions
 * decide. The rules, checked after every step by test_pioneer_selector.c's
 * transition matrix:
 *  R1 one owner, one route: at most one route names a native ChannelDJFx owner
 *     in `owner` or `native_owner`. Several units can expose one owner (shared
 *     carrier aliases, #502); the route whose challenge completed last owns it.
 *  R2 `native_override` is the truth about the stock Mix: 1 exactly while this
 *     route has put unity into its native owner's stock Mix and holds the
 *     user's Mix in `mix`. The duty moves with ownership; it is never dropped
 *     while the stock Mix still holds unity.
 *  R3 `restore_mix` asks the owner's audio callback to give the stock Mix back.
 *     It is set only for a route that left PX (stock, re-armed, unbound) while
 *     holding the override, and never stays set on a route bound to PX.
 *  R4 the audio callback renders PX only through the single bound route of
 *     its effect and buffers; otherwise it renders stock at the user's Mix. */
#ifndef SC_FX_SELECTOR_H
#define SC_FX_SELECTOR_H
#include "pioneer_fx.h"
#define SC_PFX_UNITS 6
struct sc_pfx_route {
    unsigned route, bound, busy;
    void *owner, *effect;
    void *input_a, *input_b;
    void *challenge_owner;
    unsigned challenge_a, challenge_b, challenge_route;
    void *native_owner, *mix_handler;
    unsigned native_override, restore_mix;
    unsigned mix, parameter, time, bands, bands_set;
    void *audio_effect;
    unsigned reset_epoch, audio_reset;
    unsigned audio_epoch, render_epoch; /* audio owner only */
    struct sc_pfx_instance dsp;
};
/* Native operations, provided by the hook (or by a test double). */
struct sc_pfx_native {
    void *(*carrier)(void *owner);                 /* the owner's unique Flanger instance, or NULL */
    int (*carrier_active)(void *owner);            /* the owner's active effect is Flanger */
    void (*stock_mix)(void *handler, unsigned mix); /* original Mix target with float bits `mix` */
    void (*inputs)(void *owner, void **a, void **b); /* owner-embedded processor buffer arrays */
    float (*rate)(void *owner);                    /* last native Rate position, 0.5 before one */
    float (*bands)(void *owner);                   /* last native FilterCutoff, 0.5 before one */
};
enum { SC_PFX_MIX_STOCK = 0, SC_PFX_MIX_CONSUMED = 1, SC_PFX_MIX_UNITY = 2 };
static struct sc_pfx_route sc_pfx_routes[SC_PFX_UNITS];
static inline int sc_pfx_bind(unsigned unit, void *owner, void *effect);
static inline unsigned sc_pfx_bits(float f) { unsigned n; memcpy(&n, &f, 4); return n; }
static inline float sc_pfx_float(unsigned n) { float f; memcpy(&f, &n, 4); return f; }

/* The route is bound to its current PX selection (the enter predicate). */
static inline int sc_pfx_live(const struct sc_pfx_route *r) {
    unsigned route = __atomic_load_n(&r->route, __ATOMIC_ACQUIRE);
    unsigned bound = __atomic_load_n(&r->bound, __ATOMIC_ACQUIRE);
    return (route & 7) && bound && !((bound ^ route) & ~7u);
}

static inline void sc_pfx_select(unsigned unit, unsigned mode) {
    if (unit >= SC_PFX_UNITS || mode > SC_PFX_FLANGER) return;
    struct sc_pfx_route *r = &sc_pfx_routes[unit];
    unsigned old = __atomic_load_n(&r->route, __ATOMIC_RELAXED);
    unsigned bound = __atomic_load_n(&r->bound, __ATOMIC_ACQUIRE);
    if ((old & 7) && mode && bound && ((bound ^ old) & ~7u) == 0) {
        __atomic_store_n(&r->route, (old & ~7u) | mode, __ATOMIC_RELEASE);
        return; /* Same proven carrier: one atomic mode change, no stock gap. */
    }
    unsigned next = ((old + 8) & ~7u) | mode;
    __atomic_store_n(&r->route, next, __ATOMIC_RELEASE);
}

/* Polling worker. Leaving PX while holding the override schedules the stock
 * Mix restoration; a challenge that completes first takes it back (claim). */
static inline int sc_pfx_arm(unsigned unit, unsigned mode, unsigned a, unsigned b) {
    if (unit >= SC_PFX_UNITS) return 0;
    struct sc_pfx_route *r = &sc_pfx_routes[unit];
    unsigned old = __atomic_load_n(&r->route, __ATOMIC_ACQUIRE);
    unsigned bound = __atomic_load_n(&r->bound, __ATOMIC_ACQUIRE);
    if (mode && (old & 7) && bound && ((bound ^ old) & ~7u) == 0) {
        sc_pfx_select(unit, mode);
        return 1;
    }
    if (__atomic_load_n(&r->native_override, __ATOMIC_ACQUIRE))
        __atomic_store_n(&r->restore_mix, 1, __ATOMIC_RELEASE);
    __atomic_store_n(&r->challenge_route, 0, __ATOMIC_RELEASE);
    __atomic_store_n(&r->owner, NULL, __ATOMIC_RELEASE);
    __atomic_store_n(&r->bound, 0, __ATOMIC_RELEASE);
    __atomic_store_n(&r->challenge_a, a, __ATOMIC_RELAXED);
    __atomic_store_n(&r->challenge_b, b, __ATOMIC_RELAXED);
    __atomic_store_n(&r->challenge_owner, NULL, __ATOMIC_RELAXED);
    sc_pfx_select(unit, mode);
    if (mode) __atomic_store_n(&r->challenge_route, __atomic_load_n(&r->route, __ATOMIC_ACQUIRE), __ATOMIC_RELEASE);
    return 0;
}

/* Give the stock Mix back: whoever clears `native_override` first applies the
 * recorded Mix, exactly once. Without a native restorer (unit tests of the
 * legacy entry points) only the flags change. */
static inline void sc_pfx_restore(struct sc_pfx_route *r, const struct sc_pfx_native *n) {
    if (!__atomic_exchange_n(&r->native_override, 0, __ATOMIC_ACQ_REL)) return;
    void *h = __atomic_load_n(&r->mix_handler, __ATOMIC_ACQUIRE);
    if (h && n && n->stock_mix) n->stock_mix(h, __atomic_load_n(&r->mix, __ATOMIC_ACQUIRE));
    __atomic_store_n(&r->restore_mix, 0, __ATOMIC_RELEASE);
}

/* Audio callback of `effect`, before rendering: apply its pending restorations
 * on the original DSP thread, never the polling worker. */
static inline void sc_pfx_restore_pending(void *effect, const struct sc_pfx_native *n) {
    if (!effect) return;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        if (__atomic_load_n(&r->effect, __ATOMIC_ACQUIRE) == effect &&
            __atomic_exchange_n(&r->restore_mix, 0, __ATOMIC_ACQ_REL)) sc_pfx_restore(r, n);
    }
}

/* Native Type change/switch on `owner`: the stock effect gets its Mix back now. */
static inline void sc_pfx_restore_owner(void *owner, const struct sc_pfx_native *n) {
    if (!owner) return;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i)
        if (__atomic_load_n(&sc_pfx_routes[i].native_owner, __ATOMIC_ACQUIRE) == owner)
            sc_pfx_restore(&sc_pfx_routes[i], n);
}

/* R1/R2: every other route that names `owner` gives it up. One that still
 * holds the stock Mix at unity hands that duty and the user's Mix to `keep`:
 * the carrier stays at unity and nothing restores stock Mix underneath the
 * new route. A pending challenge on the alias is a newer selection of that
 * unit and stays open (if it completes, that unit becomes the owner). */
static inline void sc_pfx_retire_owner_aliases(unsigned keep, void *owner) {
    if (!owner || keep >= SC_PFX_UNITS) return;
    struct sc_pfx_route *k = &sc_pfx_routes[keep];
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        if (i == keep) continue;
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        void *route_owner = __atomic_load_n(&r->owner, __ATOMIC_ACQUIRE);
        void *route_native = __atomic_load_n(&r->native_owner, __ATOMIC_ACQUIRE);
        if (route_owner != owner && route_native != owner) continue;
        __atomic_store_n(&r->bound, 0, __ATOMIC_RELEASE);
        __atomic_store_n(&r->owner, NULL, __ATOMIC_RELEASE);
        __atomic_exchange_n(&r->restore_mix, 0, __ATOMIC_ACQ_REL);
        if (__atomic_exchange_n(&r->native_override, 0, __ATOMIC_ACQ_REL) && route_native == owner) {
            __atomic_store_n(&k->mix, __atomic_load_n(&r->mix, __ATOMIC_ACQUIRE), __ATOMIC_RELEASE);
            if (route_owner == owner)
                __atomic_store_n(&k->parameter, __atomic_load_n(&r->parameter, __ATOMIC_ACQUIRE), __ATOMIC_RELEASE);
            if (!__atomic_load_n(&k->mix_handler, __ATOMIC_ACQUIRE))
                __atomic_store_n(&k->mix_handler, __atomic_load_n(&r->mix_handler, __ATOMIC_ACQUIRE), __ATOMIC_RELEASE);
            if (!__atomic_load_n(&k->native_owner, __ATOMIC_ACQUIRE))
                __atomic_store_n(&k->native_owner, owner, __ATOMIC_RELEASE);
            __atomic_store_n(&k->native_override, 1, __ATOMIC_RELEASE);
        }
        __atomic_store_n(&r->native_owner, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->effect, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->input_a, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->input_b, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->mix_handler, NULL, __ATOMIC_RELEASE);
    }
}

/* A completed challenge makes `unit` the owner's only route (R1). If the unit
 * last drove another native owner, that owner gets its stock Mix back first.
 * Its own pending restoration is cancelled: the new PX route keeps the unity
 * carrier (R3), and the duty of any alias moves here (R2). */
static inline void sc_pfx_take_owner(unsigned unit, void *owner, void *handler,
                                     const struct sc_pfx_native *n) {
    if (unit >= SC_PFX_UNITS || !owner) return;
    struct sc_pfx_route *r = &sc_pfx_routes[unit];
    void *previous = __atomic_load_n(&r->native_owner, __ATOMIC_ACQUIRE);
    if (previous && previous != owner) {
        sc_pfx_restore(r, n);
        __atomic_store_n(&r->native_override, 0, __ATOMIC_RELEASE);
        __atomic_store_n(&r->restore_mix, 0, __ATOMIC_RELEASE);
        __atomic_store_n(&r->effect, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->input_a, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->input_b, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->mix_handler, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->native_owner, NULL, __ATOMIC_RELEASE);
    }
    if (handler) __atomic_store_n(&r->mix_handler, handler, __ATOMIC_RELEASE);
    if (previous == owner || handler) __atomic_store_n(&r->native_owner, owner, __ATOMIC_RELEASE);
    __atomic_exchange_n(&r->restore_mix, 0, __ATOMIC_ACQ_REL);
    sc_pfx_retire_owner_aliases(unit, owner);
    __atomic_store_n(&r->owner, owner, __ATOMIC_RELEASE);
}

/* Two exact float challenges below a MIDI detent identify a unit's native
 * ChannelDJFx owner. Both must arrive on the same owner in the same generation.
 * Consumed messages never reach stock Mix, so the handshake cannot duck audio.
 * Returns 1 for a consumed challenge; `*claimed` is the unit whose challenge
 * completed, else SC_PFX_UNITS. */
static inline int sc_pfx_challenge_match(void *owner, float value, unsigned *claimed) {
    *claimed = SC_PFX_UNITS;
    if (!owner) return 0;
    unsigned bits = sc_pfx_bits(value);
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        unsigned generation = __atomic_load_n(&r->challenge_route, __ATOMIC_ACQUIRE);
        if (!generation || generation != __atomic_load_n(&r->route, __ATOMIC_ACQUIRE)) continue;
        if (bits == __atomic_load_n(&r->challenge_a, __ATOMIC_RELAXED)) {
            __atomic_store_n(&r->challenge_owner, owner, __ATOMIC_RELEASE);
            return 1;
        }
        if (bits == __atomic_load_n(&r->challenge_b, __ATOMIC_RELAXED)) {
            void *first = __atomic_load_n(&r->challenge_owner, __ATOMIC_ACQUIRE);
            if (first == owner) {
                __atomic_store_n(&r->challenge_route, 0, __ATOMIC_RELEASE);
                *claimed = i;
            }
            return 1; /* An out-of-order challenge also must not touch stock Mix. */
        }
        if (__atomic_load_n(&r->challenge_owner, __ATOMIC_ACQUIRE) == owner)
            __atomic_store_n(&r->challenge_owner, NULL, __ATOMIC_RELEASE);
    }
    return 0;
}

/* Unit tests of the identification step alone (no handler, no native ops). */
static inline int sc_pfx_challenge(void *owner, float value) {
    unsigned claimed;
    int consumed = sc_pfx_challenge_match(owner, value, &claimed);
    if (claimed < SC_PFX_UNITS) sc_pfx_take_owner(claimed, owner, NULL, NULL);
    return consumed;
}

static inline void sc_pfx_unbind_owner(void *owner) {
    if (!owner) return;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i)
        if (__atomic_load_n(&sc_pfx_routes[i].owner, __ATOMIC_ACQUIRE) == owner) {
            __atomic_store_n(&sc_pfx_routes[i].bound, 0, __ATOMIC_RELEASE);
            __atomic_store_n(&sc_pfx_routes[i].owner, NULL, __ATOMIC_RELEASE);
        }
}

/* Event thread, after the challenge of `unit` completed on `owner` through
 * the Mix handler `handler`: bind the unit to the owner's carrier. Without a
 * unique carrier the unit stays stock and the stock Mix is given back now. */
static inline int sc_pfx_claim(unsigned unit, void *owner, void *handler, const struct sc_pfx_native *n) {
    if (unit >= SC_PFX_UNITS || !owner || !n) return 0;
    struct sc_pfx_route *r = &sc_pfx_routes[unit];
    sc_pfx_take_owner(unit, owner, handler, n);
    void *carrier = n->carrier ? n->carrier(owner) : NULL;
    int ok = 0;
    if (carrier) {
        void *a = NULL, *b = NULL;
        if (n->inputs) n->inputs(owner, &a, &b);
        __atomic_store_n(&r->input_a, a, __ATOMIC_RELEASE);
        __atomic_store_n(&r->input_b, b, __ATOMIC_RELEASE);
        __atomic_store_n(&r->time, sc_pfx_bits(n->rate ? n->rate(owner) : 0.5f), __ATOMIC_RELEASE);
        __atomic_store_n(&r->bands, sc_pfx_bits(n->bands ? n->bands(owner) : 0.5f), __ATOMIC_RELEASE);
        __atomic_store_n(&r->bands_set, 1, __ATOMIC_RELEASE);
        ok = sc_pfx_bind(unit, owner, carrier);
    }
    if (!ok) {
        sc_pfx_restore(r, n);
        sc_pfx_unbind_owner(owner);
        return 0;
    }
    /* A newer arm of this unit raced the claim: never keep unity unscheduled. */
    if (!sc_pfx_live(r) && __atomic_load_n(&r->native_override, __ATOMIC_ACQUIRE))
        __atomic_store_n(&r->restore_mix, 1, __ATOMIC_RELEASE);
    return 1;
}

/* Event thread, stock MIX dispatcher: consume a selector challenge and claim. */
static inline int sc_pfx_mix_challenge(void *owner, void *handler, float value, const struct sc_pfx_native *n) {
    unsigned claimed;
    if (!sc_pfx_challenge_match(owner, value, &claimed)) return 0;
    if (claimed < SC_PFX_UNITS) sc_pfx_claim(claimed, owner, handler, n);
    return 1;
}

static inline int sc_pfx_bind_context(void *owner, void *effect) {
    if (!owner || !effect) return 0;
    unsigned found = SC_PFX_UNITS;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        if (__atomic_load_n(&r->owner, __ATOMIC_ACQUIRE) != owner ||
            !(__atomic_load_n(&r->route, __ATOMIC_ACQUIRE) & 7)) continue;
        if (found != SC_PFX_UNITS) return 0;
        found = i;
    }
    return found != SC_PFX_UNITS && sc_pfx_bind(found, owner, effect);
}

/* A shared-single mixer can expose several unit aliases for one native
 * ChannelDJFx owner. They carry the same Flanger instance and the same input
 * buffers, so keeping more than one bound route would leave the audio callback
 * with an ambiguous mode. A direct bind retires the older alias like a claim
 * does; the replacement route keeps ownership of the stock carrier. */
static inline void sc_pfx_drop_shared_aliases(unsigned unit, void *owner, void *effect,
                                              void *input_a, void *input_b) {
    if (!input_a || !input_b) return;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        if (i == unit) continue;
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        if (__atomic_load_n(&r->owner, __ATOMIC_ACQUIRE) != owner ||
            __atomic_load_n(&r->effect, __ATOMIC_ACQUIRE) != effect ||
            __atomic_load_n(&r->input_a, __ATOMIC_ACQUIRE) != input_a ||
            __atomic_load_n(&r->input_b, __ATOMIC_ACQUIRE) != input_b) continue;
        sc_pfx_retire_owner_aliases(unit, owner);
        return;
    }
}

static inline int sc_pfx_bind(unsigned unit, void *owner, void *effect) {
    if (unit >= SC_PFX_UNITS || !owner || !effect) return 0;
    struct sc_pfx_route *r = &sc_pfx_routes[unit];
    unsigned route = __atomic_load_n(&r->route, __ATOMIC_ACQUIRE);
    if (!(route & 7)) return 0;
    sc_pfx_drop_shared_aliases(unit, owner, effect,
                               __atomic_load_n(&r->input_a, __ATOMIC_ACQUIRE),
                               __atomic_load_n(&r->input_b, __ATOMIC_ACQUIRE));
    unsigned bound = __atomic_load_n(&r->bound, __ATOMIC_ACQUIRE);
    if (bound && !((bound ^ route) & ~7u) &&
        __atomic_load_n(&r->owner, __ATOMIC_ACQUIRE) == owner &&
        __atomic_load_n(&r->effect, __ATOMIC_ACQUIRE) == effect) return 1;
    __atomic_store_n(&r->bound, 0, __ATOMIC_RELEASE);
    __atomic_store_n(&r->owner, owner, __ATOMIC_RELAXED);
    __atomic_store_n(&r->effect, effect, __ATOMIC_RELAXED);
    if (!__atomic_load_n(&r->bands_set, __ATOMIC_RELAXED)) {
        __atomic_store_n(&r->bands, sc_pfx_bits(0.5f), __ATOMIC_RELAXED);
        __atomic_store_n(&r->bands_set, 1, __ATOMIC_RELEASE);
    }
    __atomic_store_n(&r->bound, route, __ATOMIC_RELEASE);
    return 1;
}

/* Owner destruction: the stock object is gone, so nothing is restored. An
 * open challenge of a unit stays open (its next owner may complete it). */
static inline void sc_pfx_forget_owner(void *owner) {
    if (!owner) return;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        if (__atomic_load_n(&r->owner, __ATOMIC_ACQUIRE) == owner ||
            __atomic_load_n(&r->native_owner, __ATOMIC_ACQUIRE) == owner) {
            __atomic_store_n(&r->bound, 0, __ATOMIC_RELEASE);
            __atomic_store_n(&r->owner, NULL, __ATOMIC_RELEASE);
            __atomic_store_n(&r->native_owner, NULL, __ATOMIC_RELEASE);
            __atomic_store_n(&r->effect, NULL, __ATOMIC_RELEASE);
            __atomic_store_n(&r->input_a, NULL, __ATOMIC_RELEASE);
            __atomic_store_n(&r->input_b, NULL, __ATOMIC_RELEASE);
            __atomic_store_n(&r->mix_handler, NULL, __ATOMIC_RELEASE);
            __atomic_store_n(&r->restore_mix, 0, __ATOMIC_RELEASE);
            __atomic_store_n(&r->native_override, 0, __ATOMIC_RELEASE);
            __atomic_store_n(&r->bands_set, 0, __ATOMIC_RELEASE);
            __atomic_store_n(&r->bands, sc_pfx_bits(0.5f), __ATOMIC_RELEASE);
        }
        if (__atomic_load_n(&r->challenge_owner, __ATOMIC_ACQUIRE) == owner)
            __atomic_store_n(&r->challenge_owner, NULL, __ATOMIC_RELEASE);
    }
}

/* Event thread: a later render starts with fresh delay/roll state after off/on. */
static inline void sc_pfx_reset_owner(void *owner) {
    if (!owner) return;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i)
        if (__atomic_load_n(&sc_pfx_routes[i].owner, __ATOMIC_ACQUIRE) == owner)
            __atomic_fetch_add(&sc_pfx_routes[i].reset_epoch, 1, __ATOMIC_RELEASE);
}

static inline void sc_pfx_activate(struct sc_pfx_route *r) {
    __atomic_store_n(&r->restore_mix, 0, __ATOMIC_RELEASE);
    __atomic_store_n(&r->native_override, 1, __ATOMIC_RELEASE);
}

static inline void sc_pfx_control(void *owner, unsigned kind, float value) {
    if (!owner || !(value >= 0 && value <= 1) || kind > 3) return;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        if (__atomic_load_n(&r->owner, __ATOMIC_ACQUIRE) != owner) continue;
        unsigned *p = kind == 0 ? &r->mix : (kind == 1 ? &r->parameter : (kind == 2 ? &r->time : &r->bands));
        __atomic_store_n(p, sc_pfx_bits(value), __ATOMIC_RELEASE);
        if (kind == 3) __atomic_store_n(&r->bands_set, 1, __ATOMIC_RELEASE);
    }
}

/* Event thread: a normal (non-challenge) Mix event on `owner`. The owner's
 * live PX route, when its carrier is the active effect, records the value and
 * keeps the stock Mix at unity (SC_PFX_MIX_UNITY, *live set): our DSP owns
 * Wet/Dry. Otherwise the value reaches the stock Mix unchanged and every route
 * that named the owner drops its override, because stock now holds the user's
 * Mix (SC_PFX_MIX_STOCK). */
static inline struct sc_pfx_route *sc_pfx_mix_event(void *owner, void *handler, float value,
                                                    const struct sc_pfx_native *n) {
    if (!owner) return NULL;
    unsigned bits = sc_pfx_bits(value);
    struct sc_pfx_route *live = NULL;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        if (__atomic_load_n(&r->owner, __ATOMIC_ACQUIRE) != owner || !sc_pfx_live(r)) continue;
        if (n && n->carrier_active && n->carrier_active(owner)) live = r;
        break;
    }
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        if (r == live) continue;
        if (__atomic_load_n(&r->owner, __ATOMIC_ACQUIRE) != owner &&
            __atomic_load_n(&r->native_owner, __ATOMIC_ACQUIRE) != owner) continue;
        __atomic_store_n(&r->mix, bits, __ATOMIC_RELEASE);
        __atomic_store_n(&r->native_override, 0, __ATOMIC_RELEASE);
        __atomic_store_n(&r->restore_mix, 0, __ATOMIC_RELEASE);
    }
    if (live) {
        __atomic_store_n(&live->mix, bits, __ATOMIC_RELEASE);
        __atomic_store_n(&live->mix_handler, handler, __ATOMIC_RELEASE);
        __atomic_store_n(&live->native_owner, owner, __ATOMIC_RELEASE);
        sc_pfx_activate(live);
    }
    return live;
}

/* After the stock Mix received unity for `live`: a concurrent arm to stock
 * must still find its restoration scheduled. */
static inline void sc_pfx_mix_unity_applied(struct sc_pfx_route *live) {
    if (live && !sc_pfx_live(live)) __atomic_store_n(&live->restore_mix, 1, __ATOMIC_RELEASE);
}

/* The whole stock MIX dispatcher decision. Returns SC_PFX_MIX_CONSUMED (drop
 * the event), SC_PFX_MIX_UNITY (forward unity, then sc_pfx_mix_unity_applied)
 * or SC_PFX_MIX_STOCK (forward the event unchanged). */
static inline int sc_pfx_mix_dispatch(void *owner, void *handler, float value,
                                      const struct sc_pfx_native *n, struct sc_pfx_route **live) {
    *live = NULL;
    if (sc_pfx_mix_challenge(owner, handler, value, n)) return SC_PFX_MIX_CONSUMED;
    sc_pfx_control(owner, 0, value);
    *live = sc_pfx_mix_event(owner, handler, value, n);
    return *live ? SC_PFX_MIX_UNITY : SC_PFX_MIX_STOCK;
}

/* #342: control- or event-thread Effect::setParameter path (catches direct
 * setters such as 0xe664e4 / 0xe6720c as well as ChannelDJFx handlers). */
static inline void sc_pfx_control_effect(void *effect, unsigned kind, float value) {
    if (!effect || !(value >= 0 && value <= 1) || kind > 3) return;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        if (!__atomic_load_n(&r->bound, __ATOMIC_ACQUIRE)) continue;
        if (__atomic_load_n(&r->effect, __ATOMIC_ACQUIRE) != effect) continue;
        unsigned *p = kind == 0 ? &r->mix : (kind == 1 ? &r->parameter : (kind == 2 ? &r->time : &r->bands));
        __atomic_store_n(p, sc_pfx_bits(value), __ATOMIC_RELEASE);
        if (kind == 3) __atomic_store_n(&r->bands_set, 1, __ATOMIC_RELEASE);
    }
}

static inline struct sc_pfx_route *sc_pfx_enter_input(void *effect, void *buffers, unsigned *mode) {
    if (!effect) return NULL;
    struct sc_pfx_route *found = NULL;
    unsigned generation = 0;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        unsigned route = __atomic_load_n(&r->route, __ATOMIC_ACQUIRE);
        unsigned bound = __atomic_load_n(&r->bound, __ATOMIC_ACQUIRE);
        if (!(route & 7) || !bound || ((bound ^ route) & ~7u) ||
            __atomic_load_n(&r->effect, __ATOMIC_ACQUIRE) != effect) continue;
        if (buffers && __atomic_load_n(&r->input_a, __ATOMIC_ACQUIRE) != buffers &&
            __atomic_load_n(&r->input_b, __ATOMIC_ACQUIRE) != buffers) continue;
        if (found) return NULL; /* Never guess between duplicate bindings. */
        found = r; generation = route;
    }
    if (!found || __atomic_exchange_n(&found->busy, 1, __ATOMIC_ACQUIRE)) return NULL;
    if (__atomic_load_n(&found->route, __ATOMIC_ACQUIRE) != generation ||
        !__atomic_load_n(&found->bound, __ATOMIC_ACQUIRE) ||
        ((__atomic_load_n(&found->bound, __ATOMIC_ACQUIRE) ^ generation) & ~7u) ||
        __atomic_load_n(&found->effect, __ATOMIC_ACQUIRE) != effect ||
        (buffers && __atomic_load_n(&found->input_a, __ATOMIC_ACQUIRE) != buffers &&
         __atomic_load_n(&found->input_b, __ATOMIC_ACQUIRE) != buffers)) {
        __atomic_store_n(&found->busy, 0, __ATOMIC_RELEASE);
        return NULL;
    }
    *mode = generation & 7;
    found->render_epoch = generation & ~7u;
    return found;
}
static inline struct sc_pfx_route *sc_pfx_enter(void *effect, unsigned *mode) { return sc_pfx_enter_input(effect, NULL, mode); }
static inline void sc_pfx_leave(struct sc_pfx_route *r) { __atomic_store_n(&r->busy, 0, __ATOMIC_RELEASE); }
#endif
