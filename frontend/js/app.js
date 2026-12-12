// --- Drawer ---
const drawerToggleBtn = document.getElementById('drawer-toggle-btn');
const drawerCloseBtn = document.getElementById('drawer-close-btn');
const drawerOverlay = document.getElementById('drawer-overlay');
const navDrawer = document.getElementById('nav-drawer');

let drawerFocusTrapCleanup = null;
let lastFocusedBeforeDrawer = null;

// Roving tabindex for drawer nav buttons
let drawerNavRover = null;

function openDrawer() {
    lastFocusedBeforeDrawer = document.activeElement;
    navDrawer.removeAttribute('inert');
    navDrawer.classList.remove('translate-x-full');
    drawerOverlay.classList.remove('opacity-0', 'pointer-events-none');
    drawerOverlay.classList.add('opacity-100');
    drawerToggleBtn.setAttribute('aria-expanded', 'true');

    // Focus trap and focus the active view tab
    if (drawerFocusTrapCleanup) drawerFocusTrapCleanup();
    drawerFocusTrapCleanup = trapFocus(navDrawer);
    const activeTab = navDrawer.querySelector('[role="tab"][aria-selected="true"]');
    if (activeTab) activeTab.focus();

    // Initialize nav buttons rover if not yet created
    initDrawerNavRover();
}

function closeDrawer(restoreFocus = true) {
    navDrawer.setAttribute('inert', '');
    navDrawer.classList.add('translate-x-full');
    drawerOverlay.classList.add('opacity-0', 'pointer-events-none');
    drawerOverlay.classList.remove('opacity-100');
    drawerToggleBtn.setAttribute('aria-expanded', 'false');

    if (drawerFocusTrapCleanup) {
        drawerFocusTrapCleanup();
        drawerFocusTrapCleanup = null;
    }
    if (restoreFocus && lastFocusedBeforeDrawer) {
        lastFocusedBeforeDrawer.focus();
    }
    lastFocusedBeforeDrawer = null;
}

function initDrawerNavRover() {
    if (drawerNavRover) drawerNavRover.destroy();
    const navContainer = navDrawer.querySelector('nav');
    if (navContainer) {
        drawerNavRover = RovingTabindex.create({
            container: navContainer,
            itemSelector: 'button:not([style*="display: none"])',
            orientation: 'vertical',
            wrap: false,
            onActivate: (btn) => btn.click(),
        });
    }
}

drawerToggleBtn.addEventListener('click', openDrawer);
drawerCloseBtn.addEventListener('click', closeDrawer);
drawerOverlay.addEventListener('click', closeDrawer);

// Close drawer when any nav button inside it is clicked (skip focus restore — the action handles focus)
navDrawer.addEventListener('click', (e) => {
    const globalActionBtn = e.target.closest('[data-global-action]');
    if (globalActionBtn) {
        closeDrawer(false);
        handleGlobalAction(globalActionBtn);
        return;
    }
    if (e.target.closest('button[id]') && e.target.closest('button[id]') !== drawerCloseBtn) {
        closeDrawer(false);
    }
});

// Handle a global plugin action click from the drawer
function handleGlobalAction(btn) {
    const pluginId = parseInt(btn.dataset.pluginId, 10);
    const actionId = btn.dataset.actionId;
    const hasOptions = btn.dataset.hasOptions === 'true';
    const isAsync = btn.dataset.isAsync === 'true';

    if (hasOptions) {
        // Find the full action object from cache
        const action = pluginUIActions?.global_actions?.find(
            a => a.plugin_id === pluginId && a.id === actionId
        );
        if (action) {
            openPluginOptionsDialog(action, []);
        }
    } else {
        executePluginAction(pluginId, actionId, [], {}, isAsync);
    }
}

// --- Elements ---
const fileInput = document.getElementById('file-input');
const dropOverlay = document.getElementById('drop-overlay');
const gallery = document.getElementById('gallery');
const deleteAllTempBtn = document.getElementById('delete-all-temp-btn');
const toggleArchiveViewBtn = document.getElementById('toggle-archive-view-btn');
const archiveBtnText = document.getElementById('archive-btn-text');
const headerArchiveBtn = document.getElementById('header-archive-btn');
const headerAddBtn = document.getElementById('add-btn');
const bulkToolbar = document.getElementById('bulk-toolbar');
const selectAllCheckbox = document.getElementById('select-all-checkbox');
const selectedCountEl = document.getElementById('selected-count');
const bulkCopyBtn = document.getElementById('bulk-copy-btn');
const bulkDownloadBtn = document.getElementById('bulk-download-btn');
const bulkArchiveBtn = document.getElementById('bulk-archive-btn');
const bulkArchiveText = document.getElementById('bulk-archive-text');
const bulkDeleteBtn = document.getElementById('bulk-delete-btn');
const bulkExpiryBtn = document.getElementById('bulk-expiry-btn');
const bulkCancelExpiryBtn = document.getElementById('bulk-cancel-expiry-btn');
const cancelSelectionBtn = document.getElementById('cancel-selection-btn');

// Lightbox Elements
const lightbox = document.getElementById('lightbox');
const lightboxCaption = document.getElementById('lightbox-caption');
const lightboxClose = document.getElementById('lightbox-close');
const lightboxPrev = document.getElementById('lightbox-prev');
const lightboxNext = document.getElementById('lightbox-next');

// Lightbox backdrop-click-to-close preference. Enabled unless the user turns it
// off in Settings; cached here so the click handler stays synchronous.
let lightboxCloseOnBackdrop = true;

window.getLightboxCloseOnBackdrop = () => lightboxCloseOnBackdrop;

window.setLightboxCloseOnBackdrop = async (enabled) => {
    lightboxCloseOnBackdrop = enabled;
    try {
        await window.go.main.App.SetSetting('lightbox_close_on_backdrop', enabled ? 'true' : 'false');
    } catch (error) {
        console.error('Failed to save lightbox backdrop setting:', error);
    }
};

// Images above this are not read ahead in the lightbox.
const LIGHTBOX_PREFETCH_MAX_BYTES = 25 * 1024 * 1024;

window.LightboxController = window.createLightboxController({
    elements: {
        root: lightbox,
        viewport: document.getElementById('lightbox-viewport'),
        panLayer: document.getElementById('lightbox-pan-layer'),
        image: document.getElementById('lightbox-img'),
        video: document.getElementById('lightbox-video'),
        caption: lightboxCaption,
        status: document.getElementById('lightbox-status'),
        loading: document.getElementById('lightbox-loading'),
        loadingLabel: document.getElementById('lightbox-loading-label'),
        error: document.getElementById('lightbox-error'),
        errorMessage: document.getElementById('lightbox-error-message'),
        retry: document.getElementById('lightbox-retry'),
        close: lightboxClose,
        previous: lightboxPrev,
        next: lightboxNext,
        imageInfo: document.getElementById('lightbox-image-info'),
        zoomControl: document.getElementById('lightbox-zoom-control'),
        slider: document.getElementById('lightbox-zoom-slider'),
        zoomOut: document.getElementById('lightbox-zoom-out'),
        zoomIn: document.getElementById('lightbox-zoom-in'),
        fit: document.getElementById('lightbox-zoom-fit'),
        actual: document.getElementById('lightbox-zoom-actual'),
        zoomInfo: document.getElementById('lightbox-zoom-info'),
    },
    backgroundRoots: [
        document.querySelector('header'),
        document.querySelector('main'),
        document.querySelector('footer'),
        document.getElementById('nav-drawer'),
    ].filter(Boolean),
    loadMedia: clip => clip.content_type.startsWith('video/')
        ? getVideoMediaUrl(clip.id)
        : getImageDataUrl(clip.id),
    // Warm the image the user is likely to page to next. Desktop only: there
    // the read is a base64 round trip over the bridge, where a browser in
    // server mode fetches and caches by URL itself. A large image is left
    // for when it is actually wanted: the read costs several times its size
    // in memory and would evict what is cached.
    prefetchMedia: clip => {
        if (window.mahpastesMode === 'server') return;
        if ((Number(clip.size) || 0) > LIGHTBOX_PREFETCH_MAX_BYTES) return;
        getImageDataUrl(clip.id).catch(() => {});
    },
    trapFocus,
    renderPluginActions: clip => renderLightboxPluginButtons(clip),
    renderFileActions: clip => renderLightboxFileActions(clip),
    openContextMenu: (clip, anchor) => openLightboxFileMenu(
        document.getElementById('lightbox-file-menu-trigger'), clip, anchor),
    editClip: clip => {
        window.LightboxController.close();
        // Explicit Edit entry point: never lands in Preview.
        openEditor(clip.id, { initialMode: 'edit' });
    },
    copyClip: clip => copyClipContents(clip.id),
    fileAction: (action, clip) => handleLightboxFileAction(action, clip),
    shouldCloseOnBackdrop: () => lightboxCloseOnBackdrop,
    menusOpen: () => Boolean(document.getElementById('lightbox-plugin-menu')) || ContextMenu.isOpen(),
    closeMenus: () => {
        closeLightboxPluginMenu(true);
        closeLightboxFileMenu(true);
    },
    getOpenerIndex: opener => Array.from(gallery.querySelectorAll(':scope > li'))
        .indexOf(opener?.closest?.('li')),
    restoreFocus: (opener, formerIndex) => {
        if (opener?.isConnected && opener.getClientRects().length > 0) {
            opener.focus();
            return;
        }
        const visible = Array.from(gallery.querySelectorAll(':scope > li'))
            .filter(card => card.getClientRects().length > 0);
        const fallbackIndex = Math.max(0, Math.min(formerIndex, visible.length - 1));
        const fallback = visible[fallbackIndex];
        if (fallback) fallback.focus();
        else gallery.focus();
    },
    reportError: (error, clip) => console.error(`Failed to load ${clip.filename || 'media'}:`, error),
});

// Comparison Modal Elements
const comparisonModal = document.getElementById('comparison-modal');
const comparisonClose = document.getElementById('comparison-close');
const comparisonViewport = document.getElementById('comparison-viewport');
const comparisonContainer = document.getElementById('comparison-container');
const comparisonImgBottom = document.getElementById('comparison-img-bottom');
const comparisonImgTop = document.getElementById('comparison-img-top');
const comparisonImgTopWrapper = document.getElementById('comparison-img-top-wrapper');
const comparisonSliderLine = document.getElementById('comparison-slider-line');
const comparisonRange = document.getElementById('comparison-range');
const comparisonRangeLabel = document.getElementById('comparison-range-label');
const modeFadeBtn = document.getElementById('mode-fade');
const modeSliderBtn = document.getElementById('mode-slider');
const alignHSelect = document.getElementById('align-h');
const alignVSelect = document.getElementById('align-v');
const toggleStretchBtn = document.getElementById('toggle-stretch');
const zoomInBtn = document.getElementById('zoom-in');
const zoomOutBtn = document.getElementById('zoom-out');
const zoomLevelEl = document.getElementById('zoom-level');
const zoomFitBtn = document.getElementById('zoom-fit');
const modeDiffBtn = document.getElementById('mode-diff');
const comparisonImgDiff = document.getElementById('comparison-img-diff');
const comparisonSwapBtn = document.getElementById('comparison-swap');
const comparisonSimilarity = document.getElementById('comparison-similarity');
const comparisonImageInfo = document.getElementById('comparison-image-info');
const comparisonLabelA = document.getElementById('comparison-label-a');
const comparisonLabelB = document.getElementById('comparison-label-b');

const uploadExpirySelect = document.getElementById('expiry-select');
const clipCountEl = document.getElementById('clip-count');

function getUploadExpirationMinutes() {
    return parseInt(uploadExpirySelect.value, 10) || 0;
}

// " expiring in 15m" while the expiry select is set, else "". Appended to
// upload toasts: the select stays set for the whole session, and nothing else
// says that what was just added will delete itself.
function uploadExpiryNote() {
    if (getUploadExpirationMinutes() <= 0) return '';
    const label = uploadExpirySelect.selectedOptions[0]?.textContent.trim();
    return label ? `, expiring in ${label}` : '';
}

// A set expiry is shown in the warning colours so it is not mistaken for the
// resting "No Expiry". Classes are toggled one by one: serve.js owns `hidden`.
function syncExpirySelectStyle() {
    const active = getUploadExpirationMinutes() > 0;
    uploadExpirySelect.dataset.active = String(active);
    for (const cls of ['bg-amber-50', 'border-amber-200', 'text-amber-700']) {
        uploadExpirySelect.classList.toggle(cls, active);
    }
    for (const cls of ['bg-white', 'border-stone-200', 'hover:border-stone-300', 'text-stone-500']) {
        uploadExpirySelect.classList.toggle(cls, !active);
    }
}
uploadExpirySelect.addEventListener('change', syncExpirySelectStyle);
syncExpirySelectStyle();

