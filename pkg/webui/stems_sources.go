package webui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Cd1s/EngineX-OS/internal/stems"
)

const (
	// stemsSourcesMinGap is the least time between two background scan starts.
	stemsSourcesMinGap = 15 * time.Second
	// stemsSourcesMaxGap caps the wait after scans that keep failing.
	stemsSourcesMaxGap = 5 * time.Minute
	// stemsSourcesGapPerScanTime: a scan that took long (many libraries, a slow stick) is not started again sooner than
	// this many times its own duration, so a batch of renders cannot keep the deck's CPU busy with listing folders.
	stemsSourcesGapPerScanTime = 4
	// stemsSourcesScanTimeout bounds one background scan.
	stemsSourcesScanTimeout = 90 * time.Second
)

// errStemsScanIncomplete is what a scan returns when it listed rows but could not read every library (a busy m.db, a
// stick that went away mid-scan). Its rows are used, but the result is not recorded as final, so it is tried again.
var errStemsScanIncomplete = errors.New("a library could not be scanned")

// stemsSourceCache holds the per-track "which engine made these stems" labels
// the deck's lists poll. It is filled by a background scan and never by a
// request. The function fields are nil in production and set by tests.
type stemsSourceCache struct {
	mu        sync.Mutex
	version   int
	epoch     string // names this server process: a bare counter restarts at 1 after a restart and would look unchanged
	ready     bool
	libs      map[string]map[string]string // lower-case library UUID -> track id -> tag
	builtSig  string                       // signature the cache was built from
	hasSig    bool
	scanning  bool
	lastStart time.Time
	started   bool
	lastTook  time.Duration // how long the last finished scan took
	fails     int           // scans in a row that failed or were incomplete

	// mem keeps what made a stem file once the render receipts that said so have rolled over. Only the one running
	// scan touches it (scans never overlap), so it needs no lock of its own.
	mem    *stemSourceMemory
	memDir string

	scan func(ctx context.Context) ([]stems.StemFileInfo, error)
	sig  func() string
	now  func() time.Time
}

// stemsSourcesFromFiles builds the label map from a scan: only rows that name
// one track unambiguously and carry a known engine. When two files belong to
// one track, the newest one is the one in use, whatever order the rows came in.
func stemsSourcesFromFiles(files []stems.StemFileInfo) map[string]map[string]string {
	newest := map[string]map[int64]stems.StemFileInfo{}
	for _, f := range files {
		uuid := strings.ToLower(strings.TrimSpace(f.LibraryUUID))
		if uuid == "" || f.TrackID <= 0 || f.BlockedReason != "" {
			continue
		}
		if newest[uuid] == nil {
			newest[uuid] = map[int64]stems.StemFileInfo{}
		}
		if cur, ok := newest[uuid][f.TrackID]; ok && (cur.MTimeUnix > f.MTimeUnix || (cur.MTimeUnix == f.MTimeUnix && cur.Filename <= f.Filename)) {
			continue
		}
		newest[uuid][f.TrackID] = f
	}
	out := map[string]map[string]string{}
	for uuid, tracks := range newest {
		for id, f := range tracks {
			tag := stems.SourceTag(f)
			if tag == "" {
				continue
			}
			if out[uuid] == nil {
				out[uuid] = map[string]string{}
			}
			out[uuid][strconv.FormatInt(id, 10)] = tag
		}
	}
	return out
}

// stemsSourcesSignature is a cheap fingerprint of what a scan reads: for every
// library its root plus the mtime and size of its Stems directory entry, and
// the render-history file. Stat calls only.
func (s *Server) stemsSourcesSignature() string {
	var b strings.Builder
	stat := func(p string) {
		if fi, err := os.Stat(p); err == nil {
			fmt.Fprintf(&b, "%d:%d;", fi.ModTime().UnixNano(), fi.Size())
		} else {
			b.WriteString("-;")
		}
	}
	for _, lib := range s.stemsLibraries() {
		b.WriteString(lib.LibRoot)
		b.WriteByte('|')
		stat(filepath.Join(lib.LibRoot, "Stems"))
	}
	if dir := s.stemsStateDir(); dir != "" {
		b.WriteString("history|")
		stat(filepath.Join(dir, stems.RenderHistoryName))
	}
	return b.String()
}

// stemsSourcesScanFn lists every library's Stems and applies the label memory. A library whose rows could not be tied
// to a database (its m.db was busy or unreadable) or that could not be scanned at all makes the result incomplete.
func (s *Server) stemsSourcesScanFn(ctx context.Context) ([]stems.StemFileInfo, error) {
	files, _, failed := s.scanAllStemFilesStatus(ctx)
	if err := ctx.Err(); err != nil {
		return files, err
	}
	// A file that names its origin track was looked up in the library's database: when the row still has no database
	// UUID, that database could not be read just now (Engine holds it busy, the stick is going away). A linked database
	// is blocked on purpose, and a file whose name names no track is never looked up.
	incomplete := failed || slices.ContainsFunc(files, func(f stems.StemFileInfo) bool {
		return f.OriginTrackID > 0 && strings.TrimSpace(f.LibraryUUID) == "" && f.BlockedReason == ""
	})
	if dir := s.stemsStateDir(); dir != "" {
		if mem := s.stemsSrc.memory(dir); mem.reconcile(files, !incomplete) {
			mem.save(dir)
		}
	}
	if incomplete {
		return files, errStemsScanIncomplete
	}
	return files, nil
}

