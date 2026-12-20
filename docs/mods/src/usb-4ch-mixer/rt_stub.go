//go:build !linux

package usb4ch

const rtAudioPriority = 10

type rtReport struct {
	Policy       string `json:"policy"`
	Priority     int    `json:"priority,omitempty"`
	Nice         int    `json:"nice,omitempty"`
	Threads      int    `json:"threads"`
	Failed       int    `json:"failed"`
	MemoryLocked bool   `json:"memoryLocked"`
	Error        string `json:"error,omitempty"`
}

func enterRealtimeAudio() rtReport { return rtReport{Policy: "unsupported"} }

func refreshRealtimeAudio() rtReport { return rtReport{Policy: "unsupported"} }

func leaveRealtimeAudio() rtReport { return rtReport{Policy: "unsupported"} }
