package app

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"go-clipboard/internal/fileprovider"
)

// clipsColumnsReadPastBlob runs EXPLAIN on query and returns the clips
// columns any cursor on the clips *table* reads that are stored after the
// data blob. Reading one of those walks the row's whole overflow chain, so a
// listing query must get them from a covering index instead. Columns read
// through an index cursor do not count; LENGTH(data) and content_type do not
// either (record header and pre-blob column).
func clipsColumnsReadPastBlob(t *testing.T, db *sql.DB, query string, args ...interface{}) []string {
	t.Helper()
	var root int64
	if err := db.QueryRow(`SELECT rootpage FROM sqlite_master WHERE type = 'table' AND name = 'clips'`).Scan(&root); err != nil {
		t.Fatal(err)
	}
	colRows, err := db.Query(`SELECT cid, name FROM pragma_table_info('clips')`)
	if err != nil {
		t.Fatal(err)
	}
	names := map[int64]string{}
	dataCol := int64(-1)
	for colRows.Next() {
		var cid int64
		var name string
		if err := colRows.Scan(&cid, &name); err != nil {
			t.Fatal(err)
		}
		names[cid] = name
		if name == "data" {
			dataCol = cid
		}
	}
	colRows.Close()

	rows, err := db.Query("EXPLAIN "+query, args...)
	if err != nil {
		t.Fatalf("explain: %v\n%s", err, query)
	}
	defer rows.Close()
	tableCursors := map[int64]bool{}
	var past []string
	for rows.Next() {
		var addr, p1, p2, p3, p5 sql.NullInt64
		var op string
		var p4, comment sql.NullString
		if err := rows.Scan(&addr, &op, &p1, &p2, &p3, &p4, &p5, &comment); err != nil {
			t.Fatal(err)
		}
		switch op {
		case "OpenRead", "ReopenIdx":
			// p4 is the column count for a table cursor, a key description
			// for an index cursor.
			if p2.Int64 == root {
				tableCursors[p1.Int64] = true
			}
		case "Column":
			if tableCursors[p1.Int64] && p2.Int64 > dataCol {
				past = append(past, names[p2.Int64])
			}
		}
	}
	return past
}

