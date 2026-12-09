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

// stemOpenElsewhere checks whether another process (Engine) holds an open FD
// to a .stems file. Overridden in tests for deterministic active-playback checks.
var stemOpenElsewhere = enginedb.OpenElsewhere

const (
	maxStemsInflight = 64
	maxStemsCommands = 64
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
	TrackPath          string `json:"trackPath,omitempty"`
	Title              string `json:"title,omitempty"`
	Artist             string `json:"artist,omitempty"`
	TargetEngine       string `json:"targetEngine,omitempty"`
	QueuedAt           int64  `json:"queuedAt"`
}

type stemsManagerState struct {
	mu       sync.Mutex
	seq      int64
	inflight []stemsInflightJob
	commands []stemsDeckCommand
}

type stemsFileTarget struct {
	Drive    string `json:"drive"`
	Filename string `json:"filename"`
}

type stemsDeleteRequest struct {
	Drive    string            `json:"drive"`
	Filename string            `json:"filename"`
	Engine   string            `json:"engine"`
	Items    []stemsFileTarget `json:"items"`
}

type stemsSkippedItem struct {
	Drive    string `json:"drive"`
	Filename string `json:"filename"`
	Reason   string `json:"reason"`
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
			out[clean] = stems.TrackMeta{
				Title:     e.Track.Title,
				Artist:    e.Track.Artist,
				Album:     e.Track.Album,
				TrackPath: filepath.ToSlash(clean),
			}
		}
	}
	return out
}

