package webui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/Cd1s/EngineX-OS/internal/stems"
)

// Stems command queue (write-ahead).
//
// A command is persisted BEFORE anything is unlinked, and it carries a phase:
//
//	intent   recalculate only. The stem file is untouched. The deck must first
//	         map (databaseUuid, trackId) to an Engine universal ID it has verified
//	         and report it through /commands/verify; a failed mapping drops the
//	         command and the original stays.
//	verified the file may be unlinked (delete commands start here). The server
//	         unlinks it when the safety guards allow, then marks the command ready.
//	ready    the file is gone. The deck acts on it and acknowledges it only once
//	         it has really queued the render (or, for delete hints, dropped its
//	         cache entry).
//
// A restart resumes every command from disk: a verified command whose file is
// still there unlinks it now (or keeps it when a guard blocks), one whose file is
// gone becomes ready. At every point either the original file exists or a
// runnable command does.
const (
	stemPhaseIntent   = "intent"
	stemPhaseVerified = "verified"
	stemPhaseReady    = "ready"

	// A ready delete hint only asks the deck to drop a cache entry for a file that
	// is already gone; one that was never acknowledged for this long is dropped.
	stemsHintMaxAge = 7 * 24 * time.Hour
)

var (
	errStemsCmdNotFound = errors.New("command not found")
	errStemsCmdPhase    = errors.New("command is not waiting for verification")
	errStemsCmdBadID    = errors.New("a verified command needs the universalId the deck checked")
)

var stemsUniversalIDRE = regexp.MustCompile(`^[0-9A-Za-z_.-]{1,40}$`)

// stemsCrashHook, when set by a test, is asked at every durable step boundary
// whether the process "dies" there (the test then recovers the panic and starts a
// fresh Server on the same state directory). Nil in production.
var stemsCrashHook func(point string) bool

// stemsWriteFail, when set by a test, makes every queue write fail with its error.
var stemsWriteFail func() error

type stemsCrashSignal struct{ point string }

func stemsCrashPoint(point string) {
	if stemsCrashHook != nil && stemsCrashHook(point) {
		panic(stemsCrashSignal{point})
	}
}

type stemsCapacityError struct {
	max, queued, requested int
	recalc                 bool
}

func (e *stemsCapacityError) Error() string {
	if e.recalc {
		return fmt.Sprintf("max %d queued recalculations (queued=%d, requested=%d)", e.max, e.queued, e.requested)
	}
	return fmt.Sprintf("max %d queued stems commands (queued=%d, requested=%d)", e.max, e.queued, e.requested)
}

func isStemsCapacityError(err error) bool {
	var ce *stemsCapacityError
	return errors.As(err, &ce)
}

// cmdPhase treats a record without a phase (written before phases existed) as ready.
func (c stemsDeckCommand) cmdPhase() string {
	if c.Phase == "" {
		return stemPhaseReady
	}
	return c.Phase
}

func (s *Server) stemsCommandsPath() string {
	dir := s.stemsStateDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, stemsCommandsFile)
}

// ensureStemsCommandsLoadedLocked loads the persisted queue. A read or parse
// failure is NOT an empty queue: loaded stays false, loadErr is set, new work is
// refused and the load is retried on the next access. Nothing is truncated.
func (s *Server) ensureStemsCommandsLoadedLocked() {
	if s.stemsMgr.loaded {
		return
	}
	p := s.stemsCommandsPath()
	if p == "" {
		s.stemsMgr.loaded = true
		s.stemsMgr.loadErr = nil
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			sweepStemsQueueTemps(filepath.Dir(p))
			s.stemsMgr.loaded = true
			s.stemsMgr.loadErr = nil
			return
		}
		s.stemsMgr.loadErr = fmt.Errorf("stems command queue unreadable: %w", err)
		return
	}
	var saved []stemsDeckCommand
	if err := json.Unmarshal(b, &saved); err != nil {
		s.stemsMgr.loadErr = fmt.Errorf("stems command queue unreadable: %w", err)
		return
	}
	now := time.Now().UTC().Unix()
	out := make([]stemsDeckCommand, 0, len(saved))
	for _, c := range saved {
		// Staging records belong to a pre-phase draft; dropping one never loses a stem.
		if c.Staging || c.ID == "" {
			continue
		}
		if c.Action == "delete" && c.cmdPhase() == stemPhaseReady && c.QueuedAt > 0 && now-c.QueuedAt > int64(stemsHintMaxAge/time.Second) {
			continue
		}
		out = append(out, c)
	}
	sweepStemsQueueTemps(filepath.Dir(p))
	s.stemsMgr.commands = out
	s.stemsMgr.loaded = true
	s.stemsMgr.loadErr = nil
}

