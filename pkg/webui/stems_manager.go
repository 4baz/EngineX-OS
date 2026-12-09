package webui

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Cd1s/EngineX-OS/internal/stems"
	"github.com/Cd1s/EngineX-OS/pkg/enginedb"
)

// stemOpenElsewhere overrides open-FD checks in tests for deterministic
// active-playback / open-file tests. Nil in production, which uses a single
// /proc/*/fd snapshot per scan and enginedb.OpenElsewhere for single checks.
var stemOpenElsewhere func(files ...string) int

const (
	maxStemsInflight     = 64
	maxStemsCommands     = 64
	stemsCommandsFile    = "stems-commands.json"
	shadowStaleThreshold = 15 * time.Second
)

type stemsLibrary struct {
	DriveName string
	DriveKind string
	DriveRoot string
	LibRoot   string
	ReadOnly  bool
	Internal  bool
}

type stemsInflightJob struct {
	Identifier string
	Target     string
	StartedAt  int64
}

type stemsDeckCommand struct {
	ID                 string `json:"id"`
	Action             string `json:"action"` // "recalculate" | "delete"
	Drive              string `json:"drive"`
	Filename           string `json:"filename"`
	LibraryRoot        string `json:"libraryRoot"`
	TrackID            int64  `json:"trackId,omitempty"`
	OriginTrackID      int64  `json:"originTrackId,omitempty"`
	OriginDatabaseUUID string `json:"originDatabaseUuid,omitempty"`
	DatabaseUUID       string `json:"databaseUuid,omitempty"`
	TrackPath          string `json:"trackPath,omitempty"`
	Title              string `json:"title,omitempty"`
	Artist             string `json:"artist,omitempty"`
	TargetEngine       string `json:"targetEngine,omitempty"`
	QueuedAt           int64  `json:"queuedAt"`
	// Phase is "intent", "verified" or "ready" (see stems_queue.go); empty means
	// ready (records written before phases existed).
	Phase string `json:"phase,omitempty"`
	// UniversalID is the Engine universal track ID the deck verified for
	// (DatabaseUUID, TrackID) before the file was unlinked.
	UniversalID string `json:"universalId,omitempty"`
	// FileSize and FileMTimeNs identify the stem file the intent was recorded for.
	FileSize    int64 `json:"fileSize,omitempty"`
	FileMTimeNs int64 `json:"fileMtimeNs,omitempty"`
	// Staging is read only to drop records of a pre-phase draft.
	Staging bool `json:"staging,omitempty"`
}

type stemsManagerState struct {
	mu       sync.Mutex
	opMu     sync.Mutex // serializes mutations and unlink recovery; taken before mu
	loadErr  error
	loaded   bool
	seq      int64
	inflight []stemsInflightJob
	commands []stemsDeckCommand
}

type stemsFileTarget struct {
	Drive       string `json:"drive"`
	Filename    string `json:"filename"`
	LibraryRoot string `json:"libraryRoot,omitempty"`
	// Optional identity the console saw in the listing: when present, all of it
	// must still match at mutation time (a swapped stick or a re-rendered file is
	// skipped as "changed").
	LibraryUUID string `json:"libraryUuid,omitempty"`
	MTimeUnix   int64  `json:"mtimeUnix,omitempty"`
	SizeBytes   int64  `json:"sizeBytes,omitempty"`
}

type stemsDeleteRequest struct {
	Drive       string            `json:"drive"`
	Filename    string            `json:"filename"`
	LibraryRoot string            `json:"libraryRoot,omitempty"`
	LibraryUUID string            `json:"libraryUuid,omitempty"`
	MTimeUnix   int64             `json:"mtimeUnix,omitempty"`
	SizeBytes   int64             `json:"sizeBytes,omitempty"`
	Engine      string            `json:"engine"`
	All         bool              `json:"all,omitempty"`
	Items       []stemsFileTarget `json:"items"`
}

type stemsSkippedItem struct {
	Drive    string `json:"drive"`
	Filename string `json:"filename"`
	Reason   string `json:"reason"`
	Code     string `json:"code,omitempty"`
}

type stemsDeletedItem struct {
	Drive     string `json:"drive"`
	Filename  string `json:"filename"`
	SizeBytes int64  `json:"sizeBytes"`
}

type stemsRenderEventRequest struct {
	Event       string   `json:"event"` // "enqueue" | "complete" | "removed"
	Identifier  string   `json:"identifier,omitempty"`
	Identifiers []string `json:"identifiers,omitempty"`
	Target      string   `json:"target,omitempty"`
	Drive       string   `json:"drive,omitempty"`
	Filename    string   `json:"filename,omitempty"`
}

type stemsDeckDeleteRequest struct {
	Drive              string `json:"drive,omitempty"`
	Filename           string `json:"filename,omitempty"`
	LibraryRoot        string `json:"libraryRoot,omitempty"`
	Path               string `json:"path,omitempty"`
	URI                string `json:"uri,omitempty"`
	TrackID            int64  `json:"trackId,omitempty"`
	OriginTrackID      int64  `json:"originTrackId,omitempty"`
	OriginDatabaseUUID string `json:"originDatabaseUuid,omitempty"`
	Recalculate        bool   `json:"recalculate,omitempty"`
}

func (s *Server) stemsStateDir() string {
	if s.cfg.StateDir != "" {
		return s.cfg.StateDir
	}
	if s.cfg.MediaRoot != "" || s.cfg.DataRoot != "" {
		return ""
	}
	return "/data/enginex/state"
}

func (s *Server) stemsInternalRoot() string {
	if s.cfg.DataRoot != "" {
		return s.cfg.DataRoot
	}
	if s.cfg.MediaRoot != "" {
		return ""
	}
	return shadowDataRoot
}

// stemsLibraries enumerates all mounted drives (including read-only volumes)
// and internal Engine storage that contain an Engine Library directory.
func (s *Server) stemsLibraries() []stemsLibrary {
	var out []stemsLibrary
	var seen []os.FileInfo
	addLib := func(lib stemsLibrary) {
		fi, err := os.Lstat(lib.LibRoot)
		if err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
			return
		}
		for _, prev := range seen {
			if os.SameFile(prev, fi) {
				return
			}
		}
		seen = append(seen, fi)
		out = append(out, lib)
	}

	root := s.mediaRoot()
	entries, _ := os.ReadDir(root)
	devs := mountDevices()
	dataDir := s.stemsInternalRoot()
	var dataInfo os.FileInfo
	if dataDir != "" {
		if st, err := os.Lstat(dataDir); err == nil && st.IsDir() && st.Mode()&os.ModeSymlink == 0 {
			dataInfo = st
		}
	}

	for _, e := range entries {
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		p := filepath.Join(root, e.Name())
		_, _, ro, err := freeSpace(p)
		if err != nil {
			continue
		}
		dev := devs[p]
		sys, _ := filepath.EvalSymlinks(filepath.Join("/sys/class/block", filepath.Base(dev)))
		kind := driveKind(dev, sys)
		internal := false
		if dataInfo != nil {
			if fi, err := os.Lstat(p); err == nil && os.SameFile(fi, dataInfo) {
				kind = "internal"
				internal = true
			}
		}
		if internal {
			addLib(stemsLibrary{
				DriveName: e.Name(),
				DriveKind: "internal",
				DriveRoot: p,
				LibRoot:   filepath.Join(p, "AppDataUser", "AIR Music Technology", "Engine", "Engine Library"),
				ReadOnly:  ro,
				Internal:  true,
			})
		}
		addLib(stemsLibrary{
			DriveName: e.Name(),
			DriveKind: kind,
			DriveRoot: p,
			LibRoot:   filepath.Join(p, "Engine Library"),
			ReadOnly:  ro,
			Internal:  internal,
		})
	}

	if dataInfo != nil {
		_, _, ro, err := freeSpace(dataDir)
		if err == nil {
			addLib(stemsLibrary{
				DriveName: internalDriveName,
				DriveKind: "internal",
				DriveRoot: dataDir,
				LibRoot:   filepath.Join(dataDir, "AppDataUser", "AIR Music Technology", "Engine", "Engine Library"),
				ReadOnly:  ro,
				Internal:  true,
			})
			addLib(stemsLibrary{
				DriveName: internalDriveName,
				DriveKind: "internal",
				DriveRoot: dataDir,
				LibRoot:   filepath.Join(dataDir, "Engine Library"),
				ReadOnly:  ro,
				Internal:  true,
			})
		}
	}
	return out
}

