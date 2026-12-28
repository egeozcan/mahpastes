// Initialize test helpers early so all scripts can register their helpers
window.__testHelpers = {};

// Keep the document stationary while a modal is open without removing its
// scrollbar. CSS overflow locking replaces the real, custom-styled scrollbar
// with a system-painted gutter in WebKit, which changes both its width and its
// appearance. This interaction lock leaves the scrollbar mounted, allows
// scrolling inside modal content, and restores attempted document movement.
(() => {
    const openModalSelector = '[aria-modal="true"]:not([inert])';
    const scrollableOverflow = new Set(['auto', 'scroll', 'overlay']);
    let documentScrollLocked = false;
    let lockedScrollX = 0;
    let lockedScrollY = 0;
    let lastTouchX = null;
    let lastTouchY = null;

    function syncDocumentScrollLock() {
        const shouldLock = document.querySelector(openModalSelector) !== null;
        if (shouldLock === documentScrollLocked) return;

        documentScrollLocked = shouldLock;
        if (shouldLock) {
            lockedScrollX = window.scrollX;
            lockedScrollY = window.scrollY;
        }
    }

    function canConsumeScroll(element, deltaX, deltaY) {
        if (!(element instanceof HTMLElement)) return false;

        const { overflowX, overflowY } = getComputedStyle(element);
        if (deltaY && scrollableOverflow.has(overflowY) && element.scrollHeight > element.clientHeight) {
            if (deltaY < 0 && element.scrollTop > 0) return true;
            if (deltaY > 0 && element.scrollTop + element.clientHeight < element.scrollHeight - 1) {
                return true;
            }
        }

        if (deltaX && scrollableOverflow.has(overflowX) && element.scrollWidth > element.clientWidth) {
            if (deltaX < 0 && element.scrollLeft > 0) return true;
            if (deltaX > 0 && element.scrollLeft + element.clientWidth < element.scrollWidth - 1) {
                return true;
            }
        }
        return false;
    }

    function modalCanConsumeScroll(event, deltaX, deltaY) {
        const modal = event.target.closest?.(openModalSelector);
        if (!modal) return false;

        // The document sees the host as the target for events inside a web
        // component. Its scrollable panels are only on the composed path.
        for (const element of event.composedPath()) {
            if (canConsumeScroll(element, deltaX, deltaY)) return true;
            if (element === modal) break;
        }
        return false;
    }

    window.addEventListener('scroll', () => {
        if (!documentScrollLocked) return;
        if (window.scrollX === lockedScrollX && window.scrollY === lockedScrollY) return;
        window.scrollTo(lockedScrollX, lockedScrollY);
    }, { passive: true });

    document.addEventListener('wheel', (event) => {
        if (!documentScrollLocked || modalCanConsumeScroll(event, event.deltaX, event.deltaY)) return;
        event.preventDefault();
    }, { capture: true, passive: false });

    document.addEventListener('touchstart', (event) => {
        const touch = documentScrollLocked && event.touches.length === 1 ? event.touches[0] : null;
        lastTouchX = touch?.clientX ?? null;
        lastTouchY = touch?.clientY ?? null;
    }, { capture: true, passive: true });

    document.addEventListener('touchmove', (event) => {
        if (!documentScrollLocked || lastTouchX === null || lastTouchY === null || event.touches.length !== 1) {
            return;
        }

        const currentTouchX = event.touches[0].clientX;
        const currentTouchY = event.touches[0].clientY;
        const deltaX = lastTouchX - currentTouchX;
        const deltaY = lastTouchY - currentTouchY;
        lastTouchX = currentTouchX;
        lastTouchY = currentTouchY;
        if (!modalCanConsumeScroll(event, deltaX, deltaY)) event.preventDefault();
    }, { capture: true, passive: false });

    const clearTouch = () => {
        lastTouchX = null;
        lastTouchY = null;
    };
    document.addEventListener('touchend', clearTouch, { capture: true, passive: true });
    document.addEventListener('touchcancel', clearTouch, { capture: true, passive: true });

    new MutationObserver(syncDocumentScrollLock).observe(document.body, {
        subtree: true,
        childList: true,
        attributes: true,
        attributeFilter: ['inert'],
    });
    syncDocumentScrollLock();
})();

