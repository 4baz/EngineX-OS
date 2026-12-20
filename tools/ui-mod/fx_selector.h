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
 *     its effect and buffers; otherwise it renders stock at the user's Mix.
 *
 * Handoff between the audio callback and the control (event) thread: `busy`
 * is a per-route token (free, audio, control). The unity duty of a route
 * (`native_override`, `restore_mix`) changes only under its token. The audio
 * callback takes the token to restore or to render and renders from the
 * snapshot taken under it (`render_override`). A control-thread change that
 * finds the token taken is posted in `req` (keep, hand off, restore, activate,
 * adopt, drop) instead and carried out by whoever releases the token, so the
 * duty never moves while the callback can still render or restore that route.
 * Neither side waits: a callback that cannot take a token, or sees a route of
 * its carrier under control, renders dry for that block (never stock at
 * unity). */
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
    unsigned audio_epoch, render_epoch, render_override; /* audio owner only */
    unsigned req, handoff;          /* posted control requests, hand-off target + 1 */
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
enum { SC_PFX_MIX_STOCK = 0, SC_PFX_MIX_CONSUMED = 1, SC_PFX_MIX_UNITY = 2, SC_PFX_MIX_UNITY_HELD = 3 };
enum { SC_PFX_FREE = 0, SC_PFX_AUDIO = 1, SC_PFX_CTRL = 2 };       /* `busy` token holders */
enum { SC_PFX_RESTORE_PENDING = 1, SC_PFX_RESTORING = 2 };          /* `restore_mix` phases */
enum {                                                              /* `req` bits */
    SC_PFX_REQ_DROP = 1,      /* owner destroyed: drop the duty, no stock call */
    SC_PFX_REQ_HANDOFF = 2,   /* alias retired: move the duty to route `handoff` - 1 */
    SC_PFX_REQ_ADOPT = 4,     /* take a duty handed over: the carrier is already at unity */
    SC_PFX_REQ_RESTORE = 8,   /* give the stock Mix back now */
    SC_PFX_REQ_KEEP = 16,     /* a claim keeps the carrier: cancel, or undo, the restoration */
    SC_PFX_REQ_ACTIVATE = 32  /* the activation Mix arrived: put unity in, take the duty */
};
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
    __atomic_store_n(&r->challenge_route, 0, __ATOMIC_RELEASE);
    __atomic_store_n(&r->owner, NULL, __ATOMIC_RELEASE);
    __atomic_store_n(&r->bound, 0, __ATOMIC_SEQ_CST);
    __atomic_store_n(&r->challenge_a, a, __ATOMIC_RELAXED);
    __atomic_store_n(&r->challenge_b, b, __ATOMIC_RELAXED);
    __atomic_store_n(&r->challenge_owner, NULL, __ATOMIC_RELAXED);
    sc_pfx_select(unit, mode);
    if (mode) __atomic_store_n(&r->challenge_route, __atomic_load_n(&r->route, __ATOMIC_ACQUIRE), __ATOMIC_RELEASE);
    /* Unbound first: a callback never restores under a route that is still
     * bound, and a callback that misses this restoration renders dry. */
    if (__atomic_load_n(&r->native_override, __ATOMIC_SEQ_CST)) {
        unsigned idle = 0;
        __atomic_compare_exchange_n(&r->restore_mix, &idle, SC_PFX_RESTORE_PENDING, 0,
                                    __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST);
    }
    return 0;
}

static inline int sc_pfx_token(struct sc_pfx_route *r, unsigned who) {
    unsigned free_ = SC_PFX_FREE;
    return __atomic_compare_exchange_n(&r->busy, &free_, who, 0, __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST);
}
static inline void sc_pfx_pending(struct sc_pfx_route *r) {
    unsigned idle = 0;
    __atomic_compare_exchange_n(&r->restore_mix, &idle, SC_PFX_RESTORE_PENDING, 0, __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST);
}
static inline void sc_pfx_cancel_pending(struct sc_pfx_route *r) {
    unsigned pending = SC_PFX_RESTORE_PENDING;
    __atomic_compare_exchange_n(&r->restore_mix, &pending, 0, 0, __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST);
}
static inline void sc_pfx_stock(const struct sc_pfx_native *n, void *handler, unsigned mix) {
    if (handler && n && n->stock_mix) n->stock_mix(handler, mix);
}

