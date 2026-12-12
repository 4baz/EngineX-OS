package webui

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Cd1s/EngineX-OS/pkg/analyzer"
	"github.com/Cd1s/EngineX-OS/pkg/resourceguard"
)

// The single-track analyzer service for the Engine hook (first-load takeover). The contract is
// docs/design/analyzer-choice/INTERFACE.md, which the hook lane (lane/analyzer-choice) carries: a
// mode-0600 Unix HTTP socket, one JSON request, one EXPF reply (or a short JSON error), one request
// per connection, never an Engine database write. Clients that opt into v1.1 with
// X-EngineX-Analyzer: 1.1 receive chunked records containing progressive native overview blocks
// followed by the same EXPF v1 body.
const (
	// AnalyzerTrackRoute is the only route on the analyzer socket.
	AnalyzerTrackRoute = "/v1/enginex/analyzer/track"
	// DefaultAnalyzerSock is the hook's local socket.
	DefaultAnalyzerSock = "/run/enginex/analyzer.sock"

	analyzerSockEnv      = "ENGINEX_ANALYZER_SOCK"
	analyzerMaxRequest   = 8 << 10
	analyzerMaxErrorBody = 1 << 10
	analyzerStreamHeader = "X-EngineX-Analyzer"
	analyzerStreamValue  = "1.1"
)

// Variables only so tests can shrink them to force a 408; production never changes them.
var (
	analyzerMinTimeout = 20 * time.Second // floor of the derived deadline
	analyzerMaxTimeout time.Duration      // optional test cap; production leaves the duration uncapped
	// analyzerLoadSlotWait is how long a deck load waits for a busy analysis slot before it answers 503, so that the
	// deck analyzes the track itself at once. It never waits out its whole deadline.
	analyzerLoadSlotWait = time.Second
	// analyzeTrackProgress is the v1.1 analysis; a variable only so a test can make it fail after the first record.
	analyzeTrackProgress = (*Jobs).AnalyzeTrackNativeProgress
)

// analyzerWriteGrace is how long past the analysis deadline the reply may still take to write. A client that
// stops reading cannot hold the one analysis slot longer than that: every write on its connection fails then.
const analyzerWriteGrace = time.Second

// analyzerDeadline is the analysis deadline. A nonzero timeout_ms is the caller's value. Zero derives
// it from the track length as max(20 s, duration*0.10 + 20 s). The watchdog around the decoder helper
// handles stalled native decoders, so long tracks are allowed to finish instead of falling back after
// an artificial global ceiling. analyzerMaxTimeout remains a test-only override.
func analyzerDeadline(durationSec float64, timeoutMS int) time.Duration {
	if timeoutMS > 0 {
		d := time.Duration(timeoutMS) * time.Millisecond
		if analyzerMaxTimeout > 0 {
			d = min(d, analyzerMaxTimeout)
		}
		return d
	}
	if math.IsNaN(durationSec) || durationSec < 0 {
		durationSec = 0
	}
	d := time.Duration(durationSec*0.10*float64(time.Second)) + analyzerMinTimeout
	if analyzerMaxTimeout > 0 {
		d = min(d, analyzerMaxTimeout)
	}
	return max(analyzerMinTimeout, d)
}

// estimateAnalyzerDuration is a cheap, header-only length estimate (seconds) used only to size the
// deadline: exact for PCM WAV, otherwise from the file size at a low typical bitrate, so it errs
// toward a longer deadline. The bitrates are the low end of what DJs play: 128 kbit/s lossy (192
// kbit/s made a 128 kbit/s mix look a third shorter, and cut its deadline by that much) and 320
// kbit/s FLAC/ALAC. Uncompressed PCM is never below about 640 kbit/s.
func estimateAnalyzerDuration(path string, size int64) float64 {
	if strings.EqualFold(filepath.Ext(path), ".wav") {
		if d := wavDuration(path); d > 0 {
			return d
		}
	}
	rate := 16000.0 // lossy: 128 kbit/s
	switch strings.ToLower(filepath.Ext(path)) {
	case ".flac", ".alac":
		rate = 40000 // lossless compressed: 320 kbit/s
	case ".wav", ".aif", ".aiff", ".aifc":
		rate = 80000 // uncompressed: about 640 kbit/s
	}
	return float64(size) / rate
}

