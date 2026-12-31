package app

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRunBrowseConsumerExitsOnImmediateBrowseFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var wg sync.WaitGroup
	entries := make(chan string, 4)

	errCh := make(chan error, 1)
	runBrowseConsumer(
		ctx,
		&wg,
		entries,
		func(ctx context.Context, ch chan string) error {
			// Simulate zeroconf.Browse returning an error immediately WITHOUT closing ch.
			return errors.New("multicast bind failed")
		},
		func(s string) {},
		func(err error) { errCh <- err },
	)

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(1 * time.Second):
		t.Fatal("consumer goroutine deadlocked after immediate browse failure")
	}

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("expected browse error")
		}
	default:
		t.Fatal("expected onBrowseErr to be called")
	}
}

func TestRunBrowseConsumerDrainsBlockedProducerOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	var wg sync.WaitGroup
	entries := make(chan string) // unbuffered: producer blocks until consumer receives
	producerReady := make(chan struct{})
	var callbacksAfterCancel atomic.Int32

	runBrowseConsumer(
		ctx,
		&wg,
		entries,
		func(ctx context.Context, ch chan string) error {
			close(producerReady)
			<-ctx.Done()
			// Simulate zeroconf's recv goroutine attempting an unconditional send
			// to entries right as ctx is canceled.
			ch <- "late-entry-1"
			ch <- "late-entry-2"
			return nil
		},
		func(s string) {
			if ctx.Err() != nil {
				callbacksAfterCancel.Add(1)
			}
		},
		nil,
	)

	<-producerReady
	cancel()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(1 * time.Second):
		t.Fatal("shutdown deadlocked while producer was blocked sending to entries")
	}

	if got := callbacksAfterCancel.Load(); got != 0 {
		t.Fatalf("expected 0 callbacks after cancel, got %d", got)
	}
}
