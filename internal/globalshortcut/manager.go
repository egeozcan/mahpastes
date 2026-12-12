package globalshortcut

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"
)

// Registrar registers one system-wide key combination. press is called for
// every key-down; it must not block and may run on any goroutine, including
// the platform's UI thread. unregister releases the combination.
type Registrar interface {
	Register(c Combo, press func()) (unregister func(), err error)
}

// ErrUnsupported wraps the reason a platform cannot register global shortcuts.
var ErrUnsupported = errors.New("global shortcuts are not supported here")

// NoopRegistrar accepts every combination and never presses it. Headless runs
// (the e2e harness starts several app instances at once) use it so nothing
// system-wide is grabbed while the settings still behave.
type NoopRegistrar struct{}

// Register implements Registrar.
func (NoopRegistrar) Register(Combo, func()) (func(), error) { return func() {}, nil }

// Action is something a global shortcut does.
type Action string

const (
	// ActionCapture saves the clipboard as a clip without showing the window.
	ActionCapture Action = "capture"
	// ActionCaptureEdit saves the clipboard and opens the new clip in the editor.
	ActionCaptureEdit Action = "capture_edit"
	// ActionQuickPaste opens the picker without capturing the clipboard.
	ActionQuickPaste Action = "quick_paste"
)

// Actions lists every action, in display order.
var Actions = []Action{ActionCapture, ActionCaptureEdit, ActionQuickPaste}

// Label is the action's name in the settings.
func (a Action) Label() string {
	switch a {
	case ActionCapture:
		return "Save clipboard as a clip"
	case ActionCaptureEdit:
		return "Save clipboard and edit it"
	case ActionQuickPaste:
		return "Quick Paste"
	}
	return string(a)
}

// DefaultCombo is the shortcut an action has until the user changes it.
// None is a system or common application shortcut; Ctrl+Alt alone is
// avoided on Windows and Linux because it is AltGr on many layouts (AltGr+E
// types €).
func DefaultCombo(a Action, goos string) string {
	key := map[Action]string{ActionCapture: "v", ActionCaptureEdit: "e", ActionQuickPaste: "p"}[a]
	if key == "" {
		return ""
	}
	if goos == "darwin" {
		return "ctrl+super+" + key
	}
	return "ctrl+alt+shift+" + key
}

// State is one action's shortcut as the settings show it.
type State struct {
	Action Action
	// Combo is the canonical combination, "" when the action has none.
	Combo string
	// Active is true while the combination is registered.
	Active bool
	// Err explains why Combo is not active.
	Err error
}

// pressDebounce swallows key-downs that follow another within this time.
// Windows repeats WM_HOTKEY while the keys are held; one hold is one press.
const pressDebounce = 400 * time.Millisecond

// Manager keeps each action's registration in step with its configured
// combination.
type Manager struct {
	reg     Registrar
	goos    string
	onPress func(Action)
	now     func() time.Time

	mu      sync.Mutex
	entries map[Action]*entry
	paused  bool

	pressMu   sync.Mutex
	lastPress map[Action]time.Time
}

type entry struct {
	combo      string
	unregister func()
	err        error
	// held is set while Pause has released a working registration that
	// Resume gives back.
	held bool
}

// NewManager returns a manager that registers through reg and calls onPress
// (on its own goroutine) when an action's shortcut is pressed.
func NewManager(reg Registrar, onPress func(Action)) *Manager {
	return &Manager{
		reg:       reg,
		goos:      runtime.GOOS,
		onPress:   onPress,
		now:       time.Now,
		entries:   map[Action]*entry{},
		lastPress: map[Action]time.Time{},
	}
}

// Set gives action the combination text ("" removes its shortcut). On
// success the old combination is released and the new one is active.
//
// On failure nothing that worked is given up: an action whose current
// shortcut is active keeps it. An action with no working shortcut (the
// first Set at startup, or one whose last attempt failed) records the
// combination with the error, so the settings can say why it is not active.
func (m *Manager) Set(action Action, text string) error {
	if !knownAction(action) {
		return fmt.Errorf("unknown action %q", action)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.resumeLocked()
	cur := m.entries[action]

	if text == "" {
		if cur != nil && cur.unregister != nil {
			cur.unregister()
		}
		m.entries[action] = &entry{}
		return nil
	}

	combo, err := m.parse(action, text)
	if err == nil && cur != nil && cur.unregister != nil && cur.combo == combo.String() {
		return nil // already active
	}
	if err == nil {
		var unregister func()
		unregister, err = m.reg.Register(combo, func() { m.press(action) })
		if err == nil {
			if cur != nil && cur.unregister != nil {
				cur.unregister()
			}
			m.entries[action] = &entry{combo: combo.String(), unregister: unregister}
			return nil
		}
	}
	if cur == nil || cur.unregister == nil {
		recorded := text
		if combo.Key != "" { // it parsed: keep the canonical form
			recorded = combo.String()
		}
		m.entries[action] = &entry{combo: recorded, err: err}
	}
	return err
}

func (m *Manager) parse(action Action, text string) (Combo, error) {
	combo, err := Parse(text)
	if err != nil {
		return Combo{}, err
	}
	if err := combo.Validate(m.goos); err != nil {
		return combo, err
	}
	for other, e := range m.entries {
		if other != action && e.combo == combo.String() && e.unregister != nil {
			return combo, fmt.Errorf("already used for %q", other.Label())
		}
	}
	return combo, nil
}

// Pause releases every registration until Resume (or the next Set). While a
// combination is registered the system hands it to this application as a hot
// key, so the settings page could never record it, or the other action's,
// as a key press.
func (m *Manager) Pause() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.paused {
		return
	}
	m.paused = true
	for _, e := range m.entries {
		if e.unregister != nil {
			e.unregister()
			e.unregister = nil
			e.held = true
		}
	}
}

// Resume registers again what Pause released.
func (m *Manager) Resume() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.resumeLocked()
}

func (m *Manager) resumeLocked() {
	if !m.paused {
		return
	}
	m.paused = false
	for action, e := range m.entries {
		if !e.held {
			continue
		}
		e.held = false
		combo, err := Parse(e.combo)
		if err == nil {
			a := action
			e.unregister, err = m.reg.Register(combo, func() { m.press(a) })
		}
		e.err = err
	}
}

// States reports every action, in display order.
func (m *Manager) States() []State {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]State, 0, len(Actions))
	for _, a := range Actions {
		st := State{Action: a}
		if e := m.entries[a]; e != nil {
			st.Combo = e.combo
			st.Active = e.unregister != nil || e.held
			st.Err = e.err
		}
		out = append(out, st)
	}
	return out
}

// Close releases every registration.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for a, e := range m.entries {
		if e.unregister != nil {
			e.unregister()
		}
		delete(m.entries, a)
	}
}

// press runs the action unless it follows another key-down of the same
// shortcut within pressDebounce. Every key-down restarts the window, so a
// held combination (auto-repeat) acts once.
func (m *Manager) press(action Action) {
	m.pressMu.Lock()
	now := m.now()
	last, seen := m.lastPress[action]
	m.lastPress[action] = now
	m.pressMu.Unlock()
	if seen && now.Sub(last) < pressDebounce {
		return
	}
	if m.onPress != nil {
		go m.onPress(action)
	}
}

func knownAction(a Action) bool {
	for _, k := range Actions {
		if k == a {
			return true
		}
	}
	return false
}
