//go:build linux

package webui

// Noticing that Engine stopped (#451), the same way on every deck: the first generation's
// engine.service, the second generation's stock rootfs with the bundle in /data, and the 64-bit
// AZ04 all run one process of the program /usr/Engine/Engine (through engine-ui-guard, or the
// stock script in safe mode), whatever starts it and whatever ends it: a crash, a quit with a
// reason, a restart by the guardian, systemd or the stock script, the switch to update mode. So
// stream-sync follows that process and needs nothing from them. The program, not the process
// name: Engine renames its main thread ("EMain", then "SceneGraph"), and that is the process name.
//
// Cheap: while Engine runs the watcher sleeps on a pidfd in Go's poller (no timer, no wake-up);
// it wakes once when Engine ends. Only when no Engine runs does it look through /proc, every
// second for a minute and then every 5 seconds. Kernels before 5.3 have no pidfd: there it reads
// one /proc/<pid>/stat a second.

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

var (
	// The programs followed (their base names, against /proc/<pid>/exe); a var so tests can follow
	// a stand-in of their own.
	enginePrograms = []string{"/usr/Engine/Engine"}
	// Tests turn pidfd off to run the fallback.
	enginePidfd = true
	// Where engine-ui-guard records an Engine exit it counts as a crash; not read yet.
	engineCrashMarkers = []string{defaultUIDir + "/last-crash", "/run/enginex/guard/last-crash"}
	// Tests hear each look through /proc that found no Engine.
	engineScanHook func()
)

const (
	engineScanFast    = time.Second
	engineScanSlow    = 5 * time.Second
	engineScanFastFor = time.Minute
	enginePollEvery   = time.Second
	// USER_HZ: /proc/<pid>/stat counts start times in these ticks on every architecture.
	procTicks = 100
)

func init() { logEngineStops = watchEngineStops }

// watchEngineStops reports each end of the Engine process until ctx ends. A report never waits
// for the reader: when it is still busy with earlier stops, the newest is dropped (the copy being
// saved reads up to now anyway).
func watchEngineStops(ctx context.Context) <-chan engineStop {
	ch := make(chan engineStop, 4)
	programs, pidfd := enginePrograms, enginePidfd
	go func() {
		defer close(ch)
		lastSeen := time.Now()
		for ctx.Err() == nil {
			pid, start, ok := findEngine(programs)
			if !ok {
				if engineScanHook != nil {
					engineScanHook()
				}
				d := engineScanFast
				if time.Since(lastSeen) > engineScanFastFor {
					d = engineScanSlow
				}
				sleepCtx(ctx, d)
				continue
			}
			if err := waitEngineExit(ctx, pid, start, pidfd); err != nil {
				return
			}
			lastSeen = time.Now()
			select {
			case ch <- engineStop{PID: pid, Started: procStartTime(start), At: lastSeen}:
			default:
			}
		}
	}()
	return ch
}

type procStat struct {
	state byte
	ppid  int
	start uint64
}

// readProcStat reads a process's state and start time; ok is false once it is gone.
func readProcStat(pid int) (procStat, bool) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return procStat{}, false
	}
	// "pid (comm) state ppid ...": comm may hold spaces and parentheses, so read after the last ')'.
	i := bytes.LastIndexByte(b, ')')
	if i < 0 || i+2 >= len(b) {
		return procStat{}, false
	}
	f := bytes.Fields(b[i+2:])
	// Fields after comm: state is the 1st, starttime the 20th (stat's 3rd and 22nd).
	if len(f) < 20 {
		return procStat{}, false
	}
	start, err := strconv.ParseUint(string(f[19]), 10, 64)
	ppid, perr := strconv.Atoi(string(f[1]))
	if err != nil || perr != nil || len(f[0]) != 1 {
		return procStat{}, false
	}
	return procStat{state: f[0][0], ppid: ppid, start: start}, true
}

func exited(st procStat, ok bool, start uint64) bool {
	return !ok || st.start != start || st.state == 'Z' || st.state == 'X'
}

