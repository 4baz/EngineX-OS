package webui

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/Cd1s/EngineX-OS/internal/testfixture"
	"github.com/Cd1s/EngineX-OS/pkg/enginedb"
	"github.com/Cd1s/EngineX-OS/pkg/rekordbox"
)

// rbxLegacyEntry is one 36-byte entry of 0x2104's cue list: loop flag, cue flag and hot cue
// number first, then the position and the loop end in half frames at 12 and 16.
func rbxLegacyEntry(loop, cue, hot byte, start, end uint32) []byte {
	e := make([]byte, 36)
	e[0], e[1], e[2] = loop, cue, hot
	binary.LittleEndian.PutUint32(e[12:], start)
	binary.LittleEndian.PutUint32(e[16:], end)
	return e
}

// rbxExtEntry is one entry of 0x2b04 as rekordbox 7 sends it: its own length, the hot cue at 4,
// 1 cue / 2 loop at 6, start and end in ms at 12 and 16, the colour ID at 0x22, the comment
// (UTF-16LE with its NUL, its byte size at 0x48) from 0x4a, then c, r, g, b.
func rbxExtEntry(hot, kind byte, ms, end uint32, name string) []byte {
	text := utf16.Encode([]rune(name + "\x00"))
	e := make([]byte, 0x4e+2*len(text)+4)
	binary.LittleEndian.PutUint32(e, uint32(len(e)))
	e[4], e[6] = hot, kind
	binary.LittleEndian.PutUint32(e[12:], ms)
	binary.LittleEndian.PutUint32(e[16:], end)
	e[0x22] = 3
	binary.LittleEndian.PutUint16(e[0x48:], uint16(2*len(text)))
	for i, v := range text {
		binary.LittleEndian.PutUint16(e[0x4a+2*i:], v)
	}
	q := 0x4e + 2*len(text)
	e[q], e[q+1], e[q+2], e[q+3] = 9, 0x30, 0x60, 0x90
	return e
}

func TestRbxLegacyCueListReadsHotMemoryAndLoops(t *testing.T) {
	var b []byte
	// Hot cue A at 2 s, hot cue B as a loop from 4 s to 5 s, a memory cue at 10 s.
	b = append(b, rbxLegacyEntry(0, 1, 1, 300, 0)...)
	b = append(b, rbxLegacyEntry(1, 1, 2, 600, 750)...)
	b = append(b, rbxLegacyEntry(0, 1, 0, 1500, 0)...)
	// Not cues: an empty slot, a ninth hot cue, no position, a loop with no end and one that
	// ends before it starts.
	b = append(b, rbxLegacyEntry(0, 0, 0, 0, 0)...)
	b = append(b, rbxLegacyEntry(0, 1, 9, 900, 0)...)
	b = append(b, rbxLegacyEntry(0, 1, 3, 0xffffffff, 0)...)
	b = append(b, rbxLegacyEntry(1, 1, 0, 1200, 0xffffffff)...)
	b = append(b, rbxLegacyEntry(1, 1, 0, 1200, 1000)...)
	b = append(b, 0, 0, 0) // padding
	cues, valid := rbxParseLegacyCueList(b)
	if !valid {
		t.Fatal("zero padding made the list invalid")
	}
	want := []rekordbox.Cue{{HotCue: 1, TimeMS: 2000}, {HotCue: 2, TimeMS: 4000, EndMS: 5000, Loop: true}, {TimeMS: 10000}}
	if len(cues) != len(want) {
		t.Fatalf("cues: %+v", cues)
	}
	for i, c := range cues {
		if c != want[i] {
			t.Fatalf("cue %d: %+v, want %+v", i, c, want[i])
		}
	}
	if _, valid := rbxParseLegacyCueList(append(bytes.Clone(b), 1)); valid {
		t.Fatal("bytes that are not padding left after the entries were accepted")
	}
	if c, valid := rbxParseLegacyCueList(nil); !valid || len(c) != 0 {
		t.Fatalf("an empty list: %v %v", c, valid)
	}
}

