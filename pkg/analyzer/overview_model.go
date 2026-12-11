package analyzer

import (
	"bytes"
	"encoding/binary"
	"math"
)

// Engine's overview model.
//
// A track's overviewWaveFormData holds 1024 bins of three bytes (low, mid, high). The deck draws them as the
// small waveform in the progress bar, so a library row written by BeatGridX must hold the bytes Engine itself
// would have written, or the strip looks different (the proof video showed tall white high-band peaks).
//
// The model follows Engine 5.4.0's overview analysis. It uses three rate-correct Butterworth bands, smoothed
// energy for the low and mid bands, 1024 bins cut by sample position, and per-band maxima in the trailer.
// It was compared with Engine's own analysis of real and synthetic tracks. What the comparison found, each point against the real
// blobs:
//   - the input is the mono mix (L+R)/2, and Engine's three bands are NOT one crossover: the low band is a
//     low-pass near 200 Hz, the mid band a band-pass from ~150 Hz to ~2 kHz, the high band a high-pass near
//     2.5 kHz (all 2nd-order Butterworth). A crossover with a common corner (200/2500 Hz, 4th order) fits much
//     worse, and a band edge anywhere between 150 and 300 Hz hardly changes the error;
//   - a bin's byte is a level, not a peak and not a normalised value: the RMS of the smoothed band power for
//     low and mid, the mean absolute value for high, times a fixed scale per band, clamped to 255. Engine's
//     scale varies by less than a few percent between tracks, so nothing is normalised per track;
//   - the low and mid levels are smoothed with a time constant (one pole on the band power, about 27 ms for
//     low and 23 ms for mid; the high band is not smoothed). Without it a kick or a hat shows up as a tall
//     spike that Engine's strip does not have, and the bins lag the audio by 20..30 ms;
//   - bin i covers samples [i*N/1024, (i+1)*N/1024) and the 3-byte trailer is the largest byte per band;
//   - the three band peaks in trackData are the largest band RMS over a ~14.5 ms window (peak/RMS ratio 1.00
//     +- 0.05 across the 13 tracks), not the largest sample.
//
// The model does not reproduce Engine's bytes exactly. An exact match needs Engine's own algorithm, which is not known.
const (
	overviewLowHz     = 200.0
	overviewMidLowHz  = 150.0
	overviewMidHighHz = 2000.0
	overviewHighHz    = 2500.0
	// Time constants of the band-power smoothing, in seconds (low, mid; the high band has none).
	overviewTauLow = 0.0272
	overviewTauMid = 0.0227
	// overviewCellSeconds keeps the energy cell about 64 samples at 44.1 kHz. The duration is constant, so the
	// sample count changes with the input rate while the filters and smoothing time constants stay in seconds.
	overviewCellSeconds = 64.0 / 44100
	// bandPeakWindowSeconds is the window over which the band RMS gives trackData's band peak.
	bandPeakWindowSeconds = 0.0145
	// maxOverviewCells bounds the energy cells kept per track (about 12 minutes at 44.1 kHz); past it
	// neighbouring cells merge, which only coarsens where inside a bin the energy is placed.
	maxOverviewCells = 1 << 19
)

// overviewBandScale is the byte value of a band at full-scale level, per band.
var overviewBandScale = [3]float64{480, 491, 459}

func (f *biquadFast) tick(x float64) float64 {
	y := f.b0*x + f.z1
	f.z1 = f.b1*x - f.a1*y + f.z2
	f.z2 = f.b2*x - f.a2*y
	return y
}

// overviewCell is the energy of the three bands (and the absolute sum of the high band) over n samples.
type overviewCell struct {
	sq  [3]float64
	abs float64
	n   float64
}

