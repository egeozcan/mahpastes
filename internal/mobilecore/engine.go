package mobilecore

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	coreapp "go-clipboard/internal/app"
)

const internalKeyName = "android-internal-session"

// StartResult is returned to the Android host layer once the embedded Go
// engine is bootstrapped and listening on localhost.
type StartResult struct {
	Port       int    `json:"port"`
	Token      string `json:"token"`
	PeerID     string `json:"peer_id"`
	DataDir    string `json:"data_dir"`
	P2PEnabled bool   `json:"p2p_enabled"`
}

// Engine hosts an embedded mahpastes coreapp.App, libp2p Share/Sync stack,
// SQLite database, SSE broker, and localhost REST API server.
type Engine struct {
	// lifecycleMu serializes full Start/Stop transitions so Stop completes
	// teardown (DB, API, libp2p host) before a subsequent Start can reopen
	// the same storage and identity.
	lifecycleMu sync.Mutex
	// opMu coordinates live operations (such as NotifyNetworkChanged) with Stop
	// so callbacks cannot touch a shutting-down App.
	opMu    sync.RWMutex
	running bool
	ctx     context.Context
	cancel  context.CancelFunc
	app       *coreapp.App
	db        *sql.DB
	sqliteTmp string
	broker    *SSEBroker
	result    StartResult
}

func NewEngine() *Engine {
	return &Engine{}
}

