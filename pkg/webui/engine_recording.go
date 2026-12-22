package webui

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"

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