/* Give the stock Mix back now: whoever clears `native_override` first applies
 * the recorded Mix, exactly once. The caller holds the token (or, for a unit
 * moving to another owner, the exchange alone decides). Without a native
 * restorer (unit tests of the legacy entry points) only the flags change. */
static inline void sc_pfx_restore(struct sc_pfx_route *r, const struct sc_pfx_native *n) {
    if (__atomic_exchange_n(&r->native_override, 0, __ATOMIC_SEQ_CST))
        sc_pfx_stock(n, __atomic_load_n(&r->mix_handler, __ATOMIC_ACQUIRE), __atomic_load_n(&r->mix, __ATOMIC_ACQUIRE));
    __atomic_store_n(&r->restore_mix, 0, __ATOMIC_SEQ_CST);
}

static inline void sc_pfx_release(struct sc_pfx_route *r, unsigned who, const struct sc_pfx_native *n, int restored);
static inline void sc_pfx_request(struct sc_pfx_route *r, unsigned bits, unsigned clear, unsigned who,
                                  const struct sc_pfx_native *n);

/* Carry out posted requests; the caller holds the token. `restored` is set
 * when this holder has just given the stock Mix back. */
static inline void sc_pfx_execute(struct sc_pfx_route *r, unsigned bits, unsigned who,
                                  const struct sc_pfx_native *n, int restored) {
    if (bits & SC_PFX_REQ_DROP) {
        __atomic_store_n(&r->native_override, 0, __ATOMIC_SEQ_CST);
        __atomic_store_n(&r->restore_mix, 0, __ATOMIC_SEQ_CST);
        __atomic_store_n(&r->handoff, 0, __ATOMIC_SEQ_CST);
        __atomic_store_n(&r->native_owner, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->effect, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->input_a, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->input_b, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->mix_handler, NULL, __ATOMIC_RELEASE);
        return;
    }
    if (bits & SC_PFX_REQ_HANDOFF) {
        unsigned target = __atomic_exchange_n(&r->handoff, 0, __ATOMIC_SEQ_CST);
        __atomic_store_n(&r->restore_mix, 0, __ATOMIC_SEQ_CST);
        int valid = target && target <= SC_PFX_UNITS && &sc_pfx_routes[target - 1] != r;
        if (__atomic_exchange_n(&r->native_override, 0, __ATOMIC_SEQ_CST)) {
            if (valid) sc_pfx_request(&sc_pfx_routes[target - 1], SC_PFX_REQ_ADOPT, 0, who, n);
            else /* nobody takes the carrier: give its Mix back */
                sc_pfx_stock(n, __atomic_load_n(&r->mix_handler, __ATOMIC_ACQUIRE), __atomic_load_n(&r->mix, __ATOMIC_ACQUIRE));
        } else if (valid && restored) {
            /* this holder gave the Mix back just before the hand-off: the new
             * route puts unity back in once it is bound (before any render) */
            sc_pfx_request(&sc_pfx_routes[target - 1], SC_PFX_REQ_ACTIVATE, 0, who, n);
        }
        __atomic_store_n(&r->native_owner, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->effect, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->input_a, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->input_b, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->mix_handler, NULL, __ATOMIC_RELEASE);
    }
    if (bits & SC_PFX_REQ_ADOPT) {
        __atomic_store_n(&r->native_override, 1, __ATOMIC_SEQ_CST);
        if (sc_pfx_live(r)) sc_pfx_cancel_pending(r); else sc_pfx_pending(r);
    }
    if (bits & SC_PFX_REQ_RESTORE) sc_pfx_restore(r, n);
    if (bits & (SC_PFX_REQ_KEEP | SC_PFX_REQ_ACTIVATE)) {
        sc_pfx_cancel_pending(r);
        int live = sc_pfx_live(r);
        if (((bits & SC_PFX_REQ_KEEP) && restored) || ((bits & SC_PFX_REQ_ACTIVATE) && live)) {
            if (!__atomic_load_n(&r->native_override, __ATOMIC_SEQ_CST)) {
                __atomic_store_n(&r->native_override, 1, __ATOMIC_SEQ_CST);
                sc_pfx_stock(n, __atomic_load_n(&r->mix_handler, __ATOMIC_ACQUIRE), sc_pfx_bits(1.0f));
            }
        }
        if (!sc_pfx_live(r) && __atomic_load_n(&r->native_override, __ATOMIC_SEQ_CST)) sc_pfx_pending(r);
    }
}

