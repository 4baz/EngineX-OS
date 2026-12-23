package webui

import (
	"fmt"
	"math"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Cd1s/EngineX-OS/pkg/analyzer"
)

// Track Gain on Load of streamed tracks (#470): a DJ loaded a Deezer track with Track Gain at -3 dB on an SC LIVE 4; the
// overview was drawn, and neither a flashing nor a final value ever showed. Every service's track rides Engine's TIDAL
// slot, and the deck names it streaming://TIDAL/Track/<number> alone, which Track Gain took for "no file".

type streamedGainFix struct {
	*streamGainRig
	base string
	busy atomic.Bool  // Engine analyses: the pass waits
	now  atomic.Int64 // the clock, in nanoseconds since the start
	t0   time.Time
}

func newStreamedGainFix(t *testing.T) *streamedGainFix {
	t.Helper()
	noOtherTestsDecks(t)
	f := &streamedGainFix{streamGainRig: newStreamGainRig(t), t0: time.Now()}
	tgResetState()
	t.Cleanup(tgResetState)
	tgAppliedFile(t)
	oldFeed, oldNow := trackGainFeedPath, trackGainNow
	trackGainFeedPath = filepath.Join(t.TempDir(), "track-gain")
	trackGainNow = func() time.Time { return f.t0.Add(time.Duration(f.now.Load())) }
	t.Cleanup(func() { trackGainFeedPath, trackGainNow = oldFeed, oldNow })
	fakeEngineAnalysers(t, 0, 0, time.Millisecond, &f.busy)
	srv := httptest.NewServer(f.s)
	t.Cleanup(srv.Close)
	f.base = srv.URL
	return f
}

func (f *streamedGainFix) add(d time.Duration) { f.now.Add(int64(d)) }

// load is what the deck's tick posts for a streamed track.
func (f *streamedGainFix) load(t *testing.T, deck int, id int64) trackGainReply {
	t.Helper()
	code, r := tgPost(t, f.base, fmt.Sprintf("deck=%d&line=0&play=0&net=%s&uri=%s&tid=%d", deck, url.QueryEscape("net://52fdfc07-2182-654f-163f-5f0f9a621d72/(Unknown)"),
		url.QueryEscape(fmt.Sprintf("streaming://TIDAL/Track/%d", id)), id))
	if code != 200 {
		t.Fatalf("load deck %d: %d", deck, code)
	}
	return r
}

// play is the tick's repeat of a deck's play state.
func (f *streamedGainFix) play(t *testing.T, deck, state int) {
	t.Helper()
	if code, _ := tgPost(t, f.base, fmt.Sprintf("deck=%d&play=%d", deck, state)); code != 200 {
		t.Fatalf("play deck %d: %d", deck, code)
	}
}

// answer lets the hook publish what it made of the channel's last record.
func (f *streamedGainFix) answer(t *testing.T, deck int, db float32) {
	t.Helper()
	flags, serial, lufs, _ := tgFeed(t, deck-1)
	active := uint32(trackGainAppliedActive)
	if flags&trackGainValid == 0 {
		active = 0
	}
	tgApplied(t, deck-1, active, serial, db, lufs, 6)
}

func (f *streamedGainFix) streamed(t *testing.T, id int64, drive float64) string {
	t.Helper()
	dl := filepath.Join(f.dataRoot, "downloads", "TIDAL")
	if err := os.MkdirAll(dl, 0o755); err != nil {
		t.Fatal(err)
	}
	audio := filepath.Join(dl, fmt.Sprintf("%040x.wav", id))
	writeStreamGainWAV(t, audio, drive, 1)
	return audio
}

func TestStreamedGainKey(t *testing.T) {
	for _, tc := range []struct {
		uri, uuid string
		id        int64
	}{
		{"streaming://TIDAL/Track/77640617", "streamed-tidal", 77640617},
		{" streaming://SoundCloud/Track/12 ", "streamed-soundcloud", 12},
	} {
		if k, ok := streamedGainKey(tc.uri); !ok || k != (trackGainKey{tc.uuid, tc.id}) || analyzer.LoudnessFilePath(k.uuid) == "" {
			t.Errorf("%q: %+v %v", tc.uri, k, ok)
		}
	}
	for _, bad := range []string{"", "streaming://tidal/123", "streaming://TIDAL/Track/", "streaming://TIDAL/Track/0", "streaming://TIDAL/Track/-4", "streaming://TIDAL/Track/12x",
		"streaming://TIDAL/Playlist/12", "streaming://../../x/Track/12", "streaming://" + strings.Repeat("a", 41) + "/Track/1", "file:///media/USB/a.mp3", "net://x/USB/a.mp3"} {
		if k, ok := streamedGainKey(bad); ok {
			t.Errorf("%q is a streamed track: %+v", bad, k)
		}
	}
}

