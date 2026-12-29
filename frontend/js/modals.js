// --- Plugin Menu in Lightbox ---

// Render single trigger button for plugin actions in lightbox
async function renderLightboxPluginButtons(clip) {
    const container = document.getElementById('lightbox-plugin-actions');
    if (!container) return;

    container.innerHTML = '';

    if (!pluginUIActions || !pluginUIActions.lightbox_buttons || pluginUIActions.lightbox_buttons.length === 0) {
        container.classList.add('hidden');
        return;
    }

    const actions = clip
        ? pluginUIActions.lightbox_buttons.filter(action => shouldShowPluginAction(action, clip))
        : pluginUIActions.lightbox_buttons;

    if (actions.length === 0) {
        container.classList.add('hidden');
        return;
    }

    // Determine trigger label: plugin name if single plugin, "Plugins" if multiple
    const pluginNames = new Set(actions.map(a => a.plugin_name).filter(Boolean));
    const triggerLabel = pluginNames.size === 1 ? [...pluginNames][0] : 'Plugins';

    const btn = document.createElement('button');
    btn.className = 'lightbox-plugin-trigger';
    btn.id = 'lightbox-plugin-menu-trigger';
    btn.setAttribute('aria-expanded', 'false');
    btn.setAttribute('aria-haspopup', 'true');
    btn.setAttribute('aria-controls', 'lightbox-plugin-menu');

    const chevronSvg = '<svg fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" d="M4.5 15.75l7.5-7.5 7.5 7.5"/></svg>';
    btn.innerHTML = `<span>${escapeHTML(triggerLabel)}</span>${chevronSvg}`;
    btn.setAttribute('title', 'Run plugin actions on this clip');

    btn.addEventListener('click', (e) => {
        e.stopPropagation();
        const menu = document.getElementById('lightbox-plugin-menu');
        if (menu) {
            closeLightboxPluginMenu();
        } else {
            openLightboxPluginMenu(btn, actions, clip);
        }
    });

    container.appendChild(btn);
    container.classList.remove('hidden');
}

function openLightboxPluginMenu(trigger, actions, clip) {
    // Remove any existing menu
    closeLightboxPluginMenu(true);

    const menu = document.createElement('div');
    menu.id = 'lightbox-plugin-menu';
    menu.className = 'lightbox-plugin-menu';
    menu.setAttribute('role', 'menu');
    menu.setAttribute('aria-label', 'Plugin actions');
    // Keys typed with focus in the menu are the menu's: without this the
    // viewer's single-letter shortcuts (archive, delete, edit) act behind it.
    menu.setAttribute('data-owns-keys', '');

    // Group actions by plugin_name
    const grouped = new Map();
    for (const action of actions) {
        const name = action.plugin_name || 'Plugin';
        if (!grouped.has(name)) grouped.set(name, []);
        grouped.get(name).push(action);
    }

    const showHeaders = grouped.size > 1;
    let isFirst = true;

    for (const [pluginName, pluginActions] of grouped) {
        if (showHeaders) {
            if (!isFirst) {
                const divider = document.createElement('div');
                divider.className = 'lightbox-plugin-menu-divider';
                menu.appendChild(divider);
            }
            const header = document.createElement('div');
            header.className = 'lightbox-plugin-menu-header';
            header.textContent = pluginName;
            menu.appendChild(header);
        }

        for (const action of pluginActions) {
            const item = document.createElement('button');
            item.className = 'lightbox-plugin-menu-item';
            item.setAttribute('role', 'menuitem');
            item.dataset.pluginId = action.plugin_id;
            item.dataset.actionId = action.id;

            const icon = action.icon ? (getPluginIcon(action.icon) || '') : '';
            item.innerHTML = `${icon}<span>${escapeHTML(action.label)}</span>`;

            item.addEventListener('click', (e) => {
                e.stopPropagation();
                closeLightboxPluginMenu(true);
                handleLightboxPluginAction(action, clip);
            });

            menu.appendChild(item);
        }

        isFirst = false;
    }

    lightbox.appendChild(menu);
    positionLightboxPopupMenu(menu, trigger);
    setupLightboxPluginMenuKeyboard(menu);

    // Animate in
    requestAnimationFrame(() => {
        menu.classList.add('active');
    });

    trigger.setAttribute('aria-expanded', 'true');
}

