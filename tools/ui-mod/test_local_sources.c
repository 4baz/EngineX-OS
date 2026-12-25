// #570: a CDJ, a NAS and the other sources of the DJ's own network open and load without internet; TIDAL and the services still ask for it.
// Engine's own code decides here: the test puts stock Engine 5.4.0 programs into memory and asks the very function selectSourceProvider and
// canLoadToDeck ask, before the hook (Engine refuses every source shown in TIDAL's place) and after it.
//   arm-linux-gnueabihf-gcc -O2 -Wall -Wextra -o test_local_sources test_local_sources.c -ldl -lpthread
//   ./test_local_sources <engine-5.4.0-gen1> <engine-5.4.0-sclive4>
//   gcc -O2 -Wall -Wextra -o test_local_sources64 test_local_sources.c -ldl -lpthread
//   ./test_local_sources64 <engine-5.4.0-az04>
#define _GNU_SOURCE
#define ENGINE_UI_HOOK_TEST
int hook_test_engine = 1;
#include "engine_ui_hook.c"
#include <assert.h>
#include "test_engine_image.h"

static char settings[] = "/tmp/local-sources-XXXXXX";
static void choose(const char *text) {
    FILE *f = fopen(settings, "w");
    assert(f && fputs(text, f) >= 0 && !fclose(f));
}

static int online;
static unsigned char is_online(void *self) { (void)self; return (unsigned char)online; }
static unsigned char yes(void *self) { (void)self; return 1; }
static unsigned char no(void *self) { (void)self; return 0; }

// The Track of a list's row, as far as it is read: the text of its address.
static char track[0x200];
static void song(const char *uri) {
    const struct { const char *text; size_t size; } at = {uri, strlen(uri)};
    memcpy(track + net_uri_off, &at, sizeof at);
}

static int (*needed)(void *controller, void *provider);
static void *asked_controller, *asked_provider;
static int seen_deck;
static int stand_in_can_load(void *controller, void *const *row, uintptr_t deck, void *reason) { // the rest of canLoadToDeck is the DJ's session
    assert(controller == asked_controller && *row == track && reason == track);
    seen_deck = (int)deck;
    return needed(controller, asked_provider) ? 6 : 0; // 6: "No network connection"
}
static int load(const char *uri) {
    void *row = track;
    song(uri);
    return hook_net_can_load(asked_controller, &row, 3, track);
}

static int calls(uintptr_t after, uintptr_t function) {
    const uint32_t insn = *(const uint32_t *)(after - 4);
#if defined(__aarch64__)
    return insn >> 26 == 0x25 && after - 4 + (uintptr_t)((int64_t)((int32_t)(insn << 6) >> 6) * 4) == function;
#else
    return insn >> 24 == 0xeb && after + 4 + (uintptr_t)((int32_t)(insn << 8) >> 6) == function;
#endif
}

