package app

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	sqlite3 "modernc.org/sqlite/lib"

	"go-clipboard/internal/wailsbridge"
)

// indexedLibrary is a library with its search index, whose indexer runs only
// when a test calls drainIndex.
func indexedLibrary(t *testing.T) *App {
	t.Helper()
	a := quickLibrary(t)
	a.searchIndex = newSearchIndex(a.db)
	if _, ok := a.searchIndex.ready(); !ok {
		t.Fatal("initDB did not install the search index")
	}
	return a
}

func drainIndex(t *testing.T, a *App) {
	t.Helper()
	for {
		_, more, err := a.searchIndex.step(t.Context())
		if err != nil {
			t.Fatalf("index step: %v", err)
		}
		if !more {
			return
		}
	}
}

func scalarInt(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

// reopenLibrary restarts the library, running between on its closed file.
func reopenLibrary(t *testing.T, a *App, between func(path string)) {
	t.Helper()
	if _, err := a.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		t.Fatal(err)
	}
	a.db.Close()
	if between != nil {
		dir, err := getDataDir()
		if err != nil {
			t.Fatal(err)
		}
		between(filepath.Join(dir, "clips.db"))
	}
	db, err := initDB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	a.db, a.searchIndex = db, newSearchIndex(db)
}

// damagePages overwrites the file pages dbstat lists for where, as a failing
// disk would, and reopens the library.
func damagePages(t *testing.T, a *App, where string) {
	t.Helper()
	rows, err := a.db.Query("SELECT pageno FROM dbstat WHERE " + where)
	if err != nil {
		t.Fatal(err)
	}
	var pages []int64
	for rows.Next() {
		var page int64
		if err := rows.Scan(&page); err != nil {
			t.Fatal(err)
		}
		pages = append(pages, page)
	}
	rows.Close()
	if len(pages) == 0 {
		t.Fatalf("no pages where %s", where)
	}
	size := int64(scalarInt(t, a.db, "PRAGMA page_size"))
	reopenLibrary(t, a, func(path string) {
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		for _, page := range pages {
			if _, err := f.WriteAt(bytes.Repeat([]byte{0xff}, int(size)), (page-1)*size); err != nil {
				t.Fatal(err)
			}
		}
	})
}

func pendingCount(t *testing.T, a *App) int {
	return scalarInt(t, a.db, `SELECT COUNT(*) FROM clip_search_pending`)
}

// proposed reports whether the index itself, pending clips aside, has the clip
// for query.
func proposed(t *testing.T, a *App, id int64, query string) bool {
	t.Helper()
	return scalarInt(t, a.db, `SELECT COUNT(*) FROM clip_search WHERE clip_search MATCH ? AND rowid = ?`, searchIndexMatch(query), id) == 1
}

// contentSearch returns the ids a gallery content search finds, with and
// without the index, after checking that both agree on rows, order and total.
func contentSearch(t *testing.T, a *App, query string) []int64 {
	t.Helper()
	req := ClipListRequest{Mode: "search", Query: query, SearchContent: true, Limit: maxClipPageLimit}
	var got [2][]int64
	var totals [2]int
	for i, indexed := range []bool{false, true} {
		page, err := a.listClipsPageUsing(t.Context(), req, "", indexed)
		if err != nil {
			t.Fatalf("search %q (indexed %v): %v", query, indexed, err)
		}
		totals[i] = page.Total
		for _, c := range page.Clips {
			got[i] = append(got[i], c.ID)
		}
	}
	if totals[0] != totals[1] || !slices.Equal(got[0], got[1]) {
		t.Fatalf("search %q: scan found %d %v, index %d %v", query, totals[0], got[0], totals[1], got[1])
	}

	var quick [2][]QuickPasteClip
	for i, indexed := range []bool{false, true} {
		rows, err := a.quickPasteRows(t.Context(), query, indexed)
		if err != nil {
			t.Fatalf("quick paste %q (indexed %v): %v", query, indexed, err)
		}
		quick[i] = rows
	}
	if !slices.Equal(quick[0], quick[1]) {
		t.Fatalf("quick paste %q: scan found %+v, index %+v", query, quick[0], quick[1])
	}
	return got[1]
}

