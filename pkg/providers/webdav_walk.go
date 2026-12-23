package providers

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/unicode/norm"
)

// A WebDAV server is walked below its first folders, as an SMB share is: a folder in a
// folder (Genre/Artist) is a playlist too, and a search knows the songs of folders nobody
// has opened yet. The server may be far away, so a list waits only a moment for the walk and
// shows what is known by then; the walk goes on by itself and the next look has the rest.
var (
	davWalkWait   = 1500 * time.Millisecond
	davWalkBudget = time.Minute
	davWalkReuse  = 5 * time.Minute
	davWalkRetry  = 30 * time.Second // after a walk that could not read every folder
	davWalkPages  = 5 * time.Second  // a list that is still growing stays as shown while the deck asks for its pages
)

const (
	davWalkDepth   = 4
	davWalkFolders = 500
	davWalkAtOnce  = 4
	davWalkSongs   = 20000
)

type davFolder struct {
	Playlist
	top   string // the ID of the first-level folder it is in
	depth int
	songs []davFile
}

// davStatusError is a server's refusal to list a folder. It is a StatusError too: a wrong
// password reads "log in again", not "failed to load".
type davStatusError int

func (e davStatusError) Error() string { return fmt.Sprintf("webdav: propfind HTTP %d", int(e)) }
func (e davStatusError) Unwrap() error { return StatusError(e) }

var errWebDAVReading = errors.New("webdav: the folders are still being read")

type davFile struct{ id, title string }

type davWalk struct {
	mu      sync.Mutex
	running chan struct{} // closed when the walk ends; nil when none is running
	stop    context.CancelFunc
	next    time.Time // no new walk before
	found   map[string]davFolder
	whole   bool // found is from a walk that came to its end
	shown   []Playlist
	shownAt time.Time
}

// StopWalk ends a walk of the server's folders: for a provider that only tried whether the
// server answers.
func (p *SelfHostedProvider) StopWalk() {
	p.davWalk.mu.Lock()
	defer p.davWalk.mu.Unlock()
	if p.davWalk.stop != nil {
		p.davWalk.stop()
	}
}

// webdavWalk completes the first-level folders in top: their number of songs, and after each
// the folders with songs below it.
func (p *SelfHostedProvider) webdavWalk(ctx context.Context, top []Playlist) []Playlist {
	w := &p.davWalk
	w.mu.Lock()
	if w.running != nil && time.Since(w.shownAt) < davWalkPages {
		defer w.mu.Unlock()
		return slices.Clone(w.shown)
	}
	if w.running == nil && time.Now().After(w.next) {
		w.running = make(chan struct{})
		// Not the caller's context: he turns a page, or gives up. The provider's client ends with its server.
		var walkCtx context.Context
		walkCtx, w.stop = context.WithTimeout(context.WithoutCancel(ctx), davWalkBudget)
		go p.webdavWalkFolders(walkCtx, top)
	}
	w.mu.Unlock()
	w.wait(ctx)
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []Playlist
	for _, f := range top {
		f.Count = len(w.found[f.ID].songs)
		out = append(out, f)
		var below []Playlist
		for _, d := range w.found {
			if d.top == f.ID && d.depth > 0 && len(d.songs) > 0 {
				d.Count = len(d.songs)
				below = append(below, d.Playlist)
			}
		}
		slices.SortFunc(below, func(a, b Playlist) int {
			return cmp.Or(cmp.Compare(smbOrder(a.Title), smbOrder(b.Title)), cmp.Compare(a.ID, b.ID))
		})
		out = append(out, below...)
	}
	w.shown, w.shownAt = slices.Clone(out), time.Now()
	return out
}

// wait gives the first walk a moment; a later one runs behind what the one before found.
func (w *davWalk) wait(ctx context.Context) {
	w.mu.Lock()
	running, whole := w.running, w.whole
	w.mu.Unlock()
	if running == nil || whole {
		return
	}
	t := time.NewTimer(davWalkWait)
	defer t.Stop()
	select {
	case <-running:
	case <-t.C:
	case <-ctx.Done():
	}
}

// reading reports whether the first walk is still going on: not finding a song says nothing yet.
func (w *davWalk) reading() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.running != nil && !w.whole
}

// known reports whether a search needs no new look at the server.
func (w *davWalk) known() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.running != nil || time.Now().Before(w.next)
}

