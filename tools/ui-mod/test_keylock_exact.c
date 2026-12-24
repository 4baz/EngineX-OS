/* Key Lock without a resampler behind it (keylock_exact.h and its functions in the hook), on the time stretcher of each official Engine 5.4.0: the
 * program is put into memory, one of its stretchers is made by its own function, and driven as Engine's deck drives it.
 *   - as the official software asks for it, a steady tone gets a second one beside it (the fault this repairs);
 *   - with the hook it is one tone, at every tempo and at every rate a song can have, and as long as the tempo says, to three samples;
 *   - Engine's look at the place finds nothing to correct;
 *   - the choice can be changed while a deck plays, `stock` is the official sound to the last bit, and a shifted key stays with the official call. */
#define _GNU_SOURCE
#define ENGINE_UI_HOOK_TEST
int hook_test_engine = 1;
#include "engine_ui_hook.c"
#include <assert.h>
#include <math.h>
#include "test_engine_image.h"

double (*volatile engine_needs_fmod)(double, double) = fmod; /* keeps libm in this program: Engine's code calls it */
float (*volatile engine_needs_floorf)(float) = floorf;

typedef int (*create_fn)(float rate, float least, void **out, int channels, int mode);
static create_fn create;
enum { SECONDS = 3, RATE_MOST = 192000 };
static float song[2][RATE_MOST * SECONDS * 2], heard[2][RATE_MOST * SECONDS * 2 + 65536], again[2][RATE_MOST * SECONDS * 2 + 65536];

static uintptr_t slot(void *stretcher, unsigned n) { return (*(uintptr_t **)stretcher)[n]; }

/* What Engine's ElastiqueReader does for one song: where are you; is that where it should be (every 4096 samples, five samples of patience); the
 * stretch, when it is another one or 4096 samples old; how much do you need; here; give. `to` changes the choice in the middle of it. */
struct run { double tempo, most, drift; float pitch, asked_pitch; int fixes, out, block, to; };
static int keep; /* the stretcher is not deleted at the end */
static struct run play(float rate, double tempo, float key, int to, float (*into)[RATE_MOST * SECONDS * 2 + 65536], int frames) {
    struct run r = {.tempo = tempo, .to = to, .pitch = 1.0f};
    void *e = NULL;
    assert(!create(rate, 0.05f, &e, 2, 1) && e);
    ((int (*)(void *))slot(e, KEYLOCK_START))(e);
    double ideal = 0, ratio = 1 / (1 + tempo / 100), correction = 1;
    int pos = 0, since = 0, first_out = 0;
    int64_t first_place = 0;
    float asked = 0;
    for (int blocks = 0;; blocks++) {
        const int64_t place = ((int64_t (*)(void *))slot(e, KEYLOCK_PLACE))(e);
        if (blocks > 1 && since > 4095) {
            const double off = (r.out - first_out) - (double)(place - first_place) * ratio;
            if (fabs(off) > fabs(r.drift)) r.drift = off;
            correction = fabs(off) > 5.0 * rate / 44100 ? (512 + off * 0.1) / 512 : 1;
            r.fixes += correction != 1;
        }
        const float want = (float)(ratio / correction);
        if (want != asked || since > 4095) {
            r.asked_pitch = key;
            ((int (*)(float, void *, float *, int))slot(e, KEYLOCK_EXACT_STRETCH))(want, e, &r.asked_pitch, 1);
            asked = want;
            since = 0;
        }
        if (to >= 0 && pos > frames / 2) song_on = to;
        const int need = ((int (*)(void *))slot(e, KEYLOCK_NEED))(e);
        if (pos + need > frames) break;
        r.block = need;
        float *in[2] = {song[0] + pos, song[1] + pos}, *out[2] = {into[0] + r.out, into[1] + r.out};
        ((int (*)(void *, float **, int))slot(e, KEYLOCK_IN))(e, in, need);
        pos += need;
        for (int i = ((int (*)(void *))slot(e, 8))(e); i > 0; i--) ((int (*)(void *))slot(e, 6))(e);
        const int got = ((int (*)(void *, float **))slot(e, KEYLOCK_OUT))(e, out);
        r.out += got;
        since += got;
        if (!blocks) {
            ideal = first_out = r.out;
            first_place = ((int64_t (*)(void *))slot(e, KEYLOCK_PLACE))(e);
        } else {
            ideal += need * ratio;
            if (fabs(r.out - ideal) > fabs(r.most)) r.most = r.out - ideal;
        }
    }
    if (!keep) ((void (*)(void *))slot(e, KEYLOCK_GONE))(e);
    assert(!keylock_exact_stretch || !keylock_of(e) == !keep); // and nothing of it is left behind for the next one at its address
    return r;
}

