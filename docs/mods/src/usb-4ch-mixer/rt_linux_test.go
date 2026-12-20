//go:build linux

package usb4ch

import (
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// A kernel that refuses SCHED_FIFO (no CAP_SYS_NICE, or an RT_GROUP_SCHED cgroup without runtime)
// keeps the old nice -15 boost on every thread, never a mix, and /status says why.
func TestRealtimeRefusedFallsBackToNiceOnEveryThread(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root to set nice -15")
	}
	restoreTestProcess(t)
	orig := rtSchedSetAttr
	t.Cleanup(func() { rtSchedSetAttr = orig })
	rtSchedSetAttr = func(pid int, attr *unix.SchedAttr, flags uint) error {
		if attr.Policy == unix.SCHED_FIFO {
			return unix.EPERM
		}
		return orig(pid, attr, flags)
	}
	rep := enterRealtimeAudio()
	if rep.Policy != "SCHED_OTHER" || rep.Nice != rtFallbackNice || !strings.Contains(rep.Error, "real-time scheduling refused") {
		t.Fatalf("fallback report = %+v", rep)
	}
	for _, tid := range threadIDs(t) {
		a, err := unix.SchedGetAttr(tid, 0)
		if err != nil {
			continue
		}
		if a.Policy != unix.SCHED_NORMAL || a.Nice != rtFallbackNice {
			t.Fatalf("thread %d is policy %d nice %d after a refused real-time switch; want SCHED_OTHER nice %d", tid, a.Policy, a.Nice, rtFallbackNice)
		}
	}
	leaveRealtimeAudio()
}

// The helper must never compete with Engine's audio threads (RR/FIFO 45-49) or the kernel's IRQ
// threads (FIFO 50), and must stay above every normal task.
func TestRealtimePriorityBelowEngineAudioAndIRQThreads(t *testing.T) {
	if rtAudioPriority < 1 || rtAudioPriority >= 45 {
		t.Fatalf("rtAudioPriority %d must be in 1..44", rtAudioPriority)
	}
}
