/* Color FX at the real render rate (Filter, Dub Echo, Space), 5.4.0.3 lane colorfx.
 * armhf:   arm-linux-gnueabihf-gcc -O2 -Wall -Wextra -Werror tools/ui-mod/test_color_fx_rate.c -ldl -lpthread -lm -o /tmp/test_color_fx_rate && /tmp/test_color_fx_rate
 * aarch64: gcc -O2 -Wall -Wextra -Werror tools/ui-mod/test_color_fx_rate.c -ldl -lpthread -lm -o /tmp/test_color_fx_rate_a64 && /tmp/test_color_fx_rate_a64
 * -DBASE_API compiles the same checks against the code before the rate work (no rate field, no cfx_render_rate), to show
 * they fail there. Every expectation is written here in Hz and ms, not taken from the header's own helpers. */
#define ENGINE_UI_HOOK_TEST
int hook_test_engine;
#include "engine_ui_hook.c"
#include <assert.h>
#include <math.h>

#ifdef BASE_API
#define SET_RATE(fx, r) ((void)(r))
#define SET_RENDER_RATE(r) ((void)(r))
#else
#define SET_RATE(fx, r) ((fx).rate = (r))
#define SET_RENDER_RATE(r) __atomic_store_n(&cfx_render_rate, (r), __ATOMIC_RELAXED)
#endif

static int failures;
#define CHECK(c, ...) do { if (!(c)) { ++failures; printf("FAIL %s:%d: ", __FILE__, __LINE__); printf(__VA_ARGS__); printf("\n"); } } while (0)

static struct sc_pfx_instance fx;
static void fresh(unsigned rate)
{
    memset(&fx, 0, sizeof fx);
    sc_pfx_instance_prepare(&fx);
    SET_RATE(fx, rate);
}
static void proc(int mode, float time, float param, float *l, float *r, unsigned n)
{
    for (unsigned i = 0; i < n; i += 128) {
        unsigned c = n - i < 128 ? n - i : 128;
        assert(sc_pfx_process(&fx, l + i, r + i, c, mode, time, param, 1.0f));
    }
}
static float buf_l[200000], buf_r[200000];

/* Gain in dB of a steady sine through the style, over the last quarter of the run. */
static double gain_db(unsigned rate, int mode, float time, float param, double hz, double amp)
{
    fresh(rate);
    unsigned n = rate / 2;
    for (unsigned i = 0; i < n; ++i) buf_l[i] = buf_r[i] = (float)(amp * sin(2.0 * M_PI * hz * i / rate));
    proc(mode, time, param, buf_l, buf_r, n);
    double si = 0, so = 0;
    for (unsigned i = n * 3 / 4; i < n; ++i) {
        double x = amp * sin(2.0 * M_PI * hz * i / rate);
        si += x * x;
        so += (double)buf_l[i] * buf_l[i];
    }
    return 10.0 * log10(so / si + 1e-30);
}

static double exp_amt(float t) { double a = fabs(t - 0.5) - 0.005; return a <= 0 ? 0 : (a / 0.495 > 1 ? 1 : a / 0.495); }
static double exp_fc(float t)
{
    double amt = exp_amt(t);
    return t < 0.5 ? 20000.0 * pow(45.0 / 20000.0, amt) : 20.0 * pow(9000.0 / 20.0, amt);
}

/* 1. The cutoff is in Hz. Far outside the passband a 4th-order filter falls 24 dB/oct whatever the resonance, so the
 * gain at 4x the cutoff (low-pass) or a quarter of it (high-pass) is about -48 dB. If the cutoff were off by 2x (a rate
 * mistaken for another) it would read -24 or -72 dB. */
