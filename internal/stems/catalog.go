package stems

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// IndexFilename stores EngineX stems provenance outside Engine Library/Stems/
	// so Engine never sees non-.stems files in Stems/.
	IndexFilename = "enginex-stems-index.json"
	// MapFilename is a human-readable table placed next to m.db / Stems/ so plugging
	// the USB/SD into any computer immediately shows which opaque .stems file maps
	// to which song and which separation engine created it.
	MapFilename = "enginex-stems-map.txt"
	// RenderHistoryName stores recent stems-processor render receipts in StateDir.
	RenderHistoryName = "stems-render-history.json"

	EngineHTDemucs       = "htdemucs"
	EngineOfficial       = "engine"
	EngineHPSS           = "hpss"
	EngineStock          = "stock"
	BackendLocalFallback = "local-fallback"

	provenanceIndexVersion = 1
	maxRenderReceipts      = 64
	fatMTimeToleranceSec   = 2
	receiptWindowSec       = 120
	maxProvenanceTagLen    = 64
	staleTempMaxAge        = 5 * time.Minute
	dbQueryChunkSize       = 400
)

// RenderReceipt records which actual separation engine produced a render.
type RenderReceipt struct {
	ID               string `json:"id,omitempty"`
	Identifier       string `json:"identifier,omitempty"`       // "<libRoot>/<originTrackId> <originDatabaseUuid>" when known
	Engine           string `json:"engine"`                     // canonical: htdemucs | engine | hpss | stock
	Backend          string `json:"backend,omitempty"`          // raw renderer backend id
	RequestedBackend string `json:"requestedBackend,omitempty"` // original remote backend when Fallback=true
	Model            string `json:"model,omitempty"`            // e.g. htdemucs, official, local-stft
	Target           string `json:"target,omitempty"`           // official | auto | lan | server | local
	Host             string `json:"host,omitempty"`             // LAN hostname, redacted endpoint host, or "deck"
	Fallback         bool   `json:"fallback,omitempty"`         // remote renderer fell back to on-deck local separator
	StartedAt        int64  `json:"startedAt,omitempty"`        // unix seconds
	CompletedAt      int64  `json:"completedAt"`                // unix seconds
}

// ProvenanceEntry records the resolved track identity and separation engine
// for a single .stems file in <libRoot>/Stems/.
type ProvenanceEntry struct {
	StemFilename       string `json:"stemFilename"`
	OriginTrackID      int64  `json:"originTrackId,omitempty"`
	OriginDatabaseUUID string `json:"originDatabaseUuid,omitempty"`
	TrackID            int64  `json:"trackId,omitempty"`
	TrackPath          string `json:"trackPath,omitempty"`
	Title              string `json:"title,omitempty"`
	Artist             string `json:"artist,omitempty"`
	Album              string `json:"album,omitempty"`
	Engine             string `json:"engine"`
	Backend            string `json:"backend,omitempty"`
	RequestedBackend   string `json:"requestedBackend,omitempty"`
	Model              string `json:"model,omitempty"`
	Target             string `json:"target,omitempty"`
	Host               string `json:"host,omitempty"`
	Fallback           bool   `json:"fallback,omitempty"`
	CreatedAt          string `json:"createdAt,omitempty"`
	SizeBytes          int64  `json:"sizeBytes"`
	MTimeUnix          int64  `json:"mtimeUnix"`
}

// ProvenanceIndex is persisted as <libRoot>/enginex-stems-index.json.
type ProvenanceIndex struct {
	Version   int                        `json:"version"`
	UpdatedAt string                     `json:"updatedAt"`
	Entries   map[string]ProvenanceEntry `json:"entries"`
}

// StemFileInfo describes one .stems file on disk merged with m.db metadata,
// EngineX provenance, and live playback/open-FD safety status.
type StemFileInfo struct {
	Drive              string `json:"drive"`
	DriveKind          string `json:"driveKind,omitempty"`
	LibraryRoot        string `json:"libraryRoot"`
	Filename           string `json:"filename"`
	OriginTrackID      int64  `json:"originTrackId,omitempty"`
	OriginDatabaseUUID string `json:"originDatabaseUuid,omitempty"`
	TrackID            int64  `json:"trackId,omitempty"`
	Title              string `json:"title,omitempty"`
	Artist             string `json:"artist,omitempty"`
	Album              string `json:"album,omitempty"`
	TrackPath          string `json:"trackPath,omitempty"`
	Resolved           bool   `json:"resolved"`
	// LibraryUUID is the databaseUuid of the m.db the stem lives in (the current
	// library, not the origin of a copied track). Renderable is true only when
	// the stem resolved to a Track row of that very database, so that
	// (LibraryUUID, TrackID) names one track without guessing.
	LibraryUUID      string `json:"libraryUuid,omitempty"`
	Renderable       bool   `json:"renderable"`
	SizeBytes        int64  `json:"sizeBytes"`
	MTimeUnix        int64  `json:"mtimeUnix"`
	Engine           string `json:"engine"`
	Backend          string `json:"backend,omitempty"`
	RequestedBackend string `json:"requestedBackend,omitempty"`
	Model            string `json:"model,omitempty"`
	Target           string `json:"target,omitempty"`
	Host             string `json:"host,omitempty"`
	Fallback         bool   `json:"fallback,omitempty"`
	EngineLabel      string `json:"engineLabel"`
	CreatedAt        string `json:"createdAt,omitempty"`
	InUse            bool   `json:"inUse"`
	Playing          bool   `json:"playing"`
}

