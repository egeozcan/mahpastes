package main

import (
	"context"
	"errors"
	"log"
	"runtime"
	"sync"
	"time"

	coreapp "go-clipboard/internal/app"
	"go-clipboard/internal/cliputil"
	"go-clipboard/internal/wailsbridge"
)

// The OS chooses the target at shortcut time. The page can select only a
// result of its current query, never supply content, a program or keys.
// QuickPasteRequest identifies a picker interaction within one opening.
type QuickPasteRequest struct {
	Action     string `json:"action"`
	Session    int    `json:"session"`
	Generation int    `json:"generation"`
	Query      string `json:"query"`
	ID         int64  `json:"id"`
	Format     string `json:"format,omitempty"`
	CopyOnly   bool   `json:"copy_only"`
}

// QuickPasteResponse carries results or one lazy thumbnail.
type QuickPasteResponse struct {
	Clips     []coreapp.QuickPasteClip `json:"clips,omitempty"`
	More      bool                     `json:"more,omitempty"`
	Options   []PasteOption            `json:"options,omitempty"`
	Thumbnail string                   `json:"thumbnail,omitempty"`
}

// QuickPasteInfo labels the destination and copy fallback for one opening.
type QuickPasteInfo struct {
	Raise    bool   `json:"raise"`
	Session  int    `json:"session"`
	Platform string `json:"platform"`
	Target   string `json:"target"`
	Hint     string `json:"hint"`
}

type quickHost struct {
	info    QuickPasteInfo
	show    func(QuickPasteInfo)
	focused func() bool
	close   func(restore bool)
	paste   *quickPasteTarget // nil for copy-only sessions
}

// Platform checks immediately before dispatch are also required inside send.
type quickPasteTarget struct {
	revision func() uint64
	held     func() bool
	send     func(revision uint64) bool
	notice   func(string)
}

type quickSession struct {
	ctx         context.Context
	cancel      context.CancelFunc
	host        quickHost
	generation  int
	queryCancel context.CancelFunc
	rows        []coreapp.QuickPasteClip
	busy        bool
}

// QuickPasteService owns a single picker and serializes its clipboard writes.
type QuickPasteService struct {
	app      *coreapp.App
	bridge   *wailsbridge.Bridge
	headless bool

	mu        sync.Mutex
	next      int
	current   *quickSession
	stopped   bool
	publishMu *sync.Mutex
	write     func(coreapp.QuickPasteClip, []byte, string, bool) (uint64, error)
}

func newQuickPasteService(clipboard *ClipboardService, headless bool) *QuickPasteService {
	return &QuickPasteService{app: clipboard.app, headless: headless, publishMu: &clipboard.publishMu, write: publishQuickPaste}
}

func writeQuickPaste(clip coreapp.QuickPasteClip, data []byte, path string) error {
	switch clip.Mode {
	case "text":
		return cliputil.WriteText(string(data))
	case "image":
		return copyImageContents(clip.Type, data)
	default:
		return copyFilesToClipboard([]string{path})
	}
}

func (s *QuickPasteService) dialogHost() quickHost {
	return quickHost{
		show:    func(info QuickPasteInfo) { s.bridge.Emit("quick-paste:show", info) },
		close:   func(bool) { s.bridge.Emit("quick-paste:hide", s.next) },
		focused: func() bool { return true },
	}
}

// OpenQuickPaste is the settings preview. Only a physical global shortcut can
// request paste into another application.
func (s *QuickPasteService) OpenQuickPaste() QuickPasteInfo { return s.toggle(false) }

func (s *QuickPasteService) toggle(shortcut bool) QuickPasteInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return QuickPasteInfo{}
	}
	if s.current != nil {
		s.closeLocked(true)
		return QuickPasteInfo{}
	}
	host := s.dialogHost()
	if !s.headless {
		host = s.platformHost(shortcut)
	}
	s.next++
	host.info.Session = s.next
	host.info.Platform = runtime.GOOS
	ctx, cancel := context.WithCancel(context.Background())
	s.current = &quickSession{ctx: ctx, cancel: cancel, host: host}
	if s.headless {
		// In wails dev the invisible webview and the test browser both
		// receive runtime events. Open only in the requesting page.
		return host.info
	}
	host.show(host.info)
	return QuickPasteInfo{}
}

func (s *QuickPasteService) closeLocked(restore bool) {
	q := s.current
	s.current = nil
	q.cancel()
	q.host.close(restore)
}

func (s *QuickPasteService) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopped = true
	if s.current != nil {
		s.current.cancel()
		s.current = nil
	}
}

var errQuickStale = errors.New("Quick Paste selection is out of date.")

