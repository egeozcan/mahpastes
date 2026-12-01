//go:build windows || (linux && cgo)

package globalshortcut

import (
	"errors"
	"sync"

	"golang.design/x/hotkey"
)

// registerLibraryHotkey registers hk and forwards its key-downs to press
// until it is unregistered.
func registerLibraryHotkey(hk *hotkey.Hotkey, press func()) (func(), error) {
	if err := hk.Register(); err != nil {
		return nil, errors.New("the combination is already in use by another application")
	}
	keydown := hk.Keydown()
	go func() {
		for range keydown {
			press()
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() { _ = hk.Unregister() }) // closes keydown, ending the goroutine
	}, nil
}
