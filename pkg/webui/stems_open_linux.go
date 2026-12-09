//go:build linux

package webui

import (
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/sys/unix"
)

type stemOpenKey struct {
	dev uint64
	ino uint64
}

type stemOpenSnapshot struct {
	open map[stemOpenKey]struct{}
}

// captureStemOpenSnapshot walks /proc/*/fd ONCE per scan to build the set of
// (dev, ino) files currently held open by any other process (such as Engine).
func captureStemOpenSnapshot() *stemOpenSnapshot {
	snap := &stemOpenSnapshot{open: map[stemOpenKey]struct{}{}}
	d, err := os.Open("/proc")
	if err != nil {
		return snap
	}
	entries, err := d.Readdirnames(-1)
	_ = d.Close()
	if err != nil {
		return snap
	}
	self := os.Getpid()
	for _, name := range entries {
		if name == "" || name[0] < '1' || name[0] > '9' {
			continue
		}
		pid, err := strconv.Atoi(name)
		if err != nil || pid <= 0 || pid == self {
			continue
		}
		fdDir, err := os.Open(filepath.Join("/proc", name, "fd"))
		if err != nil {
			continue
		}
		fds, err := fdDir.Readdirnames(-1)
		if err != nil {
			_ = fdDir.Close()
			continue
		}
		dirFD := int(fdDir.Fd())
		for _, fd := range fds {
			var st unix.Stat_t
			if unix.Fstatat(dirFD, fd, &st, 0) != nil {
				continue
			}
			snap.open[stemOpenKey{dev: uint64(st.Dev), ino: uint64(st.Ino)}] = struct{}{}
		}
		_ = fdDir.Close()
	}
	return snap
}

func (snap *stemOpenSnapshot) isOpen(fullPath string) bool {
	if snap == nil || len(snap.open) == 0 || fullPath == "" {
		return false
	}
	var st unix.Stat_t
	if unix.Stat(fullPath, &st) != nil {
		return false
	}
	_, ok := snap.open[stemOpenKey{dev: uint64(st.Dev), ino: uint64(st.Ino)}]
	return ok
}
