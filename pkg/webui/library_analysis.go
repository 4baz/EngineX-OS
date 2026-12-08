package webui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Cd1s/EngineX-OS/pkg/analyzer"
	"github.com/Cd1s/EngineX-OS/pkg/enginedb"
	"github.com/Cd1s/EngineX-OS/pkg/providers"
	"github.com/Cd1s/EngineX-OS/pkg/resourceguard"
)

const libraryAnalyzeRoute = "/v1/enginex/library/analyze"

const (
	maxLibraryAnalysisJobs    = 100
	maxLibraryAnalysisHistory = 100
	maxAnalysisWalkDepth      = 16
	maxAnalysisVisited        = 10000
)

type existingLibraryAnalyzer interface {
	Root() string
	ExistingTrackAnalyzed(context.Context, string) (bool, error)
	PrepareExisting(context.Context, string, analyzer.Options) (*analyzer.PreparedAnalysis, error)
	CommitExisting(context.Context, *analyzer.PreparedAnalysis, analyzer.Options) (int64, *analyzer.Result, bool, error)
}

type libraryAnalyzeRequest struct {
	Path  string `json:"path"`
	Force bool   `json:"force"`
}

type libraryAnalyzeStatus struct {
	ID        string   `json:"id"`
	Path      string   `json:"path"`
	State     string   `json:"state"`
	Current   string   `json:"current,omitempty"`
	Progress  float64  `json:"progress"`
	Total     int      `json:"total"`
	Completed int      `json:"completed"`
	Analyzed  int      `json:"analyzed"`
	Skipped   int      `json:"skipped"`
	Errors    []string `json:"errors,omitempty"`
	Error     string   `json:"error,omitempty"`
}

type libraryAnalyzeJob struct {
	mu     sync.Mutex
	status libraryAnalyzeStatus
}

type libraryAnalysisManager struct {
	ctx    context.Context
	cancel context.CancelFunc
	sem    chan struct{}
	wg     sync.WaitGroup
	mu     sync.Mutex
	jobs   map[string]*libraryAnalyzeJob
	order  []string
	active int
}

func newLibraryAnalysisManager() *libraryAnalysisManager {
	ctx, cancel := context.WithCancel(context.Background())
	return &libraryAnalysisManager{ctx: ctx, cancel: cancel, sem: make(chan struct{}, 1), jobs: make(map[string]*libraryAnalyzeJob)}
}

func (m *libraryAnalysisManager) close() {
	if m == nil {
		return
	}
	m.cancel()
	m.wg.Wait()
}

func (m *libraryAnalysisManager) create(path string) (*libraryAnalyzeJob, libraryAnalyzeStatus, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active >= maxLibraryAnalysisJobs {
		return nil, libraryAnalyzeStatus{}, false
	}
	id := providers.RandomID()
	j := &libraryAnalyzeJob{status: libraryAnalyzeStatus{ID: id, Path: path, State: "queued"}}
	m.jobs[id] = j
	m.order = append(m.order, id)
	m.active++
	return j, j.status, true
}

func (m *libraryAnalysisManager) finish(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active > 0 {
		m.active--
	}
	finished := 0
	for _, jobID := range m.order {
		if job := m.jobs[jobID]; job != nil {
			job.mu.Lock()
			state := job.status.State
			job.mu.Unlock()
			if state == "done" || state == "done-with-errors" || state == "error" || state == "canceled" {
				finished++
			}
		}
	}
	for finished > maxLibraryAnalysisHistory && len(m.order) > 0 {
		id := m.order[0]
		m.order = m.order[1:]
		job := m.jobs[id]
		if job == nil {
			continue
		}
		job.mu.Lock()
		terminal := job.status.State == "done" || job.status.State == "done-with-errors" || job.status.State == "error" || job.status.State == "canceled"
		job.mu.Unlock()
		if terminal {
			delete(m.jobs, id)
			finished--
		} else {
			m.order = append(m.order, id)
		}
	}
}

