/* Bounded, nonblocking selector routes. Control/event writers publish only
 * atomic words; an audio callback exclusively owns its DSP bank via one CAS.
 * An absent/ambiguous/stale binding always leaves the carrier untouched.
 *
 * Route state machine (docs/fx-selector.md has the full table). Every route
 * flag changes only in this header; engine_ui_hook.c supplies the native
 * operations through struct sc_pfx_native and forwards what these functions
 * decide. The rules, checked after every step by test_pioneer_selector.c's
 * transition matrix and by its two-thread interleaving explorer:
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
 * Handoff between the audio callback and the control (event) threads: one
 * gate word for all selector state (free, audio, or control).
 *  - Every write of a duty word (`native_override`, and `restore_mix` beyond
 *    the worker's mailbox bit), of the binding words a callback renders from,
 *    every stock Mix call for a carrier with routes, and every native lookup
 *    of an owner (carrier, buffers, Rate, FilterCutoff, active effect) happen
 *    under the gate. Those transitions are the sequential state machine above.
 *  - The audio callback takes the gate (one CAS) for its whole Flanger block,
 *    restores, decides, renders from that state and lets it go (one store).
 *    It never carries out control work and never waits: if the gate is held
 *    or a control caller is waiting for it, the block is left dry (never
 *    stock at unity).
 *  - A control operation (claim, Mix, Type change, owner destruction) takes a
 *    ticket, waits for its turn and the gate, then looks up and changes
 *    state under it on its own thread. While any ticket is outstanding the
 *    callback does not take the gate, so a caller waits for at most the block
 *    already in flight plus the control operations ahead of it, in ticket
 *    order. Nothing is queued: nothing can overflow, be dropped or be left.
 *  - Deadline: a caller still waiting after SC_PFX_DEADLINE_NS (10 ms; the
 *    holder is stalled or dead) enters the sticky fault state (sc_pfx_fault_*): PX is
 *    off until Engine restarts, every gated block is dry, claims are refused
 *    and counted, and control events act as stock does. No route is changed
 *    half-way: the late caller never got the gate.
 *  - Before PX is first selected in the process nothing can name an owner,
 *    so Mix events forward to stock without the gate, announced in
 *    `sc_pfx_bypass`; the first selection waits for those to finish (poll
 *    worker) before any challenge can be sent.
 * The poll worker (sc_pfx_arm) is the one writer outside the gate: it writes
 * the selection words, clears `owner`/`bound` (a re-armed route is never
 * live: its generation changed) and sets the `restore_mix` mailbox; it never
 * writes `native_override` nor calls stock Mix. Engine renders the carriers on
 * its one audio thread; were a second one to contend for the gate, its block
 * would render dry, never wrong. */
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
enum { SC_PFX_MIX_STOCK = 0, SC_PFX_MIX_CONSUMED = 1, SC_PFX_MIX_UNITY = 2, SC_PFX_MIX_UNITY_HELD = 3,
       SC_PFX_MIX_STOCK_HELD = 4, SC_PFX_MIX_BYPASS = 5 };
enum { SC_PFX_FREE = 0, SC_PFX_AUDIO = 1, SC_PFX_CTRL = 2 };       /* gate holder */
enum { SC_PFX_RESTORE_PENDING = 1 };                                /* `restore_mix` mailbox */
#define SC_PFX_HOLDER(w) ((w) & 3u)
static struct sc_pfx_route sc_pfx_routes[SC_PFX_UNITS];
#define SC_PFX_HAS_TICKETS 1
static unsigned sc_pfx_gate;                     /* SC_PFX_FREE, SC_PFX_AUDIO or SC_PFX_CTRL */
static unsigned sc_pfx_next, sc_pfx_serving;     /* control tickets: they differ while a caller holds or waits */
static unsigned sc_pfx_fault;                    /* sticky: a control caller missed the deadline */
static unsigned sc_pfx_timeouts, sc_pfx_refused; /* callers that missed it; claims refused in the fault state */
static unsigned sc_pfx_used;                     /* PX was selected in this process */
static unsigned sc_pfx_bypass;                   /* Mix events on the stock path from before that, in flight */