func listingPlan(t *testing.T, db *sql.DB, query string, args ...any) string {
	t.Helper()
	rows, err := db.Query("EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(plan, "\n")
}

// A cleanup tick should not follow the data blob of every clip with a
// future expiry just to find out that nothing needs deleting.
func TestExpirySweepUsesCoveringIndex(t *testing.T) {
	a := recordingLibrary(t)
	plan := listingPlan(t, a.db, deleteExpiredClipsSQL)
	if !strings.Contains(plan, "COVERING INDEX "+clipListingIndex) {
		t.Errorf("expected an index-only expiry scan:\n%s", plan)
	}
}

// Both the folder counts and the tag filters should start with the requested
// tags. Looking up the tags of every clip for every folder scales as the
// product of the number of clips and the number of folders.
func TestGalleryTagAccessPaths(t *testing.T) {
	t.Setenv("MAHPASTES_DATA_DIR", t.TempDir())
	db, err := initDB()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &App{db: db}
	ids := insertTagNames(t, a, "work", "work/sub", "hidden", "hidden/sub")
	plan := listingPlan(t, db, clipFilterTagsSQL, "[1,3]", true, "[1,3]")
	if !strings.Contains(plan, "name>? AND name<?") {
		t.Errorf("expected an indexed range for each subtree:\n%s", plan)
	}
	// Both a single expanded filter and a large intersection should look
	// up memberships by tag, as should the hidden subtree in either case.
	for _, n := range []int{1, 1200} {
		active := make([]int64, n)
		active[0] = ids["work"]
		for i := 1; i < n; i++ {
			active[i] = int64(i + 10)
		}
		scope, err := a.buildClipFilterScope(t.Context(), clipTagFilters{active: active, hidden: []int64{ids["hidden"]}})
		if err != nil {
			t.Fatal(err)
		}
		q := scope.listQuery(false, "", "", nil, false)
		plan = listingPlan(t, db, countClipsSQL(q.where), q.args...)
		if strings.Count(plan, "idx_clip_tags_tag") < 2 || strings.Contains(plan, "CORRELATED") {
			t.Errorf("%d active tags: expected tag-first lookups for both filters:\n%s", n, plan)
		}
	}
	plan = listingPlan(t, db, descendantClipCountsSQL(2), ids["work"], ids["hidden"], 0)
	if !strings.Contains(plan, "idx_clip_tags_tag") || !strings.Contains(plan, "name>? AND name<?") {
		t.Errorf("expected indexed subtree and tag membership lookups:\n%s", plan)
	}
}

// A window count with no order forces SQLite to sort the matching rows
// again. In created order the listing index can serve both passes.
func TestCountedGalleryPagesReuseIndexOrder(t *testing.T) {
	a := recordingLibrary(t)
	mustExecSQL(t, a.db, "DELETE FROM clip_tags WHERE clip_id > 300")
	for _, dir := range []string{"asc", "desc"} {
		for _, tc := range []struct {
			q           clipListQuery
			first, last int64
		}{
			{clipFilterScope{}.listQuery(false, "created", dir, nil, true), 301, 501},
			{clipFilterScope{}.listQuery(false, "created", dir, &clipSearchSpec{Query: "clip"}, false), 1, 501},
			{folderClipScope(1, nil).listQuery(false, "created", dir, nil, false), 1, 300},
		} {
			// The outer join may reorder the 50 returned rows. Check only
			// the inner pass, where a sort would scale with the library.
			q := tc.q
			q.pageOrder = ""
			plan := listingPlan(t, a.db, clipPageSQL(q, 10, 50), q.args...)
			if strings.Contains(plan, "TEMP B-TREE FOR ORDER BY") {
				t.Errorf("created %s: expected index order for %s:\n%s", dir, q.where, plan)
			}
			page, total, _, err := a.queryClipPreviewsCountedCtx(t.Context(), tc.q, 10, 50)
			if err != nil || len(page) != 50 || total != int(tc.last-tc.first+1) {
				t.Fatalf("created %s: page of %d, total %d, error %v", dir, len(page), total, err)
			}
			for i, clip := range page {
				want := tc.first + int64(i+10)
				if dir == "desc" {
					want = tc.last - int64(i+10)
				}
				if clip.ID != want {
					t.Fatalf("created %s: row %d has id %d, want %d", dir, i, clip.ID, want)
				}
			}
		}
	}
}

// Every clips column but id and content_type sits after the data blob, so a
// listing that sorts or filters on them through the table reads every clip's
// bytes. The page query's inner, filtering pass must run off a covering index
// for every sort order — one index serves them all.
func TestClipListingUsesCoveringIndex(t *testing.T) {
	a, cleanup := setupTestApp(t)
	defer cleanup()

	for _, sortField := range []string{"created", "name", "type", "size"} {
		for _, dir := range []string{"desc", "asc"} {
			q := clipFilterScope{}.listQuery(false, sortField, dir, nil, false)
			joined := listingPlan(t, a.db, clipPageSQL(q, 0, 50), q.args...)
			if sortField == "created" && strings.Contains(joined, "TEMP B-TREE FOR ORDER BY") {
				t.Errorf("created %s: should page in index order without a sort:\n%s", dir, joined)
			}
			if !strings.Contains(joined, "COVERING INDEX "+clipListingIndex) {
				t.Errorf("sort %s %s: listing does not use a covering index:\n%s", sortField, dir, joined)
			}
		}
	}
}

// The preview is only kept for text-like clips; the query must not hand back
// (and so must not read) the bytes of anything else.
func TestClipPreviewOnlyForTextLikeClips(t *testing.T) {
	a, cleanup := setupTestApp(t)
	defer cleanup()

	insertTestClip(t, a, "note.txt", "text/plain", []byte("hello text"))
	insertTestClip(t, a, "doc.json", "application/json", []byte(`{"a":1}`))
	insertTestClip(t, a, "pic.png", "image/png", []byte("\x89PNG not really"))

	page, err := a.ListClipsPage(ClipListRequest{Limit: defaultClipLimit})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range page.Clips {
		got[c.Filename] = c.Preview
	}
	want := map[string]string{"note.txt": "hello text", "doc.json": `{"a":1}`, "pic.png": ""}
	for name, w := range want {
		if got[name] != w {
			t.Errorf("%s preview = %q, want %q", name, got[name], w)
		}
	}

	var raw []byte
	if err := a.db.QueryRow("SELECT " + clipPreviewExpr("") + " FROM clips WHERE filename = 'pic.png'").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw != nil {
		t.Errorf("image preview expression returned %q, want NULL", raw)
	}
}

// No listing query may read a column stored after the blob through the clips
// table: not the page query (inner filter or outer join, any sort, any mode),
// not the counts that sit beside it.
func TestClipListingQueriesNeverReadPastBlob(t *testing.T) {
	a, cleanup := setupTestApp(t)
	defer cleanup()

	parent, err := a.CreateTag("work")
	if err != nil {
		t.Fatal(err)
	}
	child, err := a.CreateTag("work/sub")
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := a.CreateTag("secret")
	if err != nil {
		t.Fatal(err)
	}

	type listing struct {
		name string
		q    clipListQuery
	}
	var all clipFilterScope
	filtered, err := a.buildClipFilterScope(t.Context(), clipTagFilters{active: []int64{parent.ID}, hidden: []int64{hidden.ID}})
	if err != nil {
		t.Fatal(err)
	}
	folder := folderClipScope(parent.ID, []int64{child.ID})
	var listings []listing
	for _, sortField := range []string{"created", "name", "type", "size"} {
		for _, dir := range []string{"desc", "asc"} {
			tag := fmt.Sprintf("%s/%s", sortField, dir)
			listings = append(listings,
				listing{"all " + tag, all.listQuery(false, sortField, dir, nil, false)},
				listing{"filtered " + tag, filtered.listQuery(false, sortField, dir, nil, false)},
				listing{"folder " + tag, folder.listQuery(true, sortField, dir, nil, false)},
				listing{"untagged " + tag, all.listQuery(false, sortField, dir, nil, true)},
				listing{"search " + tag, all.listQuery(false, sortField, dir, &clipSearchSpec{Query: "rep"}, false)},
				listing{"content search " + tag, all.listQuery(false, sortField, dir, &clipSearchSpec{Query: "rep", InContent: true}, false)},
				listing{"indexed search " + tag, filtered.listQuery(false, sortField, dir, &clipSearchSpec{Query: "rep", InContent: true, Indexed: true}, false)},
			)
		}
	}
	check := func(stage string) {
		for _, l := range listings {
			if past := clipsColumnsReadPastBlob(t, a.db, clipPageSQL(l.q, 0, 50), l.q.args...); len(past) > 0 {
				t.Errorf("%s (%s): page query reads %v through the clips table", l.name, stage, past)
			}
			if past := clipsColumnsReadPastBlob(t, a.db, countClipsSQL(l.q.where), l.q.args...); len(past) > 0 {
				t.Errorf("%s (%s): count reads %v through the clips table", l.name, stage, past)
			}
		}
	}
	check("no statistics")
	// Compact database (maintenance) runs ANALYZE, after which the planner
	// costs plans from real statistics.
	seedAndAnalyze(t, a, []int64{parent.ID, child.ID, hidden.ID})
	check("after ANALYZE")
	reanalyzeAllLive(t, a)
	check("after ANALYZE, nothing archived or expiring")
}

// reanalyzeAllLive makes every clip unarchived and non-expiring — the usual
// shape of a real library — and re-runs ANALYZE. With is_archived = ? matching
// every row, the planner left to itself prefers a table scan over the
// covering index (it cannot see the blobs), which is why the listing queries
// name their index.
func reanalyzeAllLive(t *testing.T, a *App) {
	t.Helper()
	if _, err := a.db.Exec("UPDATE clips SET is_archived = 0, expires_at = NULL"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec("ANALYZE"); err != nil {
		t.Fatal(err)
	}
}

// seedAndAnalyze fills the library with clips of every kind, some tagged and
// some expiring, then runs ANALYZE as the maintenance compaction does.
func seedAndAnalyze(t *testing.T, a *App, tagIDs []int64) {
	t.Helper()
	tx, err := a.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	blob := strings.Repeat("x", 20_000)
	for i := 0; i < 300; i++ {
		ct := []string{"text/plain", "image/png", "video/mp4", "application/json"}[i%4]
		res, err := tx.Exec(`INSERT INTO clips (filename, content_type, data, is_archived, expires_at, content_hash)
			VALUES (?, ?, ?, ?, CASE WHEN ? THEN datetime('now', '+1 day') END, ?)`,
			fmt.Sprintf("f%03d", i), ct, []byte(blob), i%5 == 0, i%3 == 0, fmt.Sprintf("h%d", i%50))
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		if i%2 == 0 {
			if _, err := tx.Exec(`INSERT INTO clip_tags (clip_id, tag_id) VALUES (?, ?)`, id, tagIDs[i%len(tagIDs)]); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec("ANALYZE"); err != nil {
		t.Fatal(err)
	}
}

// The counts and lookups beside the listing obey the same rule: the folder
// card counts, the hidden-clip note and Markdown reference resolution.
func TestClipSideQueriesNeverReadPastBlob(t *testing.T) {
	a, cleanup := setupTestApp(t)
	defer cleanup()

	scope := clipFilterScope{effectiveHidden: []int64{3}}
	hiddenQuery, args := scope.hiddenClipInfoQuery(false)
	queries := []struct {
		name string
		sql  string
		args []interface{}
	}{
		{"startup expiry check", legacyExpiriesSQL, nil},
		{"duplicate groups", duplicateGroupsSQL, nil},
		{"descendant counts", descendantClipCountsSQL(2), []interface{}{1, 2, 0}},
		{"hidden clip count and tag names", hiddenQuery, args},
		{"markdown untagged", markdownUntaggedCandidatesSQL, []interface{}{"a.png", 9}},
		{"markdown tagged", markdownTaggedCandidatesSQL, []interface{}{"docs", "a.png", 9}},
		{"filename match untagged", findClipsByFilenameSQL("?, ?", false), []interface{}{"a.png", "b.png"}},
		{"filename match tagged", findClipsByFilenameSQL("?, ?", true), []interface{}{2, "a.png", "b.png"}},
	}
	// The plain REST listings (mp CLI): all clips, one tag, a scoped key's
	// subtree, with the archived and content-type filters.
	for _, l := range []struct {
		name  string
		conds []string
		args  []interface{}
	}{
		{"rest list all", nil, nil},
		{"rest list filtered", []string{"c.content_type = ?", "c.is_archived = 0"}, []interface{}{"image/png"}},
		{"rest list tag", []string{"c.id IN (SELECT ct.clip_id FROM clip_tags ct WHERE ct.tag_id = ?)", "c.is_archived = 1"}, []interface{}{2}},
		{"rest list subtree", []string{`c.id IN (SELECT ct.clip_id FROM clip_tags ct JOIN tags t ON ct.tag_id = t.id WHERE t.id = ? OR ` + underTagSQL("t.name") + `)`}, []interface{}{1, "docs", "docs"}},
	} {
		count, page := legacyClipListSQL(l.conds)
		queries = append(queries,
			struct {
				name string
				sql  string
				args []interface{}
			}{l.name + " count", count, l.args},
			struct {
				name string
				sql  string
				args []interface{}
			}{l.name + " page", page, append(append([]interface{}{}, l.args...), 50, 0)})
	}
	check := func(stage string) {
		if plan := listingPlan(t, a.db, duplicateGroupsSQL); strings.Contains(plan, "TEMP B-TREE") {
			t.Errorf("duplicate groups (%s) use a temporary sort: %s", stage, plan)
		}
		for _, q := range queries {
			if past := clipsColumnsReadPastBlob(t, a.db, q.sql, q.args...); len(past) > 0 {
				t.Errorf("%s (%s) reads %v through the clips table", q.name, stage, past)
			}
		}
	}
	check("no statistics")
	var tagIDs []int64
	for _, name := range []string{"docs", "docs/sub", "other"} {
		tag, err := a.CreateTag(name)
		if err != nil {
			t.Fatal(err)
		}
		tagIDs = append(tagIDs, tag.ID)
	}
	seedAndAnalyze(t, a, tagIDs)
	check("after ANALYZE")
	reanalyzeAllLive(t, a)
	check("after ANALYZE, nothing archived or expiring")
}

// The portable provider also runs on standalone schemas without the app's
// indexes. Check its actual polling statement against the production schema.
func TestProviderExpirySweepNeverReadsPastBlob(t *testing.T) {
	a := recordingLibrary(t)
	if _, err := a.db.Exec("UPDATE clips SET expires_at = datetime('now', '+1 day') WHERE id%2 = 0"); err != nil {
		t.Fatal(err)
	}
	store, err := fileprovider.Open(t.Context(), a.db)
	if err != nil {
		t.Fatal(err)
	}
	resetRecordedStatements()
	if _, err := store.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	recordedMu.Lock()
	var sweep string
	for _, stmt := range recordedStatements {
		if strings.Contains(stmt, "expires_at") {
			sweep = stmt
			break
		}
	}
	recordedMu.Unlock()
	if sweep == "" {
		t.Fatal("no expiry check during idle sync")
	}
	check := func(stage string) {
		if past := clipsColumnsReadPastBlob(t, a.db, sweep); len(past) > 0 {
			t.Errorf("%s: provider poll reads %v through the clips table", stage, past)
		}
	}
	check("before ANALYZE")
	if _, err := a.db.Exec("ANALYZE"); err != nil {
		t.Fatal(err)
	}
	check("after ANALYZE")
}