func stemTrackAbsPath(driveRoot, trackPath string) string {
	trackPath = strings.TrimSpace(trackPath)
	if trackPath == "" {
		return ""
	}
	clean := filepath.Clean(filepath.FromSlash(trackPath))
	if filepath.IsAbs(clean) {
		return clean
	}
	if driveRoot != "" {
		return filepath.Clean(filepath.Join(driveRoot, clean))
	}
	return clean
}

func (s *Server) streamingStemFallbackMap() map[string]stems.TrackMeta {
	out := map[string]stems.TrackMeta{}
	s.stemsMu.Lock()
	all := s.loadStemmed()
	s.stemsMu.Unlock()
	for _, list := range all {
		for _, e := range list {
			if e.Path == "" {
				continue
			}
			clean := filepath.Clean(e.Path)
			meta := stems.TrackMeta{
				Title:     e.Track.Title,
				Artist:    e.Track.Artist,
				Album:     e.Track.Album,
				TrackPath: filepath.ToSlash(clean),
			}
			out[clean] = meta
			out[filepath.ToSlash(clean)] = meta
		}
	}
	return out
}

// deckSafetySnapshot captures live/stale deck state ONCE per scan or mutation.
type deckSafetySnapshot struct {
	failClosed bool
	failReason string
	failCode   string
	decks      []deckState
	anyPlaying bool
	anyLoaded  bool
	// unknownLoaded: only the clock feed is fresh and a deck has a track loaded
	// whose identity that feed does not carry.
	unknownLoaded bool
	openFiles     *stemOpenSnapshot
}

func (s *Server) captureDeckSafety(withOpenFiles bool) deckSafetySnapshot {
	snap := deckSafetySnapshot{}
	if withOpenFiles && stemOpenElsewhere == nil {
		snap.openFiles = captureStemOpenSnapshot()
	}
	if s.shadow == nil {
		snap.failClosed = true
		snap.failReason = "deck playback state is unavailable"
		snap.failCode = "stale"
		return snap
	}
	now := time.Now()
	s.shadow.mu.Lock()
	ownFresh := !s.shadow.ownAt.IsZero() && now.Sub(s.shadow.ownAt) < shadowStaleThreshold
	clockFresh := !s.shadow.clockAt.IsZero() && now.Sub(s.shadow.clockAt) < shadowStaleThreshold
	everObserved := s.shadow.running || !s.shadow.ownAt.IsZero() || !s.shadow.clockAt.IsZero()
	if ownFresh {
		snap.decks = append(snap.decks, s.shadow.own...)
	}
	if clockFresh {
		snap.decks = append(snap.decks, s.shadow.clockDecks...)
	}
	s.shadow.mu.Unlock()

	// A shadow that never heard from the deck tells nothing: it is the same
	// unknown state as a missing shadow, not an empty one.
	if !everObserved {
		snap.failClosed = true
		snap.failReason = "deck playback state is unknown"
		snap.failCode = "stale"
		return snap
	}
	if !ownFresh && !clockFresh {
		snap.failClosed = true
		snap.failReason = "deck playback state is stale"
		snap.failCode = "stale"
		return snap
	}
	for _, d := range snap.decks {
		if d.Playing || d.SongLoading {
			snap.anyPlaying = true
			snap.anyLoaded = true
		} else if isDeckLoaded(d) {
			snap.anyLoaded = true
		}
	}
	// The clock feed carries play state and "a track is loaded" but not which
	// track. Without a fresh own-deck feed a loaded deck's identity is unknown, so
	// a destructive operation cannot prove it is not that deck's file.
	if !ownFresh {
		for _, d := range s.clockDecksCopy() {
			if d.Loaded || d.Playing || d.SongLoading {
				snap.unknownLoaded = true
				snap.anyLoaded = true
			}
		}
	}
	return snap
}

func (s *Server) clockDecksCopy() []deckState {
	s.shadow.mu.Lock()
	defer s.shadow.mu.Unlock()
	return slices.Clone(s.shadow.clockDecks)
}

func isDeckLoaded(d deckState) bool {
	if d.emptyPeer {
		return false
	}
	return d.Playing || d.SongLoading || d.Loaded || strings.TrimSpace(d.Path) != "" || strings.TrimSpace(d.Title) != "" || strings.TrimSpace(d.Key) != "" || strings.TrimSpace(d.ID) != ""
}

func normalizeDeckComparePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(p), "file://") {
		if u, err := url.Parse(p); err == nil && u.Path != "" {
			p = u.Path
		} else {
			p = strings.TrimPrefix(p, "file://")
		}
	}
	return filepath.ToSlash(filepath.Clean(p))
}

// checkSafety evaluates open-FD, playing-deck, paused/loaded-deck, stale-shadow,
// and unresolved-while-active fail-closed safety rules.
func (snap *deckSafetySnapshot) checkSafety(fullPath, driveRoot string, info stems.StemFileInfo) (inUse, playing bool, reason, code string) {
	if stemOpenElsewhere != nil {
		if stemOpenElsewhere(fullPath) != 0 {
			inUse = true
			reason = "stem file is currently open in Engine"
			code = "open"
		}
	} else if snap.openFiles != nil {
		if snap.openFiles.isOpen(fullPath) {
			inUse = true
			reason = "stem file is currently open in Engine"
			code = "open"
		}
	} else if enginedb.OpenElsewhere(fullPath) != 0 {
		inUse = true
		reason = "stem file is currently open in Engine"
		code = "open"
	}

	if snap.failClosed {
		return true, false, snap.failReason, snap.failCode
	}

	normTrack := normalizeDeckComparePath(info.TrackPath)
	var absTrack string
	if info.TrackPath != "" && driveRoot != "" && !filepath.IsAbs(info.TrackPath) {
		absTrack = normalizeDeckComparePath(filepath.Join(driveRoot, filepath.FromSlash(info.TrackPath)))
	}

	if snap.unknownLoaded {
		if snap.anyPlaying {
			return true, true, "a deck is playing and its track cannot be identified", "playing"
		}
		return true, false, "a deck has a track loaded that cannot be identified", "loaded"
	}

	matchedLoaded := false
	for _, d := range snap.decks {
		if !isDeckLoaded(d) {
			continue
		}
		matched := false
		dPath := normalizeDeckComparePath(d.Path)
		if dPath != "" {
			if absTrack != "" && dPath == absTrack {
				matched = true
			} else if normTrack != "" && (dPath == normTrack || strings.HasSuffix(dPath, "/"+strings.TrimPrefix(normTrack, "/"))) {
				matched = true
			}
		}
		if !matched && info.Title != "" && d.Title != "" && strings.EqualFold(strings.TrimSpace(d.Title), strings.TrimSpace(info.Title)) {
			if info.Artist == "" || d.Artist == "" || strings.EqualFold(strings.TrimSpace(d.Artist), strings.TrimSpace(info.Artist)) {
				matched = true
			}
		}
		if matched {
			if d.Playing || d.SongLoading {
				return true, true, "track is currently playing on a deck", "playing"
			}
			matchedLoaded = true
		}
	}
	if matchedLoaded {
		return true, false, "track is currently loaded on a deck", "loaded"
	}

	// Fail closed for unresolved .stems files while any deck is loaded or playing
	// because we cannot prove the file does not belong to that loaded deck.
	if !info.Resolved && info.TrackPath == "" && info.Title == "" && snap.anyLoaded {
		if snap.anyPlaying {
			return true, true, "unresolved stem blocked while a deck is playing", "playing"
		}
		return true, false, "unresolved stem blocked while a deck has a track loaded", "loaded"
	}

	return inUse, playing, reason, code
}