let confirmCallback = null;
let confirmCancelCallback = null;
// True while the confirmed action is running. The dialog stays up, shows it is
// working, and ignores a second confirm and every way of closing it: those
// used to run the action twice, or fire the caller's cancel callback for an
// action already under way.
let confirmBusy = false;

// The buttons stay focusable while busy (aria-disabled, not disabled), so the
// focus trap still has somewhere to keep the keyboard.
function setConfirmBusy(busy) {
    confirmBusy = busy;
    const yesBtn = document.getElementById('confirm-yes-btn');
    const noBtn = document.getElementById('confirm-no-btn');
    for (const btn of [yesBtn, noBtn]) {
        if (busy) btn.setAttribute('aria-disabled', 'true');
        else btn.removeAttribute('aria-disabled');
        btn.classList.toggle('opacity-50', busy);
        btn.classList.toggle('cursor-wait', busy);
    }
    if (busy) yesBtn.setAttribute('aria-busy', 'true');
    else yesBtn.removeAttribute('aria-busy');
}
let confirmFocusTrapCleanup = null;
let promptCallback = null;
let promptFocusTrapCleanup = null;
// Each dialog remembers its own opener: they stack (a confirm over a prompt),
// and a shared variable would send focus back to the wrong layer.
let confirmOpener = null;
let promptOpener = null;

const CONFIRM_VARIANTS = {
    danger: {
        button: 'bg-red-500 hover:bg-red-600 text-white text-xs font-medium py-2 px-4 rounded-md transition-colors',
        iconCircle: 'flex items-center justify-center w-10 h-10 mx-auto bg-red-50 rounded-full mb-3',
        iconSvg: 'w-5 h-5 text-red-500',
        label: 'Delete',
    },
    primary: {
        button: 'bg-stone-800 hover:bg-stone-700 text-white text-xs font-medium py-2 px-4 rounded-md transition-colors',
        iconCircle: 'flex items-center justify-center w-10 h-10 mx-auto bg-stone-100 rounded-full mb-3',
        iconSvg: 'w-5 h-5 text-stone-600',
        label: 'Confirm',
    },
};

function showConfirmDialog(title, message, callback, cancelCallback, options) {
    const dialog = document.getElementById('confirm-dialog');
    const dialogContent = dialog.querySelector('div');
    const titleEl = document.getElementById('confirm-title');
    const messageEl = document.getElementById('confirm-message');
    const yesBtn = document.getElementById('confirm-yes-btn');
    const iconCircle = document.getElementById('confirm-icon-circle');
    const iconSvg = document.getElementById('confirm-icon-svg');

    const { variant = 'danger', confirmLabel } = options || {};
    const theme = CONFIRM_VARIANTS[variant] || CONFIRM_VARIANTS.danger;
    // A dialog opened from inside a running confirm starts clean.
    setConfirmBusy(false);
    yesBtn.className = theme.button;
    yesBtn.textContent = confirmLabel || theme.label;
    iconCircle.className = theme.iconCircle;
    // SVG elements have a read-only className (SVGAnimatedString) — must use setAttribute.
    iconSvg.setAttribute('class', theme.iconSvg);

    titleEl.textContent = title;
    messageEl.innerHTML = message;
    confirmCallback = callback;
    confirmCancelCallback = cancelCallback || null;

    dialog.removeAttribute('inert');
    dialog.classList.remove('opacity-0', 'pointer-events-none');
    dialog.classList.add('opacity-100');
    dialogContent.classList.remove('scale-95');
    dialogContent.classList.add('scale-100');

    confirmOpener = focusedControl();
    if (confirmFocusTrapCleanup) confirmFocusTrapCleanup();
    confirmFocusTrapCleanup = trapFocus(dialog);
    setTimeout(() => {
        if (!isCoveredByHigherLayer(dialog)) document.getElementById('confirm-no-btn').focus();
    }, 100);
}

function closeConfirmDialog() {
    if (confirmBusy) return;
    const dialog = document.getElementById('confirm-dialog');
    const dialogContent = dialog.querySelector('div');

    if (confirmFocusTrapCleanup) {
        confirmFocusTrapCleanup();
        confirmFocusTrapCleanup = null;
    }
    dialog.classList.remove('opacity-100');
    dialog.classList.add('opacity-0', 'pointer-events-none');
    dialogContent.classList.remove('scale-100');
    dialogContent.classList.add('scale-95');

    const cancelCb = confirmCancelCallback;
    confirmCallback = null;
    confirmCancelCallback = null;
    dialog.setAttribute('inert', '');

    restoreFocus(confirmOpener);
    confirmOpener = null;

    if (cancelCb) cancelCb();
}

