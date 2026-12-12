// Global Shortcuts settings: the system-wide combinations that save or
// retrieve clips from any application. Capability based like
// desktop-lifecycle-settings.js: the headless adapter has no
// GlobalShortcutService, so the section stays hidden in server mode.
//
// Combinations are text, "ctrl+alt+shift+super+<key>", where super is ⌘ on
// macOS and the Windows/Super key elsewhere. The backend validates and
// registers them (internal/globalshortcut); this file records and shows them.
(() => {
    const section = document.getElementById('global-shortcuts-settings');
    const list = document.getElementById('global-shortcuts-list');
    const unsupportedEl = document.getElementById('global-shortcuts-unsupported');
    const noteEl = document.getElementById('global-shortcuts-note');
    if (!section || !list) return;

    const service = () => window.go?.main?.GlobalShortcutService;
    const supported = () => typeof service()?.GetGlobalShortcuts === 'function';

    let state = null;
    // { id, badge } while a badge is waiting for a combination.
    let recording = null;
    // Per-row message from the last change ({ id, text }), cleared by the next.
    let rowMessage = null;

    const MAC_SYMBOLS = { ctrl: '⌃', alt: '⌥', shift: '⇧', super: '⌘' };

    function comboDisplay(combo, platform) {
        if (!combo) return 'None';
        const parts = combo.split('+');
        const key = parts.pop();
        const keyLabel = key === 'space' ? 'Space' : key.toUpperCase();
        if (platform === 'darwin') return parts.map(m => MAC_SYMBOLS[m] || m).join('') + keyLabel;
        const names = { ctrl: 'Ctrl', alt: 'Alt', shift: 'Shift', super: platform === 'windows' ? 'Win' : 'Super' };
        return [...parts.map(m => names[m] || m), keyLabel].join('+');
    }

    // The key part of a recorded combination: the character a letter or digit
    // key types when it is plain ASCII, else the physical key (Option on macOS
    // and AltGr elsewhere change e.key to another character).
    function keyFromEvent(e) {
        const key = e.key || '';
        if (/^[a-zA-Z0-9]$/.test(key)) return key.toLowerCase();
        const code = e.code || '';
        let m = /^Key([A-Z])$/.exec(code);
        if (m) return m[1].toLowerCase();
        m = /^Digit([0-9])$/.exec(code);
        if (m) return m[1];
        m = /^F([1-9]|1[0-2])$/.exec(code);
        if (m) return 'f' + m[1];
        if (code === 'Space' || key === ' ') return 'space';
        return '';
    }

    function comboFromEvent(e) {
        const key = keyFromEvent(e);
        if (!key) return '';
        const parts = [];
        if (e.ctrlKey) parts.push('ctrl');
        if (e.altKey) parts.push('alt');
        if (e.shiftKey) parts.push('shift');
        if (e.metaKey) parts.push('super');
        parts.push(key);
        return parts.join('+');
    }

    function noteText(value) {
        const notes = [];
        if (value.platform !== 'darwin') {
            notes.push('They work while mahpastes is running. Turn on Keep running when the window is closed to keep them after closing the window.');
        }
        notes.push('Saving without editing stays in the background: turn on System Notifications to be told when it is done.');
        if (value.platform === 'darwin') {
            notes.push('For direct paste, allow mahpastes in System Settings → Privacy & Security → Accessibility. Quick Paste can always copy.');
        } else if (value.platform === 'linux') {
            notes.push('Quick Paste copies the selected clip. Switch back and paste it manually.');
        }
        return notes.join(' ');
    }

    function unsupportedText(value) {
        const reason = value.unsupported_reason || 'Global shortcuts are not available here.';
        if (value.platform === 'linux') {
            return `${reason} Add a shortcut in your desktop's keyboard settings that runs mahpastes --paste-clipboard (save) or mahpastes --edit-clipboard (save and edit).`;
        }
        return reason;
    }

    const ICON_RESET = '<svg class="w-3 h-3" fill="none" stroke="currentColor" stroke-width="1.5" viewBox="0 0 24 24" aria-hidden="true"><path stroke-linecap="round" stroke-linejoin="round" d="M9 15L3 9m0 0l6-6M3 9h12a6 6 0 010 12h-3"/></svg>';
    const ICON_CLEAR = '<svg class="w-3 h-3" fill="none" stroke="currentColor" stroke-width="1.5" viewBox="0 0 24 24" aria-hidden="true"><path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12"/></svg>';

    function render(value) {
        state = value;
        section.classList.toggle('hidden', !value);
        if (!value) return;
        const shortcuts = value.supported ? (value.shortcuts || []) : [];
        unsupportedEl.classList.toggle('hidden', !!value.supported);
        unsupportedEl.textContent = value.supported ? '' : unsupportedText(value);
        noteEl.textContent = value.supported ? noteText(value) : '';
        noteEl.classList.toggle('hidden', !value.supported);

        let html = '';
        for (const sc of shortcuts) {
            const id = escapeHTML(sc.id);
            const label = escapeHTML(sc.label);
            const shown = comboDisplay(sc.combo, value.platform);
            const message = rowMessage && rowMessage.id === sc.id ? rowMessage.text : '';
            const problem = message || (sc.combo && !sc.active && sc.error ? `Not active: ${sc.error}.` : '');
            html += `<div class="py-1.5 px-1" data-testid="global-shortcut-row-${id}">`;
            html += `<div class="flex items-center justify-between gap-2">`;
            html += `<span class="text-xs text-stone-700" id="global-shortcut-label-${id}">${label}</span>`;
            html += `<span class="flex items-center gap-1">`;
            if (sc.combo !== sc.default_combo) {
                html += `<button type="button" class="global-shortcut-reset p-1 text-stone-400 hover:text-stone-600 hover:bg-stone-100 rounded transition-colors" data-id="${id}" data-testid="global-shortcut-reset-${id}" aria-label="Reset ${label} to ${escapeHTML(comboDisplay(sc.default_combo, value.platform))}" data-tooltip="Reset to ${escapeHTML(comboDisplay(sc.default_combo, value.platform))}">${ICON_RESET}</button>`;
            }
            if (sc.combo) {
                html += `<button type="button" class="global-shortcut-clear p-1 text-stone-400 hover:text-stone-600 hover:bg-stone-100 rounded transition-colors" data-id="${id}" data-testid="global-shortcut-clear-${id}" aria-label="Remove the shortcut for ${label}" data-tooltip="Remove shortcut">${ICON_CLEAR}</button>`;
            }
            const inactive = sc.combo && !sc.active ? ' line-through text-stone-400' : ' text-stone-600';
            html += `<button type="button" class="global-shortcut-badge bg-stone-100 border border-stone-200 rounded px-2 py-0.5 text-[11px] font-mono${inactive} min-w-[28px] text-center hover:border-stone-400 hover:bg-stone-50 transition-colors cursor-pointer" data-id="${id}" data-testid="global-shortcut-badge-${id}" aria-describedby="global-shortcut-label-${id}" aria-label="Change the shortcut for ${label}, now ${escapeHTML(shown)}">${escapeHTML(shown)}</button>`;
            html += `</span></div>`;
            if (problem) {
                html += `<p class="text-[11px] text-red-500 mt-1 text-right" role="alert" data-testid="global-shortcut-error-${id}">${escapeHTML(problem)}</p>`;
            }
            html += `</div>`;
        }
        list.innerHTML = html;
    }

    async function load() {
        if (!supported()) { render(null); return; }
        try {
            render(await service().GetGlobalShortcuts());
        } catch (error) {
            console.error('Failed to load global shortcuts:', error);
            render(null);
        }
    }

    async function change(id, combo) {
        rowMessage = null;
        try {
            render(await service().SetGlobalShortcut(id, combo));
            return;
        } catch (error) {
            rowMessage = { id, text: `Could not use ${comboDisplay(combo, state?.platform)}: ${errText(error)}.` };
        }
        await load();
    }

    function onRecordKey(e) {
        if (!recording) return;
        // Ahead of every other key handler (the in-app shortcuts listen on
        // document): the keys being recorded must not act.
        e.preventDefault();
        e.stopPropagation();
        e.stopImmediatePropagation();
        if (e.key === 'Escape' && !e.ctrlKey && !e.altKey && !e.metaKey && !e.shiftKey) {
            stopRecording();
            return;
        }
        if (['Control', 'Meta', 'Shift', 'Alt', 'AltGraph', 'CapsLock', 'Fn'].includes(e.key)) return;
        const combo = comboFromEvent(e);
        if (!combo) {
            recording.badge.textContent = 'A–Z, 0–9, F1–F12 or Space';
            return;
        }
        const { id } = recording;
        stopRecording({ rerender: false });
        change(id, combo);
    }

    function startRecording(id, badge) {
        stopRecording({ rerender: false });
        rowMessage = null;
        recording = { id, badge };
        badge.textContent = 'Press keys…';
        badge.classList.add('ring-2', 'ring-stone-400');
        badge.setAttribute('aria-label', 'Recording: press the new combination, or Escape to cancel');
        // WebKit does not focus a clicked button; focus it so leaving it ends
        // the recording.
        badge.focus();
        badge.addEventListener('blur', onBadgeBlur);
        window.addEventListener('keydown', onRecordKey, true);
        // A registered combination reaches the app as a hot key, never as a
        // key press: release them while recording.
        Promise.resolve(service().PauseForRecording(true)).catch(() => {});
    }

    function onBadgeBlur() {
        stopRecording();
    }

    function stopRecording({ rerender = true } = {}) {
        if (!recording) return;
        recording.badge.removeEventListener('blur', onBadgeBlur);
        window.removeEventListener('keydown', onRecordKey, true);
        recording = null;
        // SetGlobalShortcut resumes by itself; resuming first keeps the order
        // of the two calls irrelevant.
        Promise.resolve(service().PauseForRecording(false)).catch(() => {});
        if (rerender && state) render(state);
    }

    list.addEventListener('click', (e) => {
        const badge = e.target.closest('.global-shortcut-badge');
        if (badge) {
            if (recording && recording.badge === badge) {
                stopRecording();
            } else {
                startRecording(badge.dataset.id, badge);
            }
            return;
        }
        const reset = e.target.closest('.global-shortcut-reset');
        if (reset) {
            const sc = (state?.shortcuts || []).find(s => s.id === reset.dataset.id);
            if (sc) change(sc.id, sc.default_combo);
            return;
        }
        const clear = e.target.closest('.global-shortcut-clear');
        if (clear) change(clear.dataset.id, '');
    });

    window.loadGlobalShortcutSettings = load;
    window.stopGlobalShortcutRecording = () => stopRecording();
})();
