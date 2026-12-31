package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"go-clipboard/internal/cliptype"

	_ "modernc.org/sqlite"
)

// getDataDir returns the OS-appropriate data directory for the app
// If MAHPASTES_DATA_DIR is set, it overrides the default location (useful for testing)
func getDataDir() (string, error) {
	// Check for test/custom override
	if customDir := os.Getenv("MAHPASTES_DATA_DIR"); customDir != "" {
		if err := os.MkdirAll(customDir, 0755); err != nil {
			return "", fmt.Errorf("failed to create custom data directory: %w", err)
		}
		return customDir, nil
	}

	var baseDir string

	switch runtime.GOOS {
	case "darwin":
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		baseDir = filepath.Join(homeDir, "Library", "Application Support", "mahpastes")
	case "windows":
		baseDir = filepath.Join(os.Getenv("APPDATA"), "mahpastes")
	default: // Linux and others
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		baseDir = resolveLinuxDataDir(homeDir, os.Getenv("XDG_CONFIG_HOME"))
	}

	// Create directory if it doesn't exist
	if err := os.MkdirAll(baseDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create data directory: %w", err)
	}

	return baseDir, nil
}

// resolveLinuxDataDir picks the Linux data directory. The order never moves a
// library that already exists:
//  1. $XDG_CONFIG_HOME/mahpastes when XDG_CONFIG_HOME is absolute and that
//     directory exists (a library this resolver already placed there);
//  2. ~/.config/mahpastes when it exists (every library from before XDG
//     support, which was hardcoded to this path);
//  3. $XDG_CONFIG_HOME/mahpastes for a fresh install with an absolute
//     XDG_CONFIG_HOME, else ~/.config/mahpastes.
//
// A legacy directory that cannot be inspected (anything other than "does not
// exist") counts as existing, so the app fails loudly on it instead of
// silently opening an empty library elsewhere.
func resolveLinuxDataDir(homeDir, xdgConfigHome string) string {
	legacy := filepath.Join(homeDir, ".config", "mahpastes")
	xdg := ""
	if xdgConfigHome != "" && filepath.IsAbs(xdgConfigHome) {
		xdg = filepath.Join(xdgConfigHome, "mahpastes")
	}
	if xdg == "" || xdg == legacy {
		return legacy
	}
	if _, err := os.Stat(xdg); err == nil {
		return xdg
	}
	if _, err := os.Stat(legacy); !errors.Is(err, fs.ErrNotExist) {
		return legacy
	}
	return xdg
}

// GetDataDir returns the OS-appropriate data directory for the app.
func GetDataDir() (string, error) {
	return getDataDir()
}

// initDB initializes the SQLite database and creates the 'clips' table if it doesn't exist
func initDB() (*sql.DB, error) {
	dataDir, err := getDataDir()
	if err != nil {
		return nil, fmt.Errorf("failed to get data directory: %w", err)
	}
	return initDBAt(dataDir)
}