// The index must never change a result. Random text over alphabets chosen to
// upset either side (case folding beyond ASCII, one-to-many byte lengths,
// invalid UTF-8, NULs, LIKE and FTS5 syntax) is searched for pieces of itself
// while clips are edited, deleted and left pending.
func TestSearchIndexAgreesWithScan(t *testing.T) {
	a := indexedLibrary(t)
	seed := time.Now().UnixNano()
	t.Logf("seed %d", seed)
	r := rand.New(rand.NewSource(seed))
	alphabets := [][]string{
		{"a", "b", "A", "B", " "},
		{"k", "K", "\u212a", "s", "S", "\u017f", "i", "I", "\u0130", "\u0131"},
		{"ä", "Ä", "ß", "ẞ", "é", "e\u0301", "a", "A"},
		{"漢", "字", "🙂", "👩\u200d💻", "x", "\ufeff", "\ufffd", "\uffff"},
		{"%", "_", `\`, `"`, "'", "*", "^", "(", ")", "-", "\n", "a"},
		{"\x00", "\xff", "\xc3", "\xe2\x82", "\x80", "\xed\xa0\x80", "a", "b", "é"},
	}
	text := func(alphabet []string, n int) string {
		var b strings.Builder
		for range n {
			b.WriteString(alphabet[r.Intn(len(alphabet))])
		}
		return b.String()
	}
	types := []string{"text/plain", "application/json", "text/html", "image/png", "TEXT/Plain"}

	matched := 0
	for round := range 12 {
		alphabet := alphabets[round%len(alphabets)]
		var bodies []string
		for range 25 {
			body := text(alphabet, r.Intn(40))
			bodies = append(bodies, body)
			qpInsert(t, a, fmt.Sprintf("c%d", r.Intn(50)), types[r.Intn(len(types))], body)
		}
		if round%3 != 0 {
			drainIndex(t, a) // otherwise search with the round's clips pending
		}
		for range 5 {
			id := r.Intn(25*(round+1)) + 1
			var err error
			switch r.Intn(3) {
			case 0:
				_, err = a.db.Exec("UPDATE clips SET data = ? WHERE id = ?", []byte(text(alphabet, 20)), id)
			case 1:
				_, err = a.db.Exec("UPDATE clips SET content_type = ? WHERE id = ?", types[r.Intn(len(types))], id)
			case 2:
				_, err = a.db.Exec("DELETE FROM clips WHERE id = ?", id)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		if round%2 == 0 {
			drainIndex(t, a)
		}
		for range 25 {
			query := text(alphabet, 1+r.Intn(5))
			if body := bodies[r.Intn(len(bodies))]; len(body) > 0 && r.Intn(3) > 0 {
				from := r.Intn(len(body))
				query = body[from:min(len(body), from+1+r.Intn(12))]
			}
			matched += len(contentSearch(t, a, query))
		}
	}
	if matched == 0 {
		t.Fatal("no query matched anything, so nothing was compared")
	}
}

// The point of the index is that a clip it rules out is never read. SQLite
// chooses the order in which it evaluates an AND and once read every clip,
// images included, before asking the index, with correct results. So this checks
// the compiled program: the index lookup comes before the first read of data.
func TestIndexedSearchAsksTheIndexBeforeReadingClips(t *testing.T) {
	a := indexedLibrary(t)
	for i := range 50 {
		qpInsert(t, a, fmt.Sprint(i), "text/plain", "some text")
	}
	drainIndex(t, a)
	clause, args := buildClipSearchClause(&clipSearchSpec{Query: "needle", InContent: true, Indexed: true})
	for _, analyzed := range []bool{false, true} {
		if analyzed {
			if _, err := a.db.Exec("ANALYZE"); err != nil {
				t.Fatal(err)
			}
		}
		root := scalarInt(t, a.db, `SELECT rootpage FROM sqlite_master WHERE name = 'clips'`)
		dataColumn := scalarInt(t, a.db, `SELECT cid FROM pragma_table_info('clips') WHERE name = 'data'`)
		rows, err := a.db.Query("EXPLAIN SELECT c.id FROM clips c INDEXED BY "+clipListingIndex+" WHERE c.is_archived = 0"+clause, args...)
		if err != nil {
			t.Fatal(err)
		}
		table := int64(-1)
		var order []string
		for rows.Next() {
			var addr, p1, p2, p3, p5 sql.NullInt64
			var op string
			var p4, comment sql.NullString
			if err := rows.Scan(&addr, &op, &p1, &p2, &p3, &p4, &p5, &comment); err != nil {
				t.Fatal(err)
			}
			switch {
			case op == "OpenRead" && p2.Int64 == int64(root):
				table = p1.Int64
			case op == "Column" && p1.Int64 == table && p2.Int64 == int64(dataColumn):
				order = append(order, "data")
			case op == "VFilter":
				order = append(order, "index")
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
		if !slices.Equal(order, []string{"index", "data"}) {
			t.Errorf("analyzed %v: evaluates %v, want the index before the data", analyzed, order)
		}
	}
}

// Every way a clip's text can change reaches the index, whoever writes it.
func TestSearchIndexFollowsWrites(t *testing.T) {
	a := indexedLibrary(t)
	exec := func(query string, args ...any) sql.Result {
		t.Helper()
		res, err := a.db.Exec(query, args...)
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return res
	}
	expect := func(when, query string, want ...int64) {
		t.Helper()
		if got := contentSearch(t, a, query); !slices.Equal(got, want) {
			t.Errorf("%s: %q found %v, want %v", when, query, got, want)
		}
	}
	// Each change is checked while pending and again once indexed.
	settle := func(when, query string, want ...int64) {
		t.Helper()
		expect(when+", pending", query, want...)
		drainIndex(t, a)
		if n := pendingCount(t, a); n != 0 {
			t.Errorf("%s: %d clips still pending", when, n)
		}
		expect(when+", indexed", query, want...)
	}

	id := qpInsert(t, a, "a", "text/plain", "first version")
	settle("insert", "first", id)
	if !proposed(t, a, id, "first") {
		t.Fatal("the clip was found without the index")
	}

	if res := exec("UPDATE clips SET data = ? WHERE id = ?", []byte("second version"), id); mustRowsAffected(t, res) != 1 {
		t.Error("the trigger's write was counted as the statement's")
	}
	settle("edit, old text", "first")
	settle("edit, new text", "second", id)
	if proposed(t, a, id, "first") {
		t.Error("the old text is still in the index")
	}

	exec("UPDATE clips SET content_type = 'image/png' WHERE id = ?", id)
	settle("no longer text", "second")
	exec("UPDATE clips SET content_type = 'application/json' WHERE id = ?", id)
	settle("text again", "second", id)

	exec("UPDATE clips SET is_archived = 0, filename = 'renamed', expires_at = NULL, metadata = '{}' WHERE id = ?", id)
	if n := pendingCount(t, a); n != 0 {
		t.Errorf("a change that leaves the text alone queued %d clips", n)
	}
	qpInsert(t, a, "pic", "image/png", "second")
	if n := pendingCount(t, a); n != 0 {
		t.Errorf("an image queued %d clips", n)
	}

	exec("DELETE FROM clips WHERE id = ?", id)
	settle("delete", "second")
	if proposed(t, a, id, "second") {
		t.Error("the deleted clip is still in the index")
	}

	// A restore can hand the id of an indexed clip to another one.
	other := qpInsert(t, a, "b", "text/plain", "original")
	drainIndex(t, a)
	exec("DELETE FROM clips WHERE id = ?", other)
	exec("INSERT INTO clips (id, content_type, data, filename) VALUES (?, 'text/plain', ?, 'c')", other, []byte("replacement"))
	settle("reused id, old text", "original")
	settle("reused id, new text", "replacement", other)

	// A restored row can hold its text as TEXT rather than a blob.
	exec("INSERT INTO clips (id, content_type, data, filename) VALUES (900, 'text/plain', 'stored as text', 'd')")
	settle("text storage class", "stored as", 900)
}

func mustRowsAffected(t *testing.T, res sql.Result) int64 {
	t.Helper()
	n, err := res.RowsAffected()
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Text over the limit is scanned instead of indexed, and moves between the two
// as it is edited.
func TestSearchIndexLeavesLargeTextToTheScan(t *testing.T) {
	a := indexedLibrary(t)
	large := strings.Repeat("x", maxIndexedTextBytes) + "needle"
	id := qpInsert(t, a, "big", "text/plain", large)
	for _, step := range []struct {
		body    string
		indexed bool
	}{{large, false}, {"small needle", true}, {large, false}} {
		if _, err := a.db.Exec("UPDATE clips SET data = ? WHERE id = ?", []byte(step.body), id); err != nil {
			t.Fatal(err)
		}
		drainIndex(t, a)
		if got := contentSearch(t, a, "needle"); !slices.Equal(got, []int64{id}) {
			t.Errorf("%d bytes: found %v", len(step.body), got)
		}
		if got := proposed(t, a, id, "needle"); got != step.indexed {
			t.Errorf("%d bytes: in the index = %v, want %v", len(step.body), got, step.indexed)
		}
	}
	// Settled: the indexer does not take the lock for it again every round.
	if _, more, err := indexPendingClips(t.Context(), a.db); more || err != nil {
		t.Errorf("a too-large clip keeps the indexer busy (more %v, err %v)", more, err)
	}
	if _, err := a.db.Exec("DELETE FROM clips WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	drainIndex(t, a)
	if n := pendingCount(t, a); n != 0 {
		t.Errorf("%d rows left for a deleted clip", n)
	}
}

// Batches are bounded by size as well as count, and a backlog of any shape
// drains completely.
func TestSearchIndexDrainsMixedBacklog(t *testing.T) {
	a := indexedLibrary(t)
	want := 0
	for i := range 3*searchBatchClips + 5 {
		size := 100
		if i%20 == 0 {
			size = searchBatchBytes - 1
		}
		if i%33 == 0 {
			size = (searchBatchBytes + maxIndexedTextBytes) / 2
		}
		qpInsert(t, a, fmt.Sprint(i), "text/plain", strings.Repeat("ab ", size/3)+"needle")
		want++
	}
	// The newest clips are the likeliest to be searched for.
	newest := scalarInt(t, a.db, `SELECT MAX(id) FROM clips`)
	for more := true; more; {
		before := pendingCount(t, a)
		text := scalarInt(t, a.db, `SELECT SUM(LENGTH(data)) FROM clips WHERE id IN (SELECT clip_id FROM clip_search_pending)`)
		n, again, err := a.searchIndex.step(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 || n > searchBatchClips || pendingCount(t, a) != before-n {
			t.Fatalf("a batch indexed %d clips and left %d of %d", n, pendingCount(t, a), before)
		}
		text -= scalarInt(t, a.db, `SELECT COALESCE(SUM(LENGTH(data)), 0) FROM clips WHERE id IN (SELECT clip_id FROM clip_search_pending)`)
		if n > 1 && text > searchBatchBytes {
			t.Fatalf("a batch of %d clips held the write lock for %d bytes", n, text)
		}
		if scalarInt(t, a.db, `SELECT COUNT(*) FROM clip_search_pending WHERE clip_id = ?`, newest) != 0 {
			t.Fatal("the newest clip was not indexed first")
		}
		more = again
	}
	if n := pendingCount(t, a); n != 0 {
		t.Fatalf("%d clips left pending", n)
	}
	if got := scalarInt(t, a.db, `SELECT COUNT(*) FROM clip_search WHERE clip_search MATCH ?`, searchIndexMatch("needle")); got != want {
		t.Fatalf("%d clips indexed, want %d", got, want)
	}
}

// A library from before the index, one whose definition changed, and one that
// lost a trigger are all rebuilt on open; an up-to-date one is left alone.
func TestSearchIndexInstallation(t *testing.T) {
	a := indexedLibrary(t)
	id := qpInsert(t, a, "a", "text/plain", "needle")
	qpInsert(t, a, "b", "image/png", "needle")
	drainIndex(t, a)

	reopen := func() { reopenLibrary(t, a, nil) }
	reopen()
	if n := pendingCount(t, a); n != 0 {
		t.Fatalf("reopening an up-to-date library queued %d clips", n)
	}

	for name, damage := range map[string][]string{
		"no index":        {"DROP TRIGGER clip_search_insert", "DROP TRIGGER clip_search_update", "DROP TRIGGER clip_search_delete", "DROP TABLE clip_search_pending", "DROP TABLE clip_search"},
		"other tokenizer": {"DROP TABLE clip_search", "CREATE VIRTUAL TABLE clip_search USING fts5(body)"},
		"missing trigger": {"DROP TRIGGER clip_search_update"},
		// Its triggers stay, so until the next start no clip can be saved.
		"lost pending table": {"DROP TABLE clip_search_pending"},
		"no pending table":   {"DROP TRIGGER clip_search_insert", "DROP TRIGGER clip_search_update", "DROP TRIGGER clip_search_delete", "DROP TABLE clip_search_pending"},
	} {
		for _, stmt := range damage {
			if _, err := a.db.Exec(stmt); err != nil {
				t.Fatalf("%s: %s: %v", name, stmt, err)
			}
		}
		reopen()
		if n := pendingCount(t, a); n != 1 {
			t.Errorf("%s: %d clips queued, want the one text clip", name, n)
		}
		if got := contentSearch(t, a, "needle"); !slices.Equal(got, []int64{id}) {
			t.Errorf("%s: found %v before indexing", name, got)
		}
		drainIndex(t, a)
		if !proposed(t, a, id, "needle") {
			t.Errorf("%s: not indexed again", name)
		}
	}
}

// A damaged index costs speed, not results: the search that meets it scans,
// the indexer rebuilds it, and saving and deleting never notice.
func TestSearchIndexDamageIsBypassedAndRepaired(t *testing.T) {
	a := indexedLibrary(t)
	id := qpInsert(t, a, "a", "text/plain", "needle")
	drainIndex(t, a)

	search := func() []int64 {
		t.Helper()
		page, err := a.listClipsPage(t.Context(), ClipListRequest{Mode: "search", Query: "needle", SearchContent: true}, "")
		if err != nil {
			t.Fatalf("search on a damaged index: %v", err)
		}
		var ids []int64
		for _, c := range page.Clips {
			ids = append(ids, c.ID)
		}
		return ids
	}
	damage := func() {
		t.Helper()
		if _, err := a.db.Exec(`UPDATE clip_search_data SET block = X'FFFFFFFFFFFFFFFF'`); err != nil {
			t.Fatal(err)
		}
	}

	for rebuild := 1; rebuild <= maxSearchIndexRebuilds; rebuild++ {
		damage()
		if rows := qpSearch(t, a, "needle"); rebuild == 1 && len(rows) != 1 {
			t.Fatalf("quick paste on a damaged index: %v", rows)
		}
		if got := search(); !slices.Equal(got, []int64{id}) {
			t.Fatalf("damaged index: found %v", got)
		}
		if _, ok := a.searchIndex.ready(); ok {
			t.Fatal("the damage went unnoticed")
		}
		extra := qpInsert(t, a, "x", "text/plain", "other")
		if _, err := a.db.Exec("DELETE FROM clips WHERE id = ?", extra); err != nil {
			t.Fatalf("delete with a damaged index: %v", err)
		}
		drainIndex(t, a)
		if _, ok := a.searchIndex.ready(); !ok || !proposed(t, a, id, "needle") {
			t.Fatalf("rebuild %d did not bring the index back", rebuild)
		}
	}

	// One that keeps failing is given up on, and search still works.
	damage()
	search()
	drainIndex(t, a)
	if _, ok := a.searchIndex.ready(); ok {
		t.Error("the index was rebuilt without limit")
	}
	if got := search(); !slices.Equal(got, []int64{id}) {
		t.Errorf("without an index: found %v", got)
	}
}

// Damage to the file can go too deep for SQLite to drop the damaged table. The
// index then stays off, but searches stay right and clips can still be saved,
// also after a restart.
func TestSearchIndexDamagedFile(t *testing.T) {
	for _, table := range []string{"clip_search_pending", "clip_search_data", "clip_search_idx", "clip_search_docsize", "clip_search_config"} {
		t.Run(table, func(t *testing.T) {
			a := indexedLibrary(t)
			id := qpInsert(t, a, "a", "text/plain", "needle")
			drainIndex(t, a)
			damagePages(t, a, "name = '"+table+"'")
			for _, when := range []string{"damaged", "after a restart"} {
				search := func() {
					t.Helper()
					page, err := a.listClipsPage(t.Context(), ClipListRequest{Mode: "search", Query: "needle", SearchContent: true}, "")
					if err != nil || len(page.Clips) != 1 || page.Clips[0].ID != id {
						t.Fatalf("%s: search found %v, err %v", when, page.Clips, err)
					}
				}
				search()
				for range 10 { // until the indexer has met the damage and settled
					_, _, _ = a.searchIndex.step(t.Context())
				}
				extra := qpInsert(t, a, "x", "text/plain", "other")
				if _, err := a.db.Exec("UPDATE clips SET data = X'41' WHERE id = ?", extra); err != nil {
					t.Fatalf("%s: edit: %v", when, err)
				}
				if _, err := a.db.Exec("DELETE FROM clips WHERE id = ?", extra); err != nil {
					t.Fatalf("%s: delete: %v", when, err)
				}
				search()
				reopenLibrary(t, a, nil)
			}
		})
	}
}

// A clip the disk cannot give back is that clip's problem: the rest is indexed
// and the index stays in use.
func TestSearchIndexSetsUnreadableClipAside(t *testing.T) {
	a := indexedLibrary(t)
	bad := qpInsert(t, a, "bad", "text/plain", strings.Repeat("bad clip ", 5000))
	good := qpInsert(t, a, "good", "text/plain", "needle")
	damagePages(t, a, "name = 'clips' AND pagetype = 'overflow' LIMIT 3 OFFSET 2")
	drainIndex(t, a)
	if _, ok := a.searchIndex.ready(); !ok || a.searchIndex.rebuilds != 0 {
		t.Errorf("the index was blamed for the clip (ready %v, %d rebuilds)", ok, a.searchIndex.rebuilds)
	}
	if !proposed(t, a, good, "needle") {
		t.Error("the readable clip was not indexed")
	}
	if state := scalarInt(t, a.db, `SELECT state FROM clip_search_pending WHERE clip_id = ?`, bad); state != searchPendingScan {
		t.Errorf("the unreadable clip is in state %d", state)
	}
}

// A full disk stops the indexer without costing the index or a clip.
func TestSearchIndexerSurvivesAFullDisk(t *testing.T) {
	a := indexedLibrary(t)
	r := rand.New(rand.NewSource(1))
	for i := range 200 {
		var b strings.Builder
		for range 4000 {
			b.WriteByte(byte('a' + r.Intn(26)))
		}
		qpInsert(t, a, fmt.Sprint(i), "text/plain", b.String()+" needle")
	}
	dir, err := getDataDir()
	if err != nil {
		t.Fatal(err)
	}
	pages := scalarInt(t, a.db, "PRAGMA page_count")
	full, err := sql.Open("sqlite", filepath.Join(dir, "clips.db")+fmt.Sprintf("?_pragma=max_page_count%%3D%d", pages+20))
	if err != nil {
		t.Fatal(err)
	}
	defer full.Close()
	x := newSearchIndex(full)
	for err == nil {
		var more bool
		if _, more, err = x.step(t.Context()); !more && err == nil {
			t.Fatal("the disk never filled up")
		}
	}
	if _, ok := x.ready(); !ok || !isPassingSQLiteError(err) {
		t.Fatalf("a full disk was blamed on the index: %v", err)
	}
	contentSearch(t, a, "needle")
	drainIndex(t, a)
	contentSearch(t, a, "needle")
}

// A query that fails with and without the index has a fault of its own.
func TestSearchIndexNotBlamedForABadQuery(t *testing.T) {
	a := indexedLibrary(t)
	qpInsert(t, a, "a", "text/plain", "needle")
	tooLong := strings.Repeat("ab", 30000) // over SQLite's LIKE pattern limit
	if _, err := a.listClipsPage(t.Context(), ClipListRequest{Mode: "search", Query: tooLong, SearchContent: true}, ""); err == nil {
		t.Skip("SQLite accepted the pattern")
	}
	if _, ok := a.searchIndex.ready(); !ok {
		t.Error("the index was blamed for a query that cannot run at all")
	}
}

// An edit can land at any point of a batch. Whatever the timing, right after
// both the clip is pending or the index has its new text.
func TestSearchIndexNeverLosesAConcurrentEdit(t *testing.T) {
	a := indexedLibrary(t)
	id := qpInsert(t, a, "a", "text/plain", "initial")
	for i := range 300 {
		if _, err := a.db.Exec("UPDATE clips SET data = ? WHERE id = ?", []byte(fmt.Sprintf("before%d", i)), id); err != nil {
			t.Fatal(err)
		}
		edited := make(chan error, 1)
		go func() {
			time.Sleep(time.Duration(i%60) * 25 * time.Microsecond)
			_, err := a.db.Exec("UPDATE clips SET data = ? WHERE id = ?", []byte(fmt.Sprintf("after%d", i)), id)
			edited <- err
		}()
		if _, _, err := a.searchIndex.step(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := <-edited; err != nil {
			t.Fatal(err)
		}
		pending := scalarInt(t, a.db, `SELECT COUNT(*) FROM clip_search_pending WHERE clip_id = ?`, id) == 1
		if !pending && !proposed(t, a, id, fmt.Sprintf("after%d", i)) {
			t.Fatalf("round %d: the clip is neither pending nor indexed with its text", i)
		}
	}
}

// While something holds the pause the indexer writes nothing, compacting and
// restoring wait their turn for it, and resuming wakes the indexer. A paused
// indexer still stops at once.
func TestSearchIndexPause(t *testing.T) {
	a, cleanup := setupTestApp(t)
	defer cleanup()
	a.searchIndex = newSearchIndex(a.db)
	backup := filepath.Join(t.TempDir(), "backup.zip")
	if err := a.CreateBackup(backup); err != nil {
		t.Fatal(err)
	}
	a.searchIndex.start(t.Context()) // its interval is far longer than this test

	waitDrained := func(when string) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); pendingCount(t, a) > 0; time.Sleep(2 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s: nothing woke the indexer", when)
			}
		}
	}
	for name, exclusive := range map[string]func() error{
		"compact": func() error { _, err := a.CompactDatabase(); return err },
		"restore": func() error { return a.RestoreBackup(backup, "keep") },
	} {
		resume := a.searchIndex.pause()
		insertTestClip(t, a, name, "text/plain", []byte("needle"))
		a.searchIndex.wakeUp()
		done := make(chan error, 1)
		go func() { done <- exclusive() }()
		select {
		case err := <-done:
			resume()
			t.Fatalf("%s ran beside another holder of the pause (err %v)", name, err)
		case <-time.After(100 * time.Millisecond):
		}
		if n := pendingCount(t, a); n != 1 {
			t.Errorf("%s: the paused indexer left %d clips pending, want 1", name, n)
		}
		resume()
		if err := <-done; err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		waitDrained(name)
	}

	resume := a.searchIndex.pause()
	defer resume()
	a.searchIndex.wakeUp()
	time.Sleep(20 * time.Millisecond)
	start := time.Now()
	a.searchIndex.stop()
	if took := time.Since(start); took > time.Second {
		t.Errorf("stopping a paused indexer took %v", took)
	}
}

// Bootstrap starts the indexer and Shutdown ends it before the database closes.
func TestBootstrapRunsTheSearchIndexer(t *testing.T) {
	library := indexedLibrary(t)
	qpInsert(t, library, "a", "text/plain", "needle")
	dir, err := getDataDir()
	if err != nil {
		t.Fatal(err)
	}
	a := NewApp()
	if err := a.Bootstrap(t.Context(), BootstrapOptions{DB: library.db, DataDir: dir, Bridge: wailsbridge.NewForTesting(), PermissionCallback: func(_, _, _ string) string { return "" }}); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); pendingCount(t, a) > 0; time.Sleep(2 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the indexer did not run")
		}
	}
	a.Shutdown(context.Background())
	select {
	case <-a.searchIndex.done:
	default:
		t.Error("the indexer outlived Shutdown")
	}
}

// A report about an index that has since been rebuilt must not cost another
// rebuild, and a passing error must not cost one at all.
func TestSearchIndexIgnoresStaleAndPassingFailures(t *testing.T) {
	a := indexedLibrary(t)
	gen, _ := a.searchIndex.ready()
	broken := errors.New("broken")

	a.searchIndex.queryFailed(gen, fmt.Errorf("listing: %w", context.Canceled))
	if _, ok := a.searchIndex.ready(); !ok {
		t.Fatal("a cancelled query was blamed on the index")
	}
	a.searchIndex.queryFailed(gen, broken)
	drainIndex(t, a)
	a.searchIndex.queryFailed(gen, broken)
	if _, ok := a.searchIndex.ready(); !ok {
		t.Fatal("a report about the previous index broke the new one")
	}
}

// Which errors are worth waiting out. A read that fails for good must not be
// one of them: the triggers would go on writing to a page nobody can read, and
// no text clip could be saved.
func TestPassingSQLiteErrors(t *testing.T) {
	for code, want := range map[int]bool{
		sqlite3.SQLITE_BUSY:            true,
		sqlite3.SQLITE_BUSY_SNAPSHOT:   true,
		sqlite3.SQLITE_FULL:            true,
		sqlite3.SQLITE_IOERR_WRITE:     true,
		sqlite3.SQLITE_IOERR_READ:      false,
		sqlite3.SQLITE_IOERR_DATA:      false,
		sqlite3.SQLITE_CORRUPT:         false,
		sqlite3.SQLITE_CORRUPT_VTAB:    false,
		sqlite3.SQLITE_ERROR:           false,
		sqlite3.SQLITE_IOERR_CORRUPTFS: false,
	} {
		if got := isPassingSQLiteCode(code); got != want {
			t.Errorf("code %d: passing = %v, want %v", code, got, want)
		}
	}
}

// Another writer holding the lock is not a fault: nothing is lost and the
// batch goes through later.
func TestSearchIndexerWaitsOutABusyDatabase(t *testing.T) {
	a := indexedLibrary(t)
	id := qpInsert(t, a, "a", "text/plain", "needle")
	dir, err := getDataDir()
	if err != nil {
		t.Fatal(err)
	}
	impatient, err := sql.Open("sqlite", filepath.Join(dir, "clips.db")+"?_pragma=busy_timeout%3D1")
	if err != nil {
		t.Fatal(err)
	}
	defer impatient.Close()
	x := newSearchIndex(impatient)

	tx, err := beginWriteTx(a.db, "clips")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := x.step(t.Context()); err == nil || !isPassingSQLiteError(err) {
		t.Fatalf("step against a held lock: %v, want a passing error", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, ok := x.ready(); !ok {
		t.Fatal("a busy database switched the index off")
	}
	if n, _, err := x.step(t.Context()); err != nil || n != 1 {
		t.Fatalf("retry indexed %d clips, err %v", n, err)
	}
	if !proposed(t, a, id, "needle") {
		t.Fatal("clip not indexed after the retry")
	}
}

// The indexer runs beside writers, searches, pauses and compaction, stops
// promptly mid-backlog, and what is left is found by scanning.
func TestSearchIndexerRunsBesideEverythingElse(t *testing.T) {
	a := indexedLibrary(t)
	defer func(d time.Duration) { searchIndexInterval = d }(searchIndexInterval)
	searchIndexInterval = 5 * time.Millisecond

	for i := range 200 {
		qpInsert(t, a, fmt.Sprint(i), "text/plain", fmt.Sprintf("needle %d %s", i, strings.Repeat("filler ", 200)))
	}
	a.searchIndex.start(t.Context())

	var wg sync.WaitGroup
	fail := make(chan error, 64)
	report := func(err error) {
		if err != nil {
			select {
			case fail <- err:
			default:
			}
		}
	}
	for w := range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 40 {
				res, err := a.db.Exec("INSERT INTO clips (content_type, data, filename) VALUES ('text/plain', ?, ?)", []byte(fmt.Sprintf("needle w%d-%d", w, i)), "w")
				if err != nil {
					report(err)
					continue
				}
				id, _ := res.LastInsertId()
				if i%2 == 0 {
					_, err = a.db.Exec("UPDATE clips SET data = ? WHERE id = ?", []byte("haystack"), id)
				} else if i%5 == 0 {
					_, err = a.db.Exec("DELETE FROM clips WHERE id = ?", id)
				}
				report(err)
			}
		}()
	}
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range 30 {
			page, err := a.listClipsPage(t.Context(), ClipListRequest{Mode: "search", Query: "needle", SearchContent: true}, "")
			report(err)
			if err == nil && page.Total < 200 {
				report(fmt.Errorf("a search found %d of at least 200 clips", page.Total))
			}
		}
	}()
	go func() {
		defer wg.Done()
		for range 5 {
			resume := a.searchIndex.pause()
			time.Sleep(time.Millisecond)
			resume()
		}
	}()
	wg.Wait()
	if _, err := a.CompactDatabase(); err != nil {
		t.Errorf("compact beside the indexer: %v", err)
	}
	close(fail)
	for err := range fail {
		t.Error(err)
	}

	deadline := time.Now().Add(20 * time.Second)
	for pendingCount(t, a) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("the backlog did not drain")
		}
		time.Sleep(5 * time.Millisecond)
	}
	contentSearch(t, a, "needle")
	contentSearch(t, a, "haystack")

	for i := range 300 {
		qpInsert(t, a, fmt.Sprint(i), "text/plain", "late "+strings.Repeat("filler ", 300))
	}
	start := time.Now()
	a.searchIndex.stop()
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("stop took %v", took)
	}
	select {
	case <-a.searchIndex.done:
	default:
		t.Error("the indexer outlived stop")
	}
	contentSearch(t, a, "late")
}

