//go:build arm64 && darwin

package bgxmodel

import (
	"os"
	"syscall"
)

func detectARM64DotProd() bool {
	if os.Getenv("BGX_DISABLE_SDOT") == "1" {
		return false
	}
	v, err := syscall.SysctlUint32("hw.optional.arm.FEAT_DotProd")
	return err == nil && v == 1
}