// `count` clips shown. With `total` (more exist than are loaded) it reads
// "50 of 120 clips"; while the plain search filter hides loaded cards it reads
// "3 of 50 loaded clips" (or "3 of 12 clips" once everything is loaded).
function updateClipCount(count, total = null, { filtering = false, loaded = 0 } = {}) {
    if (!clipCountEl) return;
    const noun = n => (n === 1 ? 'clip' : 'clips');
    if (filtering) {
        clipCountEl.textContent = total != null
            ? `${count} of ${total} ${noun(total)}`
            : `${count} of ${loaded} loaded ${noun(loaded)}`;
    } else if (total != null && total > count) {
        clipCountEl.textContent = `${count} of ${total} ${noun(total)}`;
    } else {
        clipCountEl.textContent = `${count} ${noun(count)}`;
    }
}

// --- State ---
let isViewingArchive = false;

// New clips land in the active list, so an upload about to add something while
// the archive is showing switches back to it first (as open requests do)
// instead of refusing and losing what was pasted or dropped. Folder mode and
// the current folder survive the switch, so a drop is still filed where the
// user was standing. Only when the gallery is what the user is looking at: a
// paste with the lightbox, an editor or another view open over the archive
// uploads without changing what is on screen. Returns whether it switched.
function leaveArchiveForUpload() {
    if (!isViewingArchive) return false;
    if (!ShortcutManager.getActiveContexts().includes('gallery')) return false;
    toggleViewMode();
    return true;
}
let selectedIds = new Set();

let comparisonMode = 'fade';
let zoomLevel = 1;
// Comparison view pan, in screen pixels (a zoomed-in pair showed only its
// centre, with no way to look anywhere else).
let comparePanX = 0;
let comparePanY = 0;
let isStretched = false;
let lastFocusedElementBeforeComparison = null;
let comparisonClipIds = []; // [idA, idB] - track which clips are being compared
let diffCache = new Map(); // Map<threshold, {dataUrl, similarity}> - cache diff results

// Tag state
let allTags = [];
let activeTagFilters = [];
let hiddenTags = [];

/**
 * Normalize activeTagFilters after any tag change. Pass the set of currently
 * valid tag IDs and an optional Map of substitutions (source_id -> dest_id
 * for merges). Mutates the array in place so existing references stay live.
 * Exposed on window because the tag event handler lives in tags.js.
 */
function normalizeActiveTagFilters(validIDs, substitutions) {
    const subs = substitutions || new Map();
    const replaced = activeTagFilters.map(id => subs.has(id) ? subs.get(id) : id);
    // A merge can map the source onto a destination that is already a filter.
    const kept = [...new Set(replaced.filter(id => validIDs.has(id)))];
    activeTagFilters.length = 0;
    activeTagFilters.push(...kept);
    // Re-render the filter pills and the dropdown so neither keeps a dead id:
    // a stale pill's X would re-add the deleted tag and empty the gallery.
    if (typeof updateActiveTagsDisplay === 'function') {
        updateActiveTagsDisplay();
    }
    if (typeof renderTagFilterDropdown === 'function') {
        renderTagFilterDropdown();
    }
}
window.normalizeActiveTagFilters = normalizeActiveTagFilters;

// Sort state
let currentSortField = 'date';
let currentSortDir = 'desc';

// Folder mode state
let folderMode = false;

// Folder-view status poller.
// Active when currentView === 'clips' AND folderMode === true.
// Polls ServeService.GetServeStatus + ShareService.GetShareStatus every 2s
// and pushes results through applyFolderStatusUpdate (defined in ui.js).
const folderStatusPoller = (() => {
    let intervalID = null;
    let generation = 0;
    // Wanted on (folder view showing), whether or not paused while hidden.
    let started = false;

    async function pollOnce() {
        const myGen = generation;
        try {
            const [serveStatuses, shareStatus] = await Promise.all([
                (typeof wailsGetServeStatus === 'function') ? wailsGetServeStatus() : [],
                (typeof wailsGetShareStatus === 'function') ? wailsGetShareStatus() : { shares: [], follows: [] },
            ]);
            if (myGen !== generation) return; // superseded
            if (typeof window.applyFolderStatusUpdate === 'function') {
                window.applyFolderStatusUpdate(serveStatuses, shareStatus);
            }
        } catch (e) {
            console.warn('folderStatusPoller pollOnce failed:', e);
        }
    }

    function isActive() {
        const view = (typeof currentView !== 'undefined') ? currentView : 'clips';
        return view === 'clips' && folderMode === true;
    }

    // A hidden window does not poll: nobody sees the badges, and each poll
    // is two IPC round trips. Becoming visible polls at once and resumes.
    function suspended() {
        return typeof document !== 'undefined' && document.hidden;
    }

    function start() {
        started = true;
        if (intervalID !== null || suspended()) return;
        generation++;
        pollOnce();
        intervalID = setInterval(pollOnce, 2000);
    }

    // Halt polling but keep the last statuses on the cards.
    function pause() {
        if (intervalID === null) return;
        clearInterval(intervalID);
        intervalID = null;
        generation++;
    }

    function stop() {
        if (!started) return;
        started = false;
        pause();
        if (typeof window.folderStatusMap?.clear === 'function') {
            window.folderStatusMap.clear();
            if (typeof window.updateFolderBadgesInPlace === 'function') {
                window.updateFolderBadgesInPlace();
            }
        }
    }

    function evaluate() {
        if (isActive()) start(); else stop();
    }

    document.addEventListener('visibilitychange', () => {
        if (document.hidden) pause();
        else if (started && isActive()) start();
    });

    return { start, stop, evaluate, isActive, isRunning: () => intervalID !== null };
})();

window.folderStatusPoller = folderStatusPoller;

function isFolderMode() { return folderMode; }
function toggleFolderMode() {
    folderMode = !folderMode;
    // The search options do not apply in folder view, so the button that owns
    // them has to stop advertising itself as active the moment we switch.
    if (typeof updateSearchOptionsButton === 'function') updateSearchOptionsButton();
    const btn = document.getElementById('folder-mode-btn');
    if (btn) {
        btn.setAttribute('aria-pressed', folderMode);
        if (folderMode) {
            btn.classList.add('bg-stone-800', 'text-white', 'border-stone-800');
            btn.classList.remove('border-stone-200', 'text-stone-500', 'hover:border-stone-300', 'hover:bg-stone-100');
        } else {
            btn.classList.remove('bg-stone-800', 'text-white', 'border-stone-800');
            btn.classList.add('border-stone-200', 'text-stone-500', 'hover:border-stone-300', 'hover:bg-stone-100');
        }
    }
    try {
        // When entering folder mode with filters active, normalize to a single
        // folder path by navigating to the last selected tag.  This prevents
        // broken breadcrumbs when multiple unrelated trees are checked.
        if (folderMode && activeTagFilters.length > 0 && typeof navigateToFolder === 'function') {
            const lastTagId = activeTagFilters[activeTagFilters.length - 1];
            navigateToFolder(lastTagId);
            return;
        }
        if (typeof updateActiveTagsDisplay === 'function') {
            updateActiveTagsDisplay();
        }
        if (typeof renderTagFilterDropdown === 'function') {
            renderTagFilterDropdown();
        }
        loadClips();
    } finally {
        folderStatusPoller.evaluate();
    }
}

// Accessors for hiddenTags — other files should use these instead of the variable directly
function getHiddenTags() { return hiddenTags; }
function setHiddenTagsState(tags) {
    hiddenTags.length = 0;
    hiddenTags.push(...tags);
}

// Sort setter — called from sort.js popover
async function setSort(field, dir) {
    currentSortField = field;
    currentSortDir = dir;
    if (typeof updateSortButton === 'function') updateSortButton();
    await window.go.main.App.SetSetting('sort_field', field);
    await window.go.main.App.SetSetting('sort_dir', dir);
    await loadClips();
}

// App ready flag for testing
window.__appReady = false;

// Expose state and functions for testing (extend, don't overwrite - other scripts add helpers too)
Object.assign(window.__testHelpers, {
  setAllTags: (tags) => {
    // Modify in place to preserve references
    allTags.length = 0;
    allTags.push(...tags);
  },
  getAllTags: () => allTags,
  setActiveTagFilters: (filters) => {
    activeTagFilters.length = 0;
    activeTagFilters.push(...filters);
  },
  getActiveTagFilters: () => activeTagFilters,
  setHiddenTags: (tags) => setHiddenTagsState(tags),
  getHiddenTags: () => getHiddenTags(),
  setViewingArchive: (val) => { isViewingArchive = val; },
  setSort: (field, dir) => { currentSortField = field; currentSortDir = dir; if (typeof updateSortButton === 'function') updateSortButton(); },
  isFolderMode: () => isFolderMode(),
  setFolderMode: (val) => { folderMode = val; },
  getShortcutManager: () => typeof ShortcutManager !== 'undefined' ? ShortcutManager : null,
  // Expose loadClips function (defined in wails-api.js, but called here).
  // Returns the promise so callers can await the re-render — without it the
  // gallery is still showing stale content when the helper resolves.
  loadClips: () => {
    if (typeof loadClips === 'function') {
      return loadClips();
    }
    return Promise.resolve();
  },
  handleFolderDrop: (folderFiles, looseFiles, dirPaths) => handleFolderDrop(folderFiles, looseFiles, dirPaths),
  handlePastedFiles: (files) => handlePastedFiles(files),
  handleText: (text) => handleText(text),
  handlePastedText: (text, html) => handlePastedText(text, html),
  pastedImageName: (fileData) => pastedImageName(fileData),
  confirmFolderDrop: (fileCount, maxDepth) => confirmFolderDrop(fileCount, maxDepth),
  parseGitignore: (content) => parseGitignore(content),
  buildIgnoreFn: (content) => buildIgnoreFn(content),
});

// --- Event Listeners ---

// Whole-app drag and drop
let dragCounter = 0;

// The overlay says "drop to upload", so it shows only for a drag that carries
// files. Dragged text or a link (from another app, or selected text within
// this one) is not something a drop here does anything with, and the overlay
// used to promise otherwise.
function dragCarriesFiles(e) {
    const types = e.dataTransfer && e.dataTransfer.types;
    return !!types && Array.from(types).includes('Files');
}

document.addEventListener('dragenter', e => {
    e.preventDefault();
    if (window.__internalDragActive) return;
    if (!dragCarriesFiles(e)) return;
    dragCounter++;
    if (dragCounter === 1) {
        dropOverlay.classList.remove('opacity-0');
        dropOverlay.classList.add('opacity-100');
    }
}, false);

document.addEventListener('dragover', e => {
    e.preventDefault();
}, false);

document.addEventListener('dragleave', e => {
    e.preventDefault();
    if (window.__internalDragActive) return;
    // By the counter, not by the leave event's types: some engines report
    // none on leave, and the overlay would then never come down.
    if (dragCounter <= 0) return;
    dragCounter--;
    if (dragCounter <= 0) {
        dragCounter = 0;
        dropOverlay.classList.add('opacity-0');
        dropOverlay.classList.remove('opacity-100');
    }
}, false);

document.addEventListener('drop', async e => {
    e.preventDefault();
    if (window.__internalDragActive) return;
    dragCounter = 0;
    dropOverlay.classList.add('opacity-0');
    dropOverlay.classList.remove('opacity-100');

    const items = e.dataTransfer.items;
    if (!items || items.length === 0) return;

    // Check if any item is a directory
    if (hasDirectoryEntries(items)) {
        const { folderFiles, looseFiles, dirPaths, maxDepth } = await traverseDropItems(items);
        const totalFiles = folderFiles.length + looseFiles.length;
        if (totalFiles === 0 && dirPaths.size === 0) return;

        const proceed = await confirmFolderDrop(totalFiles, maxDepth);
        if (!proceed) return;

        if (isFolderMode()) {
            await handleFolderDrop(folderFiles, looseFiles, dirPaths);
        } else {
            // Non-folder mode: flatten everything
            const allFiles = [...looseFiles, ...folderFiles.map(f => f.file)];
            handleFiles(allFiles);
        }
    } else if (e.dataTransfer.files.length > 0) {
        handleFiles(e.dataTransfer.files);
    }
}, false);

// File input change
fileInput.addEventListener('change', e => {
    // Copy the list, then clear the input: picking the same file again must
    // fire another change event (Upload / `n` twice on one file did nothing).
    const files = Array.from(e.target.files || []);
    e.target.value = '';
    handleFiles(files);
});

