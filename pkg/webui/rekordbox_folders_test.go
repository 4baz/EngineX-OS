package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/Cd1s/EngineX-OS/pkg/prolink"
)

// playlistTitles is the page of the playlists request as the deck shows it, in order.
func (e *rbxEnv) playlistTitles(t *testing.T) []string {
	t.Helper()
	var lists tidalList
	tidalGet(t, e.base, "/v1/users/1/playlists", 200, &lists)
	var got []string
	for _, raw := range lists.Items {
		var p tidalPlaylist
		json.Unmarshal(raw, &p)
		got = append(got, p.Title)
	}
	return got
}

func (e *rbxEnv) navigate(t *testing.T, index int, title string) (int, string) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"index": index, "title": title})
	resp, err := http.Post(e.base+"/v1/enginex/rekordbox/nav", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(out)
}

// open does what the deck does when a DJ opens a row: it reads the page, finds the row there
// and tells the gateway.
func (e *rbxEnv) open(t *testing.T, title string) {
	t.Helper()
	at := slices.Index(e.playlistTitles(t), title)
	if at < 0 {
		t.Fatalf("no row %q on the page %v", title, e.playlistTitles(t))
	}
	if status, out := e.navigate(t, at, title); status != 200 {
		t.Fatalf("opening %q: %d %s", title, status, out)
	}
}

// rbxTreeLink is a library six levels deep, which counts the level of each read.
//
//	Tracks
//	Root Set                  (a playlist at the top)
//	▸ Clubs
//	    Warm up
//	    ▸ 2026
//	        Opening
//	        ▸ Summer
//	            ▸ Beach
//	                ▸ Sunset
//	                    Final
type rbxTreeLink struct {
	fakeRbxLink
	read *rbxTreeReads
}

type rbxTreeReads struct {
	sync.Mutex
	folders []uint32
}

func (l rbxTreeLink) Playlists(folder uint32) ([]prolink.RekordboxItem, error) {
	l.read.Lock()
	l.read.folders = append(l.read.folders, folder)
	l.read.Unlock()
	dir := func(id uint32, name string) prolink.RekordboxItem {
		return prolink.RekordboxItem{ID: id, Kind: prolink.RekordboxFolder, Label: name}
	}
	list := func(id uint32, name string) prolink.RekordboxItem {
		return prolink.RekordboxItem{ID: id, Kind: prolink.RekordboxPlaylist, Label: name}
	}
	switch folder {
	case 0:
		return []prolink.RekordboxItem{dir(1, "Clubs"), list(20, "Root Set"), list(25, "▸ Mine")}, nil
	case 1:
		return []prolink.RekordboxItem{list(21, "Warm up"), dir(2, "2026")}, nil
	case 2:
		return []prolink.RekordboxItem{list(22, "Opening"), dir(3, "Summer")}, nil
	case 3:
		return []prolink.RekordboxItem{dir(4, "Beach"), dir(3, "Summer")}, nil // a folder listing itself
	case 4:
		return []prolink.RekordboxItem{dir(5, "Sunset")}, nil
	case 5:
		return []prolink.RekordboxItem{list(24, "Final")}, nil
	}
	return nil, nil
}

func (l rbxTreeLink) PlaylistTracks(id uint32) ([]prolink.RekordboxTrack, error) {
	return []prolink.RekordboxTrack{{ID: id, Title: "In " + strconv.Itoa(int(id))}}, nil
}

func newTreeEnv(t *testing.T) (*rbxEnv, *rbxTreeReads) {
	e := newRbxEnv(t, nil)
	reads := &rbxTreeReads{}
	dialRekordbox = func(context.Context, net.IP, byte) (rbxLink, error) { return rbxTreeLink{read: reads}, nil }
	return e, reads
}

// #434: browsing a library whose playlists sit in folders took a long time before the first row
// showed (every folder, four levels down, was read first) and then listed "A / B / C" names
// that Engine cuts off. The top is now one read and shows one level.
func TestRekordboxTopIsOneLevelAndOneRead(t *testing.T) {
	e, reads := newTreeEnv(t)
	got := e.playlistTitles(t)
	// A playlist that is named like a folder row is not one; a space comes before its name.
	if want := "Tracks|▸ Clubs|Root Set| ▸ Mine"; strings.Join(got, "|") != want {
		t.Fatalf("top: %v, want %v", got, want)
	}
	if !slices.Equal(reads.folders, []uint32{0}) {
		t.Fatalf("folders read for the top: %v", reads.folders)
	}
	for _, title := range got {
		if strings.Contains(title, " / ") {
			t.Fatalf("%q is a path", title)
		}
	}
	// Reading the page again changes nothing and still reads one level.
	e.playlistTitles(t)
	if !slices.Equal(reads.folders, []uint32{0, 0}) {
		t.Fatalf("folders read: %v", reads.folders)
	}
}

