package app

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"go-clipboard/internal/bridgeiface"
	"go-clipboard/internal/cliptype"
	"go-clipboard/plugin"

	_ "golang.org/x/image/webp"
)

const maxMetadataPairs = 50

// ClipboardCopier is the clipboard surface used by REST clipboard handlers.
// The desktop ClipboardService satisfies this interface; headless servers leave
// it unset and those handlers return 501.
type ClipboardCopier interface {
	CopyFileToClipboard(id int64) error
	BulkCopyFilesToClipboard(ids []int64) error
	CopyClipContents(id int64) error
}

// App struct holds the application state
type App struct {
	ctx              context.Context
	bridge           bridgeiface.Bridge
	db               *sql.DB
	tempDir          string
	tempStore        *TempClipStore
	thumbCache       *ThumbnailCache
	transferHandler  *TransferFileHandler
	mu               sync.Mutex
	watcherManager   *WatcherManager
	serveManager     *ServeManager
	apiManager       *APIManager
	pluginManager    *plugin.Manager
	clipboardService ClipboardCopier
	shareManager     *ShareManager
	markdownCache    *markdownImageCache
	markdownLoader   *markdownRemoteImageLoader

	// importSession scopes the folder-import wizard's path-taking methods to
	// one user-picked folder. Guarded by importMu rather than mu because
	// ImportApply holds it across a long run of file I/O and must not block
	// unrelated clip operations. See import_wizard.go.
	importMu      sync.Mutex
	importSession *importSession
	// importApprovedRoot is the folder the user last chose in the native
	// picker. See ApproveImportRoot in import_wizard.go.
	importApprovedRoot string
	// importGeneration is bumped whenever a session is torn down, so a scan
	// that finishes afterwards can tell it is stale.
	importGeneration uint64

	// pluginsReady reports that Bootstrap has finished attempting to load
	// plugins. Until then an empty action set is ambiguous — it could mean
	// "no plugins installed" or "not loaded yet" — and the frontend has no way
	// to tell the two apart without polling. Set regardless of whether plugin
	// init succeeded, since a failed init is also a final answer.
	pluginsReady atomic.Bool

	// pluginLibraryWrites counts plugin event dispatches during which the
	// library changed (emitPluginEvent, GetPluginLibraryWrites).
	pluginLibraryWrites atomic.Int64

	// shareHookWG tracks the async share-publication goroutines spawned by
	// the tagging paths so callers (tests, shutdown) can wait for a tag
	// operation's fan-out to finish. shareHookMu guards shareHookClosed and
	// serializes the counter's Add against Shutdown's gate close, so a hook
	// can never be registered after the shutdown wait has started observing
	// zero — which is both a lost publication and invalid WaitGroup use.
	//
	// Invariant: every production Add goes through tryAddShareHook or
	// adoptShareHookAdmission. The second form skips the suspend check and is
	// only legal while the caller already holds an admission of its own — see
	// its comment for why that precondition makes the Add safe. A bare Add is
	// only legal where no concurrent from-zero Wait can exist, i.e. the
	// sequential tests that stage a hook before calling the waiter.
	//
	// The gate has two independent states. shareHookClosed is Shutdown's
	// one-way close: once set, no hook is ever admitted again. shareHookSuspends
	// is the reopenable form RestoreBackup uses; it counts nested suspensions
	// and never touches shareHookClosed, so resuming after a restore cannot
	// revive hooks on an app that is quitting.
	shareHookWG       sync.WaitGroup
	shareHookMu       sync.Mutex
	shareHookClosed   bool
	shareHookSuspends int

	// backupRestoreMu is the restore-exclusion lock. RestoreBackup is the only
	// writer; CreateBackup and the share-relevant tag mutations are readers, so
	// they run freely alongside each other and only ever stall for a restore.
	//
	// The write side serializes RestoreBackup against itself. A restore is a
	// sequence of global swaps — stop the share manager, null the pointer,
	// replace every row, install an identity file, rebuild — and two of them
	// interleaved corrupt each other: B walks past the teardown while A holds
	// shareManager nil, A's deferred rebuild installs manager A, then B replaces
	// the database and the identity underneath it and installs manager B without
	// ever stopping A. Manager A is then live against B's database with A's keys.
	//
	// CreateBackup reads two stores that have to agree — the database, and
	// share_identity.key beside it — and a restore landing between those reads
	// pairs database A's active publications with identity B. Nothing about that
	// ZIP looks wrong; it only fails much later, when a takeover restore installs
	// identity B under share strings that name A's peer id and every existing
	// share for that publication goes dead with no way back. Excluding restores
	// is all it needs, so it reads: two concurrent backups export into separate
	// temp dirs and cannot disturb each other, and making them writers would
	// mean every tag mutation below stalls for the length of a full SQL export.
	//
	// AddTagToClip and BulkAddTag read for the whole of their operation — from
	// tx.Begin through the decision to spawn the publication hook — so a tag
	// mutation either finishes entirely before a restore starts or begins
	// entirely after it ends. Without that, the REST API stays open across a
	// restore and a tag mutation can serialize at the SQLite level yet commit
	// just after the restore's own commit, writing clip_tags rows for a clip id
	// that now names an unrelated restored clip. Worse, if it lands in the
	// window where hooks are still suspended, its publication is suppressed and
	// nothing re-scans tag associations, so followers never see that clip at
	// all. Held across the commit and the hook decision, not just the tx,
	// because that whole span has to see one coherent database.
	//
	// The read side is deliberately released before the plugin event: Lua
	// handlers run synchronously and tags.add_to_clip re-enters AddTagToClip,
	// which under Go's RWMutex is a recursive RLock — a deadlock the instant a
	// restore's Lock() is queued between the two acquisitions.
	//
	// The desktop dialogs and the REST endpoints can both reach these
	// operations, so concurrent calls are reachable in production, not just in
	// tests. No reader calls the writer and the writer calls no reader, so the
	// lock cannot self-deadlock; see the audit in RestoreBackup.
	backupRestoreMu sync.RWMutex

	// restoreEpoch counts restores, bumped by RestoreBackup under the write
	// side of backupRestoreMu and read under the read side. An upload that
	// tags the clip it just inserted reads it before the insert and hands it
	// to addTagToNewClip: a restore in between deleted that clip, and its id —
	// and the tag id — may now name restored rows.
	restoreEpoch uint64

	// projectionMount holds the file manager mount roots (see
	// SetProjectionMount).
	projectionMount atomic.Pointer[[]string]

	// galleryLoads holds each desktop gallery's current load
	// (beginNumberedGalleryLoad, beginGalleryLoad). A newer load of the same
	// gallery cancels it, so a superseded content search stops scanning
	// instead of running to the end.
	galleryLoadMu   sync.Mutex
	galleryLoads    map[string]*galleryLoad // by page session; "" for unnumbered calls
	galleryLoadTick uint64

	// searchIndex speeds up content search and keeps itself up to date in the
	// background (search_index.go). Nil until Bootstrap; search then scans.
	searchIndex *searchIndex
}

// PluginsReady reports whether plugin loading has finished (successfully or
// not). An empty UI action set is only meaningful once this is true.
func (a *App) PluginsReady() bool { return a.pluginsReady.Load() }

// NewApp creates a new App instance
func NewApp() *App {
	return &App{bridge: bridgeiface.NoOp{}}
}

func (a *App) SetBridge(b bridgeiface.Bridge) {
	if b == nil {
		a.bridge = bridgeiface.NoOp{}
		return
	}
	a.bridge = b
}

// SetClipboardService wires the desktop clipboard implementation into the core.
func (a *App) SetClipboardService(s ClipboardCopier) { a.clipboardService = s }

// SetDB wires an already-open database into the app. Bootstrap normally does
// this; focused tests use it to exercise services without starting managers.
func (a *App) SetDB(db *sql.DB) { a.db = db }

// SetTransferHandler wires the desktop transfer HTTP handler into the core.
func (a *App) SetTransferHandler(h *TransferFileHandler) { a.transferHandler = h }

func (a *App) DB() *sql.DB                     { return a.db }
func (a *App) PluginManager() *plugin.Manager  { return a.pluginManager }
func (a *App) ShareManager() *ShareManager     { return a.shareManager }
func (a *App) ServeManager() *ServeManager     { return a.serveManager }
func (a *App) WatcherManager() *WatcherManager { return a.watcherManager }
func (a *App) APIManager() *APIManager         { return a.apiManager }
func (a *App) TempStore() *TempClipStore       { return a.tempStore }
func (a *App) TempDir() string                 { return a.tempDir }
func (a *App) ThumbCache() *ThumbnailCache     { return a.thumbCache }

func (a *App) PrepareClipTransferItem(id int64, source string) (*PreparedTransferItem, error) {
	return a.prepareClipTransferItem(id, source)
}

// PrepareClipMediaItem returns a short-lived, range-capable URL for playing a
// video clip in the gallery and lightbox.
//
// It is backed by a leased temp file rather than by the clip row. Serving
// ranges straight out of SQLite looks cheaper — no copy on disk — but SQLite
// cannot seek into a blob: every SUBSTR(data, ...) walks the whole overflow
// page chain from byte zero, costing ~0.17ms per MB of clip no matter how few
// bytes are asked for. Streaming a file that way is quadratic in its size (a
// 100MB clip took 1.7s to read through, a 500MB clip ~42s), and every seek pays
// it again. One materialization is O(n); after that http.ServeContent seeks the
// file for free. The frontend caches the URL for the lease window, so a clip is
// copied at most once per session.
func (a *App) PrepareClipMediaItem(id int64) (*PreparedTransferItem, error) {
	if id <= 0 {
		return nil, fmt.Errorf("invalid clip ID: %d", id)
	}
	if a.db == nil || a.transferHandler == nil {
		return nil, fmt.Errorf("media streaming is not initialized")
	}
	metadata, err := loadClipStreamMetadata(a.db, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrClipNotFound
		}
		return nil, fmt.Errorf("load clip %d: %w", id, err)
	}
	if !strings.HasPrefix(metadata.contentType, "video/") {
		return nil, fmt.Errorf("clip %d is not a video", id)
	}

	// Reuse a temp file that is still under lease instead of recopying the clip.
	prepared, err := a.lookupPreparedClipTransferItem(id, mediaPreviewChannel)
	if err != nil || prepared == nil {
		prepared, err = a.prepareClipTransferItem(id, mediaPreviewChannel)
		if err != nil {
			return nil, err
		}
	}

	token, err := generateTransferToken()
	if err != nil {
		return nil, fmt.Errorf("generate media token: %w", err)
	}
	name := filepath.Base(prepared.AbsPath)
	a.transferHandler.RegisterMediaToken(token, prepared.AbsPath, name, metadata.contentType, prepared.LeaseExpiresAt)
	return &PreparedTransferItem{
		ClipID:         id,
		AbsPath:        prepared.AbsPath,
		TransferURL:    "/media/" + token + "/" + url.PathEscape(name),
		Filename:       metadata.filename.String,
		ContentType:    metadata.contentType,
		LeaseExpiresAt: prepared.LeaseExpiresAt,
	}, nil
}

// ThumbnailURLBase returns the prefix of desktop gallery thumbnail URLs,
// "/thumb/{key}/"; a card's URL is that plus "{clipID}/{contentHash}". See
// TransferFileHandler.ThumbnailURLBase and thumbnail.go.
func (a *App) ThumbnailURLBase() (string, error) {
	if a.transferHandler == nil || a.thumbCache == nil {
		return "", fmt.Errorf("thumbnails are not initialized")
	}
	return a.transferHandler.ThumbnailURLBase()
}

func (a *App) LookupPreparedClipTransferItem(id int64, source string) (*PreparedTransferItem, error) {
	return a.lookupPreparedClipTransferItem(id, source)
}

func (a *App) InitTempStore(dataDir string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.tempDir = filepath.Join(dataDir, "clip_temp_files")
	if err := os.MkdirAll(a.tempDir, 0755); err != nil {
		return fmt.Errorf("create temp dir %q: %w", a.tempDir, err)
	}
	a.tempStore = NewTempClipStore(a.db, a.tempDir, defaultTempLeaseTTL, defaultTempPruneInterval)
	log.Printf("Temporary files will be stored in %s\n", a.tempDir)
	return nil
}

