package webui

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Cd1s/EngineX-OS/pkg/deemixclient"
	"github.com/Cd1s/EngineX-OS/pkg/providers"
)

// Whose track a number of Engine's TIDAL slot is (#513).
//
// Engine loads "streaming://TIDAL/Track/<number>" by its number alone, for TIDAL's own tracks and for the rows of every EngineX service,
// and a playlist, History or the Prepare list keeps such rows after another service was opened. The open service does not say whose the
// row is, and the wrong answer plays another song. ownRow is the one place that decides, for every route that takes a number.

// loadHeader tells the UI whose track a number is, whatever service is open: "own" for the gateway's, "tidal" for TIDAL's.
const loadHeader = "X-Enginex-Load"

const (
	maxTidalRows = 4096    // numbers TIDAL listed that the gateway gave out too
	maxSlotLoads = 256     // loads remembered for the decks
	maxListBytes = 4 << 20 // of a TIDAL list, on the wire and unpacked
)

// ownRow is the gateway's row under a number, and whether the number is the gateway's: it gave the number out, and TIDAL has not listed a
// track under it since. TIDAL's numbers run past the gateway's, so one it never listed says nothing: TIDAL has some song there nearly
// always. Without a TIDAL login every number the gateway gave out is its own.
func (g *tidalGateway) ownRow(id int64) (trackRef, bool) {
	g.mu.Lock()
	ref, own := g.tracks[id]
	_, listed := g.tidalRows[id]
	g.mu.Unlock()
	if !own || listed && g.hasRealAuth() {
		return trackRef{}, false
	}
	return ref, true
}

// loadedRow is ownRow for what a deck holds: a list opened after the load changes nothing for the deck.
func (g *tidalGateway) loadedRow(net string) (int64, trackRef, bool) {
	id, ok := gatewayTrackID(net)
	if !ok {
		return 0, trackRef{}, false
	}
	g.mu.Lock()
	ref, known := g.tracks[id]
	tidals, asked := g.slotLoads[id]
	g.mu.Unlock()
	if !asked {
		ref, known = g.ownRow(id)
	} else if tidals {
		known = false
	}
	if !known {
		return 0, trackRef{}, false
	}
	return id, ref, true
}

// noteLoad remembers whose track a load got.
func (g *tidalGateway) noteLoad(id int64, tidals bool) {
	g.mu.Lock()
	was, asked := g.slotLoads[id]
	if g.slotLoads == nil {
		g.slotLoads, g.slotLoadSeen = map[int64]bool{}, map[int64]int64{}
	}
	g.seq++
	g.slotLoads[id], g.slotLoadSeen[id] = tidals, g.seq
	evict(g.slotLoadSeen, maxSlotLoads, func(id int64) { delete(g.slotLoads, id) })
	g.mu.Unlock()
	if sh := g.s.shadow; asked && was != tidals && sh != nil { // the other song's file
		sh.mu.Lock()
		delete(sh.streamFiles, streamingTrackURI+strconv.FormatInt(id, 10))
		sh.mu.Unlock()
	}
}

// trackRequest is the track Engine asks for when it loads one.
func trackRequest(method, clean string) (int64, bool) {
	rest, ok := strings.CutPrefix(clean, "/v1/tracks/")
	if !ok || method != http.MethodGet && method != http.MethodHead {
		return 0, false
	}
	number, endpoint, _ := strings.Cut(rest, "/")
	switch endpoint {
	case "", "playbackinfopostpaywall", "playbackinfopostpaywall/v4", "streamurl":
	default:
		return 0, false
	}
	id, err := strconv.ParseInt(number, 10, 64)
	return id, err == nil
}