function showPromptDialog(title, defaultValue, callback) {
    const dialog = document.getElementById('prompt-dialog');
    const dialogContent = dialog.querySelector('div');
    const titleEl = document.getElementById('prompt-title');
    const input = document.getElementById('prompt-input');

    titleEl.textContent = title;
    input.value = defaultValue || '';
    promptCallback = callback;

    dialog.removeAttribute('inert');
    dialog.classList.remove('opacity-0', 'pointer-events-none');
    dialog.classList.add('opacity-100');
    dialogContent.classList.remove('scale-95');
    dialogContent.classList.add('scale-100');

    promptOpener = focusedControl();
    if (promptFocusTrapCleanup) promptFocusTrapCleanup();
    promptFocusTrapCleanup = trapFocus(dialog);
    setTimeout(() => {
        if (isCoveredByHigherLayer(dialog)) return;
        input.focus();
        input.select();
    }, 100);
}

function closePromptDialog() {
    const dialog = document.getElementById('prompt-dialog');
    const dialogContent = dialog.querySelector('div');

    if (promptFocusTrapCleanup) {
        promptFocusTrapCleanup();
        promptFocusTrapCleanup = null;
    }
    dialog.classList.remove('opacity-100');
    dialog.classList.add('opacity-0', 'pointer-events-none');
    dialogContent.classList.remove('scale-100');
    dialogContent.classList.add('scale-95');
    promptCallback = null;
    dialog.setAttribute('inert', '');

    restoreFocus(promptOpener);
    promptOpener = null;
}

let conflictResolveCallback = null;
let conflictFocusTrapCleanup = null;
let conflictOpener = null;

function showConflictDialog(filenames, onResolve) {
    // A capture from a global shortcut may be running behind another app.
    if (typeof revealWindowForBackgroundInput === 'function') revealWindowForBackgroundInput();
    const dialog = document.getElementById('conflict-dialog');
    const dialogContent = dialog.querySelector('div');
    const messageEl = document.getElementById('conflict-message');
    const fileList = document.getElementById('conflict-file-list');

    messageEl.textContent = `${filenames.length} file${filenames.length === 1 ? '' : 's'} already exist${filenames.length === 1 ? 's' : ''} with different content:`;
    fileList.innerHTML = filenames.map(f => `<li class="truncate">${escapeHTML(f)}</li>`).join('');
    // A second upload while the prompt is open takes over the one dialog there
    // is. Settle the earlier upload as a skip rather than leaving its promise —
    // and every upload queued behind it — pending forever.
    if (conflictResolveCallback) {
        const stale = conflictResolveCallback;
        conflictResolveCallback = null;
        stale('skip');
    }
    conflictResolveCallback = onResolve;

    dialog.removeAttribute('inert');
    dialog.classList.remove('opacity-0', 'pointer-events-none');
    dialog.classList.add('opacity-100');
    dialogContent.classList.remove('scale-95');
    dialogContent.classList.add('scale-100');

    if (!dialog.contains(document.activeElement)) conflictOpener = focusedControl();
    if (conflictFocusTrapCleanup) conflictFocusTrapCleanup();
    conflictFocusTrapCleanup = trapFocus(dialog);
    setTimeout(() => {
        if (!isCoveredByHigherLayer(dialog)) document.getElementById('conflict-skip-btn').focus();
    }, 100);
}

function closeConflictDialog(resolution) {
    const dialog = document.getElementById('conflict-dialog');
    const dialogContent = dialog.querySelector('div');

    if (conflictFocusTrapCleanup) {
        conflictFocusTrapCleanup();
        conflictFocusTrapCleanup = null;
    }
    dialog.classList.remove('opacity-100');
    dialog.classList.add('opacity-0', 'pointer-events-none');
    dialogContent.classList.remove('scale-100');
    dialogContent.classList.add('scale-95');
    dialog.setAttribute('inert', '');

    restoreFocus(conflictOpener);
    conflictOpener = null;

    const cb = conflictResolveCallback;
    conflictResolveCallback = null;
    if (cb) cb(resolution);
}