/* Release the token, carrying out what was posted meanwhile. A request posted
 * after the last check is taken by its poster (it retries the token). */
static inline void sc_pfx_release(struct sc_pfx_route *r, unsigned who, const struct sc_pfx_native *n, int restored) {
    for (unsigned round = 0; round < 3; ++round) {
        unsigned bits = __atomic_exchange_n(&r->req, 0, __ATOMIC_SEQ_CST);
        if (bits) sc_pfx_execute(r, bits, who, n, restored);
        restored = 0;
        __atomic_store_n(&r->busy, SC_PFX_FREE, __ATOMIC_SEQ_CST);
        if (!__atomic_load_n(&r->req, __ATOMIC_SEQ_CST) || round == 2 || !sc_pfx_token(r, who)) return;
    }
}

/* Post a request (replacing the `clear` bits) and carry it out at once when
 * the token is free; otherwise its holder does on release. Bounded: the
 * audio callback posts only ADOPT, with one fetch-or. */
static inline void sc_pfx_request(struct sc_pfx_route *r, unsigned bits, unsigned clear, unsigned who,
                                  const struct sc_pfx_native *n) {
    if (!clear) __atomic_fetch_or(&r->req, bits, __ATOMIC_SEQ_CST);
    else {
        unsigned old = __atomic_load_n(&r->req, __ATOMIC_SEQ_CST);
        while (!__atomic_compare_exchange_n(&r->req, &old, (old & ~clear) | bits, 1,
                                            __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST)) {}
    }
    if (sc_pfx_token(r, who)) sc_pfx_release(r, who, n, 0);
}

/* Audio callback, before deciding a block: take the token and the pending
 * restoration together. A route bound again meanwhile keeps its carrier. */
static inline int sc_pfx_restore_begin(struct sc_pfx_route *r, const struct sc_pfx_native *n) {
    if (__atomic_load_n(&r->restore_mix, __ATOMIC_SEQ_CST) != SC_PFX_RESTORE_PENDING || !sc_pfx_token(r, SC_PFX_AUDIO))
        return 0;
    unsigned pending = SC_PFX_RESTORE_PENDING;
    if (!sc_pfx_live(r) &&
        __atomic_compare_exchange_n(&r->restore_mix, &pending, SC_PFX_RESTORING, 0, __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST))
        return 1;
    sc_pfx_cancel_pending(r); /* bound again: the claim keeps the unity carrier */
    sc_pfx_release(r, SC_PFX_AUDIO, n, 0);
    return 0;
}
/* Second half: give the stock Mix back unless a claim already asked to keep
 * it, then release (a claim posted later re-applies unity before any render). */
