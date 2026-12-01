// Package globalshortcut registers system-wide keyboard shortcuts: key
// combinations that reach mahpastes while another application has focus.
//
// A Combo is stored and passed around as text ("ctrl+super+v"), which is what
// the settings UI records and what desktop-prefs.json keeps. The Registrar is
// the per-platform seam (Carbon hot keys on macOS, RegisterHotKey on Windows,
// an X11 key grab on Linux), and the Manager owns the registrations for the
// app's actions.
package globalshortcut

import (
	"errors"
	"fmt"
	"strings"
)

// Combo is a key with its modifiers. Key is one of "a"–"z", "0"–"9",
// "f1"–"f12" or "space". Letters and digits name the character the key types
// on the current keyboard layout (an AZERTY "a" is the key labelled A), not a
// position on the keyboard.
type Combo struct {
	Ctrl  bool
	Alt   bool // Option on macOS
	Shift bool
	Super bool // Command on macOS, the Windows key, Super on Linux
	Key   string
}

// ErrEmpty is returned by Parse for an empty combination: callers treat ""
// as "no shortcut" before parsing.
var ErrEmpty = errors.New("no key combination")

// Parse reads "ctrl+alt+shift+super+key" in any order and any letter case.
// The key comes last.
func Parse(s string) (Combo, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return Combo{}, ErrEmpty
	}
	parts := strings.Split(s, "+")
	var c Combo
	for i, p := range parts {
		if i == len(parts)-1 {
			if !validKey(p) {
				return Combo{}, fmt.Errorf("unsupported key %q", p)
			}
			c.Key = p
			break
		}
		var flag *bool
		switch p {
		case "ctrl":
			flag = &c.Ctrl
		case "alt":
			flag = &c.Alt
		case "shift":
			flag = &c.Shift
		case "super":
			flag = &c.Super
		default:
			return Combo{}, fmt.Errorf("unknown modifier %q", p)
		}
		if *flag {
			return Combo{}, fmt.Errorf("modifier %q given twice", p)
		}
		*flag = true
	}
	return c, nil
}

// String is the canonical text form: modifiers in a fixed order, then the key.
func (c Combo) String() string {
	parts := make([]string, 0, 5)
	if c.Ctrl {
		parts = append(parts, "ctrl")
	}
	if c.Alt {
		parts = append(parts, "alt")
	}
	if c.Shift {
		parts = append(parts, "shift")
	}
	if c.Super {
		parts = append(parts, "super")
	}
	return strings.Join(append(parts, c.Key), "+")
}

// Validate refuses combinations that would swallow ordinary typing in every
// other application, or that the platform does not deliver.
func (c Combo) Validate(goos string) error {
	if !validKey(c.Key) {
		return fmt.Errorf("unsupported key %q", c.Key)
	}
	if goos == "darwin" {
		// Since macOS 15, hot keys whose only modifiers are Option and Shift
		// are not delivered (Apple closed them to keyloggers).
		if !c.Ctrl && !c.Super {
			return errors.New("use Control or Command in a global shortcut")
		}
		return nil
	}
	if !c.Ctrl && !c.Alt && !c.Super {
		return errors.New("use Ctrl, Alt or the Windows/Super key in a global shortcut")
	}
	return nil
}

func validKey(k string) bool {
	if len(k) == 1 {
		return (k[0] >= 'a' && k[0] <= 'z') || (k[0] >= '0' && k[0] <= '9')
	}
	if k == "space" {
		return true
	}
	return fKey(k) > 0
}

// fKey is n for "fN" (1–12), else 0.
func fKey(k string) int {
	if len(k) < 2 || len(k) > 3 || k[0] != 'f' {
		return 0
	}
	n := 0
	for _, ch := range k[1:] {
		if ch < '0' || ch > '9' {
			return 0
		}
		n = n*10 + int(ch-'0')
	}
	if k[1] == '0' || n < 1 || n > 12 {
		return 0
	}
	return n
}
