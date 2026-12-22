package webui

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// An MP3 is brought into memory whole, because Engine reads it whole before the first sound; of the other formats only what they
// are opened with: more would only hold the preview up.
func TestPreviewPartsAreWhatEngineReadsBeforeTheFirstSound(t *testing.T) {
	const kb = 1 << 10
	box := func(kind string, size int) []byte {
		b := make([]byte, size)
		binary.BigEndian.PutUint32(b, uint32(size))
		copy(b[4:], kind)
		return b
	}
	join := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	long := box("mdat", 600*kb) // the 64-bit form of a size
	binary.BigEndian.PutUint32(long, 1)
	binary.BigEndian.PutUint64(long[8:], 600*kb)
	broken := box("mdat", 600*kb)
	binary.BigEndian.PutUint32(broken, 900*kb)
	head := [2]int64{0, 256 * kb}
	for _, c := range []struct {
		name, ext string
		data      []byte
		want      [][2]int64
	}{
		{"an MP3", ".mp3", make([]byte, 700*kb), [][2]int64{{0, 700 * kb}}},
		{"nothing in it", ".mp3", nil, [][2]int64{{0, 0}}},
		{"a WAV", ".wav", make([]byte, 700*kb), [][2]int64{head}},
		{"an OGG, its last page tells the length", ".ogg", make([]byte, 700*kb), [][2]int64{head, {700*kb - 65307, 700 * kb}}},
		{"a short OGG", ".ogg", make([]byte, 270*kb), [][2]int64{head, {256 * kb, 270 * kb}}},
		{"a short FLAC", ".flac", make([]byte, 300), [][2]int64{{0, 300}}},
		{"an M4A, its index at the end", ".m4a", join(box("ftyp", 32), box("mdat", 600*kb), box("moov", 42*kb), box("free", 8)), [][2]int64{head, {600*kb + 32, 642*kb + 32}}},
		{"the same with a 64-bit size", ".mp4", join(box("ftyp", 32), long, box("moov", 42*kb), box("free", 8)), [][2]int64{head, {600*kb + 32, 642*kb + 32}}},
		{"an M4A, its index first", ".m4a", join(box("ftyp", 32), box("moov", 42*kb), box("mdat", 600*kb)), [][2]int64{head}},
		{"an index that reaches out of the head", ".m4a", join(box("ftyp", 32), box("moov", 300*kb), box("mdat", 600*kb)), [][2]int64{head, {256 * kb, 300*kb + 32}}},
		{"a cut M4A", ".m4a", broken, [][2]int64{head}},
		{"no boxes at all", ".m4a", make([]byte, 700*kb), [][2]int64{head}},
	} {
		if got := previewParts(bytes.NewReader(c.data), int64(len(c.data)), c.ext); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestPreviewReadAnswersAndStops(t *testing.T) {
	dir := t.TempDir()
	song, text := filepath.Join(dir, "a b%20c.MP3"), filepath.Join(dir, "notes.txt")
	for _, f := range []string{song, text} {
		if err := os.WriteFile(f, make([]byte, 3<<20), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := &Server{}
	ask := func(from, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/v1/enginex/preview/read", strings.NewReader(body))
		r.RemoteAddr = from
		w := httptest.NewRecorder()
		s.handlePreviewRead(w, r)
		return w
	}
	const deck = "127.0.0.1:4000"
	for _, c := range []struct {
		name, from, body string
		code             int
		want             string
	}{
		{"the deck's own row", deck, `{"path":"` + song + `"}`, http.StatusOK, `"ok":true`},
		{"a file that is gone still answers, so Engine can say so", deck, `{"path":"` + song + `x.mp3"}`, http.StatusOK, `"ok":false`},
		{"not a track", deck, `{"path":"` + text + `"}`, http.StatusOK, `"ok":false`},
		{"not a full path", deck, `{"path":"a.mp3"}`, http.StatusOK, `"ok":false`},
		{"a folder", deck, `{"path":"` + dir + `"}`, http.StatusOK, `"ok":false`},
		{"no JSON", deck, `x`, http.StatusBadRequest, ""},
		{"another device", "192.0.2.7:4000", `{"path":"` + song + `"}`, http.StatusForbidden, ""},
	} {
		if w := ask(c.from, c.body); w.Code != c.code || !strings.Contains(strings.ReplaceAll(w.Body.String(), " ", ""), c.want) {
			t.Errorf("%s: %d %s", c.name, w.Code, w.Body)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := readForPreview(ctx, song); !errors.Is(err, context.Canceled) {
		t.Errorf("a preview nobody waits for any more was read on: %v", err)
	}
}