// Paste
document.addEventListener('paste', e => {
    // Don't capture paste events when user is typing in an input field
    const target = e.target;
    if (target.tagName === 'TEXTAREA' || target.tagName === 'INPUT' || target.isContentEditable) {
        return; // Let native paste work in form fields
    }

    if (e.clipboardData.files.length > 0) {
        handlePastedFiles(e.clipboardData.files);
    } else {
        // clipboardData is readable only while the event is dispatched, so
        // both flavours are taken now and the choice is made afterwards.
        const text = e.clipboardData.getData('text/plain');
        const html = e.clipboardData.getData('text/html');
        if (text || html) {
            handlePastedText(text, html);
        }
    }
});

// Toggle Archive View
toggleArchiveViewBtn.addEventListener('click', toggleViewMode);
headerArchiveBtn.addEventListener('click', toggleViewMode);
headerAddBtn.addEventListener('click', () => fileInput.click());
document.getElementById('gallery-load-more-btn')?.addEventListener('click', () => loadMoreClips());

// Confirm Dialog Listeners
document.getElementById('confirm-yes-btn').addEventListener('click', async () => {
    if (confirmBusy) return;
    const callback = confirmCallback;
    const yesBtn = document.getElementById('confirm-yes-btn');
    const label = yesBtn.textContent;
    // The label changes only if the action takes long enough to notice.
    let labelTimer = null;
    if (callback) {
        setConfirmBusy(true);
        labelTimer = setTimeout(() => { if (confirmBusy) yesBtn.textContent = 'Working…'; }, 250);
    }
    // Whether the callback opened a dialog of its own in this same element.
    const opened = confirmCallback;
    try {
        if (callback) await callback();
    } finally {
        clearTimeout(labelTimer);
        if (confirmCallback === opened) {
            if (yesBtn.textContent === 'Working…') yesBtn.textContent = label;
            setConfirmBusy(false);
            confirmCancelCallback = null; // Prevent cancel callback when confirmed
            closeConfirmDialog();
        }
    }
});

document.getElementById('confirm-no-btn').addEventListener('click', closeConfirmDialog);

document.getElementById('confirm-dialog').addEventListener('click', (e) => {
    if (e.target.id === 'confirm-dialog') closeConfirmDialog();
});

// Prompt Dialog Listeners
document.getElementById('prompt-save-btn').addEventListener('click', async () => {
    const value = document.getElementById('prompt-input').value;
    if (promptCallback) await promptCallback(value);
    closePromptDialog();
});

document.getElementById('prompt-cancel-btn').addEventListener('click', closePromptDialog);

document.getElementById('prompt-dialog').addEventListener('click', (e) => {
    if (e.target.id === 'prompt-dialog') closePromptDialog();
});

document.getElementById('prompt-input').addEventListener('keydown', (e) => {
    if (e.key === 'Enter') {
        e.preventDefault();
        document.getElementById('prompt-save-btn').click();
    }
});

document.getElementById('prompt-dialog').addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        closePromptDialog();
    }
});

// Conflict Dialog Listeners
document.getElementById('conflict-overwrite-btn').addEventListener('click', () => closeConflictDialog('overwrite'));
document.getElementById('conflict-keep-btn').addEventListener('click', () => closeConflictDialog('keep'));
document.getElementById('conflict-skip-btn').addEventListener('click', () => closeConflictDialog('skip'));

document.getElementById('conflict-dialog').addEventListener('click', (e) => {
    if (e.target.id === 'conflict-dialog') closeConflictDialog('skip');
});

// Delete All Temp Files
deleteAllTempBtn.addEventListener('click', deleteAllTempFiles);

// Bulk Action Listeners
selectAllCheckbox.addEventListener('change', toggleSelectAll);
cancelSelectionBtn.addEventListener('click', cancelSelection);
bulkDeleteBtn.addEventListener('click', bulkDelete);
bulkArchiveBtn.addEventListener('click', bulkArchive);
bulkCopyBtn.addEventListener('click', bulkCopyFiles);
bulkDownloadBtn.addEventListener('click', bulkDownload);
bulkExpiryBtn.addEventListener('click', () => {
    openExpirationPopover(null, bulkExpiryBtn, true);
});
bulkCancelExpiryBtn.addEventListener('click', bulkCancelExpiry);

async function bulkCancelExpiry() {
    if (selectedIds.size === 0) return;
    await bulkCancelExpiration(Array.from(selectedIds));
}

// Comparison Listeners
comparisonClose.addEventListener('click', closeComparisonModal);
comparisonRange.addEventListener('input', updateComparisonView);

modeFadeBtn.addEventListener('click', () => { comparisonMode = 'fade'; updateComparisonView(); });
modeSliderBtn.addEventListener('click', () => { comparisonMode = 'slider'; updateComparisonView(); });
modeDiffBtn.addEventListener('click', () => { comparisonMode = 'diff'; updateComparisonView(); });
comparisonSwapBtn.addEventListener('click', swapComparisonImages);

alignHSelect.addEventListener('change', updateComparisonView);
alignVSelect.addEventListener('change', updateComparisonView);
toggleStretchBtn.addEventListener('click', () => { isStretched = !isStretched; updateComparisonView(); });

zoomInBtn.addEventListener('click', () => { zoomLevel = Math.min(zoomLevel * 1.2, 5); updateComparisonView(); });
zoomOutBtn.addEventListener('click', () => { zoomLevel = Math.max(zoomLevel / 1.2, 0.1); updateComparisonView(); });
zoomFitBtn.addEventListener('click', zoomFit);

comparisonModal.addEventListener('click', (e) => {
    if (e.target === comparisonModal || e.target.classList.contains('comparison-viewport')) {
        closeComparisonModal();
    }
});

comparisonSliderLine.addEventListener('mousedown', startDragging);
comparisonSliderLine.addEventListener('touchstart', startDragging, { passive: false });

comparisonContainer.addEventListener('mousedown', (e) => {
    if (comparisonMode === 'slider' && e.target !== comparisonSliderLine) {
        startDragging(e);
    }
});

// Lightbox Listeners
lightboxClose.addEventListener('click', () => window.LightboxController.close());
lightboxPrev.addEventListener('click', (event) => {
    event.stopPropagation();
    window.LightboxController.command('previous');
});
lightboxNext.addEventListener('click', (event) => {
    event.stopPropagation();
    window.LightboxController.command('next');
});
// Backdrop clicks are the controller's (onViewportClick): it honours the
// lightbox_close_on_backdrop setting and ignores drags that end on the backdrop.

// --- Mouse back/forward navigation buttons ---
//
// The side ("back"/"forward") buttons many mice expose for browser history
// should navigate the app the same way: back closes the topmost open overlay
// (lightbox, editor, comparison, modal, drawer) — mirroring Escape — or,
// when none is open, walks up the folder tree. Forward retraces folder steps.
// Mouse button numbers: 3 = back (X1), 4 = forward (X2).
function mouseNavOverlayOpen() {
    if (typeof ShortcutManager === 'undefined') return false;
    const ctxs = ShortcutManager.getActiveContexts();
    // An empty context means a blocking modal/drawer owns the screen; the
    // image/editor/comparison contexts are full-screen overlays too.
    return ctxs.length === 0 ||
        ctxs.includes('lightbox') ||
        ctxs.includes('editor') ||
        ctxs.includes('comparison');
}

function handleMouseNavBack() {
    if (mouseNavOverlayOpen()) {
        // Reuse the well-tested Escape handling to close the topmost layer
        // (closes open menus/selections first, then the overlay itself).
        document.dispatchEvent(new KeyboardEvent('keydown', {
            key: 'Escape', code: 'Escape', keyCode: 27, which: 27,
            bubbles: true, cancelable: true,
        }));
        return;
    }
    if (typeof navigateFolderBack === 'function') navigateFolderBack();
}

function handleMouseNavForward() {
    if (mouseNavOverlayOpen()) return; // forward is meaningless inside an overlay
    if (typeof navigateFolderForward === 'function') navigateFolderForward();
}

// Desktop only: in the hosted/served build the physical side buttons belong
// to the browser's own history, so we don't intercept them there.
//
// Two delivery paths feed the same handlers, one per platform (mutually
// exclusive, so there's no double-firing):
//   - Windows (WebView2 / Chromium) reports the side buttons to the DOM
//     correctly, so we read them here as button 3 (back) / 4 (forward).
//   - macOS WKWebView does NOT: it reports both as button 1 with an
//     intermittently-zero `buttons` bitmask. A native NSEvent monitor handles
//     them there and emits the `mouse:nav` runtime event (subscribed below).
if (window.mahpastesMode !== 'server') {
    // Suppress any default webview history navigation on press, act on release.
    document.addEventListener('mousedown', (e) => {
        if (e.button === 3 || e.button === 4) e.preventDefault();
    }, true);
    document.addEventListener('mouseup', (e) => {
        if (e.button === 3) {
            e.preventDefault();
            handleMouseNavBack();
        } else if (e.button === 4) {
            e.preventDefault();
            handleMouseNavForward();
        }
    }, true);
}

// Wails handles dragging the custom header, but not double-clicking it.
// Use its native zoom/maximize toggle (not fullscreen), and the same inherited
// CSS property as its drag hit-test so controls and their icons stay excluded.
function isHeaderWindowGesture(e) {
    return window.mahpastesMode !== 'server' && e.button === 0 &&
        getComputedStyle(e.target).getPropertyValue('--wails-draggable').trim() === 'drag';
}

// Word/paragraph selection happens on mouse-down, before dblclick. Cancel only
// repeated presses on drag regions: first-press dragging and input selection
// must keep their default behavior.
document.querySelector('header').addEventListener('mousedown', (e) => {
    if (e.detail > 1 && isHeaderWindowGesture(e)) e.preventDefault();
});

document.querySelector('header').addEventListener('dblclick', (e) => {
    if (!isHeaderWindowGesture(e)) return;
    e.preventDefault();
    window.runtime.WindowToggleMaximise();
});

// Focus Trap for Confirm Dialog
function setupConfirmDialogFocusTrap() {
    const dialog = document.getElementById('confirm-dialog');
    const focusableElements = dialog.querySelectorAll('button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])');
    const firstFocusable = focusableElements[0];
    const lastFocusable = focusableElements[focusableElements.length - 1];

    dialog.addEventListener('keydown', e => {
        if (e.key === 'Tab') {
            if (e.shiftKey) { // Shift + Tab
                if (document.activeElement === firstFocusable) {
                    lastFocusable.focus();
                    e.preventDefault();
                }
            } else { // Tab
                if (document.activeElement === lastFocusable) {
                    firstFocusable.focus();
                    e.preventDefault();
                }
            }
        } else if (e.key === 'Escape') {
            e.preventDefault();
            closeConfirmDialog();
        }
    });
}
setupConfirmDialogFocusTrap();

// --- Upload Handlers ---

// --- Upload progress ---
//
// Between a drop and the final toast every file is read into memory and sent
// over the bridge; for a large video or a few dozen files that takes long
// enough to look like nothing is happening. The bottom bar says what stage it
// is at, but only once the work has taken UPLOAD_STATUS_DELAY_MS, so a quick
// paste shows nothing. Its own element: #loading-status belongs to the plugin
// task queue.
const UPLOAD_STATUS_DELAY_MS = 300;
let uploadStatusTimer = null;
let uploadStatusText = '';

function setUploadStatus(text) {
    const el = document.getElementById('upload-status');
    if (!el) return;
    uploadStatusText = text;
    if (!el.hidden) {
        el.textContent = text;
        return;
    }
    if (uploadStatusTimer) return;
    uploadStatusTimer = setTimeout(() => {
        uploadStatusTimer = null;
        if (!uploadStatusText) return;
        el.textContent = uploadStatusText;
        el.hidden = false;
    }, UPLOAD_STATUS_DELAY_MS);
}

function clearUploadStatus() {
    uploadStatusText = '';
    clearTimeout(uploadStatusTimer);
    uploadStatusTimer = null;
    const el = document.getElementById('upload-status');
    if (el) { el.hidden = true; el.textContent = ''; }
}