function positionLightboxPopupMenu(menu, trigger) {
    const triggerRect = trigger.getBoundingClientRect();
    const menuRect = menu.getBoundingClientRect();
    const gap = 8;

    let top = triggerRect.top - menuRect.height - gap;
    let left = triggerRect.left;

    // Fall back to below if not enough space above
    if (top < 8) {
        top = triggerRect.bottom + gap;
    }

    // Clamp horizontal to viewport
    if (left + menuRect.width > window.innerWidth - 8) {
        left = window.innerWidth - menuRect.width - 8;
    }
    if (left < 8) {
        left = 8;
    }

    // Clamp vertical to viewport
    if (top + menuRect.height > window.innerHeight - 8) {
        top = window.innerHeight - menuRect.height - 8;
    }
    if (top < 8) {
        top = 8;
    }

    menu.style.top = `${top}px`;
    menu.style.left = `${left}px`;
}

function setupLightboxPluginMenuKeyboard(menu) {
    const items = menu.querySelectorAll('.lightbox-plugin-menu-item');
    if (items.length === 0) return;

    menu.addEventListener('keydown', (e) => {
        const focused = document.activeElement;
        const itemArray = Array.from(items);
        const idx = itemArray.indexOf(focused);

        if (e.key === 'ArrowDown') {
            e.preventDefault();
            const next = idx < itemArray.length - 1 ? idx + 1 : 0;
            itemArray[next].focus();
        } else if (e.key === 'ArrowUp') {
            e.preventDefault();
            const prev = idx > 0 ? idx - 1 : itemArray.length - 1;
            itemArray[prev].focus();
        } else if (e.key === 'Escape') {
            e.preventDefault();
            e.stopPropagation();
            closeLightboxPluginMenu(true);
            document.getElementById('lightbox-plugin-menu-trigger')?.focus();
        } else if (e.key === 'Tab') {
            e.preventDefault();
            closeLightboxPluginMenu(true);
            document.getElementById('lightbox-plugin-menu-trigger')?.focus();
        }
    });

    // Focus first item
    items[0].focus();
}

function closeLightboxPluginMenu() {
    const menu = document.getElementById('lightbox-plugin-menu');
    if (!menu) return;

    document.getElementById('lightbox-plugin-menu-trigger')?.setAttribute('aria-expanded', 'false');
    menu.remove();
}

async function handleLightboxPluginAction(action, clip) {
    if (!clip) return;
    if (action.options?.length > 0) {
        openPluginOptionsDialog(action, [clip.id]);
    } else {
        await executePluginAction(action.plugin_id, action.id, [clip.id], {}, action.async);
    }
}

// --- File Actions Menu in Lightbox ---

function renderLightboxFileActions(clip) {
    const container = document.getElementById('lightbox-file-actions');
    if (!container) return;

    // Moving to another clip rebuilds the trigger. If it held focus (the
    // confirm dialog of a delete hands focus back to it), the new one takes
    // it, or focus falls to <body> and out of the viewer's focus trap.
    const hadFocus = container.contains(document.activeElement);
    container.innerHTML = '';
    if (!clip) return;

    const btn = document.createElement('button');
    btn.className = 'lightbox-file-trigger';
    btn.id = 'lightbox-file-menu-trigger';
    btn.setAttribute('aria-expanded', 'false');
    btn.setAttribute('aria-haspopup', 'true');
    btn.setAttribute('aria-controls', 'lightbox-file-menu');

    // Three-dot icon + "Actions" label
    const dotsSvg = '<svg fill="currentColor" viewBox="0 0 24 24"><circle cx="12" cy="5" r="1.5"/><circle cx="12" cy="12" r="1.5"/><circle cx="12" cy="19" r="1.5"/></svg>';
    btn.innerHTML = `${dotsSvg}<span>Actions</span>`;
    btn.setAttribute('title', 'File operations and management');

    btn.addEventListener('click', (e) => {
        e.stopPropagation();
        if (ContextMenu.isOpen()) {
            closeLightboxFileMenu();
        } else {
            openLightboxFileMenu(btn, clip);
        }
    });

    container.appendChild(btn);
    if (hadFocus) btn.focus();
}

// `anchor` defaults to the trigger button; right-clicking the image passes a
// pointer rect so the menu opens at the cursor instead of at the Actions button.
function openLightboxFileMenu(trigger, clip, anchor = trigger) {
    if (!clip || !anchor) return;

    // buildMenuItemList is shared with the card menu — the lightbox intentionally
    // shows the full set of actions (metadata, expiration, merge, etc.) for parity.
    const items = buildMenuItemList(clip);
    ContextMenu.open(items, clip.id, anchor, (action, clipId, item) => {
        if (action === 'plugin') {
            handlePluginCardAction({
                action: 'plugin',
                pluginId: item.dataset.pluginId,
                actionId: item.dataset.actionId,
                clipId: clipId,
                hasOptions: item.dataset.hasOptions,
            });
        } else if (action === 'open-with-app') {
            openClipWithListedApp(clip.id, item.dataset.appPath);
        } else {
            handleLightboxFileAction(action, clip);
        }
    }, {
        portalRoot: lightbox,
        menuId: 'lightbox-file-menu',
        ariaLabel: 'File actions',
    });
}