/* Control callers and the poll worker, never the Flanger block itself: one
 * step of a bounded wait. Engine delivers the DSP events on its real-time
 * render threads (JP21: AudioDuplex and AudioRenderer2-4, SCHED_RR 49), so
 * this is the only wait on those threads. It normally ends within one
 * Flanger call (well under 1 ms). Spin briefly, then sleep 20 us per step (a
 * holder preempted on the same core still finishes). Returns 1 once
 * SC_PFX_DEADLINE_NS have passed since the first sleep: the holder is
 * stalled or dead, and the caller enters the fault state. */
#ifndef SC_PFX_DEADLINE_NS
#define SC_PFX_DEADLINE_NS 10000000LL
#endif
#include <time.h>
struct sc_pfx_wait { unsigned spins; long long start; };
static inline long long sc_pfx_now_ns(void) {
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    return (long long)t.tv_sec * 1000000000LL + t.tv_nsec;
}
static inline int sc_pfx_wait_default(struct sc_pfx_wait *w) {
    if (++w->spins <= 256) return 0;
    long long now = sc_pfx_now_ns();
    if (w->spins == 257) w->start = now;
    else if (now - w->start > SC_PFX_DEADLINE_NS) return 1;
    struct timespec pause = { 0, 20000 };
    nanosleep(&pause, NULL);
    return 0;
}
#ifndef SC_PFX_WAIT_STEP
#define SC_PFX_WAIT_STEP(w) sc_pfx_wait_default(w)
#endif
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
    if (mode && !__atomic_load_n(&sc_pfx_used, __ATOMIC_SEQ_CST)) {
        /* First PX selection (poll worker): from now on Mix events take the
         * gate. One that took the stock path before may still be forwarding;
         * let it finish, so no such forward lands after a claim. The handshake
         * cannot start before this returns (its challenges follow the ack). */
        __atomic_store_n(&sc_pfx_used, 1, __ATOMIC_SEQ_CST);
        struct sc_pfx_wait w = { 0, 0 };
        while (__atomic_load_n(&sc_pfx_bypass, __ATOMIC_SEQ_CST) && !SC_PFX_WAIT_STEP(&w)) {}
    }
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
 * Mix restoration (mailbox bit); a claim that completes first takes it back.
 * Unbound first: a gate holder that activates this route sees it unbound in
 * its post-check, and a callback never restores under a route still bound. */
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
    if (__atomic_load_n(&r->native_override, __ATOMIC_SEQ_CST)) {
        unsigned idle = 0;
        __atomic_compare_exchange_n(&r->restore_mix, &idle, SC_PFX_RESTORE_PENDING, 0,
                                    __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST);
    }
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
            __atomic_exchange_n(&r->restore_mix, 0, __ATOMIC_ACQ_REL) && !sc_pfx_live(r)) sc_pfx_restore(r, n);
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

/* Under the gate, after the challenge of `unit` completed on `owner` through
 * the Mix handler `handler`: bind the unit to the owner's carrier. The native
 * lookups (`carrier`, buffers, Rate, FilterCutoff) were made by the event
 * thread while the owner was alive. Without a unique carrier the unit stays
 * stock and the stock Mix is given back now. */
