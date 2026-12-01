// Wails API - replaces fetch-based api.js
// All methods call Go bindings via window.go.main.App.*

let _pendingFocusAfterLoad = false;

// Generation counter, same idiom as renderFolderCards. Deep search made
// loadClips keystroke-driven, so two runs can now be in flight at once: a slow
// content scan started first can return after a later, narrower one and repaint
// the gallery with stale results. Each run captures its generation and bails as
// soon as a newer one has started.
let _clipLoadGen = 0;
// The backend orders gallery loads by (session, generation), not by arrival:
// Wails runs each call on its own goroutine, so a newer load's request can
// reach Go first, and ordering by arrival would let the older load cancel it.
// The session tells the backend this page's counter started again at 0.
const _clipLoadSession = `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`;
function clipLoadTag(gen) {
    return { load_session: _clipLoadSession, load_gen: gen };
}

// Gallery listings are paged: the first CLIP_PAGE_SIZE clips render, and
// "Load more" under the gallery appends the next page.
const CLIP_PAGE_SIZE = 50;
// What is on screen: the request it came from (minus paging), how many clips
// are loaded, and how many the listing holds in all.
let _galleryView = { key: null, request: null, loaded: 0, total: 0, hasMore: false };
// A gallery load (or "Load more") still running. While one is, a single-clip
// change is not patched into the DOM: the load may have read the listing
// before the change and would paint it back. A fresh reload supersedes it.
let _clipLoadInFlight = 0;
let _loadMoreInFlight = 0;

// Fetch clips from the start of a listing until `want` are loaded or it runs out.
// More than 200 takes several requests; rows that shift between them (an
// upload, a delete) would otherwise render one clip twice, so each id is kept
// once. The offset advances by rows fetched, not rows kept.
async function fetchClipPages(request, want, gen) {
    const clips = [];
    const seen = new Set();
    let fetched = 0;
    let total = 0;
    let hasMore = false;
    do {
        const page = await window.go.main.App.ListClipsPage({
            ...request,
            ...clipLoadTag(gen),
            offset: fetched,
            limit: Math.min(200, want - fetched),
        });
        const got = (page && page.clips) || [];
        fetched += got.length;
        for (const clip of got) {
            const id = Number(clip.id);
            if (seen.has(id)) continue;
            seen.add(id);
            clips.push(clip);
        }
        total = page ? page.total : clips.length;
        hasMore = !!(page && page.has_more);
        if (got.length === 0) break;
    } while (hasMore && fetched < want);
    return { clips, total, hasMore };
}

// The gallery's footer count: clip cards only (folder cards are not clips),
// "50 of 120 clips" while more pages exist, and the visible subset while the
// plain search filter is hiding cards.
function renderGalleryCount() {
    const cards = Array.from(gallery.querySelectorAll(':scope > li[data-id]'));
    const loaded = cards.length;
    const visible = cards.filter(c => c.style.display !== 'none').length;
    const filtering = visible !== loaded;
    if (filtering) {
        updateClipCount(visible, _galleryView.hasMore ? null : loaded, { filtering: true, loaded });
    } else if (_galleryView.hasMore) {
        updateClipCount(loaded, _galleryView.total);
    } else {
        updateClipCount(loaded);
    }
}

// Empty and error states live beside the gallery, never inside it: the
// gallery's children are cards, and everything that walks it assumes so.
// `actions` names the buttons to offer under the message ('add', 'import',
// 'new-folder', 'retry'); none by default.
function showGalleryStatus(message, kind = 'empty', actions = []) {
    const el = document.getElementById('gallery-status');
    if (!el) return;
    renderGalleryStatusActions(actions);
    el.textContent = message;
    el.classList.toggle('text-stone-400', kind !== 'error');
    el.classList.toggle('text-red-500', kind === 'error');
    el.classList.remove('hidden');
    delete el.dataset.searchMiss;
}

function renderGalleryStatusActions(actions) {
    const wrap = document.getElementById('gallery-status-actions');
    if (!wrap) return;
    if (!wrap.dataset.bound) {
        wrap.dataset.bound = 'true';
        wrap.addEventListener('click', onGalleryStatusAction);
    }
    for (const btn of wrap.querySelectorAll('[data-status-action]')) {
        btn.hidden = !actions.includes(btn.dataset.statusAction);
    }
    wrap.classList.toggle('hidden', actions.length === 0);
}

function onGalleryStatusAction(e) {
    const action = e.target.closest('[data-status-action]')?.dataset.statusAction;
    if (action === 'add') document.getElementById('add-btn')?.click();
    else if (action === 'import') document.getElementById('open-import-btn')?.click();
    else if (action === 'new-folder') window.FolderEmptyContextMenu?.newFolder();
    else if (action === 'retry') loadClips();
}

function hideGalleryStatus() {
    renderGalleryStatusActions([]);
    const el = document.getElementById('gallery-status');
    if (!el) return;
    el.classList.add('hidden');
    el.textContent = '';
    delete el.dataset.searchMiss;
}

// The plain search filter hid every loaded card: say so, and say how far it
// looked. The filter only sees loaded cards, so with more pages a miss does
// not mean the clip is not in the library. The element is shared with the
// empty and error states; this only ever replaces or clears its own message
// (data-search-miss), never theirs.
function renderSearchMiss(query) {
    const el = document.getElementById('gallery-status');
    if (!el) return;
    const own = el.dataset.searchMiss === 'true';
    const cards = Array.from(gallery.querySelectorAll(':scope > li'));
    // A deep search that is on but has not rendered yet will answer for the
    // whole library: until it does, the loaded cards say nothing.
    const deepPending = typeof isDeepSearchActive === 'function' && isDeepSearchActive();
    const miss = !!query && !galleryIsSearchResults() && !deepPending && cards.length > 0 &&
        cards.every(c => c.style.display === 'none');
    if (!miss) {
        if (own) hideGalleryStatus();
        return;
    }
    if (!own && !el.classList.contains('hidden')) return;
    let message = `No clips match "${query}".`;
    if (_galleryView.hasMore) {
        const loaded = cards.filter(c => c.dataset.id).length;
        const total = _galleryView.total;
        message = `No match for "${query}" in the ${loaded} of ${total} clips loaded. Load more to look further`;
        message += isFolderMode() ? '.' : ', or turn on a search option to search the whole library.';
    }
    // role=status: an unchanged message is not written again, or a screen
    // reader repeats it on every patch and reload.
    if (own && el.textContent === message) return;
    showGalleryStatus(message);
    el.dataset.searchMiss = 'true';
}

function renderLoadMore() {
    const wrap = document.getElementById('gallery-load-more');
    if (!wrap) return;
    const { hasMore, loaded, total } = _galleryView;
    wrap.classList.toggle('hidden', !hasMore);
    const btn = document.getElementById('gallery-load-more-btn');
    if (btn) {
        btn.disabled = false;
        btn.textContent = 'Load more';
        btn.setAttribute('aria-label', `Load more clips (${loaded} of ${total} shown)`);
    }
    armAutoLoadMore(wrap);
}

// --- Loading the next page as it comes into view ---
//
// Browsing a few hundred clips used to take a click per fifty. The next page
// is now fetched when the "Load more" row scrolls into range; the button
// stays, for the keyboard and for the cases below where nothing is fetched
// automatically:
//   - a plain search is filtering the loaded cards: hidden cards leave the row
//     in view, and the chain would walk the whole library page by page;
//   - the last automatic load failed: a failing backend must not be retried
//     (and toasted) in a loop. A click, or any reload, clears that.
// An IntersectionObserver only reports changes, so after each page settles the
// row is measured again: a short page can leave it in range.
const AUTO_LOAD_MARGIN_PX = 300;
let _autoLoadObserver = null;
let _autoLoadBlocked = false;
// Off only in tests of the button itself, which would otherwise race it.
let _autoLoadEnabled = true;
function setAutoLoadMore(enabled) { _autoLoadEnabled = !!enabled; }

function armAutoLoadMore(wrap) {
    if (_autoLoadObserver || typeof IntersectionObserver !== 'function') return;
    _autoLoadObserver = new IntersectionObserver((entries) => {
        if (entries.some(e => e.isIntersecting)) maybeAutoLoadMore();
    }, { rootMargin: `0px 0px ${AUTO_LOAD_MARGIN_PX}px 0px` });
    _autoLoadObserver.observe(wrap);
}

function maybeAutoLoadMore() {
    if (!_autoLoadEnabled || _autoLoadBlocked || !_galleryView.hasMore || !_galleryView.request) return;
    if (_clipLoadInFlight || _loadMoreInFlight) return;
    if (document.hidden) return;
    if (searchInput.value.trim() !== '' && !galleryIsSearchResults()) return;
    const wrap = document.getElementById('gallery-load-more');
    if (!wrap || wrap.classList.contains('hidden') || wrap.getClientRects().length === 0) return;
    if (wrap.getBoundingClientRect().top > window.innerHeight + AUTO_LOAD_MARGIN_PX) return;
    loadMoreClips({ auto: true });
}