function closeLightboxFileMenu() {
    ContextMenu.close();
}

async function handleLightboxFileAction(action, clip) {
    if (!clip) return;

    switch (action) {
        case 'open':
            try {
                await window.go.main.App.OpenClipWithDefaultApp(clip.id);
            } catch (err) {
                toastError('Failed to open clip', err);
            }
            break;
        case 'open-with':
            try {
                if (await window.go.main.App.SupportsNativeOpenWith()) {
                    await window.go.main.App.OpenClipWithDialog(clip.id);
                    break;
                }
                const appPath = await window.go.main.App.ChooseApplication();
                if (appPath) {
                    await window.go.main.App.OpenClipWithApp(clip.id, appPath);
                }
            } catch (err) {
                toastError('Failed to open clip', err);
            }
            break;
        case 'copy-path':
            saveTempFile(clip.id);
            break;
        case 'copy-public-link':
            createAndCopyPublicLink(clip.id);
            break;
        case 'copy-file':
            copyFileToClipboard(clip.id);
            break;
        case 'copy-as':
            PasteAs.gallery([clip.id]);
            break;
        case 'copy-contents':
            copyClipContents(clip.id);
            break;
        case 'copy-rich-text':
            copyClipAsRichText(clip.id);
            break;
        case 'copy-link':
            copyClipLink(clip.id);
            break;
        case 'save-file':
            saveClipToFile(clip.id);
            break;
        case 'edit':
            window.LightboxController.close();
            // Explicit Edit entry point: never lands in Preview.
            openEditor(clip.id, { initialMode: 'edit' });
            break;
        case 'tags': {
            const trigger = document.getElementById('lightbox-file-menu-trigger');
            openTagPopover(clip.id, trigger);
            break;
        }
        case 'metadata':
            openMetadataModal(clip.id, {
                filename: clip.filename || '',
                content_type: clip.content_type || '',
                size: clip.size || 0,
                created_at: clip.created_at || '',
            });
            break;
        case 'set-expiration': {
            const trigger = document.getElementById('lightbox-file-menu-trigger');
            openExpirationPopover(clip.id, trigger);
            break;
        }
        case 'cancel-expiration':
            cancelExpiration(clip.id);
            break;
        // Archive and delete leave the viewer open: once the card is gone the
        // gallery hands the viewer its new list, and it moves to the next clip
        // (or closes after the last). A cancelled delete keeps your place.
        case 'archive':
            closeStandaloneLightbox(clip);
            toggleArchiveClip(clip.id);
            break;
        case 'merge-duplicates':
            try {
                await window.go.main.App.MergeDuplicates(clip.id);
                showToast('Merged duplicates.', 'success');
                loadClips();
            } catch (err) {
                showToast('Failed to merge duplicates.', 'error');
            }
            break;
        case 'rename':
            renameClip(clip.id);
            break;
        case 'delete':
            closeStandaloneLightbox(clip);
            deleteClip(clip.id, clip.filename);
            break;
    }
}

// A viewer opened on a clip that is not one of the gallery's cards (an image
// referenced from Markdown, a link to a clip on an unloaded page or behind the
// search filter) has nothing to move on to: after the action the gallery would
// hand it its own list and it would show a clip the user never opened. That
// viewer closes first, as every viewer used to.
function closeStandaloneLightbox(clip) {
    const inGallery = getVisibleMediaClips().some(c => Number(c.id) === Number(clip.id));
    if (!inGallery) window.LightboxController.close();
}

// --- Image comparison ---

const comparisonModal = document.getElementById('comparison-modal');
const comparisonFocus = createModalFocus(comparisonModal);
const comparisonClose = document.getElementById('comparison-close');
const comparisonWorkspace = document.getElementById('comparison-workspace');
const comparisonStatus = document.getElementById('comparison-status');
const comparisonNotice = document.getElementById('comparison-notice');
const comparisonInfo = document.getElementById('comparison-image-info');
let comparisonSession = null;
let comparisonBundle = null;