func sweepStemsQueueTemps(dir string) {
	m, _ := filepath.Glob(filepath.Join(dir, ".stems-commands-*.tmp"))
	for _, f := range m {
		_ = os.Remove(f)
	}
}

// stemsQueueReadyLocked returns the load error when the queue could not be read.
func (s *Server) stemsQueueReadyLocked() error {
	s.ensureStemsCommandsLoadedLocked()
	if !s.stemsMgr.loaded {
		if s.stemsMgr.loadErr != nil {
			return s.stemsMgr.loadErr
		}
		return errors.New("stems command queue unavailable")
	}
	return nil
}

func syncStemsDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	if err := d.Sync(); err != nil && !errors.Is(err, syscall.EINVAL) && !errors.Is(err, syscall.ENOTSUP) {
		return err
	}
	return nil
}

// saveStemsCommandsLocked writes the queue atomically and durably: temp file,
// fsync, rename, fsync of the directory. Every error is returned.
func (s *Server) saveStemsCommandsLocked() error {
	p := s.stemsCommandsPath()
	if p == "" {
		return nil
	}
	if stemsWriteFail != nil {
		if err := stemsWriteFail(); err != nil {
			return err
		}
	}
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	cmds := s.stemsMgr.commands
	if cmds == nil {
		cmds = []stemsDeckCommand{}
	}
	data, err := json.MarshalIndent(cmds, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".stems-commands-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	stemsCrashPoint("write-before-rename")
	if err := os.Rename(tmpName, p); err != nil {
		return err
	}
	ok = true
	if err := syncStemsDir(dir); err != nil {
		return err
	}
	return nil
}

// stageStemsCommands reserves capacity for the whole batch and persists it
// before any side effect. The cap counts every persisted item, delete hints
// included; over-cap requests are refused without touching the queue.
func (s *Server) stageStemsCommands(cmds []stemsDeckCommand) ([]stemsDeckCommand, error) {
	if len(cmds) == 0 {
		return nil, nil
	}
	s.stemsMgr.mu.Lock()
	defer s.stemsMgr.mu.Unlock()
	if err := s.stemsQueueReadyLocked(); err != nil {
		return nil, err
	}
	if len(s.stemsMgr.commands)+len(cmds) > maxStemsCommands {
		recalc := false
		for _, c := range cmds {
			recalc = recalc || c.Action == "recalculate"
		}
		return nil, &stemsCapacityError{max: maxStemsCommands, queued: len(s.stemsMgr.commands), requested: len(cmds), recalc: recalc}
	}
	base := len(s.stemsMgr.commands)
	now := time.Now().UTC()
	out := make([]stemsDeckCommand, 0, len(cmds))
	for _, c := range cmds {
		s.stemsMgr.seq++
		c.ID = fmt.Sprintf("stem-cmd-%d-%d", now.UnixMilli(), s.stemsMgr.seq)
		c.QueuedAt = now.Unix()
		c.Staging = false
		if c.Phase == "" {
			if c.Action == "recalculate" {
				c.Phase = stemPhaseIntent
			} else {
				c.Phase = stemPhaseVerified
			}
		}
		out = append(out, c)
	}
	s.stemsMgr.commands = append(s.stemsMgr.commands, out...)
	if err := s.saveStemsCommandsLocked(); err != nil {
		s.stemsMgr.commands = slices.Clone(s.stemsMgr.commands[:base])
		return nil, err
	}
	stemsCrashPoint("staged")
	return slices.Clone(out), nil
}

func (s *Server) stageStemsCommand(cmd stemsDeckCommand) (stemsDeckCommand, error) {
	out, err := s.stageStemsCommands([]stemsDeckCommand{cmd})
	if err != nil {
		return stemsDeckCommand{}, err
	}
	return out[0], nil
}

// commitStemsCommand records that a verified command's file is gone, which makes
// the command ready for the deck. It never promotes an unverified recalculation.
func (s *Server) commitStemsCommand(id string) (stemsDeckCommand, error) {
	s.stemsMgr.mu.Lock()
	defer s.stemsMgr.mu.Unlock()
	if err := s.stemsQueueReadyLocked(); err != nil {
		return stemsDeckCommand{}, err
	}
	for i := range s.stemsMgr.commands {
		c := &s.stemsMgr.commands[i]
		if c.ID != id {
			continue
		}
		if c.cmdPhase() == stemPhaseIntent {
			return stemsDeckCommand{}, errors.New("command is not verified yet")
		}
		c.Phase = stemPhaseReady
		committed := *c
		// On a failed write the in-memory record stays ready: the file is already
		// gone and the on-disk record (verified) resumes to ready after a restart.
		return committed, s.saveStemsCommandsLocked()
	}
	return stemsDeckCommand{}, errors.New("staged command not found")
}

// rollbackStemsCommand removes a command whose file was NOT unlinked. A failed
// write leaves the record on disk, where a restart resumes it safely.
func (s *Server) rollbackStemsCommand(id string) error {
	s.stemsMgr.mu.Lock()
	defer s.stemsMgr.mu.Unlock()
	if err := s.stemsQueueReadyLocked(); err != nil {
		return err
	}
	before := slices.Clone(s.stemsMgr.commands)
	s.stemsMgr.commands = slices.DeleteFunc(s.stemsMgr.commands, func(c stemsDeckCommand) bool { return c.ID == id })
	if err := s.saveStemsCommandsLocked(); err != nil {
		s.stemsMgr.commands = before
		return err
	}
	return nil
}

// listStemsCommands returns what the deck has to act on: recalculations whose
// mapping it must verify (intent) and commands whose file is gone (ready).
func (s *Server) listStemsCommands() []stemsDeckCommand {
	s.stemsMgr.mu.Lock()
	defer s.stemsMgr.mu.Unlock()
	out := []stemsDeckCommand{}
	if err := s.stemsQueueReadyLocked(); err != nil {
		return out
	}
	for _, c := range s.stemsMgr.commands {
		switch c.cmdPhase() {
		case stemPhaseIntent, stemPhaseReady:
			out = append(out, c)
		}
	}
	return out
}

// countStemsCommands counts every persisted command, including those whose
// unlink is still pending, so the deck keeps polling until they are resumed.
func (s *Server) countStemsCommands() int {
	s.stemsMgr.mu.Lock()
	defer s.stemsMgr.mu.Unlock()
	if err := s.stemsQueueReadyLocked(); err != nil {
		return 0
	}
	return len(s.stemsMgr.commands)
}

func (s *Server) stemsCommandPending(drive, libRoot, filename string) bool {
	s.stemsMgr.mu.Lock()
	defer s.stemsMgr.mu.Unlock()
	if err := s.stemsQueueReadyLocked(); err != nil {
		return false
	}
	libRoot = filepath.Clean(libRoot)
	for _, c := range s.stemsMgr.commands {
		if c.Drive == drive && c.Filename == filename && filepath.Clean(c.LibraryRoot) == libRoot {
			return true
		}
	}
	return false
}

// ackStemsCommandsErr removes acknowledged ready commands and persists the result
// before reporting success. On a failed write the commands stay.
func (s *Server) ackStemsCommandsErr(ids []string) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	drop := make(map[string]bool, len(ids))
	for _, id := range ids {
		drop[id] = true
	}
	s.stemsMgr.mu.Lock()
	defer s.stemsMgr.mu.Unlock()
	if err := s.stemsQueueReadyLocked(); err != nil {
		return 0, err
	}
	before := slices.Clone(s.stemsMgr.commands)
	s.stemsMgr.commands = slices.DeleteFunc(s.stemsMgr.commands, func(c stemsDeckCommand) bool {
		return drop[c.ID] && c.cmdPhase() == stemPhaseReady
	})
	removed := len(before) - len(s.stemsMgr.commands)
	if removed == 0 {
		return 0, nil
	}
	if err := s.saveStemsCommandsLocked(); err != nil {
		s.stemsMgr.commands = before
		return 0, err
	}
	stemsCrashPoint("acked")
	return removed, nil
}

