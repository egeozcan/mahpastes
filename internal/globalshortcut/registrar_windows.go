//go:build windows

package globalshortcut

import (
	"fmt"

	"golang.design/x/hotkey"
)

type windowsRegistrar struct{}

// NewSystemRegistrar returns the platform's registrar.
func NewSystemRegistrar() (Registrar, error) { return windowsRegistrar{}, nil }

func (windowsRegistrar) Register(c Combo, press func()) (func(), error) {
	key, ok := windowsVirtualKey(c.Key)
	if !ok {
		return nil, fmt.Errorf("unsupported key %q", c.Key)
	}
	var mods []hotkey.Modifier
	if c.Ctrl {
		mods = append(mods, hotkey.ModCtrl)
	}
	if c.Alt {
		mods = append(mods, hotkey.ModAlt)
	}
	if c.Shift {
		mods = append(mods, hotkey.ModShift)
	}
	if c.Super {
		mods = append(mods, hotkey.ModWin)
	}
	return registerLibraryHotkey(hotkey.New(mods, key), press)
}

// windowsVirtualKey maps a key to its virtual-key code. VK_A–VK_Z and
// VK_0–VK_9 are the letters' and digits' own codes, so on every layout they
// name the key that types that character.
func windowsVirtualKey(key string) (hotkey.Key, bool) {
	switch {
	case len(key) == 1 && key[0] >= 'a' && key[0] <= 'z':
		return hotkey.Key(key[0] - 'a' + 'A'), true
	case len(key) == 1 && key[0] >= '0' && key[0] <= '9':
		return hotkey.Key(key[0]), true
	case key == "space":
		return hotkey.Key(0x20), true
	}
	if n := fKey(key); n > 0 {
		return hotkey.Key(0x70 + n - 1), true // VK_F1…
	}
	return 0, false
}
