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
}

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
	all, libs := s.scanAllStemFiles(r.Context())
	blockReadOnlyStems(all, libs)
	blockSharedOriginStems(all)
	// One row per track, the same file the deck's labels and origins use (newestStemFiles): with two Stems files of one
	// track, the request carries the newest file's origin, not whichever came last in display order.
	known := map[string]stems.StemFileInfo{}
	for uuid, tracks := range newestStemFiles(all) {
		for id, f := range tracks {
			if f.Renderable {
				known[stemsKey(uuid, id)] = f
			}
		}
	}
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
		req := stemsRequest{ID: fmt.Sprintf("r%d-%d", time.Now().UnixNano(), st.seq), Action: body.Action,
			LibraryUUID: strings.ToLower(f.LibraryUUID), TrackID: f.TrackID,
			Title: strings.TrimSpace(strings.Trim(f.Artist+" - "+f.Title, " -")), Status: "pending", At: time.Now().Unix()}
		req.OriginTrackID, req.OriginUUID = stemFileOrigin(f)
		st.reqs = append(st.reqs, req)
		queued = append(queued, req)
	}
	st.trim()
	respond(w, map[string]any{"queued": queued, "rejected": rejected})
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
func (s *Server) stemsDeckNext(w http.ResponseWriter, r *http.Request) {
	st := &s.stemsMgr
	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now()
	st.deckPolled = now
	st.expireRunning(now)
	for i := range st.reqs {
		if st.reqs[i].Status == "running" {
			respond(w, map[string]any{"request": nil})
			return
		}
	}
	for i := range st.reqs {
		if st.reqs[i].Status == "pending" {
			st.reqs[i].Status, st.reqs[i].At = "running", now.Unix()
			respond(w, map[string]any{"request": st.reqs[i]})
			return
		}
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
