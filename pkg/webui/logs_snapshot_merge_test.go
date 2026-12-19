package webui

// #451 follow-up: at deck speed the copies of a long session did not fit their budgets, and the copy at a
// stop replaced the boot's fuller earlier copy with its last minute or two. Each copy now reads only what
// the boot's earlier copy has not, and takes that copy's lines back in.

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// A busy session: n lines from second from on (newest first), with event lines, repeated progress lines
// (collapsed past 12) and long lines, so the caps take part.
func sessionLines(from int64, n int, tag string) []journalLine {
	var out []journalLine
	for i := n - 1; i >= 0; i-- {
		sec := crashBootT0 + from + int64(i)/4
		var msg string
		switch {
		case i%97 == 0:
			msg = "[W] Job Failed " + tag + " " + letters(i)
		case i%5 == 0:
			msg = fmt.Sprintf(`[ ] [ 0xffff4e8f07d0 ] Progress message: "Processing history lists (%d/1381)"      [EMain ] [air.planck.jobcontroller]`, i)
		default:
			msg = "[ ] browse row " + tag + " " + letters(i) + " " + strings.Repeat("v", i%120)
		}
		out = append(out, journalLine{sec: sec, unit: "engine.service", message: msg})
	}
	return out
}

func saveCopy(t *testing.T, s *Server) {
	t.Helper()
	if err := s.saveLogSnapshot(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// copyBody is a copy without its first line (the download never shows it).
func copyBody(t *testing.T, state string) string {
	t.Helper()
	b, err := readLogSnapshot(filepath.Join(state, logSnapshotFile))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(b), "\n")
	return rest
}

var copyCounts = regexp.MustCompile(`\((\d+) lines left out, (\d+) repeated lines counted below\)`)

// copyLeftOut is a recent log's left-out plus repeated lines: how the two split can differ between a copy
// built on an earlier one and a whole read (a line one of them counts as repeated, the other may count
// as not fitting); the lines kept cannot.
func copyLeftOut(t *testing.T, body string) (int, string) {
	t.Helper()
	m := copyCounts.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no counts in:\n%.600s", body)
	}
	var a, b int
	fmt.Sscan(m[1], &a)
	fmt.Sscan(m[2], &b)
	return a + b, copyCounts.ReplaceAllString(body, "(# lines left out, # repeated lines counted below)")
}

// A copy built on the boot's earlier copy holds what a copy reading the whole journal holds: the same
// events and recent lines, the same counts, the same text.
func TestLogSnapshotBuiltOnTheEarlierCopyEqualsAWholeRead_451(t *testing.T) {
	setBootID(t, "boot-incremental")
	j := newLiveJournal(t)
	first := sessionLines(5, 3000, "first")
	j.set(first, []journalLine{{sec: crashBootT0 + 30, kernel: true, prio: "3", message: "mmc0: error -110 whilst initialising SD card"}})
	state := t.TempDir()
	s := New(Config{AccessToken: "console-code", UIDir: t.TempDir(), StateDir: state}, nil)
	defer s.Close()
	saveCopy(t, s)
	// Ten minutes later: more lines on top of the same journal, and one more kernel line.
	both := append(sessionLines(1000, 2500, "second"), first...)
	kernel := []journalLine{{sec: crashBootT0 + 1500, kernel: true, prio: "3", message: "mmc0: timeout waiting for hardware interrupt"},
		{sec: crashBootT0 + 30, kernel: true, prio: "3", message: "mmc0: error -110 whilst initialising SD card"}}
	j.set(both, kernel)
	saveCopy(t, s)
	built := copyBody(t, state)
	header, _ := readLogSnapshot(filepath.Join(state, logSnapshotFile))
	if !strings.Contains(strings.SplitN(string(header), "\n", 2)[0], " units=") {
		t.Fatalf("the copy does not keep where its read ended: %.300s", header)
	}
	// The same journal read whole, without an earlier copy.
	whole := t.TempDir()
	s2 := New(Config{AccessToken: "console-code", UIDir: t.TempDir(), StateDir: whole}, nil)
	defer s2.Close()
	saveCopy(t, s2)
	full := copyBody(t, whole)
	nb, b := copyLeftOut(t, built)
	nf, f := copyLeftOut(t, full)
	if b != f || nb != nf {
		t.Fatalf("the copy built on the earlier one differs from a whole read (left out %d vs %d)\n--- built:\n%.1500s\n--- whole:\n%.1500s", nb, nf, b, f)
	}
	for _, want := range []string{"read=5500 lines", "browse row second " + letters(2499), "Job Failed first " + letters(0),
		"kernel: mmc0: timeout waiting for hardware interrupt", "kernel: mmc0: error -110 whilst initialising SD card"} {
		if !strings.Contains(built, want) {
			t.Fatalf("the copy lacks %q:\n%.2000s", want, built)
		}
	}
	if strings.Count(built, "mmc0: error -110 whilst initialising SD card") != 1 {
		t.Fatal("a kernel line of the earlier copy came twice")
	}
}

