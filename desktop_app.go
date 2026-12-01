package main

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"mime"
	"os"
	"path/filepath"
	"time"

	coreapp "go-clipboard/internal/app"
	"go-clipboard/internal/cliputil"
	"go-clipboard/internal/logfile"
	"go-clipboard/internal/openrequest"
	"go-clipboard/internal/wailsbridge"

	"golang.design/x/clipboard"
)

type desktopCore interface {
	AddTagToClip(clipID, tagID int64) error
	AddWatchedFolder(config coreapp.WatchedFolderConfig) (*coreapp.WatchedFolder, error)
	BackupInspect(backupPath string) (*coreapp.BackupInspection, error)
	BulkAddTag(clipIDs []int64, tagID int64) error
	BulkArchive(ids []int64) error
	BulkCancelExpiration(ids []int64) error
	BulkDelete(ids []int64) error
	BulkRemoveTag(clipIDs []int64, tagID int64) error
	BulkSetExpiration(ids []int64, minutes int) error
	BulkUnarchive(ids []int64) error
	CancelExpiration(id int64) error
	CleanOrphanDBRows() (coreapp.OrphanReport, error)
	CleanStaleFiles() (coreapp.CleanStaleResult, error)
	CompactDatabase() (coreapp.CompactResult, error)
	ConfirmRestoreBackup(backupPath, identityPolicy string) error
	CreateBackup(destPath string) error
	CreateTag(name string) (*coreapp.Tag, error)
	CreateTempFile(id int64) (string, error)
	DeduplicateAll() (int, error)
	DeleteAllTempFiles() error
	DeleteClip(id int64) error
	DeleteClipMetadata(clipID int64, key string) error
	DeleteTag(id int64) error
	EndImportSession() error
	FindClipsByFilenameAndTag(filenames []string, tagID int64) ([]coreapp.ClipMatch, error)
	GetChildTags(tagID int64) ([]coreapp.Tag, error)
	GetClipData(id int64) (*coreapp.ClipData, error)
	GetClipText(id int64) (*coreapp.ClipData, error)
	GetClipMetadata(clipID int64) (map[string]string, error)
	GetClipPreview(id int64) (*coreapp.ClipPreview, error)
	GetClipTags(clipID int64) ([]coreapp.Tag, error)
	GetClips(archived bool, tagIDs []int64, hiddenTagIDs []int64, sortField string, sortDir string) ([]coreapp.ClipPreview, error)
	GetClipsDirect(archived bool, tagIDs []int64, hiddenTagIDs []int64, sortField string, sortDir string) ([]coreapp.ClipPreview, error)
	GetDatabaseSize() (int64, error)
	GetDescendantClipCount(tagID int64, archived bool) (int, error)
	GetDescendantClipCounts(tagIDs []int64, archived bool) (map[int64]int, error)
	GetDuplicateGroups() ([]coreapp.DuplicateGroup, error)
	GetFolderClips(archived bool, tagID int64, sortField string, sortDir string) ([]coreapp.ClipPreview, error)
	GetGlobalWatchPaused() bool
	GetHiddenClipInfo(archived bool, tagIDs []int64, hiddenTagIDs []int64) (coreapp.HiddenClipInfo, error)
	GetHiddenTags() ([]int64, error)
	GetImageDiff(clipIdA, clipIdB int64, threshold int) (*coreapp.DiffResult, error)
	GetLibraryVersion() (int64, error)
	GetPluginLibraryWrites() (int64, error)
	GetOrphanDBRows() (coreapp.OrphanReport, error)
	GetRemovableEmptyTags() ([]coreapp.Tag, error)
	GetSetting(key string) (string, error)
	GetStaleFiles() ([]coreapp.StaleFile, error)
	GetTags() ([]coreapp.Tag, error)
	GetTopLevelTags() ([]coreapp.Tag, error)
	GetUntaggedClips(archived bool, hiddenTagIDs []int64, sortField string, sortDir string) ([]coreapp.ClipPreview, error)
	GetWatchStatus() coreapp.WatchStatus
	GetWatchedFolderByID(id int64) (*coreapp.WatchedFolder, error)
	GetWatchedFolders() ([]coreapp.WatchedFolder, error)
	ImportApply(decisions []coreapp.ImportDecision) (*coreapp.ImportApplySummary, error)
	ImportInspect(relPath string) (*coreapp.ImportInspection, error)
	ListClipsPage(req coreapp.ClipListRequest) (coreapp.ClipPage, error)
	MergeDuplicates(clipID int64) error
	MergeTag(sourceID, destID int64) error
	PreviewMergeTag(sourceID, destID int64) (coreapp.MergeTagPreview, error)
	ProbeFilePaths(paths []string) ([]coreapp.PathProbe, error)
	ProcessExistingFilesInFolder(folderID int64) error
	ReadFileFromPath(path string) (*coreapp.FileData, error)
	RefreshWatches() error
	RemoveEmptyTags() (int, error)
	RemoveTagFromClip(clipID, tagID int64) error
	RemoveWatchedFolder(id int64) error
	RenameClip(id int64, newFilename string) error
	RestoreBackup(backupPath, identityPolicy string) error
	SearchClips(archived bool, tagIDs []int64, hiddenTagIDs []int64, query string, searchContent bool, sortField string, sortDir string) ([]coreapp.ClipPreview, error)
	SetClipMetadata(clipID int64, key string, value string) error
	SetClipMetadataBulk(clipID int64, metadata map[string]string) error
	SetExpiration(id int64, minutes int) error
	SetFolderPaused(id int64, paused bool) error
	SetGlobalWatchPaused(paused bool) error
	SetHiddenTags(ids []int64) error
	SetSetting(key string, value string) error
	StartImportSession(root string, recursive bool) (*coreapp.ImportScanResult, error)
	// ThumbnailURLBase is the prefix of gallery thumbnail URLs (thumbnail.go).
	ThumbnailURLBase() (string, error)
	ToggleArchive(id int64) error
	UpdateClipData(id int64, contentType string, base64Data string, filename string) error
	UpdateTag(id int64, name, color string) error
	UpdateWatchedFolder(id int64, config coreapp.WatchedFolderConfig) error
	UpdateWatchedFolderPartial(id int64, fields map[string]json.RawMessage) error
	UploadFileAndGetID(file coreapp.FileData) (int64, error)
	UploadFiles(files []coreapp.FileData, expirationMinutes int, autoTagID int64) ([]int64, error)
}

