// Build natively and for armhf with -Itools/ui-mod -ldl -lpthread -lm.
#define ENGINE_UI_HOOK_TEST
int hook_test_engine;
#ifndef ENGINE_UI_HOOK_SOURCE
#define ENGINE_UI_HOOK_SOURCE "engine_ui_hook.c"
#endif
#include ENGINE_UI_HOOK_SOURCE
#include <assert.h>

static int stock_fallback;
static int cache_access(const char *path, int mode) {
    assert(!strcmp(path, UI_ROOT "/safe-mode") && mode == F_OK);
    return stock_fallback ? 0 : -1;
}

int main(void) {
    const char *key = "QML_DISK_CACHE_PATH";
    const char *stock = "/data/AppDataUser/AIR Music Technology/Engine/.cache/qml";
    void *saved_access = access_cache;
    access_cache = (void *)cache_access;
    hook_test_engine = 0;
    assert(!setenv(key, stock, 1) && !strcmp(getenv(key), stock));
    errno = 0;
    assert(setenv(NULL, stock, 1) == -1 && errno == EINVAL);
    errno = 0;
    assert(setenv("invalid=name", stock, 1) == -1 && errno == EINVAL);
    hook_test_engine = 1;
    assert(!setenv(key, stock, 1) && !strcmp(getenv(key), UI_ROOT "/qml-cache"));
    assert(!setenv(key, "another path", 0) && !strcmp(getenv(key), UI_ROOT "/qml-cache"));
    assert(!setenv("QML_FORCE_DISK_CACHE", "1", 1) && !strcmp(getenv("QML_FORCE_DISK_CACHE"), "1"));
    stock_fallback = 1;
    assert(!setenv(key, stock, 1) && !strcmp(getenv(key), stock));
    stock_fallback = 0;
    hook_test_engine = 0;
    assert(!setenv(key, stock, 1) && !strcmp(getenv(key), stock));
    access_cache = saved_access;
    puts("QML cache: EngineX isolated; stock fallback, other processes and overwrite contract preserved: PASS");

    /* Verify single-read .pack.bin mmap loader: valid load + O(1) dir/file hit,
     * corrupt data-prefix rejection, and stale pack_id rejection (fallback to loose files). */
    {
        char tmpdir[] = "/tmp/enginex-packbin-test-XXXXXX";
        assert(mkdtemp(tmpdir) != NULL);
        char bin_path[256];
        snprintf(bin_path, sizeof bin_path, "%s/.pack.bin", tmpdir);

        const char *p1 = "/Skins/Embedded/main.qml";
        const char *d1 = "Item { id: ok }\n";
        uint32_t p1_len = (uint32_t)strlen(p1);
        uint32_t d1_len = (uint32_t)strlen(d1);
        struct pack_bin_hdr hdr;
        memset(&hdr, 0, sizeof hdr);
        hdr.magic = PACK_BIN_MAGIC;
        hdr.count = 1;
        hdr.strings_off = (uint32_t)(sizeof(struct pack_bin_hdr) + sizeof(struct pack_bin_entry));
        hdr.strings_len = p1_len + 1u;
        hdr.data_off = (uint32_t)((hdr.strings_off + hdr.strings_len + 3u) & ~3u);
        read_pack_id(hdr.pack_id, sizeof hdr.pack_id);

        struct pack_bin_entry ent;
        memset(&ent, 0, sizeof ent);
        ent.path_off = 0;
        ent.path_len = p1_len;
        ent.data_off = hdr.data_off;
        ent.data_len = d1_len;
        ent.stamp = content_stamp((const uchar *)d1, d1_len);

        uchar be_len[4];
        put32(be_len, d1_len);
        uchar zeros[4] = {0, 0, 0, 0};
        size_t pad = hdr.data_off - (hdr.strings_off + hdr.strings_len);

        int fd = open(bin_path, O_WRONLY | O_CREAT | O_TRUNC, 0644);
        assert(fd >= 0);
        assert(write(fd, &hdr, sizeof hdr) == (ssize_t)sizeof hdr);
        assert(write(fd, &ent, sizeof ent) == (ssize_t)sizeof ent);
        assert(write(fd, p1, p1_len + 1u) == (ssize_t)(p1_len + 1u));
        if (pad) assert(write(fd, zeros, pad) == (ssize_t)pad);
        assert(write(fd, be_len, 4) == 4);
        assert(write(fd, d1, d1_len) == (ssize_t)d1_len);
        close(fd);

        pack_bin_unload(&g_pack_bin);
        assert(pack_bin_try_load(tmpdir) == 1);
        assert(pack_bin_dir_has(&g_pack_bin, "/Skins") == 1);
        assert(pack_bin_dir_has(&g_pack_bin, "/Skins/Embedded") == 1);
        assert(pack_bin_dir_has(&g_pack_bin, "/Other") == 0);
        const struct pack_bin_entry *found = pack_bin_find(&g_pack_bin, p1);
        assert(found != NULL && found->data_len == d1_len && found->stamp == ent.stamp);
        assert(memcmp(g_pack_bin.map + found->data_off + 4, d1, d1_len) == 0);
        assert(pack_bin_find(&g_pack_bin, "/Skins/Embedded/missing.qml") == NULL);

        /* Corrupt be32 payload length prefix -> must fail closed and fall back to loose files. */
        put32(be_len, d1_len + 77u);
        fd = open(bin_path, O_WRONLY);
        assert(fd >= 0);
        assert(lseek(fd, (off_t)hdr.data_off, SEEK_SET) == (off_t)hdr.data_off);
        assert(write(fd, be_len, 4) == 4);
        close(fd);
        pack_bin_unload(&g_pack_bin);
        assert(pack_bin_try_load(tmpdir) == 0);

        /* Restore valid prefix but mismatch pack_id -> must reject stale index. */
        put32(be_len, d1_len);
        snprintf(hdr.pack_id, sizeof hdr.pack_id, "stale-pack-id-mismatch");
        fd = open(bin_path, O_WRONLY);
        assert(fd >= 0);
        assert(write(fd, &hdr, sizeof hdr) == (ssize_t)sizeof hdr);
        assert(lseek(fd, (off_t)hdr.data_off, SEEK_SET) == (off_t)hdr.data_off);
        assert(write(fd, be_len, 4) == 4);
        close(fd);
        pack_bin_unload(&g_pack_bin);
        assert(pack_bin_try_load(tmpdir) == 0);

        /* Bad magic -> must reject cleanly. */
        hdr.magic = 0xDEADBEEFu;
        fd = open(bin_path, O_WRONLY);
        assert(fd >= 0);
        assert(write(fd, &hdr, sizeof hdr) == (ssize_t)sizeof hdr);
        close(fd);
        pack_bin_unload(&g_pack_bin);
        assert(pack_bin_try_load(tmpdir) == 0);

        unlink(bin_path);
        rmdir(tmpdir);
        puts("pack.bin mmap loader: valid load, O(1) lookup, corrupt/stale fallback: PASS");
    }
    return 0;
}
