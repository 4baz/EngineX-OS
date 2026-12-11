package analyzer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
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

// PlaylistTracks lists the tracks of the playlist titled title, in playlist order. The title is
// matched as a whole, ignoring letter case in every script (Unicode case folding), and is never read as a number: a playlist named "128"
// is found by "128" and by nothing else, whatever playlist ids exist. A title that no playlist or
// several playlists carry is an error rather than a guess; PlaylistTracksByID addresses one
// playlist exactly.
func (l *Library) PlaylistTracks(ctx context.Context, title string) ([]PlaylistTrack, error) {
	if l == nil || l.db == nil {
		return nil, errors.New("library: closed")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, errors.New("library: playlist is required")
	}
	// SQLite's NOCASE folds ASCII only, so the comparison is made here with Unicode case folding
	// ("Über" is found by "über"). A library has a few hundred playlists at most.
	rows, err := l.db.QueryContext(ctx, `SELECT id, title FROM Playlist`)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		var stored sql.NullString
		if err := rows.Scan(&id, &stored); err != nil {
			rows.Close()
			return nil, err
		}
		if stored.Valid && strings.EqualFold(stored.String, title) {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	switch len(ids) {
	case 0:
		return nil, fmt.Errorf("library: no playlist named %q (to pick a playlist by its id, send playlist_id)", title)
	case 1:
		return l.playlistTracks(ctx, ids[0])
	}
	return nil, fmt.Errorf("library: %d playlists are named %q; send playlist_id to pick one", len(ids), title)
}

// PlaylistTracksByID lists the tracks of the playlist with this id, in playlist order.
func (l *Library) PlaylistTracksByID(ctx context.Context, id int64) ([]PlaylistTrack, error) {
	if l == nil || l.db == nil {
		return nil, errors.New("library: closed")
	}
	var listID int64
	err := l.db.QueryRowContext(ctx, `SELECT id FROM Playlist WHERE id=?`, id).Scan(&listID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("library: no playlist with id %d", id)
	}
	if err != nil {
		return nil, err
	}
	return l.playlistTracks(ctx, listID)
}

func (l *Library) playlistTracks(ctx context.Context, listID int64) ([]PlaylistTrack, error) {
	rows, err := l.db.QueryContext(ctx, `SELECT t.id,COALESCE(t.path,''),COALESCE(t.isAnalyzed,0) OR COALESCE(t.pdbImportKey,0)>0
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
