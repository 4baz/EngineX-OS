//go:build !linux

package webui

type stemOpenSnapshot struct{}

func captureStemOpenSnapshot() *stemOpenSnapshot { return &stemOpenSnapshot{} }

func (*stemOpenSnapshot) isOpen(string) bool { return false }
