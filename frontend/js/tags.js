// --- Tag UI Management ---

// Roving tabindex for tag filter dropdown
let tagFilterRover = null;

// Constants
const MAX_TAG_NAME_LENGTH = 50;

// Tag filter dropdown element references
const tagFilterBtn = document.getElementById('tag-filter-btn');
const tagFilterDropdown = document.getElementById('tag-filter-dropdown');
const tagFilterList = document.getElementById('tag-filter-list');
const tagFilterBadge = document.getElementById('tag-filter-badge');
const activeTagsContainer = document.getElementById('active-tags-container');
const clearTagFiltersBtn = document.getElementById('clear-tag-filters');

// Bulk tag button
const bulkTagBtn = document.getElementById('bulk-tag-btn');

// Tag popover elements
const tagPopover = document.getElementById('tag-popover');
const tagPopoverList = document.getElementById('tag-popover-list');
const createTagInput = document.getElementById('create-tag-input');
const createTagBtn = document.getElementById('create-tag-btn');

// Tag state (scoped to this module)
const tagState = {
    currentTaggingClipId: null,
    tagPopoverMode: 'single' // 'single' or 'bulk'
};

// Legacy accessors for compatibility
let currentTaggingClipId = null;
let tagPopoverMode = 'single';

// --- Tag Filter Dropdown ---

// A tag's own actions, from its row in the filter list. Until now a tag could
// be renamed, moved or hidden only from its folder card in folder mode (and a
// subtag could not be hidden from Settings at all); here the only action was
// Merge, behind a right-click.
function openTagRowMenu(tag, anchor, hidden) {
    if (typeof ContextMenu === 'undefined' || !ContextMenu.open) return;
    const icon = (d) => `<svg class="w-3 h-3 opacity-60" stroke="currentColor" stroke-width="1.5" fill="none" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" d="${d}"/></svg>`;
    const menuItems = [
        { id: 'rename', label: 'Rename\u2026', iconHtml: icon('M16.862 4.487l1.687-1.688a1.875 1.875 0 112.652 2.652L10.582 16.07a4.5 4.5 0 01-1.897 1.13L6 18l.8-2.685a4.5 4.5 0 011.13-1.897l8.932-8.931z') },
        { id: 'move', label: 'Move\u2026', iconHtml: icon('M7.5 21L3 16.5m0 0L7.5 12M3 16.5h13.5m0-13.5L21 7.5m0 0L16.5 12M21 7.5H7.5') },
        { id: 'merge-into', label: 'Merge into\u2026', iconHtml: icon('M7 7h10v10M7 7l10 10') },
        { type: 'divider' },
        { id: 'hide', label: hidden ? 'Unhide' : 'Hide', iconHtml: icon('M3.98 8.223A10.477 10.477 0 001.934 12C3.226 16.338 7.244 19.5 12 19.5c.993 0 1.953-.138 2.863-.395M6.228 6.228A10.45 10.45 0 0112 4.5c4.756 0 8.773 3.162 10.065 7.498a10.523 10.523 0 01-4.293 5.774M6.228 6.228L3 3m3.228 3.228l3.65 3.65m7.894 7.894L21 21m-3.228-3.228l-3.65-3.65m0 0a3 3 0 10-4.243-4.243m4.242 4.242L9.88 9.88') },
    ];
    ContextMenu.open(menuItems, null, anchor, async (actionId) => {
        if (actionId === 'merge-into') {
            if (typeof window.openMergeTagModal === 'function') window.openMergeTagModal(tag.id, tag.name);
        } else if (actionId === 'rename') {
            if (typeof openFolderRenameDialog === 'function') openFolderRenameDialog(tag.id, tag.name, 'Rename Tag');
        } else if (actionId === 'move') {
            if (typeof FolderMoveModal !== 'undefined') FolderMoveModal.show(tag);
        } else if (actionId === 'hide') {
            if (typeof FolderContextMenu === 'undefined' || !FolderContextMenu.toggleHidden) return;
            await FolderContextMenu.toggleHidden(tag.id, !hidden, 'Tag');
            // Hiding changes what the normal listing shows, and the row's own look.
            renderTagFilterDropdown();
            if (typeof loadClips === 'function') loadClips();
        }
    });
}

// --- Type to narrow a tag list ---
//
// Both tag lists are a scroll box over every tag in the library. Typing in the
// field beside one hides the rows that do not match (case-insensitive, on the
// full path), keeping the ancestors of a match so the tree still reads. The
// query is applied again after every re-render: both lists are rebuilt whole.
function filterTagRows(listEl, query) {
    if (!listEl) return;
    const rows = Array.from(listEl.querySelectorAll('[data-tag-name]'));
    const q = (query || '').trim().toLowerCase();
    // Collect ancestors once per matching path. Comparing every row
    // with every match made even one keystroke quadratic on broad queries.
    const visibleNames = new Set();
    if (q) {
        for (const row of rows) {
            const name = row.dataset.tagName.toLowerCase();
            if (!name.includes(q)) continue;
            for (let path = name; path && !visibleNames.has(path); path = getParentTagName(path)) {
                visibleNames.add(path);
            }
        }
    }
    let shown = 0;
    for (const row of rows) {
        const visible = !q || visibleNames.has(row.dataset.tagName.toLowerCase());
        row.style.display = visible ? '' : 'none';
        if (visible) shown++;
    }
    let empty = listEl.querySelector('[data-tag-filter-empty]');
    if (rows.length > 0 && shown === 0) {
        if (!empty) {
            empty = document.createElement('p');
            empty.setAttribute('data-tag-filter-empty', '');
            empty.className = 'text-stone-400 text-xs px-3 py-2';
            listEl.appendChild(empty);
        }
        empty.textContent = 'No tag matches.';
    } else if (empty) {
        empty.remove();
    }
}

