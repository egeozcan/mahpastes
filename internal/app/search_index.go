package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// The search index makes content search cost what it finds rather than what
// the library holds. Design and measurements:
// docs/plans/2026-12-24-full-text-search-index-design.md.
//
// It never decides a result. clip_search proposes clips that contain every
// trigram of a query, clip_search_pending adds the clips the index does not
// describe, and buildClipSearchClause checks each candidate's stored text with
// the same LIKE a plain scan uses. So the one thing that must always hold is:
//
//	every text-like clip is described by clip_search as its bytes are now,
//	or its id is in clip_search_pending.
//
// Triggers keep that true for every writer, whoever it is. They only ever
// write the pending table, never the FTS5 one: indexing inside a save would
// slow it down, a damaged index would block saving and deleting, and FTS5
// writes in a trigger can move last_insert_rowid(), which the upload paths
// read.

const (
	searchIndexTable   = "clip_search"
	searchPendingTable = "clip_search_pending"
)

// States of a clip_search_pending row.
const (
	searchPendingTodo     = 0 // waiting for the indexer
	searchPendingTooLarge = 1 // over maxIndexedTextBytes: scanned on every search
)

// maxIndexedTextBytes is the largest text the indexer takes on. A clip is
// indexed under the write lock, at up to a second per MiB for dense text
// (base64, CJK), and every save waits for it. Scanning takes about 3 ms per
// MiB. A clip stays marked too large until it changes, so raising this only
// speeds up clips edited afterwards.
const maxIndexedTextBytes = 256 << 10

const (
	searchBatchClips = 64
	searchBatchBytes = 128 << 10
	searchBatchPause = 10 * time.Millisecond

	// maxSearchIndexRebuilds stops a library whose index keeps failing (a bad
	// disk) from rebuilding it all day; search then scans until a restart.
	maxSearchIndexRebuilds = 3

	// maxQueryTrigrams bounds the MATCH expression for a pasted paragraph.
	maxQueryTrigrams = 32

	// searchIndexLogClips is how many clips a catch-up must cover to be worth
	// a log line.
	searchIndexLogClips = 500
)

// searchIndexInterval is how often the indexer looks for work (tests shorten
// it). A clip waiting for it is still found, only by a scan.
var searchIndexInterval = 10 * time.Second

type searchIndexObject struct{ kind, name, sql string }

// searchIndexSchema returns the index's objects in creation order. sqlite_master
// keeps this text, and ensureSearchIndex rebuilds the index when it differs, so
// any change here (tokenizer, columns, trigger conditions) reaches existing
// libraries by itself. SQLite stores the statement from the object's name on,
// so keep the words before it single-spaced and without IF NOT EXISTS.
func searchIndexSchema() []searchIndexObject {
	note := func(row string) string {
		return `INSERT INTO ` + searchPendingTable + `(clip_id, state) VALUES (` + row + `.id, 0)
		ON CONFLICT(clip_id) DO UPDATE SET state = 0;`
	}
	trigger := func(name, event, when, row string) searchIndexObject {
		return searchIndexObject{"trigger", name, `CREATE TRIGGER ` + name + ` AFTER ` + event + ` ON clips
	WHEN ` + when + `
	BEGIN
		` + note(row) + `
	END`}
	}
	return []searchIndexObject{
		// contentless: the text is already in clips. detail=none keeps only
		// which clips hold a trigram, not where, at a seventh of the size; the
		// check against the text makes positions redundant.
		{"table", searchIndexTable, `CREATE VIRTUAL TABLE ` + searchIndexTable + ` USING fts5(body, content='', contentless_delete=1, tokenize='trigram', detail='none')`},
		// No foreign key: a deleted clip's row is what tells the indexer to
		// remove it from the index.
		{"table", searchPendingTable, `CREATE TABLE ` + searchPendingTable + ` (
		clip_id INTEGER PRIMARY KEY,
		state   INTEGER NOT NULL DEFAULT 0
	)`},
		trigger("clip_search_insert", "INSERT", textClipSQL("NEW."), "NEW"),
		trigger("clip_search_update", "UPDATE OF data, content_type", textClipSQL("NEW.")+" OR "+textClipSQL("OLD."), "NEW"),
		trigger("clip_search_delete", "DELETE", textClipSQL("OLD."), "OLD"),
	}
}

// searchIndexInstalled reports whether the database holds exactly the objects
// searchIndexSchema describes.
func searchIndexInstalled(db *sql.DB) (bool, error) {
	for _, obj := range searchIndexSchema() {
		var stored string
		err := db.QueryRow(`SELECT COALESCE(sql, '') FROM sqlite_master WHERE type = ? AND name = ?`, obj.kind, obj.name).Scan(&stored)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("inspect %s: %w", obj.name, err)
		}
		if stored != obj.sql {
			return false, nil
		}
	}
	return true, nil
}