static void check(const char *path) {
    const struct engine_build *found;
    const size_t page = (size_t)sysconf(_SC_PAGESIZE);
    const uintptr_t base = load_engine(path, &found);
    select_build(found);
    needed = (int (*)(void *, void *))(base + found->net_needed_fn);
    void *controller_calls[64], *service_calls[32], *own_calls[32];
    for (int i = 0; i < 64; i++) controller_calls[i] = (void *)is_online;
    for (int i = 0; i < 32; i++) service_calls[i] = (void *)no, own_calls[i] = (void *)yes;
    void *controller = controller_calls, *service = service_calls, *remote = own_calls;
    uintptr_t tidal = base + found->net_tidal_vtable; // TIDAL's provider with Engine's own functions
    asked_controller = &controller;
    asked_provider = &tidal;

    // Engine alone: without internet nothing in TIDAL's place, whatever it is; its own Remote Library goes on.
    online = 0;
    assert(needed(&controller, &tidal) == 1 && needed(&controller, &service) == 1 && needed(&controller, NULL) == 1 && needed(&controller, &remote) == 0);
    online = 1;
    assert(needed(&controller, &tidal) == 0 && needed(&controller, &service) == 0 && needed(&controller, NULL) == 0);

    net_approved = 0;
    assert(install_local_sources(base, page));
    net_can_load_original = stand_in_can_load;

    online = 0;
    static const char *const local[] = {"rekordbox", "nas", "nas:0a1b", "webdav:0a1b", "linknas:0a1b", "linkwebdav:0a1b"};
    static const char *const internet[] = {"tidal", "deezer", "spotify", "netease", "soundcloud", "beatport", "applemusic", "", "nasal", "webdavs"};
    char text[128];
    for (unsigned i = 0; i < sizeof local / sizeof *local; i++) {
        snprintf(text, sizeof text, "lang=en\nscope=%s\nquality=max\n", local[i]);
        choose(text);
        assert(needed(&controller, &tidal) == 0);
        assert(needed(&controller, &service) == 1 && needed(&controller, NULL) == 1); // SoundCloud, Beatport and Dropbox of Engine itself
    }
    for (unsigned i = 0; i < sizeof internet / sizeof *internet; i++) {
        snprintf(text, sizeof text, "scope=%s\r\nomni_source=0\n", internet[i]);
        choose(text);
        assert(needed(&controller, &tidal) == 1);
        snprintf(text, sizeof text, "scope=%s\nomni_source=1\n", internet[i]); // the drives are listed in every source then
        choose(text);
        assert(needed(&controller, &tidal) == 0);
    }
    unlink(settings);
    assert(needed(&controller, &tidal) == 1);

    // A LOAD goes by the song, not by the source that is open, and so does the transfer that follows it. TIDAL's own song before it is still refused.
    choose("scope=tidal\n");
    assert(!net_approved && load("streaming://TIDAL/Track/77640617") == 6 && !net_approved && needed(&controller, &tidal) == 1);
    assert(load("streaming://TIDAL/Track/1900000000") == 0 && seen_deck == 3);
    assert(load("streaming://TIDAL/Track/2147483647") == 0);
    // Only the places that ask for the transfer go by that; a tap on a service right after it is answered as before.
    assert(needed(&controller, &tidal) == 1);
    const int approved = net_approved;
    for (int i = 0; i < 3; i++) {
        const uintptr_t transfer = base + found->net_transfer_at[i];
        assert(calls(transfer, base + found->net_needed_fn)); // that place is a call of this very question
        net_approved = approved;
        assert(net_needed(&controller, &tidal, transfer) == 0 && net_needed(&controller, &service, transfer) == 1);
        net_approved -= SC_LS_TRANSFER_SECONDS;
        assert(net_needed(&controller, &tidal, transfer) == 1);
    }
    assert(load("streaming://TIDAL/Track/77640617") == 6);
    choose("scope=rekordbox\n");
    assert(load("streaming://TIDAL/Track/1899999999") == 6 && load("streaming://TIDAL/Track/77640617") == 6);
    assert(load("streaming://SoundCloud/Track/1900000001") == 6 && load("streaming://TIDAL/Track/") == 6 && load("") == 6);
    assert(load("streaming://TIDAL/Track/1900000000x") == 6 && load("streaming://TIDAL/Track/99999999999") == 6);
    assert(!net_loading && needed(&controller, &tidal) == 0); // after a LOAD the source decides again
    online = 1;
    choose("scope=tidal\n");
    assert(needed(&controller, &tidal) == 0 && load("streaming://TIDAL/Track/77640617") == 0);
    printf("ok %s\n", found->name);
}

int main(int argc, char **argv) {
    int fd = mkstemp(settings);
    assert(argc > 1 && fd >= 0);
    close(fd);
    net_settings = settings;
    for (int i = 1; i < argc; i++) check(argv[i]);
    unlink(settings);
    puts("ok local sources without internet");
    return 0;
}
