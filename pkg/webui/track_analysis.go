package webui

import (
	"errors"
	"fmt"
	"math"

	"github.com/Cd1s/EngineX-OS/pkg/analyzer"
	"github.com/Cd1s/EngineX-OS/pkg/resourceguard"
)

// NativeTrackAnalysis is one track analyzed with the selected analyzer (BeatGridX or Engine
// mode, see Jobs.beatGridXSelected), returned as the blobs Engine itself stores: the qCompress'ed
// trackData (68 bytes uncompressed), overviewWaveFormData and beatData of Engine's Database2
// PerformanceData row, plus the scalar columns of the Track row. The key, the RGB/overview
// waveform and the band peaks always come from pkg/analyzer; only the grid and BPM depend on the
// analyzer, so the deck's display keeps Engine's official look.
type NativeTrackAnalysis struct {
	Analyzer     string  `json:"analyzer"` // "beatgridx" or "engine": the analyzer that was asked for
	BPM          float64 `json:"bpm"`
	FirstBeat    float64 `json:"firstBeat"` // seconds
	KeyID        int     `json:"key"`       // Engine's key id (Track.key)
	Duration     float64 `json:"duration"`  // seconds
	SampleRate   int     `json:"sampleRate"`
	TotalSamples int64   `json:"totalSamples"`
	TrackData    []byte  `json:"trackData"`
	Overview     []byte  `json:"overviewWaveFormData"`
	BeatData     []byte  `json:"beatData"`
}

// AnalyzeTrackNative analyzes the one file at path in a single decode pass. It never touches an
// Engine database: the caller (the first-load takeover, or any other consumer) decides whether
// the row may be written, so a track that already has an analysis is never analyzed here.
// t is the resourceguard throttle (nil for none); background priority is the caller's choice.
func (j *Jobs) AnalyzeTrackNative(path string, t *resourceguard.Throttle) (*NativeTrackAnalysis, error) {
	return j.analyzeTrackNative(path, t, j.beatGridXSelected())
}

func (j *Jobs) analyzeTrackNative(path string, t *resourceguard.Throttle, useBGX bool) (*NativeTrackAnalysis, error) {
	meta, res, err := j.analyzeFile(path, t, useBGX)
	if err != nil {
		return nil, err
	}
	if err := checkNativeResult(res); err != nil {
		return nil, err
	}
	track, overview, beats, err := analyzer.PerformanceBlobs(res)
	if err != nil {
		return nil, err
	}
	rate := res.SampleRate
	if rate == 0 {
		rate = meta.SampleRate
	}
	return &NativeTrackAnalysis{
		Analyzer: analyzerName(useBGX), BPM: res.BPM, FirstBeat: res.FirstBeat, KeyID: int(res.Key.EngineID),
		Duration: res.Duration, SampleRate: rate, TotalSamples: res.TotalSamples,
		TrackData: track, Overview: overview, BeatData: beats,
	}, nil
}

// checkNativeResult applies the same bounds Library.Import enforces before it writes a row.
func checkNativeResult(r *analyzer.Result) error {
	if r == nil {
		return errors.New("analysis returned no result")
	}
	if r.SampleRate < 8000 || r.SampleRate > 384000 || r.TotalSamples <= 0 ||
		r.Duration <= 0 || math.IsNaN(r.Duration) || math.IsInf(r.Duration, 0) ||
		r.BPM <= 0 || math.IsNaN(r.BPM) || math.IsInf(r.BPM, 0) ||
		r.OverviewSamplesPerEntry <= 0 || math.IsNaN(r.OverviewSamplesPerEntry) || math.IsInf(r.OverviewSamplesPerEntry, 0) ||
		len(r.Overview) != analyzer.OverviewEntries || len(r.Beatgrid) < 2 {
		return fmt.Errorf("incomplete analysis")
	}
	return nil
}
