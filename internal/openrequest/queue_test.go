package openrequest

import (
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestQueueBuffersUntilTaken(t *testing.T) {
	q := NewQueue(time.Millisecond)
	q.Submit(Request{Files: []string{"/a", "/b"}, Activate: true})
	q.Submit(Request{Files: []string{"/b", "/c"}, URLs: []string{"mahpastes://show"}})

	got := q.Take()
	want := Request{Files: []string{"/a", "/b", "/c"}, URLs: []string{"mahpastes://show"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Take() = %#v, want %#v", got, want)
	}
	if again := q.Take(); !again.Empty() {
		t.Fatalf("second Take() = %#v, want empty", again)
	}
	// A file taken once may be opened again later.
	q.Submit(Request{Files: []string{"/a"}})
	if got := q.Take(); !reflect.DeepEqual(got.Files, []string{"/a"}) {
		t.Fatalf("resubmitted file lost: %#v", got)
	}
}

func TestQueueNotifiesOnceAfterBurst(t *testing.T) {
	q := NewQueue(30 * time.Millisecond)
	var notified atomic.Int32
	q.Attach(nil, func() { notified.Add(1) })

	for i := 0; i < 5; i++ {
		q.Submit(Request{Files: []string{"/f" + string(rune('0'+i))}})
		time.Sleep(5 * time.Millisecond)
	}
	waitFor(t, func() bool { return notified.Load() == 1 })
	time.Sleep(60 * time.Millisecond)
	if n := notified.Load(); n != 1 {
		t.Fatalf("burst produced %d notifications, want 1", n)
	}
	if got := q.Take(); len(got.Files) != 5 {
		t.Fatalf("Take() files = %v, want 5", got.Files)
	}
}

func TestQueueAnnouncesBacklogOnAttach(t *testing.T) {
	q := NewQueue(time.Millisecond)
	q.Submit(Request{Files: []string{"/cold-launch.png"}, Activate: true})

	var notified atomic.Int32
	q.Attach(nil, func() { notified.Add(1) })
	waitFor(t, func() bool { return notified.Load() == 1 })
}

func TestQueueActivatesImmediatelyOnlyWhenAsked(t *testing.T) {
	q := NewQueue(time.Hour)
	var activated atomic.Int32
	q.Attach(func() { activated.Add(1) }, func() {})

	q.Submit(Request{Activate: true}) // plain relaunch
	q.Submit(Request{Files: []string{"/x"}})
	q.Submit(Request{URLs: []string{"mahpastes://show"}, Activate: true})
	if n := activated.Load(); n != 2 {
		t.Fatalf("activated %d times, want 2", n)
	}
}

func TestQueueSkipsNotifyWhenTakenFirst(t *testing.T) {
	q := NewQueue(20 * time.Millisecond)
	var notified atomic.Int32
	q.Attach(nil, func() { notified.Add(1) })
	q.Submit(Request{Files: []string{"/x"}})
	q.Take()
	time.Sleep(50 * time.Millisecond)
	if n := notified.Load(); n != 0 {
		t.Fatalf("notified %d times for an already drained queue", n)
	}
}

func TestQueueCaps(t *testing.T) {
	q := NewQueue(time.Hour)
	files := make([]string, maxQueuedFiles+5)
	for i := range files {
		files[i] = "/f/" + time.Duration(i).String()
	}
	urls := make([]string, maxQueuedURLs+5)
	for i := range urls {
		urls[i] = "mahpastes://show"
	}
	q.Submit(Request{Files: files, URLs: urls})
	got := q.Take()
	if len(got.Files) != maxQueuedFiles || len(got.URLs) != maxQueuedURLs {
		t.Fatalf("caps not applied: %d files, %d urls", len(got.Files), len(got.URLs))
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met within 2s")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// Paste requests notify the frontend like any other work and collapse into one
// paste until the frontend takes them.
func TestQueuePasteClipboard(t *testing.T) {
	q := NewQueue(time.Millisecond)
	var notified atomic.Int32
	q.Attach(nil, func() { notified.Add(1) })

	q.Submit(Request{PasteClipboard: true, Activate: true})
	q.Submit(Request{PasteClipboard: true, Activate: true})
	waitFor(t, func() bool { return notified.Load() >= 1 })

	got := q.Take()
	if !got.PasteClipboard || len(got.Files) != 0 || len(got.URLs) != 0 {
		t.Fatalf("Take() = %#v, want one paste", got)
	}
	if again := q.Take(); again.PasteClipboard {
		t.Fatal("paste survived Take")
	}
}

// A paste and an edit of the clipboard before a drain are one paste that is
// then edited, in either order; an edit request never activates by itself
// unless it asks to.
func TestQueueEditClipboardWinsOverPaste(t *testing.T) {
	for _, order := range [][]Request{
		{{PasteClipboard: true}, {EditClipboard: true}},
		{{EditClipboard: true}, {PasteClipboard: true}},
	} {
		q := NewQueue(time.Millisecond)
		var activated atomic.Int32
		q.Attach(func() { activated.Add(1) }, func() {})
		for _, r := range order {
			q.Submit(r)
		}
		got := q.Take()
		if !got.PasteClipboard || !got.EditClipboard {
			t.Fatalf("Take() = %#v, want one paste to edit", got)
		}
		if activated.Load() != 0 {
			t.Fatal("a request without Activate brought the window forward")
		}
		if again := q.Take(); again.PasteClipboard || again.EditClipboard {
			t.Fatalf("edit survived Take: %#v", again)
		}
	}
}

// A second launch can reach the instance socket while the first is still
// starting (a login start, the user clicking the shortcut meanwhile): the
// request is acknowledged, so its activation must not be lost.
func TestQueueReplaysRelaunchActivationRequestedBeforeAttach(t *testing.T) {
	q := NewQueue(time.Millisecond)
	q.SubmitRelaunch(Request{Activate: true})

	var activated atomic.Int32
	q.Attach(func() { activated.Add(1) }, nil)
	if got := activated.Load(); got != 1 {
		t.Fatalf("activations after Attach = %d, want 1", got)
	}
	// Replayed once, not on every later Attach.
	q.Attach(func() { activated.Add(1) }, nil)
	if got := activated.Load(); got != 1 {
		t.Fatalf("activations after a second Attach = %d, want 1", got)
	}
}

// This process's own start requests never raise at Attach, and neither does
// a relaunch that asked for no activation (--hidden).
func TestQueueDoesNotActivateOnAttachUnasked(t *testing.T) {
	q := NewQueue(time.Millisecond)
	q.Submit(Request{Files: []string{"/a"}, Activate: true})
	q.SubmitRelaunch(Request{Files: []string{"/b"}})

	var activated atomic.Int32
	q.Attach(func() { activated.Add(1) }, nil)
	if got := activated.Load(); got != 0 {
		t.Fatalf("activations = %d, want 0", got)
	}
}

// A hidden start hides once its page has loaded. A relaunch that reached the
// socket before the window existed was acknowledged: its activation is
// replayed at Attach and the later hide must not undo it.
func TestQueueHideSkippedAfterRelaunchBeforeAttach(t *testing.T) {
	q := NewQueue(time.Millisecond)
	q.SubmitRelaunch(Request{Activate: true})
	var shown, hidden atomic.Int32
	q.Attach(func() { shown.Add(1) }, nil)
	q.HideUnlessAsked(func() { hidden.Add(1) })
	if shown.Load() != 1 || hidden.Load() != 0 {
		t.Fatalf("shown %d, hidden %d; want 1, 0", shown.Load(), hidden.Load())
	}
}

// The same for a request that arrives after Attach but before the page has
// loaded, and for a file open on a cold launch (Submit before Attach), whose
// window shows by itself.
func TestQueueHideSkippedAfterActivationBeforeLoad(t *testing.T) {
	for name, early := range map[string]bool{"before Attach": true, "after Attach": false} {
		t.Run(name, func(t *testing.T) {
			q := NewQueue(time.Millisecond)
			var hidden atomic.Int32
			if early {
				q.Submit(Request{Files: []string{"/a"}, Activate: true})
			}
			q.Attach(func() {}, nil)
			if !early {
				q.Submit(Request{Activate: true})
			}
			q.HideUnlessAsked(func() { hidden.Add(1) })
			if hidden.Load() != 0 {
				t.Fatal("hid a window a request had asked for")
			}
		})
	}
}

// Nobody asked: the hidden start hides. Requests without Activate (this
// process's own --hidden arguments, a --hidden handoff) do not count.
func TestQueueHidesWhenNoActivationAsked(t *testing.T) {
	q := NewQueue(time.Millisecond)
	q.Submit(Request{Files: []string{"/a"}})
	q.Attach(func() {}, nil)
	q.SubmitRelaunch(Request{Files: []string{"/b"}})
	var hidden atomic.Int32
	q.HideUnlessAsked(func() { hidden.Add(1) })
	if hidden.Load() != 1 {
		t.Fatalf("hidden %d times, want 1", hidden.Load())
	}
}

// An activation racing the hide is never followed by it: either the hide is
// skipped, or the show comes after the hide.
func TestQueueActivationNeverFollowedByHide(t *testing.T) {
	for i := 0; i < 200; i++ {
		q := NewQueue(time.Millisecond)
		var mu sync.Mutex
		var order []string
		record := func(s string) func() {
			return func() { mu.Lock(); order = append(order, s); mu.Unlock() }
		}
		q.Attach(record("show"), nil)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); q.SubmitRelaunch(Request{Activate: true}) }()
		go func() { defer wg.Done(); q.HideUnlessAsked(record("hide")) }()
		wg.Wait()
		if order[len(order)-1] != "show" {
			t.Fatalf("run %d: order %v ends hidden", i, order)
		}
	}
}