const tagFilterSearch = document.getElementById('tag-filter-search');
if (tagFilterSearch) {
    tagFilterSearch.addEventListener('input', () => {
        filterTagRows(tagFilterList, tagFilterSearch.value);
        if (tagFilterRover) tagFilterRover.update();
    });
    tagFilterSearch.addEventListener('keydown', (e) => {
        // Down from the field moves into the (narrowed) list.
        if (e.key === 'ArrowDown' && tagFilterRover) {
            const items = tagFilterRover.getItems();
            if (items.length > 0) {
                e.preventDefault();
                tagFilterRover.setActiveIndex(0);
                items[0].focus();
            }
        }
    });
}

// Delegate the filter's events so each render creates only the rows.
if (tagFilterList) {
    tagFilterList.addEventListener('change', e => {
        if (e.target.matches('input[type="checkbox"]')) {
            toggleTagFilter(Number(e.target.closest('label').dataset.tagId));
        }
    });
    const onMenu = e => {
        if (e.type === 'keydown' && e.key !== 'ContextMenu' && !(e.key === 'F10' && e.shiftKey)) return;
        const row = e.target.closest('label[data-tag-id]');
        if (!row) return;
        const anchor = e.type === 'click' ? e.target.closest('[data-tag-menu]') : row;
        if (!anchor) return;
        e.preventDefault(); // The button inside a label must not toggle the checkbox.
        e.stopPropagation();
        const tag = allTags.find(t => t.id === Number(row.dataset.tagId));
        if (tag) openTagRowMenu(tag, anchor, getHiddenTags().includes(tag.id));
    };
    for (const event of ['click', 'keydown', 'contextmenu']) tagFilterList.addEventListener(event, onMenu);
}

function renderTagFilterDropdown() {
    if (!tagFilterList) return;
    // Defer building the tree until first open. Once mounted, keep its
    // rows in sync even when a rename dialog has closed the dropdown.
    if (!tagFilterList.childElementCount && tagFilterDropdown.classList.contains('hidden')) return;
    tagFilterRover?.destroy();
    tagFilterRover = null;
    // A re-render (a tag created by a plugin, REST or a share) replaces every
    // row: remember which tag had focus and give it back afterwards.
    const focused = tagFilterList.contains(document.activeElement) ? document.activeElement : null;
    const focusedTagId = focused?.closest('label')?.dataset.tagId;
    const focusedCheckbox = focused?.matches('input[type="checkbox"]');
    if (allTags.length === 0) {
        tagFilterList.innerHTML = '<p class="text-stone-400 text-xs px-3 py-2">No tags yet. Add one from a clip\'s menu (Tags), or create a folder in folder mode.</p>';
        return;
    }

    const tree = buildTagTree(allTags);
    const hiddenTagIds = new Set(getHiddenTags());
    const active = new Set(activeTagFilters);
    const markup = [];

    function renderNode(node, depth, parentHidden) {
        const { tag, children } = node;
        const isActive = active.has(tag.id);
        const isHidden = hiddenTagIds.has(tag.id) || parentHidden;
        const displayName = depth === 0 ? tag.name : getShortTagName(tag.name);

        const name = escapeHTML(tag.name);
        markup.push(`<label data-tag-id="${Number(tag.id)}" data-tag-name="${name}"
            class="flex items-center gap-2 py-1.5 hover:bg-stone-100 cursor-pointer transition-colors${isHidden ? ' opacity-50' : ''}"
            style="padding-left:${12 + depth * 16}px; padding-right:12px">
            <input type="checkbox"
                   data-testid="tag-checkbox-${name}"
                   class="rounded border-stone-300 text-stone-600 focus:ring-stone-500"
                   ${isActive ? 'checked' : ''}>
            <span class="inline-flex items-center px-2 py-0.5 rounded text-[10px] font-medium text-white"
                  style="background-color: ${safeTagColor(tag.color)}">
                ${escapeHTML(displayName)}
            </span>
            ${isHidden ? '<svg class="w-3 h-3 text-stone-400 ml-auto flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M13.875 18.825A10.05 10.05 0 0112 19c-4.478 0-8.268-2.943-9.543-7a9.97 9.97 0 011.563-3.029m5.858.908a3 3 0 114.243 4.243M9.878 9.878l4.242 4.242M9.878 9.878L3 3m6.878 6.878L21 21"/></svg>' : `<span class="text-stone-400 text-[10px] ml-auto">${Number(tag.count)}</span>`}
            <button type="button" data-tag-menu data-testid="tag-row-menu-${name}"
                class="p-0.5 text-stone-400 hover:text-stone-600 hover:bg-stone-200 rounded transition-colors flex-shrink-0"
                aria-label="Actions for tag ${name}" aria-haspopup="true">
                <svg class="w-3 h-3" fill="none" stroke="currentColor" stroke-width="1.5" viewBox="0 0 24 24" aria-hidden="true">
                    <path stroke-linecap="round" stroke-linejoin="round" d="M12 6.75a.75.75 0 110-1.5.75.75 0 010 1.5zM12 12.75a.75.75 0 110-1.5.75.75 0 010 1.5zM12 18.75a.75.75 0 110-1.5.75.75 0 010 1.5z" />
                </svg>
            </button>
        </label>`);

        // Always render children — even for hidden parents, subtags should remain
        // accessible in the dropdown (they inherit the dimmed style).
        for (const child of children) {
            renderNode(child, depth + 1, isHidden);
        }
    }

    for (const root of tree) {
        renderNode(root, 0, false);
    }
    tagFilterList.innerHTML = markup.join('');
    if (tagFilterSearch?.value) filterTagRows(tagFilterList, tagFilterSearch.value);

    // Initialize roving tabindex for tag filter labels
    if (tagFilterList.querySelector('label')) {
        tagFilterRover = RovingTabindex.create({
            container: tagFilterList,
            itemSelector: 'label',
            orientation: 'vertical',
            wrap: false,
            onActivate: (label) => {
                const checkbox = label.querySelector('input[type="checkbox"]');
                if (checkbox) {
                    checkbox.checked = !checkbox.checked;
                    checkbox.dispatchEvent(new Event('change', { bubbles: true }));
                }
            },
        });
    }

    if (focused) {
        const labels = Array.from(tagFilterList.querySelectorAll('label'));
        const idx = Math.max(0, labels.findIndex(l => l.dataset.tagId === focusedTagId));
        const label = labels[idx];
        if (label) {
            // The rover indexes the rows it can see (a query hides some).
            const visibleIdx = tagFilterRover ? tagFilterRover.getItems().indexOf(label) : -1;
            if (visibleIdx !== -1) tagFilterRover.setActiveIndex(visibleIdx);
            (focusedCheckbox ? label.querySelector('input[type="checkbox"]') : label).focus();
        }
    }
}