// tidalRow clears a load that goes to TIDAL. The number is none of this gateway's, but a drive can hold rows that another player's gateway
// numbered: when the libraries on this deck know the row, TIDAL's track must be that song. With TIDAL open the row is TIDAL's nearly
// always: there only a track of another title and another artist is refused, and a slow or missing answer refuses nothing.
func (g *tidalGateway) tidalRow(ctx context.Context, id int64, tidalOpen bool) error {
	g.mu.Lock()
	cleared := g.slotLoads[id]
	g.mu.Unlock()
	if cleared {
		return nil
	}
	rows := g.libraryRows(ctx, id)
	if len(rows) == 0 {
		return nil
	}
	if tidalOpen {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
	}
	var v tidalTrack
	country, err := g.tidalCountry(ctx)
	if err == nil {
		err = g.tidalGet(ctx, "/v1/tracks/"+strconv.FormatInt(id, 10), url.Values{"countryCode": {country}}, &v)
	}
	if err != nil {
		if tidalOpen {
			return nil // Engine's own request gets TIDAL's answer
		}
		return err
	}
	for _, row := range rows {
		if row.DurationMS <= 0 {
			row.DurationMS = v.Duration * 1000
		}
		if v.ID == id && (v.is(row) || tidalOpen && v.near(row)) {
			return nil
		}
	}
	return errOtherSong
}

// near reports whether row shares the title or an artist with this track.
func (v tidalTrack) near(row providers.Track) bool {
	if deemixclient.SearchTitle(v.Title) == deemixclient.SearchTitle(row.Title) {
		return true
	}
	artist := strings.ToLower(row.Artist)
	for _, a := range v.Artists {
		if a.Name != "" && strings.Contains(artist, strings.ToLower(a.Name)) {
			return true
		}
	}
	return false
}

// libraryRows are the tracks this deck's libraries and drives hold under a number of the TIDAL slot. Read-only, one indexed query each.
func (g *tidalGateway) libraryRows(ctx context.Context, id int64) []providers.Track {
	if g.s.shadow == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	dir := filepath.Join(g.s.shadow.dataRoot, "AppDataUser/AIR Music Technology/Engine/Engine Library/Database2")
	files := []string{filepath.Join(dir, "stm.db")}
	for _, mdb := range streamedRowLibraries(g.s.shadow.dataRoot, g.s.shadow.mediaRoot) {
		files = append(files, mdb, filepath.Join(filepath.Dir(mdb), "hm.db"))
	}
	var out []providers.Track
	for _, file := range files {
		if st, err := os.Stat(file); err != nil || !st.Mode().IsRegular() {
			continue
		}
		db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: file}).String()+"?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(500)")
		if err != nil {
			continue
		}
		rows, err := db.QueryContext(ctx, `SELECT title, COALESCE(artist, ''), COALESCE(length, 0) FROM Track WHERE uri = ? AND title <> '' LIMIT 8`,
			streamingTrackURI+strconv.FormatInt(id, 10))
		for err == nil && rows.Next() {
			var t providers.Track
			if rows.Scan(&t.Title, &t.Artist, &t.DurationMS) == nil {
				t.DurationMS *= 1000
				out = append(out, t)
			}
		}
		if rows != nil {
			rows.Close()
		}
		db.Close()
	}
	return out
}

// tidalSignInNotice answers a load that needs a new TIDAL sign-in while another service is open. TIDAL's 401 would sign Engine out of
// the slot, which the open service uses too, and take the tracks off the decks (#336 S10, #224); a 403 only shows its message.
func (g *tidalGateway) tidalSignInNotice(w http.ResponseWriter) {
	msg := "TIDAL needs a new sign-in on this deck. Open TIDAL in Sources."
	switch g.uiLang() {
	case "zh-Hans":
		msg = "TIDAL 需要在本机重新登录。请在音源列表打开 TIDAL。"
	case "zh-Hant":
		msg = "TIDAL 需要在本機重新登入。請在音源列表開啟 TIDAL。"
	case "es":
		msg = "TIDAL necesita que inicies sesión de nuevo en este equipo. Abre TIDAL en Fuentes."
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusForbidden)
	json.NewEncoder(w).Encode(map[string]any{"status": http.StatusForbidden, "subStatus": 5002, "userMessage": msg, "error": msg})
}

