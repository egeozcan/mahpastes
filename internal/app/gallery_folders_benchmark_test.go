package app

import "testing"

// BenchmarkGalleryFolders uses an on-disk library, first with loose clips,
// then with all clips filed in folders, to exercise both ends of the range.
func BenchmarkGalleryFolders(b *testing.B) {
	a := benchmarkLibrary(b)
	db := a.db
	_, err := db.Exec(`
		WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < 1000)
		INSERT INTO tags(id, name, color)
		SELECT i, printf('root/folder-%03d', (i-1)%500) || CASE WHEN i > 500 THEN '/sub' ELSE '' END, '#012345' FROM n;
		WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < 20000)
		INSERT INTO clips(id, filename, content_type, data, content_hash)
		SELECT i, printf('file-%05d', i), 'text/plain', CAST(printf('line %d', i) AS BLOB), printf('%064x', i) FROM n;`)
	if err != nil {
		b.Fatal(err)
	}
	root := func(name string, total int) {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				page, err := a.ListClipsPage(ClipListRequest{Mode: "untagged"})
				if err != nil || page.Total != total || len(page.Clips) != min(total, defaultClipLimit) {
					b.Fatalf("got %d of %d, want total %d: %v", len(page.Clips), page.Total, total, err)
				}
			}
		})
	}
	root("AllLoose", 20000)
	if _, err := db.Exec("INSERT INTO clip_tags SELECT id, (id-1)%1000+1 FROM clips WHERE id > 50"); err != nil {
		b.Fatal(err)
	}
	root("OldestLoose", 50)
	if _, err := db.Exec("INSERT INTO clip_tags SELECT id, id FROM clips WHERE id <= 50"); err != nil {
		b.Fatal(err)
	}
	root("AllFiled", 0)
	b.Run("Tags", func(b *testing.B) {
		for b.Loop() {
			tags, err := a.GetTags()
			if err != nil || len(tags) != 1000 || tags[0].Count != 20 {
				b.Fatalf("got %d tags: %v", len(tags), err)
			}
		}
	})
	// The active parent reveals all hidden subtrees. There is no need to
	// count clips, so this measures resolving the tag filter itself.
	if _, err := db.Exec("INSERT INTO tags VALUES (1001, 'root', '#012345')"); err != nil {
		b.Fatal(err)
	}
	b.Run("ExpandHidden", func(b *testing.B) {
		ids := make([]int64, 250)
		for i := range ids {
			ids[i] = int64(i + 1)
		}
		for b.Loop() {
			info, err := a.GetHiddenClipInfo(false, []int64{1001}, ids)
			if err != nil || info.Count != 0 || len(info.Tags) != 0 {
				b.Fatalf("unexpected hidden clips: %+v, %v", info, err)
			}
		}
	})
	// Forty of the 10,000 clips carrying this filter are hidden by folder
	// 1 or its child. The note lists both names and counts those clips.
	if _, err := db.Exec(`
		INSERT INTO tags VALUES (1002, 'common', '#012345');
		INSERT INTO clip_tags SELECT id, 1002 FROM clips WHERE id%2 = 1;`); err != nil {
		b.Fatal(err)
	}
	b.Run("HiddenNote", func(b *testing.B) {
		for b.Loop() {
			info, err := a.GetHiddenClipInfo(false, []int64{1002}, []int64{1})
			if err != nil || info.Count != 40 || len(info.Tags) != 2 {
				b.Fatalf("unexpected hidden clips: %+v, %v", info, err)
			}
		}
	})
	// Each of 500 independent tags belongs to two clips. Only clip 1
	// matches them all. Direct filtering isolates the intersection from
	// subtree expansion.
	if _, err := db.Exec(`
		INSERT INTO tags(id, name, color)
		SELECT id+1002, 'tag-'||id, '#012345' FROM tags WHERE id <= 500;
		INSERT INTO clip_tags SELECT id-1001, id FROM tags WHERE id > 1002;
		INSERT INTO clip_tags SELECT 1, id FROM tags WHERE id > 1002;`); err != nil {
		b.Fatal(err)
	}
	b.Run("ManyActiveTags", func(b *testing.B) {
		ids := make([]int64, 500)
		for i := range ids {
			ids[i] = int64(i + 1003)
		}
		for b.Loop() {
			clips, err := a.GetClipsDirect(false, ids, nil, "", "")
			if err != nil || len(clips) != 1 || clips[0].ID != 1 {
				b.Fatalf("got %d clips, want only clip 1: %v", len(clips), err)
			}
		}
	})
}
