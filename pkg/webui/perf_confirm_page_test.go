package webui

import (
	"regexp"
	"strings"
	"testing"
)

// The Performance Mode picker asks in an in-page dialog (not a bare confirm), and every card a level pauses shows one hint line.
func TestConsolePerformanceModeConfirmAndPausedHints(t *testing.T) {
	b, err := assets.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	i := strings.Index(page, "$('performanceMode').onchange=")
	if i < 0 {
		t.Fatal("no performanceMode handler")
	}
	handler := page[i : i+strings.Index(page[i:], "\n")]
	if i2 := strings.Index(page[i:], "\n$("); i2 > 0 {
		handler = page[i : i+i2]
	}
	if strings.Contains(handler, "confirm(") {
		t.Errorf("handler still uses a bare confirm: %s", handler)
	}
	for _, want := range []string{"perfDialog(pm,restart)", "$('performanceMode').value=prev"} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q", want)
		}
	}
	if !strings.Contains(page, `<dialog id="perfDlg"`) {
		t.Error("no in-page dialog")
	}
	if n := strings.Count(page, `data-paused hidden`); n < 5 {
		t.Errorf("paused hints: got %d, want streaming, downloads, Stems, Live Stream and library analysis (5)", n)
	}
	for _, key := range []string{"perfAskClub", "perfAskMinimal", "perfAskUltra", "perfBodyClub", "perfBodyMinimal", "perfBodyUltra", "perfBack", "perfPaused", "perfSwitch", "perfCancel", "perfRestartNow"} {
		if !regexp.MustCompile(key + `:\[('(?:[^'\\]|\\.)*'),('(?:[^'\\]|\\.)*'),('(?:[^'\\]|\\.)*'),('(?:[^'\\]|\\.)*')\]`).MatchString(page) {
			t.Errorf("%s: not a four-language entry", key)
		}
	}
}