// Where focus was in the gallery before a reload, so a reload of the same
// view (delete, archive, a background refresh) can put it back instead of
// dropping it to <body>, where the arrow keys stop working.
function captureGalleryFocus() {
    const active = document.activeElement;
    const inGallery = active && active !== gallery && gallery.contains(active);
    if (!inGallery) return null;
    const card = active.closest('#gallery > li');
    if (!card) return null;
    const items = Array.from(gallery.querySelectorAll(':scope > li'));
    return { id: card.dataset.id || null, folder: card.dataset.folder || null, index: items.indexOf(card) };
}

function restoreGalleryFocus(snapshot) {
    if (!snapshot) return;
    // Only reclaim focus nobody else has taken in the meantime.
    const active = document.activeElement;
    if (active && active !== document.body && active !== gallery && !gallery.contains(active)) return;
    const items = Array.from(gallery.querySelectorAll(':scope > li'))
        .filter(el => el.style.display !== 'none');
    if (items.length === 0) return;
    let target = null;
    if (snapshot.id) target = items.find(el => el.dataset.id === snapshot.id);
    if (!target && snapshot.folder) target = items.find(el => el.dataset.folder === snapshot.folder);
    if (!target) target = items[Math.min(Math.max(snapshot.index, 0), items.length - 1)];
    const rover = window.__galleryRover;
    if (rover) {
        const idx = rover.getItems().indexOf(target);
        if (idx >= 0) rover.setActiveIndex(idx);
    }
    target.focus({ preventScroll: true });
}

async function loadClips({ focusFirst = false } = {}) {
    _pendingFocusAfterLoad = focusFirst;
    const myGen = ++_clipLoadGen;
    _clipLoadInFlight = myGen;
    // Any in-flight standalone folder-card render is superseded by this one.
    if (typeof _folderRenderGen !== 'undefined') _folderRenderGen++;
    // Focus is read twice: here, and again just before the gallery is cleared
    // (see below). The later reading wins when it finds a card.
    const entryFocusSnapshot = captureGalleryFocus();
    try {
        // Clear gallery focus, but not if user is interacting with the tag filter dropdown
        const tagDropdown = document.getElementById('tag-filter-dropdown');
        if (typeof ShortcutManager !== 'undefined' &&
            !(tagDropdown && !tagDropdown.classList.contains('hidden') && tagDropdown.contains(document.activeElement))) {
            ShortcutManager.clearFocus();
        }
        // Build set of filter IDs + their ancestors so hidden parent tags
        // are revealed when filtering by a subtag.
        const revealedIds = new Set(activeTagFilters);
        for (const filterId of activeTagFilters) {
            const tag = allTags.find(t => t.id === filterId);
            if (tag) {
                let parentName = getParentTagName(tag.name);
                while (parentName) {
                    const parentTag = allTags.find(t => t.name === parentName);
                    if (parentTag) revealedIds.add(parentTag.id);
                    parentName = getParentTagName(parentName);
                }
            }
        }
        const effectiveHidden = getHiddenTags().filter(id => !revealedIds.has(id));

        // A deep search (contents and/or hidden clips) is answered by the
        // database: neither option can be resolved from the cards on screen.
        const deepSearch = typeof isDeepSearchActive === 'function' && isDeepSearchActive();
        const searchOptions = typeof getSearchOptions === 'function' ? getSearchOptions() : { inContent: false, includeHidden: false };

        const request = {
            mode: 'all',
            archived: !!isViewingArchive,
            tag_ids: [...activeTagFilters],
            hidden_tag_ids: effectiveHidden,
            folder_tag_id: 0,
            query: '',
            search_content: false,
            sort_field: currentSortField,
            sort_dir: currentSortDir,
        };
        if (deepSearch) {
            // "Show hidden clips" is expressed by asking for no hidden tags at all.
            request.mode = 'search';
            request.hidden_tag_ids = searchOptions.includeHidden ? [] : effectiveHidden;
            request.query = getSearchQuery();
            request.search_content = !!searchOptions.inContent;
        } else if (isFolderMode() && activeTagFilters.length > 0) {
            // Clips tagged directly with this folder's tag; those with a
            // descendant tag belong in subfolders. Hidden tags are not applied:
            // inside a folder, hiding only dims folder cards.
            request.mode = 'folder';
            request.folder_tag_id = activeTagFilters[activeTagFilters.length - 1];
            request.tag_ids = [];
            request.hidden_tag_ids = [];
        } else if (isFolderMode()) {
            // Root level folder mode: only untagged clips alongside folder cards
            request.mode = 'untagged';
            request.tag_ids = [];
        }

        // A reload of the view already on screen keeps as many clips as were
        // loaded (and the focused card); any other view starts at one page.
        const viewKey = JSON.stringify(request);
        const sameView = viewKey === _galleryView.key;
        const want = sameView ? Math.max(CLIP_PAGE_SIZE, _galleryView.loaded) : CLIP_PAGE_SIZE;
        const isStale = () => myGen !== _clipLoadGen;

        // The library version this listing reflects at least: read before the
        // listing, so a write landing in between makes the next refocus
        // reload rather than be missed (see refreshGalleryOnRefocus).
        const [libraryVersion, pluginWrites] = await Promise.all([readLibraryVersion(), readPluginLibraryWrites()]);
        if (isStale()) return;

        // Fetch the clips and the folder cards together, before touching the
        // gallery, so a reload never shows an empty frame.
        const [page, folderCards] = await Promise.all([
            fetchClipPages(request, want, myGen),
            isFolderMode() ? buildFolderCards(isStale) : Promise.resolve([]),
        ]);
        if (isStale() || folderCards === null) return;
        _galleryLibraryVersion = libraryVersion;
        _galleryPluginWrites = pluginWrites;

        // Where focus is now, just before the gallery is cleared: a delete
        // confirmed in a dialog starts the reload while focus is still on the
        // dialog's button, and only returns it to the card as the dialog
        // closes. When focus has left the gallery since (a card removed ahead
        // of the reload), the reading taken at the start still applies.
        const focusSnapshot = captureGalleryFocus() || entryFocusSnapshot;

        if (typeof clearPreparedDragState === 'function') {
            clearPreparedDragState();
        }
        if (typeof setGalleryShowsSearchResults === 'function') setGalleryShowsSearchResults(deepSearch);
        if (typeof setGalleryWaivedHiddenTags === 'function') {
            setGalleryWaivedHiddenTags(deepSearch && searchOptions.includeHidden ? effectiveHidden : []);
        }

        // Cards whose clip is unchanged are kept, not rebuilt: a rebuild
        // refetches and re-decodes every thumbnail and recaptures every
        // video frame. Everything else in the gallery goes, including a card
        // whose media failed to load, so a reload retries it.
        const reusable = new Map();
        for (const el of Array.from(gallery.children)) {
            if (el.dataset && el.dataset.id && el._clip) reusable.set(Number(el.dataset.id), el);
        }
        const keep = new Set();
        for (const clip of page.clips) {
            const old = reusable.get(Number(clip.id));
            if (old && !old._mediaFailed && old._renderSig === clipCardSignature(clip)) keep.add(old);
        }
        for (const el of Array.from(gallery.children)) {
            if (keep.has(el)) continue;
            el.remove();
            if (typeof forgetCardMedia === 'function') forgetCardMedia(el);
        }
        renderedClipsById.clear();
        hideGalleryStatus();
        _galleryView = { key: viewKey, request, loaded: 0, total: page.total, hasMore: page.hasMore };

        // Put every card in listing order, folder cards first. A node already
        // in place is not touched: moving one drops its focus.
        const ordered = [...folderCards];
        for (const clip of page.clips) {
            if (isStale()) return;
            const old = reusable.get(Number(clip.id));
            let card;
            if (old && keep.has(old)) {
                card = reuseClipCard(old, clip);
            } else {
                card = await createClipCard(clip);
                if (isStale()) {
                    card?.remove();
                    return;
                }
            }
            ordered.push(card);
        }
        ordered.forEach((card, i) => {
            if (gallery.children[i] !== card) gallery.insertBefore(card, gallery.children[i] || null);
        });
        while (gallery.children.length > ordered.length) gallery.lastElementChild.remove();
        if (isFolderMode() && typeof initFolderDrag === 'function') initFolderDrag();
        _galleryView.loaded = page.clips.length;

        // The selection survives a reload; only clips no longer listed drop out.
        const rendered = new Set(page.clips.map(c => Number(c.id)));
        for (const id of Array.from(selectedIds)) {
            if (!rendered.has(id)) selectedIds.delete(id);
        }
        const checkboxes = Array.from(gallery.querySelectorAll('.clip-checkbox'));
        selectAllCheckbox.checked = selectedIds.size > 0 && checkboxes.length > 0 && checkboxes.every(cb => cb.checked);
        updateBulkToolbar();

        if (page.clips.length === 0 && folderCards.length === 0) {
            showGalleryEmptyState(deepSearch);
        }
        if (typeof applySearchFilter === 'function') applySearchFilter();
        renderGalleryCount();
        renderLoadMore();
        // A fresh listing may try the next page again, and may already have
        // the Load more row in range (a short page in a tall window).
        _autoLoadBlocked = false;
        requestAnimationFrame(maybeAutoLoadMore);
        // Nothing is being withheld when the search was told to include hidden clips.
        updateHiddenClipsNote(deepSearch && searchOptions.includeHidden ? [] : effectiveHidden);
        window.LightboxController?.setClips(getVisibleMediaClips());

        // Re-index roving tabindex after gallery re-render
        if (window.__galleryRover) window.__galleryRover.update();

        // Focus first gallery item after folder navigation or search
        if (_pendingFocusAfterLoad) {
            _pendingFocusAfterLoad = false;
            const firstItem = gallery.querySelector(':scope > li');
            if (firstItem) {
                if (window.__galleryRover) window.__galleryRover.setActiveIndex(0);
                firstItem.focus();
            } else {
                // No items — focus the last breadcrumb remove button
                const pills = document.querySelectorAll('#active-tags-container button[aria-label^="Remove"]');
                if (pills.length > 0) {
                    pills[pills.length - 1].focus();
                }
            }
        } else if (sameView) {
            restoreGalleryFocus(focusSnapshot);
        }
    } catch (error) {
        // Same rule as the success path: a run that has been superseded must not
        // touch the gallery. Without this a slow search that fails late replaces
        // the results of the newer search that already rendered. A superseded
        // run's query is cancelled by the newer load (App.ListClipsPage), so
        // failing here is its normal ending, not worth logging.
        if (myGen === _clipLoadGen) {
            console.error('Error loading clips:', error);
            gallery.innerHTML = '';
            clearRenderedClips();
            _galleryView = { key: null, request: null, loaded: 0, total: 0, hasMore: false };
            // Nothing is on screen, so nothing may stay selected: bulk actions
            // would otherwise act on clips the user can no longer see.
            selectedIds.clear();
            selectAllCheckbox.checked = false;
            updateBulkToolbar();
            renderLoadMore();
            updateClipCount(0);
            // With the reason, and a way to try again that does not depend on
            // knowing that changing a filter would.
            const reason = errText(error);
            showGalleryStatus(`Error loading clips: ${reason.length > 200 ? reason.slice(0, 199) + '…' : reason}`, 'error', ['retry']);
            clearHiddenClipsNote();
            // The gallery is empty now; a viewer left open would go on
            // showing (and acting on) a clip that may no longer exist.
            window.LightboxController?.setClips([]);
        }
    } finally {
        // Render-completion signal. Several callers (folder-mode toggle, folder
        // navigation) fire loadClips() without awaiting it from a sync click
        // handler, so there is otherwise no way to tell that the gallery has
        // finished re-rendering. Tests wait for this to advance. A superseded
        // run never touched the gallery, so it must not claim a render.
        if (myGen === _clipLoadGen) {
            window.__galleryRenderSeq = (window.__galleryRenderSeq || 0) + 1;
        }
        if (_clipLoadInFlight === myGen) _clipLoadInFlight = 0;
    }
}

