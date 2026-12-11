// Unit tests for the BeatGridX OfflineAnalyzer takeover contract.
// Build on an ARM host: gcc -O2 -Wall -Wextra -Werror -pthread -o out/test_analysis_takeover tools/ui-mod/test_analysis_takeover.c -ldl -lm
#define _GNU_SOURCE
#define ENGINE_UI_HOOK_TEST
int hook_test_engine;
static char settings_file[4096];
static char socket_file[4096];
#define SC_UI_SETTINGS settings_file
#define OA_BGX_SOCKET socket_file
#define OA_BGX_TIMEOUT_MS 500
#define OA_LOADER_MS 300
#define OA_BGX_BUILD_MIN_MS 250
#include "engine_ui_hook.c"
#include <assert.h>
#include <sys/socket.h>
#include <sys/un.h>

struct response_server {
    int fd;
    const char *body;
    size_t len;
    const char *headers;
    int drip;
};

static void *serve_response(void *arg) {
    struct response_server *srv = arg;
    int c = accept(srv->fd, NULL, NULL);
    assert(c >= 0);
    // The whole request, head and body: the client sends them in two writes, and closing after the head alone
    // would race the second one into EPIPE.
    char req[4096];
    size_t got = 0;
    for (;;) {
        ssize_t r = read(c, req + got, sizeof req - 1 - got);
        if (r <= 0) break;
        got += (size_t)r;
        req[got] = 0;
        char *sep = strstr(req, "\r\n\r\n");
        if (sep) {
            char *cl = strcasestr(req, "Content-Length:");
            size_t body = cl ? (size_t)strtoul(cl + 15, NULL, 10) : 0;
            if (got >= (size_t)(sep + 4 - req) + body) break;
        }
        if (got >= sizeof req - 1) break;
    }
    char head[256];
    int n = snprintf(head, sizeof head, "HTTP/1.1 200 OK\r\n%s\r\n", srv->headers);
    assert(n > 0 && write(c, head, (size_t)n) == n);
    if (srv->drip) {
        for (size_t i = 0; i < srv->len; i++) {
            usleep(110000);
            if (send(c, srv->body + i, 1, MSG_NOSIGNAL) != 1) break;
        }
    } else {
        (void)send(c, srv->body, srv->len, MSG_NOSIGNAL);
    }
    close(c);
    return NULL;
}

static int run_request(int fd, const char *body, size_t len, const char *headers, int drip,
                       struct oa_perf *parsed) {
    pthread_t thread;
    struct response_server server = {.fd = fd, .body = body, .len = len, .headers = headers, .drip = drip};
    assert(!pthread_create(&thread, NULL, serve_response, &server));
    int result = oa_bgx_request("/media/USB/Music/song.wav", parsed);
    assert(!pthread_join(thread, NULL));
    return result;
}

// Stand-ins for Qt: every signal the replay emits is recorded with its time and, for a QByteArray, its bytes.
struct rec {
    int sig;
    long long at;
    uint32_t len;
    uchar *data;
    double val;
};
static struct rec recs[4096];
static int nrecs;
static char qt_meta;

static void stub_make_bytes(struct oa_bytes *b, const char *data, ssize_t n) {
    int *d = malloc(sizeof(int) + (size_t)n);
    assert(d);
    *d = 1;
    memcpy(d + 1, data, (size_t)n);
    b->d = d;
    b->ptr = (char *)(d + 1);
    b->size = n;
}

static void stub_activate(void *o, const void *meta, int signal, void **args) {
    (void)o;
    assert(meta == &qt_meta && nrecs < 4096);
    struct rec *r = &recs[nrecs++];
    r->sig = signal;
    r->at = oa_bgx_now_ms();
    if (args && (signal == OA_TRACK || signal == OA_BEATS || signal == OA_OVERVIEW || signal == OA_OVERVIEW_RGB)) {
        const struct oa_bytes *b = args[1];
        r->len = (uint32_t)b->size;
        r->data = malloc(r->len);
        assert(r->data);
        memcpy(r->data, b->ptr, r->len);
    } else if (args && (signal == OA_PROGRESS_SIG || signal == OA_DONE)) {
        memcpy(&r->val, args[1], sizeof r->val);
    }
}