func (s *Server) scanAllStemFiles(ctx context.Context, writeMap bool) ([]stems.StemFileInfo, []stemsLibrary) {
	libs := s.stemsLibraries()
	return s.scanAllStemFilesWithLibs(ctx, libs, writeMap), libs
}

func (s *Server) scanAllStemFilesWithLibs(ctx context.Context, libs []stemsLibrary, writeMap bool) []stems.StemFileInfo {
	receipts := stems.LoadRenderReceipts(s.stemsStateDir())
	fallbackMeta := s.streamingStemFallbackMap()
	safety := s.captureDeckSafety(true)
	now := time.Now().UTC()

	var all []stems.StemFileInfo
	for _, lib := range libs {
		libCopy := lib
		files, err := stems.ScanLibrary(ctx, stems.ScanOptions{
			LibraryRoot: libCopy.LibRoot,
			DriveName:   libCopy.DriveName,
			DriveKind:   libCopy.DriveKind,
			DriveRoot:   libCopy.DriveRoot,
			Receipts:    receipts,
			WriteMap:    writeMap && !libCopy.ReadOnly,
			Now:         now,
			CheckInUse: func(fullPath string, info stems.StemFileInfo) (bool, bool) {
				inUse, playing, _, _ := safety.checkSafety(fullPath, libCopy.DriveRoot, info)
				return inUse, playing
			},
			FallbackTrackMeta: func(info stems.StemFileInfo) (stems.TrackMeta, bool) {
				if !libCopy.Internal || info.TrackPath == "" {
					return stems.TrackMeta{}, false
				}
				abs := stemTrackAbsPath(libCopy.DriveRoot, info.TrackPath)
				if tm, ok := fallbackMeta[abs]; ok {
					return tm, true
				}
				if tm, ok := fallbackMeta[filepath.Clean(info.TrackPath)]; ok {
					return tm, true
				}
				return stems.TrackMeta{}, false
			},
		})
		if err != nil {
			continue
		}
		// Normalize internal-library TrackPath to full absolute path so callers
		// (FallbackTrackMeta, removeStreamingStemEntry, deck path matching) compare consistently.
		if libCopy.Internal {
			for i := range files {
				if files[i].TrackPath != "" && !filepath.IsAbs(files[i].TrackPath) {
					files[i].TrackPath = filepath.ToSlash(stemTrackAbsPath(libCopy.DriveRoot, files[i].TrackPath))
				}
			}
		}
		all = append(all, files...)
	}
	slices.SortFunc(all, func(a, b stems.StemFileInfo) int {
		if a.MTimeUnix != b.MTimeUnix {
			if a.MTimeUnix > b.MTimeUnix {
				return -1
			}
			return 1
		}
		if c := strings.Compare(a.Drive, b.Drive); c != 0 {
			return c
		}
		if c := strings.Compare(a.LibraryRoot, b.LibraryRoot); c != 0 {
			return c
		}
		return strings.Compare(a.Filename, b.Filename)
	})
	return all
}