// Reads dropped, picked or pasted files for upload. A file that cannot be read
// (deleted meanwhile, no permission, a directory in disguise) is skipped and
// named in `unreadable`; it used to reject the whole batch without a word,
// taking the readable files with it. `prepare` may adjust each result.
async function readFilesForUpload(files, prepare) {
    const read = [];
    const unreadable = [];
    const list = Array.from(files);
    try {
        for (let i = 0; i < list.length; i++) {
            setUploadStatus(list.length === 1 ? 'Reading file…' : `Reading ${i + 1} of ${list.length}…`);
            try {
                const fileData = await fileToFileData(list[i]);
                if (prepare) await prepare(fileData);
                read.push(fileData);
            } catch (error) {
                console.error('Could not read file for upload:', list[i]?.name, error);
                unreadable.push(list[i]?.name || 'a file');
            }
        }
    } finally {
        clearUploadStatus();
    }
    return { read, unreadable };
}

// "Could not read a.png." / "3 files could not be read."
function unreadableNote(unreadable) {
    if (!unreadable || unreadable.length === 0) return '';
    return unreadable.length === 1
        ? `Could not read ${unreadable[0]}.`
        : `${unreadable.length} files could not be read.`;
}

async function handleFiles(files) {
    if (files.length === 0) return;

    const { read, unreadable } = await readFilesForUpload(files);
    if (read.length === 0) {
        showToast(unreadableNote(unreadable), 'error');
        return;
    }

    // Same queue as pastes: one upload's conflict prompt must be answered
    // before the next upload checks for conflicts of its own.
    return enqueuePaste(() => upload(read, { unreadable }));
}

// The system WebView hands clipboard bitmap data (screen captures, "Copy Image")
// to us under a generic name — "image.png" on WKWebView and WebView2. Every paste
// yields a fresh "image.png", so the filename-based duplicate check would flag each
// one as a conflict and prompt. We instead name pasted clipboard images by their
// content hash: distinct captures get distinct names (no prompt), while re-pasting
// the same capture produces the same name and is collapsed into the existing
// identical-content skip. Files pasted with a meaningful name are left untouched, so
// they still benefit from normal conflict detection.
const GENERIC_CLIPBOARD_IMAGE_RE = /^image\.(png|jpe?g|gif|webp|bmp)$/i;

async function pastedImageName(fileData) {
    const m = GENERIC_CLIPBOARD_IMAGE_RE.exec(fileData.name || '');
    if (!m) return fileData.name;
    const ext = m[1].toLowerCase();
    const hash = await computeFileHash(fileData.data);
    return `pasted_image_${hash.slice(0, 16)}.${ext}`;
}

// Uploads (pastes, file picks, drops) are serialized so a rapid double Cmd+V of the same capture cannot race:
// the second paste's duplicate check runs only after the first clip is committed,
// which lets content-addressed naming collapse it into an identical-content skip.
let pasteQueue = Promise.resolve();

// Runs task after every paste already queued has committed.
function enqueuePaste(task) {
    const run = pasteQueue.then(task);
    pasteQueue = run.catch(() => {}); // keep the queue chainable even if a paste fails
    return run;
}

function handlePastedFiles(files) {
    return enqueuePaste(() => processPastedFiles(files));
}

// Resolves to upload()'s outcome, or null when nothing was uploaded.
async function processPastedFiles(files) {
    if (files.length === 0) return null;

    const { read, unreadable } = await readFilesForUpload(files, async (fileData) => {
        fileData.name = await pastedImageName(fileData);
    });
    if (read.length === 0) {
        showToast(unreadableNote(unreadable), 'error');
        return null;
    }

    return upload(read, { unreadable });
}

// --- Directory Traversal Helpers ---

/**
 * Parse .gitignore content into a filter function.
 * Supports exact names, simple globs (*.ext), directory patterns (name/).
 * Comments (#) and blank lines are skipped. No negation or nested support.
 * @param {string} content - Raw .gitignore file content
 * @returns {(name: string, isDirectory: boolean) => boolean} - Returns true if the name should be ignored
 */
function parseGitignore(content) {
    const rules = [];
    const lines = content.split('\n');

    for (const raw of lines) {
        const line = raw.trim();
        if (!line || line.startsWith('#')) continue;

        // Directory-only pattern (trailing slash)
        if (line.endsWith('/')) {
            const name = line.slice(0, -1);
            rules.push({ name, dirOnly: true, regex: null });
        } else if (line.includes('*') || line.includes('?')) {
            // Glob pattern — convert to regex
            const escaped = line
                .replace(/[.+^${}()|[\]\\]/g, '\\$&')
                .replace(/\*/g, '.*')
                .replace(/\?/g, '.');
            const regex = new RegExp('^' + escaped + '$');
            rules.push({ name: null, dirOnly: false, regex });
        } else {
            // Exact name match (files and dirs)
            rules.push({ name: line, dirOnly: false, regex: null });
        }
    }

    return (name, isDirectory) => {
        for (const rule of rules) {
            if (rule.regex) {
                if (rule.regex.test(name)) return true;
            } else if (rule.dirOnly) {
                if (isDirectory && name === rule.name) return true;
            } else {
                if (name === rule.name) return true;
            }
        }
        return false;
    };
}

/**
 * Combine dotfile filtering with optional gitignore rules.
 * Always skips names starting with '.' (dotfiles/dotdirs).
 * @param {string|null} gitignoreContent - Raw .gitignore content, or null
 * @returns {(name: string, isDirectory: boolean) => boolean} - Returns true if the name should be ignored
 */
function buildIgnoreFn(gitignoreContent) {
    const gitignoreFn = gitignoreContent ? parseGitignore(gitignoreContent) : null;

    return (name, isDirectory) => {
        // Always skip dotfiles/dotdirs
        if (name.startsWith('.')) return true;
        if (gitignoreFn && gitignoreFn(name, isDirectory)) return true;
        return false;
    };
}

/**
 * Read all entries from a DirectoryReader, handling batched reads.
 * The readEntries API may return partial results; must call repeatedly until empty.
 * @param {FileSystemDirectoryReader} reader
 * @returns {Promise<FileSystemEntry[]>}
 */
async function readAllEntries(reader) {
    const entries = [];
    let batch;
    do {
        batch = await new Promise((resolve, reject) => {
            reader.readEntries(resolve, reject);
        });
        entries.push(...batch);
    } while (batch.length > 0);
    return entries;
}

/**
 * Promisified wrapper for FileSystemFileEntry.file().
 * @param {FileSystemFileEntry} fileEntry
 * @returns {Promise<File>}
 */
function entryToFile(fileEntry) {
    return new Promise((resolve, reject) => {
        fileEntry.file(resolve, reject);
    });
}

/**
 * Try to read .gitignore from a directory entry.
 * @param {FileSystemDirectoryEntry} dirEntry
 * @returns {Promise<string|null>} - .gitignore content or null if not found
 */
async function readGitignoreFromDir(dirEntry) {
    try {
        const gitignoreEntry = await new Promise((resolve, reject) => {
            dirEntry.getFile('.gitignore', {}, resolve, reject);
        });
        const file = await entryToFile(gitignoreEntry);
        return await file.text();
    } catch {
        return null;
    }
}

/**
 * Recursively traverse a directory entry, collecting {relativePath, file} objects.
 * @param {FileSystemEntry} entry - File or directory entry
 * @param {string} basePath - Current path prefix (e.g., "mydir/sub")
 * @param {(name: string, isDirectory: boolean) => boolean} ignoreFn - Returns true to skip
 * @param {Set<string>} dirPaths - Accumulates directory relative paths for empty folder tracking
 * @returns {Promise<Array<{relativePath: string, file: File}>>}
 */
async function traverseEntry(entry, basePath, ignoreFn, dirPaths) {
    if (entry.isFile) {
        if (ignoreFn(entry.name, false)) return [];
        const file = await entryToFile(entry);
        const relativePath = basePath ? basePath + '/' + entry.name : entry.name;
        return [{ relativePath, file }];
    }

    if (entry.isDirectory) {
        if (ignoreFn(entry.name, true)) return [];
        const dirPath = basePath ? basePath + '/' + entry.name : entry.name;
        dirPaths.add(dirPath);

        const reader = entry.createReader();
        const entries = await readAllEntries(reader);
        const results = [];

        for (const child of entries) {
            const childResults = await traverseEntry(child, dirPath, ignoreFn, dirPaths);
            results.push(...childResults);
        }

        return results;
    }

    return [];
}

/**
 * Check if any DataTransferItem in the list is a directory.
 * @param {DataTransferItemList} items
 * @returns {boolean}
 */
function hasDirectoryEntries(items) {
    for (let i = 0; i < items.length; i++) {
        const entry = items[i].webkitGetAsEntry?.();
        if (entry && entry.isDirectory) return true;
    }
    return false;
}

/**
 * Traverse all dropped items, separating folder contents from loose files.
 * For each top-level directory, reads .gitignore if present and builds an ignore function.
 * Loose files use dotfile-only filtering.
 * @param {DataTransferItemList} items
 * @returns {Promise<{folderFiles: Array<{relativePath: string, file: File}>, looseFiles: File[], dirPaths: Set<string>, maxDepth: number}>}
 */
async function traverseDropItems(items) {
    const folderFiles = [];
    const looseFiles = [];
    const dirPaths = new Set();

    for (let i = 0; i < items.length; i++) {
        const entry = items[i].webkitGetAsEntry?.();
        if (!entry) continue;

        if (entry.isDirectory) {
            // Skip dotdirs at the top level (e.g. .git)
            if (entry.name.startsWith('.')) continue;

            // Read .gitignore from the top-level dropped directory
            const gitignoreContent = await readGitignoreFromDir(entry);
            const ignoreFn = buildIgnoreFn(gitignoreContent);

            dirPaths.add(entry.name);
            const reader = entry.createReader();
            const children = await readAllEntries(reader);

            for (const child of children) {
                const results = await traverseEntry(child, entry.name, ignoreFn, dirPaths);
                folderFiles.push(...results);
            }
        } else if (entry.isFile) {
            // Loose file — skip dotfiles only
            if (!entry.name.startsWith('.')) {
                const file = await entryToFile(entry);
                looseFiles.push(file);
            }
        }
    }

    // Calculate max depth from directory paths
    let maxDepth = 0;
    for (const p of dirPaths) {
        const depth = p.split('/').length;
        if (depth > maxDepth) maxDepth = depth;
    }

    return { folderFiles, looseFiles, dirPaths, maxDepth };
}

// --- Folder Drop Helpers ---

/**
 * Show a confirmation dialog for folder drops. Returns a promise that resolves
 * to true (proceed) or false (cancel).
 * @param {number} fileCount - Total number of files to upload
 * @param {number} maxDepth - Maximum nesting depth of directories
 * @returns {Promise<boolean>}
 */
function confirmFolderDrop(fileCount, maxDepth) {
    const warnings = [];
    if (fileCount > 50) {
        warnings.push(`This folder contains ${fileCount} files.`);
    }
    if (isFolderMode() && maxDepth > 5) {
        warnings.push(`Folder nesting is ${maxDepth} levels deep.`);
    }
    if (warnings.length === 0) return Promise.resolve(true);

    const message = warnings.join(' ') + ' Continue uploading?';

    return new Promise(resolve => {
        showConfirmDialog(
            'Large Folder Drop',
            message,
            () => resolve(true),
            () => resolve(false),
            { confirmLabel: 'Continue', variant: 'primary' }
        );
    });
}

/**
 * Handle folder drop in folder mode — creates nested tags and uploads files
 * into the appropriate tag folders.
 * @param {Array<{relativePath: string, file: File}>} folderFiles - Files from directories
 * @param {File[]} looseFiles - Top-level loose files
 * @param {Set<string>} dirPaths - All directory relative paths (including empty dirs)
 */
