package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func quickLibrary(t *testing.T) *App {
	t.Helper()
	t.Setenv("MAHPASTES_DATA_DIR", t.TempDir())
	db, err := initDB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &App{db: db}
}

func qpInsert(t *testing.T, a *App, name, mime, text string) int64 {
	t.Helper()
	r, err := a.db.Exec("INSERT INTO clips(filename,content_type,data,content_hash) VALUES(?,?,?,?)", name, mime, []byte(text), computeContentHash([]byte(text)))
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	return id
}

func qpSearch(t *testing.T, a *App, query string) []QuickPasteClip {
	t.Helper()
	out, err := a.QuickPasteSearch(t.Context(), query)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestQuickPasteSearch(t *testing.T) {
	a := quickLibrary(t)
	qpInsert(t, a, "needle", "text/plain", "hi")
	qpInsert(t, a, "needle.txt", "text/plain", "hello")
	qpInsert(t, a, "late", "application/json", strings.Repeat("x", 700)+"needle_100%")
	qpInsert(t, a, "binary", "application/pdf", "needle")
	rows := qpSearch(t, a, "Needle")
	if len(rows) != 3 || rows[0].Name != "needle" || rows[1].Name != "needle.txt" || !strings.Contains(rows[2].Preview, "needle") {
		t.Fatalf("got %+v", rows)
	}
	if got := qpSearch(t, a, "_100%"); len(got) != 1 || got[0].Name != "late" {
		t.Fatal(got)
	}
	if got := qpSearch(t, a, "pdf"); len(got) != 1 || got[0].Mode != "file" {
		t.Fatal(got)
	}
	for i := 0; i < 60; i++ {
		qpInsert(t, a, "new", "text/plain", "ok")
	}
	if len(qpSearch(t, a, "")) != QuickPasteLimit+1 || len(qpSearch(t, a, "needle")) != 3 {
		t.Fatal("limited before searching")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := a.QuickPasteSearch(ctx, "abc"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	for _, q := range []string{"", "hi", "needle"} {
		for _, indexed := range []bool{false, true} {
			stmt, args := quickPasteSQL(q, indexed)
			if past := clipsColumnsReadPastBlob(t, a.db, stmt, args...); len(past) > 0 {
				t.Errorf("%q (indexed %v) read past blob: %v", q, indexed, past)
			}
		}
	}
}

// The newest visible page only bounds the work. Older pins, usage and
// timestamps that sort differently as strings must still reach the picker.
func TestQuickPasteOpenBeyondNewestPage(t *testing.T) {
	a := quickLibrary(t)
	root := createTestTag(t, a.db, "private", "#111111")
	child := createTestTag(t, a.db, "private/work", "#111111")
	if err := a.SetHiddenTags([]int64{root}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(`
		WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < 100)
		INSERT INTO clips(id, filename, content_type, data, created_at)
		SELECT i, printf('clip-%d',i), 'text/plain', X'61', '2026-01-01 12:00:00' FROM n;
		UPDATE clips SET created_at='2026-01-01 06:00:00-08:00' WHERE id=1;
		UPDATE clips SET created_at=NULL WHERE id=2;
		UPDATE clips SET created_at='2026-01-01 12:00:00.100' WHERE id=4;
		UPDATE clips SET created_at='2026-01-01 12:00:00.800' WHERE id>=94;
		UPDATE clips SET is_archived=1 WHERE id IN (95,96);
		UPDATE clips SET expires_at='2001-01-01' WHERE id IN (97,98);
		INSERT INTO quick_paste(clip_id,slot,uses,last_used) VALUES
			(2,4,0,0), (3,NULL,3,0), (95,1,0,0), (97,2,0,0), (99,3,0,0);
		INSERT INTO clip_tags(clip_id,tag_id) VALUES(99,?),(100,?);`, child, root); err != nil {
		t.Fatal(err)
	}
	rows := qpSearch(t, a, "")
	// Newest, eligible pin, a three-hour boost, 14:00 UTC, then all
	// the noon clips tied to the second and ordered by descending ID.
	want := []int64{94, 2, 3, 1}
	for id := int64(93); len(want) < QuickPasteLimit+1; id-- {
		want = append(want, id)
	}
	if len(rows) != len(want) {
		t.Fatalf("got %d rows, want %d", len(rows), len(want))
	}
	for i, id := range want {
		if rows[i].ID != id {
			t.Fatalf("picker row %d: got %d, want %d", i, rows[i].ID, id)
		}
	}
	if _, err := a.db.Exec("UPDATE clips SET is_archived=1 WHERE id<94"); err != nil {
		t.Fatal(err)
	}
	if rows := qpSearch(t, a, ""); len(rows) != 1 || rows[0].ID != 94 {
		t.Fatalf("a short page must still exclude hidden and expired pins: %+v", rows)
	}
}

func TestQuickPasteRevisionIndexes(t *testing.T) {
	a := quickLibrary(t)
	checkQuery := func(query string, args ...any) {
		t.Helper()
		if past := clipsColumnsReadPastBlob(t, a.db, query, args...); len(past) != 0 {
			t.Errorf("revision query reads past blob: %v\n%s", past, query)
		}
		if plan := listingPlan(t, a.db, query, args...); !strings.Contains(plan, clipHashIndex+" (content_hash=? AND id=?)") {
			t.Errorf("expected a hash and ID seek:\n%s\n%s", query, plan)
		}
	}
	check := func() {
		t.Helper()
		for _, hash := range []string{"h0", ""} {
			clip := QuickPasteClip{ID: 1, Hash: hash, Name: "same", Type: "text/plain"}
			for _, withData := range []bool{false, true} {
				query, args := clip.revisionQuery(withData, 8192)
				checkQuery(query, args...)
			}
		}
		checkQuery(recordQuickPasteSQL, 1, "h0")
		checkQuery(reclaimQuickPasteSlotsSQL, `{"1":"h0"}`)
	}
	check()
	if _, err := a.db.Exec(`
		WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < 300)
		INSERT INTO clips(id, filename, content_type, data, content_hash)
		SELECT i, 'same', 'text/plain', zeroblob(CASE WHEN i%2=0 THEN 8 ELSE 16384 END), 'h0' FROM n;
		ANALYZE;`); err != nil {
		t.Fatal(err)
	}
	check()
}

func TestQuickPastePayloadRechecksSize(t *testing.T) {
	a := quickLibrary(t)
	qpInsert(t, a, "same", "text/plain", "other")
	id := qpInsert(t, a, "same", "text/plain", "chosen")
	clip := qpSearch(t, a, "")[0]
	// Simulate growth with an unchanged hash to isolate the SQL size guard.
	if _, err := a.db.Exec("UPDATE clips SET data=zeroblob(8192) WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int64{clip.Size, 8192} {
		clip.Size = size
		var data []byte
		if err := clip.read(t.Context(), a.db, &data, 64); !errors.Is(err, ErrQuickPasteChanged) || data != nil {
			t.Fatalf("displayed size %d: read %d bytes, err %v", size, len(data), err)
		}
	}
}

func TestQuickPasteUnnamedClips(t *testing.T) {
	a := quickLibrary(t)
	if _, err := a.db.Exec(`INSERT INTO clips(filename,content_type,data,content_hash)
		VALUES(NULL,'text/plain',X'61','hash'),('','text/plain',X'61','hash'),
			(NULL,'text/plain',X'61',NULL),('','text/plain',X'61','')`); err != nil {
		t.Fatal(err)
	}
	rows := qpSearch(t, a, "")
	if len(rows) != 4 {
		t.Fatal(rows)
	}
	for _, row := range rows {
		if data, _, err := a.QuickPastePayload(t.Context(), row); err != nil || string(data) != "a" {
			t.Fatalf("unnamed payload: %q, %v", data, err)
		}
		if err := a.RecordQuickPaste(row); err != nil {
			t.Fatal(err)
		}
		row.Name = "changed"
		if err := a.CheckQuickPaste(t.Context(), row); !errors.Is(err, ErrQuickPasteChanged) {
			t.Fatalf("name mismatch: %v", err)
		}
	}
	// Usage has always required the stored hash to equal the displayed
	// string. A legacy NULL hash is readable but earns no usage record.
	if n := scalarInt(t, a.db, "SELECT count(*) FROM quick_paste WHERE uses=1"); n != 3 {
		t.Fatalf("got %d usage records, want 3", n)
	}
}

func TestQuickPasteVisibilityAndRevision(t *testing.T) {
	a := quickLibrary(t)
	id := qpInsert(t, a, "private", "text/plain", "secret")
	c := qpSearch(t, a, "")[0]
	data, _, err := a.QuickPastePayload(t.Context(), c)
	if err != nil || string(data) != "secret" {
		t.Fatal(err)
	}
	for _, change := range []string{"is_archived=1", "expires_at='1999-01-01'", "content_hash='changed'", "filename='edited'", "content_type='application/pdf'"} {
		if _, err := a.db.Exec("UPDATE clips SET " + change); err != nil {
			t.Fatal(err)
		}
		if _, _, err := a.QuickPastePayload(t.Context(), c); !errors.Is(err, ErrQuickPasteChanged) {
			t.Fatalf("%s: %v", change, err)
		}
		if _, err := a.db.Exec("UPDATE clips SET filename='private',content_type='text/plain',content_hash=?,expires_at=NULL,is_archived=0", c.Hash); err != nil {
			t.Fatal(err)
		}
	}
	root := createTestTag(t, a.db, "hidden", "#111111")
	child := createTestTag(t, a.db, "hidden/sub", "#111111")
	if _, err := a.db.Exec("INSERT INTO clip_tags VALUES(?,?)", id, child); err != nil {
		t.Fatal(err)
	}
	if err := a.SetHiddenTags([]int64{root}); err != nil {
		t.Fatal(err)
	}
	if len(qpSearch(t, a, "")) != 0 || len(qpSearch(t, a, "secret")) != 0 {
		t.Fatal("hidden clip shown")
	}
	if err := a.QuickPastePin(t.Context(), c); !errors.Is(err, ErrQuickPasteChanged) {
		t.Fatal(err)
	}
	if _, _, err := a.QuickPastePayload(t.Context(), c); !errors.Is(err, ErrQuickPasteChanged) {
		t.Fatal(err)
	}
}

func TestQuickPasteSlotsAndRanking(t *testing.T) {
	a := quickLibrary(t)
	for i := 1; i <= 12; i++ {
		qpInsert(t, a, fmt.Sprint(i), "text/plain", "body")
	}
	pick := func(id int64) QuickPasteClip {
		for _, c := range qpSearch(t, a, "") {
			if c.ID == id {
				return c
			}
		}
		t.Fatalf("missing %d", id)
		return QuickPasteClip{}
	}
	if err := a.RecordQuickPaste(pick(1)); err != nil {
		t.Fatal(err)
	}
	rows := qpSearch(t, a, "")
	if rows[0].ID != 12 || rows[1].ID != 1 {
		t.Fatal(rows)
	}
	pin := func(id int64) {
		if err := a.QuickPastePin(t.Context(), pick(id)); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i <= 9; i++ {
		pin(int64(i))
	}
	if err := a.QuickPastePin(t.Context(), pick(10)); err == nil {
		t.Fatal("expected full")
	}
	pin(2)
	pin(10)
	if pick(10).Slot != 2 || pick(3).Slot != 3 {
		t.Fatal("slots moved")
	}
	if _, err := a.db.Exec("UPDATE clips SET is_archived=1 WHERE id=1; DELETE FROM clips WHERE id=4"); err != nil {
		t.Fatal(err)
	}
	pin(11)
	pin(12)
	if pick(11).Slot != 1 || pick(12).Slot != 4 {
		t.Fatal(qpSearch(t, a, ""))
	}
	root := createTestTag(t, a.db, "private", "#111111")
	child := createTestTag(t, a.db, "private/work", "#111111")
	if _, err := a.db.Exec("INSERT INTO clip_tags VALUES(3,?)", child); err != nil {
		t.Fatal(err)
	}
	if err := a.SetHiddenTags([]int64{root}); err != nil {
		t.Fatal(err)
	}
	pin(2)
	if err := a.SetHiddenTags(nil); err != nil {
		t.Fatal(err)
	}
	if pick(2).Slot != 3 || pick(3).Slot != 0 || pick(10).Slot != 2 {
		t.Fatal("hidden slot was not reclaimed in place")
	}
}

func TestQuickPastePinRechecksDisplayedSlots(t *testing.T) {
	a := quickLibrary(t)
	root := createTestTag(t, a.db, "private", "#111111")
	child := createTestTag(t, a.db, "private/work", "#111111")
	if _, err := a.db.Exec(`
		WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < 7)
		INSERT INTO clips(id, filename, content_type, data, content_hash)
		SELECT i, CASE WHEN i=2 THEN 'other' ELSE 'shown' END, 'text/plain', X'61', 'same' FROM n;
		INSERT INTO quick_paste(clip_id,slot) SELECT id,id FROM clips WHERE id<=6;
		INSERT INTO clip_tags(clip_id,tag_id) VALUES(5,?)`, child); err != nil {
		t.Fatal(err)
	}
	rows := qpSearch(t, a, "shown")
	if len(rows) != 6 || rows[5].ID != 7 {
		t.Fatal(rows)
	}
	// Pins 1–3 stay visible, even though 2 was filtered and 3 changed.
	// Pins 4–6 have matching hashes but have become unavailable.
	if _, err := a.db.Exec(`
		UPDATE clips SET content_hash='new' WHERE id=3;
		UPDATE clips SET expires_at='2001-01-01' WHERE id=4;
		UPDATE clips SET is_archived=1 WHERE id=6`); err != nil {
		t.Fatal(err)
	}
	if err := a.SetHiddenTags([]int64{root}); err != nil {
		t.Fatal(err)
	}
	if err := a.QuickPastePin(t.Context(), rows[5], rows...); err != nil {
		t.Fatal(err)
	}
	for id, want := range []int{1, 2, 3, 0, 0, 0, 4} {
		if got := scalarInt(t, a.db, "SELECT coalesce(slot,0) FROM quick_paste WHERE clip_id=?", id+1); got != want {
			t.Errorf("clip %d: slot %d, want %d", id+1, got, want)
		}
	}
}