static inline int sc_pfx_claim_with(unsigned unit, void *owner, void *handler, void *carrier,
                                    void *a, void *b, unsigned time, unsigned bands,
                                    const struct sc_pfx_native *n) {
    if (unit >= SC_PFX_UNITS || !owner) return 0;
    struct sc_pfx_route *r = &sc_pfx_routes[unit];
    sc_pfx_take_owner(unit, owner, handler, n);
    int ok = 0;
    if (carrier) {
        __atomic_store_n(&r->input_a, a, __ATOMIC_RELEASE);
        __atomic_store_n(&r->input_b, b, __ATOMIC_RELEASE);
        __atomic_store_n(&r->time, time, __ATOMIC_RELEASE);
        __atomic_store_n(&r->bands, bands, __ATOMIC_RELEASE);
        __atomic_store_n(&r->bands_set, 1, __ATOMIC_RELEASE);
        ok = sc_pfx_bind(unit, owner, carrier);
    }
    if (!ok) {
        sc_pfx_restore(r, n);
        sc_pfx_unbind_owner(owner);
        return 0;
    }
    /* A newer arm of this unit raced the claim: never keep unity unscheduled. */
    if (!sc_pfx_live(r) && __atomic_load_n(&r->native_override, __ATOMIC_SEQ_CST)) {
        unsigned idle = 0;
        __atomic_compare_exchange_n(&r->restore_mix, &idle, SC_PFX_RESTORE_PENDING, 0,
                                    __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST);
    }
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

/* Under the gate, owner destruction: the stock object is gone, nothing is restored. An
 * open challenge of a unit stays open (its next owner may complete it). */
static inline void sc_pfx_forget_seq(void *owner) {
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

/* Under the gate: a normal (non-challenge) Mix event on `owner`. The owner's
 * live PX route, when its carrier is the active effect (`active`, looked up
 * by the event thread), records the value and keeps the stock Mix at unity
 * (returned): our DSP owns Wet/Dry. Otherwise the value reaches the stock Mix
 * unchanged and every route that named the owner drops its override, because
 * stock now holds the user's Mix (NULL). */
static inline struct sc_pfx_route *sc_pfx_mix_event(void *owner, void *handler, float value, int active) {
    if (!owner) return NULL;
    unsigned bits = sc_pfx_bits(value);
    struct sc_pfx_route *live = NULL;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        if (__atomic_load_n(&r->owner, __ATOMIC_ACQUIRE) != owner || !sc_pfx_live(r)) continue;
        if (active) live = r;
        break;
    }
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        if (r == live) continue;
        if (__atomic_load_n(&r->owner, __ATOMIC_ACQUIRE) != owner &&
            __atomic_load_n(&r->native_owner, __ATOMIC_ACQUIRE) != owner) continue;
        __atomic_store_n(&r->mix, bits, __ATOMIC_RELEASE);
        __atomic_store_n(&r->native_override, 0, __ATOMIC_SEQ_CST);
        __atomic_store_n(&r->restore_mix, 0, __ATOMIC_SEQ_CST);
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
static inline void sc_pfx_unity_check(struct sc_pfx_route *live) {
    if (live && !sc_pfx_live(live) && __atomic_load_n(&live->native_override, __ATOMIC_SEQ_CST)) {
        unsigned idle = 0;
        __atomic_compare_exchange_n(&live->restore_mix, &idle, SC_PFX_RESTORE_PENDING, 0,
                                    __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST);
    }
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

/* ---- Gate between the audio callback and the control threads ------------- */
static const struct sc_pfx_native *sc_pfx_ops;   /* native operations for callers without them */

static inline const struct sc_pfx_native *sc_pfx_native_for(const struct sc_pfx_native *n) {
    if (n) {
        if (__atomic_load_n(&sc_pfx_ops, __ATOMIC_ACQUIRE) != n) __atomic_store_n(&sc_pfx_ops, n, __ATOMIC_RELEASE);
        return n;
    }
    return __atomic_load_n(&sc_pfx_ops, __ATOMIC_ACQUIRE);
}

/* One attempt to take the free gate (one CAS; no loop). */
static inline int sc_pfx_gate_take(unsigned who) {
    unsigned free_ = SC_PFX_FREE;
    return __atomic_compare_exchange_n(&sc_pfx_gate, &free_, who, 0, __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST);
}
static inline void sc_pfx_gate_release(void) {
    __atomic_store_n(&sc_pfx_gate, SC_PFX_FREE, __ATOMIC_SEQ_CST);
}

/* Control thread: take a ticket, wait for its turn and the gate. While the
 * ticket is outstanding the audio callback leaves the gate alone, so this
 * waits for at most the block in flight and the callers ahead (in ticket
 * order). Returns 1 holding the gate; 0 in the fault state, entered here when
 * the deadline passes (the holder is stalled or dead), or already entered. */
static inline int sc_pfx_ctrl_acquire(void) {
    if (__atomic_load_n(&sc_pfx_fault, __ATOMIC_SEQ_CST)) return 0;
    unsigned ticket = __atomic_fetch_add(&sc_pfx_next, 1, __ATOMIC_SEQ_CST);
    struct sc_pfx_wait w = { 0, 0 };
    while (__atomic_load_n(&sc_pfx_serving, __ATOMIC_SEQ_CST) != ticket || !sc_pfx_gate_take(SC_PFX_CTRL)) {
        if (__atomic_load_n(&sc_pfx_fault, __ATOMIC_SEQ_CST)) return 0;
        if (SC_PFX_WAIT_STEP(&w)) {
            __atomic_fetch_add(&sc_pfx_timeouts, 1, __ATOMIC_SEQ_CST);
            __atomic_store_n(&sc_pfx_fault, 1, __ATOMIC_SEQ_CST);
            return 0;
        }
    }
    return 1;
}
static inline void sc_pfx_ctrl_release(void) {
    __atomic_store_n(&sc_pfx_gate, SC_PFX_FREE, __ATOMIC_SEQ_CST);
    __atomic_fetch_add(&sc_pfx_serving, 1, __ATOMIC_SEQ_CST); /* only the holder advances it */
}

static inline int sc_pfx_names_any(void *owner) {
    if (!owner) return 0;
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i)
        if (__atomic_load_n(&sc_pfx_routes[i].owner, __ATOMIC_SEQ_CST) == owner ||
            __atomic_load_n(&sc_pfx_routes[i].native_owner, __ATOMIC_SEQ_CST) == owner) return 1;
    return 0;
}

/* ---- Fault state: a control caller missed the deadline -------------------
 * PX is off until Engine restarts. The audio callback leaves every gated
 * block dry, whatever the routes say (the stalled holder may be half-way).
 * Claims are refused (the challenge is consumed, the unit stays stock, the
 * count is in `sc_pfx_refused`, the poll worker logs the fault). Every other
 * event acts as stock does and touches only these words, never through a
 * dead owner: a Mix reaches stock unchanged and the owner's routes drop the
 * override (stock holds the user's Mix again); a Type change gives the stock
 * Mix back first; a destroyed owner is forgotten. Nothing dereferences an
 * owner here. A holder that ever resumes finishes its own operation. */
static inline int sc_pfx_challenge_bits(unsigned bits) {
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        unsigned generation = __atomic_load_n(&r->challenge_route, __ATOMIC_ACQUIRE);
        if (generation && (bits == __atomic_load_n(&r->challenge_a, __ATOMIC_RELAXED) ||
                           bits == __atomic_load_n(&r->challenge_b, __ATOMIC_RELAXED))) return 1;
    }
    return 0;
}
static inline void sc_pfx_fault_mix(void *owner) {
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i)
        if (__atomic_load_n(&sc_pfx_routes[i].native_owner, __ATOMIC_ACQUIRE) == owner) {
            __atomic_store_n(&sc_pfx_routes[i].native_override, 0, __ATOMIC_SEQ_CST);
            __atomic_store_n(&sc_pfx_routes[i].restore_mix, 0, __ATOMIC_SEQ_CST);
        }
}
static inline void sc_pfx_fault_type(void *owner, const struct sc_pfx_native *n) {
    sc_pfx_restore_owner(owner, n); /* whoever clears the override applies the user's Mix, once */
}
static inline void sc_pfx_fault_forget(void *owner) {
    for (unsigned i = 0; i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        if (__atomic_load_n(&r->owner, __ATOMIC_ACQUIRE) == owner ||
            __atomic_load_n(&r->native_owner, __ATOMIC_ACQUIRE) == owner) {
            __atomic_store_n(&r->native_override, 0, __ATOMIC_SEQ_CST);
            __atomic_store_n(&r->restore_mix, 0, __ATOMIC_SEQ_CST);
            __atomic_store_n(&r->bound, 0, __ATOMIC_SEQ_CST);
            __atomic_store_n(&r->owner, NULL, __ATOMIC_SEQ_CST);
            __atomic_store_n(&r->native_owner, NULL, __ATOMIC_SEQ_CST);
            __atomic_store_n(&r->mix_handler, NULL, __ATOMIC_SEQ_CST);
            __atomic_store_n(&r->effect, NULL, __ATOMIC_SEQ_CST);
            __atomic_store_n(&r->input_a, NULL, __ATOMIC_SEQ_CST);
            __atomic_store_n(&r->input_b, NULL, __ATOMIC_SEQ_CST);
        }
        if (__atomic_load_n(&r->challenge_owner, __ATOMIC_ACQUIRE) == owner)
            __atomic_store_n(&r->challenge_owner, NULL, __ATOMIC_RELEASE);
    }
}