func (m *libraryAnalysisManager) get(id string) (libraryAnalyzeStatus, bool) {
	m.mu.Lock()
	j := m.jobs[id]
	m.mu.Unlock()
	if j == nil {
		return libraryAnalyzeStatus{}, false
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	st := j.status
	st.Errors = append([]string(nil), st.Errors...)
	return st, true
}

func (m *libraryAnalysisManager) update(j *libraryAnalyzeJob, fn func(*libraryAnalyzeStatus)) {
	j.mu.Lock()
	fn(&j.status)
	j.mu.Unlock()
}

func (s *Server) handleLibraryAnalyze(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		fail(w, http.StatusMethodNotAllowed, errors.New("POST required"))
		return
	}
	var req libraryAnalyzeRequest
	if !input(w, r, &req) {
		return
	}
	req.Path = strings.TrimSpace(req.Path)
	if req.Path == "" {
		fail(w, http.StatusBadRequest, errors.New("path is required"))
		return
	}
	if !filepath.IsAbs(req.Path) {
		fail(w, http.StatusBadRequest, errors.New("path must be absolute"))
		return
	}
	j, st, ok := s.libraryAnalysis.create(filepath.Clean(req.Path))
	if !ok {
		fail(w, http.StatusTooManyRequests, errors.New("library analysis queue is full"))
		return
	}
	s.libraryAnalysis.wg.Add(1)
	go func() {
		defer s.libraryAnalysis.wg.Done()
		defer s.libraryAnalysis.finish(st.ID)
		select {
		case s.libraryAnalysis.sem <- struct{}{}:
			defer func() { <-s.libraryAnalysis.sem }()
		case <-s.libraryAnalysis.ctx.Done():
			s.libraryAnalysis.update(j, func(st *libraryAnalyzeStatus) { st.State, st.Error = "canceled", "server is stopping" })
			return
		}
		run := func(t *resourceguard.Throttle) error {
			s.runLibraryAnalysis(j, req, t)
			return nil
		}
		if s.jobs != nil && s.jobs.p.Guard != nil {
			if err := s.jobs.p.Guard.Run(s.libraryAnalysis.ctx, run); err != nil {
				s.libraryAnalysis.update(j, func(st *libraryAnalyzeStatus) { st.State, st.Error = "canceled", err.Error() })
			}
		} else if err := run(nil); err != nil {
			s.libraryAnalysis.update(j, func(st *libraryAnalyzeStatus) { st.State, st.Error = "error", err.Error() })
		}
	}()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(st)
}

func (s *Server) handleLibraryAnalyzeStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		fail(w, http.StatusMethodNotAllowed, errors.New("GET required"))
		return
	}
	st, ok := s.libraryAnalysis.get(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	respond(w, st)
}

func (s *Server) runLibraryAnalysis(j *libraryAnalyzeJob, req libraryAnalyzeRequest, ticker analyzer.Ticker) {
	m := s.libraryAnalysis
	lib, closeLib, resolveErr := s.jobsLibraryAnalyzer(req.Path)
	if resolveErr != nil {
		m.update(j, func(st *libraryAnalyzeStatus) { st.State, st.Error = "error", resolveErr.Error() })
		return
	}
	defer closeLib()
	paths, err := analysisPaths(req.Path, lib.Root())
	if err != nil {
		m.update(j, func(st *libraryAnalyzeStatus) { st.State, st.Error = "error", err.Error() })
		return
	}
	m.update(j, func(st *libraryAnalyzeStatus) { st.State, st.Total = "running", len(paths) })
	for i, path := range paths {
		if err := m.ctx.Err(); err != nil {
			m.update(j, func(st *libraryAnalyzeStatus) { st.State, st.Error = "canceled", "server is stopping" })
			return
		}
		m.update(j, func(st *libraryAnalyzeStatus) { st.Current, st.Progress = path, float64(i)/float64(max(1, len(paths))) })
		if !req.Force {
			analyzed, stateErr := lib.ExistingTrackAnalyzed(m.ctx, path)
			if stateErr != nil {
				s.recordLibraryAnalysisError(j, path, stateErr)
				m.update(j, func(st *libraryAnalyzeStatus) { st.Completed++ })
				continue
			}
			if analyzed {
				m.update(j, func(st *libraryAnalyzeStatus) { st.Completed++; st.Skipped++ })
				continue
			}
		}
		opts := analyzer.Options{Force: req.Force, Ticker: ticker}
		prepared, prepareErr := lib.PrepareExisting(m.ctx, path, opts)
		if prepareErr != nil {
			s.recordLibraryAnalysisError(j, path, prepareErr)
			m.update(j, func(st *libraryAnalyzeStatus) { st.Completed++ })
			continue
		}
		var result *analyzer.Result
		var skipped bool
		failed := false
		reprepared := false
		for delay := 100 * time.Millisecond; ; {
			if err := m.ctx.Err(); err != nil {
				m.update(j, func(st *libraryAnalyzeStatus) { st.State, st.Error = "canceled", "server is stopping" })
				return
			}
			id, res, wasSkipped, analyzeErr := lib.CommitExisting(m.ctx, prepared, opts)
			_ = id
			if analyzeErr == nil {
				result = res
				skipped = wasSkipped
				break
			}
			if errors.Is(analyzeErr, analyzer.ErrAnalysisNotPrepared) && !opts.Force && !reprepared {
				retryOpts := opts
				retryOpts.Force = true
				prepared, analyzeErr = lib.PrepareExisting(m.ctx, path, retryOpts)
				if analyzeErr != nil {
					s.recordLibraryAnalysisError(j, path, analyzeErr)
					failed = true
					break
				}
				opts = retryOpts
				reprepared = true
				continue
			}
			if !errors.Is(analyzeErr, enginedb.ErrLibraryBusy) && !errors.Is(analyzeErr, enginedb.ErrLibraryInUse) {
				s.recordLibraryAnalysisError(j, path, analyzeErr)
				failed = true
				break
			}
			m.update(j, func(st *libraryAnalyzeStatus) { st.State = "waiting" })
			if err := waitLibraryAnalysis(m.ctx, delay); err != nil {
				m.update(j, func(st *libraryAnalyzeStatus) { st.State, st.Error = "canceled", "server is stopping" })
				return
			}
			if delay < 2*time.Second {
				delay *= 2
			}
		}
		if failed {
			m.update(j, func(st *libraryAnalyzeStatus) { st.Completed++ })
		} else if skipped || result == nil {
			m.update(j, func(st *libraryAnalyzeStatus) { st.Completed++; st.Skipped++ })
		} else {
			m.update(j, func(st *libraryAnalyzeStatus) { st.Analyzed++; st.Completed++ })
		}
		m.update(j, func(st *libraryAnalyzeStatus) {
			st.Progress = float64(st.Completed) / float64(max(1, st.Total))
			st.State = "running"
		})
	}
	m.update(j, func(st *libraryAnalyzeStatus) {
		st.Current = ""
		st.Progress = 1
		if len(st.Errors) > 0 {
			st.State = "done-with-errors"
		} else {
			st.State = "done"
		}
	})
}

