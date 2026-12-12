package webui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Cd1s/EngineX-OS/internal/stems"
)

// Stems Manager. The Web Console lists the .stems files on every drive and the
// deck's internal library, and posts Recalculate / Delete requests for single
// tracks. The server never touches a stem file: the requests sit in a small
// in-memory list that the deck UI polls, and the deck runs each one through
// Engine's own removal and render calls. Nothing is durable: a restart drops
// the list. The list carries an epoch that names this server process, so a page
// that still had requests waiting sees the epoch change and says how many were
// lost. It also carries when the deck last asked for a request, so a page whose
// requests are not picked up can say the deck is not asking.

const (
	stemsActionRecalc    = "recalculate"
	stemsActionDelete    = "delete"
	maxStemsRequests     = 200
	maxStemsPostItems    = 200
	stemsRunningDeadline = 3 * time.Minute
)

type stemsRequest struct {
	ID          string `json:"id"`
	Action      string `json:"action"`
	LibraryUUID string `json:"libraryUuid"`
	TrackID     int64  `json:"trackId"`
	Title       string `json:"title,omitempty"`
	Status      string `json:"status"` // pending, running, done, failed, skipped
	Reason      string `json:"reason,omitempty"`
	At          int64  `json:"at"`
	// The track number and library UUID in the Stems file's own name, when they name another library (a Stems file
	// exported by Engine DJ Desktop). Engine names its render queue entry after that file, so the deck needs them to
	// recognise its own job. Absent when the file is named after this track and library.
	OriginTrackID int64  `json:"originTrackId,omitempty"`
	OriginUUID    string `json:"originUuid,omitempty"`
	// Pin is the track as it was verified when the request was made. The server checks it again when it hands the request to
	// the deck, and the deck acts only on a track that is still exactly this one (scMgrMaps and scReBegin in build_packs.py).
	Pin *stemsPin `json:"pin,omitempty"`
	// seq numbers the request in this process: the hand-off judges only requests made before its scan began.
	seq int64
}

// stemsPin is the full identity of a requested track: its library, its own number, the library's folder and drive, and its audio
// file (the path as the library lists it, that path made absolute, its size and modification time). A drive that reuses the
// library UUID and track number (a copied stick, a stick swapped in for another) differs in at least one of the other fields.
type stemsPin struct {
	LibraryUUID string `json:"libraryUuid"`
	TrackID     int64  `json:"trackId"`
	Drive       string `json:"drive"`       // the drive's mount path
	LibraryRoot string `json:"libraryRoot"` // the library folder, which holds Database2/m.db
	StoredPath  string `json:"storedPath"`  // the track's file as the library lists it
	TrackPath   string `json:"trackPath"`   // that file's absolute path
	AudioSize   int64  `json:"audioSize"`   // -1 when the file was not there
	AudioMTime  int64  `json:"audioMtime"`  // Unix milliseconds; 0 when the file was not there
	// Places are the spellings of (library folder, audio file) under which Engine may name this very track: the drive's own,
	// and for the deck's internal library the other mount path of the same directory. The deck accepts only one of them.
	Places []stemsPlace `json:"places"`
}

type stemsPlace struct {
	Root string `json:"root"`
	File string `json:"file"`
}

// Final reasons of a request that the server ends at hand-off, because the track is no longer what was verified when the
// request was made. The page shows each in the Console's language (stemsMgrWhy_<code> in index.html).
const (
	stemsWhyDriveGone     = "drive_gone"     // the drive is no longer mounted
	stemsWhyReadOnly      = "read_only"      // the drive is mounted read-only now
	stemsWhyTargetGone    = "target_gone"    // the track or its Stems are gone
	stemsWhySharedOrigin  = "shared_origin"  // another track carries the same origin now
	stemsWhyOriginChanged = "origin_changed" // the track's newest Stems file is another one now
	stemsWhyChanged       = "changed"        // the drive or the track changed (folder, file, size or time)
)

