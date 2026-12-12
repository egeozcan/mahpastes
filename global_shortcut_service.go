package main

import (
	"errors"
	"fmt"
	"log"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	coreapp "go-clipboard/internal/app"
	"go-clipboard/internal/desktopprefs"
	"go-clipboard/internal/globalshortcut"
	"go-clipboard/internal/openrequest"
)

// globalShortcutsPrefsKey keeps the shortcuts in desktop-prefs.json: they
// belong to this machine and its keyboard, so they are never in a backup and
// never settable over REST. The value maps an action to its combination;
// "" means the user removed the shortcut, a missing action its default.
const globalShortcutsPrefsKey = "global_shortcuts"

// recordingPauseLimit ends a pause for recording that the page never ended
// (it was reloaded or closed mid-recording).
const recordingPauseLimit = time.Minute

// maxCaptureDetail bounds the text a background capture report carries into
// a notification.
const maxCaptureDetail = 300

// GlobalShortcutService exposes the system-wide shortcuts (save the
// clipboard, save it and edit it, Quick Paste) to the settings, and turns a press into an
// open request, the path `mahpastes --paste-clipboard` takes too. It is
// constructed before wails.Run, as every bound service must be, and started
// from OnStartup.
type GlobalShortcutService struct {
	dataDir    string
	submit     func(openrequest.Request)
	quickPaste func()

	mu          sync.Mutex
	manager     *globalshortcut.Manager
	unsupported string
	emit        func(name string, data ...any)
	stopped     bool
	pauseTimer  *time.Timer
}

// GlobalShortcut is one action's row in the settings.
type GlobalShortcut struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	Combo        string `json:"combo"`
	DefaultCombo string `json:"default_combo"`
	Active       bool   `json:"active"`
	Error        string `json:"error"`
}

// GlobalShortcutSettings is what the settings section shows.
type GlobalShortcutSettings struct {
	Platform string `json:"platform"`
	// Supported is false when this run cannot register shortcuts at all;
	// UnsupportedReason then says why.
	Supported         bool             `json:"supported"`
	UnsupportedReason string           `json:"unsupported_reason"`
	Shortcuts         []GlobalShortcut `json:"shortcuts"`
}

// NewGlobalShortcutService creates the bound service. submit receives the
// open request a press makes.
func NewGlobalShortcutService(dataDir string, submit func(openrequest.Request)) *GlobalShortcutService {
	return &GlobalShortcutService{dataDir: dataDir, submit: submit}
}

// start registers the stored (or default) shortcuts through reg, or records
// why there are none when reg is nil.
func (s *GlobalShortcutService) start(reg globalshortcut.Registrar, regErr error) {
	if reg == nil {
		if regErr == nil {
			regErr = globalshortcut.ErrUnsupported
		}
		s.mu.Lock()
		s.unsupported = unsupportedText(regErr)
		s.mu.Unlock()
		log.Printf("global shortcuts: %v", regErr)
		return
	}
	m := globalshortcut.NewManager(reg, s.pressed)
	stored := s.loadPrefs()
	for _, a := range globalshortcut.Actions {
		combo, ok := stored[string(a)]
		if !ok {
			combo = globalshortcut.DefaultCombo(a, runtime.GOOS)
		}
		if err := m.Set(a, combo); err != nil {
			log.Printf("global shortcut %s (%s): %v", a, combo, err)
		}
	}
	s.mu.Lock()
	if s.stopped {
		// The app quit while the shortcuts were being registered.
		s.mu.Unlock()
		m.Close()
		return
	}
	s.manager = m
	s.mu.Unlock()
}

// stop releases every shortcut.
func (s *GlobalShortcutService) stop() {
	s.mu.Lock()
	m := s.manager
	s.manager = nil
	s.stopped = true
	if s.pauseTimer != nil {
		s.pauseTimer.Stop()
		s.pauseTimer = nil
	}
	s.mu.Unlock()
	if m != nil {
		m.Close()
	}
}

// setEmitter gives the service the bridge that feeds system notifications.
func (s *GlobalShortcutService) setEmitter(emit func(name string, data ...any)) {
	s.mu.Lock()
	s.emit = emit
	s.mu.Unlock()
}

// pressed turns a shortcut into an open request. Saving does not bring the
// window forward: the point is to stay in the application being used.
// Saving to edit does, since the editor is where it leads.
func (s *GlobalShortcutService) pressed(a globalshortcut.Action) {
	if a == globalshortcut.ActionQuickPaste {
		if s.quickPaste != nil {
			s.quickPaste()
		}
		return
	}
	if s.submit == nil {
		return
	}
	switch a {
	case globalshortcut.ActionCapture:
		s.submit(openrequest.Request{PasteClipboard: true})
	case globalshortcut.ActionCaptureEdit:
		s.submit(openrequest.Request{PasteClipboard: true, EditClipboard: true, Activate: true})
	}
}

