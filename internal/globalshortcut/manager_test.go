package globalshortcut

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseCanonicalises(t *testing.T) {
	for in, want := range map[string]string{
		"super+ctrl+V":           "ctrl+super+v",
		" Shift+Alt+Ctrl+e ":     "ctrl+alt+shift+e",
		"ctrl+f12":               "ctrl+f12",
		"ctrl+alt+space":         "ctrl+alt+space",
		"alt+super+shift+ctrl+0": "ctrl+alt+shift+super+0",
	} {
		c, err := Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", in, err)
		}
		if got := c.String(); got != want {
			t.Errorf("Parse(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseRefusesMalformed(t *testing.T) {
	for _, in := range []string{"", "ctrl", "ctrl+", "ctrl+ctrl+v", "meta+v", "ctrl+f13", "ctrl+f0", "ctrl+f01", "ctrl+enter", "ctrl+vv", "ctrl+é"} {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) accepted", in)
		}
	}
	if _, err := Parse(""); !errors.Is(err, ErrEmpty) {
		t.Errorf("empty combination: %v, want ErrEmpty", err)
	}
}

func TestValidateNeedsARealModifier(t *testing.T) {
	cases := []struct {
		combo, goos string
		ok          bool
	}{
		{"shift+v", "windows", false},
		{"v", "linux", false},
		{"alt+v", "windows", true},
		{"super+v", "linux", true},
		{"alt+shift+v", "darwin", false}, // Option-only hot keys are not delivered since macOS 15
		{"alt+v", "darwin", false},
		{"ctrl+v", "darwin", true},
		{"super+shift+v", "darwin", true},
	}
	for _, tc := range cases {
		c, err := Parse(tc.combo)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Validate(tc.goos); (err == nil) != tc.ok {
			t.Errorf("%s on %s: err = %v, want ok=%v", tc.combo, tc.goos, err, tc.ok)
		}
	}
}

func TestDefaultsAreValid(t *testing.T) {
	for _, goos := range []string{"darwin", "windows", "linux"} {
		seen := map[string]bool{}
		for _, a := range Actions {
			text := DefaultCombo(a, goos)
			c, err := Parse(text)
			if err != nil {
				t.Fatalf("%s default for %s: %v", goos, a, err)
			}
			if err := c.Validate(goos); err != nil {
				t.Errorf("%s default for %s (%s): %v", goos, a, text, err)
			}
			if seen[text] {
				t.Errorf("%s: %s is the default of two actions", goos, text)
			}
			seen[text] = true
		}
	}
}

type fakeRegistrar struct {
	mu       sync.Mutex
	active   map[string]func()
	refuse   map[string]bool
	released []string
}

func newFakeRegistrar() *fakeRegistrar {
	return &fakeRegistrar{active: map[string]func(){}, refuse: map[string]bool{}}
}

func (f *fakeRegistrar) Register(c Combo, press func()) (func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := c.String()
	if f.refuse[key] {
		return nil, errors.New("taken")
	}
	if _, dup := f.active[key]; dup {
		return nil, errors.New("registered twice")
	}
	f.active[key] = press
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.active, key)
		f.released = append(f.released, key)
	}, nil
}

func (f *fakeRegistrar) press(t *testing.T, combo string) {
	t.Helper()
	f.mu.Lock()
	p := f.active[combo]
	f.mu.Unlock()
	if p == nil {
		t.Fatalf("%s is not registered", combo)
	}
	p()
}

func (f *fakeRegistrar) isActive(combo string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.active[combo]
	return ok
}

func newTestManager(reg Registrar) (*Manager, chan Action) {
	pressed := make(chan Action, 10)
	m := NewManager(reg, func(a Action) { pressed <- a })
	m.goos = "linux"
	return m, pressed
}