// Append the next page of the listing on screen.
async function loadMoreClips({ auto = false } = {}) {
    const view = _galleryView;
    if (!view.hasMore || !view.request) return;
    // One page at a time: a click landing on a load already under way (the
    // automatic one, most likely) would fetch the same offset twice.
    if (_loadMoreInFlight) return;
    if (!auto) _autoLoadBlocked = false;
    let failed = false;
    const myGen = _clipLoadGen;
    const btn = document.getElementById('gallery-load-more-btn');
    const buttonHadFocus = !!btn && document.activeElement === btn;
    if (btn) {
        btn.disabled = true;
        btn.textContent = 'Loading…';
    }
    const firstNewIndex = gallery.querySelectorAll(':scope > li').length;
    let reloaded = false;
    _loadMoreInFlight++;
    try {
        const page = await window.go.main.App.ListClipsPage({
            ...view.request,
            ...clipLoadTag(myGen),
            offset: view.loaded,
            limit: CLIP_PAGE_SIZE,
        });
        // A reload or navigation since the click owns the gallery now.
        if (myGen !== _clipLoadGen || view !== _galleryView) return;

        // The listing changed size behind the gallery (the expiry reaper, a
        // REST client, a plugin): offsets no longer line up with what is on
        // screen, so appending this page positionally would skip clips or
        // keep deleted ones. Reload the same view one page further instead.
        if (page && page.total !== view.total) {
            reloaded = true;
            view.loaded += CLIP_PAGE_SIZE;
            await loadClips();
        } else {
            for (const clip of (page && page.clips) || []) {
                // Clips added since the first page shift offsets; never show one twice.
                if (gallery.querySelector(`:scope > li[data-id="${Number(clip.id)}"]`)) continue;
                await createClipCard(clip);
                if (myGen !== _clipLoadGen) return;
            }
            // A page that brought nothing while more is promised (a run of
            // unreadable rows) must not be asked for again and again.
            if (((page && page.clips) || []).length === 0) _autoLoadBlocked = true;
            view.loaded += ((page && page.clips) || []).length;
            view.total = page ? page.total : view.total;
            view.hasMore = !!(page && page.has_more);
            if (typeof applySearchFilter === 'function') applySearchFilter();
            renderGalleryCount();
            window.LightboxController?.setClips(getVisibleMediaClips());
            if (window.__galleryRover) window.__galleryRover.update();
            // New cards arrive unselected, so "select all" no longer holds.
            const checkboxes = Array.from(gallery.querySelectorAll('.clip-checkbox'));
            selectAllCheckbox.checked = selectedIds.size > 0 && checkboxes.length > 0 && checkboxes.every(cb => cb.checked);
            updateBulkToolbar();
        }
    } catch (error) {
        // A newer load superseded this one (and may have cancelled its query
        // on purpose): the gallery belongs to that load now.
        if (myGen !== _clipLoadGen) return;
        console.error('Error loading more clips:', error);
        failed = true;
        _autoLoadBlocked = true;
        showToast('Failed to load more clips: ' + errText(error), 'error');
    } finally {
        _loadMoreInFlight--;
        const current = _galleryView;
        if (view === current || reloaded) {
            renderLoadMore();
            // Disabling the button during the fetch dropped its focus to <body>.
            // With more pages left, give it back so Enter keeps loading; the last
            // page hides the button, so hand focus to the first card it brought in.
            const active = document.activeElement;
            if (buttonHadFocus && (active === btn || active === document.body || !active)) {
                const nextBtn = document.getElementById('gallery-load-more-btn');
                // Without scrolling: the button is now below the new cards,
                // and bringing it back into view would put it in range of the
                // automatic load, which would then run through every page.
                if (current.hasMore && nextBtn) nextBtn.focus({ preventScroll: true });
                else focusGalleryItem(firstNewIndex);
            }
        }
        // Still in range once the new cards are laid out? Then go on. Also for
        // a view opened while this (now superseded) load was running: its own
        // check found a load in flight and stood down.
        if (!failed && _loadMoreInFlight === 0) requestAnimationFrame(maybeAutoLoadMore);
    }
}

// The message for an empty listing, and the ways in it offers. A filter that
// matched nothing has no action: the filter is the thing to change. An empty
// library or an empty folder gets the entry points a new user cannot guess
// (the Add button is in the bottom bar, Import in the drawer, New Folder was
// a right-click on a gallery that has no height when empty).
function showGalleryEmptyState(deepSearch) {
    if (deepSearch) return showGalleryStatus('No clips match your search.');
    const inFolderMode = isFolderMode();
    if (inFolderMode && activeTagFilters.length > 0) {
        // A folder is held as a tag filter, but it is a place, not a miss.
        if (isViewingArchive) return showGalleryStatus('No archived clips in this folder.');
        return showGalleryStatus('This folder is empty. Paste or drop something to add it here.', 'empty', ['add', 'new-folder']);
    }
    if (activeTagFilters.length > 0) return showGalleryStatus('No clips match the selected tags.');
    if (isViewingArchive) return showGalleryStatus('No archived clips.');
    showGalleryStatus('No active clips. Paste or drop something!', 'empty',
        inFolderMode ? ['add', 'import', 'new-folder'] : ['add', 'import']);
}

// --- In-place gallery patches ---
//
// A change to one clip (delete, archive, rename, expiry, a tag on its card)
// is patched into the gallery instead of reloading it, when the outcome is
// certain. Each patch returns false when it is not, and the caller reloads.
// Not patched: deep search (the database decides what matches), a load still
// in flight, and a clip with duplicates (the other copies' "N copies" badges
// change with it).

function galleryPatchable() {
    if (_clipLoadInFlight || _loadMoreInFlight) return false;
    const request = _galleryView.request;
    if (!request || request.mode === 'search') return false;
    if (typeof galleryIsSearchResults === 'function' && galleryIsSearchResults()) return false;
    return true;
}

function galleryClipCard(id) {
    const card = gallery.querySelector(`:scope > li[data-id="${Number(id)}"]`);
    return card && card._clip ? card : null;
}