func (s *Server) ackStemsCommands(ids []string) int {
	n, _ := s.ackStemsCommandsErr(ids)
	return n
}

// verifyStemsCommand applies the deck's answer for an intent command. ok=false
// drops the command (the stem file was never touched). ok=true stores the
// universal ID the deck verified and makes the command eligible for unlink.
func (s *Server) verifyStemsCommand(id string, ok bool, universalID string) (dropped bool, err error) {
	universalID = strings.TrimSpace(universalID)
	if ok && !stemsUniversalIDRE.MatchString(universalID) {
		return false, errStemsCmdBadID
	}
	s.stemsMgr.mu.Lock()
	defer s.stemsMgr.mu.Unlock()
	if err := s.stemsQueueReadyLocked(); err != nil {
		return false, err
	}
	idx := slices.IndexFunc(s.stemsMgr.commands, func(c stemsDeckCommand) bool { return c.ID == id })
	if idx < 0 {
		return false, errStemsCmdNotFound
	}
	if s.stemsMgr.commands[idx].cmdPhase() != stemPhaseIntent {
		return false, errStemsCmdPhase
	}
	before := slices.Clone(s.stemsMgr.commands)
	if !ok {
		s.stemsMgr.commands = slices.Delete(s.stemsMgr.commands, idx, idx+1)
		if err := s.saveStemsCommandsLocked(); err != nil {
			s.stemsMgr.commands = before
			return false, err
		}
		return true, nil
	}
	s.stemsMgr.commands[idx].Phase = stemPhaseVerified
	s.stemsMgr.commands[idx].UniversalID = universalID
	if err := s.saveStemsCommandsLocked(); err != nil {
		s.stemsMgr.commands = before
		return false, err
	}
	stemsCrashPoint("verified")
	return false, nil
}