function toggleTagFilter(tagId) {
    const idx = activeTagFilters.indexOf(tagId);
    if (idx === -1) {
        // Adding a tag filter
        if (typeof isFolderMode === 'function' && isFolderMode() && typeof navigateToFolder === 'function') {
            // In folder mode, navigate to this tag's folder instead of appending
            navigateToFolder(tagId);
            return;
        }
        activeTagFilters.push(tagId);
    } else {
        if (typeof isFolderMode === 'function' && isFolderMode()) {
            // In folder mode, unchecking a tag navigates up to its parent
            const tag = allTags.find(t => t.id === tagId);
            if (tag) {
                const parentName = getParentTagName(tag.name);
                activeTagFilters.length = 0;
                if (parentName) {
                    let p = '';
                    for (const s of parentName.split('/')) {
                        p = p ? p + '/' + s : s;
                        const pt = allTags.find(t => t.name === p);
                        if (pt) activeTagFilters.push(pt.id);
                    }
                }
                updateActiveTagsDisplay();
                renderTagFilterDropdown();
                syncTagFilterRow(tagId);
                loadClips();
                return;
            }
        }
        activeTagFilters.splice(idx, 1);
    }
    updateActiveTagsDisplay();
    // In normal mode only this row's check state changed. Preserve the
    // rendered tree, search, scroll position and keyboard focus.
    syncTagFilterRow(tagId);
    loadClips();
}

function syncTagFilterRow(tagId) {
    if (!tagFilterRover) return;
    const label = tagFilterList.querySelector(`label[data-tag-id="${Number(tagId)}"]`);
    if (!label) return;
    label.querySelector('input').checked = activeTagFilters.includes(tagId);
    if (tagFilterDropdown.classList.contains('hidden')) return;
    const items = tagFilterRover.getItems();
    const idx = items.indexOf(label);
    if (idx >= 0) {
        tagFilterRover.setActiveIndex(idx);
        label.focus();
    }
}

