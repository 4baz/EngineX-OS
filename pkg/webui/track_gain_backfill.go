package webui

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/Cd1s/EngineX-OS/pkg/analyzer"
	"github.com/Cd1s/EngineX-OS/pkg/resourceguard"
)

// Backfill of the loudness sidecar (Track Gain on Load):
//
//	POST   /v1/enginex/trackgain/backfill   (and /api/trackgain/backfill, behind the console login)
//	GET    the same: the run's state
//	DELETE the same: stop it (what is queued is dropped, the track being read finishes)
//
// It queues every local track of the mounted libraries (internal, SD, USB) that has no valid reading in the sidecar.
// The scan and the measurements run on the same background thread and queue as a load's measurement, behind it, and
// wait while a deck loads, plays, is previewed or scratched (trackGainBusy): a backfill can run through a whole set
// without taking anything from the decks. It writes the sidecar only, never m.db.

type trackGainBackfillStatus struct {
	State     string                   `json:"state"` // idle, scanning, running, done, canceled
	Queued    int                      `json:"queued"`
	Total     int                      `json:"total"`
	Done      int                      `json:"done"`
	Skipped   int                      `json:"skipped"` // had a reading by the time their turn came
	Failed    int                      `json:"failed"`
	Have      int                      `json:"have"`   // already had a valid reading when the scan met them
	Tracks    int                      `json:"tracks"` // library rows the scan looked at
	Local     int                      `json:"local"`  // of those, rows with a local audio file
	Libraries int                      `json:"libraries"`
	Current   string                   `json:"current,omitempty"` // the track being read
	Paused    string                   `json:"paused,omitempty"`  // why the current track waits: "deck playing", "deck loading"
	Progress  float64                  `json:"progress"`
	Errors    []trackGainBackfillError `json:"errors,omitempty"`
	ScanError []string                 `json:"scanErrors,omitempty"`
}

func (q *trackGainQueue) backfillStatus() trackGainBackfillStatus {
	q.mu.Lock()
	defer q.mu.Unlock()
	b := &q.bf
	st := trackGainBackfillStatus{State: b.state, Total: b.total, Done: b.done, Skipped: b.skipped, Failed: b.failed, Have: b.have,
		Tracks: b.rows, Local: b.local, Libraries: b.libs, Errors: append([]trackGainBackfillError(nil), b.errs...), ScanError: append([]string(nil), b.scanErrs...)}
	if st.State == "" {
		st.State = "idle"
	}
	for _, j := range q.queued {
		if j.backfill && !q.runningLocked(j) {
			st.Queued++
		}
	}
	if sl := q.slot; sl.job != nil {
		st.Current = filepath.Base(sl.job.file)
		st.Paused = sl.paused
	}
	if b.total > 0 {
		st.Progress = float64(b.done+b.skipped+b.failed) / float64(b.total)
	} else if st.State == "done" {
		st.Progress = 1
	}
	return st
}

// startBackfill begins a run unless one is going on. It reports whether it began one.
func (s *Server) startBackfill(q *trackGainQueue) bool {
	q.mu.Lock()
	if q.closed || q.bf.state == "scanning" || q.bf.state == "running" {
		q.mu.Unlock()
		return false
	}
	ctx, cancel := context.WithCancel(q.ctx)
	q.bf = trackGainBackfill{state: "scanning", started: time.Now(), cancelScan: cancel}
	q.wg.Add(1)
	q.mu.Unlock()
	go func() {
		defer q.wg.Done()
		defer cancel()
		scan := func(t *resourceguard.Throttle) error {
			s.trackGainScan(ctx, t, q)
			return nil
		}
		if q.guard != nil {
			if err := q.guard().Run(ctx, scan); err != nil {
				q.scanFinished(err)
			}
		} else {
			_ = scan(nil)
		}
	}()
	return true
}

func (q *trackGainQueue) scanFinished(err error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.bf.state != "scanning" {
		return
	}
	if err != nil {
		q.bf.state = "canceled"
		if !errors.Is(err, context.Canceled) {
			q.bf.scanErrs = append(q.bf.scanErrs, err.Error())
		}
		return
	}
	q.bf.state = "running"
	q.finishRunLocked()
}

