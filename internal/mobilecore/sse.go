package mobilecore

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"go-clipboard/internal/bridgeiface"
)

// SSEBroker broadcasts backend events to local mobile UI subscribers over SSE.
type SSEBroker struct {
	mu        sync.RWMutex
	channels  map[chan string]struct{}
	closed    chan struct{}
	closeOnce sync.Once
}

func NewSSEBroker() *SSEBroker {
	return &SSEBroker{
		channels: make(map[chan string]struct{}),
		closed:   make(chan struct{}),
	}
}

func (b *SSEBroker) Emit(name string, data ...any) {
	var payload []byte
	if len(data) == 1 {
		payload, _ = json.Marshal(data[0])
	} else {
		payload, _ = json.Marshal(data)
	}
	frame := fmt.Sprintf("event: %s\ndata: %s\n\n", name, payload)

	b.mu.RLock()
	defer b.mu.RUnlock()
	for ch := range b.channels {
		select {
		case ch <- frame:
		default:
		}
	}
}

func (b *SSEBroker) On(name string, cb func(data ...any)) {}

func (b *SSEBroker) Shutdown() {
	b.closeOnce.Do(func() { close(b.closed) })
}

func (b *SSEBroker) register(ch chan string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	select {
	case <-b.closed:
		return false
	default:
	}
	if len(b.channels) >= 16 {
		return false
	}
	b.channels[ch] = struct{}{}
	return true
}

func (b *SSEBroker) unregister(ch chan string) {
	b.mu.Lock()
	delete(b.channels, ch)
	b.mu.Unlock()
	close(ch)
}

func (b *SSEBroker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	auth := bridgeiface.SSEAuthFrom(r.Context())

	ch := make(chan string, 64)
	if !b.register(ch) {
		http.Error(w, "too many event streams", http.StatusServiceUnavailable)
		return
	}
	defer b.unregister(ch)

	_ = http.NewResponseController(w).SetReadDeadline(time.Time{})

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	_, _ = fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()

	for {
		select {
		case frame := <-ch:
			_, _ = fmt.Fprint(w, frame)
			flusher.Flush()
		case <-ping.C:
			if auth != nil && auth.Revalidate != nil && !auth.Revalidate() {
				return
			}
			_, _ = fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case <-b.closed:
			return
		case <-r.Context().Done():
			return
		}
	}
}