static void clear_recs(void) {
    for (int i = 0; i < nrecs; i++) free(recs[i].data);
    memset(recs, 0, sizeof recs);
    nrecs = 0;
}

static int count_sig(int sig) {
    int n = 0;
    for (int i = 0; i < nrecs; i++) n += recs[i].sig == sig;
    return n;
}

static int first_sig(int sig) {
    for (int i = 0; i < nrecs; i++) if (recs[i].sig == sig) return i;
    return -1;
}

// A 1024-bin overview in the stored format: >q bins, >q bins, >d, 3 bytes per bin, the 3 band maxima.
#define TEST_BINS 1024
#define TEST_OV_LEN (24 + 3 * TEST_BINS + 3)
static void make_overview(uchar *ov) {
    memset(ov, 0, TEST_OV_LEN);
    for (int i = 0; i < 8; i++) ov[i] = ov[8 + i] = (uchar)((uint64_t)TEST_BINS >> (56 - 8 * i));
    static const uchar third[8] = {0x40, 0xbe, 0x47, 0xf4, 0, 0, 0, 0};
    memcpy(ov + 16, third, 8);
    uchar mx[3] = {0, 0, 0};
    for (int b = 0; b < TEST_BINS; b++)
        for (int k = 0; k < 3; k++) {
            uchar v = (uchar)((b * 7 + k * 13 + (b >> 3) * 5) % 251);
            ov[24 + 3 * b + k] = v;
            if (v > mx[k]) mx[k] = v;
        }
    memcpy(ov + 24 + 3 * TEST_BINS, mx, 3);
}

// trackData of 40 s at 44100 Hz: the loader wait is OA_LOADER_MS + 1 s.
static void make_track(uchar *t) {
    memset(t, 0, 68);
    double rate = 44100.0;
    uint64_t bits, samples = 44100ull * 40;
    memcpy(&bits, &rate, 8);
    for (int i = 0; i < 8; i++) {
        t[i] = (uchar)(bits >> (56 - 8 * i));
        t[8 + i] = (uchar)(samples >> (56 - 8 * i));
    }
}

// The stock overview in blocks: contiguous bins of the stored blob, a trailer that is the running band maxima
// (the blob's own at the end), the same block as the RGB overview, progress that only rises, the grid first.
static void check_blocks(const uchar *ov, const uchar *beats, uint32_t beats_len) {
    int blocks = count_sig(OA_OVERVIEW);
    assert(blocks > 100 && blocks <= 512 && count_sig(OA_OVERVIEW_RGB) == blocks && count_sig(OA_PROGRESS_SIG) == blocks);
    uint64_t next = 0;
    uchar mx[3] = {0, 0, 0};
    double last = 0;
    int seen = 0, grids = 0;
    for (int i = 0; i < nrecs; i++) {
        const struct rec *r = &recs[i];
        if (r->sig == OA_PROGRESS_SIG) {
            assert(r->val >= last && r->val <= 1.0);
            last = r->val;
        }
        if (r->sig == OA_BEATS) {
            assert(r->len == beats_len && !memcmp(r->data, beats, beats_len));
            assert(grids == seen); // one grid per block, before its overview
            grids++;
        }
        if (r->sig != OA_OVERVIEW) continue;
        uint64_t n = 0, total = 0;
        for (int k = 0; k < 8; k++) {
            n = n << 8 | r->data[k];
            total = total << 8 | r->data[8 + k];
        }
        assert(total == TEST_BINS && n >= 2 && r->len == 24 + 3 * n + 3 && next + n <= TEST_BINS);
        assert(!memcmp(r->data + 16, ov + 16, 8));
        assert(!memcmp(r->data + 24, ov + 24 + 3 * next, 3 * n));
        for (uint64_t b = 0; b < n; b++)
            for (int k = 0; k < 3; k++)
                if (ov[24 + 3 * (next + b) + k] > mx[k]) mx[k] = ov[24 + 3 * (next + b) + k];
        next += n;
        assert(!memcmp(r->data + 24 + 3 * n, next == TEST_BINS ? ov + 24 + 3 * TEST_BINS : (const uchar *)mx, 3));
        assert(i + 1 < nrecs && recs[i + 1].sig == OA_OVERVIEW_RGB && recs[i + 1].len == r->len &&
               !memcmp(recs[i + 1].data, r->data, r->len));
        seen++;
    }
    assert(next == TEST_BINS && last == 1.0 && grids == seen);
}

