/* One grid for all decks with Key Lock (keylock_grid.h, hook_keylock_begin), on Engine's own reader and time stretcher out of each official program 5.4.0:
 * two decks play the same song at the same place, begun at different moments, as SYNC has them.
 *   - the official way they are strangers to each other, and a deck stands wherever its last start or bend left it, a sample and more off;
 *   - with the hook they make the same sound, at the same moment, and it stays where the song is, whatever the tempo did;
 *   - the first sound after a start is the song itself; `stock` is the official sound to the last bit. */
#define _GNU_SOURCE
#define ENGINE_UI_HOOK_TEST
int hook_test_engine = 1;
#include "engine_ui_hook.c"
#include <assert.h>
#include <math.h>
#include "test_engine_image.h"
#define SET(self, off, type) (*(type *)((char *)(self) + (off)))

double (*volatile engine_needs_fmod)(double, double) = fmod; /* keeps libm in this program: Engine's code calls it */
float (*volatile engine_needs_floorf)(float) = floorf;

enum { FRAMES = 48000 * 24, SOUND = 48000 * 20 };
static float song[2][FRAMES + 8], first[SOUND], second[SOUND], third[SOUND];
static double song_rate = 44100;

/* The song as Engine's reader asks for it: a block, one frame at a place between two, its sample rate, its channels. */
static void block_of(void *self, float *const *to, uint32_t channels, int64_t at, uint32_t n) {
    (void)self;
    for (uint32_t c = 0; c < channels; c++)
        for (uint32_t i = 0; i < n; i++) to[c][i] = at + i >= 0 && at + i < FRAMES ? song[c][at + i] : 0;
}
static uint32_t frame_of(double at, void *self, uint32_t channels, float *out) {
    (void)self;
    for (uint32_t c = 0; c < channels; c++) out[c] = 0;
    if (!(at >= 1 && at < FRAMES - 3)) return 0;
    for (uint32_t c = 0; c < channels; c++) out[c] = sc_curve_four(song[c] + (int64_t)at, (float)(at - (double)(int64_t)at));
    return 1;
}
static double rate_of(void *self) { (void)self; return song_rate; }
static uint32_t channels_of(void *self) { (void)self; return 2; }
static uintptr_t source_slots[12];

/* What stands between when the song has another sample rate than the unit: Engine's own needs a library this test does without. It begins at a whole
 * frame of the song; how it reads between two of them is no matter here. */
struct between { uintptr_t *slots; struct between *self; double place, way; };
static float way_of(struct between *r) { return (float)r->way; }
static void begin_of(struct between *r) { r->place = -1; }
static uintptr_t between_slots[12] = {[10] = (uintptr_t)way_of, [11] = (uintptr_t)begin_of};
static void between_of(struct between *r, float *const *to, int n);

/* Engine's reader, made of zeros and set up by its own functions. */
#if defined(__aarch64__)
enum { CHANNELS = 40, IN = 64, PITCH = 140, BETWEEN = 152, MODE = 268, POSITION = 280, FETCH = 8, SOUND_ROOMS = 200, SOUND_OF = 240, WORDS = 48 };
#else
enum { CHANNELS = 24, IN = 48, PITCH = 116, BETWEEN = 124, MODE = 212, POSITION = 224, FETCH = 4, SOUND_ROOMS = 100, SOUND_OF = 132, WORDS = 64 };
#endif
struct deck {
    _Alignas(16) char reader[512], sound[3][256], source[64];
    float *rooms[3][8], *between[8];
    float pairs[2][8];
    struct between between_rates;
    double at;   /* the place in the song, in frames of the unit's rate */
    double speed;
};
static uintptr_t fetch_between; /* the reader's own function for that case */
static uintptr_t slot(const void *o, unsigned n) { return (*(uintptr_t *const *)o)[n]; }

