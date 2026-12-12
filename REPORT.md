# Report: analyzer follow-ups (issue #4)

Base: `snapshot/5.4.0.3` r2 (`00615572e`). This branch is `duet/1-beatgridx-review` rebased onto it, plus the four
findings that review left open and its P3. The maintainer's rule: with BeatGridX selected, no track may take longer
than with the player's own analysis, and nothing invented may reach the deck. `REVIEW.md` is the issue #1 review as
it was; its "Reported, not changed" P2 items and the overview P3 are fixed here.

Each fix has a test that fails without it (checked by reverting only the fix and running the test).

## 1. Rebase

All five commits of `duet/1-beatgridx-review` apply. One conflict, in `serveAnalyzerTrack`:

- **P1 "end a v1.1 stream that fails after its first record"** overlapped r2's write-deadline change. r2's version is
  kept: after the first record a failure closes the connection (`panic(http.ErrAbortHandler)`), so the client sees a
  stream with no final record and no closing chunk. The branch's version only returned, which ends the chunked body
  cleanly; closing is the stronger signal and matches INTERFACE.md ("ends the stream").
- Both tests stay: `TestAnalyzerStreamFailureClosesTheStreamWithoutJSON` (r2) and
  `TestAnalyzerStreamFailureAfterFirstRecordEndsTheStream` (#1, which also covers deadline and cancel).

## 2. Fixes

### P2. The track_id path check covers every stored path form
- **Where:** `pkg/webui/analyzer_service.go` `checkAnalyzerRow`, new `storedPathIsFile`.
- **Was:** with `track_id`, the file was compared with the row's `path` only for `../` paths. A volume-root,
  absolute, empty or streaming path passed with any file.
- **Now:** the file must be the row's file in every form: library-relative (`../Music/a.flac`,
  `../../../data/downloads/TIDAL/<sha1>`), volume-relative (`Music/a.flac`, also with `\`), absolute, through a
  symlink, an Engine download stored without its extension (40-hex name only), and the same download spelled through
  `/data/downloads/` from another depth. A row that names no file (empty, `NULL`, `streaming://`) is refused with 422,
  so the deck analyzes the track itself.
- **Tests:** `TestAnalyzerTrackIDMustNameTheRowsOwnFile`, `TestStoredPathIsFileForEveryPathForm`.

### P2. A second deck's load waits at most about 1 s for the slot
- **Where:** `pkg/webui/analyzer_service.go` `takeAnalyzerSlot` (new `maxWait`), `analyzerLoadSlotWait = 1 s`.
- **Was:** a load that found the slot busy waited up to its whole deadline (19 s in the test), then answered 503.
- **Now:** an `engine-load` waits at most 1 s, then answers 503 and the deck starts its own analysis. A slot freed
  within that second is taken. An `explicit-analyze` still waits for the slot as before.
- **Tests:** `TestDeckLoadDoesNotWaitOutItsDeadlineForABusySlot` (fails on the old code after 19 s),
  `TestExplicitAnalyzeStillWaitsForTheSlot`.

### P2. Folder and playlist Analyze give way to a deck load
- **Where:** `pkg/webui/library_analysis.go` (`waitForDeckLoads`), `pkg/webui/server.go` (`analyzerDeckLoads`),
  `pkg/resourceguard/resourceguard.go` (`Throttle.SetHold`).
- **Was:** library jobs had their own semaphore and ran beside a deck load on CPU3.
- **Now:** while an `engine-load` holds the slot, a library job does not start its next track, and a track in progress
  waits in its throttle tick (polled every 50 ms). The pause is not counted as throttle work. The decoder helper just
  blocks on its pipe meanwhile; it has no timer of its own that the pause could trip.
- **Tests:** `TestLibraryAnalysisPausesWhileADeckLoadHoldsTheSlot` (both the between-tracks and the in-tick pause),
  `TestThrottleHoldPausesTick`.

### P2. No invented grid from the single-track service
- **Where:** `pkg/webui/jobs.go` `analyzeFileFormats` (new `neutralGrid` flag, `errNoGrid`), `track_analysis.go`
  (`analyzeTrackFile`), `analyzer_service.go` (422 "no beat grid found").
- **Was:** when neither BeatGridX nor the DSP analyzer found a grid, the service answered 200 with a 120 BPM grid.
  Engine stored it, and since the service refuses analyzed rows, the deck never analyzed the track.
- **Now:** the service answers 422 (v1), or closes the v1.1 stream without its final record; the deck falls back to
  its own analysis. The DSP fallback is still tried first within its PCM limit, as the issue asks.
- **Kept:** the neutral grid stays for imports of downloads (`analyzeFile`) and for folder and playlist Analyze
  (`analyzeLocalFile`). That is what the code intends (its comment and `TestBeatGridXNoGridFallback...`), but it is not
  described anywhere in the user docs. Those jobs write the library, so a neutral grid there still ends up on the deck
  as an analyzed track: worth a maintainer decision.
- **Test:** `TestSingleTrackServiceNeverSendsAnInventedGrid` (direct calls, the beyond-the-DSP-limit path, v1 and v1.1).

### P3. One bin width in the progressive overview
- **Where:** `pkg/analyzer/overview_model.go` `progress`.
- **Was:** past `TotalFramesHint` the width followed the growing sample count, so blocks before and after the hint had
  different scales.
- **Now:** progress stops once the stream passes the hint; the final record carries the whole overview.
- **Test:** `TestOverviewProgressKeepsOneScaleWhenTheHintIsShort`.

## Still open (not changed)
- The P3 items of `REVIEW.md` not listed above (case-sensitive path lookup without `track_id`, background priority,
  the legacy EBGW model override's growth) are unchanged.
- In Engine mode, an explicit Analyze of a track the DSP analyzer finds no grid for is not covered by fix 4: the rule
  is about BeatGridX, and that path did not change.
- Heavy work outside the throttle tick (for example the BeatGridX model step at the end of a track) is not paused by
  fix 3; it runs to its next tick first.

## Not checked
- Anything on a player: firmware images, armhf builds, the hook (C code is out of scope), real Engine databases.
  None of the fixes was tried on a deck. How the hook treats a stream closed after its overview records was taken
  from INTERFACE.md, not run.
- Which path forms real decks store for every streaming service was read from the code that resolves them
  (`stream_overview.go`, `shadow.go`), not from a deck's database.
- CPU sharing on CPU3 was reasoned from the code, not measured.
- Test runs here (Go 1.26, amd64, `-race`): `pkg/analyzer/...` and `pkg/resourceguard` pass; the 78 analysis tests in
  `pkg/webui` (`analyzer_*`, `analysis_host`, `jobs_*`, `library_analysis*`) pass. The full `pkg/webui` run has the
  same two failures as on the unchanged snapshot in issue #1, both from this sandbox's network and outside this
  scope: `TestProlinkDiag` and `TestTidalGatewayLoginAndHint`.
