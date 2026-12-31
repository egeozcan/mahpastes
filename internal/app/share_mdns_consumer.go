package app

import (
	"context"
	"sync"
)

// runBrowseConsumer runs a zeroconf-style browse function alongside a consumer
// goroutine without assuming browseFn closes entries on early error return.
// On cancellation it continues draining entries until browseDone closes (while
// suppressing onEntry callbacks) so a producer blocked sending to a full
// entries channel can always exit cleanly without deadlocking shutdown.
func runBrowseConsumer[T any](
	ctx context.Context,
	wg *sync.WaitGroup,
	entries chan T,
	browseFn func(context.Context, chan T) error,
	onEntry func(T),
	onBrowseErr func(error),
) {
	browseDone := make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		for {
			select {
			case entry, ok := <-entries:
				if !ok {
					return
				}
				if ctx.Err() == nil {
					onEntry(entry)
				}
			case <-browseDone:
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		defer close(browseDone)
		if err := browseFn(ctx, entries); err != nil && onBrowseErr != nil {
			onBrowseErr(err)
		}
	}()
}
