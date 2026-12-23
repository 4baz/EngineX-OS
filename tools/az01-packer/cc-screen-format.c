/* Sandbox-only. Never ship this library.
 * Engine's windows are ARGB8888. The display of a unit takes that for its first plane, the virtual card of a build host takes XRGB8888 there
 * and refuses Engine's first mode set ("Could not set DRM mode for screen Virtual1 (Invalid argument)"), with every version of ours and with the
 * official Engine alone. The same memory is announced as XRGB8888 here; nothing else changes. */
#define _GNU_SOURCE
#include <dlfcn.h>
#include <stdint.h>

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