static void test_filter_cutoff_hz(void)
{
    static const unsigned rates[] = {44100, 48000, 96000};
    static const float knobs[] = {0.25f, 0.10f, 0.75f, 0.90f};
    for (unsigned r = 0; r < 3; ++r)
        for (unsigned k = 0; k < 4; ++k) {
            float t = knobs[k];
            double fc = exp_fc(t), f = t < 0.5f ? 4.0 * fc : fc / 4.0;
            double g = gain_db(rates[r], SC_PFX_FILTER, t, 0.5f, f, 0.2);
            printf("filter %u Hz knob %.2f fc %.0f Hz: gain at %.0f Hz = %.1f dB\n", rates[r], t, fc, f, g);
            CHECK(g < -44.0 && g > -52.0, "rate %u knob %.2f: %.1f dB at %.0f Hz, want about -48 (cutoff %.0f Hz)", rates[r], t, g, f, fc);
        }
}

/* 2. Open at centre: with the knob just past the dead band the filter does nothing audible, so there is no step from
 * the stock path and no crossfade to phase. */
static void test_filter_open_at_centre(void)
{
    static const unsigned rates[] = {44100, 48000, 96000};
    for (unsigned r = 0; r < 3; ++r)
        for (int side = 0; side < 2; ++side) {
            float t = side ? 0.508f : 0.492f;
            double a = gain_db(rates[r], SC_PFX_FILTER, t, 0.5f, 200.0, 0.2);
            double b = gain_db(rates[r], SC_PFX_FILTER, t, 0.5f, 5000.0, 0.2);
            CHECK(fabs(a) < 0.5 && fabs(b) < 0.5, "rate %u knob %.3f: %.2f dB at 200 Hz, %.2f dB at 5 kHz", rates[r], t, a, b);
        }
}

/* 3. Resonance rises toward the extremes and stays bounded. Peak gain over a frequency sweep with a small signal. */
static double peak_gain_db(unsigned rate, float t, float param)
{
    double peak = -200;
    for (double f = 30; f < 0.4 * rate; f *= 1.06) {
        double g = gain_db(rate, SC_PFX_FILTER, t, param, f, 0.02);
        if (g > peak) peak = g;
    }
    return peak;
}
static void test_filter_resonance(void)
{
    for (unsigned rate = 44100; rate <= 96000; rate += 51900) {
        double mid = peak_gain_db(rate, 0.40f, 0.5f);   /* a fifth of the travel */
        double end_lp = peak_gain_db(rate, 0.0f, 0.5f);
        double end_hp = peak_gain_db(rate, 1.0f, 0.5f);
        double top = peak_gain_db(rate, 0.0f, 1.0f);    /* the most Parameter can ask for */
        printf("resonance %u Hz: mid %.1f dB, ends %.1f / %.1f dB, Parameter 1: %.1f dB\n", rate, mid, end_lp, end_hp, top);
        CHECK(mid < 1.5, "%u: flat-ish near centre, peak %.1f dB", rate, mid);
        CHECK(end_lp > 3.0 && end_hp > 3.0, "%u: resonance rises toward the ends (%.1f, %.1f dB)", rate, end_lp, end_hp);
        CHECK(top < 10.5 && end_lp < 10.5 && end_hp < 10.5, "%u: bounded peak (%.1f dB)", rate, top);
    }
    /* Full-scale noise at every extreme and Parameter: finite, within the +-4 output clamp, and it dies when the input stops. */
    static const float knobs[] = {0.0f, 0.02f, 0.98f, 1.0f};
    static const float params[] = {0.0f, 0.5f, 1.0f};
    unsigned seed = 7;
    for (unsigned k = 0; k < 4; ++k)
        for (unsigned p = 0; p < 3; ++p) {
            fresh(48000);
            unsigned n = 48000;
            for (unsigned i = 0; i < n; ++i) {
                seed = seed * 1664525u + 1013904223u;
                buf_l[i] = buf_r[i] = (i < n / 2) ? (float)((int)(seed >> 8) % 65536 - 32768) / 32768.0f * 0.95f : 0.0f;
            }
            proc(SC_PFX_FILTER, knobs[k], params[p], buf_l, buf_r, n);
            float mx = 0, tail = 0;
            for (unsigned i = 0; i < n; ++i) {
                CHECK(isfinite(buf_l[i]) && fabsf(buf_l[i]) <= 4.0f, "non-finite or beyond clamp");
                if (fabsf(buf_l[i]) > mx) mx = fabsf(buf_l[i]);
                if (i >= n - 4800 && fabsf(buf_l[i]) > tail) tail = fabsf(buf_l[i]);
            }
            CHECK(tail < 1e-3f, "knob %.2f param %.1f rings on after the input stops: %g", knobs[k], params[p], tail);
        }
}

