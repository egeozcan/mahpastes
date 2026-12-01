//go:build linux && cgo

package globalshortcut

import (
	"fmt"
	"os"
	"strings"

	"golang.design/x/hotkey"
)

type x11Registrar struct{}

// NewSystemRegistrar returns the platform's registrar. Global shortcuts are
// an X11 key grab, so under Wayland (where a grab only sees keys while an X11
// window has focus) they are reported as unsupported and the desktop's own
// shortcut settings are the way in.
func NewSystemRegistrar() (Registrar, error) {
	if waylandSession() {
		return nil, fmt.Errorf("%w: Wayland does not let applications register global shortcuts", ErrUnsupported)
	}
	if os.Getenv("DISPLAY") == "" {
		return nil, fmt.Errorf("%w: no X11 display", ErrUnsupported)
	}
	return x11Registrar{}, nil
}

func waylandSession() bool {
	return os.Getenv("WAYLAND_DISPLAY") != "" || strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland")
}

func (x11Registrar) Register(c Combo, press func()) (func(), error) {
	key, ok := x11Keysym(c.Key)
	if !ok {
		return nil, fmt.Errorf("unsupported key %q", c.Key)
	}
	var mods []hotkey.Modifier
	if c.Ctrl {
		mods = append(mods, hotkey.ModCtrl)
	}
	if c.Alt {
		mods = append(mods, hotkey.Mod1)
	}
	if c.Shift {
		mods = append(mods, hotkey.ModShift)
	}
	if c.Super {
		mods = append(mods, hotkey.Mod4)
	}
	return registerLibraryHotkey(hotkey.New(mods, key), press)
}

// x11Keysym maps a key to its X11 keysym. Latin letters and digits are their
// ASCII codes (the library's own Key0 constant is wrong, so none of its key
// constants are used).
func x11Keysym(key string) (hotkey.Key, bool) {
	switch {
	case len(key) == 1 && ((key[0] >= 'a' && key[0] <= 'z') || (key[0] >= '0' && key[0] <= '9')):
		return hotkey.Key(key[0]), true
	case key == "space":
		return hotkey.Key(0x20), true
	}
	if n := fKey(key); n > 0 {
		return hotkey.Key(0xffbe + n - 1), true // XK_F1…
	}
	return 0, false
}
