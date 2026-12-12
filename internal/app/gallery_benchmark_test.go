package app

import "testing"

// BenchmarkGallery uses the on-disk production schema and a fresh library
// with 20,000 clips in 200 folders, each with four subfolders.
func BenchmarkGallery(b *testing.B) {
	b.Setenv("MAHPASTES_DATA_DIR", b.TempDir())
	db, err := initDB()
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	a := &App{db: db}
	_, err = db.Exec(`
		WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < 1000)
		INSERT INTO tags(id, name, color)
		SELECT i, printf('folder-%03d', (i-1)%200) ||
			CASE WHEN i <= 200 THEN '' ELSE printf('/sub-%d', (i-1)/200) END, '#012345' FROM n;
		WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < 20000)
		INSERT INTO clips(id, filename, content_type, data, content_hash, created_at)
		SELECT i, printf('file-%05d', i), CASE WHEN i%3=0 THEN 'image/png' ELSE 'text/plain' END,
			CAST(printf('line %d', i) AS BLOB), printf('%064x', i), datetime('now', '-' || (20000-i) || ' seconds') FROM n;
		INSERT INTO clip_tags(clip_id, tag_id) SELECT id, (id-1)%1000+1 FROM clips;
	`)
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		req   ClipListRequest
		total int
	}{
		{"Newest", ClipListRequest{}, 20000},
		{"LaterPage", ClipListRequest{Offset: 1000}, 20000},
		{"ByName", ClipListRequest{SortField: "name"}, 20000},
		{"Tag", ClipListRequest{TagIDs: []int64{1}}, 100},
		{"Folder", ClipListRequest{Mode: "folder", FolderTagID: 1}, 20},
		{"Hidden", ClipListRequest{HiddenTagIDs: []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}}, 19000},
		{"Search", ClipListRequest{Mode: "search", Query: "line 10", SearchContent: true}, 742},
	} {
		b.Run(tc.name, func(b *testing.B) {
			for b.Loop() {
				page, err := a.ListClipsPage(tc.req)
				if err != nil || page.Total != tc.total || len(page.Clips) != min(tc.total, defaultClipLimit) {
					b.Fatalf("got %d of %d, want total %d: %v", len(page.Clips), page.Total, tc.total, err)
				}
			}
		})
	}
	ids := make([]int64, 200)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	b.Run("FolderCounts", func(b *testing.B) {
		for b.Loop() {
			counts, err := a.GetDescendantClipCounts(ids, false)
			if err != nil || len(counts) != len(ids) || counts[1] != 100 {
				b.Fatalf("counts: %v, %v", counts, err)
			}
		}
	})
}