// TrackMeta holds read-only track metadata resolved from m.db or fallback maps.
type TrackMeta struct {
	TrackID            int64
	OriginTrackID      int64
	OriginDatabaseUUID string
	Title              string
	Artist             string
	Album              string
	TrackPath          string
}

// ScanOptions configures ScanLibrary.
type ScanOptions struct {
	LibraryRoot       string
	DriveName         string
	DriveKind         string
	DriveRoot         string // mount root for making track paths drive-relative when applicable
	Receipts          []RenderReceipt
	ForceReceipts     map[string]RenderReceipt // explicit per-file receipts bypassing existing index entries
	WriteMap          bool                     // refresh enginex-stems-index.json and enginex-stems-map.txt when changed
	Now               time.Time
	CheckInUse        func(fullPath string, info StemFileInfo) (inUse, playing bool)
	FallbackTrackMeta func(info StemFileInfo) (TrackMeta, bool)
}

// IsSafeStemFilename reports whether name is a single plain .stems filename
// with no path separators, traversal components, control characters, or
// non-.stems extensions (such as .stems_temp).
func IsSafeStemFilename(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.HasPrefix(name, "._") {
		return false
	}
	if strings.ContainsAny(name, `/\`) {
		return false
	}
	if filepath.Base(name) != name {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return strings.HasSuffix(strings.ToLower(name), ".stems")
}

// ParseStemFilename parses Engine OS's "<originTrackId> <originDatabaseUuid>.stems"
// naming convention. Returns ok=false for non-.stems or non-standard names.
func ParseStemFilename(name string) (originTrackID int64, originUUID string, ok bool) {
	if !IsSafeStemFilename(name) {
		return 0, "", false
	}
	base := name[:len(name)-len(".stems")]
	idPart, uuidPart, found := strings.Cut(base, " ")
	if !found {
		return 0, "", false
	}
	id, err := strconv.ParseInt(strings.TrimSpace(idPart), 10, 64)
	if err != nil || id <= 0 {
		return 0, "", false
	}
	uuidPart = strings.TrimSpace(uuidPart)
	if uuidPart == "" {
		return 0, "", false
	}
	return id, uuidPart, true
}

// SanitizeProvenanceTag strips control characters, trims whitespace, and caps
// untrusted remote backend/model/target labels to maxProvenanceTagLen runes.
func SanitizeProvenanceTag(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var b strings.Builder
	count := 0
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			continue
		}
		if r == '|' {
			r = '/'
		}
		b.WriteRune(r)
		count++
		if count >= maxProvenanceTagLen {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// NormalizeEngine maps backend/engine strings onto canonical identifiers
// aligned with EngineX stems backends (htdemucs, engine, hpss, stock).
func NormalizeEngine(raw string) string {
	clean := strings.ToLower(SanitizeProvenanceTag(raw))
	switch clean {
	case "", "stock", "unknown", "untracked":
		return EngineStock
	case "htdemucs", "demucs", "neural":
		return EngineHTDemucs
	case "engine", "official", "official-engine", "enginedj":
		return EngineOfficial
	case "hpss", "local", "local-stft", "local-fallback", "on-deck", "deck":
		return EngineHPSS
	default:
		return clean
	}
}

// EngineLabel formats a concise human-readable engine/provenance label.
func EngineLabel(engine, model, target, host string, fallback bool) string {
	eng := NormalizeEngine(engine)
	var base string
	switch eng {
	case EngineHTDemucs:
		base = "htdemucs"
		if model != "" && !strings.EqualFold(model, "htdemucs") {
			base += " / " + model
		}
	case EngineOfficial:
		base = "Engine (Official)"
	case EngineHPSS:
		base = "On Deck (hpss)"
	case EngineStock:
		return "Stock / Unknown"
	default:
		base = eng
	}
	var loc string
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "lan":
		if host != "" && host != "deck" {
			loc = "LAN: " + host
		} else {
			loc = "LAN"
		}
	case "server":
		if host != "" && host != "deck" {
			loc = "Server: " + host
		} else {
			loc = "Server"
		}
	case "official":
		if eng != EngineOfficial {
			loc = "Official"
		}
	}
	if loc != "" {
		base += " (" + loc + ")"
	}
	if fallback {
		base += " +deck fallback"
	}
	return base
}

// RedactHost strips scheme credentials, paths, and query parameters from an
// endpoint URL so provenance files never leak secrets.
func RedactHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.Contains(raw, "://") {
		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			return u.Host
		}
	}
	if at := strings.LastIndex(raw, "@"); at >= 0 {
		raw = raw[at+1:]
	}
	if i := strings.IndexAny(raw, "/?#"); i >= 0 {
		raw = raw[:i]
	}
	return strings.TrimSpace(raw)
}

// AppendRenderReceipt appends r to <stateDir>/stems-render-history.json,
// keeping the newest maxRenderReceipts entries atomically.
func normalizeReceipt(r RenderReceipt) RenderReceipt {
	if r.Fallback {
		if r.RequestedBackend == "" && r.Backend != "" && !strings.EqualFold(r.Backend, BackendLocalFallback) {
			r.RequestedBackend = SanitizeProvenanceTag(r.Backend)
		}
		r.Engine = EngineHPSS
		r.Backend = BackendLocalFallback
		if r.Model == "" || strings.EqualFold(r.Model, EngineHTDemucs) {
			r.Model = "local-stft"
		}
	} else {
		r.Engine = NormalizeEngine(cmp.Or(r.Engine, r.Backend))
		r.Backend = SanitizeProvenanceTag(cmp.Or(r.Backend, r.Engine))
	}
	r.RequestedBackend = SanitizeProvenanceTag(r.RequestedBackend)
	r.Model = SanitizeProvenanceTag(r.Model)
	r.Target = SanitizeProvenanceTag(r.Target)
	r.Host = SanitizeProvenanceTag(RedactHost(r.Host))
	return r
}

func AppendRenderReceipt(stateDir string, r RenderReceipt) error {
	stateDir = strings.TrimSpace(stateDir)
	if stateDir == "" {
		return nil
	}
	r = normalizeReceipt(r)
	if r.CompletedAt == 0 {
		r.CompletedAt = time.Now().UTC().Unix()
	}
	if r.StartedAt == 0 || r.StartedAt > r.CompletedAt {
		r.StartedAt = r.CompletedAt
	}
	lockPath := filepath.Join(stateDir, ".enginex-stems-history.lock")
	return withFileLock(lockPath, func() error {
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			return err
		}
		existing := LoadRenderReceipts(stateDir)
		existing = append(existing, r)
		if len(existing) > maxRenderReceipts {
			existing = existing[len(existing)-maxRenderReceipts:]
		}
		data, err := json.MarshalIndent(existing, "", "  ")
		if err != nil {
			return err
		}
		return writeFileAtomic(filepath.Join(stateDir, RenderHistoryName), append(data, '\n'), 0o644)
	})
}

// LoadRenderReceipts reads <stateDir>/stems-render-history.json. Missing or
// unreadable files return nil cleanly.
func LoadRenderReceipts(stateDir string) []RenderReceipt {
	stateDir = strings.TrimSpace(stateDir)
	if stateDir == "" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(stateDir, RenderHistoryName))
	if err != nil {
		return nil
	}
	var out []RenderReceipt
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	return out
}

// LoadProvenanceIndex reads <libRoot>/enginex-stems-index.json.
func LoadProvenanceIndex(libRoot string) (ProvenanceIndex, error) {
	idx := ProvenanceIndex{
		Version: provenanceIndexVersion,
		Entries: map[string]ProvenanceEntry{},
	}
	b, err := os.ReadFile(filepath.Join(libRoot, IndexFilename))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return idx, nil
		}
		return idx, err
	}
	if err := json.Unmarshal(b, &idx); err != nil {
		return ProvenanceIndex{
			Version: provenanceIndexVersion,
			Entries: map[string]ProvenanceEntry{},
		}, err
	}
	if idx.Entries == nil {
		idx.Entries = map[string]ProvenanceEntry{}
	}
	if idx.Version == 0 {
		idx.Version = provenanceIndexVersion
	}
	return idx, nil
}

// ScanLibrary scans <opts.LibraryRoot>/Stems/*.stems, resolves track metadata
// read-only from Database2/m.db, reconciles provenance with
// enginex-stems-index.json and recent render receipts, and optionally writes
// enginex-stems-index.json + enginex-stems-map.txt when changed.
func ScanLibrary(ctx context.Context, opts ScanOptions) ([]StemFileInfo, error) {
	if opts.LibraryRoot == "" {
		return nil, nil
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	stemsDir := filepath.Join(opts.LibraryRoot, "Stems")
	if err := VerifyStemsDir(opts.LibraryRoot, stemsDir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	dirEntries, err := os.ReadDir(stemsDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}

	type diskStem struct {
		name      string
		fullPath  string
		sizeBytes int64
		mtimeUnix int64
	}
	var onDisk []diskStem
	for _, de := range dirEntries {
		name := de.Name()
		if !IsSafeStemFilename(name) {
			continue
		}
		if de.Type()&os.ModeSymlink != 0 || de.IsDir() {
			continue
		}
		fi, err := de.Info()
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		onDisk = append(onDisk, diskStem{
			name:      name,
			fullPath:  filepath.Join(stemsDir, name),
			sizeBytes: fi.Size(),
			mtimeUnix: fi.ModTime().UTC().Unix(),
		})
	}

	idx, _ := LoadProvenanceIndex(opts.LibraryRoot)
	neededIDs := make([]int64, 0, len(onDisk))
	for _, d := range onDisk {
		if oid, _, ok := ParseStemFilename(d.name); ok && oid > 0 {
			neededIDs = append(neededIDs, oid)
		}
	}
	dbLookup := loadTrackMetadataReadOnly(ctx, opts.LibraryRoot, opts.DriveRoot, neededIDs)

	files := make([]StemFileInfo, 0, len(onDisk))
	for _, d := range onDisk {
		originID, originUUID, parsed := ParseStemFilename(d.name)
		info := StemFileInfo{
			Drive:              opts.DriveName,
			DriveKind:          opts.DriveKind,
			LibraryRoot:        opts.LibraryRoot,
			Filename:           d.name,
			OriginTrackID:      originID,
			OriginDatabaseUUID: originUUID,
			SizeBytes:          d.sizeBytes,
			MTimeUnix:          d.mtimeUnix,
			Engine:             EngineStock,
		}
		if dbLookup != nil {
			info.LibraryUUID = dbLookup.dbUUID
		}
		if parsed {
			if tm, ok := dbLookup.resolve(originID, originUUID); ok {
				info.Renderable = tm.TrackID > 0 && dbLookup.dbUUID != ""
				info.TrackID = tm.TrackID
				info.Title = tm.Title
				info.Artist = tm.Artist
				info.Album = tm.Album
				info.TrackPath = tm.TrackPath
				info.Resolved = true
			}
		}
		if (!info.Resolved || (info.Title == "" && info.Artist == "")) && opts.FallbackTrackMeta != nil {
			if tm, ok := opts.FallbackTrackMeta(info); ok {
				if info.TrackID == 0 && tm.TrackID > 0 {
					info.TrackID = tm.TrackID
				}
				if info.Title == "" {
					info.Title = tm.Title
				}
				if info.Artist == "" {
					info.Artist = tm.Artist
				}
				if info.Album == "" {
					info.Album = tm.Album
				}
				if info.TrackPath == "" {
					info.TrackPath = tm.TrackPath
				}
				if info.Title != "" || info.TrackPath != "" {
					info.Resolved = true
				}
			}
		}

		// Reconcile provenance:
		// 1. Explicit forced receipt (from RecordProvenance / RecordProvenanceBatch)
		//    always replaces prior provenance cleanly without double writes.
		// 2. Indexed entry when size & mtime still match (2s FAT32 tolerance), EXCEPT
		//    a previously "stock" entry can be upgraded if a matching non-stock receipt
		//    arrives within the 120s receipt window.
		// 3. Matching render receipt from recent history.
		// 4. Default to stock/unknown.
		applyReceipt := func(rec RenderReceipt) {
			rec = normalizeReceipt(rec)
			info.Engine = rec.Engine
			info.Backend = rec.Backend
			info.RequestedBackend = rec.RequestedBackend
			info.Model = rec.Model
			info.Target = rec.Target
			info.Host = rec.Host
			info.Fallback = rec.Fallback
			ts := rec.CompletedAt
			if ts == 0 {
				ts = d.mtimeUnix
			}
			info.CreatedAt = time.Unix(ts, 0).UTC().Format(time.RFC3339)
		}
		if forced, ok := opts.ForceReceipts[d.name]; ok {
			applyReceipt(forced)
		} else if prev, ok := idx.Entries[d.name]; ok && sameFileStamp(prev.SizeBytes, prev.MTimeUnix, d.sizeBytes, d.mtimeUnix) {
			prevEngine := NormalizeEngine(cmp.Or(prev.Engine, prev.Backend))
			// Preserve stored metadata if m.db is temporarily unreadable/locked.
			if !info.Resolved && (prev.Title != "" || prev.TrackPath != "") {
				info.TrackID = cmp.Or(info.TrackID, prev.TrackID)
				info.Title = cmp.Or(info.Title, prev.Title)
				info.Artist = cmp.Or(info.Artist, prev.Artist)
				info.Album = cmp.Or(info.Album, prev.Album)
				info.TrackPath = cmp.Or(info.TrackPath, prev.TrackPath)
				info.Resolved = true
			}
			if prevEngine == EngineStock {
				if rec, rok := matchReceipt(opts.Receipts, opts.LibraryRoot, d.name, d.mtimeUnix); rok && normalizeReceipt(rec).Engine != EngineStock {
					applyReceipt(rec)
				} else {
					info.Engine = EngineStock
					info.CreatedAt = cmp.Or(prev.CreatedAt, time.Unix(d.mtimeUnix, 0).UTC().Format(time.RFC3339))
				}
			} else {
				info.Engine = prevEngine
				info.Backend = SanitizeProvenanceTag(prev.Backend)
				info.RequestedBackend = SanitizeProvenanceTag(prev.RequestedBackend)
				info.Model = SanitizeProvenanceTag(prev.Model)
				info.Target = SanitizeProvenanceTag(prev.Target)
				info.Host = SanitizeProvenanceTag(RedactHost(prev.Host))
				info.Fallback = prev.Fallback
				info.CreatedAt = prev.CreatedAt
			}
		} else if rec, ok := matchReceipt(opts.Receipts, opts.LibraryRoot, d.name, d.mtimeUnix); ok {
			applyReceipt(rec)
		} else {
			info.Engine = EngineStock
			info.CreatedAt = time.Unix(d.mtimeUnix, 0).UTC().Format(time.RFC3339)
		}
		info.EngineLabel = EngineLabel(info.Engine, info.Model, info.Target, info.Host, info.Fallback)

		if opts.CheckInUse != nil {
			info.InUse, info.Playing = opts.CheckInUse(d.fullPath, info)
		}
		files = append(files, info)
	}

	sort.Slice(files, func(i, j int) bool {
		if files[i].MTimeUnix != files[j].MTimeUnix {
			return files[i].MTimeUnix > files[j].MTimeUnix
		}
		return files[i].Filename < files[j].Filename
	})

	if opts.WriteMap {
		_ = SaveProvenanceIndexAndMap(opts.LibraryRoot, files, now)
	}
	return files, nil
}

// SaveProvenanceIndexAndMap writes <libRoot>/enginex-stems-index.json and
// <libRoot>/enginex-stems-map.txt atomically ONLY if content actually changed.
// Neither file is placed inside Stems/.
func SaveProvenanceIndexAndMap(libRoot string, files []StemFileInfo, now time.Time) error {
	if libRoot == "" {
		return nil
	}
	pm := procLockFor(filepath.Join(libRoot, IndexFilename))
	pm.Lock()
	defer pm.Unlock()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	entries := make(map[string]ProvenanceEntry, len(files))
	for _, f := range files {
		entries[f.Filename] = ProvenanceEntry{
			StemFilename:       f.Filename,
			OriginTrackID:      f.OriginTrackID,
			OriginDatabaseUUID: f.OriginDatabaseUUID,
			TrackID:            f.TrackID,
			TrackPath:          f.TrackPath,
			Title:              f.Title,
			Artist:             f.Artist,
			Album:              f.Album,
			Engine:             NormalizeEngine(f.Engine),
			Backend:            SanitizeProvenanceTag(f.Backend),
			RequestedBackend:   SanitizeProvenanceTag(f.RequestedBackend),
			Model:              SanitizeProvenanceTag(f.Model),
			Target:             SanitizeProvenanceTag(f.Target),
			Host:               SanitizeProvenanceTag(RedactHost(f.Host)),
			Fallback:           f.Fallback,
			CreatedAt:          f.CreatedAt,
			SizeBytes:          f.SizeBytes,
			MTimeUnix:          f.MTimeUnix,
		}
	}

	sweepStaleTempFiles(libRoot, now, staleTempMaxAge)
	idxPath := filepath.Join(libRoot, IndexFilename)
	mapPath := filepath.Join(libRoot, MapFilename)
	prevIdx, prevErr := LoadProvenanceIndex(libRoot)
	idxExists := true
	if _, err := os.Stat(idxPath); errors.Is(err, fs.ErrNotExist) {
		idxExists = false
	}
	mapExists := true
	if _, err := os.Stat(mapPath); errors.Is(err, fs.ErrNotExist) {
		mapExists = false
	}

	// Avoid creating empty files on drives that have never had stems.
	if len(entries) == 0 && !idxExists && !mapExists {
		return nil
	}

	sameEntries := prevErr == nil && idxExists && equalProvenanceEntries(prevIdx.Entries, entries)
	if !sameEntries {
		next := ProvenanceIndex{
			Version:   provenanceIndexVersion,
			UpdatedAt: now.UTC().Format(time.RFC3339),
			Entries:   entries,
		}
		b, err := json.MarshalIndent(next, "", "  ")
		if err != nil {
			return err
		}
		if err := writeFileAtomic(idxPath, append(b, '\n'), 0o644); err != nil {
			return err
		}
	}

	wantMap := FormatMapText(files, now)
	if !mapExists || !sameMapBody(mapPath, wantMap) {
		if err := writeFileAtomic(mapPath, []byte(wantMap), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// RecordProvenance stamps a newly rendered stem file with explicit provenance
// and refreshes <libRoot>/enginex-stems-index.json and enginex-stems-map.txt.
func RecordProvenance(ctx context.Context, opts ScanOptions, stemFilename string, receipt RenderReceipt) ([]StemFileInfo, error) {
	return RecordProvenanceBatch(ctx, opts, map[string]RenderReceipt{stemFilename: receipt})
}

// RecordProvenanceBatch stamps multiple newly rendered stem files in a single
// library scan and single atomic index/map write (preventing N-times flash wear).
func RecordProvenanceBatch(ctx context.Context, opts ScanOptions, updates map[string]RenderReceipt) ([]StemFileInfo, error) {
	if len(updates) == 0 {
		opts.WriteMap = true
		return ScanLibrary(ctx, opts)
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	stemsDir := filepath.Join(opts.LibraryRoot, "Stems")
	if err := VerifyStemsDir(opts.LibraryRoot, stemsDir); err != nil {
		return nil, err
	}
	forced := make(map[string]RenderReceipt, len(updates))
	for stemFilename, receipt := range updates {
		if !IsSafeStemFilename(stemFilename) {
			return nil, fmt.Errorf("invalid stem filename: %q", stemFilename)
		}
		fullPath := filepath.Join(stemsDir, stemFilename)
		fi, err := os.Lstat(fullPath)
		if err != nil {
			return nil, err
		}
		if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
			return nil, fmt.Errorf("stem target must be a regular file: %q", stemFilename)
		}
		receipt = normalizeReceipt(receipt)
		receipt.Identifier = filepath.Join(opts.LibraryRoot, strings.TrimSuffix(stemFilename, filepath.Ext(stemFilename)))
		if receipt.CompletedAt == 0 {
			receipt.CompletedAt = fi.ModTime().UTC().Unix()
		}
		forced[stemFilename] = receipt
	}
	opts.ForceReceipts = forced
	opts.WriteMap = true
	opts.Now = now
	return ScanLibrary(ctx, opts)
}

// FormatMapText builds the human-readable Engine Library/enginex-stems-map.txt.
func FormatMapText(files []StemFileInfo, now time.Time) string {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	var totalBytes int64
	for _, f := range files {
		totalBytes += f.SizeBytes
	}
	var b strings.Builder
	b.WriteString("# EngineX OS Stems File Map\n")
	fmt.Fprintf(&b, "# Updated: %s\n", now.UTC().Format(time.RFC3339))
	b.WriteString("# Stems Folder: Engine Library/Stems/\n")
	fmt.Fprintf(&b, "# Total: %d stem file(s) (%s)\n", len(files), formatBytes(totalBytes))
	b.WriteString("#\n")
	if len(files) == 0 {
		b.WriteString("# (No .stems files on this drive)\n")
		return b.String()
	}
	b.WriteString("# STEM FILENAME | ENGINE | SIZE | MODIFIED (UTC) | TRACK | SOURCE PATH\n")
	for _, f := range files {
		track := formatTrackDisplay(f.Artist, f.Title, f.TrackPath, f.Filename)
		srcPath := f.TrackPath
		if srcPath == "" {
			srcPath = "(unresolved)"
		}
		eng := f.EngineLabel
		if eng == "" {
			eng = EngineLabel(f.Engine, f.Model, f.Target, f.Host, f.Fallback)
		}
		mod := time.Unix(f.MTimeUnix, 0).UTC().Format("2006-01-02 15:04:05")
		fmt.Fprintf(&b, "%s | %s | %s | %s | %s | %s\n",
			sanitizeMapField(f.Filename),
			sanitizeMapField(eng),
			formatBytes(f.SizeBytes),
			mod,
			sanitizeMapField(track),
			sanitizeMapField(srcPath),
		)
	}
	return b.String()
}

func sanitizeMapField(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '|':
			b.WriteByte('/')
		case r == '\r' || r == '\n' || r == '\t':
			b.WriteByte(' ')
		case r < 0x20 || r == 0x7f:
			// Strip non-printable ASCII control characters (including ANSI ESC).
			continue
		default:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

func formatTrackDisplay(artist, title, trackPath, filename string) string {
	artist = strings.TrimSpace(artist)
	title = strings.TrimSpace(title)
	switch {
	case artist != "" && title != "":
		return artist + " - " + title
	case title != "":
		return title
	case artist != "":
		return artist
	case trackPath != "":
		return filepath.Base(trackPath)
	default:
		return "(unresolved: " + filename + ")"
	}
}

func formatBytes(n int64) string {
	const (
		kib = 1024
		mib = 1024 * kib
		gib = 1024 * mib
	)
	switch {
	case n >= gib:
		return fmt.Sprintf("%.2f GiB", float64(n)/float64(gib))
	case n >= mib:
		return fmt.Sprintf("%.1f MiB", float64(n)/float64(mib))
	case n >= kib:
		return fmt.Sprintf("%.1f KiB", float64(n)/float64(kib))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func sameFileStamp(szA, mtA, szB, mtB int64) bool {
	if szA != szB {
		return false
	}
	diff := mtA - mtB
	if diff < 0 {
		diff = -diff
	}
	return diff <= fatMTimeToleranceSec
}

func matchReceipt(receipts []RenderReceipt, libRoot, stemFilename string, mtimeUnix int64) (RenderReceipt, bool) {
	if len(receipts) == 0 {
		return RenderReceipt{}, false
	}
	stemBase := strings.TrimSuffix(stemFilename, filepath.Ext(stemFilename))
	wantIdent := filepath.Clean(filepath.Join(libRoot, stemBase))

	// Pass 1: exact stem identifier match (prefer newest).
	for i := len(receipts) - 1; i >= 0; i-- {
		r := receipts[i]
		if r.Identifier == "" {
			continue
		}
		cand := filepath.Clean(strings.TrimSuffix(r.Identifier, ".stems"))
		if cand == wantIdent || strings.EqualFold(filepath.Base(cand), stemBase) {
			if r.CompletedAt == 0 || receiptTimeMatches(r, mtimeUnix) {
				return r, true
			}
		}
	}

	// Pass 2: timestamp window match for untagged receipts (e.g. stems-processor
	// wrote a receipt without knowing the track identifier). Never cross-match a
	// receipt explicitly bound to a different track identifier.
	bestIdx := -1
	bestDelta := int64(1<<62 - 1)
	for i := len(receipts) - 1; i >= 0; i-- {
		r := receipts[i]
		if r.Identifier != "" {
			continue
		}
		if !receiptTimeMatches(r, mtimeUnix) {
			continue
		}
		delta := mtimeUnix - r.CompletedAt
		if delta < 0 {
			delta = -delta
		}
		if delta < bestDelta {
			bestDelta = delta
			bestIdx = i
		}
	}
	if bestIdx >= 0 {
		return receipts[bestIdx], true
	}
	return RenderReceipt{}, false
}

func receiptTimeMatches(r RenderReceipt, mtimeUnix int64) bool {
	if r.CompletedAt <= 0 {
		return false
	}
	start := r.StartedAt
	if start <= 0 || start > r.CompletedAt {
		start = r.CompletedAt - receiptWindowSec
	}
	return mtimeUnix >= start-fatMTimeToleranceSec && mtimeUnix <= r.CompletedAt+receiptWindowSec
}

func equalProvenanceEntries(a, b map[string]ProvenanceEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok || va != vb {
			return false
		}
	}
	return true
}

func sameMapBody(path, want string) bool {
	got, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return stripUpdatedLine(string(got)) == stripUpdatedLine(want)
}

func stripUpdatedLine(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if strings.HasPrefix(l, "# Updated: ") {
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// VerifyStemsDir ensures <libRoot>/Stems exists as a real directory (never a
// symlink) and that resolving it stays directly beneath EvalSymlinks(libRoot).
func VerifyStemsDir(libRoot, stemsDir string) error {
	fi, err := os.Lstat(stemsDir)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return errors.New("stems directory must not be a symlink")
	}
	evalLib, err := filepath.EvalSymlinks(libRoot)
	if err != nil {
		return err
	}
	evalStems, err := filepath.EvalSymlinks(stemsDir)
	if err != nil {
		return err
	}
	if evalStems != filepath.Join(evalLib, "Stems") {
		return errors.New("stems directory escapes library root")
	}
	return nil
}

func sweepStaleTempFiles(dir string, now time.Time, maxAge time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, ".enginex-stems-") || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		if e.IsDir() || e.Type()&os.ModeSymlink != 0 {
			continue
		}
		fi, err := e.Info()
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		if now.Sub(fi.ModTime()) >= maxAge {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".enginex-stems-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		// FAT32/exFAT ignores chmod; ignore permission-change errors on non-POSIX mounts.
		_ = err
	}
	if err := tmp.Sync(); err != nil {
		// Some virtual/network filesystems reject fsync; ignore non-fatal errors.
		_ = err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	ok = true
	return nil
}

// ReadLibraryUUID returns the lower-cased databaseUuid of <libRoot>/Database2/m.db,
// opened strictly read-only, or "" when it cannot be read.
func ReadLibraryUUID(ctx context.Context, libRoot string) string {
	mdb := filepath.Join(libRoot, "Database2", "m.db")
	if _, err := os.Stat(mdb); err != nil {
		return ""
	}
	if !slices.Contains(sql.Drivers(), "sqlite") {
		return ""
	}
	dsn := (&url.URL{Scheme: "file", Path: mdb}).String() + "?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(500)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return ""
	}
	defer db.Close()
	var u sql.NullString
	if err := db.QueryRowContext(ctx, `SELECT uuid FROM Information LIMIT 1`).Scan(&u); err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(u.String))
}

type trackLookup struct {
	dbUUID   string
	byOrigin map[string]TrackMeta
	byLocal  map[string]TrackMeta
	byID     map[int64]TrackMeta
}

func (l *trackLookup) resolve(originID int64, originUUID string) (TrackMeta, bool) {
	if l == nil {
		return TrackMeta{}, false
	}
	normUUID := strings.ToLower(strings.TrimSpace(originUUID))
	key := fmt.Sprintf("%d %s", originID, normUUID)
	if tm, ok := l.byOrigin[key]; ok {
		return tm, true
	}
	if tm, ok := l.byLocal[key]; ok {
		return tm, true
	}
	if l.dbUUID != "" && (normUUID == "" || strings.EqualFold(normUUID, l.dbUUID)) {
		if tm, ok := l.byID[originID]; ok {
			return tm, true
		}
	}
	return TrackMeta{}, false
}

// loadTrackMetadataReadOnly opens <libRoot>/Database2/m.db strictly read-only.
// It never creates or modifies m.db, and degrades gracefully if the sqlite
// driver is absent, m.db does not exist, or Engine holds an exclusive lock.
func loadTrackMetadataReadOnly(ctx context.Context, libRoot, driveRoot string, neededIDs []int64) *trackLookup {
	if len(neededIDs) == 0 {
		return nil
	}
	mdb := filepath.Join(libRoot, "Database2", "m.db")
	if _, err := os.Stat(mdb); err != nil {
		return nil
	}
	if !slices.Contains(sql.Drivers(), "sqlite") {
		return nil
	}
	dsn := (&url.URL{Scheme: "file", Path: mdb}).String() + "?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(500)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil
	}
	defer db.Close()

	l := &trackLookup{
		byOrigin: map[string]TrackMeta{},
		byLocal:  map[string]TrackMeta{},
		byID:     map[int64]TrackMeta{},
	}
	var dbUUID sql.NullString
	_ = db.QueryRowContext(ctx, `SELECT uuid FROM Information LIMIT 1`).Scan(&dbUUID)
	l.dbUUID = strings.ToLower(strings.TrimSpace(dbUUID.String))

	// Deduplicate requested track/origin IDs and query only those rows in bounded
	// chunks (avoiding full-table scans of large 50k-track USB libraries).
	uniq := make([]int64, 0, len(neededIDs))
	seen := make(map[int64]struct{}, len(neededIDs))
	for _, id := range neededIDs {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	if len(uniq) == 0 {
		return l
	}

	for start := 0; start < len(uniq); start += dbQueryChunkSize {
		end := start + dbQueryChunkSize
		if end > len(uniq) {
			end = len(uniq)
		}
		chunk := uniq[start:end]
		ph := strings.Repeat("?,", len(chunk))
		ph = ph[:len(ph)-1]
		args := make([]any, 0, len(chunk)*2)
		for _, id := range chunk {
			args = append(args, id)
		}
		for _, id := range chunk {
			args = append(args, id)
		}
		query := `
			SELECT id,
			       IFNULL(originTrackId, 0),
			       IFNULL(originDatabaseUuid, ''),
			       IFNULL(title, ''),
			       IFNULL(artist, ''),
			       IFNULL(album, ''),
			       IFNULL(path, ''),
			       IFNULL(filename, '')
			FROM Track
			WHERE id IN (` + ph + `) OR originTrackId IN (` + ph + `)
		`
		rows, err := db.QueryContext(ctx, query, args...)
		if err != nil {
			continue
		}
		for rows.Next() {
			var (
				id, originID int64
				originUUID   string
				title        string
				artist       string
				album        string
				relPath      string
				filename     string
			)
			if err := rows.Scan(&id, &originID, &originUUID, &title, &artist, &album, &relPath, &filename); err != nil {
				continue
			}
			resolvedPath := resolveDBTrackPath(libRoot, driveRoot, relPath, filename)
			tm := TrackMeta{
				TrackID:            id,
				OriginTrackID:      originID,
				OriginDatabaseUUID: strings.TrimSpace(originUUID),
				Title:              strings.TrimSpace(title),
				Artist:             strings.TrimSpace(artist),
				Album:              strings.TrimSpace(album),
				TrackPath:          resolvedPath,
			}
			if originID > 0 && tm.OriginDatabaseUUID != "" {
				l.byOrigin[fmt.Sprintf("%d %s", originID, strings.ToLower(tm.OriginDatabaseUUID))] = tm
			}
			if id > 0 && l.dbUUID != "" {
				l.byLocal[fmt.Sprintf("%d %s", id, l.dbUUID)] = tm
			}
			if id > 0 {
				l.byID[id] = tm
			}
		}
		_ = rows.Close()
	}
	return l
}

func resolveDBTrackPath(libRoot, driveRoot, relPath, filename string) string {
	relPath = strings.TrimSpace(relPath)
	if relPath == "" {
		return strings.TrimSpace(filename)
	}
	abs := relPath
	if !filepath.IsAbs(abs) {
		abs = filepath.Clean(filepath.Join(libRoot, filepath.FromSlash(relPath)))
	} else {
		abs = filepath.Clean(abs)
	}
	if driveRoot != "" {
		cleanDrive := filepath.Clean(driveRoot)
		if rel, err := filepath.Rel(cleanDrive, abs); err == nil && rel != "." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".." {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(abs)
}
