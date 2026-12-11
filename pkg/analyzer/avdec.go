package analyzer

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// FindAVDecBinary locates the enginex-avdec (or compatible bgx-avdec) helper binary.
// Returns "" if no helper is installed on this host.
func FindAVDecBinary() string {
	for _, envName := range []string{"ENGINEX_AVDEC", "BGX_AVDEC"} {
		if env := os.Getenv(envName); env != "" {
			if st, err := os.Stat(env); err == nil && !st.IsDir() {
				return env
			}
		}
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		for _, name := range []string{"enginex-avdec", "bgx-avdec"} {
			cand := filepath.Join(dir, name)
			if st, err := os.Stat(cand); err == nil && !st.IsDir() {
				return cand
			}
		}
	}
	for _, cand := range []string{
		"/usr/local/lib/enginex/enginex-avdec",
		"/data/enginex/bin/enginex-avdec",
		"/usr/local/bin/enginex-avdec",
		"/usr/local/bin/bgx-avdec",
		"/data/enginex/bin/bgx-avdec",
	} {
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand
		}
	}
	for _, name := range []string{"enginex-avdec", "bgx-avdec"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

// RawF32Stream reads little-endian float32 mono PCM from an io.Reader.
type RawF32Stream struct {
	meta   StreamMeta
	r      *bufio.Reader
	closer io.Closer
	ticker Ticker
	rawBuf []byte
}

func newRawF32Stream(r io.Reader, meta StreamMeta, closer io.Closer, ticker Ticker) *RawF32Stream {
	return &RawF32Stream{
		meta:   meta,
		r:      bufio.NewReaderSize(r, 64*1024),
		closer: closer,
		ticker: ticker,
	}
}

func (s *RawF32Stream) Meta() StreamMeta { return s.meta }
func (s *RawF32Stream) SampleRate() int  { return s.meta.SampleRate }

func (s *RawF32Stream) ReadMono(dst []float32) (int, error) {
	if s.ticker != nil {
		if err := s.ticker.Tick(); err != nil {
			return 0, err
		}
	}
	need := len(dst) * 4
	if cap(s.rawBuf) < need {
		s.rawBuf = make([]byte, need)
	}
	raw := s.rawBuf[:need]
	nRead, err := io.ReadFull(s.r, raw)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return 0, err
	}
	frames := nRead / 4
	for i := 0; i < frames; i++ {
		v := math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4 : i*4+4]))
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			v = 0
		}
		dst[i] = v
	}
	if frames == 0 {
		return 0, io.EOF
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return frames, io.EOF
	}
	return frames, nil
}

func (s *RawF32Stream) Close() error {
	if s.closer != nil {
		err := s.closer.Close()
		s.closer = nil
		return err
	}
	return nil
}

type cappedBuffer struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	c.mu.Lock()
	if rem := c.max - len(c.buf); rem > 0 {
		if len(p) > rem {
			c.buf = append(c.buf, p[:rem]...)
		} else {
			c.buf = append(c.buf, p...)
		}
	}
	c.mu.Unlock()
	return len(p), nil
}

func (c *cappedBuffer) String() string {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	s := strings.TrimSpace(string(c.buf))
	c.mu.Unlock()
	return s
}

// AVDecStream streams decoded mono float32 PCM from an external helper subprocess
// (enginex-avdec or ffmpeg). On EOF, ReadMono reaps the subprocess and surfaces any
// non-zero exit status (with captured stderr) so callers never accept truncated PCM.
// Close terminates and reaps the child safely and is idempotent.
type AVDecStream struct {
	*RawF32Stream
	cmd       *exec.Cmd
	stdout    io.ReadCloser
	stderr    *cappedBuffer
	name      string
	eof       bool
	waited    bool
	waitErr   error
	ticker    Ticker
	watchStop chan struct{}
	watchDone chan struct{}
	watchOnce sync.Once
	watchMu   sync.Mutex
	watchErr  error
	process   *os.Process
}

func (a *AVDecStream) startWatch() {
	if a.ticker == nil {
		return
	}
	a.watchStop = make(chan struct{})
	a.watchDone = make(chan struct{})
	go func() {
		defer close(a.watchDone)
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-a.watchStop:
				return
			case <-t.C:
				if err := a.ticker.Tick(); err != nil {
					a.watchMu.Lock()
					a.watchErr = err
					process := a.process
					a.watchMu.Unlock()
					if process != nil {
						_ = process.Kill()
					}
					return
				}
			}
		}
	}()
}

