package webui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The models of the Go side and the board rows of the hook (tools/ui-mod/trackgain.h, sc_tg_boards) are two lists of the same
// thing: a model the hook enables must show the option, and the other way round. imagePrefixes ties the product codes to the models.
func TestTrackGainBoardsMatchTheHook(t *testing.T) {
	b, err := os.ReadFile("../../tools/ui-mod/trackgain.h")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	tableCodes := func(marker string) []string {
		i := strings.Index(text, marker)
		if i < 0 {
			t.Fatalf("no %s in trackgain.h", marker)
		}
		var codes []string
		for _, m := range regexp.MustCompile(`(?m)^\s*\{"([A-Z0-9]+)",`).FindAllStringSubmatch(text[i:i+strings.Index(text[i:], "};")], -1) {
			codes = append(codes, m[1])
		}
		return codes
	}
	prefixOf := func(code string) string {
		prefix := imagePrefixes["inmusic,"+strings.ToLower(code)]
		if prefix == "" {
			t.Fatalf("hook board %s is not a model the console knows", code)
		}
		return prefix
	}
	codes, gen1 := tableCodes("sc_tg_boards[] = {"), tableCodes("sc_tg_boards_gen1[] = {")
	if len(codes) != 6 || len(gen1) != 4 {
		t.Fatalf("board rows %v, Gen-1 rows %v", codes, gen1)
	}
	var fromHook []string
	for _, code := range codes {
		prefix := prefixOf(code)
		if !trackGainBoards[prefix] || !trackGainBoardOn(prefix) {
			t.Errorf("the hook enables %s (%s), the console hides the option there", code, prefix)
		}
		fromHook = append(fromHook, prefix)
	}
	for prefix := range trackGainBoards {
		if !slices.Contains(fromHook, prefix) {
			t.Errorf("the console offers the option on %s, the hook has no board row for it", prefix)
		}
	}
	// Gen-1 is ready in both places and off in both: the hook has the rows but SC_TG_GEN1_ENABLED is 0, the console keeps
	// them out of trackGainBoards and trackGainGen1Enabled is false. Enabling is one line on each side.
	if !strings.Contains(text, "#define SC_TG_GEN1_ENABLED 0") || trackGainGen1Enabled {
		t.Errorf("Gen-1 is enabled on one side: hook %v, console %v", !strings.Contains(text, "#define SC_TG_GEN1_ENABLED 0"), trackGainGen1Enabled)
	}
	var gen1Prefixes []string
	for _, code := range gen1 {
		prefix := prefixOf(code)
		gen1Prefixes = append(gen1Prefixes, prefix)
		if trackGainBoards[prefix] || trackGainBoardOn(prefix) || boardCapabilities(prefix).TrackGain {
			t.Errorf("Gen-1 model %s (%s) has Track Gain on Load while Gen-1 is off", code, prefix)
		}
		if !trackGainBoardsGen1[prefix] {
			t.Errorf("Gen-1 model %s (%s) is missing from trackGainBoardsGen1", code, prefix)
		}
	}
	for prefix := range trackGainBoardsGen1 {
		if !slices.Contains(gen1Prefixes, prefix) {
			t.Errorf("trackGainBoardsGen1 has %s, the hook has no Gen-1 row for it", prefix)
		}
	}
	// None of the two excluded groups is in the table: the standalone players have no trim stage, the AZ04 models no verified sites.
	for prefix := range playerBoards {
		if trackGainBoards[prefix] || trackGainBoardsGen1[prefix] {
			t.Errorf("player %s in a Track Gain table", prefix)
		}
	}
	for prefix := range az04Boards {
		if trackGainBoards[prefix] || trackGainBoardsGen1[prefix] {
			t.Errorf("AZ04 model %s in a Track Gain table", prefix)
		}
	}
	for prefix, ok := range trackGainBoards {
		if ok && boardCapabilities(prefix).TrackGain != true {
			t.Errorf("%s: capability trackGain is off", prefix)
		}
	}
}