func wavDuration(path string) float64 {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	var hdr [12]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil || string(hdr[:4]) != "RIFF" || string(hdr[8:12]) != "WAVE" {
		return 0
	}
	var byteRate float64
	for i := 0; i < 64; i++ {
		var ck [8]byte
		if _, err := io.ReadFull(f, ck[:]); err != nil {
			return 0
		}
		n := int64(binary.LittleEndian.Uint32(ck[4:]))
		switch string(ck[:4]) {
		case "fmt ":
			var b [16]byte
			if n < 16 {
				return 0
			}
			if _, err := io.ReadFull(f, b[:]); err != nil {
				return 0
			}
			byteRate = float64(binary.LittleEndian.Uint32(b[8:12]))
			n -= 16
		case "data":
			if byteRate <= 0 {
				return 0
			}
			if st, err := f.Stat(); err == nil && n > st.Size() {
				n = st.Size() // streamed or damaged header
			}
			return float64(n) / byteRate
		}
		if _, err := f.Seek(n+n&1, io.SeekCurrent); err != nil {
			return 0
		}
	}
	return 0
}

type analyzerTrackRequest struct {
	Library    string `json:"library"`
	TrackID    int64  `json:"track_id"`
	Path       string `json:"path"`
	SampleRate int    `json:"sample_rate"`
	Format     string `json:"format"`
	Source     string `json:"source"`
	TimeoutMS  int    `json:"timeout_ms"`
}

type analyzerService struct {
	mu   sync.Mutex
	srv  *http.Server
	ln   net.Listener
	sock string
	wg   sync.WaitGroup
	sem  chan struct{} // one analysis at a time: the service runs at background priority
	g    *resourceguard.Guard
}

func (s *Server) resolveAnalyzerSockPath() string {
	if p := strings.TrimSpace(s.cfg.AnalyzerSock); p != "" {
		if p == "-" || strings.EqualFold(p, "off") {
			return ""
		}
		return p
	}
	if p := strings.TrimSpace(os.Getenv(analyzerSockEnv)); p != "" {
		if p == "-" || strings.EqualFold(p, "off") {
			return ""
		}
		return p
	}
	if testing.Testing() {
		return ""
	}
	return DefaultAnalyzerSock
}

func (s *Server) startAnalyzerService() {
	sock := s.resolveAnalyzerSockPath()
	if sock == "" || s.jobs == nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(sock), 0o755); err != nil {
		log.Printf("stream-sync: analyzer mkdir %s: %v", filepath.Dir(sock), err)
		return
	}
	if st, err := os.Lstat(sock); err == nil {
		if st.Mode()&os.ModeSocket == 0 {
			log.Printf("stream-sync: analyzer refusing non-socket path %s", sock)
			return
		}
		_ = os.Remove(sock)
	}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		log.Printf("stream-sync: analyzer listen %s: %v", sock, err)
		return
	}
	if err := os.Chmod(sock, 0o600); err != nil {
		log.Printf("stream-sync: analyzer chmod %s: %v; refusing insecure socket", sock, err)
		_ = ln.Close()
		_ = os.Remove(sock)
		return
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+AnalyzerTrackRoute, s.serveAnalyzerTrack)
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: time.Second,
		ReadTimeout:       time.Second,
		WriteTimeout:      0, // the request context carries the duration-scaled deadline
		IdleTimeout:       time.Second,
	}
	srv.SetKeepAlivesEnabled(false) // one response per connection
	guard := s.jobs.p.Guard
	if guard == nil {
		guard = resourceguard.New(resourceguard.DefaultConfig())
	}
	svc := &analyzerService{srv: srv, ln: ln, sock: sock, sem: make(chan struct{}, 1), g: guard}
	s.analyzerMu.Lock()
	s.analyzer = svc
	s.analyzerMu.Unlock()
	svc.wg.Add(1)
	go func() {
		defer svc.wg.Done()
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
			log.Printf("stream-sync: analyzer serve %s: %v", sock, err)
		}
	}()
}