// App exposes the stable Wails-bound desktop API and delegates shared behavior
// to the core application without promoting server-only internals.
type App struct {
	desktopCore
	core   *coreapp.App
	bridge *wailsbridge.Bridge
	// openRequests holds files and URLs the OS or a second launch asked this
	// window to open, until the frontend takes them (open_request.go).
	openRequests *openrequest.Queue
	// lifecycle is quit, close and start behaviour (desktop_lifecycle.go).
	lifecycle *desktopLifecycle
}

func NewApp() *App {
	core := coreapp.NewApp()
	return &App{
		desktopCore:  core,
		core:         core,
		openRequests: openrequest.NewQueue(openrequest.DefaultNotifyDelay),
		lifecycle:    &desktopLifecycle{},
	}
}

// OpenLogFolder reveals the log directory in the system file manager.
func (d *App) OpenLogFolder() error {
	dataDir, err := coreapp.GetDataDir()
	if err != nil {
		return err
	}
	dir := logfile.Dir(dataDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// The shared opener: ShellExecute on Windows, open on macOS and
	// xdg-open (gio as the fallback) on Linux all show a folder in the file
	// manager.
	return openFileWithDefaultApp(dir)
}

func (d *App) setBridge(b *wailsbridge.Bridge) {
	d.bridge = b
	d.core.SetBridge(b)
}

// BulkDownloadToFile asks where to save, then writes a ZIP of the clips there.
// It returns the path written, or "" when the user cancelled the dialog, so
// the frontend can tell a cancel from a completed download.
func (d *App) BulkDownloadToFile(ids []int64) (string, error) {
	if len(ids) == 0 {
		return "", fmt.Errorf("no clips selected")
	}

	// Ask first: building the archive reads every selected blob, which is
	// wasted work (and a long pause before the dialog) if the user cancels.
	defaultFilename := fmt.Sprintf("clips_%s.zip", time.Now().Format("20060102150405"))
	savePath, err := d.bridge.SaveFile(wailsbridge.FileDialogOptions{
		DefaultFilename: defaultFilename,
		Title:           "Save Clips Archive",
		Filters: []wailsbridge.FileFilter{
			{DisplayName: "ZIP Archives", Pattern: "*.zip"},
		},
	})
	if err != nil {
		return "", fmt.Errorf("failed to show save dialog: %w", err)
	}
	if savePath == "" {
		return "", nil
	}

	buf, err := buildClipsZip(d.core.DB(), ids)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(savePath, buf, 0644); err != nil {
		return "", fmt.Errorf("failed to write file: %w", err)
	}
	return savePath, nil
}

// buildClipsZip returns a ZIP archive holding the given clips, each entry
// prefixed with its id so equal filenames cannot collide.
func buildClipsZip(db *sql.DB, ids []int64) ([]byte, error) {
	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}

	query := fmt.Sprintf("SELECT id, content_type, filename, data FROM clips WHERE id IN (%s)", stringsJoin(placeholders, ","))
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query clips: %w", err)
	}
	defer rows.Close()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	for rows.Next() {
		var id int64
		var contentType string
		var filename sql.NullString
		var data []byte

		if err := rows.Scan(&id, &contentType, &filename, &data); err != nil {
			log.Printf("Failed to scan clip for download: %v\n", err)
			continue
		}

		name := filename.String
		if name == "" {
			name = fmt.Sprintf("clip_%d", id)
			exts, _ := mime.ExtensionsByType(contentType)
			if len(exts) > 0 {
				name += exts[0]
			}
		} else {
			name = fmt.Sprintf("%d_%s", id, name)
		}

		fw, err := zw.Create(name)
		if err != nil {
			log.Printf("Failed to create zip entry for %s: %v\n", name, err)
			continue
		}
		if _, err := fw.Write(data); err != nil {
			log.Printf("Failed to write data to zip entry for %s: %v\n", name, err)
			continue
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read clips: %w", err)
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("failed to close zip: %w", err)
	}
	return buf.Bytes(), nil
}