struct stopper {
    void *runner;
    int after_ms;
};

static void *stop_later(void *arg) {
    struct stopper *s = arg;
    usleep((useconds_t)s->after_ms * 1000);
    __atomic_store_n((uchar *)s->runner + OA_STOP, 1, __ATOMIC_RELEASE); // stopBeatDetection() sets it under the runner's mutex
    return NULL;
}

static void write_setting(const char *value) {
    FILE *f = fopen(settings_file, "w");
    assert(f);
    assert(fprintf(f, "analysis_engine=%s\n", value) > 0);
    assert(!fclose(f));
}

int main(void) {
    char setting_template[] = "/tmp/enginex-analysis-setting-XXXXXX";
    int setting_fd = mkstemp(setting_template);
    assert(setting_fd >= 0);
    close(setting_fd);
    snprintf(settings_file, sizeof settings_file, "%s", setting_template);
    assert(!oa_bgx_enabled());
    write_setting("engine");
    assert(!oa_bgx_enabled());
    write_setting("beatgridx");
    assert(oa_bgx_enabled());
    write_setting("invalid");
    assert(!oa_bgx_enabled());

    char body[128];
    size_t off = 0;
    memcpy(body + off, "EXPF", 4); off += 4;
    uint32_t version = 1; memcpy(body + off, &version, 4); off += 4;
    double bpm = 128.0; memcpy(body + off, &bpm, 8); off += 8;
    unsigned char track[20] = {0}, beats[4] = {1, 2, 3, 4}, overview[27] = {0};
    uint32_t lens[] = {sizeof track, sizeof beats, sizeof overview};
    for (int i = 0; i < 3; i++) {
        memcpy(body + off, &lens[i], 4); off += 4;
        memcpy(body + off, i == 0 ? track : i == 1 ? beats : overview, lens[i]);
        off += lens[i];
    }
    struct oa_perf parsed = {0};
    char *owned = malloc(off);
    assert(owned);
    memcpy(owned, body, off);
    assert(oa_read_perf_buffer(owned, off, &parsed));
    assert(parsed.bpm == 128.0 && parsed.len[0] == sizeof track && parsed.len[2] == sizeof overview);
    free(owned);

    char socket_template[] = "/tmp/enginex-analysis-sock-XXXXXX";
    int tmp = mkstemp(socket_template);
    assert(tmp >= 0);
    close(tmp);
    unlink(socket_template);
    snprintf(socket_file, sizeof socket_file, "%s", socket_template);
    int listener = socket(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0);
    assert(listener >= 0);
    struct sockaddr_un addr = {.sun_family = AF_UNIX};
    assert(strlen(socket_file) < sizeof addr.sun_path);
    strcpy(addr.sun_path, socket_file);
    assert(!bind(listener, (struct sockaddr *)&addr, sizeof addr));
    assert(!listen(listener, 1));
    char headers[128];
    snprintf(headers, sizeof headers, "Content-Length: %zu\r\n", off);
    assert(run_request(listener, body, off, headers, 0, &parsed));
    assert(parsed.bpm == 128.0 && parsed.len[1] == sizeof beats);
    free(parsed.buf); // The successful HTTP reply must retain its allocation base.

    assert(!run_request(listener, body, off, "", 0, &parsed));
    assert(!run_request(listener, body, off - 1, headers, 0, &parsed));
    snprintf(headers, sizeof headers, "Content-Length: %zu\r\nTransfer-Encoding: chunked\r\n", off);
    assert(!run_request(listener, body, off, headers, 0, &parsed));

    // The peer stays active every 110 ms, but the request expires at 500 ms.
    snprintf(headers, sizeof headers, "Content-Length: %zu\r\n", off);
    assert(!run_request(listener, body, off, headers, 1, &parsed));
    // The replayed overview grows block by block like Engine's own (the maintainer saw an empty bar for the whole
    // loader wait, then the finished strip at once): the first block comes at once, the strip is built over the
    // time left until the loader's end, a late result still takes a visible minimum, and stop ends the build.
    {
        static char runner[512];
        static uchar track[68], ov[TEST_OV_LEN], beats[24];
        make_track(track);
        make_overview(ov);
        for (int i = 0; i < 24; i++) beats[i] = (uchar)(0xa0 + i);
        struct oa_perf p = {.bpm = 128.0, .part = {(char *)track, (char *)beats, (char *)ov},
                            .len = {sizeof track, sizeof beats, sizeof ov}};
        oa_activate = stub_activate;
        oa_make_bytes = stub_make_bytes;
        oa_meta = &qt_meta;
        oa_log_path = "/dev/null";

        clear_recs();
        long long t = oa_bgx_now_ms();
        assert(oa_bgx_emit_overview(runner, &p, t + 800));
        long long first = recs[first_sig(OA_OVERVIEW)].at;
        long long end = recs[nrecs - 1].at;
        assert(first - t < 150); // the strip starts at once ...
        assert(end - t >= 700 && end - t < 1500); // ... and fills over the wait, not in one burst
        check_blocks(ov, beats, sizeof beats);
        assert(*(float *)(runner + OA_PROGRESS) == 1.0f);

        clear_recs();
        t = oa_bgx_now_ms();
        assert(oa_bgx_emit_overview(runner, &p, t - 1000)); // the loader is long over: no wait, but still a visible build
        assert(oa_bgx_now_ms() - t >= OA_BGX_BUILD_MIN_MS - 30 && oa_bgx_now_ms() - t < OA_BGX_BUILD_MIN_MS + 700);
        check_blocks(ov, beats, sizeof beats);

        clear_recs();
        struct stopper stop = {runner, 200};
        pthread_t thread;
        assert(!pthread_create(&thread, NULL, stop_later, &stop));
        assert(!oa_bgx_emit_overview(runner, &p, oa_bgx_now_ms() + 800)); // stopBeatDetection() mid-build
        assert(!pthread_join(thread, NULL));
        assert(count_sig(OA_OVERVIEW) > 0 && count_sig(OA_OVERVIEW) < 400);
        runner[OA_STOP] = 0;

        // Not in the stored format: one whole block, as before.
        clear_recs();
        struct oa_perf odd = p;
        odd.len[2] = 27;
        assert(oa_bgx_emit_overview(runner, &odd, oa_bgx_now_ms() + 800));
        assert(count_sig(OA_OVERVIEW) == 1 && recs[first_sig(OA_OVERVIEW)].len == 27 && count_sig(OA_OVERVIEW_RGB) == 1);
    }

    // The whole takeover through a real socket: started, trackData, the growing strip, and nothing finishes
    // before the loader's end (the loader resets an analysis that finished earlier).
    {
        static char runner[512];
        static uchar track[68], ov[TEST_OV_LEN], beats[24];
        static char big[4096];
        make_track(track);
        make_overview(ov);
        for (int i = 0; i < 24; i++) beats[i] = (uchar)(0xa0 + i);
        size_t at = 0;
        memcpy(big, "EXPF", 4); at += 4;
        uint32_t one = 1;
        memcpy(big + at, &one, 4); at += 4;
        double rate_bpm = 128.0;
        memcpy(big + at, &rate_bpm, 8); at += 8;
        uint32_t plen[3] = {sizeof track, sizeof beats, sizeof ov};
        const uchar *pdata[3] = {track, beats, ov};
        for (int i = 0; i < 3; i++) {
            memcpy(big + at, &plen[i], 4); at += 4;
            memcpy(big + at, pdata[i], plen[i]); at += plen[i];
        }
        char hdr[128];
        snprintf(hdr, sizeof hdr, "Content-Length: %zu\r\n", at);
        write_setting("beatgridx");
        uchar prefs[16] = {0};

        clear_recs();
        pthread_t server;
        struct response_server srv = {.fd = listener, .body = big, .len = at, .headers = hdr, .drip = 0};
        assert(!pthread_create(&server, NULL, serve_response, &srv));
        long long t = oa_bgx_now_ms();
        assert(oa_bgx_replay(runner, "/media/USB/Music/song.wav", prefs));
        assert(!pthread_join(server, NULL));
        assert(recs[0].sig == OA_STARTED && recs[1].sig == OA_TRACK);
        assert(nrecs > 100 && recs[nrecs - 1].sig == OA_FINISHED && recs[nrecs - 2].sig == OA_DONE && recs[nrecs - 3].sig == OA_TRACK);
        assert(recs[nrecs - 2].val == 128.0 && count_sig(OA_STARTED) == 1 && count_sig(OA_DONE) == 1 && count_sig(OA_STOPPED) == 0);
        assert(recs[first_sig(OA_OVERVIEW)].at - t < 400); // the strip is growing long before the end ...
        assert(recs[nrecs - 2].at - t >= OA_LOADER_MS + 1000 - 40); // ... and nothing finishes before the loader does
        assert(first_sig(OA_BEATS) < first_sig(OA_OVERVIEW));
        check_blocks(ov, beats, sizeof beats);

        // Stop during the build: stopped and finished, never done.
        clear_recs();
        struct stopper stop = {runner, 600};
        pthread_t thread;
        assert(!pthread_create(&server, NULL, serve_response, &srv));
        assert(!pthread_create(&thread, NULL, stop_later, &stop));
        assert(oa_bgx_replay(runner, "/media/USB/Music/song.wav", prefs));
        assert(!pthread_join(server, NULL) && !pthread_join(thread, NULL));
        assert(recs[nrecs - 1].sig == OA_FINISHED && recs[nrecs - 2].sig == OA_STOPPED);
        assert(count_sig(OA_DONE) == 0 && count_sig(OA_OVERVIEW) < 512);
        runner[OA_STOP] = 0;
        clear_recs();
    }
    close(listener);
    unlink(socket_file);
    unlink(settings_file);

    // The loader settle is counted from the start of the request, not from its reply: the loader runs beside
    // the request, so a service that took longer than the wait has already outlasted the loader and must not
    // wait a second time (the first-load takeover used to take the service time plus the whole wait).
    {
        static char runner[512]; // the BeatDetectionRunner object: OA_STOP is one byte of it
        uchar short_track[16] = {0x40, 0xe5, 0x88, 0x80, 0, 0, 0, 0}; // 44100 Hz, 0 samples: the wait is OA_LOADER_MS
        long long t = oa_bgx_now_ms();
        assert(oa_settle_since(runner, (const char *)short_track, 16, t - 5000)); // started long ago: no wait
        assert(oa_bgx_now_ms() - t < 100);
        t = oa_bgx_now_ms();
        assert(oa_settle_since(runner, (const char *)short_track, 16, t - 200)); // 200 of 300 ms already passed
        long long took = oa_bgx_now_ms() - t;
        assert(took >= 70 && took < 250);
        t = oa_bgx_now_ms();
        assert(oa_settle(runner, (const char *)short_track, 16)); // the plain call still waits the whole time
        took = oa_bgx_now_ms() - t;
        assert(took >= 280 && took < 600);
        runner[OA_STOP] = 1; // stopBeatDetection(): the replay gives way to stock at once
        t = oa_bgx_now_ms();
        assert(!oa_settle_since(runner, (const char *)short_track, 16, t));
        assert(oa_bgx_now_ms() - t < 100);
        runner[OA_STOP] = 0;
    }
    puts("analysis takeover contract: PASS");
    return 0;
}