// resolveSafeStemFile validates that (driveName, filename) strictly identifies
// an existing regular .stems file directly inside a non-symlink <libRoot>/Stems/
// with zero path traversal or symlink escapes.
func (s *Server) resolveSafeStemFile(libs []stemsLibrary, driveName, libraryRoot, filename string) (stemsLibrary, string, os.FileInfo, int, error) {
	if !stems.IsSafeStemFilename(filename) {
		return stemsLibrary{}, "", nil, http.StatusBadRequest, errors.New("invalid stem filename")
	}
	driveName = strings.TrimSpace(driveName)
	if driveName == "" || strings.ContainsAny(driveName, `/\`) || driveName == "." || driveName == ".." {
		return stemsLibrary{}, "", nil, http.StatusBadRequest, errors.New("invalid drive name")
	}
	wantLib := strings.TrimSpace(libraryRoot)
	if wantLib != "" {
		wantLib = filepath.Clean(wantLib)
	}
	var matched []stemsLibrary
	for _, lib := range libs {
		if lib.DriveName != driveName {
			continue
		}
		if wantLib != "" && filepath.Clean(lib.LibRoot) != wantLib {
			continue
		}
		matched = append(matched, lib)
	}
	if len(matched) == 0 {
		return stemsLibrary{}, "", nil, http.StatusNotFound, errors.New("drive not found")
	}
	type hit struct {
		lib  stemsLibrary
		full string
		fi   os.FileInfo
	}
	var hits []hit
	for _, lib := range matched {
		stemsDir := filepath.Join(lib.LibRoot, "Stems")
		if err := stems.VerifyStemsDir(lib.LibRoot, stemsDir); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return stemsLibrary{}, "", nil, http.StatusBadRequest, err
		}
		fullPath := filepath.Join(stemsDir, filename)
		fi, err := os.Lstat(fullPath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return stemsLibrary{}, "", nil, http.StatusInternalServerError, err
		}
		if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
			return stemsLibrary{}, "", nil, http.StatusBadRequest, errors.New("stem target must be a regular file")
		}
		evalDir, err := filepath.EvalSymlinks(stemsDir)
		if err != nil {
			return stemsLibrary{}, "", nil, http.StatusBadRequest, errors.New("stems directory unavailable")
		}
		evalParent, err := filepath.EvalSymlinks(filepath.Dir(fullPath))
		if err != nil || evalParent != evalDir {
			return stemsLibrary{}, "", nil, http.StatusBadRequest, errors.New("path escapes stems directory")
		}
		if lib.ReadOnly {
			return stemsLibrary{}, "", nil, http.StatusConflict, errors.New("drive is mounted read-only")
		}
		hits = append(hits, hit{lib, fullPath, fi})
	}
	if len(hits) > 1 {
		return stemsLibrary{}, "", nil, http.StatusConflict, errors.New("ambiguous: the same stem file exists in several libraries on this drive; specify libraryRoot")
	}
	if len(hits) == 1 {
		return hits[0].lib, hits[0].full, hits[0].fi, http.StatusOK, nil
	}
	return stemsLibrary{}, "", nil, http.StatusNotFound, errors.New("stem file not found")
}

func (s *Server) removeStreamingStemEntry(driveRoot, trackPath string) {
	want := stemTrackAbsPath(driveRoot, trackPath)
	if want == "" || s.stemsFile() == "" {
		return
	}
	wantFI, wantErr := os.Stat(want)

	s.stemsMu.Lock()
	defer s.stemsMu.Unlock()
	all, err := s.readStemmed()
	if err != nil {
		return
	}
	changed := false
	for scope, list := range all {
		kept := slices.DeleteFunc(slices.Clone(list), func(e stemmedTrack) bool {
			if e.Path == "" {
				return false
			}
			if filepath.Clean(e.Path) == want {
				return true
			}
			if wantErr == nil {
				if fi, err := os.Stat(e.Path); err == nil && os.SameFile(fi, wantFI) {
					return true
				}
			}
			return false
		})
		if len(kept) != len(list) {
			all[scope] = kept
			changed = true
		}
	}
	if changed {
		_ = saveState(s.stemsFile(), stripStemsAuth(all))
	}
}

func rejectCrossOrigin(w http.ResponseWriter, r *http.Request) bool {
	if strings.TrimSpace(r.Header.Get("Origin")) != "" {
		fail(w, http.StatusForbidden, errors.New("cross-origin request forbidden"))
		return true
	}
	return false
}

func (s *Server) stemsFilesGet(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	driveFilter := strings.TrimSpace(q.Get("drive"))
	engineFilter := strings.ToLower(strings.TrimSpace(q.Get("engine")))
	searchFilter := strings.ToLower(strings.TrimSpace(q.Get("q")))

	all, libs := s.scanAllStemFiles(r.Context(), true)

	driveNames := make([]string, 0, len(libs))
	seenDrive := map[string]bool{}
	for _, lib := range libs {
		if !seenDrive[lib.DriveName] {
			seenDrive[lib.DriveName] = true
			driveNames = append(driveNames, lib.DriveName)
		}
	}
	engineSet := map[string]bool{}
	for _, f := range all {
		engineSet[f.Engine] = true
	}
	engines := make([]string, 0, len(engineSet))
	for eng := range engineSet {
		engines = append(engines, eng)
	}
	slices.Sort(engines)

	filtered := make([]stems.StemFileInfo, 0, len(all))
	var totalBytes int64
	for _, f := range all {
		if driveFilter != "" && f.Drive != driveFilter {
			continue
		}
		if engineFilter != "" && strings.ToLower(f.Engine) != engineFilter {
			continue
		}
		if searchFilter != "" {
			hay := strings.ToLower(f.Title + " " + f.Artist + " " + f.Album + " " + f.TrackPath + " " + f.Filename + " " + f.EngineLabel)
			if !strings.Contains(hay, searchFilter) {
				continue
			}
		}
		filtered = append(filtered, f)
		totalBytes += f.SizeBytes
	}

	s.uiMu.Lock()
	ui := s.loadUI()
	s.uiMu.Unlock()

	respond(w, map[string]any{
		"files":            filtered,
		"drives":           driveNames,
		"engines":          engines,
		"currentTarget":    ui.StemsTarget,
		"stemsClickAction": ui.StemsClickAction,
		"totalBytes":       totalBytes,
		"mapFilename":      "Engine Library/" + stems.MapFilename,
		"pendingCommands":  len(s.listStemsCommands()),
	})
}

// parseStemsDeleteRequest enforces an explicit JSON body on destructive routes;
// bare query-string selectors (e.g. DELETE /api/stems/files?drive=USB) are rejected.
func (s *Server) parseStemsDeleteRequest(r *http.Request) (stemsDeleteRequest, error) {
	var req stemsDeleteRequest
	if r.Body == nil {
		return req, errors.New("JSON request body is required")
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return req, err
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return req, errors.New("JSON request body is required")
	}
	if err := json.Unmarshal(b, &req); err != nil {
		return req, err
	}
	req.Drive = strings.TrimSpace(req.Drive)
	req.Filename = strings.TrimSpace(req.Filename)
	req.LibraryRoot = strings.TrimSpace(req.LibraryRoot)
	req.Engine = strings.TrimSpace(req.Engine)
	if req.Filename == "" && len(req.Items) == 0 {
		if !req.All || (req.Engine == "" && req.Drive == "") {
			return req, errors.New("specify filename, items, or explicit all:true with engine/drive")
		}
	}
	return req, nil
}

type plannedStemMutation struct {
	target   stemsFileTarget
	lib      stemsLibrary
	fullPath string
	fi       os.FileInfo
	info     stems.StemFileInfo
}

func (s *Server) executeStemsMutation(ctx context.Context, req stemsDeleteRequest, recalculate, enqueue bool) (int, map[string]any, string, error) {
	singleMode := req.Filename != "" && len(req.Items) == 0 && req.Engine == "" && !req.All
	var targets []stemsFileTarget

	if req.Filename != "" {
		if req.Drive == "" {
			return http.StatusBadRequest, nil, "", errors.New("drive is required when filename is specified")
		}
		targets = append(targets, stemsFileTarget{
			Drive:       req.Drive,
			Filename:    req.Filename,
			LibraryRoot: req.LibraryRoot,
			LibraryUUID: req.LibraryUUID,
			MTimeUnix:   req.MTimeUnix,
			SizeBytes:   req.SizeBytes,
		})
	}
	targets = append(targets, req.Items...)

	// Mutations and unlink recovery run one at a time, so a poll cannot resume a
	// command this request has just staged.
	s.stemsMgr.opMu.Lock()
	defer s.stemsMgr.opMu.Unlock()

	// Cache stemsLibraries() ONCE per HTTP request (P2-8).
	libs := s.stemsLibraries()
	allFiles := s.scanAllStemFilesWithLibs(ctx, libs, false)
	byFullKey := make(map[string]stems.StemFileInfo, len(allFiles))
	for _, f := range allFiles {
		byFullKey[f.Drive+"\x00"+filepath.Clean(f.LibraryRoot)+"\x00"+f.Filename] = f
	}

	if len(targets) == 0 {
		if !req.All || (req.Engine == "" && req.Drive == "") {
			return http.StatusBadRequest, nil, "", errors.New("specify filename, items, or explicit all:true with engine/drive")
		}
		wantEngine := ""
		if req.Engine != "" {
			wantEngine = stems.NormalizeEngine(req.Engine)
		}
		for _, f := range allFiles {
			if req.Drive != "" && f.Drive != req.Drive {
				continue
			}
			if wantEngine != "" && f.Engine != wantEngine {
				continue
			}
			targets = append(targets, stemsFileTarget{
				Drive:       f.Drive,
				Filename:    f.Filename,
				LibraryRoot: f.LibraryRoot,
			})
		}
	}

	// Deduplicate targets including libraryRoot so multiple libraries under one drive never collide.
	seen := map[string]bool{}
	deduped := make([]stemsFileTarget, 0, len(targets))
	for _, t := range targets {
		libKey := ""
		if t.LibraryRoot != "" {
			libKey = filepath.Clean(t.LibraryRoot)
		}
		key := t.Drive + "\x00" + libKey + "\x00" + t.Filename
		if seen[key] {
			continue
		}
		seen[key] = true
		deduped = append(deduped, t)
	}

	s.uiMu.Lock()
	targetEngine := s.loadUI().StemsTarget
	s.uiMu.Unlock()

	safety := s.captureDeckSafety(true)
	deleted := []stemsDeletedItem{}
	queued := []stemsDeletedItem{}
	skipped := []stemsSkippedItem{}
	errList := []string{}
	commands := []stemsDeckCommand{}
	touchedLibs := map[string]stemsLibrary{}
	var freedBytes int64

	// Phase 1: Validate every target (path containment, identity, safety guard)
	// BEFORE anything is queued or deleted.
	planned := make([]plannedStemMutation, 0, len(deduped))
	for _, t := range deduped {
		lib, fullPath, fi, code, err := s.resolveSafeStemFile(libs, t.Drive, t.LibraryRoot, t.Filename)
		if err != nil {
			if singleMode {
				return code, nil, "", err
			}
			errList = append(errList, fmt.Sprintf("%s/%s: %v", t.Drive, t.Filename, err))
			continue
		}
		// Exact match only: drive identity + this library + this filename. No
		// fallback to "the first copy on any drive".
		info, ok := byFullKey[t.Drive+"\x00"+filepath.Clean(lib.LibRoot)+"\x00"+t.Filename]
		if !ok {
			info = stems.StemFileInfo{
				Drive:       lib.DriveName,
				DriveKind:   lib.DriveKind,
				LibraryRoot: lib.LibRoot,
				Filename:    t.Filename,
				SizeBytes:   fi.Size(),
			}
		}
		skip := func(reason, code string) bool {
			if singleMode {
				return true
			}
			skipped = append(skipped, stemsSkippedItem{Drive: t.Drive, Filename: t.Filename, Reason: reason, Code: code})
			return false
		}
		// Evidence the console saw must still be true: same library, same file.
		if t.LibraryUUID != "" && !strings.EqualFold(strings.TrimSpace(t.LibraryUUID), info.LibraryUUID) ||
			t.MTimeUnix != 0 && t.MTimeUnix != fi.ModTime().UTC().Unix() ||
			t.SizeBytes != 0 && t.SizeBytes != fi.Size() {
			if skip("the drive or the stem file changed since the list was loaded", "changed") {
				return http.StatusConflict, nil, "changed", errors.New("the drive or the stem file changed since the list was loaded; refresh the list")
			}
			continue
		}
		if enqueue && s.stemsCommandPending(lib.DriveName, lib.LibRoot, t.Filename) {
			if skip("a command for this stem is already queued", "queued") {
				return http.StatusConflict, nil, "queued", errors.New("a command for this stem is already queued")
			}
			continue
		}
		// A recalculation needs one renderable target in this very library. An
		// unresolved stem would be deleted and could never be re-rendered.
		if enqueue && recalculate && (!info.Renderable || info.TrackID <= 0 || info.LibraryUUID == "") {
			if skip("the stem is not linked to a track in its library; it cannot be recalculated", "unresolved") {
				return http.StatusUnprocessableEntity, nil, "unresolved", errors.New("the stem is not linked to a track in its library; it cannot be recalculated")
			}
			continue
		}
		inUse, playing, reason, reasonCode := safety.checkSafety(fullPath, lib.DriveRoot, info)
		if inUse || playing {
			if reason == "" {
				reason = "stem file is currently in use"
			}
			if singleMode {
				return http.StatusConflict, nil, reasonCode, errors.New(reason)
			}
			skipped = append(skipped, stemsSkippedItem{
				Drive:    t.Drive,
				Filename: t.Filename,
				Reason:   reason,
				Code:     reasonCode,
			})
			continue
		}
		planned = append(planned, plannedStemMutation{
			target:   t,
			lib:      lib,
			fullPath: fullPath,
			fi:       fi,
			info:     info,
		})
	}

	if enqueue {
		// Phase 2: write-ahead. The whole batch is reserved against the cap (delete
		// hints count too) and persisted durably BEFORE any file is touched; a
		// refusal here has no side effect.
		action := "delete"
		if recalculate {
			action = "recalculate"
		}
		batch := make([]stemsDeckCommand, 0, len(planned))
		for _, p := range planned {
			batch = append(batch, stemsDeckCommand{
				Action:             action,
				Drive:              p.lib.DriveName,
				Filename:           p.target.Filename,
				LibraryRoot:        p.lib.LibRoot,
				TrackID:            p.info.TrackID,
				OriginTrackID:      p.info.OriginTrackID,
				OriginDatabaseUUID: p.info.OriginDatabaseUUID,
				DatabaseUUID:       p.info.LibraryUUID,
				TrackPath:          p.info.TrackPath,
				Title:              p.info.Title,
				Artist:             p.info.Artist,
				TargetEngine:       targetEngine,
				FileSize:           p.fi.Size(),
				FileMTimeNs:        p.fi.ModTime().UnixNano(),
			})
		}
		staged, err := s.stageStemsCommands(batch)
		if err != nil {
			if isStemsCapacityError(err) {
				return http.StatusConflict, nil, "capacity", err
			}
			return http.StatusInternalServerError, nil, "persist", err
		}
		// Phase 3: a recalculation only waits for the deck to verify its mapping;
		// the original stays until then. A delete unlinks now, from the persisted
		// intent, with every precondition re-read right before the unlink.
		for i, p := range planned {
			cmd := staged[i]
			if recalculate {
				commands = append(commands, cmd)
				queued = append(queued, stemsDeletedItem{Drive: p.target.Drive, Filename: p.target.Filename, SizeBytes: p.fi.Size()})
				continue
			}
			res, lib, why, uerr := s.unlinkStemsCommandFile(ctx, libs, cmd)
			if res == stemUnlinkDone {
				committed, cerr := s.commitStemsCommand(cmd.ID)
				stemsCrashPoint("after-commit")
				if cerr != nil {
					// The file is gone and the persisted verified record resumes to
					// ready after a restart; the deck is told as soon as it is ready.
					errList = append(errList, fmt.Sprintf("%s/%s: queue commit: %v", p.target.Drive, p.target.Filename, cerr))
				}
				commands = append(commands, committed)
				freedBytes += p.fi.Size()
				deleted = append(deleted, stemsDeletedItem{Drive: p.target.Drive, Filename: p.target.Filename, SizeBytes: p.fi.Size()})
				touchedLibs[lib.LibRoot] = lib
				if lib.Internal && p.info.TrackPath != "" {
					s.removeStreamingStemEntry(p.lib.DriveRoot, p.info.TrackPath)
				}
				continue
			}
			// The file was not unlinked: take the intent back so nothing stays queued.
			if rerr := s.rollbackStemsCommand(cmd.ID); rerr != nil {
				errList = append(errList, fmt.Sprintf("%s/%s: queue rollback: %v", p.target.Drive, p.target.Filename, rerr))
			}
			if uerr != nil {
				if singleMode {
					return http.StatusInternalServerError, nil, "", uerr
				}
				errList = append(errList, fmt.Sprintf("%s/%s: %v", p.target.Drive, p.target.Filename, uerr))
				continue
			}
			if singleMode {
				return http.StatusConflict, nil, "in-use", errors.New(cmp.Or(why, "stem file could not be removed"))
			}
			skipped = append(skipped, stemsSkippedItem{Drive: p.target.Drive, Filename: p.target.Filename, Reason: cmp.Or(why, "stem file could not be removed"), Code: "in-use"})
		}
	} else {
		// Deck-driven delete: the deck already drives the follow-up, so no command is
		// queued. Revalidate each file against a fresh guard right before the unlink.
		for _, p := range planned {
			if reason, code, ok := s.revalidateStemFile(p); !ok {
				if singleMode {
					return http.StatusConflict, nil, code, errors.New(reason)
				}
				skipped = append(skipped, stemsSkippedItem{Drive: p.target.Drive, Filename: p.target.Filename, Reason: reason, Code: code})
				continue
			}
			if err := os.Remove(p.fullPath); err != nil {
				if singleMode {
					return http.StatusInternalServerError, nil, "", err
				}
				errList = append(errList, fmt.Sprintf("%s/%s: %v", p.target.Drive, p.target.Filename, err))
				continue
			}
			freedBytes += p.fi.Size()
			deleted = append(deleted, stemsDeletedItem{Drive: p.target.Drive, Filename: p.target.Filename, SizeBytes: p.fi.Size()})
			touchedLibs[p.lib.LibRoot] = p.lib
			if !recalculate && p.lib.Internal && p.info.TrackPath != "" {
				s.removeStreamingStemEntry(p.lib.DriveRoot, p.info.TrackPath)
			}
		}
	}

	// Refresh enginex-stems-index.json and enginex-stems-map.txt on every modified drive.
	s.refreshStemsLibs(ctx, touchedLibs)

	resp := map[string]any{
		"deleted":      deleted,
		"skippedInUse": skipped,
		"errors":       errList,
		"freedBytes":   freedBytes,
		"commands":     commands,
	}
	if recalculate {
		// Queued recalculations have not touched their files yet; a deck-driven one
		// (enqueue=false) has deleted its file and reports it as recalculated.
		if enqueue {
			resp["recalculated"] = queued
		} else {
			resp["recalculated"] = deleted
		}
		resp["queued"] = queued
		resp["targetEngine"] = targetEngine
	}
	return http.StatusOK, resp, "", nil
}

// revalidateStemFile re-reads the guard state directly before an unlink: the file
// must still be the one planned, and a fresh playback/open-file snapshot must
// still allow it.
func (s *Server) revalidateStemFile(p plannedStemMutation) (reason, code string, ok bool) {
	fi, err := os.Lstat(p.fullPath)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() ||
		fi.Size() != p.fi.Size() || !fi.ModTime().Equal(p.fi.ModTime()) {
		return "the stem file changed while the request ran", "changed", false
	}
	snap := s.captureDeckSafety(false)
	inUse, playing, reason, code := snap.checkSafety(p.fullPath, p.lib.DriveRoot, p.info)
	if inUse || playing {
		if reason == "" {
			reason = "stem file is currently in use"
		}
		return reason, code, false
	}
	return "", "", true
}

func (s *Server) stemsFilesDelete(w http.ResponseWriter, r *http.Request) {
	req, err := s.parseStemsDeleteRequest(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	code, resp, _, err := s.executeStemsMutation(r.Context(), req, false, true)
	if err != nil {
		fail(w, code, err)
		return
	}
	respond(w, resp)
}

func (s *Server) stemsRecalculatePost(w http.ResponseWriter, r *http.Request) {
	req, err := s.parseStemsDeleteRequest(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	code, resp, _, err := s.executeStemsMutation(r.Context(), req, true, true)
	if err != nil {
		fail(w, code, err)
		return
	}
	respond(w, resp)
}

// stemsInfoGet answers on-deck QML queries for the provenance and safety status
// of a track's existing .stems file (GET /v1/enginex/stems/info).
func (s *Server) stemsInfoGet(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	wantPath := normalizeDeckComparePath(q.Get("path"))
	wantURI := strings.TrimSpace(q.Get("uri"))
	wantTrackID, _ := strconv.ParseInt(strings.TrimSpace(q.Get("trackId")), 10, 64)
	wantOriginID, _ := strconv.ParseInt(strings.TrimSpace(q.Get("originTrackId")), 10, 64)
	wantDBUUID := strings.ToLower(strings.TrimSpace(q.Get("dbUuid")))
	wantTitle := strings.TrimSpace(q.Get("title"))
	wantArtist := strings.TrimSpace(q.Get("artist"))

	// If this is a gateway streaming URI, resolve its imported local file path.
	if wantPath == "" && strings.HasPrefix(wantURI, "streaming://TIDAL/Track/") {
		gid := strings.TrimPrefix(wantURI, "streaming://TIDAL/Track/")
		if ref, ok := s.tidalLookupTrack(gid); ok {
			if p := s.stemmedPathAt(ref.track, ref.gen); p != "" {
				wantPath = normalizeDeckComparePath(p)
			}
		}
	} else if wantPath == "" && strings.HasPrefix(strings.ToLower(wantURI), "file://") {
		wantPath = normalizeDeckComparePath(wantURI)
	}

	s.uiMu.Lock()
	ui := s.loadUI()
	s.uiMu.Unlock()

	all, libs := s.scanAllStemFiles(r.Context(), false)
	driveRootByLib := make(map[string]string, len(libs))
	for _, lib := range libs {
		driveRootByLib[lib.LibRoot] = lib.DriveRoot
	}

	matched := findMatchingStemInfo(all, driveRootByLib, wantPath, wantTrackID, wantOriginID, wantDBUUID, wantTitle, wantArtist)
	if matched == nil {
		respond(w, map[string]any{
			"found":            false,
			"currentTarget":    ui.StemsTarget,
			"stemsClickAction": ui.StemsClickAction,
		})
		return
	}
	respond(w, map[string]any{
		"found":            true,
		"file":             matched,
		"currentTarget":    ui.StemsTarget,
		"stemsClickAction": ui.StemsClickAction,
	})
}

func (s *Server) tidalLookupTrack(gid string) (trackRef, bool) {
	if s.tidal == nil || gid == "" {
		return trackRef{}, false
	}
	id, err := strconv.ParseInt(gid, 10, 64)
	if err != nil || id <= 0 {
		return trackRef{}, false
	}
	s.tidal.mu.Lock()
	defer s.tidal.mu.Unlock()
	ref, ok := s.tidal.tracks[id]
	return ref, ok
}

// findMatchingStemInfo is the lenient lookup for the read-only info endpoint.
func findMatchingStemInfo(all []stems.StemFileInfo, driveRootByLib map[string]string, wantPath string, wantTrackID, wantOriginID int64, wantDBUUID, wantTitle, wantArtist string) *stems.StemFileInfo {
	hit, _ := matchStemInfo(all, driveRootByLib, wantPath, wantTrackID, wantOriginID, wantDBUUID, wantTitle, wantArtist, false)
	return hit
}

// matchStemInfo picks the one stem file that ALL supplied evidence agrees on:
// the ID pair (the deck's trackId and databaseUuid name a track in one library;
// an origin pair may be shared by copies on several drives) and the exact
// absolute track path. Several candidates is ambiguous: it returns nil with
// ambiguous=true instead of a guess. strict (destructive callers) uses no
// suffix, trackId-only or title fallbacks, and supplied evidence that matches
// nothing is a refusal.
func matchStemInfo(all []stems.StemFileInfo, driveRootByLib map[string]string, wantPath string, wantTrackID, wantOriginID int64, wantDBUUID, wantTitle, wantArtist string, strict bool) (*stems.StemFileInfo, bool) {
	absOf := func(f *stems.StemFileInfo) string {
		fp := normalizeDeckComparePath(f.TrackPath)
		if fp == "" {
			return ""
		}
		if dr := driveRootByLib[f.LibraryRoot]; dr != "" && !filepath.IsAbs(f.TrackPath) {
			return normalizeDeckComparePath(filepath.Join(dr, filepath.FromSlash(f.TrackPath)))
		}
		return fp
	}
	pick := func(set []int) (*stems.StemFileInfo, bool) {
		switch len(set) {
		case 0:
			return nil, false
		case 1:
			return &all[set[0]], false
		}
		return nil, true
	}
	var idSet, pathSet []int
	idEvidence := wantDBUUID != "" && (wantTrackID > 0 || wantOriginID > 0)
	if idEvidence {
		// 1. (trackId, databaseUuid) names a track of ONE library.
		if wantTrackID > 0 {
			for i := range all {
				if all[i].TrackID == wantTrackID && strings.EqualFold(all[i].LibraryUUID, wantDBUUID) {
					idSet = append(idSet, i)
				}
			}
		}
		// 2. Otherwise the origin pair, which copies on several drives can share.
		if len(idSet) == 0 {
			for i := range all {
				f := &all[i]
				if !strings.EqualFold(f.OriginDatabaseUUID, wantDBUUID) {
					continue
				}
				if (wantOriginID > 0 && f.OriginTrackID == wantOriginID) || (wantTrackID > 0 && (f.OriginTrackID == wantTrackID || f.TrackID == wantTrackID)) {
					idSet = append(idSet, i)
				}
			}
		}
	}
	if wantPath != "" {
		wantAbs := filepath.IsAbs(wantPath)
		for i := range all {
			if wantAbs && absOf(&all[i]) == wantPath {
				pathSet = append(pathSet, i)
			}
		}
		if len(pathSet) == 0 && !strict {
			for i := range all {
				f := &all[i]
				fp := normalizeDeckComparePath(f.TrackPath)
				if fp == "" {
					continue
				}
				if wantPath == fp ||
					strings.HasSuffix(wantPath, "/"+strings.TrimPrefix(fp, "/")) ||
					strings.HasSuffix(absOf(f), "/"+strings.TrimPrefix(wantPath, "/")) {
					pathSet = append(pathSet, i)
				}
			}
		}
	}
	switch {
	case idEvidence && wantPath != "":
		// Both were supplied: the candidate must satisfy both.
		var both []int
		for _, i := range idSet {
			if slices.Contains(pathSet, i) {
				both = append(both, i)
			}
		}
		if len(both) > 0 || strict {
			return pick(both)
		}
		if len(idSet) == 0 {
			return pick(pathSet) // the ID pair matched nothing: the path alone decides
		}
		return nil, false // the evidence conflicts
	case idEvidence && len(idSet) > 0:
		return pick(idSet)
	case wantPath != "":
		return pick(pathSet)
	}
	if strict {
		return nil, false
	}
	// Lenient fallbacks for the read-only info lookup.
	if wantTrackID > 0 {
		var set []int
		for i := range all {
			if all[i].TrackID == wantTrackID || all[i].OriginTrackID == wantTrackID {
				set = append(set, i)
			}
		}
		if len(set) == 1 {
			return &all[set[0]], false
		}
	}
	if wantTitle != "" {
		var set []int
		for i := range all {
			if strings.EqualFold(strings.TrimSpace(all[i].Title), wantTitle) &&
				(wantArtist == "" || strings.EqualFold(strings.TrimSpace(all[i].Artist), wantArtist)) {
				set = append(set, i)
			}
		}
		if len(set) == 1 {
			return &all[set[0]], false
		}
	}
	return nil, false
}

// stemsRenderEventPost handles on-deck QML render lifecycle notifications
// (POST /v1/enginex/stems/render-event) to keep provenance index and USB map
// updated immediately after renders and on-deck deletions.
func (s *Server) stemsRenderEventPost(w http.ResponseWriter, r *http.Request) {
	if rejectCrossOrigin(w, r) {
		return
	}
	var req stemsRenderEventRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	now := time.Now().UTC()
	switch strings.ToLower(strings.TrimSpace(req.Event)) {
	case "enqueue":
		if req.Identifier != "" {
			s.stemsMgr.mu.Lock()
			s.stemsMgr.inflight = append(s.stemsMgr.inflight, stemsInflightJob{
				Identifier: req.Identifier,
				Target:     strings.TrimSpace(req.Target),
				StartedAt:  now.Unix(),
			})
			if len(s.stemsMgr.inflight) > maxStemsInflight {
				s.stemsMgr.inflight = s.stemsMgr.inflight[len(s.stemsMgr.inflight)-maxStemsInflight:]
			}
			s.stemsMgr.mu.Unlock()
		}
		respond(w, map[string]any{"ok": true})

	case "complete":
		idents := req.Identifiers
		if req.Identifier != "" {
			idents = append(idents, req.Identifier)
		}
		s.stemsMgr.mu.Lock()
		inflight := slices.Clone(s.stemsMgr.inflight)
		if len(idents) == 0 {
			for _, job := range s.stemsMgr.inflight {
				idents = append(idents, job.Identifier)
			}
			s.stemsMgr.inflight = nil
		} else {
			drop := make(map[string]bool, len(idents))
			for _, id := range idents {
				drop[id] = true
			}
			s.stemsMgr.inflight = slices.DeleteFunc(s.stemsMgr.inflight, func(j stemsInflightJob) bool {
				return drop[j.Identifier]
			})
		}
		s.stemsMgr.mu.Unlock()

		s.uiMu.Lock()
		configuredTarget := cmp.Or(strings.TrimSpace(req.Target), s.loadUI().StemsTarget)
		s.uiMu.Unlock()

		receipts := stems.LoadRenderReceipts(s.stemsStateDir())
		libs := s.stemsLibraries()

		// Batch updates per library so N completed tracks trigger only 1 scan + 1 write per drive (P2-11).
		type libBatch struct {
			lib     stemsLibrary
			updates map[string]stems.RenderReceipt
		}
		batches := map[string]*libBatch{}
		for _, ident := range idents {
			ident = strings.TrimSpace(ident)
			if ident == "" {
				continue
			}
			libDir := filepath.Clean(filepath.Dir(ident))
			base := filepath.Base(ident)
			stemName := base
			if !strings.HasSuffix(strings.ToLower(stemName), ".stems") {
				stemName += ".stems"
			}
			if !stems.IsSafeStemFilename(stemName) {
				continue
			}
			var targetLib *stemsLibrary
			for i := range libs {
				if filepath.Clean(libs[i].LibRoot) == libDir {
					targetLib = &libs[i]
					break
				}
			}
			if targetLib == nil || targetLib.ReadOnly {
				continue
			}
			stemsDir := filepath.Join(targetLib.LibRoot, "Stems")
			if err := stems.VerifyStemsDir(targetLib.LibRoot, stemsDir); err != nil {
				continue
			}
			stemPath := filepath.Join(stemsDir, stemName)
			fi, err := os.Lstat(stemPath)
			if err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
				continue
			}
			jobTarget := configuredTarget
			var jobStart int64
			for i := len(inflight) - 1; i >= 0; i-- {
				if inflight[i].Identifier == ident {
					if inflight[i].Target != "" {
						jobTarget = inflight[i].Target
					}
					jobStart = inflight[i].StartedAt
					break
				}
			}
			rec := pickReceiptForCompletion(receipts, fi.ModTime().UTC().Unix(), jobStart, jobTarget)
			if rec != nil {
				b := batches[targetLib.LibRoot]
				if b == nil {
					b = &libBatch{lib: *targetLib, updates: map[string]stems.RenderReceipt{}}
					batches[targetLib.LibRoot] = b
				}
				b.updates[stemName] = *rec
			}
		}

		updated := 0
		for _, b := range batches {
			_, err := stems.RecordProvenanceBatch(r.Context(), stems.ScanOptions{
				LibraryRoot: b.lib.LibRoot,
				DriveName:   b.lib.DriveName,
				DriveKind:   b.lib.DriveKind,
				DriveRoot:   b.lib.DriveRoot,
				Receipts:    receipts,
				Now:         now,
			}, b.updates)
			if err == nil {
				updated += len(b.updates)
			}
		}
		if updated == 0 {
			s.scanAllStemFilesWithLibs(r.Context(), libs, true)
		}
		respond(w, map[string]any{"ok": true, "updated": updated})

	case "removed":
		s.scanAllStemFiles(r.Context(), true)
		respond(w, map[string]any{"ok": true})

	default:
		fail(w, http.StatusBadRequest, errors.New("unknown render event"))
	}
}

func pickReceiptForCompletion(receipts []stems.RenderReceipt, mtimeUnix, startedAt int64, target string) *stems.RenderReceipt {
	// Look for the newest untagged stemsproc receipt matching this render's 120s window.
	for i := len(receipts) - 1; i >= 0; i-- {
		r := receipts[i]
		if r.Identifier != "" {
			continue
		}
		if r.CompletedAt > 0 {
			lo := r.StartedAt
			if lo == 0 || lo > r.CompletedAt {
				lo = r.CompletedAt - 120
			}
			if mtimeUnix >= lo-2 && mtimeUnix <= r.CompletedAt+120 {
				cp := r
				return &cp
			}
		}
	}
	if strings.EqualFold(strings.TrimSpace(target), "official") {
		return &stems.RenderReceipt{
			Engine:      stems.EngineOfficial,
			Backend:     stems.EngineOfficial,
			Model:       "official",
			Target:      "official",
			Host:        "deck",
			StartedAt:   startedAt,
			CompletedAt: mtimeUnix,
		}
	}
	return nil
}

// stemsDeckDeletePost deletes a stem file requested by on-deck QML (e.g.
// streamed tracks in internal Engine Library or fallback cleanup when
// Engine's removeStemsFromDrive cannot target an internal track while a
// streaming collection is active). Enforces identical path & playback guards
// and NEVER enqueues a deck command back to the deck (P1-3).
func (s *Server) stemsDeckDeletePost(w http.ResponseWriter, r *http.Request) {
	if rejectCrossOrigin(w, r) {
		return
	}
	var req stemsDeckDeleteRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	drive := strings.TrimSpace(req.Drive)
	filename := strings.TrimSpace(req.Filename)
	libRoot := strings.TrimSpace(req.LibraryRoot)
	var internalTrackID int64

	if drive == "" || filename == "" {
		wantPath := normalizeDeckComparePath(req.Path)
		if wantPath == "" && strings.HasPrefix(req.URI, "streaming://TIDAL/Track/") {
			gid := strings.TrimPrefix(req.URI, "streaming://TIDAL/Track/")
			if ref, ok := s.tidalLookupTrack(gid); ok {
				if p := s.stemmedPathAt(ref.track, ref.gen); p != "" {
					wantPath = normalizeDeckComparePath(p)
				}
			}
		} else if wantPath == "" && strings.HasPrefix(strings.ToLower(req.URI), "file://") {
			wantPath = normalizeDeckComparePath(req.URI)
		}
		all, libs := s.scanAllStemFiles(r.Context(), false)
		driveRootByLib := make(map[string]string, len(libs))
		for _, lib := range libs {
			driveRootByLib[lib.LibRoot] = lib.DriveRoot
		}
		hit, ambiguous := matchStemInfo(all, driveRootByLib, wantPath, req.TrackID, req.OriginTrackID, strings.ToLower(strings.TrimSpace(req.OriginDatabaseUUID)), "", "", true)
		if ambiguous {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "ambiguous: the same track has stem files on several drives", "reason": "ambiguous"})
			return
		}
		if hit == nil {
			respond(w, map[string]any{"ok": true, "deleted": false, "internalTrackId": 0})
			return
		}
		drive = hit.Drive
		filename = hit.Filename
		libRoot = hit.LibraryRoot
		internalTrackID = hit.TrackID
	}

	// Pass enqueue=false: deck-initiated delete/recalculate is already driven by QML.
	code, resp, reasonCode, err := s.executeStemsMutation(r.Context(), stemsDeleteRequest{
		Drive:       drive,
		Filename:    filename,
		LibraryRoot: libRoot,
	}, req.Recalculate, false)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error":  err.Error(),
			"reason": reasonCode,
		})
		return
	}
	resp["ok"] = true
	resp["internalTrackId"] = internalTrackID
	respond(w, resp)
}

func (s *Server) stemsCommandsGet(w http.ResponseWriter, r *http.Request) {
	// Every poll also finishes unlinks a restart or a busy deck left pending.
	s.resumeStemsUnlinks(r.Context())
	respond(w, map[string]any{"commands": s.listStemsCommands()})
}

func (s *Server) stemsCommandsAckPost(w http.ResponseWriter, r *http.Request) {
	if rejectCrossOrigin(w, r) {
		return
	}
	var body struct {
		ID  string   `json:"id"`
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	if body.ID != "" {
		body.IDs = append(body.IDs, body.ID)
	}
	// The answer is success only after the removal is on disk.
	acked, err := s.ackStemsCommandsErr(body.IDs)
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	respond(w, map[string]any{"ok": true, "acked": acked})
}

// stemsCommandsVerifyPost takes the deck's answer for a recalculation that waits
// for its mapping (POST /v1/enginex/stems/commands/verify). ok:true carries the
// Engine universal ID the deck checked against (databaseUuid, trackId); ok:false
// drops the command and the original stem stays.
func (s *Server) stemsCommandsVerifyPost(w http.ResponseWriter, r *http.Request) {
	if rejectCrossOrigin(w, r) {
		return
	}
	var body struct {
		ID          string `json:"id"`
		OK          bool   `json:"ok"`
		UniversalID string `json:"universalId"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	dropped, err := s.verifyStemsCommand(strings.TrimSpace(body.ID), body.OK, body.UniversalID)
	if err != nil {
		code := http.StatusInternalServerError
		switch {
		case errors.Is(err, errStemsCmdBadID):
			code = http.StatusBadRequest
		case errors.Is(err, errStemsCmdNotFound), errors.Is(err, errStemsCmdPhase):
			code = http.StatusConflict
		}
		fail(w, code, err)
		return
	}
	if !dropped {
		// The mapping is verified: unlink now when the guards allow it, otherwise
		// the next poll resumes it.
		s.resumeStemsUnlinks(r.Context())
	}
	respond(w, map[string]any{"ok": true, "dropped": dropped})
}
