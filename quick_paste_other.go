//go:build !windows && !(darwin && cgo)

package main

import coreapp "go-clipboard/internal/app"

// Linux desktops decide whether the application can take focus. The dialog
// remembers visibility before presenting the Wails window. Never synthesize
// input on X11 or Wayland.
func (s *QuickPasteService) platformHost(shortcut bool) quickHost {
	host := s.dialogHost()
	host.info.Raise = shortcut
	return host
}

func publishQuickPaste(clip coreapp.QuickPasteClip, data []byte, path string, direct bool) (uint64, error) {
	return 0, writeQuickPaste(clip, data, path)
}