// Everything that summarises the gallery, after a card changed or left.
function afterGalleryPatch() {
    const checkboxes = Array.from(gallery.querySelectorAll('.clip-checkbox'));
    selectAllCheckbox.checked = selectedIds.size > 0 && checkboxes.length > 0 && checkboxes.every(cb => cb.checked);
    updateBulkToolbar();
    if (!gallery.querySelector(':scope > li')) showGalleryEmptyState(false);
    // Re-applies the plain search filter (a rename can change whether a card
    // matches), recounts, and hands the lightbox the new media list.
    if (typeof applySearchFilter === 'function') applySearchFilter();
    renderGalleryCount();
    renderLoadMore();
    window.LightboxController?.setClips(getVisibleMediaClips());
    if (window.__galleryRover) window.__galleryRover.update();
    // Same completion signal a reload gives.
    window.__galleryRenderSeq = (window.__galleryRenderSeq || 0) + 1;
}

// Take one clip's card out of the gallery (deleted, or archived/restored out
// of the view). The listing shrank by one, so the loaded/total counts both
// drop and "Load more" keeps its offset. A card that had focus hands it to
// the card now at its position.
function removeClipCardInPlace(id) {
    if (!galleryPatchable()) return false;
    const card = galleryClipCard(id);
    if (!card) return false;
    if ((Number(card._clip.duplicate_count) || 0) > 0) return false;
    const remaining = Array.from(gallery.querySelectorAll(':scope > li')).filter(el => el.style.display !== 'none');
    const index = remaining.indexOf(card);
    const active = document.activeElement;
    const hadFocus = !!active && card.contains(active);

    card.remove();
    forgetCardMedia(card);
    renderedClipsById.delete(Number(id));
    selectedIds.delete(Number(id));
    _galleryView.loaded = Math.max(0, _galleryView.loaded - 1);
    _galleryView.total = Math.max(0, _galleryView.total - 1);

    // The last loaded card went while more pages remain: show the next one.
    if (!gallery.querySelector(':scope > li[data-id]') && _galleryView.hasMore) {
        loadClips();
        return true;
    }
    afterGalleryPatch();
    if (hadFocus && index >= 0) focusGalleryItem(index);
    return true;
}

// The library change counter (GetLibraryVersion) as read just before the
// gallery's current listing; null when it could not be read. Every write to
// clips, their tags or tags moves the counter, whoever makes it — including
// the REST API, the mp CLI and plugins, which tell this window nothing.
let _galleryLibraryVersion = null;

// The plugin write counter (GetPluginLibraryWrites) as read just before the
// gallery's current listing; null when it could not be read. It moves when a
// plugin event handler changed the library. Handlers run inside the App call
// that emitted the event, so a clip:archived handler that archives another
// clip, or a tag:added_to_clip handler that retags several, has finished by the
// time ToggleArchive / AddTagToClip returns — and an in-place patch, which
// only knows about the clip it was asked about, would leave those other cards
// stale. pluginChangedLibrarySinceLoad() is checked before every patch.
let _galleryPluginWrites = null;

async function readPluginLibraryWrites() {
    try {
        const n = await window.go.main.App.GetPluginLibraryWrites();
        return typeof n === 'number' ? n : null;
    } catch (err) {
        return null; // unknown (e.g. a tag-scoped server session): reload
    }
}

// True when a plugin handler may have changed the library since the listing
// on screen was read, or when that cannot be told: the caller reloads rather
// than patches. Unknown counts as changed (fail closed).
async function pluginChangedLibrarySinceLoad() {
    if (_galleryPluginWrites == null) return true;
    const n = await readPluginLibraryWrites();
    return n == null || n !== _galleryPluginWrites;
}

async function readLibraryVersion() {
    try {
        const v = await window.go.main.App.GetLibraryVersion();
        return typeof v === 'number' ? v : null;
    } catch (err) {
        // Unknown (e.g. a tag-scoped server session): refocus will reload.
        return null;
    }
}

// Bring the gallery up to date as the window becomes visible again (see the
// visibilitychange listener in app.js). If the library changed since the
// listing was read, reload it; otherwise only drop the cards whose expiry has
// passed, which is all that can change in it without a write. Anything the
// patch cannot express (a card that is not patchable, a duplicate group)
// falls back to a reload. Resolves to 'reload', 'patched' or 'none', for tests.
//
// Expiry also changes what the gallery summarises beyond its cards: a clip on
// a page not loaded yet, inside a subfolder (folder card counts), or behind a
// hidden tag (the hidden-clips note) leaves the listing the moment it expires,
// yet the counter only moves when the expiry reaper deletes it, up to one
// cleanup interval (a minute) later. A refocus that finds the counter
// unchanged therefore checks it once more after that interval: whatever had
// expired by the refocus has been reaped by then, so a moved counter reloads.
const REFOCUS_EXPIRY_RECHECK_MS = 65 * 1000;
let _refocusRecheckTimer = null;

function scheduleRefocusExpiryRecheck() {
    if (_refocusRecheckTimer) clearTimeout(_refocusRecheckTimer);
    const delay = typeof window.__refocusRecheckMs === 'number' ? window.__refocusRecheckMs : REFOCUS_EXPIRY_RECHECK_MS;
    _refocusRecheckTimer = setTimeout(async () => {
        _refocusRecheckTimer = null;
        // Hidden again: the next refocus does this check itself.
        if (document.hidden || _clipLoadInFlight || _galleryLibraryVersion == null) return;
        const gen = _clipLoadGen;
        const version = await readLibraryVersion();
        if (gen !== _clipLoadGen || _clipLoadInFlight) return;
        if (version != null && version !== _galleryLibraryVersion) loadClips();
    }, delay);
}

async function refreshGalleryOnRefocus() {
    const outcome = await refocusGallery();
    if (outcome !== 'reload') scheduleRefocusExpiryRecheck();
    return outcome;
}

async function refocusGallery() {
    if (_clipLoadInFlight) return 'none'; // a load already under way is fresh
    if (!_galleryView.request || _galleryLibraryVersion == null) {
        loadClips();
        return 'reload';
    }
    const gen = _clipLoadGen;
    const version = await readLibraryVersion();
    // A load started meanwhile reads the library itself.
    if (gen !== _clipLoadGen || _clipLoadInFlight) return 'none';
    if (version == null || version !== _galleryLibraryVersion) {
        loadClips();
        return 'reload';
    }
    const now = Date.now();
    const expired = Array.from(gallery.querySelectorAll(':scope > li[data-id][data-expires-at]'))
        .filter(card => {
            const at = Date.parse(card.dataset.expiresAt);
            return Number.isFinite(at) && at <= now;
        })
        .map(card => Number(card.dataset.id));
    for (const id of expired) {
        // Removing the last loaded card starts a reload of the next page.
        if (_clipLoadInFlight) return 'reload';
        if (!removeClipCardInPlace(id)) {
            loadClips();
            return 'reload';
        }
    }
    // The cards that survive still count down: their badges were rendered
    // when the listing was, so a window hidden for five minutes would come
    // back still reading 'Temp · 10m'. A reload re-renders them itself.
    refreshExpiryBadges();
    return expired.length === 0 ? 'none' : 'patched';
}

// Re-render the remaining-time badge of every loaded card that carries one.
function refreshExpiryBadges() {
    for (const card of gallery.querySelectorAll(':scope > li[data-id][data-expires-at]')) {
        if (card._clip) renderCardExpiry(card, card._clip);
    }
    // The same goes for every card's age ("3h").
    for (const card of gallery.querySelectorAll(':scope > li[data-id]')) {
        if (card._clip) renderCardMeta(card, card._clip);
    }
}
window.refreshGalleryOnRefocus = refreshGalleryOnRefocus;

// Would a clip carrying these tags still be listed in the view on screen?
// Mirrors the listing: folder = exact tag, untagged = no tags, otherwise every
// filter matched by the tag or a descendant and no hidden tag (or descendant)
// carried. Unsure means no: the caller reloads.
function clipTagsFitView(tags) {
    const request = _galleryView.request;
    if (!request) return false;
    const names = tags.map(t => t.name);
    if (request.mode === 'folder') return tags.some(t => Number(t.id) === Number(request.folder_tag_id));
    if (request.mode === 'untagged') return tags.length === 0;
    if (request.mode !== 'all') return false;
    const under = (name, root) => name === root || name.startsWith(root + '/');
    for (const filterId of request.tag_ids) {
        const filter = allTags.find(t => t.id === filterId);
        if (!filter || !names.some(n => under(n, filter.name))) return false;
    }
    for (const hiddenId of request.hidden_tag_ids) {
        const hidden = allTags.find(t => t.id === hiddenId);
        if (!hidden || names.some(n => under(n, hidden.name))) return false;
    }
    return true;
}

// Re-read one clip after a change made from its card (rename, expiry, a tag)
// and patch the card from the stored row: the backend stamps expiry on its
// own clock, RenameClip can change the content type, and a plugin handler can
// retag or rename the clip inside the call. False (the caller reloads) when
// the row no longer fits the card or the view: a new type or revision, an
// archive flip, a rename while sorted by name, or tags that move it out.
//
// Responses are applied newest-first only. Every caller has finished its
// write before asking, so a later patch of the same clip, or a reload started
// after this one was asked, reads a state at least as new: when either has
// happened this response is stale and is dropped (true: nothing for the
// caller to reload). Without that, cancelling an expiry while the "set"
// preview is still in flight let the older row put the badge back, and a
// response arriving after a reload repainted the card with older data.
const _clipPatchLatest = new Map(); // clip id -> sequence of its newest patch
let _clipPatchSeq = 0;

