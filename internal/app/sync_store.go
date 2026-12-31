package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"go-clipboard/internal/cliptype"
)

// ensureSyncSchema creates the two-way sync tables and indexes if absent.
func ensureSyncSchema(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS syncs (
			id              INTEGER PRIMARY KEY AUTOINCREMENT,
			local_tag_id    INTEGER NOT NULL UNIQUE,
			symkey          BLOB    NOT NULL,
			sync_id         BLOB    NOT NULL UNIQUE,
			local_rev       INTEGER NOT NULL DEFAULT 0,
			hlc_wall_ms     INTEGER NOT NULL DEFAULT 0,
			hlc_counter     INTEGER NOT NULL DEFAULT 0,
			paused          INTEGER NOT NULL DEFAULT 0,
			last_synced_at  INTEGER,
			created_at      INTEGER NOT NULL,
			FOREIGN KEY (local_tag_id) REFERENCES tags(id) ON DELETE RESTRICT
		)`,
		`CREATE TABLE IF NOT EXISTS sync_items (
			sync_row_id     INTEGER NOT NULL,
			item_uid        BLOB    NOT NULL,
			local_clip_id   INTEGER,
			local_rev       INTEGER NOT NULL,
			state_hash      BLOB    NOT NULL,
			content_hash    TEXT    NOT NULL DEFAULT '',
			content_type    TEXT    NOT NULL DEFAULT '',
			content_size    INTEGER NOT NULL DEFAULT 0,
			deleted         INTEGER NOT NULL DEFAULT 0,
			deleted_at      INTEGER,
			state_cbor      BLOB    NOT NULL,
			PRIMARY KEY (sync_row_id, item_uid),
			FOREIGN KEY (sync_row_id) REFERENCES syncs(id) ON DELETE CASCADE,
			FOREIGN KEY (local_clip_id) REFERENCES clips(id) ON DELETE SET NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_sync_items_rev  ON sync_items(sync_row_id, local_rev)`,
		`CREATE INDEX IF NOT EXISTS idx_sync_items_clip ON sync_items(local_clip_id) WHERE local_clip_id IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_sync_items_hash ON sync_items(sync_row_id, content_hash) WHERE deleted = 0`,
		`CREATE INDEX IF NOT EXISTS idx_sync_items_gc   ON sync_items(deleted, deleted_at) WHERE deleted = 1`,
		`CREATE TABLE IF NOT EXISTS sync_subtags (
			sync_row_id     INTEGER NOT NULL,
			rel_path        TEXT    NOT NULL,
			local_rev       INTEGER NOT NULL,
			state_hash      BLOB    NOT NULL,
			deleted         INTEGER NOT NULL DEFAULT 0,
			deleted_at      INTEGER,
			state_cbor      BLOB    NOT NULL,
			PRIMARY KEY (sync_row_id, rel_path),
			FOREIGN KEY (sync_row_id) REFERENCES syncs(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_sync_subtags_rev ON sync_subtags(sync_row_id, local_rev)`,
		`CREATE TABLE IF NOT EXISTS sync_peers (
			sync_row_id     INTEGER NOT NULL,
			peer_id         TEXT    NOT NULL,
			last_remote_rev INTEGER NOT NULL DEFAULT 0,
			last_seen_at    INTEGER,
			added_at        INTEGER NOT NULL,
			PRIMARY KEY (sync_row_id, peer_id),
			FOREIGN KEY (sync_row_id) REFERENCES syncs(id) ON DELETE CASCADE
		)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("sync schema: %w", err)
		}
	}
	return nil
}

// syncRelPath converts a full tag name into a relative path under rootName.
// Returns ("", true) for rootName itself, ("a/b", true) for "rootName/a/b",
// and ("", false) for any tag outside the subtree.
func syncRelPath(rootName, tagName string) (string, bool) {
	if tagName == rootName {
		return "", true
	}
	prefix := rootName + "/"
	if strings.HasPrefix(tagName, prefix) {
		return tagName[len(prefix):], true
	}
	return "", false
}

// syncFullTagName joins a root tag name with a relative path ("" -> rootName).
func syncFullTagName(rootName, relPath string) string {
	if relPath == "" {
		return rootName
	}
	return rootName + "/" + relPath
}

// tagPathsOverlap reports whether tag A and tag B are identical or one is an
// ancestor of the other.
func tagPathsOverlap(a, b string) bool {
	return a == b || isDescendantOf(a, b) || isDescendantOf(b, a)
}

// checkSyncOnlyOverlap returns an error if tagName equals or overlaps any
// existing two-way sync subtree (used by one-way StartShare and Follow).
func checkSyncOnlyOverlap(q sqlQueryer, tagName string) error {
	rows, err := q.Query(`SELECT t.name FROM syncs s JOIN tags t ON t.id = s.local_tag_id`)
	if err != nil {
		if isSQLiteNoSuchTable(err) {
			return nil
		}
		return fmt.Errorf("check sync overlap: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		if tagPathsOverlap(tagName, name) {
			return fmt.Errorf("tag %q overlaps existing two-way sync on %q", tagName, name)
		}
	}
	return rows.Err()
}

// checkSyncTagOverlap returns an error if tagName equals or overlaps any
// existing sync subtree, active one-way share, or one-way follow.
func checkSyncTagOverlap(q sqlQueryer, tagName string, excludeSyncID int64) error {
	// Check syncs.
	rows, err := q.Query(`SELECT s.id, t.name FROM syncs s JOIN tags t ON t.id = s.local_tag_id`)
	if err != nil && !isSQLiteNoSuchTable(err) {
		return fmt.Errorf("check sync overlap: %w", err)
	}
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				return err
			}
			if id == excludeSyncID {
				continue
			}
			if tagPathsOverlap(tagName, name) {
				return fmt.Errorf("tag %q overlaps existing two-way sync on %q", tagName, name)
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}

	// Check one-way shares.
	sRows, err := q.Query(`SELECT t.name FROM shares s JOIN tags t ON t.id = s.tag_id WHERE s.status != 'invalid'`)
	if err != nil && !isSQLiteNoSuchTable(err) {
		return fmt.Errorf("check share overlap: %w", err)
	}
	if err == nil {
		defer sRows.Close()
		for sRows.Next() {
			var name string
			if err := sRows.Scan(&name); err != nil {
				return err
			}
			if tagPathsOverlap(tagName, name) {
				return fmt.Errorf("tag %q overlaps existing one-way share on %q", tagName, name)
			}
		}
		if err := sRows.Err(); err != nil {
			return err
		}
	}

	// Check one-way follows.
	fRows, err := q.Query(`SELECT t.name FROM follows f JOIN tags t ON t.id = f.local_tag_id`)
	if err != nil && !isSQLiteNoSuchTable(err) {
		return fmt.Errorf("check follow overlap: %w", err)
	}
	if err == nil {
		defer fRows.Close()
		for fRows.Next() {
			var name string
			if err := fRows.Scan(&name); err != nil {
				return err
			}
			if tagPathsOverlap(tagName, name) {
				return fmt.Errorf("tag %q overlaps existing incoming follow on %q", tagName, name)
			}
		}
		if err := fRows.Err(); err != nil {
			return err
		}
	}
	return nil
}