/* The strongest false tone within 300 Hz of `hz`, in dB under it; and how far the tone itself is from full level. Half a second, a window whose own
 * traces are 90 dB down 12 Hz away. */
static double false_tone(const float *x, float rate, double hz, double *level) {
    const int n = (int)(rate / 2);
    double beside = 0, tone = 0;
    for (int d = -100; d <= 100; d++) {
        if (d && abs(d) < 4) continue;
        const double w = 2 * M_PI * (hz + d * 3.0) / rate, c = 2 * cos(w);
        double a = 0, b = 0;
        for (int i = 0; i < n; i++) {
            const double p = 2 * M_PI * i / n, h = 0.35875 - 0.48829 * cos(p) + 0.14128 * cos(2 * p) - 0.01168 * cos(3 * p), v = x[i] * h + c * a - b;
            b = a;
            a = v;
        }
        const double m = sqrt(a * a + b * b - c * a * b) * 2 / (n * 0.35875);
        if (!d) tone = m;
        else if (m > beside) beside = m;
    }
    if (level) *level = 20 * log10(tone / 0.5);
    return 20 * log10(beside / tone + 1e-9);
}

static void tone(float rate, double hz) {
    for (int i = 0; i < RATE_MOST * SECONDS * 2; i++) song[0][i] = song[1][i] = (float)(0.5 * sin(2 * M_PI * hz * i / rate));
}