// memory returns the label memory of dir, loading it the first time. Only the running scan calls it.
func (c *stemsSourceCache) memory(dir string) *stemSourceMemory {
	if c.mem == nil || c.memDir != dir {
		c.mem, c.memDir = loadStemSourceMemory(dir), dir
	}
	return c.mem
}

// gap is the wait before the next scan may start: the minimum, stretched by how long the last scan took, and doubled
// for every failed or incomplete scan in a row (a library that never becomes readable must not cost a full scan
// every 15 s).
func (c *stemsSourceCache) gap() time.Duration {
	g := max(stemsSourcesMinGap, c.lastTook*stemsSourcesGapPerScanTime)
	for i := 0; i < c.fails && g < stemsSourcesMaxGap; i++ {
		g *= 2
	}
	return min(g, stemsSourcesMaxGap)
}

// maybeScan starts one background scan when the signature changed (or no cache
// exists yet), none runs, and the gap since the last start has passed.
func (c *stemsSourceCache) maybeScan(sig string, now time.Time, run func(sig string, started time.Time)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.scanning || (c.hasSig && c.builtSig == sig) {
		return
	}
	if c.started && now.Sub(c.lastStart) < c.gap() {
		return
	}
	c.scanning, c.started, c.lastStart = true, true, now
	go run(sig, now)
}

// finish stores a completed scan. An error keeps the old cache and the old
// signature, so it is tried again. A scan that found nothing where there were
// labels (a stick pulled mid-scan, every Stems file deleted) keeps the old
// labels, which no row shows without Stems, but still records its signature:
// the next real change of the Stems folders brings a new scan, and a library
// without any Stems is not scanned again every 15 s for nothing.
// An incomplete scan replaces the labels of the libraries it did read, keeps those of the others and is not
// recorded as final, so the rest is read as soon as the gap allows.
func (c *stemsSourceCache) finish(sig string, files []stems.StemFileInfo, err error, took time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.scanning = false
	c.lastTook = took
	partial := errors.Is(err, errStemsScanIncomplete)
	if err != nil && !partial {
		c.fails++
		return
	}
	next := stemsSourcesFromFiles(files)
	switch {
	case partial:
		merged := maps.Clone(c.libs)
		if merged == nil {
			merged = map[string]map[string]string{}
		}
		for uuid, labels := range next {
			merged[uuid] = labels
		}
		next = merged
		c.builtSig, c.hasSig = "", false
		c.fails++
	case len(next) == 0 && len(c.libs) > 0:
		c.builtSig, c.hasSig = sig, true
		c.fails = 0
		return
	default:
		c.builtSig, c.hasSig = sig, true
		c.fails = 0
	}
	if !c.ready || !equalSourceMaps(c.libs, next) {
		c.version++
	}
	c.libs, c.ready = next, true
}

func equalSourceMaps(a, b map[string]map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, av := range a {
		bv, ok := b[k]
		if !ok || !maps.Equal(av, bv) {
			return false
		}
	}
	return true
}

func newStemsSourcesEpoch() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b[:])
}

// stemsSources serves GET /v1/enginex/stems/sources?since=N&epoch=E to the deck's QML.
// It never scans inline: it answers from the cache and kicks off a background
// refresh when the cheap signature says the stems may have changed. The deck
// sends the version and the epoch it holds: "unchanged" (an empty 204) needs both
// to match, so a server that restarted and reached the same version number with
// different labels is not mistaken for the old one. A caller that sends no epoch
// is compared by version alone.
func (s *Server) stemsSources(w http.ResponseWriter, r *http.Request) {
	if rejectCrossOrigin(w, r) {
		return
	}
	c := &s.stemsSrc
	sigFn, nowFn, scanFn := c.sig, c.now, c.scan
	if sigFn == nil {
		sigFn = s.stemsSourcesSignature
	}
	if nowFn == nil {
		nowFn = time.Now
	}
	if scanFn == nil {
		scanFn = s.stemsSourcesScanFn
	}
	c.maybeScan(sigFn(), nowFn(), func(sig string, started time.Time) {
		ctx, cancel := context.WithTimeout(context.Background(), stemsSourcesScanTimeout)
		defer cancel()
		files, err := scanFn(ctx)
		c.finish(sig, files, err, nowFn().Sub(started))
	})

	c.mu.Lock()
	if c.epoch == "" {
		c.epoch = newStemsSourcesEpoch()
	}
	version, epoch, ready := c.version, c.epoch, c.ready
	libs := c.libs
	c.mu.Unlock() // the map is replaced, never mutated, so sharing it is safe
	q := r.URL.Query()
	if since, err := strconv.Atoi(q.Get("since")); err == nil && ready && since == version && (!q.Has("epoch") || q.Get("epoch") == epoch) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if libs == nil {
		libs = map[string]map[string]string{}
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, map[string]any{"version": version, "epoch": epoch, "ready": ready, "libraries": libs})
}