// checkTagRenameSyncOverlapTx checks whether renaming oldName (and its
// descendants) to newName would move any synced root tag, one-way share, or
// follow into an overlapping sync/share/follow subtree.
func checkTagRenameSyncOverlapTx(tx *sql.Tx, oldName, newName string) error {
	if oldName == newName {
		return nil
	}
	project := func(orig string) string {
		if orig == oldName {
			return newName
		}
		return newName + strings.TrimPrefix(orig, oldName)
	}

	// 1. Any syncs row at or under oldName must not overlap any other sync/share/follow after rename.
	sRows, err := tx.Query(`
		SELECT s.id, t.name
		  FROM syncs s
		  JOIN tags t ON t.id = s.local_tag_id
		 WHERE t.name = ? OR `+underTagSQL("t.name"),
		oldName, oldName, oldName,
	)
	if err != nil && !isSQLiteNoSuchTable(err) {
		return err
	}
	if err == nil {
		type syncRef struct {
			id   int64
			name string
		}
		var movedSyncs []syncRef
		for sRows.Next() {
			var r syncRef
			if err := sRows.Scan(&r.id, &r.name); err != nil {
				sRows.Close()
				return err
			}
			movedSyncs = append(movedSyncs, r)
		}
		if err := sRows.Err(); err != nil {
			sRows.Close()
			return err
		}
		sRows.Close()
		for _, ms := range movedSyncs {
			projected := project(ms.name)
			if err := checkSyncTagOverlap(tx, projected, ms.id); err != nil {
				return fmt.Errorf("cannot rename tag: %w", err)
			}
		}
	}

	// 2. Any one-way share or follow at or under oldName must not land inside a synced subtree.
	for _, q := range []string{
		`SELECT t.name FROM shares s JOIN tags t ON t.id = s.tag_id WHERE s.status != 'invalid' AND (t.name = ? OR ` + underTagSQL("t.name") + `)`,
		`SELECT t.name FROM follows f JOIN tags t ON t.id = f.local_tag_id WHERE t.name = ? OR ` + underTagSQL("t.name"),
	} {
		rows, err := tx.Query(q, oldName, oldName, oldName)
		if err != nil {
			if isSQLiteNoSuchTable(err) {
				continue
			}
			return err
		}
		var names []string
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				rows.Close()
				return err
			}
			names = append(names, n)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, n := range names {
			if err := checkSyncOnlyOverlap(tx, project(n)); err != nil {
				return fmt.Errorf("cannot rename tag: %w", err)
			}
		}
	}
	return nil
}

// parseClipCreatedAt parses SQLite DATETIME strings ("2006-01-02 15:04:05" or
// RFC3339) or unix integer strings into UTC unix seconds.
func parseClipCreatedAt(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Now().Unix()
	}
	for _, layout := range []string{
		"2006-01-02 15:04:05",
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05Z",
	} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC().Unix()
		}
	}
	return time.Now().Unix()
}

func formatClipCreatedAt(unixSec int64) string {
	if unixSec <= 0 {
		return time.Now().UTC().Format("2006-01-02 15:04:05")
	}
	return time.Unix(unixSec, 0).UTC().Format("2006-01-02 15:04:05")
}

func newRandomItemUID() ([16]byte, error) {
	var uid [16]byte
	if _, err := rand.Read(uid[:]); err != nil {
		return uid, err
	}
	return uid, nil
}

// syncGroupRow mirrors one row of the syncs table.
type syncGroupRow struct {
	ID           int64
	LocalTagID   int64
	LocalTagName string
	Symkey       []byte
	SyncID       []byte
	LocalRev     uint64
	HLCWallMS    uint64
	HLCCounter   uint16
	Paused       bool
	LastSyncedAt *int64
	CreatedAt    int64
}

func loadSyncGroupRow(q interface {
	QueryRow(string, ...any) *sql.Row
}, syncRowID int64) (*syncGroupRow, error) {
	var r syncGroupRow
	var paused int
	var lastSynced sql.NullInt64
	var rev, wall int64
	var ctr int
	err := q.QueryRow(`
		SELECT s.id, s.local_tag_id, t.name, s.symkey, s.sync_id,
		       s.local_rev, s.hlc_wall_ms, s.hlc_counter, s.paused,
		       s.last_synced_at, s.created_at
		  FROM syncs s
		  JOIN tags t ON t.id = s.local_tag_id
		 WHERE s.id = ?`, syncRowID,
	).Scan(&r.ID, &r.LocalTagID, &r.LocalTagName, &r.Symkey, &r.SyncID,
		&rev, &wall, &ctr, &paused, &lastSynced, &r.CreatedAt)
	if err != nil {
		return nil, err
	}
	r.LocalRev = uint64(rev)
	r.HLCWallMS = uint64(wall)
	r.HLCCounter = uint16(ctr)
	r.Paused = paused != 0
	if lastSynced.Valid {
		v := lastSynced.Int64
		r.LastSyncedAt = &v
	}
	return &r, nil
}

func readSyncRevTx(tx *sql.Tx, syncRowID int64) (uint64, error) {
	var rev int64
	if err := tx.QueryRow(`SELECT local_rev FROM syncs WHERE id = ?`, syncRowID).Scan(&rev); err != nil {
		return 0, err
	}
	return uint64(rev), nil
}

func writeSyncRevAndHLCTx(tx *sql.Tx, syncRowID int64, rev uint64, clk *HLCClock) error {
	wall, ctr := clk.State()
	_, err := tx.Exec(
		`UPDATE syncs SET local_rev = ?, hlc_wall_ms = ?, hlc_counter = ? WHERE id = ?`,
		int64(rev), int64(wall), int(ctr), syncRowID,
	)
	return err
}

func upsertSyncItemTx(tx *sql.Tx, syncRowID int64, localClipID *int64, rev uint64, state SyncItemState, nowUnix int64) error {
	state.Normalize()
	cborBytes, err := state.CanonicalBytes()
	if err != nil {
		return fmt.Errorf("marshal sync_item: %w", err)
	}
	stateHash := sha256.Sum256(cborBytes)

	var clipArg any
	if localClipID != nil && *localClipID > 0 {
		clipArg = *localClipID
	}
	var delInt int
	var delAt any
	if state.Deleted {
		delInt = 1
		delAt = nowUnix
	}

	_, err = tx.Exec(`
		INSERT INTO sync_items (
			sync_row_id, item_uid, local_clip_id, local_rev, state_hash,
			content_hash, content_type, content_size, deleted, deleted_at, state_cbor
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(sync_row_id, item_uid) DO UPDATE SET
			local_clip_id = excluded.local_clip_id,
			local_rev     = excluded.local_rev,
			state_hash    = excluded.state_hash,
			content_hash  = excluded.content_hash,
			content_type  = excluded.content_type,
			content_size  = excluded.content_size,
			deleted       = excluded.deleted,
			deleted_at    = CASE
				WHEN excluded.deleted = 1 THEN COALESCE(sync_items.deleted_at, excluded.deleted_at)
				ELSE NULL
			END,
			state_cbor    = excluded.state_cbor`,
		syncRowID, state.ItemUID[:], clipArg, int64(rev), stateHash[:],
		state.ContentHashHex(), state.ContentType, int64(state.ContentSize),
		delInt, delAt, cborBytes,
	)
	return err
}

func upsertSyncSubtagTx(tx *sql.Tx, syncRowID int64, rev uint64, state SyncSubtagState, nowUnix int64) error {
	state.Normalize()
	cborBytes, err := state.CanonicalBytes()
	if err != nil {
		return fmt.Errorf("marshal sync_subtag: %w", err)
	}
	stateHash := sha256.Sum256(cborBytes)

	var delInt int
	var delAt any
	if state.Deleted {
		delInt = 1
		delAt = nowUnix
	}

	_, err = tx.Exec(`
		INSERT INTO sync_subtags (
			sync_row_id, rel_path, local_rev, state_hash, deleted, deleted_at, state_cbor
		) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(sync_row_id, rel_path) DO UPDATE SET
			local_rev  = excluded.local_rev,
			state_hash = excluded.state_hash,
			deleted    = excluded.deleted,
			deleted_at = CASE
				WHEN excluded.deleted = 1 THEN COALESCE(sync_subtags.deleted_at, excluded.deleted_at)
				ELSE NULL
			END,
			state_cbor = excluded.state_cbor`,
		syncRowID, state.RelPath, int64(rev), stateHash[:], delInt, delAt, cborBytes,
	)
	return err
}

