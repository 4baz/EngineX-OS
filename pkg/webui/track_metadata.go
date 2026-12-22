package webui

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/Cd1s/EngineX-OS/pkg/enginedb"
	"golang.org/x/text/unicode/norm"
)

type trackMetadataPostReq struct {
	Drive       string `json:"drive"`
	TrackID     int64  `json:"trackId"`
	TrackURI    string `json:"trackUri,omitempty"`
	NetworkPath string `json:"trackNetworkPath,omitempty"`
	StockEdit   bool   `json:"stockEdit,omitempty"`
	Genre       string `json:"genre"`
	Comment     string `json:"comment"`
	Label       string `json:"label"`
}

type trackMetadataResponse struct {
	Drive   string `json:"drive"`
	TrackID int64  `json:"trackId"`
	Genre   string `json:"genre"`
	Comment string `json:"comment"`
	Label   string `json:"label"`
	Pending bool   `json:"pending,omitempty"`
}

func (s *Server) handleTrackMetadata(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		fail(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var req trackMetadataPostReq
	if !input(w, r, &req) {
		return
	}
	if len(req.Genre) > 1024 || len(req.Comment) > 4096 || len(req.Label) > 1024 {
		fail(w, http.StatusBadRequest, errors.New("metadata field is too long"))
		return
	}
	driveDir, drive, err := s.resolveTrackMetadataDrive(r.Context(), req)
	if err != nil {
		if req.StockEdit && (req.Drive == "" || !strings.ContainsAny(req.Drive, `/\\`)) {
			respond(w, trackMetadataResponse{Drive: req.Drive, TrackID: req.TrackID, Genre: req.Genre, Comment: req.Comment, Label: req.Label, Pending: true})
			return
		}
		fail(w, http.StatusBadRequest, err)
		return
	}
	trackID := req.TrackID
	if trackID <= 0 {
		trackID, err = findTrackID(r.Context(), driveDir, req.TrackURI, req.NetworkPath)
		if err != nil {
			fail(w, http.StatusConflict, err)
			return
		}
	}
	dbPath := filepath.Join(driveDir, "Engine Library", "Database2", "m.db")
	if st, err := os.Stat(dbPath); err != nil || !st.Mode().IsRegular() {
		if req.StockEdit {
			respond(w, trackMetadataResponse{Drive: drive, TrackID: trackID, Genre: req.Genre, Comment: req.Comment, Label: req.Label, Pending: true})
			return
		}
		fail(w, http.StatusConflict, errors.New("Engine library is unavailable"))
		return
	}
	if !trackExists(r.Context(), dbPath, trackID) {
		if req.StockEdit {
			respond(w, trackMetadataResponse{Drive: drive, TrackID: trackID, Genre: req.Genre, Comment: req.Comment, Label: req.Label, Pending: true})
			return
		}
		fail(w, http.StatusConflict, errors.New("track is not in the Engine library"))
		return
	}
	// The edit is written, or queued, under the volume's lock. Busy: nothing is written and the
	// caller is told so (#336 Go review R13).
	ctx, release, err := enginedb.HoldForEdit(r.Context(), driveDir)
	if err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	defer release()
	pending := false
	if enginedb.LibraryInUse(driveDir) {
		err := enginedb.QueuePending(ctx, driveDir, func(p *enginedb.Pending) {
			p.TrackMetadata = append(p.TrackMetadata, enginedb.PendingTrackMetadata{
				TrackID: trackID,
				Genre:   req.Genre,
				Comment: req.Comment,
				Label:   req.Label,
			})
		})
		if err != nil {
			fail(w, http.StatusConflict, err)
			return
		}
		pending = true
	} else {
		db, err := enginedb.OpenLibraryRW(ctx, driveDir, "_pragma=busy_timeout(1000)")
		if err != nil {
			fail(w, http.StatusConflict, err)
			return
		}
		db.SetMaxOpenConns(1)
		// Sync Manager in Engine DJ Desktop skips a track whose flag is not set (#521). Same in enginedb.ApplyPending.
		result, execErr := db.ExecContext(ctx, `UPDATE Track SET genre=?, comment=?, label=?, isMetadataOfPackedTrackChanged=1 WHERE id=?`, req.Genre, req.Comment, req.Label, trackID)
		_ = db.Close()
		if execErr != nil {
			fail(w, http.StatusConflict, execErr)
			return
		}
		if changed, changedErr := result.RowsAffected(); changedErr != nil || changed != 1 {
			fail(w, http.StatusConflict, errors.New("track metadata was not updated"))
			return
		}
	}
	respond(w, trackMetadataResponse{Drive: drive, TrackID: trackID, Genre: req.Genre, Comment: req.Comment, Label: req.Label, Pending: pending})
}

func trackExists(ctx context.Context, dbPath string, trackID int64) bool {
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: dbPath}).String()+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		return false
	}
	defer db.Close()
	var one int
	return db.QueryRowContext(ctx, `SELECT 1 FROM Track WHERE id=? LIMIT 1`, trackID).Scan(&one) == nil && one == 1
}

func (s *Server) resolveTrackMetadataDrive(ctx context.Context, req trackMetadataPostReq) (string, string, error) {
	return s.resolveTrackDrive(ctx, req.Drive, req.TrackID, req.TrackURI, req.NetworkPath)
}

