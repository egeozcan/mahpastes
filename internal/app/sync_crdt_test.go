package app

import (
	"crypto/sha256"
	"math/rand/v2"
	"strings"
	"testing"
)

func makeTestItem(uid byte, node byte, wallMS uint64, body string, filename string) SyncItemState {
	var itemUID [16]byte
	itemUID[0] = uid
	nid := testNodeID(node)
	hlc := HLC{WallMS: wallMS, Counter: 0, NodeID: nid}
	hash := sha256.Sum256([]byte(body))
	s := SyncItemState{
		ItemUID:     itemUID,
		CreatedAt:   int64(wallMS / 1000),
		ContentHash: hash,
		ContentType: "text/plain",
		ContentSize: uint64(len(body)),
		ContentHLC:  hlc,
		ContentVC:   map[string]uint64{DeriveSyncPeerPrefixHex(nid): 1},
		Filename:    filename,
		FilenameHLC: hlc,
		ArchivedHLC: hlc,
		ExpiresHLC:  hlc,
		RelSubtags: map[string]SyncSubtagMembership{
			"": {Present: true, HLC: hlc},
		},
	}
	s.Normalize()
	return s
}

func TestMergeItemFastForwardNoConflict(t *testing.T) {
	syncID := []byte("0123456789abcdef")
	base := makeTestItem(1, 1, 1000, "v0", "note.txt")

	// Peer A makes two offline edits: {A:1} -> {A:3}.
	edited := base.Clone()
	nidA := testNodeID(1)
	edited.ContentHash = sha256.Sum256([]byte("v2"))
	edited.ContentSize = 2
	edited.ContentHLC = HLC{WallMS: 3000, NodeID: nidA}
	edited.ContentVC[DeriveSyncPeerPrefixHex(nidA)] = 3
	edited.Normalize()

	res := MergeItemState(syncID, base, edited)
	if res.ConflictCopy != nil {
		t.Fatalf("fast-forward must not create conflict copy")
	}
	if !res.Changed || !res.ContentChanged {
		t.Fatalf("expected Changed and ContentChanged")
	}
	if res.Merged.ContentHash != edited.ContentHash {
		t.Fatalf("expected merged content to fast-forward to v2")
	}

	// Reverse direction (local already ahead) is a no-op.
	res2 := MergeItemState(syncID, edited, base)
	if res2.ConflictCopy != nil || res2.Changed || res2.ContentChanged {
		t.Fatalf("expected no-op when local dominates remote: %+v", res2)
	}
}

func TestMergeItemConcurrentIdenticalBytesNoConflict(t *testing.T) {
	syncID := []byte("0123456789abcdef")
	base := makeTestItem(1, 1, 1000, "v0", "note.txt")

	nidA, nidB := testNodeID(1), testNodeID(2)
	a := base.Clone()
	a.ContentHash = sha256.Sum256([]byte("same-edit"))
	a.ContentSize = 9
	a.ContentHLC = HLC{WallMS: 2000, NodeID: nidA}
	a.ContentVC[DeriveSyncPeerPrefixHex(nidA)] = 2

	b := base.Clone()
	b.ContentHash = sha256.Sum256([]byte("same-edit"))
	b.ContentSize = 9
	b.ContentHLC = HLC{WallMS: 2500, NodeID: nidB}
	b.ContentVC[DeriveSyncPeerPrefixHex(nidB)] = 1

	resAB := MergeItemState(syncID, a, b)
	resBA := MergeItemState(syncID, b, a)
	if resAB.ConflictCopy != nil || resBA.ConflictCopy != nil {
		t.Fatalf("identical concurrent edits must not create conflict copy")
	}
	hAB, _ := resAB.Merged.StateHash()
	hBA, _ := resBA.Merged.StateHash()
	if hAB != hBA {
		t.Fatalf("merge not commutative for identical concurrent edits")
	}
}

