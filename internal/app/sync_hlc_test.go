package app

import (
	"testing"
	"time"
)

func testNodeID(b byte) [32]byte {
	var id [32]byte
	id[0] = b
	id[31] = b
	return id
}

func TestHLCClockMonotonicityAndOrder(t *testing.T) {
	fixed := time.UnixMilli(1_700_000_000_000)
	clk := NewHLCClock(testNodeID(1), 0, 0)
	clk.nowFn = func() time.Time { return fixed }

	a := clk.Now()
	b := clk.Now()
	c := clk.Now()

	if !(a.Compare(b) < 0 && b.Compare(c) < 0) {
		t.Fatalf("expected strictly increasing HLCs: %+v %+v %+v", a, b, c)
	}
	if a.WallMS != 1_700_000_000_000 || a.Counter != 0 || b.Counter != 1 || c.Counter != 2 {
		t.Fatalf("unexpected counters: %+v %+v %+v", a, b, c)
	}

	// Wall clock stepping backwards keeps logical time monotonic.
	fixed = fixed.Add(-10 * time.Second)
	d := clk.Now()
	if d.Compare(c) <= 0 {
		t.Fatalf("expected HLC monotonic on backwards wall clock: c=%+v d=%+v", c, d)
	}

	// Wall clock advancing resets counter.
	fixed = time.UnixMilli(1_700_000_005_000)
	e := clk.Now()
	if e.WallMS != 1_700_000_005_000 || e.Counter != 0 {
		t.Fatalf("expected reset counter on wall advance: %+v", e)
	}

	// NodeID breaks ties deterministically.
	x := HLC{WallMS: 100, Counter: 5, NodeID: testNodeID(1)}
	y := HLC{WallMS: 100, Counter: 5, NodeID: testNodeID(2)}
	if x.Compare(y) >= 0 || y.Compare(x) <= 0 {
		t.Fatalf("expected NodeID tiebreaker")
	}
}

func TestHLCClockObserveAndDriftGuard(t *testing.T) {
	now := time.UnixMilli(1_700_000_000_000)
	clk := NewHLCClock(testNodeID(1), 0, 0)
	clk.nowFn = func() time.Time { return now }

	// Slight future remote (+5s): Observe advances frontier so next Now() > remote.
	remoteNear := HLC{WallMS: uint64(now.Add(5 * time.Second).UnixMilli()), Counter: 3, NodeID: testNodeID(2)}
	if err := clk.Observe(remoteNear); err != nil {
		t.Fatalf("Observe near future: %v", err)
	}
	next := clk.Now()
	if next.Compare(remoteNear) <= 0 {
		t.Fatalf("expected next Now() (%+v) > remoteNear (%+v)", next, remoteNear)
	}

	// Moderate future remote (+5 min, within 10m drift cap): accepted and advances
	// local frontier faithfully so subsequent local ops strictly follow remote.
	remoteModerate := HLC{WallMS: uint64(now.Add(5 * time.Minute).UnixMilli()), Counter: 4, NodeID: testNodeID(2)}
	if err := clk.Observe(remoteModerate); err != nil {
		t.Fatalf("Observe +5m future: %v", err)
	}
	next2 := clk.Now()
	if next2.Compare(remoteModerate) <= 0 {
		t.Fatalf("expected next Now() (%+v) > remoteModerate (%+v)", next2, remoteModerate)
	}

	// Extreme future remote (+15 min > 10m drift cap): rejected by drift guard.
	remoteWild := HLC{WallMS: uint64(now.Add(15 * time.Minute).UnixMilli()), Counter: 0, NodeID: testNodeID(2)}
	if err := clk.Observe(remoteWild); err == nil {
		t.Fatalf("expected drift guard rejection for +15m remote HLC")
	}
}