type stemUnlinkResult int

const (
	stemUnlinkKeep stemUnlinkResult = iota // not now: guard, absent stick or error; retry later
	stemUnlinkDone                         // the file is gone
	stemUnlinkDrop                         // another library or a newer file: keep it, drop the command
)

// unlinkStemsCommandFile performs the guarded unlink for one command.
// Every precondition is re-read here, directly before the unlink: drive and
// library identity (databaseUuid), the file's size and mtime from when the intent
// was recorded, and the playback/open-file guard from a fresh snapshot.
func (s *Server) unlinkStemsCommandFile(ctx context.Context, libs []stemsLibrary, c stemsDeckCommand) (stemUnlinkResult, stemsLibrary, string, error) {
	var lib stemsLibrary
	found := false
	for _, l := range libs {
		if l.DriveName == c.Drive && filepath.Clean(l.LibRoot) == filepath.Clean(c.LibraryRoot) {
			lib, found = l, true
			break
		}
	}
	if !found {
		return stemUnlinkKeep, lib, "drive not present", nil
	}
	if lib.ReadOnly {
		return stemUnlinkKeep, lib, "drive is mounted read-only", nil
	}
	cur := stems.ReadLibraryUUID(ctx, lib.LibRoot)
	if c.DatabaseUUID != "" {
		if cur == "" {
			return stemUnlinkKeep, lib, "library identity unavailable", nil
		}
		if !strings.EqualFold(cur, c.DatabaseUUID) {
			return stemUnlinkDrop, lib, "a different library is mounted there", nil
		}
	}
	if !stems.IsSafeStemFilename(c.Filename) {
		return stemUnlinkDrop, lib, "invalid stem filename", nil
	}
	stemsDir := filepath.Join(lib.LibRoot, "Stems")
	if err := stems.VerifyStemsDir(lib.LibRoot, stemsDir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return stemUnlinkDone, lib, "", nil
		}
		return stemUnlinkKeep, lib, err.Error(), err
	}
	full := filepath.Join(stemsDir, c.Filename)
	fi, err := os.Lstat(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return stemUnlinkDone, lib, "", nil
		}
		return stemUnlinkKeep, lib, err.Error(), err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
		return stemUnlinkDrop, lib, "stem target must be a regular file", nil
	}
	if (c.FileSize != 0 || c.FileMTimeNs != 0) && (fi.Size() != c.FileSize || fi.ModTime().UnixNano() != c.FileMTimeNs) {
		return stemUnlinkDrop, lib, "the stem file changed since it was queued", nil
	}
	snap := s.captureDeckSafety(false)
	info := stems.StemFileInfo{
		Drive:              lib.DriveName,
		DriveKind:          lib.DriveKind,
		LibraryRoot:        lib.LibRoot,
		Filename:           c.Filename,
		OriginTrackID:      c.OriginTrackID,
		OriginDatabaseUUID: c.OriginDatabaseUUID,
		TrackID:            c.TrackID,
		Title:              c.Title,
		Artist:             c.Artist,
		TrackPath:          c.TrackPath,
		Resolved:           c.TrackID > 0,
		LibraryUUID:        cur,
	}
	inUse, playing, reason, _ := snap.checkSafety(full, lib.DriveRoot, info)
	if inUse || playing {
		if reason == "" {
			reason = "stem file is currently in use"
		}
		return stemUnlinkKeep, lib, reason, nil
	}
	stemsCrashPoint("before-unlink")
	if err := os.Remove(full); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return stemUnlinkDone, lib, "", nil
		}
		return stemUnlinkKeep, lib, err.Error(), err
	}
	stemsCrashPoint("after-unlink")
	return stemUnlinkDone, lib, "", nil
}

