#!/usr/bin/env python3
"""Sandbox only (browse-storm.sh), never shipped: fills the three drives of the storm.

    python3 -I browse-storm-drives.py <Demo library m.db> <directory with BIG, RB and SMALL> <tools/shadow-twin>

BIG    an Engine library as a working DJ has it: 3000 tracks (the first 24 have a file), playlist folders four levels deep, 90 lists
RB     a rekordbox drive (export.pdb, ANLZ files): 8 tracks with files, 400 more rows
SMALL  6 tracks, two lists and an empty folder
Nothing here is licensed audio: every file is a tone made on the spot."""
import os
import shutil
import sqlite3
import subprocess
import sys
import uuid
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path


def library(demo, out, tracks, files, seed):
    """An Engine library under out with `tracks` rows, the first `files` of them with a file. Returns (database, track ids)."""
    music, folder = out / "Music", out / "Engine Library/Database2"
    music.mkdir(parents=True)
    folder.mkdir(parents=True)
    shutil.copyfile(demo, folder / "m.db")
    os.chmod(folder / "m.db", 0o644)
    def tone(n):
        subprocess.run(["ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "sine=frequency=%d:duration=40" % (200 + 40 * n + seed), "-ac", "2",
                        "-c:a", "libmp3lame", "-b:a", "128k", str(music / ("t%05d.mp3" % n))], check=True)

    with ThreadPoolExecutor(3) as pool:  # the build host is shared
        list(pool.map(tone, range(files)))
    db = sqlite3.connect(folder / "m.db")
    names = [r[1] for r in db.execute("PRAGMA table_info(PerformanceData)") if r[1] != "trackId"]
    perf = db.execute("SELECT %s FROM PerformanceData WHERE length(overviewWaveFormData) > 100 LIMIT 1" % ",".join(names)).fetchone()
    for table in ("PlaylistEntity", "Playlist", "PerformanceData", "Track", "AlbumArt", "Pack", "sqlite_sequence"):
        db.execute("DELETE FROM " + table)
    db.execute("UPDATE Information SET uuid = ?", (str(uuid.UUID(int=0x5700 + seed)),))
    ids = []
    artists = ["Ada", "Bruno", "Çelik", "Dvořák", "Émile", "Fumi", "Guo", "Hana", "Ívar", "Jun"]
    genres = ["House", "Techno", "Drum & Bass", "Garage", "Ambient", "Disco"]
    for n in range(tracks):
        name = "t%05d.mp3" % n
        row = {"playOrder": n + 1, "length": 40, "bpm": 90 + n % 90, "bpmAnalyzed": 90.0 + n % 90, "year": 1980 + n % 46, "path": "../Music/" + name, "filename": name,
               "bitrate": 128, "fileBytes": 640000, "title": "%s %05d %s" % (out.name.title(), n, "Extended Mix" if n % 3 else "with a title much longer than any row is wide"),
               "artist": "%s %d" % (artists[n % 10], n % 37), "album": "Album %d" % (n % 211), "genre": genres[n % 6], "key": n % 24, "rating": 20 * (n % 6), "isPlayed": 0, "fileType": "mp3",
               "isAnalyzed": 1, "isAvailable": 1, "isMetadataOfPackedTrackChanged": 0, "isPerfomanceDataOfPackedTrackChanged": 0, "isMetadataImported": 1,
               "dateAdded": 1700000000 + n * 977, "isBeatGridLocked": 0, "streamingFlags": 0, "explicitLyrics": 0}
        i = db.execute("INSERT INTO Track(%s) VALUES(%s)" % (",".join(row), ",".join("?" * len(row))), list(row.values())).lastrowid
        ids.append(i)
        if n < 200:
            db.execute("INSERT OR IGNORE INTO PerformanceData(trackId) VALUES(?)", (i,))
            db.execute("UPDATE PerformanceData SET %s WHERE trackId = ?" % ",".join(k + " = ?" for k in names), (*perf, i))
    return db, ids


def playlist(db, title, parent, tracks=()):
    own, = db.execute("SELECT uuid FROM Information").fetchone()
    i = db.execute("INSERT INTO Playlist(title, parentListId, isPersisted, nextListId, lastEditTime, isExplicitlyExported) VALUES(?, ?, 1, 0, 1700000000, 1)", (title, parent)).lastrowid
    after = 0
    for t in reversed(list(tracks)):
        after = db.execute("INSERT INTO PlaylistEntity(listId, trackId, databaseUuid, nextEntityId, membershipReference) VALUES(?, ?, ?, ?, 0)", (i, t, own, after)).lastrowid
    return i


def big(demo, out):
    db, ids = library(demo, out, 3000, 24, 1)
    for a in range(6):
        top = playlist(db, "Folder %d" % (a + 1), 0, ids[a * 20:a * 20 + 30])
        for b in range(4):
            mid = playlist(db, "Set %d-%d" % (a + 1, b + 1), top, ids[b * 6:b * 6 + 12])
            if b < 2:
                low = playlist(db, "Night %d-%d" % (a + 1, b + 1), mid, ids[a:a + 40])
                playlist(db, "Hour %d-%d" % (a + 1, b + 1), low, ids[a * 100:a * 100 + 200])
    for n in range(18):
        playlist(db, "List %02d" % (n + 1), 0, ids[n * 2:n * 2 + (600 if n == 0 else 25)])
    db.commit()
    db.execute("PRAGMA journal_mode = DELETE")
    db.close()


def small(demo, out):
    db, ids = library(demo, out, 6, 6, 900)
    playlist(db, "Openers", 0, ids[:4])
    playlist(db, "Closers", 0, ids[2:])
    playlist(db, "Empty", 0)
    db.commit()
    db.execute("PRAGMA journal_mode = DELETE")
    db.close()


def rekordbox(out, twin):
    sys.path.insert(0, twin)
    import rb_stick
    specs = [rb_stick.Spec("rb-%d" % n, "mp3", bpm=118 + n, seconds=40, title="Rekordbox %d" % n) for n in range(8)]
    rb_stick.write_stick(out, specs)
    (out / "PIONEER/rekordbox/export.pdb").write_bytes(rb_stick.device_library(specs + rb_stick.more_rows(specs, 400)))


root = Path(sys.argv[2])
big(sys.argv[1], root / "BIG")
small(sys.argv[1], root / "SMALL")
rekordbox(root / "RB", sys.argv[3])
