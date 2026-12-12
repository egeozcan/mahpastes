//go:build windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"

	coreapp "go-clipboard/internal/app"
	"golang.design/x/clipboard"
	"golang.org/x/sys/windows"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	qpForeground = modUser32.NewProc("GetForegroundWindow")
	qpActivate   = modUser32.NewProc("SetForegroundWindow")
	qpVisible    = modUser32.NewProc("IsWindowVisible")
	qpIconic     = modUser32.NewProc("IsIconic")
	qpShowWindow = modUser32.NewProc("ShowWindowAsync")
	qpSequence   = modUser32.NewProc("GetClipboardSequenceNumber")
	qpKeyState   = modUser32.NewProc("GetAsyncKeyState")
	qpInput      = modUser32.NewProc("SendInput")
)

func quickWindowOwner(hwnd uintptr) uint32 {
	var pid uint32
	procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

func (s *QuickPasteService) platformHost(shortcut bool) quickHost {
	host := s.dialogHost()
	if !shortcut {
		return host
	}
	target, _, _ := qpForeground.Call()
	pid := quickWindowOwner(target)
	main := findMainWindow()
	visible, _, _ := qpVisible.Call(main)
	iconic, _, _ := qpIconic.Call(main)
	host.focused = func() bool {
		hwnd, _, _ := qpForeground.Call()
		return main != 0 && hwnd == main
	}
	show, close := host.show, host.close
	host.show = func(info QuickPasteInfo) {
		show(info)
		s.bridge.ShowWindow()
	}
	valid := func() bool { return pid != 0 && pid != uint32(os.Getpid()) && quickWindowOwner(target) == pid }
	host.close = func(restore bool) {
		close(restore)
		if restore && host.focused() && valid() {
			qpActivate.Call(target)
		}
		if visible == 0 {
			qpShowWindow.Call(main, 0)
		} else if iconic != 0 {
			qpShowWindow.Call(main, 7)
		} // SW_HIDE or SW_SHOWMINNOACTIVE
	}
	if !valid() {
		return host
	}
	host.info.Target = quickWindowName(pid)
	host.paste = &quickPasteTarget{
		revision: windowsClipboardRevision,
		held:     windowsModifiersHeld,
		notice:   quickWindowsNotice,
		send: func(revision uint64) bool {
			hwnd, _, _ := qpForeground.Call()
			if hwnd != target || !valid() {
				return false
			}
			return windowsPaste(target, revision)
		},
	}
	return host
}

func windowsClipboardRevision() uint64 {
	seq, _, _ := qpSequence.Call()
	return uint64(seq)
}

func windowsModifiersHeld() bool {
	for _, key := range []uintptr{0x10, 0x11, 0x12, 0x5b, 0x5c} {
		state, _, _ := qpKeyState.Call(key)
		if state&0x8000 != 0 {
			return true
		}
	}
	return false
}

// INPUT carries a union sized for MOUSEINPUT, even with KEYBDINPUT active.
// These are the two supported Windows architectures, amd64 and arm64.
func windowsPaste(target uintptr, revision uint64) bool {
	type input struct {
		Kind      uint32
		_         uint32
		Key, Scan uint16
		Flags     uint32
		_         [24]byte
	}
	const keyboard, ctrl, up = 1, 0x11, 2
	keys := [...]input{{Kind: keyboard, Key: ctrl}, {Kind: keyboard, Key: 'V'}, {Kind: keyboard, Key: 'V', Flags: up}, {Kind: keyboard, Key: ctrl, Flags: up}}
	if windowsModifiersHeld() || windowsClipboardRevision() != revision {
		return false
	}
	hwnd, _, _ := qpForeground.Call()
	if hwnd != target {
		return false
	}
	n, _, _ := qpInput.Call(uintptr(len(keys)), uintptr(unsafe.Pointer(&keys[0])), unsafe.Sizeof(keys[0]))
	return n == uintptr(len(keys))
}

// A short-lived STATIC control requires neither system notification
// registration nor foreground activation.
func quickWindowsNotice(message string) {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		class, _ := syscall.UTF16PtrFromString("STATIC")
		text, _ := syscall.UTF16PtrFromString(message)
		const noActivateTopmostTool = 0x08000088
		const popupVisibleCenter = 0x90000201
		hwnd, _, _ := modUser32.NewProc("CreateWindowExW").Call(noActivateTopmostTool, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(text)), popupVisibleCenter, 32, 32, 480, 48, 0, 0, 0, 0)
		if hwnd != 0 {
			modUser32.NewProc("UpdateWindow").Call(hwnd)
			time.Sleep(2 * time.Second)
			modUser32.NewProc("DestroyWindow").Call(hwnd)
		}
	}()
}

func quickWindowName(pid uint32) string {
	if proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid); err == nil {
		defer windows.CloseHandle(proc)
		var path [1024]uint16
		size := uint32(len(path))
		if windows.QueryFullProcessImageName(proc, 0, &path[0], &size) == nil {
			return strings.TrimSuffix(filepath.Base(windows.UTF16ToString(path[:size])), ".exe")
		}
	}
	return "previous window"
}

func publishQuickPaste(clip coreapp.QuickPasteClip, data []byte, path string, direct bool) (uint64, error) {
	if !direct {
		return 0, writeQuickPaste(clip, data, path)
	}
	switch clip.Mode {
	case "file":
		return runClipboardWriter(fileDropScript, []string{path}, true)
	case "image":
		if clip.Type != "image/png" {
			var err error
			data, err = encodeClipboardPNG(data)
			if err != nil {
				return 0, err
			}
		}
		return writeWindowsImage(data, true)
	default:
		if err := writeQuickPaste(clip, data, path); err != nil {
			return 0, err
		}
		// The text writer doesn't expose a stamp. Check the actual text
		// between two sequence reads instead of trusting a late sample.
		seq := windowsClipboardRevision()
		if len(data) == 0 || !bytes.Equal(clipboard.Read(clipboard.FmtText), data) || seq != windowsClipboardRevision() {
			return 0, nil
		}
		return seq, nil
	}
}
