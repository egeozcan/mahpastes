package app

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"path/filepath"
	"testing"
	"time"
)

func newSyncStoreTestDB(t *testing.T) *sql.DB {
	t.Helper()
	t.Setenv("MAHPASTES_DATA_DIR", t.TempDir())
	db, err := initDB()
	if err != nil {
		t.Fatalf("initDB: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func insertTestSyncRow(t *testing.T, db *sql.DB, rootTagName string) (syncRowID int64, tagID int64, symkey []byte, syncID []byte) {
	t.Helper()
	res, err := db.Exec(`INSERT INTO tags (name, color) VALUES (?, '#3b82f6')`, rootTagName)
	if err != nil {
		t.Fatalf("insert root tag: %v", err)
	}
	tagID, _ = res.LastInsertId()
	symkey = make([]byte, 32)
	rand.Read(symkey)
	syncID = DeriveSyncID(symkey)
	res, err = db.Exec(
		`INSERT INTO syncs (local_tag_id, symkey, sync_id, created_at) VALUES (?, ?, ?, ?)`,
		tagID, symkey, syncID, time.Now().Unix(),
	)
	if err != nil {
		t.Fatalf("insert syncs: %v", err)
	}
	syncRowID, _ = res.LastInsertId()
	return syncRowID, tagID, symkey, syncID
}

func TestSyncStoreEnrollAndDeltaPagination(t *testing.T) {
	db := newSyncStoreTestDB(t)
	syncRowID, rootTagID, _, _ := insertTestSyncRow(t, db, "work")

	// Create subtag work/notes and unrelated tag personal.
	res, err := db.Exec(`INSERT INTO tags (name, color) VALUES ('work/notes', '#ef4444')`)
	if err != nil {
		t.Fatalf("insert subtag: %v", err)
	}
	subTagID, _ := res.LastInsertId()
	res, err = db.Exec(`INSERT INTO tags (name, color) VALUES ('personal', '#10b981')`)
	if err != nil {
		t.Fatalf("insert personal: %v", err)
	}
	personalID, _ := res.LastInsertId()

	// Insert 3 clips: one in work, one in work/notes + personal, one in personal only.
	insertClip := func(name, body string, tags ...int64) int64 {
		h := sha256.Sum256([]byte(body))
		r, err := db.Exec(
			`INSERT INTO clips (content_type, data, filename, content_hash) VALUES ('text/plain', ?, ?, ?)`,
			[]byte(body), name, hex.EncodeToString(h[:]),
		)
		if err != nil {
			t.Fatalf("insert clip: %v", err)
		}
		cid, _ := r.LastInsertId()
		for _, tid := range tags {
			if _, err := db.Exec(`INSERT INTO clip_tags (clip_id, tag_id) VALUES (?, ?)`, cid, tid); err != nil {
				t.Fatalf("tag clip: %v", err)
			}
		}
		return cid
	}
	c1 := insertClip("a.txt", "alpha", rootTagID)
	c2 := insertClip("b.md", "# beta", subTagID, personalID)
	_ = insertClip("secret.txt", "do not sync", personalID)

	nodeID := testNodeID(1)
	clk := NewHLCClock(nodeID, 0, 0)
	tx, err := beginWriteTx(db, "sync_items")
	if err != nil {
		t.Fatalf("beginWriteTx: %v", err)
	}
	items, subtags, err := enrollLocalSubtreeTx(tx, syncRowID, "work", clk, nodeID, MaxSyncableClipBytes, nil)
	if err != nil {
		t.Fatalf("enrollLocalSubtreeTx: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if len(subtags) != 1 || subtags[0].RelPath != "notes" {
		t.Fatalf("expected 1 subtag 'notes', got %+v", subtags)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 enrolled items, got %d", len(items))
	}
	// Verify personal tag did not leak into c2's RelSubtags.
	for _, it := range items {
		if it.Filename == "b.md" {
			if _, ok := it.RelSubtags["notes"]; !ok || len(it.RelSubtags) != 1 {
				t.Fatalf("expected only 'notes' rel_subtag on b.md, got %+v", it.RelSubtags)
			}
		}
	}

	// Verify authorized blob lookup allows c1/c2 hashes and blocks secret.txt hash!
	h1 := sha256.Sum256([]byte("alpha"))
	gotID, gotSize, ok, err := lookupAuthorizedSyncBlob(db, syncRowID, hex.EncodeToString(h1[:]))
	if err != nil || !ok || gotID != c1 || gotSize != 5 {
		t.Fatalf("expected authorized lookup for c1: id=%d size=%d ok=%v err=%v", gotID, gotSize, ok, err)
	}
	hSecret := sha256.Sum256([]byte("do not sync"))
	if _, _, ok, err := lookupAuthorizedSyncBlob(db, syncRowID, hex.EncodeToString(hSecret[:])); err != nil || ok {
		t.Fatalf("secret clip outside synced subtree must not be authorized for blob lookup")
	}
	_ = c2

	// Verify delta pagination with limit=1 pages cleanly without skipping or duplicating.
	var cursor uint64
	var seenItems, seenSubtags int
	for {
		its, sts, maxRev, more, err := readSyncDelta(db, syncRowID, cursor, 1)
		if err != nil {
			t.Fatalf("readSyncDelta: %v", err)
		}
		seenItems += len(its)
		seenSubtags += len(sts)
		if maxRev <= cursor && (len(its) > 0 || len(sts) > 0) {
			t.Fatalf("cursor did not advance: cursor=%d maxRev=%d", cursor, maxRev)
		}
		cursor = maxRev
		if !more {
			break
		}
	}
	if seenItems != 2 || seenSubtags != 1 {
		t.Fatalf("paginated delta missed rows: items=%d subtags=%d", seenItems, seenSubtags)
	}
}

func TestSyncStoreRemoteDeletePreservesOutsideTaggedClip(t *testing.T) {
	db := newSyncStoreTestDB(t)
	syncRowID, _, _, syncID := insertTestSyncRow(t, db, "shared/work")
	res, err := db.Exec(`INSERT INTO tags (name, color) VALUES ('keep-forever', '#10b981')`)
	if err != nil {
		t.Fatalf("insert keep-forever: %v", err)
	}
	keepTagID, _ := res.LastInsertId()

	// Apply a remote live clip under subtag "notes".
	body := []byte("hello world")
	bodyHash := sha256.Sum256(body)
	remote := makeTestItem(11, 2, 1000, "hello world", "hi.txt")
	remote.RelSubtags = map[string]SyncSubtagMembership{
		"notes": {Present: true, HLC: remote.ContentHLC},
	}
	remote.Normalize()

	tx, _ := beginWriteTx(db, "sync_items")
	var rev uint64
	var out syncApplyOutcome
	if err := applyRemoteItemTx(tx, syncRowID, syncID, "shared/work", remote, body, &bodyHash, &rev, time.Now().Unix(), &out); err != nil {
		t.Fatalf("applyRemoteItemTx create: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if len(out.CreatedClipIDs) != 1 {
		t.Fatalf("expected 1 created clip, got %+v", out.CreatedClipIDs)
	}
	clipID := out.CreatedClipIDs[0]

	// User locally adds outside tag keep-forever to this clip.
	if _, err := db.Exec(`INSERT INTO clip_tags (clip_id, tag_id) VALUES (?, ?)`, clipID, keepTagID); err != nil {
		t.Fatalf("add keep-forever: %v", err)
	}

	// Remote peer deletes the clip.
	remoteDel := remote.Clone()
	remoteDel.DeleteHLC = HLC{WallMS: 5000, NodeID: testNodeID(2)}
	remoteDel.DeleteVC = CloneVC(remote.ContentVC)
	remoteDel.Normalize()

	tx2, _ := beginWriteTx(db, "sync_items")
	var out2 syncApplyOutcome
	if err := applyRemoteItemTx(tx2, syncRowID, syncID, "shared/work", remoteDel, nil, nil, &rev, time.Now().Unix(), &out2); err != nil {
		t.Fatalf("applyRemoteItemTx delete: %v", err)
	}
	if err := tx2.Commit(); err != nil {
		t.Fatalf("commit2: %v", err)
	}

	// Clip MUST still exist under keep-forever, with synced tags stripped!
	var remaining int
	if err := db.QueryRow(`SELECT COUNT(*) FROM clips WHERE id = ?`, clipID).Scan(&remaining); err != nil || remaining != 1 {
		t.Fatalf("expected clip with outside tag to survive remote delete")
	}
	var tagNames []string
	rows, _ := db.Query(`SELECT t.name FROM clip_tags ct JOIN tags t ON t.id = ct.tag_id WHERE ct.clip_id = ?`, clipID)
	for rows.Next() {
		var n string
		rows.Scan(&n)
		tagNames = append(tagNames, n)
	}
	rows.Close()
	if len(tagNames) != 1 || tagNames[0] != "keep-forever" {
		t.Fatalf("expected only keep-forever tag to remain, got %v", tagNames)
	}
}

func TestSyncStoreOverlapAndTombstoneGC(t *testing.T) {
	db := newSyncStoreTestDB(t)
	syncRowID, _, _, _ := insertTestSyncRow(t, db, "work/alpha")

	// Exact, ancestor, and descendant must all be rejected.
	for _, bad := range []string{"work/alpha", "work", "work/alpha/sub"} {
		if err := checkSyncTagOverlap(db, bad, 0); err == nil {
			t.Errorf("expected overlap rejection for %q", bad)
		}
	}
	// Sibling is allowed.
	if err := checkSyncTagOverlap(db, "work/beta", 0); err != nil {
		t.Errorf("unexpected overlap rejection for sibling work/beta: %v", err)
	}

	// Tombstone GC sweeps rows older than 90d and keeps recent ones.
	now := time.Now().Unix()
	oldTS := now - int64((91 * 24 * time.Hour).Seconds())
	recentTS := now - int64((10 * 24 * time.Hour).Seconds())
	itemOld := makeTestItem(1, 1, 1000, "x", "old.txt")
	itemOld.DeleteHLC = HLC{WallMS: 2000, NodeID: testNodeID(1)}
	itemOld.DeleteVC = CloneVC(itemOld.ContentVC)
	itemOld.Normalize()
	itemNew := makeTestItem(2, 1, 1000, "y", "new.txt")
	itemNew.DeleteHLC = HLC{WallMS: 2000, NodeID: testNodeID(1)}
	itemNew.DeleteVC = CloneVC(itemNew.ContentVC)
	itemNew.Normalize()

	tx, _ := beginWriteTx(db, "sync_items")
	_ = upsertSyncItemTx(tx, syncRowID, nil, 1, itemOld, oldTS)
	_ = upsertSyncItemTx(tx, syncRowID, nil, 2, itemNew, recentTS)
	_ = tx.Commit()

	swept, err := sweepSyncTombstones(db, now)
	if err != nil || swept != 1 {
		t.Fatalf("expected 1 swept tombstone, got %d (err=%v)", swept, err)
	}
	var count int
	_ = db.QueryRow(`SELECT COUNT(*) FROM sync_items WHERE sync_row_id = ?`, syncRowID).Scan(&count)
	if count != 1 {
		t.Fatalf("expected 1 recent tombstone left, got %d", count)
	}
}

func TestSyncBackupRestorePausesSyncsAndResetsCursors(t *testing.T) {
	src, _ := newProductionSchemaDB(t)
	syncRowID, _, _, _ := insertTestSyncRow(t, src, "work")
	if _, err := src.Exec(`INSERT INTO sync_peers (sync_row_id, peer_id, last_remote_rev, added_at) VALUES (?, 'peerX', 42, 100)`, syncRowID); err != nil {
		t.Fatalf("insert sync_peer: %v", err)
	}

	backupPath := filepath.Join(t.TempDir(), "sync-backup.zip")
	if err := (&App{db: src}).CreateBackup(backupPath); err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}

	dst, _ := newProductionSchemaDB(t)
	if err := (&App{db: dst}).RestoreBackup(backupPath, "none"); err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}

	var paused int
	var remoteRev int64
	if err := dst.QueryRow(`SELECT paused FROM syncs WHERE id = ?`, syncRowID).Scan(&paused); err != nil {
		t.Fatalf("query restored sync: %v", err)
	}
	if paused != 1 {
		t.Fatalf("expected restored sync to start paused=1, got %d", paused)
	}
	if err := dst.QueryRow(`SELECT last_remote_rev FROM sync_peers WHERE sync_row_id = ? AND peer_id = 'peerX'`, syncRowID).Scan(&remoteRev); err != nil {
		t.Fatalf("query restored sync_peer: %v", err)
	}
	if remoteRev != 0 {
		t.Fatalf("expected restored sync_peer last_remote_rev reset to 0, got %d", remoteRev)
	}
}

// Regression tests for P1-1 (long synced local tag path), P1-6 (multibyte UTF-8
// octet_length), P1-8 (same-tree tag exclusivity), and P1-5 (deleted subtag does
// not zombie-resurrect on enroll).
func TestSyncStoreLongSubtagMultibyteAndSameTreeExclusivity(t *testing.T) {
	db := newSyncStoreTestDB(t)
	syncRowID, _, _, syncID := insertTestSyncRow(t, db, "shared/very-long-root")

	// P1-1: valid 45-char rel_path under a 21-char local root exceeds 50-char UI cap
	// but must still materialize cleanly without stalling sync.
	longRel := "projects/2026/quarter-four/engineering/design"
	body := []byte("héllo 世界 🚀") // multibyte UTF-8 (len=19 bytes, 12 chars)
	bodyHash := sha256.Sum256(body)
	remote := makeTestItem(30, 2, 1000, string(body), "utf8.txt")
	remote.RelSubtags = map[string]SyncSubtagMembership{
		longRel:   {Present: true, HLC: HLC{WallMS: 2000, NodeID: testNodeID(2)}},
		"earlier": {Present: true, HLC: HLC{WallMS: 1500, NodeID: testNodeID(1)}},
	}
	remote.Normalize()

	tx, _ := beginWriteTx(db, "sync_items")
	var rev uint64
	var out syncApplyOutcome
	if err := applyRemoteItemTx(tx, syncRowID, syncID, "shared/very-long-root", remote, body, &bodyHash, &rev, time.Now().Unix(), &out); err != nil {
		t.Fatalf("applyRemoteItemTx long subtag: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	// P1-8: clip must have AT MOST ONE tag in the synced tree (the highest-HLC one: longRel).
	clipID := out.CreatedClipIDs[0]
	var tags []string
	rows, _ := db.Query(`SELECT t.name FROM clip_tags ct JOIN tags t ON t.id = ct.tag_id WHERE ct.clip_id = ?`, clipID)
	for rows.Next() {
		var n string
		rows.Scan(&n)
		tags = append(tags, n)
	}
	rows.Close()
	wantTag := "shared/very-long-root/" + longRel
	if len(tags) != 1 || tags[0] != wantTag {
		t.Fatalf("expected single highest-HLC tag %q, got %v", wantTag, tags)
	}

	// P1-6: lookupAuthorizedSyncBlob must return exact BYTE length (19), not char length.
	_, gotSize, ok, err := lookupAuthorizedSyncBlob(db, syncRowID, hex.EncodeToString(bodyHash[:]))
	if err != nil || !ok || gotSize != int64(len(body)) {
		t.Fatalf("expected exact byte size %d, got %d (ok=%v err=%v)", len(body), gotSize, ok, err)
	}

	// P1-5: deleted subtag with orphan empty tag must be pruned (not resurrected) on enroll.
	if _, err := db.Exec(`INSERT INTO tags (name, color) VALUES ('shared/very-long-root/ghost', '#111111')`); err != nil {
		t.Fatalf("insert ghost tag: %v", err)
	}
	delSub := SyncSubtagState{
		RelPath:   "ghost",
		ExistsHLC: HLC{WallMS: 1000, NodeID: testNodeID(2)},
		DeleteHLC: HLC{WallMS: 2000, NodeID: testNodeID(2)},
	}
	tx2, _ := beginWriteTx(db, "sync_subtags")
	_ = upsertSyncSubtagTx(tx2, syncRowID, rev+1, delSub, time.Now().Unix())
	_ = tx2.Commit()

	clk := NewHLCClock(testNodeID(1), 0, 0)
	tx3, _ := beginWriteTx(db, "sync_items")
	_, enrolledSubtags, err := enrollLocalSubtreeTx(tx3, syncRowID, "shared/very-long-root", clk, testNodeID(1), MaxSyncableClipBytes, nil)
	if err != nil {
		t.Fatalf("enrollLocalSubtreeTx: %v", err)
	}
	_ = tx3.Commit()
	for _, st := range enrolledSubtags {
		if st.RelPath == "ghost" {
			t.Fatalf("deleted subtag 'ghost' was zombie-resurrected on enroll!")
		}
	}
	var ghostCnt int
	_ = db.QueryRow(`SELECT COUNT(*) FROM tags WHERE name = 'shared/very-long-root/ghost'`).Scan(&ghostCnt)
	if ghostCnt != 0 {
		t.Fatalf("expected orphan deleted subtag 'ghost' to be pruned, still found %d", ghostCnt)
	}
}