// Request is shared by the Wails dialog and macOS panel. Bound calls can
// arrive out of order, even after the page has discarded their promises.
func (s *QuickPasteService) Request(r QuickPasteRequest) (QuickPasteResponse, error) {
	var out QuickPasteResponse
	s.mu.Lock()
	defer s.mu.Unlock()
	q := s.current
	if q == nil || q.host.info.Session != r.Session {
		return out, errQuickStale
	}
	switch r.Action {
	case "cancel", "blur":
		s.closeLocked(r.Action == "cancel")
		return out, nil
	}
	if q.busy {
		return out, errQuickStale
	}
	if r.Action == "search" {
		if r.Generation <= q.generation {
			return out, errQuickStale
		}
		if q.queryCancel != nil {
			q.queryCancel()
		}
		ctx, cancel := context.WithCancel(q.ctx)
		q.generation, q.queryCancel, q.rows = r.Generation, cancel, nil
		s.mu.Unlock()
		rows, err := s.app.QuickPasteSearch(ctx, r.Query)
		s.mu.Lock()
		if ctx.Err() != nil {
			return out, errQuickStale
		}
		if err != nil {
			return out, err
		}
		out.More = len(rows) > coreapp.QuickPasteLimit
		q.rows = rows[:min(len(rows), coreapp.QuickPasteLimit)]
		out.Clips = q.rows
		return out, nil
	}
	if r.Generation != q.generation {
		return out, errQuickStale
	}
	var pick coreapp.QuickPasteClip
	for _, clip := range q.rows {
		if clip.ID == r.ID {
			pick = clip
			break
		}
	}
	if pick.ID == 0 {
		return out, errQuickStale
	}
	switch r.Action {
	case "formats":
		if err := canFormat(pick); err != nil {
			return out, err
		}
		s.mu.Unlock()
		data, _, err := s.app.QuickPastePayload(q.ctx, pick)
		if err == nil {
			var list pasteFormats
			list, err = pasteChoices([]pasteSource{{pick.Type, data}})
			out.Options = list.options()
		}
		s.mu.Lock()
		if q.ctx.Err() != nil || q.generation != r.Generation {
			return QuickPasteResponse{}, errQuickStale
		}
		return out, err
	case "thumb":
		s.mu.Unlock()
		out.Thumbnail = s.app.QuickPasteThumbnail(q.ctx, pick)
		s.mu.Lock()
		if q.ctx.Err() != nil || q.generation != r.Generation {
			return QuickPasteResponse{}, errQuickStale
		}
		return out, nil
	case "pin", "choose":
		q.busy = true
		defer func() { q.busy = false }()
		if r.Action == "pin" {
			rows := q.rows
			s.mu.Unlock()
			err := s.app.QuickPastePin(q.ctx, pick, rows...)
			s.mu.Lock()
			return out, err
		}
		return out, s.chooseLocked(q, pick, r.CopyOnly, r.Format)
	default:
		return out, errQuickStale
	}
}

// Drop the lock around preparation, OS clipboard calls and the modifier wait
// so Escape, blur and a second invocation can still cancel delivery.
func (s *QuickPasteService) chooseLocked(q *quickSession, clip coreapp.QuickPasteClip, copyOnly bool, format string) error {
	target := q.host.paste
	if copyOnly {
		target = nil
	}
	s.mu.Unlock()
	rev, err := s.publish(q, clip, target != nil, format)
	if err == nil && target != nil {
		deadline := time.Now().Add(400 * time.Millisecond)
		for q.ctx.Err() == nil && target.held() && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
	}
	s.mu.Lock()
	if err != nil {
		return err
	}
	if q.ctx.Err() != nil {
		return errQuickStale
	}
	focused := q.host.focused()
	s.closeLocked(focused)
	if target != nil && focused {
		if rev == 0 {
			target.notice("Couldn’t verify clipboard contents. Nothing was pasted.")
		} else if rev != target.revision() {
			target.notice("Clipboard changed. Nothing was pasted.")
		} else if target.held() || !target.send(rev) {
			target.notice("Clip copied. Paste manually in the destination.")
		}
	}
	s.mu.Unlock()
	if err := s.app.RecordQuickPaste(clip); err != nil {
		log.Printf("quick paste usage: %v", err)
	}
	s.mu.Lock()
	return nil
}

// A canceled OS call may finish after another opening. Queue the next
// selection behind it, then validate that selection on the latest snapshot.
// Writers return the revision they published, never a later observation.
func (s *QuickPasteService) publish(q *quickSession, clip coreapp.QuickPasteClip, direct bool, format string) (uint64, error) {
	s.publishMu.Lock()
	defer s.publishMu.Unlock()
	if format != "" {
		if err := canFormat(clip); err != nil {
			return 0, err
		}
	}
	data, path, err := s.app.QuickPastePayload(q.ctx, clip)
	if err != nil {
		return 0, err
	}
	if format != "" {
		result, err := convertPaste([]pasteSource{{clip.Type, data}}, format)
		if err != nil {
			return 0, err
		}
		if err = s.app.CheckQuickPaste(q.ctx, clip); err != nil {
			return 0, err
		}
		clip, data = result.clip(), result.data
	}
	if !q.host.focused() || q.ctx.Err() != nil {
		return 0, errQuickStale
	}
	rev, err := s.write(clip, data, path, direct)
	if err != nil {
		return 0, errors.New("Could not copy this clip. Try again or copy it from the gallery.")
	}
	return rev, nil
}

func canFormat(clip coreapp.QuickPasteClip) error {
	if clip.Size > pasteInputLimit {
		return errPasteLarge
	}
	if clip.Mode == "file" {
		return errors.New("Choose HTML, JSON, a web URL or a supported image.")
	}
	return nil
}