async function handleFolderDrop(folderFiles, looseFiles, dirPaths) {
    leaveArchiveForUpload();

    // Determine base tag prefix from current folder context
    let basePrefix = '';
    if (activeTagFilters.length > 0) {
        const currentTagId = activeTagFilters[activeTagFilters.length - 1];
        const currentTag = allTags.find(t => t.id === currentTagId);
        if (currentTag) {
            basePrefix = currentTag.name + '/';
        }
    }

    // Collect ALL unique directory paths including intermediates
    const allDirs = new Set();
    for (const dp of dirPaths) {
        const parts = dp.split('/');
        for (let i = 1; i <= parts.length; i++) {
            allDirs.add(parts.slice(0, i).join('/'));
        }
    }

    // Sort by depth (parent-first) so parent tags are created before children
    const sortedDirs = Array.from(allDirs).sort((a, b) => {
        const depthA = a.split('/').length;
        const depthB = b.split('/').length;
        return depthA - depthB;
    });

    // Create tags for each directory
    const tagNameToId = {};
    const failedTags = new Set(); // tag names that failed to create
    for (const dir of sortedDirs) {
        const tagName = basePrefix + dir;
        const { tag, error } = await createTagSilent(tagName);
        if (tag) {
            tagNameToId[tagName] = tag.id;
        } else if (error) {
            failedTags.add(tagName);
        }
    }

    // Refresh allTags after creation
    const updatedTags = await getAllTags();
    allTags.length = 0;
    allTags.push(...updatedTags);
    renderTagFilterDropdown();

    // Re-map tag names to IDs from the refreshed list (in case createTagSilent
    // returned an existing tag or the ID was already present)
    for (const dir of sortedDirs) {
        const tagName = basePrefix + dir;
        if (!tagNameToId[tagName] && !failedTags.has(tagName)) {
            const existing = allTags.find(t => t.name === tagName);
            if (existing) tagNameToId[tagName] = existing.id;
        }
    }

    const minutes = typeof getUploadExpirationMinutes === 'function' ? getUploadExpirationMinutes() : 0;

    // Group folderFiles by their immediate parent folder tag
    const groups = {};
    for (const { relativePath, file } of folderFiles) {
        const parts = relativePath.split('/');
        const folder = parts.slice(0, -1).join('/');
        const tagName = basePrefix + folder;
        if (!groups[tagName]) groups[tagName] = [];
        groups[tagName].push(file);
    }

    // Upload each group with its tag, checking for conflicts
    let uploadedCount = 0;
    let skippedCount = 0;
    let overwrittenCount = 0;
    let failedCount = 0;
    for (const [tagName, files] of Object.entries(groups)) {
        if (failedTags.has(tagName)) {
            skippedCount += files.length;
            console.warn(`Skipping ${files.length} file(s) for failed tag "${tagName}"`);
            continue;
        }
        const tagId = tagNameToId[tagName] || 0;
        const { read: fileDataArray, unreadable } = await readFilesForUpload(files);
        failedCount += unreadable.length;

        const result = await checkAndResolveConflicts(fileDataArray, tagId);
        if (!result) {
            skippedCount += files.length;
            continue;
        }

        // Overwrite existing clips
        for (const { clipID, fileData } of result.toOverwrite) {
            try {
                await window.go.main.App.UpdateClipData(clipID, fileData.content_type, fileData.data, fileData.name);
                invalidateClipMedia(clipID);
                overwrittenCount++;
            } catch (error) {
                console.error('Error overwriting clip:', error);
                failedCount++;
            }
        }

        skippedCount += result.skippedCount;

        // Upload new files
        if (result.toUpload.length > 0) {
            try {
                await window.go.main.App.UploadFiles(result.toUpload, minutes, tagId);
                uploadedCount += result.toUpload.length;
            } catch (error) {
                console.error('Error uploading folder group:', error);
                // A partial failure names how many were refused; the rest went in.
                const refused = typeof partialStoreFailure === 'function' ? partialStoreFailure(error) : null;
                const lost = refused === null ? result.toUpload.length : Math.min(refused, result.toUpload.length);
                failedCount += lost;
                uploadedCount += result.toUpload.length - lost;
            }
        }
    }

    // Handle loose files with current folder's autoTagID
    if (looseFiles.length > 0) {
        let autoTagID = 0;
        if (activeTagFilters.length > 0) {
            autoTagID = activeTagFilters[activeTagFilters.length - 1];
        }
        const { read: fileDataArray, unreadable } = await readFilesForUpload(looseFiles);
        failedCount += unreadable.length;

        const result = await checkAndResolveConflicts(fileDataArray, autoTagID);
        if (result) {
            for (const { clipID, fileData } of result.toOverwrite) {
                try {
                    await window.go.main.App.UpdateClipData(clipID, fileData.content_type, fileData.data, fileData.name);
                    invalidateClipMedia(clipID);
                    overwrittenCount++;
                } catch (error) {
                    console.error('Error overwriting clip:', error);
                    failedCount++;
                }
            }
            skippedCount += result.skippedCount;
            if (result.toUpload.length > 0) {
                try {
                    await window.go.main.App.UploadFiles(result.toUpload, minutes, autoTagID);
                    uploadedCount += result.toUpload.length;
                } catch (error) {
                    console.error('Error uploading loose files:', error);
                    const refused = typeof partialStoreFailure === 'function' ? partialStoreFailure(error) : null;
                    const lost = refused === null ? result.toUpload.length : Math.min(refused, result.toUpload.length);
                    failedCount += lost;
                    uploadedCount += result.toUpload.length - lost;
                }
            }
        } else {
            skippedCount += looseFiles.length;
        }
    }

    // Report results accurately
    if (failedCount > 0 || skippedCount > 0 || overwrittenCount > 0) {
        const parts = [];
        if (uploadedCount > 0) parts.push(`${uploadedCount} uploaded${uploadExpiryNote()}`);
        if (overwrittenCount > 0) parts.push(`${overwrittenCount} overwritten`);
        if (skippedCount > 0) parts.push(`${skippedCount} skipped`);
        if (failedCount > 0) parts.push(`${failedCount} failed`);
        showToast(`Folder import: ${parts.join(', ')}.`);
    } else if (uploadedCount > 0) {
        showToast(`Folder uploaded${uploadExpiryNote()}.`);
    } else {
        showToast('No files to upload.');
    }
    await loadClips();
}

// Resolves to upload()'s outcome (see wails-api.js), or null when nothing was
// uploaded.
async function handleText(text) {
    // A pasted path is ambiguous — the text itself, or the file it names. Ask
    // (or apply the standing preference from Settings), but only when the path
    // actually resolves to a file on this machine. Waits out startup so a paste
    // in the first moments still honours the stored preference.
    let behavior = 'ask';
    if (window.whenPastePathBehaviorReady) {
        behavior = await window.whenPastePathBehaviorReady();
    }
    if (behavior !== 'text') {
        const probes = await resolvePastedFilePaths(text);
        if (probes) {
            const choice = behavior === 'file' ? 'file' : await showPathPasteDialog(probes);
            if (choice === null) return null; // cancelled — nothing is added
            if (choice === 'file') {
                return uploadFilesFromPaths(probes.map(p => p.path));
            }
        }
    }

    // Convert text to base64
    const base64 = btoa(unescape(encodeURIComponent(text)));
    const ts = Date.now();
    const fileData = {
        name: `pasted_text_${ts}.txt`,
        content_type: 'text/plain',
        data: base64
    };

    return enqueuePaste(() => upload([fileData]));
}

// A text paste: the HTML flavour becomes an .html clip when Settings → Rich
// Text Paste asks for it, otherwise the plain text goes through handleText as
// it always has (including pasted-path disambiguation).
async function handlePastedText(text, html) {
    let behavior = 'text';
    if (window.whenPasteHtmlBehaviorReady) {
        behavior = await window.whenPasteHtmlBehaviorReady();
    }
    const flavor = pasteFlavor(text, html, behavior);
    if (flavor === 'html') return handleHtml(html);
    if (flavor === 'text') return handleText(text);
}

async function handleHtml(html) {
    const doc = pastedHtmlDocument(html);
    if (!doc) return;
    const fileData = {
        name: `pasted_html_${Date.now()}.html`,
        content_type: 'text/html',
        data: btoa(unescape(encodeURIComponent(doc))),
    };
    return enqueuePaste(() => upload([fileData]));
}

// Reads each path off disk and uploads it as a clip, the same way a dropped
// file would be — including duplicate detection and folder auto-tagging.
// Resolves to upload()'s outcome, or null when no file could be read.
//
// Queued behind any in-flight paste: two fast Cmd+V of the same path would
// otherwise both pass the duplicate check before either clip was committed, and
// land as duplicates.
function uploadFilesFromPaths(paths) {
    return enqueuePaste(async () => {
        // One path that cannot be read (no permission, gone since it was
        // checked) used to abandon every file of the batch. It is skipped and
        // named in the upload's summary; the rest go in.
        const fileDataArray = [];
        const unreadable = [];
        for (const path of paths) {
            try {
                fileDataArray.push(await window.go.main.App.ReadFileFromPath(path));
            } catch (error) {
                console.error('Error reading pasted path:', path, error);
                unreadable.push(path.split(/[/\\]/).pop());
            }
        }
        if (fileDataArray.length === 0) {
            if (unreadable.length > 0) showToast(unreadableNote(unreadable), 'error');
            return null;
        }
        return upload(fileDataArray, { unreadable });
    });
}

async function loadHiddenTags() {
    try {
        const tags = await window.go.main.App.GetHiddenTags();
        setHiddenTagsState(tags);
    } catch (error) {
        console.error('Error loading hidden tags:', error);
        setHiddenTagsState([]);
    }
}