/* Control thread, the stock MIX dispatcher. Returns:
 *  SC_PFX_MIX_CONSUMED   a challenge: drop the event;
 *  SC_PFX_MIX_STOCK      forward unchanged (no owner, or the fault state);
 *  SC_PFX_MIX_BYPASS     forward unchanged, then sc_pfx_mix_forwarded (PX
 *                        never selected yet: the announced stock path);
 *  SC_PFX_MIX_UNITY_HELD / SC_PFX_MIX_STOCK_HELD  forward unity / unchanged
 *                        under the gate, then sc_pfx_mix_forwarded.
 * Every lookup of the owner (carrier, buffers, Rate, FilterCutoff, active
 * effect) happens under the gate: an owner destroyed on another thread was
 * forgotten before, so nothing binds or calls it. */
static inline int sc_pfx_mix_dispatch(void *owner, void *handler, float value,
                                      const struct sc_pfx_native *n, struct sc_pfx_route **live) {
    *live = NULL;
    if (!owner) return SC_PFX_MIX_STOCK;
    n = sc_pfx_native_for(n);
    __atomic_fetch_add(&sc_pfx_bypass, 1, __ATOMIC_SEQ_CST);
    if (!__atomic_load_n(&sc_pfx_used, __ATOMIC_SEQ_CST)) return SC_PFX_MIX_BYPASS;
    __atomic_fetch_sub(&sc_pfx_bypass, 1, __ATOMIC_SEQ_CST);
    if (!sc_pfx_ctrl_acquire()) {
        if (sc_pfx_challenge_bits(sc_pfx_bits(value))) {
            __atomic_fetch_add(&sc_pfx_refused, 1, __ATOMIC_SEQ_CST);
            return SC_PFX_MIX_CONSUMED;
        }
        sc_pfx_fault_mix(owner);
        return SC_PFX_MIX_STOCK;
    }
    unsigned claimed;
    if (sc_pfx_challenge_match(owner, value, &claimed)) {
        if (claimed < SC_PFX_UNITS) {
            struct sc_pfx_route *r = &sc_pfx_routes[claimed];
            unsigned gen = __atomic_load_n(&r->route, __ATOMIC_ACQUIRE);
            void *carrier = n && n->carrier ? n->carrier(owner) : NULL, *a = NULL, *b = NULL;
            if (carrier && n->inputs) n->inputs(owner, &a, &b);
            unsigned time = sc_pfx_bits(n && n->rate ? n->rate(owner) : 0.5f);
            unsigned bands = sc_pfx_bits(n && n->bands ? n->bands(owner) : 0.5f);
            /* A unit the poll worker re-armed meanwhile waits for its new challenge. */
            if (!((__atomic_load_n(&r->route, __ATOMIC_ACQUIRE) ^ gen) & ~7u))
                sc_pfx_claim_with(claimed, owner, handler, carrier, a, b, time, bands, n);
        }
        sc_pfx_ctrl_release();
        return SC_PFX_MIX_CONSUMED;
    }
    /* No route names the owner: forwarded under the gate all the same, so a
     * claim of this owner on another thread cannot slip in before it lands. */
    if (!sc_pfx_names_any(owner)) return SC_PFX_MIX_STOCK_HELD;
    int active = n && n->carrier_active && n->carrier_active(owner);
    *live = sc_pfx_mix_event(owner, handler, value, active);
    return *live ? SC_PFX_MIX_UNITY_HELD : SC_PFX_MIX_STOCK_HELD;
}
/* After forwarding a *_HELD or BYPASS decision: post-check, let go. */
static inline void sc_pfx_mix_forwarded(struct sc_pfx_route *live, int forward, const struct sc_pfx_native *n) {
    (void)n;
    if (forward == SC_PFX_MIX_BYPASS) { __atomic_fetch_sub(&sc_pfx_bypass, 1, __ATOMIC_SEQ_CST); return; }
    if (forward != SC_PFX_MIX_UNITY_HELD && forward != SC_PFX_MIX_STOCK_HELD) return;
    sc_pfx_unity_check(live);
    sc_pfx_ctrl_release();
}