func (s *Server) stopAnalyzerService() {
	s.analyzerMu.Lock()
	svc := s.analyzer
	s.analyzer = nil
	s.analyzerMu.Unlock()
	if svc == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	_ = svc.srv.Shutdown(ctx)
	cancel()
	_ = svc.srv.Close()
	svc.wg.Wait()
	if st, err := os.Lstat(svc.sock); err == nil && st.Mode()&os.ModeSocket != 0 {
		_ = os.Remove(svc.sock)
	}
}

func analyzerFail(w http.ResponseWriter, code int, msg string) {
	if len(msg) > analyzerMaxErrorBody-64 {
		msg = msg[:analyzerMaxErrorBody-64]
	}
	b, _ := json.Marshal(map[string]string{"error": msg})
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Connection", "close")
	w.WriteHeader(code)
	_, _ = w.Write(b)
}

// analyzerRoots are the volumes the service may read audio from: the media root (USB and SD
// drives) and /data (downloaded and cached streaming files).
func (s *Server) analyzerRoots() []string {
	var out []string
	for _, r := range append([]string{s.mediaRoot(), "/data"}, s.cfg.AnalyzerRoots...) {
		if r = strings.TrimSpace(r); r == "" {
			continue
		}
		if abs, err := filepath.EvalSymlinks(r); err == nil {
			r = abs
		}
		out = append(out, filepath.Clean(r))
	}
	return out
}

func within(roots []string, p string) bool {
	for _, r := range roots {
		if pathWithin(r, p) {
			return true
		}
	}
	return false
}

