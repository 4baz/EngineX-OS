//go:build ignore

// Sandbox only (stem-fx-sandbox.sh), never shipped: a test track made of four known parts, and a stand-in for Engine's Stems processor that
// answers with exactly those parts, so what a deck plays can be told apart by its frequencies.
//
//	stem-fx-parts wav <file> <seconds>    writes the track (48 kHz, stereo, 16 bit)
//	stem-fx-parts other <file> <seconds>  writes another one, a 300 Hz tone
//	stem-fx-parts stems-processor ...     answers Engine's Stems child protocol (internal/stems/local.go) with the parts
//
// One beat is 22704 frames (126.85 BPM). Vocal: 1400 Hz, the first 60 % of each beat, the right side at half level. Bass: 100 Hz.
// Drums: a 5 kHz burst on the beat. Melody: 523 Hz.
package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

const (
	rate = 48000
	beat = 22704
)

func osc(hz float64, t int) float64 {
	return math.Sin(2 * math.Pi * math.Mod(hz*float64(t)/rate, 1))
}

// part returns one sample of part p (0 vocal, 1 bass, 2 drums, 3 melody), left and right.
func part(p, t int) (float64, float64) {
	at := t % beat
	switch p {
	case 0:
		const on, edge = beat * 6 / 10, 480
		if at >= on {
			return 0, 0
		}
		g := 1.0
		if at < edge {
			g = 0.5 - 0.5*math.Cos(math.Pi*float64(at)/edge)
		} else if at > on-edge {
			g = 0.5 - 0.5*math.Cos(math.Pi*float64(on-at)/edge)
		}
		v := 0.20 * g * osc(1400, t)
		return v, v / 2
	case 1:
		v := 0.12 * osc(100, t)
		return v, v
	case 2:
		v := 0.25 * math.Exp(-float64(at)/960) * osc(5000, at)
		return v, v
	}
	v := 0.12 * osc(523, t)
	return v, v
}

func wav(path string, seconds int, sound func(t int) (float64, float64)) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	n := seconds * rate * 4
	w.WriteString("RIFF")
	binary.Write(w, binary.LittleEndian, uint32(36+n))
	w.WriteString("WAVEfmt ")
	binary.Write(w, binary.LittleEndian, []uint32{16, 1 | 2<<16, rate, rate * 4, 4 | 16<<16})
	w.WriteString("data")
	binary.Write(w, binary.LittleEndian, uint32(n))
	for t := 0; t < seconds*rate; t++ {
		l, r := sound(t)
		binary.Write(w, binary.LittleEndian, []int16{int16(math.Round(l * 32767)), int16(math.Round(r * 32767))})
	}
	if err := w.Flush(); err != nil {
		return err
	}
	return f.Close()
}

// all four parts together
func mix(t int) (l, r float64) {
	for p := 0; p < 4; p++ {
		a, b := part(p, t)
		l, r = l+a, r+b
	}
	return l, r
}

// another track, with nothing of the first one in it
func other(t int) (float64, float64) {
	v := 0.2 * osc(300, t)
	return v, v
}

func header(r *bufio.Reader) (map[string]string, error) {
	f := map[string]string{}
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return f, err
		}
		if line = strings.TrimRight(line, "\r\n"); line == "" {
			if len(f) == 0 {
				continue
			}
			return f, nil
		}
		k, v, _ := strings.Cut(line, "=")
		f[k] = v
	}
}

func processor(in io.Reader, out io.Writer) error {
	r, w := bufio.NewReader(in), bufio.NewWriter(out)
	fmt.Fprint(w, "session=FFFFFFFFFFFFFFFF\n\n")
	w.Flush()
	h, err := header(r)
	if err != nil {
		return nil // Engine only asks whether it is there
	}
	ch, _ := strconv.Atoi(h["numChannels"])
	hz, _ := strconv.ParseFloat(h["sampleRate"], 64)
	if ch != 2 || hz != rate {
		return fmt.Errorf("only the test track (2 channels, %d Hz), not %v", rate, h)
	}
	fmt.Fprint(w, "preparing=ready\n\npreparing=ready\nnumReturnChannels=8\n\n")
	w.Flush()
	at := 0
	for {
		h, err := header(r)
		if err != nil {
			return err
		}
		if h["action"] == "done" {
			fmt.Fprint(w, "returnFrames=0\n\n")
			return w.Flush()
		}
		n, err := strconv.Atoi(h["numSamples"])
		if err != nil || n < 0 {
			return fmt.Errorf("numSamples %q", h["numSamples"])
		}
		if _, err := io.CopyN(io.Discard, r, int64(n*ch*4)); err != nil {
			return err
		}
		fmt.Fprintf(w, "returnFrames=%d\n\n", n)
		buf := make([]byte, n*8*4)
		for p := 0; p < 4; p++ {
			for i := 0; i < n; i++ {
				a, b := part(p, at+i)
				binary.LittleEndian.PutUint32(buf[(2*p*n+i)*4:], math.Float32bits(float32(a)))
				binary.LittleEndian.PutUint32(buf[((2*p+1)*n+i)*4:], math.Float32bits(float32(b)))
			}
		}
		w.Write(buf)
		if err := w.Flush(); err != nil {
			return err
		}
		at += n
	}
}

func main() {
	var err error
	switch {
	case len(os.Args) == 4 && (os.Args[1] == "wav" || os.Args[1] == "other"):
		sound := mix
		if os.Args[1] == "other" {
			sound = other
		}
		var s int
		if s, err = strconv.Atoi(os.Args[3]); err == nil {
			err = wav(os.Args[2], s, sound)
		}
	case len(os.Args) > 1 && os.Args[1] == "stems-processor":
		err = processor(os.Stdin, os.Stdout)
	default:
		err = fmt.Errorf("usage: stem-fx-parts wav|other <file> <seconds> | stems-processor")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "stem-fx-parts:", err)
		os.Exit(1)
	}
}