func TestMergeItemConcurrentDivergent3WayConvergence(t *testing.T) {
	syncID := []byte("0123456789abcdef")
	base := makeTestItem(7, 1, 1_700_000_000_000, "base", "notes.md")

	nidA, nidB, nidC := testNodeID(1), testNodeID(2), testNodeID(3)
	mkEdit := func(nid [32]byte, wallMS uint64, body string, cur uint64) SyncItemState {
		s := base.Clone()
		s.ContentHash = sha256.Sum256([]byte(body))
		s.ContentSize = uint64(len(body))
		s.ContentHLC = HLC{WallMS: wallMS, NodeID: nid}
		s.ContentVC[DeriveSyncPeerPrefixHex(nid)] = cur
		s.Normalize()
		return s
	}

	r1 := mkEdit(nidA, 1_700_000_010_000, "edit-A", 2)
	r2 := mkEdit(nidB, 1_700_000_020_000, "edit-B", 1)
	r3 := mkEdit(nidC, 1_700_000_030_000, "edit-C", 1)

	// Simulate merging (r1, r2, r3) in ALL 6 permutations into an item store.
	apply := func(store map[[16]byte]SyncItemState, incoming SyncItemState) {
		if existing, ok := store[incoming.ItemUID]; !ok {
			store[incoming.ItemUID] = incoming
		} else {
			res := MergeItemState(syncID, existing, incoming)
			store[incoming.ItemUID] = res.Merged
			if res.ConflictCopy != nil {
				cc := *res.ConflictCopy
				if prev, ok := store[cc.ItemUID]; ok {
					store[cc.ItemUID] = MergeItemState(syncID, prev, cc).Merged
				} else {
					store[cc.ItemUID] = cc
				}
			}
		}
	}

	perms := [][]SyncItemState{
		{r1, r2, r3},
		{r1, r3, r2},
		{r2, r1, r3},
		{r2, r3, r1},
		{r3, r1, r2},
		{r3, r2, r1},
	}

	var refDigest [32]byte
	for idx, perm := range perms {
		store := map[[16]byte]SyncItemState{}
		for _, s := range perm {
			apply(store, s)
		}
		if len(store) != 3 {
			t.Fatalf("perm %d: expected 3 items (1 winner + 2 conflict copies), got %d", idx, len(store))
		}
		winner := store[base.ItemUID]
		if winner.ContentHash != r3.ContentHash {
			t.Fatalf("perm %d: expected r3 to win on original item", idx)
		}
		// Check deterministic conflict filename format.
		conflictCount := 0
		var hashes [][32]byte
		for uid, it := range store {
			h, err := it.StateHash()
			if err != nil {
				t.Fatalf("StateHash: %v", err)
			}
			hashes = append(hashes, h)
			if uid != base.ItemUID {
				conflictCount++
				if !strings.HasPrefix(it.Filename, "notes (conflict ") || !strings.HasSuffix(it.Filename, ").md") {
					t.Errorf("unexpected conflict filename: %q", it.Filename)
				}
			}
		}
		if conflictCount != 2 {
			t.Fatalf("expected 2 conflict copies, got %d", conflictCount)
		}
		digest := XORStateDigest(hashes)
		if idx == 0 {
			refDigest = digest
		} else if digest != refDigest {
			t.Fatalf("perm %d diverged from perm 0 digest", idx)
		}
	}
}

func TestMergeItemEditWinsOverConcurrentDelete(t *testing.T) {
	syncID := []byte("0123456789abcdef")
	base := makeTestItem(3, 1, 1000, "v0", "doc.txt")

	nidA, nidB := testNodeID(1), testNodeID(2)

	// Peer A deletes base (observing {A:1}) at T=5000 (later wall time!).
	delA := base.Clone()
	delA.DeleteHLC = HLC{WallMS: 5000, NodeID: nidA}
	delA.DeleteVC = CloneVC(base.ContentVC)
	delA.Normalize()
	if !delA.Deleted {
		t.Fatalf("expected delA to be deleted")
	}

	// Offline Peer B edits content at T=2000 (earlier wall time, concurrent with delete!).
	editB := base.Clone()
	editB.ContentHash = sha256.Sum256([]byte("important offline edit"))
	editB.ContentSize = 22
	editB.ContentHLC = HLC{WallMS: 2000, NodeID: nidB}
	editB.ContentVC[DeriveSyncPeerPrefixHex(nidB)] = 1
	editB.Normalize()

	resAB := MergeItemState(syncID, delA, editB)
	resBA := MergeItemState(syncID, editB, delA)
	if resAB.Merged.Deleted || resBA.Merged.Deleted {
		t.Fatalf("concurrent content edit must win over delete")
	}
	if resAB.Merged.ContentHash != editB.ContentHash {
		t.Fatalf("expected edited content to survive")
	}
	hAB, _ := resAB.Merged.StateHash()
	hBA, _ := resBA.Merged.StateHash()
	if hAB != hBA {
		t.Fatalf("edit-vs-delete merge not commutative")
	}

	// Now Peer A observes B's edit and deletes it (DeleteVC dominates ContentVC): delete wins!
	delAfter := resAB.Merged.Clone()
	delAfter.DeleteHLC = HLC{WallMS: 6000, NodeID: nidA}
	delAfter.DeleteVC = CloneVC(delAfter.ContentVC)
	delAfter.Normalize()
	if !delAfter.Deleted {
		t.Fatalf("delete after observing edit must win")
	}
	resFinal := MergeItemState(syncID, editB, delAfter)
	if !resFinal.Merged.Deleted {
		t.Fatalf("expected delete to propagate to Peer B")
	}
}