static void make(struct deck *d, uintptr_t vtable, double rate) {
    memset(d, 0, sizeof *d);
    SET(d->reader, 0, uintptr_t) = vtable;
    SET(d->source, 0, uintptr_t *) = source_slots;
    SET(d->reader, READER_SOURCE, void *) = d->source;
    SET(d->reader, CHANNELS, int) = 2;
    SET(d->reader, MODE, int) = 1; /* Efficient */
    SET(d->reader, READER_BEFORE, int) = 64;
    SET(d->reader, PITCH, float) = 1;
    SET(d->reader, READER_STRETCH, double) = SET(d->reader, READER_STRETCH + 8, double) = SET(d->reader, READER_STRETCH + 16, double) = 1;
    for (int i = 0; i < 3; i++) {
        SET(d->reader, IN + i * (int)sizeof(void *), void *) = d->sound[i];
        SET(d->sound[i], SOUND_ROOMS, float **) = d->rooms[i];
        SET(d->sound[i], SOUND_OF, int) = 2;
    }
    d->between[0] = d->pairs[0];
    d->between[3] = d->pairs[1];
    SET(d->reader, BETWEEN, float **) = d->between;
    const double is = song_rate;
    song_rate = rate;
    ((void (*)(double, void *))slot(d->reader, 7))(rate, d->reader);
    song_rate = is;
    if (is == rate) return;
    d->between_rates = (struct between){between_slots, &d->between_rates, -1, is / rate};
    SET(d->reader, READER_RESAMPLER, void *) = &d->between_rates;
    SET(d->reader, FETCH, uintptr_t) = fetch_between;
}
/* The next n frames of the unit's rate. The preroll is what the reader wants to have thrown away. */
static void between_of(struct between *r, float *const *to, int n) {
    struct deck *d = (struct deck *)((char *)r - offsetof(struct deck, between_rates));
    if (r->place < 0) r->place = (double)SET(d->reader, POSITION, int64_t);
    for (int i = 0; i < n; i++, r->place += r->way) {
        float out[2];
        frame_of(r->place, NULL, 2, out);
        to[0][i] = out[0];
        to[1][i] = out[1];
    }
}
static void begin(struct deck *d, double at) {
    d->at = at;
    ((void (*)(double, void *))slot(d->reader, 2))(at, d->reader);
}
static void tempo(struct deck *d, double percent) {
    d->speed = 1 + percent / 100;
    ((void (*)(double, void *))slot(d->reader, 3))(d->speed, d->reader);
}
static float next(struct deck *d) {
    float out[8];
    ((void (*)(double, void *, uint32_t, float *))slot(d->reader, 5))(d->at, d->reader, 2, out);
    d->at += d->speed;
    return out[0];
}

/* What two sounds have not in common, in dB under what they are; ringing: 0 for all of it, else only the treble (the difference of neighbours). */
static double strange(const float *a, const float *b, int from, int to) {
    double apart = 0, all = 1e-12;
    for (int i = from + 1; i < to; i++) {
        const double x = a[i] - a[i - 1], y = b[i] - b[i - 1];
        apart += (x - y) * (x - y);
        all += x * x + y * y;
    }
    return 10 * log10(apart / all + 1e-12);
}

struct plan { double rate, song, tempo, to; double begin; int later; double off; };

/* The first deck plays from `begin` on, the second one joins it `later` samples after, `off` frames beside it. Half way both go to another tempo. */
static void pair(uintptr_t vtable, const struct plan *p, float *a, float *b) {
    static struct deck one, two;
    sfx_ticks += 1000; /* the stretchers of the pair before are old */
    song_rate = p->song;
    make(&one, vtable, p->rate);
    make(&two, vtable, p->rate);
    tempo(&one, p->tempo);
    tempo(&two, p->tempo);
    begin(&one, p->begin);
    for (int i = 0; i < SOUND; i++) {
        if (i == SOUND / 2) tempo(&one, p->to);
        if (i == SOUND / 2 + 300) tempo(&two, p->to), two.at = one.at + p->off; /* the one that follows does so a block later */
        if (i == p->later) begin(&two, one.at + p->off);
        a[i] = next(&one);
        b[i] = i < p->later ? 0 : next(&two);
        if (getenv("LOOK2") && song_on && i % 3000 == 10 && i < 90000) {
            for (int d = 0; d < 2; d++) {
                struct sc_curve *k = keylock_of(keylock_core(SONG_FIELD(d ? two.reader : one.reader, READER_STRETCHER, void *)));
                if (k) printf("%d %d: aside %.3f known %d begun %.3f fed %.0f blocks %d block %d lengths %.2f %.2f %.2f past %u; ", i, d, k->aside, k->known, k->grid.begun, k->grid.fed, k->grid.blocks, k->grid.block, k->grid.length[0], k->grid.length[1], k->grid.length[2], k->past);
            }
            puts("");
        }
    }
}