// stopBackfill drops what the run still has queued. The track being read finishes.
func (q *trackGainQueue) stopBackfill() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.bf.state != "scanning" && q.bf.state != "running" {
		return
	}
	if q.bf.cancelScan != nil {
		q.bf.cancelScan()
	}
	keep := func(list []*trackGainJob) []*trackGainJob {
		out := list[:0]
		for _, j := range list {
			if j.backfill {
				delete(q.queued, j.key)
			} else {
				out = append(out, j)
			}
		}
		return out
	}
	q.bulk, q.urgent = keep(q.bulk), keep(q.urgent)
	q.bf.state = "canceled"
}

// scanRow is one Track row the scan read.
type scanRow struct {
	id   int64
	path string
}

// trackGainScan walks the mounted libraries and queues the tracks that have no valid reading.
func (s *Server) trackGainScan(ctx context.Context, t *resourceguard.Throttle, q *trackGainQueue) {
	var err error
	defer func() { q.scanFinished(err) }()
	scanErr := func(format string, a ...any) {
		q.mu.Lock()
		if len(q.bf.scanErrs) < trackGainMaxErrors {
			q.bf.scanErrs = append(q.bf.scanErrs, fmt.Sprintf(format, a...))
		}
		q.mu.Unlock()
	}
	var last time.Time
	pause := func() bool { // the same waiting as a job's: no stat() on a stick while a deck needs it
		if t != nil && t.Tick() != nil {
			return false
		}
		if q.busy != nil && time.Since(last) >= q.holdPoll {
			// Not preempted by a load's job: the scan only reads the library and stats files.
			if ok, _ := q.waitIdle(true, false); !ok {
				return false
			}
			last = time.Now()
		}
		return ctx.Err() == nil
	}
	// Every Track id of each library, for dropping the readings of tracks that left it once the scan is through.
	libs := streamedRowLibraries(s.shadow.dataRoot, s.shadow.mediaRoot)
	live := trackGainLiveIDs{incomplete: len(libs) >= streamLibMax} // a full list may leave a drive out
	for _, mdb := range libs {
		if !pause() {
			err = ctx.Err()
			return
		}
		uuid, rows, ids, e := trackGainLibraryRows(ctx, mdb)
		if e != nil {
			if !errors.Is(e, errNoLibrary) {
				scanErr("%s: %v", mdb, e)
				live.incomplete = true
			} else if errors.Is(e, errLibraryUnreadable) {
				live.incomplete = true
			}
			continue
		}
		if ids == nil {
			live.incomplete = true
		}
		live.add(uuid, ids)
		q.mu.Lock()
		q.bf.libs++
		q.bf.rows += len(rows)
		q.mu.Unlock()
		idx, e := analyzer.LoadLoudnessIndex(uuid)
		if e != nil {
			scanErr("%s: sidecar: %v", uuid, e)
			continue
		}
		libDir := filepath.Dir(filepath.Dir(mdb))
		for _, r := range rows {
			if !pause() {
				err = ctx.Err()
				return
			}
			file := s.trackGainTrackFile(libDir, r.path)
			if file == "" {
				continue
			}
			fi, e := os.Stat(file)
			if e != nil {
				continue
			}
			q.mu.Lock()
			q.bf.local++
			q.mu.Unlock()
			if en, ok := idx[r.id]; ok && en.ValidFor(fi) {
				q.mu.Lock()
				q.bf.have++
				q.mu.Unlock()
				continue
			}
			if q.enqueue(&trackGainJob{key: trackGainKey{uuid, r.id}, file: file, bulk: true, backfill: true}) {
				q.mu.Lock()
				q.bf.total++
				q.mu.Unlock()
			}
		}
	}
	live.prune()
}

var errNoLibrary = errors.New("no library")

// errLibraryUnreadable: the file is there but its uuid could not be read (damaged, or locked past the timeout). The
// backfill passes over it as before; nothing is dropped from any sidecar while one is (it may hold a copy's rows).
var errLibraryUnreadable = fmt.Errorf("%w: unreadable", errNoLibrary)

// trackGainLiveIDs collects the Track ids of the mounted libraries, by library uuid (two drives can carry copies of
// one library: a reading stays while any copy has its track).
type trackGainLiveIDs struct {
	ids        map[string]map[int64]bool
	incomplete bool // a library could not be read: its uuid is unknown, so nothing is dropped
}

func (l *trackGainLiveIDs) add(uuid string, ids []int64) {
	if l.ids == nil {
		l.ids = map[string]map[int64]bool{}
	}
	set := l.ids[uuid]
	if set == nil {
		set = make(map[int64]bool, len(ids))
		l.ids[uuid] = set
	}
	for _, id := range ids {
		set[id] = true
	}
}

