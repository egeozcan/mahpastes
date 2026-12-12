package main

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	coreapp "go-clipboard/internal/app"
	"go-clipboard/internal/desktopprefs"
	"go-clipboard/internal/globalshortcut"
	"go-clipboard/internal/openrequest"
)

type testRegistrar struct {
	mu     sync.Mutex
	active map[string]func()
	refuse map[string]bool
}

func newTestRegistrar() *testRegistrar {
	return &testRegistrar{active: map[string]func(){}, refuse: map[string]bool{}}
}

func (r *testRegistrar) Register(c globalshortcut.Combo, press func()) (func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.refuse[c.String()] {
		return nil, errors.New("the combination is already in use by another application")
	}
	r.active[c.String()] = press
	return func() {
		r.mu.Lock()
		delete(r.active, c.String())
		r.mu.Unlock()
	}, nil
}

func (r *testRegistrar) press(t *testing.T, combo string) {
	t.Helper()
	r.mu.Lock()
	p := r.active[combo]
	r.mu.Unlock()
	if p == nil {
		t.Fatalf("%s is not registered (active: %v)", combo, r.active)
	}
	p()
}

func newTestShortcutService(t *testing.T) (*GlobalShortcutService, chan openrequest.Request, string) {
	t.Helper()
	dir := t.TempDir()
	got := make(chan openrequest.Request, 4)
	s := NewGlobalShortcutService(dir, func(r openrequest.Request) { got <- r })
	t.Cleanup(s.stop)
	return s, got, dir
}

func defaultCombo(a globalshortcut.Action) string {
	return globalshortcut.DefaultCombo(a, runtime.GOOS)
}

func TestGlobalShortcutsStartWithTheDefaults(t *testing.T) {
	s, _, _ := newTestShortcutService(t)
	reg := newTestRegistrar()
	s.start(reg, nil)
	settings, err := s.GetGlobalShortcuts()
	if err != nil || !settings.Supported {
		t.Fatalf("settings = %+v, err %v", settings, err)
	}
	if len(settings.Shortcuts) != 3 {
		t.Fatalf("shortcuts = %+v", settings.Shortcuts)
	}
	for _, sc := range settings.Shortcuts {
		want := defaultCombo(globalshortcut.Action(sc.ID))
		if sc.Combo != want || sc.DefaultCombo != want || !sc.Active || sc.Error != "" {
			t.Errorf("%s = %+v, want the active default %s", sc.ID, sc, want)
		}
	}
}

func TestGlobalShortcutPressesBecomeOpenRequests(t *testing.T) {
	s, got, _ := newTestShortcutService(t)
	reg := newTestRegistrar()
	s.start(reg, nil)

	next := func() openrequest.Request {
		t.Helper()
		select {
		case r := <-got:
			return r
		case <-time.After(time.Second):
			t.Fatal("no open request")
		}
		return openrequest.Request{}
	}
	reg.press(t, defaultCombo(globalshortcut.ActionCapture))
	if r := next(); !r.PasteClipboard || r.EditClipboard || r.Activate {
		t.Fatalf("capture submitted %+v, want a paste that leaves the window alone", r)
	}
	reg.press(t, defaultCombo(globalshortcut.ActionCaptureEdit))
	if r := next(); !r.PasteClipboard || !r.EditClipboard || !r.Activate {
		t.Fatalf("capture and edit submitted %+v, want an activating paste to edit", r)
	}
}

func TestSetGlobalShortcutPersistsOnlyWhatWorks(t *testing.T) {
	s, _, dir := newTestShortcutService(t)
	reg := newTestRegistrar()
	reg.refuse["ctrl+alt+shift+super+x"] = true
	s.start(reg, nil)

	settings, err := s.SetGlobalShortcut("capture", "Super+Shift+Alt+Ctrl+F5")
	if err != nil {
		t.Fatal(err)
	}
	if sc := settings.Shortcuts[0]; sc.Combo != "ctrl+alt+shift+super+f5" || !sc.Active {
		t.Fatalf("after set: %+v", sc)
	}
	if _, err := s.SetGlobalShortcut("capture", "ctrl+alt+shift+super+x"); err == nil {
		t.Fatal("a refused combination must be reported")
	}
	if _, err := s.SetGlobalShortcut("capture_edit", ""); err != nil {
		t.Fatal(err)
	}
	stored := map[string]string{}
	if _, err := desktopprefs.Get(dir, globalShortcutsPrefsKey, &stored); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"capture": "ctrl+alt+shift+super+f5", "capture_edit": ""}
	if fmt.Sprint(stored) != fmt.Sprint(want) {
		t.Fatalf("stored %v, want %v", stored, want)
	}

	// A restart registers what was stored, including the removal.
	s.stop()
	again := NewGlobalShortcutService(dir, nil)
	defer again.stop()
	reg2 := newTestRegistrar()
	again.start(reg2, nil)
	settings, _ = again.GetGlobalShortcuts()
	if sc := settings.Shortcuts[0]; sc.Combo != "ctrl+alt+shift+super+f5" || !sc.Active {
		t.Fatalf("restored capture = %+v", sc)
	}
	if sc := settings.Shortcuts[1]; sc.Combo != "" || sc.Active {
		t.Fatalf("restored capture_edit = %+v, want none", sc)
	}
	if len(reg2.active) != 2 {
		t.Fatalf("registered %v", reg2.active)
	}
}