func (d *App) OpenClipWithDefaultApp(id int64) error {
	item, err := d.core.PrepareClipTransferItem(id, "open_default")
	if err != nil {
		return err
	}
	return openFileWithDefaultApp(item.AbsPath)
}

func (d *App) OpenClipWithApp(id int64, appPath string) error {
	if appPath == "" {
		return fmt.Errorf("application path is required")
	}
	item, err := d.core.PrepareClipTransferItem(id, "open_with")
	if err != nil {
		return err
	}
	return openFileWithApp(item.AbsPath, appPath)
}

// OpenClipWithDialog opens a clip through the platform's native "Open with"
// chooser (Windows only; see SupportsNativeOpenWith). It returns once the
// dialog is dismissed.
func (d *App) OpenClipWithDialog(id int64) error {
	if !supportsNativeOpenWith() {
		return fmt.Errorf("native open-with dialog is not available on this platform")
	}
	item, err := d.core.PrepareClipTransferItem(id, "open_with")
	if err != nil {
		return err
	}
	return openWithDialog(item.AbsPath)
}

// ListOpenWithApps lists the applications the system offers for the clip's
// file type, default first, for the Open With submenu (macOS; see
// TransferCapabilities.OpenWithApps). Opening one goes through
// OpenClipWithApp with its path.
func (d *App) ListOpenWithApps(id int64) ([]OpenWithApp, error) {
	if openWithAppLister == nil {
		return nil, fmt.Errorf("listing applications is not supported on this platform")
	}
	var filename sql.NullString
	var contentType string
	err := d.core.DB().QueryRow("SELECT filename, content_type FROM clips WHERE id = ?", id).Scan(&filename, &contentType)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("clip not found")
		}
		return nil, fmt.Errorf("failed to get clip: %w", err)
	}
	return lookupOpenWithApps(coreapp.TransferFileExtension(filename, contentType))
}

// SupportsNativeOpenWith reports whether OpenClipWithDialog is available.
func (d *App) SupportsNativeOpenWith() bool {
	return supportsNativeOpenWith()
}

// RevealInFileManager shows a file (such as one just saved) selected in the
// platform file manager.
func (d *App) RevealInFileManager(path string) error {
	if path == "" {
		return fmt.Errorf("path is required")
	}
	// Only absolute paths: the platform helpers pass it to open, explorer
	// and xdg-open, where a relative "-x" would read as an option.
	if !filepath.IsAbs(path) {
		return fmt.Errorf("path must be absolute: %s", path)
	}
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("file not found: %w", err)
	}
	return revealInFileManager(path)
}

func (d *App) ChooseApplication() (string, error) {
	return chooseApplicationDialog(d.bridge)
}

func (d *App) CopyToClipboard(text string) error {
	return cliputil.WriteText(text)
}

func (d *App) GetClipboardText() (string, error) {
	data := clipboard.Read(clipboard.FmtText)
	return string(data), nil
}

// ClipboardImage is a clipboard image as base64 plus its content type. It is
// a struct because a Wails v2 bound method may return at most (T, error).
type ClipboardImage struct {
	Data        string `json:"data"`
	ContentType string `json:"content_type"`
}

func (d *App) GetClipboardImage() (*ClipboardImage, error) {
	data := clipboard.Read(clipboard.FmtImage)
	if len(data) == 0 {
		return nil, fmt.Errorf("no image in clipboard")
	}
	return &ClipboardImage{Data: base64.StdEncoding.EncodeToString(data), ContentType: "image/png"}, nil
}