function updateActiveTagsDisplay() {
    // Update badge
    if (tagFilterBadge) {
        if (activeTagFilters.length > 0) {
            tagFilterBadge.textContent = activeTagFilters.length;
            tagFilterBadge.classList.remove('hidden');
        } else {
            tagFilterBadge.classList.add('hidden');
        }
    }

    // Update active tags pills
    if (activeTagsContainer) {
        activeTagsContainer.innerHTML = '';

        if (activeTagFilters.length === 0) {
            activeTagsContainer.classList.add('hidden');
        } else {
            activeTagsContainer.classList.remove('hidden');

            // Add label
            const label = document.createElement('span');
            label.className = 'text-[10px] font-medium text-stone-400 uppercase tracking-wide';
            const inFolderMode = typeof isFolderMode === 'function' && isFolderMode();
            // In folder mode the row is a location, not a set of filters.
            label.textContent = inFolderMode ? 'Folder:' : 'Filtering:';
            activeTagsContainer.appendChild(label);

            if (inFolderMode) {
                // Folder mode: breadcrumb-style navigation
                const deepestTag = allTags.find(t => t.id === activeTagFilters[activeTagFilters.length - 1]);
                if (deepestTag) {
                    // Home icon for root navigation
                    const homeBtn = document.createElement('button');
                    homeBtn.className = 'p-1 rounded transition-colors text-stone-400 hover:text-stone-600 hover:bg-stone-100';
                    homeBtn.setAttribute('data-testid', 'folder-home-icon');
                    homeBtn.setAttribute('data-drop-target', 'root');
                    homeBtn.setAttribute('aria-label', 'Root folder');
                    homeBtn.innerHTML = `
                        <svg class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="1.5" viewBox="0 0 24 24">
                            <path stroke-linecap="round" stroke-linejoin="round" d="m2.25 12 8.954-8.955c.44-.439 1.152-.439 1.591 0L21.75 12M4.5 9.75v10.125c0 .621.504 1.125 1.125 1.125H9.75v-4.875c0-.621.504-1.125 1.125-1.125h2.25c.621 0 1.125.504 1.125 1.125V21h4.125c.621 0 1.125-.504 1.125-1.125V9.75M8.25 21h8.25" />
                        </svg>
                    `;
                    homeBtn.addEventListener('click', () => {
                        activeTagFilters.length = 0;
                        updateActiveTagsDisplay();
                        renderTagFilterDropdown();
                        loadClips();
                    });
                    activeTagsContainer.appendChild(homeBtn);

                    // Separator after home
                    const homeSep = document.createElement('span');
                    homeSep.className = 'text-stone-300 text-xs';
                    homeSep.textContent = '/';
                    activeTagsContainer.appendChild(homeSep);

                    const segments = deepestTag.name.split('/');
                    let path = '';
                    for (let i = 0; i < segments.length; i++) {
                        path = i === 0 ? segments[i] : path + '/' + segments[i];
                        const segTag = allTags.find(t => t.name === path);
                        if (!segTag) continue;

                        // Add separator
                        if (i > 0) {
                            const sep = document.createElement('span');
                            sep.className = 'text-stone-300 text-xs';
                            sep.textContent = '/';
                            activeTagsContainer.appendChild(sep);
                        }

                        const pill = document.createElement('span');
                        pill.className = 'inline-flex items-center gap-1 px-2 py-0.5 rounded text-[10px] font-medium text-white';
                        pill.style.backgroundColor = segTag.color;
                        pill.dataset.testid = `tag-pill-${segTag.name}`;
                        pill.setAttribute('data-drop-target', String(segTag.id));
                        // The name is the way to that folder: a button on every
                        // ancestor segment, plain text (the current page) on the
                        // last one. The x stays a separate button beside it.
                        const isCurrent = segTag.id === deepestTag.id;
                        const nameHTML = isCurrent
                            ? `<span data-crumb aria-current="page">${escapeHTML(segments[i])}</span>`
                            : `<button type="button" data-crumb class="hover:underline underline-offset-2" aria-label="Go to folder ${escapeHTML(segTag.name)}">${escapeHTML(segments[i])}</button>`;
                        pill.innerHTML = `
                            ${nameHTML}
                            <button data-crumb-remove class="hover:opacity-75" aria-label="Remove ${escapeHTML(segTag.name)} filter">
                                <svg class="w-3 h-3" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"/>
                                </svg>
                            </button>
                        `;

                        const capturedSegTag = segTag;
                        if (!isCurrent) {
                            pill.querySelector('button[data-crumb]').addEventListener('click', (e) => {
                                e.stopPropagation();
                                // The row is rebuilt and this button with it: land
                                // focus on the folder's first item instead of nowhere.
                                navigateToFolder(capturedSegTag.id, { focusFirst: true });
                            });
                        }
                        pill.querySelector('[data-crumb-remove]').addEventListener('click', (e) => {
                            e.stopPropagation();
                            // Navigate up: keep ancestors of this tag, remove this and deeper
                            const parentName = getParentTagName(capturedSegTag.name);
                            activeTagFilters.length = 0;
                            if (parentName) {
                                // Rebuild filter chain up to parent
                                let p = '';
                                for (const s of parentName.split('/')) {
                                    p = p ? p + '/' + s : s;
                                    const pt = allTags.find(t => t.name === p);
                                    if (pt) activeTagFilters.push(pt.id);
                                }
                            }
                            updateActiveTagsDisplay();
                            renderTagFilterDropdown();
                            loadClips();
                        });

                        activeTagsContainer.appendChild(pill);
                    }
                }
            } else {
                // Normal mode: existing pill rendering
                activeTagFilters.forEach(tagId => {
                    const tag = allTags.find(t => t.id === tagId);
                    if (!tag) return;

                    const pill = document.createElement('span');
                    pill.className = 'inline-flex items-center gap-1 px-2 py-0.5 rounded text-[10px] font-medium text-white';
                    pill.style.backgroundColor = tag.color;
                    pill.innerHTML = `
                        ${escapeHTML(tag.name)}
                        <button class="hover:opacity-75" aria-label="Remove ${escapeHTML(tag.name)} filter">
                            <svg class="w-3 h-3" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"/>
                            </svg>
                        </button>
                    `;

                    pill.querySelector('button').addEventListener('click', (e) => {
                        e.stopPropagation();
                        // Remove, never toggle: a pill that outlived its filter
                        // must not add the id back.
                        if (activeTagFilters.includes(tagId)) {
                            toggleTagFilter(tagId);
                        } else {
                            updateActiveTagsDisplay();
                        }
                    });

                    activeTagsContainer.appendChild(pill);
                });
            }

            // Add clear all button
            const clearBtn = document.createElement('button');
            clearBtn.className = 'text-[10px] text-stone-400 hover:text-stone-600 underline ml-1 transition-colors';
            clearBtn.textContent = 'Clear all';
            clearBtn.addEventListener('click', clearAllTagFilters);
            activeTagsContainer.appendChild(clearBtn);
        }

        // Show/hide clear button in dropdown
        if (clearTagFiltersBtn) {
            clearTagFiltersBtn.classList.toggle('hidden', activeTagFilters.length === 0);
        }
    }
}

function clearAllTagFilters() {
    activeTagFilters = [];
    updateActiveTagsDisplay();
    renderTagFilterDropdown();
    loadClips();
}

// --- Tag Filter Dropdown Toggle ---

let tagFilterFocusTrapCleanup = null;

function openTagFilterDropdown() {
    // Don't let the tag filter dropdown coexist with the other header menus.
    if (typeof closeSortPopover === 'function') closeSortPopover();
    if (typeof closeSearchOptionsPopover === 'function') closeSearchOptionsPopover();
    tagFilterDropdown.classList.remove('hidden');
    if (!tagFilterList.childElementCount) renderTagFilterDropdown();
    else tagFilterRover?.reset();
    tagFilterRover?.getItems()[0]?.focus();
    if (tagFilterFocusTrapCleanup) tagFilterFocusTrapCleanup();
    tagFilterFocusTrapCleanup = trapFocus(tagFilterDropdown);
}