async function refreshClipInPlace(id) {
    id = Number(id);
    const startCard = galleryClipCard(id);
    if (!galleryPatchable() || !startCard) return false;
    const gen = _clipLoadGen;
    const seq = ++_clipPatchSeq;
    _clipPatchLatest.set(id, seq);
    // Superseded by a newer patch of this clip, or by a reload begun since.
    const superseded = () => _clipPatchLatest.get(id) !== seq || gen !== _clipLoadGen;
    const finish = (result) => {
        if (_clipPatchLatest.get(id) === seq) _clipPatchLatest.delete(id);
        return result;
    };
    let row;
    let pluginChanged;
    try {
        [row, pluginChanged] = await Promise.all([
            window.go.main.App.GetClipPreview(id),
            pluginChangedLibrarySinceLoad(),
        ]);
    } catch (error) {
        return finish(superseded());
    }
    if (superseded()) return finish(true);
    // A plugin handler changed the library inside the caller's write (or
    // since the listing): other cards may be stale too.
    if (pluginChanged) return finish(false);
    const card = galleryClipCard(id);
    // The card can only be swapped for another by a reload, which moves the
    // generation (checked above); a missing card means it left the view.
    if (!row || !card || card !== startCard || !galleryPatchable()) return finish(false);
    const clip = card._clip;
    const tags = Array.isArray(row.tags) ? row.tags : [];
    if (row.content_type !== clip.content_type) return finish(false);
    if ((row.content_hash || '') !== (clip.content_hash || '')) return finish(false);
    if (!!row.is_archived !== !!clip.is_archived) return finish(false);
    if (row.filename !== clip.filename && currentSortField === 'name') return finish(false);
    if (!clipTagsFitView(tags)) return finish(false);

    const renamed = row.filename !== clip.filename;
    clip.filename = row.filename;
    clip.tags = tags;
    // (A row from an older server may not report an expiry at all.)
    if ('expires_at' in row) clip.expires_at = row.expires_at;
    renderCardFilename(card, clip);
    renderCardExpiry(card, clip);
    renderCardMeta(card, clip);
    renderCardTags(card, tags);
    card._renderSig = clipCardSignature(clip);
    // A prepared drag-out item carries the filename it was prepared under
    // (the DownloadURL payload names the file). The reload this patch
    // replaces cleared it; drop this clip's copy so the next drag prepares
    // under the new name.
    if (renamed && typeof invalidatePreparedDragItem === 'function') {
        invalidatePreparedDragItem(id);
    }
    afterGalleryPatch();
    return finish(true);
}

function focusGalleryItem(index) {
    const items = Array.from(gallery.querySelectorAll(':scope > li')).filter(el => el.style.display !== 'none');
    if (items.length === 0) return;
    const target = items[Math.min(Math.max(index, 0), items.length - 1)];
    const rover = window.__galleryRover;
    if (rover) {
        const idx = rover.getItems().indexOf(target);
        if (idx >= 0) rover.setActiveIndex(idx);
    }
    target.focus();
}

// After an upload's reload: when a tag filter or the search box is narrowing
// the gallery and none of the new clips made it into the view, the summary
// toast says so and offers to clear what is hiding them. Judged from the cards
// actually rendered, so a clip a plugin tagged into the filter is not reported
// as missing. Folder mode files uploads into the folder, so it never applies.
function galleryLoadFailed() {
    const el = document.getElementById('gallery-status');
    return !!el && !el.classList.contains('hidden') && el.classList.contains('text-red-500');
}

function offerToShowUploaded(uploaded, summary, type = 'info') {
    if (!uploaded || uploaded.length === 0) return;
    const filtered = !isFolderMode() && activeTagFilters.length > 0;
    const searching = searchInput.value.trim() !== '';
    if (!filtered && !searching) return;
    // With more pages unloaded the clip may simply be further down: clearing
    // the search would not bring it on screen, so make no claim.
    if (_galleryView.hasMore) return;
    const names = new Set(uploaded.map(f => (f.name || '').toLowerCase()));
    const shown = Array.from(gallery.querySelectorAll(':scope > li[data-id]'))
        .some(card => card.style.display !== 'none' && names.has(card.dataset.filename));
    if (shown) return;
    showToast(`${summary} Not shown in the current view.`, type, {
        label: 'Show',
        onClick: () => {
            clearSearchQuery();
            if (!isFolderMode() && activeTagFilters.length > 0) clearAllTagFilters();
        },
    });
}

// How many files of an UploadFiles batch were refused, when the error is the
// backend's partial-failure report ("2 of 5 files could not be stored: …");
// null for any other error, which means the whole call failed.
function partialStoreFailure(error) {
    const match = /^(\d+) of (\d+) files could not be stored: /.exec(errText(error));
    return match ? Number(match[1]) : null;
}

// Lead to a clip that is already stored: its card when it is on screen,
// otherwise the clip opened as a link to it would open it (viewer or editor).
function showExistingClip(clipID) {
    const card = gallery.querySelector(`:scope > li[data-id="${Number(clipID)}"]`);
    if (card && card.style.display !== 'none' && card.getClientRects().length > 0) {
        const rover = window.__galleryRover;
        if (rover) {
            const index = rover.getItems().indexOf(card);
            if (index >= 0) rover.setActiveIndex(index);
        }
        card.scrollIntoView({ block: 'center' });
        card.focus({ preventScroll: true });
        return;
    }
    if (typeof openClipFromLink === 'function') openClipFromLink(Number(clipID));
}

// `unreadable` names files of the same batch that could not be read: they are
// reported in this upload's summary (a toast of their own would be replaced
// by it).
//
// Resolves to what happened, for callers that go on with the clip (a capture
// to edit): { created, already, overwritten, cancelled, error }. `created`
// holds the new clips' ids when every file was stored (a partial failure
// carries none: the binding drops them with the error), `already` the
// {clipID, name} of files skipped as identical to a clip in the library,
// `overwritten` the ids replaced in place.
async function upload(files, { unreadable = [] } = {}) {
    const outcome = { created: [], already: [], overwritten: [], cancelled: false, error: '' };
    try {
        const minutes = typeof getUploadExpirationMinutes === 'function' ? getUploadExpirationMinutes() : 0;
        let autoTagID = 0;
        if (isFolderMode() && activeTagFilters.length > 0) {
            autoTagID = activeTagFilters[activeTagFilters.length - 1];
        }

        const result = await checkAndResolveConflicts(files, autoTagID);
        if (!result) { // user cancelled
            if (typeof unreadableNote === 'function' && unreadable.length > 0) showToast(unreadableNote(unreadable), 'error');
            outcome.cancelled = true;
            return outcome;
        }
        outcome.already = result.already || [];

        // Overwrite existing clips
        for (const { clipID, fileData } of result.toOverwrite) {
            await window.go.main.App.UpdateClipData(clipID, fileData.content_type, fileData.data, fileData.name);
            invalidateClipMedia(clipID);
            outcome.overwritten.push(clipID);
        }

        // Upload new files
        const duplicatesBefore = window.__duplicateUploadEvents || 0;
        let storeFailed = 0;
        let storeError = '';
        if (result.toUpload.length > 0) {
            // Only now is something certain to be added.
            if (typeof leaveArchiveForUpload === 'function') leaveArchiveForUpload();
            if (typeof setUploadStatus === 'function') {
                setUploadStatus(result.toUpload.length === 1 ? 'Uploading…' : `Uploading ${result.toUpload.length} files…`);
            }
            try {
                const ids = await window.go.main.App.UploadFiles(result.toUpload, minutes, autoTagID);
                if (Array.isArray(ids)) outcome.created = ids.map(Number);
            } catch (error) {
                // "N of M files could not be stored: …": the backend stored
                // the rest. Anything else is a failure of the whole call.
                const refused = partialStoreFailure(error);
                if (refused === null) throw error;
                storeFailed = refused;
                storeError = errText(error);
                outcome.error = storeError;
            }
        }
        // Content that already exists elsewhere in the library raises a
        // clip:duplicate toast; this summary would immediately replace it.
        const duplicates = (window.__duplicateUploadEvents || 0) - duplicatesBefore;

        let summary = '';
        const totalProcessed = result.toUpload.length + result.toOverwrite.length;
        // What went wrong, in one text: files the backend could not store and
        // files that could not be read. Either makes the summary an error.
        const unreadableText = [
            storeError ? storeError + '.' : '',
            typeof unreadableNote === 'function' ? unreadableNote(unreadable) : '',
        ].filter(Boolean).join(' ');
        if (totalProcessed > 0 || result.skippedCount > 0 || unreadableText) {
            const parts = [];
            const stored = result.toUpload.length - storeFailed;
            if (stored > 0) {
                parts.push(`${stored} uploaded` + (duplicates > 0
                    ? ` (${duplicates} duplicate${duplicates === 1 ? '' : 's'} of existing clips)`
                    : '') + (minutes > 0 && typeof uploadExpiryNote === 'function' ? uploadExpiryNote() : ''));
            }
            if (result.toOverwrite.length > 0) parts.push(`${result.toOverwrite.length} overwritten`);
            const already = result.already || [];
            if (result.skippedCount > 0) {
                parts.push(already.length === result.skippedCount
                    ? `${result.skippedCount} skipped (already in your library)`
                    : `${result.skippedCount} skipped`);
            }
            summary = parts.join(', ') + '.';
            // Still on the archive (something is open over it): the new clip
            // is not in the list behind, so say where it went.
            if (isViewingArchive && stored > 0) summary += ' Added to the active clips.';
            if (unreadableText) summary = parts.length > 0 ? `${summary} ${unreadableText}` : unreadableText;
            // Nothing new at all, because it is all here already: say that
            // (a bare "1 skipped." gave no reason) and lead to the clip, which
            // may be behind a filter or on a page not loaded.
            if (totalProcessed === 0 && !unreadableText && already.length > 0 && already.length === result.skippedCount) {
                const first = already[0];
                const text = already.length === 1
                    ? `Already in your library: ${first.name} (skipped).`
                    : `${already.length} files are already in your library (skipped).`;
                showToast(text, 'info', {
                    label: already.length === 1 ? 'Show' : 'Show first',
                    onClick: () => showExistingClip(first.clipID),
                });
            } else {
                showToast(summary, unreadableText ? 'error' : 'info');
            }
        }

        if (!isViewingArchive) {
            // Not awaited: a queued paste behind this one must not wait for a
            // listing. The offer is made only if this very load rendered: a
            // superseded or failed one says nothing about where the clip is.
            const reload = loadClips();
            const gen = _clipLoadGen;
            reload.then(() => {
                // Not when some were refused: which names failed is not known
                // here, and "not shown" would be offered for clips that do not exist.
                if (gen === _clipLoadGen && !galleryLoadFailed() && storeFailed === 0) offerToShowUploaded(result.toUpload, summary, unreadableText ? 'error' : 'info');
            }).catch(console.error);
        }
        return outcome;
    } catch (error) {
        console.error('Error uploading:', error);
        showToast('Upload failed: ' + errText(error), 'error');
        outcome.error = errText(error);
        return outcome;
    } finally {
        if (typeof clearUploadStatus === 'function') clearUploadStatus();
    }
}

