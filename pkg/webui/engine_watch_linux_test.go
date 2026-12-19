//go:build linux

package webui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// standInEngine runs a copy of sleep under a program name of its own (a build host runs other
// sandboxes' real Engines) and makes the watcher follow that program. It renames itself the way
// Engine renames its main thread, so only the program can find it. No core file: the shell sets
// the limit to 0 before it becomes the stand-in, as engine.service's LimitCORE=0 does for Engine.
func standInEngine(t *testing.T) func() *exec.Cmd {
	t.Helper()
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("no sleep")
	}
	data, err := os.ReadFile(sleep)
	if err != nil {
		t.Skip(err)
	}
	name := fmt.Sprintf("enxw%d", os.Getpid()%1000000)
	bin := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(bin, data, 0o755); err != nil {
		t.Fatal(err)
	}
	old := enginePrograms
	enginePrograms = []string{bin}
	t.Cleanup(func() { enginePrograms = old })
	return func() *exec.Cmd {
		cmd := exec.Command("sh", "-c", `ulimit -c 0; exec "$0" 60`, bin)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
		// What Engine does to its main thread (its process name), once the program runs.
		for i := 0; i < 100; i++ {
			if exe, _ := os.Readlink(fmt.Sprintf("/proc/%d/exe", cmd.Process.Pid)); filepath.Base(exe) == name {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		os.WriteFile(fmt.Sprintf("/proc/%d/comm", cmd.Process.Pid), []byte("SceneGraph"), 0)
		return cmd
	}
}

func waitStop(t *testing.T, stops <-chan engineStop, within time.Duration) (engineStop, time.Duration) {
	t.Helper()
	start := time.Now()
	select {
	case s := <-stops:
		return s, time.Since(start)
	case <-time.After(within):
		t.Fatalf("no Engine stop reported within %s", within)
	}
	return engineStop{}, 0
}

func watchedEngineCrash(t *testing.T, within time.Duration) {
	start := standInEngine(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stops := watchEngineStops(ctx)
	began := time.Now()
	cmd := start()
	// The watcher looks through /proc every second while no Engine runs.
	time.Sleep(1500 * time.Millisecond)
	cmd.Process.Signal(syscall.SIGSEGV)
	stop, took := waitStop(t, stops, within+time.Second)
	cmd.Wait()
	if stop.PID != cmd.Process.Pid {
		t.Fatalf("stop of PID %d, want %d", stop.PID, cmd.Process.Pid)
	}
	if d := stop.Started.Sub(began); d < -2*time.Second || d > 3*time.Second {
		t.Fatalf("start time %s is %s from the real start", stop.Started, d)
	}
	if took > within {
		t.Fatalf("the stop was reported %s after the crash, want under %s", took, within)
	}
	t.Logf("crash reported %s after the signal", took)
	cancel()
	for range stops {
	}
}

// With a pidfd (kernel 5.3 and later, every deck's EngineX base) the stop is reported at once.
func TestEngineWatchSeesACrashAtOnce_451(t *testing.T) {
	watchedEngineCrash(t, 300*time.Millisecond)
}

// Without one, a /proc/<pid>/stat a second.
func TestEngineWatchWithoutPidfd_451(t *testing.T) {
	old := enginePidfd
	enginePidfd = false
	t.Cleanup(func() { enginePidfd = old })
	watchedEngineCrash(t, 1500*time.Millisecond)
}

// Engine restarted (by systemd, the stock script or the guardian) is followed again.
func TestEngineWatchFollowsTheNextEngine_451(t *testing.T) {
	start := standInEngine(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stops := watchEngineStops(ctx)
	for i := 0; i < 2; i++ {
		cmd := start()
		time.Sleep(1500 * time.Millisecond)
		cmd.Process.Kill()
		stop, _ := waitStop(t, stops, time.Second)
		cmd.Wait()
		if stop.PID != cmd.Process.Pid {
			t.Fatalf("Engine %d: stop of PID %d, want %d", i+1, stop.PID, cmd.Process.Pid)
		}
	}
	// Stopping stream-sync ends the watcher.
	cancel()
	select {
	case _, ok := <-stops:
		if ok {
			t.Fatal("a stop reported after the watcher ended")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the watcher did not end with its context")
	}
}

// While Engine runs the watcher costs nothing: one look through /proc found it, and then no more.
func TestEngineWatchIsQuietWhileEngineRuns_451(t *testing.T) {
	start := standInEngine(t)
	cmd := start()
	time.Sleep(100 * time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	stops := watchEngineStops(ctx)
	time.Sleep(200 * time.Millisecond)
	var before, after syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &before)
	time.Sleep(3 * time.Second)
	syscall.Getrusage(syscall.RUSAGE_SELF, &after)
	cancel()
	for range stops {
	}
	cpu := time.Duration(after.Utime.Nano()+after.Stime.Nano()-before.Utime.Nano()-before.Stime.Nano()) * time.Nanosecond
	// The whole test process, Go runtime included, in 3 s of watching a live Engine.
	if cpu > 50*time.Millisecond {
		t.Fatalf("watching a running Engine for 3 s cost %s of CPU", cpu)
	}
	t.Logf("3 s of watching a running Engine: %s CPU for the whole test process", cpu)
	cmd.Process.Kill()
}

// What one look through /proc costs (the watcher's only work while no Engine runs).
func BenchmarkFindEngine(b *testing.B) {
	for i := 0; i < b.N; i++ {
		findEngine([]string{"/usr/Engine/enxw-none"})
	}
}

// A child an Engine forks (same program) is not the Engine; the parent is.
func TestEngineWatchPicksTheParentEngine_451(t *testing.T) {
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	data, _ := os.ReadFile(shell)
	name := fmt.Sprintf("enxp%d", os.Getpid()%1000000)
	bin := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(bin, data, 0o755); err != nil {
		t.Fatal(err)
	}
	// The program forks two children of itself, which stay (their sleep is not their last command).
	cmd := exec.Command(bin, "-c", `"$0" -c "sleep 60; :" & "$0" -c "sleep 60; :" & wait`, bin)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	time.Sleep(300 * time.Millisecond)
	pid, _, ok := findEngine([]string{bin})
	if !ok || pid != cmd.Process.Pid {
		t.Fatalf("found PID %d (%v), want the parent %d", pid, ok, cmd.Process.Pid)
	}
}
