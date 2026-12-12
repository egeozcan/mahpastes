//go:build darwin && cgo

package globalshortcut

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Carbon -framework Foundation
#include <stdint.h>

int gsRegister(uint32_t id, uint32_t keyCode, uint32_t modifiers, uintptr_t *outRef);
void gsUnregister(uintptr_t ref);
int gsKeyCodeForLetter(uint16_t ch);
*/
import "C"

import (
	"fmt"
	"sync"
)

// Carbon modifier masks (HIToolbox/Events.h).
const (
	carbonCmd     = 0x0100
	carbonShift   = 0x0200
	carbonOption  = 0x0800
	carbonControl = 0x1000
)

// eventHotKeyExistsErr: this process already registered the combination.
const eventHotKeyExistsErr = -9878

// ansiKeyCodes are the kVK_ANSI_* / kVK_* virtual key codes of a US layout,
// used for digits, function keys and Space, and for a letter no key of the
// current layout types.
var ansiKeyCodes = map[string]uint32{
	"a": 0, "s": 1, "d": 2, "f": 3, "h": 4, "g": 5, "z": 6, "x": 7, "c": 8, "v": 9,
	"b": 11, "q": 12, "w": 13, "e": 14, "r": 15, "y": 16, "t": 17,
	"1": 18, "2": 19, "3": 20, "4": 21, "6": 22, "5": 23, "9": 25, "7": 26, "8": 28, "0": 29,
	"o": 31, "u": 32, "i": 34, "p": 35, "l": 37, "j": 38, "k": 40, "n": 45, "m": 46, "space": 49,
	"f1": 122, "f2": 120, "f3": 99, "f4": 118, "f5": 96, "f6": 97,
	"f7": 98, "f8": 100, "f9": 101, "f10": 109, "f11": 103, "f12": 111,
}

var (
	darwinMu      sync.Mutex
	darwinNextID  uint32
	darwinPresses = map[uint32]func(){}
)

//export globalShortcutPressed
func globalShortcutPressed(id C.uint32_t) {
	darwinMu.Lock()
	press := darwinPresses[uint32(id)]
	darwinMu.Unlock()
	if press != nil {
		press()
	}
}

type darwinRegistrar struct{}

// NewSystemRegistrar returns the platform's registrar.
func NewSystemRegistrar() (Registrar, error) { return darwinRegistrar{}, nil }

func (darwinRegistrar) Register(c Combo, press func()) (func(), error) {
	code, ok := darwinKeyCode(c.Key)
	if !ok {
		return nil, fmt.Errorf("unsupported key %q", c.Key)
	}
	var mods uint32
	if c.Ctrl {
		mods |= carbonControl
	}
	if c.Alt {
		mods |= carbonOption
	}
	if c.Shift {
		mods |= carbonShift
	}
	if c.Super {
		mods |= carbonCmd
	}

	darwinMu.Lock()
	darwinNextID++
	id := darwinNextID
	darwinPresses[id] = press
	darwinMu.Unlock()

	var ref C.uintptr_t
	// Not under darwinMu: this waits for the main thread, which takes
	// darwinMu itself when a hot key is pressed.
	status := C.gsRegister(C.uint32_t(id), C.uint32_t(code), C.uint32_t(mods), &ref)
	if status != 0 {
		darwinMu.Lock()
		delete(darwinPresses, id)
		darwinMu.Unlock()
		if status == eventHotKeyExistsErr {
			return nil, fmt.Errorf("the combination is already in use")
		}
		return nil, fmt.Errorf("macOS refused the combination (error %d)", int(status))
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			C.gsUnregister(ref)
			darwinMu.Lock()
			delete(darwinPresses, id)
			darwinMu.Unlock()
		})
	}, nil
}

func darwinKeyCode(key string) (uint32, bool) {
	if len(key) == 1 && key[0] >= 'a' && key[0] <= 'z' {
		if code := C.gsKeyCodeForLetter(C.uint16_t(key[0])); code >= 0 {
			return uint32(code), true
		}
	}
	code, ok := ansiKeyCodes[key]
	return code, ok
}

// PasteKeyCode resolves V on the current keyboard layout for Quick Paste.
func PasteKeyCode() uint32 {
	key, _ := darwinKeyCode("v")
	return uint32(key)
}