function closeTagFilterDropdown(restoreFocus = true) {
    tagFilterDropdown.classList.add('hidden');
    // The next visit starts with the whole list.
    if (tagFilterSearch && tagFilterSearch.value !== '') {
        tagFilterSearch.value = '';
        filterTagRows(tagFilterList, '');
    }
    if (tagFilterFocusTrapCleanup) {
        tagFilterFocusTrapCleanup();
        tagFilterFocusTrapCleanup = null;
    }
    if (restoreFocus) tagFilterBtn.focus();
}

if (tagFilterBtn) {
    tagFilterBtn.addEventListener('click', (e) => {
        e.stopPropagation();
        if (tagFilterDropdown.classList.contains('hidden')) {
            openTagFilterDropdown();
        } else {
            closeTagFilterDropdown();
        }
    });
}

if (clearTagFiltersBtn) {
    clearTagFiltersBtn.addEventListener('click', clearAllTagFilters);
}

// Close dropdown on Escape and restore focus to filter button
if (tagFilterDropdown) {
    tagFilterDropdown.addEventListener('keydown', (e) => {
        if (e.key === 'Escape') {
            e.preventDefault();
            e.stopPropagation();
            closeTagFilterDropdown();
        }
    });
}

// Close dropdown when clicking outside
document.addEventListener('click', (e) => {
    if (tagFilterDropdown && !tagFilterDropdown.classList.contains('hidden')) {
        if (!tagFilterDropdown.contains(e.target) && e.target !== tagFilterBtn) {
            closeTagFilterDropdown(false);
        }
    }
});

// --- Tag Popover for Clip Tagging ---

// What had focus when the popover opened (a card, its menu button, the
// lightbox's Actions button), so keyboard users land back there.
let tagPopoverOpener = null;

function openTagPopover(clipId, anchorElement) {
    currentTaggingClipId = clipId;
    tagPopoverMode = 'single';
    renderTagPopoverList(clipId);
    showTagPopover(anchorElement);
}

function openBulkTagPopover(anchorElement) {
    currentTaggingClipId = null;
    tagPopoverMode = 'bulk';
    renderTagPopoverList(null);
    showTagPopover(anchorElement);
}

function showTagPopover(anchorElement) {
    if (tagPopover.classList.contains('hidden')) tagPopoverOpener = document.activeElement;
    // Each visit starts with the whole list.
    if (createTagInput && createTagInput.value !== '') {
        createTagInput.value = '';
        filterTagRows(tagPopoverList, '');
    }
    positionPopover(anchorElement);
    tagPopover.classList.remove('hidden');
    // First tag checkbox, or the new-tag field when there are no tags yet.
    const first = tagPopover.querySelector('#tag-popover-list input') || createTagInput;
    first?.focus();
}

// restoreFocus: return focus to the opener. Also done whenever focus is still
// inside the popover (a checkbox was just toggled), so it never drops to body.
function closeTagPopover({ restoreFocus: restore = false } = {}) {
    if (!tagPopover || tagPopover.classList.contains('hidden')) return;
    const focusWasInside = tagPopover.contains(document.activeElement);
    tagPopover.classList.add('hidden');
    currentTaggingClipId = null;
    const opener = tagPopoverOpener;
    tagPopoverOpener = null;
    if (restore || focusWasInside) restoreFocus(opener);
}

function positionPopover(anchorElement) {
    if (!tagPopover || !anchorElement) return;

    // Temporarily show popover off-screen to measure its actual size
    tagPopover.style.visibility = 'hidden';
    tagPopover.style.left = '-9999px';
    tagPopover.style.top = '-9999px';
    tagPopover.classList.remove('hidden');

    const rect = anchorElement.getBoundingClientRect();
    const popoverRect = tagPopover.getBoundingClientRect();
    const padding = 8;

    // Calculate available space above and below
    const spaceBelow = window.innerHeight - rect.bottom - padding;
    const spaceAbove = rect.top - padding;

    // Decide whether to position above or below
    let top;
    if (spaceBelow >= popoverRect.height) {
        // Enough space below
        top = rect.bottom + padding;
    } else if (spaceAbove >= popoverRect.height) {
        // Enough space above
        top = rect.top - popoverRect.height - padding;
    } else {
        // Not enough space either way - position at top of viewport with some margin
        top = padding;
    }

    // Horizontal positioning - center on anchor
    let left = rect.left + (rect.width / 2) - (popoverRect.width / 2);

    // Keep within viewport horizontally
    if (left < padding) left = padding;
    if (left + popoverRect.width > window.innerWidth - padding) {
        left = window.innerWidth - popoverRect.width - padding;
    }

    // Apply position and make visible
    tagPopover.style.left = `${left}px`;
    tagPopover.style.top = `${top}px`;
    tagPopover.style.visibility = 'visible';
}