// settleStemsUnlink applies the outcome of unlinkStemsCommandFile to the queue.
func (s *Server) settleStemsUnlink(c stemsDeckCommand, res stemUnlinkResult) error {
	switch res {
	case stemUnlinkDone:
		_, err := s.commitStemsCommand(c.ID)
		stemsCrashPoint("after-commit")
		return err
	case stemUnlinkDrop:
		return s.rollbackStemsCommand(c.ID)
	}
	return nil
}

// resumeStemsUnlinks finishes every verified command: the write-ahead recovery
// run when the deck polls and after a restart.
func (s *Server) resumeStemsUnlinks(ctx context.Context) {
	s.stemsMgr.opMu.Lock()
	defer s.stemsMgr.opMu.Unlock()
	s.stemsMgr.mu.Lock()
	var work []stemsDeckCommand
	if err := s.stemsQueueReadyLocked(); err == nil {
		for _, c := range s.stemsMgr.commands {
			if c.cmdPhase() == stemPhaseVerified {
				work = append(work, c)
			}
		}
	}
	s.stemsMgr.mu.Unlock()
	if len(work) == 0 {
		return
	}
	libs := s.stemsLibraries()
	touched := map[string]stemsLibrary{}
	for _, c := range work {
		res, lib, _, _ := s.unlinkStemsCommandFile(ctx, libs, c)
		if res == stemUnlinkKeep {
			continue
		}
		if err := s.settleStemsUnlink(c, res); err != nil {
			continue
		}
		if res == stemUnlinkDone {
			touched[lib.LibRoot] = lib
			if c.Action != "recalculate" && lib.Internal && c.TrackPath != "" {
				s.removeStreamingStemEntry(lib.DriveRoot, c.TrackPath)
			}
		}
	}
	s.refreshStemsLibs(ctx, touched)
}

// refreshStemsLibs rewrites enginex-stems-index.json and the USB map after files changed.
func (s *Server) refreshStemsLibs(ctx context.Context, touched map[string]stemsLibrary) {
	if len(touched) == 0 {
		return
	}
	now := time.Now().UTC()
	receipts := stems.LoadRenderReceipts(s.stemsStateDir())
	for _, lib := range touched {
		_, _ = stems.ScanLibrary(ctx, stems.ScanOptions{
			LibraryRoot: lib.LibRoot,
			DriveName:   lib.DriveName,
			DriveKind:   lib.DriveKind,
			DriveRoot:   lib.DriveRoot,
			Receipts:    receipts,
			WriteMap:    !lib.ReadOnly,
			Now:         now,
		})
	}
}