func TestSetRegistersAndPressRunsTheAction(t *testing.T) {
	reg := newFakeRegistrar()
	m, pressed := newTestManager(reg)
	if err := m.Set(ActionCaptureEdit, "Shift+Ctrl+Alt+E"); err != nil {
		t.Fatal(err)
	}
	reg.press(t, "ctrl+alt+shift+e")
	select {
	case a := <-pressed:
		if a != ActionCaptureEdit {
			t.Fatalf("pressed %s", a)
		}
	case <-time.After(time.Second):
		t.Fatal("press did not run the action")
	}
	st := m.States()
	if st[1].Action != ActionCaptureEdit || !st[1].Active || st[1].Combo != "ctrl+alt+shift+e" {
		t.Fatalf("state = %+v", st[1])
	}
	if st[0].Active || st[0].Combo != "" {
		t.Fatalf("an action never set must have no shortcut: %+v", st[0])
	}
}

func TestChangingReleasesTheOldCombination(t *testing.T) {
	reg := newFakeRegistrar()
	m, _ := newTestManager(reg)
	if err := m.Set(ActionCapture, "ctrl+alt+v"); err != nil {
		t.Fatal(err)
	}
	if err := m.Set(ActionCapture, "ctrl+alt+b"); err != nil {
		t.Fatal(err)
	}
	if reg.isActive("ctrl+alt+v") || !reg.isActive("ctrl+alt+b") {
		t.Fatalf("active = %v", reg.active)
	}
	if err := m.Set(ActionCapture, ""); err != nil {
		t.Fatal(err)
	}
	if reg.isActive("ctrl+alt+b") {
		t.Fatal("clearing the shortcut must release it")
	}
	if st := m.States()[0]; st.Active || st.Combo != "" || st.Err != nil {
		t.Fatalf("cleared state = %+v", st)
	}
}

func TestSettingTheSameCombinationAgainIsANoOp(t *testing.T) {
	reg := newFakeRegistrar()
	m, _ := newTestManager(reg)
	for i := 0; i < 2; i++ {
		if err := m.Set(ActionCapture, "ctrl+alt+v"); err != nil {
			t.Fatalf("set %d: %v", i, err)
		}
	}
	if len(reg.released) != 0 {
		t.Fatalf("re-setting released %v", reg.released)
	}
}

func TestAFailedChangeKeepsTheWorkingShortcut(t *testing.T) {
	reg := newFakeRegistrar()
	reg.refuse["ctrl+alt+x"] = true
	m, _ := newTestManager(reg)
	if err := m.Set(ActionCapture, "ctrl+alt+v"); err != nil {
		t.Fatal(err)
	}
	if err := m.Set(ActionCapture, "ctrl+alt+x"); err == nil {
		t.Fatal("a refused combination must be reported")
	}
	st := m.States()[0]
	if !st.Active || st.Combo != "ctrl+alt+v" || st.Err != nil {
		t.Fatalf("after a refused change: %+v", st)
	}
	if !reg.isActive("ctrl+alt+v") {
		t.Fatal("the working shortcut was released")
	}
}

func TestAFailedFirstSetRecordsWhy(t *testing.T) {
	reg := newFakeRegistrar()
	reg.refuse["ctrl+alt+v"] = true
	m, _ := newTestManager(reg)
	if err := m.Set(ActionCapture, "Alt+Ctrl+V"); err == nil {
		t.Fatal("expected an error")
	}
	st := m.States()[0]
	if st.Active || st.Combo != "ctrl+alt+v" || st.Err == nil {
		t.Fatalf("state = %+v", st)
	}
	// The other application let go: trying the same combination again works.
	delete(reg.refuse, "ctrl+alt+v")
	if err := m.Set(ActionCapture, "ctrl+alt+v"); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if st := m.States()[0]; !st.Active || st.Err != nil {
		t.Fatalf("after retry: %+v", st)
	}
}

func TestOneCombinationCannotServeTwoActions(t *testing.T) {
	reg := newFakeRegistrar()
	m, _ := newTestManager(reg)
	if err := m.Set(ActionCapture, "ctrl+alt+v"); err != nil {
		t.Fatal(err)
	}
	err := m.Set(ActionCaptureEdit, "ctrl+alt+v")
	if err == nil || !strings.Contains(err.Error(), ActionCapture.Label()) {
		t.Fatalf("err = %v, want it to name %q", err, ActionCapture.Label())
	}
}