func (p *SelfHostedProvider) webdavWalkFolders(ctx context.Context, top []Playlist) {
	w := &p.davWalk
	found := map[string]davFolder{}
	var mu sync.Mutex
	failed := false
	level := make([]davFolder, len(top))
	for i, f := range top {
		level[i] = davFolder{Playlist: f, top: f.ID}
	}
	for read, songs := 0, 0; len(level) > 0 && ctx.Err() == nil; {
		level = level[:min(len(level), davWalkFolders-read)]
		read += len(level)
		var next []davFolder
		slots := make(chan struct{}, davWalkAtOnce)
		var wg sync.WaitGroup
		for _, f := range level {
			slots <- struct{}{}
			wg.Go(func() {
				defer func() { <-slots }()
				below, inside, err := p.webdavFolder(ctx, f)
				mu.Lock()
				defer mu.Unlock()
				if err != nil { // one unreadable folder keeps the rest
					var status davStatusError
					closed := errors.As(err, &status) && status < 500 && status != http.StatusTooManyRequests
					failed = failed || !closed && !errors.Is(err, ErrNotWebDAV)
					return
				}
				f.songs = inside[:min(len(inside), davWalkSongs-songs)]
				songs += len(f.songs)
				found[f.ID] = f
				if f.depth+1 < davWalkDepth {
					next = append(next, below...)
				}
			})
		}
		wg.Wait()
		slices.SortFunc(next, func(a, b davFolder) int { return cmp.Compare(a.ID, b.ID) }) // the same ones each time when there are too many
		level = next
		w.mu.Lock()
		if !w.whole { // the first walk shows as it goes, a later one when it is whole
			if w.found == nil {
				w.found = map[string]davFolder{}
			}
			maps.Copy(w.found, found)
		}
		w.mu.Unlock()
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.next = time.Now().Add(davWalkReuse)
	if failed || ctx.Err() != nil {
		w.next = time.Now().Add(davWalkRetry)
	} else {
		w.found, w.whole = found, true
	}
	w.stop()
	close(w.running)
	w.running = nil
}

// webdavFolder reads one folder: the folders and the songs in it.
func (p *SelfHostedProvider) webdavFolder(ctx context.Context, f davFolder) (below []davFolder, songs []davFile, err error) {
	at, err := resolveWebDAVURL(p.cfg.URL, f.ID)
	if err != nil {
		return nil, nil, err
	}
	responses, err := p.webdavPropfind(ctx, at.String())
	if err != nil {
		return nil, nil, err
	}
	self := webdavCleanRootPath(at)
	for _, r := range responses {
		u, err := resolveWebDAVURL(p.cfg.URL, r.Href)
		if err != nil || webdavCleanRootPath(u) == self || smbSkipped(path.Base(u.Path), isDavCollection(r)) {
			continue
		}
		if isDavCollection(r) {
			below = append(below, davFolder{Playlist: Playlist{ID: r.Href, Title: f.Title + "/" + davFolderName(r, u)}, top: f.top, depth: f.depth + 1})
		} else if webdavAudioExts[strings.ToLower(filepath.Ext(u.Path))] {
			t := p.davResponseToTrack(r, f.ID)
			songs = append(songs, davFile{t.ID, t.Title})
		}
	}
	return below, songs, nil
}

func davFolderName(r davResponse, u *url.URL) string {
	if name := getDavProp(r).DisplayName; name != "" {
		return name
	}
	return path.Base(u.Path)
}

// filenameSearch finds the songs whose file name and folders have every word of query. It
// reads names as people do: "Mr. Fingers" is Mr.%20Fingers in a WebDAV address, and a Mac
// writes an accent as a letter of its own.
func (p *SelfHostedProvider) filenameSearch(query string) []Track {
	plain := func(s string) string { return norm.NFC.String(strings.ToLower(s)) }
	words := strings.Fields(plain(query))
	match := func(title, id string) bool {
		if name, err := url.PathUnescape(id); err == nil {
			id = name
		}
		text := plain(title + " " + id)
		return !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(text, word) })
	}
	var out []Track
	p.mu.RLock()
	seen := map[string]bool{}
	for id, t := range p.webdavCache {
		seen[id] = true
		if match(t.Title, id) {
			out = append(out, t)
		}
	}
	p.mu.RUnlock()
	p.davWalk.mu.Lock()
	for _, f := range p.davWalk.found {
		for _, song := range f.songs {
			if !seen[song.id] && match(song.title, song.id) {
				out = append(out, Track{ID: song.id, Title: song.title, Album: f.ID, Provider: "webdav"})
			}
		}
	}
	p.davWalk.mu.Unlock()
	slices.SortFunc(out, func(a, b Track) int {
		return cmp.Or(cmp.Compare(plain(a.Title), plain(b.Title)), cmp.Compare(a.ID, b.ID))
	})
	return out
}