// initDBAt initializes the SQLite database inside an explicit dataDir.
func initDBAt(dataDir string) (*sql.DB, error) {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	dbPath := filepath.Join(dataDir, "clips.db")
	log.Printf("Using database at: %s", dbPath)

	// Configure pragmas in the DSN so they are applied to every pooled
	// connection, not just the first one (db.Exec("PRAGMA ...") only
	// targets whichever connection the pool picks for that call).
	dsn := dbPath +
		"?_pragma=busy_timeout%3D5000" +
		"&_pragma=journal_mode%3Dwal" +
		"&_pragma=foreign_keys%3Don"

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open db: %w", err)
	}

	createTableSQL := `
    CREATE TABLE IF NOT EXISTS clips (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        content_type TEXT NOT NULL,
        data BLOB NOT NULL,
        filename TEXT,
        created_at DATETIME DEFAULT CURRENT_TIMESTAMP
    );`

	if _, err = db.Exec(createTableSQL); err != nil {
		return nil, fmt.Errorf("failed to create table: %w", err)
	}

	// Migrate: Add is_archived column if it doesn't exist
	_, _ = db.Exec("ALTER TABLE clips ADD COLUMN is_archived INTEGER DEFAULT 0")
	// Migrate: Add expires_at column if it doesn't exist
	_, _ = db.Exec("ALTER TABLE clips ADD COLUMN expires_at DATETIME")
	// Migrate: Add content_hash column for deduplication
	_, _ = db.Exec("ALTER TABLE clips ADD COLUMN content_hash TEXT DEFAULT ''")
	// Migrate: Add metadata column for key-value metadata (JSON)
	_, _ = db.Exec("ALTER TABLE clips ADD COLUMN metadata TEXT DEFAULT '{}'")
	if err := ensureClipListingIndexes(db); err != nil {
		db.Close()
		return nil, err
	}

	// Desktop-local Quick Paste history is intentionally omitted from backups.
	// Removing a clip (including during a restore) releases its slot.
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS quick_paste (
		clip_id INTEGER PRIMARY KEY REFERENCES clips(id) ON DELETE CASCADE,
		slot INTEGER UNIQUE CHECK (slot BETWEEN 1 AND 9),
		uses INTEGER NOT NULL DEFAULT 0,
		last_used INTEGER NOT NULL DEFAULT 0
	)`); err != nil {
		db.Close()
		return nil, fmt.Errorf("create quick paste table: %w", err)
	}

	// Create settings table
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`); err != nil {
		log.Printf("Warning: Failed to create settings table: %v", err)
	}

	// Create watched_folders table
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS watched_folders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		path TEXT NOT NULL UNIQUE,
		filter_mode TEXT NOT NULL DEFAULT 'all',
		filter_presets TEXT,
		filter_regex TEXT,
		process_existing INTEGER DEFAULT 0,
		auto_archive INTEGER DEFAULT 0,
		is_paused INTEGER DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		log.Printf("Warning: Failed to create watched_folders table: %v", err)
	}

	// Initialize global watch pause setting if not exists
	if _, err := db.Exec(`INSERT OR IGNORE INTO settings (key, value) VALUES ('global_watch_paused', 'false')`); err != nil {
		log.Printf("Warning: Failed to initialize global_watch_paused setting: %v", err)
	}

	// Create tags table
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS tags (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		color TEXT NOT NULL
	)`); err != nil {
		log.Printf("Warning: Failed to create tags table: %v", err)
	}

	// Create clip_tags join table
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS clip_tags (
		clip_id INTEGER NOT NULL,
		tag_id INTEGER NOT NULL,
		PRIMARY KEY (clip_id, tag_id),
		FOREIGN KEY (clip_id) REFERENCES clips(id) ON DELETE CASCADE,
		FOREIGN KEY (tag_id) REFERENCES tags(id) ON DELETE CASCADE
	)`); err != nil {
		log.Printf("Warning: Failed to create clip_tags table: %v", err)
	}
	// The primary key leads with clip_id; every "clips under this tag" query
	// (tag listings, folder counts, filters) needs tag_id first, or SQLite
	// builds a throwaway automatic index on each call.
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_clip_tags_tag ON clip_tags(tag_id, clip_id)`); err != nil {
		log.Printf("Warning: Failed to create clip_tags tag index: %v", err)
	}

	// Migrate: Add auto_tag_id column to watched_folders if it doesn't exist
	_, _ = db.Exec("ALTER TABLE watched_folders ADD COLUMN auto_tag_id INTEGER")

	// Create plugins table
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS plugins (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		filename TEXT UNIQUE NOT NULL,
		name TEXT NOT NULL,
		version TEXT,
		enabled INTEGER DEFAULT 1,
		status TEXT DEFAULT 'enabled',
		error_count INTEGER DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		log.Printf("Warning: Failed to create plugins table: %v", err)
	}

	// Create plugin_permissions table
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS plugin_permissions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		plugin_id INTEGER NOT NULL,
		permission_type TEXT NOT NULL,
		path TEXT NOT NULL,
		granted_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (plugin_id) REFERENCES plugins(id) ON DELETE CASCADE
	)`); err != nil {
		log.Printf("Warning: Failed to create plugin_permissions table: %v", err)
	}

	// Migrate: Add pending_reconfirm column to plugin_permissions if it doesn't exist
	_, _ = db.Exec("ALTER TABLE plugin_permissions ADD COLUMN pending_reconfirm INTEGER DEFAULT 0")

	// Create plugin_storage table
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS plugin_storage (
		plugin_id INTEGER NOT NULL,
		key TEXT NOT NULL,
		value BLOB,
		PRIMARY KEY (plugin_id, key),
		FOREIGN KEY (plugin_id) REFERENCES plugins(id) ON DELETE CASCADE
	)`); err != nil {
		log.Printf("Warning: Failed to create plugin_storage table: %v", err)
	}

	// Migrate: Add source_url column to plugins if it doesn't exist
	_, _ = db.Exec("ALTER TABLE plugins ADD COLUMN source_url TEXT DEFAULT ''")

	// Create app_settings table
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS app_settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`); err != nil {
		log.Printf("Warning: Failed to create app_settings table: %v", err)
	}

	// Create api_keys table
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS api_keys (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		key_hash TEXT NOT NULL UNIQUE,
		key_prefix TEXT NOT NULL,
		role TEXT NOT NULL DEFAULT 'viewer',
		scoped_tag_id INTEGER,
		is_revoked INTEGER DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		last_used_at DATETIME,
		revoked_at DATETIME,
		FOREIGN KEY (scoped_tag_id) REFERENCES tags(id) ON DELETE SET NULL
	)`); err != nil {
		log.Printf("Warning: Failed to create api_keys table: %v", err)
	}

	// Migrate: add revoked_at to pre-existing tables. Must run BEFORE the FK
	// rebuild below, which copies the column across.
	if !hasColumn(db, "api_keys", "revoked_at") {
		if _, err := db.Exec(`ALTER TABLE api_keys ADD COLUMN revoked_at DATETIME`); err != nil {
			log.Printf("Warning: failed to add api_keys.revoked_at: %v", err)
		}
	}

	// Backfill: keys revoked before revoked_at existed have no timestamp, so the
	// retention sweep can't age them out. Stamp them now — they get the full
	// retention window measured from this upgrade rather than being purged
	// immediately or lingering forever. Matches zero rows on every later start.
	if _, err := db.Exec(
		`UPDATE api_keys SET revoked_at = CURRENT_TIMESTAMP WHERE is_revoked = 1 AND revoked_at IS NULL`,
	); err != nil {
		log.Printf("Warning: failed to backfill api_keys.revoked_at: %v", err)
	}

	// Migrate: api_keys.scoped_tag_id was originally ON DELETE CASCADE, which
	// silently deleted user API keys when a scoped tag was deleted. Rebuild the
	// table with ON DELETE SET NULL so the key row is preserved for audit.
	// SQLite can't change FK actions in place — use the table-rebuild pattern.
	if needsAPIKeysScopedTagMigration(db) {
		if err := migrateAPIKeysScopedTagSetNull(db); err != nil {
			log.Printf("Warning: api_keys FK migration failed: %v", err)
		}
	}

	// Trigger: auto-revoke any key whose scope gets NULLed out (migration or
	// future tag deletes). Preserves the row for audit; denies access because
	// is_revoked = 1 is checked in the auth middleware. The revoked_at stamp
	// starts this key's retention clock — COALESCE so re-NULLing an
	// already-revoked key can't extend a window that is already running.
	//
	// Dropped and recreated rather than CREATE TRIGGER IF NOT EXISTS: DBs from
	// before revoked_at existed already hold the old body, and IF NOT EXISTS
	// would leave it in place, stranding trigger-revoked keys with a NULL stamp.
	if _, err := db.Exec(`DROP TRIGGER IF EXISTS api_keys_revoke_on_scope_null`); err != nil {
		log.Printf("Warning: failed to drop api_keys_revoke_on_scope_null trigger: %v", err)
	}
	if _, err := db.Exec(`
		CREATE TRIGGER api_keys_revoke_on_scope_null
		AFTER UPDATE OF scoped_tag_id ON api_keys
		WHEN NEW.scoped_tag_id IS NULL AND OLD.scoped_tag_id IS NOT NULL
		BEGIN
			UPDATE api_keys
			SET is_revoked = 1,
			    revoked_at = COALESCE(revoked_at, CURRENT_TIMESTAMP)
			WHERE id = NEW.id;
		END;
	`); err != nil {
		log.Printf("Warning: failed to create api_keys_revoke_on_scope_null trigger: %v", err)
	}

	// Create shares table (publisher-side publications)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS shares (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		tag_id      INTEGER NOT NULL,
		symkey      BLOB    NOT NULL,
		share_id    BLOB    NOT NULL UNIQUE,
		last_seq    INTEGER NOT NULL DEFAULT 0,
		clips_sent  INTEGER NOT NULL DEFAULT 0,
		status      TEXT    NOT NULL DEFAULT 'active',
		created_at  INTEGER NOT NULL,
		FOREIGN KEY (tag_id) REFERENCES tags(id) ON DELETE CASCADE
	)`); err != nil {
		log.Printf("Warning: Failed to create shares table: %v", err)
	}
	if _, err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_shares_tag_id ON shares(tag_id)`); err != nil {
		log.Printf("Warning: Failed to create idx_shares_tag_id: %v", err)
	}

	// Create follows table (follower-side subscriptions)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS follows (
		id              INTEGER PRIMARY KEY AUTOINCREMENT,
		remote_peer_id  TEXT    NOT NULL,
		symkey          BLOB    NOT NULL,
		local_tag_id    INTEGER NOT NULL,
		last_seq        INTEGER NOT NULL DEFAULT 0,
		clips_received  INTEGER NOT NULL DEFAULT 0,
		last_seen_at    INTEGER,
		created_at      INTEGER NOT NULL,
		FOREIGN KEY (local_tag_id) REFERENCES tags(id) ON DELETE RESTRICT
	)`); err != nil {
		log.Printf("Warning: Failed to create follows table: %v", err)
	}
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_follows_peer ON follows(remote_peer_id)`); err != nil {
		log.Printf("Warning: Failed to create idx_follows_peer: %v", err)
	}

	// Create share_ring table (persisted envelope ciphertext for catch-up)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS share_ring (
		id             INTEGER PRIMARY KEY AUTOINCREMENT,
		publication_id INTEGER NOT NULL,
		seq            INTEGER NOT NULL,
		kind           TEXT    NOT NULL,
		envelope_bytes BLOB    NOT NULL,
		ts             INTEGER NOT NULL,
		FOREIGN KEY (publication_id) REFERENCES shares(id) ON DELETE CASCADE
	)`); err != nil {
		log.Printf("Warning: Failed to create share_ring table: %v", err)
	}
	if _, err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_share_ring_pub_seq ON share_ring(publication_id, seq)`); err != nil {
		log.Printf("Warning: Failed to create idx_share_ring_pub_seq: %v", err)
	}
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_share_ring_ts ON share_ring(ts)`); err != nil {
		log.Printf("Warning: Failed to create idx_share_ring_ts: %v", err)
	}

	// Add paused column to follows (idempotent — ALTER fails silently if column exists).
	// Shares use the existing status column: status="paused" is a first-class value.
	_, _ = db.Exec("ALTER TABLE follows ADD COLUMN paused INTEGER NOT NULL DEFAULT 0")

	if err := ensureSyncSchema(db); err != nil {
		log.Printf("Warning: Failed to create sync tables: %v", err)
	}

	// Create share_links table (revocable per-clip public URLs served at /s/{token}).
	// Only the token's SHA-256 hash is stored; a DB leak yields no working links.
	// ON DELETE CASCADE removes links automatically when their clip is deleted.
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS share_links (
		id             INTEGER PRIMARY KEY AUTOINCREMENT,
		clip_id        INTEGER NOT NULL,
		token_hash     TEXT    NOT NULL UNIQUE,
		token_prefix   TEXT    NOT NULL,
		name           TEXT,
		created_by     INTEGER,
		is_revoked     INTEGER NOT NULL DEFAULT 0,
		expires_at     DATETIME,
		max_downloads  INTEGER,
		download_count INTEGER NOT NULL DEFAULT 0,
		created_at     DATETIME DEFAULT CURRENT_TIMESTAMP,
		last_used_at   DATETIME,
		FOREIGN KEY (clip_id) REFERENCES clips(id) ON DELETE CASCADE
	)`); err != nil {
		log.Printf("Warning: Failed to create share_links table: %v", err)
	}
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_share_links_clip ON share_links(clip_id)`); err != nil {
		log.Printf("Warning: Failed to create idx_share_links_clip: %v", err)
	}

	if err := ensureLibraryVersion(db); err != nil {
		log.Printf("Warning: library version counter unavailable: %v", err)
	}

	// Without it content search scans every text clip, as it did before the
	// index existed.
	if err := ensureSearchIndex(db); err != nil {
		log.Printf("Warning: search index unavailable: %v", err)
	}

	// Promote legacy Markdown clips whose MIME type was supplied inconsistently
	// by browsers, operating systems, or API clients.
	if err := promoteMarkdownClipTypes(db); err != nil {
		log.Printf("Warning: Markdown content-type migration failed: %v", err)
	}

	if err := normalizeTagColors(db); err != nil {
		log.Printf("Warning: tag color normalization failed: %v", err)
	}

	// Backfill content hashes for existing clips that don't have one
	backfillContentHashes(db)

	// Normalize any clips.expires_at rows written by older builds (Go time.Time
	// String() format, which SQLite cannot compare correctly) to canonical UTC.
	migrateClipExpiresAtToUTC(db)

	return db, nil
}