func TestRbxCueListToleratesPaddingAndSlotsEngineDoesNotHave(t *testing.T) {
	var b []byte
	b = append(b, rbxExtEntry(1, 1, 2000, 0xffffffff, "Drop")...)
	// A ninth hot cue must not discard the list; nor a loop that ends before it starts.
	b = append(b, rbxExtEntry(9, 1, 3000, 0xffffffff, "")...)
	b = append(b, rbxExtEntry(0, 2, 8000, 9000, "")...)
	b = append(b, rbxExtEntry(0, 2, 8000, 7000, "")...)
	// rekordbox pads the reply.
	b = append(b, make([]byte, 12)...)
	cues, valid := rbxParseCueList(b)
	if !valid || len(cues) != 2 {
		t.Fatalf("valid=%v cues=%+v", valid, cues)
	}
	if c := cues[0]; c.HotCue != 1 || c.TimeMS != 2000 || c.Name != "Drop" || c.ColorCode != 9 || c.Color != [4]byte{255, 0x30, 0x60, 0x90} {
		t.Fatalf("hot cue: %+v", c)
	}
	if c := cues[1]; c.HotCue != 0 || !c.Loop || c.TimeMS != 8000 || c.EndMS != 9000 {
		t.Fatalf("memory loop: %+v", c)
	}
	if _, valid := rbxParseCueList(append(bytes.Clone(b), 0xde, 0xad)); valid {
		t.Fatal("a cut list was accepted")
	}
}

// cueLink answers the cue requests of a rekordbox computer as the test says.
type cueLink struct {
	analysedRbxLink
	mu          sync.Mutex
	ext, legacy []byte
	extErr      error
	legacyErr   error
	asked       []string
}

func (l *cueLink) CuesExtended(uint32) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked = append(l.asked, "2b04")
	return l.ext, l.extErr
}

func (l *cueLink) Cues(uint32) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked = append(l.asked, "2104")
	return l.legacy, l.legacyErr
}

func TestRbxReadCuesFallsBackToThePlainList(t *testing.T) {
	legacy := append(rbxLegacyEntry(0, 1, 1, 300, 0), rbxLegacyEntry(0, 1, 0, 1500, 0)...)
	ext := rbxExtEntry(2, 1, 4000, 0xffffffff, "")
	errNo := context.DeadlineExceeded

	// rekordbox 7.3: the coloured list is empty (status 50), the plain one has the cues.
	l := &cueLink{ext: nil, legacy: legacy}
	cues, hash, ok := rbxReadCues(l, 1)
	if !ok || len(cues) != 2 || cues[0].HotCue != 1 || cues[0].TimeMS != 2000 || cues[1].TimeMS != 10000 || hash != sha256.Sum256(legacy) {
		t.Fatalf("plain list not used: ok=%v cues=%+v", ok, cues)
	}
	// The coloured list is read when it has cues, and the plain one is then not asked.
	l = &cueLink{ext: ext, legacy: legacy}
	if cues, hash, ok = rbxReadCues(l, 1); !ok || len(cues) != 1 || cues[0].HotCue != 2 || hash != sha256.Sum256(ext) || len(l.asked) != 1 {
		t.Fatalf("coloured list: ok=%v cues=%+v asked=%v", ok, cues, l.asked)
	}
	// The coloured list is refused: the plain one still answers.
	l = &cueLink{extErr: errNo, legacy: legacy}
	if cues, _, ok = rbxReadCues(l, 1); !ok || len(cues) != 2 {
		t.Fatalf("after an error: ok=%v cues=%+v", ok, cues)
	}
	// A track with no cue in either list has none, and the answer is a valid one.
	l = &cueLink{}
	if cues, hash, ok = rbxReadCues(l, 1); !ok || len(cues) != 0 || hash != sha256.Sum256(nil) {
		t.Fatalf("no cues: ok=%v cues=%+v", ok, cues)
	}
	// Neither answered: nothing is known, and a stored fingerprint stays.
	l = &cueLink{extErr: errNo, legacyErr: errNo}
	if _, _, ok = rbxReadCues(l, 1); ok {
		t.Fatal("two errors counted as an answer")
	}
	// A list that is cut is not an answer either.
	l = &cueLink{ext: ext[:len(ext)-3], legacy: legacy[:50]}
	if _, _, ok = rbxReadCues(l, 1); ok {
		t.Fatal("cut lists counted as an answer")
	}
}