func TestInvalidCombinationIsRecordedWithoutRegistering(t *testing.T) {
	reg := newFakeRegistrar()
	m, _ := newTestManager(reg)
	if err := m.Set(ActionCapture, "shift+v"); err == nil {
		t.Fatal("a shift-only combination must be refused")
	}
	if len(reg.active) != 0 {
		t.Fatalf("registered %v", reg.active)
	}
	if err := m.Set("paint", "ctrl+alt+v"); err == nil {
		t.Fatal("an unknown action must be refused")
	}
}

func TestHeldKeysActOnce(t *testing.T) {
	reg := newFakeRegistrar()
	m, pressed := newTestManager(reg)
	clock := time.Unix(1000, 0)
	m.now = func() time.Time { return clock }
	if err := m.Set(ActionCapture, "ctrl+alt+v"); err != nil {
		t.Fatal(err)
	}
	// Auto-repeat: a key-down every 30 ms for a second is one press.
	for i := 0; i < 33; i++ {
		reg.press(t, "ctrl+alt+v")
		clock = clock.Add(30 * time.Millisecond)
	}
	clock = clock.Add(pressDebounce)
	reg.press(t, "ctrl+alt+v")
	got := 0
	timeout := time.After(200 * time.Millisecond)
	for done := false; !done; {
		select {
		case <-pressed:
			got++
		case <-timeout:
			done = true
		}
	}
	if got != 2 {
		t.Fatalf("got %d presses, want 2", got)
	}
}

func TestCloseReleasesEverything(t *testing.T) {
	reg := newFakeRegistrar()
	m, _ := newTestManager(reg)
	_ = m.Set(ActionCapture, "ctrl+alt+v")
	_ = m.Set(ActionCaptureEdit, "ctrl+alt+e")
	m.Close()
	if len(reg.active) != 0 {
		t.Fatalf("still registered: %v", reg.active)
	}
}

func TestPauseReleasesUntilResume(t *testing.T) {
	reg := newFakeRegistrar()
	m, _ := newTestManager(reg)
	_ = m.Set(ActionCapture, "ctrl+alt+v")
	_ = m.Set(ActionCaptureEdit, "")
	m.Pause()
	m.Pause() // twice is once
	if reg.isActive("ctrl+alt+v") {
		t.Fatal("Pause kept the registration")
	}
	if st := m.States()[0]; !st.Active || st.Combo != "ctrl+alt+v" {
		t.Fatalf("paused state = %+v, want it still shown as the shortcut", st)
	}
	m.Resume()
	m.Resume()
	if !reg.isActive("ctrl+alt+v") {
		t.Fatal("Resume did not register again")
	}
	if st := m.States()[1]; st.Active || st.Combo != "" {
		t.Fatalf("an action without a shortcut gained one: %+v", st)
	}
}

func TestSetWhilePausedResumesFirst(t *testing.T) {
	reg := newFakeRegistrar()
	m, _ := newTestManager(reg)
	_ = m.Set(ActionCapture, "ctrl+alt+v")
	_ = m.Set(ActionCaptureEdit, "ctrl+alt+e")
	m.Pause()
	// The recorded combination is the other action's: still refused.
	if err := m.Set(ActionCaptureEdit, "ctrl+alt+v"); err == nil {
		t.Fatal("a paused shortcut's combination was given to another action")
	}
	if !reg.isActive("ctrl+alt+v") || !reg.isActive("ctrl+alt+e") {
		t.Fatalf("after Set: active = %v, want both back", reg.active)
	}
}

func TestResumeRecordsACombinationTakenMeanwhile(t *testing.T) {
	reg := newFakeRegistrar()
	m, _ := newTestManager(reg)
	_ = m.Set(ActionCapture, "ctrl+alt+v")
	m.Pause()
	reg.refuse["ctrl+alt+v"] = true // another application took it
	m.Resume()
	if st := m.States()[0]; st.Active || st.Err == nil {
		t.Fatalf("state = %+v, want inactive with the reason", st)
	}
}
