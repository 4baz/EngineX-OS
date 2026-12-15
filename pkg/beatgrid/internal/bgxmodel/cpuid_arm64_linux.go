//go:build arm64 && linux

package bgxmodel

import (
	"encoding/binary"
	"os"
)

func detectARM64DotProd() bool {
	if os.Getenv("BGX_DISABLE_SDOT") == "1" {
		return false
	}
	raw, err := os.ReadFile("/proc/self/auxv")
	if err != nil {
		return false
	}
	const (
		atNull       = 0
		atHwcap      = 16
		hwcapASIMDDP = 1 << 20
	)
	for i := 0; i+16 <= len(raw); i += 16 {
		tag := binary.LittleEndian.Uint64(raw[i : i+8])
		val := binary.LittleEndian.Uint64(raw[i+8 : i+16])
		if tag == atNull {
			break
		}
		if tag == atHwcap {
			return (val & hwcapASIMDDP) != 0
		}
	}
	return false
}