// overviewAcc runs the three overview bands over a mono signal, a chunk at a time, and keeps the energy of
// each ~1.5 ms cell so that the 1024 bins, whose length is known only at the end, can be cut from it.
type overviewAcc struct {
	sr                    float64
	low, midHP, midLP, hi biquadFast
	cellLen, winCells     int
	cur                   overviewCell // the cell being filled
	win                   overviewCell // the peak window being filled
	winN, grpN, grpWant   int
	grp                   overviewCell
	cells                 []overviewCell
	peakRMS               [3]float64
	total                 int64
	progressBins          int
	progressMax           [3]byte
	progressCellIndex     int
	progressStart         float64
	progressPrev          [2]float64
	progressSums          [OverviewEntries][3]float64
	progressEpoch         uint64
	progressSeenEpoch     uint64
}

func newOverviewAcc(sampleRate float64) *overviewAcc {
	return newOverviewAccHint(sampleRate, 0)
}

func newOverviewAccHint(sampleRate float64, totalHint int64) *overviewAcc {
	cell := max(8, int(math.Round(overviewCellSeconds*sampleRate)))
	capacity := 4096
	if totalHint > 0 {
		capacity = int((totalHint + int64(cell) - 1) / int64(cell))
		if capacity > maxOverviewCells {
			capacity = maxOverviewCells
		}
	}
	return &overviewAcc{
		sr:       sampleRate,
		low:      makeLowpassFast(sampleRate, overviewLowHz, butterworthQ),
		midHP:    makeHighpassFast(sampleRate, overviewMidLowHz, butterworthQ),
		midLP:    makeLowpassFast(sampleRate, overviewMidHighHz, butterworthQ),
		hi:       makeHighpassFast(sampleRate, overviewHighHz, butterworthQ),
		cellLen:  cell,
		winCells: max(1, int(math.Round(bandPeakWindowSeconds*sampleRate/float64(cell)))),
		grpWant:  1,
		cells:    make([]overviewCell, 0, capacity),
	}
}

// process feeds the next mono samples.
func (o *overviewAcc) process(chunk []float32) {
	for _, v := range chunk {
		x := float64(v)
		l := o.low.tick(x)
		m := o.midLP.tick(o.midHP.tick(x))
		h := o.hi.tick(x)
		o.cur.sq[0] += l * l
		o.cur.sq[1] += m * m
		o.cur.sq[2] += h * h
		o.cur.abs += math.Abs(h)
		o.cur.n++
		if int(o.cur.n) >= o.cellLen {
			o.closeCell()
		}
	}
	o.total += int64(len(chunk))
}

func (o *overviewAcc) closeCell() {
	c := o.cur
	if c.n == 0 {
		return
	}
	o.cur = overviewCell{}
	// peak window: a run of winCells cells
	for b := 0; b < 3; b++ {
		o.win.sq[b] += c.sq[b]
	}
	o.win.n += c.n
	o.winN++
	if o.winN >= o.winCells {
		o.closeWindow()
	}
	// cell list (merged when the track is long)
	for b := 0; b < 3; b++ {
		o.grp.sq[b] += c.sq[b]
	}
	o.grp.abs += c.abs
	o.grp.n += c.n
	o.grpN++
	if o.grpN >= o.grpWant {
		o.pushCell()
	}
}

func (o *overviewAcc) closeWindow() {
	if o.win.n >= float64(o.winCells*o.cellLen)/2 { // a short tail would overstate its own RMS
		for b := 0; b < 3; b++ {
			o.peakRMS[b] = math.Max(o.peakRMS[b], math.Sqrt(o.win.sq[b]/o.win.n))
		}
	}
	o.win = overviewCell{}
	o.winN = 0
}

func (o *overviewAcc) pushCell() {
	o.cells = append(o.cells, o.grp)
	o.grp = overviewCell{}
	o.grpN = 0
	if len(o.cells) > maxOverviewCells {
		half := len(o.cells) / 2
		for i := 0; i < half; i++ {
			a, b := o.cells[2*i], o.cells[2*i+1]
			for c := 0; c < 3; c++ {
				a.sq[c] += b.sq[c]
			}
			a.abs += b.abs
			a.n += b.n
			o.cells[i] = a
		}
		o.cells = o.cells[:half]
		o.grpWant *= 2
		o.progressEpoch++
	}
}

