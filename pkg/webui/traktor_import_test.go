package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tf "github.com/Cd1s/EngineX-OS/internal/testfixture"
	"github.com/Cd1s/EngineX-OS/internal/testlibrary"
)

func traktorServer(t *testing.T) (*Server, string, []byte) {
	t.Helper()
	_, root, db := testlibrary.Create(t)
	tree := tf.TraktorSample()
	mp3 := tf.TraktorMP3(&tree, 40, 576)
	if err := os.MkdirAll(filepath.Join(root, "Music"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Music", "a.mp3"), mp3, 0o444); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO Track(id,path,filename) VALUES(1,'../Music/a.mp3','a.mp3')`); err != nil {
		t.Fatal(err)
	}
	s := New(Config{UIDir: t.TempDir(), MediaRoot: filepath.Dir(root), HTTP: http.DefaultClient}, nil)
	return s, filepath.Base(root), mp3
}

func traktorCall(t *testing.T, h http.HandlerFunc, method, target, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	h(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// Off by default: the import refuses until the Web Console switch is on.
func TestTraktorImportIsOffByDefault(t *testing.T) {
	s, drive, _ := traktorServer(t)
	code, v := traktorCall(t, s.handleTraktorSettings, http.MethodGet, "/api/traktor", "")
	if code != 200 || v["enabled"] != false || v["slots"] != "after-grid" {
		t.Fatalf("defaults: %d %v", code, v)
	}
	if code, _ := traktorCall(t, s.handleTraktorImport, http.MethodPost, "/api/traktor/import?drive="+drive, ""); code != http.StatusConflict {
		t.Fatalf("import while off: %d", code)
	}
}

func TestTraktorImportFromTheConsole(t *testing.T) {
	s, drive, mp3 := traktorServer(t)
	if code, _ := traktorCall(t, s.handleTraktorSettings, http.MethodPost, "/api/traktor", `{"enabled":true,"slots":"sideways"}`); code != http.StatusBadRequest {
		t.Fatalf("bad slot mode: %d", code)
	}
	if code, v := traktorCall(t, s.handleTraktorSettings, http.MethodPost, "/api/traktor", `{"enabled":true}`); code != 200 || v["slots"] != "after-grid" {
		t.Fatalf("enable: %d %v", code, v)
	}
	for _, bad := range []string{"drive=..", "drive=", "drive=" + drive + "&folder=../../etc"} {
		if code, _ := traktorCall(t, s.handleTraktorImport, http.MethodPost, "/api/traktor/import?"+bad, ""); code != http.StatusBadRequest {
			t.Fatalf("%s: %d", bad, code)
		}
	}
	code, v := traktorCall(t, s.handleTraktorImport, http.MethodPost, "/api/traktor/import?preview=1&folder=Music&drive="+drive, "")
	if code != 200 || v["preview"] != float64(1) || v["imported"] != float64(0) || v["withTag"] != float64(1) {
		t.Fatalf("preview: %d %v", code, v)
	}
	code, v = traktorCall(t, s.handleTraktorImport, http.MethodPost, "/api/traktor/import?drive="+drive, "")
	if code != 200 || v["imported"] != float64(1) {
		t.Fatalf("import: %d %v", code, v)
	}
	tracks, _ := v["tracks"].([]any)
	line, _ := tracks[0].(map[string]any)
	pads, _ := line["pads"].([]any)
	if len(pads) != 2 || !strings.HasPrefix(pads[0].(string), "A ") || !strings.HasPrefix(pads[1].(string), "G ") {
		t.Fatalf("report pads: %v", line)
	}
	code, v = traktorCall(t, s.handleTraktorImport, http.MethodPost, "/api/traktor/import?drive="+drive, "")
	if code != 200 || v["imported"] != float64(0) || v["skipped"] != float64(1) {
		t.Fatalf("second import: %d %v", code, v)
	}
	b, err := os.ReadFile(filepath.Join(s.mediaRoot(), drive, "Music", "a.mp3"))
	if err != nil || !bytes.Equal(b, mp3) {
		t.Fatal("the MP3 changed")
	}
}

// The deck-local /v1 paths go through the streaming gateway's own mux: the Traktor routes must
// be registered there, or Engine-side callers get a gateway list instead of the setting.
func TestTraktorRoutesReachTheHandlersThroughTheGateway(t *testing.T) {
	s, drive, _ := traktorServer(t)
	call := func(method, target, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:40000"
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	if code, v := call(http.MethodGet, "/v1/enginex/traktor", ""); code != 200 || v["enabled"] != false || v["slots"] != "after-grid" {
		t.Fatalf("GET /v1/enginex/traktor: %d %v", code, v)
	}
	if code, v := call(http.MethodPost, "/v1/enginex/traktor/import?drive="+drive, ""); code != http.StatusConflict {
		t.Fatalf("import while off: %d %v", code, v)
	}
	if code, v := call(http.MethodPost, "/v1/enginex/traktor", `{"enabled":true}`); code != 200 || v["enabled"] != true {
		t.Fatalf("enable: %d %v", code, v)
	}
	if code, v := call(http.MethodPost, "/v1/enginex/traktor/import?preview=1&drive="+drive, ""); code != 200 || v["withTag"] != float64(1) {
		t.Fatalf("preview: %d %v", code, v)
	}
}