func (a *AVDecStream) stopWatch() {
	a.watchOnce.Do(func() {
		if a.watchStop != nil {
			close(a.watchStop)
			<-a.watchDone
		}
	})
}

func (a *AVDecStream) interrupted() error {
	a.watchMu.Lock()
	err := a.watchErr
	a.watchMu.Unlock()
	return err
}

func (a *AVDecStream) waitEOF() error {
	if a.waited {
		return a.waitErr
	}
	a.waited = true
	a.stopWatch()
	cmd := a.cmd
	a.cmd = nil
	a.stdout = nil
	if cmd == nil {
		return nil
	}
	if err := cmd.Wait(); err != nil {
		label := a.name
		if label == "" {
			label = "avdec"
		}
		if msg := a.stderr.String(); msg != "" {
			a.waitErr = fmt.Errorf("analyzer: %s failed: %w: %s", label, err, msg)
		} else {
			a.waitErr = fmt.Errorf("analyzer: %s failed: %w", label, err)
		}
	}
	return a.waitErr
}

func (a *AVDecStream) ReadMono(dst []float32) (int, error) {
	if err := a.interrupted(); err != nil {
		return 0, err
	}
	if a.eof {
		if a.waitErr != nil {
			return 0, a.waitErr
		}
		return 0, io.EOF
	}
	n, err := a.RawF32Stream.ReadMono(dst)
	if werr := a.interrupted(); werr != nil {
		return 0, werr
	}
	if errors.Is(err, io.EOF) {
		a.eof = true
		if werr := a.waitEOF(); werr != nil {
			return 0, werr
		}
	}
	return n, err
}

func (a *AVDecStream) Close() error {
	if a.waited {
		return a.waitErr
	}
	if a.cmd == nil {
		a.waited = true
		return nil
	}
	if a.eof {
		return a.waitEOF()
	}
	a.waited = true
	a.stopWatch()
	cmd := a.cmd
	a.cmd = nil
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	if a.stdout != nil {
		_ = a.stdout.Close()
		a.stdout = nil
	}
	_ = cmd.Wait()
	return nil
}