func TestMergeItemIndependentFieldMerges(t *testing.T) {
	syncID := []byte("0123456789abcdef")
	base := makeTestItem(5, 1, 1000, "body", "old.txt")

	nidA, nidB := testNodeID(1), testNodeID(2)

	// Peer A renames + adds metadata "author" + adds subtag "urgent".
	a := base.Clone()
	hA := HLC{WallMS: 2000, NodeID: nidA}
	a.Filename = "renamed.txt"
	a.FilenameHLC = hA
	a.Metadata = map[string]SyncMetaEntry{"author": {Value: "alice", HLC: hA}}
	a.RelSubtags["urgent"] = SyncSubtagMembership{Present: true, HLC: hA}
	a.Normalize()

	// Peer B archives + adds metadata "project" + adds subtag "review".
	b := base.Clone()
	hB := HLC{WallMS: 2100, NodeID: nidB}
	b.IsArchived = true
	b.ArchivedHLC = hB
	b.Metadata = map[string]SyncMetaEntry{"project": {Value: "mahpastes", HLC: hB}}
	b.RelSubtags["review"] = SyncSubtagMembership{Present: true, HLC: hB}
	b.Normalize()

	res := MergeItemState(syncID, a, b)
	if res.ConflictCopy != nil {
		t.Fatalf("field-only merges must not create conflict copy")
	}
	m := res.Merged
	if m.Filename != "renamed.txt" || !m.IsArchived {
		t.Fatalf("expected both rename and archive: fn=%q arch=%v", m.Filename, m.IsArchived)
	}
	liveMeta := m.LiveMetadata()
	if liveMeta["author"] != "alice" || liveMeta["project"] != "mahpastes" {
		t.Fatalf("expected merged metadata, got %+v", liveMeta)
	}
	if !m.RelSubtags["urgent"].Present || !m.RelSubtags["review"].Present {
		t.Fatalf("expected both subtags present, got %+v", m.RelSubtags)
	}
}

func TestMergeItemRandomizedProperties(t *testing.T) {
	syncID := []byte("fedcba9876543210")
	rng := rand.New(rand.NewPCG(42, 99))

	genState := func(peerIdx byte) SyncItemState {
		base := makeTestItem(9, 1, 1000, "initial", "file.txt")
		nid := testNodeID(peerIdx)
		h := HLC{WallMS: uint64(2000 + rng.IntN(5000)), Counter: uint16(rng.IntN(5)), NodeID: nid}
		if rng.IntN(2) == 0 {
			base.Filename = "f" + string(rune('A'+peerIdx)) + ".txt"
			base.FilenameHLC = h
		}
		if rng.IntN(2) == 0 {
			base.IsArchived = true
			base.ArchivedHLC = h
		}
		if rng.IntN(2) == 0 {
			base.Metadata = map[string]SyncMetaEntry{
				"k1": {Value: string(rune('a' + peerIdx)), Deleted: rng.IntN(3) == 0, HLC: h},
			}
		}
		if rng.IntN(2) == 0 {
			base.RelSubtags["sub"+string(rune('0'+peerIdx))] = SyncSubtagMembership{Present: rng.IntN(2) == 0, HLC: h}
		}
		if rng.IntN(2) == 0 {
			base.ContentHash = sha256.Sum256([]byte{peerIdx, byte(rng.IntN(255))})
			base.ContentHLC = h
			base.ContentVC[DeriveSyncPeerPrefixHex(nid)] = base.ContentVC[DeriveSyncPeerPrefixHex(nid)] + 1
		}
		base.Normalize()
		return base
	}

	for iter := 0; iter < 50; iter++ {
		a := genState(1)
		b := genState(2)
		// Commutativity.
		ab := MergeItemState(syncID, a, b)
		ba := MergeItemState(syncID, b, a)
		hab, _ := ab.Merged.StateHash()
		hba, _ := ba.Merged.StateHash()
		if hab != hba {
			t.Fatalf("iter %d: non-commutative merge", iter)
		}
		if (ab.ConflictCopy == nil) != (ba.ConflictCopy == nil) {
			t.Fatalf("iter %d: conflict copy presence mismatch", iter)
		}
		if ab.ConflictCopy != nil {
			hca, _ := ab.ConflictCopy.StateHash()
			hcb, _ := ba.ConflictCopy.StateHash()
			if hca != hcb {
				t.Fatalf("iter %d: conflict copy not commutative", iter)
			}
		}
		// Idempotency.
		idem := MergeItemState(syncID, ab.Merged, ab.Merged)
		if idem.Changed || idem.ConflictCopy != nil {
			t.Fatalf("iter %d: merge not idempotent", iter)
		}
	}
}

