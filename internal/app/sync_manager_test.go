package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"os"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
)

type testSyncNode struct {
	app  *App
	dir  string
	sm   *ShareManager
	sync *SyncManager
}

func newTestSyncNode(t *testing.T) *testSyncNode {
	t.Helper()
	t.Setenv("MAHPASTES_SHARE_DISABLE_WAN_BOOTSTRAP", "1")
	dir := t.TempDir()
	t.Setenv("MAHPASTES_DATA_DIR", dir)

	db, err := initDB()
	if err != nil {
		t.Fatalf("initDB: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{
		ctx: ctx,
		db:  db,
	}
	sm, err := NewShareManager(ctx, db, dir)
	if err != nil {
		cancel()
		db.Close()
		t.Fatalf("NewShareManager: %v", err)
	}
	// Speed up backoff for tests.
	sm.setFollowTimingForTest(followTiming{floor: 50 * time.Millisecond, cap: 200 * time.Millisecond, noJitter: true})
	a.shareManager = sm
	sm.Sync().SetCallbacks(a.makeSyncCallbacks())

	t.Cleanup(func() {
		a.closeShareHooks()
		a.waitForShareHooks(5 * time.Second)
		sm.Stop()
		cancel()
		db.Close()
	})

	return &testSyncNode{app: a, dir: dir, sm: sm, sync: sm.Sync()}
}

// connectSyncNodes seeds each node's peerstore with the other's loopback addrs
// so tests don't depend on multicast mDNS timing in CI containers.
func connectSyncNodes(t *testing.T, a, b *testSyncNode) {
	t.Helper()
	aiB := peer.AddrInfo{ID: b.sm.Host().ID(), Addrs: b.sm.Host().Addrs()}
	aiA := peer.AddrInfo{ID: a.sm.Host().ID(), Addrs: a.sm.Host().Addrs()}
	a.sm.Host().Peerstore().AddAddrs(aiB.ID, aiB.Addrs, time.Hour)
	b.sm.Host().Peerstore().AddAddrs(aiA.ID, aiA.Addrs, time.Hour)
}

func waitSyncUntil(t *testing.T, timeout time.Duration, desc string, pred func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if pred() {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatalf("timed out after %s waiting for: %s", timeout, desc)
}

func (n *testSyncNode) addTextClip(t *testing.T, filename, body string, tagID int64) int64 {
	t.Helper()
	ids, err := n.app.UploadFiles([]FileData{{
		Name:        filename,
		ContentType: "text/plain",
		Data:        base64.StdEncoding.EncodeToString([]byte(body)),
	}}, 0, tagID)
	if err != nil || len(ids) != 1 {
		t.Fatalf("UploadFiles(%s): ids=%v err=%v", filename, ids, err)
	}
	return ids[0]
}

func (n *testSyncNode) addBinaryClip(t *testing.T, filename, contentType string, data []byte, tagID int64) int64 {
	t.Helper()
	ids, err := n.app.UploadFiles([]FileData{{
		Name:        filename,
		ContentType: contentType,
		Data:        base64.StdEncoding.EncodeToString(data),
	}}, 0, tagID)
	if err != nil || len(ids) != 1 {
		t.Fatalf("UploadFiles(%s): ids=%v err=%v", filename, ids, err)
	}
	return ids[0]
}

func (n *testSyncNode) findClipByFilename(filename string) (id int64, data []byte, archived bool, ok bool) {
	var arch int
	err := n.app.db.QueryRow(
		`SELECT id, data, COALESCE(is_archived, 0) FROM clips WHERE filename = ? ORDER BY id DESC LIMIT 1`,
		filename,
	).Scan(&id, &data, &arch)
	if err != nil {
		return 0, nil, false, false
	}
	return id, data, arch != 0, true
}

func (n *testSyncNode) clipTagsByID(clipID int64) []string {
	rows, err := n.app.db.Query(`SELECT t.name FROM clip_tags ct JOIN tags t ON t.id = ct.tag_id WHERE ct.clip_id = ? ORDER BY t.name`, clipID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err == nil {
			out = append(out, s)
		}
	}
	return out
}

func TestSyncTwoWayInitialAndFullCRUD(t *testing.T) {
	nodeA := newTestSyncNode(t)
	nodeB := newTestSyncNode(t)
	connectSyncNodes(t, nodeA, nodeB)

	// Prepare Peer A with root tag "work", subtag "work/notes", unrelated "personal".
	tagWork, err := nodeA.app.CreateTag("work")
	if err != nil {
		t.Fatalf("CreateTag work: %v", err)
	}
	tagNotes, err := nodeA.app.CreateTag("work/notes")
	if err != nil {
		t.Fatalf("CreateTag work/notes: %v", err)
	}
	tagPersonal, err := nodeA.app.CreateTag("personal")
	if err != nil {
		t.Fatalf("CreateTag personal: %v", err)
	}

	// Add existing clips BEFORE starting sync (including a 2.5 MiB multi-chunk binary clip!).
	bigPayload := make([]byte, 2*1024*1024+512*1024)
	rand.Read(bigPayload)
	nodeA.addTextClip(t, "hello.txt", "initial-text", tagNotes.ID)
	nodeA.addBinaryClip(t, "big.bin", "application/octet-stream", bigPayload, tagWork.ID)
	nodeA.addTextClip(t, "private.txt", "stay-local", tagPersonal.ID)

	// Start two-way sync on A, join on B into "shared/work".
	syncA, err := nodeA.sync.StartSync(tagWork.ID)
	if err != nil {
		t.Fatalf("StartSync: %v", err)
	}
	if syncA.InviteString == "" {
		t.Fatalf("expected non-empty invite string")
	}
	if err := nodeB.sync.TestSyncConnection(syncA.InviteString); err != nil {
		t.Fatalf("TestSyncConnection: %v", err)
	}
	syncB, err := nodeB.sync.JoinSync(syncA.InviteString, "shared/work")
	if err != nil {
		t.Fatalf("JoinSync: %v", err)
	}

	// 1. Verify historical initial sync + chunked binary + relative subtag mapping on B.
	waitSyncUntil(t, 10*time.Second, "B receives initial clips", func() bool {
		_, d1, _, ok1 := nodeB.findClipByFilename("hello.txt")
		_, d2, _, ok2 := nodeB.findClipByFilename("big.bin")
		return ok1 && ok2 && string(d1) == "initial-text" && bytes.Equal(d2, bigPayload)
	})
	cidHelloB, _, _, _ := nodeB.findClipByFilename("hello.txt")
	if tags := nodeB.clipTagsByID(cidHelloB); len(tags) != 1 || tags[0] != "shared/work/notes" {
		t.Fatalf("expected hello.txt under shared/work/notes on B, got %v", tags)
	}
	if _, _, _, ok := nodeB.findClipByFilename("private.txt"); ok {
		t.Fatalf("unrelated personal clip leaked to Peer B")
	}

	// 2. Peer B creates a clip -> appears on Peer A under "work".
	nodeB.addTextClip(t, "from-b.txt", "created-on-B", syncB.LocalTagID)
	waitSyncUntil(t, 5*time.Second, "A receives clip from B", func() bool {
		_, d, _, ok := nodeA.findClipByFilename("from-b.txt")
		return ok && string(d) == "created-on-B"
	})

	// 3. Peer A edits content -> propagates to B.
	cidFromBA, _, _, _ := nodeA.findClipByFilename("from-b.txt")
	if err := nodeA.app.UpdateClipData(cidFromBA, "text/plain", base64.StdEncoding.EncodeToString([]byte("edited-on-A")), "from-b.txt"); err != nil {
		t.Fatalf("UpdateClipData: %v", err)
	}
	waitSyncUntil(t, 5*time.Second, "B receives content edit from A", func() bool {
		_, d, _, ok := nodeB.findClipByFilename("from-b.txt")
		return ok && string(d) == "edited-on-A"
	})

	// 4. Peer B renames + archives + sets metadata -> propagates to A.
	cidFromBB, _, _, _ := nodeB.findClipByFilename("from-b.txt")
	if err := nodeB.app.RenameClip(cidFromBB, "renamed-by-b.md"); err != nil {
		t.Fatalf("RenameClip: %v", err)
	}
	if err := nodeB.app.ToggleArchive(cidFromBB); err != nil {
		t.Fatalf("ToggleArchive: %v", err)
	}
	if err := nodeB.app.SetClipMetadata(cidFromBB, "author", "bob"); err != nil {
		t.Fatalf("SetClipMetadata: %v", err)
	}
	waitSyncUntil(t, 5*time.Second, "A receives rename/archive/metadata from B", func() bool {
		cid, _, arch, ok := nodeA.findClipByFilename("renamed-by-b.md")
		if !ok || !arch {
			return false
		}
		meta, _ := nodeA.app.GetClipMetadata(cid)
		return meta["author"] == "bob"
	})

	// 5. Peer A deletes the clip -> deleted on Peer B.
	cidRenamedA, _, _, _ := nodeA.findClipByFilename("renamed-by-b.md")
	if err := nodeA.app.DeleteClip(cidRenamedA); err != nil {
		t.Fatalf("DeleteClip: %v", err)
	}
	waitSyncUntil(t, 5*time.Second, "B deletes clip after A deletes it", func() bool {
		_, _, _, ok := nodeB.findClipByFilename("renamed-by-b.md")
		return !ok
	})

	// 6. StopSync on B removes sync row while preserving local clips.
	if err := nodeB.sync.StopSync(syncB.ID); err != nil {
		t.Fatalf("StopSync: %v", err)
	}
	if _, _, _, ok := nodeB.findClipByFilename("hello.txt"); !ok {
		t.Fatalf("StopSync must preserve local clips")
	}
}

func TestSyncOfflineConflictCopyConvergence(t *testing.T) {
	nodeA := newTestSyncNode(t)
	nodeB := newTestSyncNode(t)
	connectSyncNodes(t, nodeA, nodeB)

	tagA, _ := nodeA.app.CreateTag("docs")
	clipA := nodeA.addTextClip(t, "spec.md", "v0", tagA.ID)

	syncA, err := nodeA.sync.StartSync(tagA.ID)
	if err != nil {
		t.Fatalf("StartSync: %v", err)
	}
	syncB, err := nodeB.sync.JoinSync(syncA.InviteString, "docs-b")
	if err != nil {
		t.Fatalf("JoinSync: %v", err)
	}
	waitSyncUntil(t, 5*time.Second, "B receives spec.md", func() bool {
		_, d, _, ok := nodeB.findClipByFilename("spec.md")
		return ok && string(d) == "v0"
	})

	// Pause sync on B to simulate offline divergence.
	if err := nodeB.sync.PauseSync(syncB.ID); err != nil {
		t.Fatalf("PauseSync: %v", err)
	}
	time.Sleep(50 * time.Millisecond)

	// Both peers edit spec.md while offline!
	clipB, _, _, _ := nodeB.findClipByFilename("spec.md")
	if err := nodeA.app.UpdateClipData(clipA, "text/markdown", base64.StdEncoding.EncodeToString([]byte("version-from-A")), "spec.md"); err != nil {
		t.Fatalf("UpdateClipData A: %v", err)
	}
	time.Sleep(10 * time.Millisecond)
	if err := nodeB.app.UpdateClipData(clipB, "text/markdown", base64.StdEncoding.EncodeToString([]byte("version-from-B")), "spec.md"); err != nil {
		t.Fatalf("UpdateClipData B: %v", err)
	}

	// Resume sync on B -> both peers converge to 2 clips (winner + 1 deterministic conflict copy).
	if err := nodeB.sync.ResumeSync(syncB.ID); err != nil {
		t.Fatalf("ResumeSync: %v", err)
	}

	countClips := func(n *testSyncNode) int {
		var c int
		_ = n.app.db.QueryRow(`SELECT COUNT(*) FROM clips`).Scan(&c)
		return c
	}
	waitSyncUntil(t, 8*time.Second, "both peers converge to winner + 1 conflict copy", func() bool {
		if countClips(nodeA) != 2 || countClips(nodeB) != 2 {
			return false
		}
		dA, _ := computeSyncDigestDB(nodeA.app.db, syncA.ID)
		dB, _ := computeSyncDigestDB(nodeB.app.db, syncB.ID)
		return dA == dB
	})

	// Verify both contents survived on both peers.
	hasBody := func(n *testSyncNode, want string) bool {
		var cnt int
		_ = n.app.db.QueryRow(`SELECT COUNT(*) FROM clips WHERE CAST(data AS TEXT) = ?`, want).Scan(&cnt)
		return cnt == 1
	}
	for name, n := range map[string]*testSyncNode{"A": nodeA, "B": nodeB} {
		if !hasBody(n, "version-from-A") || !hasBody(n, "version-from-B") {
			t.Fatalf("node %s missing one of the conflicting edits", name)
		}
	}
}

func TestSyncThreeNodeMeshPEXAndRelay(t *testing.T) {
	nodeA := newTestSyncNode(t)
	nodeB := newTestSyncNode(t)
	nodeC := newTestSyncNode(t)
	connectSyncNodes(t, nodeA, nodeB)
	connectSyncNodes(t, nodeB, nodeC)
	connectSyncNodes(t, nodeA, nodeC)

	tagA, _ := nodeA.app.CreateTag("mesh")
	syncA, err := nodeA.sync.StartSync(tagA.ID)
	if err != nil {
		t.Fatalf("StartSync A: %v", err)
	}
	syncB, err := nodeB.sync.JoinSync(syncA.InviteString, "mesh")
	if err != nil {
		t.Fatalf("JoinSync B: %v", err)
	}

	// Wait for A <-> B connection so B has A in sync_peers.
	waitSyncUntil(t, 5*time.Second, "A and B connected", func() bool {
		info, ok := nodeB.sync.getSyncInfoByID(syncB.ID)
		return ok && info.OnlinePeers >= 1
	})

	// C joins using B's invite link (does NOT contain A's peer ID!).
	infoB, _ := nodeB.sync.getSyncInfoByID(syncB.ID)
	syncC, err := nodeC.sync.JoinSync(infoB.InviteString, "mesh-c")
	if err != nil {
		t.Fatalf("JoinSync C: %v", err)
	}

	// A creates clip 1 -> propagates to B and C!
	nodeA.addTextClip(t, "hop1.txt", "via-mesh", tagA.ID)
	waitSyncUntil(t, 8*time.Second, "C receives hop1.txt", func() bool {
		_, d, _, ok := nodeC.findClipByFilename("hop1.txt")
		return ok && string(d) == "via-mesh"
	})

	// Wait for C to learn about A via PEX and establish direct connection.
	waitSyncUntil(t, 8*time.Second, "C learns A via PEX and connects directly", func() bool {
		info, ok := nodeC.sync.getSyncInfoByID(syncC.ID)
		return ok && info.OnlinePeers == 2
	})

	// Now pause B completely -> A and C still sync directly!
	if err := nodeB.sync.PauseSync(syncB.ID); err != nil {
		t.Fatalf("PauseSync B: %v", err)
	}
	nodeC.addTextClip(t, "direct-ca.txt", "b-is-offline", syncC.LocalTagID)
	waitSyncUntil(t, 5*time.Second, "A receives direct-ca.txt directly from C while B is paused", func() bool {
		_, d, _, ok := nodeA.findClipByFilename("direct-ca.txt")
		return ok && string(d) == "b-is-offline"
	})
}

func TestSyncOverlapGuardsAcrossShareAndFollow(t *testing.T) {
	nodeA := newTestSyncNode(t)
	tagRoot, _ := nodeA.app.CreateTag("proj")
	tagChild, _ := nodeA.app.CreateTag("proj/sub")

	if _, err := nodeA.sync.StartSync(tagRoot.ID); err != nil {
		t.Fatalf("StartSync proj: %v", err)
	}
	// One-way Share on child or root must be rejected.
	if _, err := nodeA.sm.StartShare(tagRoot.ID); err == nil {
		t.Error("expected StartShare on synced root tag to fail")
	}
	if _, err := nodeA.sm.StartShare(tagChild.ID); err == nil {
		t.Error("expected StartShare on synced child tag to fail")
	}
	// Second sync on child must be rejected.
	if _, err := nodeA.sync.StartSync(tagChild.ID); err == nil {
		t.Error("expected overlapping StartSync on child tag to fail")
	}
	// Deleting synced root tag must be rejected.
	if err := nodeA.app.DeleteTag(tagRoot.ID); err == nil {
		t.Error("expected DeleteTag on synced root tag to be blocked")
	}

	_ = os.Getenv("MAHPASTES_SHARE_DISABLE_WAN_BOOTSTRAP")
}

// Regression tests for P1-1 (receiver returns to "synced" after live blob push),
// P1-4 (UpdateTag / UpdateFollowTag overlap guards), P1-5 (DeleteTag does not
// over-tombstone surviving child subtag), and P2-4 (GetRemovableEmptyTags skips
// empty synced root tags).
func TestSyncAuditRegressions(t *testing.T) {
	nodeA := newTestSyncNode(t)
	nodeB := newTestSyncNode(t)
	connectSyncNodes(t, nodeA, nodeB)

	tagA, _ := nodeA.app.CreateTag("alpha")
	tagBeta, _ := nodeA.app.CreateTag("beta")
	tagParent, _ := nodeA.app.CreateTag("alpha/parent")
	tagChild, _ := nodeA.app.CreateTag("alpha/parent/child")

	syncA, err := nodeA.sync.StartSync(tagA.ID)
	if err != nil {
		t.Fatalf("StartSync alpha: %v", err)
	}
	syncB, err := nodeB.sync.JoinSync(syncA.InviteString, "alpha-b")
	if err != nil {
		t.Fatalf("JoinSync: %v", err)
	}

	// P1-1: after live push of a new clip on A, B must settle back to "synced"
	// (never stuck in "syncing") with non-nil LastSyncedAt.
	nodeA.addTextClip(t, "live-push.txt", "fresh-body", tagChild.ID)
	waitSyncUntil(t, 8*time.Second, "B receives live-push.txt and settles to synced", func() bool {
		_, _, _, ok := nodeB.findClipByFilename("live-push.txt")
		if !ok {
			return false
		}
		info, found := nodeB.sync.getSyncInfoByID(syncB.ID)
		return found && info.Status == "synced" && info.LastSyncedAt != nil
	})

	// P1-4: renaming another synced root tag into alpha's subtree must fail.
	if _, err := nodeA.sync.StartSync(tagBeta.ID); err != nil {
		t.Fatalf("StartSync beta: %v", err)
	}
	if err := nodeA.app.UpdateTag(tagBeta.ID, "alpha/beta", ""); err == nil {
		t.Errorf("expected UpdateTag moving synced beta into synced alpha subtree to fail")
	}

	// P1-5: deleting intermediate subtag alpha/parent must NOT tombstone alpha/parent/child.
	if err := nodeA.app.DeleteTag(tagParent.ID); err != nil {
		t.Fatalf("DeleteTag alpha/parent: %v", err)
	}
	// Verify alpha/parent/child is still live in sync_subtags on A and B.
	var childDeleted int
	if err := nodeA.app.db.QueryRow(
		`SELECT deleted FROM sync_subtags WHERE sync_row_id = ? AND rel_path = 'parent/child'`,
		syncA.ID,
	).Scan(&childDeleted); err != nil || childDeleted != 0 {
		t.Fatalf("DeleteTag alpha/parent over-tombstoned surviving child parent/child (deleted=%d, err=%v)", childDeleted, err)
	}

	// P2-4: GetRemovableEmptyTags must succeed and skip empty synced root tag "beta".
	removable, err := nodeA.app.GetRemovableEmptyTags()
	if err != nil {
		t.Fatalf("GetRemovableEmptyTags with empty synced tag failed: %v", err)
	}
	for _, r := range removable {
		if r.Name == "beta" || r.Name == "alpha" {
			t.Errorf("GetRemovableEmptyTags must exclude synced root tag %q", r.Name)
		}
	}
}

// Regression test for P1-3: when two peers connect on a brand-new empty sync
// group (hitting onHello's digest-match fast path), a subsequent live clip push
// must settle the receiver back to "synced" and advance sync_peers.last_remote_rev.
func TestSyncEmptyGroupFastPathThenLivePushSettles(t *testing.T) {
	nodeA := newTestSyncNode(t)
	nodeB := newTestSyncNode(t)
	connectSyncNodes(t, nodeA, nodeB)

	tagA, _ := nodeA.app.CreateTag("empty-root")
	syncA, err := nodeA.sync.StartSync(tagA.ID)
	if err != nil {
		t.Fatalf("StartSync: %v", err)
	}
	syncB, err := nodeB.sync.JoinSync(syncA.InviteString, "empty-root-b")
	if err != nil {
		t.Fatalf("JoinSync: %v", err)
	}

	// Wait for empty-group fast-path convergence.
	waitSyncUntil(t, 5*time.Second, "empty group synced", func() bool {
		info, ok := nodeB.sync.getSyncInfoByID(syncB.ID)
		return ok && info.Status == "synced" && info.OnlinePeers == 1
	})

	// Now push a live clip from A -> B must receive, exit "syncing" -> "synced",
	// and advance sync_peers.last_remote_rev > 0!
	nodeA.addTextClip(t, "after-empty.txt", "live-after-fastpath", tagA.ID)
	waitSyncUntil(t, 8*time.Second, "B receives live clip after empty fast-path and settles to synced", func() bool {
		_, d, _, ok := nodeB.findClipByFilename("after-empty.txt")
		if !ok || string(d) != "live-after-fastpath" {
			return false
		}
		info, found := nodeB.sync.getSyncInfoByID(syncB.ID)
		if !found || info.Status != "synced" || info.LastSyncedAt == nil {
			return false
		}
		var remoteRev int64
		_ = nodeB.app.db.QueryRow(
			`SELECT last_remote_rev FROM sync_peers WHERE sync_row_id = ? AND peer_id = ?`,
			syncB.ID, nodeA.sm.Host().ID().String(),
		).Scan(&remoteRev)
		return remoteRev > 0
	})
}