// computeContentHash returns the hex-encoded SHA-256 hash of data.
func computeContentHash(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

// computeContentHashReader is computeContentHash over a stream, for callers
// that must not hold the whole file in memory. It produces byte-identical
// output, so hashes from the two are directly comparable against the
// clips.content_hash column.
func computeContentHashReader(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// isSQLiteNoSuchTable returns true when err is the SQLite "no such table"
// error. Used to make DeleteTag tolerant of minimal test schemas that omit
// optional tables (watched_folders, settings, follows).
func isSQLiteNoSuchTable(err error) bool {
	return err != nil && strings.Contains(err.Error(), "no such table")
}

// emitEvent sends a frontend event. The bridge is nil-safe, so this is a
// no-op during tests that don't run the Wails lifecycle.
func (a *App) emitEvent(event string, data ...interface{}) {
	if a.bridge == nil {
		return
	}
	a.bridge.Emit(event, data...)
}

// emitPluginEvent dispatches a plugin event, guarded for nil pluginManager.
// Every plugin event the App emits goes through here, because handlers run
// synchronously inside EmitEvent (unless the sandbox is parked in a host
// call) and can write anywhere in the library: a clip:archived handler that
// archives a different clip has done so before the App call returns. The
// library change counter is read on both sides of the dispatch, and a move
// bumps pluginLibraryWrites (GetPluginLibraryWrites), which the gallery checks
// before patching a card in place instead of reloading. A concurrent writer
// landing during the dispatch bumps it too; that only costs a reload.
func (a *App) emitPluginEvent(name string, data interface{}) {
	if a.pluginManager == nil {
		return
	}
	before, berr := a.libraryVersionForPluginDispatch()
	a.pluginManager.EmitEvent(name, data)
	after, aerr := a.libraryVersionForPluginDispatch()
	if berr != nil || aerr != nil || before != after {
		a.pluginLibraryWrites.Add(1)
	}
}

func (a *App) libraryVersionForPluginDispatch() (int64, error) {
	if a.db == nil {
		return 0, fmt.Errorf("no database")
	}
	return a.GetLibraryVersion()
}

// GetPluginLibraryWrites returns how many plugin event dispatches have changed
// the library since the app started (see emitPluginEvent). The gallery reads
// it with each load and again before an in-place patch: a move means a plugin
// handler changed something the patch knows nothing about, so it reloads.
func (a *App) GetPluginLibraryWrites() (int64, error) {
	return a.pluginLibraryWrites.Load(), nil
}

// emitWatchError sends an error event to the frontend
func (a *App) emitWatchError(filePath string, errMsg string) {
	if a.bridge == nil {
		return
	}
	a.bridge.Emit("watch:error", map[string]string{
		"file":  filepath.Base(filePath),
		"error": errMsg,
	})
}

// emitWatchStatus tells the frontend that watch folders started or stopped
// being watched (changes), or that the watcher itself reported an error.
func (a *App) emitWatchStatus(changes []watchFolderChange, watcherError string) {
	if a.bridge == nil {
		return
	}
	if changes == nil {
		changes = []watchFolderChange{}
	}
	a.bridge.Emit("watch:status", map[string]interface{}{
		"changes": changes,
		"error":   watcherError,
	})
}

// emitWatchImport sends an import event to the frontend with full clip data
func (a *App) emitWatchImport(clip ClipPreview) {
	if a.bridge == nil {
		return
	}
	a.bridge.Emit("watch:import", clip)
}

// clipPreviewExpr selects a card's 500-byte preview for text-like clips only.
// SUBSTR on a blob loads the whole value, so running it unconditionally read
// every image and video on a page in full just to throw the result away.
// The type test must match the one that keeps Preview in Go.
func clipPreviewExpr(prefix string) string {
	return fmt.Sprintf("CASE WHEN substr(%[1]scontent_type, 1, 5) = 'text/' OR %[1]scontent_type = 'application/json' THEN SUBSTR(%[1]sdata, 1, 500) END", prefix)
}

// GetClipPreview returns one clip as a gallery listing row (DuplicateCount is
// not computed). After a single-clip change the gallery re-reads the clip
// through it and patches the card from the stored row, not from what the
// frontend asked for: the backend stamps expiry on its own clock, RenameClip
// can change the content type, and a plugin handler can retag or rename the
// clip from inside the call.
func (a *App) GetClipPreview(id int64) (*ClipPreview, error) {
	return a.getClipPreview(id)
}

// getClipPreview fetches a single clip's preview data (private helper, not exported to frontend)
func (a *App) getClipPreview(id int64) (*ClipPreview, error) {
	var clip ClipPreview
	var filename sql.NullString
	var expiresAt sql.NullTime
	var previewData []byte
	var isArchivedInt int

	err := a.db.QueryRow(`
		SELECT id, content_type, filename, created_at, expires_at, `+clipPreviewExpr("")+`, is_archived, LENGTH(data), COALESCE(content_hash, '')
		FROM clips WHERE id = ?`, id).Scan(
		&clip.ID, &clip.ContentType, &filename, &clip.CreatedAt, &expiresAt, &previewData, &isArchivedInt, &clip.Size, &clip.ContentHash)
	if err != nil {
		return nil, err
	}

	clip.Filename = filename.String
	clip.IsArchived = isArchivedInt == 1
	if expiresAt.Valid {
		clip.ExpiresAt = &expiresAt.Time
	}
	if strings.HasPrefix(clip.ContentType, "text/") || clip.ContentType == "application/json" {
		clip.Preview = string(previewData)
	}

	clip.Tags, _ = a.GetClipTags(id)
	if clip.Tags == nil {
		clip.Tags = []Tag{}
	}
	return &clip, nil
}

// RefreshWatches reloads the watcher configuration
func (a *App) RefreshWatches() error {
	if a.watcherManager != nil {
		return a.watcherManager.refreshWatches()
	}
	return nil
}

type BootstrapOptions struct {
	DB                 *sql.DB
	DataDir            string
	Bridge             bridgeiface.Bridge
	InitClipboard      bool
	PermissionCallback func(pluginName, permType, requestedPath string) string
	// FSConfinementRoot, when set, confines all plugin filesystem access under
	// this directory regardless of what the shared plugin_permissions table
	// grants. The headless server sets it to DataDir; the desktop build leaves
	// it empty (user may approve arbitrary directories).
	FSConfinementRoot string
}

// Bootstrap initializes the shared runtime managers around an already-open DB.
func (a *App) Bootstrap(ctx context.Context, opts BootstrapOptions) error {
	if opts.DB == nil || opts.PermissionCallback == nil {
		return fmt.Errorf("Bootstrap: DB and PermissionCallback are required")
	}
	a.ctx = ctx
	a.SetBridge(opts.Bridge)
	a.db = opts.DB

	if err := a.InitMarkdownImages(opts.DataDir); err != nil {
		log.Printf("Warning: Failed to initialize Markdown images: %v", err)
	}

	if err := a.InitTempStore(opts.DataDir); err != nil {
		log.Printf("Warning: Failed to initialize temp store: %v", err)
	} else if err := a.tempStore.Prune(true); err != nil {
		log.Printf("Warning: Failed to prune temp clip files on startup: %v", err)
	}

	if tc, err := NewThumbnailCache(a.db, a.tempStore, filepath.Join(opts.DataDir, "clip_thumbs")); err != nil {
		log.Printf("Warning: Failed to initialize thumbnail cache: %v", err)
	} else {
		a.thumbCache = tc
	}

	startCleanupJobWithSync(ctx, a.db, a.tempStore, a.thumbCache,
		func() func() {
			a.backupRestoreMu.RLock()
			return a.backupRestoreMu.RUnlock
		},
		func(refs []SyncClipRef) {
			a.spawnSyncHook(func(s *SyncManager) { s.OnClipsDeleted(refs) })
		},
	)

	a.searchIndex = newSearchIndex(a.db)
	a.searchIndex.start(ctx)

	if opts.InitClipboard {
		if err := initPlatformClipboard(); err != nil {
			log.Printf("Warning: Failed to initialize clipboard: %v", err)
		}
	}

	wm, err := NewWatcherManager(a)
	if err != nil {
		log.Printf("Warning: Failed to initialize watcher manager: %v", err)
	} else {
		a.watcherManager = wm
		if err := wm.Start(); err != nil {
			log.Printf("Warning: Failed to start watcher: %v", err)
		}
	}

	a.serveManager = NewServeManager(a)

	sm, smErr := NewShareManager(ctx, a.db, opts.DataDir)
	if smErr != nil {
		log.Printf("Warning: Failed to initialize share manager: %v", smErr)
	} else {
		a.shareManager = sm
		sm.SetEventFn(a.bridge.Emit)
		if sm.Sync() != nil {
			sm.Sync().SetCallbacks(a.makeSyncCallbacks())
		}
		if err := sm.ResumeAll(); err != nil {
			log.Printf("Warning: ShareManager ResumeAll: %v", err)
		}
		sm.StartSweepers()
	}

	a.apiManager = NewAPIManager(a, opts.DataDir)

	pluginsDir := filepath.Join(opts.DataDir, "plugins")
	pm, err := plugin.NewManager(ctx, a.bridge, a.db, pluginsDir)
	if err != nil {
		log.Printf("Warning: Failed to initialize plugin manager: %v", err)
	} else {
		a.pluginManager = pm
		a.wirePluginHostFuncs(pm)
		pm.SetPermissionCallback(opts.PermissionCallback)
		pm.SetFSConfinementRoot(opts.FSConfinementRoot)

		if err := pm.LoadPlugins(); err != nil {
			log.Printf("Warning: Failed to load plugins: %v", err)
		}
		// Plugin loading happens late in Bootstrap and can outlast the frontend's
		// initial action fetch on a cold launch. Notify the UI when the complete,
		// atomic action set is actually ready.
		a.bridge.Emit("plugin:ready", nil)

		pm.EmitEvent("app:startup", nil)

		uc := plugin.NewUpdateChecker(a.ctx, a.bridge, a.db, pm)
		pm.SetUpdateChecker(uc)
		interval := a.getUpdateCheckInterval()
		if interval != "disabled" {
			uc.Start(ParseUpdateInterval(interval))
		}
	}
	// Set on both paths: if the plugin manager failed to initialise, an empty
	// action set is still the final answer, and the frontend should stop
	// waiting for plugins that are never going to arrive.
	a.pluginsReady.Store(true)
	return nil
}

// wirePluginHostFuncs points the plugin Lua APIs that mutate app state at the
// App methods that own those mutations, so a plugin gets the same side effects
// as the UI. Must run before plugins load: each plugin's API tables capture the
// functions at load time.
func (a *App) wirePluginHostFuncs(pm *plugin.Manager) {
	pm.SetMetadataFuncs(a.GetClipMetadata, a.UpdateClipMetadata)
	pm.SetTagCreateFunc(func(name string) (*plugin.TagCreateResult, error) {
		tag, err := a.CreateTag(name)
		if err != nil {
			return nil, err
		}
		return &plugin.TagCreateResult{
			ID:    tag.ID,
			Name:  tag.Name,
			Color: tag.Color,
		}, nil
	})
	pm.SetTagMutationFuncs(a.addTagToClipFromPlugin, a.RemoveTagFromClip, a.deleteTagFromPlugin)
	pm.SetTagUpdateFunc(a.updateTagFromPlugin)
	pm.SetClipsDeletedFunc(a.dropTempFilesOfPluginDeletedClips)
	pm.SetClipsSyncFuncs(
		func(ids []int64) (func(bool), error) {
			if !a.backupRestoreMu.TryRLock() {
				return nil, errRestoreInProgress
			}
			refs := a.captureSyncClipRefsLocked(ids)
			return func(deleted bool) {
				if deleted && len(refs) > 0 {
					a.spawnSyncHook(func(s *SyncManager) { s.OnClipsDeleted(refs) })
				}
				a.backupRestoreMu.RUnlock()
			}, nil
		},
		func(ids []int64) {
			idsCopy := append([]int64(nil), ids...)
			a.spawnSyncHook(func(s *SyncManager) { s.OnClipArchiveChanged(idsCopy) })
		},
	)
}

func (a *App) deleteTagFromPlugin(tagID int64) error {
	if !a.backupRestoreMu.TryRLock() {
		return errRestoreInProgress
	}
	a.backupRestoreMu.RUnlock()
	return a.DeleteTag(tagID)
}

func (a *App) updateTagFromPlugin(id int64, name, color string) error {
	if !a.backupRestoreMu.TryRLock() {
		return errRestoreInProgress
	}
	a.backupRestoreMu.RUnlock()
	return a.UpdateTag(id, name, color)
}

// errRestoreInProgress is what a plugin's tags.add_to_clip returns while a
// backup restore holds, or is waiting for, backupRestoreMu.
var errRestoreInProgress = errors.New("a backup restore is in progress; try again once it finishes")

// addTagToClipFromPlugin is AddTagToClip for the plugin tags API. It refuses
// rather than waits while a restore holds backupRestoreMu, because Lua can run
// on the restore's own goroutine: RestoreBackup reloads plugins under the write
// lock, loading runs each plugin's top-level code, and AddTagToClip's read
// acquisition would then wait on the very restore that is loading it — hanging
// the restore and every tag mutation queued behind it. A handler on any other
// goroutine loses nothing by being refused either: mid-restore its clip id may
// already name a different clip.
//
// The probe is released before AddTagToClip takes its own read lock; holding
// it across would be the recursive RLock AddTagToClip's comment rules out. A
// restore that queues in between only makes that acquisition wait, which is
// safe off the restore goroutine — and the restore goroutine cannot be here,
// because it takes the write lock before it runs any plugin code.
//
// It also yields to where the clip already is. Plugins tag new clips from
// on_clip_created, which the upload paths emit only after filing the clip into
// the folder the user dropped it in, so a plain AddTagToClip of top-level
// "screenshot" (auto-tagger) would strip the clip's "screenshot/2024" folder
// tag and drop it at the root. A clip already at the requested tag or beneath
// it satisfies "this clip is a screenshot" by hierarchy, so that call succeeds
// and changes nothing. Every other same-tree add — a sibling, or deeper than
// the clip sits now — keeps AddTagToClip's replace semantics, so a plugin can
// still move a clip within a tree. The UI's AddTagToClip does not yield: a
// user filing a clip at a tree's root means to move it there.
func (a *App) addTagToClipFromPlugin(clipID, tagID int64) error {
	if !a.backupRestoreMu.TryRLock() {
		return errRestoreInProgress
	}
	a.backupRestoreMu.RUnlock()
	return a.addTagToClip(clipID, tagID, true, nil)
}

// Shutdown is called when the app is closing
func (a *App) Shutdown(ctx context.Context) {
	if a.markdownLoader != nil {
		a.markdownLoader.CancelAll()
	}

	// Shutdown plugins first
	if a.pluginManager != nil {
		a.pluginManager.Shutdown()
	}

	// Stop API server
	if a.apiManager != nil {
		a.apiManager.Stop()
	}

	// Stop all serving
	if a.serveManager != nil {
		a.serveManager.StopAll()
	}

	// Stop watcher
	if a.watcherManager != nil {
		a.watcherManager.Stop()
	}

	// Share-publication hooks fired by AddTagToClip/BulkAddTag run in their
	// own goroutines. Give them a bounded window to finish before the share
	// manager and the DB go away: nothing re-scans tag associations on the
	// next startup, so an emission skipped here never happens at all.
	//
	// The gate has to close before the wait. Waiting without it is a race in
	// both directions: a tag operation that commits while Wait sees zero would
	// run its hook against a stopping manager and a closing DB, and its
	// registration would be a from-zero Add concurrent with a Wait, which
	// WaitGroup does not allow.
	a.closeShareHooks()
	if !a.waitForShareHooks(shareHookShutdownTimeout) {
		log.Printf("share: timed out after %s waiting for in-flight publication hooks; some newly tagged clips may not have reached followers", shareHookShutdownTimeout)
	}

	// Stop share manager
	if a.shareManager != nil {
		a.shareManager.Stop()
	}

	a.searchIndex.stop()

	if a.db != nil {
		a.db.Close()
	}
	// Clean up temp files
	a.DeleteAllTempFiles()
}

// shareHookShutdownTimeout bounds how long Shutdown blocks on in-flight
// share-publication hooks. Long enough for a normal emission to land, short
// enough that a stuck one still lets the app quit.
const shareHookShutdownTimeout = 5 * time.Second

// tryAddShareHook registers one about-to-be-spawned share-publication
// goroutine and reports whether the caller may spawn it. It returns false once
// shutdown has closed the gate or while a restore has it suspended; the caller
// then completes normally without publishing. The matching Done belongs to the
// goroutine that gets spawned.
func (a *App) tryAddShareHook() bool {
	a.shareHookMu.Lock()
	defer a.shareHookMu.Unlock()
	if a.shareHookClosed || a.shareHookSuspends > 0 {
		return false
	}
	a.shareHookWG.Add(1)
	return true
}

// adoptShareHookAdmission registers one more in-flight share-publication
// goroutine on the strength of an admission the caller already holds, and
// reports whether the caller may spawn it. Unlike tryAddShareHook it does not
// consult the suspend counter.
//
// Only legal while the caller already holds an admission. Two things follow
// from that precondition. The WaitGroup counter is provably non-zero, so this
// can never be the from-zero Add that races a concurrent Wait. And any drain
// running right now is already pinned by the caller's admission, so it has not
// yet reached the point where the state these children publish against goes
// away: they observe pre-restore rows and publish through the pre-restore
// manager, which is still alive precisely because the restore has not passed
// its drain. The drain simply waits for the children too.
//
// A suspension must not refuse here, and that is the whole reason this exists.
// A restore suspends the gate and then blocks in its drain on the very
// admission the caller holds; if the caller's children re-entered the gate,
// every one of them would be refused while their rows were already committed.
// Nothing re-scans tag associations, so a restore that then failed and rolled
// back would leave those tags on disk with their publications never sent and
// no later pass to notice.
//
// Shutdown's close is respected, so children are suppressed at shutdown exactly
// as they are today. The transfer is what restore correctness needs; a quit is
// best-effort by construction — waitForShareHooks gives up after
// shareHookShutdownTimeout and the process exits regardless — so admitting more
// work there would only risk overrunning that bound to no end.
func (a *App) adoptShareHookAdmission() bool {
	a.shareHookMu.Lock()
	defer a.shareHookMu.Unlock()
	if a.shareHookClosed {
		return false
	}
	a.shareHookWG.Add(1)
	return true
}

// closeShareHooks permanently stops new hook registrations. Hooks already past
// the gate keep running and are drained by waitForShareHooks; publications
// refused after this point are lost the same way a hard quit loses them.
func (a *App) closeShareHooks() {
	a.shareHookMu.Lock()
	a.shareHookClosed = true
	a.shareHookMu.Unlock()
}

// suspendShareHooks refuses new hook registrations until the matching
// resumeShareHooks call. Suspensions nest, and none of them clears
// shareHookClosed, so a suspend/resume pair around a restore can never reopen a
// gate that Shutdown has closed for good.
func (a *App) suspendShareHooks() {
	a.shareHookMu.Lock()
	a.shareHookSuspends++
	a.shareHookMu.Unlock()
}

// resumeShareHooks releases one suspension. Hooks are admitted again once the
// last suspension is released, and only if shutdown has not closed the gate in
// the meantime.
func (a *App) resumeShareHooks() {
	a.shareHookMu.Lock()
	if a.shareHookSuspends > 0 {
		a.shareHookSuspends--
	}
	a.shareHookMu.Unlock()
}

// quiesceShareHooksForRestore suspends new share-publication hooks, drains the
// ones already in flight, and returns the resume the caller must defer. It is
// the restore-time counterpart of Shutdown's close: RestoreBackup replaces
// every row in the database and swaps the share manager, and a hook that spans
// that swap publishes pre-restore state — envelopes sealed with the old symkey
// — into the restored ring, corrupting catch-up for the restored followers.
//
// The drain reuses Shutdown's bound: the work being waited on is the same
// single emission, so the same "long enough to land, short enough not to hang"
// tradeoff applies.
//
// Timeout carries Shutdown's caveat: a straggler that outlives the drain keeps
// running against the stopped manager, and the resume readmits hooks while that
// straggler is still counted. Bounded and logged rather than waited on forever,
// because a stuck hook must not make restore unfinishable.
func (a *App) quiesceShareHooksForRestore() func() {
	a.suspendShareHooks()
	if !a.waitForShareHooks(shareHookShutdownTimeout) {
		log.Printf("share: timed out after %s draining in-flight publication hooks before restore; a straggler may still publish pre-restore state", shareHookShutdownTimeout)
	}
	return a.resumeShareHooks
}

// waitForShareHooks blocks until every in-flight share-publication goroutine
// has finished, or until timeout elapses. Reports whether they all finished.
// On the timeout path the waiter goroutine outlives this call; it holds only
// the WaitGroup and exits once the hooks drain.
func (a *App) waitForShareHooks(timeout time.Duration) bool {
	done := make(chan struct{})
	go func() {
		a.shareHookWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

// shareHookAdmittedHook runs inside spawnAdmittedShareHook before the share
// manager pointer is captured — that is, with the admission already held. It is
// nil in production; tests set it to hold a call inside that exact window and
// prove that the admission — not the capture — is what a restore's drain waits
// on. Stored atomically so setting it can never race a concurrent tagging call.
var shareHookAdmittedHook atomic.Pointer[func()]

// spawnAdmittedShareHook publishes one newly tagged clip to followers on its
// own goroutine, consuming an admission the caller already holds. It is the
// half of the publication path that runs after the gate has said yes.
//
// The order here is the whole point: the admission is held before a.shareManager
// is read, and is released only when the publication is done. Reading the
// manager without holding an admission left a window where a caller could
// capture the pre-restore manager, stall, and be counted only after
// RestoreBackup had drained a WaitGroup this call had not yet joined, stopped
// that manager, replaced the database and rebuilt — at which point the hook
// sealed envelopes with the old symkey into the restored ring.
//
// Callers take the admission before the transaction that decides there is
// something to publish commits, so the window this closes now starts at the
// commit rather than here; see AddTagToClip.
//
// The admission is consumed on every path. A nil manager releases it here
// rather than leaving it in the WaitGroup, where it would stall every later
// drain.
func (a *App) spawnAdmittedShareHook(clipID, tagID int64, source string) {
	if fn := shareHookAdmittedHook.Load(); fn != nil {
		(*fn)()
	}
	sm := a.shareManager
	if sm == nil {
		a.shareHookWG.Done()
		return
	}
	go func() {
		defer a.shareHookWG.Done()
		if err := sm.OnClipCreated(clipID, []int64{tagID}); err != nil {
			log.Printf("share: OnClipCreated(%d) from %s: %v", clipID, source, err)
		}
		if syncMgr := sm.Sync(); syncMgr != nil {
			syncMgr.OnClipTagsChanged(clipID)
		}
	}()
}

// spawnSyncHook runs fn against the active SyncManager under the same
// shareHookWG quiesce gate that RestoreBackup and Shutdown drain.
func (a *App) spawnSyncHook(fn func(*SyncManager)) {
	if !a.tryAddShareHook() {
		return
	}
	sm := a.shareManager
	if sm == nil || sm.Sync() == nil {
		a.shareHookWG.Done()
		return
	}
	syncMgr := sm.Sync()
	go func() {
		defer a.shareHookWG.Done()
		fn(syncMgr)
	}()
}

// captureSyncClipRefsLocked snapshots (sync_row_id, item_uid) for clipIDs
// before a local DELETE FROM clips triggers ON DELETE SET NULL on sync_items.
// Caller MUST hold a.backupRestoreMu.RLock() so RestoreBackup cannot swap
// a.shareManager concurrently or apply pre-restore refs to a restored library.
func (a *App) captureSyncClipRefsLocked(clipIDs []int64) []SyncClipRef {
	sm := a.shareManager
	if sm == nil {
		return nil
	}
	syncMgr := sm.Sync()
	if syncMgr == nil {
		return nil
	}
	return syncMgr.CaptureSyncClipRefs(clipIDs)
}

func (a *App) makeSyncCallbacks() SyncCallbacks {
	return SyncCallbacks{
		OnContentChanged: func(clipIDs []int64) {
			if a.thumbCache != nil {
				a.thumbCache.DropOrphansSoon()
			}
			_ = a.deleteTempFilesForClipIDs(clipIDs)
		},
		OnClipsDeleted: func(clipIDs []int64) {
			if a.thumbCache != nil {
				a.thumbCache.DropOrphansSoon()
			}
			_ = a.deleteTempFilesForClipIDs(clipIDs)
		},
	}
}

// spawnShareHook takes an admission and publishes one newly tagged clip,
// reporting whether the gate admitted it. A false means shutdown closed the
// gate or a restore has it suspended, and the caller skips the publication.
//
// This is the convenience form for a caller whose publication decision is not
// tied to a transaction commit. Both tagging paths pin the drain across their
// own commit instead, so they take the admission themselves — with
// tryAddShareHook for the operation, adoptShareHookAdmission for each
// publication under it — and hand each one to spawnAdmittedShareHook. There
// must never be two admissions for one publication.
func (a *App) spawnShareHook(clipID, tagID int64, source string) bool {
	if !a.tryAddShareHook() {
		return false
	}
	a.spawnAdmittedShareHook(clipID, tagID, source)
	return true
}

// shutdown is kept for the Wails lifecycle until the desktop entry moves to
// the exported method.
func (a *App) shutdown(ctx context.Context) {
	a.Shutdown(ctx)
}

func (a *App) getUpdateCheckInterval() string {
	var value string
	err := a.db.QueryRow("SELECT value FROM app_settings WHERE key = 'plugin_update_interval'").Scan(&value)
	if err != nil {
		return "24h"
	}
	return value
}

func ParseUpdateInterval(interval string) time.Duration {
	switch interval {
	case "startup":
		return 0
	case "6h":
		return 6 * time.Hour
	case "24h":
		return 24 * time.Hour
	default:
		return 24 * time.Hour
	}
}

// ClipPreview is the struct for JSON responses in the gallery
type ClipPreview struct {
	ID             int64      `json:"id"`
	ContentType    string     `json:"content_type"`
	Filename       string     `json:"filename"`
	CreatedAt      time.Time  `json:"created_at"`
	ExpiresAt      *time.Time `json:"expires_at"`
	Preview        string     `json:"preview"`
	IsArchived     bool       `json:"is_archived"`
	Tags           []Tag      `json:"tags"`
	Size           int64      `json:"size"`
	DuplicateCount int        `json:"duplicate_count"`
	// ContentHash names the revision of the clip's bytes. The gallery puts it
	// in thumbnail URLs, so an edited clip gets a new URL and no cache can
	// serve the old image under it.
	ContentHash string `json:"content_hash,omitempty"`
}

// DuplicateGroup represents a set of clips sharing the same content hash
type DuplicateGroup struct {
	ContentHash string `json:"content_hash"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Count       int    `json:"count"`
	OldestID    int64  `json:"oldest_id"`
}

// ClipData for full clip retrieval
type ClipData struct {
	ID           int64  `json:"id"`
	ContentType  string `json:"content_type"`
	Data         string `json:"data"` // base64 encoded for binary, raw for valid text
	Filename     string `json:"filename"`
	ValidUTF8    bool   `json:"valid_utf8"`
	DataEncoding string `json:"data_encoding"` // "utf8" or "base64"
	// Set only by GetClipText: the stored byte length, and whether the clip is
	// over the text editor's cap. A too-large payload carries no data at all.
	Size     int64 `json:"size,omitempty"`
	TooLarge bool  `json:"too_large,omitempty"`
}

// DiffResult returned by GetImageDiff
type DiffResult struct {
	Similarity  float64 `json:"similarity"`
	DiffDataUrl string  `json:"diff_data_url"` // data:image/png;base64,...
}

// FileData for uploads - binary data as base64
type FileData struct {
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Data        string `json:"data"` // base64 encoded
}

// WatchedFolder represents a folder being watched for new files
type WatchedFolder struct {
	ID              int64     `json:"id"`
	Path            string    `json:"path"`
	FilterMode      string    `json:"filter_mode"`      // "all", "presets", "custom"
	FilterPresets   []string  `json:"filter_presets"`   // ["images", "videos", "documents"]
	FilterRegex     string    `json:"filter_regex"`     // regex pattern for custom mode
	ProcessExisting bool      `json:"process_existing"` // import existing files when added
	AutoArchive     bool      `json:"auto_archive"`     // archive imports immediately
	AutoTagID       *int64    `json:"auto_tag_id"`      // tag to auto-apply on import
	IsPaused        bool      `json:"is_paused"`        // per-folder pause
	CreatedAt       time.Time `json:"created_at"`
	Exists          bool      `json:"exists"` // whether folder path exists on disk
	// WatchError says why a folder that should be watched is not being
	// watched right now (missing, unmounted, moved, or the OS refused the
	// watch). Empty while it is watched, paused, or watching is stopped.
	WatchError string `json:"watch_error,omitempty"`
}

// WatchedFolderConfig for creating/updating watched folders
type WatchedFolderConfig struct {
	Path            string   `json:"path"`
	FilterMode      string   `json:"filter_mode"`
	FilterPresets   []string `json:"filter_presets"`
	FilterRegex     string   `json:"filter_regex"`
	ProcessExisting bool     `json:"process_existing"`
	AutoArchive     bool     `json:"auto_archive"`
	AutoTagID       *int64   `json:"auto_tag_id"`
}

// Tag represents a clip tag with color
type Tag struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	Count int    `json:"count"` // Number of clips using this tag
}

// Constants for tag operations
const (
	maxTagNameLength = 50
	defaultClipLimit = 50
)

// tagColorPattern is what a tag color may be set to: a hex color or a bare CSS
// keyword. The value is interpolated into markup and inline styles by every
// view that shows a tag, and reaches UpdateTag as free text from the REST API.
// plugin/api_tags.go keeps a copy for tags.update.
var tagColorPattern = regexp.MustCompile(`^(#([0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})|[a-zA-Z]{1,30})$`)

func isValidTagColor(color string) bool { return tagColorPattern.MatchString(color) }

// tagColors is the palette of colors auto-assigned to new tags
var tagColors = []string{
	"#78716C", // stone
	"#EF4444", // red
	"#F59E0B", // amber
	"#22C55E", // green
	"#3B82F6", // blue
	"#8B5CF6", // violet
	"#EC4899", // pink
	"#06B6D4", // cyan
}

// clipOrderBy renders a listing's ORDER BY over the page query's derived
// columns (clipPageSQL), named by prefix: the inner pass sorts the filtered
// rows, the outer pass re-sorts the page after its join. indexed reports
// whether the listing index already provides this order.
func clipOrderBy(field, sortDir, prefix string) (order string, indexed bool) {
	dir := "DESC"
	if sortDir == "asc" {
		dir = "ASC"
	}
	var primary string
	switch field {
	case "name":
		primary = prefix + "filename"
	case "size":
		primary = prefix + "size"
	case "type":
		primary = prefix + "content_type"
	default:
		// Created order: ties broken by id in the same direction.
		return fmt.Sprintf("ORDER BY %[1]screated_at %[2]s, %[1]sid %[2]s", prefix, dir), true
	}
	return fmt.Sprintf("ORDER BY %[2]s %[3]s, %[1]screated_at DESC, %[1]sid DESC", prefix, primary, dir), false
}

// GetClips retrieves a list of clips for the gallery, optionally filtered by tags
func (a *App) GetClips(archived bool, tagIDs []int64, hiddenTagIDs []int64, sortField string, sortDir string) ([]ClipPreview, error) {
	return a.getClipsInternal(context.Background(), archived, clipTagFilters{active: tagIDs, hidden: hiddenTagIDs}, sortField, sortDir, nil)
}

func (a *App) GetClipsDirect(archived bool, tagIDs []int64, hiddenTagIDs []int64, sortField string, sortDir string) ([]ClipPreview, error) {
	return a.getClipsInternal(context.Background(), archived, clipTagFilters{active: tagIDs, hidden: hiddenTagIDs, direct: true}, sortField, sortDir, nil)
}

// clipSearchSpec is a free-text search layered on top of the tag, archive and
// expiry filters of a clip listing. Query matches the filename and the content
// type, mirroring the gallery's client-side filter so both paths agree on what
// a plain search means; InContent widens it to the stored bytes of text-like
// clips, which the gallery cannot see (cards only carry a 500-byte preview).
type clipSearchSpec struct {
	Query     string
	InContent bool
	// Indexed narrows the content match to the clips the search index
	// proposes. It never changes the result. Set it only where
	// App.withSearchIndex says so.
	Indexed bool
}

// textClipSQL is the SQL form of the "text-based clip" test used when building
// previews, over the content_type column named by prefix: only these types are
// worth scanning for a content match, and scanning image or archive bytes
// would produce nonsense hits. The search index's triggers use it too, so a
// clip that is searched is always a clip that is indexed.
func textClipSQL(prefix string) string {
	return "(" + prefix + "content_type LIKE 'text/%' OR " + prefix + "content_type = 'application/json')"
}

// buildClipSearchClause renders a search spec into a WHERE fragment plus its
// arguments. Returns ("", nil) when there is nothing to search for.
//
// SQLite LIKE is case-insensitive for ASCII only. Keep the query's non-ASCII
// code points intact: applying Go's Unicode-aware lowercase to only the
// parameter makes otherwise literal matches such as ÄPFEL → Äpfel impossible.
func buildClipSearchClause(search *clipSearchSpec) (string, []interface{}) {
	if search == nil {
		return "", nil
	}
	query := strings.TrimSpace(search.Query)
	if query == "" {
		return "", nil
	}
	// Wildcards typed by the user are literals, not patterns.
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query)
	pattern := "%" + escaped + "%"

	terms := []string{
		`COALESCE(c.filename, '') LIKE ? ESCAPE '\'`,
		`c.content_type LIKE ? ESCAPE '\'`,
	}
	args := []interface{}{pattern, pattern}
	if search.InContent {
		contains := `CAST(c.data AS TEXT) LIKE ? ESCAPE '\'`
		if match := searchIndexMatch(query); search.Indexed && match != "" {
			// Pending clips are the ones the index does not describe yet; one
			// statement reads both tables from one snapshot.
			//
			// It has to be a CASE. Of an AND whose left side has a subquery,
			// SQLite evaluates the right side first, which here would read
			// every clip in the library, images included.
			terms = append(terms, `CASE WHEN `+textClipSQL("c.")+` AND (
				c.id IN (SELECT rowid FROM `+searchIndexTable+` WHERE `+searchIndexTable+` MATCH ?)
				OR c.id IN (SELECT clip_id FROM `+searchPendingTable+`))
				THEN `+contains+` ELSE 0 END`)
			args = append(args, match, pattern)
		} else {
			terms = append(terms, `(`+textClipSQL("c.")+` AND `+contains+`)`)
			args = append(args, pattern)
		}
	}
	return "\n\t\t  AND (" + strings.Join(terms, " OR ") + ")", args
}

// SearchClips returns the clips matching a free-text query, under the same tag,
// archive and expiry rules as GetClips. Pass an empty hiddenTagIDs slice to let
// clips carrying a hidden tag surface in the results — hiding is a browsing
// convenience, and search is where a user goes when they know what they want.
//
// Bound for the desktop gallery: a call supersedes the gallery load in flight
// (beginGalleryLoad), cancelling its query. A superseded call fails with an
// error wrapping context.Canceled, which the frontend's generation guard
// already discards. REST callers use searchClips with the request's context.
func (a *App) SearchClips(archived bool, tagIDs []int64, hiddenTagIDs []int64, query string, searchContent bool, sortField string, sortDir string) ([]ClipPreview, error) {
	return a.searchClips(a.beginGalleryLoad(true), archived, tagIDs, hiddenTagIDs, query, searchContent, sortField, sortDir)
}

func (a *App) searchClips(ctx context.Context, archived bool, tagIDs []int64, hiddenTagIDs []int64, query string, searchContent bool, sortField string, sortDir string) ([]ClipPreview, error) {
	search := clipSearchSpec{Query: query, InContent: searchContent}
	var clips []ClipPreview
	err := a.withSearchIndex(ctx, search, func(indexed bool) error {
		search.Indexed = indexed
		var err error
		clips, err = a.getClipsInternal(ctx, archived, clipTagFilters{active: tagIDs, hidden: hiddenTagIDs}, sortField, sortDir, &search)
		return err
	})
	return clips, err
}

// beginGalleryLoad returns the context a desktop gallery listing runs under.
// supersede starts a new load: the previous load's context is cancelled, so a
// content search still scanning for an older keystroke stops. Continuation
// requests of a load (later pages) join the current context without
// cancelling anything. The desktop app has one gallery, so "newer" is
// unambiguous; REST requests never come through here (each has its own
// request context, and clients must not cancel one another).
func (a *App) beginGalleryLoad(supersede bool) context.Context {
	a.galleryLoadMu.Lock()
	defer a.galleryLoadMu.Unlock()
	gl := a.galleryLoadLocked("")
	if supersede || gl.ctx == nil {
		gl.restart()
	}
	return gl.ctx
}

// beginNumberedGalleryLoad is beginGalleryLoad for a request that says which
// load it belongs to: the page session it comes from and that page's load
// generation. Wails runs each bound call on its own goroutine, so two loads
// fired back to back can reach Go in either order — ordering by arrival would
// let the older load cancel the newer one, and the gallery would show the
// older load's error. So within a session a newer generation supersedes the
// current load, the current generation joins it, and an older generation gets
// an already-cancelled context (the frontend discards its result anyway).
// Sessions never cancel one another: under `wails dev` the native window and
// a browser tab are two galleries on one App, and a reloaded page is a new
// session whose counter starts again.
func (a *App) beginNumberedGalleryLoad(session string, gen int64) context.Context {
	a.galleryLoadMu.Lock()
	defer a.galleryLoadMu.Unlock()
	gl := a.galleryLoadLocked(session)
	switch {
	case gl.ctx == nil || gen > gl.gen:
		gl.gen = gen
		gl.restart()
	case gen < gl.gen:
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return ctx
	}
	return gl.ctx
}

// maxGalleryLoadSessions bounds the per-session load records; the least
// recently used one (in practice a page that has been reloaded) is dropped.
const maxGalleryLoadSessions = 16

// galleryLoad is one gallery's current load (see beginNumberedGalleryLoad).
type galleryLoad struct {
	ctx    context.Context
	cancel context.CancelFunc
	gen    int64
	used   uint64
}

func (gl *galleryLoad) restart() {
	if gl.cancel != nil {
		gl.cancel()
	}
	gl.ctx, gl.cancel = context.WithCancel(context.Background())
}

// galleryLoadLocked returns session's load record, creating it (and dropping
// the least recently used record past maxGalleryLoadSessions). Callers hold
// galleryLoadMu.
func (a *App) galleryLoadLocked(session string) *galleryLoad {
	a.galleryLoadTick++
	if a.galleryLoads == nil {
		a.galleryLoads = make(map[string]*galleryLoad)
	}
	gl := a.galleryLoads[session]
	if gl == nil {
		if len(a.galleryLoads) >= maxGalleryLoadSessions {
			var oldest string
			var oldestUsed uint64
			first := true
			for k, v := range a.galleryLoads {
				if first || v.used < oldestUsed {
					oldest, oldestUsed, first = k, v.used, false
				}
			}
			if old := a.galleryLoads[oldest]; old.cancel != nil {
				old.cancel()
			}
			delete(a.galleryLoads, oldest)
		}
		gl = &galleryLoad{}
		a.galleryLoads[session] = gl
	}
	gl.used = a.galleryLoadTick
	return gl
}

// GetFolderClips returns clips tagged with the given tag but NOT tagged with any
// descendant of that tag. Used by folder mode so clips appear only at their
// deepest folder level.
//
// Hidden tags are deliberately NOT applied here: in folder mode, hiding affects
// how folder cards are drawn (dimmed), not which clips a folder contains. A clip
// tagged both `contacts` and `web/contacts` must still appear inside `contacts`
// even when `web` is hidden — otherwise the folder looks empty while its card
// still counts the clip.
func (a *App) GetFolderClips(archived bool, tagID int64, sortField string, sortDir string) ([]ClipPreview, error) {
	descendantIDs, err := a.getDescendantTagIDs(context.Background(), tagID)
	if err != nil {
		return nil, err
	}
	q := folderClipScope(tagID, descendantIDs).listQuery(archived, sortField, sortDir, nil, false)
	return a.queryClipPreviews(context.Background(), q)
}

// GetUntaggedClips returns clips that have no tags at all.
func (a *App) GetUntaggedClips(archived bool, hiddenTagIDs []int64, sortField string, sortDir string) ([]ClipPreview, error) {
	q := clipFilterScope{}.listQuery(archived, sortField, sortDir, nil, true)
	return a.queryClipPreviews(context.Background(), q)
}

// ClipListRequest names one page of a gallery listing. Mode picks which of the
// listing functions it pages through, with the same filter semantics:
//   - "all" (default): GetClips — hierarchical tag filters, hidden anti-join.
//   - "folder": GetFolderClips(FolderTagID) — exact level, hidden tags ignored.
//   - "untagged": GetUntaggedClips — folder-mode root.
//   - "search": SearchClips(Query, SearchContent).
type ClipListRequest struct {
	Mode          string  `json:"mode"`
	Archived      bool    `json:"archived"`
	TagIDs        []int64 `json:"tag_ids"`
	HiddenTagIDs  []int64 `json:"hidden_tag_ids"`
	FolderTagID   int64   `json:"folder_tag_id"`
	Query         string  `json:"query"`
	SearchContent bool    `json:"search_content"`
	SortField     string  `json:"sort_field"`
	SortDir       string  `json:"sort_dir"`
	Offset        int     `json:"offset"`
	Limit         int     `json:"limit"`
	// LoadSession and LoadGen identify the desktop gallery load a request
	// belongs to (see beginNumberedGalleryLoad); REST ignores them.
	LoadSession string `json:"load_session,omitempty"`
	LoadGen     int64  `json:"load_gen,omitempty"`
}

// ClipPage is one page of a listing plus the size of the whole listing, so
// the gallery can say "50 of 120 clips" and offer to load the rest.
type ClipPage struct {
	Clips   []ClipPreview `json:"clips"`
	Total   int           `json:"total"`
	Offset  int           `json:"offset"`
	HasMore bool          `json:"has_more"`
}

// GetLibraryVersion returns the library change counter, which every write to
// clips, clip_tags or tags bumps (ensureLibraryVersion), whoever makes it. The
// gallery compares it with the value it read before its last load to decide
// whether a refocus needs a reload. It only ever grows within one database.
func (a *App) GetLibraryVersion() (int64, error) {
	var v int64
	if err := a.db.QueryRow(`SELECT version FROM library_version WHERE id = 1`).Scan(&v); err != nil {
		return 0, fmt.Errorf("failed to read library version: %w", err)
	}
	return v, nil
}

// maxClipPageLimit bounds a single page; the gallery asks for defaultClipLimit.
const maxClipPageLimit = 200

// ListClipsPage returns one page of a gallery listing and its total. Pages are
// ordered exactly like the unpaged listing functions (ties broken by id), so
// walking the offsets visits every clip once while the library is unchanged.
//
// A request carrying LoadSession/LoadGen (the desktop gallery) supersedes,
// joins or is refused by the current gallery load by generation
// (beginNumberedGalleryLoad). Without them, a first page (offset 0) starts a
// new gallery load and cancels the previous one's query (beginGalleryLoad),
// and later pages join the load in progress.
func (a *App) ListClipsPage(req ClipListRequest) (ClipPage, error) {
	var ctx context.Context
	if req.LoadSession != "" {
		ctx = a.beginNumberedGalleryLoad(req.LoadSession, req.LoadGen)
	} else {
		ctx = a.beginGalleryLoad(req.Offset <= 0)
	}
	return a.listClipsPage(ctx, req, "")
}

// listClipsPage is ListClipsPage, optionally narrowed to one exact content
// type (REST `content_type`). It is not a ClipListRequest field so the bound
// type, and the frontend bindings generated from it, stay unchanged.
func (a *App) listClipsPage(ctx context.Context, req ClipListRequest, contentType string) (ClipPage, error) {
	var page ClipPage
	err := a.withSearchIndex(ctx, clipSearchSpec{Query: req.Query, InContent: req.SearchContent}, func(indexed bool) error {
		var err error
		page, err = a.listClipsPageUsing(ctx, req, contentType, indexed)
		return err
	})
	return page, err
}

// listClipsPageUsing is listClipsPage with or without the search index.
func (a *App) listClipsPageUsing(ctx context.Context, req ClipListRequest, contentType string, indexed bool) (ClipPage, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = defaultClipLimit
	}
	if limit > maxClipPageLimit {
		limit = maxClipPageLimit
	}
	offset := req.Offset
	if offset < 0 {
		offset = 0
	}

	// Folder and untagged listings take an optional query too (REST
	// `folder_tag`/`untagged` with `search` + `search_content`); the gallery
	// never sends one there, since folder mode disables deep search.
	var narrow *clipSearchSpec
	if strings.TrimSpace(req.Query) != "" {
		narrow = &clipSearchSpec{Query: req.Query, InContent: req.SearchContent, Indexed: indexed}
	}

	var scope clipFilterScope
	switch req.Mode {
	case "folder":
		// The folder can vanish while it is open (orphan auto-delete, another
		// client); it lists as empty rather than as an error.
		descendantIDs, err := a.getDescendantTagIDs(ctx, req.FolderTagID)
		if errors.Is(err, sql.ErrNoRows) {
			return ClipPage{Clips: []ClipPreview{}, Offset: offset}, nil
		}
		if err != nil {
			return ClipPage{}, err
		}
		scope = folderClipScope(req.FolderTagID, descendantIDs)
	case "untagged":
		// Untagged clips cannot carry any hidden tag.
	case "", "all", "search":
		var err error
		scope, err = a.buildClipFilterScope(ctx, clipTagFilters{active: req.TagIDs, hidden: req.HiddenTagIDs})
		if err != nil {
			return ClipPage{}, err
		}
		if req.Mode != "search" {
			narrow = nil
		}
	default:
		return ClipPage{}, fmt.Errorf("unknown listing mode %q", req.Mode)
	}
	q := scope.listQuery(req.Archived, req.SortField, req.SortDir, narrow, req.Mode == "untagged")
	if contentType != "" {
		q.where += "\n\t\t  AND c.content_type = ?"
		q.args = append(q.args, contentType)
	}

	clips, total, consumed, err := a.queryClipPreviewsCountedCtx(ctx, q, offset, limit)
	if err != nil {
		return ClipPage{}, err
	}
	if len(clips) == 0 && (offset > 0 || consumed > 0) {
		// A page past the end, or one whose only rows were unreadable, has no
		// row to carry the count.
		if total, err = a.countClips(ctx, q); err != nil {
			return ClipPage{}, err
		}
	}
	// has_more counts rows consumed, readable or not, so a skipped row
	// neither ends paging early nor makes it loop.
	return ClipPage{Clips: clips, Total: total, Offset: offset, HasMore: offset+consumed < total}, nil
}

// HiddenClipInfo reports clips that match the active tag filters but are kept
// out of the gallery because they also carry a hidden tag. Tags lists the hidden
// tag names responsible, so the UI can explain what is being withheld.
type HiddenClipInfo struct {
	Count int      `json:"count"`
	Tags  []string `json:"tags"`
}

// GetHiddenClipInfo counts the clips that GetClips would have returned for these
// filters if no tags were hidden. Same filter expansion as GetClips, with the
// hidden anti-join flipped into a requirement.
func (a *App) GetHiddenClipInfo(archived bool, tagIDs []int64, hiddenTagIDs []int64) (HiddenClipInfo, error) {
	info := HiddenClipInfo{Tags: []string{}}
	if len(hiddenTagIDs) == 0 {
		return info, nil
	}

	scope, err := a.buildClipFilterScope(context.Background(), clipTagFilters{active: tagIDs, hidden: hiddenTagIDs})
	if err != nil {
		return info, err
	}
	if len(scope.effectiveHidden) == 0 {
		return info, nil
	}

	query, args := scope.hiddenClipInfoQuery(archived)
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return info, fmt.Errorf("failed to query hidden clips: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name sql.NullString
		if err := rows.Scan(&name, &info.Count); err != nil {
			return info, fmt.Errorf("failed to read hidden clips: %w", err)
		}
		if name.Valid {
			info.Tags = append(info.Tags, name.String)
		}
	}
	return info, rows.Err()
}

// Filter the library once, then use the same IDs for the count and names.
// Each clip counts once even if several of its tags are hidden. CROSS JOIN
// and unary + keep the name lookup on each clip's own memberships instead
// of probing every hidden tag for every matching clip.
func (scope clipFilterScope) hiddenClipInfoQuery(archived bool) (string, []any) {
	hiddenIDs := tagFilterJSON(scope.effectiveHidden)
	scope.effectiveHidden = nil // apply this set as a requirement below
	conditions, args := scope.conditions(archived)
	query := `
		WITH hidden_tags(id) AS MATERIALIZED (SELECT value FROM json_each(?)),
		hidden AS MATERIALIZED (
			SELECT c.id FROM clips c INDEXED BY ` + clipListingIndex + `
			WHERE ` + strings.Join(conditions, "\n\t\t\t  AND ") + `
			  AND c.id IN (SELECT clip_id FROM clip_tags WHERE tag_id IN (SELECT id FROM hidden_tags))
		)
		SELECT DISTINCT t.name, (SELECT COUNT(*) FROM hidden)
		FROM hidden h CROSS JOIN clip_tags ct ON ct.clip_id = h.id
		LEFT JOIN tags t ON t.id = ct.tag_id
		WHERE +ct.tag_id IN (SELECT id FROM hidden_tags)
		ORDER BY t.name`
	return query, append([]any{hiddenIDs}, args...)
}

// clipFilterScope is the resolved tag scope of a clip query: which tags satisfy
// each active filter, and which hidden tags still apply once the filters have
// revealed their own subtree and ancestors.
type clipFilterScope struct {
	filterGroups    [][]int64 // AND across filters, OR within each expanded subtree
	effectiveHidden []int64
}

// A folder already has its complete set of descendants. Re-expanding each
// of them as a hidden tag would repeat deeper IDs once per ancestor.
func folderClipScope(id int64, descendants []int64) clipFilterScope {
	return clipFilterScope{
		filterGroups:    [][]int64{{id}},
		effectiveHidden: descendants,
	}
}

// Resolve roots and descendants together. Only a combination of active and
// hidden filters needs names to reveal ancestors. json_each keeps the bind
// count constant even for many hidden folders.
var clipFilterTagsSQL = `
	SELECT id, id, name FROM tags WHERE id IN (SELECT value FROM json_each(?))
	UNION ALL
	SELECT p.id, t.id, CASE WHEN ? THEN t.name END FROM tags p
	CROSS JOIN tags t ON ` + underTagColSQL("t.name", "p.name") + `
	WHERE p.id IN (SELECT value FROM json_each(?))`

type clipTagFilters struct {
	active, hidden []int64
	direct         bool // Match active tags exactly. Hidden tags always include descendants.
}

// Bind one list of tag IDs or a list of groups to SQLite's json_each.
// Flat and nested int64 slices contain only values JSON can encode.
func tagFilterJSON[T int64 | []int64](ids []T) string {
	data, _ := json.Marshal(ids)
	return string(data)
}

// Repeated tag IDs can come from repeated query parameters. Keep the first
// occurrence of each without changing a caller's slice.
func uniqueTagIDs(ids []int64) []int64 {
	if len(ids) < 2 {
		return ids
	}
	seen := make(map[int64]bool, len(ids))
	unique := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	return unique
}

func (a *App) clipFilterTags(ctx context.Context, filters clipTagFilters) (map[int64][]int64, map[int64]string, error) {
	expand := filters.hidden
	if !filters.direct && len(filters.active) > 0 {
		expand = slices.Concat(filters.hidden, filters.active)
	}
	if len(expand) == 0 {
		return nil, nil, nil
	}
	expandIDs := tagFilterJSON(expand)
	needNames := len(filters.active) > 0 && len(filters.hidden) > 0
	var rootIDsForNames any
	if needNames {
		rootIDsForNames = expandIDs
		if filters.direct {
			rootIDsForNames = tagFilterJSON(slices.Concat(filters.hidden, filters.active))
		}
	}
	rows, err := a.db.QueryContext(ctx, clipFilterTagsSQL, rootIDsForNames, needNames, expandIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to query tag filters: %w", err)
	}
	defer rows.Close()
	// Include the requested ID even when it no longer exists, so a filter
	// for a deleted tag still matches nothing.
	subtrees := make(map[int64][]int64, len(expand))
	for _, id := range expand {
		subtrees[id] = []int64{id}
	}
	names := make(map[int64]string)
	var root, id int64
	var name sql.NullString
	for rows.Next() {
		if err := rows.Scan(&root, &id, &name); err != nil {
			return nil, nil, fmt.Errorf("failed to read tag filter: %w", err)
		}
		if name.Valid {
			names[id] = name.String
		}
		if root != id {
			subtrees[root] = append(subtrees[root], id)
		}
	}
	return subtrees, names, rows.Err()
}

// buildClipFilterScope resolves active filters and hidden tags into the ID sets
// the clip queries run on. Shared by the listing query and the hidden-clip
// counter so the "N hidden" note can never disagree with the list it sits under.
func (a *App) buildClipFilterScope(ctx context.Context, filters clipTagFilters) (clipFilterScope, error) {
	var scope clipFilterScope
	filters.active = uniqueTagIDs(filters.active)
	filters.hidden = uniqueTagIDs(filters.hidden)
	subtrees, names, err := a.clipFilterTags(ctx, filters)
	if err != nil {
		return scope, err
	}

	revealed := make(map[int64]bool)
	ancestors := make(map[string]bool)
	for _, id := range filters.active {
		ids := subtrees[id]
		if filters.direct {
			ids = []int64{id}
		}
		scope.filterGroups = append(scope.filterGroups, ids)
		if len(filters.hidden) > 0 {
			for _, visible := range ids {
				revealed[visible] = true
			}
			for _, name := range getAncestorTagNames(names[id]) {
				ancestors[name] = true
			}
		}
	}
	for _, root := range filters.hidden {
		for _, id := range subtrees[root] {
			if !revealed[id] && !ancestors[names[id]] {
				scope.effectiveHidden = append(scope.effectiveHidden, id)
				revealed[id] = true // overlapping hidden subtrees
			}
		}
	}
	return scope, nil
}

func (a *App) getClipsInternal(ctx context.Context, archived bool, filters clipTagFilters, sortField, sortDir string, search *clipSearchSpec) ([]ClipPreview, error) {
	scope, err := a.buildClipFilterScope(ctx, filters)
	if err != nil {
		return nil, err
	}
	return a.queryClipPreviews(ctx, scope.listQuery(archived, sortField, sortDir, search, false))
}

// clipListQuery is a gallery listing's WHERE clause, its arguments and its
// ORDER BY, shared by the page query and the total count so both always agree.
type clipListQuery struct {
	where     string
	args      []interface{}
	order     string // over the page query's filtered rows (f.)
	pageOrder string // over the page query's outer pass (page.)
	totalExpr string // count over the same filtered rows, or 0 for an unpaged call
}

// Build each group's clip IDs once using the (tag_id, clip_id) index.
// CROSS JOIN keeps the tag IDs on the outside of that lookup. Bind each
// subtree as one value so its size can't exhaust SQLite's variable limit.
// clip_tags.clip_id is NOT NULL, so NOT IN is safe here.
func (scope clipFilterScope) conditions(archived bool) ([]string, []any) {
	conds := []string{"c.is_archived = ?", "(c.expires_at IS NULL OR c.expires_at > CURRENT_TIMESTAMP)"}
	args := []any{archived}
	addGroup := func(ids []int64, op string) {
		var query string
		if len(ids) == 1 {
			query = "SELECT clip_id FROM clip_tags WHERE tag_id = ?"
			args = append(args, ids[0])
		} else {
			query = "SELECT ct.clip_id FROM json_each(?) t CROSS JOIN clip_tags ct ON ct.tag_id = t.value"
			args = append(args, tagFilterJSON(ids))
		}
		conds = append(conds, "c.id "+op+" ("+query+")")
	}
	// Separate lookups avoid sorting memberships for common, dense tags.
	// Beyond a few dozen groups the AND chain gets expensive to prepare
	// and eventually hits SQLite's expression depth limit.
	const maxSeparateTagGroups = 32
	if len(scope.filterGroups) <= maxSeparateTagGroups {
		for _, group := range scope.filterGroups {
			addGroup(group, "IN")
		}
	} else {
		// Count distinct groups because one tag can satisfy multiple
		// filters and multiple tags can satisfy the same filter.
		conds = append(conds, `c.id IN (
			SELECT ct.clip_id FROM json_each(?) g
			CROSS JOIN json_each(g.value) t
			CROSS JOIN clip_tags ct ON ct.tag_id = t.value
			GROUP BY ct.clip_id HAVING COUNT(DISTINCT g.key) = ?
		)`)
		args = append(args, tagFilterJSON(scope.filterGroups), len(scope.filterGroups))
	}
	if len(scope.effectiveHidden) > 0 {
		addGroup(scope.effectiveHidden, "NOT IN")
	}
	return conds, args
}

func (scope clipFilterScope) listQuery(archived bool, sortField, sortDir string, search *clipSearchSpec, wantUntagged bool) clipListQuery {
	conds, args := scope.conditions(archived)
	if wantUntagged {
		conds = append(conds, "c.id NOT IN (SELECT clip_id FROM clip_tags)")
	}
	searchClause, searchArgs := buildClipSearchClause(search)
	if searchClause != "" {
		conds = append(conds, strings.TrimPrefix(strings.TrimSpace(searchClause), "AND "))
		args = append(args, searchArgs...)
	}
	order, indexed := clipOrderBy(sortField, sortDir, "f.")
	pageOrder, _ := clipOrderBy(sortField, sortDir, "page.")
	// A scalar count lets the page stop at LIMIT in index order. Keep
	// selective filters and searches single-pass: even finding the first
	// page can require scanning the entire library (including clip bytes).
	totalExpr := "(SELECT COUNT(*) FROM filtered)"
	if len(scope.filterGroups) > 0 || wantUntagged || searchClause != "" {
		totalExpr = "COUNT(*) OVER ()"
		if indexed {
			// Give the window the page's order so SQLite can reuse the index
			// instead of sorting every match again. With ORDER BY the default
			// frame is a running count, so explicitly count the entire set.
			totalExpr = "COUNT(*) OVER (" + order + " ROWS BETWEEN UNBOUNDED PRECEDING AND UNBOUNDED FOLLOWING)"
		}
	}

	return clipListQuery{
		where:     strings.Join(conds, "\n\t\t  AND "),
		args:      args,
		order:     order,
		pageOrder: pageOrder,
		totalExpr: totalExpr,
	}
}

// countClipsSQL counts a listing's whole filtered set, off the listing index.
func countClipsSQL(where string) string {
	return "SELECT COUNT(*) FROM clips c INDEXED BY " + clipListingIndex + " WHERE " + where
}

func (a *App) countClips(ctx context.Context, q clipListQuery) (int, error) {
	var n int
	if err := a.db.QueryRowContext(ctx, countClipsSQL(q.where), q.args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("failed to count clips: %w", err)
	}
	return n, nil
}

// The unpaged calls only need the first defaultClipLimit rows.
func (a *App) queryClipPreviews(ctx context.Context, q clipListQuery) ([]ClipPreview, error) {
	q.totalExpr = "0"
	clips, _, _, err := a.queryClipPreviewsCountedCtx(ctx, q, 0, defaultClipLimit)
	return clips, err
}

// The page and its total share a SQLite snapshot. NOT MATERIALIZED lets
// the scalar count walk the covering index without copying the entire
// listing into a temp table, while the page can use its created_at/id
// order. Only the returned rows need a table lookup for their text preview.
func clipPageSQL(q clipListQuery, offset, limit int) string {
	return fmt.Sprintf(`
		WITH filtered AS NOT MATERIALIZED (
			SELECT c.id, c.content_type, c.filename, c.created_at, c.expires_at, c.is_archived,
			       c.content_hash, LENGTH(c.data) AS size
			FROM clips c INDEXED BY %s
			WHERE %s
		)
		SELECT page.id, page.content_type, page.filename, page.created_at, page.expires_at, %s, page.is_archived, page.size,
		       (SELECT COUNT(*) FROM clips c2 WHERE c2.content_hash = page.content_hash AND page.content_hash != '' AND c2.id != page.id),
		       page.total, COALESCE(page.content_hash, '')
		FROM (
			SELECT f.*, %s AS total
			FROM filtered f
			%s
			LIMIT %d OFFSET %d
		) page
		INNER JOIN clips c ON c.id = page.id
		%s`, clipListingIndex, q.where, clipPreviewExpr("c."), q.totalExpr, q.order, limit, offset, q.pageOrder)
}

// clipListingQueryHook, when set (tests only), runs once the page query has
// started returning rows, before they are read.
var clipListingQueryHook func(ctx context.Context)

func (a *App) queryClipPreviewsCountedCtx(ctx context.Context, q clipListQuery, offset, limit int) ([]ClipPreview, int, int, error) {
	query := clipPageSQL(q, offset, limit)
	args := q.args

	rows, err := a.db.QueryContext(ctx, query, args...)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, 0, fmt.Errorf("clip listing superseded: %w", ctx.Err())
		}
		return nil, 0, 0, fmt.Errorf("failed to query clips: %w", err)
	}
	defer rows.Close()
	if clipListingQueryHook != nil {
		clipListingQueryHook(ctx)
	}

	var clips []ClipPreview
	var clipIDs []int64
	total := 0
	consumed := 0
	for rows.Next() {
		consumed++
		var clip ClipPreview
		var filename sql.NullString
		var expiresAt sql.NullTime
		var previewData []byte
		var isArchivedInt int

		// One unreadable row is skipped rather than failing the whole page:
		// the caller derives has_more from `consumed`, not the page length.
		var rowTotal int
		if err := rows.Scan(&clip.ID, &clip.ContentType, &filename, &clip.CreatedAt, &expiresAt, &previewData, &isArchivedInt, &clip.Size, &clip.DuplicateCount, &rowTotal, &clip.ContentHash); err != nil {
			log.Printf("Skipping unreadable clip row: %v", err)
			continue
		}
		total = rowTotal

		clip.Filename = filename.String
		clip.IsArchived = isArchivedInt == 1
		if expiresAt.Valid {
			clip.ExpiresAt = &expiresAt.Time
		}

		// Only set string preview for text-based types
		if strings.HasPrefix(clip.ContentType, "text/") || clip.ContentType == "application/json" {
			clip.Preview = string(previewData)
		} else {
			clip.Preview = ""
		}

		clip.Tags = []Tag{} // Initialize empty, will be filled by batch query
		clips = append(clips, clip)
		clipIDs = append(clipIDs, clip.ID)
	}
	// An error mid-iteration (a busy database, an I/O error) ends the loop
	// like the last row does; without this check it read as a short page.
	if err := rows.Err(); err != nil {
		if ctx.Err() != nil {
			return nil, 0, 0, fmt.Errorf("clip listing superseded: %w", ctx.Err())
		}
		return nil, 0, 0, fmt.Errorf("failed to read clips: %w", err)
	}
	// A load superseded after its last row was read is still superseded:
	// database/sql closes the rows on cancellation asynchronously, so the
	// loop above may have ended normally.
	if ctx.Err() != nil {
		return nil, 0, 0, fmt.Errorf("clip listing superseded: %w", ctx.Err())
	}

	// Batch load tags for all clips (fixes N+1 query problem)
	if len(clipIDs) > 0 {
		tagsByClipID, err := a.getTagsForClips(ctx, clipIDs)
		if ctx.Err() != nil {
			return nil, 0, 0, fmt.Errorf("clip listing superseded: %w", ctx.Err())
		}
		if err != nil {
			log.Printf("Warning: failed to batch load clip tags: %v", err)
		} else {
			for i := range clips {
				if tags, ok := tagsByClipID[clips[i].ID]; ok {
					clips[i].Tags = tags
				}
			}
		}
	}

	if clips == nil {
		clips = []ClipPreview{}
	}
	return clips, total, consumed, nil
}

// getTagsForClips batch loads tags for multiple clips in a single query
func (a *App) getTagsForClips(ctx context.Context, clipIDs []int64) (map[int64][]Tag, error) {
	if len(clipIDs) == 0 {
		return map[int64][]Tag{}, nil
	}

	placeholders := make([]string, len(clipIDs))
	args := make([]interface{}, len(clipIDs))
	for i, id := range clipIDs {
		placeholders[i] = "?"
		args[i] = id
	}

	query := fmt.Sprintf(`
		SELECT ct.clip_id, t.id, t.name, t.color
		FROM clip_tags ct
		INNER JOIN tags t ON ct.tag_id = t.id
		WHERE ct.clip_id IN (%s)
		ORDER BY ct.clip_id, t.name
	`, strings.Join(placeholders, ","))

	rows, err := a.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to batch query clip tags: %w", err)
	}
	defer rows.Close()

	result := make(map[int64][]Tag)
	for rows.Next() {
		var clipID int64
		var tag Tag
		if err := rows.Scan(&clipID, &tag.ID, &tag.Name, &tag.Color); err != nil {
			log.Printf("Failed to scan batch clip tag: %v", err)
			continue
		}
		result[clipID] = append(result[clipID], tag)
	}

	return result, rows.Err()
}

// GetClipData retrieves full clip data by ID
func (a *App) GetClipData(id int64) (*ClipData, error) {
	var contentType string
	var data []byte
	var filename sql.NullString

	row := a.db.QueryRow("SELECT content_type, data, filename FROM clips WHERE id = ?", id)
	if err := row.Scan(&contentType, &data, &filename); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("clip not found")
		}
		return nil, fmt.Errorf("failed to get clip: %w", err)
	}

	return encodeClipData(id, contentType, filename.String, data), nil
}