// ensureSearchIndex installs the search index, or replaces one whose definition
// is not the current one. It reads no clip: every text-like clip starts out
// pending, and the indexer works through them in the background.
func ensureSearchIndex(db *sql.DB) error {
	installed, err := searchIndexInstalled(db)
	if err != nil || installed {
		return err
	}
	return installSearchIndex(db)
}

// installSearchIndex drops whatever is there and creates an empty index with
// every text-like clip pending, in one transaction, so a crash or an error
// leaves either the old index or the new one, never triggers without their
// table.
func installSearchIndex(db *sql.DB) error {
	// Not clips: any write to it needs the pending table its triggers name, and
	// that may be what is missing.
	tx, err := beginWriteTx(db, "settings")
	if err != nil {
		return err
	}
	defer tx.Rollback()

	objects := searchIndexSchema()
	for i := len(objects) - 1; i >= 0; i-- { // triggers before the tables they write
		if _, err := tx.Exec("DROP " + objects[i].kind + " IF EXISTS " + objects[i].name); err != nil {
			return fmt.Errorf("drop %s: %w", objects[i].name, err)
		}
	}
	for _, obj := range objects {
		if _, err := tx.Exec(obj.sql); err != nil {
			return fmt.Errorf("create %s: %w", obj.name, err)
		}
	}
	// Off the listing index, which holds the type: a table scan would read
	// around every blob.
	if _, err := tx.Exec(`INSERT INTO ` + searchPendingTable + `(clip_id)
		SELECT c.id FROM clips c INDEXED BY ` + clipListingIndex + ` WHERE ` + textClipSQL("c.")); err != nil {
		return fmt.Errorf("queue clips for the search index: %w", err)
	}
	return tx.Commit()
}

// searchIndexMatch turns a query into the FTS5 expression that proposes every
// clip containing it, or "" when the index cannot help and the caller must
// scan: a query under three characters has no trigram, and FTS5 expressions
// cannot carry a NUL or invalid UTF-8.
//
// The proposal is a superset of what LIKE accepts. LIKE compares code points
// and folds ASCII only; the tokenizer decodes the same way and folds a superset
// of that, one code point to one code point, so text LIKE accepts yields the
// query's trigrams. Which trigrams are asked for is therefore free to choose.
func searchIndexMatch(query string) string {
	if !utf8.ValidString(query) || strings.ContainsRune(query, 0) {
		return ""
	}
	runes := []rune(query)
	seen := make(map[string]bool)
	var trigrams []string
	for i := 0; i+3 <= len(runes); i++ {
		if g := string(runes[i : i+3]); !seen[g] {
			seen[g] = true
			trigrams = append(trigrams, `"`+strings.ReplaceAll(g, `"`, `""`)+`"`)
		}
	}
	if n := len(trigrams); n > maxQueryTrigrams {
		spread := make([]string, maxQueryTrigrams)
		for i := range spread {
			spread[i] = trigrams[i*n/maxQueryTrigrams]
		}
		trigrams = spread
	}
	return strings.Join(trigrams, " AND ")
}

// searchIndex owns the index of one open database: whether queries may use it,
// and the goroutine that keeps it up to date. A nil *searchIndex is a database
// without one; every method accepts it.
type searchIndex struct {
	db   *sql.DB
	wake chan struct{}

	// work is held for one batch or rebuild at a time. pause holds it to keep
	// the indexer off the database during a restore or a compaction.
	work sync.Mutex

	mu       sync.Mutex
	state    searchIndexState
	gen      int // bumped by each rebuild; see queryFailed
	rebuilds int

	cancel context.CancelFunc
	done   chan struct{}
}

type searchIndexState int

const (
	searchIndexOff    searchIndexState = iota // not installed, or given up on
	searchIndexReady                          // queries may use it
	searchIndexBroken                         // waiting for the indexer to rebuild it
)

// newSearchIndex returns the index of a database initDB has prepared. When
// ensureSearchIndex failed there, the index is off and search scans.
func newSearchIndex(db *sql.DB) *searchIndex {
	x := &searchIndex{db: db, wake: make(chan struct{}, 1)}
	installed, err := searchIndexInstalled(db)
	if err != nil {
		log.Printf("Warning: search index unavailable, content search will scan clips: %v", err)
	}
	if installed {
		x.state = searchIndexReady
	}
	return x
}

