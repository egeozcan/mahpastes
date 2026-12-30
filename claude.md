# mahpastes

A Wails desktop clipboard manager for macOS, Windows, and Linux with image editing, comparison, and watch folder features.

## Wails v3 migration

- Current: Wails v2.12.0. All Wails runtime calls are routed through `internal/wailsbridge` — the only package in this module that imports `github.com/wailsapp/wails/v2/pkg/runtime`. `TestNoRuntimeImportOutsideBridge` enforces that invariant. Do NOT add a direct runtime import elsewhere.
- Future v3 swap: see `docs/WAILS_V3_MIGRATION.md` for the execution playbook and `docs/WAILS_V3_FRONTEND_CONTRACT.md` for the frontend-shim spec. Do not start until v3 reaches stable or a trusted RC — it's still alpha at v3.0.0-alpha.77.

## Tech Stack

- **Backend**: Go with Wails framework
- **Frontend**: Vanilla JavaScript + Tailwind CSS (no build step except Tailwind)
- **Database**: SQLite (via Wails)
- **Testing**: Playwright e2e tests

## Development Setup

- **Wails CLI**: `~/go/bin/wails`
- Use `make` targets for common operations:

```bash
make dev          # Start dev server with hot reload
make build        # Clean production build
make clean        # Remove build artifacts
make install      # Build, kill running app, install (/Applications; ~/.local on Linux; %LOCALAPPDATA%\Programs + Start Menu shortcut on Windows), launch
make uninstall    # Remove the installed app (keeps data)
make bindings     # Regenerate frontend bindings after Go changes
make test         # Run e2e tests
make test-headed  # Run e2e tests with visible browser
make test-debug   # Run e2e tests with Playwright inspector
make screenshots  # Capture documentation screenshots
make mp            # Build mp CLI for current platform
make mp-install    # Install mp to a user bin dir (or GOBIN if set) plus shell completions and man pages
make mp-docs       # Regenerate docs/docs/reference/cli.md and build/man from the command tree (a test fails when cli.md is stale)
make mp-cross      # Cross-compile mp for macOS, Linux and Windows (amd64 and arm64)
make help         # Show all targets
```

## E2E Testing Requirements

**CRITICAL: All changes MUST pass e2e tests. Run tests before and after any modification.**

### Test Workflow

1. **Before starting work**: Run `cd e2e && npm test` to verify baseline
2. **Fix any failing tests first**: Even if unrelated to your changes, fix them before proceeding
3. **After making changes**: Run tests again and ensure all pass
4. **Add tests for new functionality**: Every feature/bugfix must have corresponding test coverage

### Running Tests

```bash
cd e2e
npm test              # Run all tests
npm run test:headed   # Run with browser visible (for debugging)
npm run test:debug    # Debug mode with Playwright inspector
npm run test:ui       # Interactive UI mode
```

**IMPORTANT**: When running the full test suite, always pipe through `| tail -N` (e.g. `tail -50`) to avoid truncated output. The full output is very long.

### Test Organization

Tests are organized by feature in `e2e/tests/`:
- `backup/` - Backup and restore operations
- `bulk/` - Multi-select operations
- `clips/` - Upload, view, delete, archive operations
- `edge-cases/` - Error handling, expiration
- `folder-drag/` - Folder drag operations
- `images/` - Lightbox, editor, comparison
- `metadata/` - Clip metadata CRUD
- `notifications/` - System Notifications setting
- `plugins/` - Plugin system (install, events, APIs, scheduling)
- `search/` - Filtering functionality
- `screenshots/` - Documentation screenshot capture
- `serve/` - Tag HTTP serving and API features
- `shortcuts/` - Keyboard shortcut tests
- `sort/` - Clip sorting functionality
- `tags/` - Tag CRUD, filtering, hidden tags, folder mode, tree exclusivity
- `watch/` - Watch folders feature

### Test Abstractions

Use the established patterns in the codebase for consistency:

**AppHelper fixture** (`e2e/fixtures/test-fixtures.ts`): Provides high-level methods for all app interactions:
```typescript
// Example usage
test('should upload and delete a clip', async ({ app }) => {
  const imagePath = await createTempFile(generateTestImage(), 'png');
  await app.uploadFile(imagePath);
  await app.expectClipCount(1);
  await app.deleteClip(path.basename(imagePath));
  await app.expectClipCount(0);
});
```

**Test data helpers** (`e2e/helpers/test-data.ts`): Generate test files:
- `generateTestImage(width, height, color)` - Creates PNG images
- `generateTestText(prefix)` - Creates text content
- `generateTestJSON()` / `generateTestHTML()` - Structured content
- `createTempFile(content, extension)` - Writes to temp location

**Selectors** (`e2e/helpers/selectors.ts`): Centralized DOM selectors - use these instead of hardcoding selectors in tests.

### Writing Good Tests

- Use descriptive test names that explain the behavior being tested
- One assertion focus per test when possible
- Use `app.expectClipVisible()`, `app.expectClipCount()` for assertions
- Clean up is automatic via the fixture's `afterEach`
- Tests run in parallel - each worker gets its own app instance
- A stub that holds a bound method's promise must queue every intercepted call and release them all, and let calls after the release pass straight through: background refreshes (e.g. `tag:created` → `GetTags`) call the same method, and a single resolver slot gets overwritten, leaving the awaited call hanging

## Design System

**CRITICAL: All UI changes must match the existing design language exactly.**

### Color Palette (Stone-based)

The app uses Tailwind's `stone` color scale exclusively:
- **Background**: `bg-stone-50` (main), `bg-white` (cards)
- **Text**: `text-stone-800` (primary), `text-stone-600` (secondary), `text-stone-400` (muted)
- **Borders**: `border-stone-200` (default), `border-stone-300` (hover)
- **Interactive**: `bg-stone-800` (buttons), `hover:bg-stone-700`
- **Accents**: Only `stone` variants - no blue, green, or other colors except:
  - Error states: `red-500`, `red-50`
  - Success indicator: `emerald-500` (watch/serve indicator)
  - Warnings: `amber-50`, `amber-100`, `amber-200`, `amber-500`, `amber-700` (backup restore, shortcut conflicts, write permission badges)
  - Info: `blue-100`, `blue-700` (read permission badges)

### Typography

- **Font**: IBM Plex Mono (monospace throughout)
- **Sizes**:
  - Headers: `text-sm font-semibold uppercase tracking-wide`
  - Body: `text-xs font-medium`
  - Micro: `text-[9px]`, `text-[10px]`, `text-[11px]` for labels/badges

### Component Patterns

**Buttons**:
```html
<!-- Primary -->
<button class="bg-stone-800 hover:bg-stone-700 text-white text-xs font-medium py-2.5 px-5 rounded-md transition-colors">

<!-- Secondary -->
<button class="border border-stone-200 hover:border-stone-300 hover:bg-stone-100 text-stone-600 text-xs font-medium py-2 px-3 rounded-md transition-colors">
```

**Cards**:
```html
<li class="bg-white rounded-md border border-stone-200 overflow-hidden flex flex-col transition-all duration-150 hover:border-stone-300 relative group">
```

**Icon buttons** (action buttons in cards):
```html
<button class="p-1 text-stone-400 hover:text-stone-600 hover:bg-stone-100 rounded transition-colors">
```

**Form inputs**:
```html
<input class="block w-full border border-stone-200 rounded-md text-sm bg-white placeholder-stone-400 focus:outline-none focus:border-stone-400 focus:ring-1 focus:ring-stone-400/20 transition-colors">
```

### Icons

- Use inline SVG with `stroke="currentColor"` and `stroke-width="1.5"`
- Standard size: `w-4 h-4` with `opacity-60` when paired with text
- Small: `w-3 h-3` for action buttons

### Accessibility

- Use semantic HTML (`<header>`, `<main>`, `<nav>`, `<section>`)
- Include `aria-label`, `aria-pressed`, `role` attributes
- Support keyboard navigation (focus states, tab order)
- Screen reader text with `sr-only` class

### Animation

- Use `transition-all duration-150` or `duration-200` for interactions
- `cubic-bezier(0.4, 0, 0.2, 1)` timing (set globally in CSS)
- Hover effects: `hover:scale-[1.02]` for subtle zoom

## File Structure

```
mahpastes/
├── Makefile              # Build, install, test targets
├── app.go                # Main Wails app logic
├── api_manager.go        # REST API server (/api/v1/*) for mp CLI
├── api_service.go        # API management Wails binding (start/stop/keys)
├── app_transfer_helpers.go # Bridge between App and TempClipStore
├── backup.go             # ZIP backup and restore
├── clipboard_service.go  # Clipboard copy service (separate struct)
├── clipboard_darwin.go   # macOS clipboard via NSPasteboard (CGo)
├── clipboard_windows.go  # Windows clipboard via PowerShell
├── clipboard_other.go    # Unsupported platform stub
├── database.go           # SQLite operations
├── search_index.go       # Content search index (FTS5) and its background indexer
├── desktop_lifecycle.go  # Quit prompt, SIGTERM/SIGINT quit, keep running, launch at login bindings
├── main.go               # Entry point
├── native_drag_darwin.go # macOS native file drag via CGo
├── native_drag_windows.go # Windows native drag via DataTransfer
├── native_drag_other.go  # Unsupported platform stub
├── open_darwin.go        # macOS file-open helper
├── open_windows.go       # Windows file-open helper
├── open_linux.go         # Linux file-open helper (xdg-open / gio launch, FileManager1 reveal)
├── open_other.go         # Unsupported platform stub
├── open_folder.go        # Reveal a directory in the file manager (Open Log Folder)
├── plugin_service.go     # Plugin frontend API (separate struct)
├── plugins.go            # Plugin install/uninstall helpers
├── serve_json_api.go     # JSON API handler for served tags (/_api prefix)
├── serve_file_upload.go  # File upload handler for served tags (/_api/_upload)
├── serve_manager.go      # Tag HTTP server lifecycle and routing
├── serve_service.go      # Serve frontend API (separate struct)
├── temp_clip_store.go    # Leased temp file management for transfers
├── transfer_handler.go   # HTTP handler for drag-out file transfers
├── transfer_service.go   # Drag-out preparation and native drag initiation
├── transfer_types.go     # Transfer system type definitions
├── window_geometry.go    # Save/restore window size, position, maximised (internal/windowstate, stored under "window" in desktop-prefs.json via internal/desktopprefs)
├── internal/logfile/     # Size-capped <dataDir>/logs/mahpastes.log (+ .1); also receives Go crash traces. Only the instance holding the lock rotates it
├── notification_service.go # System Notifications setting (NotificationService binding); wires internal/osnotify into main.go
├── global_shortcut_service.go # System-wide "save clipboard" / "save and edit" shortcuts (GlobalShortcutService binding)
├── internal/globalshortcut/ # Combo parsing, Manager (register/pause/debounce), per-platform Registrar (Carbon, RegisterHotKey, X11)
├── internal/osnotify/    # Native OS notifications for background events: coalescing, rate limits, focus gating, one worker goroutine for all backend calls
├── internal/app/os_notifications.go # os_notifications setting + ClassifyBackgroundEvent (which frontend events notify)
├── window_position_windows.go # Windows: absolute window placement via user32 (Wails' getter/setter disagree)
├── window_position_other.go   # Other platforms: position goes through Wails
├── thumbnail.go          # Image card thumbnails: generation, hash-keyed disk cache, serving (internal/app)
├── tag_hierarchy.go      # Tag tree helpers (parent, root, ancestor, descendant checks)
├── watcher.go            # Watch folder implementation
├── plugin/               # Lua plugin system
│   ├── manager.go        # Plugin lifecycle, event dispatch
│   ├── manifest.go       # Manifest parsing, validation
│   ├── sandbox.go        # Sandboxed Lua execution
│   ├── scheduler.go      # Scheduled/recurring plugin tasks
│   ├── fetch.go          # Plugin fetching from URLs
│   ├── semver.go         # Semantic version parsing
│   ├── update_checker.go # Plugin update checking
│   ├── permission_diff.go # Permission change detection
│   └── api_*.go          # Lua APIs (clips, tags, storage, http, fs, utils, task, toast, image, modal, metadata)
├── plugins/              # Bundled plugins
│   ├── ascii-art.lua     # ASCII art conversion
│   ├── auto-tagger.lua   # Automatic clip tagging
│   ├── exif-viewer.lua   # EXIF metadata viewer
│   ├── expiring-clips.lua # Auto-expire old clips
│   ├── fal-ai.lua        # FAL.AI image processing
│   ├── mahresources.lua  # Mahresources integration
│   ├── palette-extractor.lua # Color palette extraction
│   ├── qr-code.lua       # QR code generation
│   └── watermarker.lua   # Image watermarking
├── cmd/mp/               # CLI binary (stateless REST API client)
├── frontend/
│   ├── index.html        # Single HTML file with all markup
│   ├── js/
│   │   ├── app.js        # Main app initialization, event handlers
│   │   ├── api-settings.js # API settings management UI
│   │   ├── context-menu.js # Context menu functionality
│   │   ├── desktop-lifecycle-settings.js # Background & Startup settings, drawer Quit
│   │   ├── editor/       # Modular image editor
│   │   │   ├── editor-core.js   # Core editor canvas logic
│   │   │   ├── tool-anonymize.js # Anonymize/blur tool
│   │   │   ├── tool-arrow.js    # Arrow drawing tool
│   │   │   ├── tool-brush.js    # Brush/freehand tool
│   │   │   ├── tool-crop.js     # Crop tool
│   │   │   ├── tool-eyedropper.js # Color picker tool
│   │   │   ├── tool-select.js   # Selection tool
│   │   │   ├── tool-shapes.js   # Shape drawing tool
│   │   │   ├── tool-text.js     # Text overlay tool
│   │   │   ├── tool-transform.js # Transform/resize tool
│   │   │   └── tool-zoom.js     # Zoom/pan tool
│   │   ├── folder-drag.js # Folder drag interaction
│   │   ├── metadata.js   # Clip metadata handling
│   │   ├── modal-renderer.js # Plugin result modal rendering
│   │   ├── modals.js     # All modal/lightbox/editor logic
│   │   ├── open-requests.js # Files/links handed over by the OS or a second launch
│   │   ├── plugin-icons.js # Plugin icon rendering
│   │   ├── plugin-review.js # Plugin permission review UI
│   │   ├── plugins.js    # Plugin management UI
│   │   ├── roving-tabindex.js # Accessible roving tabindex pattern
│   │   ├── search-options.js # Search option toggles (contents, hidden clips)
│   │   ├── serve.js      # Tag serve UI
│   │   ├── settings.js   # Settings modal
│   │   ├── shortcuts.js  # ShortcutManager for keyboard shortcut registration and context handling
│   │   ├── sort.js       # Clip sorting UI
│   │   ├── tags.js       # Tag management UI
│   │   ├── task-queue.js # Plugin task progress UI
│   │   ├── tooltips.js   # Tooltip system
│   │   ├── transfer.js   # Drag-out transfer state management
│   │   ├── transfer-strategies.js # Platform-specific drag data adapters
│   │   ├── ui.js         # Card rendering, gallery management
│   │   ├── utils.js      # Shared utilities
│   │   ├── wails-api.js  # Wails bindings wrapper
│   │   └── watch.js      # Watch folders UI
│   ├── css/
│   │   ├── main.css      # Global styles, scrollbars, form styling
│   │   └── modals.css    # Modal-specific styles
│   └── wailsjs/          # Generated Wails bindings
├── examples/             # Example plugins and SPAs
│   ├── plugins/          # Example plugin scripts
│   └── SPAs/             # Example single-page apps for tag serve
├── docs/                 # Documentation source
└── e2e/                  # Playwright tests
    ├── tests/            # Test files by feature
    ├── fixtures/         # Test fixtures (AppHelper)
    └── helpers/          # Test utilities and selectors
```

