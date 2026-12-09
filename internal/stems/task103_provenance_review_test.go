package stems

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTask103ProvenanceReview(t *testing.T) {
	t.Run("old_temporary_file_is_swept", func(t *testing.T) {
		lib := t.TempDir()
		dir := filepath.Join(lib, "Stems")
		older := filepath.Join(lib, ".enginex-stems-old.tmp")
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(older, []byte("review fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		now := time.Now().UTC()
		if err := os.Chtimes(older, now.Add(-time.Hour), now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
		if _, err := ScanLibrary(context.Background(), ScanOptions{LibraryRoot: lib, DriveRoot: filepath.Dir(lib), WriteMap: true, Now: now}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(older); !os.IsNotExist(err) {
			t.Fatalf("old temporary file should be swept; stat=%v", err)
		}
	})
	t.Run("fallback_provenance_records_actual_renderer", func(t *testing.T) {
		lib := t.TempDir()
		dir := filepath.Join(lib, "Stems")
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		name := "1 aaaa1111-bbbb-cccc-dddd-eeee22223333.stems"
		if err := os.WriteFile(filepath.Join(dir, name), []byte("review fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		now := time.Now().UTC()
		fs, err := RecordProvenance(context.Background(),
			ScanOptions{LibraryRoot: lib, DriveRoot: filepath.Dir(lib), Now: now}, name,
			RenderReceipt{Engine: EngineHTDemucs, Backend: "htdemucs", Target: "server", Fallback: true, CompletedAt: now.Unix()})
		if err != nil {
			t.Fatal(err)
		}
		if len(fs) != 1 || fs[0].Engine != EngineHPSS || fs[0].Backend != "local-fallback" || !fs[0].Fallback {
			t.Fatalf("expected actual local renderer after fallback, got %+v", fs)
		}
	})
}