// `knownName` is for a caller that holds the clip but whose card may not be
// rendered (the lightbox on a clip opened from a link).
async function deleteClip(id, knownName) {
    // Name the clip: the dialog is reached from a key press too, where it is
    // easy to be on a different card than intended. The message is HTML.
    const name = galleryClipCard(id)?._clip?.filename || knownName;
    const what = name ? `<strong class="break-all">${escapeHTML(name)}</strong>` : 'this clip';
    showConfirmDialog('Delete Clip', `Delete ${what} permanently?`, async () => {
        try {
            await window.go.main.App.DeleteClip(id);
            // The clip is gone: free its cached video frame now, not at eviction.
            videoFrameCacheDelete(Number(id));
            showToast('Clip deleted.');
            // After the dialog has closed and handed focus back to the
            // card, so removing the card can pass focus to its neighbour.
            // A clip:deleted handler can have changed other clips: reload.
            setTimeout(async () => {
                const gen = _clipLoadGen;
                const pluginChanged = await pluginChangedLibrarySinceLoad();
                if (gen !== _clipLoadGen) return; // a reload begun since reads the library itself
                if (pluginChanged || !removeClipCardInPlace(id)) loadClips();
            }, 0);
        } catch (error) {
            console.error('Error deleting clip:', error);
            toastError('Failed to delete clip', error);
        }
    });
}

function renameClip(id) {
    const card = gallery.querySelector(`li[data-id="${id}"]`);
    const currentName = card?.querySelector('.p-2\\.5 p')?.getAttribute('title') || '';
    showPromptDialog('Rename Clip', currentName, async (newName) => {
        if (!newName || !newName.trim()) return;
        try {
            await window.go.main.App.RenameClip(id, newName.trim());
            showToast('Clip renamed.');
            if (!(await refreshClipInPlace(id))) loadClips();
        } catch (error) {
            console.error('Error renaming clip:', error);
            toastError('Failed to rename clip', error);
        }
    });
}

// The Undo on an archive/restore toast. It names the direction (the Bulk
// calls) rather than toggling again: by the time it is clicked a plugin, the
// CLI or another window may have moved the clip back already, and a second
// toggle would then redo what the user is undoing. Like every bulk
// archive, it emits no clip:archived / clip:unarchived plugin event. It
// reloads rather than patches: the card is gone from this view.
function archiveUndoAction(ids, wasRestore) {
    return {
        label: 'Undo',
        onClick: async () => {
            try {
                if (wasRestore) await window.go.main.App.BulkArchive(ids);
                else await window.go.main.App.BulkUnarchive(ids);
            } catch (error) {
                console.error('Error undoing archive change:', error);
                showToast('Could not undo: ' + errText(error), 'error');
            }
            loadClips();
        },
    };
}

// The card is removed only when the clip certainly left the view it was
// toggled from. ToggleArchive flips the stored flag, but a clip:archived /
// clip:unarchived plugin handler runs inside the call and can flip it straight
// back, so the stored state is re-read rather than assumed. And the view can
// change while the call is in flight (the archive toggle, a filter): the card
// with this id on screen then belongs to another listing, one whose load may
// have read the library before the write landed. Either way, reload.
async function toggleArchiveClip(id) {
    id = Number(id);
    const fromArchive = isViewingArchive;
    const gen = _clipLoadGen;
    try {
        await window.go.main.App.ToggleArchive(id);
    } catch (error) {
        console.error('Error toggling archive:', error);
        toastError('Failed to change archive status', error);
        return;
    }
    const done = fromArchive ? 'Clip restored.' : 'Clip archived.';
    // A load begun while the toggle was in flight may predate the write.
    if (gen !== _clipLoadGen || isViewingArchive !== fromArchive) {
        showToast(done);
        loadClips();
        return;
    }
    let row = null;
    let pluginChanged = true;
    try {
        [row, pluginChanged] = await Promise.all([
            window.go.main.App.GetClipPreview(id),
            pluginChangedLibrarySinceLoad(),
        ]);
    } catch (error) {
        row = null; // gone or unreadable: unsure, so reload below
    }
    // Undo is offered only when the stored row shows the flag really flipped:
    // a clip:archived handler may have put it straight back.
    const flipped = !!row && !!row.is_archived !== fromArchive;
    showToast(done, 'info', flipped ? archiveUndoAction([id], fromArchive) : null);
    // A load begun after the toggle returned reads the stored state itself.
    if (gen !== _clipLoadGen) return;
    // A clip:archived handler that changed other clips (archived another,
    // retagged one) did so inside ToggleArchive: only a reload shows it.
    if (!row || pluginChanged || !!row.is_archived === fromArchive || isViewingArchive !== fromArchive) {
        loadClips();
        return;
    }
    if (!removeClipCardInPlace(id)) loadClips();
}

async function saveTempFile(id) {
    try {
        const path = await window.go.main.App.CreateTempFile(id);
        if (path) {
            copyToClipboard(path);
        } else {
            throw new Error('Invalid response');
        }
    } catch (error) {
        console.error('Error saving temp file:', error);
        toastError('Failed to save temp file', error);
    }
}

async function copyFileToClipboard(id) {
    try {
        await window.go.main.ClipboardService.CopyFileToClipboard(id);
        showToast('File copied to clipboard.');
    } catch (error) {
        console.error('Error copying file to clipboard:', error);
        toastError('Failed to copy file', error);
    }
}

// Copies the clip's mahpastes:// link (mahpastes://clip/<id>). Opening the link
// brings this window forward and shows the clip.
async function copyClipLink(id) {
    try {
        await window.go.main.App.CopyToClipboard(`mahpastes://clip/${Number(id)}`);
        showToast('Link copied to clipboard.');
    } catch (error) {
        console.error('Error copying clip link:', error);
        toastError('Failed to copy link', error);
    }
}

async function copyClipContents(id) {
    try {
        await window.go.main.ClipboardService.CopyClipContents(id);
        showToast('Contents copied to clipboard.');
    } catch (error) {
        console.error('Error copying contents:', error);
        toastError('Failed to copy contents', error);
    }
}

async function copyClipAsRichText(id) {
    try {
        await window.go.main.ClipboardService.CopyClipAsRichText(id);
        showToast('Rich text copied to clipboard.');
    } catch (error) {
        console.error('Error copying rich text:', error);
        toastError('Failed to copy rich text', error);
    }
}

