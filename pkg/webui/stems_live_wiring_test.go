//go:build unix

package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Cd1s/EngineX-OS/internal/stems"
)

func TestLiveStemsServerWiringGatesAuthAndExternalCompute(t *testing.T) {
	stateDir := t.TempDir()
	uiDir := t.TempDir()
	mediaDir := t.TempDir()
	s := New(Config{
		AccessToken: "secret-tok",
		UIDir:       uiDir,
		StateDir:    stateDir,
		MediaRoot:   mediaDir,
	}, nil)
	defer s.Close()

	doReq := func(remoteAddr, method, path, body, token string) *httptest.ResponseRecorder {
		var rBody *bytes.Buffer
		if body != "" {
			rBody = bytes.NewBufferString(body)
		} else {
			rBody = bytes.NewBuffer(nil)
		}
		r := httptest.NewRequest(method, liveStemsRoutePrefix+path, rBody)
		r.RemoteAddr = remoteAddr
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, r)
		return rec
	}

	// Non-loopback requests to /v1/* are rejected by the loopback gateway guard (403).
	if w := doReq("192.0.2.1:1234", http.MethodGet, "/status", "", "secret-tok"); w.Code != http.StatusForbidden {
		t.Fatalf("non-loopback GET status = %d, want 403", w.Code)
	}

	// Unauthenticated loopback request is rejected on /v1/enginex/stems/live/status.
	if w := doReq("127.0.0.1:12345", http.MethodGet, "/status", "", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET status = %d, want 401", w.Code)
	}

	// Authenticated default status has enabled=false and externalComputeOnline=false.
	w := doReq("127.0.0.1:12345", http.MethodGet, "/status", "", "secret-tok")
	if w.Code != http.StatusOK {
		t.Fatalf("GET status = %d: %s", w.Code, w.Body.String())
	}
	var st struct {
		Enabled               bool `json:"enabled"`
		ExternalComputeOnline bool `json:"externalComputeOnline"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Enabled || st.ExternalComputeOnline {
		t.Fatalf("default status = %+v, want both false", st)
	}

	// Enabling without an online external realtime neural renderer fails with 409.
	if w := doReq("127.0.0.1:12345", http.MethodPost, "/config", `{"enabled":true}`, "secret-tok"); w.Code != http.StatusConflict {
		t.Fatalf("POST config without external renderer = %d %s, want 409", w.Code, w.Body.String())
	}

	// Local target must still be refused even if stems-lan.json advertises realtime neural.
	lanJSON, _ := json.Marshal(stems.LANState{
		Endpoint:         "http://192.168.1.50:17890",
		Backend:          "htdemucs",
		Realtime:         true,
		RealtimeProtocol: 1,
		Online:           true,
		Checked:          time.Now().UTC(),
	})
	if err := os.WriteFile(filepath.Join(stateDir, stems.LANStateName), lanJSON, 0o600); err != nil {
		t.Fatal(err)
	}
	if w := doReq("127.0.0.1:12345", http.MethodPost, "/config", `{"enabled":true}`, "secret-tok"); w.Code != http.StatusConflict {
		t.Fatalf("POST config with official/local UI target = %d %s, want 409", w.Code, w.Body.String())
	}

	// Enabling works when UI stems_target is "lan" and stems-lan.json advertises online realtime neural compute.
	if err := os.WriteFile(filepath.Join(uiDir, "settings.conf"), []byte("stems_target=lan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if w := doReq("127.0.0.1:12345", http.MethodPost, "/config", `{"enabled":true}`, "secret-tok"); w.Code != http.StatusOK {
		t.Fatalf("POST config with lan target = %d %s, want 200", w.Code, w.Body.String())
	}
	if !s.loadInstantStemsSetting() {
		t.Fatal("expected instant-stems setting to persist true")
	}

	// Switching UI target back to "local" immediately drops externalComputeOnline to false.
	if err := os.WriteFile(filepath.Join(uiDir, "settings.conf"), []byte("stems_target=local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w = doReq("127.0.0.1:12345", http.MethodGet, "/status", "", "secret-tok")
	if w.Code != http.StatusOK {
		t.Fatalf("GET status after local flip = %d %s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.ExternalComputeOnline {
		t.Fatalf("expected externalComputeOnline=false under local target, got %+v", st)
	}

	// Track resolver accepts an audio file inside MediaRoot and rejects traversal outside roots.
	track := filepath.Join(mediaDir, "song.wav")
	writeSilentWAV(t, track, 2)
	resolved, err := s.resolveLiveStemsTrack(context.Background(), 1, track)
	if err != nil || resolved == "" {
		t.Fatalf("resolveLiveStemsTrack valid WAV = %q, %v", resolved, err)
	}
	outside := filepath.Join(t.TempDir(), "escape.wav")
	writeSilentWAV(t, outside, 2)
	if _, err := s.resolveLiveStemsTrack(context.Background(), 1, outside); err == nil {
		t.Fatal("expected resolveLiveStemsTrack to reject path outside roots")
	}
}