// finish closes the tail and returns the 1024 overview bytes (low, mid, high per bin) and the three band
// peaks for trackData (0..1). It returns ok=false when the signal is shorter than OverviewEntries samples,
// where a bin would hold less than one sample and the caller keeps its own nearest-point rule.
func (o *overviewAcc) finish() (bins [OverviewEntries][3]uint8, peaks [3]float64, ok bool) {
	lv, peaks, ok := o.binLevels()
	if !ok {
		return bins, peaks, false
	}
	for i := range lv {
		for b := 0; b < 3; b++ {
			bins[i][b] = overviewByte(lv[i][b], b)
		}
	}
	return bins, peaks, true
}

// binLevels is finish before the bytes: the level of each band in each bin, in sample units (1.0 = full scale).
func (o *overviewAcc) binLevels() (lv [OverviewEntries][3]float64, peaks [3]float64, ok bool) {
	if o.cur.n > 0 {
		o.closeCell()
	}
	if o.win.n > 0 {
		o.closeWindow()
	}
	if o.grp.n > 0 {
		o.pushCell()
	}
	if o.total < OverviewEntries {
		return lv, peaks, false
	}
	for b := 0; b < 3; b++ {
		peaks[b] = math.Min(1, o.peakRMS[b])
		if math.IsNaN(peaks[b]) || peaks[b] < 0 {
			peaks[b] = 0
		}
	}
	// Per-cell level of each band: mean power (smoothed for low and mid) and mean absolute value (high).
	taus := [2]float64{overviewTauLow * o.sr, overviewTauMid * o.sr}
	var prev [2]float64
	var sums [OverviewEntries][3]float64
	total := float64(o.total)
	start := 0.0
	for _, c := range o.cells {
		var level [3]float64
		if c.n == 0 {
			start += c.n
			continue
		}
		for b := 0; b < 2; b++ {
			a := math.Exp(-c.n / taus[b])
			prev[b] = a*prev[b] + (1-a)*c.sq[b]/c.n
			level[b] = prev[b]
		}
		level[2] = c.abs / c.n
		cellStart, cellEnd := start, start+c.n
		for cellStart < cellEnd {
			bin := int(cellStart * OverviewEntries / total)
			if bin >= OverviewEntries {
				bin = OverviewEntries - 1
			}
			binEnd := float64(bin+1) * total / OverviewEntries
			weight := math.Min(cellEnd, binEnd) - cellStart
			for b := 0; b < 3; b++ {
				sums[bin][b] += level[b] * weight
			}
			cellStart += weight
		}
		start = cellEnd
	}
	span := total / OverviewEntries
	for i := range lv {
		lv[i][0] = math.Sqrt(sums[i][0] / span)
		lv[i][1] = math.Sqrt(sums[i][1] / span)
		lv[i][2] = sums[i][2] / span
	}
	return lv, peaks, true
}

func overviewByte(level float64, band int) uint8 {
	v := math.Round(level * overviewBandScale[band])
	switch {
	case math.IsNaN(v) || v <= 0:
		return 0
	case v >= 255:
		return 255
	}
	return uint8(v)
}

// apply writes the model's bins into res.Overview (value and opacity both hold the byte, as the deck has one
// value per band) and the three band peaks into res.BandPeaks. It reports false for a signal too short to
// have a sample in every bin, which keeps the caller's own overview.
func (o *overviewAcc) apply(res *Result) bool {
	bins, peaks, ok := o.finish()
	if !ok {
		return false
	}
	res.Overview = make([]WavePoint, OverviewEntries)
	for i, b := range bins {
		res.Overview[i] = WavePoint{
			LowValue: b[0], LowOpacity: b[0],
			MidValue: b[1], MidOpacity: b[1],
			HighValue: b[2], HighOpacity: b[2],
		}
	}
	res.OverviewSamplesPerEntry = float64(o.total) / OverviewEntries
	res.BandPeaks = peaks
	return true
}

