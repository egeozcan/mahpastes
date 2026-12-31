package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Use the production schema with the statement recorder so these tests
// detect per-row queries without depending on wall-clock timings.
func recordingLibrary(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("MAHPASTES_DATA_DIR", dir)
	db, err := initDB()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	registerRecordingDriver()
	db, err = sql.Open(recordingDriverName, filepath.Join(dir, "clips.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`
		WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < 501)
		INSERT INTO clips(id, filename, content_type, data, content_hash)
		SELECT i, 'clip.txt', 'text/plain', X'61', printf('%064x', i) FROM n;
		INSERT INTO tags(id, name, color) VALUES (1, 'z', '#111111'), (2, 'a', '#222222');
		INSERT INTO clip_tags SELECT id, 1 FROM clips WHERE id < 501;
		INSERT INTO clip_tags VALUES (500, 2);`)
	if err != nil {
		t.Fatal(err)
	}
	return &App{db: db}
}

func checkQueryBudget(t *testing.T, max int) {
	t.Helper()
	recordedMu.Lock()
	defer recordedMu.Unlock()
	if n := len(recordedStatements); n > max {
		t.Errorf("ran %d SQL statements, want at most %d", n, max)
	}
}

func TestLegacyClipListsBatchTags(t *testing.T) {
	am := &APIManager{app: recordingLibrary(t)}
	for _, tc := range []struct {
		url     string
		handler http.HandlerFunc
		total   int
	}{
		{"/api/v1/clips?limit=200", am.handleListClips, 501},
		{"/api/v1/tags/1/clips?limit=200", am.handleGetTagClips, 500},
	} {
		t.Run(tc.url, func(t *testing.T) {
			req := withKey(httptest.NewRequest("GET", tc.url, nil), &apiKeyContext{Role: "viewer"})
			req.SetPathValue("id", "1")
			rec := httptest.NewRecorder()
			resetRecordedStatements()
			tc.handler(rec, req)
			checkQueryBudget(t, 3) // count, page, tags
			var page apiClipListResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || page.Total != tc.total || len(page.Clips) != 200 {
				t.Fatalf("got %d of %d, status %d: %v", len(page.Clips), page.Total, rec.Code, err)
			}
			for i, c := range page.Clips {
				if c.ID != int64(tc.total-i) || c.Tags == nil {
					t.Fatalf("clip %d: %+v", i, c)
				}
				switch c.ID {
				case 501:
					if len(c.Tags) != 0 {
						t.Fatal(c.Tags)
					}
				case 500:
					if len(c.Tags) != 2 || c.Tags[0].Name != "a" || c.Tags[1].Name != "z" {
						t.Fatal(c.Tags)
					}
				default:
					if len(c.Tags) != 1 || c.Tags[0].Name != "z" {
						t.Fatal(c.Tags)
					}
				}
			}
		})
	}
}

func TestCachePruneBatchesLookups(t *testing.T) {
	a := recordingLibrary(t)
	dir := t.TempDir()
	store := NewTempClipStore(a.db, dir, 0, 0)
	thumbs, err := NewThumbnailCache(a.db, store, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		path  func(int) string
		prune func(bool) error
	}{
		{"temp", func(i int) string { return filepath.Join(dir, fmt.Sprintf("%d_clip.txt", i)) }, store.Prune},
		{"thumbnail", func(i int) string { return thumbs.base(fmt.Sprintf("%064x", i)) + ".jpg" }, thumbs.Prune},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i := 1; i <= 502; i++ {
				if err := os.WriteFile(tc.path(i), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			resetRecordedStatements()
			if err := tc.prune(true); err != nil {
				t.Fatal(err)
			}
			checkQueryBudget(t, 2)
			for i := 1; i <= 501; i++ {
				if _, err := os.Stat(tc.path(i)); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := os.Stat(tc.path(502)); !os.IsNotExist(err) {
				t.Fatalf("orphan still present: %v", err)
			}
		})
	}
}

func TestImportDuplicatesBatchTags(t *testing.T) {
	a := recordingLibrary(t)
	if _, err := a.db.Exec("UPDATE clips SET content_hash = 'duplicate' WHERE id >= 492"); err != nil {
		t.Fatal(err)
	}
	resetRecordedStatements()
	dupes, err := a.findImportDuplicates("duplicate")
	if err != nil {
		t.Fatal(err)
	}
	checkQueryBudget(t, 2)
	if len(dupes) != 10 || len(dupes[8].Tags) != 2 || dupes[9].Tags == nil || len(dupes[9].Tags) != 0 {
		t.Fatalf("unexpected duplicates: %+v", dupes)
	}
}

// A folder lists the exact level. Its subtree is already expanded by the
// descendant lookup, regardless of how many levels lie below it.
func TestFolderPageExpandsDescendantsOnce(t *testing.T) {
	a := recordingLibrary(t)
	ids := insertTagNames(t, a, "雪%_", "雪%_/a", "雪%_/a/b", "雪%_/a/b/c", "雪%_0", "雪%_.", "雪%_0/a", "雪0x/a")
	if _, err := a.db.Exec("INSERT INTO clip_tags VALUES (1, ?), (1, ?), (2, ?), (2, ?)", ids["雪%_"], ids["雪%_/a/b/c"], ids["雪%_"], ids["雪%_0/a"]); err != nil {
		t.Fatal(err)
	}
	resetRecordedStatements()
	page, err := a.ListClipsPage(ClipListRequest{Mode: "folder", FolderTagID: ids["雪%_"]})
	if err != nil {
		t.Fatal(err)
	}
	checkQueryBudget(t, 3) // descendants, page, tags
	if page.Total != 1 || len(page.Clips) != 1 || page.Clips[0].ID != 2 {
		t.Fatalf("folder page: %+v", page)
	}
}

func TestRepeatedActiveTagsUseOneGroupPerID(t *testing.T) {
	a := recordingLibrary(t)
	// Repeated query parameters must not grow the AND expression past
	// SQLite's depth limit. Only clip 500 belongs to both tags.
	var ids []int64
	for range 600 {
		ids = append(ids, 1, 2)
	}
	page, err := a.ListClipsPage(ClipListRequest{TagIDs: ids})
	if err != nil || page.Total != 1 || len(page.Clips) != 1 || page.Clips[0].ID != 500 {
		t.Fatalf("repeated filters: %+v, %v", page, err)
	}
	direct, err := a.GetClipsDirect(false, ids, nil, "", "")
	if err != nil || len(direct) != 1 || direct[0].ID != 500 {
		t.Fatalf("repeated direct filters: %+v, %v", direct, err)
	}
}

// More distinct filters than SQLite's expression depth limit. Tag 4 is a
// child of 3, so clip 1 satisfies both through 4. Clip 2 has both tags but
// lacks the last filter. Two hits in one group cannot replace a missing one.
func TestManyActiveTagFilters(t *testing.T) {
	a := recordingLibrary(t)
	mustExecSQL(t, a.db, `
		WITH RECURSIVE n(i) AS (VALUES(3) UNION ALL SELECT i+1 FROM n WHERE i < 1202)
		INSERT INTO tags(id, name, color)
		SELECT i, CASE WHEN i = 4 THEN 'tag3/sub' ELSE 'tag'||i END, '#012345' FROM n;
		INSERT INTO clip_tags SELECT 1, id FROM tags WHERE id >= 4;
		INSERT INTO clip_tags SELECT 2, id FROM tags WHERE id BETWEEN 3 AND 1201;
		INSERT INTO clip_tags SELECT 3, id FROM tags WHERE id >= 2;`)
	active := make([]int64, 1200)
	for i := range active {
		active[i] = int64(i + 3)
	}
	hidden := []int64{2}
	page, err := a.ListClipsPage(ClipListRequest{TagIDs: active, HiddenTagIDs: hidden})
	if err != nil || page.Total != 1 || len(page.Clips) != 1 || page.Clips[0].ID != 1 {
		t.Errorf("expanded filters returned %d clips, total %d: %v", len(page.Clips), page.Total, err)
	}
	info, err := a.GetHiddenClipInfo(false, active, hidden)
	if err != nil || info.Count != 1 || !slices.Equal(info.Tags, []string{"a"}) {
		t.Errorf("hidden info: %+v, error %v", info, err)
	}
	direct, err := a.GetClipsDirect(false, active, nil, "", "")
	if err != nil || len(direct) != 1 || direct[0].ID != 3 {
		t.Errorf("direct filters returned %d clips: %v", len(direct), err)
	}
}

func TestWideTagFilters(t *testing.T) {
	a := recordingLibrary(t)
	// Simulate an expanded subtree larger than SQLite's variable limit.
	// Only the very last ID (2) has a membership, on clip 500.
	ids := make([]int64, 35000)
	for i := range ids {
		ids[i] = int64(len(ids) + 1 - i)
	}
	for _, tc := range []struct {
		name  string
		scope clipFilterScope
		total int
	}{
		{"active", clipFilterScope{filterGroups: [][]int64{ids}}, 1},
		{"hidden", clipFilterScope{effectiveHidden: ids}, 500},
		{"folder", folderClipScope(1, ids), 499},
	} {
		q := tc.scope.listQuery(false, "", "", nil, false)
		total, err := a.countClips(t.Context(), q)
		if err != nil || total != tc.total {
			t.Errorf("%s: got %d clips, want %d: %v", tc.name, total, tc.total, err)
		}
	}
}

// Ancestors of the active tag are revealed, but its siblings and other
// hidden trees still hide clips. Direct filters reveal only the exact tag
// and its ancestors. Include overlapping trees and legacy multi-level tags.
func TestGalleryFilterExpansionBatchesSubtrees(t *testing.T) {
	a := recordingLibrary(t)
	names := insertTagNames(t, a, "雪%_", "雪%_/a", "雪%_/a/b", "雪%_/a/b/c",
		"雪%_/other", "雪%_0/a", "private", "private/sub")
	active := []int64{1, names["雪%_/a/b"]}
	hidden := []int64{names["雪%_"], names["雪%_/a"], names["雪%_/a/b/c"],
		names["private"], names["private/sub"], names["雪%_"], 99999}
	for i, tags := range [][]string{
		{"雪%_/a/b", "雪%_"},
		{"雪%_/a/b", "雪%_/other", "private/sub"},
		{"雪%_/a/b/c", "private/sub"},
		{"雪%_/a/b", "雪%_/a/b/c"},
		{"雪%_/a/b/c"},
		{"雪%_/a/b", "雪%_/a"},
		{"雪%_/a/b", "雪%_0/a"},
	} {
		for _, tag := range tags {
			tagClip(t, a.db, int64(i+1), names[tag])
		}
	}
	ids := func(clips []ClipPreview) []int64 {
		var got []int64
		for _, c := range clips {
			got = append(got, c.ID)
		}
		return got
	}
	resetRecordedStatements()
	page, err := a.ListClipsPage(ClipListRequest{TagIDs: active, HiddenTagIDs: hidden, SortDir: "asc"})
	checkQueryBudget(t, 3) // scope, page, tags
	if err != nil || page.Total != 5 || !slices.Equal(ids(page.Clips), []int64{1, 4, 5, 6, 7}) {
		t.Fatalf("expanded page: %v, total %d, error %v", ids(page.Clips), page.Total, err)
	}
	resetRecordedStatements()
	direct, err := a.GetClipsDirect(false, active, hidden, "created", "asc")
	checkQueryBudget(t, 3)
	if err != nil || !slices.Equal(ids(direct), []int64{1, 6, 7}) {
		t.Fatalf("direct listing: %v, error %v", ids(direct), err)
	}
	resetRecordedStatements()
	info, err := a.GetHiddenClipInfo(false, active, hidden)
	checkQueryBudget(t, 2) // scope, count and names
	if err != nil || info.Count != 2 || !slices.Equal(info.Tags, []string{"private/sub", "雪%_/other"}) {
		t.Fatalf("hidden info: %+v, error %v", info, err)
	}
	resetRecordedStatements()
	info, err = a.GetHiddenClipInfo(false, active, nil)
	checkQueryBudget(t, 0)
	if err != nil || info.Count != 0 || info.Tags == nil {
		t.Fatalf("empty hidden info: %+v, error %v", info, err)
	}
}