async function renderTagPopoverList(clipId) {
    if (!tagPopoverList) return;
    tagPopoverList.innerHTML = '';

    let clipTagIds = [];
    if (clipId) {
        const card = document.querySelector(`[data-id="${clipId}"]`);
        if (card && card.clipTags) {
            clipTagIds = card.clipTags.map(t => t.id);
        }
    }

    if (allTags.length === 0) {
        tagPopoverList.innerHTML = '<p class="text-stone-400 text-xs px-3 py-2">No tags yet. Create one below.</p>';
        return;
    }

    const tree = buildTagTree(allTags);

    function renderNode(node, depth) {
        const { tag, children } = node;
        const hasTag = clipTagIds.includes(tag.id);
        const displayName = depth === 0 ? tag.name : getShortTagName(tag.name);

        const item = document.createElement('label');
        item.dataset.tagName = tag.name;
        item.className = 'flex items-center gap-2 py-1.5 hover:bg-stone-100 cursor-pointer transition-colors';
        item.style.paddingLeft = `${12 + depth * 16}px`;
        item.style.paddingRight = '12px';
        item.innerHTML = `
            <input type="checkbox"
                   data-tag-id="${Number(tag.id)}"
                   data-testid="tag-checkbox-${escapeHTML(tag.name)}"
                   class="rounded border-stone-300 text-stone-600 focus:ring-stone-500"
                   ${hasTag ? 'checked' : ''}>
            <span class="inline-flex items-center px-2 py-0.5 rounded text-[10px] font-medium text-white"
                  style="background-color: ${safeTagColor(tag.color)}">
                ${escapeHTML(displayName)}
            </span>
        `;

        const checkbox = item.querySelector('input');
        checkbox.addEventListener('change', () => {
            if (tagPopoverMode === 'bulk') {
                handleBulkTagToggle(tag.id, checkbox.checked);
            } else {
                // One change at a time, in the order ticked: a second tick
                // made while the first is still being saved waits for it (the
                // list is redrawn from the stored tags in between) instead of
                // being dropped.
                const clipId = currentTaggingClipId;
                const add = checkbox.checked;
                clipTagToggleQueue = clipTagToggleQueue
                    .then(() => handleClipTagToggle(clipId, tag.id, add))
                    .catch((error) => console.error('Tag change failed:', error));
            }
        });

        tagPopoverList.appendChild(item);

        for (const child of children) {
            renderNode(child, depth + 1);
        }
    }

    for (const root of tree) {
        renderNode(root, 0, false);
    }
    if (createTagInput) filterTagRows(tagPopoverList, createTagInput.value);
}

// A single clip's popover stays open after a tick, so giving a clip three tags
// is three ticks and not three trips through the card menu. It is redrawn from
// the card once the change has landed (adding a tag removes the clip's other
// tags of the same tree, and that has to show), and closes by itself only when
// the clip is no longer on screen to be tagged.
let clipTagToggleInFlight = false;
let clipTagToggleQueue = Promise.resolve();

async function handleClipTagToggle(clipId, tagId, add) {
    clipTagToggleInFlight = true;
    tagPopoverList?.setAttribute('aria-busy', 'true');
    try {
        if (add) {
            await addTagToClip(clipId, tagId);
        } else {
            await removeTagFromClip(clipId, tagId);
            // Reload tags in case the tag was auto-deleted (no more clips)
            await loadTags();
            // Remove from active filters if it no longer exists
            if (!allTags.find(t => t.id === tagId)) {
                const idx = activeTagFilters.indexOf(tagId);
                if (idx !== -1) {
                    activeTagFilters.splice(idx, 1);
                    updateActiveTagsDisplay();
                }
            }
        }
        // Re-render the card's pills in place; reload when the change moved the
        // clip out of the view (or the view cannot be patched).
        if (!(typeof refreshClipInPlace === 'function' && await refreshClipInPlace(clipId))) {
            await loadClips();
        }
    } finally {
        clipTagToggleInFlight = false;
        tagPopoverList?.removeAttribute('aria-busy');
    }
    await refreshOpenTagPopover(clipId, tagId);
}

// Redraw the open single-clip popover after a change and keep the keyboard
// where it was: on the tag just toggled, else the first one, else the
// new-tag field. Closes it when the clip's card is gone.
async function refreshOpenTagPopover(clipId, focusTagId) {
    if (tagPopover.classList.contains('hidden') || tagPopoverMode !== 'single'
        || Number(currentTaggingClipId) !== Number(clipId)) return;
    const card = document.querySelector(`#gallery > li[data-id="${Number(clipId)}"]`);
    if (!card) {
        closeTagPopover();
        return;
    }
    const focusWasInside = tagPopover.contains(document.activeElement) || document.activeElement === document.body;
    // Typing names one after another: the field keeps the keyboard.
    const inField = document.activeElement === createTagInput;
    await renderTagPopoverList(clipId);
    if (!focusWasInside || inField) return;
    const target = (focusTagId != null && tagPopoverList.querySelector(`input[data-tag-id="${Number(focusTagId)}"]`))
        || tagPopoverList.querySelector('input') || createTagInput;
    target?.focus();
}

async function handleBulkTagToggle(tagId, add) {
    const ids = Array.from(selectedIds);
    if (add) {
        await bulkAddTag(ids, tagId);
    } else {
        await bulkRemoveTag(ids, tagId);
        // Reload tags in case the tag was auto-deleted (no more clips)
        await loadTags();
        // Remove from active filters if it no longer exists
        if (!allTags.find(t => t.id === tagId)) {
            const idx = activeTagFilters.indexOf(tagId);
            if (idx !== -1) {
                activeTagFilters.splice(idx, 1);
                updateActiveTagsDisplay();
            }
        }
    }
    loadClips();
    closeTagPopover();
}

// Validate tag name and show error if invalid
function validateTagName(name) {
    if (!name || name.trim() === '') {
        showToast('Tag name cannot be empty.');
        return false;
    }
    if (name.length > MAX_TAG_NAME_LENGTH) {
        showToast(`Tag name too long (max ${MAX_TAG_NAME_LENGTH} characters).`);
        return false;
    }
    return true;
}