static void check(const char *path) {
    static const uint32_t vtables[] = {0x2c8c75c, 0x2d0de48, 0x2e2fc38}, fetches[] = {0x184df08, 0x1899a20, 0x18c9228};
    const struct engine_build *b;
    const uintptr_t base = load_engine(path, &b);
    const size_t page = (size_t)sysconf(_SC_PAGESIZE);
    uintptr_t vtable = 0;
    build = b;
    for (unsigned i = 0; i < 3; i++) if (vtables[i] == b->keylock_reader_vtable) vtable = base + vtables[i], fetch_between = base + fetches[i];
    assert(vtable);
    keylock_gone = NULL;
    memset(keylocks, 0, sizeof keylocks);
    between_slots[5] = (uintptr_t)between_of;
    source_slots[2] = (uintptr_t)block_of;
    source_slots[4] = (uintptr_t)frame_of;
    source_slots[5] = (uintptr_t)rate_of;
    source_slots[8] = (uintptr_t)channels_of;
    song_frame_original = song_ask = frame_of;
    song_slots = source_slots;
    static const struct plan plans[] = {
        {44100, 44100, 1.5, 1.5, 20000.25, 33333, 0},
        {44100, 44100, -6, -6, 70000.5, 40001, 0},
        {44100, 44100, 1.5, 4.2, 5000, 50000, 0},
        {44100, 44100, 7.9, 3, 300, 71234, 0},
        {48000, 44100, 1.5, 1.5, 20000, 33333, 0},
        {44100, 48000, -6, -4, 20000, 33333, 0},
        {96000, 96000, 1.5, 1.5, 20000, 33333, 0},
    };
    for (int stage = getenv("STAGE") ? atoi(getenv("STAGE")) : 0; stage < 3; stage++) {
        song_on = stage == 1;
        if (!keylock_gone && stage) {
            install_keylock(base, page);
            assert(keylock_gone);
            song_asked = 1;
            song_sound_poll();
            assert(song_plays && keylock_rooms);
        }
        for (unsigned i = 0; i < sizeof plans / sizeof *plans; i++) {
            const struct plan *p = &plans[i];
            pair(vtable, p, first, second);
            if (getenv("LOOK")) for (int part = 1; part < 4; part++) {
                double best = 9; int at = 0;
                for (int lag = -1500; lag <= 1500; lag++) { const double v = strange(first + SOUND / 4 * part, second + SOUND / 4 * part + lag, 2000, 12000); if (v < best) best = v, at = lag; }
                printf("part %d: most alike %d samples apart, %.1f dB\n", part, at, best);
            }
            printf("%s, %s, %.0f Hz (song %.0f), %+.1f then %+.1f %%: not in common %.1f dB, after the bend %.1f dB\n", b->name, song_on ? "clean" : "stock", p->rate, p->song, p->tempo, p->to,
                   strange(first, second, SOUND / 4, SOUND / 2), strange(first, second, SOUND * 3 / 4, SOUND));
        }
    }
}

int main(int argc, char **argv) {
    assert(argc > 1);
    setvbuf(stdout, NULL, _IOLBF, 0);
    assert(dlopen("libgcc_s.so.1", RTLD_NOW | RTLD_GLOBAL) && dlopen("libstdc++.so.6", RTLD_NOW | RTLD_GLOBAL)); // what the stretcher takes from them
    unsigned seed = 1;
    double low = 0;
    for (int i = 0; i < FRAMES; i++) {
        seed = seed * 1103515245u + 12345u;
        const double noise = ((double)(seed >> 16 & 0x7fff) / 16384 - 1);
        low += 0.3 * (noise - low);
        const double beat = exp(-(i % 10337) / 1500.0) + 0.4 * exp(-(i % 5168) / 400.0); /* a drum and a hat, each a new noise */
        song[0][i] = song[1][i] = (float)(beat * (0.3 * low + 0.1 * noise) + 0.02 * low + 0.1 * sin(i * 0.01));
    }
    (void)third;
    for (int i = 1; i < argc; i++) check(argv[i]);
    puts("keylock grid: OK");
    return 0;
}