func TestRekordboxFoldersOpenOneLevelAtATimeToAnyDepth(t *testing.T) {
	e, reads := newTreeEnv(t)
	for _, step := range []struct {
		open string
		want string
	}{
		{"▸ Clubs", "← Back|Warm up|▸ 2026"},
		{"▸ 2026", "← Back|Opening|▸ Summer"},
		{"▸ Summer", "← Back|▸ Beach"}, // the folder that lists itself is not a row
		{"▸ Beach", "← Back|▸ Sunset"},
		{"▸ Sunset", "← Back|Final"},
	} {
		e.open(t, step.open)
		if got := e.playlistTitles(t); strings.Join(got, "|") != step.want {
			t.Fatalf("after %q: %v, want %v", step.open, got, step.want)
		}
	}
	// Each level was read when the page showed it, and nothing below it was.
	if want := []uint32{0, 1, 1, 2, 2, 3, 3, 4, 4, 5}; !slices.Equal(reads.folders, want) {
		t.Fatalf("folders read: %v, want %v", reads.folders, want)
	}
	// The playlist at the bottom has its tracks, under its own name.
	if _, names := e.trackIDs(t, "Final"); strings.Join(names, "|") != "In 24" {
		t.Fatalf("Final: %v", names)
	}
	// Back climbs one level at a time and ends at the top.
	for _, want := range []string{"← Back|▸ Sunset", "← Back|▸ Beach", "← Back|Opening|▸ Summer", "← Back|Warm up|▸ 2026", "Tracks|▸ Clubs|Root Set| ▸ Mine"} {
		e.open(t, "← Back")
		if got := e.playlistTitles(t); strings.Join(got, "|") != want {
			t.Fatalf("after Back: %v, want %v", got, want)
		}
	}
}

// A row only ever leads where it says, so a DJ who taps a row of a page that is not the
// current one never ends up somewhere else.
func TestRekordboxNavigationOfAStalePageIsRefusedOrHarmless(t *testing.T) {
	e, _ := newTreeEnv(t)
	e.playlistTitles(t)
	if status, _ := e.navigate(t, 1, "▸ Nowhere"); status != 409 {
		t.Fatalf("a row that is not on the page: %d", status)
	}
	if status, _ := e.navigate(t, 0, ""); status != 400 {
		t.Fatalf("a request without a title: %d", status)
	}
	if status, _ := e.navigate(t, 0, "Tracks"); status != 409 {
		t.Fatalf("a playlist is not a row that moves the browse: %d", status)
	}
	// A row that moved on the page is found by its title.
	if status, out := e.navigate(t, 9, "▸ Clubs"); status != 200 {
		t.Fatalf("shifted row: %d %s", status, out)
	}
	if got := e.playlistTitles(t); got[0] != "← Back" {
		t.Fatalf("not inside Clubs: %v", got)
	}
	// The same tap twice (a double press) goes to the same place, not one level further.
	if status, _ := e.navigate(t, 0, "← Back"); status != 200 {
		t.Fatalf("back: %d", status)
	}
	if status, _ := e.navigate(t, 0, "← Back"); status != 200 {
		t.Fatalf("a second tap of the same row: %d", status)
	}
	if got := e.playlistTitles(t); got[0] != "Tracks" {
		t.Fatalf("not at the top: %v", got)
	}
	// A folder's own tracks request, from a client that does not know it, is an empty page.
	var lists tidalList
	tidalGet(t, e.base, "/v1/users/1/playlists", 200, &lists)
	var folder tidalPlaylist
	json.Unmarshal(lists.Items[1], &folder)
	var rows tidalList
	tidalGet(t, e.base, "/v1/playlists/"+folder.UUID+"/tracks", 200, &rows)
	if len(rows.Items) != 0 {
		t.Fatalf("a folder holds %d tracks", len(rows.Items))
	}
}

// Choosing the source again opens it at the top, whatever folder the DJ was in.
func TestRekordboxSourceOpensAtTheTopAgain(t *testing.T) {
	e, _ := newTreeEnv(t)
	e.open(t, "▸ Clubs")
	if got := e.playlistTitles(t); got[0] != "← Back" {
		t.Fatalf("not inside Clubs: %v", got)
	}
	resp, err := http.Post(e.base+"/v1/enginex/ui?scope=rekordbox", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got := e.playlistTitles(t); got[0] != "Tracks" {
		t.Fatalf("the source did not open at the top (%d): %v", resp.StatusCode, got)
	}
}