func loadSyncItemByUIDTx(tx *sql.Tx, syncRowID int64, uid [16]byte) (state SyncItemState, localClipID *int64, found bool, err error) {
	var raw []byte
	var clipNull sql.NullInt64
	err = tx.QueryRow(
		`SELECT local_clip_id, state_cbor FROM sync_items WHERE sync_row_id = ? AND item_uid = ?`,
		syncRowID, uid[:],
	).Scan(&clipNull, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return SyncItemState{}, nil, false, nil
	}
	if err != nil {
		return SyncItemState{}, nil, false, err
	}
	if err := UnmarshalSyncMessage(raw, &state); err != nil {
		return SyncItemState{}, nil, false, err
	}
	state.Normalize()
	if clipNull.Valid {
		v := clipNull.Int64
		localClipID = &v
	}
	return state, localClipID, true, nil
}

func loadSyncItemByClipIDTx(tx *sql.Tx, syncRowID, clipID int64) (state SyncItemState, found bool, err error) {
	var raw []byte
	err = tx.QueryRow(
		`SELECT state_cbor FROM sync_items WHERE sync_row_id = ? AND local_clip_id = ?`,
		syncRowID, clipID,
	).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return SyncItemState{}, false, nil
	}
	if err != nil {
		return SyncItemState{}, false, err
	}
	if err := UnmarshalSyncMessage(raw, &state); err != nil {
		return SyncItemState{}, false, err
	}
	state.Normalize()
	return state, true, nil
}

func loadSyncSubtagTx(tx *sql.Tx, syncRowID int64, relPath string) (state SyncSubtagState, found bool, err error) {
	var raw []byte
	err = tx.QueryRow(
		`SELECT state_cbor FROM sync_subtags WHERE sync_row_id = ? AND rel_path = ?`,
		syncRowID, relPath,
	).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return SyncSubtagState{}, false, nil
	}
	if err != nil {
		return SyncSubtagState{}, false, err
	}
	if err := UnmarshalSyncMessage(raw, &state); err != nil {
		return SyncSubtagState{}, false, err
	}
	state.Normalize()
	return state, true, nil
}

// computeSyncDigest computes the order-independent XOR of all state_hash values
// in sync_items and sync_subtags for syncRowID.
func computeSyncDigest(q sqlQueryer, syncRowID int64) ([32]byte, error) {
	var digest [32]byte
	for _, query := range []string{
		`SELECT state_hash FROM sync_items WHERE sync_row_id = ?`,
		`SELECT state_hash FROM sync_subtags WHERE sync_row_id = ?`,
	} {
		rows, err := q.Query(query, syncRowID)
		if err != nil {
			return digest, err
		}
		for rows.Next() {
			var h []byte
			if err := rows.Scan(&h); err != nil {
				rows.Close()
				return digest, err
			}
			for i := 0; i < len(h) && i < 32; i++ {
				digest[i] ^= h[i]
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return digest, err
		}
		rows.Close()
	}
	return digest, nil
}

// computeSyncDigestDB computes the order-independent XOR digest inside a single
// read-only snapshot transaction so sync_items and sync_subtags are consistent.
func computeSyncDigestDB(db *sql.DB, syncRowID int64) ([32]byte, error) {
	tx, err := db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return [32]byte{}, err
	}
	defer tx.Rollback()
	return computeSyncDigest(tx, syncRowID)
}

// readSyncDelta returns up to limit combined item/subtag state records with
// local_rev > sinceRev ordered strictly by local_rev ASC, bounded by both row
// count and MaxSyncBatchBytes inside a single read-only snapshot transaction.
func readSyncDelta(db *sql.DB, syncRowID int64, sinceRev uint64, limit int) (items []SyncItemState, subtags []SyncSubtagState, batchMaxRev uint64, more bool, err error) {
	if limit <= 0 {
		limit = SyncStateBatchCap
	}
	tx, err := db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, nil, 0, false, err
	}
	defer tx.Rollback()

	type deltaRow struct {
		rev     uint64
		isItem  bool
		rawCBOR []byte
	}
	var combined []deltaRow

	readTable := func(query string, isItem bool) error {
		rows, err := tx.Query(query, syncRowID, int64(sinceRev), limit+1)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var rev int64
			var raw []byte
			if err := rows.Scan(&rev, &raw); err != nil {
				return err
			}
			combined = append(combined, deltaRow{rev: uint64(rev), isItem: isItem, rawCBOR: raw})
		}
		return rows.Err()
	}

	if err := readTable(
		`SELECT local_rev, state_cbor FROM sync_items WHERE sync_row_id = ? AND local_rev > ? ORDER BY local_rev ASC LIMIT ?`,
		true,
	); err != nil {
		return nil, nil, 0, false, err
	}
	if err := readTable(
		`SELECT local_rev, state_cbor FROM sync_subtags WHERE sync_row_id = ? AND local_rev > ? ORDER BY local_rev ASC LIMIT ?`,
		false,
	); err != nil {
		return nil, nil, 0, false, err
	}

	slices.SortFunc(combined, func(a, b deltaRow) int {
		if a.rev < b.rev {
			return -1
		}
		if a.rev > b.rev {
			return 1
		}
		return 0
	})

	if len(combined) > limit {
		more = true
		combined = combined[:limit]
	}

	// Enforce MaxSyncBatchBytes so the serialized state_batch stays comfortably
	// below MaxSyncFrameLen (always emitting at least 1 row to guarantee progress).
	var batchBytes int
	for i, r := range combined {
		if i > 0 && batchBytes+len(r.rawCBOR) > MaxSyncBatchBytes {
			more = true
			break
		}
		batchBytes += len(r.rawCBOR)
		if r.rev > batchMaxRev {
			batchMaxRev = r.rev
		}
		if r.isItem {
			var it SyncItemState
			if err := UnmarshalSyncMessage(r.rawCBOR, &it); err != nil {
				return nil, nil, 0, false, err
			}
			it.Normalize()
			items = append(items, it)
		} else {
			var st SyncSubtagState
			if err := UnmarshalSyncMessage(r.rawCBOR, &st); err != nil {
				return nil, nil, 0, false, err
			}
			st.Normalize()
			subtags = append(subtags, st)
		}
	}
	return items, subtags, batchMaxRev, more, nil
}

// lookupAuthorizedSyncBlob checks whether contentHashHex belongs to a live
// synced item in syncRowID and returns its local_clip_id and exact byte length.
func lookupAuthorizedSyncBlob(db *sql.DB, syncRowID int64, contentHashHex string) (clipID int64, size int64, ok bool, err error) {
	err = db.QueryRow(`
		SELECT c.id, octet_length(c.data)
		  FROM sync_items si
		  JOIN clips c ON c.id = si.local_clip_id
		 WHERE si.sync_row_id = ?
		   AND si.deleted = 0
		   AND si.content_hash = ?
		   AND c.content_hash = ?
		 LIMIT 1`,
		syncRowID, contentHashHex, contentHashHex,
	).Scan(&clipID, &size)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, err
	}
	return clipID, size, true, nil
}