// Start initializes the database and libp2p sync engine inside dataDir and
// starts the loopback HTTP + SSE API server on an ephemeral port.
// Calling Start while already running returns the active StartResult.
func (e *Engine) Start(dataDir string) (StartResult, error) {
	e.lifecycleMu.Lock()
	defer e.lifecycleMu.Unlock()

	if e.running {
		return e.result, nil
	}
	if dataDir == "" {
		return StartResult{}, fmt.Errorf("dataDir is required")
	}

	absDir, err := filepath.Abs(dataDir)
	if err != nil {
		return StartResult{}, fmt.Errorf("resolve dataDir: %w", err)
	}
	if err := os.MkdirAll(absDir, 0755); err != nil {
		return StartResult{}, fmt.Errorf("create dataDir: %w", err)
	}

	// Ensure SQLite has a writable temporary directory inside dataDir.
	// Android apps cannot write to /tmp or /var/tmp, and modernc.org/libc
	// snapshots process env during init(); setting PRAGMA temp_store_directory
	// directly configures SQLite's sqlite3_temp_directory even if SQLITE_TMPDIR
	// wasn't set before libmahpastes.so loaded, preventing SQLITE_IOERR_GETTEMPPATH (6410)
	// when deleting or vacuuming large synced blobs.
	tmpDir := filepath.Join(absDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		return StartResult{}, fmt.Errorf("create tmpDir: %w", err)
	}
	if runtime.GOOS == "android" {
		_ = os.Setenv("SQLITE_TMPDIR", tmpDir)
		_ = os.Setenv("TMPDIR", tmpDir)
	}

	db, err := coreapp.InitDBAt(absDir)
	if err != nil {
		return StartResult{}, fmt.Errorf("init db: %w", err)
	}
	if err := setSQLiteTempDir(db, tmpDir); err != nil {
		_ = db.Close()
		return StartResult{}, fmt.Errorf("configure sqlite temp dir: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	broker := NewSSEBroker()
	core := coreapp.NewApp()

	if err := core.Bootstrap(ctx, coreapp.BootstrapOptions{
		DB:                 db,
		DataDir:            absDir,
		Bridge:             broker,
		InitClipboard:      false,
		PermissionCallback: func(name, kind, p string) string { return "" },
		FSConfinementRoot:  absDir,
	}); err != nil {
		cancel()
		_ = db.Close()
		return StartResult{}, fmt.Errorf("bootstrap: %w", err)
	}

	api := core.APIManager()
	api.MountSSE(broker)

	// Rotate any stale internal key from a previous run so the table stays clean
	// and each process launch uses a fresh bearer token kept only in memory.
	existing, err := api.ListKeys()
	if err != nil {
		cancel()
		core.Shutdown(ctx)
		return StartResult{}, fmt.Errorf("list internal api keys: %w", err)
	}
	for _, k := range existing {
		if k.Name == internalKeyName && !k.IsRevoked {
			if err := api.RevokeKey(k.ID); err != nil {
				cancel()
				core.Shutdown(ctx)
				return StartResult{}, fmt.Errorf("revoke stale internal api key %d: %w", k.ID, err)
			}
		}
	}
	createdKey, err := api.CreateKey(internalKeyName, "admin", 0)
	if err != nil {
		cancel()
		core.Shutdown(ctx)
		return StartResult{}, fmt.Errorf("create internal api key: %w", err)
	}

	status, err := api.Start(0, false)
	if err != nil {
		cancel()
		core.Shutdown(ctx)
		return StartResult{}, fmt.Errorf("start local api: %w", err)
	}

	var peerID string
	p2pEnabled := false
	if sm := core.ShareManager(); sm != nil {
		peerID = sm.PeerID()
		p2pEnabled = peerID != ""
	}

	e.opMu.Lock()
	e.ctx = ctx
	e.cancel = cancel
	e.app = core
	e.db = db
	e.sqliteTmp = tmpDir
	e.broker = broker
	e.running = true
	e.result = StartResult{
		Port:       status.Port,
		Token:      createdKey.Key,
		PeerID:     peerID,
		DataDir:    absDir,
		P2PEnabled: p2pEnabled,
	}
	e.opMu.Unlock()

	log.Printf("mobilecore: started on 127.0.0.1:%d peer=%s p2p=%v data=%s", status.Port, peerID, p2pEnabled, absDir)
	return e.result, nil
}

// Stop gracefully shuts down the local API server, libp2p host, and SQLite DB.
func (e *Engine) Stop() error {
	e.lifecycleMu.Lock()
	defer e.lifecycleMu.Unlock()

	e.opMu.Lock()
	if !e.running {
		e.opMu.Unlock()
		return nil
	}
	ctx := e.ctx
	cancel := e.cancel
	core := e.app
	db := e.db
	tmpDir := e.sqliteTmp
	broker := e.broker
	e.running = false
	e.app = nil
	e.db = nil
	e.sqliteTmp = ""
	e.broker = nil
	e.ctx = nil
	e.cancel = nil
	e.result = StartResult{}
	e.opMu.Unlock()

	if broker != nil {
		broker.Shutdown()
	}
	if cancel != nil {
		cancel()
	}
	if db != nil && tmpDir != "" {
		clearSQLiteTempDirIfMatches(db, tmpDir)
	}
	if core != nil {
		core.Shutdown(ctx)
	}
	log.Printf("mobilecore: stopped")
	return nil
}

// NotifyNetworkChanged refreshes LAN mDNS bindings and triggers peer
// rediscovery / reconnection on active (non-paused) two-way syncs and one-way
// follows after Android switches between Wi-Fi and cellular or wakes from doze.
func (e *Engine) NotifyNetworkChanged() {
	e.opMu.RLock()
	defer e.opMu.RUnlock()

	if !e.running || e.app == nil {
		return
	}
	sm := e.app.ShareManager()
	if sm == nil {
		return
	}
	if !sm.NetworkStarted() && !sm.HasActiveWork() {
		return
	}

	sm.RefreshMDNS()

	if syncMgr := sm.Sync(); syncMgr != nil {
		for _, s := range syncMgr.GetSyncStatus() {
			if !s.Paused {
				if err := syncMgr.ReconnectSync(s.ID); err != nil {
					log.Printf("mobilecore: reconnect sync %d: %v", s.ID, err)
				}
			}
		}
	}
	_, follows := sm.GetShareStatus()
	for _, f := range follows {
		if !f.Paused {
			if err := sm.ReconnectFollow(f.ID); err != nil {
				log.Printf("mobilecore: reconnect follow %d: %v", f.ID, err)
			}
		}
	}
}

func quoteSQLiteString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// setSQLiteTempDir configures SQLite's process-wide temp_store_directory pragma
// to a writable path inside the app's data directory so large temp files never
// fail with SQLITE_IOERR_GETTEMPPATH (6410) on Android.
func setSQLiteTempDir(db *sql.DB, dir string) error {
	_, err := db.Exec("PRAGMA temp_store_directory = " + quoteSQLiteString(dir))
	return err
}

func clearSQLiteTempDirIfMatches(db *sql.DB, dir string) {
	var current string
	if err := db.QueryRow("PRAGMA temp_store_directory").Scan(&current); err != nil {
		return
	}
	if current == dir {
		_, _ = db.Exec("PRAGMA temp_store_directory = ''")
	}
}