// rbxWaveBytes is a one-byte-per-entry waveform whose heights rise and fall.
func rbxWaveBytes(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i%31+1) | 0x20
	}
	return b
}

func TestRbxDetailWaveformShapes(t *testing.T) {
	raw := rbxWaveBytes(1500)
	w, ok := rbxDetailWaveform(raw)
	if !ok || w.Tag != "PWV3" || w.EntryBytes != 1 || !bytes.Equal(w.Data, raw) {
		t.Fatalf("raw detail: %v %+v", ok, w.Tag)
	}
	if _, ok := rbxDetailWaveform(make([]byte, 1500)); ok {
		t.Fatal("a waveform of zeros is the answer of a track rekordbox has not analysed")
	}
	if _, ok := rbxDetailWaveform(raw[:40]); ok {
		t.Fatal("less than a second of detail was taken")
	}
	// The reply as an analysis section: PWV5 with its own header, behind padding.
	sec := make([]byte, 24+2*300)
	copy(sec, "PWV5")
	binary.BigEndian.PutUint32(sec[4:], 24)
	binary.BigEndian.PutUint32(sec[8:], uint32(len(sec)))
	binary.BigEndian.PutUint32(sec[12:], 2)
	binary.BigEndian.PutUint32(sec[16:], 300)
	for i := 24; i < len(sec); i++ {
		sec[i] = byte(i) | 4
	}
	w, ok = rbxDetailWaveform(append(bytes.Clone(sec), 0, 0, 0, 0))
	if !ok || w.Tag != "PWV5" || w.EntryBytes != 2 || len(w.Data) != 600 {
		t.Fatalf("section: %v %+v", ok, w)
	}
}

func TestRbxPreviewWaveformShapes(t *testing.T) {
	// A player's reply: 400 columns of two layers, then the 100-byte compact preview.
	b := make([]byte, 900)
	for i := 0; i < 400; i++ {
		b[2*i] = byte(i%24) | 0x20 // the front layer: a height and the whiteness above it
		b[2*i+1] = byte(i%24)/2 | 0x40
	}
	w, ok := rbxPreviewWaveform(b)
	if !ok || w.Tag != "PWAV" || w.EntryBytes != 1 || len(w.Data) != 400 {
		t.Fatalf("900 bytes: %v %+v", ok, w)
	}
	for i, v := range w.Data {
		if v != byte(i%24) {
			t.Fatalf("column %d is %d, want %d", i, v, i%24)
		}
	}
	if w, ok = rbxPreviewWaveform(rbxWaveBytes(400)); !ok || w.Tag != "PWAV" || len(w.Data) != 400 {
		t.Fatalf("400 bytes: %v %+v", ok, w.Tag)
	}
	if w, ok = rbxPreviewWaveform(rbxWaveBytes(7200)); !ok || w.Tag != "PWV4" || w.EntryBytes != 6 || len(w.Data) != 7200 {
		t.Fatalf("colour preview: %v %+v", ok, w.Tag)
	}
	for _, n := range []int{0, 17, 399, 1000, 7199} {
		if _, ok := rbxPreviewWaveform(rbxWaveBytes(n)); ok {
			t.Fatalf("%d bytes are not a preview", n)
		}
	}
	if _, ok := rbxPreviewWaveform(make([]byte, 900)); ok {
		t.Fatal("a preview of zeros was taken")
	}
}

// rb73Link is rekordbox 7.3 as #434 describes it: grid over 0x2204, but status 50 to every
// 0x2c04 tag, an empty coloured cue list and the cues and waveforms only as a CDJ asks for them.
type rb73Link struct {
	analysedRbxLink
	mu     sync.Mutex
	tags   []string
	asked  []string
	legacy []byte
	detail []byte
	prefix []byte
	// section is what 0x2c04 hands out for the tag named answered; every other tag has status 50.
	answered string
	section  []byte
}