// progress returns the next native overview block once at least one new bin is
// available. The accumulator is copied before finishing so calling this while
// decoding never changes the final result. totalHint is the decoder's complete
// sample count; the block contains only the prefix that has been decoded.
func (o *overviewAcc) progress(totalHint int64) ([]byte, bool) {
	if totalHint <= 0 || o.total <= 0 {
		return nil, false
	}
	if totalHint < o.total {
		totalHint = o.total
	}
	available := int((o.total * OverviewEntries) / totalHint)
	if available > OverviewEntries {
		available = OverviewEntries
	}
	if o.progressSeenEpoch != o.progressEpoch {
		o.progressCellIndex = 0
		o.progressStart = 0
		o.progressPrev = [2]float64{}
		o.progressSums = [OverviewEntries][3]float64{}
		o.progressBins = 0
		o.progressMax = [3]byte{}
		o.progressSeenEpoch = o.progressEpoch
	}
	clone := *o
	// Finalize only the pending tail in a shallow snapshot. Completed cells stay
	// shared, so a progress update never copies the whole track.
	clone.cells = o.cells
	if clone.cur.n > 0 {
		clone.closeCell()
	}
	if clone.grp.n > 0 {
		clone.pushCell()
	}
	prev := o.progressPrev
	start := o.progressStart
	sums := o.progressSums
	for _, c := range clone.cells[o.progressCellIndex:] {
		if c.n == 0 {
			continue
		}
		var level [3]float64
		for b := 0; b < 2; b++ {
			a := math.Exp(-c.n / [2]float64{overviewTauLow * o.sr, overviewTauMid * o.sr}[b])
			prev[b] = a*prev[b] + (1-a)*c.sq[b]/c.n
			level[b] = prev[b]
		}
		level[2] = c.abs / c.n
		cellStart, cellEnd := start, start+c.n
		for cellStart < cellEnd {
			bin := int(cellStart * OverviewEntries / float64(totalHint))
			if bin >= OverviewEntries {
				bin = OverviewEntries - 1
			}
			binEnd := float64(bin+1) * float64(totalHint) / OverviewEntries
			weight := math.Min(cellEnd, binEnd) - cellStart
			if weight <= 0 {
				break
			}
			for b := 0; b < 3; b++ {
				sums[bin][b] += level[b] * weight
			}
			cellStart += weight
		}
		start = cellEnd
	}
	o.progressCellIndex = len(clone.cells)
	o.progressStart = start
	o.progressPrev = prev
	o.progressSums = sums
	if available <= o.progressBins {
		return nil, false
	}
	maxima := o.progressMax
	span := float64(totalHint) / OverviewEntries
	var bins [OverviewEntries][3]uint8
	for i := o.progressBins; i < available; i++ {
		bins[i][0] = overviewByte(math.Sqrt(sums[i][0]/span), 0)
		bins[i][1] = overviewByte(math.Sqrt(sums[i][1]/span), 1)
		bins[i][2] = overviewByte(sums[i][2]/span, 2)
	}
	for i := o.progressBins; i < available; i++ {
		maxima[0] = max(maxima[0], bins[i][0])
		maxima[1] = max(maxima[1], bins[i][1])
		maxima[2] = max(maxima[2], bins[i][2])
	}
	count := available - o.progressBins
	var out bytes.Buffer
	binary.Write(&out, binary.BigEndian, uint64(count))
	binary.Write(&out, binary.BigEndian, uint64(OverviewEntries))
	binary.Write(&out, binary.BigEndian, float64(totalHint)/OverviewEntries)
	for i := o.progressBins; i < available; i++ {
		out.Write(bins[i][:])
	}
	out.Write(maxima[:])
	o.progressBins = available
	o.progressMax = maxima
	return out.Bytes(), true
}