func TestGlobalShortcutTakenAtStartupIsReported(t *testing.T) {
	s, _, _ := newTestShortcutService(t)
	reg := newTestRegistrar()
	reg.refuse[defaultCombo(globalshortcut.ActionCapture)] = true
	s.start(reg, nil)
	settings, _ := s.GetGlobalShortcuts()
	sc := settings.Shortcuts[0]
	if sc.Active || sc.Combo != defaultCombo(globalshortcut.ActionCapture) || !strings.Contains(sc.Error, "already in use") {
		t.Fatalf("taken shortcut = %+v", sc)
	}
}

func TestGlobalShortcutsUnsupported(t *testing.T) {
	s, _, _ := newTestShortcutService(t)
	s.start(nil, fmt.Errorf("%w: wayland does not let applications register global shortcuts", globalshortcut.ErrUnsupported))
	settings, err := s.GetGlobalShortcuts()
	if err != nil || settings.Supported || len(settings.Shortcuts) != 0 {
		t.Fatalf("settings = %+v, err %v", settings, err)
	}
	if settings.UnsupportedReason != "Wayland does not let applications register global shortcuts." {
		t.Fatalf("reason = %q", settings.UnsupportedReason)
	}
	// Setting does nothing and does not fail.
	if _, err := s.SetGlobalShortcut("capture", "ctrl+alt+v"); err != nil {
		t.Fatal(err)
	}
}

func TestGlobalShortcutStopBeforeStartFinishes(t *testing.T) {
	s, _, _ := newTestShortcutService(t)
	s.stop()
	reg := newTestRegistrar()
	s.start(reg, nil)
	if len(reg.active) != 0 {
		t.Fatalf("a start after stop left %v registered", reg.active)
	}
}

func TestReportBackgroundCaptureFeedsNotifications(t *testing.T) {
	s, _, _ := newTestShortcutService(t)
	s.ReportBackgroundCapture(true, "ignored before the emitter exists")
	var name string
	var payload map[string]any
	s.setEmitter(func(n string, data ...any) {
		name = n
		payload, _ = data[0].(map[string]any)
	})
	s.ReportBackgroundCapture(false, strings.Repeat("é", 1000))
	if name != coreapp.EventClipboardCaptured || payload["ok"] != false {
		t.Fatalf("emitted %q %v", name, payload)
	}
	if d, _ := payload["detail"].(string); len([]rune(d)) != maxCaptureDetail || !strings.HasSuffix(d, "…") {
		t.Fatalf("detail not truncated on a rune boundary: %d runes", len([]rune(d)))
	}
}

func TestPauseForRecordingReleasesTheShortcuts(t *testing.T) {
	s, _, _ := newTestShortcutService(t)
	reg := newTestRegistrar()
	s.start(reg, nil)
	s.PauseForRecording(true)
	reg.mu.Lock()
	n := len(reg.active)
	reg.mu.Unlock()
	if n != 0 {
		t.Fatalf("paused but %d still registered", n)
	}
	s.PauseForRecording(false)
	reg.mu.Lock()
	n = len(reg.active)
	reg.mu.Unlock()
	if n != 3 {
		t.Fatalf("resumed with %d registered, want 3", n)
	}
	// A save while paused registers the new combination and gives back the other.
	s.PauseForRecording(true)
	if _, err := s.SetGlobalShortcut("capture", "ctrl+alt+shift+super+f6"); err != nil {
		t.Fatal(err)
	}
	reg.press(t, "ctrl+alt+shift+super+f6")
	reg.press(t, defaultCombo(globalshortcut.ActionCaptureEdit))
}

func TestQuickPasteShortcutDoesNotCapture(t *testing.T) {
	s, got, _ := newTestShortcutService(t)
	opened := make(chan bool, 1)
	s.quickPaste = func() { opened <- true }
	reg := newTestRegistrar()
	s.start(reg, nil)
	reg.press(t, defaultCombo(globalshortcut.ActionQuickPaste))
	select {
	case <-opened:
	case r := <-got:
		t.Fatalf("unexpected capture: %+v", r)
	case <-time.After(time.Second):
		t.Fatal("picker did not open")
	}
}

func TestQuickPasteDoesNotStealExistingBinding(t *testing.T) {
	s, _, _ := newTestShortcutService(t)
	key := defaultCombo(globalshortcut.ActionQuickPaste)
	if err := s.savePref("capture", key); err != nil {
		t.Fatal(err)
	}
	s.start(newTestRegistrar(), nil)
	st, _ := s.GetGlobalShortcuts()
	if !st.Shortcuts[0].Active || st.Shortcuts[2].Active || st.Shortcuts[2].Error == "" {
		t.Fatalf("unexpected bindings: %+v", st)
	}
}