// Create new tag from popover
if (createTagBtn) {
    createTagBtn.addEventListener('click', async () => {
        const name = createTagInput.value.trim();
        if (!validateTagName(name)) return;

        // The field doubles as the list's filter, so the name typed is often
        // a tag that exists. That used to fail as a duplicate; it now sets
        // that tag, as ticking its row would.
        const existing = allTags.find(t => t.name === name);
        if (existing) {
            // Left as typed while another change is still landing.
            if (tagPopoverMode !== 'bulk' && (!currentTaggingClipId || clipTagToggleInFlight)) return;
            createTagInput.value = '';
            filterTagRows(tagPopoverList, '');
            if (tagPopoverMode === 'bulk') {
                await handleBulkTagToggle(existing.id, true);
            } else {
                await handleClipTagToggle(currentTaggingClipId, existing.id, true);
            }
            return;
        }

        const tag = await createTag(name);
        if (tag) {
            createTagInput.value = '';
            await loadTags();

            // If in single mode, add to the clip
            if (tagPopoverMode === 'single' && currentTaggingClipId) {
                const clipId = currentTaggingClipId;
                await addTagToClip(clipId, tag.id);
                if (!(typeof refreshClipInPlace === 'function' && await refreshClipInPlace(clipId))) {
                    await loadClips();
                }
                // Stays open, like a tick: the new tag shows as set.
                await refreshOpenTagPopover(clipId, tag.id);
                return;
            } else if (tagPopoverMode === 'bulk') {
                await bulkAddTag(Array.from(selectedIds), tag.id);
                loadClips();
            }

            closeTagPopover();
        }
    });
}

if (createTagInput) {
    createTagInput.addEventListener('input', () => filterTagRows(tagPopoverList, createTagInput.value));
    createTagInput.addEventListener('keydown', (e) => {
        if (e.key === 'Enter') {
            e.preventDefault();
            createTagBtn.click();
        }
    });
}

// Close popover when clicking outside
document.addEventListener('click', (e) => {
    if (tagPopover && !tagPopover.classList.contains('hidden')) {
        if (!tagPopover.contains(e.target) && !e.target.closest('[data-tag-btn]')) {
            closeTagPopover();
        }
    }
});

// Bulk tag button
if (bulkTagBtn) {
    bulkTagBtn.addEventListener('click', (e) => {
        e.stopPropagation();
        openBulkTagPopover(bulkTagBtn);
    });
}

// --- Tag Pills on Cards ---

function renderCardTags(card, tags) {
    // Store tags on card for later reference
    card.clipTags = tags || [];

    // Find or create tags container
    let tagsContainer = card.querySelector('.clip-tags');
    if (!tagsContainer) {
        tagsContainer = document.createElement('div');
        tagsContainer.className = 'clip-tags flex flex-wrap gap-1 px-2 pb-2';
        // Insert before the action buttons row
        const footer = card.querySelector('.clip-card-footer');
        if (footer) {
            card.insertBefore(tagsContainer, footer);
        } else {
            card.appendChild(tagsContainer);
        }
    }

    tagsContainer.innerHTML = '';

    if (!tags || tags.length === 0) {
        tagsContainer.classList.add('hidden');
        return;
    }

    tagsContainer.classList.remove('hidden');

    // Show max 3 tags, then +N
    const maxVisible = 3;
    const visibleTags = tags.slice(0, maxVisible);
    const overflow = tags.length - maxVisible;

    visibleTags.forEach(tag => {
        const pill = document.createElement('button');
        const showFullPath = tag.name.includes('/');
        pill.className = 'inline-flex max-w-full items-center overflow-hidden text-ellipsis whitespace-nowrap px-1.5 py-0.5 rounded text-[9px] font-medium text-white hover:opacity-80 transition-opacity';
        pill.style.backgroundColor = tag.color;
        pill.textContent = showFullPath ? tag.name : getShortTagName(tag.name);
        pill.dataset.testid = `tag-pill-${tag.name}`;
        pill.title = tag.name;

        // Click to filter by this tag
        pill.addEventListener('click', (e) => {
            e.stopPropagation();
            if (!activeTagFilters.includes(tag.id)) {
                toggleTagFilter(tag.id);
            }
        });

        tagsContainer.appendChild(pill);
    });

    if (overflow > 0) {
        const more = document.createElement('span');
        more.className = 'text-[9px] text-stone-400';
        more.textContent = `+${overflow}`;
        tagsContainer.appendChild(more);
    }
}

// tag:updated, tag:deleted and tag:merged arrive one per tag, so a bulk move
// that empties N folders, or a subtree rename, fires a burst. Each used to
// cost a tag reload plus a full gallery reload or navigation; now a burst is
// queued on a short timer (like tag:created) and resolved with one loadTags
// and one final gallery action. The returned promise settles once the batch
// holding this event has been handled.
//
// Batches never overlap: a flush that finds one running leaves its events
// queued, and the running batch takes them in (see applyTagReferenceEvents)
// or, failing that, flushes them when it ends. Two batches resolved side by
// side would each read a tag list already reflecting the other's deletes, and
// the first would normalize away the folder the second needs to recover from.
const TAG_REF_DEBOUNCE_MS = 50;
const TAG_REF_MAX_WAIT_MS = 500;
// How many times one batch re-reads the tags to take in events that arrived
// while it was reading; a steady stream past this goes to the next batch.
const TAG_REF_MAX_ABSORB = 10;
let tagRefQueue = [];
let tagRefTimer = null;
let tagRefFirstAt = 0;
let tagRefWaiters = [];
let tagRefRunning = false;

window.handleTagReferenceEvent = function(eventName, payload) {
    tagRefQueue.push({ eventName, payload });
    const now = Date.now();
    if (!tagRefFirstAt) tagRefFirstAt = now;
    clearTimeout(tagRefTimer);
    const wait = Math.min(TAG_REF_DEBOUNCE_MS, Math.max(0, tagRefFirstAt + TAG_REF_MAX_WAIT_MS - now));
    tagRefTimer = setTimeout(flushTagReferenceEvents, wait);
    return new Promise((resolve) => tagRefWaiters.push(resolve));
};