// encodeClipData builds the bridge payload for one clip revision's bytes.
func encodeClipData(id int64, contentType, filename string, data []byte) *ClipData {
	clip := &ClipData{
		ID:           id,
		ContentType:  contentType,
		Filename:     filename,
		ValidUTF8:    utf8.Valid(data),
		DataEncoding: "base64",
	}

	// Invalid UTF-8 always crosses the bridge as base64, whatever the content
	// type. string(data) replacement-decodes, and once that has happened no
	// amount of frontend work can recover the original bytes — the frontend can
	// only forward what it was given. The guard used to be Markdown-specific,
	// which meant a text/plain clip containing byte FF arrived already destroyed.
	//
	// Valid text-ish content still crosses as a plain string, and everything
	// else as base64. An extension-classified application type therefore arrives
	// as base64 even when it is perfectly good UTF-8, which is why the frontend
	// text decoder handles both encodings after classification rather than
	// inferring text from the content type.
	if !clip.ValidUTF8 {
		clip.Data = base64.StdEncoding.EncodeToString(data)
	} else if strings.HasPrefix(contentType, "text/") || contentType == "application/json" {
		clip.Data = string(data)
		clip.DataEncoding = "utf8"
	} else {
		clip.Data = base64.StdEncoding.EncodeToString(data)
	}

	return clip
}