// The first load of a streamed track: the badge flashes while the pass runs, and when it ends the deck that stands still
// gets the gain, as with a local file. A deck that plays keeps its level; a deck that holds something else is left alone.
func TestTrackGainOfAStreamedTrackOnItsFirstLoad(t *testing.T) {
	f := newStreamedGainFix(t)
	audio := f.streamed(t, 501, -9)
	want, err := analyzer.MeasureFileLoudness(audio, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.busy.Store(true) // the pass is queued and waits for Engine's own analysis
	f.s.enqueueStreamOverviewStep(501, "deezer", audio, "streaming://TIDAL/Track/501", "stream")
	for deck, id := range map[int]int64{1: 501, 2: 501, 3: 502} {
		if r := f.load(t, deck, id); r.Known {
			t.Fatalf("deck %d: a level is known before the first measurement: %+v", deck, r)
		}
	}
	if st := tgStatus(t, f.base, 1); st.State != trackGainStateMeasuring || st.AppliedDB == nil || *st.AppliedDB != 0 {
		t.Fatalf("while the pass runs: %+v, want a flashing 0.0 dB", st)
	}
	if st := tgStatus(t, f.base, 3); st.State != trackGainStateHidden {
		t.Fatalf("a streamed track without a pass: %+v", st)
	}
	f.add(3 * time.Second)
	f.play(t, 1, trackGainStopped)
	f.play(t, 2, trackGainPlaying)
	f.play(t, 3, trackGainStopped)
	f.busy.Store(false)
	f.waitPass(t, 501, audio)

	flags, _, lufs, peak := tgFeed(t, 0)
	if flags&(trackGainValid|trackGainPeakKnown) != trackGainValid|trackGainPeakKnown || math.Abs(float64(lufs)-want.LUFS) > 0.011 || math.Abs(float64(peak)-want.PeakDB) > 0.011 {
		t.Fatalf("deck 1 after the pass: flags %d, %.2f LUFS, peak %.2f, want %.2f / %.2f", flags, lufs, peak, want.LUFS, want.PeakDB)
	}
	f.answer(t, 1, 2.5)
	if st := tgStatus(t, f.base, 1); st.State != trackGainStateMeasured || st.AppliedDB == nil || *st.AppliedDB != 2.5 {
		t.Fatalf("deck 1 after the pass: %+v", st)
	}
	for ch, what := range map[int]string{1: "plays", 2: "holds another track"} {
		if flags, _, _, _ := tgFeed(t, ch); flags&trackGainValid != 0 {
			t.Errorf("the gain of deck %d changed although it %s", ch+1, what)
		}
	}
	// The next load of the track finds the reading at once.
	if r := f.load(t, 2, 501); !r.Known || r.Source != analyzer.LoudnessBS1770 || math.Abs(r.LUFS-want.LUFS) > 0.011 {
		t.Fatalf("the next load: %+v", r)
	}
}

// The deck can report the load before the pass is queued (a slow line: the deck plays while the file still comes).
func TestTrackGainOfAStreamedTrackLoadedBeforeItsPass(t *testing.T) {
	f := newStreamedGainFix(t)
	audio := f.streamed(t, 511, -9)
	f.load(t, 1, 511)
	if st := tgStatus(t, f.base, 1); st.State != trackGainStateHidden {
		t.Fatalf("nothing measures yet: %+v", st)
	}
	f.busy.Store(true)
	f.add(40 * time.Second)                                            // longer than a badge waits without a job
	f.s.enqueueStreamOverviewStep(511, "deezer", audio, "", "enqueue") // some callers know the number only
	if st := tgStatus(t, f.base, 1); st.State != trackGainStateMeasuring {
		t.Fatalf("the pass is queued: %+v", st)
	}
	f.play(t, 1, trackGainStopped)
	f.add(3 * time.Second)
	f.play(t, 1, trackGainStopped)
	f.busy.Store(false)
	f.waitPass(t, 511, audio)
	if flags, _, _, _ := tgFeed(t, 0); flags&trackGainValid == 0 {
		t.Fatal("the deck did not get the reading")
	}
}

// A pass that gives no reading (a track of six channels, mixed down) ends the flashing; nothing is applied or kept.
func TestTrackGainOfAStreamedTrackWithoutAReading(t *testing.T) {
	f := newStreamedGainFix(t)
	f.useStreamHelper(t)
	audio, _ := f.streamHelperTrack(t, "USB-6", "library-six-channels", fmt.Sprintf("%040x", 0x521), 521, 6)
	f.busy.Store(true)
	f.s.enqueueStreamOverviewStep(521, "tidal", audio, "streaming://TIDAL/Track/521", "stream")
	f.load(t, 1, 521)
	if st := tgStatus(t, f.base, 1); st.State != trackGainStateMeasuring {
		t.Fatalf("while the pass runs: %+v", st)
	}
	f.busy.Store(false)
	f.waitPass(t, 521, audio)
	if st := tgStatus(t, f.base, 1); st.State != trackGainStateHidden {
		t.Fatalf("after a pass without a reading: %+v", st)
	}
	if _, ok := trackGainReading(trackGainKey{"streamed-tidal", 521}, ""); ok {
		t.Fatal("a reading was kept")
	}
}

// The reading outlives a restart, when /run is empty and Engine's row names no file (5.4.0: its path is the uri), and
// the passes of later loads do not write it again.
func TestTrackGainOfAStreamedTrackAfterARestart(t *testing.T) {
	f := newStreamedGainFix(t)
	audio := f.streamed(t, 531, -9)
	for range 3 {
		f.waitPass(t, 531, audio)
	}
	b, err := os.ReadFile(analyzer.LoudnessFilePath("streamed-tidal"))
	if err != nil || strings.Count(string(b), "\n") != 1 {
		t.Fatalf("kept readings after three passes: %v %q", err, b)
	}
	if !strings.Contains(string(b), `"o":true`) {
		t.Fatalf("the reading may be copied to a drive: %s", b)
	}
	tgResetState()
	if err := os.RemoveAll(f.ovDir); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(audio); err != nil { // Engine empties its downloads
		t.Fatal(err)
	}
	if r := f.load(t, 1, 531); !r.Known || r.Source != analyzer.LoudnessBS1770 {
		t.Fatalf("after a restart: %+v", r)
	}
	if flags, _, _, _ := tgFeed(t, 0); flags&trackGainValid == 0 {
		t.Fatal("after a restart the deck has no reading")
	}
	// Another service's number in another slot is another track.
	if code, r := tgPost(t, f.base, "deck=2&line=0&play=0&uri="+url.QueryEscape("streaming://SoundCloud/Track/531")); code != 200 || r.Known {
		t.Fatalf("another slot: %d %+v", code, r)
	}
}
