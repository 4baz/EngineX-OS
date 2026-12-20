package webui

// Web Console import of the Traktor data embedded in MP3 files (#505). Off by default. Niche
// features get no deck-screen controls, so the switch, the per-drive or per-folder import and its
// report live in the Web Console only. The audio files are only read; the import writes the
// drive's Engine library (or queues the edit while Engine has it open, enginedb.ImportTraktor).

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Cd1s/EngineX-OS/pkg/enginedb"
	"github.com/Cd1s/EngineX-OS/pkg/traktor"
)

// traktorSettings is traktor-import.json in the UI directory.
type traktorSettings struct {
	Enabled bool   `json:"enabled"`
	Slots   string `json:"slots"` // "after-grid" (default) or "buttons"
}

var (
	traktorSettingsMu sync.Mutex
	traktorImportMu   sync.Mutex // one import at a time
	// traktorImportBudget bounds one request; a larger drive continues with the next one (the
	// record skips what is done).
	traktorImportBudget = 10 * time.Minute
)

const traktorPace = 2 * time.Millisecond

func (s *Server) traktorSettingsPath() string { return filepath.Join(s.uiDir(), "traktor-import.json") }

func (s *Server) loadTraktorSettings() traktorSettings {
	traktorSettingsMu.Lock()
	defer traktorSettingsMu.Unlock()
	v := traktorSettings{Slots: string(traktor.SlotsAfterGrid)}
	if b, err := readState(s.traktorSettingsPath()); err == nil {
		_ = json.Unmarshal(b, &v)
	}
	v.Slots = string(traktor.ParseSlotMode(v.Slots))
	return v
}

func (s *Server) handleTraktorSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		respond(w, s.loadTraktorSettings())
	case http.MethodPost:
		var v traktorSettings
		if !input(w, r, &v) {
			return
		}
		if v.Slots != "" && v.Slots != string(traktor.SlotsAfterGrid) && v.Slots != string(traktor.SlotsButtons) {
			fail(w, http.StatusBadRequest, errors.New("slots must be after-grid or buttons"))
			return
		}
		v.Slots = string(traktor.ParseSlotMode(v.Slots))
		traktorSettingsMu.Lock()
		err := saveState(s.traktorSettingsPath(), v)
		traktorSettingsMu.Unlock()
		if err != nil {
			fail(w, http.StatusInternalServerError, err)
			return
		}
		respond(w, v)
	default:
		w.Header().Set("Allow", "GET, POST")
		fail(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}

type traktorImportResponse struct {
	Drive  string `json:"drive"`
	DryRun bool   `json:"dryRun,omitempty"`
	enginedb.TraktorReport
}

// handleTraktorImport runs one import: ?drive=<name>[&folder=<path on the drive>][&preview=1]
// [&overwrite=1]. The report says what was imported, queued or skipped, and why.
func (s *Server) handleTraktorImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		fail(w, http.StatusMethodNotAllowed, errors.New("POST required"))
		return
	}
	set := s.loadTraktorSettings()
	if !set.Enabled {
		fail(w, http.StatusConflict, errors.New("the Traktor import is turned off"))
		return
	}
	if PerfModeBlocksOptionalServices(s.PerformanceMode()) {
		fail(w, http.StatusConflict, errPerfModeBlocked)
		return
	}
	q := r.URL.Query()
	driveDir, err := validateDrive(s.mediaRoot(), strings.TrimSpace(q.Get("drive")))
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	if st, err := os.Stat(driveDir); err != nil || !st.IsDir() {
		fail(w, http.StatusNotFound, errors.New("drive not found"))
		return
	}
	opts := enginedb.TraktorOptions{
		SlotMode:  traktor.ParseSlotMode(set.Slots),
		Overwrite: q.Get("overwrite") == "1",
		DryRun:    q.Get("preview") == "1",
		Budget:    traktorImportBudget,
		Pace:      traktorPace,
	}
	if folder := strings.TrimSpace(q.Get("folder")); folder != "" {
		if !filepath.IsAbs(folder) {
			folder = filepath.Join(driveDir, folder)
		}
		folder = filepath.Clean(folder)
		if rel, err := filepath.Rel(driveDir, folder); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			fail(w, http.StatusBadRequest, errors.New("the folder is not on this drive"))
			return
		}
		opts.Folder = folder
	}
	if !opts.DryRun && (s.readOnlyMediaAlways() || isDriveReadOnly(driveDir)) {
		fail(w, http.StatusForbidden, errors.New("read-only media: the import cannot be saved on this drive"))
		return
	}
	if !traktorImportMu.TryLock() {
		fail(w, http.StatusTooManyRequests, errors.New("an import is already running"))
		return
	}
	defer traktorImportMu.Unlock()
	rep, err := enginedb.ImportTraktor(r.Context(), driveDir, opts)
	if err != nil {
		code := http.StatusConflict
		if isReadOnlyFSError(err) {
			code = http.StatusForbidden
		}
		fail(w, code, err)
		return
	}
	respond(w, traktorImportResponse{Drive: filepath.Base(driveDir), DryRun: opts.DryRun, TraktorReport: rep})
}