// serveAnalyzerTrack analyzes one track with the selected analyzer and replies with an EXPF body.
// A reply other than 200 always means "let stock Engine analyze it": the hook fails open.
func (s *Server) serveAnalyzerTrack(w http.ResponseWriter, r *http.Request) {
	s.analyzerMu.Lock()
	svc := s.analyzer
	s.analyzerMu.Unlock()
	if svc == nil || s.jobs == nil {
		analyzerFail(w, http.StatusServiceUnavailable, "analyzer unavailable")
		return
	}
	var req analyzerTrackRequest
	body, err := io.ReadAll(io.LimitReader(r.Body, analyzerMaxRequest+1))
	if err != nil || len(body) > analyzerMaxRequest || json.Unmarshal(body, &req) != nil {
		analyzerFail(w, http.StatusUnprocessableEntity, "bad request")
		return
	}
	if req.Source != "engine-load" && req.Source != "explicit-analyze" {
		analyzerFail(w, http.StatusUnprocessableEntity, "unknown source")
		return
	}
	started := time.Now()
	// The analyzer is chosen once, here, from one read of the setting, and the whole request follows it: a load
	// admitted as BeatGridX is answered by BeatGridX even if the setting changes meanwhile. A v1.1 client gets the
	// progressive stream only from BeatGridX (the blocks are its overview model); with Engine selected an explicit
	// Analyze is answered the v1 way, with Engine's own analysis, as a v1 client would be.
	useBGX := s.jobs.beatGridXSelected()
	// With Engine selected EngineX does not analyze loads: stock Engine does, unchanged.
	if req.Source == "engine-load" && !useBGX {
		analyzerFail(w, http.StatusConflict, "the analysis engine is Engine")
		return
	}
	streamV11 := useBGX && strings.TrimSpace(r.Header.Get(analyzerStreamHeader)) == analyzerStreamValue
	roots := s.analyzerRoots()
	file, code, msg := checkAnalyzerFile(req.Path, roots)
	if code != 0 {
		analyzerFail(w, code, msg)
		return
	}
	var size int64
	if st, err := os.Stat(file); err == nil {
		size = st.Size()
	}
	timeout := analyzerDeadline(estimateAnalyzerDuration(file, size), req.TimeoutMS)
	ctx, cancel := context.WithDeadline(r.Context(), started.Add(timeout))
	defer cancel()
	// The analysis deadline bounds the analysis; the connection's write deadline bounds the reply, which is written
	// while the slot is held (the v1.1 records even while the analysis runs). Without it a reader that stops reading
	// blocks a write, and with it the slot, past the deadline for as long as it likes.
	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(started.Add(timeout + analyzerWriteGrace)); err != nil {
		log.Printf("stream-sync: analyzer write deadline: %v", err)
		analyzerFail(w, http.StatusInternalServerError, "write deadline unavailable")
		return
	}
	if code, msg = s.checkAnalyzerRow(ctx, req, file, roots); code != 0 {
		analyzerFail(w, code, msg)
		return
	}
	// A deck load waits for a busy slot (another deck's load, an explicit Analyze) only briefly: the deck's own
	// analysis then starts at once, instead of after the whole deadline spent waiting. An explicit Analyze waits.
	var slotWait time.Duration
	if req.Source == "engine-load" {
		slotWait = analyzerLoadSlotWait
	}
	release, code, msg := takeAnalyzerSlot(ctx, svc.sem, slotWait)
	if code != 0 {
		analyzerFail(w, code, msg)
		return
	}
	defer release()
	if req.Source == "engine-load" {
		// Folder and playlist Analyze give way while a deck load holds the slot: both run on the same guarded core.
		s.analyzerDeckLoads.Add(1)
		defer s.analyzerDeckLoads.Add(-1)
	}
	var out *NativeTrackAnalysis
	var writeStream func(byte, []byte) error
	// Once the v1.1 stream has started, its status and its first records are on the wire: a failure can no longer
	// be answered with a JSON error, which would land after the binary records. The connection is closed instead,
	// so the client sees a stream without its final record and without the closing chunk, and falls back to stock.
	streamStarted := false
	fail := func(code int, msg string) {
		if streamStarted {
			log.Printf("stream-sync: analyzer %s: closing the stream: %s", filepath.Base(file), msg)
			panic(http.ErrAbortHandler)
		}
		analyzerFail(w, code, msg)
	}
	if streamV11 {
		if _, ok := w.(http.Flusher); !ok {
			analyzerFail(w, http.StatusInternalServerError, "streaming response unavailable")
			return
		}
		writeStream = func(kind byte, payload []byte) error {
			if len(payload) == 0 || len(payload) > expfMaxBytes {
				return errors.New("invalid streaming analyzer record")
			}
			if !streamStarted {
				w.Header().Set("Content-Type", "application/x-enginex-expf-stream")
				w.Header().Set("Connection", "close")
				w.WriteHeader(http.StatusOK)
				streamStarted = true
			}
			var frame [5]byte
			binary.LittleEndian.PutUint32(frame[:4], uint32(len(payload)+1))
			frame[4] = kind
			if _, err := w.Write(frame[:]); err != nil {
				return err
			}
			if _, err := w.Write(payload); err != nil {
				return err
			}
			return rc.Flush()
		}
	}
	runErr := svc.g.Run(ctx, func(t *resourceguard.Throttle) error {
		var e error
		if streamV11 {
			out, e = analyzeTrackProgress(s.jobs, file, t, func(block []byte) error {
				return writeStream(1, block)
			})
		} else {
			out, e = s.jobs.analyzeTrackNative(file, t, useBGX)
		}
		return e
	})
	switch {
	case runErr == nil:
	case errors.Is(runErr, context.DeadlineExceeded) || ctx.Err() == context.DeadlineExceeded:
		fail(http.StatusRequestTimeout, "analysis deadline exceeded")
		return
	case errors.Is(runErr, context.Canceled):
		fail(http.StatusServiceUnavailable, "analysis canceled")
		return
	case errors.Is(runErr, analyzer.ErrUnsupportedAudio) || strings.Contains(runErr.Error(), "unsupported audio format") || strings.Contains(runErr.Error(), "no native stream decoder"):
		fail(http.StatusUnprocessableEntity, "unsupported audio")
		return
	case errors.Is(runErr, errNoGrid):
		// Nothing invented reaches the deck: with no grid found, the deck analyzes the track itself.
		fail(http.StatusUnprocessableEntity, "no beat grid found")
		return
	case strings.Contains(runErr.Error(), "ffmpeg failed") || strings.Contains(runErr.Error(), "enginex-avdec failed"):
		// A decoder that cannot open a supported-container file, such as HE-AAC on
		// the stock libav build, is an immediate stock-Engine fallback.
		fail(http.StatusUnprocessableEntity, "unsupported audio")
		return
	default:
		log.Printf("stream-sync: analyzer %s: %v", filepath.Base(file), runErr)
		fail(http.StatusInternalServerError, "analysis failed")
		return
	}
	reply, err := out.EncodeEXPF()
	if err != nil {
		log.Printf("stream-sync: analyzer %s: %v", filepath.Base(file), err)
		fail(http.StatusInternalServerError, "invalid native result")
		return
	}
	if streamV11 {
		if err := writeStream(2, reply); err != nil {
			fail(http.StatusInternalServerError, "writing the final record: "+err.Error())
		}
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(reply))) // the hook does not de-chunk: no Transfer-Encoding
	w.Header().Set("Connection", "close")
	if _, err := w.Write(reply); err != nil {
		// A short body under a Content-Length: close the connection rather than leave the client waiting for the rest.
		log.Printf("stream-sync: analyzer %s: writing the reply: %v", filepath.Base(file), err)
		panic(http.ErrAbortHandler)
	}
	if err := rc.Flush(); err != nil {
		log.Printf("stream-sync: analyzer %s: writing the reply: %v", filepath.Base(file), err)
		panic(http.ErrAbortHandler)
	}
}

