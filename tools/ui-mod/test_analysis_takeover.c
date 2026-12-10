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