func normalizeCodecFormat(path, codec string) string {
	c := strings.ToLower(strings.TrimSpace(codec))
	switch {
	case c == "flac":
		return "flac"
	case c == "mp3":
		return "mp3"
	case c == "aac":
		return "aac"
	case c == "alac":
		return "alac"
	case c == "vorbis" || c == "opus":
		return "ogg"
	case strings.HasPrefix(c, "pcm_"):
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
		if ext == "aif" || ext == "aiff" || ext == "aifc" {
			return "aiff"
		}
		return "wav"
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	if ext != "" {
		return ext
	}
	if c != "" {
		return c
	}
	return "unknown"
}

// OpenAVDecFramed launches enginex-avdec in --framed mode (0 = native sample rate),
// reading the 32-byte EXAD stream metadata header before streaming mono float32 PCM.
func OpenAVDecFramed(path string, targetSR int, ticker Ticker) (*AVDecStream, error) {
	bin := FindAVDecBinary()
	if bin == "" {
		return nil, errors.New("analyzer: enginex-avdec binary not found")
	}
	cmd := exec.Command(bin, "--framed", path, strconv.Itoa(targetSR))
	stderrBuf := &cappedBuffer{max: 2048}
	cmd.Stderr = stderrBuf
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("analyzer: avdec pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("analyzer: avdec start: %w", err)
	}
	a := &AVDecStream{
		RawF32Stream: newRawF32Stream(stdout, StreamMeta{}, nil, ticker),
		cmd:          cmd,
		stdout:       stdout,
		stderr:       stderrBuf,
		name:         "avdec",
		ticker:       ticker,
		process:      cmd.Process,
	}
	a.startWatch()
	var hdr [32]byte
	if _, err := io.ReadFull(stdout, hdr[:]); err != nil {
		watchErr := a.interrupted()
		_ = a.Close()
		if watchErr != nil {
			return nil, watchErr
		}
		if msg := stderrBuf.String(); msg != "" {
			return nil, fmt.Errorf("analyzer: avdec read header: %w: %s", err, msg)
		}
		return nil, fmt.Errorf("analyzer: avdec read header: %w", err)
	}
	if string(hdr[0:4]) != "EXAD" {
		_ = a.Close()
		return nil, errors.New("analyzer: avdec invalid header magic")
	}
	sr := int(binary.LittleEndian.Uint32(hdr[4:8]))
	ch := int(binary.LittleEndian.Uint32(hdr[8:12]))
	bits := int(binary.LittleEndian.Uint32(hdr[12:16]))
	codecRaw := hdr[16:32]
	if nul := strings.IndexByte(string(codecRaw), 0); nul >= 0 {
		codecRaw = codecRaw[:nul]
	}
	codec := string(codecRaw)
	if sr < 8000 || sr > 384000 || ch < 1 || ch > 32 {
		_ = a.Close()
		return nil, fmt.Errorf("analyzer: avdec invalid stream params sr=%d ch=%d", sr, ch)
	}
	if bits <= 0 {
		bits = 16
	}
	meta := StreamMeta{
		SampleRate:    sr,
		Channels:      ch,
		BitsPerSample: bits,
		Format:        normalizeCodecFormat(path, codec),
		Codec:         codec,
		Decoder:       "avdec",
	}
	a.RawF32Stream.meta = meta
	return a, nil
}

// OpenFFmpegStream decodes path via the system ffmpeg CLI (used only when enginex-avdec
// is absent and native Go decoders do not support the container/codec).
func OpenFFmpegStream(path string, targetSR int, ticker Ticker) (*AVDecStream, error) {
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, fmt.Errorf("analyzer: ffmpeg not found: %w", err)
	}
	sr := targetSR
	ch := 2
	bits := 16
	codec := ""
	if sr == 0 {
		if ti, terr := ProbeTimeline(path); terr == nil && ti.SampleRate >= 8000 && ti.SampleRate <= 384000 {
			sr = ti.SampleRate
			codec = ti.Codec
		}
		if sr == 0 {
			if ffprobeBin, perr := exec.LookPath("ffprobe"); perr == nil {
				out, oerr := exec.Command(ffprobeBin, "-v", "error", "-select_streams", "a:0",
					"-show_entries", "stream=sample_rate,channels,codec_name,bits_per_raw_sample",
					"-of", "default=noprint_wrappers=1", path).Output()
				if oerr == nil {
					for _, line := range strings.Split(string(out), "\n") {
						k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
						if !ok {
							continue
						}
						switch k {
						case "sample_rate":
							if n, e := strconv.Atoi(v); e == nil && n >= 8000 && n <= 384000 {
								sr = n
							}
						case "channels":
							if n, e := strconv.Atoi(v); e == nil && n >= 1 && n <= 32 {
								ch = n
							}
						case "bits_per_raw_sample":
							if n, e := strconv.Atoi(v); e == nil && n > 0 && n <= 64 {
								bits = n
							}
						case "codec_name":
							codec = v
						}
					}
				}
			}
		}
		if sr == 0 {
			sr = 44100
		}
	}
	args := []string{
		"-v", "error",
		"-nostdin",
		"-i", path,
		"-vn",
		"-f", "f32le",
		"-acodec", "pcm_f32le",
		"-ac", "1",
		"-ar", strconv.Itoa(sr),
		"pipe:1",
	}
	cmd := exec.Command(ffmpegBin, args...)
	stderrBuf := &cappedBuffer{max: 2048}
	cmd.Stderr = stderrBuf
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("analyzer: ffmpeg pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("analyzer: ffmpeg start: %w", err)
	}
	a := &AVDecStream{
		RawF32Stream: newRawF32Stream(stdout, StreamMeta{}, nil, ticker),
		cmd:          cmd,
		stdout:       stdout,
		stderr:       stderrBuf,
		name:         "ffmpeg",
		ticker:       ticker,
		process:      cmd.Process,
	}
	a.startWatch()
	meta := StreamMeta{
		SampleRate:    sr,
		Channels:      ch,
		BitsPerSample: bits,
		Format:        normalizeCodecFormat(path, codec),
		Codec:         codec,
		Decoder:       "ffmpeg",
	}
	a.RawF32Stream.meta = meta
	return a, nil
}