// A dialog over Compare needs the actual control to restore focus. The
// component host reported by document.activeElement cannot itself take focus.
function focusedControl() {
    const active = document.activeElement;
    return active?.shadowRoot?.activeElement || active;
}

/**
 * Trap Tab/Shift+Tab focus within a container.
 * Returns a cleanup function to remove the listener.
 */
function trapFocus(container) {
    function handler(e) {
        if (e.key !== 'Tab') return;

        // [contenteditable="true"] is what puts CodeMirror in the cycle. It is
        // focusable without a tabindex, so the previous selector — which relied on
        // `textarea` matching the old text editor — would have dropped the editor
        // out of the trap entirely.
        const selector = 'button:not([disabled]):not([tabindex="-1"]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [contenteditable="true"]:not([tabindex="-1"]), [tabindex]:not([tabindex="-1"])';
        // A web component can opt its open shadow tree into the tab order.
        // Query on each Tab because mode changes can replace or hide controls.
        const focusable = Array.from(container.querySelectorAll(selector + ', [data-focus-shadow]'))
            .flatMap(el => el.hasAttribute('data-focus-shadow') && el.shadowRoot
                ? Array.from(el.shadowRoot.querySelectorAll(selector + ', summary'))
                    .filter(child => child.tabIndex >= 0 && !child.matches(':disabled') && !child.closest('[inert]'))
                : el)
            .filter(el => el.offsetParent !== null || el.offsetWidth > 0);
        if (focusable.length === 0) return;

        const first = focusable[0];
        const last = focusable[focusable.length - 1];

        const active = e.composedPath()[0];
        // Clicking a dialog's plain text can focus the container itself.
        if (e.shiftKey && (active === first || active === container)) {
            last.focus();
            e.preventDefault();
        } else if (!e.shiftKey && active === last) {
            first.focus();
            e.preventDefault();
        }
    }

    container.addEventListener('keydown', handler);
    return () => container.removeEventListener('keydown', handler);
}

const FOCUSABLE_SELECTOR = 'input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), button:not([disabled]), [href], [tabindex]:not([tabindex="-1"])';

function firstFocusableIn(container) {
    return Array.from(container.querySelectorAll(FOCUSABLE_SELECTOR))
        .find(el => el.offsetParent !== null || el.getClientRects().length > 0) || null;
}

/**
 * The topmost open layer (dialog or full-screen viewer), if any: a top-level
 * aria-modal element that is not inert, hidden or faded out. Highest z-index
 * wins, later in the DOM on a tie. Elements nested inside another aria-modal
 * are user content, not layers.
 */
function topmostOpenLayer() {
    let top = null;
    let topZ = 0;
    for (const el of document.querySelectorAll('[aria-modal="true"]')) {
        if (el.hasAttribute('inert') || el.classList.contains('hidden') || el.classList.contains('opacity-0')) continue;
        if (el.parentElement?.closest('[aria-modal="true"]')) continue;
        const z = parseInt(getComputedStyle(el).zIndex, 10) || 0;
        if (!top || z >= topZ) {
            top = el;
            topZ = z;
        }
    }
    return top;
}

/**
 * Return focus to the element that opened a layer. When that element is gone
 * or now sits behind an inert layer, focus goes to the topmost layer still
 * open (a list re-rendered inside Plugins detaches its row's button), and only
 * with nothing open to the drawer toggle — so focus never drops to <body>,
 * where keyboard users lose their place, nor lands behind an open modal.
 */
function restoreFocus(opener) {
    const layer = topmostOpenLayer();
    // An opener on the page itself (header, gallery, bottom bar) sits beneath
    // every layer: when one is still open — a plugin result that arrived while
    // a prompt was up — focus goes into that layer, not behind it.
    const host = opener?.getRootNode().host || opener;
    const behindLayer = layer && host && !host.closest?.('[aria-modal="true"]')
        && !!host.closest?.('header, main, footer');
    if (opener && opener !== document.body && opener.isConnected && !host.closest('[inert]') && !behindLayer) {
        opener.focus();
        if (document.activeElement === host) return;
    }
    // A gallery reload while the layer was open replaced the opener's card:
    // land on the same clip's new card rather than out in the header.
    if (!layer && opener && !opener.isConnected) {
        const id = opener.closest?.('li[data-id]')?.dataset.id;
        const card = id && document.querySelector(`#gallery > li[data-id="${CSS.escape(id)}"]`);
        if (card && !card.closest('[inert]')) {
            card.focus();
            return;
        }
    }
    if (layer) {
        (firstFocusableIn(layer) || layer).focus();
        return;
    }
    document.getElementById('drawer-toggle-btn')?.focus();
}