static inline void sc_pfx_restore_end(struct sc_pfx_route *r, const struct sc_pfx_native *n) {
    int restored = 0;
    if (__atomic_load_n(&r->req, __ATOMIC_SEQ_CST) & (SC_PFX_REQ_KEEP | SC_PFX_REQ_HANDOFF)) {
        /* a claim keeps the carrier (same unit, or an alias's hand-off): no stock call */
    } else if (__atomic_exchange_n(&r->native_override, 0, __ATOMIC_SEQ_CST)) {
        void *h = __atomic_load_n(&r->mix_handler, __ATOMIC_ACQUIRE);
        unsigned mix = __atomic_load_n(&r->mix, __ATOMIC_ACQUIRE);
        sc_pfx_stock(n, h, mix);
        for (unsigned again = 0; again < 2 && __atomic_load_n(&r->mix, __ATOMIC_ACQUIRE) != mix; ++again) {
            mix = __atomic_load_n(&r->mix, __ATOMIC_ACQUIRE); /* a knob move landed meanwhile */
            sc_pfx_stock(n, h, mix);
        }
        restored = 1;
    }
    unsigned restoring = SC_PFX_RESTORING;
    __atomic_compare_exchange_n(&r->restore_mix, &restoring, 0, 0, __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST);
    sc_pfx_release(r, SC_PFX_AUDIO, n, restored);
}

/* Audio callback of `effect`, before rendering: apply its pending restorations
 * on the original DSP thread, never the polling worker. */
static inline void sc_pfx_restore_pending(void *effect, const struct sc_pfx_native *n) {
    if (!effect) return;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        if (__atomic_load_n(&r->effect, __ATOMIC_ACQUIRE) == effect && sc_pfx_restore_begin(r, n))
            sc_pfx_restore_end(r, n);
    }
}

/* Native Type change/switch on `owner`: the stock effect gets its Mix back,
 * at once, or by the callback that holds the route when it releases it. */
static inline void sc_pfx_restore_owner(void *owner, const struct sc_pfx_native *n) {
    if (!owner) return;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i)
        if (__atomic_load_n(&sc_pfx_routes[i].native_owner, __ATOMIC_ACQUIRE) == owner)
            sc_pfx_request(&sc_pfx_routes[i], SC_PFX_REQ_RESTORE, SC_PFX_REQ_KEEP | SC_PFX_REQ_ACTIVATE, SC_PFX_CTRL, n);
}

/* R1/R2: every other route that names `owner` gives it up: unbound at once
 * (no new render picks it), its unity duty handed to `keep` under its token
 * (now, or by the callback that holds it when it releases). The user's Mix
 * moves with it, so the carrier stays at unity and nothing restores stock Mix
 * underneath the new route. A pending challenge on the alias is a newer
 * selection of that unit and stays open (if it completes, that unit owns). */
static inline void sc_pfx_retire_owner_aliases(unsigned keep, void *owner, const struct sc_pfx_native *n) {
    if (!owner || keep >= SC_PFX_UNITS) return;
    struct sc_pfx_route *k = &sc_pfx_routes[keep];
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        if (i == keep) continue;
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        void *route_owner = __atomic_load_n(&r->owner, __ATOMIC_ACQUIRE);
        void *route_native = __atomic_load_n(&r->native_owner, __ATOMIC_ACQUIRE);
        if (route_owner != owner && route_native != owner) continue;
        __atomic_store_n(&r->owner, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->bound, 0, __ATOMIC_SEQ_CST);
        if (route_native && route_native != owner) continue; /* its duty belongs to another owner */
        __atomic_store_n(&k->mix, __atomic_load_n(&r->mix, __ATOMIC_ACQUIRE), __ATOMIC_RELEASE);
        if (route_owner == owner)
            __atomic_store_n(&k->parameter, __atomic_load_n(&r->parameter, __ATOMIC_ACQUIRE), __ATOMIC_RELEASE);
        if (!__atomic_load_n(&k->mix_handler, __ATOMIC_ACQUIRE))
            __atomic_store_n(&k->mix_handler, __atomic_load_n(&r->mix_handler, __ATOMIC_ACQUIRE), __ATOMIC_RELEASE);
        if (!__atomic_load_n(&k->native_owner, __ATOMIC_ACQUIRE))
            __atomic_store_n(&k->native_owner, owner, __ATOMIC_RELEASE);
        __atomic_store_n(&r->handoff, keep + 1, __ATOMIC_SEQ_CST);
        sc_pfx_request(r, SC_PFX_REQ_HANDOFF, 0, SC_PFX_CTRL, n);
    }
}

