//go:build linux

package usb4ch

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Cd1s/EngineX-OS/docs/mods/src/modkit"
	"golang.org/x/sys/unix"
)

// Local values, so this test also builds against helpers from before the real-time switch.
const (
	wantRTPriority  = 10 // SCHED_FIFO priority the helper's threads run at while a role streams
	ioWhoProcess    = 1
	ioClassShift    = 13
	ioClassBE       = 2
	ioprioClassIdle = 3
)

func threadIDs(t *testing.T) []int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/task")
	if err != nil {
		t.Fatal(err)
	}
	var tids []int
	for _, e := range entries {
		if tid, err := strconv.Atoi(e.Name()); err == nil {
			tids = append(tids, tid)
		}
	}
	return tids
}

func ioprioClass(tid int) int {
	v, _, errno := unix.Syscall(unix.SYS_IOPRIO_GET, ioWhoProcess, uintptr(tid), 0)
	if errno != 0 {
		return -1
	}
	return int(v) >> ioClassShift
}

func vmLockedKB(t *testing.T) int {
	t.Helper()
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "VmLck:") {
			n, _ := strconv.Atoi(strings.Fields(line)[1])
			return n
		}
	}
	return 0
}

// threadStates returns "<policy>/<priority>/<ioclass>" per thread, so a failure shows all.
func threadStates(t *testing.T) map[int]string {
	t.Helper()
	out := map[int]string{}
	for _, tid := range threadIDs(t) {
		a, err := unix.SchedGetAttr(tid, 0)
		if err != nil {
			continue // thread exited
		}
		out[tid] = strconv.Itoa(int(a.Policy)) + "/" + strconv.Itoa(int(a.Priority)) + "/" + strconv.Itoa(ioprioClass(tid))
	}
	return out
}

// restoreTestProcess puts every test thread back to the default policy and I/O class.
func restoreTestProcess(t *testing.T) {
	t.Cleanup(func() {
		for _, tid := range threadIDs(t) {
			attr := unix.SchedAttr{Size: unix.SizeofSchedAttr, Policy: unix.SCHED_NORMAL}
			_ = unix.SchedSetAttr(tid, &attr, 0)
			_, _, _ = unix.Syscall(unix.SYS_IOPRIO_SET, ioWhoProcess, uintptr(tid), 0)
		}
		_ = unix.Munlockall()
	})
}

func requireRealtimeAllowed(t *testing.T) {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("needs root (CAP_SYS_NICE, CAP_IPC_LOCK), as the helper has on a deck")
	}
	probe := unix.SchedAttr{Size: unix.SizeofSchedAttr, Policy: unix.SCHED_FIFO, Priority: 1}
	tid := unix.Gettid()
	if err := unix.SchedSetAttr(tid, &probe, 0); err != nil {
		t.Skipf("this kernel or cgroup refuses SCHED_FIFO here: %v", err)
	}
	back := unix.SchedAttr{Size: unix.SizeofSchedAttr, Policy: unix.SCHED_NORMAL}
	_ = unix.SchedSetAttr(tid, &back, 0)
}

// The DJM-450 stream turned choppy while a USB stick mounted: the helper inherits stream-sync's
// cgroup (cpu.weight 10) and idle I/O class, and its nice -15 does not count across cgroups. While
// a role streams, every helper thread must be SCHED_FIFO rtAudioPriority with best-effort I/O and
// locked memory; once the Mod stops, all threads go back to normal scheduling.
func TestHostRoleRunsEveryHelperThreadRealtimeAndStopRestores(t *testing.T) {
	requireRealtimeAllowed(t)
	restoreTestProcess(t)
	// As on a deck: the helper starts with stream-sync's idle I/O class on every thread.
	for _, tid := range threadIDs(t) {
		_, _, _ = unix.Syscall(unix.SYS_IOPRIO_SET, ioWhoProcess, uintptr(tid), ioprioClassIdle<<ioClassShift)
	}

	dir := t.TempDir()
	f, err := newMixerMod(modkit.Env{State: dir, ModDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	f.clockPollFunc = func() *engineClockDeck { return nil }
	f.discoverDevices = func() []PCMDevice {
		return []PCMDevice{{Card: 3, ID: "DJM450", Name: "DJM-450", USBID: "2b73:0013",
			Device: "hw:3,0", HasPlayback: true, PlayChans: 8, IsDJM450: true}}
	}
	f.openPlaybackFunc = func(card, dev, channels, rate, format, wantPeriod, wantPeriods int) (*PCMStream, error) {
		return nil, errors.New("fake pcm unavailable")
	}
	for _, a := range []map[string]any{
		{"action": "set_right_source", "rightSource": RightSourceOff},
		{"action": "set_role", "role": RoleLeftHost},
		{"action": "enable"},
	} {
		if _, err := f.Action(a); err != nil {
			t.Fatal(err)
		}
	}

	wantRT := strconv.Itoa(unix.SCHED_FIFO) + "/" + strconv.Itoa(wantRTPriority) + "/" + strconv.Itoa(ioClassBE)
	var states map[int]string
	deadline := time.Now().Add(3 * time.Second)
	for {
		states = threadStates(t)
		all := len(states) > 0
		for _, s := range states {
			all = all && s == wantRT
		}
		if all {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("while the host role streams every thread must be SCHED_FIFO %d with best-effort I/O (policy/prio/ioclass %s); got %v",
				wantRTPriority, wantRT, states)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if kb := vmLockedKB(t); kb == 0 {
		t.Fatalf("helper memory is not locked while streaming (VmLck 0 kB)")
	}

	if _, err := f.Action(map[string]any{"action": "disable"}); err != nil {
		t.Fatal(err)
	}
	for tid, s := range threadStates(t) {
		if strings.HasPrefix(s, strconv.Itoa(unix.SCHED_FIFO)+"/") {
			t.Fatalf("thread %d still real-time after the Mod stopped: %s", tid, s)
		}
	}
	if kb := vmLockedKB(t); kb != 0 {
		t.Fatalf("memory still locked after the Mod stopped: VmLck %d kB", kb)
	}
}