// GetGlobalShortcuts reports the shortcuts and whether each is active.
func (s *GlobalShortcutService) GetGlobalShortcuts() (GlobalShortcutSettings, error) {
	s.mu.Lock()
	m, unsupported := s.manager, s.unsupported
	s.mu.Unlock()
	out := GlobalShortcutSettings{Platform: runtime.GOOS, Shortcuts: []GlobalShortcut{}}
	if m == nil {
		out.UnsupportedReason = unsupported
		if out.UnsupportedReason == "" {
			out.UnsupportedReason = "Global shortcuts are not available in this run of mahpastes."
		}
		return out, nil
	}
	out.Supported = true
	for _, st := range m.States() {
		row := GlobalShortcut{
			ID:           string(st.Action),
			Label:        st.Action.Label(),
			Combo:        st.Combo,
			DefaultCombo: globalshortcut.DefaultCombo(st.Action, runtime.GOOS),
			Active:       st.Active,
		}
		if st.Err != nil {
			row.Error = st.Err.Error()
		}
		out.Shortcuts = append(out.Shortcuts, row)
	}
	return out, nil
}

// SetGlobalShortcut gives an action a new combination ("" removes its
// shortcut). The choice is saved only once the combination is registered; a
// combination another application holds is reported and the working one
// stays.
func (s *GlobalShortcutService) SetGlobalShortcut(id string, combo string) (GlobalShortcutSettings, error) {
	s.mu.Lock()
	m := s.manager
	s.mu.Unlock()
	if m == nil {
		return s.GetGlobalShortcuts()
	}
	action := globalshortcut.Action(id)
	if err := m.Set(action, combo); err != nil {
		return GlobalShortcutSettings{}, err
	}
	canonical := ""
	for _, st := range m.States() {
		if st.Action == action {
			canonical = st.Combo
		}
	}
	if err := s.savePref(action, canonical); err != nil {
		log.Printf("global shortcuts: save: %v", err)
		return GlobalShortcutSettings{}, fmt.Errorf("the shortcut works now but could not be saved: %w", err)
	}
	return s.GetGlobalShortcuts()
}

// PauseForRecording releases the shortcuts while the settings record a new
// combination (true) and registers them again (false). A registered
// combination never reaches the page as a key press, so without this the
// current shortcut could not be recorded again, and pressing the other
// action's would run it. A pause that is not ended lasts recordingPauseLimit.
func (s *GlobalShortcutService) PauseForRecording(paused bool) {
	s.mu.Lock()
	m := s.manager
	if s.pauseTimer != nil {
		s.pauseTimer.Stop()
		s.pauseTimer = nil
	}
	if m != nil && paused {
		s.pauseTimer = time.AfterFunc(recordingPauseLimit, m.Resume)
	}
	s.mu.Unlock()
	if m == nil {
		return
	}
	if paused {
		m.Pause()
	} else {
		m.Resume()
	}
}

// ReportBackgroundCapture is called by the frontend when a capture started
// by the "save clipboard" shortcut has finished. It becomes a system
// notification when those are on and the window is not focused (the
// notifier decides), since the in-app toast is not visible then.
func (s *GlobalShortcutService) ReportBackgroundCapture(ok bool, detail string) {
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	if emit == nil {
		return
	}
	emit(coreapp.EventClipboardCaptured, map[string]any{"ok": ok, "detail": truncateRunes(detail, maxCaptureDetail)})
}

func (s *GlobalShortcutService) loadPrefs() map[string]string {
	stored := map[string]string{}
	if _, err := desktopprefs.Get(s.dataDir, globalShortcutsPrefsKey, &stored); err != nil {
		log.Printf("global shortcuts: %v", err)
		return map[string]string{}
	}
	return stored
}

func (s *GlobalShortcutService) savePref(action globalshortcut.Action, combo string) error {
	stored := s.loadPrefs()
	stored[string(action)] = combo
	return desktopprefs.Set(s.dataDir, globalShortcutsPrefsKey, stored)
}

func unsupportedText(err error) string {
	msg := err.Error()
	if errors.Is(err, globalshortcut.ErrUnsupported) {
		if _, reason, found := strings.Cut(msg, ": "); found {
			msg = reason
		} else {
			msg = "This platform has no global shortcuts"
		}
	}
	if msg != "" {
		msg = strings.ToUpper(msg[:1]) + msg[1:] + "."
	}
	return msg
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}