func tgGet(t *testing.T, url string) (int, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var b strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return resp.StatusCode, b.String()
}

func tgDo(t *testing.T, method, url string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var b strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return resp.StatusCode, b.String()
}

// AZ04 models (PRIME 4 G2, SYSTEM ONE), the standalone players and (until a deck test) the Gen-1 mixer models have no Track Gain on Load: the setting stays off whatever the
// request or settings.conf says, the capability is false, and every endpoint answers 501 the same way.
func TestTrackGainNotAvailableOnAZ04AndPlayers(t *testing.T) {
	for _, dt := range []string{"jp24", "rmz2", "jp07", "jp08", "jp13", "jp14", "jc11", "jc16", "jp11", "nh08"} {
		t.Run(dt, func(t *testing.T) {
			bjBoard(t, dt)
			srv, ui, _ := tgServer(t)
			// A settings.conf copied from another deck says track_gain=0: the status still says off, with no capability.
			if err := os.WriteFile(filepath.Join(ui, "settings.conf"), []byte("track_gain=0\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			code, v := uiPost(t, srv.URL, "")
			if code != 200 || v.TrackGain != "off" || v.Capabilities.TrackGain || v.TrackGainWatch {
				t.Fatalf("status: code=%d trackGain=%q capabilities.trackGain=%v watch=%v", code, v.TrackGain, v.Capabilities.TrackGain, v.TrackGainWatch)
			}
			// Asking for it is accepted (a client that does not know the model) but changes nothing, and writes no line.
			code, v = uiPost(t, srv.URL, "trackGain=-3")
			if code != 200 || v.TrackGain != "off" {
				t.Fatalf("trackGain=-3: code=%d got %q", code, v.TrackGain)
			}
			if b, _ := os.ReadFile(filepath.Join(ui, "settings.conf")); strings.Contains(string(b), "track_gain") {
				t.Fatalf("settings.conf keeps the setting:\n%s", b)
			}
			if code, _ := uiPost(t, srv.URL, "trackGain=7"); code != 400 {
				t.Fatalf("a bad value is still refused: %d", code)
			}
			for _, c := range []struct{ method, path string }{
				{"POST", "/v1/enginex/trackgain?deck=1&clear=1"},
				{"GET", "/v1/enginex/trackgain/status"},
				{"POST", "/v1/enginex/trackgain/backfill"},
				{"GET", "/v1/enginex/trackgain/backfill"},
				{"DELETE", "/v1/enginex/trackgain/backfill"},
			} {
				code, body := tgDo(t, c.method, srv.URL+c.path)
				if code != http.StatusNotImplemented || !strings.Contains(body, "not available on this model") {
					t.Errorf("%s %s: %d %s", c.method, c.path, code, body)
				}
			}
			// The console's /api/trackgain/backfill routes (behind the login) use the same handlers.
			for _, h := range []func(http.ResponseWriter, *http.Request){(&Server{}).trackGainBackfillPost, (&Server{}).trackGainBackfillGet, (&Server{}).trackGainBackfillDelete} {
				w := httptest.NewRecorder()
				h(w, httptest.NewRequest(http.MethodGet, "/api/trackgain/backfill", nil))
				if w.Code != http.StatusNotImplemented {
					t.Errorf("console backfill handler: %d", w.Code)
				}
			}
			// Nothing was measured, queued or written for the hook.
			if _, err := os.Stat(trackGainFeedPath); !os.IsNotExist(err) {
				t.Errorf("the feed was written: %v", err)
			}
			if copyUISupported("trackGain", imagePrefix(deviceCompatible())) {
				t.Errorf("settings copy offers trackGain")
			}
		})
	}
}

// The Gen-2 armhf mixer models keep the option, the capability and the endpoints.
func TestTrackGainAvailableOnTheMixerModels(t *testing.T) {
	for _, dt := range []string{"jp21", "jp20", "jc11s", "jp11s", "nh08s", "nh10"} {
		t.Run(dt, func(t *testing.T) {
			bjBoard(t, dt)
			srv, _, _ := tgServer(t)
			code, v := uiPost(t, srv.URL, "trackGain=-3")
			if code != 200 || v.TrackGain != "-3" || !v.Capabilities.TrackGain {
				t.Fatalf("code=%d trackGain=%q capabilities.trackGain=%v", code, v.TrackGain, v.Capabilities.TrackGain)
			}
			if code, body := tgDo(t, "POST", srv.URL+"/v1/enginex/trackgain?deck=1&clear=1"); code != 200 {
				t.Fatalf("trackgain post: %d %s", code, body)
			}
			if code, body := tgGet(t, srv.URL+"/v1/enginex/trackgain/status"); code != 200 {
				t.Fatalf("status: %d %s", code, body)
			}
			if code, body := tgGet(t, srv.URL+"/v1/enginex/trackgain/backfill"); code != 200 {
				t.Fatalf("backfill state: %d %s", code, body)
			}
			if !copyUISupported("trackGain", imagePrefix(deviceCompatible())) {
				t.Errorf("settings copy skips trackGain")
			}
		})
	}
}

// trackGainLive in the status: the hook patches Track Gain on Load in only when the setting is on as Engine starts (live=track-gain
// in the hook's state file). Without it a setting turned on needs an Engine restart; with no Engine state there is nothing to restart.
func TestTrackGainLiveFollowsTheHookState(t *testing.T) {
	_, state := hookFeatureFiles(t, true)
	srv, _, _ := tgServer(t)
	live := func() bool {
		t.Helper()
		code, v := uiPost(t, srv.URL, "")
		if code != 200 {
			t.Fatalf("status %d", code)
		}
		return v.TrackGainLive
	}
	if !live() {
		t.Fatal("no hook state: nothing to restart, live expected")
	}
	for _, c := range []struct {
		state string
		want  bool
	}{
		{"pid=4242\nbuild=\noff=\n", false},                          // Engine started with the setting Off: not patched
		{"pid=4242\nbuild=\noff=\nlive=track-gain\n", true},          // patched in
		{"pid=4242\nbuild=\noff=\non=shadow-paused-follow\n", false}, // another feature's line does not count
		{"pid=4242\nbuild=\noff=\non=shadow-paused-follow\nlive=track-gain\n", true},
		{"pid=99\nbuild=\noff=\n", true}, // an Engine that no longer runs: nothing to restart
	} {
		if err := os.WriteFile(state, []byte(c.state), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := live(); got != c.want {
			t.Errorf("%q: live %v, want %v", c.state, got, c.want)
		}
	}
	// The applied-gain file of an earlier Engine is not an answer of this one: while the hook is not live the badge has none.
	tgAppliedFile(t)
	if code, _ := tgPost(t, srv.URL, "deck=1&databaseUuid="+tgUUID+"&trackId=1"); code != 200 {
		t.Fatal("post")
	}
	_, serial, _, _ := tgFeed(t, 0)
	tgApplied(t, 0, trackGainAppliedActive, serial, 5.0, -14, 6)
	hookState := func(text string) {
		if err := os.WriteFile(state, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	hookState("pid=4242\nbuild=\noff=\nlive=track-gain\n")
	if code, body := tgGet(t, srv.URL+"/v1/enginex/trackgain/status?deck=1"); code != 200 || !strings.Contains(body, `"appliedDb":5`) {
		t.Fatalf("a live hook's answer is lost: %d %s", code, body)
	}
	hookState("pid=4242\nbuild=\noff=\n")
	if code, body := tgGet(t, srv.URL+"/v1/enginex/trackgain/status?deck=1"); code != 200 || strings.Contains(body, `"appliedDb":5`) {
		t.Fatalf("a stale applied file reached the badge: %d %s", code, body)
	}
}