// Mints a revocable public share link for a clip and copies the full URL to the
// clipboard. The link is unauthenticated and downloadable by anyone holding it;
// revoke it from the CLI (`mp link revoke <id>`) or LinkService at any time.
async function createAndCopyPublicLink(id) {
    try {
        // Named after the clip, so the list of links (API modal) says what
        // each one gives away.
        const name = galleryClipCard(id)?._clip?.filename || '';
        const link = await window.go.main.LinkService.CreateShareLink(id, name, 0, 0);
        const path = (link && link.path) || (link && link.token ? '/s/' + link.token : '');
        if (!path) {
            throw new Error('Invalid response');
        }
        const copied = await copyTextQuietly(window.location.origin + path);
        const linkID = link.info && link.info.id;
        // What was just made, in words: a download address that needs no
        // sign-in. Revoke is one click here, and later in the API modal.
        const revoke = linkID ? {
            label: 'Revoke',
            onClick: async () => {
                try {
                    await window.go.main.LinkService.RevokeShareLink(linkID);
                    showToast('Public link revoked.');
                    if (typeof loadPublicLinks === 'function') loadPublicLinks();
                } catch (error) {
                    toastError('Could not revoke the link', error);
                }
            },
        } : null;
        showToast(copied
            ? 'Public link copied. Anyone with it can download this clip.'
            : 'Public link created, but it could not be copied. Revoke it here or under Public Links in the API settings, then try again.',
        copied ? 'info' : 'error', revoke);
    } catch (error) {
        console.error('Error creating public link:', error);
        toastError('Failed to create public link', error);
    }
}

async function deleteAllTempFiles() {
    showConfirmDialog('Delete All Temp Files', 'Removes the temporary files prepared for drag-out, copy-as-file and playback. Your clips are not affected.', async () => {
        try {
            await window.go.main.App.DeleteAllTempFiles();
            if (typeof clearPreparedDragState === 'function') {
                clearPreparedDragState();
            }
            showToast('All temp files deleted.');
        } catch (error) {
            console.error('Error deleting temp files:', error);
            toastError('Failed to delete temp files', error);
        }
    });
}

async function bulkDelete() {
    if (selectedIds.size === 0) return;
    showConfirmDialog('Bulk Delete', `Delete ${countOf(selectedIds.size, 'clip')} permanently?`, async () => {
        try {
            await window.go.main.App.BulkDelete(Array.from(selectedIds));
            selectedIds.forEach(id => videoFrameCacheDelete(Number(id)));
            showToast(`Deleted ${countOf(selectedIds.size, 'clip')}.`);
            selectedIds.clear();
            loadClips();
        } catch (error) {
            console.error('Error in bulk delete:', error);
            toastError('Bulk delete failed', error);
        }
    });
}

async function bulkArchive() {
    if (selectedIds.size === 0) return;
    try {
        const ids = Array.from(selectedIds);
        const fromArchive = isViewingArchive;
        const count = countOf(ids.length, 'clip');
        if (fromArchive) {
            await window.go.main.App.BulkUnarchive(ids);
        } else {
            await window.go.main.App.BulkArchive(ids);
        }
        showToast(`${fromArchive ? 'Restored' : 'Archived'} ${count}.`, 'info', archiveUndoAction(ids, fromArchive));
        selectedIds.clear();
        loadClips();
    } catch (error) {
        console.error('Error in bulk archive:', error);
        showToast(isViewingArchive ? 'Bulk restore failed.' : 'Bulk archive failed.', 'error');
    }
}

async function bulkDownload() {
    if (selectedIds.size === 0) return;
    try {
        // Resolves to the path written, or "" when the save dialog was
        // cancelled — only a written file earns the success toast.
        const savedPath = await window.go.main.App.BulkDownloadToFile(Array.from(selectedIds));
        if (savedPath) {
            showToast('Download complete.');
        }
    } catch (error) {
        console.error('Error in bulk download:', error);
        showToast('Bulk download failed: ' + errText(error), 'error');
    }
}

async function bulkCopyFiles() {
    if (selectedIds.size === 0) return;
    try {
        await window.go.main.ClipboardService.BulkCopyFilesToClipboard(Array.from(selectedIds));
        showToast(`${selectedIds.size} file${selectedIds.size > 1 ? 's' : ''} copied to clipboard.`);
    } catch (error) {
        console.error('Error copying files to clipboard:', error);
        toastError('Failed to copy files', error);
    }
}

// Helper function to convert File to FileData format
async function fileToFileData(file) {
    return new Promise((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => {
            // Remove the data URL prefix (e.g., "data:image/png;base64,")
            const base64 = reader.result.split(',')[1];
            resolve({
                name: file.name,
                content_type: file.type || 'application/octet-stream',
                data: base64
            });
        };
        reader.onerror = reject;
        reader.readAsDataURL(file);
    });
}

/**
 * Compute SHA-256 hex hash of base64-encoded data.
 * Uses Web Crypto API to match the Go backend's computeContentHash.
 */
async function computeFileHash(base64Data) {
    const binary = atob(base64Data);
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
    const hashBuffer = await crypto.subtle.digest('SHA-256', bytes);
    const hashArray = Array.from(new Uint8Array(hashBuffer));
    return hashArray.map(b => b.toString(16).padStart(2, '0')).join('');
}

/**
 * Check incoming files against existing clips in the target tag.
 * Silently skips identical-content files; prompts user for different-content conflicts.
 *
 * @param {Array<{name: string, content_type: string, data: string}>} fileDataArray
 * @param {number} tagID - Target tag ID (0 for untagged)
 * @returns {Promise<{toUpload: Array, toOverwrite: Array<{clipID: number, fileData: object}>, skippedCount: number} | null>}
 *          Returns null if the user cancelled / closed the dialog.
 */
async function checkAndResolveConflicts(fileDataArray, tagID) {
    const filenames = fileDataArray.map(f => f.name);
    let matches;
    try {
        matches = await window.go.main.App.FindClipsByFilenameAndTag(filenames, tagID);
    } catch (err) {
        console.error('Error checking for duplicates:', err);
        return { toUpload: fileDataArray, toOverwrite: [], skippedCount: 0 };
    }

    if (!matches || matches.length === 0) {
        return { toUpload: fileDataArray, toOverwrite: [], skippedCount: 0 };
    }
    // Files skipped because the very same clip (name and bytes) is already
    // here: {clipID, name}, so the caller can say so and point at it.
    const already = [];

    // Build a map: filename → { clipID, existingHash }
    // Results are ordered by id DESC, so first match per filename is the most recent.
    const matchMap = {};
    for (const m of matches) {
        if (!matchMap[m.filename]) {
            matchMap[m.filename] = { clipID: m.id, existingHash: m.content_hash };
        }
    }

    // Separate files into: no conflict, identical (skip), different content (conflict)
    const noConflict = [];
    const identical = [];
    const conflicts = []; // { fileData, clipID }

    for (const fd of fileDataArray) {
        const match = matchMap[fd.name];
        if (!match) {
            noConflict.push(fd);
            continue;
        }
        const incomingHash = await computeFileHash(fd.data);
        if (incomingHash === match.existingHash) {
            identical.push(fd);
            already.push({ clipID: match.clipID, name: fd.name });
        } else {
            conflicts.push({ fileData: fd, clipID: match.clipID });
        }
    }

    // If all matches were identical content, skip silently
    if (conflicts.length === 0) {
        return { toUpload: noConflict, toOverwrite: [], skippedCount: identical.length, already };
    }

    // Show conflict dialog and wait for user choice
    const resolution = await new Promise(resolve => {
        showConflictDialog(conflicts.map(c => c.fileData.name), resolve);
    });

    if (resolution === 'overwrite') {
        return {
            toUpload: noConflict,
            toOverwrite: conflicts.map(c => ({ clipID: c.clipID, fileData: c.fileData })),
            skippedCount: identical.length,
            already,
        };
    } else if (resolution === 'keep') {
        return {
            toUpload: [...noConflict, ...conflicts.map(c => c.fileData)],
            toOverwrite: [],
            skippedCount: identical.length,
            already,
        };
    } else {
        // 'skip'
        return {
            toUpload: noConflict,
            toOverwrite: [],
            skippedCount: identical.length + conflicts.length,
        };
    }
}

// Get clip data (for images and editor)
async function getClipData(id) {
    try {
        return await window.go.main.App.GetClipData(id);
    } catch (error) {
        console.error('Error getting clip data:', error);
        throw error;
    }
}

// Get a clip for the text editor: filename, content type, bytes, and UTF-8
// validity, all from one read.
//
// Both surfaces expose GetClipText: desktop's binding and server mode's /text
// endpoint read filename, type and bytes in one row scan, and answer a text clip
// over the 16 MiB edit cap with {too_large, size} and no bytes, decided from the
// stored length — so opening a huge log never ships it just to refuse it.
// Composing metadata and bytes from two requests would let a concurrent update
// pair one clip's metadata with another revision's bytes. The GetClipData
// fallback only serves test doubles that patch it alone.
async function getClipText(id) {
    try {
        if (typeof window.go?.main?.App?.GetClipText === 'function') {
            return await window.go.main.App.GetClipText(id);
        }
        return await window.go.main.App.GetClipData(id);
    } catch (error) {
        console.error('Error getting clip text:', error);
        throw error;
    }
}

