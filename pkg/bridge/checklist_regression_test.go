package bridge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Cd1s/EngineX-OS/pkg/rbstate"
)

// Checklist rows 262 and 383 (#253, #272): what the bridge keeps on the stick
// about each track stays small. The old state database held a waveform per
// track and reached gigabytes, past FAT32's file limit and slow to copy.
func TestSnapshotStaysSmallPerTrack(t *testing.T) {
	const tracks = 200
	mount := nextStick(t, tracks)
	mountNow(t, mount, MountOptions{Publish: true})
	if s := snapshot(t, mount); len(s.Tracks) != tracks {
		t.Fatalf("snapshot has %d tracks, want %d", len(s.Tracks), tracks)
	}
	entries, err := os.ReadDir(dbDir(mount))
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	var names []string
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".rb-bridge") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		total += info.Size()
		names = append(names, e.Name())
	}
	if total == 0 {
		t.Fatalf("no bridge state in %s", dbDir(mount))
	}
	if per := total / tracks; per > 1024 {
		t.Fatalf("bridge state is %d bytes a track (%v), want at most 1024", per, names)
	}
}

// Checklist row 496: the deck's Library View choice is read from settings.conf,
// and anything else is the default three folders.
func TestReadLayoutFromSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.conf")
	if got := ReadLayout(path); got != rbstate.LayoutFolders {
		t.Fatalf("no file: %q", got)
	}
	for conf, want := range map[string]string{
		"lang=en\nrb_library_view=merged\n":  rbstate.LayoutMerged,
		"rb_library_view=device\n":           rbstate.LayoutDevice,
		"  rb_library_view=onelibrary \r\n":  rbstate.LayoutOneLibrary,
		"rb_library_view=folders\n":          rbstate.LayoutFolders,
		"rb_library_view=nonsense\n":         rbstate.LayoutFolders,
		"xrb_library_view=merged\nlang=en\n": rbstate.LayoutFolders,
	} {
		if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := ReadLayout(path); got != want {
			t.Errorf("%q: %q, want %q", conf, got, want)
		}
	}
}
