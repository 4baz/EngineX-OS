package webui

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Cd1s/EngineX-OS/internal/engineproc"
)

// engineProcRoot is /proc; tests point it at a tree of their own.
var engineProcRoot = "/proc"

// engineRecordingWAV is the WAV in <mediaRoot>/<drive>/Sessions that Engine has open for writing: the recording it makes
// right now (#199). Engine's own FileName property is empty until the DJ saves, and a deck may play an older recording from
// the same folder, so only the open file says which one it is. "" when there is none, or more than one.
func engineRecordingWAV(mediaRoot string) string {
	procs, _ := os.ReadDir(engineProcRoot)
	found := ""
	for _, p := range procs {
		if _, err := strconv.Atoi(p.Name()); err != nil {
			continue
		}
		dir := filepath.Join(engineProcRoot, p.Name())
		if !engineproc.IsEngine(dir) {
			continue
		}
		fds, _ := os.ReadDir(filepath.Join(dir, "fd"))
		for _, fd := range fds {
			target, err := os.Readlink(filepath.Join(dir, "fd", fd.Name()))
			if err != nil || !openForWriting(filepath.Join(dir, "fdinfo", fd.Name())) || !inSessions(mediaRoot, target) {
				continue
			}
			if found != "" && found != target {
				return ""
			}
			found = target
		}
	}
	return found
}

func openForWriting(fdinfo string) bool {
	f, err := os.Open(fdinfo)
	if err != nil {
		return false
	}
	defer f.Close()
	for sc := bufio.NewScanner(f); sc.Scan(); {
		if v, ok := strings.CutPrefix(sc.Text(), "flags:"); ok {
			flags, err := strconv.ParseUint(strings.TrimSpace(v), 8, 64)
			return err == nil && flags&3 != 0 // O_WRONLY or O_RDWR
		}
	}
	return false
}

// inSessions tells whether p is a .wav directly in <mediaRoot>/<drive>/Sessions.
func inSessions(mediaRoot, p string) bool {
	if mediaRoot == "" || !filepath.IsAbs(p) || filepath.Clean(p) != p {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(mediaRoot), p)
	if err != nil {
		return false
	}
	parts := strings.Split(rel, string(filepath.Separator))
	return len(parts) == 3 && parts[0] != ".." && parts[0] != "." && parts[1] == "Sessions" && strings.EqualFold(filepath.Ext(parts[2]), ".wav")
}

// A recordingPart is one file of a recording and the stretch of it that file holds, in seconds.
type recordingPart struct {
	path     string
	from, to float64
}

var partOfWAV = regexp.MustCompile(`(?i)\.part\d+\.wav$`)

// recordingParts are the files of the recording wav: itself, or what Engine splits one longer than its file limit (4 GB)
// into, <name>.part1.wav, <name>.part2.wav and so on. A file last written before the recording began is another one of the
// same name (FAT times are 2 s apart).
func recordingParts(mediaRoot, wav string, began time.Time) []recordingPart {
	ours := func(p string) bool {
		if _, ok := stockRecordingPath(mediaRoot, p); !ok {
			return false
		}
		info, err := os.Stat(p)
		return err == nil && !info.ModTime().Before(began.Add(-5*time.Second))
	}
	wav = partOfWAV.ReplaceAllString(wav, ".wav")
	if ours(wav) {
		return []recordingPart{{wav, 0, math.Inf(1)}}
	}
	var parts []recordingPart
	at := 0.0
	for n := 1; ; n++ {
		p := fmt.Sprintf("%s.part%d.wav", strings.TrimSuffix(wav, filepath.Ext(wav)), n)
		if !ours(p) {
			break
		}
		length := wavSeconds(p)
		parts = append(parts, recordingPart{p, at, at + length})
		at += length
	}
	if len(parts) > 0 {
		parts[len(parts)-1].to = math.Inf(1)
	}
	return parts
}

// wavSeconds is how long a WAV plays, by the size of the file.
func wavSeconds(path string) float64 {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return 0
	}
	perSecond := 0.0
	for at := int64(12); ; {
		var head [20]byte // chunk name, its size, and the first 12 bytes of it: fmt has the bytes per second at 8
		if _, err := f.ReadAt(head[:], at); err != nil {
			return 0
		}
		switch string(head[:4]) {
		case "fmt ":
			perSecond = float64(binary.LittleEndian.Uint32(head[16:]))
		case "data":
			if perSecond == 0 {
				return 0
			}
			return float64(size-at-8) / perSecond
		}
		n := int64(binary.LittleEndian.Uint32(head[4:]))
		at += 8 + n + n&1
	}
}