// --- Initial Load ---
window.addEventListener('load', async () => {
    window.__appReady = false;
    try {
        await loadPluginUIActions();
        await loadTags();
        await loadHiddenTags();
        if (typeof initTransferCapabilities === 'function') {
            await initTransferCapabilities();
        }

        // Marquee (rubber-band) selection
        initMarqueeSelect({
            gallery: document.getElementById('gallery'),
            selectedIds,
            updateBulkToolbar,
        });

        // Load sort preferences
        try {
            const savedField = await window.go.main.App.GetSetting('sort_field');
            const savedDir = await window.go.main.App.GetSetting('sort_dir');
            if (['date', 'name', 'size', 'type'].includes(savedField)) currentSortField = savedField;
            if (['asc', 'desc'].includes(savedDir)) currentSortDir = savedDir;
        } catch (e) { /* use defaults */ }
        if (typeof updateSortButton === 'function') updateSortButton();

        // Search options (content search persists; "show hidden" is session-only)
        if (typeof initSearchOptions === 'function') {
            await initSearchOptions();
        }

        // Last-used plugin action options (dialogs reopen with them prefilled)
        if (typeof loadPluginOptionMemory === 'function') {
            await loadPluginOptionMemory();
        }

        // Lightbox backdrop click behaviour (default: close)
        try {
            const backdropSetting = await window.go.main.App.GetSetting('lightbox_close_on_backdrop');
            lightboxCloseOnBackdrop = backdropSetting !== 'false';
        } catch (e) { /* use default */ }

        // Folder mode toggle
        const folderModeBtn = document.getElementById('folder-mode-btn');
        if (folderModeBtn) {
            folderModeBtn.addEventListener('click', toggleFolderMode);
        }

        await loadClips();
        setupEditorListeners();

        // --- Register Keyboard Shortcuts ---

        // System
        ShortcutManager.register({
            id: 'show-cheatsheet', label: 'Show Shortcuts', category: 'system',
            defaultKey: '?', context: 'app',
            callback: () => {
                if (ShortcutManager.isCheatSheetOpen()) {
                    ShortcutManager.closeCheatSheet();
                } else {
                    ShortcutManager.openCheatSheet();
                }
            }
        });
        ShortcutManager.register({
            id: 'close-modal', label: 'Close / Dismiss', category: 'system',
            defaultKey: 'Escape', context: 'global',
            callback: () => {
                if (ShortcutManager.isCheatSheetOpen()) {
                    ShortcutManager.closeCheatSheet();
                    return;
                }
                if (!navDrawer.classList.contains('translate-x-full')) {
                    closeDrawer();
                    return;
                }
            }
        });

        // Quit (desktop only). There is no menu bar with a Quit item, and with
        // "keep running when the window is closed" the close button only hides
        // the window. Unsaved editor changes are asked about natively first.
        if (typeof window.go?.main?.App?.QuitApp === 'function') {
            ShortcutManager.register({
                id: 'quit-app', label: 'Quit mahpastes', category: 'system',
                defaultKey: 'mod+q', context: 'global', firesInInputs: true,
                callback: () => window.quitApp?.()
            });
        }

        // Navigation
        ShortcutManager.register({
            id: 'focus-search', label: 'Focus Search', category: 'navigation',
            defaultKey: '/', context: 'gallery',
            callback: () => {
                document.getElementById('search-input')?.focus();
                ShortcutManager.clearFocus();
            }
        });
        ShortcutManager.register({
            id: 'toggle-archive', label: 'Toggle Archive View', category: 'navigation',
            defaultKey: 'a', context: 'gallery',
            callback: () => toggleViewMode()
        });
        ShortcutManager.register({
            id: 'toggle-folder', label: 'Toggle Folder Mode', category: 'navigation',
            defaultKey: 'f', context: 'gallery',
            callback: () => toggleFolderMode()
        });
        ShortcutManager.register({
            id: 'open-watch', label: 'Open Watch View', category: 'navigation',
            defaultKey: 'w', context: 'gallery',
            callback: () => { if (typeof switchView === 'function') switchView(currentView === 'watch' ? 'clips' : 'watch'); }
        });
        ShortcutManager.register({
            id: 'open-serve', label: 'Open Serve View', category: 'navigation',
            defaultKey: 's', context: 'gallery',
            callback: () => { if (typeof switchView === 'function') switchView(currentView === 'serve' ? 'clips' : 'serve'); }
        });
        // Share, the REST API dialog and Maintenance were reachable from the
        // drawer only: no menu bar item, no rebindable action, no cheat-sheet
        // row. They have no key by default (the free single letters are few);
        // one can be given in Settings.
        ShortcutManager.register({
            id: 'open-share', label: 'Open Share View', category: 'navigation',
            defaultKey: null, context: 'gallery',
            callback: () => { if (typeof switchView === 'function') switchView(currentView === 'share' ? 'clips' : 'share'); }
        });
        ShortcutManager.register({
            id: 'open-api', label: 'Open REST API Settings', category: 'navigation',
            defaultKey: null, context: 'gallery',
            callback: () => { if (typeof openApiModal === 'function') openApiModal(); }
        });
        ShortcutManager.register({
            id: 'open-maintenance', label: 'Open Maintenance', category: 'navigation',
            defaultKey: null, context: 'gallery',
            callback: () => { if (typeof openMaintenance === 'function') openMaintenance(); }
        });
        // Folder import. Desktop-only: in server mode the bindings throw and
        // the drawer entry is hidden, so the shortcut is a no-op there too.
        ShortcutManager.register({
            id: 'open-import', label: 'Import Folder', category: 'navigation',
            defaultKey: 'i', context: 'gallery',
            callback: () => {
                if (window.mahpastesMode === 'server') return;
                if (typeof ImportWizard !== 'undefined') ImportWizard.openFromPicker();
            }
        });

        // In-wizard keys. These live in the exclusive 'import-wizard' context,
        // so they do not collide with gallery's 's' or clip's 'd'. Note that
        // ShortcutManager drops single-letter keys while focus is in an input,
        // which is what keeps typing "d" into the tag field from marking the
        // file for deletion.
        const wizardKey = (id, label, key, fn) => ShortcutManager.register({
            id, label, category: 'import', defaultKey: key, context: 'import-wizard',
            callback: () => { if (typeof ImportWizard !== 'undefined') fn(ImportWizard); }
        });
        wizardKey('import.import', 'Import this file', 'i', w => w.chooseAction('import'));
        wizardKey('import.delete', 'Delete this file', 'd', w => w.chooseAction('delete'));
        wizardKey('import.both', 'Import and delete', 'b', w => w.chooseAction('import_delete'));
        wizardKey('import.skip', 'Skip this file', 's', w => w.chooseAction('skip'));
        wizardKey('import.repeat', 'Repeat last action', 'r', w => w.repeatLast());
        wizardKey('import.next', 'Next file', 'ArrowRight', w => w.goNext());
        wizardKey('import.prev', 'Previous file', 'ArrowLeft', w => w.goPrev());
        wizardKey('import.summary', 'Review all', 'g', w => w.showSummary());
        // Apply is deliberately unbound: it is the one irreversible step and
        // should cost a deliberate click.

        ShortcutManager.register({
            id: 'open-settings', label: 'Open Settings', category: 'navigation',
            defaultKey: ',', context: 'app',
            callback: () => { if (typeof openSettings === 'function') openSettings(); }
        });
        ShortcutManager.register({
            id: 'open-plugins', label: 'Open Plugins', category: 'navigation',
            defaultKey: 'p', context: 'gallery',
            callback: () => { if (typeof openPlugins === 'function') openPlugins(); }
        });
        ShortcutManager.register({
            id: 'open-drawer', label: 'Open Menu', category: 'navigation',
            defaultKey: 'm', context: 'app',
            callback: () => openDrawer()
        });

        // Gallery
        ShortcutManager.register({
            id: 'upload-clip', label: 'Upload / Add Clip', category: 'gallery',
            defaultKey: 'n', context: 'gallery',
            callback: () => fileInput.click()
        });
        ShortcutManager.register({
            id: 'select-all', label: 'Select All', category: 'gallery',
            defaultKey: 'mod+a', context: 'gallery',
            callback: () => {
                selectAllCheckbox.checked = !selectAllCheckbox.checked;
                toggleSelectAll();
            }
        });
        ShortcutManager.register({
            id: 'clear-temp', label: 'Clear Temp Files', category: 'gallery',
            defaultKey: 'mod+shift+Delete', context: 'gallery',
            callback: () => deleteAllTempFiles()
        });

        // Grid navigation — registered so actions appear in settings/cheat sheet
        // and honor user key overrides. Uses 'clip' context so arrow keys only fire
        // when a gallery clip is focused, leaving other rovers (view tabs, tag filter,
        // bulk toolbar) free to handle their own arrow keys in bubble phase.
        ShortcutManager.register({
            id: 'grid-up', label: 'Navigate Up', category: 'gallery',
            defaultKey: 'ArrowUp', context: 'clip',
            callback: () => window.__galleryRover?.navigate('up')
        });
        ShortcutManager.register({
            id: 'grid-down', label: 'Navigate Down', category: 'gallery',
            defaultKey: 'ArrowDown', context: 'clip',
            callback: () => window.__galleryRover?.navigate('down')
        });
        ShortcutManager.register({
            id: 'grid-left', label: 'Navigate Left', category: 'gallery',
            defaultKey: 'ArrowLeft', context: 'clip',
            callback: () => window.__galleryRover?.navigate('left')
        });
        ShortcutManager.register({
            id: 'grid-right', label: 'Navigate Right', category: 'gallery',
            defaultKey: 'ArrowRight', context: 'clip',
            callback: () => window.__galleryRover?.navigate('right')
        });

        // Clip actions (when a clip has keyboard focus)
        ShortcutManager.register({
            id: 'clip-open', label: 'Open', category: 'clip',
            defaultKey: 'Enter', context: 'clip',
            callback: () => {
                const clip = ShortcutManager.getFocusedClip();
                if (!clip) return;
                if (clip.dataset.folder) {
                    // Folder card — navigate into the folder, focus first item
                    navigateToFolder(parseInt(clip.dataset.folder, 10), { focusFirst: true });
                    return;
                }
                const viewBtn = clip.querySelector('[data-action="open-lightbox"]');
                if (viewBtn) viewBtn.click();
            }
        });
        // Copy-to-host-clipboard is desktop-only; skip these in server mode so
        // the shortcuts aren't a guaranteed "Failed to copy" toast.
        if (window.mahpastesMode !== 'server') {
            ShortcutManager.register({
                id: 'clip-copy-as', label: 'Copy As…', category: 'clip',
                defaultKey: 'shift+c', context: 'clip',
                callback: () => {
                    const id = ShortcutManager.getFocusedClipId();
                    if (id) PasteAs.gallery([id]);
                }
            });
            ShortcutManager.register({
                id: 'clip-copy', label: 'Copy Clip', category: 'clip',
                defaultKey: 'c', context: 'clip',
                callback: () => {
                    const id = ShortcutManager.getFocusedClipId();
                    if (id) copyFileToClipboard(id);
                }
            });
        }
        ShortcutManager.register({
            id: 'clip-delete', label: 'Delete Clip', category: 'clip',
            defaultKey: 'd', context: 'clip',
            callback: () => {
                const id = ShortcutManager.getFocusedClipId();
                if (id) deleteClip(id);
            }
        });
        ShortcutManager.register({
            id: 'clip-archive', label: 'Archive / Unarchive', category: 'clip',
            defaultKey: 'e', context: 'clip',
            callback: () => {
                const id = ShortcutManager.getFocusedClipId();
                if (id) toggleArchiveClip(id);
            }
        });
        ShortcutManager.register({
            id: 'clip-download', label: 'Download Clip', category: 'clip',
            defaultKey: 'mod+d', context: 'clip',
            callback: () => {
                const id = ShortcutManager.getFocusedClipId();
                if (id) saveClipToFile(id);
            }
        });
        ShortcutManager.register({
            id: 'clip-tag', label: 'Tag Clip', category: 'clip',
            defaultKey: 't', context: 'clip',
            callback: () => {
                const clip = ShortcutManager.getFocusedClip();
                if (!clip) return;
                const id = parseInt(clip.dataset.id, 10);
                const tagBtn = clip.querySelector('[data-action="tags"]') || clip.querySelector('[data-action="menu"]');
                if (tagBtn) openTagPopover(id, tagBtn);
            }
        });
        ShortcutManager.register({
            id: 'clip-select', label: 'Select / Deselect', category: 'clip',
            defaultKey: 'Space', context: 'clip',
            callback: () => {
                const clip = ShortcutManager.getFocusedClip();
                if (!clip) return;
                const checkbox = clip.querySelector('.clip-checkbox');
                if (checkbox) {
                    checkbox.checked = !checkbox.checked;
                    checkbox.dispatchEvent(new Event('change', { bubbles: true }));
                }
            }
        });
        ShortcutManager.register({
            id: 'clip-context-menu', label: 'Open Context Menu', category: 'clip',
            defaultKey: 'mod+Enter', context: 'clip',
            callback: () => {
                const focused = ShortcutManager.getFocusedClip();
                if (!focused) return;
                // A folder card has its own menu (Open, Move, Rename, Serve,
                // Share, Hide), which this key used to pass over in silence.
                if (focused.dataset.folder) {
                    const tag = allTags.find(t => t.id === parseInt(focused.dataset.folder, 10));
                    if (tag && typeof FolderContextMenu !== 'undefined') FolderContextMenu.openFor(tag, focused);
                    return;
                }
                const clipId = focused.dataset.id;
                // Mirror right-click: a multi-selection containing this clip
                // gets the bulk actions instead of the single-clip menu.
                if (selectedIds.size > 1 && selectedIds.has(Number(clipId))) {
                    const rect = focused.getBoundingClientRect();
                    openBulkContextMenu({
                        top: rect.top, left: rect.left, right: rect.right,
                        bottom: rect.bottom, width: rect.width, height: rect.height,
                    }, focused);
                    return;
                }
                const menuBtn = focused.querySelector('[data-action="menu"]');
                if (menuBtn && clipId) {
                    menuBtn.click();
                }
            }
        });

        // Bulk actions
        ShortcutManager.register({
            id: 'bulk-clear', label: 'Clear Selection', category: 'bulk',
            defaultKey: 'Escape', context: 'bulk',
            callback: () => cancelSelection()
        });
        if (window.mahpastesMode !== 'server') {
            ShortcutManager.register({
                id: 'bulk-copy-as', label: 'Copy As…', category: 'bulk',
                defaultKey: 'shift+c', context: 'bulk',
                callback: () => {
                    PasteAs.gallery([...selectedIds]);
                }
            });
            ShortcutManager.register({
                id: 'bulk-copy', label: 'Copy Selected', category: 'bulk',
                defaultKey: 'c', context: 'bulk',
                callback: () => bulkCopyFiles()
            });
            ShortcutManager.register({
                id: 'bulk-copy-mod', label: 'Copy Selected (Mod)', category: 'bulk',
                defaultKey: 'mod+c', context: 'bulk',
                callback: () => bulkCopyFiles()
            });
        }
        ShortcutManager.register({
            id: 'bulk-delete', label: 'Delete Selected', category: 'bulk',
            defaultKey: 'd', context: 'bulk',
            callback: () => bulkDelete()
        });
        ShortcutManager.register({
            id: 'bulk-archive', label: 'Archive Selected', category: 'bulk',
            defaultKey: 'e', context: 'bulk',
            callback: () => bulkArchive()
        });
        ShortcutManager.register({
            id: 'bulk-download', label: 'Download Selected', category: 'bulk',
            defaultKey: 'mod+d', context: 'bulk',
            callback: () => bulkDownload()
        });
        ShortcutManager.register({
            id: 'bulk-tag', label: 'Tag Selected', category: 'bulk',
            defaultKey: 't', context: 'bulk',
            callback: () => {
                const btn = document.getElementById('bulk-tag-btn');
                if (btn) btn.click();
            }
        });
        ShortcutManager.register({
            id: 'bulk-expire', label: 'Set Expiration', category: 'bulk',
            defaultKey: 'x', context: 'bulk',
            callback: () => {
                const btn = document.getElementById('bulk-expiry-btn');
                if (btn) btn.click();
            }
        });

        // Lightbox
        ShortcutManager.register({
            id: 'lightbox-close', label: 'Close Lightbox', category: 'lightbox',
            defaultKey: 'Escape', context: 'lightbox',
            callback: () => {
                if (ContextMenu.isOpen()) {
                    ContextMenu.close();
                    document.getElementById('lightbox-file-menu-trigger')?.focus();
                    return;
                }
                if (document.getElementById('lightbox-plugin-menu')) {
                    closeLightboxPluginMenu(true);
                    document.getElementById('lightbox-plugin-menu-trigger')?.focus();
                    return;
                }
                window.LightboxController.close();
            }
        });
        ShortcutManager.register({ id: 'lightbox-next', label: 'Next Media', category: 'lightbox', defaultKey: 'ArrowRight', context: 'lightbox', callback: () => window.LightboxController.command('next') });
        ShortcutManager.register({ id: 'lightbox-prev', label: 'Previous Media', category: 'lightbox', defaultKey: 'ArrowLeft', context: 'lightbox', callback: () => window.LightboxController.command('previous') });
        ShortcutManager.register({ id: 'lightbox-zoom-in', label: 'Zoom In', category: 'lightbox', defaultKey: '+', context: 'lightbox', callback: () => window.LightboxController.command('zoom-in') });
        ShortcutManager.register({ id: 'lightbox-zoom-out', label: 'Zoom Out', category: 'lightbox', defaultKey: '-', context: 'lightbox', callback: () => window.LightboxController.command('zoom-out') });
        ShortcutManager.register({ id: 'lightbox-fit', label: 'Fit Image', category: 'lightbox', defaultKey: '0', context: 'lightbox', callback: () => window.LightboxController.command('fit') });
        ShortcutManager.register({ id: 'lightbox-actual', label: 'Actual Size', category: 'lightbox', defaultKey: '1', context: 'lightbox', callback: () => window.LightboxController.command('actual-size') });
        ShortcutManager.register({ id: 'lightbox-pan-left', label: 'Pan Left', category: 'lightbox', defaultKey: 'shift+ArrowLeft', context: 'lightbox', callback: () => window.LightboxController.command('pan', { dx: 48, dy: 0 }) });
        ShortcutManager.register({ id: 'lightbox-pan-right', label: 'Pan Right', category: 'lightbox', defaultKey: 'shift+ArrowRight', context: 'lightbox', callback: () => window.LightboxController.command('pan', { dx: -48, dy: 0 }) });
        ShortcutManager.register({ id: 'lightbox-pan-up', label: 'Pan Up', category: 'lightbox', defaultKey: 'shift+ArrowUp', context: 'lightbox', callback: () => window.LightboxController.command('pan', { dx: 0, dy: 48 }) });
        ShortcutManager.register({ id: 'lightbox-pan-down', label: 'Pan Down', category: 'lightbox', defaultKey: 'shift+ArrowDown', context: 'lightbox', callback: () => window.LightboxController.command('pan', { dx: 0, dy: -48 }) });
        ShortcutManager.register({ id: 'lightbox-edit', label: 'Open Editor', category: 'lightbox', defaultKey: 'e', context: 'lightbox', callback: () => window.LightboxController.command('edit') });
        // The card keys do nothing while the viewer is open (their context is
        // the focused card), so the viewer has its own for the clip on screen.
        // E stays Edit here; archive is A.
        // A held key does not repeat: each press archives one clip and moves on,
        // so a repeat would run through the list.
        ShortcutManager.register({ id: 'lightbox-delete', label: 'Delete Clip', category: 'lightbox', defaultKey: 'd', context: 'lightbox', callback: (e) => { if (!e?.repeat) window.LightboxController.command('file-action', { action: 'delete' }); } });
        ShortcutManager.register({ id: 'lightbox-archive', label: 'Archive / Unarchive', category: 'lightbox', defaultKey: 'a', context: 'lightbox', callback: (e) => { if (!e?.repeat) window.LightboxController.command('file-action', { action: 'archive' }); } });
        ShortcutManager.register({ id: 'lightbox-tags', label: 'Edit Tags', category: 'lightbox', defaultKey: 't', context: 'lightbox', callback: () => window.LightboxController.command('file-action', { action: 'tags' }) });
        ShortcutManager.register({ id: 'lightbox-menu', label: 'Open Actions Menu', category: 'lightbox', defaultKey: 'mod+Enter', context: 'lightbox', callback: () => {
            if (!ContextMenu.isOpen()) document.getElementById('lightbox-file-menu-trigger')?.click();
        } });
        if (window.mahpastesMode !== 'server') {
            ShortcutManager.register({ id: 'lightbox-copy', label: 'Copy Image', category: 'lightbox', defaultKey: 'mod+c', context: 'lightbox', callback: () => window.LightboxController.command('copy') });
        }

        // Comparison
        ShortcutManager.register({
            id: 'compare-mode-fade', label: 'Fade Mode', category: 'comparison',
            defaultKey: '1', context: 'comparison',
            callback: () => { comparisonMode = 'fade'; comparisonRange.value = 50; updateComparisonView(); }
        });
        ShortcutManager.register({
            id: 'compare-mode-slider', label: 'Slider Mode', category: 'comparison',
            defaultKey: '2', context: 'comparison',
            callback: () => { comparisonMode = 'slider'; comparisonRange.value = 50; updateComparisonView(); }
        });
        ShortcutManager.register({
            id: 'compare-mode-diff', label: 'Diff Mode', category: 'comparison',
            defaultKey: '3', context: 'comparison',
            callback: () => { comparisonMode = 'diff'; comparisonRange.value = 30; updateComparisonView(); }
        });
        ShortcutManager.register({
            id: 'compare-swap', label: 'Swap Images', category: 'comparison',
            defaultKey: 's', context: 'comparison',
            callback: () => swapComparisonImages()
        });
        ShortcutManager.register({
            id: 'compare-zoom-in', label: 'Zoom In', category: 'comparison',
            defaultKey: '+', context: 'comparison',
            callback: () => { zoomLevel = Math.min(zoomLevel * 1.2, 5); updateComparisonView(); }
        });
        ShortcutManager.register({
            id: 'compare-zoom-out', label: 'Zoom Out', category: 'comparison',
            defaultKey: '-', context: 'comparison',
            callback: () => { zoomLevel = Math.max(zoomLevel / 1.2, 0.1); updateComparisonView(); }
        });
        ShortcutManager.register({
            id: 'compare-zoom-fit', label: 'Fit to Viewport', category: 'comparison',
            defaultKey: '0', context: 'comparison',
            callback: () => zoomFit()
        });
        ShortcutManager.register({
            id: 'compare-range-left', label: 'Adjust Range Left', category: 'comparison',
            defaultKey: 'ArrowLeft', context: 'comparison',
            callback: () => {
                comparisonRange.value = Math.max(0, parseInt(comparisonRange.value) - 5);
                updateComparisonView();
            }
        });
        ShortcutManager.register({
            id: 'compare-range-right', label: 'Adjust Range Right', category: 'comparison',
            defaultKey: 'ArrowRight', context: 'comparison',
            callback: () => {
                comparisonRange.value = Math.min(100, parseInt(comparisonRange.value) + 5);
                updateComparisonView();
            }
        });
        ShortcutManager.register({
            id: 'compare-close', label: 'Close Comparison', category: 'comparison',
            defaultKey: 'Escape', context: 'comparison',
            callback: () => closeComparisonModal()
        });

        // --- Editor shortcuts ---
        // Image-only actions use a child context so they never consume keys in
        // the text editor. Shared Save/Close actions remain in `editor`.
        ShortcutManager.register({ id: 'editor.brush',     label: 'Brush tool',        category: 'editor', context: 'image-editor', defaultKey: 'b', callback: () => selectTool('brush') });
        ShortcutManager.register({ id: 'editor.eraser',    label: 'Eraser tool',       category: 'editor', context: 'image-editor', defaultKey: 'e', callback: () => selectTool('eraser') });
        ShortcutManager.register({ id: 'editor.line',      label: 'Line tool',         category: 'editor', context: 'image-editor', defaultKey: 'l', callback: () => selectTool('line') });
        ShortcutManager.register({ id: 'editor.rectangle', label: 'Rectangle tool',    category: 'editor', context: 'image-editor', defaultKey: 'u', callback: () => selectTool('rectangle') });
        ShortcutManager.register({ id: 'editor.circle',    label: 'Circle tool',       category: 'editor', context: 'image-editor', defaultKey: 'o', callback: () => selectTool('circle') });
        ShortcutManager.register({ id: 'editor.arrow',     label: 'Arrow tool',        category: 'editor', context: 'image-editor', defaultKey: 'w', callback: () => selectTool('arrow') });
        ShortcutManager.register({ id: 'editor.text',      label: 'Text tool',         category: 'editor', context: 'image-editor', defaultKey: 't', callback: () => selectTool('text') });
        ShortcutManager.register({ id: 'editor.undo',      label: 'Undo',              category: 'editor', context: 'image-editor', defaultKey: 'mod+z', callback: () => EditorCore.undo() });
        ShortcutManager.register({ id: 'editor.redo',      label: 'Redo',              category: 'editor', context: 'image-editor', defaultKey: 'mod+shift+z', callback: () => EditorCore.redo() });
        ShortcutManager.register({ id: 'editor.redo-y',    label: 'Redo (Alt)',        category: 'editor', context: 'image-editor', defaultKey: 'mod+y', callback: () => EditorCore.redo() });
        ShortcutManager.register({ id: 'editor.eyedropper', label: 'Eyedropper',        category: 'editor', context: 'image-editor', defaultKey: 'i', callback: () => { selectTool('eyedropper'); updateToolButtons(); } });
        ShortcutManager.register({ id: 'editor.select',     label: 'Select tool',       category: 'editor', context: 'image-editor', defaultKey: 'v', callback: () => { selectTool('select'); updateToolButtons(); } });
        ShortcutManager.register({ id: 'editor.select_all', label: 'Select all',       category: 'editor', context: 'image-editor', defaultKey: 'mod+a', callback: () => { if (typeof SelectTool !== 'undefined') SelectTool.selectAll(); } });
        ShortcutManager.register({ id: 'editor.copy',      label: 'Copy selection',    category: 'editor', context: 'image-editor', defaultKey: 'mod+c', callback: () => { if (typeof SelectTool !== 'undefined') SelectTool.copySelection(); } });
        ShortcutManager.register({ id: 'editor.paste',     label: 'Paste selection',   category: 'editor', context: 'image-editor', defaultKey: 'mod+v', callback: () => { if (typeof SelectTool !== 'undefined') SelectTool.pasteSelection(); } });
        ShortcutManager.register({ id: 'editor.delete_sel', label: 'Delete selection', category: 'editor', context: 'image-editor', defaultKey: 'Delete', callback: () => { if (typeof SelectTool !== 'undefined') SelectTool.deleteSelection(); } });
        ShortcutManager.register({ id: 'editor.backspace_sel', label: 'Delete selection (Backspace)', category: 'editor', context: 'image-editor', defaultKey: 'Backspace', callback: () => { if (typeof SelectTool !== 'undefined') SelectTool.deleteSelection(); } });
        ShortcutManager.register({ id: 'editor.anonymize',  label: 'Anonymize tool',    category: 'editor', context: 'image-editor', defaultKey: 'x', callback: () => { selectTool('anonymize'); updateToolButtons(); } });
        ShortcutManager.register({ id: 'editor.crop',       label: 'Crop tool',         category: 'editor', context: 'image-editor', defaultKey: 'c', callback: () => { selectTool('crop'); updateToolButtons(); } });
        ShortcutManager.register({ id: 'editor.confirm',    label: 'Confirm crop/selection', category: 'editor', context: 'image-editor', defaultKey: 'Enter', callback: () => {
            if (EditorCore.activeToolName === 'crop' && typeof CropTool !== 'undefined') CropTool.confirm();
            else if (EditorCore.activeToolName === 'select' && typeof SelectTool !== 'undefined') SelectTool.confirmSelection();
        }});
        ShortcutManager.register({ id: 'editor.rotate_cw',  label: 'Rotate 90° CW',   category: 'editor', context: 'image-editor', defaultKey: 'r', callback: () => TransformTool.rotateCW() });
        ShortcutManager.register({ id: 'editor.rotate_ccw', label: 'Rotate 90° CCW',   category: 'editor', context: 'image-editor', defaultKey: 'shift+r', callback: () => TransformTool.rotateCCW() });
        // Save overwrites the open clip; Save As keeps the older `editor.save` id
        // so a stored override for it still means "save as new clip". Both fire
        // with the caret in the text editor or a field of the editor's header.
        ShortcutManager.register({ id: 'editor.save_in_place', label: 'Save',          category: 'editor', context: 'editor', defaultKey: 'mod+s', firesInInputs: true, callback: () => saveEditorFromShortcut() });
        ShortcutManager.register({ id: 'editor.save',      label: 'Save as new clip',  category: 'editor', context: 'editor', defaultKey: 'mod+shift+s', firesInInputs: true, callback: () => saveEditorContent() });
        ShortcutManager.register({ id: 'editor.zoom_fit',  label: 'Zoom to fit',       category: 'editor', context: 'image-editor', defaultKey: 'mod+0', callback: () => ZoomTool.zoomToFit() });
        ShortcutManager.register({ id: 'editor.zoom_100',  label: 'Zoom to 100%',      category: 'editor', context: 'image-editor', defaultKey: 'mod+1', callback: () => ZoomTool.zoomTo100() });
        ShortcutManager.register({ id: 'editor.zoom_in',   label: 'Zoom in',           category: 'editor', context: 'image-editor', defaultKey: 'mod+=', callback: () => ZoomTool.zoomIn() });
        ShortcutManager.register({ id: 'editor.zoom_out',  label: 'Zoom out',          category: 'editor', context: 'image-editor', defaultKey: 'mod+-', callback: () => ZoomTool.zoomOut() });
        // Generalized from the Markdown-only 'editor.markdown_preview'. A stored
        // override for the old ID is migrated once by ShortcutManager; the default
        // binding is unchanged.
        ShortcutManager.register({ id: 'editor.preview_toggle', label: 'Toggle Preview/Edit', category: 'editor', context: 'text-editor', defaultKey: 'mod+shift+p', firesInInputs: true, callback: () => TextClipEditor.togglePreviewMode() });
        ShortcutManager.register({ id: 'editor.close',     label: 'Close editor',      category: 'editor', context: 'editor', defaultKey: 'Escape', callback: () => {
            // A drag in progress is the innermost thing Escape can back out of.
            if (EditorCore.cancelGesture()) return;
            if (typeof TextTool !== 'undefined' && TextTool.isActive) {
                TextTool.cancelTextInput();
                return;
            }
            if (EditorCore.activeToolName === 'crop' && typeof CropTool !== 'undefined') {
                CropTool.cancel();
                return;
            }
            if (EditorCore.activeToolName === 'select' && typeof SelectTool !== 'undefined' && SelectTool.hasSelection()) {
                SelectTool.cancelSelectionKey();
                return;
            }
            closeEditor();
        } });
        ShortcutManager.register({ id: 'editor.size_up',    label: 'Increase brush size', category: 'editor', context: 'image-editor', defaultKey: ']', callback: () => adjustBrushSize(2) });
        ShortcutManager.register({ id: 'editor.size_down',  label: 'Decrease brush size', category: 'editor', context: 'image-editor', defaultKey: '[', callback: () => adjustBrushSize(-2) });
        ShortcutManager.register({ id: 'editor.opacity_up', label: 'Increase opacity',    category: 'editor', context: 'image-editor', defaultKey: '}', callback: () => adjustOpacity(0.1) });
        ShortcutManager.register({ id: 'editor.opacity_down', label: 'Decrease opacity',  category: 'editor', context: 'image-editor', defaultKey: '{', callback: () => adjustOpacity(-0.1) });

        // Initialize the shortcut manager (loads user overrides and starts listening)
        await ShortcutManager.init();

        // View tabs roving tabindex — arrow keys navigate between Clips/Watch/Serve tabs
        const viewTabsContainer = document.querySelector('[role="tablist"]');
        if (viewTabsContainer) {
            RovingTabindex.create({
                container: viewTabsContainer,
                itemSelector: '[role="tab"]',
                orientation: 'horizontal',
                wrap: false,
                onActivate: (tab) => tab.click(),
            });
        }

        // Gallery roving tabindex — single Tab stop, arrow keys navigate within
        const galleryRover = RovingTabindex.create({
            container: gallery,
            itemSelector: ':scope > li',
            orientation: 'grid',
            columns: () => {
                const style = getComputedStyle(gallery);
                const columns = style.getPropertyValue('grid-template-columns');
                if (!columns || columns === 'none') return 1;
                return columns.split(' ').filter(c => c.trim()).length;
            },
            wrap: false,
            onActivate: (item) => {
                if (item.dataset.folder) {
                    // Folder card — navigate into the folder, focus first item
                    navigateToFolder(parseInt(item.dataset.folder, 10), { focusFirst: true });
                } else {
                    // Clip card — open lightbox / editor
                    const openBtn = item.querySelector('[data-action="open-lightbox"]');
                    if (openBtn) openBtn.click();
                }
            },
        });
        window.__galleryRover = galleryRover;
        Object.assign(window.__testHelpers, {
            galleryRover: galleryRover,
        });

        // Attach folder empty-space context menu to the gallery
        if (typeof FolderEmptyContextMenu !== 'undefined') {
            FolderEmptyContextMenu.attach(gallery);
        }

        // Cheat sheet close handlers
        const cheatsheetClose = document.getElementById('shortcuts-cheatsheet-close');
        const cheatsheetOverlay = document.getElementById('shortcuts-cheatsheet');
        if (cheatsheetClose) {
            cheatsheetClose.addEventListener('click', () => ShortcutManager.closeCheatSheet());
        }
        if (cheatsheetOverlay) {
            cheatsheetOverlay.addEventListener('click', (e) => {
                if (e.target === cheatsheetOverlay) ShortcutManager.closeCheatSheet();
            });
        }

    } catch (error) {
        console.error('Error during app initialization:', error);
    }
    window.__appReady = true;

    // Listen for plugin toast events
    if (window.runtime && window.runtime.EventsOn) {
        window.runtime.EventsOn("plugin:toast", (data) => {
            if (data && data.message) {
                showToast(data.message, data.type || 'info');
            }
        });

        window.runtime.EventsOn("clip:duplicate", (data) => {
            // upload() folds this into its summary toast when the event lands
            // before the upload finishes; one arriving later shows on its own.
            window.__duplicateUploadEvents = (window.__duplicateUploadEvents || 0) + 1;
            showToast(`Duplicate clip detected — ${data.count} other ${data.count === 1 ? 'copy' : 'copies'} exist.`, 'info');
        });

        // Re-resolve folder-view and tag-filter state on any tag change.
        // tag:updated (rename), tag:deleted, tag:merged — all dispatched by Go.
        // handleTagReferenceEvent (tags.js) coalesces a burst into one reload.
        window.runtime.EventsOn('tag:updated', (payload) => {
            window.handleTagReferenceEvent('tag:updated', payload);
        });
        window.runtime.EventsOn('tag:deleted', (payload) => {
            window.handleTagReferenceEvent('tag:deleted', payload);
        });
        window.runtime.EventsOn('tag:merged', (payload) => {
            window.handleTagReferenceEvent('tag:merged', payload);
        });
        // Tags created outside this window's own calls (plugins, REST, a
        // followed share, auto-created ancestors) only need the tag cache
        // refreshed. One create can emit several events (each new ancestor),
        // so coalesce them into a single reload.
        let tagCreatedReloadTimer = null;
        window.runtime.EventsOn('tag:created', () => {
            clearTimeout(tagCreatedReloadTimer);
            tagCreatedReloadTimer = setTimeout(() => {
                tagCreatedReloadTimer = null;
                loadTags().catch((err) => console.error('Failed to reload tags:', err));
            }, 50);
        });

        // macOS side-button navigation arrives as a backend event because
        // WKWebView can't report the buttons reliably to the DOM (see the
        // mouse-nav block above).
        window.runtime.EventsOn('mouse:nav', (direction) => {
            if (direction === 'forward') handleMouseNavForward();
            else handleMouseNavBack();
        });
    }

    // Files and links the OS (or a second launch) asked this window to open.
    // Taken only now, once the gallery and settings are loaded (open-requests.js).
    if (typeof initOpenRequests === 'function') {
        initOpenRequests();
    }

    // On refocus, bring the gallery up to date without paying a full reload
    // for every Cmd-Tab. Changes this app hears about (watch imports, shared
    // clips, tag events) reload the gallery when they arrive, hidden or not.
    // Writes made through the REST API, the mp CLI or a plugin emit no
    // frontend event, but they move the library change counter, so the
    // gallery reloads only when that counter has moved since its listing;
    // otherwise it just sheds the cards whose expiry has passed, in place.
    document.addEventListener('visibilitychange', () => {
        if (document.visibilityState === 'visible' && window.__appReady) {
            refreshGalleryOnRefocus();
        }
    });
});