// SaveClipToFile saves a clip through the native save dialog. It returns the
// path written, or "" when the user cancelled.
func (d *App) SaveClipToFile(id int64) (string, error) {
	var data []byte
	var filename sql.NullString
	var contentType string

	row := d.core.DB().QueryRow("SELECT data, filename, content_type FROM clips WHERE id = ?", id)
	if err := row.Scan(&data, &filename, &contentType); err != nil {
		if err == sql.ErrNoRows {
			return "", fmt.Errorf("clip not found")
		}
		return "", fmt.Errorf("failed to get clip: %w", err)
	}

	defaultFilename := filename.String
	if defaultFilename == "" {
		defaultFilename = fmt.Sprintf("clip_%d", id)
		exts, _ := mime.ExtensionsByType(contentType)
		if len(exts) > 0 {
			defaultFilename += exts[0]
		}
	}

	savePath, err := d.bridge.SaveFile(wailsbridge.FileDialogOptions{
		DefaultFilename: defaultFilename,
		Title:           "Save Clip",
	})
	if err != nil {
		return "", fmt.Errorf("failed to show save dialog: %w", err)
	}
	if savePath == "" {
		return "", nil
	}
	if err := os.WriteFile(savePath, data, 0644); err != nil {
		return "", fmt.Errorf("failed to write file: %w", err)
	}
	return savePath, nil
}

func (d *App) ShowCreateBackupDialog() (string, error) {
	defaultFilename := fmt.Sprintf("mahpastes-backup-%s.zip", time.Now().Format("2006-01-02"))

	savePath, err := d.bridge.SaveFile(wailsbridge.FileDialogOptions{
		DefaultFilename: defaultFilename,
		Title:           "Create Backup",
		Filters: []wailsbridge.FileFilter{
			{DisplayName: "ZIP Archives", Pattern: "*.zip"},
		},
	})
	if err != nil {
		return "", fmt.Errorf("failed to show save dialog: %w", err)
	}
	if savePath == "" {
		return "", nil
	}
	if err := d.core.CreateBackup(savePath); err != nil {
		return "", err
	}
	return savePath, nil
}

// RestoreSelection is the backup the user picked to restore: its inspected
// manifest and path. A struct because a Wails v2 bound method may return at
// most (T, error) — three return values reached JS as null.
type RestoreSelection struct {
	Manifest *coreapp.BackupManifest `json:"manifest"`
	Path     string                  `json:"path"`
}

// ShowRestoreBackupDialog lets the user pick a backup and inspects it. It
// returns nil when the user cancelled.
func (d *App) ShowRestoreBackupDialog() (*RestoreSelection, error) {
	openPath, err := d.bridge.OpenFile(wailsbridge.FileDialogOptions{
		Title: "Select Backup to Restore",
		Filters: []wailsbridge.FileFilter{
			{DisplayName: "ZIP Archives", Pattern: "*.zip"},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to show open dialog: %w", err)
	}
	if openPath == "" {
		return nil, nil
	}

	manifest, err := coreapp.InspectBackupForRestore(openPath)
	if err != nil {
		return nil, err
	}
	return &RestoreSelection{Manifest: manifest, Path: openPath}, nil
}

func (d *App) SelectFolder() (string, error) {
	path, err := d.bridge.OpenDirectory(wailsbridge.FileDialogOptions{
		Title: "Select Folder to Watch",
	})
	if err != nil {
		return "", fmt.Errorf("failed to open folder dialog: %w", err)
	}
	return path, nil
}

// BeginImportSession opens the folder picker and scans the chosen folder.
// Returns (nil, nil) when the user cancels.
//
// The picker result never round-trips through JS, so the normal path never
// accepts a caller-supplied root. StartImportSession stays bound separately
// because Playwright cannot dismiss a native folder dialog and the e2e suite
// has to drive the wizard against a temp directory.
func (d *App) BeginImportSession(recursive bool) (*coreapp.ImportScanResult, error) {
	path, err := d.bridge.OpenDirectory(wailsbridge.FileDialogOptions{
		Title: "Select Folder to Import",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to open folder dialog: %w", err)
	}
	if path == "" {
		return nil, nil
	}
	// Approve through the concrete core, not the embedded interface: this
	// method is not bound to JS, so the approval cannot be forged from the
	// frontend. StartImportSession then accepts this root (and only this root).
	d.core.ApproveImportRoot(path)
	return d.core.StartImportSession(path, recursive)
}

func (d *App) IsDirectory(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}

func stringsJoin(parts []string, sep string) string {
	if len(parts) == 0 {
		return ""
	}
	out := parts[0]
	for _, part := range parts[1:] {
		out += sep + part
	}
	return out
}