// Save clip to file using native dialog
async function saveClipToFile(id) {
    try {
        // Resolves to the path written, or "" when the dialog was cancelled.
        const savedPath = await window.go.main.App.SaveClipToFile(id);
        // Desktop only: in server mode the browser saved a download (the
        // glue resolves to its name), which the host file manager can't show.
        if (savedPath && window.mahpastesMode !== 'server') {
            showToast('Saved clip to file.', 'success', {
                label: 'Show in folder',
                onClick: () => window.go.main.App.RevealInFileManager(savedPath).catch(
                    (e) => showToast('Failed to show file: ' + errText(e), 'error')),
            });
        }
    } catch (error) {
        console.error('Error saving clip to file:', error);
        showToast('Failed to save file: ' + errText(error), 'error');
    }
}

// --- Tag API functions ---

async function getAllTags() {
    try {
        return await window.go.main.App.GetTags();
    } catch (error) {
        console.error('Error getting tags:', error);
        return [];
    }
}

async function createTag(name) {
    try {
        const tag = await window.go.main.App.CreateTag(name);
        showToast(`Tag "${name}" created.`);
        return tag;
    } catch (error) {
        console.error('Error creating tag:', error);
        showToast(errText(error) || 'Failed to create tag.', 'error');
        return null;
    }
}

// Create tag without showing toast (for bulk operations like folder drops).
// Returns {tag, error} — tag is the created/existing tag, error is a string if creation failed.
async function createTagSilent(name) {
    try {
        const tag = await window.go.main.App.CreateTag(name);
        return { tag, error: null };
    } catch (error) {
        const msg = errText(error);
        // "already exists" is not a real failure — the tag is usable
        if (msg.includes('already exists')) {
            return { tag: null, error: null };
        }
        console.error('Error creating tag:', error);
        return { tag: null, error: msg };
    }
}

async function updateTag(id, name, color) {
    try {
        await window.go.main.App.UpdateTag(id, name, color);
        showToast('Tag updated.');
    } catch (error) {
        console.error('Error updating tag:', error);
        showToast(errText(error) || 'Failed to update tag.', 'error');
    }
}

async function deleteTag(id) {
    try {
        await window.go.main.App.DeleteTag(id);
        showToast('Tag deleted.');
    } catch (error) {
        console.error('Error deleting tag:', error);
        toastError('Failed to delete tag', error);
    }
}

async function addTagToClip(clipId, tagId) {
    try {
        await window.go.main.App.AddTagToClip(clipId, tagId);
    } catch (error) {
        console.error('Error adding tag to clip:', error);
        toastError('Failed to add tag', error);
    }
}

async function removeTagFromClip(clipId, tagId) {
    try {
        await window.go.main.App.RemoveTagFromClip(clipId, tagId);
    } catch (error) {
        console.error('Error removing tag from clip:', error);
        toastError('Failed to remove tag', error);
    }
}

async function bulkAddTag(clipIds, tagId) {
    try {
        await window.go.main.App.BulkAddTag(clipIds, tagId);
        showToast(`Tag added to ${countOf(clipIds.length, 'clip')}.`);
    } catch (error) {
        console.error('Error in bulk add tag:', error);
        toastError('Failed to add tag to clips', error);
    }
}

async function bulkRemoveTag(clipIds, tagId) {
    try {
        await window.go.main.App.BulkRemoveTag(clipIds, tagId);
        showToast(`Tag removed from ${countOf(clipIds.length, 'clip')}.`);
    } catch (error) {
        console.error('Error in bulk remove tag:', error);
        toastError('Failed to remove tag from clips', error);
    }
}

// --- Tag Hierarchy API functions ---

async function getChildTags(tagId) {
    try {
        return await window.go.main.App.GetChildTags(tagId);
    } catch (error) {
        console.error('Error getting child tags:', error);
        return [];
    }
}

async function getTopLevelTags() {
    try {
        return await window.go.main.App.GetTopLevelTags();
    } catch (error) {
        console.error('Error getting top level tags:', error);
        return [];
    }
}

async function getDescendantClipCount(tagId, archived) {
    try {
        return await window.go.main.App.GetDescendantClipCount(tagId, !!archived);
    } catch (error) {
        console.error('Error getting descendant clip count:', error);
        return 0;
    }
}

// Clip counts for many folder cards in one call: { [tagId]: count }. A failure
// reads as zero for every card, as getDescendantClipCount's does for one.
async function getDescendantClipCounts(tagIds, archived) {
    try {
        return (await window.go.main.App.GetDescendantClipCounts(tagIds, !!archived)) || {};
    } catch (error) {
        console.error('Error getting descendant clip counts:', error);
        return {};
    }
}

// Note under the gallery for clips the tag filter matched but hidden tags withheld.
// Bumped per render so a slow response from a superseded load cannot overwrite a newer note.
let _hiddenNoteGen = 0;

function clearHiddenClipsNote() {
    _hiddenNoteGen++;
    const note = document.getElementById('hidden-clips-note');
    if (!note) return;
    note.classList.add('hidden');
    note.textContent = '';
    note.removeAttribute('title');
}

async function updateHiddenClipsNote(hiddenTagIds) {
    const note = document.getElementById('hidden-clips-note');
    if (!note) return;

    // Only meaningful while filtering: folder mode ignores hidden tags entirely,
    // and with no filter active there is no "other tag" to explain.
    if (isFolderMode() || activeTagFilters.length === 0) {
        clearHiddenClipsNote();
        return;
    }

    const myGen = ++_hiddenNoteGen;
    let info;
    try {
        info = await window.go.main.App.GetHiddenClipInfo(isViewingArchive, activeTagFilters, hiddenTagIds || []);
    } catch (error) {
        console.error('Error getting hidden clip info:', error);
        return;
    }
    if (myGen !== _hiddenNoteGen) return;

    const count = info && info.count ? info.count : 0;
    if (count === 0) {
        note.classList.add('hidden');
        note.textContent = '';
        note.removeAttribute('title');
        return;
    }

    const tags = (info.tags || []);
    const shown = tags.slice(0, 3).join(', ');
    const more = tags.length > 3 ? `, +${tags.length - 3} more` : '';
    const because = tags.length > 0 ? ` (${shown}${more})` : '';
    note.textContent = `${count} ${count === 1 ? 'clip' : 'clips'} hidden by other tags${because}`;
    if (tags.length > 0) note.title = `Hidden by: ${tags.join(', ')}`;
    note.classList.remove('hidden');
}

async function getClipsDirect(archived, tagIds, hiddenTagIds, sortField, sortDir) {
    try {
        return await window.go.main.App.GetClipsDirect(archived, tagIds, hiddenTagIds, sortField, sortDir);
    } catch (error) {
        console.error('Error loading clips direct:', error);
        return [];
    }
}

async function getUntaggedClips(archived, hiddenTagIds, sortField, sortDir) {
    try {
        return await window.go.main.App.GetUntaggedClips(archived, hiddenTagIds, sortField, sortDir);
    } catch (error) {
        console.error('Error loading untagged clips:', error);
        return [];
    }
}

// --- Expiration API functions ---

async function setExpiration(id, minutes) {
    try {
        await window.go.main.App.SetExpiration(id, minutes);
        showToast('Expiration set.');
        if (!(await refreshClipInPlace(id))) loadClips();
    } catch (error) {
        console.error('Error setting expiration:', error);
        toastError('Failed to set expiration', error);
    }
}

async function cancelExpiration(id) {
    try {
        await window.go.main.App.CancelExpiration(id);
        showToast('Expiration canceled.');
        if (!(await refreshClipInPlace(id))) loadClips();
    } catch (error) {
        console.error('Error canceling expiration:', error);
        toastError('Failed to cancel expiration', error);
    }
}

async function bulkSetExpiration(ids, minutes) {
    try {
        await window.go.main.App.BulkSetExpiration(ids, minutes);
        showToast(`Expiration set on ${countOf(ids.length, 'clip')}.`);
        selectedIds.clear();
        updateBulkToolbar();
        loadClips();
    } catch (error) {
        // Keep the selection so the user can retry without re-picking clips.
        console.error('Error in bulk set expiration:', error);
        showToast('Failed to set expiration: ' + errText(error), 'error');
    }
}

async function bulkCancelExpiration(ids) {
    try {
        await window.go.main.App.BulkCancelExpiration(ids);
        showToast(`Expiration canceled on ${countOf(ids.length, 'clip')}.`);
        selectedIds.clear();
        updateBulkToolbar();
        loadClips();
    } catch (error) {
        console.error('Error in bulk cancel expiration:', error);
        showToast('Failed to cancel expiration: ' + errText(error), 'error');
    }
}

async function wailsGetServeStatus() {
    if (!window.go || !window.go.main || !window.go.main.ServeService) return [];
    try {
        return (await window.go.main.ServeService.GetServeStatus()) || [];
    } catch (e) {
        console.error('GetServeStatus failed:', e);
        return [];
    }
}

async function wailsGetShareStatus() {
    if (!window.go || !window.go.main || !window.go.main.ShareService) return { shares: [], follows: [] };
    try {
        return (await window.go.main.ShareService.GetShareStatus()) || { shares: [], follows: [] };
    } catch (e) {
        console.error('GetShareStatus failed:', e);
        return { shares: [], follows: [] };
    }
}