func (l *rb73Link) Analysis(id uint32, tag, file string) ([]byte, error) {
	l.mu.Lock()
	l.tags = append(l.tags, tag)
	l.mu.Unlock()
	if tag == l.answered && l.section != nil {
		return append(binary.LittleEndian.AppendUint32(nil, uint32(len(l.section))), l.section...), nil
	}
	return nil, nil
}

func (l *rb73Link) CuesExtended(uint32) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked = append(l.asked, "2b04")
	return nil, nil
}

func (l *rb73Link) Cues(uint32) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked = append(l.asked, "2104")
	return l.legacy, nil
}

func (l *rb73Link) WaveformDetail(uint32) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked = append(l.asked, "2904")
	return l.detail, nil
}

func (l *rb73Link) WaveformPreview(uint32) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked = append(l.asked, "2004")
	return l.prefix, nil
}

func rbxTestTrack() rekordbox.Track {
	return rekordbox.Track{ID: 1, SampleRate: 48000, SampleCount: 3 * 48000, Duration: 3, BPM: 120, Title: "First", Artist: "Artist One"}
}

func TestRbxAnalysisTakesWaveformAndCuesFromTheCDJRequests(t *testing.T) {
	legacy := append(rbxLegacyEntry(0, 1, 1, 300, 0), rbxLegacyEntry(0, 1, 0, 1500, 0)...)
	for _, tc := range []struct {
		name    string
		detail  []byte
		preview []byte
		tag     string
		asked   []string
	}{
		{"detail", rbxWaveBytes(450), nil, "PWV3", []string{"2904", "2b04", "2104"}},
		{"preview", nil, append(rbxWaveBytes(800), make([]byte, 100)...), "PWAV", []string{"2904", "2004", "2b04", "2104"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := &rb73Link{legacy: legacy, detail: tc.detail, prefix: tc.preview}
			a := rbxAnalysis(l, 1)
			if len(a.Waveforms) != 1 || a.Waveforms[0].Tag != tc.tag {
				t.Fatalf("waveforms: %+v", a.Waveforms)
			}
			if len(a.Beats) != 2 || a.Beats[0].BPM != 120 {
				t.Fatalf("the grid of 0x2204 was lost: %+v", a.Beats)
			}
			if len(a.Cues) != 2 || a.Cues[0].HotCue != 1 || a.Cues[0].TimeMS != 2000 || a.Cues[1].HotCue != 0 || a.Cues[1].TimeMS != 10000 {
				t.Fatalf("cues of the plain list: %+v", a.Cues)
			}
			p, err := enginedb.EncodePerformance(rbxTestTrack(), a)
			if err != nil || !p.Complete || len(p.Overview) == 0 || len(p.Beats) == 0 || len(p.QuickCues) == 0 {
				t.Fatalf("a deck is left to analyse the track: complete=%v overview=%d beats=%d cues=%d err=%v", p.Complete, len(p.Overview), len(p.Beats), len(p.QuickCues), err)
			}
			// What Engine gets is what rekordbox sent: the same cues as an export's ANLZ gives.
			want, err := enginedb.EncodePerformance(rbxTestTrack(), &rekordbox.Analysis{Beats: a.Beats, Waveforms: a.Waveforms,
				Cues: []rekordbox.Cue{{HotCue: 1, TimeMS: 2000}, {TimeMS: 10000}}})
			if err != nil || !bytes.Equal(p.QuickCues, want.QuickCues) || !bytes.Equal(p.Overview, want.Overview) {
				t.Fatalf("performance differs from the same data as an export: %v", err)
			}
			if !equalStrings(l.asked, tc.asked) {
				t.Fatalf("requests %v, want %v", l.asked, tc.asked)
			}
		})
	}
}