// Keep the local bundle off the gallery's startup path. An interrupted first
// load can be retried by opening Compare again.
function loadComparisonBundle() {
    if (customElements.get('y11n-image-compare')) return;
    if (!comparisonBundle) {
        comparisonBundle = new Promise((resolve, reject) => {
            const script = document.createElement('script');
            script.src = 'dist/image-compare.bundle.js';
            script.onload = script.onerror = () => {
                script.remove();
                if (customElements.get('y11n-image-compare')) resolve();
                else {
                    comparisonBundle = null;
                    reject(new Error('Could not load the image viewer.'));
                }
            };
            document.head.append(script);
        });
    }
    return comparisonBundle;
}

async function comparisonImageSource(id) {
    const url = await getImageDataUrl(id);
    if (!url.startsWith('data:')) return url; // Keep authenticated preview URLs intact.
    // The viewer includes each src in its render keys. Decode desktop data
    // URLs locally once so pan and Gain don't serialize megabytes per frame.
    return (await fetch(url)).blob();
}

// A late animation check can replace a scaled frame with the full image.
// y11n doesn't publish another result if the percentage and details match.
const comparisonFrameObserver = new MutationObserver(updateComparisonNotice);

function updateComparisonNotice() {
    comparisonFrameObserver.disconnect();
    const viewer = comparisonSession?.viewer;
    const result = viewer?.diffSummary;
    // In y11n 0.4.1, sampled only describes the measurement grid. The
    // displayed still-frame canvas records any earlier reduction separately.
    let reduced = false;
    if (viewer?.mode === 'difference' && result?.status === 'ready' && !result.sampled) {
        for (const frame of viewer.shadowRoot.querySelectorAll('canvas[role="img"]:not([hidden])')) {
            if (frame.width < Number(frame.dataset.naturalWidth) || frame.height < Number(frame.dataset.naturalHeight)) {
                reduced = true;
                comparisonFrameObserver.observe(frame, { attributeFilter: ['hidden'] });
            }
        }
    }
    comparisonNotice.textContent = reduced
        ? 'Diff uses a scaled-down frozen frame. Fine details may be missed.'
        : '';
}

// y11n measures SVGs at their displayed scale. When the result wraps to a
// new line, Fit changes and y11n hides the result to measure again. Reserve
// that space while it is hidden or the two layouts alternate indefinitely.
function stabilizeSvgComparison(viewer) {
    const controls = viewer.shadowRoot.querySelector('[part~="controls"]');
    const details = viewer.shadowRoot.querySelector('[part~="diff-details"]');
    let height = 0;
    new MutationObserver(() => {
        if (viewer.mode !== 'difference') return;
        if (details.hidden) {
            viewer.style.setProperty('--comparison-controls-height', height + 'px');
        } else {
            viewer.style.removeProperty('--comparison-controls-height');
            height = controls.getBoundingClientRect().height;
        }
    }).observe(details, { attributeFilter: ['hidden', 'open'] });
}

function populateComparison(viewer, clips, urls) {
    viewer.addEventListener('y11n-diff-change', updateComparisonNotice);
    viewer.addEventListener('y11n-mode-change', updateComparisonNotice);
    const hasSvg = clips.some(clip => clip.content_type.toLowerCase().startsWith('image/svg+xml'));
    if (hasSvg) {
        viewer.setAttribute('data-has-svg', '');
        stabilizeSvgComparison(viewer);
    }

    // Older webviews don't expose :state(loading). Track the displayed
    // images, since a slotted input can finish before its viewer image.
    const pending = new Set(clips.keys());
    const settleImage = index => {
        if (!pending.delete(index) || pending.size) return;
        // The capture listener runs before y11n reads the SVG dimensions.
        // Keep the workspace hidden through that read.
        requestAnimationFrame(() => {
            if (!pending.size) viewer.removeAttribute('data-loading');
        });
    };
    viewer.addEventListener('y11n-warning', ({ detail }) => {
        if (detail.code === 'IMAGE_LOAD_ERROR') settleImage(detail.imageIndex);
    });
    viewer.addEventListener('y11n-retry', ({ detail }) => {
        // Hiding the SVG workspace also hides y11n's retry focus target.
        if (hasSvg && document.activeElement === viewer) comparisonClose.focus();
        pending.add(detail.index);
        viewer.setAttribute('data-loading', '');
    });

    const names = clips.map((clip, i) => clip.filename || `Image ${i + 1}`);
    const labels = names.map(name => {
        const chars = Array.from(name);
        return chars.length > 24 ? `${chars.slice(0, 14).join('')}…${chars.slice(-8).join('')}` : name;
    });
    // Keep near-duplicate filenames distinguishable even in a narrow header.
    const similar = labels[0].slice(0, 12) === labels[1].slice(0, 12);
    const entries = clips.map((clip, index) => {
        const name = names[index];
        const prefix = similar ? `${index + 1} · ` : '';
        const img = new Image();
        img.alt = prefix + name;
        img.dataset.label = prefix + labels[index];

        const entry = document.createElement('div');
        const filename = document.createElement('span');
        filename.textContent = prefix + name;
        filename.title = name;
        const info = document.createElement('span');
        const type = getFriendlyFileType(clip.content_type, name);
        const size = formatFileSize(clip.size);
        info.textContent = `${type} · ${size}`;
        const showDimensions = ({ target }) => {
            if (target.src !== img.src || !target.naturalWidth) return;
            if (target !== img) settleImage(index);
            info.textContent = `${target.naturalWidth}×${target.naturalHeight} · ${type} · ${size}`;
        };
        img.onload = showDimensions;
        // Retry reloads the displayed image, leaving its slotted input in
        // the failed state. Use the same successful load for the header.
        viewer.shadowRoot?.addEventListener('load', showDimensions, true);
        entry.append(filename, info);
        img.src = urls[index];
        viewer.append(img);
        return entry;
    });

    comparisonInfo.replaceChildren(...entries);
    viewer.addEventListener('y11n-selection-change', ({ detail }) => {
        // Toggle's displayed image can change without changing the base.
        if (viewer === comparisonSession?.viewer) {
            comparisonInfo.replaceChildren(entries[detail.baseIndex], entries[1 - detail.baseIndex]);
        }
    });
}