// isTrackPlayingOnDeck reports whether any local deck currently playing or
// loading matches the stem's track path or title/artist.
func (s *Server) isTrackPlayingOnDeck(driveRoot string, info stems.StemFileInfo) bool {
	if s.shadow == nil {
		return false
	}
	now := time.Now()
	s.shadow.mu.Lock()
	var decks []deckState
	if !s.shadow.ownAt.IsZero() && now.Sub(s.shadow.ownAt) < 15*time.Second {
		decks = append(decks, s.shadow.own...)
	}
	if !s.shadow.clockAt.IsZero() && now.Sub(s.shadow.clockAt) < 15*time.Second {
		decks = append(decks, s.shadow.clockDecks...)
	}
	s.shadow.mu.Unlock()

	normTrack := normalizeDeckComparePath(info.TrackPath)
	var absTrack string
	if info.TrackPath != "" && driveRoot != "" && !filepath.IsAbs(info.TrackPath) {
		absTrack = normalizeDeckComparePath(filepath.Join(driveRoot, filepath.FromSlash(info.TrackPath)))
	}

	for _, d := range decks {
		if !d.Playing && !d.SongLoading {
			continue
		}
		dPath := normalizeDeckComparePath(d.Path)
		if dPath != "" {
			if absTrack != "" && dPath == absTrack {
				return true
			}
			if normTrack != "" && (dPath == normTrack || strings.HasSuffix(dPath, "/"+strings.TrimPrefix(normTrack, "/"))) {
				return true
			}
		}
		if info.Title != "" && d.Title != "" && strings.EqualFold(strings.TrimSpace(d.Title), strings.TrimSpace(info.Title)) {
			if info.Artist == "" || d.Artist == "" || strings.EqualFold(strings.TrimSpace(d.Artist), strings.TrimSpace(info.Artist)) {
				return true
			}
		}
	}
	return false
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

func (s *Server) checkStemFileSafety(fullPath, driveRoot string, info stems.StemFileInfo) (inUse, playing bool) {
	if stemOpenElsewhere(fullPath) != 0 {
		inUse = true
	}
	if s.isTrackPlayingOnDeck(driveRoot, info) {
		playing = true
		inUse = true
	}
	return inUse, playing
}

func (s *Server) scanAllStemFiles(ctx context.Context, writeMap bool) ([]stems.StemFileInfo, []stemsLibrary) {
	libs := s.stemsLibraries()
	receipts := stems.LoadRenderReceipts(s.stemsStateDir())
	fallbackMeta := s.streamingStemFallbackMap()
	now := time.Now().UTC()

	var all []stems.StemFileInfo
	for _, lib := range libs {
		files, err := stems.ScanLibrary(ctx, stems.ScanOptions{
			LibraryRoot: lib.LibRoot,
			DriveName:   lib.DriveName,
			DriveKind:   lib.DriveKind,
			DriveRoot:   lib.DriveRoot,
			Receipts:    receipts,
			WriteMap:    writeMap && !lib.ReadOnly,
			Now:         now,
			CheckInUse: func(fullPath string, info stems.StemFileInfo) (bool, bool) {
				return s.checkStemFileSafety(fullPath, lib.DriveRoot, info)
			},
			FallbackTrackMeta: func(info stems.StemFileInfo) (stems.TrackMeta, bool) {
				if !lib.Internal || info.TrackPath == "" {
					return stems.TrackMeta{}, false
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
		return strings.Compare(a.Filename, b.Filename)
	})
	return all, libs
}

// resolveSafeStemFile validates that (driveName, filename) strictly identifies
// an existing regular .stems file directly inside <libRoot>/Stems/ with zero
// path traversal or symlink escapes.
func (s *Server) resolveSafeStemFile(driveName, filename string) (stemsLibrary, string, os.FileInfo, int, error) {
	if !stems.IsSafeStemFilename(filename) {
		return stemsLibrary{}, "", nil, http.StatusBadRequest, errors.New("invalid stem filename")
	}
	driveName = strings.TrimSpace(driveName)
	if driveName == "" || strings.ContainsAny(driveName, `/\`) || driveName == "." || driveName == ".." {
		return stemsLibrary{}, "", nil, http.StatusBadRequest, errors.New("invalid drive name")
	}
	libs := s.stemsLibraries()
	var matched []stemsLibrary
	for _, lib := range libs {
		if lib.DriveName == driveName {
			matched = append(matched, lib)
		}
	}
	if len(matched) == 0 {
		return stemsLibrary{}, "", nil, http.StatusNotFound, errors.New("drive not found")
	}
	for _, lib := range matched {
		stemsDir := filepath.Join(lib.LibRoot, "Stems")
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
		return lib, fullPath, fi, http.StatusOK, nil
	}
	return stemsLibrary{}, "", nil, http.StatusNotFound, errors.New("stem file not found")
}

func (s *Server) removeStreamingStemEntry(trackPath string) {
	trackPath = strings.TrimSpace(trackPath)
	if trackPath == "" || s.stemsFile() == "" {
		return
	}
	want := filepath.Clean(trackPath)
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

func (s *Server) enqueueStemsCommand(cmd stemsDeckCommand) stemsDeckCommand {
	s.stemsMgr.mu.Lock()
	defer s.stemsMgr.mu.Unlock()
	s.stemsMgr.seq++
	cmd.ID = fmt.Sprintf("stem-cmd-%d-%d", time.Now().UTC().UnixMilli(), s.stemsMgr.seq)
	cmd.QueuedAt = time.Now().UTC().Unix()
	s.stemsMgr.commands = append(s.stemsMgr.commands, cmd)
	if len(s.stemsMgr.commands) > maxStemsCommands {
		s.stemsMgr.commands = s.stemsMgr.commands[len(s.stemsMgr.commands)-maxStemsCommands:]
	}
	return cmd
}

func (s *Server) listStemsCommands() []stemsDeckCommand {
	s.stemsMgr.mu.Lock()
	defer s.stemsMgr.mu.Unlock()
	return slices.Clone(s.stemsMgr.commands)
}

func (s *Server) ackStemsCommands(ids []string) int {
	if len(ids) == 0 {
		return 0
	}
	drop := make(map[string]bool, len(ids))
	for _, id := range ids {
		drop[id] = true
	}
	s.stemsMgr.mu.Lock()
	defer s.stemsMgr.mu.Unlock()
	before := len(s.stemsMgr.commands)
	s.stemsMgr.commands = slices.DeleteFunc(s.stemsMgr.commands, func(c stemsDeckCommand) bool {
		return drop[c.ID]
	})
	return before - len(s.stemsMgr.commands)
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

func (s *Server) parseStemsDeleteRequest(r *http.Request) (stemsDeleteRequest, error) {
	var req stemsDeleteRequest
	if r.Body != nil {
		b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			return req, err
		}
		if len(strings.TrimSpace(string(b))) > 0 {
			if err := json.Unmarshal(b, &req); err != nil {
				return req, err
			}
		}
	}
	q := r.URL.Query()
	if req.Drive == "" {
		req.Drive = strings.TrimSpace(q.Get("drive"))
	}
	if req.Filename == "" {
		req.Filename = strings.TrimSpace(q.Get("filename"))
	}
	if req.Engine == "" {
		req.Engine = strings.TrimSpace(q.Get("engine"))
	}
	return req, nil
}

func (s *Server) executeStemsMutation(ctx context.Context, req stemsDeleteRequest, recalculate bool) (int, map[string]any, error) {
	singleMode := req.Filename != "" && len(req.Items) == 0 && req.Engine == ""
	var targets []stemsFileTarget

	if req.Filename != "" {
		if req.Drive == "" {
			return http.StatusBadRequest, nil, errors.New("drive is required when filename is specified")
		}
		targets = append(targets, stemsFileTarget{Drive: req.Drive, Filename: req.Filename})
	}
	targets = append(targets, req.Items...)

	// Scan current metadata once for title/artist/trackPath lookup & bulk filtering.
	allFiles, _ := s.scanAllStemFiles(ctx, false)
	byKey := make(map[string]stems.StemFileInfo, len(allFiles))
	for _, f := range allFiles {
		byKey[f.Drive+"\x00"+f.Filename] = f
	}

	if len(targets) == 0 {
		// Bulk selection by engine and/or drive. Require at least one explicit selector.
		if req.Engine == "" && req.Drive == "" {
			return http.StatusBadRequest, nil, errors.New("specify filename, items, engine, or drive")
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
			targets = append(targets, stemsFileTarget{Drive: f.Drive, Filename: f.Filename})
		}
	}

	// Deduplicate targets cleanly while preserving order.
	seen := map[string]bool{}
	deduped := make([]stemsFileTarget, 0, len(targets))
	for _, t := range targets {
		key := t.Drive + "\x00" + t.Filename
		if seen[key] {
			continue
		}
		seen[key] = true
		deduped = append(deduped, t)
	}

	s.uiMu.Lock()
	targetEngine := s.loadUI().StemsTarget
	s.uiMu.Unlock()

	deleted := []stemsDeletedItem{}
	skipped := []stemsSkippedItem{}
	errList := []string{}
	commands := []stemsDeckCommand{}
	touchedLibs := map[string]stemsLibrary{}
	var freedBytes int64

	for _, t := range deduped {
		lib, fullPath, fi, code, err := s.resolveSafeStemFile(t.Drive, t.Filename)
		if err != nil {
			if singleMode {
				return code, nil, err
			}
			errList = append(errList, fmt.Sprintf("%s/%s: %v", t.Drive, t.Filename, err))
			continue
		}
		info := byKey[t.Drive+"\x00"+t.Filename]
		if info.Filename == "" {
			info = stems.StemFileInfo{
				Drive:       lib.DriveName,
				DriveKind:   lib.DriveKind,
				LibraryRoot: lib.LibRoot,
				Filename:    t.Filename,
				SizeBytes:   fi.Size(),
			}
		}
		inUse, playing := s.checkStemFileSafety(fullPath, lib.DriveRoot, info)
		if inUse || playing {
			reason := "stem file is currently open in Engine"
			if playing {
				reason = "track is currently playing on a deck"
			}
			if singleMode {
				return http.StatusConflict, nil, errors.New(reason)
			}
			skipped = append(skipped, stemsSkippedItem{
				Drive:    t.Drive,
				Filename: t.Filename,
				Reason:   reason,
			})
			continue
		}
		if err := os.Remove(fullPath); err != nil {
			if singleMode {
				return http.StatusInternalServerError, nil, err
			}
			errList = append(errList, fmt.Sprintf("%s/%s: %v", t.Drive, t.Filename, err))
			continue
		}
		freedBytes += fi.Size()
		deleted = append(deleted, stemsDeletedItem{
			Drive:     t.Drive,
			Filename:  t.Filename,
			SizeBytes: fi.Size(),
		})
		touchedLibs[lib.LibRoot] = lib

		if !recalculate && lib.Internal && info.TrackPath != "" {
			s.removeStreamingStemEntry(info.TrackPath)
		}

		action := "delete"
		if recalculate {
			action = "recalculate"
		}
		cmd := s.enqueueStemsCommand(stemsDeckCommand{
			Action:             action,
			Drive:              lib.DriveName,
			Filename:           t.Filename,
			LibraryRoot:        lib.LibRoot,
			TrackID:            info.TrackID,
			OriginTrackID:      info.OriginTrackID,
			OriginDatabaseUUID: info.OriginDatabaseUUID,
			TrackPath:          info.TrackPath,
			Title:              info.Title,
			Artist:             info.Artist,
			TargetEngine:       targetEngine,
		})
		commands = append(commands, cmd)
	}

	// Refresh enginex-stems-index.json and enginex-stems-map.txt on every modified drive.
	now := time.Now().UTC()
	receipts := stems.LoadRenderReceipts(s.stemsStateDir())
	for _, lib := range touchedLibs {
		_, _ = stems.ScanLibrary(ctx, stems.ScanOptions{
			LibraryRoot: lib.LibRoot,
			DriveName:   lib.DriveName,
			DriveKind:   lib.DriveKind,
			DriveRoot:   lib.DriveRoot,
			Receipts:    receipts,
			WriteMap:    !lib.ReadOnly,
			Now:         now,
		})
	}

	resp := map[string]any{
		"deleted":      deleted,
		"skippedInUse": skipped,
		"errors":       errList,
		"freedBytes":   freedBytes,
		"commands":     commands,
	}
	if recalculate {
		resp["recalculated"] = deleted
		resp["targetEngine"] = targetEngine
	}
	return http.StatusOK, resp, nil
}

func (s *Server) stemsFilesDelete(w http.ResponseWriter, r *http.Request) {
	req, err := s.parseStemsDeleteRequest(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	code, resp, err := s.executeStemsMutation(r.Context(), req, false)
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
	code, resp, err := s.executeStemsMutation(r.Context(), req, true)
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

func findMatchingStemInfo(all []stems.StemFileInfo, driveRootByLib map[string]string, wantPath string, wantTrackID, wantOriginID int64, wantDBUUID, wantTitle, wantArtist string) *stems.StemFileInfo {
	// 1. Exact (originTrackId, dbUuid) match
	if wantOriginID > 0 && wantDBUUID != "" {
		for i := range all {
			f := &all[i]
			if f.OriginTrackID == wantOriginID && strings.EqualFold(f.OriginDatabaseUUID, wantDBUUID) {
				return f
			}
		}
	}
	// 2. Exact (trackId, dbUuid) match
	if wantTrackID > 0 && wantDBUUID != "" {
		for i := range all {
			f := &all[i]
			if (f.TrackID == wantTrackID || f.OriginTrackID == wantTrackID) && strings.EqualFold(f.OriginDatabaseUUID, wantDBUUID) {
				return f
			}
		}
	}
	// 3. Path match (exact or drive-relative suffix)
	if wantPath != "" {
		for i := range all {
			f := &all[i]
			fp := normalizeDeckComparePath(f.TrackPath)
			if fp == "" {
				continue
			}
			absFP := fp
			if dr := driveRootByLib[f.LibraryRoot]; dr != "" && !filepath.IsAbs(f.TrackPath) {
				absFP = normalizeDeckComparePath(filepath.Join(dr, filepath.FromSlash(f.TrackPath)))
			}
			if wantPath == absFP || wantPath == fp || strings.HasSuffix(wantPath, "/"+strings.TrimPrefix(fp, "/")) || strings.HasSuffix(absFP, "/"+strings.TrimPrefix(wantPath, "/")) {
				return f
			}
		}
	}
	// 4. Fallback unique trackId match
	if wantTrackID > 0 {
		var hit *stems.StemFileInfo
		count := 0
		for i := range all {
			if all[i].TrackID == wantTrackID || all[i].OriginTrackID == wantTrackID {
				hit = &all[i]
				count++
			}
		}
		if count == 1 {
			return hit
		}
	}
	// 5. Fallback title+artist match (for deck header taps without path)
	if wantTitle != "" {
		var hit *stems.StemFileInfo
		count := 0
		for i := range all {
			if strings.EqualFold(strings.TrimSpace(all[i].Title), wantTitle) &&
				(wantArtist == "" || strings.EqualFold(strings.TrimSpace(all[i].Artist), wantArtist)) {
				hit = &all[i]
				count++
			}
		}
		if count == 1 {
			return hit
		}
	}
	return nil
}

// stemsRenderEventPost handles on-deck QML render lifecycle notifications
// (POST /v1/enginex/stems/render-event) to keep provenance index and USB map
// updated immediately after renders and on-deck deletions.
func (s *Server) stemsRenderEventPost(w http.ResponseWriter, r *http.Request) {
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
		updated := 0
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
			stemPath := filepath.Join(targetLib.LibRoot, "Stems", stemName)
			fi, err := os.Stat(stemPath)
			if err != nil || !fi.Mode().IsRegular() {
				continue
			}
			// Prefer the actual stems-processor receipt matching this file's mtime;
			// if none exists and target was "official", stamp native Engine Official.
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
				_, err := stems.RecordProvenance(r.Context(), stems.ScanOptions{
					LibraryRoot: targetLib.LibRoot,
					DriveName:   targetLib.DriveName,
					DriveKind:   targetLib.DriveKind,
					DriveRoot:   targetLib.DriveRoot,
					Receipts:    receipts,
					Now:         now,
				}, stemName, *rec)
				if err == nil {
					updated++
				}
			}
		}
		if updated == 0 {
			s.scanAllStemFiles(r.Context(), true)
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
	// Look for the newest untagged stemsproc receipt matching this render's window.
	for i := len(receipts) - 1; i >= 0; i-- {
		r := receipts[i]
		if r.Identifier != "" {
			continue
		}
		if r.CompletedAt > 0 {
			lo := r.StartedAt
			if lo == 0 || lo > r.CompletedAt {
				lo = r.CompletedAt - 30
			}
			if mtimeUnix >= lo-2 && mtimeUnix <= r.CompletedAt+30 {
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
// streaming collection is active). Enforces identical path & playback guards.
func (s *Server) stemsDeckDeletePost(w http.ResponseWriter, r *http.Request) {
	var req stemsDeckDeleteRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	drive := strings.TrimSpace(req.Drive)
	filename := strings.TrimSpace(req.Filename)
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
		hit := findMatchingStemInfo(all, driveRootByLib, wantPath, req.TrackID, req.OriginTrackID, strings.ToLower(strings.TrimSpace(req.OriginDatabaseUUID)), "", "")
		if hit == nil {
			respond(w, map[string]any{"ok": true, "deleted": false, "internalTrackId": 0})
			return
		}
		drive = hit.Drive
		filename = hit.Filename
		internalTrackID = hit.TrackID
	}

	code, resp, err := s.executeStemsMutation(r.Context(), stemsDeleteRequest{
		Drive:    drive,
		Filename: filename,
	}, req.Recalculate)
	if err != nil {
		fail(w, code, err)
		return
	}
	resp["ok"] = true
	resp["internalTrackId"] = internalTrackID
	respond(w, resp)
}

func (s *Server) stemsCommandsGet(w http.ResponseWriter, r *http.Request) {
	respond(w, map[string]any{"commands": s.listStemsCommands()})
}

func (s *Server) stemsCommandsAckPost(w http.ResponseWriter, r *http.Request) {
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
	acked := s.ackStemsCommands(body.IDs)
	respond(w, map[string]any{"ok": true, "acked": acked})
}