/* A completed challenge makes `unit` the owner's only route (R1). If the unit
 * last drove another native owner, that owner gets its stock Mix back first
 * (the exchange decides with a callback restoring it). Its own pending
 * restoration is cancelled under the token, or a callback that holds the
 * route is asked to keep (or re-apply) the unity carrier (R3). `mine` says
 * whether the caller holds the route's token. */
static inline void sc_pfx_take_owner(unsigned unit, void *owner, void *handler,
                                     const struct sc_pfx_native *n, int mine) {
    if (unit >= SC_PFX_UNITS || !owner) return;
    struct sc_pfx_route *r = &sc_pfx_routes[unit];
    void *previous = __atomic_load_n(&r->native_owner, __ATOMIC_ACQUIRE);
    if (previous && previous != owner) {
        sc_pfx_restore(r, n);
        __atomic_store_n(&r->effect, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->input_a, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->input_b, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->mix_handler, NULL, __ATOMIC_RELEASE);
        __atomic_store_n(&r->native_owner, NULL, __ATOMIC_RELEASE);
    }
    if (handler) __atomic_store_n(&r->mix_handler, handler, __ATOMIC_RELEASE);
    if (previous == owner || handler) __atomic_store_n(&r->native_owner, owner, __ATOMIC_RELEASE);
    if (mine) sc_pfx_cancel_pending(r);
    else sc_pfx_request(r, SC_PFX_REQ_KEEP, SC_PFX_REQ_RESTORE, SC_PFX_CTRL, n);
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
    if (claimed < SC_PFX_UNITS) {
        struct sc_pfx_route *r = &sc_pfx_routes[claimed];
        int mine = sc_pfx_token(r, SC_PFX_CTRL);
        sc_pfx_take_owner(claimed, owner, NULL, NULL, mine);
        sc_pfx_retire_owner_aliases(claimed, owner, NULL);
        __atomic_store_n(&r->owner, owner, __ATOMIC_RELEASE);
        if (mine) sc_pfx_release(r, SC_PFX_CTRL, NULL, 0);
    }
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
 * the Mix handler `handler`: bind the unit to the owner's carrier, holding the
 * unit's token so no callback restores or renders it half-claimed. The route
 * names its carrier before any alias is retired: a callback of that carrier
 * sees a route under control and renders dry, never stock at the unity Mix.
 * Without a unique carrier the unit stays stock and its Mix is given back. */
static inline int sc_pfx_claim(unsigned unit, void *owner, void *handler, const struct sc_pfx_native *n) {
    if (unit >= SC_PFX_UNITS || !owner || !n) return 0;
    struct sc_pfx_route *r = &sc_pfx_routes[unit];
    int mine = sc_pfx_token(r, SC_PFX_CTRL);
    void *carrier = n->carrier ? n->carrier(owner) : NULL;
    sc_pfx_take_owner(unit, owner, handler, n, mine);
    if (carrier) {
        void *a = NULL, *b = NULL;
        if (n->inputs) n->inputs(owner, &a, &b);
        __atomic_store_n(&r->input_a, a, __ATOMIC_RELEASE);
        __atomic_store_n(&r->input_b, b, __ATOMIC_RELEASE);
        __atomic_store_n(&r->time, sc_pfx_bits(n->rate ? n->rate(owner) : 0.5f), __ATOMIC_RELEASE);
        __atomic_store_n(&r->bands, sc_pfx_bits(n->bands ? n->bands(owner) : 0.5f), __ATOMIC_RELEASE);
        __atomic_store_n(&r->bands_set, 1, __ATOMIC_RELEASE);
        if (mine) __atomic_store_n(&r->effect, carrier, __ATOMIC_SEQ_CST);
    }
    sc_pfx_retire_owner_aliases(unit, owner, n);
    __atomic_store_n(&r->owner, owner, __ATOMIC_RELEASE);
    int ok = carrier && sc_pfx_bind(unit, owner, carrier);
    if (!ok) {
        if (mine) {
            unsigned bits = __atomic_exchange_n(&r->req, 0, __ATOMIC_SEQ_CST); /* a duty handed over first */
            if (bits) sc_pfx_execute(r, bits, SC_PFX_CTRL, n, 0);
            sc_pfx_restore(r, n);
        } else sc_pfx_request(r, SC_PFX_REQ_RESTORE, SC_PFX_REQ_KEEP | SC_PFX_REQ_ACTIVATE, SC_PFX_CTRL, n);
        sc_pfx_unbind_owner(owner);
    }
    if (mine) {
        /* A newer arm of this unit raced the claim: never keep unity unscheduled. */
        if (!sc_pfx_live(r) && __atomic_load_n(&r->native_override, __ATOMIC_SEQ_CST)) sc_pfx_pending(r);
        sc_pfx_release(r, SC_PFX_CTRL, n, 0);
    }
    return ok;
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
        sc_pfx_retire_owner_aliases(unit, owner, NULL);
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
    __atomic_store_n(&r->bound, route, __ATOMIC_SEQ_CST);
    if (__atomic_load_n(&r->native_override, __ATOMIC_SEQ_CST)) sc_pfx_cancel_pending(r);
    return 1;
}

/* Owner destruction: the stock object is gone, so nothing is restored. The
 * route is unbound at once; its duty is dropped under its token, by the
 * callback that holds it (rendering from its snapshot) when it releases. An
 * open challenge of a unit stays open (its next owner may complete it). */
static inline void sc_pfx_forget_owner(void *owner) {
    if (!owner) return;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        if (__atomic_load_n(&r->owner, __ATOMIC_ACQUIRE) == owner ||
            __atomic_load_n(&r->native_owner, __ATOMIC_ACQUIRE) == owner) {
            __atomic_store_n(&r->owner, NULL, __ATOMIC_RELEASE);
            __atomic_store_n(&r->bound, 0, __ATOMIC_SEQ_CST);
            __atomic_store_n(&r->bands_set, 0, __ATOMIC_RELEASE);
            __atomic_store_n(&r->bands, sc_pfx_bits(0.5f), __ATOMIC_RELEASE);
            sc_pfx_request(r, SC_PFX_REQ_DROP, ~0u, SC_PFX_CTRL, NULL);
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
 * Wet/Dry. Taking the duty (activation) needs the route's token
 * (SC_PFX_MIX_UNITY_HELD); when a callback holds the route, the value goes to
 * stock and that callback activates on release. Otherwise the value reaches
 * the stock Mix unchanged and every route that named the owner drops its
 * override, because stock now holds the user's Mix (SC_PFX_MIX_STOCK). */
static inline struct sc_pfx_route *sc_pfx_mix_event(void *owner, void *handler, float value,
                                                    const struct sc_pfx_native *n, int *held) {
    *held = 0;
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
        __atomic_store_n(&r->native_override, 0, __ATOMIC_SEQ_CST);
        sc_pfx_cancel_pending(r);
    }
    if (!live) return NULL;
    __atomic_store_n(&live->mix, bits, __ATOMIC_RELEASE);
    __atomic_store_n(&live->mix_handler, handler, __ATOMIC_RELEASE);
    __atomic_store_n(&live->native_owner, owner, __ATOMIC_RELEASE);
    if (__atomic_load_n(&live->native_override, __ATOMIC_SEQ_CST)) return live; /* duty unchanged */
    if (sc_pfx_token(live, SC_PFX_CTRL)) {
        sc_pfx_activate(live);
        *held = 1;
        return live;
    }
    sc_pfx_request(live, SC_PFX_REQ_ACTIVATE, SC_PFX_REQ_RESTORE, SC_PFX_CTRL, n);
    return NULL;
}

/* After the stock Mix received unity for `live`: a concurrent arm to stock
 * must still find its restoration scheduled; then the token is released. */
static inline void sc_pfx_mix_unity_applied(struct sc_pfx_route *live, int forward, const struct sc_pfx_native *n) {
    if (!live) return;
    if (!sc_pfx_live(live) && __atomic_load_n(&live->native_override, __ATOMIC_SEQ_CST)) sc_pfx_pending(live);
    if (forward == SC_PFX_MIX_UNITY_HELD) sc_pfx_release(live, SC_PFX_CTRL, n, 0);
}

/* The whole stock MIX dispatcher decision. Returns SC_PFX_MIX_CONSUMED (drop
 * the event), SC_PFX_MIX_UNITY / SC_PFX_MIX_UNITY_HELD (forward unity, then
 * sc_pfx_mix_unity_applied) or SC_PFX_MIX_STOCK (forward the event unchanged). */
static inline int sc_pfx_mix_dispatch(void *owner, void *handler, float value,
                                      const struct sc_pfx_native *n, struct sc_pfx_route **live) {
    *live = NULL;
    if (sc_pfx_mix_challenge(owner, handler, value, n)) return SC_PFX_MIX_CONSUMED;
    sc_pfx_control(owner, 0, value);
    int held;
    *live = sc_pfx_mix_event(owner, handler, value, n, &held);
    return *live ? (held ? SC_PFX_MIX_UNITY_HELD : SC_PFX_MIX_UNITY) : SC_PFX_MIX_STOCK;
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
    if (!found || !sc_pfx_token(found, SC_PFX_AUDIO)) return NULL;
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

/* Audio callback of `effect`: decide the block under the route's token. The
 * returned route is held, `render_override` is the snapshot to render from
 * (1: PX over the unity carrier, 0: stock at the user's Mix), and
 * sc_pfx_leave_audio() releases it. NULL with *hold set: a route of this
 * carrier is under control, ambiguous, or holds unity without being bound;
 * leave the block dry (never stock at unity). NULL without *hold: stock. */
static inline struct sc_pfx_route *sc_pfx_enter_audio(void *effect, void *buffers, unsigned *mode, int *hold,
                                                      const struct sc_pfx_native *n) {
    *hold = 0;
    if (!effect) return NULL;
    struct sc_pfx_route *found = NULL;
    unsigned generation = 0, candidates = 0, unity = 0, found_unity = 0;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        if (__atomic_load_n(&r->effect, __ATOMIC_SEQ_CST) != effect) continue;
        if (__atomic_load_n(&r->busy, __ATOMIC_SEQ_CST) == SC_PFX_CTRL) { *hold = 1; return NULL; }
        unsigned held = __atomic_load_n(&r->native_override, __ATOMIC_SEQ_CST);
        unity += held;
        if (!sc_pfx_live(r)) continue;
        if (buffers && __atomic_load_n(&r->input_a, __ATOMIC_ACQUIRE) != buffers &&
            __atomic_load_n(&r->input_b, __ATOMIC_ACQUIRE) != buffers) continue;
        ++candidates; found = r; found_unity = held;
        generation = __atomic_load_n(&r->route, __ATOMIC_ACQUIRE);
    }
    if (candidates > 1) { *hold = 1; return NULL; }
    if (!found) { *hold = unity != 0; return NULL; }
    if (!sc_pfx_token(found, SC_PFX_AUDIO)) { *hold = 1; return NULL; }
    unsigned override = __atomic_load_n(&found->native_override, __ATOMIC_SEQ_CST);
    if (__atomic_load_n(&found->route, __ATOMIC_SEQ_CST) != generation || !sc_pfx_live(found) ||
        __atomic_load_n(&found->effect, __ATOMIC_SEQ_CST) != effect ||
        (buffers && __atomic_load_n(&found->input_a, __ATOMIC_ACQUIRE) != buffers &&
         __atomic_load_n(&found->input_b, __ATOMIC_ACQUIRE) != buffers) ||
        (!override && unity > found_unity)) {
        sc_pfx_release(found, SC_PFX_AUDIO, n, 0);
        *hold = 1;
        return NULL;
    }
    found->render_override = override;
    *mode = generation & 7;
    found->render_epoch = generation & ~7u;
    return found;
}
static inline void sc_pfx_leave_audio(struct sc_pfx_route *r, const struct sc_pfx_native *n) {
    sc_pfx_release(r, SC_PFX_AUDIO, n, 0);
}
#endif