func (s *Server) resolveTrackDrive(ctx context.Context, drive string, trackID int64, trackURI, networkPath string) (string, string, error) {
	if drive != "" {
		dir, err := validateDrive(s.mediaRoot(), drive)
		if err != nil {
			return "", "", err
		}
		st, err := os.Stat(dir)
		if err != nil || !st.IsDir() {
			return "", "", errors.New("drive not found")
		}
		return dir, drive, nil
	}
	if trackID > 0 && (strings.TrimSpace(trackURI) != "" || strings.TrimSpace(networkPath) != "") {
		// The id is the deck's: only the drive whose row of that id is the deck's file will do.
		return s.driveOfDeckTrack(ctx, trackID, strings.TrimSpace(trackURI), strings.TrimSpace(networkPath))
	}
	if trackID > 0 {
		var matchDir, matchName string
		for _, entry := range s.mediaEntries() {
			dir, err := validateDrive(s.mediaRoot(), entry)
			if err != nil {
				continue
			}
			dbPath := filepath.Join(dir, "Engine Library", "Database2", "m.db")
			db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: dbPath}).String()+"?mode=ro&_pragma=query_only(1)")
			if err != nil {
				continue
			}
			var found int
			_ = db.QueryRowContext(ctx, `SELECT 1 FROM Track WHERE id=? LIMIT 1`, trackID).Scan(&found)
			_ = db.Close()
			if found != 1 {
				continue
			}
			if matchDir != "" {
				return "", "", errors.New("track identity matches multiple drives")
			}
			matchDir, matchName = dir, entry
		}
		if matchDir != "" {
			return matchDir, matchName, nil
		}
	}
	for _, entry := range s.mediaEntries() {
		dir, err := validateDrive(s.mediaRoot(), entry)
		if err != nil {
			continue
		}
		if _, err := findTrackID(ctx, dir, trackURI, networkPath); err == nil {
			return dir, entry, nil
		}
	}
	return "", "", errors.New("track drive not found")
}

func (s *Server) mediaEntries() []string {
	entries, _ := os.ReadDir(s.mediaRoot())
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}

// driveOfDeckTrack finds the drive whose library row trackID is the track a deck names by its
// TrackUri or TrackNetworkPath ("net://<uuid>/<volume>/<path>"). A file of the same name on
// another drive is not it: that row is another song.
func (s *Server) driveOfDeckTrack(ctx context.Context, trackID int64, trackURI, networkPath string) (string, string, error) {
	var exact, suffixed []string // drive names
	for _, entry := range s.mediaEntries() {
		dir, err := validateDrive(s.mediaRoot(), entry)
		if err != nil {
			continue
		}
		db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: filepath.Join(dir, "Engine Library", "Database2", "m.db")}).String()+"?mode=ro&_pragma=query_only(1)")
		if err != nil {
			continue
		}
		var stored, uri string
		err = db.QueryRowContext(ctx, `SELECT COALESCE(path,'') FROM Track WHERE id=?`, trackID).Scan(&stored)
		if err == nil {
			// A library without the column has no streamed rows.
			_ = db.QueryRowContext(ctx, `SELECT COALESCE(uri,'') FROM Track WHERE id=?`, trackID).Scan(&uri)
		}
		_ = db.Close()
		if err != nil {
			continue
		}
		if uri != "" && uri == trackURI {
			exact = append(exact, entry)
			continue
		}
		rel := path.Join("Engine Library", filepath.ToSlash(stored))
		if stored == "" || rel == ".." || strings.HasPrefix(rel, "../") {
			continue
		}
		switch namedOn(entry, rel, networkPath, trackURI) {
		case 2:
			exact = append(exact, entry)
		case 1:
			suffixed = append(suffixed, entry)
		}
	}
	if len(exact) == 0 {
		exact = suffixed
	}
	switch len(exact) {
	case 1:
		return filepath.Join(s.mediaRoot(), exact[0]), exact[0], nil
	case 0:
		return "", "", errors.New("track drive not found")
	}
	return "", "", errors.New("track identity matches multiple drives")
}

// namedOn says whether one of the deck's names is the file rel of drive: 2 it is, 1 it is under
// the drive's name with a " (n)" suffix, 0 it is not. Names may be URL-escaped.
func namedOn(drive, rel string, names ...string) int {
	best := 0
	want := norm.NFC.String(drive + "/" + rel)
	for _, raw := range names {
		variants := []string{raw}
		if plain, err := url.PathUnescape(raw); err == nil && plain != raw {
			variants = append(variants, plain)
		}
		for _, name := range variants {
			name = norm.NFC.String(name)
			rest, ok := strings.CutPrefix(name, "net://")
			if !ok {
				if strings.HasSuffix(name, "/"+want) {
					return 2
				}
				continue
			}
			parts := strings.SplitN(rest, "/", 3) // uuid, volume, path
			if len(parts) != 3 || parts[2] != norm.NFC.String(rel) {
				continue
			}
			volume := parts[1]
			if volume == norm.NFC.String(drive) {
				return 2
			}
			if i := strings.LastIndex(volume, " ("); i > 0 && strings.HasSuffix(volume, ")") && volume[:i] == norm.NFC.String(drive) {
				best = 1
			}
		}
	}
	return best
}

func findTrackID(ctx context.Context, driveDir, trackURI, networkPath string) (int64, error) {
	dbPath := filepath.Join(driveDir, "Engine Library", "Database2", "m.db")
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: dbPath}).String()+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		return 0, err
	}
	defer db.Close()
	var id int64
	for _, identity := range []string{trackURI, networkPath} {
		identity = strings.TrimSpace(identity)
		if identity == "" {
			continue
		}
		path := identity
		if u, err := url.Parse(identity); err == nil && u.Path != "" {
			path = u.Path
		}
		base := filepath.Base(path)
		if err := db.QueryRowContext(ctx, `SELECT id FROM Track
			WHERE path=? OR filename=? OR path=? OR substr(path,-length(?))=? COLLATE NOCASE
			ORDER BY path=? DESC, id DESC LIMIT 1`, path, base, base, "/"+base, "/"+base, path).Scan(&id); err == nil {
			return id, nil
		}
	}
	return 0, errors.New("track identity not found in Engine library")
}
