# Gallery and library performance review

12 December 2026 · Baseline `01a768d` · macOS 15.6.1, Apple M4 Pro, Go 1.26.11

The [30 December follow-up](LIBRARY_PERFORMANCE.md) covers gallery updates,
Quick Paste, imports, File Provider and the new hash index.

The largest delay was counting clips for the folder grid. One request for 200
folder counts took 2.11 seconds. It now takes 20 ms. Loading the first page
of a library with ten hidden tag trees fell from 279 ms to 8.4 ms. Both
changes use the existing database indexes. There is no migration or persistent
result cache.

## Library operations

Each value is the median time per call from five alternating baseline and
updated runs. Each run used a fresh on-disk database with the production
schema, 20,000 active clips, 200 parents and four subtags per parent.
Every clip had one tag, a unique hash and a small synthetic payload. Pages
held up to 50 previews. Timings include Go and SQLite work through the app
methods and exclude transport, decoding media and drawing cards.

| Operation | Before (ms) | After (ms) |
| --- | ---: | ---: |
| Count all 200 folder trees | 2,108.38 | 20.01 |
| Newest page with 10 hidden trees (50 tags) | 279.49 | 8.39 |
| Newest page | 33.89 | 2.58 |
| Page at offset 1,000 | 49.20 | 2.63 |
| Sort by filename | 33.67 | 19.26 |
| Filter by one tag and its descendants | 31.56 | 4.64 |
| Open one folder, excluding its descendants | 36.32 | 4.28 |
| Content search for `line 10` | 12.91 | 12.86 |

- **Folder counts and tag filters.** SQLite used to repeat membership checks
  for each candidate clip. The new queries find the subtree by an indexed
  range on tag names, then read the clip IDs for those tags. The range keeps
  case, Unicode, underscores and percent signs literal. A folder listing
  expands its descendants once. Overlapping hidden trees share exclusions.
- **Pagination.** The default order follows the listing index up to the
  requested page. A separate count within the same SQL statement reads the
  same snapshot. Calls that discard totals skip counting. Search and
  selective tag filters keep a window count to avoid repeating the filter.
  Exact totals still scale with library size. Content search still reads text
  bodies and showed no meaningful speedup.
- **Background expiry.** The minute sweep now looks up expired IDs in the
  covering index and deletes them in one atomic statement. With 128 one-MiB
  clips expiring tomorrow, the previous query walked the stored media even
  though nothing was due. A local three-sweep check fell from about 33 ms to
  0.12 ms at the median. This measures the no-deletion case only.

### Database round trips

The new tests count statements against the production schema. Each REST
handler reads the page before fetching all of its tags, so it can release
the first database connection before requesting another one. Cache pruning
checks up to 500 keys per query and finishes the lookups before removing
orphans.

| Workload | Previous statements | Current statements |
| --- | ---: | ---: |
| Plain REST listing, 200 clips | 202 | 3 |
| REST listing for one tag, 200 clips | 202 | 3 |
| Import review, 10 matching clips | 11 | 2 |
| Prune 502 distinct temp file IDs | 502 | 2 |
| Prune 502 distinct thumbnail hashes | 502 | 2 |

### Concurrent watch imports

A slow import exposed a race between scanning a watched folder and handling
its live file event. Both could read the source before either removed it,
creating two clips and firing the import handlers twice. The regression test
pauses a scan just before removal and delivers the live event. It produced
two clips before the fix and one afterward.

The watcher now tracks work by source path through removal. A second request
for the same file version shares the ongoing import. A replacement at that
path can still be imported, and different paths proceed independently.
The existing checks for active writers, file changes and restores still run
before deletion. This does not suppress intentional copies of the same bytes
from different sources.

## Browser work

The Chromium benchmark uses the app's HTML, CSS and JavaScript with synthetic
rows. The table shows medians across five alternating pairs of fresh browser
processes. Times cover synchronous work inside each operation. The toolbar
measurement starts with the selection already made. The checkbox measurement
excludes refreshing the gallery and the active tag display. The filter
measurement uses a detached list with 2,500 matching children and their 2,500
parents. These timings do not predict the entire time from input to paint.

| Operation | Before (ms) | After (ms) |
| --- | ---: | ---: |
| Refresh toolbar for 500 selected text clips | 84.7 | 0.1 |
| Update the closed filter before first use, 2,000 tags | 44.5 | <0.1 |
| First open of that filter | 67.7 | 83.9 |
| Toggle one filter in that list | 114.2 | 4.8 |
| Narrow 5,000 tag rows | 87.1 | 2.3 |

- **Selection and paging.** The toolbar uses the existing map of rendered
  clips. One refresh went from 1,500 individual card lookups to zero. Page
  appends use the same map to avoid duplicates. Gallery updates refresh the
  count and lightbox once and only check media cards for layout visibility.
- **Tag dropdown.** Deferring 2,000 rows avoided 44.5 ms of work while the
  filter was closed and added 16.2 ms to its first open. After that, renames
  keep the list current even while it is closed. Shared event handlers and
  in-place checkbox changes preserve focus and scroll position. Filtering
  computes matching names and ancestors once.
- **Image editor.** The wheel handler used to move the canvas, read its
  transformed bounds and sometimes move it again. During the dialog's opening
  animation a large scroll could move the image entirely outside the frame.
  It now clamps the movement in local coordinates before writing the transform.
  The regression test holds the dialog at 98% scale and flings in both directions.

## Verification and reproduction

An additional comparison used 360 synthetic clips with mixed archive and
expiry states, duplicate hashes, missing filenames and overlapping tag trees.
All 2,404 paired result digests matched across the two versions, including
checks before and after SQLite `ANALYZE`. The regression tests cover query
plans, statement counts, tag row reuse, keyboard focus and toolbar lookups.
They avoid machine-dependent timing thresholds.

All Go packages passed with and without the race detector. Go vet and the
end-to-end TypeScript check passed. The main browser run passed 1,678 tests
and timed out on four. All 47 tests in the affected files and the watch-folder
file passed on a single worker without timeout changes. All 28 sharing tests
passed separately. That covers 1,710 distinct passing cases. The existing
skip for the tag deletion follow blocker was unchanged from baseline.

Run these commands from the repository root with the project's Go and
Playwright dependencies installed. To measure the baseline, copy
[`gallery_benchmark_test.go`](../internal/app/gallery_benchmark_test.go) and
[`benchmark-gallery.mjs`](../e2e/scripts/benchmark-gallery.mjs) to the same
paths in a clean checkout of `01a768d`. Alternate the two builds five times
for the first two commands and take the median for each operation.

```sh
go test ./internal/app -run '^$' -bench '^BenchmarkGallery$' -benchtime=300ms -benchmem
node e2e/scripts/benchmark-gallery.mjs
go test ./...
go test -race ./...
go vet ./...
(cd e2e && ./node_modules/.bin/tsc --noEmit && npm test)
```

The measurements use generated data only. Large real-world attachments,
cold filesystem caches, native WebView rendering, Windows and Linux remain
unmeasured. The largest improvements apply to libraries with many folders,
hidden tags or selected clips.
