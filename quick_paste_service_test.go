package main

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	coreapp "go-clipboard/internal/app"
	"go-clipboard/internal/wailsbridge"
)

// No production clipboard or platform hooks run during these tests.
func testPicker(t *testing.T) (*QuickPasteService, QuickPasteRequest) {
	t.Helper()
	t.Setenv("MAHPASTES_DATA_DIR", t.TempDir())
	db, err := coreapp.InitDB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec("INSERT INTO clips(filename,content_type,data,content_hash) VALUES('sample','text/plain',X'6869','hash')"); err != nil {
		t.Fatal(err)
	}
	app := &coreapp.App{}
	app.SetDB(db)
	s := newQuickPasteService(NewClipboardService(app), true)
	s.bridge = wailsbridge.NewForTesting()
	t.Cleanup(s.stop)
	s.write = func(clip coreapp.QuickPasteClip, data []byte, path string, direct bool) (uint64, error) {
		if clip.Mode != "text" || string(data) != "hi" || path != "" {
			return 0, errors.New("wrong payload")
		}
		return 100, nil
	}
	id := s.OpenQuickPaste().Session
	r := QuickPasteRequest{Session: id, Action: "search", Generation: 1}
	res, err := s.Request(r)
	if err != nil || len(res.Clips) != 1 {
		t.Fatalf("search: %+v %v", res, err)
	}
	r.Action = "choose"
	r.ID = res.Clips[0].ID
	return s, r
}

func TestQuickPasteDeliveryGuards(t *testing.T) {
	for _, scenario := range []string{"normal", "copy only", "lost focus", "held keys", "clipboard changed", "different window"} {
		t.Run(scenario, func(t *testing.T) {
			s, r := testPicker(t)
			var notices, sent int
			focused := true
			s.current.host.focused = func() bool { return focused }
			if scenario == "lost focus" {
				s.write = func(coreapp.QuickPasteClip, []byte, string, bool) (uint64, error) {
					focused = false
					return 100, nil
				}
			}
			s.current.host.paste = &quickPasteTarget{
				revision: func() uint64 {
					if scenario == "clipboard changed" {
						return 101
					}
					return 100
				},
				held: func() bool { return scenario == "held keys" },
				send: func(seq uint64) bool {
					if scenario == "different window" {
						return false
					}
					sent++
					return true
				},
				notice: func(string) { notices++ },
			}
			r.CopyOnly = scenario == "copy only"
			write := s.write
			s.write = func(c coreapp.QuickPasteClip, b []byte, path string, direct bool) (uint64, error) {
				if direct == r.CopyOnly {
					t.Error("wrong publication mode")
				}
				return write(c, b, path, direct)
			}
			if _, err := s.Request(r); err != nil {
				t.Fatal(err)
			}
			wantNotice := scenario == "held keys" || scenario == "clipboard changed" || scenario == "different window"
			if (sent == 1) != (scenario == "normal") || (notices == 1) != wantNotice {
				t.Fatalf("sent %d, notices %d", sent, notices)
			}
			if _, err := s.Request(r); !errors.Is(err, errQuickStale) {
				t.Fatal("replayed choice")
			}
			var uses int
			if err := s.app.DB().QueryRow("SELECT uses FROM quick_paste WHERE clip_id=?", r.ID).Scan(&uses); err != nil || uses != 1 {
				t.Fatalf("%d uses: %v", uses, err)
			}
		})
	}
}

func TestQuickPasteSessionGuardsAndRetry(t *testing.T) {
	s, r := testPicker(t)
	calls := 0
	write := s.write
	s.write = func(c coreapp.QuickPasteClip, b []byte, p string, direct bool) (uint64, error) {
		calls++
		if calls == 1 {
			return 0, errors.New("failed")
		}
		return write(c, b, p, direct)
	}
	for _, bad := range []QuickPasteRequest{
		{Session: r.Session - 1, Action: "choose", Generation: 1, ID: r.ID},
		{Session: r.Session, Action: "choose", Generation: 0, ID: r.ID},
		{Session: r.Session, Action: "choose", Generation: 1, ID: 99},
		{Session: r.Session, Action: "search", Generation: 1},
	} {
		if _, err := s.Request(bad); !errors.Is(err, errQuickStale) {
			t.Fatal("accepted stale request")
		}
	}
	if _, err := s.Request(r); err == nil || calls != 1 {
		t.Fatal("failed copy did not report an error")
	}
	if _, err := s.Request(r); err != nil || calls != 2 {
		t.Fatal("failed to retry", err)
	}
}

