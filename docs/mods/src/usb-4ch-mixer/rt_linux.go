//go:build linux

package usb4ch

import (
	"errors"
	"os"
	"strconv"
	"sync"

	"golang.org/x/sys/unix"
)

// The Mod loader starts this helper from stream-sync, so the helper inherits stream-sync's cgroup
// (enginex-background.slice, cpu.weight 10) and its idle I/O class. pkg/mods resets the policy, the
// nice level and the CPU mask, not those two. A nice level only counts inside its own cgroup, so
// the helper's nice -15 still left it weighted about like a nice +10 task against Engine and the
// kernel. While a USB stick mounts, every core has normal work, and the helper's 16 ms ALSA ring
// ran dry.
//
// A real-time policy sits outside CFS group weights (the deck kernels have no RT_GROUP_SCHED), so
// while it streams the helper runs every one of its threads at SCHED_FIFO rtAudioPriority. That is
// above every normal task and below Engine's audio threads (RR/FIFO 45-49) and the kernel's IRQ
// threads (FIFO 50), so the helper never delays Engine's own audio or the USB and network
// interrupt work. It covers all threads, not only the writer: Go wakes a goroutine blocked in
// netpoll, on a timer or by a stop-the-world through whatever runtime thread runs the scheduler,
// so a single real-time thread would still wait on starved normal ones. Threads the runtime starts
// later inherit the policy from the thread that creates them.
const (
	rtAudioPriority = 10
	// Previous behaviour, and the fallback when the kernel refuses a real-time policy.
	rtFallbackNice = -15
	// IOPRIO_CLASS_BE level 4: the kernel default, instead of the inherited idle class.
	ioprioWhoProcess = 1
	ioprioClassBE    = 2
	ioprioClassShift = 13
	ioprioBENormal   = ioprioClassBE<<ioprioClassShift | 4
)

// Hooks for tests.
var (
	rtSchedSetAttr = unix.SchedSetAttr
	rtMlockall     = unix.Mlockall
	rtMunlockall   = unix.Munlockall
)

var (
	rtMu           sync.Mutex
	rtMemoryLocked bool
)

func joinRTError(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}

// rtReport is the scheduling state shown in /status.
type rtReport struct {
	Policy       string `json:"policy"`
	Priority     int    `json:"priority,omitempty"`
	Nice         int    `json:"nice,omitempty"`
	Threads      int    `json:"threads"`
	Failed       int    `json:"failed"`
	MemoryLocked bool   `json:"memoryLocked"`
	Error        string `json:"error,omitempty"`
}

func helperThreadIDs() []int {
	entries, err := os.ReadDir("/proc/self/task")
	if err != nil {
		return []int{0}
	}
	tids := make([]int, 0, len(entries))
	for _, e := range entries {
		if tid, err := strconv.Atoi(e.Name()); err == nil && tid > 0 {
			tids = append(tids, tid)
		}
	}
	return tids
}

func setIOPrioBE(tid int) {
	_, _, _ = unix.Syscall(unix.SYS_IOPRIO_SET, ioprioWhoProcess, uintptr(tid), ioprioBENormal)
}

// enterRealtimeAudio switches every helper thread to SCHED_FIFO rtAudioPriority, gives them the
// normal best-effort I/O class and locks the memory mapped now (the binary, so a busy eMMC never
// stalls the audio loop on a page fault). It is idempotent: callers repeat it so that threads the
// runtime created in between are covered. When the kernel refuses a real-time policy it keeps the
// old nice -15 boost and says why.
func enterRealtimeAudio() rtReport { return applyRealtimeAudio(true) }

// refreshRealtimeAudio re-applies the policy and I/O class only, without walking the memory map
// again (mlockall holds the mmap lock while it populates new mappings).
func refreshRealtimeAudio() rtReport { return applyRealtimeAudio(false) }

func applyRealtimeAudio(lockMemory bool) rtReport {
	rtMu.Lock()
	defer rtMu.Unlock()
	tids := helperThreadIDs()
	rep := rtReport{Policy: "SCHED_FIFO", Priority: rtAudioPriority, Threads: len(tids)}
	var firstErr error
	for _, tid := range tids {
		setIOPrioBE(tid)
		attr := unix.SchedAttr{Size: unix.SizeofSchedAttr, Policy: unix.SCHED_FIFO, Priority: rtAudioPriority}
		if err := rtSchedSetAttr(tid, &attr, 0); err != nil && !errors.Is(err, unix.ESRCH) {
			rep.Failed++
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	if rep.Failed > 0 {
		// All or nothing: a mix would let real-time threads wait on starved normal ones.
		for _, tid := range tids {
			attr := unix.SchedAttr{Size: unix.SizeofSchedAttr, Policy: unix.SCHED_NORMAL, Nice: rtFallbackNice}
			_ = rtSchedSetAttr(tid, &attr, 0)
		}
		boostProcessNice(rtFallbackNice)
		rep.Policy, rep.Priority, rep.Nice = "SCHED_OTHER", 0, rtFallbackNice
		rep.Error = "real-time scheduling refused: " + firstErr.Error()
	}
	switch {
	case !lockMemory:
		rep.MemoryLocked = rtMemoryLocked
	case rtMlockall(unix.MCL_CURRENT) == nil:
		rep.MemoryLocked, rtMemoryLocked = true, true
	default:
		rep.Error = joinRTError(rep.Error, "memory lock refused")
	}
	return rep
}

// leaveRealtimeAudio returns every helper thread to SCHED_OTHER at nice -15 and unlocks memory,
// for when the Mod stops streaming.
func leaveRealtimeAudio() rtReport {
	rtMu.Lock()
	defer rtMu.Unlock()
	tids := helperThreadIDs()
	for _, tid := range tids {
		attr := unix.SchedAttr{Size: unix.SizeofSchedAttr, Policy: unix.SCHED_NORMAL, Nice: rtFallbackNice}
		_ = rtSchedSetAttr(tid, &attr, 0)
	}
	_ = rtMunlockall()
	rtMemoryLocked = false
	return rtReport{Policy: "SCHED_OTHER", Nice: rtFallbackNice, Threads: len(tids)}
}