// The second copy reads only the new lines: journalctl's output stops being read at the earlier copy's
// last entry, here after the 2,500 new ones.
func TestLogSnapshotReadsOnlyTheNewLines_451(t *testing.T) {
	setBootID(t, "boot-newlines")
	j := newLiveJournal(t)
	first := sessionLines(5, 3000, "first")
	j.set(first, nil)
	state := t.TempDir()
	s := New(Config{AccessToken: "console-code", UIDir: t.TempDir(), StateDir: state}, nil)
	defer s.Close()
	saveCopy(t, s)
	j.set(append(sessionLines(1000, 2500, "second"), first...), nil)
	b, _ := readLogSnapshot(filepath.Join(state, logSnapshotFile))
	old, ok := parseSnapshot(b)
	if !ok {
		t.Fatalf("the copy cannot be read back:\n%.600s", b)
	}
	x := newLogExport("console-code", logSnapshotEvents, logSnapshotRecent)
	x.stop = old.pos
	if err := x.collect(context.Background(), logSnapshotLines, logSnapshotReadLimit); err != nil {
		t.Fatal(err)
	}
	if x.read != 2500 || !x.stopped[fromUnits] || x.limited {
		t.Fatalf("the second read took %d lines (stopped=%v cut=%v), want the 2,500 new ones", x.read, x.stopped[fromUnits], x.limited)
	}
}

// The copy at a stop runs out of time on a slow deck: it keeps the boot's earlier copy (the old code
// replaced it with the few newest lines it had read) and is written before its deadline, saying read=cut.
func TestLogCopyAtAStopKeepsTheEarlierCopy_451(t *testing.T) {
	setBootID(t, "boot-slowstop")
	dir := t.TempDir()
	first := sessionLines(5, 400, "first")
	first = append([]journalLine{{sec: crashBootT0 + 120, unit: "engine.service", message: "[C] the first event of this boot"}}, first...)
	_, _ = writeJournal(t, dir, first)
	if err := os.Rename(filepath.Join(dir, "small.json"), filepath.Join(dir, "first.json")); err != nil {
		t.Fatal(err)
	}
	later := append(sessionLines(1000, 3000, "later"), first...)
	_, _ = writeJournal(t, dir, later)
	if err := os.Rename(filepath.Join(dir, "small.json"), filepath.Join(dir, "later.json")); err != nil {
		t.Fatal(err)
	}
	// journalctl at deck speed: each line takes a while to come.
	pick := filepath.Join(dir, "pick")
	os.WriteFile(pick, []byte("first.json"), 0o600)
	script := fmt.Sprintf("#!/bin/sh\ncase \"$*\" in\n*--dmesg*|*--identifier=*) exit 0 ;;\nesac\nwhile IFS= read -r l; do printf '%%s\\n' \"$l\"; sleep 0.002; done < '%s/'\"$(cat '%s')\"\n", dir, pick)
	if err := os.WriteFile(filepath.Join(dir, "journalctl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	state := t.TempDir()
	s := New(Config{AccessToken: "console-code", UIDir: t.TempDir(), StateDir: state}, nil)
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := s.saveLogSnapshot(ctx); err != nil {
		t.Fatal(err)
	}
	cancel()
	if !strings.Contains(copyBody(t, state), "the first event of this boot") {
		t.Fatal("the first copy lacks the boot's first event")
	}
	// The stop: 3,000 newer lines, and 2 s for the copy.
	os.WriteFile(pick, []byte("later.json"), 0o600)
	budget := 2 * time.Second
	ctx, cancel = context.WithTimeout(context.Background(), budget)
	defer cancel()
	start := time.Now()
	if err := s.saveLogSnapshot(ctx); err != nil {
		t.Fatal(err)
	}
	took := time.Since(start)
	body := copyBody(t, state)
	if took > budget {
		t.Fatalf("the copy took %s, over its %s", took, budget)
	}
	for _, want := range []string{"the first event of this boot", "browse row later " + letters(2999), "read=cut"} {
		if !strings.Contains(body, want) {
			t.Fatalf("after %s the copy at the stop lacks %q:\n%.1500s", took, want, body)
		}
	}
}

// A copy of this boot written before copies kept their journal place (stream-sync updated without a
// reboot) is not built on, so no line comes twice; the next copy reads the whole journal as before.
func TestLogSnapshotOlderCopyIsNotBuiltOn_451(t *testing.T) {
	setBootID(t, "boot-older")
	j := newLiveJournal(t)
	lines := sessionLines(5, 200, "only")
	j.set(lines, nil)
	state := t.TempDir()
	s := New(Config{AccessToken: "console-code", UIDir: t.TempDir(), StateDir: state}, nil)
	defer s.Close()
	saveCopy(t, s)
	// The same copy as an older stream-sync wrote it: no journal place in its first line.
	b, _ := readLogSnapshot(filepath.Join(state, logSnapshotFile))
	head, rest, _ := strings.Cut(string(b), "\n")
	head = regexp.MustCompile(` (units|kernel|activate)=\S+`).ReplaceAllString(head, "")
	writeTestSnapshot(t, filepath.Join(state, logSnapshotFile), head+"\n"+rest)
	saveCopy(t, s)
	body := copyBody(t, state)
	if n := strings.Count(body, "browse row only "+letters(1)+" "); n != 1 {
		t.Fatalf("a line is in the copy %d times", n)
	}
	if !strings.Contains(body, "read=200 lines") {
		t.Fatalf("the copy does not count the journal once:\n%.400s", body)
	}
}

func writeTestSnapshot(t *testing.T, path, text string) {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	z.Write([]byte(text))
	z.Close()
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}