async function flushTagReferenceEvents() {
    tagRefTimer = null;
    if (tagRefRunning) return; // the running batch takes these, or re-flushes
    tagRefRunning = true;
    const events = [];
    const waiters = [];
    // Move everything queued so far into this batch.
    const takeQueued = () => {
        const taken = tagRefQueue;
        events.push(...taken);
        waiters.push(...tagRefWaiters);
        tagRefQueue = [];
        tagRefWaiters = [];
        clearTimeout(tagRefTimer);
        tagRefTimer = null;
        tagRefFirstAt = 0;
        return taken.length;
    };
    takeQueued();
    try {
        await applyTagReferenceEvents(events, takeQueued);
    } catch (err) {
        console.error('Failed to apply tag changes:', err);
    } finally {
        tagRefRunning = false;
        waiters.forEach(resolve => resolve());
        if (tagRefQueue.length > 0 && !tagRefTimer) {
            tagRefTimer = setTimeout(flushTagReferenceEvents, 0);
        }
    }
}

// Resolve one burst of tag reference events, in arrival order, against the
// tag list as it stands after all of them. Only the last gallery action
// matters (each reload or navigation supersedes the one before), so the
// events update where the viewer should end up and one action runs at the end.
//
// takeQueued (optional) moves events that arrived during the tag reload into
// `events`. They are taken in and the tags re-read until a read finishes with
// nothing new, so every event in the batch arrived before the tag list it is
// resolved against was read: that list already reflects all of them.
async function applyTagReferenceEvents(events, takeQueued) {
    if (events.length === 0) return;
    // Always reload the tag list first so subsequent lookups use fresh data.
    if (typeof loadTags === 'function') {
        await loadTags();
        for (let i = 0; takeQueued && i < TAG_REF_MAX_ABSORB && takeQueued() > 0; i++) {
            await loadTags();
        }
    }
    const validIDs = new Set(allTags.map(t => t.id));

    // The folder being viewed is the deepest active filter. Read it before
    // normalization, which drops a deleted tag's ID. Deriving it (rather than
    // tracking it separately) keeps it right however the user left a folder:
    // home icon, breadcrumb, "Clear all", or the filter dropdown.
    let currentFolderTagID = (typeof isFolderMode === 'function' && isFolderMode() && activeTagFilters.length > 0)
        ? activeTagFilters[activeTagFilters.length - 1]
        : null;

    // Build substitution map for merges: source_id -> dest_id. Chained merges
    // (a into b, then b into c) resolve to the final destination.
    const substitutions = new Map();
    for (const { eventName, payload } of events) {
        if (eventName === 'tag:merged'
            && payload && typeof payload.source_id === 'number'
            && typeof payload.dest_id === 'number') {
            for (const [src, dst] of substitutions) {
                if (dst === payload.source_id) substitutions.set(src, payload.dest_id);
            }
            substitutions.set(payload.source_id, payload.dest_id);
        }
    }

    // (1) Normalize activeTagFilters in BOTH folder-mode and non-folder-mode.
    if (typeof window.normalizeActiveTagFilters === 'function') {
        window.normalizeActiveTagFilters(validIDs, substitutions);
    }

    // (2) Remap currentFolderTagID for merge-source before lookup.
    if (substitutions.has(currentFolderTagID)) {
        currentFolderTagID = substitutions.get(currentFolderTagID);
    }

    const reload = () => { if (typeof loadClips === 'function') loadClips(); };

    if (currentFolderTagID == null) {
        reload();
        return;
    }

    const current = allTags.find(t => t.id === currentFolderTagID);
    if (current) {
        // Tag still exists (rename, or merge destination after remap) —
        // re-navigate to its current path (name may have changed).
        if (typeof navigateToFolder === 'function') {
            navigateToFolder(current.id);
        }
        return;
    }

    // currentFolderTagID does not resolve to any live tag. Only tag:deleted
    // can genuinely remove an ID — for rename/merge, an unresolvable ID is
    // stale state, not a deletion. Just reload so a rename doesn't
    // accidentally kick the user out of folder mode.
    const deletes = events.filter(e => e.eventName === 'tag:deleted');
    if (deletes.length === 0) {
        reload();
        return;
    }

    // Deletion recovery. Prefer the event that deleted the viewed folder;
    // without one (an id we cannot match), fall back to the first delete,
    // which is what handling the events one at a time would have used. Walk
    // up from its parent to the nearest ancestor still alive: with the whole
    // burst applied, a parent deleted later in the same burst is already gone,
    // and the one-at-a-time handling would have stepped through it anyway.
    const deleted = deletes.find(e => e.payload && e.payload.id === currentFolderTagID) || deletes[0];
    const payload = deleted.payload;
    const deletedName = payload && (payload.name || payload.old_name);
    let parentName = deletedName ? getParentTagName(deletedName) : '';
    let parent = null;
    while (parentName && !parent) {
        parent = allTags.find(t => t.name === parentName) || null;
        if (!parent) parentName = getParentTagName(parentName);
    }
    const autoDeleted = !!(payload && payload.auto);
    if (parent && typeof navigateToFolder === 'function') {
        navigateToFolder(parent.id);
    } else if (autoDeleted && typeof navigateToFolderRoot === 'function') {
        // An emptied folder the backend cleaned up on its own (typically the
        // user just dragged its last clip to Home): the user is still working
        // in folder mode, so land on the folder root instead of leaving it.
        navigateToFolderRoot();
    } else if (typeof toggleFolderMode === 'function' && typeof isFolderMode === 'function' && isFolderMode()) {
        // Exit folder mode by toggling it off.
        toggleFolderMode();
    } else {
        reload();
    }
}