func TestFormatConflictFilename(t *testing.T) {
	hlc := HLC{WallMS: 1_700_000_000_000, NodeID: testNodeID(7)} // 2023-11-14 UTC
	short := DeriveSyncPeerShortLabel(hlc.NodeID)

	cases := [][2]string{
		{"notes.md", "notes (conflict " + short + " 2023-11-14).md"},
		{"README", "README (conflict " + short + " 2023-11-14)"},
		{"", "clip (conflict " + short + " 2023-11-14)"},
		{".gitignore", ".gitignore (conflict " + short + " 2023-11-14)"},
	}
	for _, tc := range cases {
		if got := FormatConflictFilename(tc[0], hlc); got != tc[1] {
			t.Errorf("FormatConflictFilename(%q) = %q, want %q", tc[0], got, tc[1])
		}
	}
}

func TestMergeSubtagState(t *testing.T) {
	nidA, nidB := testNodeID(1), testNodeID(2)
	a := SyncSubtagState{
		RelPath:   "notes",
		Color:     "#3b82f6",
		ColorHLC:  HLC{WallMS: 1000, NodeID: nidA},
		ExistsHLC: HLC{WallMS: 1000, NodeID: nidA},
	}
	b := SyncSubtagState{
		RelPath:   "notes",
		Color:     "#ef4444",
		ColorHLC:  HLC{WallMS: 2000, NodeID: nidB},
		ExistsHLC: HLC{WallMS: 1000, NodeID: nidA},
		DeleteHLC: HLC{WallMS: 3000, NodeID: nidB},
	}
	ab, changed := MergeSubtagState(a, b)
	ba, _ := MergeSubtagState(b, a)
	if !changed || !ab.Deleted || ab.Color != "#ef4444" {
		t.Fatalf("unexpected subtag merge: %+v", ab)
	}
	hab, _ := ab.StateHash()
	hba, _ := ba.StateHash()
	if hab != hba {
		t.Fatalf("subtag merge not commutative")
	}
}

// Regression test for P0-1: deleted content revision must never beat a live
// concurrent content edit (its bytes may no longer exist anywhere in the mesh).
func TestMergeItemDeletedContentCannotBeatLiveConcurrentEdit(t *testing.T) {
	syncID := []byte("0123456789abcdef")
	base := makeTestItem(21, 1, 1000, "v0", "doc.txt")
	nidA, nidB := testNodeID(1), testNodeID(2)

	// Peer A edits to vA (T=3000) then deletes it (T=4000, DeleteVC={A:2}).
	delA := base.Clone()
	delA.ContentHash = sha256.Sum256([]byte("vA-deleted"))
	delA.ContentSize = 10
	delA.ContentHLC = HLC{WallMS: 3000, NodeID: nidA}
	delA.ContentVC[DeriveSyncPeerPrefixHex(nidA)] = 2
	delA.DeleteHLC = HLC{WallMS: 4000, NodeID: nidA}
	delA.DeleteVC = CloneVC(delA.ContentVC)
	delA.Normalize()

	// Offline Peer B edits to vB at EARLIER T=2000 ({A:1, B:1}).
	liveB := base.Clone()
	liveB.ContentHash = sha256.Sum256([]byte("vB-live"))
	liveB.ContentSize = 7
	liveB.ContentHLC = HLC{WallMS: 2000, NodeID: nidB}
	liveB.ContentVC[DeriveSyncPeerPrefixHex(nidB)] = 1
	liveB.Normalize()

	ab := MergeItemState(syncID, delA, liveB)
	ba := MergeItemState(syncID, liveB, delA)
	if ab.Merged.Deleted || ba.Merged.Deleted {
		t.Fatalf("live concurrent edit must survive")
	}
	if ab.Merged.ContentHash != liveB.ContentHash || ba.Merged.ContentHash != liveB.ContentHash {
		t.Fatalf("live edit vB must win over deleted vA")
	}
	if ab.ConflictCopy != nil || ba.ConflictCopy != nil {
		t.Fatalf("deleted revision vA must not emit an unfetchable conflict copy")
	}
	hab, _ := ab.Merged.StateHash()
	hba, _ := ba.Merged.StateHash()
	if hab != hba {
		t.Fatalf("merge not commutative")
	}
}