// maxEditableTextBytes mirrors TextCodec.MAX_EDITABLE_BYTES
// (frontend/src/text-editor/text-codec.js), which remains the authority: the
// frontend still refuses an oversized decode. This copy exists only so the
// size can be checked before the bytes are read and shipped — opening a 200 MB
// log used to serialize the whole clip over IPC just to show "too large".
// TestMaxEditableTextBytesMatchesTextCodec keeps the two in step.
const maxEditableTextBytes = 16 * 1024 * 1024

// textEditCapApplies reports whether the editor opens a clip of this type as
// text (and so applies the 16 MiB cap). It matches editor.js isImageType: every
// image/* type goes to the image editor, everything else to the text editor.
func textEditCapApplies(contentType string) bool {
	return !strings.HasPrefix(contentType, "image/")
}

// GetClipText is the editor's read. It is GetClipData, except that a text clip
// over maxEditableTextBytes comes back as {too_large, size} without its bytes,
// decided from octet_length(data) — answered from the record header, never by
// loading the blob.
//
// The measure and the read are separate statements, so the read carries the
// cap itself (clipTextGuardSQL): an overwrite landing between them cannot get
// an over-cap blob selected. A guarded read that finds no row means the clip
// changed (grew, was retyped, or went away); measure again and decide afresh.
func (a *App) GetClipText(id int64) (*ClipData, error) {
	for attempt := 0; attempt < guardedBlobReadAttempts; attempt++ {
		var contentType string
		var filename sql.NullString
		var size int64
		err := a.db.QueryRow("SELECT content_type, filename, octet_length(data) FROM clips WHERE id = ?", id).
			Scan(&contentType, &filename, &size)
		if err != nil {
			if err == sql.ErrNoRows {
				return nil, fmt.Errorf("clip not found")
			}
			return nil, fmt.Errorf("failed to get clip: %w", err)
		}
		if textEditCapApplies(contentType) && size > maxEditableTextBytes {
			return &ClipData{
				ID:           id,
				ContentType:  contentType,
				Filename:     filename.String,
				DataEncoding: "base64",
				Size:         size,
				TooLarge:     true,
			}, nil
		}

		var data []byte
		err = a.db.QueryRow("SELECT content_type, data, filename FROM clips WHERE id = ? AND "+clipTextGuardSQL, id, maxEditableTextBytes).
			Scan(&contentType, &data, &filename)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("failed to get clip: %w", err)
		}
		return encodeClipData(id, contentType, filename.String, data), nil
	}
	return nil, fmt.Errorf("clip %d kept changing while it was read", id)
}

// guardedBlobReadAttempts bounds the measure/guarded-read retries of a
// size-checked blob read. A miss needs a concurrent write each time, so this
// is only ever exhausted by a clip being rewritten continuously.
const guardedBlobReadAttempts = 3

// clipTextGuardSQL is the text editor's cap as a WHERE condition, binding
// maxEditableTextBytes once: image types (which the image editor opens, with
// no cap) pass, anything else only while its blob is within the cap. It
// matches textEditCapApplies — a case-sensitive "image/" prefix.
const clipTextGuardSQL = "(substr(content_type, 1, 6) = 'image/' OR octet_length(data) <= ?)"

// A clipUpload holds the actual bytes and their hash together. Only the Wails
// boundary needs base64; local imports already have the bytes in memory.
type clipUpload struct {
	name, sourceType, hash string
	data                   []byte
}

func newClipUpload(name, contentType string, data []byte) clipUpload {
	return clipUpload{
		name: name, sourceType: cliptype.PromoteMarkdown(name, contentType),
		data: data, hash: computeContentHash(data),
	}
}

// The wizard reports the reviewed source type to plugins. Only inspect the
// bytes for a more specific text type when the clip is ready to store.
func (file clipUpload) storedType() string {
	if file.sourceType == "text/plain" || file.sourceType == "" {
		return detectTextType(file.data, "text/plain")
	}
	return file.sourceType
}

// detectTextType inspects a view of the bytes. Unmarshalling into a
// json.RawMessage just to test validity used to copy the entire document.
func detectTextType(data []byte, fallback string) string {
	trimmed := bytes.TrimSpace(data)
	if bytes.HasPrefix(trimmed, []byte("<!DOCTYPE html")) {
		return "text/html"
	}
	if json.Valid(trimmed) {
		return "application/json"
	}
	return fallback
}

// UploadFileAndGetID uploads a single file and returns the clip ID.
func (a *App) UploadFileAndGetID(file FileData) (int64, error) {
	data, err := base64.StdEncoding.DecodeString(file.Data)
	if err != nil {
		return 0, fmt.Errorf("failed to decode base64 data: %w", err)
	}
	return a.uploadFile(newClipUpload(file.Name, file.ContentType, data))
}

// Single-file callers handle tagging and plugin events themselves. Tagging
// is also what publishes the clip to a share, as in UploadFiles.
func (a *App) uploadFile(file clipUpload) (int64, error) {
	result, err := a.db.Exec("INSERT INTO clips (content_type, data, filename, content_hash) VALUES (?, ?, ?, ?)",
		file.storedType(), file.data, file.name, file.hash)
	if err != nil {
		return 0, fmt.Errorf("failed to insert into db: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("failed to get inserted ID: %w", err)
	}
	a.notifyDuplicates(id, file.hash)
	return id, nil
}

func (a *App) notifyDuplicates(id int64, hash string) {
	var count int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM clips WHERE content_hash = ? AND id != ?", hash, id).Scan(&count); err != nil {
		log.Printf("Failed to count duplicates for clip %d: %v", id, err)
		return
	}
	if count > 0 {
		a.emitEvent("clip:duplicate", map[string]interface{}{"id": id, "count": count})
	}
}

// expiryTimestamp converts a relative minutes-from-now expiry into canonical UTC
// text ("YYYY-MM-DD HH:MM:SS", the same form SQLite's CURRENT_TIMESTAMP uses) so
// expires_at comparisons are correct regardless of the server's local timezone.
// Binding a raw time.Time makes the driver serialize a local-zone Go String()
// value (with a monotonic-clock suffix) that does not compare correctly against
// CURRENT_TIMESTAMP. Returns nil when minutes <= 0 (no expiry).
func expiryTimestamp(minutes int) *string {
	if minutes <= 0 {
		return nil
	}
	s := time.Now().UTC().Add(time.Duration(minutes) * time.Minute).Format("2006-01-02 15:04:05")
	return &s
}

// UploadFiles stores each file as a new clip.
//
// One file failing does not stop the others, but it is no longer swallowed:
// the callers used to report "N uploaded" from the number of files they sent,
// so a file the database refused (disk full, a blob over SQLite's row limit,
// a restore racing the insert) was announced as saved. The error returned
// after the loop is an *UploadFilesError naming each file that was not stored;
// every other file of the batch was. The ids of the stored clips are returned
// in the order of files, with or without an error (Wails drops the value of a
// call that fails, so a frontend caller only sees them on full success).
func (a *App) UploadFiles(files []FileData, expirationMinutes int, autoTagID int64) ([]int64, error) {
	expiresAt := expiryTimestamp(expirationMinutes)
	var failed []UploadFailure
	created := make([]int64, 0, len(files))
	fail := func(name string, reason error) {
		if name == "" {
			name = "unnamed clip"
		}
		failed = append(failed, UploadFailure{Name: name, Reason: reason.Error()})
	}

	for _, file := range files {
		// Decode base64 data
		data, err := base64.StdEncoding.DecodeString(file.Data)
		if err != nil {
			log.Printf("Failed to decode base64 data for file %s: %v", file.Name, err)
			fail(file.Name, fmt.Errorf("invalid data"))
			continue
		}

		clip := newClipUpload(file.Name, file.ContentType, data)
		contentType := clip.storedType()
		epoch := a.currentRestoreEpoch()
		result, err := a.db.Exec("INSERT INTO clips (content_type, data, filename, expires_at, content_hash) VALUES (?, ?, ?, ?, ?)",
			contentType, clip.data, clip.name, expiresAt, clip.hash)
		if err != nil {
			log.Printf("Failed to insert into db: %v\n", err)
			fail(file.Name, err)
			continue
		}

		clipID, _ := result.LastInsertId()

		// Auto-tag with folder tag if specified
		if autoTagID > 0 {
			if err := a.addTagToNewClip(clipID, autoTagID, epoch); err != nil {
				log.Printf("Failed to auto-tag clip %d with tag %d: %v", clipID, autoTagID, err)
				if errors.Is(err, errRestoredSinceInsert) {
					// The clip is gone; clipID names a restored one now.
					fail(file.Name, fmt.Errorf("a backup was restored while it was being added"))
					continue
				}
			}
		}

		// Emit plugin event
		if a.pluginManager != nil {
			a.emitPluginEvent("clip:created", map[string]interface{}{
				"id":           clipID,
				"content_type": contentType,
				"filename":     clip.name,
			})
		}

		created = append(created, clipID)

		a.notifyDuplicates(clipID, clip.hash)

		// NOTE: the share hook intentionally does NOT fire here. Any upload
		// that needs to be published routes through AddTagToClip (including
		// the autoTagID branch above), which owns the OnClipCreated hook.
		// Firing it here too produced a double-publish — the follower
		// received the same clip twice with different envelope seqs.
	}

	if len(failed) > 0 {
		return created, &UploadFilesError{Total: len(files), Failed: failed}
	}
	return created, nil
}

// UploadFailure is one file of an UploadFiles batch that was not stored.
type UploadFailure struct {
	Name   string
	Reason string
}

// UploadFilesError reports the files of a batch that were not stored. Its
// text is what the upload toast shows ("1 of 3 files could not be stored:
// big.mov (...)"); the frontend recognises it by that wording and knows the
// rest of the batch went in.
type UploadFilesError struct {
	Total  int
	Failed []UploadFailure
}

func (e *UploadFilesError) Error() string {
	parts := make([]string, 0, len(e.Failed))
	for i, f := range e.Failed {
		if i == 3 {
			parts = append(parts, fmt.Sprintf("and %d more", len(e.Failed)-3))
			break
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", f.Name, f.Reason))
	}
	return fmt.Sprintf("%d of %d files could not be stored: %s", len(e.Failed), e.Total, strings.Join(parts, ", "))
}

var ErrClipConflict = errors.New("clip was modified by another peer")

// UpdateClipData replaces the content of an existing clip in place,
// recalculating the content hash.
func (a *App) UpdateClipData(id int64, contentType string, base64Data string, filename string) error {
	return a.UpdateClipDataIfHashMatches(id, contentType, base64Data, filename, "")
}

// UpdateClipDataIfHashMatches replaces the content of an existing clip in place,
// optionally enforcing optimistic concurrency via expectedContentHash.
// When expectedContentHash is non-empty and filename is empty, the clip's
// existing filename is preserved atomically so a text-only edit never clobbers
// a concurrent rename.
func (a *App) UpdateClipDataIfHashMatches(id int64, contentType string, base64Data string, filename string, expectedContentHash string) error {
	data, err := base64.StdEncoding.DecodeString(base64Data)
	if err != nil {
		return fmt.Errorf("failed to decode base64 data: %w", err)
	}

	contentHash := computeContentHash(data)
	var result sql.Result
	if expectedContentHash != "" && filename == "" {
		var currentFilename sql.NullString
		if err := a.db.QueryRow("SELECT filename FROM clips WHERE id = ?", id).Scan(&currentFilename); err == nil {
			contentType = cliptype.PromoteMarkdown(currentFilename.String, contentType)
		}
		result, err = a.db.Exec(
			"UPDATE clips SET data = ?, content_type = ?, content_hash = ? WHERE id = ? AND COALESCE(content_hash, '') = ?",
			data, contentType, contentHash, id, expectedContentHash,
		)
	} else if expectedContentHash != "" {
		contentType = cliptype.PromoteMarkdown(filename, contentType)
		result, err = a.db.Exec(
			"UPDATE clips SET data = ?, content_type = ?, filename = ?, content_hash = ? WHERE id = ? AND COALESCE(content_hash, '') = ?",
			data, contentType, filename, contentHash, id, expectedContentHash,
		)
	} else {
		contentType = cliptype.PromoteMarkdown(filename, contentType)
		result, err = a.db.Exec(
			"UPDATE clips SET data = ?, content_type = ?, filename = ?, content_hash = ? WHERE id = ?",
			data, contentType, filename, contentHash, id,
		)
	}
	if err != nil {
		return fmt.Errorf("failed to update clip: %w", err)
	}

	// A zero-row UPDATE is not success. If the clip expired or was deleted through
	// the API, the CLI, or another window while the editor had it open, this call
	// would otherwise return nil — and the editor takes that as "saved", clears the
	// draft, and closes, destroying the only copy of the user's edit.
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to confirm clip update: %w", err)
	}
	if rows == 0 {
		if expectedContentHash != "" {
			var exists int
			if err := a.db.QueryRow("SELECT 1 FROM clips WHERE id = ?", id).Scan(&exists); err == nil {
				return ErrClipConflict
			}
		}
		return fmt.Errorf("clip not found")
	}

	// The temp file for this clip now holds the previous revision. Its name is
	// derived from the clip ID, so anything that reuses a leased file — media
	// playback looks one up before materializing — would serve the old bytes
	// for the rest of the lease. Drop it and let the next request rebuild it.
	if err := a.deleteTempFilesForClipIDs([]int64{id}); err != nil {
		log.Printf("Warning: failed to drop temp file for updated clip %d: %v", id, err)
	}
	a.spawnSyncHook(func(s *SyncManager) { s.OnClipContentUpdated(id) })

	return nil
}

// ClipMatch represents a clip matching a filename search.
type ClipMatch struct {
	ID          int64  `json:"id"`
	Filename    string `json:"filename"`
	ContentHash string `json:"content_hash"`
}

// findClipsByFilenameSQL is FindClipsByFilenameAndTag's lookup. It seeks the
// filename index, which covers every column it reads; the tag is an IN
// subquery rather than a join so the planner never drives from clip_tags and
// looks each clip up in the table (filename is stored after the data blob).
func findClipsByFilenameSQL(inClause string, tagged bool) string {
	if tagged {
		return fmt.Sprintf(`
			SELECT c.id, c.filename, c.content_hash
			FROM clips c INDEXED BY %s
			WHERE c.id IN (SELECT ct.clip_id FROM clip_tags ct WHERE ct.tag_id = ?)
			AND c.filename IN (%s)
			AND c.is_archived = 0
			ORDER BY c.id DESC`, clipFilenameIndex, inClause)
	}
	return fmt.Sprintf(`
			SELECT c.id, c.filename, c.content_hash
			FROM clips c INDEXED BY %s
			WHERE c.filename IN (%s)
			AND c.is_archived = 0
			AND c.id NOT IN (SELECT clip_id FROM clip_tags)
			ORDER BY c.id DESC`, clipFilenameIndex, inClause)
}

// FindClipsByFilenameAndTag returns clips matching any of the given filenames
// within a specific tag. When tagID is 0, matches untagged clips only.
func (a *App) FindClipsByFilenameAndTag(filenames []string, tagID int64) ([]ClipMatch, error) {
	if len(filenames) == 0 {
		return nil, nil
	}

	// Build placeholder string for IN clause
	placeholders := make([]string, len(filenames))
	args := make([]interface{}, len(filenames))
	for i, fn := range filenames {
		placeholders[i] = "?"
		args[i] = fn
	}
	inClause := strings.Join(placeholders, ", ")

	query := findClipsByFilenameSQL(inClause, tagID > 0)
	if tagID > 0 {
		args = append([]interface{}{tagID}, args...)
	}

	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to find clips by filename: %w", err)
	}
	defer rows.Close()

	var matches []ClipMatch
	for rows.Next() {
		var m ClipMatch
		if err := rows.Scan(&m.ID, &m.Filename, &m.ContentHash); err != nil {
			return nil, fmt.Errorf("failed to scan clip match: %w", err)
		}
		matches = append(matches, m)
	}
	return matches, nil
}

// RenameClip changes only the filename of a clip.
func (a *App) RenameClip(id int64, newFilename string) error {
	newFilename = strings.TrimSpace(newFilename)
	if newFilename == "" {
		return fmt.Errorf("filename cannot be empty")
	}
	if strings.ContainsAny(newFilename, "/\\") {
		return fmt.Errorf("filename contains path separator")
	}
	if strings.Contains(newFilename, "..") {
		return fmt.Errorf("filename contains path traversal")
	}
	if strings.ContainsRune(newFilename, 0) {
		return fmt.Errorf("filename contains null byte")
	}

	result, err := a.db.Exec(`
		UPDATE clips
		SET filename = ?,
			content_type = CASE
				WHEN LOWER(?) LIKE '%.md' OR LOWER(?) LIKE '%.markdown' THEN ?
				ELSE content_type
			END
		WHERE id = ?`,
		newFilename, newFilename, newFilename, cliptype.MarkdownContentType, id)
	if err != nil {
		return fmt.Errorf("failed to rename clip: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check rows affected: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("clip not found")
	}

	a.emitPluginEvent("clip:renamed", map[string]interface{}{
		"id":       id,
		"filename": newFilename,
	})
	a.spawnSyncHook(func(s *SyncManager) { s.OnClipRenamed(id) })
	return nil
}

// DeleteClip deletes a clip by ID
func (a *App) DeleteClip(id int64) error {
	a.backupRestoreMu.RLock()
	var releaseRestore func()
	releaseRestore = func() {
		a.backupRestoreMu.RUnlock()
		releaseRestore = func() {}
	}
	defer func() { releaseRestore() }()

	syncRefs := a.captureSyncClipRefsLocked([]int64{id})
	// Get tag IDs before deleting (to clean up orphaned tags)
	rows, err := a.db.Query("SELECT tag_id FROM clip_tags WHERE clip_id = ?", id)
	if err != nil {
		return fmt.Errorf("failed to query clip tags: %w", err)
	}
	var tagIDs []int64
	for rows.Next() {
		var tagID int64
		if err := rows.Scan(&tagID); err == nil {
			tagIDs = append(tagIDs, tagID)
		}
	}
	rows.Close()

	// Explicitly delete clip_tags (don't rely on CASCADE)
	_, err = a.db.Exec("DELETE FROM clip_tags WHERE clip_id = ?", id)
	if err != nil {
		return fmt.Errorf("failed to delete clip tags: %w", err)
	}

	// Delete the clip
	_, err = a.db.Exec("DELETE FROM clips WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("failed to delete clip: %w", err)
	}
	if len(syncRefs) > 0 {
		a.spawnSyncHook(func(s *SyncManager) { s.OnClipsDeleted(syncRefs) })
	}
	// Release backupRestoreMu before orphan cleanup and plugin events (re-entrancy).
	releaseRestore()

	if err := a.deleteTempFilesForClipIDs([]int64{id}); err != nil {
		log.Printf("Warning: failed to clean temp file for clip %d: %v", id, err)
	}

	// Clean up orphaned tags
	for _, tagID := range tagIDs {
		a.deleteTagIfOrphaned(tagID)
	}

	// Emit plugin event
	if a.pluginManager != nil {
		a.emitPluginEvent("clip:deleted", id)
	}
	return nil
}

// MergeDuplicates keeps the oldest clip with the given content_hash,
// merges tags from all duplicates onto it, deletes the duplicates,
// and updates the survivor's created_at to now.
func (a *App) MergeDuplicates(clipID int64) error {
	// Get the content_hash for this clip
	var contentHash string
	err := a.db.QueryRow("SELECT content_hash FROM clips WHERE id = ?", clipID).Scan(&contentHash)
	if err != nil {
		return fmt.Errorf("failed to get clip hash: %w", err)
	}
	if contentHash == "" {
		return fmt.Errorf("clip has no content hash")
	}

	// Find all clips with same hash, ordered by id (oldest first)
	rows, err := a.db.Query("SELECT id FROM clips WHERE content_hash = ? ORDER BY id ASC", contentHash)
	if err != nil {
		return fmt.Errorf("failed to find duplicates: %w", err)
	}
	var allIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err == nil {
			allIDs = append(allIDs, id)
		}
	}
	rows.Close()

	if len(allIDs) < 2 {
		return nil // No duplicates
	}

	survivorID := allIDs[0] // Oldest
	duplicateIDs := allIDs[1:]

	// Lock order invariant: acquire backupRestoreMu.RLock() BEFORE opening SQLite tx
	// and capture sync refs BEFORE tx opens so SetMaxOpenConns(1) never deadlocks.
	a.backupRestoreMu.RLock()
	var releaseRestore func()
	releaseRestore = func() {
		a.backupRestoreMu.RUnlock()
		releaseRestore = func() {}
	}
	defer func() { releaseRestore() }()

	syncRefs := a.captureSyncClipRefsLocked(duplicateIDs)

	tx, err := a.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Merge tags from all duplicates to survivor
	for _, dupID := range duplicateIDs {
		_, err := tx.Exec(`
			INSERT OR IGNORE INTO clip_tags (clip_id, tag_id)
			SELECT ?, tag_id FROM clip_tags WHERE clip_id = ?
		`, survivorID, dupID)
		if err != nil {
			return fmt.Errorf("failed to merge tags from clip %d: %w", dupID, err)
		}
	}

	// Enforce tree exclusivity on the survivor's merged tags.
	// The INSERT OR IGNORE above may have added tags from the same tree
	// that the survivor already had a tag in.
	{
		rows, err := tx.Query(`
			SELECT ct.tag_id, t.name FROM clip_tags ct
			INNER JOIN tags t ON ct.tag_id = t.id
			WHERE ct.clip_id = ?
			ORDER BY ct.rowid ASC`, survivorID)
		if err != nil {
			return fmt.Errorf("failed to query survivor tags: %w", err)
		}
		seenRoots := map[string]bool{}
		var removeTagIDs []int64
		for rows.Next() {
			var tagID int64
			var tagName string
			if err := rows.Scan(&tagID, &tagName); err != nil {
				rows.Close()
				return fmt.Errorf("failed to scan survivor tag: %w", err)
			}
			root := getRootTagName(tagName)
			if seenRoots[root] {
				removeTagIDs = append(removeTagIDs, tagID)
			} else {
				seenRoots[root] = true
			}
		}
		rows.Close()
		for _, tagID := range removeTagIDs {
			tx.Exec("DELETE FROM clip_tags WHERE clip_id = ? AND tag_id = ?", survivorID, tagID)
		}
	}

	// Delete clip_tags for duplicates
	for _, dupID := range duplicateIDs {
		tx.Exec("DELETE FROM clip_tags WHERE clip_id = ?", dupID)
	}

	// Delete duplicate clips
	for _, dupID := range duplicateIDs {
		tx.Exec("DELETE FROM clips WHERE id = ?", dupID)
	}

	// Update survivor's created_at to now (moves to top)
	tx.Exec("UPDATE clips SET created_at = CURRENT_TIMESTAMP WHERE id = ?", survivorID)

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit merge: %w", err)
	}
	a.spawnSyncHook(func(s *SyncManager) {
		if len(syncRefs) > 0 {
			s.OnClipsDeleted(syncRefs)
		}
		s.OnClipTagsChanged(survivorID)
	})
	releaseRestore()

	// Clean temp files for deleted clips
	if err := a.deleteTempFilesForClipIDs(duplicateIDs); err != nil {
		log.Printf("Warning: failed to clean temp files for merged clips: %v", err)
	}

	// Emit plugin events
	if a.pluginManager != nil {
		for _, dupID := range duplicateIDs {
			a.emitPluginEvent("clip:deleted", dupID)
		}
	}

	return nil
}