// ready reports whether queries may use the index, and the generation to hand
// back to queryFailed if one goes wrong.
func (x *searchIndex) ready() (gen int, ok bool) {
	if x == nil {
		return 0, false
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.gen, x.state == searchIndexReady
}

// queryFailed records that using generation gen of the index failed with err,
// and has the indexer rebuild it unless the error is a passing one. A query
// that began before the last rebuild reports an older generation and is
// ignored, or one bad moment would use up every rebuild.
func (x *searchIndex) queryFailed(gen int, err error) {
	if isPassingSQLiteError(err) {
		log.Printf("Warning: search index was not usable for a query: %v", err)
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if gen != x.gen || x.state != searchIndexReady {
		return
	}
	if x.rebuilds >= maxSearchIndexRebuilds {
		log.Printf("Warning: search index failed again after %d rebuilds; content search will scan clips until a restart: %v", x.rebuilds, err)
		x.state = searchIndexOff
		return
	}
	log.Printf("Warning: search index failed and will be rebuilt: %v", err)
	x.state = searchIndexBroken
	x.wakeUp()
}

// isPassingSQLiteError reports whether err says something about the moment
// (another writer, a full disk, an interrupt) rather than about the index.
func isPassingSQLiteError(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, sql.ErrConnDone) {
		return true
	}
	var se *sqlite.Error
	if !errors.As(err, &se) {
		return false
	}
	switch se.Code() & 0xff {
	case sqlite3.SQLITE_BUSY, sqlite3.SQLITE_LOCKED, sqlite3.SQLITE_INTERRUPT, sqlite3.SQLITE_NOMEM,
		sqlite3.SQLITE_IOERR, sqlite3.SQLITE_FULL, sqlite3.SQLITE_CANTOPEN, sqlite3.SQLITE_READONLY:
		return true
	}
	return false
}

// start runs the indexer until ctx is cancelled or stop is called.
func (x *searchIndex) start(ctx context.Context) {
	if x == nil {
		return
	}
	ctx, x.cancel = context.WithCancel(ctx)
	x.done = make(chan struct{})
	ticker := time.NewTicker(searchIndexInterval)
	go func() {
		defer close(x.done)
		defer ticker.Stop()
		for {
			x.catchUp(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-x.wake:
			}
		}
	}()
}

// searchIndexStopTimeout bounds how long stop waits. A batch ends at its next
// statement once cancelled; only a write lock held elsewhere can keep it
// longer, for at most the connection's busy timeout.
const searchIndexStopTimeout = 6 * time.Second

// stop ends the indexer and waits for it, so the caller can close the database.
func (x *searchIndex) stop() {
	if x == nil || x.cancel == nil {
		return
	}
	x.cancel()
	select {
	case <-x.done:
	case <-time.After(searchIndexStopTimeout):
		log.Printf("search index: the indexer did not stop within %s", searchIndexStopTimeout)
	}
}

func (x *searchIndex) wakeUp() {
	select {
	case x.wake <- struct{}{}:
	default:
	}
}

// pause waits for the current batch and keeps the indexer from starting
// another until resume is called, which also wakes it.
func (x *searchIndex) pause() (resume func()) {
	if x == nil {
		return func() {}
	}
	x.work.Lock()
	return func() {
		x.work.Unlock()
		x.wakeUp()
	}
}

// catchUp indexes until nothing is pending. Between batches it sleeps for as
// long as the batch took, so a first build of a large library leaves other
// writers at least half of the write time.
func (x *searchIndex) catchUp(ctx context.Context) {
	start := time.Now()
	indexed := 0
	for ctx.Err() == nil {
		began := time.Now()
		n, more, err := x.step(ctx)
		indexed += n
		if err != nil {
			if ctx.Err() == nil && !isPassingSQLiteError(err) {
				log.Printf("Warning: search index: %v", err)
			}
			break
		}
		if !more {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(max(time.Since(began), searchBatchPause)):
		}
	}
	if indexed >= searchIndexLogClips {
		log.Printf("Search index: covered %d clips in %v", indexed, time.Since(start).Round(time.Millisecond))
	}
}

// step does one unit of work: a rebuild if a query found the index broken, or
// one batch. more reports that another step has work waiting.
func (x *searchIndex) step(ctx context.Context) (indexed int, more bool, err error) {
	x.work.Lock()
	defer x.work.Unlock()
	if ctx.Err() != nil {
		return 0, false, ctx.Err()
	}

	x.mu.Lock()
	state, gen := x.state, x.gen
	x.mu.Unlock()
	switch state {
	case searchIndexOff:
		return 0, false, nil
	case searchIndexBroken:
		return 0, true, x.rebuild()
	}

	indexed, more, err = indexPendingClips(ctx, x.db)
	if err != nil && ctx.Err() == nil && !isPassingSQLiteError(err) {
		x.queryFailed(gen, err)
	}
	return indexed, more, err
}

// rebuild replaces a broken index. Callers hold work. A passing error leaves
// it broken for the next round to retry; any other gives up on it.
func (x *searchIndex) rebuild() error {
	err := installSearchIndex(x.db)
	x.mu.Lock()
	defer x.mu.Unlock()
	if err != nil {
		if !isPassingSQLiteError(err) {
			x.state = searchIndexOff
		}
		return fmt.Errorf("rebuild: %w", err)
	}
	x.rebuilds++
	x.gen++
	x.state = searchIndexReady
	return nil
}

// indexPendingClips brings one batch of pending clips up to date, newest
// first, in one write transaction. Everything is read inside it, so an edit
// cannot land between reading a clip and marking it done.
func indexPendingClips(ctx context.Context, db *sql.DB) (indexed int, more bool, err error) {
	// Look before taking the write lock: most rounds have nothing to do.
	var waiting bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM `+searchPendingTable+` WHERE state = ?)`, searchPendingTodo).Scan(&waiting); err != nil {
		return 0, false, err
	}
	if !waiting {
		return 0, false, nil
	}

	tx, err := beginWriteTx(db, searchPendingTable)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()

	type pendingClip struct {
		id, size int64
		text     bool
	}
	var batch []pendingClip
	rows, err := tx.QueryContext(ctx, `
		SELECT p.clip_id, COALESCE(octet_length(c.data), 0), COALESCE(`+textClipSQL("c.")+`, 0)
		FROM `+searchPendingTable+` p LEFT JOIN clips c ON c.id = p.clip_id
		WHERE p.state = ? ORDER BY p.clip_id DESC LIMIT ?`, searchPendingTodo, searchBatchClips)
	if err != nil {
		return 0, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var p pendingClip
		if err := rows.Scan(&p.id, &p.size, &p.text); err != nil {
			return 0, false, err
		}
		batch = append(batch, p)
	}
	if err := rows.Err(); err != nil {
		return 0, false, err
	}
	rows.Close()

	more = len(batch) == searchBatchClips
	var taken int64
	for _, p := range batch {
		index := p.text && p.size <= maxIndexedTextBytes
		if index {
			if taken > 0 && taken+p.size > searchBatchBytes {
				more = true
				break
			}
			taken += p.size
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+searchIndexTable+` WHERE rowid = ?`, p.id); err != nil {
			return 0, false, fmt.Errorf("remove clip %d from the index: %w", p.id, err)
		}
		if p.text && !index {
			if _, err := tx.ExecContext(ctx, `UPDATE `+searchPendingTable+` SET state = ? WHERE clip_id = ?`, searchPendingTooLarge, p.id); err != nil {
				return 0, false, err
			}
			continue
		}
		if index {
			if _, err := tx.ExecContext(ctx, `INSERT INTO `+searchIndexTable+`(rowid, body) SELECT id, CAST(data AS TEXT) FROM clips WHERE id = ?`, p.id); err != nil {
				return 0, false, fmt.Errorf("index clip %d: %w", p.id, err)
			}
			indexed++
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+searchPendingTable+` WHERE clip_id = ?`, p.id); err != nil {
			return 0, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	return indexed, more, nil
}

// optimize merges the index into its smallest form, dropping what deleted and
// edited clips left behind. Callers hold pause. A failure is recorded like a
// failed query, so compacting also finds and replaces a damaged index.
func (x *searchIndex) optimize() {
	gen, ok := x.ready()
	if !ok {
		return
	}
	if _, err := x.db.Exec(`INSERT INTO ` + searchIndexTable + `(` + searchIndexTable + `) VALUES ('optimize')`); err != nil {
		x.queryFailed(gen, err)
	}
}

// withSearchIndex runs a clip query, using the index when it can help. run is
// called with indexed = true and must then set clipSearchSpec.Indexed. If that
// fails it is called again to scan instead, and only when the scan succeeds is
// the index blamed: a query that fails both ways has another problem.
func (a *App) withSearchIndex(ctx context.Context, search clipSearchSpec, run func(indexed bool) error) error {
	gen, ok := a.searchIndex.ready()
	if !ok || !search.InContent || searchIndexMatch(strings.TrimSpace(search.Query)) == "" {
		return run(false)
	}
	err := run(true)
	if err == nil || ctx.Err() != nil {
		return err
	}
	if scanErr := run(false); scanErr != nil {
		return scanErr
	}
	a.searchIndex.queryFailed(gen, err)
	return nil
}