// failTidalLoad answers a load TIDAL cannot serve while another service is open, never with a 401.
func (g *tidalGateway) failTidalLoad(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errTidalSignIn):
		g.tidalSignInNotice(w)
	case errors.Is(err, errOtherSong), errors.Is(err, errTidalNoTrack):
		fail(w, http.StatusNotFound, errors.New("track not found; browse it on the deck first"))
	default:
		fail(w, http.StatusBadGateway, errors.New("could not reach TIDAL"))
	}
}

// signedOut reports whether resp is a 401 that would sign Engine out. The body stays readable.
func signedOut(resp *http.Response) (bool, error) {
	if resp.StatusCode != http.StatusUnauthorized {
		return false, nil
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
	resp.Body.Close()
	if err != nil || len(b) > 65536 {
		return false, errTidalTransient
	}
	resp.Body = io.NopCloser(bytes.NewReader(b))
	return isTidalSessionLogout401(b), nil
}

// tidalListRequest reports whether TIDAL's answer can list tracks to Engine.
func tidalListRequest(method, clean string) bool {
	if _, load := trackRequest(method, clean); load || method != http.MethodGet {
		return false
	}
	return strings.HasPrefix(clean, "/v1/")
}

// noteTidalList reads along as a list of TIDAL's passes to Engine, and marks the numbers in it that the gateway gave out too as TIDAL's
// (ownRow), until a list of the gateway's shows them again (trackJSON). The list itself is neither held back nor changed.
func (g *tidalGateway) noteTidalList(resp *http.Response) {
	encoding := resp.Header.Get("Content-Encoding")
	if resp.StatusCode != http.StatusOK || resp.Body == nil || !strings.Contains(resp.Header.Get("Content-Type"), "json") || encoding != "" && encoding != "gzip" {
		return
	}
	g.mu.Lock()
	none := len(g.tracks) == 0
	g.mu.Unlock()
	if !none {
		resp.Body = &listReader{ReadCloser: resp.Body, done: func(b []byte) { g.markTidalRows(b, encoding == "gzip") }}
	}
}

type listReader struct {
	io.ReadCloser
	seen []byte
	done func([]byte)
}

func (l *listReader) Read(p []byte) (int, error) {
	n, err := l.ReadCloser.Read(p)
	if l.done != nil {
		if len(l.seen)+n > maxListBytes {
			l.seen, l.done = nil, nil
			return n, err
		}
		l.seen = append(l.seen, p[:n]...)
		if err == io.EOF {
			l.done(l.seen)
			l.seen, l.done = nil, nil
		}
	}
	return n, err
}

// tidalListItem is a track, or a playlist's entry around one. Albums, artists and videos number their own: only a track has both fields.
type tidalListItem struct {
	ID                        int64
	TrackNumber, AudioQuality json.RawMessage
	Item                      *tidalListItem
}

func (g *tidalGateway) markTidalRows(b []byte, zipped bool) {
	if zipped {
		z, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return
		}
		if b, err = io.ReadAll(io.LimitReader(z, maxListBytes)); err != nil {
			return
		}
	}
	var list struct {
		Items  []tidalListItem
		Tracks struct{ Items []tidalListItem } // a search
	}
	json.Unmarshal(b, &list) // a field of another type (an album's, a playlist's) leaves the rest
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, v := range append(list.Items, list.Tracks.Items...) {
		if v.Item != nil {
			v = *v.Item
		}
		if _, ours := g.tracks[v.ID]; !ours || v.TrackNumber == nil || v.AudioQuality == nil {
			continue
		}
		if g.tidalRows == nil {
			g.tidalRows = map[int64]int64{}
		}
		g.seq++
		g.tidalRows[v.ID] = g.seq
	}
	evict(g.tidalRows, maxTidalRows, func(int64) {})
}