// The hash index groups copies in order and supplies every field in the
// summary. A table lookup for MIN(filename) would walk past every blob.
const duplicateGroupsSQL = `
	SELECT content_hash, MIN(filename), MIN(content_type), COUNT(*), MIN(id)
	FROM clips INDEXED BY ` + clipHashIndex + `
	WHERE content_hash != ''
	GROUP BY content_hash HAVING COUNT(*) > 1
	ORDER BY content_hash`

// GetDuplicateGroups returns all groups of clips that share the same content hash.
func (a *App) GetDuplicateGroups() ([]DuplicateGroup, error) {
	rows, err := a.db.Query(duplicateGroupsSQL)
	if err != nil {
		return nil, fmt.Errorf("failed to query duplicate groups: %w", err)
	}
	defer rows.Close()

	groups := []DuplicateGroup{}
	var g DuplicateGroup
	var filename sql.NullString
	for rows.Next() {
		if err := rows.Scan(&g.ContentHash, &filename, &g.ContentType, &g.Count, &g.OldestID); err != nil {
			return nil, fmt.Errorf("failed to read duplicate group: %w", err)
		}
		g.Filename = filename.String
		groups = append(groups, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Keep the index's hash order for ties. Sorting the summaries in place
	// avoids making a second copy in a temporary SQLite B-tree.
	slices.SortStableFunc(groups, func(x, y DuplicateGroup) int {
		return cmp.Compare(y.Count, x.Count)
	})
	return groups, nil
}

// DeduplicateAll merges all duplicate groups, keeping the oldest clip in each group
func (a *App) DeduplicateAll() (int, error) {
	groups, err := a.GetDuplicateGroups()
	if err != nil {
		return 0, err
	}

	totalRemoved := 0
	for _, group := range groups {
		err := a.MergeDuplicates(group.OldestID)
		if err != nil {
			log.Printf("Warning: failed to merge group %s: %v", group.ContentHash, err)
			continue
		}
		totalRemoved += group.Count - 1
	}

	return totalRemoved, nil
}

// ToggleArchive toggles the archived status of a clip
func (a *App) ToggleArchive(id int64) error {
	_, err := a.db.Exec("UPDATE clips SET is_archived = NOT is_archived WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("failed to toggle archive: %w", err)
	}

	// Emit plugin event
	if a.pluginManager != nil {
		// Get current archived state after toggle
		var isArchived int
		a.db.QueryRow("SELECT is_archived FROM clips WHERE id = ?", id).Scan(&isArchived)
		if isArchived == 1 {
			a.emitPluginEvent("clip:archived", map[string]interface{}{
				"id": id,
			})
		} else {
			a.emitPluginEvent("clip:unarchived", map[string]interface{}{
				"id": id,
			})
		}
	}

	a.spawnSyncHook(func(s *SyncManager) { s.OnClipArchiveChanged([]int64{id}) })
	return nil
}

// CancelExpiration removes the expiration for a clip
func (a *App) CancelExpiration(id int64) error {
	_, err := a.db.Exec("UPDATE clips SET expires_at = NULL WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("failed to cancel expiration: %w", err)
	}
	a.spawnSyncHook(func(s *SyncManager) { s.OnClipExpirationChanged([]int64{id}) })
	return nil
}

// SetExpiration sets the expiration for a clip
func (a *App) SetExpiration(id int64, minutes int) error {
	if minutes <= 0 {
		return fmt.Errorf("expiration minutes must be positive")
	}
	expiresAt := expiryTimestamp(minutes)
	_, err := a.db.Exec("UPDATE clips SET expires_at = ? WHERE id = ?", expiresAt, id)
	if err != nil {
		return fmt.Errorf("failed to set expiration: %w", err)
	}
	a.spawnSyncHook(func(s *SyncManager) { s.OnClipExpirationChanged([]int64{id}) })
	return nil
}

// --- Tag Methods ---

// CreateTag creates a new tag with auto-assigned color
func (a *App) CreateTag(name string) (*Tag, error) {
	var err error
	name, err = validateTagName(name)
	if err != nil {
		return nil, err
	}

	// Use transaction to prevent race condition in color assignment. The
	// ancestor checks read before the first insert, hence beginWriteTx.
	tx, err := beginWriteTx(a.db, "tags")
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Auto-create any missing ancestor tags (e.g. "work" and "work/client1"
	// for "work/client1/projectABC").
	ancestors := getAncestorTagNames(name)
	var createdAncestors []Tag
	for _, ancestor := range ancestors {
		// Check if ancestor already exists
		var exists bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM tags WHERE name = ?)", ancestor).Scan(&exists); err != nil {
			return nil, fmt.Errorf("failed to check ancestor tag %q: %w", ancestor, err)
		}
		if exists {
			continue
		}

		// Determine color: inherit from nearest existing ancestor, or use palette rotation
		color := a.pickColorForTag(tx, ancestor)

		result, err := tx.Exec("INSERT INTO tags (name, color) VALUES (?, ?)", ancestor, color)
		if err != nil {
			// Race: someone else created it between our check and insert
			if strings.Contains(err.Error(), "UNIQUE") {
				continue
			}
			return nil, fmt.Errorf("failed to create ancestor tag %q: %w", ancestor, err)
		}
		id, _ := result.LastInsertId()
		createdAncestors = append(createdAncestors, Tag{ID: id, Name: ancestor, Color: color, Count: 0})
	}

	// Now create the requested tag itself
	color := a.pickColorForTag(tx, name)

	result, err := tx.Exec("INSERT INTO tags (name, color) VALUES (?, ?)", name, color)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, fmt.Errorf("tag already exists: %s", name)
		}
		return nil, fmt.Errorf("failed to create tag: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("failed to get tag ID: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	// Emit events for auto-created ancestors first, then for the requested
	// tag. The runtime event refreshes the frontend's tag cache: tags created
	// by plugins, the REST API or a followed share never pass through it.
	for _, anc := range createdAncestors {
		a.emitPluginEvent("tag:created", map[string]interface{}{
			"id":    anc.ID,
			"name":  anc.Name,
			"color": anc.Color,
		})
		a.emitEvent("tag:created", map[string]any{"id": anc.ID, "name": anc.Name, "color": anc.Color})
	}
	a.emitPluginEvent("tag:created", map[string]interface{}{
		"id":    id,
		"name":  name,
		"color": color,
	})
	a.emitEvent("tag:created", map[string]any{"id": id, "name": name, "color": color})
	a.spawnSyncHook(func(s *SyncManager) {
		for _, anc := range createdAncestors {
			s.OnTagCreated(anc.Name, anc.Color)
		}
		s.OnTagCreated(name, color)
	})

	return &Tag{
		ID:    id,
		Name:  name,
		Color: color,
		Count: 0,
	}, nil
}

// pickColorForTag determines the color for a new tag. It walks up the
// ancestor chain looking for an existing tag whose color can be inherited.
// If no ancestor exists, it falls back to palette rotation based on current
// tag count.  The lookup uses the provided transaction.
func (a *App) pickColorForTag(tx *sql.Tx, name string) string {
	// Walk ancestors from nearest to root, looking for an existing tag color.
	// One that is not a valid color is not passed on (see tagColorPattern).
	parent := getParentTagName(name)
	for parent != "" {
		var color string
		err := tx.QueryRow("SELECT color FROM tags WHERE name = ?", parent).Scan(&color)
		if err == nil && isValidTagColor(color) {
			return color
		}
		parent = getParentTagName(parent)
	}

	// No ancestor found — use palette rotation
	var count int
	if err := tx.QueryRow("SELECT COUNT(*) FROM tags").Scan(&count); err != nil {
		// Fallback to first color on error
		return tagColors[0]
	}
	return tagColors[count%len(tagColors)]
}

// UpdateTag updates a tag's name and/or color
//
// An empty name keeps the current one and an empty color keeps the current
// color, both resolved inside the transaction: `mp tag update` sends only
// what it changes, and the folder views rename without a color, so neither
// writes back a stale copy of the field it is not changing.
func (a *App) UpdateTag(id int64, name, color string) error {
	name = strings.TrimSpace(name)
	if name != "" {
		if len(name) > maxTagNameLength {
			return fmt.Errorf("tag name too long (max %d characters)", maxTagNameLength)
		}

		// Reserve "_api" as a path segment — used by tag serve JSON API.
		// Also reject empty path segments (leading/trailing/consecutive slashes).
		for _, seg := range strings.Split(name, "/") {
			if strings.TrimSpace(seg) == "" {
				return fmt.Errorf("tag name contains empty path segment")
			}
			if seg == "_api" {
				return fmt.Errorf("tag name contains reserved segment '_api'")
			}
		}
	}
	if color != "" && !isValidTagColor(color) {
		return fmt.Errorf("invalid tag color %q: use a hex color such as #3B82F6", color)
	}

	// Which tags are served, read before the write lock: ServeManager's lock
	// can be held for a server's whole shutdown, and waiting on it while
	// holding SQLite's write lock would stall every other writer. The snapshot
	// is checked below against the name the transaction reads.
	var served []ServeInfo
	if a.serveManager != nil && name != "" {
		served = a.serveManager.GetStatus()
	}

	// Lock order invariant: take backupRestoreMu.RLock() BEFORE SQLite write lock.
	a.backupRestoreMu.RLock()
	var releaseRestore func()
	releaseRestore = func() {
		a.backupRestoreMu.RUnlock()
		releaseRestore = func() {}
	}
	defer func() { releaseRestore() }()

	// Reads the old name before renaming, hence beginWriteTx.
	tx, err := beginWriteTx(a.db, "tags")
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Fetch the old name so we can cascade rename descendants
	var oldName, oldColor string
	err = tx.QueryRow("SELECT name, COALESCE(color, '') FROM tags WHERE id = ?", id).Scan(&oldName, &oldColor)
	if err != nil {
		return fmt.Errorf("tag not found")
	}

	if name == "" {
		name = oldName
	}
	if color == "" {
		color = oldColor
	}
	if name == oldName && color == oldColor {
		return nil // nothing changes, so nothing to announce
	}
	if strings.HasPrefix(name, oldName+"/") {
		return fmt.Errorf("cannot move tag %q into its own subtree", oldName)
	}
	// Checked only for a new name: a tag named before these checks existed
	// can still be recolored while its own name is passed back.
	if name != oldName {
		if err := checkTagNameText(name); err != nil {
			return err
		}
	}
	// Check if any tag in the subtree is currently served. ServeManager
	// caches tag names, so renames break the server's path resolution. The
	// name checked is the one this transaction read and will rename.
	if name != oldName {
		if s := servedInSubtree(served, oldName); s != "" {
			return fmt.Errorf("cannot rename: tag %q in this subtree is currently served. Stop the server first.", s)
		}
		if err := checkTagRenameSyncOverlapTx(tx, oldName, name); err != nil {
			return err
		}
	}

	_, err = tx.Exec("UPDATE tags SET name = ?, color = ? WHERE id = ?", name, color, id)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return fmt.Errorf("tag name already exists: %s", name)
		}
		return fmt.Errorf("failed to update tag: %w", err)
	}

	// Rows the exclusivity pass below drops, announced after the commit.
	var dropped []clipTagRemoval

	// After updating the tag itself, cascade rename descendants. The renamed
	// row is excluded by id: under its new name it can match its own old
	// prefix only if it moved into its own subtree, which is refused above.
	if oldName != name {
		newPrefix := name + "/"
		// RETURNING collects exactly the rows this rename moved. Selecting the
		// moved set by the new name instead would also take in tags already
		// under the destination (an orphan x/b/z whose x/b was deleted), and
		// those would then survive the exclusivity pass below.
		descRows, err := tx.Query(`UPDATE tags SET name = ? || SUBSTR(name, length(?) + 2) WHERE `+underTagSQL("name")+` AND id != ? RETURNING id`,
			newPrefix, oldName, oldName, oldName, id)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				return fmt.Errorf("tag rename conflicts with an existing tag")
			}
			return fmt.Errorf("failed to rename descendant tags: %w", err)
		}
		movedIDs := []int64{id}
		for descRows.Next() {
			var movedID int64
			if err := descRows.Scan(&movedID); err != nil {
				descRows.Close()
				return fmt.Errorf("failed to rename descendant tags: %w", err)
			}
			movedIDs = append(movedIDs, movedID)
		}
		if err := descRows.Err(); err != nil {
			descRows.Close()
			if strings.Contains(err.Error(), "UNIQUE") {
				return fmt.Errorf("tag rename conflicts with an existing tag")
			}
			return fmt.Errorf("failed to rename descendant tags: %w", err)
		}
		if err := descRows.Close(); err != nil {
			return fmt.Errorf("failed to rename descendant tags: %w", err)
		}

		// A move into another root tree can leave a clip holding a tag of
		// the moved subtree and another tag already in the destination tree
		// (a/b + x, then a/b -> x/b). Within one tree a move cannot add a
		// second tag, so only a root change needs the cleanup.
		if newRoot := getRootTagName(name); newRoot != getRootTagName(oldName) {
			if dropped, err = dropOtherTagsInTreeForMoved(tx, movedIDs, newRoot); err != nil {
				return fmt.Errorf("failed to enforce tree exclusivity: %w", err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit tag update: %w", err)
	}
	a.spawnSyncHook(func(s *SyncManager) { s.OnTagUpdated(id, oldName, name, color) })
	releaseRestore()

	// Emit plugin event
	a.emitPluginEvent("tag:updated", map[string]interface{}{
		"id":    id,
		"name":  name,
		"color": color,
	})
	a.announceClipTagRemovals(dropped)

	// Emit Wails runtime event so the frontend can re-resolve folder-view state.
	a.emitEvent("tag:updated", map[string]any{
		"id":       id,
		"old_name": oldName,
		"new_name": name,
	})

	return nil
}

// DeleteTag deletes a tag using a three-phase flow:
//  1. Preconditions check (read-only) — refuse if blocked (e.g., active follow).
//  2. SQL transaction — null watched_folders auto_tag_id, remove from hidden
//     list, delete the row. FK cascades handle clip_tags, api_keys (SET NULL
//     + trigger auto-revoke), shares (CASCADE).
//  3. Post-commit runtime cleanup — stop in-memory share publication + serve
//     server. Failures here are logged; the orphan-rows tool is the backstop.
func (a *App) DeleteTag(id int64) error {
	// Fetch name up front for event payloads and error messages.
	var name string
	if err := a.db.QueryRow(`SELECT name FROM tags WHERE id = ?`, id).Scan(&name); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("tag not found")
		}
		return fmt.Errorf("lookup tag: %w", err)
	}

	// Phase 1: preconditions
	blockers, err := a.checkTagReferencePreconditions(id)
	if err != nil {
		return fmt.Errorf("check preconditions: %w", err)
	}
	if len(blockers) > 0 {
		return fmt.Errorf("cannot delete tag: %s", blockers[0])
	}

	// Phase 2: SQL transaction (backupRestoreMu.RLock BEFORE SQLite tx).
	a.backupRestoreMu.RLock()
	var releaseRestore func()
	releaseRestore = func() {
		a.backupRestoreMu.RUnlock()
		releaseRestore = func() {}
	}
	defer func() { releaseRestore() }()

	tx, err := a.db.Begin()
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`UPDATE watched_folders SET auto_tag_id = NULL WHERE auto_tag_id = ?`, id); err != nil {
		if !isSQLiteNoSuchTable(err) {
			return fmt.Errorf("null auto_tag_id: %w", err)
		}
		// Missing table: no watch folders to update (tolerate minimal test schemas).
	}

	// Update hidden list inside the transaction (tx-aware read + write so
	// nothing escapes the snapshot).
	hiddenIDs, herr := getHiddenTagsTx(tx)
	if herr != nil {
		return fmt.Errorf("get hidden tags: %w", herr)
	}
	filtered := make([]int64, 0, len(hiddenIDs))
	for _, h := range hiddenIDs {
		if h != id {
			filtered = append(filtered, h)
		}
	}
	if len(filtered) != len(hiddenIDs) {
		if err := setHiddenTagsTx(tx, filtered); err != nil {
			return fmt.Errorf("update hidden_tags: %w", err)
		}
	}

	if _, err := tx.Exec(`DELETE FROM tags WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete tag row: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	a.spawnSyncHook(func(s *SyncManager) { s.OnSubtagDeleted(name) })
	releaseRestore()

	// Phase 3: post-commit runtime cleanup (best-effort, guarded).
	//
	// StopShare is no-op-safe after Task 4's Step 3a fix: it only emits
	// the event when there was an actual publication to stop.
	// StopServing errors on a non-served tag, so guard with IsServing.
	if a.shareManager != nil {
		if err := a.shareManager.StopShare(id); err != nil {
			log.Printf("DeleteTag: StopShare(%d) failed (best-effort): %v", id, err)
		}
	}
	if a.serveManager != nil && a.serveManager.IsServing(id) {
		if err := a.serveManager.StopServing(id); err != nil {
			log.Printf("DeleteTag: StopServing(%d) failed (best-effort): %v", id, err)
		}
	}

	// Emit plugin event (unchanged name, existing handler)
	if a.pluginManager != nil {
		a.emitPluginEvent("tag:deleted", id)
	}
	// Emit Wails runtime event so the frontend can re-resolve folder view.
	a.emitEvent("tag:deleted", map[string]any{"id": id, "name": name})

	return nil
}

// MergeTagPreview summarizes the impact of a proposed merge.
type MergeTagPreview struct {
	ClipCount       int      `json:"clip_count"`
	DescendantCount int      `json:"descendant_count"`
	Blockers        []string `json:"blockers"`
	SourceName      string   `json:"source_name"`
	DestName        string   `json:"dest_name"`
}

// PreviewMergeTag returns counts + blockers without mutating anything.
func (a *App) PreviewMergeTag(sourceID, destID int64) (MergeTagPreview, error) {
	var out MergeTagPreview

	var srcName, dstName string
	if err := a.db.QueryRow(`SELECT name FROM tags WHERE id = ?`, sourceID).Scan(&srcName); err != nil {
		return out, fmt.Errorf("source tag not found: %w", err)
	}
	if err := a.db.QueryRow(`SELECT name FROM tags WHERE id = ?`, destID).Scan(&dstName); err != nil {
		return out, fmt.Errorf("destination tag not found: %w", err)
	}
	out.SourceName = srcName
	out.DestName = dstName

	out.Blockers = a.checkMergeTagPreconditions(sourceID, destID, srcName, dstName)

	if err := a.db.QueryRow(
		`SELECT COUNT(*) FROM clip_tags WHERE tag_id = ?`, sourceID,
	).Scan(&out.ClipCount); err != nil {
		return out, fmt.Errorf("count clips: %w", err)
	}

	// Descendants: tags whose name starts with "{srcName}/".
	if err := a.db.QueryRow(
		`SELECT COUNT(*) FROM tags WHERE `+underTagSQL("name"), srcName, srcName,
	).Scan(&out.DescendantCount); err != nil {
		return out, fmt.Errorf("count descendants: %w", err)
	}

	return out, nil
}

// MergeTag folds source into destination in a single transaction:
//  1. Preconditions — refuses if any blocker (see checkMergeTagPreconditions).
//  2. Reassigns all clips from source to destination with same-tree
//     exclusivity preserved (three-step SQL sequence below).
//  3. Renames every descendant of source with the prefix swap.
//  4. Migrates non-networked ID references (api_keys, watched_folders,
//     hidden list) via migrateTagReferences.
//  5. Deletes the source tag row.
//
// Clips that newly gain the destination are published to a share on it,
// exactly as BulkAddTag publishes (a shared source is refused, a shared
// destination is not).
//
// Emits tag:merged (runtime + plugin) on success.
func (a *App) MergeTag(sourceID, destID int64) error {
	// Exclude restores from the first read through the publication decision,
	// as BulkAddTag does (see backupRestoreMu's doc). That span includes the
	// precondition reads: a restore landing between them and the tx could
	// swap in a database where the source is shared, and the source delete
	// below would cascade that share away. Released before the plugin event
	// for the same re-entrancy reason as the other tag mutations.
	a.backupRestoreMu.RLock()
	restoreLockHeld := true
	releaseRestoreLock := func() {
		if restoreLockHeld {
			restoreLockHeld = false
			a.backupRestoreMu.RUnlock()
		}
	}
	defer releaseRestoreLock()

	var srcName, dstName string
	if err := a.db.QueryRow(`SELECT name FROM tags WHERE id = ?`, sourceID).Scan(&srcName); err != nil {
		return fmt.Errorf("source tag not found")
	}
	if err := a.db.QueryRow(`SELECT name FROM tags WHERE id = ?`, destID).Scan(&dstName); err != nil {
		return fmt.Errorf("destination tag not found")
	}

	blockers := a.checkMergeTagPreconditions(sourceID, destID, srcName, dstName)
	if len(blockers) > 0 {
		return fmt.Errorf("cannot merge: %s", blockers[0])
	}

	// Destination root = first path segment.
	destRoot := dstName
	if idx := strings.Index(dstName, "/"); idx >= 0 {
		destRoot = dstName[:idx]
	}

	tx, err := a.db.Begin()
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()

	// Reassignment enforces same-tree exclusivity (matches AddTagToClip /
	// removeSameTreeTags). Order matters: insert destination first, then
	// clean sibling tags in dest's root tree anchored on SOURCE (so
	// unrelated clips that happen to hold destination stay untouched),
	// then delete any leftover source rows.
	//
	// (2a) Insert destination for every clip that currently has source,
	// collecting the clips that genuinely gained it. OR IGNORE skips a clip
	// that already held destination and RETURNING reports only the rows
	// actually inserted, so these are exactly the arrivals to publish — a clip
	// already in a shared destination was published when it got there, and
	// followers cannot dedup a second copy. Nothing below removes a
	// destination row, so every one of them survives to the commit.
	rows, err := tx.Query(`INSERT OR IGNORE INTO clip_tags(clip_id, tag_id)
		SELECT clip_id, ? FROM clip_tags WHERE tag_id = ?
		RETURNING clip_id`, destID, sourceID)
	if err != nil {
		return fmt.Errorf("reassign clip_tags: %w", err)
	}
	var newlyTagged []int64
	for rows.Next() {
		var clipID int64
		if err := rows.Scan(&clipID); err != nil {
			rows.Close()
			return fmt.Errorf("reassign clip_tags: %w", err)
		}
		newlyTagged = append(newlyTagged, clipID)
	}
	// Drained and closed before the next statement: a *sql.Tx is one
	// connection, and it cannot run another statement over open rows.
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("reassign clip_tags: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("reassign clip_tags: %w", err)
	}

	// (2b) Same-tree cleanup: for every clip THAT HAD SOURCE, remove any
	// other tag under destination's root tree (keep destination only).
	// Anchoring on source (not destination) ensures we don't accidentally
	// rewrite an unrelated clip that already happened to carry destination.
	// The source's own rows (same-root case) are left out of the
	// announcement: they go with the source, which tag:merged reports.
	cleanupRows, err := tx.Query(`DELETE FROM clip_tags
		WHERE clip_id IN (SELECT clip_id FROM clip_tags WHERE tag_id = ?)
		  AND tag_id IN (
		    SELECT id FROM tags WHERE name = ? OR `+underTagSQL("name")+`
		  )
		  AND tag_id != ?
		RETURNING clip_id, tag_id`, sourceID, destRoot, destRoot, destRoot, destID)
	if err != nil {
		return fmt.Errorf("same-tree cleanup: %w", err)
	}
	cleaned, err := scanClipTagRemovals(cleanupRows)
	if err != nil {
		return fmt.Errorf("same-tree cleanup: %w", err)
	}
	var dropped []clipTagRemoval
	for _, r := range cleaned {
		if r.tagID != sourceID {
			dropped = append(dropped, r)
		}
	}

	// (2c) Delete remaining source clip_tags rows (catches cross-root case;
	// no-op when same-root case already wiped them via 2b).
	if _, err := tx.Exec(`DELETE FROM clip_tags WHERE tag_id = ?`, sourceID); err != nil {
		return fmt.Errorf("delete old clip_tags: %w", err)
	}

	// (3) Rename descendants with prefix swap. Reuses the same SQL as
	// UpdateTag's cascade rename. RETURNING collects the moved ids for the
	// exclusivity pass below.
	newPrefix := dstName + "/"
	descRows, err := tx.Query(`UPDATE tags SET name = ? || SUBSTR(name, length(?) + 2) WHERE `+underTagSQL("name")+` RETURNING id`,
		newPrefix, srcName, srcName, srcName)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return fmt.Errorf("merge would create duplicate tag path")
		}
		return fmt.Errorf("rename descendants: %w", err)
	}
	var movedDescendants []int64
	for descRows.Next() {
		var id int64
		if err := descRows.Scan(&id); err != nil {
			descRows.Close()
			return fmt.Errorf("rename descendants: %w", err)
		}
		movedDescendants = append(movedDescendants, id)
	}
	if err := descRows.Err(); err != nil {
		descRows.Close()
		if strings.Contains(err.Error(), "UNIQUE") {
			return fmt.Errorf("merge would create duplicate tag path")
		}
		return fmt.Errorf("rename descendants: %w", err)
	}
	if err := descRows.Close(); err != nil {
		return fmt.Errorf("rename descendants: %w", err)
	}

	// (3b) A clip tagged with a source descendant (a/b/c) now carries x/c;
	// if it also held another tag in destination's tree (x/y) it has two.
	// (2b) only covered clips holding the source itself. The moved tag wins.
	if len(movedDescendants) > 0 {
		descDropped, err := dropOtherTagsInTreeForMoved(tx, movedDescendants, destRoot)
		if err != nil {
			return fmt.Errorf("same-tree cleanup for descendants: %w", err)
		}
		dropped = append(dropped, descDropped...)
	}

	// (4) Migrate non-networked references.
	if err := a.migrateTagReferences(tx, sourceID, destID); err != nil {
		return fmt.Errorf("migrate references: %w", err)
	}

	// (5) Delete the source row.
	if _, err := tx.Exec(`DELETE FROM tags WHERE id = ?`, sourceID); err != nil {
		return fmt.Errorf("delete source: %w", err)
	}

	// Publication follows BulkAddTag step for step; its comments carry the
	// full reasoning. One operation-level admission is taken before the
	// commit, so a restore starting after the commit is pinned until every
	// arrival's hook is registered; each per-clip admission is adopted from it
	// rather than taken through the gate again, which a restore suspending
	// the gate meanwhile would refuse. A refusal skips only the publication —
	// the merge still commits.
	opAdmitted := len(newlyTagged) > 0 && a.tryAddShareHook()

	if err := tx.Commit(); err != nil {
		if opAdmitted {
			a.shareHookWG.Done()
		}
		return fmt.Errorf("commit: %w", err)
	}

	suppressed := len(newlyTagged)
	if opAdmitted {
		suppressed = 0
		for _, clipID := range newlyTagged {
			if !a.adoptShareHookAdmission() {
				// Only Shutdown's close refuses an adoption, and it never
				// reopens; count the rest and log once.
				suppressed++
				continue
			}
			a.spawnAdmittedShareHook(clipID, destID, "MergeTag")
		}
		a.shareHookWG.Done()
	}
	if suppressed > 0 {
		log.Printf("share: publication hooks closed or suspended (shutdown/restore); suppressed %d hook(s) under tag %d (MergeTag)", suppressed, destID)
	}

	a.spawnSyncHook(func(s *SyncManager) { s.OnTagUpdated(sourceID, srcName, dstName, "") })

	// The coherent span ends here: the tx committed and every hook is
	// registered. Release before the plugin event (re-entrancy).
	releaseRestoreLock()

	// Emit events.
	if a.pluginManager != nil {
		a.emitPluginEvent("tag:merged", map[string]interface{}{
			"source_id": sourceID, "dest_id": destID,
			"source_name": srcName, "dest_name": dstName,
		})
	}
	a.announceClipTagRemovals(dropped)
	a.emitEvent("tag:merged", map[string]any{
		"source_id": sourceID, "dest_id": destID,
		"source_name": srcName, "dest_name": dstName,
	})

	return nil
}

// candidateEmptyTagsQuery selects tag ids/names that currently have no clips,
// no descendant tags, and are not pinned by active follows or two-way syncs.
var candidateEmptyTagsQuery = `
	SELECT t.id, t.name, t.color
	FROM tags t
	LEFT JOIN clip_tags ct ON ct.tag_id = t.id
	WHERE NOT EXISTS (
		SELECT 1 FROM tags children
		WHERE ` + underTagColSQL("children.name", "t.name") + `
	)
	AND NOT EXISTS (SELECT 1 FROM follows f WHERE f.local_tag_id = t.id)
	AND NOT EXISTS (SELECT 1 FROM syncs s WHERE s.local_tag_id = t.id)
	GROUP BY t.id
	HAVING COUNT(ct.clip_id) = 0
	ORDER BY t.name
`

// removeEmptyTagsMaxPasses caps the iterative cascade — real depth is bounded
// by the tag tree height; the cap only exists to stop pathological loops.
const removeEmptyTagsMaxPasses = 1024

// GetRemovableEmptyTags returns the full list of tags that would be deleted
// by a call to RemoveEmptyTags, in the order they would be removed.
//
// The iterative cascade (a parent that becomes childless after its
// leaf-children are pruned) is simulated inside a transaction that is rolled
// back before returning, so this call is side-effect free and its result
// exactly matches what RemoveEmptyTags will delete.
func (a *App) GetRemovableEmptyTags() ([]Tag, error) {
	// The simulation queries before each delete, so it needs the write lock
	// up front like any read-then-write transaction (see beginWriteTx).
	tx, err := beginWriteTx(a.db, "tags")
	if err != nil {
		return nil, fmt.Errorf("failed to begin dry-run transaction: %w", err)
	}
	defer tx.Rollback()

	var out []Tag
	for pass := 0; pass < removeEmptyTagsMaxPasses; pass++ {
		rows, err := tx.Query(candidateEmptyTagsQuery)
		if err != nil {
			return nil, fmt.Errorf("failed to query empty tags: %w", err)
		}
		var pending []Tag
		for rows.Next() {
			var t Tag
			if err := rows.Scan(&t.ID, &t.Name, &t.Color); err != nil {
				rows.Close()
				return nil, err
			}
			pending = append(pending, t)
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		if len(pending) == 0 {
			return out, nil
		}
		for _, t := range pending {
			if _, err := tx.Exec("DELETE FROM tags WHERE id = ?", t.ID); err != nil {
				return nil, fmt.Errorf("failed to simulate delete for tag %d: %w", t.ID, err)
			}
			out = append(out, t)
		}
	}
	return out, fmt.Errorf("remove empty tags exceeded %d passes", removeEmptyTagsMaxPasses)
}

// RemoveEmptyTags deletes tags that have no clips and no descendant tags.
// Iterates until stable, so parents that become childless after their
// leaf-children are pruned are also removed in the same pass.
//
// Returns the total number of tags deleted. Use GetRemovableEmptyTags for a
// side-effect-free preview of what this method will remove.
func (a *App) RemoveEmptyTags() (int, error) {
	total := 0
	for pass := 0; pass < removeEmptyTagsMaxPasses; pass++ {
		rows, err := a.db.Query(candidateEmptyTagsQuery)
		if err != nil {
			return total, fmt.Errorf("failed to query empty tags: %w", err)
		}
		var ids []int64
		for rows.Next() {
			var id int64
			var name, color string
			if err := rows.Scan(&id, &name, &color); err != nil {
				rows.Close()
				return total, err
			}
			ids = append(ids, id)
		}
		if err := rows.Close(); err != nil {
			return total, err
		}
		if len(ids) == 0 {
			return total, nil
		}
		// Call DeleteTag so share cleanup and plugin events fire.
		for _, id := range ids {
			if err := a.DeleteTag(id); err != nil {
				return total, fmt.Errorf("failed to delete tag %d: %w", id, err)
			}
			total++
		}
	}
	return total, fmt.Errorf("remove empty tags exceeded %d passes", removeEmptyTagsMaxPasses)
}

// GetTags retrieves all tags with usage counts
func (a *App) GetTags() ([]Tag, error) {
	return a.tagsWithCounts(nil)
}

// Count each tag's memberships directly in idx_clip_tags_tag. This lets
// SQLite walk the name index in display order without grouping and sorting
// the joined rows. A parent limits the result to its strict descendants.
func (a *App) tagsWithCounts(parent *string) ([]Tag, error) {
	query := `
		SELECT t.id, t.name, t.color,
		       (SELECT COUNT(*) FROM clip_tags ct WHERE ct.tag_id = t.id)
		FROM tags t`
	var args []any
	if parent != nil {
		query += " WHERE " + underTagSQL("t.name")
		args = []any{*parent, *parent}
	}
	rows, err := a.db.Query(query+" ORDER BY t.name", args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query tags: %w", err)
	}
	defer rows.Close()

	tags := []Tag{}
	for rows.Next() {
		var tag Tag
		if err := rows.Scan(&tag.ID, &tag.Name, &tag.Color, &tag.Count); err != nil {
			log.Printf("Failed to scan tag: %v", err)
			continue
		}
		tags = append(tags, tag)
	}

	return tags, rows.Err()
}

// AddTagToClip adds a tag to a clip
func (a *App) AddTagToClip(clipID, tagID int64) error {
	return a.addTagToClip(clipID, tagID, false, nil)
}

// errRestoredSinceInsert refuses to tag a clip an upload inserted before a
// restore replaced the library: that clip is gone, and its id names whatever
// restored row now holds it.
var errRestoredSinceInsert = errors.New("a backup restore replaced the library after this clip was inserted; not tagging")

// currentRestoreEpoch reads restoreEpoch for an upload about to insert a clip
// it will tag. Read before the insert, not after: a restore landing between
// the insert and a later read would hand back the new epoch, and the tag would
// go onto a restored clip.
func (a *App) currentRestoreEpoch() uint64 {
	a.backupRestoreMu.RLock()
	defer a.backupRestoreMu.RUnlock()
	return a.restoreEpoch
}

// addTagToNewClip is AddTagToClip for a clip the caller just inserted, with
// epoch read by currentRestoreEpoch before that insert. It refuses with
// errRestoredSinceInsert when a restore ran in between.
func (a *App) addTagToNewClip(clipID, tagID int64, epoch uint64) error {
	return a.addTagToClip(clipID, tagID, false, &epoch)
}

// addTagToClip is AddTagToClip. With yieldToPlacement set, a clip already
// filed at tagID or anywhere beneath it is left exactly where it is and the
// call succeeds having changed nothing (see addTagToClipFromPlugin). With
// epoch set, it refuses if a restore has run since (see addTagToNewClip).
func (a *App) addTagToClip(clipID, tagID int64, yieldToPlacement bool, epoch *uint64) error {
	// Exclude restores for the whole span from tx.Begin through the hook
	// decision (see backupRestoreMu's doc): the mutation either completes
	// entirely before a restore starts or begins entirely after it ends, so it
	// can neither tag a restored row under a stale id nor commit into the
	// window where hooks are suspended and its publication would be silently
	// lost. Released before the plugin event — Lua tags.add_to_clip re-enters
	// this function, and a recursive RLock deadlocks the moment a restore's
	// Lock() queues between the two acquisitions.
	a.backupRestoreMu.RLock()
	restoreLockHeld := true
	releaseRestoreLock := func() {
		if restoreLockHeld {
			restoreLockHeld = false
			a.backupRestoreMu.RUnlock()
		}
	}
	defer releaseRestoreLock()

	if epoch != nil && *epoch != a.restoreEpoch {
		return errRestoredSinceInsert
	}

	// The exclusivity delete and the insert that replaces it are one unit: a
	// failure between them would leave the clip stripped of its old tag and
	// without the new one, or (when the delete failed and was ignored) holding
	// two tags from the same tree. removeSameTreeTags reads before it deletes,
	// so the write lock is taken up front (see beginWriteTx) — otherwise any
	// concurrent writer, such as the previous upload's share emission, fails
	// this call outright and the clip never lands in its folder.
	tx, err := beginWriteTx(a.db, "clip_tags")
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Decided inside the write transaction, so the placement yielded to is the
	// clip's current one, not one read before a concurrent move landed. Nothing
	// is written, so there is nothing to publish or announce either.
	if yieldToPlacement {
		filed, err := clipFiledAtOrUnder(tx, clipID, tagID)
		if err != nil {
			return fmt.Errorf("failed to read placement of clip %d for tag %d: %w", clipID, tagID, err)
		}
		if filed {
			return nil
		}
	}

	// Enforce tree exclusivity: a clip can only have one tag per root tree.
	// Adding a/b/d removes any existing tags under the same root (a, a/b, a/b/c, etc.)
	if err := removeSameTreeTags(tx, clipID, tagID); err != nil {
		return fmt.Errorf("failed to enforce tree exclusivity for clip %d tag %d: %w", clipID, tagID, err)
	}

	res, err := tx.Exec("INSERT OR IGNORE INTO clip_tags (clip_id, tag_id) VALUES (?, ?)", clipID, tagID)
	if err != nil {
		return fmt.Errorf("failed to add tag to clip: %w", err)
	}
	// OR IGNORE makes a re-add of an already-present tag a no-op, so
	// RowsAffected distinguishes a genuine new association from a repeat.
	// removeSameTreeTags above never deletes tagID itself, so a repeat stays
	// a repeat here.
	newlyTagged := false
	if n, rerr := res.RowsAffected(); rerr == nil && n > 0 {
		newlyTagged = true
	}

	// Take the publication admission BEFORE the commit, not after it. The
	// admission is what a restore's drain waits on, so anything outside it is a
	// window in which a restore can run to completion: committing first left
	// this call free to stall between the commit and the admission, watch a
	// full RestoreBackup drain a WaitGroup it had not joined, and then publish
	// clipID/tagID against the rebuilt manager — where those ids name restored
	// rows, i.e. entirely unrelated content fanned out into a restored share.
	// Admitting first pins any restore that starts after the commit until this
	// call's publication decision is finished.
	//
	// newlyTagged is already known here (RowsAffected ran inside the tx), so the
	// admission is taken only when there is something to publish; the no-op
	// re-add path never touches the WaitGroup at all.
	//
	// A refusal means shutdown closed the gate or a restore has it suspended.
	// The tag operation still commits — user data must never fail because
	// sharing is quiescing — and only the publication is skipped.
	admitted := newlyTagged && a.tryAddShareHook()

	// Everything below observes committed state: the plugin event announces a
	// durable association, and the share hook re-reads the clip from the DB.
	if err := tx.Commit(); err != nil {
		if admitted {
			a.shareHookWG.Done()
		}
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	// Share hook — if the tag JUST added matches an active publication, fan the
	// clip out to connected followers. This handles the case where a clip is
	// tagged into a shared folder after initial upload.
	//
	// Only the newly-added tag is passed, never the clip's whole tag set:
	// otherwise adding an unrelated tag to a clip that already carries a shared
	// tag would re-match that publication and re-publish the entire clip, which
	// followers ingest as a brand-new clip they cannot dedup.
	//
	// This runs before the plugin event, and the ordering is load-bearing now
	// that the admission spans the commit: EmitEvent runs Lua handlers
	// synchronously and can take arbitrarily long, and an admission held across
	// one could outlast a restore's bounded drain — which is exactly the
	// corruption above, re-entered through the timeout path. The publication
	// goroutine already ran concurrently with the handlers, so nothing that
	// observed the old order can tell the difference.
	//
	// spawnAdmittedShareHook consumes the admission on every path it takes.
	if admitted {
		a.spawnAdmittedShareHook(clipID, tagID, "AddTagToClip")
	} else if newlyTagged {
		log.Printf("share: publication hooks closed or suspended (shutdown/restore); suppressed hook for clip %d under tag %d (AddTagToClip)", clipID, tagID)
	}

	// The coherent span ends here: the tx committed and the hook decision is
	// made. Release before the plugin event (re-entrancy — see the RLock above).
	releaseRestoreLock()

	// Announce only an association that is new. A plugin's tags.add_to_clip
	// lands here, and the event it emits is delivered back to that plugin once
	// its handler returns, so a re-add that changed nothing must stay silent:
	// otherwise a handler that idempotently re-adds a tag on tag:added_to_clip
	// triggers itself forever. The exclusivity removals above never announced
	// themselves, so a move within a tree remains one added event.
	if newlyTagged && a.pluginManager != nil {
		a.emitPluginEvent("tag:added_to_clip", map[string]interface{}{
			"tag_id":  tagID,
			"clip_id": clipID,
		})
	}

	return nil
}

// clipFiledAtOrUnder reports whether the clip carries tagID itself or any
// descendant of it — whether it already sits somewhere inside tagID's folder.
// Descent is by path segment (isDescendantOf), so "screenshots/x" is not under
// "screenshot".
func clipFiledAtOrUnder(tx *sql.Tx, clipID, tagID int64) (bool, error) {
	var tagName string
	if err := tx.QueryRow("SELECT name FROM tags WHERE id = ?", tagID).Scan(&tagName); err != nil {
		return false, err
	}
	rows, err := tx.Query(`
		SELECT t.id, t.name FROM clip_tags ct
		INNER JOIN tags t ON t.id = ct.tag_id
		WHERE ct.clip_id = ?`, clipID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return false, err
		}
		if id == tagID || isDescendantOf(name, tagName) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// RemoveTagFromClip removes a tag from a clip
func (a *App) RemoveTagFromClip(clipID, tagID int64) error {
	res, err := a.db.Exec("DELETE FROM clip_tags WHERE clip_id = ? AND tag_id = ?", clipID, tagID)
	if err != nil {
		return fmt.Errorf("failed to remove tag from clip: %w", err)
	}

	// Announce only a removal that happened, for the reason AddTagToClip gives:
	// a handler re-removing the tag on tag:removed_from_clip would otherwise
	// trigger itself forever.
	if n, rerr := res.RowsAffected(); rerr == nil && n > 0 && a.pluginManager != nil {
		a.emitPluginEvent("tag:removed_from_clip", map[string]interface{}{
			"tag_id":  tagID,
			"clip_id": clipID,
		})
	}

	// Clean up orphaned tag
	a.deleteTagIfOrphaned(tagID)
	a.spawnSyncHook(func(s *SyncManager) { s.OnClipTagsChanged(clipID) })
	return nil
}

// removeSameTreeTags removes any existing tags from the same root tree for a clip.
// This enforces the constraint that a clip can only occupy one position in a tag tree.
//
// It takes a handle rather than reading a.db directly so callers can run it in
// the same transaction as the insert that replaces the removed tags — otherwise
// a failure between the two strips a clip of its old tag without giving it the
// new one. A single DELETE also keeps it to one statement, which is what a
// *sql.Tx (one connection) can safely execute at a time.
//
// It reads the tag's name before it deletes, so a transaction passed in must
// come from beginWriteTx: begun plainly, that read pins a snapshot the delete
// then cannot upgrade while anything else is writing.
func removeSameTreeTags(h sqlHandle, clipID, newTagID int64) error {
	// Look up the new tag's name to find its root
	var newTagName string
	if err := h.QueryRow("SELECT name FROM tags WHERE id = ?", newTagID).Scan(&newTagName); err != nil {
		return err
	}
	root := getRootTagName(newTagName)

	// Drop every tag on this clip under the same root tree, except the tag
	// being added — leaving that one alone is what keeps a repeat add a no-op.
	_, err := h.Exec(`
		DELETE FROM clip_tags
		WHERE clip_id = ?
		  AND tag_id != ?
		  AND tag_id IN (
		    SELECT id FROM tags WHERE name = ? OR `+underTagSQL("name")+`
		  )`,
		clipID, newTagID, root, root, root)
	return err
}

// clipTagRemoval is one clip_tags row an operation deleted on its own
// initiative (an exclusivity pass), to be announced once it commits.
type clipTagRemoval struct {
	clipID, tagID int64
}

// scanClipTagRemovals drains a `DELETE … RETURNING clip_id, tag_id` and closes
// it, so the transaction can run its next statement.
func scanClipTagRemovals(rows *sql.Rows) ([]clipTagRemoval, error) {
	var removed []clipTagRemoval
	for rows.Next() {
		var r clipTagRemoval
		if err := rows.Scan(&r.clipID, &r.tagID); err != nil {
			rows.Close()
			return nil, err
		}
		removed = append(removed, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	return removed, rows.Close()
}

// announceClipTagRemovals emits tag:removed_from_clip for rows a rename or
// merge dropped, exactly as RemoveTagFromClip announces its own. Call it after
// the commit and outside backupRestoreMu (handlers re-enter the App).
//
// Removals carry no share notification: the share protocol only publishes
// arrivals, and RemoveTagFromClip/BulkRemoveTag send nothing to followers
// either.
func (a *App) announceClipTagRemovals(removed []clipTagRemoval) {
	if a.pluginManager == nil {
		return
	}
	for _, r := range removed {
		a.emitPluginEvent("tag:removed_from_clip", map[string]interface{}{
			"tag_id":  r.tagID,
			"clip_id": r.clipID,
		})
	}
}

// dropOtherTagsInTreeForMoved restores tree exclusivity after tags were moved
// into another root tree (a rename that changes the root, or a merge renaming
// the source's descendants). Every clip carrying one of movedIDs loses its
// other tags under root, so the moved tag wins. Clips that carry no moved tag
// are left alone. Before the move each clip held at most one tag of the moved
// subtree (it came from a single tree), so the moved tag kept is unambiguous.
//
// The ids are bound once, as a JSON array, so the statement's parameter count
// does not grow with the subtree. It returns the rows it deleted.
func dropOtherTagsInTreeForMoved(tx *sql.Tx, movedIDs []int64, root string) ([]clipTagRemoval, error) {
	movedJSON, err := json.Marshal(movedIDs)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(`
		WITH moved(id) AS (SELECT value FROM json_each(?))
		DELETE FROM clip_tags
		WHERE clip_id IN (SELECT clip_id FROM clip_tags WHERE tag_id IN (SELECT id FROM moved))
		  AND tag_id IN (SELECT id FROM tags WHERE name = ? OR `+underTagSQL("name")+`)
		  AND tag_id NOT IN (SELECT id FROM moved)
		RETURNING clip_id, tag_id`, string(movedJSON), root, root, root)
	if err != nil {
		return nil, err
	}
	return scanClipTagRemovals(rows)
}

// orphanTagDeleteSQL deletes one tag only if it is still a throwaway: top
// level, no clips, no children, and nothing the user wired to it. The checks
// and the delete are one statement so a clip tagged in between cannot be
// stripped by a decision made before it arrived.
//
// Each reference guard is a standing instruction that outlives the tag's
// current contents, and each one broke silently when the tag went:
//   - shares: tag_id is ON DELETE CASCADE, so the share's key, last_seq and
//     ring went with it while the in-memory publication lived on, and the
//     handed-out share string was dead for good. StopShare never ran.
//   - follows: local_tag_id is ON DELETE RESTRICT, so the delete failed and
//     the error was swallowed; this makes the skip deliberate.
//   - watched_folders: auto_tag_id has no foreign key, so the folder kept
//     pointing at a dead id and every later import failed to tag.
//   - api_keys: scoped_tag_id is ON DELETE SET NULL and a trigger revokes the
//     key, so emptying the folder revoked the integration's key. A key that is
//     already revoked only waits for the retention sweep and pins nothing.
//
// Serving is the one reference that lives outside the database; the caller
// checks it.
var orphanTagDeleteSQL = `
	DELETE FROM tags
	WHERE id = ?
	  AND instr(name, '/') = 0
	  AND NOT EXISTS (SELECT 1 FROM clip_tags WHERE tag_id = tags.id)
	  AND NOT EXISTS (SELECT 1 FROM tags child WHERE ` + underTagColSQL("child.name", "tags.name") + `)
	  AND NOT EXISTS (SELECT 1 FROM shares WHERE tag_id = tags.id)
	  AND NOT EXISTS (SELECT 1 FROM follows WHERE local_tag_id = tags.id)
	  AND NOT EXISTS (SELECT 1 FROM syncs WHERE local_tag_id = tags.id)
	  AND NOT EXISTS (SELECT 1 FROM watched_folders WHERE auto_tag_id = tags.id)
	  AND NOT EXISTS (SELECT 1 FROM api_keys WHERE scoped_tag_id = tags.id AND is_revoked = 0)`

// orphanTagDeleteMinimalSQL is orphanTagDeleteSQL without the reference
// guards, for schemas that lack those tables (tolerated the way DeleteTag
// tolerates them, for minimal test schemas). A database without the tables
// holds nothing for the guards to protect, so the answer is the same.
var orphanTagDeleteMinimalSQL = `
	DELETE FROM tags
	WHERE id = ?
	  AND instr(name, '/') = 0
	  AND NOT EXISTS (SELECT 1 FROM clip_tags WHERE tag_id = tags.id)
	  AND NOT EXISTS (SELECT 1 FROM tags child WHERE ` + underTagColSQL("child.name", "tags.name") + `)`

// deleteTagIfOrphaned deletes a tag if it has no associated clips.
// Subtags (names containing '/') are never auto-deleted — they were
// intentionally created as part of a hierarchy — and neither is a tag that
// is shared, followed, served, a watch folder's auto-tag or an active API
// key's scope (see orphanTagDeleteSQL). A user who wired a tag into one of
// those means it to persist while empty; DeleteTag is the explicit path.
func (a *App) deleteTagIfOrphaned(tagID int64) {
	if a.serveManager != nil && a.serveManager.IsServing(tagID) {
		return
	}

	var name string
	err := a.db.QueryRow(orphanTagDeleteSQL+" RETURNING name", tagID).Scan(&name)
	if isSQLiteNoSuchTable(err) {
		err = a.db.QueryRow(orphanTagDeleteMinimalSQL+" RETURNING name", tagID).Scan(&name)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return // still referenced, or already gone
	}
	if err != nil {
		log.Printf("orphan tag cleanup for tag %d: %v", tagID, err)
		return
	}
	a.emitPluginEvent("tag:deleted", map[string]interface{}{"id": tagID})
	// Same runtime event as DeleteTag, so the frontend drops the tag from its
	// cache and leaves a folder view that pointed at it. "auto" tells it the
	// user did not ask for the deletion (they emptied the folder, often by
	// dragging its last clip to Home), so it stays in folder mode at the root
	// rather than leaving folder mode the way an explicit delete does.
	a.emitEvent("tag:deleted", map[string]any{"id": tagID, "name": name, "auto": true})
}

// A LEFT JOIN distinguishes a missing folder (no rows) from a leaf (one
// NULL row), and reads the parent and descendants in one snapshot.
func (a *App) getDescendantTagIDs(ctx context.Context, tagID int64) ([]int64, error) {
	rows, err := a.db.QueryContext(ctx, `
		SELECT t.id FROM tags p LEFT JOIN tags t ON `+underTagColSQL("t.name", "p.name")+`
		WHERE p.id = ?`, tagID)
	if err != nil {
		return nil, fmt.Errorf("failed to query descendant tags: %w", err)
	}
	defer rows.Close()

	var ids []int64
	var id sql.NullInt64
	for rows.Next() {
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan descendant tag id: %w", err)
		}
		if !id.Valid {
			return nil, nil
		}
		ids = append(ids, id.Int64)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("failed to find tag %d: %w", tagID, sql.ErrNoRows)
	}
	return ids, nil
}

// getChildTags returns immediate child tags of the given tag, with clip counts.
func (a *App) getChildTags(tagID int64) ([]Tag, error) {
	var parentName string
	err := a.db.QueryRow("SELECT name FROM tags WHERE id = ?", tagID).Scan(&parentName)
	if err != nil {
		return nil, fmt.Errorf("failed to find tag %d: %w", tagID, err)
	}

	descendants, err := a.tagsWithCounts(&parentName)
	if err != nil {
		return nil, fmt.Errorf("failed to query child tags: %w", err)
	}

	// A child is a descendant whose nearest *existing* ancestor is this tag.
	// Deleting a mid-level tag (a/b) leaves its descendants (a/b/c) behind;
	// they show under a, whose folder count already includes them, rather
	// than becoming unreachable from folder mode.
	return filterByNearestAncestor(descendants, parentName), nil
}

// filterByNearestAncestor returns the tags in candidates whose nearest
// existing proper ancestor is parent ("" for the top level). Existence is
// judged against candidates itself, so it must hold every tag that could sit
// between parent and a candidate: all tags under parent (or all tags, for
// the top level).
func filterByNearestAncestor(candidates []Tag, parent string) []Tag {
	existing := make(map[string]bool, len(candidates)+1)
	if parent != "" {
		existing[parent] = true
	}
	for _, t := range candidates {
		existing[t.Name] = true
	}
	out := []Tag{}
	for _, t := range candidates {
		if nearestExistingAncestor(t.Name, existing) == parent {
			out = append(out, t)
		}
	}
	return out
}

// nearestExistingAncestor walks up name's ancestors and returns the first one
// present in existing, or "" when none is.
func nearestExistingAncestor(name string, existing map[string]bool) string {
	for p := getParentTagName(name); p != ""; p = getParentTagName(p) {
		if existing[p] {
			return p
		}
	}
	return ""
}

// getTopLevelTags returns tags with no existing ancestor, with clip counts:
// every root tag, plus any tag whose ancestors were all deleted (p/q once p
// is gone), which would otherwise be unreachable from folder mode.
func (a *App) getTopLevelTags() ([]Tag, error) {
	all, err := a.GetTags()
	if err != nil {
		return nil, fmt.Errorf("failed to query top-level tags: %w", err)
	}
	return filterByNearestAncestor(all, ""), nil
}

// getDescendantClipCount returns the number of distinct clips tagged with the
// given tag or any of its descendants, counting only clips that folder mode
// would actually show: matching the archive view and not yet expired.
func (a *App) getDescendantClipCount(tagID int64, archived bool) (int, error) {
	var exists int
	if err := a.db.QueryRow("SELECT 1 FROM tags WHERE id = ?", tagID).Scan(&exists); err != nil {
		return 0, fmt.Errorf("failed to find tag %d: %w", tagID, err)
	}
	counts, err := a.getDescendantClipCounts([]int64{tagID}, archived)
	if err != nil {
		return 0, err
	}
	return counts[tagID], nil
}

// descendantClipCountsChunk bounds the tag IDs bound into one count query.
const descendantClipCountsChunk = 500

// descendantClipCountsSQL counts, for each of n parent tags, the distinct
// clips tagged with the parent or anything under it that are live in the
// requested archive state. The live set is an IN subquery so it is read from
// a covering listing index once: a join would look each clip up in the table,
// and expires_at — stored after the data blob — would walk the overflow chain
// of every clip with an expiry.
//
// CROSS JOIN fixes the loop order: find the subtree by name, then its
// memberships by tag_id. Unary + prevents SQLite from using the live ID list
// as another index constraint and probing every live clip for every tag.
func descendantClipCountsSQL(n int) string {
	return `
		SELECT p.id, COUNT(DISTINCT ct.clip_id)
		FROM tags p
		CROSS JOIN tags t ON (t.id = p.id OR ` + underTagColSQL("t.name", "p.name") + `)
		CROSS JOIN clip_tags ct ON ct.tag_id = t.id
		WHERE p.id IN (` + strings.TrimSuffix(strings.Repeat("?,", n), ",") + `)
		  AND +ct.clip_id IN (
			SELECT c.id FROM clips c INDEXED BY ` + clipListingIndex + `
			WHERE c.is_archived = ?
			  AND (c.expires_at IS NULL OR c.expires_at > CURRENT_TIMESTAMP)
		  )
		GROUP BY p.id`
}

// getDescendantClipCounts is getDescendantClipCount for many tags in one
// query per chunk. A tag that does not exist (or has no live clips) maps to 0.
func (a *App) getDescendantClipCounts(tagIDs []int64, archived bool) (map[int64]int, error) {
	archivedInt := 0
	if archived {
		archivedInt = 1
	}
	unique := uniqueTagIDs(tagIDs)
	counts := make(map[int64]int, len(unique))
	for _, id := range unique {
		counts[id] = 0
	}
	for start := 0; start < len(unique); start += descendantClipCountsChunk {
		chunk := unique[start:min(start+descendantClipCountsChunk, len(unique))]
		args := make([]interface{}, 0, len(chunk)+1)
		for _, id := range chunk {
			args = append(args, id)
		}
		args = append(args, archivedInt)
		rows, err := a.db.Query(descendantClipCountsSQL(len(chunk)), args...)
		if err != nil {
			return nil, fmt.Errorf("failed to count descendant clips: %w", err)
		}
		for rows.Next() {
			var id int64
			var n int
			if err := rows.Scan(&id, &n); err != nil {
				rows.Close()
				return nil, fmt.Errorf("failed to read descendant clip count: %w", err)
			}
			counts[id] = n
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, fmt.Errorf("failed to count descendant clips: %w", err)
		}
	}
	return counts, nil
}

// GetChildTags returns immediate child tags of the given tag (exported for Wails binding).
func (a *App) GetChildTags(tagID int64) ([]Tag, error) {
	return a.getChildTags(tagID)
}

// GetTopLevelTags returns tags with no parent (exported for Wails binding).
func (a *App) GetTopLevelTags() ([]Tag, error) {
	return a.getTopLevelTags()
}

// GetDescendantClipCount returns total clip count for a tag and all descendants (exported for Wails binding).
func (a *App) GetDescendantClipCount(tagID int64, archived bool) (int, error) {
	return a.getDescendantClipCount(tagID, archived)
}

// GetDescendantClipCounts is GetDescendantClipCount for every folder card in
// one call: tag ID → count of live clips under it (0 for a missing tag), with
// the same archive and expiry filters as the folder listing, so a card's count
// always matches what opening it shows.
func (a *App) GetDescendantClipCounts(tagIDs []int64, archived bool) (map[int64]int, error) {
	return a.getDescendantClipCounts(tagIDs, archived)
}

// BulkAddTag adds a tag to multiple clips
func (a *App) BulkAddTag(clipIDs []int64, tagID int64) error {
	if len(clipIDs) == 0 {
		return nil
	}

	// Exclude restores for the whole span from tx.Begin through the per-clip
	// hook decisions, exactly as AddTagToClip does (see backupRestoreMu's doc).
	// Released before the plugin events for the same re-entrancy reason.
	a.backupRestoreMu.RLock()
	restoreLockHeld := true
	releaseRestoreLock := func() {
		if restoreLockHeld {
			restoreLockHeld = false
			a.backupRestoreMu.RUnlock()
		}
	}
	defer releaseRestoreLock()

	// Write lock up front for the same reason as AddTagToClip: the
	// exclusivity pass below reads before it deletes.
	tx, err := beginWriteTx(a.db, "clip_tags")
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare("INSERT OR IGNORE INTO clip_tags (clip_id, tag_id) VALUES (?, ?)")
	if err != nil {
		return fmt.Errorf("failed to prepare statement: %w", err)
	}
	defer stmt.Close()

	// Enforce tree exclusivity before bulk insert. These run in tx with the
	// inserts so a later failure rolls the removals back too — otherwise an
	// aborted bulk tag leaves the earlier clips stripped of their old tags.
	for _, clipID := range clipIDs {
		if err := removeSameTreeTags(tx, clipID, tagID); err != nil {
			return fmt.Errorf("failed to enforce tree exclusivity for clip %d tag %d: %w", clipID, tagID, err)
		}
	}

	// Track which clips genuinely gained the tag. OR IGNORE turns a re-add
	// into a no-op, so RowsAffected == 0 means the clip already had it and
	// must not be re-published to followers.
	var newlyTagged []int64
	for _, clipID := range clipIDs {
		res, err := stmt.Exec(clipID, tagID)
		if err != nil {
			return fmt.Errorf("failed to add tag to clip %d: %w", clipID, err)
		}
		if n, rerr := res.RowsAffected(); rerr == nil && n > 0 {
			newlyTagged = append(newlyTagged, clipID)
		}
	}

	// One operation-level admission taken before the commit, for the same
	// reason AddTagToClip takes its own there: it is what pins a restore that
	// starts after this commit until the per-clip hooks below are registered.
	// Without it the whole batch could commit, stall, and be published against
	// a rebuilt manager under ids that now name restored rows.
	//
	// The per-clip spawns still take their own admissions — this one only
	// covers the gap between the commit and those registrations, and is
	// released once the loop has handed every clip over. Taken only when the
	// batch actually has something to publish.
	//
	// A refusal means the gate is closed or suspended, which the per-clip
	// spawns would hit too, so the whole batch's publication is skipped. The
	// tag operation itself still commits.
	opAdmitted := len(newlyTagged) > 0 && a.tryAddShareHook()

	if err := tx.Commit(); err != nil {
		if opAdmitted {
			a.shareHookWG.Done()
		}
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	// Share hook — mirror AddTagToClip so bulk-tag and folder-drag paths
	// (which both route through here) fan the clips out to any connected
	// followers whose publication tag matches. Only clips that actually
	// gained the tag publish, and only under that one tag, so re-tagging a
	// clip that already sits in the shared folder is not a re-publish.
	//
	// Each clip takes its own admission before spawnAdmittedShareHook captures
	// a.shareManager — the ordering RestoreBackup's drain relies on. The
	// manager is read per clip rather than once before the loop, so a restore
	// that swaps it mid-batch cannot leave later clips pointed at a stopped
	// manager.
	//
	// Those per-clip admissions are ADOPTED from the operation admission rather
	// than taken through the gate again. Re-entering it here was a deadlock's
	// worth of lost publications: a restore that suspended the gate after the
	// commit above is, by then, blocked in its drain waiting on this very
	// operation admission, so the gate it is waiting behind would refuse every
	// clip in the batch. The rows are already committed and nothing re-scans
	// tag associations, so if that restore went on to fail and roll back, the
	// tags would survive with their publications never sent. See
	// adoptShareHookAdmission for why transferring is safe.
	//
	// Runs before the plugin events for the reason AddTagToClip documents: the
	// operation admission must not be held across synchronous Lua handlers.
	suppressed := len(newlyTagged)
	if opAdmitted {
		suppressed = 0
		for _, clipID := range newlyTagged {
			if !a.adoptShareHookAdmission() {
				// Only Shutdown's close refuses an adoption, and it never
				// reopens, so every remaining clip in the batch is refused
				// too; count them and log once.
				suppressed++
				continue
			}
			a.spawnAdmittedShareHook(clipID, tagID, "BulkAddTag")
		}
		a.shareHookWG.Done()
	}
	if suppressed > 0 {
		log.Printf("share: publication hooks closed or suspended (shutdown/restore); suppressed %d hook(s) under tag %d (BulkAddTag)", suppressed, tagID)
	}

	// The coherent span ends here: the tx committed and every per-clip hook is
	// registered. Release before the plugin events (re-entrancy — see above).
	releaseRestoreLock()

	// One event per clip that gained the tag, as in AddTagToClip: a clip that
	// already had it changed nothing and is not announced.
	if a.pluginManager != nil {
		for _, clipID := range newlyTagged {
			a.emitPluginEvent("tag:added_to_clip", map[string]interface{}{
				"tag_id":  tagID,
				"clip_id": clipID,
			})
		}
	}

	return nil
}

// BulkRemoveTag removes a tag from multiple clips
func (a *App) BulkRemoveTag(clipIDs []int64, tagID int64) error {
	if len(clipIDs) == 0 {
		return nil
	}

	placeholders := make([]string, len(clipIDs))
	args := make([]interface{}, len(clipIDs)+1)
	args[0] = tagID
	for i, id := range clipIDs {
		placeholders[i] = "?"
		args[i+1] = id
	}

	// RETURNING names the clips that actually lost the tag, in the same
	// statement that removes it, so the events below cannot drift from the
	// delete (see RemoveTagFromClip for why a no-op is not announced).
	query := fmt.Sprintf("DELETE FROM clip_tags WHERE tag_id = ? AND clip_id IN (%s) RETURNING clip_id", strings.Join(placeholders, ","))
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return fmt.Errorf("failed to bulk remove tag: %w", err)
	}
	removed := make(map[int64]bool, len(clipIDs))
	for rows.Next() {
		var clipID int64
		if err := rows.Scan(&clipID); err != nil {
			rows.Close()
			return fmt.Errorf("failed to bulk remove tag: %w", err)
		}
		removed[clipID] = true
	}
	// The DELETE's autocommit holds the write lock until its statement is
	// reset, so the rows are drained and closed before the events below run
	// handlers that may write.
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("failed to bulk remove tag: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("failed to bulk remove tag: %w", err)
	}

	// One event per removed clip, in the caller's order; deleting from the set
	// keeps a clip listed twice to one event.
	if a.pluginManager != nil {
		for _, clipID := range clipIDs {
			if !removed[clipID] {
				continue
			}
			delete(removed, clipID)
			a.emitPluginEvent("tag:removed_from_clip", map[string]interface{}{
				"tag_id":  tagID,
				"clip_id": clipID,
			})
		}
	}

	// Clean up orphaned tag
	a.deleteTagIfOrphaned(tagID)
	bulkIDs := append([]int64(nil), clipIDs...)
	a.spawnSyncHook(func(s *SyncManager) {
		for _, cid := range bulkIDs {
			s.OnClipTagsChanged(cid)
		}
	})
	return nil
}

// GetClipTags returns tags for a specific clip
func (a *App) GetClipTags(clipID int64) ([]Tag, error) {
	rows, err := a.db.Query(`
		SELECT t.id, t.name, t.color
		FROM tags t
		INNER JOIN clip_tags ct ON t.id = ct.tag_id
		WHERE ct.clip_id = ?
		ORDER BY t.name
	`, clipID)
	if err != nil {
		return nil, fmt.Errorf("failed to query clip tags: %w", err)
	}
	defer rows.Close()

	var tags []Tag
	for rows.Next() {
		var tag Tag
		if err := rows.Scan(&tag.ID, &tag.Name, &tag.Color); err != nil {
			log.Printf("Failed to scan clip tag: %v", err)
			continue
		}
		tags = append(tags, tag)
	}

	if tags == nil {
		tags = []Tag{}
	}
	return tags, nil
}

// BulkDelete deletes multiple clips at once
func (a *App) BulkDelete(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	a.backupRestoreMu.RLock()
	var releaseRestore func()
	releaseRestore = func() {
		a.backupRestoreMu.RUnlock()
		releaseRestore = func() {}
	}
	defer func() { releaseRestore() }()

	syncRefs := a.captureSyncClipRefsLocked(ids)

	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}

	// Get all tag IDs associated with these clips before deleting
	tagQuery := fmt.Sprintf("SELECT DISTINCT tag_id FROM clip_tags WHERE clip_id IN (%s)", strings.Join(placeholders, ","))
	rows, err := a.db.Query(tagQuery, args...)
	if err != nil {
		return fmt.Errorf("failed to query clip tags: %w", err)
	}
	var tagIDs []int64
	for rows.Next() {
		var tagID int64
		if err := rows.Scan(&tagID); err == nil {
			tagIDs = append(tagIDs, tagID)
		}
	}
	rows.Close()

	// Explicitly delete clip_tags (don't rely on CASCADE)
	clipTagsQuery := fmt.Sprintf("DELETE FROM clip_tags WHERE clip_id IN (%s)", strings.Join(placeholders, ","))
	_, err = a.db.Exec(clipTagsQuery, args...)
	if err != nil {
		return fmt.Errorf("failed to delete clip tags: %w", err)
	}

	// Delete the clips
	query := fmt.Sprintf("DELETE FROM clips WHERE id IN (%s)", strings.Join(placeholders, ","))
	_, err = a.db.Exec(query, args...)
	if err != nil {
		return fmt.Errorf("failed to bulk delete: %w", err)
	}
	if len(syncRefs) > 0 {
		a.spawnSyncHook(func(s *SyncManager) { s.OnClipsDeleted(syncRefs) })
	}
	releaseRestore()

	if err := a.deleteTempFilesForClipIDs(ids); err != nil {
		log.Printf("Warning: failed to clean temp files for bulk delete: %v", err)
	}

	// Clean up orphaned tags
	for _, tagID := range tagIDs {
		a.deleteTagIfOrphaned(tagID)
	}
	return nil
}

// BulkArchive archives multiple clips
func (a *App) BulkArchive(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}

	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}

	query := fmt.Sprintf("UPDATE clips SET is_archived = 1 WHERE id IN (%s)", strings.Join(placeholders, ","))
	_, err := a.db.Exec(query, args...)
	if err != nil {
		return fmt.Errorf("failed to bulk archive: %w", err)
	}
	idsCopy := append([]int64(nil), ids...)
	a.spawnSyncHook(func(s *SyncManager) { s.OnClipArchiveChanged(idsCopy) })
	return nil
}

// BulkUnarchive restores multiple clips from the archive
func (a *App) BulkUnarchive(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}

	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}

	query := fmt.Sprintf("UPDATE clips SET is_archived = 0 WHERE id IN (%s)", strings.Join(placeholders, ","))
	_, err := a.db.Exec(query, args...)
	if err != nil {
		return fmt.Errorf("failed to bulk unarchive: %w", err)
	}
	idsCopy := append([]int64(nil), ids...)
	a.spawnSyncHook(func(s *SyncManager) { s.OnClipArchiveChanged(idsCopy) })
	return nil
}

// BulkSetExpiration sets expiration on multiple clips
func (a *App) BulkSetExpiration(ids []int64, minutes int) error {
	if len(ids) == 0 {
		return nil
	}
	if minutes <= 0 {
		return fmt.Errorf("expiration minutes must be positive")
	}

	expiresAt := expiryTimestamp(minutes)

	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids)+1)
	args[0] = expiresAt
	for i, id := range ids {
		placeholders[i] = "?"
		args[i+1] = id
	}

	query := fmt.Sprintf("UPDATE clips SET expires_at = ? WHERE id IN (%s)", strings.Join(placeholders, ","))
	_, err := a.db.Exec(query, args...)
	if err != nil {
		return fmt.Errorf("failed to bulk set expiration: %w", err)
	}
	idsCopy := append([]int64(nil), ids...)
	a.spawnSyncHook(func(s *SyncManager) { s.OnClipExpirationChanged(idsCopy) })
	return nil
}

// BulkCancelExpiration removes expiration from multiple clips
func (a *App) BulkCancelExpiration(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}

	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}

	query := fmt.Sprintf("UPDATE clips SET expires_at = NULL WHERE id IN (%s)", strings.Join(placeholders, ","))
	_, err := a.db.Exec(query, args...)
	if err != nil {
		return fmt.Errorf("failed to bulk cancel expiration: %w", err)
	}
	idsCopy := append([]int64(nil), ids...)
	a.spawnSyncHook(func(s *SyncManager) { s.OnClipExpirationChanged(idsCopy) })
	return nil
}

// CreateTempFile creates a temporary file from a clip and returns its path
func (a *App) CreateTempFile(id int64) (string, error) {
	item, err := a.prepareClipTransferItem(id, "legacy_create_temp")
	if err != nil {
		return "", err
	}
	return item.AbsPath, nil
}

// DeleteAllTempFiles deletes all files from the temp directory. A restore
// calls it after replacing the library, so it also sweeps thumbnails whose
// hash the restored library no longer holds.
func (a *App) DeleteAllTempFiles() error {
	a.thumbCache.DropOrphansSoon()
	if a.tempStore == nil {
		return nil
	}
	return a.tempStore.DeleteAll()
}

func fileContentType(name string) string {
	if ct := mime.TypeByExtension(filepath.Ext(name)); ct != "" {
		return ct
	}
	return "application/octet-stream"
}

// ReadFileFromPath reads a file from disk (for drag-drop).
func (a *App) ReadFileFromPath(path string) (*FileData, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}
	return &FileData{
		Name:        filepath.Base(path),
		ContentType: fileContentType(path),
		Data:        base64.StdEncoding.EncodeToString(data),
	}, nil
}

// ConfirmRestoreBackup performs the actual restore after user confirmation.
// identityPolicy must be "takeover", "keep", or "none" (see RestoreBackup).
func (a *App) ConfirmRestoreBackup(backupPath, identityPolicy string) error {
	return a.RestoreBackup(backupPath, identityPolicy)
}

// GetWatchedFolders retrieves all watched folders
func (a *App) GetWatchedFolders() ([]WatchedFolder, error) {
	rows, err := a.db.Query(`
		SELECT id, path, filter_mode, filter_presets, filter_regex,
		       process_existing, auto_archive, auto_tag_id, is_paused, created_at
		FROM watched_folders
		ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query watched folders: %w", err)
	}
	defer rows.Close()

	var folders []WatchedFolder
	for rows.Next() {
		var f WatchedFolder
		var filterPresets sql.NullString
		var filterRegex sql.NullString
		var autoTagID sql.NullInt64
		var processExisting, autoArchive, isPaused int

		if err := rows.Scan(&f.ID, &f.Path, &f.FilterMode, &filterPresets, &filterRegex,
			&processExisting, &autoArchive, &autoTagID, &isPaused, &f.CreatedAt); err != nil {
			log.Printf("Failed to scan watched folder: %v", err)
			continue
		}

		f.ProcessExisting = processExisting == 1
		f.AutoArchive = autoArchive == 1
		f.IsPaused = isPaused == 1
		f.FilterRegex = filterRegex.String
		if autoTagID.Valid {
			f.AutoTagID = &autoTagID.Int64
		}

		// Parse filter presets JSON
		if filterPresets.Valid && filterPresets.String != "" {
			_ = json.Unmarshal([]byte(filterPresets.String), &f.FilterPresets)
		}
		if f.FilterPresets == nil {
			f.FilterPresets = []string{}
		}

		// Check if folder exists
		if _, err := os.Stat(f.Path); err == nil {
			f.Exists = true
		}
		if a.watcherManager != nil {
			f.WatchError = a.watcherManager.folderWatchError(f.ID)
		}

		folders = append(folders, f)
	}

	if folders == nil {
		folders = []WatchedFolder{}
	}
	return folders, nil
}

