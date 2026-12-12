# Review: BeatGridX analysis service (issue #1)

Base: `snapshot/5.4.0.3`. Scope: `pkg/analyzer/`, `pkg/resourceguard/`, and the analysis parts of `pkg/webui/`
(`analyzer_service.go`, `library_analysis.go`, `track_analysis.go`, the analysis jobs in `jobs.go`). The four items
already being fixed (write deadline, one setting read per request, silent-track peaks rounding, decoder helper pacing)
are left out. Line numbers are on this branch.

## Fixed on this branch

Each fix has a test that fails on the old code (checked by reverting only the fix).

### P1. A v1.1 stream that fails after its first record writes a JSON error into the stream
- **Where:** `pkg/webui/analyzer_service.go:394-420` (the `switch` after `svc.g.Run` and the `EncodeEXPF` error).
- **Why:** once a progressive record is out, the 200 and the headers are sent. A later deadline, cancel, decoder error
  or invalid result called `analyzerFail`: its `WriteHeader` was ignored, but its JSON body went into the stream.
  The hook reads `{"er` as the length of a 1.9 GB record. INTERFACE.md says the service "ends the stream".
- **Fix:** after the first record a failure ends the stream with no final record (a fail-open for the hook).
- **Test:** `TestAnalyzerStreamFailureAfterFirstRecordEndsTheStream`.

### P1. The BeatGridX "no grid" fallback decodes a long track whole, only to fail
- **Where:** `pkg/webui/jobs.go` `analyzeFileFormats`, the DSP fallback.
- **Why:** when BeatGridX finds no grid, or its model is unavailable, the fallback runs the whole-track DSP analyzer:
  a second decode that keeps all PCM in memory. Past `analyzer.MaxDecodedSamples` (about 12.7 min at 44.1 kHz) it
  fills about 128 MB, plus the copy while the buffer grows, then errors, and the neutral grid is used anyway.
  On a deck that is a memory spike beside Engine and a second full decode of a long mix.
- **Fix:** the stream pass already knows `TotalSamples`; beyond the DSP limit the fallback goes straight to the
  neutral grid. Tracks within the limit behave as before.
- **Test:** `TestBeatGridXNoGridFallbackSkipsTheWholeTrackDecodeBeyondItsLimit`.

### P2. The deadline is a third too short for 128 kbit/s files
- **Where:** `pkg/webui/analyzer_service.go:76-95` `estimateAnalyzerDuration`.
- **Why:** the length guess used 192 kbit/s for lossy files and 640 kbit/s for FLAC/ALAC, though the comment says it
  must err long. A one-hour 128 kbit/s mix was taken for 40 minutes: deadline 260 s instead of 380 s, so a slow
  analysis answers 408 and stock Engine starts over (a load slower than Engine alone).
- **Fix:** 128 kbit/s for lossy, 320 kbit/s for FLAC/ALAC, uncompressed unchanged.
- **Test:** `TestAnalyzerDurationEstimateCoversLowBitrates`.

### P3. Waveform entries around each 2:1 coarsening are half full and one and a half full
- **Where:** `pkg/analyzer/stream_analyze.go` `flushBin`.
- **Why:** past the entry cap (about 21 minutes, not 80 as the comment said) the entries are halved. The bin in
  progress was stored as a whole new entry while it held only half of one, and the next entry took 1.5 entries of
  audio: one dip and one bump in the high-resolution waveform per halving.
- **Fix:** the bin in progress keeps collecting until the new entry ends. Comment corrected.
- **Test:** `TestStreamWaveformCoarseningKeepsEntriesEvenlyFilled`.

## Reported, not changed

These change behaviour the deck depends on, or need a decision, so they are left for the maintainer.

### P2. Wrong track: the track_id path check is skipped for most stored paths
- **Where:** `pkg/webui/analyzer_service.go:565`.
- **Why:** with `track_id`, the file is checked against the row's `path` only when it starts with `../`. An empty
  path, a volume-root path (the rekordbox code also accepts `rel` without `../`) or an absolute path is never
  compared, so a request that pairs a track id with another file passes the row guard and returns that file's
  analysis for the track.