type sqlExecer interface {
	Exec(query string, args ...interface{}) (sql.Result, error)
}

// sqlHandle is the read/write subset shared by *sql.DB and *sql.Tx, so helpers
// can run either standalone or inside a caller's transaction.
type sqlHandle interface {
	sqlExecer
	QueryRow(query string, args ...interface{}) *sql.Row
}

// beginWriteTx begins a transaction that already holds SQLite's write lock.
// Every transaction that reads before it writes must start here.
//
// database/sql's Begin is a deferred BEGIN (the DSN sets no _txlock), so a
// transaction takes no lock until its first statement. When that statement is
// a read, the transaction is pinned to a WAL read snapshot and its first write
// has to upgrade it — and SQLite refuses that upgrade with SQLITE_BUSY at once
// while any other connection holds the write lock (the busy handler, and with
// it busy_timeout, runs only for a connection with no transaction open), or
// with SQLITE_BUSY_SNAPSHOT when another writer committed after the snapshot
// was taken, because that snapshot can never become writable. Either way the
// transaction fails in microseconds over a lock it would have been granted a
// moment later; the share emission, whose caller only logs, lost clips that
// way without a trace.
//
// So the first statement is a write: a DELETE that matches no row, which
// changes nothing but takes the write lock from the no-transaction state,
// where busy_timeout applies. A concurrent writer is waited out, the lock is
// held to Commit or Rollback, and every read after it sees the latest
// committed state. (The file provider's `UPDATE fp_state SET version=version`
// is the same move.) A DSN-wide _txlock=immediate would do this for every
// Begin, including the read-only snapshots that must not stall writers; this
// keeps the lock to the transactions that need it.
//
// lockTable must name a table the transaction is about to write anyway, which
// keeps this working on the minimal schemas some tests build. It is spliced
// into the SQL, so it must be a constant.
func beginWriteTx(db *sql.DB, lockTable string) (*sql.Tx, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec("DELETE FROM " + lockTable + " WHERE 0"); err != nil {
		_ = tx.Rollback()
		return nil, fmt.Errorf("take write lock: %w", err)
	}
	return tx, nil
}