// GetWatchedFolderByID retrieves a single watched folder by ID
func (a *App) GetWatchedFolderByID(id int64) (*WatchedFolder, error) {
	var f WatchedFolder
	var filterPresets sql.NullString
	var filterRegex sql.NullString
	var autoTagID sql.NullInt64
	var processExisting, autoArchive, isPaused int

	err := a.db.QueryRow(`
		SELECT id, path, filter_mode, filter_presets, filter_regex,
		       process_existing, auto_archive, auto_tag_id, is_paused, created_at
		FROM watched_folders
		WHERE id = ?
	`, id).Scan(&f.ID, &f.Path, &f.FilterMode, &filterPresets, &filterRegex,
		&processExisting, &autoArchive, &autoTagID, &isPaused, &f.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to query watched folder: %w", err)
	}

	f.ProcessExisting = processExisting == 1
	f.AutoArchive = autoArchive == 1
	f.IsPaused = isPaused == 1
	f.FilterRegex = filterRegex.String
	if autoTagID.Valid {
		f.AutoTagID = &autoTagID.Int64
	}

	if filterPresets.Valid && filterPresets.String != "" {
		_ = json.Unmarshal([]byte(filterPresets.String), &f.FilterPresets)
	}
	if f.FilterPresets == nil {
		f.FilterPresets = []string{}
	}

	if _, err := os.Stat(f.Path); err == nil {
		f.Exists = true
	}
	if a.watcherManager != nil {
		f.WatchError = a.watcherManager.folderWatchError(f.ID)
	}

	return &f, nil
}