## CLI (`mp`)

The `mp` binary is a stateless CLI for mahpastes, talking to the REST API (`/api/v1/*`).

### Setup

```bash
make mp                              # Build
export MP_API_KEY=mp_your_key_here   # Required (or MP_API_KEY_FILE=<path to a file holding the key>)
export MP_API_URL=http://localhost:44557  # Optional, this is the default
export MP_TIMEOUT=30s                # Optional: connect/response-header wait (exit 2 on expiry)
```

### Command Groups

| Group | Purpose |
|-------|---------|
| `mp clip` | List, upload, get, delete, rename, archive, expire, download, metadata |
| `mp tag` | Create, update, delete, assign/remove, list clips, hidden tags |
| `mp dedup` | List duplicate groups, merge, deduplicate all |
| `mp watch` | Add/remove/update watch folders, pause/resume, status |
| `mp plugin` | Install/remove/enable/disable, storage, run actions, updates |
| `mp serve` | Start/stop/list tag HTTP servers |
| `mp link` | Create/list/revoke revocable public share links for a clip |
| `mp api` | Check API connectivity, create/list/revoke API keys (`mp api key ...`, admin only) |
| `mp backup` | Create/restore backup ZIPs |
| `mp clipboard` | Copy clip content or file reference to system clipboard |

### Key Patterns

- `--json` flag on any command for machine-readable output
- `--stdin` flag on bulk commands reads IDs from stdin
- Tags can be referenced by name or ID
- `mp clip data <id> > file.png` outputs raw content to stdout; `--latest [--tag X]` picks the newest non-archived clip, and binary content is refused on a terminal unless `--force`
- Pipe filter: `cmd | mp clip upload` (or `-`) names the clip `paste-<timestamp>.<ext>` with the extension sniffed client-side (cmd/mp/stdin.go); `-q` on `clip upload`/`clip list` prints bare IDs
- `mp --version` reports `internal/buildinfo.Version` when stamped with `-ldflags -X`, else the toolchain's VCS module version, else "dev"
- Auth via `MP_API_KEY` env var (Bearer token), or `MP_API_KEY_FILE` naming a file that holds just the key (`MP_API_KEY` wins; read capped at 4 KiB). Env vars only, no config files
- Exit codes: 0 success, 1 general error, 2 connection error, 3 auth error

### Architecture

```
cmd/mp/
├── main.go        # Root command, --json flag
├── client/
│   ├── client.go  # HTTP client (auth, errors, JSON/multipart helpers)
│   └── version.go # Resolved mp version (buildinfo stamp or VCS build info)
├── output.go      # Human/JSON formatting (printTable, printJSON, printKeyValue)
├── stdin.go       # Stdin naming/sniffing and TTY checks for pipe use
├── clip.go        # clip subcommands
├── tag.go         # tag subcommands
├── dedup.go       # dedup subcommands
├── watch.go       # watch subcommands
├── plugin.go      # plugin subcommands
├── serve.go       # serve subcommands
├── api.go         # api subcommands
├── backup.go      # backup subcommands
└── clipboard.go   # clipboard subcommands
```

Pure Go, no CGo — cross-compiles for macOS, Linux, Windows.

## REST API (`/api/v1/*`)

The app exposes a REST API via `api_manager.go` that the `mp` CLI and external tools consume.

### Key Files

- `api_manager.go` - HTTP server with ~40+ endpoints, auth middleware, CORS
- `api_service.go` - Wails-bound `APIService` struct for frontend control (start/stop API, manage keys, "Start on launch")
- `internal/app/api_autostart.go` - "Start on launch": `api_autostart` + `api_port` settings. `StartAPIOnLaunch` runs from main.go `OnStartup` (not the shared `Bootstrap`, since mahpastesd starts its own listener), always loopback-only (`bind_all` is never persisted). A failed launch start is non-fatal and logged; `APIService` keeps the reason in memory (`APILaunchFailure`, cleared by a manual start/stop) and the modal's status line shows it via `GetAPILaunchError`. Both keys are excluded from backups (`sensitiveSettingPatterns`), kept across a restore, and refused by `PUT /api/v1/settings/{key}`

### Authentication

API keys with roles (`viewer`, `editor`, `admin`). Auth via `Authorization: Bearer <key>` header or `MP_API_KEY` env var in the CLI.