/**
 * Whether a higher layer covers `layer`. A dialog opened asynchronously (a
 * plugin result, an upload conflict) can arrive beneath a prompt or confirm
 * the user is typing in; it must not pull focus out of that dialog.
 */
function isCoveredByHigherLayer(layer) {
    const top = topmostOpenLayer();
    return !!top && top !== layer && !layer.contains(top);
}

/**
 * Focus bookkeeping for a modal: open() remembers the opener, traps Tab inside
 * the modal and moves focus to `initial` (an element, or the first focusable
 * control); close() releases the trap and restores focus to the opener.
 * Re-opening while already open keeps the original opener.
 */
function createModalFocus(modal) {
    let opener = null;
    let releaseTrap = null;

    function firstFocusable() {
        return firstFocusableIn(modal);
    }

    return {
        open(initial, trigger = focusedControl()) {
            if (!releaseTrap) opener = trigger;
            else releaseTrap();
            releaseTrap = trapFocus(modal);
            if (isCoveredByHigherLayer(modal)) return;
            const target = initial || firstFocusable() || modal;
            target.focus();
        },
        close() {
            if (!releaseTrap) return;
            releaseTrap();
            releaseTrap = null;
            const previous = opener;
            opener = null;
            restoreFocus(previous);
        },
        get isOpen() { return releaseTrap !== null; },
    };
}

// showToast shows a transient status message. An optional action
// ({ label, onClick }) adds a button after the message and keeps the toast up
// longer so there is time to reach it.
function showToast(message, type = 'info', action = null) {
    const toast = document.getElementById('toast');

    // Color mapping
    const colors = {
        info: 'bg-stone-800',
        success: 'bg-emerald-600',
        error: 'bg-red-600'
    };

    // Remove any existing color classes
    toast.classList.remove('bg-stone-800', 'bg-emerald-600', 'bg-red-600');

    // Add the appropriate color class
    const colorClass = colors[type] || colors.info;
    toast.classList.add(colorClass);

    const isError = type === 'error';
    // A failure interrupts; everything else is announced when convenient.
    toast.setAttribute('role', isError ? 'alert' : 'status');
    toast.setAttribute('aria-live', isError ? 'assertive' : 'polite');

    toast.textContent = message;
    const hasAction = !!(action && action.label && typeof action.onClick === 'function');
    if (hasAction) {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'pointer-events-auto ml-2 underline underline-offset-2 font-medium hover:opacity-80 transition-opacity';
        btn.dataset.testid = 'toast-action';
        btn.textContent = action.label;
        btn.addEventListener('click', () => {
            if (window.toastTimeout) clearTimeout(window.toastTimeout);
            hideToast();
            action.onClick();
        });
        // The space keeps the announced text from running together
        // ("Clip archived. Undo").
        toast.append(' ', btn);
    }
    if (isError) {
        // Icon only, so the toast's text stays the message.
        const dismiss = document.createElement('button');
        dismiss.type = 'button';
        dismiss.className = 'pointer-events-auto ml-2 align-middle hover:opacity-75 transition-opacity';
        dismiss.dataset.testid = 'toast-dismiss';
        dismiss.setAttribute('aria-label', 'Dismiss');
        dismiss.innerHTML = '<svg class="w-3 h-3 inline" fill="none" stroke="currentColor" stroke-width="1.5" viewBox="0 0 24 24" aria-hidden="true"><path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12"/></svg>';
        dismiss.addEventListener('click', () => {
            if (window.toastTimeout) clearTimeout(window.toastTimeout);
            hideToast();
        });
        toast.appendChild(dismiss);
    }
    toast.classList.remove('translate-x-full', 'opacity-0');
    toast.classList.add('translate-x-0', 'opacity-100');

    if (window.toastTimeout) {
        clearTimeout(window.toastTimeout);
    }

    // An error carries the reason for a failure and is often the only record
    // of it: it stays long enough to read (longer for longer text). A toast
    // with an action stays long enough to reach the button.
    let duration = 3000;
    if (isError) duration = Math.min(12000, Math.max(6000, 3000 + 60 * String(message).length));
    if (hasAction) duration = Math.max(duration, 8000);
    window.toastShownAt = Date.now();
    window.toastTimeout = setTimeout(toastTimerFired, duration);
}

