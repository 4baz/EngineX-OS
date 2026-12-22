package webui

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Cd1s/EngineX-OS/internal/testfixture"
	"github.com/Cd1s/EngineX-OS/pkg/bridge"
	"github.com/Cd1s/EngineX-OS/pkg/enginedb"
	"github.com/Cd1s/EngineX-OS/pkg/rbstate"
)

// fileServer is a deck with one drive, STICK, that has a rekordbox export of n tracks, and a client of the hook's socket.
func fileServer(t *testing.T, n int, take func(stick string)) (stick string, ask func(route string, req rbFileRequest) (int, []byte)) {
	t.Helper()
	media := t.TempDir()
	stick = filepath.Join(media, "STICK")
	if err := os.MkdirAll(stick, 0o755); err != nil {
		t.Fatal(err)
	}
	testfixture.LargeExport(t, stick, n)
	take(stick)
	sock := shortSockPath(t, "rb-ondemand.sock")
	srv := New(Config{StateDir: t.TempDir(), MediaRoot: media, RekordboxOnDemandSock: sock}, nil)
	t.Cleanup(func() { srv.Close() })
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", sock)
	}}}
	return stick, func(route string, req rbFileRequest) (int, []byte) {
		t.Helper()
		body, _ := json.Marshal(req)
		resp, err := client.Post("http://unix"+route, "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, b
	}
}

func convert(t *testing.T) func(string) {
	return func(stick string) {
		t.Helper()
		if _, err := bridge.ConvertAtMount(context.Background(), stick, bridge.MountOptions{OnDemand: true}); err != nil {
			t.Fatal(err)
		}
	}
}

// parts splits an analysis reply as the hook does.
func parts(t *testing.T, b []byte) (expf, rgb []byte) {
	t.Helper()
	if !bytes.HasPrefix(b, []byte("RBXP1")) {
		t.Fatalf("reply %.80q", b)
	}
	b = b[5:]
	var out [2][]byte
	for i := range out {
		n := binary.LittleEndian.Uint32(b)
		out[i], b = b[4:4+n], b[4+n:]
	}
	if len(b) != 0 || !bytes.HasPrefix(out[0], []byte("EXPF")) {
		t.Fatalf("%d bytes left, first part %.8q", len(b), out[0])
	}
	return out[0], out[1]
}

// What OfflineAnalyzer asks before it analyses a file: rekordbox's own analysis, for a row the bridge made, for one
// Engine made, and for a drive that has no library of the bridge's.
func TestRekordboxAnalysisRoute(t *testing.T) {
	stick, ask := fileServer(t, 2, convert(t))
	file := filepath.Join(stick, filepath.FromSlash(testfixture.LargeTrackPath(1)))
	status, body := ask(RekordboxAnalysisRoute, rbFileRequest{File: file})
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}
	expf, rgb := parts(t, body)
	if !enginedb.ValidRGBOverview(rgb) {
		t.Fatalf("no colour overview (%d bytes)", len(rgb))
	}

	// The same file on a drive without a library (read-only, or not read yet).
	bare, askBare := fileServer(t, 2, func(string) {})
	status, body = askBare(RekordboxAnalysisRoute, rbFileRequest{File: filepath.Join(bare, filepath.FromSlash(testfixture.LargeTrackPath(1)))})
	if status != http.StatusOK {
		t.Fatalf("without a library: status %d: %s", status, body)
	}
	if e, _ := parts(t, body); !bytes.Equal(e, expf) {
		t.Fatal("without a library: another analysis")
	}

	// A row Engine made itself: the row fill leaves it alone, the analysis is rekordbox's all the same.
	dir := filepath.Join(stick, "Engine Library", "Database2")
	snap, err := rbstate.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range snap.Tracks {
		tr.Native = true
	}
	if err = snap.Save(dir); err != nil {
		t.Fatal(err)
	}
	if status, body = ask(RekordboxAnalysisRoute, rbFileRequest{File: file}); status != http.StatusOK {
		t.Fatalf("Engine's own row: status %d: %s", status, body)
	}
	parts(t, body)

	// A row that has an analysis: the DJ asks Engine for a new one, and gets it. Its overviews alone can be asked for.
	db, err := sql.Open("sqlite", filepath.Join(dir, "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE Track SET isAnalyzed = 1`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if status, body = ask(RekordboxAnalysisRoute, rbFileRequest{File: file}); status != http.StatusConflict {
		t.Fatalf("an analysed row: status %d: %s", status, body)
	}
	if status, body = ask(RekordboxAnalysisRoute, rbFileRequest{File: file, RGB: true}); status != http.StatusOK {
		t.Fatalf("an analysed row, only the overviews: status %d: %s", status, body)
	}
}

func TestRekordboxFileRoutesRefuse(t *testing.T) {
	stick, ask := fileServer(t, 1, convert(t))
	file := filepath.Join(stick, filepath.FromSlash(testfixture.LargeTrackPath(1)))
	for _, bad := range []string{"", "relative.mp3", "/etc/passwd", filepath.Join(stick, "..", "..", "x.mp3"), stick, filepath.Join(stick, "..", "GONE", "a.mp3")} {
		if status, body := ask(RekordboxAnalysisRoute, rbFileRequest{File: bad}); status != http.StatusNotFound {
			t.Errorf("%q: status %d: %s", bad, status, body)
		}
	}
	if status, body := ask(RekordboxAnalysisRoute, rbFileRequest{File: file}); status != http.StatusOK {
		t.Errorf("status %d: %s", status, body)
	}
	// The DJ switched the import off for this drive.
	if err := os.WriteFile(filepath.Join(stick, "ENGINEX-RB-OFF"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if status, _ := ask(RekordboxAnalysisRoute, rbFileRequest{File: file}); status != http.StatusNotFound {
		t.Errorf("import switched off: status %d", status)
	}
}