func waitLibraryAnalysis(ctx context.Context, delay time.Duration) error {
	t := time.NewTimer(delay)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (s *Server) jobsLibraryAnalyzer(path string) (existingLibraryAnalyzer, func(), error) {
	abs, err := filepath.EvalSymlinks(path)
	if err == nil {
		abs, err = filepath.Abs(abs)
	}
	if err != nil {
		return nil, func() {}, err
	}
	type mountedDrive struct {
		d    drive
		root string
	}
	var candidates []mountedDrive
	for _, d := range s.drives() {
		root, rootErr := filepath.EvalSymlinks(d.root)
		if rootErr == nil && pathWithin(root, abs) {
			candidates = append(candidates, mountedDrive{d: d, root: root})
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return len(candidates[i].root) > len(candidates[j].root) })
	for _, candidate := range candidates {
		d := candidate.d
		lib, openErr := analyzer.OpenLibrary(d.db)
		if openErr != nil {
			return nil, func() {}, openErr
		}
		return lib, func() { _ = lib.Close() }, nil
	}
	if s.jobs == nil || s.jobs.p.Library == nil {
		return nil, func() {}, errors.New("library analysis is not configured")
	}
	lib, ok := s.jobs.p.Library.(existingLibraryAnalyzer)
	if !ok {
		return nil, func() {}, errors.New("library analysis is not configured")
	}
	return lib, func() {}, nil
}

func pathWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (s *Server) recordLibraryAnalysisError(j *libraryAnalyzeJob, path string, err error) {
	s.libraryAnalysis.update(j, func(st *libraryAnalyzeStatus) {
		if len(st.Errors) < 32 {
			st.Errors = append(st.Errors, fmt.Sprintf("%s: %v", path, err))
		}
	})
}

func analysisPaths(path, root string) ([]string, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("path must be absolute")
	}
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	p, err = filepath.Abs(p)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, errors.New("path must be inside the Engine library volume")
	}
	engineRoot := filepath.Join(root, "Engine Library")
	if pathWithin(engineRoot, p) {
		return nil, errors.New("path must not be inside Engine Library")
	}
	info, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if info.Mode().IsRegular() {
		return []string{p}, nil
	}
	if !info.IsDir() {
		return nil, errors.New("path must be a regular audio file or folder")
	}
	var paths []string
	visited := 0
	err = filepath.WalkDir(p, func(current string, d os.DirEntry, walkErr error) error {
		visited++
		if visited > maxAnalysisVisited {
			return errors.New("folder contains more than 10000 entries")
		}
		if walkErr != nil || d == nil {
			return nil
		}
		rel, relErr := filepath.Rel(p, current)
		if relErr != nil {
			return nil
		}
		depth := 0
		if rel != "." {
			depth = strings.Count(rel, string(filepath.Separator)) + 1
		}
		if depth > maxAnalysisWalkDepth {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 || !d.Type().IsRegular() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(current)) {
		case ".wav", ".flac", ".mp3", ".ogg", ".oga":
			paths = append(paths, current)
		}
		return nil
	})
	return paths, err
}