// findEngine looks through /proc for the live Engine: a process of one of programs whose parent is
// not one too (a child Engine forked would be one), the oldest when there are several.
func findEngine(programs []string) (pid int, start uint64, ok bool) {
	d, err := os.Open("/proc")
	if err != nil {
		return 0, 0, false
	}
	names, _ := d.Readdirnames(-1)
	d.Close()
	type candidate struct {
		pid int
		st  procStat
	}
	var found []candidate
	buf := make([]byte, 256)
	for _, name := range names {
		if name == "" || name[0] < '0' || name[0] > '9' {
			continue
		}
		// One readlink per process (kernel threads have none); the command line when exe is not ours to read.
		n, err := unix.Readlink("/proc/"+name+"/exe", buf)
		var exe []byte
		if err == nil {
			exe = bytes.TrimSuffix(buf[:n], []byte(" (deleted)"))
		} else if err == unix.EACCES || err == unix.EPERM {
			if cmd, err := os.ReadFile("/proc/" + name + "/cmdline"); err == nil {
				exe, _, _ = bytes.Cut(cmd, []byte{0})
			}
		}
		if len(exe) == 0 || !isEngineProgram(exe, programs) {
			continue
		}
		p, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		if st, ok := readProcStat(p); ok && st.state != 'Z' && st.state != 'X' {
			found = append(found, candidate{p, st})
		}
	}
	best := -1
	for i, c := range found {
		child := false
		for _, o := range found {
			child = child || o.pid == c.st.ppid
		}
		if !child && (best < 0 || c.st.start < found[best].st.start) {
			best = i
		}
	}
	if best < 0 {
		return 0, 0, false
	}
	return found[best].pid, found[best].st.start, true
}

func isEngineProgram(exe []byte, programs []string) bool {
	base := string(exe[bytes.LastIndexByte(exe, '/')+1:])
	for _, p := range programs {
		if base == p[strings.LastIndexByte(p, '/')+1:] {
			return true
		}
	}
	return false
}

// procStartTime turns a start time in ticks since boot into wall-clock time.
func procStartTime(ticks uint64) time.Time {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return time.Time{}
	}
	for _, line := range bytes.Split(b, []byte("\n")) {
		if v, ok := bytes.CutPrefix(line, []byte("btime ")); ok {
			if btime, err := strconv.ParseInt(string(bytes.TrimSpace(v)), 10, 64); err == nil {
				return time.Unix(btime, 0).Add(time.Duration(ticks) * time.Second / procTicks)
			}
		}
	}
	return time.Time{}
}

// waitEngineExit returns when the process pid that started at start has ended, or with ctx's error.
func waitEngineExit(ctx context.Context, pid int, start uint64, pidfd bool) error {
	if pidfd {
		if fd, err := unix.PidfdOpen(pid, 0); err == nil {
			// The PID may have been reused between the look through /proc and the open.
			if st, ok := readProcStat(pid); exited(st, ok, start) {
				unix.Close(fd)
				return nil
			}
			err := waitPidfd(ctx, fd)
			if err == nil || ctx.Err() != nil {
				return ctx.Err()
			}
			// Go's poller did not take the pidfd: follow the PID as on a kernel without one.
		}
	}
	t := time.NewTicker(enginePollEvery)
	defer t.Stop()
	for {
		if st, ok := readProcStat(pid); exited(st, ok, start) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
}

// waitPidfd parks on the pidfd in Go's poller until the process ends (the pidfd turns readable
// as soon as it has exited, before its parent reaps it), or until ctx ends. It closes fd.
func waitPidfd(ctx context.Context, fd int) error {
	if err := unix.SetNonblock(fd, true); err != nil {
		unix.Close(fd)
		return err
	}
	f := os.NewFile(uintptr(fd), "pidfd")
	defer f.Close()
	rc, err := f.SyscallConn()
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { f.SetReadDeadline(time.Now()) })
	defer stop()
	ended := false
	err = rc.Read(func(fd uintptr) bool {
		p := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		n, perr := unix.Poll(p, 0)
		ended = perr == nil && n > 0
		return ended
	})
	switch {
	case ended:
		return nil
	case err == nil:
		return errors.New("pidfd wait ended without an exit")
	}
	return err
}
