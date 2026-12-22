package webui

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Cd1s/EngineX-OS/pkg/bridge"
)

// RekordboxAnalysisRoute serves the analysis rekordbox made of a file, in the form Engine's OfflineAnalyzer emits its
// own, on the UI hook's local socket only. The hook asks for it there, before a rekordbox stick's track is analysed:
// whatever kept its row empty at the load (a slow stick, a read-only library, a build without the row fill), nothing is
// calculated again.
const RekordboxAnalysisRoute = "/v1/enginex/rekordbox/track-analysis"

type rbFileRequest struct {
	File string `json:"file"`          // the audio file Engine loads ("/media/<volume>/Contents/...")
	RGB  bool   `json:"rgb,omitempty"` // only the overviews are missing: the row has its analysis
}

// fileOnStick is the volume of file and its path as m.db has it ("../Contents/...").
func fileOnStick(file, mediaRoot string) (mount, enginePath string, ok bool) {
	if mediaRoot == "" || !filepath.IsAbs(file) {
		return "", "", false
	}
	rel, err := filepath.Rel(filepath.Clean(mediaRoot), filepath.Clean(file))
	if err != nil {
		return "", "", false
	}
	volume, inside, found := strings.Cut(filepath.ToSlash(rel), "/")
	if !found || inside == "" || volume == ".." {
		return "", "", false
	}
	mount, ok = resolveOnDemandMount(filepath.Join(mediaRoot, volume), "", mediaRoot)
	return mount, "../" + inside, ok
}

// decodeFileRequest reads the request; ok is false when it has been answered with an error.
func (s *Server) decodeFileRequest(w http.ResponseWriter, r *http.Request) (req rbFileRequest, track bridge.OnDemandRequest, ok bool) {
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return req, track, false
	}
	mount, enginePath, found := fileOnStick(req.File, s.onDemandMediaRoot())
	if !found || bridge.Off(mount) {
		w.Header().Set("X-RB-Status", "not_found")
		fail(w, http.StatusNotFound, errors.New("volume not found"))
		return req, track, false
	}
	return req, bridge.OnDemandRequest{Mount: mount, EnginePath: enginePath, EngineKey: -1}, true
}

// serveRekordboxAnalysis answers "RBXP1", then the EXPF body and the RGB overview (empty when the stick has none), each
// after its little-endian uint32 length. 409: the row has an analysis already, so the DJ asked Engine for its own.
func (s *Server) serveRekordboxAnalysis(w http.ResponseWriter, r *http.Request) {
	req, track, ok := s.decodeFileRequest(w, r)
	if !ok {
		return
	}
	entry, analysed, err := s.buildOnDemandEntryChecked(r.Context(), track, false, !req.RGB)
	if errors.Is(err, bridge.ErrOnDemandNotFound) || errors.Is(err, bridge.ErrOnDemandUUIDMismatch) {
		entry, analysed, err = s.rekordboxAnalysisOfFile(r.Context(), track, !req.RGB)
	}
	logRekordboxGaps(track, entry, err)
	if err != nil {
		writeOnDemandError(w, err)
		return
	}
	if entry == nil && analysed {
		w.Header().Set("X-RB-Status", "analysed")
		fail(w, http.StatusConflict, errors.New("the track has an analysis"))
		return
	}
	_, expf, _, err := s.onDemandEncodings(entry)
	if err != nil {
		writeOnDemandError(w, fmt.Errorf("%w: %v", bridge.ErrOnDemandDegraded, err))
		return
	}
	body := append(make([]byte, 0, 13+len(expf)+len(entry.res.RGB)), "RBXP1"...)
	for _, part := range [][]byte{expf, entry.res.RGB} {
		body = append(binary.LittleEndian.AppendUint32(body, uint32(len(part))), part...)
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
}

// rekordboxAnalysisOfFile is the analysis of a file whose row is not the bridge's: Engine made the row itself (the DJ
// opened the file before the export was read), or the drive has no library of the bridge's at all (it is read-only). Not
// cached: such a track is asked for once.
func (s *Server) rekordboxAnalysisOfFile(ctx context.Context, track bridge.OnDemandRequest, skipIfAnalysed bool) (*rbOnDemandCacheEntry, bool, error) {
	if skipIfAnalysed && s.engineRowAnalysed(ctx, track) {
		return nil, true, nil
	}
	track.FromExport = true
	res, err := s.rbOnDemandBuilder().Build(ctx, track)
	if err != nil {
		return nil, false, err
	}
	return &rbOnDemandCacheEntry{res: res}, false, nil
}

// engineRowAnalysed reports that the drive's own library has an analysis of the file: the DJ asks Engine for a new one.
func (s *Server) engineRowAnalysed(ctx context.Context, track bridge.OnDemandRequest) bool {
	mdb := filepath.Join(track.Mount, "Engine Library", "Database2", "m.db")
	if st, err := os.Stat(mdb); err != nil || st.Size() == 0 {
		return false
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: mdb}).String()+"?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(500)")
	if err != nil {
		return false
	}
	defer db.Close()
	var analysed int
	err = db.QueryRowContext(ctx, `SELECT COALESCE(isAnalyzed, 0) FROM Track WHERE path = ? LIMIT 1`, track.EnginePath).Scan(&analysed)
	return err == nil && analysed != 0
}

// logRekordboxGaps says in one line why Engine has to analyse a track of a rekordbox stick, or which of rekordbox's
// files was done without.
func logRekordboxGaps(track bridge.OnDemandRequest, entry *rbOnDemandCacheEntry, err error) {
	switch {
	case errors.Is(err, context.Canceled):
	case err != nil:
		log.Printf("stream-sync: rekordbox's analysis of %s cannot be used: %v", track.EnginePath, err)
	case entry != nil && entry.res != nil && entry.res.Missing != nil:
		log.Printf("stream-sync: rekordbox's analysis of %s is used without %v", track.EnginePath, strings.ReplaceAll(entry.res.Missing.Error(), "\n", "; "))
	}
}