async function openComparisonModal(opener) {
    if (!canCompareBulkSelection() || comparisonSession) return;
    const clips = Array.from(selectedIds, id => renderedClipsById.get(id));
    // Closing while the script or images are in flight must never let their
    // completion replace a subsequent pair.
    const session = { viewer: null, pendingMode: null, objectURLs: [] };
    comparisonSession = session;
    comparisonStatus.textContent = 'Loading images…';
    comparisonModal.removeAttribute('inert');
    comparisonModal.classList.add('active');
    comparisonFocus.open(comparisonClose, opener);
    try {
        const [, sources] = await Promise.all([
            loadComparisonBundle(),
            Promise.all(clips.map(clip => comparisonImageSource(clip.id))),
        ]);
        if (session !== comparisonSession) return;
        // Only a live session can allocate object URLs. Closing while either
        // image is loading leaves nothing to revoke later.
        const urls = sources.map(source => {
            if (typeof source === 'string') return source;
            const url = URL.createObjectURL(source);
            session.objectURLs.push(url);
            return url;
        });
        // WebKit can leave a detached template instance unupgraded if it was
        // imported before the custom element was registered.
        const template = document.getElementById('comparison-template');
        const viewer = document.importNode(template.content.firstElementChild, true);
        session.viewer = viewer;
        if (session.pendingMode) viewer.mode = session.pendingMode;
        populateComparison(viewer, clips, urls);
        comparisonWorkspace.prepend(viewer);
    } catch (error) {
        if (session !== comparisonSession) return;
        comparisonStatus.textContent = 'Could not compare images. ' + errText(error);
    }
}

function closeComparisonModal() {
    comparisonModal.classList.remove('active');
    comparisonModal.setAttribute('inert', '');
    comparisonFrameObserver.disconnect();
    const session = comparisonSession;
    comparisonSession = null;
    if (session?.viewer) {
        session.viewer.remove();
        // Detaching alone lets a pending Retry start another image load
        // after revalidation. Clearing the pair invalidates that retry.
        session.viewer.images = [];
    }
    for (const url of session?.objectURLs || []) URL.revokeObjectURL(url);
    comparisonStatus.textContent = '';
    comparisonNotice.textContent = '';
    comparisonInfo.replaceChildren();
    comparisonFocus.close();
}

function setComparisonMode(mode) {
    if (!comparisonSession) return;
    if (comparisonSession.viewer) {
        // y11n-mode-change only fires for the viewer's own controls.
        comparisonSession.viewer.mode = mode;
        updateComparisonNotice();
    } else {
        comparisonSession.pendingMode = mode;
    }
}

function adjustComparisonRange(direction) {
    const viewer = comparisonSession?.viewer;
    if (!viewer) return;
    // The component clamps each property to its own allowed range.
    switch (viewer.mode) {
        case 'fade': viewer.fade += direction * 5; break;
        case 'wipe': viewer.wipe += direction * 5; break;
        case 'onion-skin': viewer.onionOpacity += direction * 5; break;
        case 'difference': viewer.diffGain += direction; break;
    }
}

comparisonClose.addEventListener('click', closeComparisonModal);
