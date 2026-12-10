package analyzer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// PlaylistTrack is one entry of an Engine playlist, as one-click playlist Analyze needs it.
type PlaylistTrack struct {
	ID         int64
	EnginePath string // Track.path, relative to the Engine Library folder
	// File is the absolute audio file on this volume. Empty for rows the job cannot reach:
	// streaming rows, and any row whose path does not lead to a regular file on this volume.
	File string
	// Analyzed is true when the row already has an analysis from Engine or a rekordbox
	// export. Those rows are never analyzed again.
	Analyzed bool
}

// PlaylistTracks lists a playlist's tracks in playlist order. ref is a playlist id or an exact,
// case-insensitive title; an ambiguous title is an error rather than a guess.
func (l *Library) PlaylistTracks(ctx context.Context, ref string) ([]PlaylistTrack, error) {
	if l == nil || l.db == nil {
		return nil, errors.New("library: closed")
	}
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, errors.New("library: playlist is required")
	}
	var listID int64
	if n, err := strconv.ParseInt(ref, 10, 64); err == nil {
		err = l.db.QueryRowContext(ctx, `SELECT id FROM Playlist WHERE id=?`, n).Scan(&listID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("library: no playlist %d", n)
		}
		if err != nil {
			return nil, err
		}
	} else {
		rows, err := l.db.QueryContext(ctx, `SELECT id FROM Playlist WHERE title=? COLLATE NOCASE`, ref)
		if err != nil {
			return nil, err
		}
		var ids []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		switch len(ids) {
		case 0:
			return nil, fmt.Errorf("library: no playlist named %q", ref)
		case 1:
			listID = ids[0]
		default:
			return nil, fmt.Errorf("library: %d playlists are named %q; use the playlist id", len(ids), ref)
		}
	}
	rows, err := l.db.QueryContext(ctx, `SELECT t.id,COALESCE(t.path,''),COALESCE(t.isAnalyzed,0) OR t.pdbImportKey IS NOT NULL
 FROM PlaylistEntity e JOIN Track t ON t.id=e.trackId WHERE e.listId=? ORDER BY e.id`, listID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PlaylistTrack
	seen := map[int64]bool{}
	for rows.Next() {
		var t PlaylistTrack
		if err := rows.Scan(&t.ID, &t.EnginePath, &t.Analyzed); err != nil {
			return nil, err
		}
		if seen[t.ID] {
			continue
		}
		seen[t.ID] = true
		// Engine stores a local file as a path relative to "Engine Library": it starts with "../".
		if strings.HasPrefix(t.EnginePath, "../") && !strings.Contains(t.EnginePath, "://") {
			t.File = filepath.Join(l.root, "Engine Library", filepath.FromSlash(t.EnginePath))
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