/* 4. No zipper: a knob swept across the travel, and one that jumps, give no step in the output. A 1 kHz tone of 0.3
 * has a second difference of at most 0.005; the resonance can double the level; 0.03 is a click. */
static double max_second_diff(unsigned rate, int jump)
{
    fresh(rate);
    unsigned n = rate;
    for (unsigned i = 0; i < n; ++i) buf_l[i] = buf_r[i] = (float)(0.3 * sin(2.0 * M_PI * 1000.0 * i / rate));
    for (unsigned i = 0; i < n; i += 64) {
        float t = jump ? (i < n / 2 ? 0.5f : 0.2f) : 0.45f - 0.40f * (float)i / (float)n;
        proc(SC_PFX_FILTER, t, 0.5f, buf_l + i, buf_r + i, 64);
    }
    double m = 0;
    for (unsigned i = n / 8 + 2; i < n; ++i) {
        double d = fabs((double)buf_l[i] - 2.0 * buf_l[i - 1] + buf_l[i - 2]);
        if (d > m) m = d;
    }
    return m;
}
static void test_filter_no_zipper(void)
{
    static const unsigned rates[] = {44100, 48000, 96000};
    for (unsigned r = 0; r < 3; ++r)
        for (int j = 0; j < 2; ++j) {
            double m = max_second_diff(rates[r], j);
            printf("zipper %u Hz %s: max second difference %.4f\n", rates[r], j ? "jump" : "sweep", m);
            CHECK(m < 0.03, "%u %s: step of %.4f", rates[r], j ? "jump" : "sweep", m);
        }
}

/* 5. Dub Echo time in ms. An impulse; the echo is the largest output after 40 ms. 5726 samples at 48 kHz is 119.3 ms,
 * and the counter-clockwise end adds 768 samples (135.3 ms). */
static double echo_ms(unsigned rate, int mode, float time, double from_ms, double to_ms)
{
    fresh(rate);
    unsigned n = rate / 2, at = 300;
    memset(buf_l, 0, n * sizeof(float));
    memset(buf_r, 0, n * sizeof(float));
    buf_l[at] = buf_r[at] = 0.5f;
    proc(mode, time, 0.5f, buf_l, buf_r, n);
    unsigned lo = at + (unsigned)(from_ms * rate / 1000.0), hi = at + (unsigned)(to_ms * rate / 1000.0), best = lo;
    for (unsigned i = lo; i < hi && i < n; ++i)
        if (fabsf(buf_l[i]) > fabsf(buf_l[best])) best = i;
    return (double)(best - at) * 1000.0 / rate;
}
static void test_dub_echo_ms(void)
{
    static const unsigned rates[] = {44100, 48000, 96000};
    for (unsigned r = 0; r < 3; ++r) {
        double a = echo_ms(rates[r], SC_PFX_DUB_ECHO, 0.5f, 40.0, 300.0);
        double b = echo_ms(rates[r], SC_PFX_DUB_ECHO, 0.0f, 40.0, 300.0);
        printf("dub echo %u Hz: %.1f ms at centre, %.1f ms fully counter-clockwise\n", rates[r], a, b);
        CHECK(fabs(a - 119.3) < 1.5, "%u: %.1f ms at centre, want 119.3", rates[r], a);
        CHECK(fabs(b - 135.3) < 1.5, "%u: %.1f ms at the counter-clockwise end, want 135.3", rates[r], b);
    }
}