type stemsManagerState struct {
	mu   sync.Mutex
	reqs []stemsRequest
	seq  int64
	// epoch names this server process (as stemsSources does): a restart empties the list, and the page compares the
	// epoch to tell "nothing left" from "the Console restarted and its requests are gone".
	epoch string
	// deckPolled is when the deck UI last asked for a request (GET /v1/enginex/stems/requests/next); zero until it has.
	deckPolled time.Time

	// readOnly is a test hook: when set, it says whether a drive root is mounted read-only instead of statfs.
	readOnly func(driveRoot string) bool
}

type stemsLibrary struct {
	DriveName string
	DriveKind string
	DriveRoot string
	LibRoot   string
	ReadOnly  bool
	Internal  bool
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
		if h := s.stemsMgr.readOnly; h != nil {
			ro = h(p)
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
		if h := s.stemsMgr.readOnly; h != nil {
			ro = h(dataDir)
		}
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

// scanAllStemFiles lists every stem file with its resolved track.
func (s *Server) scanAllStemFiles(ctx context.Context) ([]stems.StemFileInfo, []stemsLibrary) {
	all, libs, _ := s.scanAllStemFilesStatus(ctx)
	return all, libs
}

// scanAllStemFilesStatus is scanAllStemFiles that also says whether a library could not be scanned at all (the third
// result): its rows are then missing from the list, which a caller that caches the list must not take for "no Stems".
func (s *Server) scanAllStemFilesStatus(ctx context.Context) ([]stems.StemFileInfo, []stemsLibrary, bool) {
	libs := s.stemsLibraries()
	failed := false
	receipts := stems.LoadRenderReceipts(s.stemsStateDir())
	fallbackMeta := s.streamingStemFallbackMap()
	var all []stems.StemFileInfo
	libUUIDs := map[string][]int{} // lower-cased library UUID -> indexes of the listed libraries reporting it
	for li, lib := range libs {
		libCopy := lib
		// A twin without any Stems lists no row, yet the deck can resolve (UUID, track id) to it: count every mounted
		// library by its own database UUID, not only those that listed a row.
		if u := strings.ToLower(strings.TrimSpace(stems.ReadLibraryUUID(ctx, libCopy.LibRoot))); u != "" && !slices.Contains(libUUIDs[u], li) {
			libUUIDs[u] = append(libUUIDs[u], li)
		}
		files, err := stems.ScanLibrary(ctx, stems.ScanOptions{
			LibraryRoot: libCopy.LibRoot,
			DriveName:   libCopy.DriveName,
			DriveKind:   libCopy.DriveKind,
			DriveRoot:   libCopy.DriveRoot,
			Receipts:    receipts,
			FallbackTrackMeta: func(info stems.StemFileInfo) (stems.TrackMeta, bool) {
				if !libCopy.Internal || info.TrackPath == "" {
					return stems.TrackMeta{}, false
				}
				abs := stemTrackAbsPath(libCopy.DriveRoot, info.TrackPath)
				if tm, ok := fallbackMeta[abs]; ok {
					return tm, true
				}
				tm, ok := fallbackMeta[filepath.Clean(info.TrackPath)]
				return tm, ok
			},
		})
		if err != nil {
			failed = true
			continue
		}
		for _, f := range files {
			if u := strings.ToLower(strings.TrimSpace(f.LibraryUUID)); u != "" && !slices.Contains(libUUIDs[u], li) {
				libUUIDs[u] = append(libUUIDs[u], li)
			}
		}
		all = append(all, files...)
	}
	// Two listed libraries with one database UUID (a copied stick) cannot be told
	// apart by (UUID, track id): their rows stay visible but are not actionable.
	for i := range all {
		u := strings.ToLower(strings.TrimSpace(all[i].LibraryUUID))
		if u != "" && len(libUUIDs[u]) > 1 {
			all[i].Renderable = false
			if all[i].BlockedReason == "" {
				all[i].BlockedReason = stems.BlockedTwinLibrary
			}
		}
	}
	slices.SortFunc(all, func(a, b stems.StemFileInfo) int {
		if c := strings.Compare(a.Drive, b.Drive); c != 0 {
			return c
		}
		if c := strings.Compare(strings.ToLower(a.Artist+a.Title), strings.ToLower(b.Artist+b.Title)); c != 0 {
			return c
		}
		return strings.Compare(a.Filename, b.Filename)
	})
	return all, libs, failed
}

// blockReadOnlyStems makes the rows of a library on a read-only drive not actionable: Engine can neither delete nor
// write Stems there, so a Recalculate or Delete would only end in a confusing failure on the deck. It runs only where the
// Stems Manager offers actions; the deck's source labels still read those rows.
func blockReadOnlyStems(files []stems.StemFileInfo, libs []stemsLibrary) {
	ro := map[string]bool{}
	for _, lib := range libs {
		if lib.ReadOnly {
			ro[filepath.Clean(lib.LibRoot)] = true
		}
	}
	if len(ro) == 0 {
		return
	}
	for i := range files {
		if ro[filepath.Clean(files[i].LibraryRoot)] {
			files[i].Renderable = false
			if files[i].BlockedReason == "" {
				files[i].BlockedReason = stems.BlockedReadOnly
			}
		}
	}
}

// blockSharedOriginStems makes a row not actionable when its Stems file belongs to two or more tracks of its library (the
// same Engine DJ Desktop track exported twice: both rows carry one origin, so the file's name points at both). Which track
// the row shows depends on row order, and a Delete or Recalculate would change the other track's Stems too. Like the
// read-only rule it runs only where the Stems Manager offers actions; the deck's labels still read the row.
// Every row of a track that one such file resolved to is blocked too: Engine's removal acts on the track, so it would
// still reach the shared file.
func blockSharedOriginStems(files []stems.StemFileInfo) {
	shared := map[string]bool{}
	for _, f := range files {
		if f.SharedOrigin && f.TrackID > 0 {
			shared[stemsKey(f.LibraryUUID, f.TrackID)] = true
		}
	}
	for i := range files {
		f := &files[i]
		if f.SharedOrigin || (f.TrackID > 0 && shared[stemsKey(f.LibraryUUID, f.TrackID)]) {
			f.Renderable = false
			if f.BlockedReason == "" {
				f.BlockedReason = stems.BlockedSharedOrigin
			}
		}
	}
}

// applyStemSourceMemory gives the Stems Manager the same "what made it" the deck's labels show: a file whose render
// receipt rolled over keeps the maker remembered in stems-source-memory.json (same name, size and time). It only reads
// that file; the background scan of the deck's labels is what writes it.
func (s *Server) applyStemSourceMemory(files []stems.StemFileInfo) {
	dir := s.stemsStateDir()
	if dir == "" {
		return
	}
	if loadStemSourceMemory(dir).fill(files) {
		for i := range files {
			f := &files[i]
			f.EngineLabel = stems.EngineLabel(f.Engine, f.Model, f.Target, f.Host, f.Fallback)
		}
	}
}

// rejectCrossOrigin refuses a deck-gateway POST that carries an Origin header:
// the deck's own UI sends none, a web page does. The console routes get the
// same-origin and login checks in Server.ServeHTTP.
func rejectCrossOrigin(w http.ResponseWriter, r *http.Request) bool {
	if strings.TrimSpace(r.Header.Get("Origin")) != "" {
		fail(w, http.StatusForbidden, errors.New("cross-origin request forbidden"))
		return true
	}
	return false
}

func (s *Server) stemsFilesGet(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	drive := strings.TrimSpace(q.Get("drive"))
	engine := strings.ToLower(strings.TrimSpace(q.Get("engine")))
	search := strings.ToLower(strings.TrimSpace(q.Get("q")))
	all, libs := s.scanAllStemFiles(r.Context())
	s.applyStemSourceMemory(all)
	blockReadOnlyStems(all, libs)
	blockSharedOriginStems(all)
	var drives, engines []string
	for _, lib := range libs {
		if !slices.Contains(drives, lib.DriveName) {
			drives = append(drives, lib.DriveName)
		}
	}
	files := make([]stems.StemFileInfo, 0, len(all))
	var total int64
	for _, f := range all {
		if !slices.Contains(engines, f.Engine) {
			engines = append(engines, f.Engine)
		}
		if drive != "" && f.Drive != drive || engine != "" && strings.ToLower(f.Engine) != engine {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(f.Title+" "+f.Artist+" "+f.Album+" "+f.TrackPath+" "+f.Filename+" "+f.EngineLabel), search) {
			continue
		}
		files = append(files, f)
		total += f.SizeBytes
	}
	slices.Sort(engines)
	respond(w, map[string]any{"files": files, "drives": drives, "engines": engines, "totalBytes": total})
}

type stemsPostItem struct {
	LibraryUUID string `json:"libraryUuid"`
	TrackID     int64  `json:"trackId"`
}

type stemsPostBody struct {
	Action string          `json:"action"`
	Items  []stemsPostItem `json:"items"`
}

// stemsRequestsPost queues one request per exactly identified track: the
// library's database UUID and the track id, both found again in a fresh scan.
// Nothing is deleted or rendered here.
func (s *Server) stemsRequestsPost(w http.ResponseWriter, r *http.Request) {
	var body stemsPostBody
	if !inputBounded(w, r, &body, 64<<10) {
		return
	}
	if body.Action != stemsActionRecalc && body.Action != stemsActionDelete {
		fail(w, http.StatusBadRequest, errors.New("action must be recalculate or delete"))
		return
	}
	if len(body.Items) == 0 || len(body.Items) > maxStemsPostItems {
		fail(w, http.StatusBadRequest, fmt.Errorf("send 1 to %d items", maxStemsPostItems))
		return
	}
	known, _, libs := s.stemsActionable(r.Context())
	st := &s.stemsMgr
	st.mu.Lock()
	defer st.mu.Unlock()
	queued := []stemsRequest{}
	rejected := []map[string]any{}
	for _, it := range body.Items {
		// A rejected item carries a stable reason code, never English prose: the page turns it into text in the
		// Console's language (`stemsMgrWhy_<code>` in pkg/webui/index.html). Codes: not_identified, already_queued.
		reject := func(reason string) {
			rejected = append(rejected, map[string]any{"libraryUuid": it.LibraryUUID, "trackId": it.TrackID, "reason": reason})
		}
		f, ok := known[stemsKey(it.LibraryUUID, it.TrackID)]
		if !ok {
			reject("not_identified")
			continue
		}
		pin, ok := s.stemsPinFor(f, libs)
		if !ok {
			reject("not_identified")
			continue
		}
		dup := false
		for _, q := range st.reqs {
			if q.LibraryUUID == strings.ToLower(f.LibraryUUID) && q.TrackID == f.TrackID && (q.Status == "pending" || q.Status == "running") {
				dup = true
			}
		}
		if dup {
			reject("already_queued")
			continue
		}
		st.seq++
		req := stemsRequest{ID: fmt.Sprintf("r%d-%d", time.Now().UnixNano(), st.seq), seq: st.seq, Action: body.Action,
			LibraryUUID: strings.ToLower(f.LibraryUUID), TrackID: f.TrackID,
			Title: strings.TrimSpace(strings.Trim(f.Artist+" - "+f.Title, " -")), Status: "pending", At: time.Now().Unix()}
		req.OriginTrackID, req.OriginUUID = stemFileOrigin(f)
		req.Pin = &pin
		st.reqs = append(st.reqs, req)
		queued = append(queued, req)
	}
	st.trim()
	// The epoch names the list these requests went into: a page that sees another epoch before it has listed them knows they
	// were lost to a restart.
	respond(w, map[string]any{"queued": queued, "rejected": rejected, "epoch": st.epochLocked()})
}

// stemsActionable scans every library and returns the tracks the Stems Manager may act on, keyed by stemsKey: one row per track,
// the same file the deck's labels and origins use (newestStemFiles), so with two Stems files of one track a request carries the
// newest file's origin. Rows on a read-only drive and rows of a shared origin are left out. It also returns every row with its
// blocked reason and the listed libraries. The POST and the hand-off to the deck use it alike.
func (s *Server) stemsActionable(ctx context.Context) (map[string]stems.StemFileInfo, []stems.StemFileInfo, []stemsLibrary) {
	all, libs := s.scanAllStemFiles(ctx)
	blockReadOnlyStems(all, libs)
	blockSharedOriginStems(all)
	known := map[string]stems.StemFileInfo{}
	for uuid, tracks := range newestStemFiles(all) {
		for id, f := range tracks {
			if f.Renderable {
				known[stemsKey(uuid, id)] = f
			}
		}
	}
	return known, all, libs
}

// stemsLibraryOf is the listed library that holds a Stems row, matched by its folder.
func stemsLibraryOf(libs []stemsLibrary, libRoot string) (stemsLibrary, bool) {
	want := filepath.Clean(libRoot)
	for _, lib := range libs {
		if filepath.Clean(lib.LibRoot) == want {
			return lib, true
		}
	}
	return stemsLibrary{}, false
}

// stemsAudioStamp is the size and modification time (Unix ms) of a track's audio file, or -1 and 0 when it is not there.
func stemsAudioStamp(path string) (int64, int64) {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return -1, 0
	}
	return fi.Size(), fi.ModTime().UnixMilli()
}

// stemsPinFor pins the track of an actionable row. false when its library or audio path cannot be named.
func (s *Server) stemsPinFor(f stems.StemFileInfo, libs []stemsLibrary) (stemsPin, bool) {
	lib, ok := stemsLibraryOf(libs, f.LibraryRoot)
	if !ok || f.TrackID <= 0 || strings.TrimSpace(f.LibraryUUID) == "" {
		return stemsPin{}, false
	}
	abs := stemTrackAbsPath(lib.DriveRoot, f.TrackPath)
	if abs == "" {
		return stemsPin{}, false
	}
	root := filepath.Clean(lib.LibRoot)
	pin := stemsPin{
		LibraryUUID: strings.ToLower(strings.TrimSpace(f.LibraryUUID)),
		TrackID:     f.TrackID,
		Drive:       filepath.Clean(lib.DriveRoot),
		LibraryRoot: root,
		StoredPath:  f.TrackPath,
		TrackPath:   abs,
		Places:      []stemsPlace{{Root: filepath.ToSlash(root), File: filepath.ToSlash(abs)}},
	}
	pin.AudioSize, pin.AudioMTime = stemsAudioStamp(abs)
	if lib.Internal {
		// The deck's internal library can be listed under two mount paths of one directory (/data and its /media name). Engine
		// names it under one of them: both spellings are this track, and only these two.
		relRoot, err1 := filepath.Rel(pin.Drive, root)
		relFile, err2 := filepath.Rel(pin.Drive, abs)
		if err1 == nil && err2 == nil && !strings.HasPrefix(relRoot, "..") && !strings.HasPrefix(relFile, "..") {
			for _, alt := range s.stemsInternalAliases() {
				if alt == pin.Drive {
					continue
				}
				pin.Places = append(pin.Places, stemsPlace{Root: filepath.ToSlash(filepath.Join(alt, relRoot)), File: filepath.ToSlash(filepath.Join(alt, relFile))})
			}
		}
	}
	return pin, true
}

// stemsInternalAliases lists the mount paths of the deck's internal data directory: the data root itself and every entry of the
// media root that is the same directory.
func (s *Server) stemsInternalAliases() []string {
	dataDir := s.stemsInternalRoot()
	if dataDir == "" {
		return nil
	}
	dataInfo, err := os.Lstat(dataDir)
	if err != nil || !dataInfo.IsDir() || dataInfo.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	out := []string{filepath.Clean(dataDir)}
	entries, _ := os.ReadDir(s.mediaRoot())
	for _, e := range entries {
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		p := filepath.Join(s.mediaRoot(), e.Name())
		if fi, err := os.Lstat(p); err == nil && os.SameFile(fi, dataInfo) && !slices.Contains(out, filepath.Clean(p)) {
			out = append(out, filepath.Clean(p))
		}
	}
	return out
}

// stemsHandOffProblem checks a waiting request again right before the deck is given it: the drive is still mounted and
// writable, the track and its Stems are still there, its origin is still unique and still the newest file's, and the track is
// still exactly the pinned one (library folder, audio file, size and time). "" when it may go; otherwise the request's final
// reason.
func (s *Server) stemsHandOffProblem(q stemsRequest, known map[string]stems.StemFileInfo, all []stems.StemFileInfo, libs []stemsLibrary) string {
	p := q.Pin
	if p == nil || p.LibraryRoot == "" {
		return stemsWhyChanged
	}
	lib, ok := stemsLibraryOf(libs, p.LibraryRoot)
	if !ok || filepath.Clean(lib.DriveRoot) != p.Drive {
		return stemsWhyDriveGone
	}
	if lib.ReadOnly {
		return stemsWhyReadOnly
	}
	f, ok := known[stemsKey(q.LibraryUUID, q.TrackID)]
	if !ok {
		// Why the track is no longer actionable: the most specific reason its rows give, or the rows of the Stems file it was
		// requested through (a file named after a shared origin now resolves to the other track).
		why := stemsWhyTargetGone
		for _, r := range all {
			mine := r.TrackID == q.TrackID
			if id, uuid := stemFileOrigin(r); q.OriginTrackID > 0 && id == q.OriginTrackID && uuid == q.OriginUUID {
				mine = true
			}
			if strings.EqualFold(strings.TrimSpace(r.LibraryUUID), q.LibraryUUID) && mine {
				switch r.BlockedReason {
				case stems.BlockedSharedOrigin:
					return stemsWhySharedOrigin
				case stems.BlockedReadOnly:
					return stemsWhyReadOnly
				case "":
				default:
					why = stemsWhyChanged
				}
			}
		}
		return why
	}
	if filepath.Clean(f.LibraryRoot) != p.LibraryRoot {
		return stemsWhyChanged
	}
	if id, uuid := stemFileOrigin(f); id != q.OriginTrackID || uuid != q.OriginUUID {
		return stemsWhyOriginChanged
	}
	now, ok := s.stemsPinFor(f, libs)
	if !ok || now.LibraryUUID != p.LibraryUUID || now.TrackID != p.TrackID || now.StoredPath != p.StoredPath || now.TrackPath != p.TrackPath ||
		now.AudioSize != p.AudioSize || now.AudioMTime != p.AudioMTime {
		return stemsWhyChanged
	}
	return ""
}

func stemsKey(uuid string, id int64) string {
	return fmt.Sprintf("%s\x00%d", strings.ToLower(strings.TrimSpace(uuid)), id)
}

// trim keeps the list at maxStemsRequests. Finished requests go oldest first, but a request that did not complete (failed or
// skipped) outlives one that is done: the page lists every one of them, so a failure of an early row of a big batch is not
// pushed out by the rows that followed. Pending and running requests are never dropped. The caller holds st.mu.
func (st *stemsManagerState) trim() {
	over := len(st.reqs) - maxStemsRequests
	for _, pass := range [][]string{{"done"}, {"failed", "skipped"}} {
		if over <= 0 {
			return
		}
		kept := st.reqs[:0]
		for _, q := range st.reqs {
			if over > 0 && slices.Contains(pass, q.Status) {
				over--
				continue
			}
			kept = append(kept, q)
		}
		st.reqs = kept
	}
}

// stemFileOrigin is the origin identity of a Stems file when it differs from the track's own library and number: what Engine
// uses to name that track's render job. 0 and "" when the file is named after its own track and library.
func stemFileOrigin(f stems.StemFileInfo) (int64, string) {
	uuid := strings.ToLower(strings.TrimSpace(f.OriginDatabaseUUID))
	if f.OriginTrackID <= 0 || uuid == "" {
		return 0, ""
	}
	if f.OriginTrackID == f.TrackID && uuid == strings.ToLower(strings.TrimSpace(f.LibraryUUID)) {
		return 0, ""
	}
	return f.OriginTrackID, uuid
}

// expireStemsRunning marks a request the deck took but never reported as failed.
// The caller holds st.mu.
func (st *stemsManagerState) expireRunning(now time.Time) {
	for i := range st.reqs {
		if st.reqs[i].Status == "running" && now.Sub(time.Unix(st.reqs[i].At, 0)) > stemsRunningDeadline {
			st.reqs[i].Status, st.reqs[i].Reason = "failed", "no_answer"
		}
	}
}

// stemsRequestsGet lists the requests with the process epoch, the time the deck last asked for one (deckPolledAt, Unix
// seconds, 0 when it has not since this process started) and the server's own clock (now), so the page measures the gap
// on one clock.
func (s *Server) stemsRequestsGet(w http.ResponseWriter, r *http.Request) {
	st := &s.stemsMgr
	now := time.Now()
	st.mu.Lock()
	st.expireRunning(now)
	out := slices.Clone(st.reqs)
	// The page polls this list every few seconds and does not use the pins: only the deck's hand-out carries them.
	for i := range out {
		out[i].Pin = nil
	}
	epoch := st.epochLocked()
	var polled int64
	if !st.deckPolled.IsZero() {
		polled = st.deckPolled.Unix()
	}
	st.mu.Unlock()
	respond(w, map[string]any{"requests": out, "epoch": epoch, "deckPolledAt": polled, "now": now.Unix()})
}

// epochLocked names this process's request list, made on first use. The caller holds st.mu.
func (st *stemsManagerState) epochLocked() string {
	if st.epoch == "" {
		st.epoch = newStemsSourcesEpoch()
	}
	return st.epoch
}

// stemsDeckNext hands the deck UI the oldest pending request, once. The deck
// asks only while it is idle, so at most one request runs at a time.
// Before it hands one over, it checks the request again against a fresh scan (stemsHandOffProblem); a request whose track
// changed since it was made ends there with its reason, and the next waiting one is checked.
func (s *Server) stemsDeckNext(w http.ResponseWriter, r *http.Request) {
	st := &s.stemsMgr
	st.mu.Lock()
	now := time.Now()
	st.deckPolled = now
	st.expireRunning(now)
	waiting := false
	for i := range st.reqs {
		if st.reqs[i].Status == "running" {
			st.mu.Unlock()
			respond(w, map[string]any{"request": nil})
			return
		}
		waiting = waiting || st.reqs[i].Status == "pending"
	}
	scanned := st.seq
	st.mu.Unlock()
	if !waiting {
		respond(w, map[string]any{"request": nil})
		return
	}
	// The scan reads every drive: it runs without the lock, and the list is looked at again afterwards.
	known, all, libs := s.stemsActionable(r.Context())
	st.mu.Lock()
	defer st.mu.Unlock()
	now = time.Now()
	for i := range st.reqs {
		if st.reqs[i].Status == "running" {
			// Another poll handed one out meanwhile: one at a time.
			respond(w, map[string]any{"request": nil})
			return
		}
	}
	for i := range st.reqs {
		// A request made while the scan ran waits for the next poll: its pin may be newer than the scan.
		if st.reqs[i].Status != "pending" || st.reqs[i].seq > scanned {
			continue
		}
		if why := s.stemsHandOffProblem(st.reqs[i], known, all, libs); why != "" {
			st.reqs[i].Status, st.reqs[i].Reason, st.reqs[i].At = "failed", why, now.Unix()
			continue
		}
		st.reqs[i].Status, st.reqs[i].At = "running", now.Unix()
		respond(w, map[string]any{"request": st.reqs[i]})
		return
	}
	respond(w, map[string]any{"request": nil})
}

// stemsDeckResult records the deck's answer: done, failed or skipped.
func (s *Server) stemsDeckResult(w http.ResponseWriter, r *http.Request) {
	if rejectCrossOrigin(w, r) {
		return
	}
	var body struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if !inputBounded(w, r, &body, 4<<10) {
		return
	}
	if body.Status != "done" && body.Status != "failed" && body.Status != "skipped" {
		fail(w, http.StatusBadRequest, errors.New("status must be done, failed or skipped"))
		return
	}
	st := &s.stemsMgr
	st.mu.Lock()
	defer st.mu.Unlock()
	for i := range st.reqs {
		if st.reqs[i].ID == body.ID && st.reqs[i].Status == "running" {
			st.reqs[i].Status = body.Status
			st.reqs[i].Reason = stems.SanitizeProvenanceTag(body.Reason)
			respond(w, map[string]any{"ok": true})
			return
		}
	}
	fail(w, http.StatusNotFound, errors.New("no running request with that id"))
}