Tag-scoped keys are confined to their subtree on clip/tag routes (an upload's dedup lookup included — a scoped key only ever gets back a clip already in its scope), but an admin key — scoped or not — can still mint keys of any scope and download backups (documented in the CLI tutorial), so scoped admin keys are effectively full admin. Every `/api/v1/share*` (P2P) route rejects tag-scoped keys outright (`requireUnscopedShare` via `shareRoute`), and a share string — the whole follow capability (peer id + symkey) — is returned only to admin keys: `GET /api/v1/share` blanks `share_string` for other roles, and `share:*` event payloads never carry it (listeners re-fetch).

Requests authenticated by the web UI's `_mp_session` cookie with a non-GET/HEAD/OPTIONS method must be same-origin (`sameOriginRequest`: `Sec-Fetch-Site: same-origin`, else an `Origin` naming this host) — SameSite=Strict ignores ports, so a tag server's page on another port is same-site with the UI. Bearer-key requests are unaffected. Dedup routes, `POST /api/v1/dedup/{id}/merge` included, refuse tag-scoped keys: a merge keeps the oldest copy wherever it is filed and gives it the others' tags.

Revoking a key is a soft delete: `is_revoked = 1` plus a `revoked_at` stamp. Auth denial is instant (every lookup filters `is_revoked = 0`); the row itself is hard-deleted by the `StartCleanupJob` sweep `revokedKeyRetentionDays` (7) after revocation, so the key list doesn't accumulate dead entries forever. Deleting a scoped tag NULLs `scoped_tag_id`, and the `api_keys_revoke_on_scope_null` trigger revokes and stamps the key so it ages out on the same schedule.

### Endpoints

Routes cover all major features: clips, tags, watch folders, plugins, backup, dedup, clipboard, metadata, and serve management. All under `/api/v1/`.

### Share Links

Revocable, single-clip public download links, distinct from the peer-to-peer `share_*.go` tag-sync feature (which is named `share`/`/api/v1/share/*` — do **not** reuse that namespace).

- **Public route**: `GET /s/{token}` — unauthenticated; the 256-bit `crypto/rand` token in the path is the only capability. Streams the clip through the same hardened path as `GET /api/v1/clips/{id}/data` (`writeClipBytes`: `nosniff` + CSP sandbox + `Content-Disposition: attachment` + `Cache-Control: no-store`). Rate-limited (60 starts/min/IP) and concurrency-capped (`shareStreamMaxPerIP` 4 → 429, `shareStreamMaxConcurrent` 32 → 503), both checked before the token lookup and before a download slot is claimed. Every reject (missing/revoked/expired/exhausted/clip-archived) is a uniform 404.
- **Management** (admin-only): `POST /api/v1/links` (mint, returns the token once), `GET /api/v1/links` (list, prefixes only), `DELETE /api/v1/links/{id}` (revoke — instant, re-checked in SQL per request, no cache).
- Optional `expires_in_seconds` and `max_downloads` (atomic cap). Tag-scoped admin keys can only mint links inside their subtree (`enforceTagScope`). Only the token's SHA-256 hash is stored.
- **Key files**: `share_link.go` (table-backed logic, token gen, handlers, `handleShareView`, `shareStreamLimiter`), `clip_stream.go` + `clip_snapshot.go` (file-backed streaming, see Video Gallery), `database.go` (`share_links` table + expiry GC in `StartCleanupJob`), `api_manager.go` (route registration + `writeClipBytes`), `link_service.go` (Wails `LinkService` for the desktop binding), `cmd/mp/link.go` (CLI), `frontend/js/rest-glue.js` (headless shim) + `ui.js`/`modals.js` (the server-mode "Copy → Public Link" affordance).

### P2P Tag Sharing (`share_*.go`)

- **Relay client, never a relay.** `libp2p.EnableRelay` (in `shareHostOptions`) registers the circuit-v2 STOP side, which is all a NAT'd publisher needs to be reached through someone else's relay. Do not call `relay.New(host)`: that starts the HOP service and relays arbitrary third parties' traffic through the user's machine. `TestShareManagerDoesNotRunRelayHop` pins this.
- **Status reads never take `publication.fmu`.** An emission holds `fmu` for a whole clip. Reporters (`GetShareStatus`, `emitPublicationUpdated`) read `publication.reportedView()`, which every mutation under `fmu` refreshes via `setStatusLocked` / `addFollowerLocked` / `removeFollowerLocked` / `closeAllFollowersLocked` — use those helpers, never assign `status` or touch `followers` directly. Anything that *decides* (emit, admit a follower) still reads `status` under `fmu`.

## Version, About and Menu Bar

- Version: `internal/buildinfo` (`Version`, `Commit`, `Current()`), stamped via `-ldflags "-X go-clipboard/internal/buildinfo.Version=..."` (Makefile, `scripts/linux/wails.sh`, `scripts/macos/build-file-provider.sh` do it; CI must pass it too). Used by the backup manifest, `GET /api/v1/status` (`version`) and `AppInfoService`.
- Release check: `internal/app/update_check.go` (`ReleaseChecker`; `app_info_service.go` is the bound wrapper); setting `update_check` (default on, `false` disables), at most one anonymous GET per day (every attempt counts, also a failed one). Nothing is requested before `ReleaseChecker.Start`, which main.go calls only for desktop, non-headless runs, so toggling the setting in e2e never reaches the network. Emits `app:update_available`; `frontend/js/app-info.js` shows the banner and the Settings → About section. A release the check found is kept in the `update_check_found` setting so a restart within the daily gate still shows it; `ReleaseChecker.Latest` re-validates it on every read (still newer than this build; the URL must match `releasePageURL` — this project's releases page or one of its tags, never just any github.com page — else it becomes `ReleasesPageURL`; a fetched `html_url` is held to the same rule), and opting out deletes it. `update_check_found` and `update_check_last` are the check's own machine-local records (`isUpdateCheckStateSetting`): never in a backup, not settable by a restore (`sensitiveSettingPatterns`), and refused by `PUT /api/v1/settings/{key}` (`isDesktopOnlySetting`).
- macOS menu bar: `app_menu.go` (File/View/Help plus Wails' App/Edit/Window roles, macOS only) emits `menu:action`; `app-info.js` maps ids to ShortcutManager actions through `ShortcutManager.runAction(id, {menuBar: true})`. A menu click never acts behind a dialog, the lightbox, an editor, the comparison view or the import wizard, but unlike the keys it works from every main view: the nav drawer is closed first, and `gallery` actions also run from the Watch, Serve and Share views (`ENTER_GALLERY` in `app-info.js` brings the gallery up first where the action needs it; Archive and Folder Mode go to that view rather than toggling it off). `TestMenuBarItemsRunFromEveryMainView` (`frontend/testdata/menu_action_harness.js`) pins both halves. Only Cmd-combos not used by in-app shortcuts may get a menu accelerator.
- Window chrome: `main.go` sets `windows.Options{Theme: windows.Light}` (UI is light-only), `linux.Options` (embedded `build/appicon-256.png`, ProgramName, GPU policy Never) and the About panel icon/version.

## Backup and Restore

`database.sql` in a backup is **parsed, never executed** (`internal/app/backup_sql.go`). `backupSQLReader` accepts only `INSERT INTO <table> (<cols>) VALUES (<literals>);` with `formatSQLValue`'s literal forms, and fails the whole restore on anything else. `backupRowWriter` checks the table against `backupTables` and every column against the live `PRAGMA table_info`, then binds the values as parameters. Rows for other tables (e.g. `api_keys`), sensitive or non-text settings keys, and `plugins` rows whose `filename` is not a bare `.lua` name, and `plugin_permissions` rows of a type the app never grants (`restorablePermissionTypes`), are skipped and counted; a column this install lacks is dropped from the row, not the row. Only a row the schema refuses (constraint/mismatch) is skipped on insert — any other database error aborts the restore, because SQLite rolls the whole transaction back on some (a full disk) and later statements would autocommit onto the live library. Every use of a stored plugin filename as a path goes through `plugin.Manager.PluginFilePath`, which refuses any directory part. `clips.content_hash` is recomputed from each restored row's bytes (dedup trusts it), and a clip row whose `data` is not a blob/text literal is skipped. The pre-restore clear empties `settings`, so the rows a backup never carries (`isSensitiveSetting`: `api_autostart`, `api_port`, `os_notifications`, `serve_entries` and secret-like keys) are read first (`captureLocalOnlySettings`) and written back after the replay in the same transaction — this machine's values survive, and a backup still cannot set them. After the row replay, restored plugin permissions are marked pending, and watch folders and follows are paused. Every restored plugin is committed `enabled = 0, status = 'needs_review'` (`plugin.StatusNeedsReview`); after the files are extracted, `restorePluginStates` gives the backup's enabled/status back only to plugins whose file is byte-identical to one this install had already reviewed (`reviewedPluginHashes`, read before the restore — rows still `needs_review` don't count). The rest stay held until the user approves the install review (`PreviewInstalledPlugin` / `GET /api/v1/plugins/{id}/review`), which the plugin card's enable toggle shows. The restore confirm dialog's counts come from `InspectBackupForRestore` (`countBackupRows` over `database.sql`, same row filters as the restore), never from the manifest's self-reported summary. A committed restore bumps `App.restoreEpoch`: an upload that tags the clip it just inserted reads the epoch *before* the insert and tags through `addTagToNewClip`, which refuses (`errRestoredSinceInsert`) if a restore ran in between — the clip is gone and its id names a restored row. Every tag server is closed first, immediately (`ServeManager.CloseAll`) — a server looks clips up by the tag id it started with, which the backup may have given to another tag — and `StartServing` refuses (`errRestoreInProgress`) while a restore holds `backupRestoreMu`. Adding a table to backups means exporting it in `exportDatabaseToSQL` *and* adding it to `backupTables`, which drives the pre-restore clear (children before parents) and the restore allowlist — a table exported but not listed is silently skipped on restore.

## Watch Folders (`internal/app/watcher.go`)

- **Generations**: every `WatcherManager.Start` begins a generation (`gen`) with its own fsnotify watcher, refresh lock, `stopCh` and `kick`; `Stop` closes the watcher and every `dirProbe`, clears `activeWatches`/`watchErrors`/`debounceMap`, bumps `gen` and waits at most `watchStopRearmWait` (2 s) for the event goroutine and a re-arm pass — never for in-flight imports: `RestoreBackup` calls `Stop`/`Start` under `backupRestoreMu`, which an upload read-locks. Event goroutines read the watcher they were started with and timers carry their generation, so nothing from an ended generation acts. fsnotify is reached only through the `watchBackend`/`fsWatch`/`newFsWatch` seam.
- **Re-arm**: `refreshWatches` runs at start, on config changes, every `watchRearmInterval` (30 s) and right after a watched folder's own Remove/Rename event. It never holds `w.mu` across DB, stat or fsnotify calls, and is serialised by a refresh lock that is *per generation* (`lockRefresh`), so a pass `Stop` left behind stuck on a dead mount cannot block the next `Start` (a restore runs it holding `backupRestoreMu`). Folder stats go through `statDir`: at most `watchStatTimeout` (5 s) of waiting and one stat in flight per folder; a timeout keeps an armed watch and reports an unarmed folder as `folder is not responding`. `reconcile` drops a watch whose folder is gone, not in `WatchList()`, or no longer `os.SameFile` as when armed, and re-adds it once the folder is back. Why a folder is not watched is kept in `watchErrors` → `WatchedFolder.watch_error`, `WatchStatus.unavailable_count`; changes go to the UI as `watch:status`.
- **Unmount (macOS)**: an unmount revokes kqueue's descriptors with no event, fsnotify's `Remove` then fails and keeps the path, and a later `Add` only re-registers the dead descriptor; after a quick remount the folder even stats as the same directory. So a watcher is never repaired: when `forgetWatch` finds the path still listed after `Remove`, or a watch's `dirProbe` (darwin: an `O_EVTONLY` descriptor opened when the watch was armed, whose `fstat` fails once revoked) is dead, `refreshWatches` replaces the fsnotify watcher *within the same generation* — every folder is armed on the new one before the old is closed. Never call `Add` for a path fsnotify still lists. Probes are closed by whoever drops the watch (`closeProbesExcept`, `dropLostWatch`, `Stop`). The real case is tested only with `MAHPASTES_TEST_DISKIMAGE=1` (mounts a disk image).
- **One watch per directory**: before arming, `sameDirWatch` compares the folder with every armed one by `os.SameFile` (lowest id wins); an entry naming an already-watched directory (other letter case, symlink) gets the watch error `same folder as <path>` and takes over if the owner is paused or removed. Do not compare paths as strings or fold case.
- **Partial files**: names from `inProgressSuffixes` (and `~`) and empty files are never imported (live or `ProcessExistingFiles`); after the debounce the file is re-stat'ed and given another round if size/mtime moved. `watchedFileBusy(path, info, maxAge)` (darwin+cgo only, `watcher_busy_darwin.go`: one libproc walk of every inspectable process's descriptors lists every dev/inode open for writing, ~10 ms; always false elsewhere) vetoes the rest. The walk is never run per file: `writeOpenSnapshots` (`watcher_busy.go`) runs one at a time and every waiting caller shares it (a cgo call pins an OS thread, and thousands of files settling together once meant thousands of threads). `maxAge` is measured from the start of the walk — settling files accept `watchDebounceDelay/5`, the check before a deletion passes 0 (a walk begun after the call), and must keep doing so. The veto: a settled file a writer still holds is rechecked with a backoff up to `watchBusyRecheckMax` (5 s) for as long as it is held — the UI gets one `watch:error` after `watchBusyReportAfter` (1 min) — `ProcessExistingFiles` skips it, and `removeImportedSource` keeps the source. It is a veto, not proof (same-user local processes only), and it must stay outside `w.mu`. The source is deleted only if unchanged since it was read (`sameFileState`) and no restore committed since the upload (`App.removeImportedSource` compares `restoreEpoch` under `backupRestoreMu`'s read side — `Stop` does not wait for running imports, so a restore can land between the upload and the removal).
- Tests (`watcher_test.go`) shrink `watchDebounceDelay`/`watchRearmInterval`; run them with `-race`.

## Code Style

### JavaScript

- Vanilla JS, no framework
- Module pattern with function scope
- DOM elements cached at top of file
- Event delegation where appropriate
- Use `const`/`let`, never `var`

### Go

- Standard Go formatting (gofmt)
- Wails app methods exposed via `wailsjs/`

### CSS

- Tailwind utility classes preferred
- Custom CSS only when utilities insufficient
- CSS custom properties for dynamic values (e.g., modals)

## Plugin System Architecture

The app has a Lua-based plugin system that allows extending functionality.

### Key Files

- `plugin/manager.go` - Plugin lifecycle management, event dispatch
- `plugin/sandbox.go` - Sandboxed Lua execution environment
- `plugin/manifest.go` - Plugin manifest parsing, event validation
- `plugin/api_*.go` - Lua APIs exposed to plugins (clips, tags, storage, http, fs, utils, task, toast, image, modal, metadata)
- `plugin/scheduler.go` - Scheduled/recurring plugin tasks
- `plugin_service.go` - Frontend API for plugin management (separate from App due to Wails method limit)

### Wails Method Binding Limit

**NOTE**: The App struct currently has 97+ exported methods and all bind correctly. Multiple services exist as separate structs for organizational clarity:
- `PluginService` in `plugin_service.go` - Plugin-related APIs (TryAcquireModalGuard, IsPluginURLAllowed, GetPluginUIActions, ExecutePluginAction, ImportPluginFromPath, GetPluginPermissions, RevokePluginPermission, GetPluginStorage, SetPluginStorage, GetAllPluginStorage, etc.)
- `ClipboardService` in `clipboard_service.go` - Clipboard copy operations
- `TransferService` in `transfer_service.go` - Drag-out/transfer operations
- `ServeService` in `serve_service.go` - Tag HTTP serving operations
- `APIService` in `api_service.go` - REST API management (start/stop, API keys)
- `NotificationService` in `notification_service.go` - System Notifications setting (status, enable, test)
- `GlobalShortcutService` in `global_shortcut_service.go` - Global shortcuts (get/set, pause while recording, background capture report)

Frontend accesses via `window.go.main.PluginService.*`, `window.go.main.ClipboardService.*`, `window.go.main.TransferService.*`, `window.go.main.ServeService.*`, `window.go.main.APIService.*`.

### System Notifications

Off by default (`os_notifications` setting; machine-local, so excluded from backups and refused over REST). In OnStartup main.go wraps the Wails bridge with `osnotify.Wrap(bridge, notifier, core.ClassifyBackgroundEvent)` and hands that to `Bootstrap`, so every emitter (watcher, share manager, plugin manager, REST uploads) feeds notifications without knowing about them. Rules:
- Only the notifier's worker goroutine calls the Wails notification runtime (`Bridge.InitNotifications/SendNotification/CleanupNotifications` in `internal/wailsbridge/notifications.go`): those calls block (the macOS permission prompt waits up to 3 minutes, Linux makes a D-Bus round trip). Never call them from `Emit`, a bound method or OnStartup.
- The backend initialises lazily (first notification) or when the user switches the setting on; a failure sticks until the user switches it off and on.
- The frontend (`frontend/js/os-notifications.js`) reports focus through the bound `NotificationService.ReportWindowFocus(focused, seq, session)` — never `EventsEmit`: under `wails dev` Wails forwards a browser page's event to the native window with no nil check, so an event from a page that loaded before the window existed crashed the instance (this killed e2e instances on restart). Wails runs each call on its own goroutine, so reports can arrive swapped: `Notifier.SetFocusedSeq` orders them by `seq` within a page-load `session`, never by arrival. The notifier treats the window as focused until the first report and drops what is waiting when focus returns — `flush` initialises the backend *before* popping (the macOS prompt can block for minutes, and a pop charges the rate limits) and re-checks focus after init and before each send.
- `Notifier.send` passes every title and body through `cleanText` (valid UTF-8, no NUL): macOS turns invalid UTF-8 into a nil string. Plugin `toast.show` truncates on a rune boundary for the same reason.
- Headless runs (`MAHPASTES_START_HIDDEN=1`, the worker self-test, binding generation) never construct a notifier. A new background event that should notify needs a case in `ClassifyBackgroundEvent`; keep it non-blocking and put lookups in `Notice.Label`.

### Event System

Events are emitted via `pluginManager.EmitEvent(eventName, data)`. Plugins subscribe to events in their manifest and implement handlers like `on_clip_created(data)`.

**Current events** (defined in `plugin/manifest.go:ValidEvents()`):
- `app:startup`, `app:shutdown` - App lifecycle
- `clip:created`, `clip:deleted`, `clip:archived`, `clip:unarchived`, `clip:renamed` - Clip operations
- `watch:file_detected`, `watch:import_complete` - Watch folder events
- `tag:created`, `tag:updated`, `tag:deleted`, `tag:added_to_clip`, `tag:removed_from_clip` - Tag operations

**To add a new event**:
1. Add to `ValidEvents()` in `plugin/manifest.go`
2. Call `pluginManager.EmitEvent("event:name", data)` where the event occurs
3. Handler name convention: `clip:created` → `on_clip_created`

**Deferred delivery**: an event aimed at a plugin whose handler is parked in a host call (a `tags.*` binding re-entering the App — usually the very call emitting it) cannot be delivered synchronously. It goes on that sandbox's queue (`Manager.deferEvent`): FIFO, one drainer goroutine, capped at `maxDeferredEvents` (10000); overflow is dropped and logged. While anything is queued, later events for that plugin queue behind it rather than being delivered synchronously, so order holds. Never spawn a goroutine per event here — a handler tagging N clips would park N of them on the sandbox mutex. A delivery that finds the sandbox closed (`errSandboxClosed`) counts as neither a success nor an error.

**Error counting** (`countRun`) only charges a run to a plugin while its sandbox is still the loaded copy, and the auto-disable at `MaxConsecutiveErrors` only unloads that same copy: a copy replaced by a reload or update can finish a run later, and must not count against — or unload — its replacement.

**Reloading**: `LoadPlugins` reads the rows first, then replaces whatever is loaded — it unregisters the old copies synchronously and closes their sandboxes *without waiting*, because `RestoreBackup` calls it under `backupRestoreMu`'s write lock and an old handler can be parked in a `tags.*` host call waiting for that lock.

### Lua APIs

APIs are registered in `plugin/manager.go` when loading plugins. Each API module is a global table:

| Module | File | Functions |
|--------|------|-----------|
| `clips` | `api_clips.go` | list, get, get_data, create, create_from_url, update, delete, delete_many, archive, unarchive |
| `tags` | `api_tags.go` | list, get, create, update, delete, add_to_clip, remove_from_clip, get_for_clip |
| `storage` | `api_storage.go` | get, set, delete, list (plugin-scoped key-value storage) |
| `http` | `api_http.go` | get, post, put, patch, delete (network requests with domain restrictions) |
| `fs` | `api_fs.go` | read, write, list, exists (filesystem with permission prompts) |
| `task` | `api_task.go` | start, progress, complete, fail (long-running task progress UI) |
| `toast` | `api_toast.go` | show (display toast notifications) |
| `image` | `api_image.go` | info, resize, overlay_text, composite, dominant_colors, grayscale_pixels, metadata, diff, convert (Go-side image processing) |
| `utils` | `api_utils.go` | time, sha256, hmac_sha256, url_encode, url_decode, clipboard_write (requires `clipboard = true` in manifest) |
| `log` | `api_utils.go` | Global function for logging (not a module) |
| `json` | `api_utils.go` | encode, decode |
| `base64` | `api_utils.go` | encode, decode |
| `metadata` | `api_metadata.go` | get, set, delete, set_bulk (clip metadata key-value pairs) |
| `modal` | `api_modal.go` | show (display plugin result modal with markdown/image/text content) |

**To add a new API module**:
1. Create `plugin/api_<name>.go` with struct and `Register(L *lua.LState)` method
2. Register in `plugin/manager.go` in the plugin loading section
3. Document the API in example plugins

### Tag Functions (in app.go)

Tag operations exposed to the frontend (and to plugins via `plugin/api_tags.go`):
- `CreateTag(name)` → `*Tag, error`
- `UpdateTag(id, name, color)` → `error`
- `DeleteTag(id)` → `error`
- `GetTags()` → `[]Tag, error`
- `AddTagToClip(clipID, tagID)` → `error` — enforces tree exclusivity (removes same-tree tags first)
- `RemoveTagFromClip(clipID, tagID)` → `error`
- `BulkAddTag(clipIDs, tagID)` → `error` — enforces tree exclusivity per clip
- `BulkRemoveTag(clipIDs, tagID)` → `error`
- `GetClipTags(clipID)` → `[]Tag, error`
- `GetHiddenTags()` → `[]int64, error`
- `SetHiddenTags(ids)` → `error`

**Tag colors and names reach markup.** Plugin `tags.update` goes through `UpdateTag` (`TagHostFuncs.Update`), so both accept only `tagColorPattern` (a `#rgb[a]`/`#rrggbb[aa]` hex or a bare CSS keyword). In `UpdateTag` an empty name or color keeps the stored one, resolved inside the transaction — the folder views rename with color `''` rather than echoing a cached copy. `normalizeTagColors` resets any invalid stored color at startup (`initDB`) and after a restore, and `pickColorForTag` never passes an invalid color to a new subtag. On the frontend, interpolate a tag color only through `safeTagColor` (`utils.js`; `frontend/tag_color_sink_test.go` fails the build otherwise) and a tag name only through `escapeHTML` — attributes (`data-testid`, `aria-label`) included. Names arrive from REST editors, plugins and followed shares. `showConfirmDialog` renders its message as HTML: escape anything interpolated into it.

### Tag Hierarchy & Folder Mode

Tags form hierarchical trees using `/` as separator (e.g., `work/client1/projectA`). Key behaviors:

**Tree exclusivity**: A clip can only have ONE tag per root tree. Adding `a/b/d` automatically removes any existing tags under the same root (`a`, `a/b`, `a/b/c`, etc.). Tags from different trees (e.g., `a/b` and `x/y`) coexist freely. Enforced in `AddTagToClip` and `BulkAddTag` via `removeSameTreeTags()`.

**Subtree matching**: never `name LIKE parent || '/%'` — SQLite's LIKE folds ASCII case and reads `_`/`%` in the parent as wildcards, so renames, merges, filters and tag-scoped API keys on `my_tag` also reached `my-tag/…` and `MY_TAG/…`. Use `underTagSQL(col)` (bind the parent path twice) or `underTagColSQL` (`tag_hierarchy.go`). `UpdateTag` refuses to move a tag into its own subtree, and tag names must be valid UTF-8 without control characters (`checkTagNameText`) — SQLite's `length`/`substr` stop at NUL.

**Hierarchical filtering** in normal mode expands `a` to include `a/b`, `a/b/c` and all other descendants. `clipFilterTags` resolves the active and hidden subtrees together for `buildClipFilterScope`. Multiple active filters use AND logic. Direct filters match only their own IDs. Each expanded subtree uses one bound parameter. For many active filters, `clipFilterScope.conditions` counts distinct matching filter groups per clip to stay within SQLite's expression depth limit. A single tag may satisfy both a parent and a child filter.

**Folder mode**: Shows clips only at their exact tag level. `GetFolderClips` excludes descendants; `GetUntaggedClips` shows only clips with zero tags at root. The folder mode toggle uses the same `bg-stone-800` active style as the archive toggle.

**Hidden tags in folder mode**: Hiding only dims folder cards (`data-hidden="true"`); it never filters folder contents. `GetFolderClips` takes no hidden-tag list, so a clip tagged `contacts` and `web/contacts` still appears in the `contacts` folder while `web` is hidden. Normal (non-folder) mode keeps the blanket anti-join — any hidden tag hides the clip. `GetDescendantClipCounts(tagIDs, archived)` (REST `GET /api/v1/tags/clip-counts`, tag-scoped keys get 0 outside their subtree) powers the folder card counts — one call per render — and applies the same archive/expiry filters as the listing, so a card's count always matches what opening it shows. The single-tag `GetDescendantClipCount` is a wrapper; both run `descendantClipCountsSQL`.

**Hidden-clip note (normal mode)**: While tag filters are active, `#hidden-clips-note` under the gallery reads e.g. `2 clips hidden by other tags (web/contacts)`. It is fed by `GetHiddenClipInfo(archived, tagIDs, hiddenTagIDs)` (REST: `GET /api/v1/clips/hidden-info`), which runs the listing's filter expansion with the hidden anti-join flipped into a requirement. Both that counter and `getClipsInternal` resolve their tag scope through `buildClipFilterScope`, so the note cannot disagree with the list above it. The note is suppressed in folder mode and when no filter is active.

**Auto-tagging on upload**: `UploadFiles(files, expirationMinutes, autoTagID)` accepts an optional tag ID. When in folder mode with an active folder, the frontend passes the current folder's tag ID so new clips are auto-tagged into the folder.

**Tag filter in folder mode**: Checking a tag in the filter dropdown navigates to that tag's folder (via `navigateToFolder`) instead of appending. Unchecking navigates up to the parent. Entering folder mode with multiple unrelated filters normalizes to the last selected tag's path.

**Tag display**: Clip card pills always show the full tag path (e.g., `work/client1` not `client1`).

**Key files**: `tag_hierarchy.go` (tree helpers), `app.go` (exclusivity + queries), `frontend/js/tags.js` (filter UI), `frontend/js/ui.js` (`navigateToFolder`, `renderFolderCards`), `frontend/js/wails-api.js` (`loadClips` folder mode branches).

### Tag Serve JSON API

HTML clips served from a tag can read/write JSON clips in the same tag via REST semantics at the `/_api` prefix.

**Routing**: `/_api/{clipStem}/{jsonPath...}` — first segment maps to `{clipStem}.json` clip, remaining segments navigate into JSON (object keys by name, array elements by `id` field).

**HTTP verbs**: GET (read), POST (append to array with auto-increment id), PUT (replace/upsert), PATCH (JSON Merge Patch RFC 7396), DELETE (remove key/element).

**Cookie auth**: Tag server sets `_mp_serve_key` HTTP-only SameSite=Strict cookie on every response when API is enabled. `/_api` handler validates this cookie — 401 without it.

**Permission model**: `StartServing(tagID, port, bindAll, apiAccess)` where `apiAccess` is `"none"` (404, default), `"read"` (GET only), or `"readwrite"` (full CRUD).

**Concurrency**: Per-clip `sync.Mutex` serializes writes to the same JSON clip.

**Reserved tag names**: `CreateTag` rejects any tag where a path segment equals `_api` (e.g., `_api`, `work/_api`). Substrings are fine (e.g., `my_api_stuff`).

**Connection limits**: tag servers can bind every interface, so `StartServing` sets header/read/write/idle timeouts (`serve*Timeout` in `serve_manager.go`). Clip bodies come from `openClipBody` (see Video Gallery's `serveStoredClip` notes) — detached from the database — and are served by `http.ServeContent` through `slidingDeadlineReader`, which moves the write deadline forward before every chunk (past `WriteTimeout` for a steady reader), never a whole-blob `w.Write`, which a client that stops reading would pin forever. Cutting stalled clients off is why resuming matters: a strong `ETag` (SHA-256 of the clip's type and content hash) goes out on GET — not on HEAD, which only has the stored hash — so ranges, multi-range and `If-Range` work and browsers resume rather than restart. A Range header with more than `maxServeRanges` ranges is ignored (amplification). `/_api/_upload` caps the body with `MaxBytesReader` before parsing (`ParseMultipartForm` alone spools any size to disk), and the JSON write handlers answer into a buffer sent after the clip mutex is released.

**Key files**: `serve_json_api.go` (JSON handler, path navigation, CRUD operations), `serve_manager.go` (cookie setting, `/_api` routing, `tagServer` struct fields).

### Tag Serve File Upload API

HTML apps served from a tag can upload files as new clips via `POST /_api/_upload`.

**Endpoint**: `POST /_api/_upload` with `Content-Type: multipart/form-data`. Requires `apiAccess == "readwrite"` and valid `_mp_serve_key` cookie.

**Form fields**:
- `file` (required) — the file to upload (10 MB max)
- `tag` (optional) — relative subtag path under the served tag (e.g., `child/grandchild`). Auto-creates tags if needed.
- `content_type` (optional) — override content type auto-detection

**Tag resolution**: If serving tag `a/b` and tag field is `c/d`, the clip is tagged `a/b/c/d`. Empty tag field → served tag itself. Path traversal (`..`) and `_api` segments are rejected.

**Response**: `201 Created` with `{"id", "filename", "content_type", "tag", "tag_id"}`.

**Key files**: `serve_file_upload.go` (upload handler, tag validation), `serve_manager.go` (`/_api/_upload` routing).

### User-Granted Plugin Network Hosts (url settings)

A manifest setting with `type = "url"` and `grants_network = {"GET", "POST"}` lets the *user*
grant a plugin network access to whatever host they type. The manifest declares *what*; the
user supplies *where*. `plugins/mahresources.lua` is the reference user.

**The security crux**: a grant is a snapshot row `(plugin_id, 'network', host)` recorded when
the *user* saves the field — never a request-time lookup of the setting value. Setting values
live in `plugin_storage`, which Lua can write, so a value-derived rule would be a one-line
self-grant. Three locks enforce this:

- `storage.set` refuses url-typed keys entirely (`plugin/api_storage.go`; `storage.get` still works).
- The grant rides inside `PluginService.SetPluginStorage` / `App.setPluginStorage` (both →
  `Manager.SetStorageWithGrant` in `plugin/manager.go`), the single user-facing write path shared
  by desktop and REST. Lua never reaches it.
- Allowed methods for a granted host are the union of `grants_network` across the manifest's url
  settings, derived live from the manifest — a DB row can never authorize a method the manifest
  never asked for. Hosts are normalized (`url.Parse` → `Hostname()`, lowercased, trailing dot
  stripped, scheme-less values parsed as http); `*` anywhere is rejected, and granted rows match
  **exactly**, never as `MatchDomain` wildcards.

**Live resolution**: `plugin/network_policy.go` `NetworkPolicy.Allowed` is the join point —
manifest hosts first (unchanged semantics incl. `*.`), then granted rows (filtered by
`pending_reconfirm = 0` like `FilesystemAPI.loadPermissions`, so restored backups re-ask).
`NewHTTPAPI` takes the policy instead of the bare map; `IsPluginURLAllowed` consults it too.
No settings-change reload path exists, so the cache is generation-based, bumped by
`InvalidateNetworkPolicy` on grant (save) and revoke.

**Self-healing revocation**: every url-key save reconciles — inserts the new host if absent,
deletes this plugin's `network` rows that no longer equal any url setting's current value.
Empty value → revoke all settings-derived grants. Retargeting the server moves the grant in
one save.

**REST**: `PUT /api/v1/plugins/{id}/storage/{key}` is admin-only, which covers the stricter
"a url-setting write is a network grant" rule. Frontend status line (Grant/Revoke buttons) in
`plugins.js` reads `GetPluginPermissions`; `plugin-review.js` discloses url settings via
`PluginPreview.URLSettings`. Search failures from denied hosts surface as typed `SearchError`
(`sandbox.go` two-value `PCall`) through `on_search`'s `nil, "msg"` returns.

**Key files**: `plugin/network_policy.go` (policy + `NormalizeGrantHost`), `plugin/manager.go`
(`SetStorageWithGrant`), `plugin/api_storage.go` (Lua write lock), `plugin/api_http.go`
(policy consumer), `plugin_service.go` + `internal/app/app.go` (write paths), `frontend/js/plugins.js`
(url field + status line).

### Plugin UI Actions

Plugins can define UI actions that appear in the lightbox and card context menu.

**Manifest structure**: Define actions under `ui.lightbox_buttons` and `ui.card_actions` with fields:
- `id` - Unique action identifier
- `label` - Display text
- `icon` - Icon name
- `async` - Run in background goroutine (bool)
- `file_types` - MIME type filter (e.g., `["image/*"]`)
- `max_size` - Maximum clip size in bytes
- `options` - Form fields shown before execution

**Form field types**: `text`, `password`, `checkbox`, `select`, `range`. Each has `id`, `label`, `required`, `default`. Select adds `choices`; range adds `min`, `max`, `step`.

**Action results**: Actions return `ActionResult` with `success`, `error`, `result_clip_id`, `modal`. The `modal` field triggers the result modal system.

**Async actions**: When `async = true`, action returns immediately, runs in a goroutine, and shows modal or toast on completion.

**Modal system**: One-modal-at-a-time guard via `TryAcquireModalGuard`. `modal.show()` takes `title`, `content`, `format` (`markdown`/`image`/`text`), plus optional `copy_data`, `paste_data`, `paste_name`, `paste_content_type`.

## Search

The search box has two modes, and which one runs is decided by the two options
behind the sliders button inside the field (`#search-options-btn`).

**Plain search (default)** is what it has always been: an instant, local filter
over the cards already rendered, matching `data-filename` and `data-type`
(`applySearchFilter` in `ui.js`). It never touches the backend, so it can only
see the current page of clips — `defaultClipLimit` (50) — and only their names
and types.

**Deep search** runs when a query is present *and* at least one option is on:

- **Search file contents** — matches the stored bytes of text-like clips
  (`text/*`, `application/json`). Cards carry only a 500-byte preview, so this
  cannot be answered client-side. Persisted via `SetSetting('search_in_content')`.
- **Show hidden clips** — includes clips carrying a hidden tag. Expressed by
  passing an empty `hiddenTagIDs` to the query, not by a separate flag.
  **Session-only on purpose**: a sticky global reveal would undo the point of
  hiding tags, so it is off at every launch.

The gallery requests search mode through `ListClipsPage` (`internal/app/app.go`).
It shares `clipSearchSpec` and the listing query with `App.SearchClips`, so tag,
archive and expiry filters behave the same in both paths.
`loadClips` sets `setGalleryShowsSearchResults(true)` for that render and
`applySearchFilter` then leaves the cards alone: the database already applied the
query, including content matches the DOM has no way to express. Keystrokes are
debounced 250 ms; leaving deep search (query cleared, or options off) triggers one
final reload back to the plain listing.

Clips that reached the gallery only because hiding was waived get
`data-hidden="true"` and are dimmed, mirroring hidden folder cards.

**Folder mode disables both options** (the popover says so): a folder lists one
exact tag level, and a search that widens past it would silently walk out of the
folder the user is standing in.

**Server mode** goes through the same code: `GET /api/v1/clips?search=…&search_content=…`
routes to `handleListClipsViaApp` → `SearchClips`. The *presence* of
`search_content` picks that path, so `search` on its own keeps the older
preview-only post-filter the `mp` CLI relies on. "Show hidden" needs no param —
it is the absence of `hidden` ones.

**The search index** (`search_index.go`, design:
`docs/plans/2026-12-24-full-text-search-index-design.md`) speeds up the content
match for the gallery, REST, `mp` and Quick Paste. It must never change a
result. `clip_search` (FTS5, trigram, contentless, `detail=none`, rowid = clip
id) proposes clips, `clip_search_pending` adds the ones it does not describe
yet, and `buildClipSearchClause` checks every candidate with the same `LIKE` a
scan uses. Rules:

- Triggers on `clips` mark changed text clips pending, for every writer. They
  write only the plain pending table, never `clip_search`: indexing in a save
  would slow it, a damaged index would block saving, and FTS5 writes in a
  trigger can move `last_insert_rowid()`. New code that writes clips needs to do
  nothing.
- The indexer (one goroutine, `Bootstrap` to `Shutdown`) works in small write
  transactions and reads the clips inside them. Hold `searchIndex.pause()`
  around long exclusive database work, as `RestoreBackup` and `CompactDatabase`
  do; it is not reentrant.
- Run a query that may use the index through `App.withSearchIndex`, which falls
  back to the scan and has a broken index rebuilt.
- `searchIndexSchema` is its own version: any change to that SQL rebuilds the
  index of existing libraries at the next start. What counts as text is
  `textClipSQL`, shared by the triggers and the search.
- Neither table belongs in `backupTables`: a restore marks every clip pending.
- The indexer writes in the background from launch on, so a transaction that
  reads and then writes must take the write lock first (`beginWriteTx`): SQLite
  fails such an upgrade at once, whatever the busy timeout.

**Superseded loads are cancelled.** Each desktop gallery has one load at a
time, so a content search still scanning for an older keystroke stops. The
gallery's `ListClipsPage` requests carry `load_session` (random per page load)
and `load_gen` (`_clipLoadGen`), and `beginNumberedGalleryLoad` orders them by
generation, never by arrival — Wails runs each bound call on its own goroutine,
so a newer load's request can reach Go first, and arrival order once let an
older load cancel the newer one and blank the gallery. Within a session a newer
generation cancels the current load's context, the same generation (later
pages) joins it, and an older one gets a cancelled context. Sessions never
cancel each other (`wails dev` runs the native window and the browser tab on
one App). Unnumbered calls (`App.SearchClips`, a `ListClipsPage` without a
session) share their own slot, where a first page (offset 0) supersedes. A
cancelled call fails with an error wrapping `context.Canceled`, which
`loadClips`/`loadMoreClips` drop through their generation guard. REST runs
these with the request's context instead (clients never cancel each other);
`rest-glue.js` aborts the previous load's fetch to the same effect.

**Paging**: the gallery loads through `App.ListClipsPage(ClipListRequest)` →
`ClipPage{clips, total, offset, has_more}` (modes: all/folder/untagged/search),
`defaultClipLimit` (50) per page. The next page is fetched when the "Load more"
row comes within `AUTO_LOAD_MARGIN_PX` of the viewport (`maybeAutoLoadMore`,
re-checked after each page settles); the button stays for the keyboard and for
the cases nothing is fetched automatically: a plain search filtering the loaded
cards, and after a failed or empty automatic load (`_autoLoadBlocked`, cleared
by a click or a reload). Focus returns to the button with `preventScroll`, or
it would scroll back into range and chain through every page. Tests of the
button switch auto-load off with `setAutoLoadMore(false)`. The count reads e.g.
`50 of 120 clips`; a reload of the same view keeps the number already loaded. Plain search still only filters the cards
already loaded; select-all and bulk actions apply to loaded clips only. Pages
are ordered like the unpaged listing functions (ties broken by id).

**Gallery updates without rebuilds** (`frontend/js/wails-api.js`, `ui.js`):

- A single-clip delete, archive/restore, rename, expiry change, or tag change
  from a card's tag popover is patched into the DOM (`removeClipCardInPlace`,
  `refreshClipInPlace`). Each returns false when the outcome is uncertain, and
  the caller then calls `loadClips()`. That happens in a deep search, while a
  load or "Load more" is in flight, when deleting/archiving a clip with
  duplicates (the other copies' badges change), and when the re-read row no
  longer fits the card or view (below). Bulk operations always reload. A patch
  must leave everything else as a reload would: loaded/total, the count, Load
  more, selection, the bulk toolbar, the empty state, the lightbox list, the
  rover, focus, and `__galleryRenderSeq` (`afterGalleryPatch`).
- Rename, expiry and tag patches never apply what the frontend asked for.
  `refreshClipInPlace` re-reads the stored row (`App.GetClipPreview`; REST
  `GET /api/v1/clips/{id}`; every REST clip shape carries `expires_at`, `null`
  when there is none, so a card patched after a cancel loses its badge)
  and patches from it, because the backend stamps expiry on its own clock,
  RenameClip turns `.md` into Markdown, and a plugin handler can retag or rename
  the clip from inside the call. It reloads instead on a new content type or
  hash, an archive flip, a rename while sorted by name, or tags that take the
  clip out of the view (`clipTagsFitView`). Patching from the row also keeps the
  card's signature equal to the next listing's, so that reload reuses it.
  Only the newest response applies: each call takes a per-clip sequence
  (`_clipPatchLatest`) and records `_clipLoadGen`; a response superseded by a
  newer patch of that clip or a reload begun since is dropped and returns true
  (callers finish their write before asking, so the newer read is fresher).
- Archive/restore from a card (`toggleArchiveClip`) records `isViewingArchive`
  and `_clipLoadGen` before `ToggleArchive`, reloads if either changed during
  the call (a load begun mid-call may predate the write), and otherwise
  removes the card only if the re-read row's `is_archived` actually flipped: a
  `clip:archived`/`clip:unarchived` plugin handler runs inside the call and can
  flip it straight back.
- Plugin handlers run inside the App call that emits their event, so one that
  archives or retags *another* clip has finished before the mutation returns,
  and a patch only knows its own clip. Every plugin event goes through
  `App.emitPluginEvent` — never call `pluginManager.EmitEvent` directly — which
  reads the library version on both sides of the dispatch and bumps
  `pluginLibraryWrites` if it moved (`GetPluginLibraryWrites`; REST
  `GET /api/v1/library/plugin-writes`, refused for tag-scoped keys). `loadClips`
  records it before the listing (`_galleryPluginWrites`); `refreshClipInPlace`,
  `toggleArchiveClip` and `deleteClip` reload instead of patching when
  `pluginChangedLibrarySinceLoad()` says it moved or cannot be read (fail
  closed, so tag-scoped server sessions always reload). Deferred deliveries,
  which run after the call returns, are not covered.
- A rename patch goes through `renderCardFilename`, which must update every
  element whose text derives from the filename — footer `.clip-type-label`, the
  generic-file preview's centre `.clip-preview-type-label`, alt text, aria
  labels — or the card goes stale while `_renderSig` says it is current.
- A full `loadClips()` keeps every `<li>` whose `clipCardSignature` is
  unchanged and only re-orders it (`reuseClipCard`). Anything a card bakes into
  its markup must be part of that signature, or a reload will show the stale
  card: the clip's fields, its media revision, folder mode, hidden dimming,
  and drag-out availability. Card listeners close over `card._clip`. Patches
  and reuse update that object; they never replace it. A card whose media
  failed or fell back to a live `<video>` sets `_mediaFailed` and is rebuilt,
  not reused, so a reload retries it.
- Captured video frames are cached in `videoFrameCache`, keyed by clip id and
  revision (content hash + `mediaRevisions` + `videoFrameGenerations`). The
  cache holds up to 300 object URLs (`canvas.toBlob`). A capture records its
  revision before encoding and publishes only if it still matches when
  `toBlob` calls back. `videoFrameCacheDelete` is the clip-deleted path: it
  drops the entry *and* bumps the clip's generation, so an encode pending at
  delete time cannot resurrect it. Plain removal (LRU, stale revision, replace,
  `invalidateClipMedia`) is `videoFrameCacheEvict`, which must not cancel a
  capture in flight. The frame is still only ever shown through
  `img.video-thumb`.

**Never read a clips column past the blob through the table.** `clips` stores
`data` third; every later column (`filename`, `created_at`, `is_archived`,
`expires_at`, `content_hash`, `metadata`) sits after it, and reading one walks
that row's whole overflow chain. Listing queries read clips through one
covering index, `clipListingIndex` (`idx_clips_listing`, `database.go`), and
name it with `INDEXED BY`: after `ANALYZE` (the Compact maintenance action) on
a library where almost nothing is archived, the planner otherwise picks a table
scan, since it cannot see the blobs. The same index serves all sort orders.
`clipPageSQL` uses a `NOT MATERIALIZED` CTE to keep the page and its scalar
count on one snapshot. The default order follows the index up to the page
limit. Searches, active tag filters and the untagged view count matches with
a window function. Created order uses the full window frame so the count
covers every match and the index also supplies the sort. Unpaged calls skip
the count. The CTE returns every
non-blob column the page shows, including `LENGTH(data)`. Its outer join to
`clips` supplies the text preview alone. The counts (`countClipsSQL`), folder card
counts (`descendantClipCountsSQL`), the hidden-clip note, the plain REST
listings (`legacyClipListSQL`) and filename lookups (`clipFilenameIndex`:
Markdown references, `findClipsByFilenameSQL`) follow the same rule; filter by
tag with `c.id IN (SELECT … FROM clip_tags …)`, not a join, so clips stays on
its index. Filename lookups name `clipFilenameIndex` with `INDEXED BY` too (the
Markdown tagged lookup still joins `clip_tags`): after `ANALYZE` on a library of
one repeated, fully tagged filename the planner otherwise drives it from
`clip_tags` and reads each clip by rowid
(`TestMarkdownReferenceQueriesKeepFilenameIndexOnRepeatedNames`).
The covering hash index (`clipHashIndex`) groups duplicate summaries by
hash and lets Quick Paste seek a revision by hash and ID even when many
clips have the same filename. It replaces the former hash-only index.
`clip_listing_index_test.go` checks the bytecode
(`clipsColumnsReadPastBlob`), including after `ANALYZE` on an all-live library:
a new listing-style query belongs there. Changing an index's columns means a new
index name and a `DROP INDEX` of the old one — and on an existing library each
new index costs one full read of every clip at startup (logged), so add one
only when a query cannot use the existing indexes.

**Size-checked blob reads.** A pre-check of `octet_length(data)` is only a
hint: the read that follows is a separate statement. A read meant to stay under
a limit repeats it in its own `WHERE` (`AND octet_length(data) <= ?`); if that
finds no row, measure again and decide afresh, up to `guardedBlobReadAttempts`
(3). `GetClipText` (`clipTextGuardSQL`), `handleGetClipText`,
`GetMarkdownImage`, `ThumbnailCache.generate` and
`TempClipStore.loadClipForPrepare` do; `guarded_blob_reads_test.go` grows a
clip between the statements and fails if any over-limit blob is returned.

**Key files**: `internal/app/app.go` (`SearchClips`, `clipSearchSpec`,
`buildClipSearchClause`), `frontend/js/search-options.js` (state, popover,
persistence), `frontend/js/ui.js` (`applySearchFilter`, debounce),
`frontend/js/wails-api.js` (`loadClips` deep-search branch),
`internal/app/api_manager.go` + `frontend/js/rest-glue.js` (server mode).

## UI Conventions Added by the UX Pass

- **Toasts** (`showToast` in `utils.js`): one element. An error stays 6–12 s (by length), has an icon-only dismiss button and is announced as `role=alert`; a toast with an action stays 8 s; any toast waits while hovered or focused (capped at 30 s). Use `toastError(prefix, error)` for failures so the backend's reason is shown, `countOf(n, 'clip')` for counts, and end sentences with a full stop (no exclamation marks). `copyTextQuietly(text)` copies without a toast and falls back to `execCommand` where the async clipboard is missing (plain-http web UI).
- **Shortcut hints**: never hard-code a key in markup. `data-shortcut-hint="<action id>"` appends the live key to a tooltip and `data-shortcut-key` fills a `<kbd>` (`ShortcutManager.refreshShortcutHints`, run on every binding rebuild). The card menu shows keys through `shortcutForMenuItem` (`context-menu.js`); the bulk menu deliberately shows none, because with a card focused the same keys act on that one clip.
- **`firesInInputs`** opens the input guard for a combo, but only an action registered with it runs from a field. Cmd/Ctrl+S (`editor.save_in_place`) saves in place, Cmd/Ctrl+Shift+S (`editor.save`) is Save As.
- **Text saves keep the editor open** (image saves and Save As still close). E2E: `saveTextEditor()` saves and closes, `saveTextEditorInPlace()` / `finishTextSave()` wait for "Save" + disabled.
- **Confirm dialog**: while the confirmed callback runs the dialog is busy (`setConfirmBusy`) and ignores a second confirm and every close. A callback that outlives the user's attention (the import wizard's Apply) must not be awaited by it: pass `() => { run(); }`.
- **Lightbox**: Delete and Archive keep the viewer open and move to the neighbour through `setClips`; a viewer on a clip that is not a gallery card closes first (`closeStandaloneLightbox`). Its keys are D, A (archive; E is Edit there), T, Cmd/Ctrl+Enter, Space (video). The next image is read ahead (`prefetchMedia`, shared in-flight reads in `getImageDataUrl`).
- **Archive Undo** names the direction (`BulkArchive`/`BulkUnarchive`), never a second `ToggleArchive`.
- **Gallery status** (`showGalleryStatus(message, kind, actions)`): the element is shared by the empty state, the error state and the plain-search miss (`data-search-miss`, which only ever replaces or clears its own message); actions (`add`, `import`, `new-folder`, `retry`) live in `#gallery-status-actions`.
- **Uploads**: `upload(files, {unreadable})` is the one place the summary toast is built. `App.UploadFiles` returns an `*UploadFilesError` ("N of M files could not be stored: …") while still storing the rest; `partialStoreFailure(error)` recognises it. An upload from the archive view switches to the active view only when the gallery is what is on screen (`leaveArchiveForUpload`).
- **Serve list** is remembered in the machine-local `serve_entries` setting (never in a backup, kept across a restore, refused over REST). Entries are tied to the tag's name as well as its id, since a restore can give an id to another tag; nothing is ever started from it.
- **`.server-only`** is the mirror of `.desktop-only`. The image editor pans with the wheel. The comparison viewer uses drag, arrow keys or its Pan Pad to pan. Ctrl/Cmd+wheel zooms in both.

## Gallery Reload Triggers

Every full `loadClips()` re-lists the page and re-checks every card, so event-driven reloads are coalesced:

- `watch:import` / `watch:error` (one per file): collected into bursts in `watch.js` (300 ms debounce, 2 s max wait), each ending in one `loadClips()` and one toast; failures are kept until the stream goes quiet so a later burst's success toast cannot replace them.
- `share:clip-received` (one per clip from a follow): 300 ms trailing debounce, 2 s max wait, one `refresh()` + one `loadClips()` + one summary toast per burst (`share.js`).
- `tag:updated` / `tag:deleted` / `tag:merged`: `handleTagReferenceEvent` (`tags.js`) queues them (50 ms, 500 ms max wait) and resolves the burst with one `loadTags` and one final gallery action; it returns a promise that settles when that batch is handled. A deleted viewed folder lands on its nearest *live* ancestor, since later deletes in the burst are already applied. Batches never overlap (`tagRefRunning`): events that arrive while a batch reads the tags are taken into it and the tags re-read, so a batch is always resolved against a tag list that reflects every event in it — two batches side by side would each see the other's deletes and lose the viewed folder.
- Window refocus (`visibilitychange` → `refreshGalleryOnRefocus` in `wails-api.js`): reloads only if the **library change counter** moved since the listing was read; otherwise it removes expired cards in a single `removeClipCardsInPlace` batch when safe, then calls `refreshExpiryBadges()` so surviving cards' `Temp · Nm` badges (text fixed at render time, from `card._clip.expires_at`) show the current time — any new refocus fast path must do the same — and checks the counter once more `REFOCUS_EXPIRY_RECHECK_MS` (65 s, past the reaper's 1-minute interval) later — clips that expired off screen (unloaded pages, subfolders, behind hidden tags) change totals and folder counts but move the counter only when the reaper deletes them. The counter (`library_version`, one row) is bumped by SQLite triggers on every insert/update/delete of `clips`, `clip_tags` and `tags` (`ensureLibraryVersion` in `database.go`), so REST, `mp` CLI, plugin, watch, share and reaper writes all move it without telling the window. `loadClips` reads it (`GetLibraryVersion`, REST `GET /api/v1/library/version`) *before* the listing, so a write in between costs a reload, never a miss. A table whose rows the gallery shows belongs in `libraryVersionTables`. The route refuses tag-scoped keys (the counter reveals out-of-scope activity); an unreadable counter means "reload". The table is not in `backupTables`. In-place gallery patches don't update the recorded version, so the first refocus after a local edit reloads once.
- The folder status poller pauses while `document.hidden` (polls at once on return), and `updateFolderBadgesInPlace` writes a card's badges/label only when they changed (compared to the markup last written, `container._badgesHTML`, not `innerHTML`).

## Video Gallery and Lightbox

Videos are first-class gallery media alongside images. `getVisibleMediaClips()`
builds the lightbox sequence when the viewer opens. `updateLightboxClips()`
refreshes that sequence only while the viewer is open, avoiding layout reads
on every search keystroke. Video cards seek just past the first frame for a
thumbnail, and the lightbox swaps its image pan layer for a native
`<video controls>` element. Image-only zoom, pan, wheel and
edit commands are disabled while a video is current.

Video bytes must not travel through `GetClipData` or `imageCache`: that path is a
base64 whole-file transport intended for images and would multiply memory use.
`getVideoMediaUrl()` instead gives the browser a range-capable URL.

**Playback is backed by a leased temp file, not by the clip row.** SQLite cannot
seek into a blob: every `SUBSTR(data, …)` walks the overflow-page chain from byte
zero, costing ~0.17 ms per MB of clip however few bytes are requested. Streaming
a clip that way is quadratic in its size (measured: 100 MB took 1.7 s to read
through at a 1 MB chunk, 500 MB would take ~42 s) and every seek repays it. So
`PrepareClipMediaItem` materializes the clip once through `TempClipStore` — one
O(n) read — registers a `/media/{token}/{name}` capability against that path, and
`TransferFileHandler.serveMedia` hands it to `http.ServeContent`, which seeks the
file. It reuses a file still under lease, and the frontend caches the URL for the
lease window, so a clip is copied at most once per session.

It is the *same* leased store the drag-out channel uses — same directory, same
60-minute TTL, same 10-minute prune, and `tempFilenameForClip` gives one
deterministic name per clip, so a file materialized for a drag is reused for
playback and vice versa (`prepareClipTransferItem` ignores the channel). One
difference matters: a drag is over in a moment, while playback is long-lived, so
`serveMedia` slides both the file's mtime lease and the `/media/` capability
whenever a range is read past the halfway mark. Without that, watching a clip for
longer than the lease would let the pruner delete the file mid-stream.

Two client-side rules follow from the same cost: the lightbox video uses
`preload="metadata"` (`preload="auto"` downloads the whole clip on open, however
little the user watches), and a card thumbnail freezes its decoded frame into the
element's `poster` and then releases `src` — a gallery page can hold up to
`defaultClipLimit` cards, and leaving each attached to a source keeps that many
decoders and range fetches alive for what is only ever a still.

**The captured frame is carried by an `<img>`, never by the video's `poster`.**
WebKit — the WebView this app ships in — paints a `<video>` whose `src` has been
removed as an empty black box and ignores its poster; Chromium honours it. Since
Playwright drives Chromium, the e2e suite renders such a card perfectly and
cannot see the bug at all. So a card carries both an `img.video-thumb` and a
`<video>`: the video loads, seeks and is drawn to a canvas, the frame goes into
the `<img>`, and the video element is then released and removed. If the
read-back fails, the live `<video>` is revealed instead — correct everywhere,
just costing a decoder.

This class of difference is not testable from the e2e suite. It was found by
snapshotting a real `WKWebView` (a small Swift harness loading a page that
renders live-video, poster-released and `<img>` side by side, then
`takeSnapshot`). Reach for that when a rendering bug reproduces in the app but
not under Playwright.

`thumbnailSeekTime` samples 10% of the way in, capped at 2s, rather than the
opening frame: real footage often fades in from black, and a frame from the
first moments is a black square that tells the user nothing.

`serveStoredClip` never holds a database transaction across network writes.
A clip up to `clipStreamInMemoryMax` (1 MB) is read whole in one statement;
anything larger is served from a snapshot (`clip_snapshot.go`) copied out once
per revision into the `TempClipStore` dir under a private, read-only (0444),
dot-prefixed per-revision name (`.stream-<clipID>-<hash16>`), and reused only
while `clips.content_hash` equals the SHA-256 of the copy. It is deliberately
not the drag-out/playback file (`parseClipIDFromTempFilename` rejects
dot-names): reuse checks inode + size, not bytes, so a shared file would let an
editor the clip was dropped into, saving in place at the same length, change
what every public link serves. Snapshots lease for 15 min
(`defaultStreamSnapshotTTL`), and the pruner also removes any snapshot without
an in-memory record. Concurrent requests for one
clip share one copy; at most `clipSnapshotMaxMaterializations` (2) copies run
process-wide. Headers and bytes always come from one revision. It takes an
`allowRanges` flag. Public share links pass `false` (`writeWholeClipBytes`):
`handleShareView` claims a download slot *before* the body is written, so
honouring `Range` would let `bytes=0-0`, or a browser's ordinary resume probe,
spend a `max_downloads=1` link on one byte. A share link is a whole-file
download; the authenticated API endpoint keeps ranges.

Every writer of `clips.data` must set `content_hash` in the same statement and
then drop the clip's temp files (`UpdateClipData`, `writeJSONClip`);
`publishSnapshot` re-checks the hash (and the row's existence) under the store
mutex so an edit or delete racing a copy cannot leave a published copy of bytes
the library no longer holds, and `PrepareClipFile` replaces temp files by
rename (`publishPreparedLocked`) so a `/media/` playback reading the old copy is
never truncated. `PrepareClipFile` copies outside the store mutex — one shared
copy per clip (`prepFlights`), different clips concurrently within a byte budget
(`tempPrepareSem`, weighted by `octet_length(data)` — never `LENGTH`, which counts
characters for a TEXT value restored from a backup; a clip at or over
`tempPrepareByteBudget` copies alone). Every attempt (including a retry) re-sizes
and re-reserves, and the blob read is conditioned on `octet_length(data) <=
reservation` in the same statement, so a clip that grew while a copy waited is
re-sized rather than read under a stale, smaller reservation — and publishes only if no drop for that clip ran
since it began reading (the flight's `dropped` flag, set under the mutex by
`DeleteForClipIDs`/`DeleteAll`); otherwise it re-reads. That is why the drop
must come *after* the write. `FindExistingClipFile` looks files up in the
in-memory `leased` index (rebuilt by every prune, including one that
fails partway), not by listing the directory. Every deleter of `clips` rows must drop the clip's temp files
*after* the DELETE: the App delete paths do, the expiry reaper
(`deleteExpiredClips`, `DELETE … RETURNING id`) does, and plugin
`clips.delete`/`delete_many` report their ids through
`Manager.SetClipsDeletedFunc`. `StartCleanupJob(ctx, db, store)` also prunes
the store every tick (throttled) — the only prune an idle headless server
gets.

`UpdateClipData` drops the clip's leased temp file. Its name is derived from the
clip ID and playback reuses a leased file rather than recopying, so without that
the previous revision stays playable for the rest of the lease. The `/media/`
token also carries the clip's stored content type rather than guessing from the
temp filename — `tempFilenameForClip` keeps the clip's own name, so a `video/mp4`
clip called `recording.txt` would be served as `text/plain` and, under `nosniff`,
refuse to play.

`serveStoredClip` (`internal/app/clip_stream.go`) backs server mode's
authenticated `GET /api/v1/clips/{id}/data` and share links. It deliberately
does not stream out of SQLite: modernc's `SUBSTR` loads the whole blob per call
(~22 ms on 100 MB at any offset), so chunked streaming was quadratic in CPU,
cost clip-size memory per chunk in flight, and its held read transaction let a
client that stopped reading pin a pooled connection and the WAL snapshot
forever. The API server runs with `WriteTimeout` 0 (for SSE), so
`copyClipBody` sets a sliding per-chunk write deadline
(`clipStreamWriteTimeout`, 30 s per 64 KB).

**Server inline-preview ceiling.** Anything the web UI decodes inline is capped server-side at `serverInlinePreviewMaxBytes` (64 MiB, `api_manager.go`), measured on the revision actually served — never a size the client remembers. `GET /api/v1/clips/{id}/thumb` uses `ThumbnailCache.ServeCapped`, so a passthrough original (over the decode budget, animated, SVG, failed generation) past the cap is a 413, not the whole blob; desktop `/thumb/{key}` uses uncapped `Serve`. Inline uses of `/data` (`getImageDataUrl`, rest-glue `GetClipData`) pass `?preview=1`, which pre-measures and then backstops with `previewCapWriter` (judges the declared Content-Length / Content-Range total). Plain `/data` (downloads, `mp`, video playback) stays unrestricted; the client-side check in `serverClipSizeForPreview` only saves a request.

Playback depends on codecs supported by the platform WebView/browser. The media
contract lives in `frontend/js/ui.js` (`getVisibleMediaClips`, card thumbnails,
`getVideoMediaUrl`), `frontend/js/lightbox.js` (mixed-media state and playback),
`frontend/js/app.js` (media loader), `internal/app/app.go`
(`PrepareClipMediaItem`), `internal/app/transfer_handler.go` (`serveMedia`),
`internal/app/clip_stream.go` + `clip_snapshot.go` (server-side clip streaming), and
`internal/app/api_manager.go` (server ranges).

## Image Card Thumbnails

Image cards never load the original through `GetClipData`. They show a backend
thumbnail (`internal/app/thumbnail.go`, `ThumbnailCache`): longest side
`thumbMaxEdge` (512), JPEG, or PNG when the scaled image has any transparency,
EXIF orientation applied (browsers rotate the original, so the thumbnail must
match). `GetClipData` and the full image are for the lightbox, editor and
comparison view only.

- **Passthrough.** Anything a re-encode could make worse is served as the
  original bytes: longest side ≤ 512, or ≤ 256 KB and ≤ 1024 px; GIF with more
  than one frame, APNG, animated WebP; SVG and every type Go does not decode
  (HEIC, TIFF, …); over the decode budget; or a result no smaller than the
  original. The decision is cached as an empty `.orig` marker.
- **Decode budget.** `image.DecodeConfig` runs first and anything over
  `thumbMaxSourcePixels` (64 MP), over `thumbMaxDecodeBytes` (256 MB of decoded
  buffer, estimated from the header's color model by `decodeBytesPerPixel` — a
  16-bit PNG is 8 bytes a pixel; `png.DecodeConfig` reports Gray/Gray16
  without looking at tRNS, yet grayscale+tRNS decodes to NRGBA/NRGBA64 — 4x
  the bytes — so `renderThumbnail` first widens a PNG's model through
  `pngDecodedModel` when a tRNS precedes the first IDAT or the chunks cannot
  be walked that far; any new path budgeting from `DecodeConfig` must do the
  same), or over `thumbMaxSourceBytes` (64 MB, checked
  with `octet_length` before the blob is read) passes through without decoding
  — a small PNG declaring a 30000² canvas never allocates it. Either side over
  `thumbMaxSourceEdge` (65535) also passes through: some costs grow with one
  side, not the area (Go's PNG decoder keeps two full-width rows, so a
  64,000,000×1 PNG fits the area caps but doubles its cost). Resize scratch must
  not grow with source width either: `boxShrink` reads rows in `boxShrinkChunk`
  pieces and keeps only per-destination-column sums — never add a
  `make(..., sourceWidth)` in the resize path. At most
  `thumbGenerateConcurrency` (2) decodes run at once; one flight per clip+hash.
- **Cache.** `{dataDir}/clip_thumbs/{content_hash}-512.{jpg,png,orig}`. Keyed by
  the hash, so an edit is a miss by construction and writers of `clips.data`
  need do nothing beyond the existing rule (set `content_hash` in the same
  statement). `StartCleanupJob` calls `Prune` (throttled to 10 min): entries
  whose hash no clip holds are removed, then least recently used (mtime,
  refreshed on hits older than a day) over `thumbCacheMaxBytes` (256 MB).
  Thumbnails are downscaled copies of library content, so a delete must not
  leave them for a whole prune interval: `deleteTempFilesForClipIDs` (every App
  delete/edit path and the plugin `SetClipsDeletedFunc` callback),
  `DeleteAllTempFiles` (after a restore) and the expiry reaper call
  `ThumbnailCache.DropOrphansSoon`, which runs one forced orphan sweep ~0.5 s
  later (calls coalesce). A new clip-row deleter must reach one of those.
  A generation that read a clip before a delete/edit can finish after that
  sweep, so entries are installed only through `ThumbnailCache.publish`, which
  renames under `pruneMu` after re-checking `hashLive`; a dead hash is discarded
  (`errThumbHashGone`). Never write a cache entry any other way.
- **URLs carry the hash.** `ClipPreview.content_hash` (from the covering
  listing index, so free) and the paged REST listing's `content_hash` feed the
  URL. A request whose hash is current gets `Cache-Control: private,
  max-age=31536000, immutable` and a strong ETag; a stale or missing hash gets
  the current image with `no-cache`. Both carry nosniff and the CSP sandbox
  (an SVG original passes through).
- **Desktop:** `/thumb/{key}/{clipID}/{hash}` on the asset handler
  (`TransferFileHandler.serveThumb`). The key is random per process and handed
  out only by the bound `App.ThumbnailURLBase()` — reaching it already takes
  WebView code that could call `GetClipData`. It is per process rather than per
  clip like `/media/` so a page of cards costs one bridge call, not fifty.
- **Server mode:** `GET /api/v1/clips/{id}/thumb?h={hash}`, viewer role,
  `enforceTagScope` exactly like `/data`; non-image clips are 404. Every REST
  clip shape (single clip, legacy, paged and tag listings) carries
  `content_hash`. In server mode `getImageDataUrl` returns the same-origin
  `/api/v1/clips/{id}/data` URL instead of a FileReader-built data URL, still
  refusing a clip over 64 MB (`SERVER_IMAGE_MAX_INLINE`, matching rest-glue's
  `GetClipData`) with the "download it instead" error. `serverClipSizeForPreview`
  takes the size from the loaded card, else from `GET /api/v1/clips/{id}` (an
  image opened from a Markdown reference has no card), and fails closed — an
  unknown size throws, never counts as 0 (`frontend/server_image_guard_test.go`).
- **Frontend** (`ui.js`): the card `<img>` has `loading="lazy"
  decoding="async"` and starts `opacity-0`, never `hidden` — a `display:none`
  lazy image is never fetched. On error the card falls back to the full image
  once. Video frame capture and that fallback run through the card media
  scheduler (`scheduleCardMedia`): an IntersectionObserver (rootMargin one
  viewport) feeding a pool of `CARD_MEDIA_CONCURRENCY` (4); detached cards are
  skipped and a gallery rebuild (`clearRenderedClips`) drops the queue. A video
  task holds its slot until its frame is captured; one that stalls past
  `VIDEO_CARD_SLOT_TIMEOUT_MS` (15 s) is cancelled — `src` released, card marked
  failed — *before* its slot is freed, so stalled decoders never exceed the pool.
  The scheduler only logs a rejected task: every card media task must settle its
  own card on failure (`showCardMediaError` / `markCardMediaFailed`), or the card
  keeps its spinner and is reused rather than retried. `imageCache`
  (full images for lightbox/compare) is an LRU bounded at 150 MB of data-URL
  characters; use `imageCacheGet/Set/Delete`, never the Map directly.

## Text Editor and Markdown Preview

- **Open size pre-check.** The editor reads through `GetClipText` (desktop binding; server mode's `GET /api/v1/clips/{id}/text`), never `GetClipData`. A non-image clip over the 16 MiB edit cap comes back as `{too_large, size}` with no bytes, decided from `octet_length(data)` before the blob is read. `maxEditableTextBytes` (Go) is a pre-check copy of `TextCodec.MAX_EDITABLE_BYTES`, which stays the authority; `TestMaxEditableTextBytesMatchesTextCodec` keeps them equal, so change both together.
- **No whole-document work per keystroke.** `code-editor-adapter.js` memoizes `getValue()` per document revision and keeps `getLength()`, `getByteLength()` (exact UTF-8) and `getCharacterCount()` (code points) updated from each change's ranges. Use these in change, cursor and dirty-check paths. Do not use `TextEncoder`, `Array.from(value)` or repeated `getValue()` there. `frontend/src/` is bundled into the committed `frontend/dist/text-editor.bundle.js` (`npm --prefix frontend run build:text-editor`), so rebuild and commit it with any `src` change.
- **Drafts.** A draft of an original over 256K chars stores `originalLength` + `originalHash` instead of `originalText`. Drafts over ~2M chars are not written. Recovery accepts either form. Every assignment to `originalValue` (open, close, the post-save rebaseline in `commitSavedBaseline`) must reset `originalHashMemo`, and a save that leaves the editor dirty re-persists the draft against the new baseline at once — otherwise reopening rejects the draft as another revision's and deletes it.
- **Validator worker.** Requests go to the worker one at a time. A newer generation rejects older work as `stale` immediately. A queued request is dropped without being sent; the one already running finishes and its result is discarded. The worker is terminated only by a deadline, and a superseded run that blows its deadline has the live requests behind it replayed on a fresh thread. Do not reintroduce kill-on-supersede. The cost: a newer request — including `format()` and the pre-save `validateCritical` — can wait up to one deadline (1500 ms default) behind a stuck superseded run before it is even sent, so its worst-case latency is about twice the deadline.
- **Preview images.** `markdown-preview.js` loads images through one session-wide scheduler (`scheduleImageLoad`) of `IMAGE_LOAD_CONCURRENCY` (4), never a pool per render: a superseded render cannot cancel a backend read already in flight, so a slot is freed only when that call settles, and a superseded render's queued loads are dropped unrun (`discardStaleImageLoads` after every `generation++`). `frontend/markdown_preview_pool_test.go` (Node harness in `frontend/testdata/`) pins the bound across renders. A reservation that does not fit the 100 MB preview budget waits for in-flight loads to settle and is refused only when none is outstanding. Each validated image is cached as an object URL for the editor session, keyed `local:<clipID>`, `remote:<url>`, or `data:<sha256 of the data URL>` (never the URL itself as the key). The cache is bounded to what is on screen: an entry is kept only while the current render shows it (`renderKeys`), the last completed render showed it (`completedKeys`), or a load of the current render still waits on it (`pendingUses`). Every `useKey` is paired with exactly one `finishUse(key, gen, shown)` (in a `finally`) in every load path: an entry nothing displayed — e.g. refused by the decoded budget in `displayImage` — is revoked as soon as its last waiting load settles, so fetched-but-refused images never sit outside the budget. `beginRender` sweeps, and revokes, every entry neither shown by the outgoing or last completed render nor still loading. `local:` entries are dropped whenever `GetLibraryVersion` has moved since they were cached (a referenced clip edited, deleted or restored over; an unreadable counter drops them too), `remote:` entries on `markdown:image-cache-cleared`, and everything on `open`/`close`. Never replace a successful entry: its URL may be on screen (`loadRemoteImage` reuses a hit and keeps an entry stored meanwhile). Every image still comes through Go validation (`GetMarkdownImage` checks `octet_length(data)` against the 15 MB limit before selecting the blob — `blob_precheck_driver_test.go` pins that no `data` select runs — then the sniffed type, `DecodeConfig` dimensions and decode budget). Never swap this for raw `/media/` URLs. User-triggered reads go through the scheduler too: the "Choose Image" chooser for an ambiguous reference schedules its `loadLocalImage` under the generation of the render that drew it, so a pick cannot exceed `IMAGE_LOAD_CONCURRENCY` and a pick on a superseded render starts no read (`frontend/markdown_chooser_pool_test.go`).
- **Remote image disk cache** (`markdown_image_cache.go`) keeps an in-memory index built by one directory scan at startup. `Put` prunes from the index without rescanning. A hit reads the data file outside the mutex, records its access in the index and as the data file's mtime, and never rewrites or fsyncs metadata. The startup scan folds that mtime back into the LRU order. Caching is best-effort: a failed `Put` leaves no index entry and the loader still returns the validated image (on Windows a replace, or a `Clear`, can fail while a concurrent hit holds the old file open, since Go opens files without `FILE_SHARE_DELETE`; `Clear` then reports the error). `Get` trusts its unlocked read only if `c.index[key]` is still the same entry pointer afterwards (`Put` drops the old entry before renaming files and inserts a new pointer); a mismatch is retried up to `markdownImageCacheGetAttempts`, then a miss — a size check alone would pair a same-length replacement's bytes with the old content type. Every eviction goes through `evictLocked`/`discardKeyLocked`: a delete that fails puts the key in `stale`, its bytes still count against `maxBytes` and in `Stats`, and every `pruneLocked` retries it. Never `os.Remove` cache files directly. `Clear` follows the same rule: it deletes file by file through the `remove` seam, never `os.RemoveAll`, and a key whose file survives stays in `stale` (counted and retried) — never reset the index or stale accounting before knowing which files actually went away.

## Import Folder Wizard

A desktop-only triage flow reached from the nav drawer (`#open-import-btn`). It scans a
user-picked folder, walks the files one at a time showing preview + details + EXIF +
duplicate clips, records an action per file, then executes the reviewed plan.

**The invariant**: nothing touches disk or the library until Apply. This is structural, not
a UI convention — there is no bound method that imports or deletes a single file.
`ImportApply` takes the entire plan in one call, so a half-executed plan is not
representable, and the import-before-trash ordering cannot be broken by a JS exception or a
closed modal.

### Session containment

`internal/app/import_wizard.go` holds one `importSession` per run (root + the set of
relPaths the scan emitted). `resolveSessionPath` gates every path-taking method: membership
in that set first, then `isInsideDir` (reused from `paste_paths.go`), then an `os.Lstat`
regular-file check and a post-scan `EvalSymlinks` containment re-check (closes the TOCTOU
window where a scanned file is swapped for a symlink before Apply).

**These methods are deliberately not exposed over REST.** A route would hand every API-key
holder a remote directory listing, arbitrary-file read, and move-to-trash primitive.
`TestNoRESTRoutesForImportWizard` fails the build if `api_manager.go` ever references them.
Server mode gets throwing stubs in `rest-glue.js` plus the `.desktop-only` class on the
drawer entry.

### Key files

- `internal/app/import_wizard.go` — session, scan, inspect, apply
- `internal/app/trash_{darwin,darwin_nocgo,linux,windows,windows_other,other}.go` —
  `moveToTrash`; macOS uses `NSFileManager trashItemAtURL:` (cgo only), Linux runs
  `GIO_USE_VFS=local gio trash` with a 30 s timeout (recoverable iff `gio` is on PATH;
  failures such as tmpfs mounts are returned, never silently deleted), Windows amd64/arm64
  uses `SHFileOperationW` with `FOF_ALLOWUNDO` and first refuses anything it would delete
  permanently (`recycleBinRefusal`: UNC/`\\?\` paths, non-`DRIVE_FIXED` volumes such as
  mapped network or removable drives, paths over MAX_PATH). A file too large for the
  Recycle Bin is still deleted permanently; that cannot be detected up front and no nuke
  warning is requested, because its modal dialog would block the apply. Other targets
  (including windows/386) and `darwin && !cgo` (cross-built mahpastesd) use `os.Remove` and report
  `trashIsRecoverable() == false`, which drives a UI warning. `MAHPASTES_TRASH_MODE=remove`
  forces permanent delete; the e2e launcher sets it so runs don't fill the trash.
- `internal/imagemeta/` — EXIF extraction from bytes, shared by the wizard and the Lua
  `image.metadata` binding (which previously read only from clip IDs).
- `frontend/js/import-wizard.js` — three panes (setup / review / summary), decision map keyed
  by relPath, `import-wizard` shortcut context.

### What guards what

Deletion is the destructive half, so several checks exist purely to make sure the
file deleted is the file reviewed:

- **Picker approval** — `StartImportSession` refuses any root not passed to
  `ApproveImportRoot`, which is called only by `BeginImportSession` through the
  unexported `core` field (so it is not JS-reachable). Approval is revoked by
  `EndImportSession`. `MAHPASTES_ALLOW_UNPICKED_IMPORT=1` opts out; the e2e launcher
  sets it because Playwright cannot drive a native dialog.
- **`importGeneration`** — captured with the approval under one lock, re-checked before
  the scan installs itself, so a scan finishing after the wizard closed is discarded.
- **`openImportFile`** — `O_NOFOLLOW` on unix; every read goes through the handle, never
  by re-opening the path. `readImportFile` re-stats the handle after reading to catch a
  write that landed mid-read.
- **`importSession.reviewed`** — the `os.FileInfo` *and* content hash shown to the user.
  `ImportApply` refuses (status `changed`) anything that no longer matches. Files never
  inspected have no baseline and are not checked.
- **`trashVerified`** — re-opens, fstats and re-hashes before unlinking. Stat data alone
  misses a same-length in-place rewrite with a preserved mtime, which is exactly what
  timestamp-preserving sync tools produce.

Two races are documented as deliberately accepted in the file header: an
intermediate-directory symlink swap (needs `openat` per component, no Windows
equivalent), and the microsecond gap inside `trashVerified` between the final check and
the unlink (no portable API unlinks an inode).

### Gotchas

- Wizard and watcher imports pass their bytes directly to `newClipUpload`.
  Only the Wails upload path needs base64 decoding. The shared `uploadFile`
  helper leaves plugin events to its callers. `ImportApply` emits
  `clip:created` after tagging, matching `UploadFiles`.
- Repeat-last copies the action always but the tag only when the user typed one — otherwise
  walking from `2024/` into `2025/` silently tags everything `2024`.
- Suggested tags come from one function, `suggestedTagFor(entry)`: the setup pane's base tag
  joined with the file's own subfolder (`trips` + `2024/rome.jpg` → `trips/2024`). Seeding,
  the base-tag field and Repeat all route through it so they cannot drift. Editing the base
  tag re-seeds every decision whose `tagEdited` flag is false and leaves hand-typed tags alone.
- Wizard imports are permanent. `uploadFile` leaves `expires_at` unset, so the wizard
  omits the bottom bar's expiry selector.
- E2E cannot dismiss a native folder picker. `BeginImportSession` (picker) is split from
  `StartImportSession` (scan) so tests drive `window.__testHelpers.openImportWizard(path)`.

## Transfer/Drag-Out System

The transfer system handles copying clips as files to the system clipboard and dragging clips out of the app window into other applications.

### Architecture

Five separate Wails-bound services (`ClipboardService`, `TransferService`, `PluginService`, `ServeService`, `APIService`) exist alongside `App` for organizational clarity.

### Key Files

**Go (root)**:
- `clipboard_service.go` - Clipboard copy service struct
- `clipboard_darwin.go` - macOS clipboard via NSPasteboard (CGo)
- `clipboard_flavors.go` - Multi-flavour clipboard logic (image original + PNG, HTML rich text, HTML→plain text); platform writers are package vars, nil where unsupported
- `open_with_apps.go` - Open With application list (probe file, per-extension cache, script output parsing)
- `clipboard_windows.go` - Windows clipboard via PowerShell
- `clipboard_other.go` - Unsupported platform stub
- `transfer_service.go` - Drag-out preparation and native drag initiation
- `transfer_types.go` - Transfer system type definitions
- `app_transfer_helpers.go` - Bridge between App and TempClipStore
- `temp_clip_store.go` - Leased temp file management for transfers
- `native_drag_darwin.go` - macOS native file drag via CGo
- `native_drag_windows.go` - Windows drag via DataTransfer API
- `native_drag_other.go` - Unsupported platform stub
- `transfer_handler.go` - HTTP handler for drag-out file transfers

**Frontend JS**:
- `transfer.js` - Drag-out transfer state management
- `transfer-strategies.js` - Platform-specific drag data adapters

### How Drag-Out Works

1. Frontend calls `TransferService.PrepareClipForTransfer` to materialize a temp file
2. On `dragstart`, sets `DataTransfer` types via platform strategy adapter AND calls native drag
3. Temp files have 60-min leases, pruned every 10 min
4. Platform-specific: macOS uses CGo/NSPasteboard for clipboard, NSView.dragFile for drag

**Prepared drag cache**: `transfer.js` caches one prepared item per clip (`preparedDragItems`); its `filename` becomes the `DownloadURL` payload. A gallery reload clears it (`clearPreparedDragState`); an in-place card patch does not, so `refreshClipInPlace` calls `invalidatePreparedDragItem(id)` when the filename changes. Both bump an epoch: a `prepareDrag` in flight across it prepares again, and a `lookupPreparedDrag` reports nothing cached — neither writes its stale result. Any new in-place patch that changes a clip's filename or content must invalidate its drag item the same way.

### Platform Support

| Operation | macOS | Windows | Linux |
|-----------|-------|---------|-------|
| Copy as file | NSPasteboard (CGo) | PowerShell SetFileDropList | `text/uri-list` (`x-special/gnome-copied-files` on Cinnamon/MATE/Xfce/Budgie/Pantheon) via golang.design/x/clipboard |
| Copy raw content | golang.design/x/clipboard; JPEG/GIF/TIFF images as one NSPasteboardItem with the original UTI plus PNG (`clipboard_flavors.go`, CGo writer in `clipboard_darwin.go`) | golang.design/x/clipboard (images via PowerShell) | golang.design/x/clipboard |
| Copy as rich text (HTML clips) | NSPasteboardItem: `public.html` + rendered plain text (`ClipboardService.CopyClipAsRichText`) | — | — |
| Open With list | `App.ListOpenWithApps`: NSWorkspace via `osascript -l JavaScript` against an empty probe file, cached per extension (`open_with_apps.go`, `open_darwin.go`) | native chooser (`OpenClipWithDialog`) | file picker |
| Drag out | NSView.dragFile + file-uri-v1 | DataTransfer file-uri-v1 | DataTransfer file-uri-v1 (`text/uri-list`, exported by WebKitGTK) |

## Single Instance and Open Requests

One desktop process per data directory. `main.go` takes the flock (`internal/app/instance_lock.go`) **before** `wails.Run`; a launch that loses it calls `acquireInstanceOrHandOff` (`instance_handoff.go`), which sends its argv to the lock holder over the instance socket and exits 0 without creating a window. It keeps retrying the lock between connection attempts, so a launch while the holder is shutting down (`OnShutdown` closes the socket first) takes the lock once it is freed. Only when nothing accepts (the holder is `mahpastesd`, or it is still starting/hung, after `handoffTimeout`) or the holder refuses the request does it fail with the old lock error (a `MessageBox` on Windows, since the GUI binary has no console). Wails' own `SingleInstanceLock` is deliberately not used: our flock runs first and would pre-empt it, and on Linux Wails starts `OnStartup` before its D-Bus check. The worker self-test never hands off (its exit code is a CI verdict) and the bindings build skips the lock and argv entirely.

- `internal/openrequest`: `Request{Files, URLs, Activate, PasteClipboard}` is the one entry point for "the OS asked us to open something". `FromArgs` classifies argv (flags skipped except `--paste-clipboard` and `--hidden`, which clears `Activate` so a login launch that hands off does not raise the window; `--` honoured, `file://` → path, `mahpastes:` → URL, relative paths resolved against the sender's cwd); `main.go` then removes the app's own flags from `os.Args` (`StripOwnFlags`) because Wails dev/bindings builds reject unknown flags. `link.go` is the `mahpastes://` grammar (`ParseLink`: `show`/`activate`/empty → `LinkShow`, `clip/<id>` → `LinkClip`; anything else unsupported). Links only navigate: never add a link that creates, changes, copies or opens a clip in another app (any web page can fire one); mutating launch actions are flags (`--paste-clipboard`, the Linux desktop action). `ipc.go` is the socket protocol: `<dataDir>/instance.sock` (hashed name in `$XDG_RUNTIME_DIR`/temp when the path exceeds `sockaddr_un`; `SocketPath` first makes the data dir absolute and resolves symlinks, since the flock is per inode and a launch spelling the dir differently must reach the same socket), one JSON line each way, `{"v":1,...}` → `{"ok":true}`, size/item caps, entries re-sanitized server side. `Queue` buffers until the frontend takes it, dedupes pending files, activates at once, and notifies after a 150 ms debounce.
- Sources: launch argv (`launchRequest`), the socket server, and on macOS `mac.Options.OnFileOpen`/`OnUrlOpen` (these fire before `OnStartup` on a cold launch, hence the queue). All go through `App.submitOpenRequest`. New link kinds go in `openrequest.ParseLink` (with tests) and `handleOpenRequests` in `frontend/js/open-requests.js`.
- Delivery is pull-based: Go emits `app:open-request` (no payload); the frontend calls the bound `App.TakeOpenRequests()`, which vets files with `core.ProbeOpenedFiles` (regular, not our temp dir, no paste heuristics, no 32-path cap) plus an open-for-read check and returns `{files, file_sizes, skipped, too_large, links, unsupported_links, paste_clipboard}` (links parsed by `ParseLink`). A file over `maxOpenedFileBytes` (just under SQLite's 1,000,000,000-byte row limit, so it could never be stored) goes to `too_large` and gets its own toast instead of being read. A clip link opens the lightbox (media), the editor (text) or focuses the card (anything else, never `OpenClipWithDefaultApp`); `paste_clipboard` reads `GetClipboardImage`/`GetClipboardText` and goes through the normal paste path. `initOpenRequests()` runs at the end of app.js startup and drains once, so requests queued before the page loaded are not lost, and with several frontends attached (wails dev: native window + browser) each file is imported once. Files go through `uploadFilesFromPaths` in batches of at most 32 files and 256 MB (`openRequestBatches`, sized by `file_sizes`; a bigger file goes alone), because a batch is read whole — base64, both sides of the bridge — before any of it is uploaded. That round trip (`ReadFileFromPath` → JS → `UploadFiles`) still costs roughly ten times a file's size in memory; pasted paths and dropped files share it. On Unix the client refuses a socket owned by another user (the long-path fallback can sit in a shared temp dir).
- OS registration: macOS `build/darwin/Info.plist` (+ `Info.dev.plist` for `wails dev`; both committed Wails templates, `TestInfo*` in `info_plist_test.go` renders and checks them) declares bundle ID `io.github.egeozcan.mahpastes` (must match `FP_BUNDLE_ID` in `scripts/macos/build-file-provider.sh`), a catch-all `CFBundleDocumentTypes` with `LSHandlerRank Alternate`, the `mahpastes` URL scheme and the privacy usage strings. Linux: the desktop entry in `scripts/linux/install.sh` (`Exec=... %U`, short `MimeType` list + `x-scheme-handler/mahpastes`, `Save Clipboard as Clip` action). Windows: nothing is registered by the zip; Send To is a manual shortcut (docs), the installer belongs to the release work.
- Versions: `wails.json` `info.productVersion` feeds Info.plist and the Windows version resource; `internal/buildinfo` (`Version`, `Commit`) is stamped via `-ldflags` from `scripts/version.sh --ldflags` (Makefile, build-file-provider.sh, CI). CI runs `scripts/version.sh --stamp` to write the tag into `wails.json` first; local builds (`make build`, `make install`) use the checked-in value, so bump it in the commit that gets tagged — `TestProductVersionNotBehindLatestTag` fails once it is behind the newest reachable `v*` tag.
- Raising: `Bridge.ShowWindow` (WindowShow, plus WindowUnminimise except on Windows where it would un-maximise). The second process calls `AllowSetForegroundWindow(holderPID)` on Windows first. On Wayland a raise may only produce an attention hint.

## Global Shortcuts (`global_shortcut_service.go`, `internal/globalshortcut`)

Two system-wide actions: **save clipboard** (`capture`, default ⌃⌘V / Ctrl+Alt+Shift+V) and **save and edit** (`capture_edit`, ⌃⌘E / Ctrl+Alt+Shift+E). A press is just another open request: `capture` submits `Request{PasteClipboard}` (no `Activate`: the window stays where it is), `capture_edit` `Request{PasteClipboard, EditClipboard, Activate}` — the same requests `--paste-clipboard` / `--edit-clipboard` make, so the frontend path (`captureClipboard` in `open-requests.js`) is shared with the Linux desktop actions.

- **Storage**: `desktop-prefs.json` key `global_shortcuts` (`{action: combo}`; `""` = removed, missing = default), so never in a backup or over REST. Combos are text, `ctrl+alt+shift+super+<a-z|0-9|f1-f12|space>`; `super` is ⌘/Win/Super. A change is saved only once it registered — on failure the working shortcut stays (`Manager.Set`).
- **Registrars**: macOS uses Carbon `RegisterEventHotKey` in `registrar_darwin.m` (no Accessibility permission, unlike `golang.design/x/hotkey`'s CGEventTap, which is why that library is *not* used on macOS; calls hop to the main thread with `dispatch_sync`, so never register while holding a lock the main thread takes). Letters map through the current ASCII-capable layout (`UCKeyTranslate`), so "z" is the key labelled Z on QWERTZ. Windows and X11 use the library (`registrar_hotkeylib.go`); its X11 `Key0` constant is wrong, so keysyms are computed (`x11Keysym`). Wayland is reported unsupported and the settings point at the flags. Windows repeats `WM_HOTKEY` while held: `Manager.press` debounces (`pressDebounce`).
- **Headless runs get `NoopRegistrar`**: e2e starts several instances at once and must not grab keys system-wide. e2e therefore cannot press a shortcut; it drives `__testHelpers.handleOpenRequests({paste_clipboard, edit_clipboard})` and the settings UI, and Go tests cover press → request.
- **Recording**: a registered combination reaches the app as a hot key, never as a keydown, so the settings call `PauseForRecording(true)` while a badge records (auto-resumes after a minute) and `SetGlobalShortcut` resumes first.
- **Background capture**: `capture` may run with the window hidden. `revealWindowForBackgroundInput` (called by `showPathPasteDialog` / `showConflictDialog`) asks `App.ShowWindow` to bring the window up when a dialog needs an answer, and the result goes to `GlobalShortcutService.ReportBackgroundCapture` → `clipboard:captured` → `ClassifyBackgroundEvent`, i.e. a system notification when those are on and the window is unfocused. `upload()` resolves to `{created, already, overwritten, cancelled, error}` (`App.UploadFiles` returns the new ids) so `capture_edit` can open the clip it made, or the identical one already in the library.

## App Lifetime (`desktop_lifecycle.go`)

The rule: the app must never become impossible to quit. Wails v2 routes the close button (unless `HideWindowOnClose`), Cmd+Q, the Dock's Quit and every `runtime.Quit` through `OnBeforeClose`.

- `OnBeforeClose` = `App.beforeClose`: prompts only when the frontend reported unsaved editor changes (`App.SetUnsavedChanges`, sent by `reportUnsavedEditorChanges` in editor.js / text-clip-editor.js, only on change; `OnDomReady` resets it). Only an answer cancels (**Keep Editing**, or dismissing the dialog); a dialog error quits (fail open), a signal quit skips the prompt (`forceQuit`), and a quit while the prompt is up is dropped (`prompting` CAS) instead of stacking dialogs. `forceQuit` is re-read after the dialog returns and in the CAS-failure branch: a signal's Quit while the prompt is up only ends the NSAlert's modal loop (`[NSApp stop:]; [NSApp abortModal]`), which reads as a dismissal, so the call that asked must itself return false or nothing quits until the grace timer's `os.Exit(1)`. The dialog is `Bridge.ConfirmDialog` (macOS needs explicit Buttons; Linux/Windows return "Yes"/"No"). Never make `OnBeforeClose` hide the window instead of quitting: Cmd+Q would then never quit.
- Keep running when closed: Wails' static `HideWindowOnClose`, read once at startup from `<dataDir>/desktop-prefs.json` (`internal/desktopprefs`; the DB is not open before `wails.Run`). Default on for macOS (Dock click re-shows), opt-in elsewhere, where only a second launch over the instance socket can show the window again, so `main.go` forces it off when the socket server failed. A changed setting applies on next start (`keep_running_active` vs `keep_running_when_closed`).
- Quit: the in-page routes are the `quit-app` shortcut (Cmd/Ctrl+Q, `firesInInputs: true`, so it works in the editor) and the drawer's **Quit mahpastes**, both calling `App.QuitApp` → `Bridge.Quit` (goroutine; it re-enters `OnBeforeClose`). On macOS the menu bar (`app_menu.go`, Wails' App role) also has a native **Quit mahpastes** on Cmd+Q, which like the Dock's Quit goes through Wails straight to `OnBeforeClose`. Which of the two Cmd+Q routes fires while the page has focus is untested; both end in `OnBeforeClose`. Windows and Linux have no menu (`Menu` is nil there).
- Signals: Wails v2.12 has its own SIGINT/SIGTERM handler (`internal/signal` → `frontend.Quit` → `OnBeforeClose`), which would stop at the unsaved-work prompt and has no deadline; both handlers fire on every signal, in either order. `OnStartup` does `signal.Notify(SIGINT, SIGTERM)` → `quitOnSignal`: first signal → `signalQuit` (forceQuit + `Bridge.Quit`, so `OnShutdown` runs), then `os.Exit(1)` after `signalQuitGrace` (10 s, counted from the signal; the quit runs on its own goroutine so it cannot hold the deadline off) or a second signal.
- Launch at login: `internal/autostart` (pure Go). Linux/BSD: XDG `~/.config/autostart/mahpastes.desktop` (`Hidden=true`/`X-GNOME-Autostart-enabled=false` read as switched off). Windows: HKCU `...\CurrentVersion\Run` value `mahpastes` (+ `Explorer\StartupApproved\Run` for "disabled in Task Manager", cleared on write). macOS: `~/Library/LaunchAgents/io.github.egeozcan.mahpastes.login.plist` (RunAtLoad, Aqua, no KeepAlive, `AssociatedBundleIdentifiers`; never `launchctl load`ed, it takes effect at next login). `Set` refuses relative, temp-dir (`os.TempDir()`, `/tmp`, `/var/tmp`; `isWithin` resolves the deepest existing ancestor, so a missing leaf gets the same answer) and AppTranslocation executables, and on macOS one on a read-only volume under `/Volumes` (a disk image — writable external disks are accepted); the LaunchAgent backend refuses a path XML 1.0 cannot carry rather than letting `xml.EscapeText` rewrite it; on Linux `$APPIMAGE` is preferred. Stale entries (other copy, missing target, switched off by the system) are reported in Settings (and logged at startup by `logLoginEntryProblems`), never silently rewritten. The XDG entry sets no `NoDisplay` (GNOME's startup-apps list would hide it). macOS 13+ Login Items switch-offs live in the background-items database, not the plist, so they are not visible to `Get`. Uninstall paths (install.sh, Makefile) remove the entry.
- Hidden start: the entry passes `--hidden` (`openrequest.StartHiddenFlag`, stripped before `wails.Run`). Linux/Windows use `StartHidden` (only with a working instance socket); macOS hides the app after DOM ready (`Bridge.HideApp`, once) because a window never shown does not come back on a Dock click. That hide goes through `Queue.HideUnlessAsked`: it is skipped once any request with `Activate` has been submitted (a relaunch or file/URL open that arrived before the page loaded was acknowledged), and it is serialised with the activate callback so a show is never followed by the hide. AppKit also delivers the process's own file arguments through `OnFileOpen`; `launchFileEcho` (`open_request.go`) submits those without `Activate` when the launch itself was `--hidden`, so `--hidden a.txt b.txt` stays hidden.

## Common Tasks

### Adding a new feature

1. Run e2e tests to verify baseline
2. Add Go backend method if needed
3. Update `frontend/wailsjs/` bindings (run `wails generate module`)
4. Add UI in appropriate JS file
5. Add CSS if needed (prefer Tailwind utilities)
6. Add e2e tests for the feature
7. Run all tests and fix any failures, regardless of what caused them