// hasLocalBlobWithHash reports whether any clip in the local DB already stores
// the exact content bytes for contentHashHex.
func hasLocalBlobWithHash(q interface {
	QueryRow(string, ...any) *sql.Row
}, contentHashHex string) (bool, error) {
	var id int64
	err := q.QueryRow(`SELECT id FROM clips WHERE content_hash = ? LIMIT 1`, contentHashHex).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// validateSyncedLocalTagName validates a local tag path materialized by sync
// (rootName + "/" + relPath). Uses MaxSyncedLocalTagNameLen instead of the
// 50-char UI creation cap so a peer with a longer local root tag can still
// materialize valid remote subtags without stalling sync.
func validateSyncedLocalTagName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("tag name cannot be empty")
	}
	if err := checkTagNameText(name); err != nil {
		return "", err
	}
	if len(name) > MaxSyncedLocalTagNameLen {
		return "", fmt.Errorf("synced tag name too long (max %d bytes)", MaxSyncedLocalTagNameLen)
	}
	for _, seg := range strings.Split(name, "/") {
		if strings.TrimSpace(seg) == "" {
			return "", fmt.Errorf("tag name contains empty path segment")
		}
		if seg == "_api" {
			return "", fmt.Errorf("tag name contains reserved segment '_api'")
		}
	}
	return name, nil
}

// ensureTagHierarchyTx ensures fullTagName (and all its ancestor tags) exist in
// the tags table, returning the leaf tag's ID. If color is non-empty and valid
// and the leaf tag is newly created, it uses that color.
func ensureTagHierarchyTx(tx *sql.Tx, fullTagName string, preferredColor string) (int64, bool, error) {
	fullTagName, err := validateSyncedLocalTagName(fullTagName)
	if err != nil {
		return 0, false, err
	}
	var createdAny bool
	ancestors := getAncestorTagNames(fullTagName)
	for _, anc := range ancestors {
		var id int64
		err := tx.QueryRow(`SELECT id FROM tags WHERE name = ?`, anc).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			color := pickTagColorTx(tx, anc)
			if _, err := tx.Exec(`INSERT INTO tags (name, color) VALUES (?, ?)`, anc, color); err != nil {
				return 0, createdAny, fmt.Errorf("create ancestor tag %q: %w", anc, err)
			}
			createdAny = true
		} else if err != nil {
			return 0, createdAny, err
		}
	}

	var leafID int64
	err = tx.QueryRow(`SELECT id FROM tags WHERE name = ?`, fullTagName).Scan(&leafID)
	if err == nil {
		return leafID, createdAny, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, createdAny, err
	}
	color := preferredColor
	if color == "" || !isValidTagColor(color) {
		color = pickTagColorTx(tx, fullTagName)
	}
	res, err := tx.Exec(`INSERT INTO tags (name, color) VALUES (?, ?)`, fullTagName, color)
	if err != nil {
		return 0, createdAny, fmt.Errorf("create tag %q: %w", fullTagName, err)
	}
	leafID, err = res.LastInsertId()
	return leafID, true, err
}

// pickTagColorTx mirrors App.pickColorForTag without needing an App receiver.
func pickTagColorTx(tx *sql.Tx, name string) string {
	parent := getParentTagName(name)
	if parent != "" {
		var c string
		if err := tx.QueryRow(`SELECT color FROM tags WHERE name = ?`, parent).Scan(&c); err == nil && isValidTagColor(c) {
			return c
		}
	}
	var count int
	_ = tx.QueryRow(`SELECT COUNT(*) FROM tags`).Scan(&count)
	return tagColors[count%len(tagColors)]
}

// readClipSyncSnapshotTx reads a local clip's sync-relevant fields inside tx
// after prechecking byte lengths so huge blobs/headers are never allocated.
// Returns (skip=true) if the clip exceeds sync size limits.
type localClipSnapshot struct {
	ID          int64
	ContentType string
	Filename    string
	CreatedAt   int64
	IsArchived  bool
	ExpiresAt   string
	ContentHash [32]byte
	ContentSize uint64
	Metadata    map[string]string
	RelSubtags  []string
}

func readClipSyncSnapshotTx(tx *sql.Tx, clipID int64, rootName string, maxClipBytes int64) (*localClipSnapshot, bool, string, error) {
	if maxClipBytes <= 0 {
		maxClipBytes = MaxSyncableClipBytes
	}
	var totalSize, headerBytes int64
	err := tx.QueryRow(`
		SELECT octet_length(data),
		       COALESCE(octet_length(filename), 0) +
		       octet_length(content_type) +
		       COALESCE(octet_length(metadata), 2)
		  FROM clips WHERE id = ?`, clipID,
	).Scan(&totalSize, &headerBytes)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, true, "clip not found", nil
	}
	if err != nil {
		return nil, false, "", err
	}
	if totalSize > maxClipBytes {
		return nil, true, fmt.Sprintf("clip %d is %d bytes (over %d-byte sync limit)", clipID, totalSize, maxClipBytes), nil
	}
	if headerBytes > MaxSyncHeaderFieldBytes {
		return nil, true, fmt.Sprintf("clip %d header is %d bytes (over %d-byte sync limit)", clipID, headerBytes, MaxSyncHeaderFieldBytes), nil
	}

	var contentType, filename, createdRaw, hashHex, metaJSON string
	var isArchived int
	var expiresAt sql.NullString
	if err := tx.QueryRow(`
		SELECT content_type, COALESCE(filename, ''), COALESCE(CAST(created_at AS TEXT), ''),
		       COALESCE(is_archived, 0), expires_at, COALESCE(content_hash, ''), COALESCE(metadata, '{}')
		  FROM clips WHERE id = ?`, clipID,
	).Scan(&contentType, &filename, &createdRaw, &isArchived, &expiresAt, &hashHex, &metaJSON); err != nil {
		return nil, false, "", err
	}

	// Compute content_hash if somehow blank (defensive).
	var contentHash [32]byte
	decoded, hexErr := hex.DecodeString(hashHex)
	if hexErr != nil || len(decoded) != 32 {
		var data []byte
		if err := tx.QueryRow(`SELECT data FROM clips WHERE id = ?`, clipID).Scan(&data); err != nil {
			return nil, false, "", err
		}
		contentHash = sha256.Sum256(data)
		hashHex = hex.EncodeToString(contentHash[:])
		_, _ = tx.Exec(`UPDATE clips SET content_hash = ? WHERE id = ?`, hashHex, clipID)
	} else {
		copy(contentHash[:], decoded)
	}

	meta := map[string]string{}
	_ = json.Unmarshal([]byte(metaJSON), &meta)
	if len(meta) > MaxSyncMetadataEntries {
		return nil, true, fmt.Sprintf("clip %d has %d metadata entries (over %d sync limit)", clipID, len(meta), MaxSyncMetadataEntries), nil
	}

	// Canonicalize expires_at so wire states always satisfy ValidateSyncItemState.
	expiresCanonical := ""
	if expiresAt.Valid && strings.TrimSpace(expiresAt.String) != "" {
		raw := strings.TrimSpace(expiresAt.String)
		if c, ok := goTimeStringToUTC(raw); ok {
			expiresCanonical = c
		} else if _, err := time.Parse("2006-01-02 15:04:05", raw); err == nil {
			expiresCanonical = raw
		} else if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			expiresCanonical = t.UTC().Format("2006-01-02 15:04:05")
		}
	}

	// Read all tags of this clip inside rootName's subtree.
	rows, err := tx.Query(`
		SELECT t.name
		  FROM clip_tags ct
		  JOIN tags t ON t.id = ct.tag_id
		 WHERE ct.clip_id = ?
		   AND (t.name = ? OR `+underTagSQL("t.name")+`)`,
		clipID, rootName, rootName, rootName,
	)
	if err != nil {
		return nil, false, "", err
	}
	var rels []string
	for rows.Next() {
		var tname string
		if err := rows.Scan(&tname); err != nil {
			rows.Close()
			return nil, false, "", err
		}
		if rel, ok := syncRelPath(rootName, tname); ok {
			rels = append(rels, rel)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, false, "", err
	}
	rows.Close()

	return &localClipSnapshot{
		ID:          clipID,
		ContentType: cliptype.PromoteMarkdown(filename, contentType),
		Filename:    filename,
		CreatedAt:   parseClipCreatedAt(createdRaw),
		IsArchived:  isArchived != 0,
		ExpiresAt:   expiresCanonical,
		ContentHash: contentHash,
		ContentSize: uint64(totalSize),
		Metadata:    meta,
		RelSubtags:  rels,
	}, false, "", nil
}

