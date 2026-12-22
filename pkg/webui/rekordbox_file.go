package webui

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Cd1s/EngineX-OS/pkg/bridge"
)

// RekordboxAnalysisRoute serves the analysis rekordbox made of a file, in the form Engine's OfflineAnalyzer emits its
// own, on the UI hook's local socket only. The hook asks for it there, before a rekordbox stick's track is analysed:
// whatever kept its row empty at the load (a slow stick, a read-only library, a build without the row fill), nothing is
// calculated again.
const RekordboxAnalysisRoute = "/v1/enginex/rekordbox/track-analysis"

type rbFileRequest struct {
	File string `json:"file"`          // the audio file Engine loads ("/media/<volume>/Contents/...")
	RGB  bool   `json:"rgb,omitempty"` // the load read the row's analysis and cues; only its colour overview is missing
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
// after its little-endian uint32 length.
//
// What the row says by now does not matter. Engine makes an analysis job in one place (LoadedTrackData::analyze), and for
// a drive's track only when that load read the row without an analysis: a loaded track that read a complete row is
// skipped, and Engine's own "Re-analyze" is for streamed tracks alone and refuses others. A row that is complete at the
// time of the question was filled after that read, by another read of the same track, and asking Engine to calculate it
// again was what made some tracks of a slow stick wait.
func (s *Server) serveRekordboxAnalysis(w http.ResponseWriter, r *http.Request) {
	req, track, ok := s.decodeFileRequest(w, r)
	if !ok {
		return
	}
	// A slow stick: the hook stops waiting, Engine analyses the track itself and stores it without its cues all the same. The
	// answer is still worked out then, for the mark below.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Second)
	defer cancel()
	entry, err := s.buildOnDemandEntry(ctx, track, false)
	if errors.Is(err, bridge.ErrOnDemandNotFound) || errors.Is(err, bridge.ErrOnDemandUUIDMismatch) {
		// The row is not the bridge's: Engine made it itself (the DJ opened the file before the export was read), or
		// the drive has no library of the bridge's at all (it is read-only). Not cached: it is asked for once.
		track.FromExport = true
		var res *bridge.OnDemandResult
		if res, err = s.rbOnDemandBuilder().Build(ctx, track); err == nil {
			entry = &rbOnDemandCacheEntry{res: res}
		}
	}
	logRekordboxGaps(track, entry, err)
	if err != nil {
		writeOnDemandError(w, err)
		return
	}
	_, expf, _, err := s.onDemandEncodings(entry)
	if err != nil {
		writeOnDemandError(w, fmt.Errorf("%w: %v", bridge.ErrOnDemandDegraded, err))
		return
	}
	// Engine holds the track without rekordbox's cues now. Noted before it can store it like that. Without the note Engine
	// has to analyse the track itself: that grid tells write-back later that the cues were never there.
	if !req.RGB && entry.id.importKey > 0 && entry.res.CuesToOwe {
		if err := bridge.NoteCuesOwedOn(entry.id.mount, entry.id.liveUUID, entry.id.engineID); err != nil {
			writeOnDemandError(w, fmt.Errorf("the cues of %s cannot be noted as owed: %w", track.EnginePath, err))
			return
		}
	}
	body := append(make([]byte, 0, 13+len(expf)+len(entry.res.RGB)), "RBXP1"...)
	for _, part := range [][]byte{expf, entry.res.RGB} {
		body = append(binary.LittleEndian.AppendUint32(body, uint32(len(part))), part...)
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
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