// Regression test for P0-2: edit-vs-delete resurrection must remain associative
// across (A⊕B)⊕C vs A⊕(B⊕C) without mutating RelSubtags tombstones.
func TestMergeItemResurrectionAssociativity(t *testing.T) {
	syncID := []byte("0123456789abcdef")
	base := makeTestItem(22, 1, 1000, "v0", "doc.txt")
	nidA, nidB, nidC := testNodeID(1), testNodeID(2), testNodeID(3)

	// A untags/deletes at T=5000.
	a := base.Clone()
	a.DeleteHLC = HLC{WallMS: 5000, NodeID: nidA}
	a.DeleteVC = CloneVC(base.ContentVC)
	a.RelSubtags[""] = SyncSubtagMembership{Present: false, HLC: a.DeleteHLC}
	a.Normalize()

	// B edits content at T=2000.
	b := base.Clone()
	b.ContentHash = sha256.Sum256([]byte("vB"))
	b.ContentSize = 2
	b.ContentHLC = HLC{WallMS: 2000, NodeID: nidB}
	b.ContentVC[DeriveSyncPeerPrefixHex(nidB)] = 1
	b.Normalize()

	// C adds subtag "notes" at T=3000.
	c := base.Clone()
	c.RelSubtags["notes"] = SyncSubtagMembership{Present: true, HLC: HLC{WallMS: 3000, NodeID: nidC}}
	c.Normalize()

	ab := MergeItemState(syncID, a, b).Merged
	abc1 := MergeItemState(syncID, ab, c).Merged

	bc := MergeItemState(syncID, b, c).Merged
	abc2 := MergeItemState(syncID, a, bc).Merged

	h1, _ := abc1.StateHash()
	h2, _ := abc2.StateHash()
	if h1 != h2 {
		t.Fatalf("resurrection merge violated associativity:\n(A⊕B)⊕C = %+v\nA⊕(B⊕C) = %+v", abc1.RelSubtags, abc2.RelSubtags)
	}
	if abc1.Deleted || abc2.Deleted {
		t.Fatalf("resurrected item must be live")
	}
}

// Regression test for P0-4: equal ContentVC with divergent bytes (reachable
// after backup restore "takeover") must emit a deterministic conflict copy.
func TestMergeItemEqualVCDivergentContentPreservesConflictCopy(t *testing.T) {
	syncID := []byte("0123456789abcdef")
	a := makeTestItem(23, 1, 2000, "old-peer-edit", "doc.txt")
	b := makeTestItem(23, 1, 3000, "restored-peer-edit", "doc.txt")

	ab := MergeItemState(syncID, a, b)
	ba := MergeItemState(syncID, b, a)
	if ab.ConflictCopy == nil || ba.ConflictCopy == nil {
		t.Fatalf("divergent equal-VC edits must produce a conflict copy")
	}
	if ab.ConflictCopy.ItemUID != ba.ConflictCopy.ItemUID {
		t.Fatalf("conflict copy UIDs diverged")
	}
	if ab.Merged.ContentHash != b.ContentHash || ba.Merged.ContentHash != b.ContentHash {
		t.Fatalf("higher HLC edit should win on original item")
	}
}

// Regression test for P1-7: ValidateSyncItemState rejects bad ExpiresAt, bad VC
// keys, and untrimmed subtags.
func TestValidateSyncItemStateRejectsMalformedFields(t *testing.T) {
	valid := makeTestItem(24, 1, 1000, "ok", "ok.txt")
	if err := ValidateSyncItemState(&valid); err != nil {
		t.Fatalf("valid item rejected: %v", err)
	}

	badExp := valid.Clone()
	badExp.ExpiresAt = "not-a-timestamp"
	if err := ValidateSyncItemState(&badExp); err == nil {
		t.Error("expected rejection for invalid expires_at")
	}

	badVC := valid.Clone()
	badVC.ContentVC["not-16-hex-chars!"] = 1
	if err := ValidateSyncItemState(&badVC); err == nil {
		t.Error("expected rejection for invalid ContentVC key")
	}

	badTag := valid.Clone()
	badTag.RelSubtags[" notes "] = SyncSubtagMembership{Present: true, HLC: valid.ContentHLC}
	if err := ValidateSyncItemState(&badTag); err == nil {
		t.Error("expected rejection for untrimmed relative subtag")
	}
}