/* 6. Space: the first reverb reflection arrives at the same ms. Onset = first output over 0.002 after 25 ms. */
static double space_onset_ms(unsigned rate)
{
    fresh(rate);
    unsigned n = rate / 2, at = 300;
    memset(buf_l, 0, n * sizeof(float));
    memset(buf_r, 0, n * sizeof(float));
    buf_l[at] = buf_r[at] = 0.5f;
    proc(SC_PFX_SPACE, 0.2f, 0.5f, buf_l, buf_r, n);
    for (unsigned i = at + (unsigned)(25.0 * rate / 1000.0); i < n; ++i)
        if (fabsf(buf_l[i]) > 0.002f) return (double)(i - at) * 1000.0 / rate;
    return -1;
}
static void test_space_ms(void)
{
    double ref = space_onset_ms(48000);
    for (unsigned rate = 44100; rate <= 96000; rate += 51900) {
        double o = space_onset_ms(rate);
        printf("space %u Hz: first reflection at %.1f ms (48 kHz: %.1f ms)\n", rate, o, ref);
        CHECK(ref > 30 && ref < 80 && fabs(o - ref) < 2.0, "%u: %.1f ms against %.1f ms at 48 kHz", rate, o, ref);
    }
}

/* 7. The default (rate 0) is 48 kHz, bit for bit: Beat FX routes and old callers keep their sound. */
static void test_default_is_48k(void)
{
    static float a[8000], b[8000];
    for (int mode = SC_PFX_DUB_ECHO; mode <= SC_PFX_FILTER; ++mode) {
        if (mode == SC_PFX_FLANGER) continue;
        for (unsigned i = 0; i < 8000; ++i) buf_l[i] = buf_r[i] = (float)(0.3 * sin(i * 0.05) + 0.1 * sin(i * 0.9));
        fresh(0);
        proc(mode, 0.3f, 0.5f, buf_l, buf_r, 8000);
        memcpy(a, buf_l, sizeof a);
        for (unsigned i = 0; i < 8000; ++i) buf_l[i] = buf_r[i] = (float)(0.3 * sin(i * 0.05) + 0.1 * sin(i * 0.9));
        fresh(48000);
        proc(mode, 0.3f, 0.5f, buf_l, buf_r, 8000);
        memcpy(b, buf_l, sizeof b);
        CHECK(!memcmp(a, b, sizeof a), "mode %d: rate 0 differs from rate 48000", mode);
    }
}