// enrollLocalSubtreeTx scans rootName and its descendants and ensures every
// subtag and clip in the subtree has an up-to-date sync_subtags / sync_items
// row. Used on StartSync, JoinSync, and startup self-healing reconciliation.
func enrollLocalSubtreeTx(
	tx *sql.Tx,
	syncRowID int64,
	rootName string,
	clk *HLCClock,
	nodeID [32]byte,
	maxClipBytes int64,
	warnFn func(string),
) (enrolledItems []SyncItemState, enrolledSubtags []SyncSubtagState, err error) {
	rev, err := readSyncRevTx(tx, syncRowID)
	if err != nil {
		return nil, nil, err
	}
	nowUnix := time.Now().Unix()
	peerPrefix := DeriveSyncPeerPrefixHex(nodeID)

	// 1. Enroll descendant subtags.
	tagRows, err := tx.Query(
		`SELECT name, COALESCE(color, '') FROM tags WHERE `+underTagSQL("name")+` ORDER BY name`,
		rootName, rootName,
	)
	if err != nil {
		return nil, nil, err
	}
	type subtagRec struct{ rel, color string }
	var subtags []subtagRec
	for tagRows.Next() {
		var name, color string
		if err := tagRows.Scan(&name, &color); err != nil {
			tagRows.Close()
			return nil, nil, err
		}
		if rel, ok := syncRelPath(rootName, name); ok && rel != "" {
			subtags = append(subtags, subtagRec{rel: rel, color: color})
		}
	}
	if err := tagRows.Err(); err != nil {
		tagRows.Close()
		return nil, nil, err
	}
	tagRows.Close()

	for _, st := range subtags {
		existing, found, err := loadSyncSubtagTx(tx, syncRowID, st.rel)
		if err != nil {
			return nil, nil, err
		}
		if found {
			if existing.Deleted {
				// Never resurrect a tombstoned subtag during startup/reconcile scan;
				// safely prune the orphan local tag if it is now empty and unpinned.
				_, _ = tryDeleteOrphanSyncSubtagTx(tx, syncFullTagName(rootName, st.rel))
			}
			continue
		}
		hlc := clk.Now()
		state := SyncSubtagState{
			RelPath:   st.rel,
			Color:     st.color,
			ColorHLC:  hlc,
			ExistsHLC: hlc,
		}
		rev++
		if err := upsertSyncSubtagTx(tx, syncRowID, rev, state, nowUnix); err != nil {
			return nil, nil, err
		}
		enrolledSubtags = append(enrolledSubtags, state)
	}

	// 2. Enroll clips in the subtree not already tracked by sync_items.
	clipRows, err := tx.Query(`
		SELECT DISTINCT ct.clip_id
		  FROM clip_tags ct
		  JOIN tags t ON t.id = ct.tag_id
		 WHERE (t.name = ? OR `+underTagSQL("t.name")+`)
		   AND NOT EXISTS (
		       SELECT 1 FROM sync_items si
		        WHERE si.sync_row_id = ? AND si.local_clip_id = ct.clip_id
		   )
		 ORDER BY ct.clip_id ASC`,
		rootName, rootName, rootName, syncRowID,
	)
	if err != nil {
		return nil, nil, err
	}
	var clipIDs []int64
	for clipRows.Next() {
		var id int64
		if err := clipRows.Scan(&id); err != nil {
			clipRows.Close()
			return nil, nil, err
		}
		clipIDs = append(clipIDs, id)
	}
	if err := clipRows.Err(); err != nil {
		clipRows.Close()
		return nil, nil, err
	}
	clipRows.Close()

	for _, cid := range clipIDs {
		snap, skip, reason, err := readClipSyncSnapshotTx(tx, cid, rootName, maxClipBytes)
		if err != nil {
			return nil, nil, err
		}
		if skip {
			if warnFn != nil && reason != "" {
				warnFn(reason)
			}
			continue
		}
		if len(snap.RelSubtags) == 0 {
			continue
		}
		uid, err := newRandomItemUID()
		if err != nil {
			return nil, nil, err
		}
		hlc := clk.Now()
		state := buildInitialSyncItemState(uid, snap, hlc, peerPrefix)
		rev++
		clipIDCopy := cid
		if err := upsertSyncItemTx(tx, syncRowID, &clipIDCopy, rev, state, nowUnix); err != nil {
			return nil, nil, err
		}
		enrolledItems = append(enrolledItems, state)
	}

	if len(enrolledItems) > 0 || len(enrolledSubtags) > 0 {
		if err := writeSyncRevAndHLCTx(tx, syncRowID, rev, clk); err != nil {
			return nil, nil, err
		}
	}
	return enrolledItems, enrolledSubtags, nil
}

func buildInitialSyncItemState(uid [16]byte, snap *localClipSnapshot, hlc HLC, peerPrefix string) SyncItemState {
	var meta map[string]SyncMetaEntry
	if len(snap.Metadata) > 0 {
		meta = make(map[string]SyncMetaEntry, len(snap.Metadata))
		for k, v := range snap.Metadata {
			meta[k] = SyncMetaEntry{Value: v, Deleted: false, HLC: hlc}
		}
	}
	relSubtags := make(map[string]SyncSubtagMembership, len(snap.RelSubtags))
	for _, rel := range snap.RelSubtags {
		relSubtags[rel] = SyncSubtagMembership{Present: true, HLC: hlc}
	}
	state := SyncItemState{
		ItemUID:     uid,
		CreatedAt:   snap.CreatedAt,
		ContentHash: snap.ContentHash,
		ContentType: snap.ContentType,
		ContentSize: snap.ContentSize,
		ContentHLC:  hlc,
		ContentVC:   map[string]uint64{peerPrefix: 1},
		Filename:    snap.Filename,
		FilenameHLC: hlc,
		IsArchived:  snap.IsArchived,
		ArchivedHLC: hlc,
		ExpiresAt:   snap.ExpiresAt,
		ExpiresHLC:  hlc,
		Metadata:    meta,
		RelSubtags:  relSubtags,
	}
	state.Normalize()
	return state
}

// errSyncBlobNeeded is returned by applyRemoteItemTx if a required blob is not
// available locally (or in the provided fetchedBlob) so the caller can fetch it.
type errSyncBlobNeeded struct {
	ContentHash [32]byte
}

func (e errSyncBlobNeeded) Error() string {
	return fmt.Sprintf("sync blob needed: %x", e.ContentHash[:8])
}

// syncApplyOutcome reports local side effects of applying remote state so
// SyncManager can invalidate caches and emit frontend events post-commit.
type syncApplyOutcome struct {
	Changed               bool
	CreatedClipIDs        []int64
	UpdatedClipIDs        []int64
	DeletedClipIDs        []int64
	ContentChangedClipIDs []int64
	TagChanged            bool
	BroadcastItems        []SyncItemState
	BroadcastSubtags      []SyncSubtagState
}