/* Control thread, native Type change/switch on `owner`: the stock effect gets
 * its Mix back and the owner's routes are unbound. */
static inline void sc_pfx_type_change(void *owner, const struct sc_pfx_native *n) {
    if (!owner || !__atomic_load_n(&sc_pfx_used, __ATOMIC_SEQ_CST)) return; /* nothing names an owner yet */
    n = sc_pfx_native_for(n);
    if (!sc_pfx_ctrl_acquire()) { sc_pfx_fault_type(owner, n); return; }
    sc_pfx_restore_owner(owner, n);
    sc_pfx_unbind_owner(owner);
    sc_pfx_ctrl_release();
}

/* Control thread, owner destruction: nothing is restored (the stock object is
 * gone). Its routes and challenge words are dropped under the gate before
 * this returns, so no audio block or later claim can still use the owner. */
static inline void sc_pfx_forget_owner(void *owner) {
    if (!owner || !__atomic_load_n(&sc_pfx_used, __ATOMIC_SEQ_CST)) return;
    if (!sc_pfx_ctrl_acquire()) { sc_pfx_fault_forget(owner); return; }
    sc_pfx_forget_seq(owner);
    sc_pfx_ctrl_release();
}

/* Audio callback of `effect`, start of a block: take the gate (one CAS),
 * give back pending stock Mix restorations of this carrier, and decide. The
 * returned route renders PX when `render_override` is 1, stock at the user's
 * Mix when 0; NULL without *hold: stock. In all three the gate stays held
 * until sc_pfx_audio_end(). NULL with *hold: a control caller holds or waits
 * for the gate, the state is ambiguous, or the fault state; the gate is not
 * held, leave the block dry (never stock at unity). */