/* 8. Through the hook: the measured render rate reaches Color FX, and the Filter is fully wet from the first turn. */
static unsigned stock_calls;
static float stored_knob;
static void stock_value(void *control, float v) { (void)control; stored_knob = v; }
static void stock_process(void *node, int ins, float **in, int outs, float **out, int frames, void *a, void *b)
{
    (void)node; (void)a; (void)b;
    ++stock_calls;
    for (int ch = 0; ch < outs; ++ch)
        for (int i = 0; i < frames; ++i) out[ch][i] = (ch < ins ? in[ch][i] : 0.0f) * 0.25f;
}
#if defined(__aarch64__)
struct control { char head0[0x40]; const char *type_ptr; size_t type_len; char head1[0x10]; void *node, *spare; };
#else
struct control { char head0[0x20]; const char *type_ptr; uint32_t type_len; char head1[0x10]; void *node, *spare; };
#endif
static struct control ctl;
static char nodes[2];
static void hook_run(void *node, float *l, float *r, unsigned n)
{
    for (unsigned i = 0; i < n; i += 128) {
        float *in[2] = {l + i, r + i};
        hook_cfx_process(node, 2, in, 2, in, (int)(n - i < 128 ? n - i : 128), NULL, NULL);
    }
}
static void hook_setup(const char *type, int style)
{
    for (unsigned i = 0; i < CFX_CHANNELS; ++i) {
        cfx_channels[i].node = NULL;
        memset(&cfx_channels[i].dsp, 0, sizeof cfx_channels[i].dsp);
        sc_pfx_instance_prepare(&cfx_channels[i].dsp);
        cfx_knobs[i] = 0x3f000000u;
    }
    ctl.type_ptr = type;
    ctl.type_len = strlen(type);
    ctl.node = &nodes[0];
    ctl.spare = &nodes[1];
    cfx_style = style;
    cfx_slot = CFX_SLOT_ALL;
    cfx_overrides = 0;
}
static double hook_echo_ms(unsigned rate, float knob_v)
{
    SET_RENDER_RATE(rate);
    hook_setup("Dub Echo", SC_PFX_DUB_ECHO);
    hook_cfx_value(&ctl, knob_v);
    unsigned n = rate / 2, at = 300;
    memset(buf_l, 0, n * sizeof(float));
    memset(buf_r, 0, n * sizeof(float));
    buf_l[at] = buf_r[at] = 0.5f;
    hook_run(ctl.spare, buf_l, buf_r, n); /* Dub Echo plays on the post-fader node */
    unsigned lo = at + (unsigned)(40.0 * rate / 1000.0), hi = at + (unsigned)(300.0 * rate / 1000.0), best = lo;
    for (unsigned i = lo; i < hi && i < n; ++i)
        if (fabsf(buf_l[i]) > fabsf(buf_l[best])) best = i;
    return (double)(best - at) * 1000.0 / rate;
}
static void test_hook(void)
{
    cfx_value_original = (void *)stock_value;
    cfx_process_original = (void *)stock_process;
    static const unsigned rates[] = {44100, 48000, 96000};
    for (unsigned r = 0; r < 3; ++r) {
        double want = (5726.0 + 0.2 * 768.0) / 48.0; /* knob 0.4: 20 % counter-clockwise */
        double got = hook_echo_ms(rates[r], 0.4f);
        printf("hook dub echo, render rate %u Hz: %.1f ms (want %.1f)\n", rates[r], got, want);
        CHECK(fabs(got - want) < 1.5, "hook %u: %.1f ms, want %.1f", rates[r], got, want);
    }
    /* The master callback publishes the measured rate; until then Color FX keeps 48 kHz. */
    SET_RENDER_RATE(0);
    /* Filter: fully wet at the first turn. A 20 kHz tone at 48 kHz, knob 0.4752 (4 % of the travel): the cutoff is about
     * 15.7 kHz, so the tone drops to under 0.4. A 8 % dry/filtered crossfade left it near 0.66. */
    SET_RENDER_RATE(48000);
    hook_setup("Filter", SC_PFX_FILTER);
    hook_cfx_value(&ctl, 0.4752f);
    unsigned n = 9600;
    for (unsigned i = 0; i < n; ++i) buf_l[i] = buf_r[i] = (float)(0.2 * sin(2.0 * M_PI * 20000.0 * i / 48000.0));
    hook_run(ctl.node, buf_l, buf_r, n);
    double so = 0, si = 0;
    for (unsigned i = n / 2; i < n; ++i) {
        double x = 0.2 * sin(2.0 * M_PI * 20000.0 * i / 48000.0);
        si += x * x;
        so += (double)buf_l[i] * buf_l[i];
    }
    double ratio = sqrt(so / si);
    printf("hook filter 4%% of travel: 20 kHz tone x%.2f\n", ratio);
    CHECK(ratio < 0.4, "filter not fully wet: tone at x%.2f", ratio);
}

int main(void)
{
    test_filter_cutoff_hz();
    test_filter_open_at_centre();
    test_filter_resonance();
    test_filter_no_zipper();
    test_dub_echo_ms();
    test_space_ms();
    test_default_is_48k();
    test_hook();
    if (failures) { printf("%d FAILED\n", failures); return 1; }
    printf("PASS\n");
    return 0;
}