// AddWatchedFolder adds a new folder to watch
func (a *App) AddWatchedFolder(config WatchedFolderConfig) (*WatchedFolder, error) {
	// The path is typed by hand in the web UI and by API clients (the desktop
	// goes through a folder picker): it has to name a directory, absolutely.
	// A relative path would resolve against the process's working directory.
	if !filepath.IsAbs(config.Path) {
		return nil, fmt.Errorf("folder path must be absolute: %s", config.Path)
	}
	info, err := os.Stat(config.Path)
	if os.IsNotExist(err) {
		return nil, fmt.Errorf("folder does not exist: %s", config.Path)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read folder %s: %w", config.Path, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("not a folder: %s", config.Path)
	}
	if a.insideProjectionMount(config.Path) {
		return nil, errProjectionMount
	}

	// Default filter mode
	if config.FilterMode == "" {
		config.FilterMode = "all"
	}
	if err := validateWatchFilterRegex(config.FilterRegex); err != nil {
		return nil, err
	}

	// Serialize presets to JSON
	var presetsJSON []byte
	if len(config.FilterPresets) > 0 {
		presetsJSON, _ = json.Marshal(config.FilterPresets)
	}

	result, err := a.db.Exec(`
		INSERT INTO watched_folders (path, filter_mode, filter_presets, filter_regex, process_existing, auto_archive, auto_tag_id)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, config.Path, config.FilterMode, string(presetsJSON), config.FilterRegex,
		boolToInt(config.ProcessExisting), boolToInt(config.AutoArchive), config.AutoTagID)
	if err != nil {
		return nil, fmt.Errorf("failed to add watched folder: %w", err)
	}

	id, _ := result.LastInsertId()

	return &WatchedFolder{
		ID:              id,
		Path:            config.Path,
		FilterMode:      config.FilterMode,
		FilterPresets:   config.FilterPresets,
		FilterRegex:     config.FilterRegex,
		ProcessExisting: config.ProcessExisting,
		AutoArchive:     config.AutoArchive,
		AutoTagID:       config.AutoTagID,
		IsPaused:        false,
		Exists:          true,
	}, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// validateWatchFilterRegex refuses a filter regex Go cannot compile. Stored,
// such a pattern made the watcher log and skip every file, so the folder
// silently imported nothing.
func validateWatchFilterRegex(pattern string) error {
	if pattern == "" {
		return nil
	}
	if _, err := regexp.Compile(pattern); err != nil {
		return fmt.Errorf("invalid filter regex %q: %v", pattern, err)
	}
	return nil
}

// UpdateWatchedFolder replaces an existing watched folder's filter, archive
// and auto-tag settings with config. It is a full replacement: the edit modal
// always sends the whole form, so a false/empty/nil field means the user
// cleared it (unchecked auto-archive, removed the auto-tag or the regex).
// Path and process_existing are fixed at creation and ignored here. Callers
// that only want to change some fields use UpdateWatchedFolderPartial.
func (a *App) UpdateWatchedFolder(id int64, config WatchedFolderConfig) error {
	existing, err := a.GetWatchedFolderByID(id)
	if err != nil {
		return fmt.Errorf("watch folder not found: %w", err)
	}
	if existing == nil {
		return fmt.Errorf("watch folder %d not found", id)
	}

	filterMode := config.FilterMode
	if filterMode == "" {
		filterMode = "all"
	}
	if err := validateWatchFilterRegex(config.FilterRegex); err != nil {
		return err
	}

	var presetsJSON []byte
	if len(config.FilterPresets) > 0 {
		presetsJSON, _ = json.Marshal(config.FilterPresets)
	}

	_, err = a.db.Exec(`
		UPDATE watched_folders
		SET filter_mode = ?, filter_presets = ?, filter_regex = ?, auto_archive = ?, auto_tag_id = ?
		WHERE id = ?
	`, filterMode, string(presetsJSON), config.FilterRegex,
		boolToInt(config.AutoArchive), config.AutoTagID, id)
	if err != nil {
		return fmt.Errorf("failed to update watched folder: %w", err)
	}
	return nil
}

// UpdateWatchedFolderPartial updates only the fields present in the raw JSON map.
func (a *App) UpdateWatchedFolderPartial(id int64, fields map[string]json.RawMessage) error {
	existing, err := a.GetWatchedFolderByID(id)
	if err != nil {
		return fmt.Errorf("watch folder query failed: %w", err)
	}
	if existing == nil {
		return fmt.Errorf("watch folder %d not found", id)
	}

	filterMode := existing.FilterMode
	filterPresets := existing.FilterPresets
	filterRegex := existing.FilterRegex
	autoArchive := existing.AutoArchive
	autoTagID := existing.AutoTagID

	if raw, ok := fields["filter_mode"]; ok {
		var v string
		if err := json.Unmarshal(raw, &v); err == nil {
			filterMode = v
		}
	}
	if raw, ok := fields["filter_presets"]; ok {
		var v []string
		if err := json.Unmarshal(raw, &v); err == nil {
			filterPresets = v
		}
	}
	regexSupplied := false
	if raw, ok := fields["filter_regex"]; ok {
		var v string
		if err := json.Unmarshal(raw, &v); err == nil {
			filterRegex = v
			regexSupplied = true
		}
	}
	if raw, ok := fields["auto_archive"]; ok {
		var v bool
		if err := json.Unmarshal(raw, &v); err == nil {
			autoArchive = v
		}
	}
	if raw, ok := fields["auto_tag_id"]; ok {
		if string(raw) == "null" {
			autoTagID = nil
		} else {
			var v int64
			if err := json.Unmarshal(raw, &v); err == nil {
				autoTagID = &v
			}
		}
	}
	// The stored regex is written back too, so it is validated even when the
	// request left it alone — but the error then says so, since nothing the
	// caller sent is wrong.
	if err := validateWatchFilterRegex(filterRegex); err != nil {
		if !regexSupplied {
			return fmt.Errorf("the stored filter regex of watch folder %d is invalid; set a valid filter_regex (or clear it) first: %w", id, err)
		}
		return err
	}

	var presetsJSON []byte
	if len(filterPresets) > 0 {
		presetsJSON, _ = json.Marshal(filterPresets)
	}

	_, err = a.db.Exec(`
		UPDATE watched_folders
		SET filter_mode = ?, filter_presets = ?, filter_regex = ?, auto_archive = ?, auto_tag_id = ?
		WHERE id = ?
	`, filterMode, string(presetsJSON), filterRegex,
		boolToInt(autoArchive), autoTagID, id)
	if err != nil {
		return fmt.Errorf("failed to update watched folder: %w", err)
	}
	return nil
}

// RemoveWatchedFolder removes a watched folder
func (a *App) RemoveWatchedFolder(id int64) error {
	_, err := a.db.Exec("DELETE FROM watched_folders WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("failed to remove watched folder: %w", err)
	}
	return nil
}

// GetGlobalWatchPaused returns whether global watching is paused
func (a *App) GetGlobalWatchPaused() bool {
	var value string
	err := a.db.QueryRow("SELECT value FROM settings WHERE key = 'global_watch_paused'").Scan(&value)
	if err != nil {
		return false
	}
	return value == "true"
}

// SetGlobalWatchPaused sets the global watch pause state
func (a *App) SetGlobalWatchPaused(paused bool) error {
	value := "false"
	if paused {
		value = "true"
	}
	_, err := a.db.Exec("UPDATE settings SET value = ? WHERE key = 'global_watch_paused'", value)
	return err
}

// SetFolderPaused sets the pause state for a specific folder
func (a *App) SetFolderPaused(id int64, paused bool) error {
	_, err := a.db.Exec("UPDATE watched_folders SET is_paused = ? WHERE id = ?", boolToInt(paused), id)
	return err
}

// ProcessExistingFilesInFolder processes existing files in a watched folder
func (a *App) ProcessExistingFilesInFolder(folderID int64) error {
	if a.watcherManager != nil {
		return a.watcherManager.ProcessExistingFiles(folderID)
	}
	return nil
}

// WatchStatus represents the current watching state
type WatchStatus struct {
	GlobalPaused bool `json:"global_paused"`
	ActiveCount  int  `json:"active_count"` // folders being watched right now
	TotalCount   int  `json:"total_count"`
	// UnavailableCount counts folders that should be watched but are not
	// (missing, unmounted, moved, or the OS refused the watch).
	UnavailableCount int  `json:"unavailable_count"`
	IsWatching       bool `json:"is_watching"` // true if any folder is actively being watched
}

// GetWatchStatus returns the current watch status
func (a *App) GetWatchStatus() WatchStatus {
	globalPaused := a.GetGlobalWatchPaused()
	folders, err := a.GetWatchedFolders()
	if err != nil {
		log.Printf("Warning: Failed to get watched folders for status: %v", err)
		return WatchStatus{GlobalPaused: globalPaused}
	}

	var armed, failed map[int64]bool
	running := false
	if a.watcherManager != nil {
		armed, failed, running = a.watcherManager.watchState()
	}

	activeCount, unavailableCount := 0, 0
	for _, f := range folders {
		if f.IsPaused {
			continue
		}
		if running {
			// The watcher's own view: a folder can exist and still not be
			// watched (its watch was lost, or the OS refused it).
			if armed[f.ID] {
				activeCount++
			} else if failed[f.ID] {
				unavailableCount++
			}
			continue
		}
		if f.Exists {
			activeCount++
		} else if !globalPaused {
			unavailableCount++
		}
	}

	return WatchStatus{
		GlobalPaused:     globalPaused,
		ActiveCount:      activeCount,
		TotalCount:       len(folders),
		UnavailableCount: unavailableCount,
		IsWatching:       !globalPaused && activeCount > 0,
	}
}

// GetSetting retrieves a setting value by key
func (a *App) GetSetting(key string) (string, error) {
	var value string
	err := a.db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return value, nil
}

// SetSetting stores a setting value (insert or update)
func (a *App) SetSetting(key string, value string) error {
	_, err := a.db.Exec(`
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, key, value)
	return err
}