function hideToast() {
    const toast = document.getElementById('toast');
    toast.classList.remove('translate-x-0', 'opacity-100');
    toast.classList.add('translate-x-full', 'opacity-0');
    // A hidden toast keeps no focusable control behind it.
    toast.querySelector('[data-testid="toast-action"]')?.remove();
    toast.querySelector('[data-testid="toast-dismiss"]')?.remove();
}

// The toast's timer ran out. It waits while the pointer is on one of its
// buttons or focus is inside it (reaching for Undo) and looks again shortly.
// The toast's body lets clicks through (pointer-events: none): it sits over
// the bottom-right of the page, bulk toolbar included, and a toast that stays
// for eight seconds must not swallow a click meant for what is under it.
const TOAST_MAX_HOLD_MS = 30000;

function toastTimerFired() {
    const toast = document.getElementById('toast');
    // Not for ever: a toast that appeared under a parked pointer, or whose
    // button kept focus while the user went elsewhere, still leaves.
    const held = !!toast.querySelector(':hover') || toast.contains(document.activeElement);
    if (held && Date.now() - (window.toastShownAt || 0) < TOAST_MAX_HOLD_MS) {
        window.toastTimeout = setTimeout(toastTimerFired, 1000);
        return;
    }
    hideToast();
}

// Copy without a toast of its own: resolves true or false, for callers that
// give their own feedback (a "Copied" label, a specific message). Tries the
// async clipboard first and falls back to execCommand: the async API does
// not exist on a plain-http page (the web UI on a LAN address) and can be
// refused in a WebView.
async function copyTextQuietly(text) {
    try {
        if (navigator.clipboard && navigator.clipboard.writeText) {
            await navigator.clipboard.writeText(text);
            return true;
        }
    } catch (err) {
        console.error('Clipboard write refused, falling back:', err);
    }
    const textArea = document.createElement('textarea');
    textArea.value = text;
    textArea.style.position = 'fixed';
    textArea.style.left = '-9999px';
    const active = document.activeElement;
    document.body.appendChild(textArea);
    textArea.focus();
    textArea.select();
    let copied = false;
    try {
        copied = document.execCommand('copy');
    } catch (err) {
        console.error('Failed to copy:', err);
    }
    document.body.removeChild(textArea);
    if (active && typeof active.focus === 'function') active.focus();
    return copied;
}

function copyToClipboard(text) {
    // Using document.execCommand as it works reliably in iFrames/sandboxed envs
    const textArea = document.createElement("textarea");
    textArea.value = text;
    textArea.style.position = "fixed"; //- Remove from old document flow
    textArea.style.left = "-9999px";
    document.body.appendChild(textArea);
    textArea.focus();
    textArea.select();
    // execCommand reports a refused copy by returning false, not by throwing.
    let copied = false;
    try {
        copied = document.execCommand('copy');
    } catch (err) {
        console.error('Failed to copy: ', err);
    }
    document.body.removeChild(textArea);
    if (copied) {
        showToast('Copied to clipboard.');
    } else {
        showToast('Failed to copy.', 'error');
    }
}

