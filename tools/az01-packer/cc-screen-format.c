/* Sandbox-only. Never ship this library.
 * Engine's windows are ARGB8888. The display of a unit takes that for its first plane, the virtual card of a build host takes XRGB8888 there
 * and refuses Engine's first mode set ("Could not set DRM mode for screen Virtual1 (Invalid argument)"), with every version of ours and with the
 * official Engine alone. The same memory is announced as XRGB8888 here; nothing else changes.
 * SCREEN_MODE=800x1280: the card says it has that one mode (SYSTEM ONE's panel stands upright, the virtual card is 1280 x 800). */
#define _GNU_SOURCE
#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

struct mode { uint32_t clock; uint16_t h, h0, h1, ht, hskew, v, v0, v1, vt, vscan; uint32_t hz, flags, type; char name[32]; };
struct connector { uint32_t id, encoder, type, type_id; int connection; uint32_t mm_w, mm_h; int subpixel, n_modes; struct mode *modes; };

struct connector *drmModeGetConnector(int fd, uint32_t id) {
    struct connector *(*real)(int, uint32_t) = dlsym(RTLD_NEXT, "drmModeGetConnector");
    struct connector *c = real(fd, id);
    const char *want = getenv("SCREEN_MODE");
    unsigned w, h;
    if (c && c->n_modes > 0 && want && sscanf(want, "%ux%u", &w, &h) == 2) {
        c->modes[0] = (struct mode){(w + 80) * (h + 20) * 60 / 1000, (uint16_t)w, (uint16_t)(w + 24), (uint16_t)(w + 48), (uint16_t)(w + 80), 0,
                                    (uint16_t)h, (uint16_t)(h + 4), (uint16_t)(h + 10), (uint16_t)(h + 20), 0, 60, 0, 8 | 64 /* preferred */, ""};
        snprintf(c->modes[0].name, sizeof c->modes[0].name, "%ux%u", w, h);
        c->n_modes = 1;
    }
    return c;
}

static uint32_t opaque(uint32_t format) { return format == 0x34325241u /* AR24 */ ? 0x34325258u /* XR24 */ : format; }

int drmModeAddFB2(int fd, uint32_t w, uint32_t h, uint32_t format, const uint32_t handles[4], const uint32_t pitches[4], const uint32_t offsets[4],
                  uint32_t *id, uint32_t flags) {
    int (*real)(int, uint32_t, uint32_t, uint32_t, const uint32_t *, const uint32_t *, const uint32_t *, uint32_t *, uint32_t) = dlsym(RTLD_NEXT, "drmModeAddFB2");
    return real(fd, w, h, opaque(format), handles, pitches, offsets, id, flags);
}

int drmModeAddFB2WithModifiers(int fd, uint32_t w, uint32_t h, uint32_t format, const uint32_t handles[4], const uint32_t pitches[4],
                               const uint32_t offsets[4], const uint64_t modifier[4], uint32_t *id, uint32_t flags) {
    int (*real)(int, uint32_t, uint32_t, uint32_t, const uint32_t *, const uint32_t *, const uint32_t *, const uint64_t *, uint32_t *, uint32_t) =
        dlsym(RTLD_NEXT, "drmModeAddFB2WithModifiers");
    return real(fd, w, h, opaque(format), handles, pitches, offsets, modifier, id, flags);
}