static inline struct sc_pfx_route *sc_pfx_audio_begin(void *effect, void *buffers, unsigned *mode, int *hold,
                                                      const struct sc_pfx_native *n) {
    *hold = 0;
    *mode = 0;
    if (__atomic_load_n(&sc_pfx_fault, __ATOMIC_SEQ_CST) ||
        __atomic_load_n(&sc_pfx_next, __ATOMIC_SEQ_CST) != __atomic_load_n(&sc_pfx_serving, __ATOMIC_SEQ_CST) ||
        !sc_pfx_gate_take(SC_PFX_AUDIO)) { *hold = 1; return NULL; }
    n = sc_pfx_native_for(n);
    sc_pfx_restore_pending(effect, n);
    struct sc_pfx_route *found = NULL;
    unsigned generation = 0, candidates = 0, unity = 0, found_unity = 0;
    for (unsigned i = 0; effect && i < SC_PFX_UNITS; ++i) {
        struct sc_pfx_route *r = &sc_pfx_routes[i];
        if (__atomic_load_n(&r->effect, __ATOMIC_ACQUIRE) != effect) continue;
        unsigned held = __atomic_load_n(&r->native_override, __ATOMIC_ACQUIRE);
        unity += held;
        if (!sc_pfx_live(r)) continue;
        if (buffers && __atomic_load_n(&r->input_a, __ATOMIC_ACQUIRE) != buffers &&
            __atomic_load_n(&r->input_b, __ATOMIC_ACQUIRE) != buffers) continue;
        ++candidates; found = r; found_unity = held;
        generation = __atomic_load_n(&r->route, __ATOMIC_ACQUIRE);
    }
    if (candidates > 1 || (!found && unity) || (found && !found_unity && unity)) {
        sc_pfx_gate_release();
        *hold = 1;
        return NULL;
    }
    if (found) {
        found->render_override = found_unity;
        *mode = generation & 7;
        found->render_epoch = generation & ~7u;
    }
    return found;
}
static inline void sc_pfx_audio_end(const struct sc_pfx_native *n) {
    (void)n;
    sc_pfx_gate_release(); /* one store: the callback never carries out control work */
}
#endif