// planRemoteItemBlobNeed inspects local state for remote.ItemUID without
// mutating the DB and returns whether remote.ContentHash must be fetched before
// calling applyRemoteItemTx.
func planRemoteItemBlobNeed(db *sql.DB, syncRowID int64, syncID []byte, remote SyncItemState) (needHash *[32]byte, err error) {
	remote.Normalize()
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	local, localClipID, found, err := loadSyncItemByUIDTx(tx, syncRowID, remote.ItemUID)
	if err != nil {
		return nil, err
	}

	var targetHash *[32]byte
	if !found {
		if remote.Deleted {
			return nil, nil
		}
		h := remote.ContentHash
		targetHash = &h
	} else {
		res := MergeItemState(syncID, local, remote)
		if !res.Changed && res.ConflictCopy == nil {
			return nil, nil
		}
		// Check if remote's blob is needed for either the merged live clip or a conflict copy.
		if !res.Merged.Deleted && (res.ContentChanged || localClipID == nil) && res.Merged.ContentHash == remote.ContentHash {
			h := remote.ContentHash
			targetHash = &h
		} else if res.ConflictCopy != nil && !res.ConflictCopy.Deleted && res.ConflictCopy.ContentHash == remote.ContentHash {
			// Only need remote blob if conflict item doesn't already exist locally.
			_, _, ccFound, err := loadSyncItemByUIDTx(tx, syncRowID, res.ConflictCopy.ItemUID)
			if err != nil {
				return nil, err
			}
			if !ccFound {
				h := remote.ContentHash
				targetHash = &h
			}
		}
	}

	if targetHash == nil {
		return nil, nil
	}
	hexHash := hex.EncodeToString(targetHash[:])
	hasLocal, err := hasLocalBlobWithHash(tx, hexHash)
	if err != nil {
		return nil, err
	}
	if hasLocal {
		return nil, nil
	}
	return targetHash, nil
}

// applyRemoteSubtagTx merges and applies one remote subtag state atomically.
func applyRemoteSubtagTx(
	tx *sql.Tx,
	syncRowID int64,
	rootName string,
	remote SyncSubtagState,
	clk *HLCClock,
	rev *uint64,
	nowUnix int64,
	out *syncApplyOutcome,
) error {
	remote.Normalize()
	local, found, err := loadSyncSubtagTx(tx, syncRowID, remote.RelPath)
	if err != nil {
		return err
	}
	var merged SyncSubtagState
	changed := false
	if !found {
		merged = remote
		changed = true
	} else {
		merged, changed = MergeSubtagState(local, remote)
	}
	if !changed {
		return nil
	}

	fullName := syncFullTagName(rootName, merged.RelPath)
	if !merged.Deleted {
		tagID, created, err := ensureTagHierarchyTx(tx, fullName, merged.Color)
		if err != nil {
			return err
		}
		if created {
			out.TagChanged = true
		}
		if merged.Color != "" && isValidTagColor(merged.Color) {
			if _, err := tx.Exec(`UPDATE tags SET color = ? WHERE id = ?`, merged.Color, tagID); err != nil {
				return err
			}
			out.TagChanged = true
		}
	} else {
		deleted, err := tryDeleteOrphanSyncSubtagTx(tx, fullName)
		if err != nil {
			return err
		}
		if deleted {
			out.TagChanged = true
		}
	}

	*rev++
	if err := upsertSyncSubtagTx(tx, syncRowID, *rev, merged, nowUnix); err != nil {
		return err
	}
	out.Changed = true
	out.BroadcastSubtags = append(out.BroadcastSubtags, merged)
	return nil
}

