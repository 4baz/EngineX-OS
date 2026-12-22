package webui

import (
	"fmt"
	"net/http"
	"strconv"
)

// RekordboxWaveRoute serves rekordbox's own detail waveform of the file a deck loads, on the UI hook's local socket
// only. The hook fills Engine's large waveform with it, so that it is whole at once.
const RekordboxWaveRoute = "/v1/enginex/rekordbox/track-wave"

func (s *Server) serveRekordboxWave(w http.ResponseWriter, r *http.Request) {
	_, track, ok := s.decodeFileRequest(w, r)
	if !ok {
		return
	}
	wave, err := s.rbOnDemandBuilder().Wave(r.Context(), track)
	if err != nil {
		writeOnDemandError(w, err)
		return
	}
	body := wave.Encode()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("X-RB-Timing-Ms", fmt.Sprintf("%.2f", wave.ReadMS))
	_, _ = w.Write(body)
}