// takeAnalyzerSlot takes the one analysis slot (the service runs one analysis at a time, at
// background priority) and says why it could not.
//
// A free slot is taken without waiting, and a deadline that has already passed then answers 408
// every time. A select over the slot and ctx.Done() picks at random when both are ready, so the same
// expired request used to answer 503 or 408 by chance. Only a request that finds the slot busy waits
// for it: it answers 503 ("analyzer busy") if its own deadline ends first, or after maxWait when that is
// positive. release frees the slot.
func takeAnalyzerSlot(ctx context.Context, sem chan struct{}, maxWait time.Duration) (release func(), code int, msg string) {
	select {
	case sem <- struct{}{}:
	default:
		var limit <-chan time.Time
		if maxWait > 0 {
			timer := time.NewTimer(maxWait)
			defer timer.Stop()
			limit = timer.C
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			return nil, http.StatusServiceUnavailable, "analyzer busy"
		case <-limit:
			return nil, http.StatusServiceUnavailable, "analyzer busy"
		}
	}
	release = func() { <-sem }
	if err := ctx.Err(); err != nil {
		release()
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, http.StatusRequestTimeout, "analysis deadline exceeded"
		}
		return nil, http.StatusServiceUnavailable, "analysis canceled"
	}
	return release, 0, ""
}