// sqlQueryer is the multi-row read subset shared by *sql.DB and *sql.Tx, so a
// helper can be pointed at a caller's transaction to read from that
// transaction's snapshot instead of whatever the pool hands it.
type sqlQueryer interface {
	Query(query string, args ...interface{}) (*sql.Rows, error)
}

// normalizeTagColors resets every tag color isValidTagColor refuses to the
// default. Colors are interpolated into the UI's markup, and before UpdateTag
// validated them any REST editor or plugin could store anything — as can a
// backup, which is why RestoreBackup runs this too. Idempotent.
func normalizeTagColors(db interface {
	sqlQueryer
	sqlExecer
}) error {
	rows, err := db.Query(`SELECT id, COALESCE(color, '') FROM tags`)
	if err != nil {
		return err
	}
	var bad []int64
	for rows.Next() {
		var id int64
		var color string
		if err := rows.Scan(&id, &color); err != nil {
			rows.Close()
			return err
		}
		if !isValidTagColor(color) {
			bad = append(bad, id)
			log.Printf("tag %d: color %q is not a hex color or a CSS keyword; resetting it to %s", id, color, tagColors[0])
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range bad {
		if _, err := db.Exec(`UPDATE tags SET color = ? WHERE id = ?`, tagColors[0], id); err != nil {
			return err
		}
	}
	return nil
}

func promoteMarkdownClipTypes(db sqlExecer) error {
	_, err := db.Exec(`
		UPDATE clips
		SET content_type = ?
		WHERE filename IS NOT NULL
		  AND (LOWER(filename) LIKE '%.md' OR LOWER(filename) LIKE '%.markdown')
		  AND content_type <> ?`, cliptype.MarkdownContentType, cliptype.MarkdownContentType)
	return err
}

// The startup check must not walk media blobs to reach expires_at. Modern
// UTC timestamps are 19 characters, shorter than every legacy value with a
// zone offset and abbreviation. Leave those rows in SQLite.
const legacyExpiriesSQL = `SELECT id, CAST(expires_at AS TEXT)
	FROM clips INDEXED BY ` + clipListingIndex + `
	WHERE expires_at IS NOT NULL AND length(CAST(expires_at AS TEXT)) > 19`

// migrateClipExpiresAtToUTC rewrites any clips.expires_at stored in Go's
// time.Time.String() format — a local-zone string with a monotonic-clock suffix
// that SQLite cannot parse or compare against CURRENT_TIMESTAMP — into canonical
// UTC text. Older builds bound a raw *time.Time, which serialized that way and
// made expiry comparisons (and the cleanup reaper) wrong on non-UTC servers.
// Idempotent: rows already in canonical form do not parse as a Go time string
// and are left untouched.
func migrateClipExpiresAtToUTC(db *sql.DB) {
	rows, err := db.Query(legacyExpiriesSQL)
	if err != nil {
		log.Printf("Warning: expires_at migration query failed: %v", err)
		return
	}
	type fix struct {
		id  int64
		val string
	}
	var fixes []fix
	for rows.Next() {
		var id int64
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			continue
		}
		if canonical, ok := goTimeStringToUTC(raw); ok {
			fixes = append(fixes, fix{id, canonical})
		}
	}
	rows.Close()

	for _, f := range fixes {
		if _, err := db.Exec("UPDATE clips SET expires_at = ? WHERE id = ?", f.val, f.id); err != nil {
			log.Printf("Warning: expires_at migration update for clip %d failed: %v", f.id, err)
		}
	}
	if len(fixes) > 0 {
		log.Printf("Normalized expires_at to UTC for %d clips", len(fixes))
	}
}

// goTimeStringToUTC parses a Go time.Time.String() value (optionally carrying a
// " m=±..." monotonic-clock suffix) and returns it as canonical UTC text
// ("2006-01-02 15:04:05"). It returns ("", false) for any value not in that
// format — including rows already in canonical form — which makes the caller's
// migration idempotent.
func goTimeStringToUTC(s string) (string, bool) {
	if i := strings.Index(s, " m="); i >= 0 {
		s = s[:i]
	}
	t, err := time.Parse("2006-01-02 15:04:05.999999999 -0700 MST", s)
	if err != nil {
		return "", false
	}
	return t.UTC().Format("2006-01-02 15:04:05"), true
}

// InitDB initializes the SQLite database.
func InitDB() (*sql.DB, error) {
	return initDB()
}

// InitDBAt initializes the SQLite database inside the given directory.
func InitDBAt(dataDir string) (*sql.DB, error) {
	return initDBAt(dataDir)
}

// backfillContentHashes computes SHA-256 hashes for any clips missing a content_hash.
// This runs on startup after migrations so that existing clips get hashes for deduplication.
func backfillContentHashes(db *sql.DB) {
	rows, err := db.Query("SELECT id, data FROM clips WHERE content_hash = ''")
	if err != nil {
		log.Printf("Warning: Failed to query clips for hash backfill: %v", err)
		return
	}
	defer rows.Close()

	updated := 0
	for rows.Next() {
		var id int64
		var data []byte
		if err := rows.Scan(&id, &data); err != nil {
			log.Printf("Warning: Failed to scan clip %d for hash backfill: %v", id, err)
			continue
		}

		hash := sha256.Sum256(data)
		hashHex := hex.EncodeToString(hash[:])

		if _, err := db.Exec("UPDATE clips SET content_hash = ? WHERE id = ?", hashHex, id); err != nil {
			log.Printf("Warning: Failed to update content_hash for clip %d: %v", id, err)
			continue
		}
		updated++
	}

	if err := rows.Err(); err != nil {
		log.Printf("Warning: Error during hash backfill iteration: %v", err)
	}

	if updated > 0 {
		log.Printf("Backfilled content_hash for %d clips", updated)
	}
}

// migrateFailHook, if non-nil, is invoked inside migrateAPIKeysScopedTagSetNull
// AFTER PRAGMA foreign_keys=OFF but BEFORE the table rebuild commits.
// Returning a non-nil error forces the migration's error path so tests can
// verify the deferred PRAGMA foreign_keys=ON still runs and the connection
// can't be returned to the pool with FK checks disabled. Production code
// leaves this nil.
var migrateFailHook func() error

// hasColumn reports whether table has the named column. A failed PRAGMA (or a
// missing table) reports false, which makes callers attempt the ADD COLUMN and
// log there rather than silently skipping a migration.
func hasColumn(db *sql.DB, table, column string) bool {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return false
		}
		if name == column {
			return true
		}
	}
	return false
}

