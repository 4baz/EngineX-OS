package mods

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// A Mod may add tiles of its own to the Control Center (#534). A tile is one of its qmlFiles, in the
// Mod's own folder of the overlay; the Control Center page draws the ones listed here after ours, each
// in a place of its own, so no Mod has to replace the page. An EngineX from before this ignores the entry.

// TileEntry is one "controlCenterTiles" entry of a manifest.
type TileEntry struct {
	File  string `json:"file"`            // a key of qmlFiles
	Order *int   `json:"order,omitempty"` // 0-99, small first; 50 without it
	Wide  bool   `json:"wide,omitempty"`  // two tiles wide, as stock's own wide ones
}

// Tile is a tile of the applied overlay, as the Control Center gets it.
type Tile struct {
	Mod  string `json:"mod"`
	File string `json:"file"` // name in EngineXMods/<mod>/
	// Sum makes the file's address in the running interface, which keeps what it has read, and also that an address could not be
	// read, until it restarts. In the overlay's manifest it is the digest of the content; ControlCenterTiles adds when the overlay
	// was made, so a tile that was asked for while its Mod was off is asked for anew once the Mod is on again.
	Sum string `json:"sum"`
	Wide bool   `json:"wide,omitempty"`
}

const (
	maxModTiles      = 4 // of one Mod
	maxTiles         = 8 // on the page: every row more makes all tiles smaller
	maxTileBytes     = 64 << 10
	defaultTileOrder = 50
	modFilesDir      = "EngineXMods"
)

var (
	tileNameRE   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}\.qml$`)
	tileImportRE = regexp.MustCompile(`\bimport\s+["']`)
	tilePragmaRE = regexp.MustCompile(`\bpragma\s+Singleton\b`)
	tileWordRE   = regexp.MustCompile(`\w+`)
	tileWindowRE = regexp.MustCompile(`\b(?:Application)?Window\s*\{`)
)

// validateTiles checks the tile entries; validateQMLMapping has passed every file of m.QMLFiles before.
func validateTiles(modDir string, m *Manifest) error {
	if len(m.Tiles) > maxModTiles {
		return fmt.Errorf("controlCenterTiles: at most %d tiles", maxModTiles)
	}
	seen := map[string]bool{}
	for _, t := range m.Tiles {
		dst, ok := m.QMLFiles[t.File]
		if !ok {
			return fmt.Errorf("controlCenterTiles: file %q is not in qmlFiles", t.File)
		}
		if seen[t.File] {
			return fmt.Errorf("controlCenterTiles: file %q is listed twice", t.File)
		}
		seen[t.File] = true
		own := modFilesDir + "/" + m.ID + "/"
		name, ok := strings.CutPrefix(dst, own)
		if !ok || !tileNameRE.MatchString(name) {
			return fmt.Errorf("controlCenterTiles: the target of %q must be %s<Name>.qml", t.File, own)
		}
		if t.Order != nil && (*t.Order < 0 || *t.Order > 99) {
			return fmt.Errorf("controlCenterTiles: order of %q must be 0 to 99", t.File)
		}
		data, err := os.ReadFile(filepath.Join(modDir, t.File))
		if err != nil {
			return fmt.Errorf("controlCenterTiles: cannot read %q", t.File)
		}
		if err := checkTileQML(data); err != nil {
			return fmt.Errorf("controlCenterTiles: %q %w", t.File, err)
		}
		// The interface keeps every type it has read until it restarts: a second file could stay the old
		// one after an update while the tile is the new one.
		words := tileWords(blankQML(data))
		for src, other := range m.QMLFiles {
			if src == t.File {
				continue
			}
			other = filepath.ToSlash(filepath.Clean(other))
			if other == dst {
				return fmt.Errorf("controlCenterTiles: %q and %q have the same target", t.File, src)
			}
			base, ok := strings.CutPrefix(other, own)
			base = strings.TrimSuffix(base, filepath.Ext(base))
			if !ok || strings.Contains(base, "/") || base == "" || base[0] < 'A' || base[0] > 'Z' {
				continue
			}
			if words[base] {
				return fmt.Errorf("controlCenterTiles: %q uses %s of the file %q: a tile is one file (use an inline component)", t.File, base, src)
			}
		}
	}
	return nil
}

// tileWords returns the names in blanked QML, without those after a dot: once per tile, whatever number of files the Mod has.
func tileWords(code []byte) map[string]bool {
	words := map[string]bool{}
	for _, at := range tileWordRE.FindAllIndex(code, -1) {
		if at[0] == 0 || code[at[0]-1] != '.' {
			words[string(code[at[0]:at[1]])] = true
		}
	}
	return words
}