// checkAnalyzerFile resolves path and refuses anything that is not a regular audio file under an
// approved root, symlinks that leave the roots included.
func checkAnalyzerFile(path string, roots []string) (string, int, string) {
	path = strings.TrimSpace(path)
	if path == "" || !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return "", http.StatusUnprocessableEntity, "path must be absolute"
	}
	resolved, err := filepath.EvalSymlinks(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", http.StatusNotFound, "track not found"
	}
	if err != nil {
		return "", http.StatusUnprocessableEntity, "unsafe path"
	}
	if !within(roots, resolved) {
		return "", http.StatusUnprocessableEntity, "path is outside the media and data roots"
	}
	st, err := os.Stat(resolved)
	if err != nil {
		return "", http.StatusNotFound, "track not found"
	}
	if !st.Mode().IsRegular() {
		return "", http.StatusUnprocessableEntity, "not a regular file"
	}
	if !analyzer.IsAudioExt(resolved) {
		return "", http.StatusUnprocessableEntity, "unsupported format"
	}
	return resolved, 0, ""
}

// ownerLibrary returns the Engine Library folder that holds file: the nearest ancestor volume
// folder, inside the approved roots, with Engine Library/Database2/m.db. "" when there is none.
func ownerLibrary(file string, roots []string) string {
	for dir := filepath.Dir(file); within(roots, dir); {
		lib := filepath.Join(dir, "Engine Library")
		if st, err := os.Stat(filepath.Join(lib, "Database2", "m.db")); err == nil && st.Mode().IsRegular() {
			return lib
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

// checkAnalyzerRow reads the track's row, read-only, and refuses (409) any track that already has
// an analysis from Engine or a rekordbox export, or whose grid is locked or edited. It never writes.
func (s *Server) checkAnalyzerRow(ctx context.Context, req analyzerTrackRequest, file string, roots []string) (int, string) {
	lib := strings.TrimSpace(req.Library)
	if lib == "" {
		// `library` is optional in the request, but the row guard is not: without it the owning
		// Engine Library is found from the file's own path. A file no library holds is refused
		// (404), which leaves it to stock Engine, rather than analyzed unchecked.
		if lib = ownerLibrary(file, roots); lib == "" {
			return http.StatusNotFound, "library not found"
		}
	}
	lib = filepath.Clean(lib)
	if resolved, err := filepath.EvalSymlinks(lib); err == nil {
		lib = resolved
	}
	if !strings.EqualFold(filepath.Base(lib), "Engine Library") || !within(roots, lib) {
		return http.StatusUnprocessableEntity, "bad library"
	}
	dbPath := filepath.Join(lib, "Database2", "m.db")
	if st, err := os.Stat(dbPath); err != nil || !st.Mode().IsRegular() {
		return http.StatusNotFound, "library not found"
	}
	dsn := (&url.URL{Scheme: "file", Path: dbPath}).String() + "?mode=ro&_pragma=busy_timeout(1500)&_pragma=query_only(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return http.StatusInternalServerError, "library unreadable"
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	// Engine 5.4.0 writes pdbImportKey=0 (not NULL) on every row it adds itself, so only a positive key
	// marks a rekordbox-converted row; "IS NOT NULL" refused every row a real deck had created (409).
	const cols = `COALESCE(t.isAnalyzed,0), COALESCE(t.pdbImportKey,0) > 0, COALESCE(t.isBeatGridLocked,0),
 COALESCE((SELECT p.thirdPartySourceId IS NOT NULL FROM PerformanceData p WHERE p.trackId=t.id),0), COALESCE(t.path,'')`
	var analyzed, rekordbox, locked, thirdParty bool
	var stored string
	if req.TrackID > 0 {
		err = db.QueryRowContext(ctx, `SELECT `+cols+` FROM Track t WHERE t.id=?`, req.TrackID).Scan(&analyzed, &rekordbox, &locked, &thirdParty, &stored)
	} else {
		rel, relErr := filepath.Rel(lib, file)
		if relErr != nil {
			return 0, ""
		}
		err = db.QueryRowContext(ctx, `SELECT `+cols+` FROM Track t WHERE t.path=?`, filepath.ToSlash(rel)).Scan(&analyzed, &rekordbox, &locked, &thirdParty, &stored)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, "" // not in the library yet: a new track
		}
	}
	if ctx.Err() != nil {
		return http.StatusRequestTimeout, "analysis deadline exceeded"
	}
	if errors.Is(err, sql.ErrNoRows) {
		return http.StatusNotFound, "track not found"
	}
	if err != nil {
		return http.StatusInternalServerError, "library unreadable"
	}
	if req.TrackID > 0 && !storedPathIsFile(lib, shadowDataRoot, stored, file) {
		return http.StatusUnprocessableEntity, "path does not belong to the track"
	}
	if analyzed || rekordbox || locked || thirdParty {
		return http.StatusConflict, "the track already has an analysis, or a locked or edited grid"
	}
	return 0, ""
}

// storedPathIsFile reports whether a Track row's stored path names file (already resolved, symlinks included). Each
// form a row can hold has exactly one base, so a row can never name two files:
//   - absolute: the path itself. It is authoritative; nothing is derived from the requested file's own path, so a
//     row for one drive's file never accepts the same relative name on another drive.
//   - "../..." relative to the Engine Library folder (lib). A path that climbs out of the volume and continues
//     with "data/downloads/" is Engine's streaming download, spelled from whatever depth the drive had when the
//     row was written: its one base is the deck's data root (dataRoot/downloads/...).
//   - any other relative path: relative to the volume root (the Engine Library folder's parent).
//
// The other plausible reading of a relative path (the Engine Library folder for a volume-root path, the folder the
// "../" run reaches for a download) is still checked: when it names a different existing file, the row is
// ambiguous and refused. Engine can store a download without the extension the file on disk has; that still names
// the same file. A row with no file path (empty, or a streaming:// URI) names no file, so a request that pairs it
// with a file is refused: the deck then analyzes the track itself.
func storedPathIsFile(lib, dataRoot, stored, file string) bool {
	stored = strings.ReplaceAll(strings.TrimSpace(stored), "\\", "/")
	if stored == "" || strings.Contains(stored, "://") || strings.ContainsRune(stored, 0) {
		return false
	}
	var cand string
	var alts []string
	switch native := filepath.FromSlash(stored); {
	case filepath.IsAbs(native):
		cand = filepath.Clean(native)
	case strings.HasPrefix(stored, "../"):
		cand = filepath.Join(lib, native)
		up, rest := 0, stored
		for strings.HasPrefix(rest, "../") {
			up, rest = up+1, strings.TrimLeft(rest[3:], "/")
		}
		// Two "../" leave the volume (lib's parent's parent).
		if dl, ok := strings.CutPrefix(rest, "data/downloads/"); ok && up >= 2 && dataRoot != "" {
			sub := filepath.Clean(filepath.FromSlash(dl))
			if !filepath.IsLocal(sub) {
				return false
			}
			cand, alts = filepath.Join(dataRoot, "downloads", sub), []string{cand}
		}
	default:
		cand, alts = filepath.Join(filepath.Dir(lib), native), []string{filepath.Join(lib, native)}
	}
	if storedFile(cand, file) != file {
		return false
	}
	for _, a := range alts {
		if f := storedFile(a, file); f != "" && f != file {
			return false // the same row names another existing file too
		}
	}
	return true
}

// storedFile resolves a candidate path from a Track row to the existing file it names, symlinks followed, or "".
// A download (named by its 40-hex SHA-1) stored without its extension names the same path plus the extension of the
// requested file.
func storedFile(c, file string) string {
	if resolved, err := filepath.EvalSymlinks(c); err == nil {
		if st, err := os.Stat(resolved); err == nil && st.Mode().IsRegular() {
			return resolved
		}
	}
	if ext := filepath.Ext(file); ext != "" && isHex40Lower(filepath.Base(c)) {
		if resolved, err := filepath.EvalSymlinks(c + ext); err == nil {
			return resolved
		}
	}
	return ""
}