- **Fix:** compare whenever `path` is a file path: `Join(lib, path)` and, for a path without `../`,
  `Join(Dir(lib), path)`; refuse with 422 when neither resolves to the file. Check first how streaming rows store
  `path` (a URL must not turn every streaming load into a fallback).

### P2. A second deck's load waits for the first deck's analysis, then falls back
- **Where:** `pkg/webui/analyzer_service.go:330` and `takeAnalyzerSlot` (`:440`).
- **Why:** the deadline starts before the wait for the one slot. A load that finds the slot busy (two decks loading,
  or a long mix on the other deck) waits up to its whole deadline (20 s plus 10% of its length), then gets 503, and
  only then does stock Engine start. That load is slower than Engine alone by the whole wait.
- **Fix:** for `engine-load`, wait for a busy slot only a short, fixed time (for example 1 s), then answer 503 so
  stock analyzes it at once; or measure the deadline from when the slot is taken.

### P2. Folder and playlist Analyze run beside a deck load on the same core
- **Where:** `pkg/webui/library_analysis.go:282` uses its own `libraryAnalysis.sem`, separate from the socket's slot.
- **Why:** both run under the guard on CPU3 at SCHED_IDLE, so a load during a folder Analyze gets about half the core.
- **Fix:** have the library job pause between tracks (or in its throttle tick) while the socket slot is held.

### P2. An invented 120 BPM grid is sent to the deck
- **Where:** `pkg/webui/jobs.go:2090`.
- **Why:** when neither BeatGridX nor the DSP analyzer finds a grid, the service answers 200 with a neutral 120 BPM
  grid. Engine stores it as analyzed and the service refuses analyzed rows afterwards, so Engine never analyzes the
  track itself.
- **Fix:** for the single-track service, return an error (fail-open to stock) instead of the neutral grid; keep the
  neutral grid for imports if wanted.

### P3. Progressive overview scale changes when the header length is short
- **Where:** `pkg/analyzer/overview_model.go:348`.
- **Why:** when the stream runs past `TotalFramesHint` (VBR estimate, damaged header), `total` grows mid-stream, so
  bins published before and after use different widths. The final record replaces them; only the progress view is off.
- **Fix:** stop publishing progress once `o.total` passes the hint, and let the final record carry the rest.

### P3. Path lookup without track_id is exact and case-sensitive
- **Where:** `pkg/webui/analyzer_service.go:551`.
- **Why:** a missed lookup (other letter case or Unicode form on exFAT) is read as "new track", so the analyzed,
  locked and edited checks are skipped. The hook only asks for loads Engine wants analyzed, so the risk is low.
- **Fix:** match `path` case-insensitively (`COLLATE NOCASE`), or refuse when no row matches and `track_id` was known.

### P3 (by design). The service runs at background priority
- `resourceguard.DefaultConfig()` (CPU3, SCHED_IDLE, nice 19, 80% duty) is what INTERFACE.md asks for. On a busy deck
  this can make BeatGridX slower than Engine's own analysis. Worth measuring on a real deck before 5.4.0.3.

### Out of the listed scope, noted
- `pkg/beatgrid/stream.go:118`: with a legacy EBGW model override, `ebgwMel` grows with the whole track (no cap).

## Not checked
- Anything on a player: firmware images, armhf builds, the hook (C code is out of scope), real Engine databases.
  None of the fixes was tried on a deck.
- How the hook reacts to a stream that ends without its final record was taken from INTERFACE.md, not run.
- Peak memory was reasoned from the code, not measured.
- Test runs here (Go 1.26, amd64, `-race`): `pkg/analyzer` and `pkg/resourceguard` pass; the analysis tests in
  `pkg/webui` pass. The full `pkg/webui` run on the unchanged snapshot already had two failures outside this scope,
  both from this sandbox's network: `TestProlinkDiag` and `TestTidalGatewayLoginAndHint`.