// prune drops, from the loudness sidecar of each library read, the readings of tracks no longer in it (#504). The
// sidecars of libraries that are not mounted are left alone: their drive may only be unplugged.
func (l *trackGainLiveIDs) prune() {
	if l.incomplete {
		return
	}
	for uuid, set := range l.ids {
		if len(set) == 0 {
			continue // a library without a single track keeps what it had
		}
		n, err := analyzer.PruneLoudness(uuid, func(id int64) bool { return set[id] })
		if err != nil {
			log.Printf("track-gain: loudness sidecar %s: %v", uuid, err)
		} else if n > 0 {
			log.Printf("track-gain: dropped the readings of %d tracks no longer in library %s", n, uuid)
		}
	}
}

// trackGainPruneLibrary drops the readings of library uuid's tracks that left it, reading every mounted copy of the
// library. Nothing is dropped when no copy is mounted or one of the libraries cannot be read.
func (s *Server) trackGainPruneLibrary(ctx context.Context, uuid string) {
	libs := streamedRowLibraries(s.shadow.dataRoot, s.shadow.mediaRoot)
	if len(libs) >= streamLibMax { // a full list may leave a drive out
		return
	}
	var live trackGainLiveIDs
	for _, mdb := range libs {
		got, _, ids, err := trackGainLibraryRows(ctx, mdb)
		if err != nil {
			if !errors.Is(err, errNoLibrary) || errors.Is(err, errLibraryUnreadable) {
				return
			}
			continue
		}
		if ids == nil {
			return
		}
		if got == uuid {
			live.add(uuid, ids)
		}
	}
	live.prune()
}

// trackGainLibraryRows reads, read only, the library's uuid, its Track rows that have a path, and the ids of all its
// Track rows (nil when a row could not be read: the list is then not complete). The database is closed again before
// anything is looked up on the volume.
func trackGainLibraryRows(ctx context.Context, mdb string) (string, []scanRow, []int64, error) {
	if st, err := os.Stat(mdb); err != nil || !st.Mode().IsRegular() {
		return "", nil, nil, errNoLibrary
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: mdb}).String()+"?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(1000)")
	if err != nil {
		return "", nil, nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var uuid sql.NullString
	if err := db.QueryRowContext(ctx, "SELECT uuid FROM Information LIMIT 1").Scan(&uuid); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil, nil, errNoLibrary
		}
		return "", nil, nil, errLibraryUnreadable
	}
	if !uuid.Valid || uuid.String == "" {
		return "", nil, nil, errNoLibrary
	}
	rs, err := db.QueryContext(ctx, "SELECT id, path FROM Track ORDER BY id")
	if err != nil {
		return uuid.String, nil, nil, err
	}
	defer rs.Close()
	var rows []scanRow
	ids := []int64{}
	for rs.Next() {
		var id int64
		var path sql.NullString
		if rs.Scan(&id, &path) != nil {
			ids = nil // skipped as before, but the id list is no longer complete
			continue
		}
		if id <= 0 {
			continue
		}
		if ids != nil {
			ids = append(ids, id)
		}
		if path.Valid && path.String != "" {
			rows = append(rows, scanRow{id: id, path: path.String})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].id < rows[j].id })
	return uuid.String, rows, ids, rs.Err()
}

func (s *Server) trackGainBackfillPost(w http.ResponseWriter, r *http.Request) {
	if trackGainRefuse(w) {
		return
	}
	if PerfModeBlocksOptionalServices(s.PerformanceMode()) {
		fail(w, http.StatusConflict, errPerfModeBlocked)
		return
	}
	q := s.trackGainQueue()
	started := s.startBackfill(q)
	code := http.StatusOK // already running: nothing new began
	if started {
		code = http.StatusAccepted
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(q.backfillStatus())
}

func (s *Server) trackGainBackfillGet(w http.ResponseWriter, r *http.Request) {
	if trackGainRefuse(w) {
		return
	}
	respond(w, s.trackGainQueue().backfillStatus())
}

func (s *Server) trackGainBackfillDelete(w http.ResponseWriter, r *http.Request) {
	if trackGainRefuse(w) {
		return
	}
	q := s.trackGainQueue()
	q.stopBackfill()
	respond(w, q.backfillStatus())
}

// trackGainBackfillActive says whether a backfill scans or measures now. It does not make the queue.
func (s *Server) trackGainBackfillActive() bool {
	s.trackGainQMu.Lock()
	q := s.trackGainQ
	s.trackGainQMu.Unlock()
	if q == nil {
		return false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.bf.state == "scanning" || q.bf.state == "running"
}
