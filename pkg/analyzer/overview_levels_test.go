package analyzer

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The levels Track Gain reads from a stream-sync overview: a scaled (loud) overview reads as the clamped grid
// bytes kept for it, an unscaled one is stored nowhere and reads as itself, a damaged record is ignored, and a
// scaled overview whose levels cannot be kept is never offered as a sidecar (Engine keeps its own overview).
func TestOverviewLevelsOfAScaledStreamOverview(t *testing.T) {
	old := LoudnessDir
	LoudnessDir = t.TempDir()
	t.Cleanup(func() { LoudnessDir = old })

	loudPath := filepath.Join(t.TempDir(), "loud.wav")
	writeLoudMasterWAV(t, loudPath, 24)
	loud, err := ComputeOverviewPeaks(context.Background(), loudPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(loud.Raw, loud.Absolute) {
		t.Fatal("the loud master's drawn bytes equal its levels: no band was scaled")
	}
	if err := validateOverviewRaw(loud.Absolute[:]); err != nil {
		t.Fatalf("levels: %v", err)
	}
	sidecars := t.TempDir()
	fp := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if _, err := WriteOverviewSidecar(sidecars, fp, loud, 8); err != nil {
		t.Fatal(err)
	}
	want, _ := ParseOverview(loud.Absolute[:])
	drawn, _ := ParseOverview(loud.Raw[:])
	got, err := OverviewLevelBins(loud.Raw[:])
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("levels of the drawn overview: err %v, equal to the kept levels %v", err, reflect.DeepEqual(got, want))
	}

	// A damaged record is not believed: the drawn bytes are read as they are.
	rec := filepath.Join(overviewAbsoluteDir(), overviewBinsKey(loud.Raw[:])+".ov")
	b, err := os.ReadFile(rec)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)-1] ^= 0xff
	if err := os.WriteFile(rec, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _ := OverviewLevelBins(loud.Raw[:]); !reflect.DeepEqual(got, drawn) {
		t.Fatal("a damaged record changed the levels")
	}

	// A track within the grid keeps its bytes and needs no record.
	var quiet OverviewPeaks
	quiet.Raw = loud.Absolute
	quiet.Absolute = loud.Absolute
	if err := RecordOverviewAbsolute(&quiet); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(overviewAbsoluteDir(), overviewBinsKey(quiet.Raw[:])+".ov")); !os.IsNotExist(err) {
		t.Fatalf("an unscaled overview was recorded (stat: %v)", err)
	}

	// Levels that cannot be kept: no sidecar, so nothing scaled reaches Engine's row.
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	LoudnessDir = blocked // a file where the directory should be
	fp2 := "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
	if _, err := WriteOverviewSidecar(sidecars, fp2, loud, 8); err == nil {
		t.Fatal("a scaled overview was written although its levels could not be kept")
	}
	if _, err := os.Stat(filepath.Join(sidecars, fp2+".ov")); !os.IsNotExist(err) {
		t.Fatalf("sidecar exists without its levels (stat: %v)", err)
	}
}
