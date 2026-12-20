//go:build !linux

package usb4ch

import "time"

const rtAudioPriority = 10

type rtReport struct {
	Policy       string `json:"policy"`
	Priority     int    `json:"priority,omitempty"`
	Threads      int    `json:"threads"`
	Failed       int    `json:"failed"`
	MemoryLocked bool   `json:"memoryLocked"`
	Error        string `json:"error,omitempty"`
}

type rtToken struct{}

func currentRTReport() rtReport { return rtReport{Policy: "unsupported"} }

func enterRealtimeAudioThread() (rtToken, rtReport) { return rtToken{}, currentRTReport() }

func leaveRealtimeAudioThread(rtToken) rtReport { return currentRTReport() }

func sleepThread(d time.Duration) { time.Sleep(d) }

func waitReadable(int, time.Duration) bool { return true }