// GetHiddenTags returns the list of hidden tag IDs
func (a *App) GetHiddenTags() ([]int64, error) {
	value, err := a.GetSetting("hidden_tags")
	if err != nil {
		return nil, fmt.Errorf("failed to get hidden_tags setting: %w", err)
	}
	if value == "" {
		return []int64{}, nil
	}
	var ids []int64
	if err := json.Unmarshal([]byte(value), &ids); err != nil {
		return nil, fmt.Errorf("failed to parse hidden_tags setting: %w", err)
	}
	return ids, nil
}

// SetHiddenTags saves the list of hidden tag IDs
func (a *App) SetHiddenTags(ids []int64) error {
	if ids == nil {
		ids = []int64{}
	}
	data, err := json.Marshal(ids)
	if err != nil {
		return fmt.Errorf("failed to marshal hidden tags: %w", err)
	}
	return a.SetSetting("hidden_tags", string(data))
}

// GetImageDiff compares two image clips and returns a visual diff + similarity score.
// threshold controls sensitivity (1-100, default 30).
func (a *App) GetImageDiff(clipIdA, clipIdB int64, threshold int) (*DiffResult, error) {
	if threshold < 1 {
		threshold = 1
	}
	if threshold > 100 {
		threshold = 100
	}

	loadImg := func(clipID int64) (image.Image, error) {
		var data []byte
		var contentType string
		err := a.db.QueryRow("SELECT data, content_type FROM clips WHERE id = ?", clipID).Scan(&data, &contentType)
		if err != nil {
			return nil, fmt.Errorf("clip %d: %w", clipID, err)
		}
		if !strings.HasPrefix(contentType, "image/") {
			return nil, fmt.Errorf("clip %d is not an image", clipID)
		}
		decoded, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("failed to decode clip %d: %w", clipID, err)
		}
		return decoded, nil
	}

	imgA, err := loadImg(clipIdA)
	if err != nil {
		return nil, err
	}
	imgB, err := loadImg(clipIdB)
	if err != nil {
		return nil, err
	}

	diffImg, similarity := plugin.DiffImages(imgA, imgB, float64(threshold))
	diffData, diffMime, err := plugin.EncodeImagePNG(diffImg)
	if err != nil {
		return nil, fmt.Errorf("failed to encode diff: %w", err)
	}

	return &DiffResult{
		Similarity:  similarity,
		DiffDataUrl: fmt.Sprintf("data:%s;base64,%s", diffMime, diffData),
	}, nil
}

// GetClipMetadata returns all metadata key-value pairs for a clip
func (a *App) GetClipMetadata(clipID int64) (map[string]string, error) {
	var raw string
	err := a.db.QueryRow("SELECT COALESCE(metadata, '{}') FROM clips WHERE id = ?", clipID).Scan(&raw)
	if err != nil {
		return nil, fmt.Errorf("failed to get metadata: %w", err)
	}
	var meta map[string]string
	if err := json.Unmarshal([]byte(raw), &meta); err != nil {
		return map[string]string{}, nil
	}
	return meta, nil
}

// UpdateClipMetadata performs an atomic read-modify-write of clip metadata
// inside a transaction. The modify function receives the current metadata and
// mutates it in place; returning an error aborts the transaction.
func (a *App) UpdateClipMetadata(clipID int64, modify func(meta map[string]string) error) error {
	// Read-modify-write, so the write lock is taken first (see beginWriteTx).
	tx, err := beginWriteTx(a.db, "clips")
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	var raw string
	if err := tx.QueryRow("SELECT COALESCE(metadata, '{}') FROM clips WHERE id = ?", clipID).Scan(&raw); err != nil {
		return fmt.Errorf("failed to read metadata: %w", err)
	}
	var meta map[string]string
	if err := json.Unmarshal([]byte(raw), &meta); err != nil || meta == nil {
		meta = map[string]string{}
	}

	if err := modify(meta); err != nil {
		return err
	}

	encoded, err := json.Marshal(meta)
	if err != nil {
		return fmt.Errorf("failed to encode metadata: %w", err)
	}
	if _, err := tx.Exec("UPDATE clips SET metadata = ? WHERE id = ?", string(encoded), clipID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	a.spawnSyncHook(func(s *SyncManager) { s.OnClipMetadataChanged(clipID) })
	return nil
}

// SetClipMetadata sets a single metadata key-value pair on a clip (upsert)
func (a *App) SetClipMetadata(clipID int64, key string, value string) error {
	if key == "" {
		return fmt.Errorf("metadata key cannot be empty")
	}
	if utf8.RuneCountInString(key) > 256 {
		return fmt.Errorf("metadata key too long (max 256 chars)")
	}
	if utf8.RuneCountInString(value) > 4096 {
		return fmt.Errorf("metadata value too long (max 4096 chars)")
	}
	return a.UpdateClipMetadata(clipID, func(meta map[string]string) error {
		if len(meta) >= maxMetadataPairs {
			if _, exists := meta[key]; !exists {
				return fmt.Errorf("metadata limit reached (max %d pairs)", maxMetadataPairs)
			}
		}
		meta[key] = value
		return nil
	})
}

// DeleteClipMetadata removes a single metadata key from a clip
func (a *App) DeleteClipMetadata(clipID int64, key string) error {
	return a.UpdateClipMetadata(clipID, func(meta map[string]string) error {
		delete(meta, key)
		return nil
	})
}

// SetClipMetadataBulk replaces all metadata on a clip
func (a *App) SetClipMetadataBulk(clipID int64, metadata map[string]string) error {
	if len(metadata) > maxMetadataPairs {
		return fmt.Errorf("metadata limit exceeded (max %d pairs, got %d)", maxMetadataPairs, len(metadata))
	}
	for k, v := range metadata {
		if k == "" {
			return fmt.Errorf("metadata key cannot be empty")
		}
		if utf8.RuneCountInString(k) > 256 {
			return fmt.Errorf("metadata key too long (max 256 chars)")
		}
		if utf8.RuneCountInString(v) > 4096 {
			return fmt.Errorf("metadata value too long (max 4096 chars)")
		}
	}
	return a.UpdateClipMetadata(clipID, func(meta map[string]string) error {
		for k := range meta {
			delete(meta, k)
		}
		for k, v := range metadata {
			meta[k] = v
		}
		return nil
	})
}

// --- Delegation helpers for APIManager ---
// These unexported methods let APIManager (same package) call through to
// PluginService / ClipboardService functionality without holding direct
// references to those service structs.

// getPluginUIActions returns all UI actions from enabled plugins.
func (a *App) getPluginUIActions() (*UIActionsResponse, error) {
	if a.pluginManager == nil {
		return &UIActionsResponse{
			LightboxButtons: []PluginUIAction{},
			CardActions:     []PluginUIAction{},
			BulkActions:     []PluginUIAction{},
			GlobalActions:   []PluginUIAction{},
			Ready:           a.PluginsReady(),
		}, nil
	}

	response := &UIActionsResponse{
		LightboxButtons: []PluginUIAction{},
		CardActions:     []PluginUIAction{},
		BulkActions:     []PluginUIAction{},
		GlobalActions:   []PluginUIAction{},
		Ready:           a.PluginsReady(),
	}

	plugins := a.pluginManager.GetPlugins()
	for _, p := range plugins {
		if !p.Enabled || p.Manifest == nil || p.Manifest.UI == nil {
			continue
		}

		for _, btn := range p.Manifest.UI.LightboxButtons {
			response.LightboxButtons = append(response.LightboxButtons, PluginUIAction{
				PluginID:   p.ID,
				PluginName: p.Name,
				ID:         btn.ID,
				Label:      btn.Label,
				Icon:       btn.Icon,
				Async:      btn.Async,
				Options:    btn.Options,
				FileTypes:  btn.FileTypes,
				MaxSize:    btn.MaxSize,
			})
		}

		for _, action := range p.Manifest.UI.CardActions {
			response.CardActions = append(response.CardActions, PluginUIAction{
				PluginID:   p.ID,
				PluginName: p.Name,
				ID:         action.ID,
				Label:      action.Label,
				Icon:       action.Icon,
				Async:      action.Async,
				Options:    action.Options,
				FileTypes:  action.FileTypes,
				MaxSize:    action.MaxSize,
			})
		}

		for _, action := range p.Manifest.UI.BulkActions {
			response.BulkActions = append(response.BulkActions, PluginUIAction{
				PluginID:   p.ID,
				PluginName: p.Name,
				ID:         action.ID,
				Label:      action.Label,
				Icon:       action.Icon,
				Async:      action.Async,
				Options:    action.Options,
				FileTypes:  action.FileTypes,
				MaxSize:    action.MaxSize,
			})
		}

		for _, action := range p.Manifest.UI.GlobalActions {
			response.GlobalActions = append(response.GlobalActions, PluginUIAction{
				PluginID:   p.ID,
				PluginName: p.Name,
				ID:         action.ID,
				Label:      action.Label,
				Icon:       action.Icon,
				Async:      action.Async,
				Options:    action.Options,
			})
		}
	}

	return response, nil
}

// installPluginFromSource installs a plugin from a URL or file path.
func (a *App) installPluginFromSource(source string) (*PluginInfo, error) {
	if a.pluginManager == nil {
		return nil, fmt.Errorf("plugin manager not initialized")
	}

	isURL := strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://")

	var p *plugin.Plugin
	var err error

	if cachedSource := a.pluginManager.PopPendingInstall(source); cachedSource != "" {
		// Content was fetched (URL) or uploaded (file) during preview; install
		// exactly what was reviewed to avoid a TOCTOU re-fetch. Uploaded content
		// has no update URL, so only carry the source URL forward for real URLs.
		sourceURL := source
		if !isURL {
			sourceURL = ""
		}
		p, err = a.pluginManager.ImportPluginFromSource(cachedSource, sourceURL)
	} else if isURL {
		p, err = a.pluginManager.ImportPluginFromURL(source)
	} else {
		p, err = a.pluginManager.ImportPlugin(source)
	}
	if err != nil {
		return nil, err
	}

	return pluginToInfo(p), nil
}

// executePluginAction calls a plugin's on_ui_action handler.
// context carries invocation context (e.g. the active folder's tag) and may be nil.
func (a *App) executePluginAction(pluginID int64, actionID string, clipIDs []int64, options map[string]interface{}, context map[string]interface{}) (*ActionResult, error) {
	if a.pluginManager == nil {
		return &ActionResult{Success: false, Error: "plugin manager not initialized"}, nil
	}

	result, err := a.pluginManager.ExecuteUIAction(pluginID, actionID, clipIDs, options, context)
	if err != nil {
		return &ActionResult{Success: false, Error: err.Error()}, nil
	}

	return result, nil
}

// getAllPluginStorage retrieves all storage key-value pairs for a plugin.
func (a *App) getAllPluginStorage(pluginID int64) (map[string]string, error) {
	if a.db == nil {
		return map[string]string{}, nil
	}

	rows, err := a.db.Query(`
		SELECT key, value FROM plugin_storage WHERE plugin_id = ?
	`, pluginID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]string)
	for rows.Next() {
		var key string
		var value []byte
		if err := rows.Scan(&key, &value); err != nil {
			continue
		}
		result[key] = string(value)
	}

	return result, nil
}

// getPluginStorage retrieves a value from a plugin's storage.
func (a *App) getPluginStorage(pluginID int64, key string) (string, error) {
	if a.db == nil {
		return "", fmt.Errorf("database not initialized")
	}

	var value string
	err := a.db.QueryRow(`
		SELECT value FROM plugin_storage WHERE plugin_id = ? AND key = ?
	`, pluginID, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return value, nil
}

// setPluginStorage sets a value in a plugin's storage. When the key is a
// url-typed setting, the plugin manager reconciles the plugin's network
// grants with the hosts its url settings point at — the same implementation
// the desktop SetPluginStorage binding uses, so the REST path cannot diverge.
// The route is admin-only, which also satisfies the stricter rule that a
// url-setting write (a network grant) requires the admin role.
func (a *App) setPluginStorage(pluginID int64, key, value string) error {
	if a.db == nil {
		return fmt.Errorf("database not initialized")
	}

	if a.pluginManager != nil {
		return a.pluginManager.SetStorageWithGrant(pluginID, key, value)
	}

	_, err := a.db.Exec(`
		INSERT INTO plugin_storage (plugin_id, key, value)
		VALUES (?, ?, ?)
		ON CONFLICT (plugin_id, key) DO UPDATE SET value = ?
	`, pluginID, key, value, value)
	return err
}

// updatePlugin fetches the latest version from the source URL and applies the update.
func (a *App) updatePlugin(pluginID int64) (*UpdateResult, error) {
	if a.pluginManager == nil {
		return &UpdateResult{Error: "plugin manager not initialized"}, nil
	}

	var sourceURL, currentVersion string
	err := a.db.QueryRow("SELECT source_url, version FROM plugins WHERE id = ?", pluginID).Scan(&sourceURL, &currentVersion)
	if err != nil {
		return &UpdateResult{Error: "plugin not found"}, nil
	}
	if sourceURL == "" {
		return &UpdateResult{Error: "plugin was not installed from a URL"}, nil
	}

	source, err := plugin.FetchPluginSource(sourceURL)
	if err != nil {
		return &UpdateResult{Error: fmt.Sprintf("failed to fetch update: %v", err)}, nil
	}

	remoteManifest, err := plugin.ParseManifest(source)
	if err != nil {
		return &UpdateResult{Error: fmt.Sprintf("invalid remote plugin: %v", err)}, nil
	}

	if !plugin.IsNewerVersion(currentVersion, remoteManifest.Version) {
		return &UpdateResult{Error: fmt.Sprintf("remote version %s is not newer than installed %s", remoteManifest.Version, currentVersion)}, nil
	}

	// Get current manifest for permission comparison
	a.pluginManager.RLock()
	loaded, ok := a.pluginManager.GetPluginByID(pluginID)
	a.pluginManager.RUnlock()

	var currentManifest *plugin.Manifest
	if ok && loaded.Manifest != nil {
		currentManifest = loaded.Manifest
	} else {
		currentManifest = &plugin.Manifest{}
	}

	hasChanges := plugin.ManifestsHavePermissionChanges(currentManifest, remoteManifest)

	if hasChanges {
		// Shared constructor so the review modal also sees the url
		// settings' network grants (URLSettings), not just manifest hosts.
		preview := plugin.PreviewFromManifest(remoteManifest, sourceURL)
		a.pluginManager.StorePendingUpdate(pluginID, source)
		return &UpdateResult{NeedsReview: true, Preview: preview}, nil
	}

	info, err := a.applyPluginUpdate(pluginID, source, remoteManifest, sourceURL)
	if err != nil {
		return &UpdateResult{Error: err.Error()}, nil
	}

	if uc := a.pluginManager.GetUpdateChecker(); uc != nil {
		uc.ClearUpdate(pluginID)
	}

	return &UpdateResult{Success: true, PluginInfo: info}, nil
}

// applyPluginUpdate writes updated source, reloads the plugin, and updates the DB record.
func (a *App) applyPluginUpdate(pluginID int64, source string, manifest *plugin.Manifest, sourceURL string) (*PluginInfo, error) {
	var filename string
	err := a.db.QueryRow("SELECT filename FROM plugins WHERE id = ?", pluginID).Scan(&filename)
	if err != nil {
		return nil, fmt.Errorf("plugin not found: %w", err)
	}

	destPath, err := a.pluginManager.PluginFilePath(filename)
	if err != nil {
		return nil, err
	}

	oldContent, readErr := os.ReadFile(destPath)

	if err := os.WriteFile(destPath, []byte(source), 0644); err != nil {
		return nil, fmt.Errorf("failed to write updated plugin: %w", err)
	}

	a.pluginManager.UnloadPlugin(pluginID)

	p := &plugin.Plugin{
		ID: pluginID, Filename: filename, Name: manifest.Name,
		Version: manifest.Version, Enabled: true, Status: "enabled",
	}
	if err := a.pluginManager.LoadPluginPublic(p); err != nil {
		if readErr == nil {
			_ = os.WriteFile(destPath, oldContent, 0644)
			oldP := &plugin.Plugin{
				ID: pluginID, Filename: filename, Enabled: true, Status: "enabled",
			}
			_ = a.pluginManager.LoadPluginPublic(oldP)
		}
		return nil, fmt.Errorf("failed to reload plugin (rolled back): %w", err)
	}

	_, err = a.db.Exec(`
		UPDATE plugins SET name = ?, version = ?, enabled = 1, status = 'enabled', error_count = 0, source_url = ?
		WHERE id = ?
	`, manifest.Name, manifest.Version, sourceURL, pluginID)
	if err != nil {
		return nil, fmt.Errorf("failed to update plugin record: %w", err)
	}

	return pluginToInfo(p), nil
}
