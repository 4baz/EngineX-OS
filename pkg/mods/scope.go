package mods

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A Mod script runs from stream-sync, which lives in enginex-background.slice (cpu.weight 10) with
// SCHED_IDLE, nice 19, CPU 3 and the idle I/O class. Mod daemons must not inherit any of that
// (lane djm450-usb-choppy: the DJM-450 Mod's helper, weighted a tenth of Engine, missed its audio
// deadlines whenever a USB stick mount kept every core busy). modResetShell resets what is per
// task: policy, nice, CPU mask and I/O class. The cgroup is per process tree, so the script also
// starts in a transient scope of its own in system.slice with the weights of an ordinary service.
// The deck kernels enforce cpu.weight only (no cpuset, io, memory or CPU-quota controllers), so
// nothing else changes: no memory or CPU limit is added or removed. The scope ends by itself when
// the Mod's last process exits (--collect), so stopping or removing the Mod leaves nothing behind.
const modResetShell = `chrt -o -p 0 $$ 2>/dev/null; renice -n 0 -p $$ >/dev/null 2>&1; taskset -pc 0-3 $$ >/dev/null 2>&1; ionice -c 2 -n 4 -p $$ >/dev/null 2>&1; exec /bin/sh "$@"`

// modScopeWeight matches systemd's default CPUWeight and IOWeight for a service.
const modScopeWeight = "100"

var (
	// systemdBooted reports whether PID 1 is systemd (sd_booted(3)); tests replace it.
	systemdBooted = func() bool {
		st, err := os.Stat("/run/systemd/system")
		return err == nil && st.IsDir()
	}
	modScopeSeq atomic.Uint64
)

// modScopeRunner returns systemd-run when Mod scripts can start in a scope of their own. In a test
// binary only a stand-in under the test's temporary directory counts, so tests never create real
// units on the machine running them.
func modScopeRunner() (string, bool) {
	if !systemdBooted() {
		return "", false
	}
	path, err := exec.LookPath("systemd-run")
	if err != nil {
		return "", false
	}
	if testing.Testing() && !underTestTempDir(path) {
		return "", false
	}
	return path, true
}

// underTestTempDir: t.TempDir lives under $GOTMPDIR when the go command sets one, else under
// os.TempDir.
func underTestTempDir(path string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	for _, root := range []string{os.TempDir(), os.Getenv("GOTMPDIR")} {
		if root != "" && strings.HasPrefix(abs, filepath.Clean(root)+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// modScopeUnit names the transient scope: Mod id and action, unique per call so a script that
// runs while the Mod's daemon still holds an earlier scope never collides with it.
func modScopeUnit(id, action string) string {
	n := modScopeSeq.Add(1)
	return "enginex-mod-" + id + "-" + action + "-" + strconv.FormatInt(time.Now().UnixNano(), 36) + strconv.FormatUint(n, 36) + ".scope"
}

func modScriptArgs(mod Mod, action string) []string {
	return []string{"/bin/sh", "-c", modResetShell, "sh", filepath.Join(mod.Dir, mod.Script), action}
}

func modScopeArgs(runner string, mod Mod, action string) []string {
	return append([]string{runner, "--scope", "--quiet", "--collect", "--slice=system.slice",
		"--unit=" + modScopeUnit(mod.ID, action), "--description=EngineX Mod " + mod.ID + " (" + action + ")",
		"--property=CPUWeight=" + modScopeWeight, "--property=IOWeight=" + modScopeWeight, "--"},
		modScriptArgs(mod, action)...)
}

// scopeRefused reports whether systemd-run failed before it ran the script (no bus, scope not
// created), as opposed to the script itself failing.
func scopeRefused(stderr []byte) bool {
	s := string(stderr)
	return strings.Contains(s, "Failed to connect to bus") || strings.Contains(s, "Failed to create bus connection") ||
		strings.Contains(s, "Failed to start transient scope unit") || strings.Contains(s, "System has not been booted with systemd")
}

// tailBuffer keeps the last 4 KiB written to it.
type tailBuffer struct{ b []byte }

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > 4096 {
		t.b = t.b[len(t.b)-4096:]
	}
	return len(p), nil
}

// runModScript runs the Mod's lifecycle script with the given environment, in a scope of its
// own when systemd can give one, else (or when systemd-run refuses before starting it) directly.
func runModScript(ctx context.Context, mod Mod, action string, env []string, configure func(*exec.Cmd)) error {
	if runner, ok := modScopeRunner(); ok {
		args := modScopeArgs(runner, mod, action)
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Env = env
		configure(cmd)
		var stderr tailBuffer
		cmd.Stderr = &stderr
		err := cmd.Run()
		if err == nil || !scopeRefused(stderr.b) {
			return err
		}
		logScopeFallback(mod.ID, bytes.TrimSpace(stderr.b))
	}
	args := modScriptArgs(mod, action)
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Env = env
	configure(cmd)
	return cmd.Run()
}
