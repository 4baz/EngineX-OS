package dbhealer

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"math"
)

// Until 5.4.0.4 the player's Analyze Playlist and Analyze Folder wrote the grid of EngineX's own DSP analyzer
// (pkg/analyzer) and the analyzed flag, also with Engine as the chosen analyzer. Engine never analyzes such a track
// again, so a wrong grid stayed for good. The mount pass gives those tracks back: the row returns to "not
// analyzed" and Engine analyzes it at its next load.
//
// ownDSPAnalysis recognizes the three blobs of that writer, and nothing else:
//   - all three were compressed by Go (goDeflated), where Engine and Engine Desktop use zlib;
//   - beatData ends one byte after the second grid, where Engine writes nine, and its padding is zero;
//   - the grid is the one buildBeatgrid makes from the BPM: two markers, the first at beat -4 with beat 0 inside the
//     first beat period. BeatGridX starts a grid whose beat 0 lies after the start of the track at beat -5 or lower.
const ownBeatLen = 17 + 2*(8+2*24) + 1

func ownDSPAnalysis(track, overview, beats []byte, bpm float64) bool {
	if !finite(bpm) || bpm <= 0 {
		return false
	}
	raw, err := DecodeQCompress(beats)
	if err != nil || len(raw) != ownBeatLen || raw[16] != 1 || raw[ownBeatLen-1] != 0 || !bytes.Equal(raw[17:73], raw[73:129]) {
		return false
	}
	rate, total := beFloat(raw[:8]), beFloat(raw[8:16])
	le32 := func(o int) uint32 { return binary.LittleEndian.Uint32(raw[o:]) }
	le64 := func(o int) int64 { return int64(binary.LittleEndian.Uint64(raw[o:])) }
	if binary.BigEndian.Uint64(raw[17:]) != 2 || le64(33) != -4 || le32(45) != 0 || le32(65) != 0 || le32(69) != 0 {
		return false
	}
	first, last, beat := leFloat(raw[25:33]), leFloat(raw[49:57]), le64(57)
	spb := 60 * rate / bpm
	zero := first + 4*spb // beat 0
	if !(finite(first) && finite(last) && finite(spb) && int64(int32(le32(41))) == beat+4 &&
		zero > 1e-3 && zero < spb-1e-3 &&
		math.Abs(last-zero-float64(beat)*spb) < 1e-2 &&
		math.Abs(float64(beat)-(math.Ceil((total-zero)/spb)+1)) <= 1) {
		return false
	}
	rawTrack, err := DecodeQCompress(track)
	if err != nil || len(rawTrack) != 68 {
		return false
	}
	rawOverview, err := DecodeQCompress(overview)
	return err == nil && validOverview(rawOverview) && goDeflated(beats) && goDeflated(track) && goDeflated(overview)
}

// goDeflated reports whether Go's compress/zlib made a qCompress blob of a few kilobytes: the first block does not
// carry the final bit. zlib writes so little data as one block, and that one is final. Go never marks a block with
// data final: it closes every stream with an empty one (stored up to Go 1.26, fixed Huffman since; both occur).
func goDeflated(b []byte) bool {
	return len(b) > 6 && b[6]&1 == 0
}

// padsUsed reports whether the DJ set a Hot Cue or moved the main cue; an unreadable blob counts as used.
func padsUsed(blob []byte) bool {
	if len(blob) == 0 {
		return false
	}
	raw, err := DecodeQCompress(blob)
	if err != nil || len(raw) < 8 {
		return true
	}
	o := 8
	for i := uint64(0); i < binary.BigEndian.Uint64(raw[:8]); i++ {
		if o >= len(raw) || o+1+int(raw[o])+12 > len(raw) {
			return true
		}
		o += 1 + int(raw[o])
		if beFloat(raw[o:o+8]) != -1 {
			return true
		}
		o += 12
	}
	return len(raw) != o+17 || raw[o+8] != 0 // the adjusted main cue
}

// loopsUsed reports whether a saved loop is set; an unreadable blob counts as used.
func loopsUsed(blob []byte) bool {
	if len(blob) == 0 {
		return false
	}
	if len(blob) < 8 {
		return true
	}
	o := 8
	for i := 0; i < int(blob[0]); i++ {
		if o >= len(blob) || o+1+int(blob[o])+22 > len(blob) {
			return true
		}
		o += 1 + int(blob[o])
		if blob[o+16] != 0 || blob[o+17] != 0 {
			return true
		}
		o += 22
	}
	return o != len(blob)
}

// giveBackOwnAnalysis returns one track to "not analyzed" (Engine's own reset: isAnalyzed=0, bpmAnalyzed=NULL, no
// blobs) when its analysis is ours and the DJ has not worked on it. Rekordbox tracks, locked grids, cues, loops and
// EngineX's downloads, whose importer names the quality in the comment, are left alone. The key goes too when it is
// the one we wrote.
func giveBackOwnAnalysis(ctx context.Context, tx *sql.Tx, id int64, track, overview, beats, cues, loops []byte) (bool, error) {
	if len(beats) < 4 || binary.BigEndian.Uint32(beats) != ownBeatLen || padsUsed(cues) || loopsUsed(loops) {
		return false, nil
	}
	var bpm sql.NullFloat64
	err := tx.QueryRowContext(ctx, `SELECT t.bpmAnalyzed FROM Track t JOIN PerformanceData p ON p.trackId=t.id
 WHERE t.id=? AND t.isAnalyzed=1 AND COALESCE(t.pdbImportKey,0)<=0 AND COALESCE(t.isBeatGridLocked,0)=0
   AND p.thirdPartySourceId IS NULL AND COALESCE(p.activeOnLoadLoops,0)=0
   AND NOT (COALESCE(t.comment,'') LIKE '[FLAC] %-bit/% Hz' OR COALESCE(t.comment,'') LIKE '% MP3 % Hz; FLAC unavailable' OR COALESCE(t.comment,'') LIKE '% OGG % Hz')`, id).Scan(&bpm)
	if err != nil || !ownDSPAnalysis(track, overview, beats, bpm.Float64) {
		if err == sql.ErrNoRows {
			err = nil
		}
		return false, err
	}
	raw, _ := DecodeQCompress(track)
	key := int64(int32(binary.BigEndian.Uint32(raw[16:20])))
	if _, err := tx.ExecContext(ctx, `UPDATE Track SET isAnalyzed=0,bpmAnalyzed=NULL,bpm=NULL,key=CASE WHEN key=? THEN NULL ELSE key END WHERE id=?`, key, id); err != nil {
		return false, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE PerformanceData SET trackData=NULL,overviewWaveFormData=NULL,beatData=NULL WHERE trackId=?`, id)
	return err == nil, err
}