static void check(const char *path) {
    static const struct { uint32_t vtable, create; } known[] = {{0x2cb25e8, 0x1fb553c + 1}, {0x2d33ee8, 0x2023ddc + 1}, {0x2e73b50, 0x1db79a0}};
    const struct engine_build *b;
    const uintptr_t base = load_engine(path, &b);
    const size_t page = (size_t)sysconf(_SC_PAGESIZE);
    build = b;
    create = NULL;
    for (unsigned i = 0; i < 3; i++) if (known[i].vtable == b->keylock_vtable) create = (create_fn)(base + known[i].create);
    assert(create);
    const int rate = 44100, frames = rate * SECONDS;
    double level;
    uintptr_t *vtable = (uintptr_t *)(base + b->keylock_vtable), official[17];
    memcpy(official, vtable, sizeof official);

    // The official software: 3 cents flat, and a false tone 14 dB beside the real one.
    tone(rate, 15000);
    struct run r = play(rate, 2, 1, -1, again, frames);
    double f = false_tone(again[0] + rate, rate, 15000 * r.asked_pitch, &level);
    printf("%s, official: pitch %.6f, false tone %.1f dB\n", b->name, r.asked_pitch, f);
    assert(r.asked_pitch < 0.9985f && f > -16 && f < -12);

    // Other code behind the two functions: hands off.
    uintptr_t strange[8] = {0};
    vtable[KEYLOCK_EXACT_PITCH] = (uintptr_t)strange;
    install_keylock(base, page);
    assert(vtable[KEYLOCK_EXACT_STRETCH] == official[KEYLOCK_EXACT_STRETCH] && !keylock_exact_stretch);
    mprotect((void *)((uintptr_t)vtable & ~(page - 1)), 2 * page, PROT_READ | PROT_WRITE);
    vtable[KEYLOCK_EXACT_PITCH] = official[KEYLOCK_EXACT_PITCH];
    install_keylock(base, page);
    for (unsigned i = 0; i < 17; i++) {
        const int ours = i == KEYLOCK_GONE || i == KEYLOCK_IN || i == KEYLOCK_OUT || i == KEYLOCK_NEED || i == KEYLOCK_EXACT_STRETCH || i == KEYLOCK_START || i == KEYLOCK_PLACE;
        assert((vtable[i] != official[i]) == ours);
    }

    // `stock` is the official sound to the last bit.
    song_on = 0;
    struct run off = play(rate, 2, 1, -1, heard, frames);
    assert(off.out == r.out && !memcmp(heard[0], again[0], (size_t)r.out * sizeof(float)) && !memcmp(heard[1], again[1], (size_t)r.out * sizeof(float)));

    // `clean`: one tone, full level, and the length the tempo asks for.
    static const double tempos[] = {2, -6, 0.02, -0.02, 1.2825587, -2, 6, 8, -8, 16, -16, 50, -50, 0};
    for (unsigned t = 0; t < sizeof tempos / sizeof *tempos; t++) {
        song_on = 1;
        r = play(rate, tempos[t], 1, -1, heard, frames);
        f = false_tone(heard[0] + rate / 2, rate, 15000, &level);
        printf("%s, %+9.5f %%: false tone %6.1f dB, level %+.3f dB, never more than %.3f samples off, drift %.2f, corrections %d\n", b->name, tempos[t], f, level, fabs(r.most), r.drift, r.fixes);
        assert(f < (fabs(tempos[t]) > 40 ? -65 : -80) && fabs(level) < 0.05 && fabs(r.most) < SC_KEYLOCK_FAR + 1.6 && !r.fixes);
    }

    // The rates songs come in: the stretcher takes other blocks there.
    static const float rates[] = {22050, 32000, 48000, 88200, 96000, 192000};
    for (unsigned t = 0; t < sizeof rates / sizeof *rates; t++) {
        const double hz = rates[t] < 40000 ? 7000 : 15000;
        tone(rates[t], hz);
        for (int s = 0; s < 2; s++) {
            r = play(rates[t], s ? -6 : 2, 1, -1, heard, (int)rates[t] * SECONDS);
            f = false_tone(heard[0] + (int)rates[t] / 2, rates[t], hz, &level);
            printf("%s, %.0f Hz, blocks of %d, %+d %%: false tone %.1f dB, level %+.3f, %.3f samples, corrections %d\n", b->name, rates[t], r.block, s ? -6 : 2, f, level, fabs(r.most), r.fixes);
            assert(f < -80 && fabs(level) < 0.05 && fabs(r.most) < SC_KEYLOCK_FAR * r.block / 512 + 1.6 && !r.fixes);
        }
    }

    // Changed while the deck plays, both ways: the first half as before, no step in the sound, the place kept.
    tone(rate, 1000);
    for (int to = 0; to < 2; to++) {
        song_on = !to;
        r = play(rate, 2, 1, to, heard, frames);
        song_on = !to;
        off = play(rate, 2, 1, -1, again, frames);
        const int half = (int)(frames / 2 / 1.02) - 8192;
        assert(!memcmp(heard[0], again[0], (size_t)half * sizeof(float)));
        float step = 0;
        for (int i = rate / 2; i < r.out - 1; i++) if (fabsf(heard[0][i + 1] - heard[0][i]) > step) step = fabsf(heard[0][i + 1] - heard[0][i]);
        printf("%s, to %s in play: largest step %.4f (the tone's own %.4f), %.3f samples, corrections %d\n", b->name, to ? "clean" : "stock", step, 0.5 * 2 * M_PI * 1000 / rate, fabs(r.most), r.fixes);
        assert(memcmp(heard[0], again[0], (size_t)r.out * sizeof(float)) && step < 0.5 * 2 * M_PI * 1000 / rate * 1.05 && fabs(r.most) < SC_KEYLOCK_FAR + 2.6 && !r.fixes);
    }

    // A shifted key needs the resampler: the official call, the official sound.
    song_on = 1;
    r = play(rate, 2, 1.05946f, -1, heard, frames);
    song_on = 0;
    off = play(rate, 2, 1.05946f, -1, again, frames);
    assert(r.out == off.out && !memcmp(heard[0], again[0], (size_t)r.out * sizeof(float)) && r.asked_pitch == off.asked_pitch);

    // More stretchers than places: the one that was not used for longest gives way.
    song_on = keep = 1;
    for (int i = 0; i < SC_KEYLOCK_STRETCHERS + 3; i++) {
        __atomic_fetch_add(&sfx_ticks, 1, __ATOMIC_RELAXED);
        r = play(rate, 2, 1, -1, heard, rate / 10);
        assert(fabs(r.most) < SC_KEYLOCK_FAR + 1.6);
    }
    keep = 0;
    memset(keylocks, 0, sizeof keylocks);
    keylock_exact_stretch = NULL;
}

int main(int argc, char **argv) {
    assert(argc > 1);
    setvbuf(stdout, NULL, _IOLBF, 0);
    assert(dlopen("libgcc_s.so.1", RTLD_NOW | RTLD_GLOBAL) && dlopen("libstdc++.so.6", RTLD_NOW | RTLD_GLOBAL)); // what the stretcher takes from them
    for (int i = 1; i < argc; i++) check(argv[i]);
    puts("keylock exact: OK");
    return 0;
}
