//go:build unix

package webui

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Cd1s/EngineX-OS/internal/stems"
)

const instantStemsFileName = "instant-stems.json"

type instantStemsState struct {
	Enabled bool `json:"enabled"`
}

type liveStemsService struct {
	mu     sync.Mutex
	closed bool
	ctrl   *LiveStemsController
	sched  *stems.LiveScheduler
	mux    *http.ServeMux
	stop   context.CancelFunc
	wg     sync.WaitGroup
}

func (s *Server) registerLiveStems() {
	s.liveStems = &liveStemsService{}
	for _, mux := range []*http.ServeMux{s.mux, func() *http.ServeMux {
		if s.tidal != nil {
			return s.tidal.mux
		}
		return nil
	}()} {
		if mux == nil {
			continue
		}
		mux.HandleFunc("GET "+liveStemsRoutePrefix+"/status", s.handleLiveStems)
		mux.HandleFunc("POST "+liveStemsRoutePrefix+"/event", s.handleLiveStems)
		mux.HandleFunc("POST "+liveStemsRoutePrefix+"/config", s.handleLiveStems)
	}
	if s.loadInstantStemsSetting() {
		s.ensureLiveStems()
	}
}

func (s *Server) handleLiveStems(w http.ResponseWriter, r *http.Request) {
	mux := s.ensureLiveStems()
	if mux == nil {
		liveStemsReply(w, http.StatusServiceUnavailable, liveStemsResult{Error: "live_stems_closed"})
		return
	}
	mux.ServeHTTP(w, r)
}

func (s *Server) ensureLiveStems() *http.ServeMux {
	svc := s.liveStems
	if svc == nil {
		return nil
	}
	svc.mu.Lock()
	defer svc.mu.Unlock()
	if svc.closed {
		return nil
	}
	if svc.mux != nil {
		return svc.mux
	}
	sched := stems.NewLiveScheduler(stems.LiveSchedulerOptions{})
	ctrl := NewLiveStemsController(LiveStemsControllerOptions{
		Scheduler:         sched,
		Authorize:         s.authorized,
		Renderer:          s.liveStemsRendererSnapshot,
		ResolveTrack:      s.resolveLiveStemsTrack,
		StoreInstantStems: s.storeInstantStemsSetting,
		InitialEnabled:    s.loadInstantStemsSetting(),
	})
	mux := http.NewServeMux()
	ctrl.RegisterLiveStemsRoutes(mux)

	watchCtx, cancel := context.WithCancel(context.Background())
	svc.sched = sched
	svc.ctrl = ctrl
	svc.mux = mux
	svc.stop = cancel
	svc.wg.Add(1)
	go func() {
		defer svc.wg.Done()
		ctrl.RunRendererWatch(watchCtx, time.Second)
	}()
	return mux
}

func (s *Server) closeLiveStems() {
	svc := s.liveStems
	if svc == nil {
		return
	}
	svc.mu.Lock()
	svc.closed = true
	cancel := svc.stop
	sched := svc.sched
	svc.stop = nil
	svc.sched = nil
	svc.ctrl = nil
	svc.mux = nil
	svc.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	svc.wg.Wait()
	if sched != nil {
		_ = sched.Close()
	}
}

func (s *Server) loadInstantStemsSetting() bool {
	if s.cfg.StateDir == "" {
		return false
	}
	b, err := os.ReadFile(filepath.Join(s.cfg.StateDir, instantStemsFileName))
	if err != nil {
		return false
	}
	var st instantStemsState
	if json.Unmarshal(b, &st) != nil {
		return false
	}
	return st.Enabled
}

func (s *Server) storeInstantStemsSetting(_ context.Context, enabled bool) error {
	if s.cfg.StateDir == "" {
		return errors.New("state directory unavailable")
	}
	b, err := json.Marshal(instantStemsState{Enabled: enabled})
	if err != nil {
		return err
	}
	return writeAtomicTemp(s.cfg.StateDir, "."+instantStemsFileName+"-*", filepath.Join(s.cfg.StateDir, instantStemsFileName), b, 0o600)
}

func (s *Server) resolveLiveStemsTrack(_ context.Context, _ int, rawPath string) (string, error) {
	resolved, _, msg := checkAnalyzerFile(rawPath, s.analyzerRoots())
	if msg != "" {
		return "", errors.New(msg)
	}
	return resolved, nil
}

func healthEpochFromTime(t time.Time) uint64 {
	if t.IsZero() {
		return 0
	}
	ns := t.UnixNano()
	if ns <= 0 {
		return 1
	}
	return uint64(ns)
}

// liveStemsRendererSnapshot enforces external-compute-only gating for real-time stems.
// Targets "local", "official", or HPSS-only/non-realtime renderers never qualify.
func (s *Server) liveStemsRendererSnapshot() LiveStemsRenderer {
	s.uiMu.Lock()
	uiTarget := strings.ToLower(strings.TrimSpace(s.loadUI().StemsTarget))
	s.uiMu.Unlock()
	if uiTarget == "" || uiTarget == "official" || uiTarget == "local" {
		if uiTarget == "" {
			uiTarget = "local"
		}
		return LiveStemsRenderer{Target: uiTarget}
	}

	st := routedStems(s.savedLANStems(), s.relaySeen.Load())
	relay, password := s.relaySettings()

	makeExternal := func(target string, lan *stems.LANState, endpoint, secret, source string) LiveStemsRenderer {
		if lan == nil {
			return LiveStemsRenderer{Target: target}
		}
		return LiveStemsRenderer{
			Target: target,
			Client: stems.Client{Endpoint: endpoint, Secret: secret, Source: source},
			Offer: stems.Offer{
				Backend:          lan.Backend,
				AAC2:             lan.AAC2,
				Realtime:         lan.Realtime,
				RealtimeProtocol: lan.RealtimeProtocol,
			},
			Online:      lan.Online,
			HealthEpoch: healthEpochFromTime(lan.Checked),
		}
	}

	switch uiTarget {
	case "lan":
		if st != nil && !st.Relay {
			return makeExternal("lan", st, st.Endpoint, "", "stems-lan")
		}
		return LiveStemsRenderer{Target: "lan"}
	case "server":
		if relay != "" && st != nil && st.Relay &&
			strings.TrimRight(strings.TrimSpace(st.Endpoint), "/") == strings.TrimRight(strings.TrimSpace(relay), "/") {
			return makeExternal("server", st, relay, password, "deemix-config")
		}
		return LiveStemsRenderer{Target: "server"}
	case "auto":
		if st != nil && st.Online && st.Realtime && st.RealtimeProtocol == 1 && stems.IsNeural(st.Backend) {
			if st.Relay && relay != "" &&
				strings.TrimRight(strings.TrimSpace(st.Endpoint), "/") == strings.TrimRight(strings.TrimSpace(relay), "/") {
				return makeExternal("server", st, relay, password, "deemix-config")
			}
			if !st.Relay {
				return makeExternal("lan", st, st.Endpoint, "", "stems-lan")
			}
		}
		// Never fall back to local on-deck computation for real-time stems.
		return LiveStemsRenderer{Target: "local"}
	default:
		return LiveStemsRenderer{Target: uiTarget}
	}
}