// Compacting purges what deleted clips left in the index.
func TestCompactDatabasePurgesDeletedTextFromIndex(t *testing.T) {
	a := indexedLibrary(t)
	r := rand.New(rand.NewSource(1))
	for i := range 200 {
		var b strings.Builder
		for range 2000 {
			b.WriteByte(byte('a' + r.Intn(26)))
		}
		qpInsert(t, a, fmt.Sprint(i), "text/plain", b.String())
	}
	drainIndex(t, a)
	if _, err := a.db.Exec("DELETE FROM clips"); err != nil {
		t.Fatal(err)
	}
	drainIndex(t, a)
	if _, err := a.CompactDatabase(); err != nil {
		t.Fatal(err)
	}
	if n := scalarInt(t, a.db, `SELECT COALESCE(SUM(LENGTH(block)), 0) FROM clip_search_data`); n > 1000 {
		t.Errorf("the index still holds %d bytes after every clip was deleted", n)
	}
}

// A restore replaces every clip: the restored ones are searchable at once and
// the replaced ones gone, though ids are reused.
func TestSearchIndexAcrossRestore(t *testing.T) {
	a, cleanup := setupTestApp(t)
	defer cleanup()
	a.searchIndex = newSearchIndex(a.db)

	kept := insertTestClip(t, a, "kept.txt", "text/plain", []byte("in the backup"))
	drainIndex(t, a)
	backup := filepath.Join(t.TempDir(), "backup.zip")
	if err := a.CreateBackup(backup); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec("UPDATE clips SET data = ? WHERE id = ?", []byte("edited since"), kept); err != nil {
		t.Fatal(err)
	}
	insertTestClip(t, a, "later.txt", "text/plain", []byte("added since"))
	drainIndex(t, a)

	if err := a.RestoreBackup(backup, "keep"); err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"pending", "indexed"} {
		if got := contentSearch(t, a, "in the backup"); !slices.Equal(got, []int64{kept}) {
			t.Errorf("%s: restored clip: found %v", stage, got)
		}
		for _, gone := range []string{"edited since", "added since"} {
			if got := contentSearch(t, a, gone); len(got) != 0 {
				t.Errorf("%s: replaced clip %q still found: %v", stage, gone, got)
			}
		}
		drainIndex(t, a)
	}
	if n := pendingCount(t, a); n != 0 {
		t.Errorf("%d clips left pending", n)
	}
}

func TestSearchIndexMatch(t *testing.T) {
	long := make([]rune, 500)
	for i := range long {
		long[i] = rune(0x4e00 + i)
	}
	for query, want := range map[string]string{
		"":         "",
		"ab":       "",
		"漢字":       "",
		"abc":      `"abc"`,
		"abcd":     `"abc" AND "bcd"`,
		"aaaaaa":   `"aaa"`,
		`a"b`:      `"a""b"`,
		"漢字x":      `"漢字x"`,
		"ab\x00cd": "",
		"abc\xff":  "",
	} {
		if got := searchIndexMatch(query); got != want {
			t.Errorf("searchIndexMatch(%q) = %q, want %q", query, got, want)
		}
	}
	if n := strings.Count(searchIndexMatch(string(long)), " AND ") + 1; n != maxQueryTrigrams {
		t.Errorf("a long query asks for %d trigrams, want %d", n, maxQueryTrigrams)
	}
}
