package app

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sync"
	"time"
)

// HLC is a Hybrid Logical Clock timestamp with total ordering across all peers.
type HLC struct {
	WallMS  uint64   `cbor:"1,keyasint"`
	Counter uint16   `cbor:"2,keyasint"`
	NodeID  [32]byte `cbor:"3,keyasint"`
}

// IsZero reports whether h is the uninitialized zero timestamp.
func (h HLC) IsZero() bool {
	return h.WallMS == 0 && h.Counter == 0 && h.NodeID == ([32]byte{})
}

// Compare returns -1 if h < other, 0 if equal, +1 if h > other.
func (h HLC) Compare(other HLC) int {
	if h.WallMS < other.WallMS {
		return -1
	}
	if h.WallMS > other.WallMS {
		return 1
	}
	if h.Counter < other.Counter {
		return -1
	}
	if h.Counter > other.Counter {
		return 1
	}
	return bytes.Compare(h.NodeID[:], other.NodeID[:])
}

// Bytes returns a fixed 42-byte big-endian canonical encoding of h.
func (h HLC) Bytes() [42]byte {
	var out [42]byte
	binary.BigEndian.PutUint64(out[0:8], h.WallMS)
	binary.BigEndian.PutUint16(out[8:10], h.Counter)
	copy(out[10:42], h.NodeID[:])
	return out
}

// HLCMax returns the greater of a and b.
func HLCMax(a, b HLC) HLC {
	if a.Compare(b) >= 0 {
		return a
	}
	return b
}

// HLCClock generates strictly monotonic local HLCs and validates/observes
// remote HLCs with bounded future-drift protection.
type HLCClock struct {
	mu      sync.Mutex
	nodeID  [32]byte
	wallMS  uint64
	counter uint16
	nowFn   func() time.Time
}

// NewHLCClock constructs a clock initialized from persisted state.
func NewHLCClock(nodeID [32]byte, initWallMS uint64, initCounter uint16) *HLCClock {
	return &HLCClock{
		nodeID:  nodeID,
		wallMS:  initWallMS,
		counter: initCounter,
		nowFn:   time.Now,
	}
}

func (c *HLCClock) currentWallMS() uint64 {
	ms := c.nowFn().UnixMilli()
	if ms < 0 {
		return 0
	}
	return uint64(ms)
}

// Now advances and returns the next local HLC timestamp.
func (c *HLCClock) Now() HLC {
	c.mu.Lock()
	defer c.mu.Unlock()

	pt := c.currentWallMS()
	if pt > c.wallMS {
		c.wallMS = pt
		c.counter = 0
	} else {
		if c.counter == ^uint16(0) {
			c.wallMS++
			c.counter = 0
		} else {
			c.counter++
		}
	}
	return HLC{
		WallMS:  c.wallMS,
		Counter: c.counter,
		NodeID:  c.nodeID,
	}
}

// ValidateRemote checks whether remote's wall clock is within the allowed
// future-drift ceiling (MaxSyncClockDriftMS) relative to local time.
func (c *HLCClock) ValidateRemote(remote HLC) error {
	if remote.IsZero() {
		return nil
	}
	nowMS := c.currentWallMS()
	maxAllowed := nowMS + uint64(MaxSyncClockDriftMS)
	if remote.WallMS > maxAllowed {
		return fmt.Errorf("remote HLC wall time %d exceeds local time %d by more than allowed drift", remote.WallMS, nowMS)
	}
	return nil
}

// Observe validates a remote HLC and advances the local logical frontier so
// subsequent local edits strictly order causally after remote. Because
// SyncClockForwardClampMS == MaxSyncClockDriftMS, every accepted remote HLC
// advances the clock faithfully without clamping below remote.
func (c *HLCClock) Observe(remote HLC) error {
	if remote.IsZero() {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	nowMS := c.currentWallMS()
	if remote.WallMS > nowMS+uint64(MaxSyncClockDriftMS) {
		return fmt.Errorf("remote HLC wall time %d exceeds local time %d by more than allowed drift", remote.WallMS, nowMS)
	}

	effWall := remote.WallMS
	switch {
	case nowMS > c.wallMS && nowMS > effWall:
		c.wallMS = nowMS
		c.counter = 0
	case effWall > c.wallMS:
		c.wallMS = effWall
		c.counter = remote.Counter
	case effWall == c.wallMS:
		if remote.Counter > c.counter {
			c.counter = remote.Counter
		}
	}
	return nil
}

// State returns the current persisted wall/counter pair.
func (c *HLCClock) State() (uint64, uint16) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.wallMS, c.counter
}