// Tag colors are free text in the database and reach the DOM from the REST
// API, plugins, followed shares and restored backups. Only a hex color or a
// bare CSS keyword is interpolated into markup; anything else could close the
// attribute or chain extra declarations onto a style, so it falls back to the
// default stone.
function safeTagColor(color) {
    return typeof color === 'string' && /^(#([0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})|[a-zA-Z]{1,30})$/.test(color)
        ? color
        : '#78716C';
}

// Message text of a rejected binding call. Wails v2 rejects with a plain
// string (the Go error text), REST glue and JS code with an Error object.
// "1 clip", "3 clips".
function countOf(n, noun) {
    return `${n} ${noun}${n === 1 ? '' : 's'}`;
}

// An error toast that carries the reason: "Failed to rename clip: filename
// contains path separator". The backend's message is usually the one thing
// the user needs (a validation rule, a permission), and it used to go to the
// console only. Without a usable reason it reads "Failed to rename clip.".
function toastError(prefix, error) {
    let reason = errText(error);
    if (!reason || reason === 'undefined' || reason === 'null' || reason === '[object Object]') {
        showToast(`${prefix}.`, 'error');
        return;
    }
    if (reason.length > 200) reason = reason.slice(0, 199) + '…';
    showToast(`${prefix}: ${reason}`, 'error');
}

function errText(e) {
    return (e && e.message) ? e.message : String(e);
}

function escapeHTML(str) {
    if (!str) return '';
    return str.replace(/[&<>"']/g, function (m) {
        return {
            '&': '&amp;',
            '<': '&lt;',
            '>': '&gt;',
            '"': '&quot;',
            "'": '&#039;'
        }[m];
    });
}


function matchesMimePattern(contentType, fileTypes) {
    if (!fileTypes || fileTypes.length === 0) return true;
    if (!contentType) return false;
    const ct = contentType.toLowerCase();
    return fileTypes.some(pattern => {
        const p = pattern.toLowerCase();
        if (p.endsWith('/*')) return ct.startsWith(p.slice(0, -1));
        return ct === p;
    });
}

function shouldShowPluginAction(action, clip) {
    if (!matchesMimePattern(clip.content_type, action.file_types)) return false;
    if (action.max_size && action.max_size > 0 && clip.size > action.max_size) return false;
    return true;
}

// Format remaining time for expiration badge
// Returns compact string like "23m", "2h", "3d"
function formatTimeRemaining(expiresAt) {
    const now = new Date();
    const expires = new Date(expiresAt);
    const diffMs = expires - now;

    if (diffMs <= 0) return '0m';

    const minutes = Math.ceil(diffMs / 60000);
    if (minutes < 60) return `${minutes}m`;

    const hours = Math.round(diffMs / 3600000);
    if (hours < 24) return `${hours}h`;

    const days = Math.round(diffMs / 86400000);
    return `${days}d`;
}

function formatFileSize(bytes) {
    if (!bytes || bytes === 0) return '0 B';
    const neg = bytes < 0;
    const abs = Math.abs(bytes);
    const k = 1024;
    const sizes = ['B', 'KB', 'MB', 'GB'];
    const i = Math.min(sizes.length - 1, Math.floor(Math.log(abs) / Math.log(k)));
    const value = parseFloat((abs / Math.pow(k, i)).toFixed(i === 0 ? 0 : 1));
    return (neg ? '-' : '') + value + ' ' + sizes[i];
}

// Alias for consistency
const formatBytes = formatFileSize;

function getFriendlyFileType(contentType, filename) {
    // Markdown behavior is filename-authoritative. Preserve a declared
    // text/markdown MIME for transfers without showing an MD badge on a
    // differently named clip.
    if (contentType === 'text/markdown' && !/\.(?:md|markdown)$/i.test(filename || '')) {
        const filenameExt = (filename || '').split('.').pop();
        return filenameExt && filenameExt !== filename && filenameExt.length <= 5
            ? filenameExt.toUpperCase()
            : 'FILE';
    }

    // Map of MIME types to friendly names
    const mimeMap = {
        'application/pdf': 'PDF',
        'application/zip': 'ZIP',
        'application/x-zip-compressed': 'ZIP',
        'application/json': 'JSON',
        'application/javascript': 'JS',
        'application/xml': 'XML',
        'application/vnd.openxmlformats-officedocument.wordprocessingml.document': 'DOCX',
        'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet': 'XLSX',
        'application/vnd.openxmlformats-officedocument.presentationml.presentation': 'PPTX',
        'application/msword': 'DOC',
        'application/vnd.ms-excel': 'XLS',
        'application/vnd.ms-powerpoint': 'PPT',
        'application/rtf': 'RTF',
        'application/x-tar': 'TAR',
        'application/gzip': 'GZ',
        'application/x-rar-compressed': 'RAR',
        'application/x-7z-compressed': '7Z',
        'text/plain': 'TXT',
        'text/html': 'HTML',
        'text/css': 'CSS',
        'text/csv': 'CSV',
        'text/markdown': 'MD',
        'image/jpeg': 'JPG',
        'image/png': 'PNG',
        'image/gif': 'GIF',
        'image/webp': 'WEBP',
        'image/svg+xml': 'SVG',
        'image/bmp': 'BMP',
        'image/tiff': 'TIFF',
        'audio/mpeg': 'MP3',
        'audio/wav': 'WAV',
        'audio/ogg': 'OGG',
        'video/mp4': 'MP4',
        'video/webm': 'WEBM',
        'video/quicktime': 'MOV',
    };

    // Check if we have a direct mapping
    if (mimeMap[contentType]) {
        return mimeMap[contentType];
    }

    // Try to get extension from filename
    if (filename) {
        const ext = filename.split('.').pop();
        if (ext && ext.length <= 5) {
            return ext.toUpperCase();
        }
    }

    // Fallback: use the subtype but truncate if too long
    const subtype = contentType.split('/')[1] || 'FILE';
    if (subtype.length > 8) {
        // For long subtypes, try to extract a meaningful part
        if (subtype.includes('.')) {
            const parts = subtype.split('.');
            return parts[parts.length - 1].toUpperCase().substring(0, 8);
        }
        return subtype.substring(0, 6).toUpperCase() + '…';
    }
    return subtype.toUpperCase();
}

// --- Tag Hierarchy Utilities ---

function getTagDepth(name) {
    return (name.match(/\//g) || []).length;
}

function getParentTagName(name) {
    const i = name.lastIndexOf('/');
    return i < 0 ? '' : name.substring(0, i);
}

function getShortTagName(name) {
    const i = name.lastIndexOf('/');
    return i < 0 ? name : name.substring(i + 1);
}

function isDescendantOf(child, parent) {
    return child.startsWith(parent + '/');
}

function isImmediateChildOf(child, parent) {
    if (parent === '') return !child.includes('/');
    if (!child.startsWith(parent + '/')) return false;
    return !child.substring(parent.length + 1).includes('/');
}

// Nearest ancestor of `name` present in `byName` (a name-keyed lookup), or ''
// when none exists. Deleting a mid-level tag (a/b) leaves its descendants
// (a/b/c) behind; they hang off the nearest surviving ancestor (a), matching
// the backend's GetChildTags/GetTopLevelTags.
function nearestExistingAncestorName(name, byName) {
    for (let p = getParentTagName(name); p; p = getParentTagName(p)) {
        if (byName[p]) return p;
    }
    return '';
}

function buildTagTree(tags) {
    const byName = {};
    for (const tag of tags) {
        byName[tag.name] = { tag, children: [] };
    }
    const roots = [];
    for (const tag of tags) {
        const parentName = nearestExistingAncestorName(tag.name, byName);
        if (parentName) {
            byName[parentName].children.push(byName[tag.name]);
        } else {
            roots.push(byName[tag.name]);
        }
    }
    return roots;
}

// `title` lets the tag filter's row menu use the same dialog as "Rename Tag".
async function openFolderRenameDialog(tagID, currentName, title = 'Rename Folder') {
    const shortName = getShortTagName(currentName);
    const parent = currentName.includes('/') ? currentName.substring(0, currentName.lastIndexOf('/')) : '';
    showPromptDialog(title, shortName, async (newShortName) => {
        if (!newShortName || newShortName.trim() === '' || newShortName === shortName) return;
        if (newShortName.includes('/')) {
            showToast('Name cannot contain "/". Use Move to change parent.', 'error');
            return;
        }
        const newPath = parent ? `${parent}/${newShortName.trim()}` : newShortName.trim();
        try {
            // '' keeps the stored color.
            await window.go.main.App.UpdateTag(tagID, newPath, '');
            showToast(`Renamed to ${newShortName}`, 'success');
            if (typeof window.renderFolderCards === 'function') await window.renderFolderCards();
            if (typeof loadClips === 'function') await loadClips();
        } catch (e) {
            showToast('Rename failed: ' + (e?.message || e), 'error');
        }
    });
}
window.openFolderRenameDialog = openFolderRenameDialog;