// Close card menu when clicking outside
document.addEventListener('click', (e) => {
    const menu = document.querySelector('.card-menu-dropdown');
    if (!menu) return;

    // Check if click is on menu or menu trigger
    const isMenuClick = e.target.closest('.card-menu-dropdown');
    const isTriggerClick = e.target.closest('[data-action="menu"], #bulk-more-btn');

    if (!isMenuClick && !isTriggerClick) {
        closeCardMenu();
    }
});

// Close lightbox plugin menu when clicking outside
document.addEventListener('click', (e) => {
    const menu = document.getElementById('lightbox-plugin-menu');
    if (!menu) return;

    const isMenuClick = e.target.closest('#lightbox-plugin-menu');
    const isTriggerClick = e.target.closest('#lightbox-plugin-menu-trigger');

    if (!isMenuClick && !isTriggerClick) {
        closeLightboxPluginMenu();
    }
});

// Close expiration popover when clicking outside
document.addEventListener('click', (e) => {
    const popover = document.querySelector('.expiration-popover');
    if (!popover) return;
    if (!e.target.closest('.expiration-popover') && !e.target.closest('[data-action="set-expiration"]') && !e.target.closest('#bulk-expiry-btn')) {
        closeExpirationPopover();
    }
});

// Handle menu item clicks via event delegation
document.addEventListener('click', (e) => {
    const menuItem = e.target.closest('.card-menu-item');
    if (!menuItem) return;

    e.stopPropagation();
    const action = menuItem.dataset.action;
    const clipId = menuItem.dataset.clipId;

    if (action === 'plugin') {
        // Handle plugin action
        const pluginId = Number(menuItem.dataset.pluginId);
        const actionId = menuItem.dataset.actionId;
        const hasOptions = menuItem.dataset.hasOptions === 'true';

        closeCardMenu();

        // Verify plugin UI actions are loaded
        if (!pluginUIActions || !pluginUIActions.card_actions) {
            console.error('Plugin UI actions not loaded');
            if (typeof showToast === 'function') {
                showToast('Plugin actions not available. Try refreshing the page.', 'error');
            }
            return;
        }

        if (hasOptions && typeof openPluginOptionsDialog === 'function') {
            // Find the full action object from pluginUIActions
            const pluginAction = pluginUIActions.card_actions.find(
                a => a.plugin_id === pluginId && a.id === actionId
            );
            if (pluginAction) {
                openPluginOptionsDialog(pluginAction, [Number(clipId)]);
            } else {
                console.error('Could not find plugin action:', pluginId, actionId);
                if (typeof showToast === 'function') {
                    showToast('Plugin action not found.', 'error');
                }
            }
        } else if (typeof executePluginAction === 'function') {
            // Execute directly - look up action to check async flag
            const pluginAction = pluginUIActions.card_actions.find(
                a => a.plugin_id === pluginId && a.id === actionId
            );
            executePluginAction(pluginId, actionId, [Number(clipId)], {}, pluginAction && pluginAction.async);
        } else {
            console.error('Plugin action handler not available');
            if (typeof showToast === 'function') {
                showToast('Plugin system not initialized.', 'error');
            }
        }
    } else {
        // Handle built-in action
        const triggerBtn = document.querySelector(`[data-action="menu"][data-id="${clipId}"]`);
        handleCardAction(action, clipId, triggerBtn);
    }
});

// Also handle DOMContentLoaded for faster initialization
document.addEventListener('DOMContentLoaded', () => {
    // Set initial state so tests know the event listener is attached
    if (window.__appReady === undefined) {
        window.__appReady = false;
    }
});

// Load all tags and update UI. Loads can overlap (a tag:created reload and
// navigateToFolder's own): only the newest one writes allTags, so an older
// response can never land last, and an older caller waits for the newest so
// it reads current tags when it resumes.
let tagLoadSeq = 0;
let tagLoadLatest = null;
async function loadTags() {
    const seq = ++tagLoadSeq;
    const run = (async () => {
        const tags = await getAllTags();
        if (seq !== tagLoadSeq) return;
        allTags = tags;
        renderTagFilterDropdown();
    })();
    tagLoadLatest = run;
    await run;
    for (let latest = tagLoadLatest; latest !== run; latest = tagLoadLatest) {
        await latest;
        if (latest === tagLoadLatest) break;
    }
}
