# Library performance review

30 December 2026 · Baseline `dc15a9d` · macOS 15.6.1 · Apple M4 Pro · Go 1.26.11

Returning to a gallery where 250 of 500 cards had expired took 748 ms.
Removing the expired cards in a single update brought that down to 7 ms.
File Provider also had a recurring cost. Its once-a-second sync read
through stored media even when nothing had changed.

## Gallery and Quick Paste

| Operation | Before (ms) | After (ms) |
| --- | ---: | ---: |
| Return to 500 cards with 250 expired | 747.90 | 7.10 |
| Apply ten local filters to 500 image cards | 10.00 | 2.90 |
| Load the newest 50 of 20,000 clips | 2.29 | 2.34 |
| Search text contents for `line 10` (742 matches) | 12.40 | 12.82 |
| Open the root with 20,000 untagged clips | 35.20 | 21.95 |
| List 1,000 tags with direct counts | 3.01 | 1.91 |
| Resolve 250 hidden folders revealed by their common parent | 2.74 | 0.751 |
| Count 40 hidden clips and list their tags among 10,000 matches | 16.79 | 8.37 |
| Find the one clip matching 500 independent tags | 11.27 | 4.63 |
| Open Quick Paste with 20,000 clips and 200 past selections | 17.95 | 8.05 |
| Open Quick Paste with only one visible clip | 25.43 | 16.88 |
| Revalidate a 16 MiB file before copying | 2.27 | 0.038 |
| Read a 4 KiB clip among 20,000 with the same filename after `ANALYZE` | 0.046 | 0.046 |

The first two rows use Chromium with the real gallery code and styles. They
include the final layout read, exclude image decoding and network calls, and
do not measure time to paint in the native WebView. A local search now counts
visible cards while filtering and skips measuring media for a closed viewer.
An expired duplicate still requires a reload to update the surviving badges.

Loading the newest page took 0.05 ms longer and the phrase search took
0.42 ms longer. Without the optional index, a content search still scans
text.

Folder filters resolve subtrees together. One bound parameter per subtree
and grouped lookups for many active filters keep queries within SQLite’s
limits. Tests cover 1,200 distinct filters and 35,000 descendant IDs. The
hidden-clip count and tag names come from one set of matching IDs.

Quick Paste uses the newest visible page to limit which rows it ranks.
Pins and past selections remain eligible. The picker still scans metadata
when it opens. After choosing a result, the app can check its revision by
hash and ID. Assigning a pin rechecks displayed favorites in the same write
transaction. A pin missing from the search or changed since display can
still require a scan of the listing index.

## Storage, sync and imports

| Operation | Before (ms) | After (ms) |
| --- | ---: | ---: |
| First open of an existing media library | 11.52 | 24.21 |
| Subsequent open of that library | 11.58 | 0.819 |
| Check for duplicate media with unique hashes | 20.21 | 0.072 |
| Summarize 64 pairs of duplicate media | 19.87 | 0.081 |
| Run one idle File Provider sync | 9.98 | 0.082 |
| Add one tag membership and sync | 40.76 | 0.298 |
| Sync with 100,000 recent journal entries | 23.20 | 0.082 |
| Check 20,000 unique text clips for duplicates | 11.93 | 9.98 |
| Summarize 10,000 pairs of text clips | 15.40 | 11.69 |
| Paste 1 KiB of text into a 20,000-clip library | 0.078 | 0.079 |
| Import an 8 MiB file from the wizard | 30.78 | 18.60 |
| Import an 8 MiB file from a watched folder | 26.16 | 19.44 |

The media library holds 128 clips of 1 MiB each, half with a future expiry.
SQLite previously read through media to reach metadata stored after the
blob. Expiry checks and duplicate summaries now read indexes. The app
sorts the summaries in place, keeping hash order for ties. File Provider
queues only the affected clips for membership changes and skips recent
journal entries when pruning. Renaming a tag or changing hidden tags still
invalidates the full projection.

### Upgrade cost

The first open builds `idx_clips_by_hash` with one read of
the clip table before dropping the old hash index. Large libraries or cold
storage can take longer. In a separate library of 20,000 64-byte clips with
the same filename and distinct hashes, in-use SQLite pages grew by 532 KiB.
The database file grew by 2.12 MiB, including 1,640 KiB of reusable pages.
Reopening, downgrading and upgrading again preserved the clip counts and
passed SQLite integrity and foreign key checks.

### Memory allocated during imports

Local imports reuse the file bytes and computed hash. Cumulative Go
allocations per file fell from 53.64 to 8.01 MiB in the wizard and from
37.37 to 8.01 MiB in the watcher.
These figures include insertion, exclude review and cleanup, and do not
measure peak memory or SQLite storage.

## Verification and reproduction

The tables show medians from five alternating pairs of runs on synthetic
data. Both versions ran again if a sample before or after either run
showed at least 70% total CPU use across all cores. Go timings cover
the application methods and on-disk production schema. The OS file cache
stayed enabled. Small timing differences can reflect system load.

A separate comparison across 512 clips and 23 tags matched all 5,708
results, including mixed timestamps, duplicate hashes, archives, overlapping
filters and searches before and after SQLite `ANALYZE`.
Regression tests check result ordering, SQL access paths and statement
counts, focus, selection and gallery updates without timing thresholds.

Run from the repository root with the project's Go and Playwright
dependencies installed. For the baseline, copy the three new benchmark files
in `internal/app` (`gallery_folders_benchmark_test.go`,
`library_io_benchmark_test.go` and `quick_paste_benchmark_test.go`) and the
updated [gallery script](../e2e/scripts/benchmark-gallery.mjs) to the same
paths in a clean checkout of `dc15a9d`. Alternate the two versions five times
on a lightly loaded machine and take the median for each operation.
The browser runs used Node 22.14 and Playwright 1.58.1.

```sh
go test ./internal/app -run '^$' -benchtime=300ms -benchmem \
  -bench '^Benchmark(Gallery|GalleryFolders|QuickPaste|QuickPasteRepeatedName|MediaLibrary|TextLibrary|LocalImport)$'
node e2e/scripts/benchmark-gallery.mjs
```

See the [earlier gallery review](GALLERY_PERFORMANCE.md) for the original
folder-count and pagination work.
