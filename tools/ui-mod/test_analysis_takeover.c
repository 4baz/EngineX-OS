// Unit tests for the BeatGridX OfflineAnalyzer takeover contract.
// Build on an ARM host: gcc -O2 -Wall -Wextra -Werror -pthread -o out/test_analysis_takeover tools/ui-mod/test_analysis_takeover.c -ldl -lm
#define _GNU_SOURCE
#define ENGINE_UI_HOOK_TEST
int hook_test_engine;
static char settings_file[4096];
static char socket_file[4096];
#define SC_UI_SETTINGS settings_file
#define OA_BGX_SOCKET socket_file
#include "engine_ui_hook.c"
#include <assert.h>
#include <sys/socket.h>
#include <sys/un.h>

struct response_server {
    int fd;
    const char *body;
    size_t len;
};

static void *serve_response(void *arg) {
    struct response_server *srv = arg;
    int c = accept(srv->fd, NULL, NULL);
    assert(c >= 0);
    char req[4096];
    (void)read(c, req, sizeof req);
    char head[256];
    int n = snprintf(head, sizeof head, "HTTP/1.1 200 OK\r\nContent-Length: %zu\r\nConnection: close\r\n\r\n", srv->len);
    assert(n > 0 && write(c, head, (size_t)n) == n);
    assert(write(c, srv->body, srv->len) == (ssize_t)srv->len);
    close(c);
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
    assert(oa_read_perf_buffer(body, off, &parsed));
    assert(parsed.bpm == 128.0 && parsed.len[0] == sizeof track && parsed.len[2] == sizeof overview);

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
    struct response_server srv = {.fd = listener, .body = body, .len = off};
    pthread_t thread;
    assert(!pthread_create(&thread, NULL, serve_response, &srv));
    assert(oa_bgx_request("/media/USB/Music/song.wav", &parsed));
    assert(!pthread_join(thread, NULL));
    close(listener);
    unlink(socket_file);
    unlink(settings_file);
    puts("analysis takeover contract: PASS");
    return 0;
}