// Without a waveform anywhere the track stays unanalysed, as before: nothing is made up.
func TestRbxAnalysisWithoutAnyWaveformIsNotComplete(t *testing.T) {
	l := &rb73Link{}
	a := rbxAnalysis(l, 1)
	if rbxHasWave(a) {
		t.Fatalf("waveforms from nothing: %+v", a.Waveforms)
	}
	p, err := enginedb.EncodePerformance(rbxTestTrack(), a)
	if err != nil || p.Complete || len(p.Overview) != 0 {
		t.Fatalf("complete=%v overview=%d err=%v", p.Complete, len(p.Overview), err)
	}
	// Every tag of 0x2c04 was asked best first, then the detail, then the preview.
	if want := []string{"PQTZ", "PCO2", "PCOB", "PWV7", "PWV5", "PWV4", "PWV3", "PWAV"}; !equalStrings(l.tags, want) {
		t.Fatalf("0x2c04 asked %v, want %v", l.tags, want)
	}
	if want := []string{"2904", "2004", "2b04", "2104"}; !equalStrings(l.asked, want) {
		t.Fatalf("requests %v, want %v", l.asked, want)
	}
}

// The best tag that answers ends the questions: the load waits for rekordbox's answers.
func TestRbxAnalysisStopsAtTheBestWaveformTag(t *testing.T) {
	// A PWV7 section of 20 entries of 3 bytes, as 0x2c04 hands it out.
	sec := make([]byte, 24+60)
	copy(sec, "PWV7")
	binary.BigEndian.PutUint32(sec[4:], 24)
	binary.BigEndian.PutUint32(sec[8:], uint32(len(sec)))
	binary.BigEndian.PutUint32(sec[12:], 3)
	binary.BigEndian.PutUint32(sec[16:], 20)
	for i := 24; i < len(sec); i++ {
		sec[i] = 40
	}
	l := &rb73Link{answered: "PWV7", section: sec}
	a := rbxAnalysis(l, 1)
	if len(a.Waveforms) != 1 || a.Waveforms[0].Tag != "PWV7" || len(a.Waveforms[0].Data) != 60 {
		t.Fatalf("waveforms: %+v", a.Waveforms)
	}
	if want := []string{"PQTZ", "PCO2", "PCOB", "PWV7"}; !equalStrings(l.tags, want) {
		t.Fatalf("0x2c04 asked %v after PWV7 answered, want %v", l.tags, want)
	}
	for _, k := range l.asked {
		if k == "2904" || k == "2004" {
			t.Fatalf("a CDJ waveform request was made with PWV7 in hand: %v", l.asked)
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// A load from rekordbox 7.3 leaves Engine a complete analysis: the grid, both cue kinds and the
// overview, all published before the load's answer, so the deck does not analyse the track.
func TestRekordboxLoadLeavesWaveformAndCuesWhere0x2c04AndTheColouredListAreEmpty(t *testing.T) {
	paths := map[uint32]string{1: "/Users/dj/Music/x.flac", 2: "/Users/dj/Music/y.flac"}
	e := newRbxEnv(t, paths)
	os.WriteFile(filepath.Join(e.share, "x.flac"), flac48k(4096), 0o644)
	link := &rb73Link{
		analysedRbxLink: analysedRbxLink{fakeRbxLink{paths}},
		legacy:          append(rbxLegacyEntry(0, 1, 1, 300, 0), rbxLegacyEntry(1, 1, 0, 600, 750)...),
		detail:          rbxWaveBytes(450),
	}
	dialRekordbox = func(context.Context, net.IP, byte) (rbxLink, error) { return link, nil }
	old := rbxAnalysisDir
	rbxAnalysisDir = t.TempDir()
	t.Cleanup(func() { rbxAnalysisDir = old })
	t.Cleanup(rbxAnalysisJobs.Wait)
	ids, _ := e.trackIDs(t, "Tracks")
	tidalGet(t, e.base, "/v1/tracks/"+strconv.FormatInt(ids["First"], 10)+"/playbackinfopostpaywall", 200, nil)
	var b []byte
	for i := 0; i < 300 && len(b) == 0; i++ {
		b, _ = os.ReadFile(rbxAnalysisPath(ids["First"]))
		time.Sleep(10 * time.Millisecond)
	}
	if !bytes.HasPrefix(b, []byte(rbxAnalysisMagic)) {
		t.Fatalf("no analysis left for the hook: %q", b)
	}
	blobs := rbxTestBlobs(t, b)
	if len(blobs[1]) == 0 || len(blobs[2]) == 0 || len(blobs[3]) == 0 || len(blobs[4]) == 0 {
		t.Fatalf("a field is empty: track=%d overview=%d grid=%d cues=%d loops=%d", len(blobs[0]), len(blobs[1]), len(blobs[2]), len(blobs[3]), len(blobs[4]))
	}
	if b[len(b)-1] != 1 {
		t.Fatal("the analysis is not marked complete, so Engine analyses the track")
	}
	want, err := enginedb.EncodePerformance(rbxTestTrack(), rbxAnalysis(link, 1))
	if err != nil || !bytes.Equal(blobs[1], want.Overview) || !bytes.Equal(blobs[3], want.QuickCues) || !bytes.Equal(blobs[4], want.Loops) {
		t.Fatalf("blobs differ from the analysis of the same answers: %v", err)
	}
}

// rbxLoopEditLink is a track whose only cue is hot cue A as a loop whose end the DJ moves.
type rbxLoopEditLink struct {
	analysedRbxLink
	end *atomic.Uint32
}

func (rbxLoopEditLink) Analysis(uint32, string, string) ([]byte, error) { return nil, nil }

func (l rbxLoopEditLink) CuesExtended(uint32) ([]byte, error) {
	return rbxExtEntry(1, 2, 2000, l.end.Load(), "Loop"), nil
}

// A loop's end moves and nothing else of the cues does: the quick cues are the same, and the
// loops blob is what changed. The refresh at a load must write it too.
func TestRekordboxManifestRefreshesALoopEndWithItsCues(t *testing.T) {
	paths := map[uint32]string{1: "/Users/dj/Music/x.m4a"}
	e := newRbxEnv(t, paths)
	if err := os.WriteFile(filepath.Join(e.share, "x.m4a"), testfixture.AACWithPriming(), 0o644); err != nil {
		t.Fatal(err)
	}
	old := rbxAnalysisDir
	rbxAnalysisDir = t.TempDir()
	t.Cleanup(func() { rbxAnalysisDir = old })
	t.Cleanup(rbxAnalysisJobs.Wait)
	var end atomic.Uint32
	end.Store(4000)
	link := rbxLoopEditLink{analysedRbxLink{fakeRbxLink{paths}}, &end}
	dialRekordbox = func(context.Context, net.IP, byte) (rbxLink, error) { return link, nil }
	ids, _ := e.trackIDs(t, "Tracks")
	rbxAnalysisJobs.Wait()
	id := ids["First"]
	before, err := os.ReadFile(rbxAnalysisPath(id))
	if err != nil {
		t.Fatal(err)
	}
	end.Store(6000)
	tidalGet(t, e.base, fmt.Sprintf("/v1/tracks/%d/playbackinfopostpaywall", id), 200, nil)
	after, err := os.ReadFile(rbxAnalysisPath(id))
	if err != nil {
		t.Fatal(err)
	}
	grid, _ := link.BeatGrid(1)
	cues, _ := link.CuesExtended(1)
	want, err := enginedb.EncodePerformance(rekordbox.Track{SampleRate: 44100, SampleCount: 21435392, StartOffsetSamples: 2048},
		&rekordbox.Analysis{Beats: rbxBeatGrid(grid), Cues: rbxCueList(cues)})
	was, got := rbxTestBlobs(t, before), rbxTestBlobs(t, after)
	if err != nil || len(want.Loops) == 0 || bytes.Equal(was[4], got[4]) || !bytes.Equal(got[4], want.Loops) {
		t.Fatalf("the loop's new end was not published: %v", err)
	}
	if !bytes.Equal(was[3], got[3]) {
		t.Fatal("the quick cues changed with a loop end")
	}
}