// needsAPIKeysScopedTagMigration returns true iff the api_keys table's SQL
// still contains "ON DELETE CASCADE" on scoped_tag_id.
func needsAPIKeysScopedTagMigration(db *sql.DB) bool {
	var tableSQL string
	err := db.QueryRow(`SELECT sql FROM sqlite_master WHERE type='table' AND name='api_keys'`).Scan(&tableSQL)
	if err != nil {
		return false
	}
	return strings.Contains(tableSQL, "scoped_tag_id") && strings.Contains(tableSQL, "ON DELETE CASCADE")
}

// migrateAPIKeysScopedTagSetNull rebuilds api_keys with SET NULL instead of
// CASCADE on scoped_tag_id. Uses the standard SQLite table-rebuild pattern.
// Grabs a dedicated connection so PRAGMA foreign_keys=OFF doesn't leak to
// the pool — and guarantees we re-enable FK checks before the conn returns
// to the pool, even on the error path.
func migrateAPIKeysScopedTagSetNull(db *sql.DB) error {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire conn: %w", err)
	}
	// CRITICAL: restore foreign_keys BEFORE conn.Close(). conn.Close() returns
	// the connection to the pool; a FK-disabled pooled conn would silently
	// undermine every future query. LIFO defer: the inner defer runs first.
	defer conn.Close()
	defer func() {
		if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys=ON`); err != nil {
			log.Printf("CRITICAL: failed to re-enable foreign_keys on migration conn: %v", err)
		}
	}()

	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys=OFF`); err != nil {
		return fmt.Errorf("disable FK: %w", err)
	}

	if migrateFailHook != nil {
		if err := migrateFailHook(); err != nil {
			return fmt.Errorf("test hook: %w", err)
		}
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE api_keys_new (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			key_hash TEXT NOT NULL UNIQUE,
			key_prefix TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'viewer',
			scoped_tag_id INTEGER,
			is_revoked INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			last_used_at DATETIME,
			revoked_at DATETIME,
			FOREIGN KEY (scoped_tag_id) REFERENCES tags(id) ON DELETE SET NULL
		)`); err != nil {
		return fmt.Errorf("create new: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO api_keys_new (id, name, key_hash, key_prefix, role, scoped_tag_id, is_revoked, created_at, last_used_at, revoked_at)
		SELECT id, name, key_hash, key_prefix, role, scoped_tag_id, is_revoked, created_at, last_used_at, revoked_at FROM api_keys`); err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DROP TABLE api_keys`); err != nil {
		return fmt.Errorf("drop old: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `ALTER TABLE api_keys_new RENAME TO api_keys`); err != nil {
		return fmt.Errorf("rename: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	// Deferred PRAGMA foreign_keys=ON runs next, then conn.Close().
	return nil
}

// revokedKeyRetentionDays is how long a revoked API key row is kept before the
// cleanup sweep deletes it. The row is dead for auth the instant it is revoked
// (every lookup filters is_revoked = 0); the retention window exists only so the
// revocation stays visible in the key list for a while afterwards.
const revokedKeyRetentionDays = 7

// purgeRevokedAPIKeys deletes API keys revoked more than revokedKeyRetentionDays
// ago and returns how many rows went away. Rows with a NULL revoked_at are left
// alone — initDB backfills those on upgrade, so a NULL here means the row's
// clock never started and guessing a deletion date would be wrong.
func purgeRevokedAPIKeys(db *sql.DB) (int64, error) {
	// datetime() normalizes the stored timestamp so the comparison is
	// timezone-safe, matching the expired-share-link sweep below.
	result, err := db.Exec(fmt.Sprintf(
		`DELETE FROM api_keys
		 WHERE is_revoked = 1
		   AND revoked_at IS NOT NULL
		   AND datetime(revoked_at) <= datetime('now', '-%d days')`,
		revokedKeyRetentionDays,
	))
	if err != nil {
		return 0, err
	}
	rows, _ := result.RowsAffected()
	return rows, nil
}

// Find expired IDs in the covering index first. A table scan every minute
// walks the blob of every clip with a future expiry while holding a write lock.
const deleteExpiredClipsSQL = `DELETE FROM clips WHERE id IN (
	SELECT id FROM clips INDEXED BY ` + clipListingIndex + `
	WHERE expires_at <= CURRENT_TIMESTAMP
) RETURNING id`

// deleteExpiredClips deletes every expired clip and drops its temp files, as
// the App's own delete paths do. An expired clip is often exactly the one that
// should not linger — a short-lived secret handed out by link — and a large
// one that was downloaded has a full plaintext copy in the store. RETURNING
// names the rows the DELETE took, so a clip that expires between a SELECT and
// the DELETE cannot be missed.
func deleteExpiredClips(db *sql.DB, store *TempClipStore) (int, error) {
	return deleteExpiredClipsWithSync(db, store, nil, nil)
}

func deleteExpiredClipsWithSync(db *sql.DB, store *TempClipStore, lockFn func() func(), onSyncDeleted func([]SyncClipRef)) (int, error) {
	if lockFn != nil {
		unlock := lockFn()
		defer unlock()
	}

	// Capture sync item refs and delete expired clips in a single write
	// transaction so no clip can expire between SELECT and DELETE.
	tx, err := beginWriteTx(db, "clips")
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var syncRefs []SyncClipRef
	if onSyncDeleted != nil {
		refRows, rerr := tx.Query(`
			SELECT si.sync_row_id, si.item_uid
			  FROM sync_items si
			 WHERE si.deleted = 0
			   AND si.local_clip_id IN (
			       SELECT id FROM clips INDEXED BY ` + clipListingIndex + `
			        WHERE expires_at <= CURRENT_TIMESTAMP
			   )`)
		if rerr == nil {
			for refRows.Next() {
				var r SyncClipRef
				var uidB []byte
				if err := refRows.Scan(&r.SyncRowID, &uidB); err == nil && len(uidB) == 16 {
					copy(r.ItemUID[:], uidB)
					syncRefs = append(syncRefs, r)
				}
			}
			refRows.Close()
		}
	}

	rows, err := tx.Query(deleteExpiredClipsSQL)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	if len(ids) > 0 && len(syncRefs) > 0 && onSyncDeleted != nil {
		onSyncDeleted(syncRefs)
	}
	if store != nil {
		if err := store.DeleteForClipIDs(ids); err != nil {
			log.Printf("Failed to drop temp files of expired clips: %v\n", err)
		}
	}
	return len(ids), nil
}

// cleanupJobInterval is how often StartCleanupJob runs (tests shorten it).
var cleanupJobInterval = time.Minute

// StartCleanupJob deletes expired clips every minute until ctx is cancelled.
// Tying the ticker goroutine to the Bootstrap context stops it from outliving
// the app and running db.Exec on a closed *sql.DB after Shutdown — which would
// otherwise log an error every minute and leak a goroutine per re-bootstrap.
//
// It also prunes store (nil when the temp store failed to start), subject to
// the store's own throttle. Nothing else prunes an idle headless server: there
// every large download leaves a copy (clip_snapshot.go), and the other prunes
// run only when a new file is made.
//
// thumbs (nil when the thumbnail cache failed to start) is pruned too, on its
// own throttle: entries whose content hash no clip holds any more, then the
// least recently used ones over its size cap.
func StartCleanupJob(ctx context.Context, db *sql.DB, store *TempClipStore, thumbs *ThumbnailCache) {
	startCleanupJobWithSync(ctx, db, store, thumbs, nil, nil)
}

func startCleanupJobWithSync(ctx context.Context, db *sql.DB, store *TempClipStore, thumbs *ThumbnailCache, lockFn func() func(), onSyncDeleted func([]SyncClipRef)) {
	ticker := time.NewTicker(cleanupJobInterval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				// Re-check cancellation before touching the DB: ticker.C and
				// ctx.Done() can be ready simultaneously, and Shutdown closes
				// the DB right after cancelling the context.
				select {
				case <-ctx.Done():
					return
				default:
				}
				if rows, err := deleteExpiredClipsWithSync(db, store, lockFn, onSyncDeleted); err != nil {
					log.Printf("Failed to delete expired clips: %v\n", err)
				} else if rows > 0 {
					log.Printf("Cleaned up %d expired clips\n", rows)
					thumbs.DropOrphansSoon()
				}
				if store != nil {
					if err := store.Prune(false); err != nil {
						log.Printf("Failed to prune temp clip files: %v\n", err)
					}
				}
				if thumbs != nil {
					if err := thumbs.Prune(false); err != nil {
						log.Printf("Failed to prune thumbnails: %v\n", err)
					}
				}
				// Garbage-collect expired share links. The view path already rejects
				// expired rows in SQL, so this only reclaims dead rows. datetime()
				// normalizes the stored timestamp so the comparison is timezone-safe.
				if _, err := db.Exec("DELETE FROM share_links WHERE expires_at IS NOT NULL AND datetime(expires_at) <= datetime('now')"); err != nil {
					log.Printf("Failed to delete expired share links: %v\n", err)
				}
				// Garbage-collect long-revoked API keys.
				if rows, err := purgeRevokedAPIKeys(db); err != nil {
					log.Printf("Failed to delete revoked API keys: %v\n", err)
				} else if rows > 0 {
					log.Printf("Cleaned up %d API key(s) revoked over %d days ago\n", rows, revokedKeyRetentionDays)
				}
			}
		}
	}()
}

// liveCacheKeys checks only the IDs or hashes present on disk. Keep each
// statement below SQLite's variable limit, and finish all reads before the
// caller removes anything: a failed lookup must never be treated as an orphan.
func liveCacheKeys[T int64 | string](db *sql.DB, query string, keys []T) (map[T]bool, error) {
	live := make(map[T]bool, len(keys))
	for chunk := range slices.Chunk(keys, 500) {
		if db == nil {
			return nil, errors.New("database is not initialized")
		}
		args := make([]any, len(chunk))
		for i, key := range chunk {
			args[i] = key
		}
		rows, err := db.Query(query+" IN ("+strings.TrimSuffix(strings.Repeat("?,", len(args)), ",")+")", args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var key T
			if err := rows.Scan(&key); err != nil {
				rows.Close()
				return nil, err
			}
			live[key] = true
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return live, nil
}

// clipListingIndex covers every non-blob column a gallery page shows. Every
// clips column but id and content_type is stored after the data blob, and
// reading a column past a blob walks the blob's whole overflow chain, so the
// listing, its counts and the folder/hidden-note counts read clips only
// through this index — named with INDEXED BY, because after ANALYZE on a
// library where nearly every clip is unarchived the planner prefers a table
// scan (it cannot see the blobs). LENGTH(data) is stored in the index too
// (the record header holds it, but the table read would still be one page
// per clip). One index serves every sort and supplies the default created
// order directly, so the common page query can stop at its limit.
const clipListingIndex = "idx_clips_listing"

// clipFilenameIndex serves exact-filename lookups (Markdown references,
// folder-drag matching) without touching the table.
const clipFilenameIndex = "idx_clips_by_filename"

// Keep (hash, id) together so a revision check can seek one clip even when
// its name or content is common. The same index covers duplicate summaries
// in hash order without reading through data to reach filename.
const clipHashIndex = "idx_clips_by_hash"
const createClipHashIndex = "CREATE INDEX IF NOT EXISTS " + clipHashIndex +
	" ON clips(content_hash, id, filename, content_type, is_archived, expires_at)"

// ensureClipListingIndexes creates the clip listing indexes. On an existing
// library each new index is one full read of every clip (SQLite builds an
// index by scanning the table), so the build is logged with its duration.
// Changing a column list means a new name here and the old one in the drop
// list. A missing listing index is fatal: listing queries name it.
func ensureClipListingIndexes(db *sql.DB) error {
	for _, old := range []string{
		"idx_clips_list_created", "idx_clips_list_name",
		"idx_clips_page_created", "idx_clips_page_name", "idx_clips_page_type", "idx_clips_page_size",
		"idx_clips_filename",
	} {
		if _, err := db.Exec("DROP INDEX IF EXISTS " + old); err != nil {
			log.Printf("Warning: Failed to drop old clip index %s: %v", old, err)
		}
	}
	indexes := []struct{ name, sql string }{
		{clipListingIndex, "CREATE INDEX IF NOT EXISTS " + clipListingIndex +
			" ON clips(is_archived, created_at, id, expires_at, filename, content_type, content_hash, LENGTH(data))"},
		{clipFilenameIndex, "CREATE INDEX IF NOT EXISTS " + clipFilenameIndex +
			" ON clips(filename, content_type, is_archived, expires_at, content_hash)"},
		{clipHashIndex, createClipHashIndex},
	}
	for _, idx := range indexes {
		var exists int
		_ = db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?", idx.name).Scan(&exists)
		var hasClips int
		if exists == 0 {
			_ = db.QueryRow("SELECT EXISTS (SELECT 1 FROM clips)").Scan(&hasClips)
		}
		start := time.Now()
		if hasClips == 1 {
			log.Printf("Building clip index %s (reads every clip once)...", idx.name)
		}
		if _, err := db.Exec(idx.sql); err != nil {
			return fmt.Errorf("failed to create clip index %s: %w", idx.name, err)
		}
		if hasClips == 1 {
			log.Printf("Built clip index %s in %v", idx.name, time.Since(start).Round(time.Millisecond))
		}
	}
	// Retain the old hash lookup until its covering replacement is ready.
	if _, err := db.Exec("DROP INDEX IF EXISTS idx_clips_content_hash"); err != nil {
		log.Printf("Warning: Failed to drop old hash index: %v", err)
	}
	return nil
}

// libraryVersionTables are the tables whose rows a gallery shows: clips,
// their tags and the tags themselves (names and colors on the pills).
var libraryVersionTables = []string{"clips", "clip_tags", "tags"}

// ensureLibraryVersion installs the library change counter: a one-row table
// whose version every insert, update or delete on libraryVersionTables bumps,
// by trigger, inside the writer's own statement. Triggers rather than calls at
// each write site, because the writers are many (the app, the REST API and so
// the mp CLI, plugins, watch imports, followed shares, the expiry reaper,
// restore) and most of them tell the window nothing. The gallery records the
// version when it loads and, on refocus, reloads only if it has moved
// (GetLibraryVersion). The table is deliberately not in backupTables: it
// describes this database, not the library's content.
func ensureLibraryVersion(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS library_version (
		id      INTEGER PRIMARY KEY CHECK (id = 1),
		version INTEGER NOT NULL
	)`); err != nil {
		return fmt.Errorf("create library_version: %w", err)
	}
	if _, err := db.Exec(`INSERT OR IGNORE INTO library_version (id, version) VALUES (1, 0)`); err != nil {
		return fmt.Errorf("seed library_version: %w", err)
	}
	for _, table := range libraryVersionTables {
		for _, op := range []string{"INSERT", "UPDATE", "DELETE"} {
			name := "library_version_" + table + "_" + strings.ToLower(op)
			stmt := fmt.Sprintf(`CREATE TRIGGER IF NOT EXISTS %s AFTER %s ON %s
				BEGIN
					UPDATE library_version SET version = version + 1 WHERE id = 1;
				END`, name, op, table)
			if _, err := db.Exec(stmt); err != nil {
				return fmt.Errorf("create trigger %s: %w", name, err)
			}
		}
	}
	return nil
}
