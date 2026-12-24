/* #545: Stems made on the unit, out of reach of the computer.
 *
 * Engine keeps the Stems of a song as "<library>/Stems/<number> <uuid>.stems". When Engine DJ on the computer syncs a drive with "Export Stems" on,
 * it deletes every file in that folder that it has not made itself, so everything made on the unit is gone.
 * With stems_home=enginex the unit puts what it makes for a drive's song into "<library>/.enginex/stems/" (beside our loudness readings), which the
 * computer leaves alone. And whatever the setting says: a file that the library does not have is looked for there.
 *
 * Engine never learns of it. It asks libc for the one name as always, and the functions that answer (open, stat, access, rename, unlink) look in the
 * second folder; when it reads the Stems folder, the names of the second one follow. The library's own file always comes first, so a file the computer
 * has made is never hidden by one of ours.
 *
 * Only libraries on drives: the unit's own library is never synced. */
#ifndef ENGINEX_STEMS_HOME_H
#define ENGINEX_STEMS_HOME_H

#include <stdio.h>
#include <string.h>

#ifndef SC_STEMS_DRIVES
#define SC_STEMS_DRIVES "/media/"
#endif

/* "/media/<drive>/Engine Library/Stems/<name>.stems" -> "/media/<drive>/Engine Library/.enginex/stems/<name>.stems". 0: any other path. */
static int sc_stems_ours(const char *path, char *out, size_t room) {
    static const char library[] = "/Engine Library/Stems/";
    const size_t n = path ? strlen(path) : 0, drives = sizeof SC_STEMS_DRIVES - 1;
    if (n < drives + sizeof library + 6 || strcmp(path + n - 6, ".stems") || strncmp(path, SC_STEMS_DRIVES, drives)) return 0;
    const char *at = strchr(path + drives, '/');
    if (!at || at == path + drives || strncmp(at, library, sizeof library - 1)) return 0;
    const char *name = at + sizeof library - 1;
    if (name[0] < '1' || name[0] > '9' || strchr(name, '/')) return 0;
    const int len = snprintf(out, room, "%.*s/Engine Library/.enginex/stems/%s", (int)(at - path), path, name);
    return len > 0 && (size_t)len < room;
}

/* The folder itself: "/media/<drive>/Engine Library/Stems" -> "/media/<drive>/Engine Library/.enginex/stems". Engine lists it when a drive comes in, and
 * makes the drive's Stems list of what it reads. */
static int sc_stems_ours_dir(const char *path, char *out, size_t room) {
    static const char library[] = "/Engine Library/Stems";
    size_t n = path ? strlen(path) : 0;
    const size_t drives = sizeof SC_STEMS_DRIVES - 1;
    while (n > 1 && path[n - 1] == '/') n--;
    if (n < drives + sizeof library || strncmp(path, SC_STEMS_DRIVES, drives)) return 0;
    const char *at = strchr(path + drives, '/');
    if (!at || at == path + drives || (size_t)(path + n - at) != sizeof library - 1 || strncmp(at, library, sizeof library - 1)) return 0;
    const int len = snprintf(out, room, "%.*s/Engine Library/.enginex/stems", (int)(at - path), path);
    return len > 0 && (size_t)len < room;
}

#endif
