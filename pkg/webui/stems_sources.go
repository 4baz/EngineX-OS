package webui

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Cd1s/EngineX-OS/internal/stems"
)

const (
	// stemsSourcesMinGap is the least time between two background scan starts.
	stemsSourcesMinGap = 15 * time.Second
	// stemsSourcesScanTimeout bounds one background scan.
	stemsSourcesScanTimeout = 90 * time.Second
)

// stemsSourceCache holds the per-track "which engine made these stems" labels
// the deck's lists poll. It is filled by a background scan and never by a
// request. The function fields are nil in production and set by tests.
type stemsSourceCache struct {
	mu        sync.Mutex
	version   int
	ready     bool
	libs      map[string]map[string]string // lower-case library UUID -> track id -> tag
	builtSig  string                       // signature the cache was built from
	hasSig    bool
	scanning  bool
	lastStart time.Time
	started   bool

	scan func(ctx context.Context) ([]stems.StemFileInfo, error)
	sig  func() string
	now  func() time.Time
}

// stemsSourcesFromFiles builds the label map from a scan: only rows that name
// one track unambiguously and carry a known engine.
func stemsSourcesFromFiles(files []stems.StemFileInfo) map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, f := range files {
		uuid := strings.ToLower(strings.TrimSpace(f.LibraryUUID))
		if uuid == "" || f.TrackID <= 0 || f.BlockedReason != "" {
			continue
		}
		tag := stems.SourceTag(f)
		if tag == "" {
			continue
		}
		if out[uuid] == nil {
			out[uuid] = map[string]string{}
		}
		out[uuid][strconv.FormatInt(f.TrackID, 10)] = tag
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

func (s *Server) stemsSourcesScanFn(ctx context.Context) ([]stems.StemFileInfo, error) {
	files, _ := s.scanAllStemFiles(ctx)
	return files, ctx.Err()
}

// maybeScan starts one background scan when the signature changed (or no cache
// exists yet), none runs, and the minimum gap since the last start has passed.
func (c *stemsSourceCache) maybeScan(sig string, now time.Time, run func(sig string, started time.Time)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.scanning || (c.hasSig && c.builtSig == sig) {
		return
	}
	if c.started && now.Sub(c.lastStart) < stemsSourcesMinGap {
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
func (c *stemsSourceCache) finish(sig string, files []stems.StemFileInfo, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.scanning = false
	if err != nil {
		return
	}
	next := stemsSourcesFromFiles(files)
	if len(next) == 0 && len(c.libs) > 0 {
		c.builtSig, c.hasSig = sig, true
		return
	}
	if !c.ready || !equalSourceMaps(c.libs, next) {
		c.version++
	}
	c.libs, c.ready = next, true
	c.builtSig, c.hasSig = sig, true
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

// stemsSources serves GET /v1/enginex/stems/sources?since=N to the deck's QML.
// It never scans inline: it answers from the cache and kicks off a background
// refresh when the cheap signature says the stems may have changed.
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
	c.maybeScan(sigFn(), nowFn(), func(sig string, _ time.Time) {
		ctx, cancel := context.WithTimeout(context.Background(), stemsSourcesScanTimeout)
		defer cancel()
		files, err := scanFn(ctx)
		c.finish(sig, files, err)
	})

	c.mu.Lock()
	version, ready := c.version, c.ready
	libs := c.libs
	c.mu.Unlock() // the map is replaced, never mutated, so sharing it is safe
	if since, err := strconv.Atoi(r.URL.Query().Get("since")); err == nil && ready && since == version {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if libs == nil {
		libs = map[string]map[string]string{}
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, map[string]any{"version": version, "ready": ready, "libraries": libs})
}