// tryDeleteOrphanSyncSubtagTx deletes fullName from tags iff it exists and has
// no clips, no descendant tags, no watched-folder auto-tag reference, and no
// active scoped API key (avoiding silent key revocation).
func tryDeleteOrphanSyncSubtagTx(tx *sql.Tx, fullName string) (bool, error) {
	var tagID int64
	err := tx.QueryRow(`SELECT id FROM tags WHERE name = ?`, fullName).Scan(&tagID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var clipCnt, childCnt int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM clip_tags WHERE tag_id = ?`, tagID).Scan(&clipCnt); err != nil {
		return false, err
	}
	if err := tx.QueryRow(`SELECT COUNT(*) FROM tags WHERE `+underTagSQL("name"), fullName, fullName).Scan(&childCnt); err != nil {
		return false, err
	}
	if clipCnt > 0 || childCnt > 0 {
		return false, nil
	}
	var wfCnt int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM watched_folders WHERE auto_tag_id = ?`, tagID).Scan(&wfCnt); err != nil && !isSQLiteNoSuchTable(err) {
		return false, err
	}
	if wfCnt > 0 {
		return false, nil
	}
	var apiKeyCnt int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM api_keys WHERE scoped_tag_id = ? AND is_revoked = 0`, tagID).Scan(&apiKeyCnt); err != nil && !isSQLiteNoSuchTable(err) {
		return false, err
	}
	if apiKeyCnt > 0 {
		return false, nil
	}
	if _, err := tx.Exec(`DELETE FROM tags WHERE id = ?`, tagID); err != nil {
		return false, err
	}
	return true, nil
}

// pruneDeletedSyncSubtagsTx sweeps local orphan tags whose sync_subtags row is
// deleted (bottom-up by longest path first so nested folders prune in one pass).
func pruneDeletedSyncSubtagsTx(tx *sql.Tx, syncRowID int64, rootName string, out *syncApplyOutcome) error {
	rows, err := tx.Query(
		`SELECT rel_path FROM sync_subtags WHERE sync_row_id = ? AND deleted = 1 ORDER BY LENGTH(rel_path) DESC`,
		syncRowID,
	)
	if err != nil {
		return err
	}
	var paths []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return err
		}
		paths = append(paths, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, rel := range paths {
		deleted, err := tryDeleteOrphanSyncSubtagTx(tx, syncFullTagName(rootName, rel))
		if err != nil {
			return err
		}
		if deleted {
			out.TagChanged = true
		}
	}
	return nil
}

// applyRemoteItemTx merges and applies one remote item state inside tx.
// fetchedBlob (when fetchedHash != zero) supplies bytes just downloaded from
// the peer; otherwise bytes are resolved from existing local clips.
func applyRemoteItemTx(
	tx *sql.Tx,
	syncRowID int64,
	syncID []byte,
	rootName string,
	remote SyncItemState,
	fetchedBlob []byte,
	fetchedHash *[32]byte,
	rev *uint64,
	nowUnix int64,
	out *syncApplyOutcome,
) error {
	remote.Normalize()
	local, localClipID, found, err := loadSyncItemByUIDTx(tx, syncRowID, remote.ItemUID)
	if err != nil {
		return err
	}

	var merged SyncItemState
	var conflictCopy *SyncItemState
	var contentChanged bool
	if !found {
		merged = remote
		contentChanged = !merged.Deleted
	} else {
		res := MergeItemState(syncID, local, remote)
		if !res.Changed && res.ConflictCopy == nil {
			return nil
		}
		merged = res.Merged
		conflictCopy = res.ConflictCopy
		contentChanged = res.ContentChanged
	}

	// Capture old local bytes BEFORE overwriting if we need them for a conflict copy,
	// verifying content_hash matches local.ContentHashHex() so a concurrent local write
	// cannot silently attach mismatched bytes under the old hash.
	var savedLocalBytes []byte
	var savedLocalHash [32]byte
	if conflictCopy != nil && found && localClipID != nil && conflictCopy.ContentHash == local.ContentHash {
		if err := tx.QueryRow(
			`SELECT data FROM clips WHERE id = ? AND content_hash = ?`,
			*localClipID, local.ContentHashHex(),
		).Scan(&savedLocalBytes); err == nil {
			savedLocalHash = local.ContentHash
		}
	}

	resolveBlob := func(wantHash [32]byte) ([]byte, error) {
		if fetchedHash != nil && *fetchedHash == wantHash {
			return fetchedBlob, nil
		}
		if savedLocalBytes != nil && savedLocalHash == wantHash {
			return savedLocalBytes, nil
		}
		var data []byte
		err := tx.QueryRow(`SELECT data FROM clips WHERE content_hash = ? LIMIT 1`, hex.EncodeToString(wantHash[:])).Scan(&data)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errSyncBlobNeeded{ContentHash: wantHash}
		}
		if err != nil {
			return nil, err
		}
		return data, nil
	}

	// Pre-resolve ALL blobs required by both merged and conflictCopy BEFORE
	// writing any DB rows so returning errSyncBlobNeeded leaves tx untouched
	// and never commits a merged winner while dropping its conflict copy.
	preResolved := map[[32]byte][]byte{}
	needBlobForItem := func(st SyncItemState, existingClipID *int64, cChanged bool) error {
		if st.Deleted {
			return nil
		}
		clipExists := false
		if existingClipID != nil && *existingClipID > 0 {
			var tmp int64
			if err := tx.QueryRow(`SELECT id FROM clips WHERE id = ?`, *existingClipID).Scan(&tmp); err == nil {
				clipExists = true
			}
		}
		if !clipExists || cChanged {
			if _, ok := preResolved[st.ContentHash]; !ok {
				b, err := resolveBlob(st.ContentHash)
				if err != nil {
					return err
				}
				preResolved[st.ContentHash] = b
			}
		}
		return nil
	}

	if err := needBlobForItem(merged, localClipID, contentChanged); err != nil {
		return err
	}
	if conflictCopy != nil {
		ccExisting, ccClipID, ccFound, err := loadSyncItemByUIDTx(tx, syncRowID, conflictCopy.ItemUID)
		if err != nil {
			return err
		}
		if !ccFound {
			if err := needBlobForItem(*conflictCopy, nil, !conflictCopy.Deleted); err != nil {
				return err
			}
		} else {
			ccRes := MergeItemState(syncID, ccExisting, *conflictCopy)
			if ccRes.Changed {
				if err := needBlobForItem(ccRes.Merged, ccClipID, ccRes.ContentChanged); err != nil {
					return err
				}
			}
		}
	}

	cachedResolve := func(wantHash [32]byte) ([]byte, error) {
		if b, ok := preResolved[wantHash]; ok {
			return b, nil
		}
		return resolveBlob(wantHash)
	}

	// Materialize merged state into clips + clip_tags.
	newLocalClipID, err := materializeSyncItemTx(tx, rootName, localClipID, merged, contentChanged, cachedResolve, out)
	if err != nil {
		return err
	}

	*rev++
	if err := upsertSyncItemTx(tx, syncRowID, newLocalClipID, *rev, merged, nowUnix); err != nil {
		return err
	}
	out.Changed = true
	out.BroadcastItems = append(out.BroadcastItems, merged)

	// Materialize deterministic conflict copy if created.
	if conflictCopy != nil {
		if err := applyConflictCopyTx(tx, syncRowID, syncID, rootName, *conflictCopy, cachedResolve, rev, nowUnix, out); err != nil {
			return err
		}
	}
	return nil
}

func applyConflictCopyTx(
	tx *sql.Tx,
	syncRowID int64,
	syncID []byte,
	rootName string,
	cc SyncItemState,
	resolveBlob func([32]byte) ([]byte, error),
	rev *uint64,
	nowUnix int64,
	out *syncApplyOutcome,
) error {
	existing, existingClipID, found, err := loadSyncItemByUIDTx(tx, syncRowID, cc.ItemUID)
	if err != nil {
		return err
	}
	var merged SyncItemState
	contentChanged := false
	if !found {
		merged = cc
		contentChanged = !merged.Deleted
	} else {
		res := MergeItemState(syncID, existing, cc)
		if !res.Changed {
			return nil
		}
		merged = res.Merged
		contentChanged = res.ContentChanged
	}
	newClipID, err := materializeSyncItemTx(tx, rootName, existingClipID, merged, contentChanged, resolveBlob, out)
	if err != nil {
		return err
	}
	*rev++
	if err := upsertSyncItemTx(tx, syncRowID, newClipID, *rev, merged, nowUnix); err != nil {
		return err
	}
	out.Changed = true
	out.BroadcastItems = append(out.BroadcastItems, merged)
	return nil
}

func materializeSyncItemTx(
	tx *sql.Tx,
	rootName string,
	localClipID *int64,
	state SyncItemState,
	contentChanged bool,
	resolveBlob func([32]byte) ([]byte, error),
	out *syncApplyOutcome,
) (*int64, error) {
	// Verify localClipID still exists in clips (could have been removed externally).
	var clipExists bool
	if localClipID != nil && *localClipID > 0 {
		var tmp int64
		if err := tx.QueryRow(`SELECT id FROM clips WHERE id = ?`, *localClipID).Scan(&tmp); err == nil {
			clipExists = true
		}
	}

	if state.Deleted {
		if clipExists {
			cid := *localClipID
			// Check whether the clip has any tags OUTSIDE rootName's subtree.
			var outsideCount int
			err := tx.QueryRow(`
				SELECT COUNT(*)
				  FROM clip_tags ct
				  JOIN tags t ON t.id = ct.tag_id
				 WHERE ct.clip_id = ?
				   AND NOT (t.name = ? OR `+underTagSQL("t.name")+`)`,
				cid, rootName, rootName, rootName,
			).Scan(&outsideCount)
			if err != nil {
				return nil, err
			}
			if outsideCount > 0 {
				// Preserve the local clip under its outside tags; strip only synced-subtree tags.
				if _, err := tx.Exec(`
					DELETE FROM clip_tags
					 WHERE clip_id = ?
					   AND tag_id IN (
					       SELECT id FROM tags WHERE name = ? OR `+underTagSQL("name")+`
					   )`,
					cid, rootName, rootName, rootName,
				); err != nil {
					return nil, err
				}
				out.UpdatedClipIDs = append(out.UpdatedClipIDs, cid)
				out.TagChanged = true
			} else {
				if _, err := tx.Exec(`DELETE FROM clips WHERE id = ?`, cid); err != nil {
					return nil, err
				}
				out.DeletedClipIDs = append(out.DeletedClipIDs, cid)
				out.ContentChangedClipIDs = append(out.ContentChangedClipIDs, cid)
			}
		}
		return nil, nil
	}

	// Live item: prepare metadata JSON, promoted content type, and expires_at.
	metaMap := state.LiveMetadata()
	metaJSONBytes, _ := json.Marshal(metaMap)
	if len(metaJSONBytes) == 0 {
		metaJSONBytes = []byte("{}")
	}
	contentType := cliptype.PromoteMarkdown(state.Filename, state.ContentType)
	var expiresArg any
	if state.ExpiresAt != "" {
		expiresArg = state.ExpiresAt
	}
	var isArchivedInt int
	if state.IsArchived {
		isArchivedInt = 1
	}

	var cid int64
	if !clipExists {
		data, err := resolveBlob(state.ContentHash)
		if err != nil {
			return nil, err
		}
		res, err := tx.Exec(`
			INSERT INTO clips (content_type, data, filename, created_at, is_archived, expires_at, content_hash, metadata)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			contentType, data, state.Filename, formatClipCreatedAt(state.CreatedAt),
			isArchivedInt, expiresArg, state.ContentHashHex(), string(metaJSONBytes),
		)
		if err != nil {
			return nil, fmt.Errorf("insert synced clip: %w", err)
		}
		cid, err = res.LastInsertId()
		if err != nil {
			return nil, err
		}
		out.CreatedClipIDs = append(out.CreatedClipIDs, cid)
		out.ContentChangedClipIDs = append(out.ContentChangedClipIDs, cid)
	} else {
		cid = *localClipID
		if contentChanged {
			data, err := resolveBlob(state.ContentHash)
			if err != nil {
				return nil, err
			}
			if _, err := tx.Exec(`
				UPDATE clips
				   SET content_type = ?, data = ?, filename = ?, is_archived = ?,
				       expires_at = ?, content_hash = ?, metadata = ?
				 WHERE id = ?`,
				contentType, data, state.Filename, isArchivedInt,
				expiresArg, state.ContentHashHex(), string(metaJSONBytes), cid,
			); err != nil {
				return nil, fmt.Errorf("update synced clip content: %w", err)
			}
			out.ContentChangedClipIDs = append(out.ContentChangedClipIDs, cid)
		} else {
			if _, err := tx.Exec(`
				UPDATE clips
				   SET content_type = ?, filename = ?, is_archived = ?,
				       expires_at = ?, metadata = ?
				 WHERE id = ?`,
				contentType, state.Filename, isArchivedInt,
				expiresArg, string(metaJSONBytes), cid,
			); err != nil {
				return nil, fmt.Errorf("update synced clip metadata: %w", err)
			}
		}
		out.UpdatedClipIDs = append(out.UpdatedClipIDs, cid)
	}

	// Reconcile clip_tags ONLY within rootName's subtree (preserve outside tags).
	// Mahpastes enforces same-tree tag exclusivity (at most one tag per root tree
	// per clip). Deterministically pick the single active relative subtag with the
	// highest (HLC, relPath); fall back to root "" if resurrected with no active subtag.
	chosenRel := ""
	var chosenHLC HLC
	hasChosen := false
	for rel, m := range state.RelSubtags {
		if !m.Present {
			continue
		}
		if !hasChosen || m.HLC.Compare(chosenHLC) > 0 || (m.HLC.Compare(chosenHLC) == 0 && rel > chosenRel) {
			chosenRel = rel
			chosenHLC = m.HLC
			hasChosen = true
		}
	}
	wantTagIDs := make(map[int64]bool, 1)
	full := syncFullTagName(rootName, chosenRel)
	tid, created, err := ensureTagHierarchyTx(tx, full, "")
	if err != nil {
		return nil, err
	}
	if created {
		out.TagChanged = true
	}
	wantTagIDs[tid] = true

	// Query existing tags on cid inside rootName's subtree.
	rows, err := tx.Query(`
		SELECT ct.tag_id
		  FROM clip_tags ct
		  JOIN tags t ON t.id = ct.tag_id
		 WHERE ct.clip_id = ?
		   AND (t.name = ? OR `+underTagSQL("t.name")+`)`,
		cid, rootName, rootName, rootName,
	)
	if err != nil {
		return nil, err
	}
	haveTagIDs := map[int64]bool{}
	for rows.Next() {
		var tid int64
		if err := rows.Scan(&tid); err != nil {
			rows.Close()
			return nil, err
		}
		haveTagIDs[tid] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	for tid := range haveTagIDs {
		if !wantTagIDs[tid] {
			if _, err := tx.Exec(`DELETE FROM clip_tags WHERE clip_id = ? AND tag_id = ?`, cid, tid); err != nil {
				return nil, err
			}
			out.TagChanged = true
		}
	}
	for tid := range wantTagIDs {
		if !haveTagIDs[tid] {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO clip_tags (clip_id, tag_id) VALUES (?, ?)`, cid, tid); err != nil {
				return nil, err
			}
			out.TagChanged = true
		}
	}

	return &cid, nil
}

// sweepSyncTombstones deletes tombstones older than SyncTombstoneTTL.
func sweepSyncTombstones(db *sql.DB, nowUnix int64) (int64, error) {
	cutoff := nowUnix - int64(SyncTombstoneTTL.Seconds())
	var total int64
	for _, q := range []string{
		`DELETE FROM sync_items WHERE deleted = 1 AND deleted_at IS NOT NULL AND deleted_at < ?`,
		`DELETE FROM sync_subtags WHERE deleted = 1 AND deleted_at IS NOT NULL AND deleted_at < ?`,
	} {
		res, err := db.Exec(q, cutoff)
		if err != nil {
			if isSQLiteNoSuchTable(err) {
				continue
			}
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return total, nil
}

// upsertSyncPeer records or updates a known peer for syncRowID, enforcing
// MaxStoredPeersPerSync by evicting the oldest-seen peer when over cap.
func upsertSyncPeer(db *sql.DB, syncRowID int64, peerIDStr string, seenAt *int64, nowUnix int64) error {
	if peerIDStr == "" {
		return nil
	}
	tx, err := beginWriteTx(db, "sync_peers")
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var seenArg any
	if seenAt != nil {
		seenArg = *seenAt
	}
	if _, err := tx.Exec(`
		INSERT INTO sync_peers (sync_row_id, peer_id, last_remote_rev, last_seen_at, added_at)
		VALUES (?, ?, 0, ?, ?)
		ON CONFLICT(sync_row_id, peer_id) DO UPDATE SET
			last_seen_at = COALESCE(excluded.last_seen_at, sync_peers.last_seen_at)`,
		syncRowID, peerIDStr, seenArg, nowUnix,
	); err != nil {
		return err
	}

	// Enforce cap (keep newest last_seen_at / added_at).
	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM sync_peers WHERE sync_row_id = ?`, syncRowID).Scan(&count); err != nil {
		return err
	}
	if count > MaxStoredPeersPerSync {
		excess := count - MaxStoredPeersPerSync
		if _, err := tx.Exec(`
			DELETE FROM sync_peers
			 WHERE sync_row_id = ?
			   AND peer_id IN (
			       SELECT peer_id FROM sync_peers
			        WHERE sync_row_id = ?
			        ORDER BY COALESCE(last_seen_at, 0) ASC, added_at ASC
			        LIMIT ?
			   )`, syncRowID, syncRowID, excess,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func updateSyncPeerCursor(db *sql.DB, syncRowID int64, peerIDStr string, remoteRev uint64, nowUnix int64) error {
	_, err := db.Exec(`
		UPDATE sync_peers
		   SET last_remote_rev = MAX(last_remote_rev, ?),
		       last_seen_at = ?
		 WHERE sync_row_id = ? AND peer_id = ?`,
		int64(remoteRev), nowUnix, syncRowID, peerIDStr,
	)
	return err
}

func resetSyncPeerCursor(db *sql.DB, syncRowID int64, peerIDStr string) error {
	_, err := db.Exec(
		`UPDATE sync_peers SET last_remote_rev = 0 WHERE sync_row_id = ? AND peer_id = ?`,
		syncRowID, peerIDStr,
	)
	return err
}

func listSyncPeers(db *sql.DB, syncRowID int64) ([]string, map[string]uint64, error) {
	rows, err := db.Query(`
		SELECT peer_id, last_remote_rev
		  FROM sync_peers
		 WHERE sync_row_id = ?
		 ORDER BY COALESCE(last_seen_at, 0) DESC, added_at DESC`,
		syncRowID,
	)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var peers []string
	cursors := map[string]uint64{}
	for rows.Next() {
		var pid string
		var rev int64
		if err := rows.Scan(&pid, &rev); err != nil {
			return nil, nil, err
		}
		peers = append(peers, pid)
		cursors[pid] = uint64(rev)
	}
	return peers, cursors, rows.Err()
}

// logSyncStoreWarn is a tiny helper for non-fatal store warnings.
func logSyncStoreWarn(msg string) {
	log.Printf("sync: %s", msg)
}