func TestQuickPasteDismissDuringWrite(t *testing.T) {
	s, r := testPicker(t)
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	var sent atomic.Bool
	s.current.host.paste = &quickPasteTarget{
		revision: func() uint64 { return 123 },
		held:     func() bool { return false },
		send:     func(uint64) bool { sent.Store(true); return true },
	}
	s.write = func(coreapp.QuickPasteClip, []byte, string, bool) (uint64, error) {
		close(entered)
		<-release
		return 123, nil
	}
	go func() { _, err := s.Request(r); done <- err }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("write not started")
	}
	if _, err := s.Request(r); !errors.Is(err, errQuickStale) {
		t.Fatal("double submit")
	}
	s.toggle(true)
	newer := s.OpenQuickPaste()
	close(release)
	if err := <-done; !errors.Is(err, errQuickStale) || sent.Load() {
		t.Fatal("late delivery", err)
	}
	if newer.Session == r.Session || s.current.host.info.Session != newer.Session {
		t.Fatal("closed newer picker")
	}
}

func TestQuickPasteSerializesWritersAcrossOpenings(t *testing.T) {
	s, first := testPicker(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	var clipboard atomic.Int32
	s.write = func(coreapp.QuickPasteClip, []byte, string, bool) (uint64, error) {
		call := calls.Add(1)
		if call == 1 {
			close(entered)
			<-release
		}
		clipboard.Store(call)
		return uint64(call), nil
	}
	oldDone := make(chan error, 1)
	go func() { _, err := s.Request(first); oldDone <- err }()
	<-entered
	s.toggle(true) // cancel the old session, even though its OS call is pending
	next := s.OpenQuickPaste()
	query := QuickPasteRequest{Session: next.Session, Action: "search", Generation: 1}
	rows, err := s.Request(query)
	if err != nil || len(rows.Clips) != 1 {
		close(release)
		t.Fatal(err)
	}
	query.Action, query.ID = "choose", rows.Clips[0].ID
	newDone := make(chan error, 1)
	go func() { _, err := s.Request(query); newDone <- err }()
	// Wait for the second session to enter preparation while writer one
	// remains blocked, without relying on an arbitrary scheduling delay.
	deadline := time.Now().Add(2 * time.Second)
	for {
		s.mu.Lock()
		started := s.current != nil && s.current.busy
		s.mu.Unlock()
		if started || calls.Load() > 1 || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if calls.Load() != 1 || s.publishMu.TryLock() {
		close(release)
		t.Fatal("overlapping publications")
	}
	close(release)
	if err := <-oldDone; !errors.Is(err, errQuickStale) {
		t.Fatal(err)
	}
	if err := <-newDone; err != nil {
		t.Fatal(err)
	}
	if clipboard.Load() != 2 {
		t.Fatal("canceled writer replaced the new selection")
	}
}

func TestQuickPasteExternalCopyBeforeWriterReturns(t *testing.T) {
	s, r := testPicker(t)
	revision := uint64(1)
	s.current.host.paste = &quickPasteTarget{
		revision: func() uint64 { return revision },
		held:     func() bool { return false },
		send:     func(uint64) bool { t.Fatal("unrelated content was pasted"); return false },
		notice:   func(string) {},
	}
	s.write = func(coreapp.QuickPasteClip, []byte, string, bool) (uint64, error) {
		published := revision + 1
		revision = published + 1 // external copy during writer cleanup
		return published, nil
	}
	if _, err := s.Request(r); err != nil {
		t.Fatal(err)
	}
}