func checkTileQML(data []byte) error {
	if len(data) > maxTileBytes {
		return fmt.Errorf("exceeds %d KiB limit", maxTileBytes>>10)
	}
	code := blankQML(data)
	for _, at := range tileImportRE.FindAllIndex(code, -1) {
		from := at[1]
		n := bytes.IndexByte(code[from:], code[from-1])
		if n < 0 || !bytes.HasPrefix(data[from:from+n], []byte("qrc:/")) {
			return errors.New("may import a path only from qrc:/")
		}
	}
	if tilePragmaRE.Match(code) {
		return errors.New("cannot be a singleton")
	}
	if tileWindowRE.Match(code) {
		return errors.New("cannot open a window: the screen has only one")
	}
	return nil
}

// blankQML returns QML of the same length with comments and what is in strings blanked, so that a search
// finds code only. It splits the text as validateQMLBrackets does.
func blankQML(data []byte) []byte {
	out := bytes.Clone(data)
	blank := func(from, to int) {
		for ; from < to && from < len(out); from++ {
			if out[from] != '\n' {
				out[from] = ' '
			}
		}
	}
	for i := 0; i < len(data); {
		rest := data[i:]
		end := len(data)
		switch b := data[i]; {
		case bytes.HasPrefix(rest, []byte("//")):
			if n := bytes.IndexByte(rest, '\n'); n >= 0 {
				end = i + n
			}
			blank(i, end)
		case bytes.HasPrefix(rest, []byte("/*")):
			if n := bytes.Index(rest[2:], []byte("*/")); n >= 0 {
				end = i + n + 4
			}
			blank(i, end)
		case b == '"' || b == '\'' || b == '`':
			j := i + 1
			for j < len(data) && data[j] != b {
				if data[j] == '\\' {
					j++
				}
				j++
			}
			blank(i+1, j)
			end = j + 1
		default:
			end = i + 1
		}
		i = end
	}
	return out
}

// overlayTiles lists the tiles of these Mods (sorted by ID) in the order the page shows them. owner is
// target file -> Mod ID after every Mod is staged: a tile whose file another Mod wrote over is left out.
func overlayTiles(active []Mod, owner map[string]string) []Tile {
	type placed struct {
		Tile
		order int
	}
	var list []placed
	for _, mod := range active {
		for _, t := range mod.Tiles {
			dst := mod.QMLFiles[t.File]
			taken := ""
			for f, id := range owner {
				if id != mod.ID && filepath.Clean(f) == filepath.Clean(dst) {
					taken = id
				}
			}
			if taken != "" {
				log.Printf("mods: tile %s of %s left out: %s has a file in its place", t.File, mod.ID, taken)
				continue
			}
			data, err := os.ReadFile(filepath.Join(mod.Dir, t.File))
			if err != nil {
				continue
			}
			sum := sha256.Sum256(data)
			p := placed{Tile{Mod: mod.ID, File: filepath.Base(dst), Sum: hex.EncodeToString(sum[:6]), Wide: t.Wide}, defaultTileOrder}
			if t.Order != nil {
				p.order = *t.Order
			}
			list = append(list, p)
		}
	}
	slices.SortStableFunc(list, func(a, b placed) int { return a.order - b.order })
	var tiles []Tile
	for _, p := range list {
		tiles = append(tiles, p.Tile)
	}
	return tiles
}

// ControlCenterTiles returns the tiles the Control Center shows now: those of the applied overlay whose Mod
// is on and not quarantined. It looks at no drive and is safe for concurrent reads, as IsModEnabled is.
func (m *Manager) ControlCenterTiles() []Tile {
	data, err := os.ReadFile(filepath.Join(m.uiDir, "mods-overlay", "manifest.json"))
	var have OverlayManifest
	if err != nil || json.Unmarshal(data, &have) != nil || len(have.Tiles) == 0 {
		return nil
	}
	state := m.loadStateFile()
	if m.isSafeModeQuarantinedState(state) {
		return nil
	}
	var tiles []Tile
	for _, t := range have.Tiles {
		if ms := state.Mods[t.Mod]; ms.Enabled && !ms.Quarantined && len(tiles) < maxTiles {
			t.Sum += "-" + have.Generated
			tiles = append(tiles, t)
		}
	}
	return tiles
}
