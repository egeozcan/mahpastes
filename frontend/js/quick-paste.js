// The same picker runs in a local, nonactivating macOS panel and in a
// desktop dialog. Keep it independent of the gallery and its selection.
(() => {
    const native = window.webkit?.messageHandlers?.quickPaste;
    const service = () => window.go?.main?.QuickPasteService;
    const tryButton = document.getElementById('try-quick-paste');
    const icon = path => '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="' + path + '"/></svg>';
    const pinIcon = icon('M14 4l6 6m-5-5-6 5-4 1 8 8 1-4 5-6M9 15l-6 6');
    const icons = {
        file: icon('M14 3H5v18h14V8zM14 3v5h5'),
        text: icon('M5 5h14M5 10h10M5 15h14M5 20h7'),
        image: icon('M3 4h18v16H3zM3 17l6-6 4 4 3-3 5 5M15 8h.1'),
    };

    const dialog = document.createElement('dialog');
    dialog.className = 'qp-picker';
    dialog.setAttribute('aria-label', 'Quick Paste');
    dialog.innerHTML = `
        <header class="qp-bar">
            <span class="qp-glass"></span>
            <input id="qp-search" role="combobox" aria-controls="qp-list" aria-autocomplete="list" aria-expanded="true"
                aria-label="Search active clips" placeholder="Search clips by name, type or text" maxlength="256"
                autocomplete="off" autocapitalize="off" spellcheck="false" autofocus>
            <button type="button" id="qp-escape" aria-label="Close Quick Paste">Esc</button>
        </header>
        <div class="qp-meta"><strong>Quick Paste</strong><span id="qp-destination"></span></div>
        <div class="qp-hint" hidden></div>
        <div class="qp-center">
            <div id="qp-list" role="listbox" aria-label="Clips"></div>
            <div class="qp-state" role="status"></div>
        </div>
        <div class="qp-error" role="alert" hidden></div>
        <footer class="qp-bar">
            <span class="qp-help">↑ ↓ Move</span>
            <button type="button" id="qp-pin"></button>
            <button type="button" id="qp-as"></button>
            <button type="button" id="qp-copy">Copy <kbd>⇧↵</kbd></button>
            <button type="button" id="qp-choose"></button>
        </footer>`;
    const get = selector => dialog.querySelector(selector);
    get('.qp-glass').innerHTML = icon('M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0M15 15l6 6');
    const input = get('#qp-search');
    const list = get('#qp-list');
    const state = get('.qp-state');
    const hint = get('.qp-hint');
    const error = get('.qp-error');
    const pin = get('#qp-pin');
    const as = get('#qp-as');
    const copy = get('#qp-copy');
    const choose = get('#qp-choose');
    const destination = get('#qp-destination');
    let session = null;
    let generation = 0;
    let clips = [];
    let index = 0;
    let timer, lastFocus;
    let working = false;
    let composing = false;
    let modifier = '';
    let newestSession = 0;
    let restoreWindow;
    let pendingDismissal;

    async function request(action, params = {}) {
        const data = { action, session: session.session, generation, ...params };
        if (native) return JSON.parse(await native.postMessage(JSON.stringify(data)));
        return service().Request(data);
    }

    function setError(message) {
        error.textContent = message;
        error.hidden = !message;
    }

    function select(i) {
        list.children[index]?.setAttribute('aria-selected', 'false');
        index = i;
        const row = list.children[i];
        if (row && clips[i]) {
            row.setAttribute('aria-selected', 'true');
            input.setAttribute('aria-activedescendant', row.id);
            row.scrollIntoView({ block: 'nearest' });
        } else {
            input.removeAttribute('aria-activedescendant');
        }
        actions();
    }

    function actions() {
        const clip = clips[index];
        as.disabled = pin.disabled = copy.disabled = choose.disabled = !clip || working;
        input.readOnly = working;
        pin.setAttribute('aria-pressed', String(!!clip?.slot));
        pin.innerHTML = pinIcon + (clip?.slot ? 'Unpin' : 'Pin') + ' <kbd>' + modifier + 'P</kbd>';
        copy.hidden = !session.target;
        const verb = session.target ? 'Paste' : 'Copy';
        as.innerHTML = verb + ' As… <kbd>' + modifier + '↵</kbd>';
        choose.textContent = working ? 'Working…' : verb + (clip ? ' ' + clip.mode : '') + '  ↵';
    }

    function rowFor(clip, i) {
        const row = document.createElement('div');
        row.id = 'qp-row-' + i;
        row.dataset.index = i;
        row.className = 'qp-row';
        row.setAttribute('role', 'option');
        row.setAttribute('aria-selected', 'false');
        // Separate hit targets. A press on one control and release on
        // the other generates a click on their common ancestor.
        const ordinary = document.createElement('div');
        ordinary.className = 'qp-ordinary';
        ordinary.innerHTML = '<div class="qp-icon"></div><div class="qp-label"><strong></strong><small></small></div><kbd></kbd>';
        row.append(ordinary);
        const badge = ordinary.firstElementChild;
        badge.innerHTML = icons[clip.mode];
        const excerpt = (clip.preview || '').replace(/\s+/g, ' ').trim();
        const name = clip.name || 'Untitled';
        const leadWithText = excerpt && (!clip.name || /^pasted_(text|html|json)_/i.test(name));
        const size = clip.size < 1024 ? clip.size + ' B' : Math.ceil(clip.size / 1024) + ' KB';
        row.querySelector('strong').textContent = leadWithText ? excerpt : name;
        row.querySelector('small').textContent = leadWithText ? name : excerpt || clip.type + ' · ' + size;
        if (clip.slot) {
            row.querySelector('kbd').textContent = input.value.trim() ? 'Pin ' + clip.slot : modifier + clip.slot;
        }
        if (clip.mode !== 'file') {
            const button = document.createElement('button');
            button.type = 'button';
            button.className = 'qp-row-as';
            button.tabIndex = -1;
            button.textContent = session.target ? 'Paste As…' : 'Copy As…';
            button.onclick = e => {
                if (!working) { select(i); formats(e); }
            };
            row.append(button);
        }
        ordinary.addEventListener('click', () => { if (!working) { select(i); commit('choose'); } });
        if (clip.mode === 'image') thumbnails.observe(row);
        return row;
    }

    const thumbnails = new IntersectionObserver(entries => {
        for (const { target, isIntersecting } of entries) {
            if (!isIntersecting || !session || !list.contains(target)) continue;
            thumbnails.unobserve(target);
            const clip = clips[Number(target.dataset.index)];
            if (!clip) continue;
            request('thumb', { id: clip.id }).then(result => {
                if (!result.thumbnail || !list.contains(target)) return;
                const image = new Image();
                image.alt = '';
                image.src = result.thumbnail;
                target.querySelector('.qp-icon').replaceChildren(image);
            }).catch(() => {}); // The type icon remains the fallback.
        }
    }, { root: list });

    function search(delay = 0, keepID = null) {
        clearTimeout(timer);
        const turn = ++generation;
        const query = input.value.trim();
        clips = [];
        thumbnails.disconnect();
        list.replaceChildren();
        select(0);
        setError('');
        state.className = 'qp-state';
        state.textContent = 'Searching…';
        timer = setTimeout(async () => {
            try {
                const result = await request('search', { query });
                if (!session || turn !== generation) return;
                clips = result.clips || [];
                list.replaceChildren(...clips.map(rowFor));
                if (clips.length) {
                    state.classList.add('qp-sr');
                    state.textContent = clips.length + ' clips';
                    if (result.more) {
                        const note = document.createElement('div');
                        note.className = 'qp-more';
                        note.textContent = 'Showing 40 clips. Type more to narrow the list.';
                        list.append(note);
                    }
                } else {
                    state.textContent = query ? 'No matching clips. Try a shorter search.' : 'No active clips. Save a clip to get started.';
                }
                select(Math.max(0, clips.findIndex(c => c.id === keepID)));
            } catch (e) {
                if (session && turn === generation) {
                    state.textContent = 'Could not load clips. Type to retry.';
                    setError(String(e?.message || e));
                }
            }
        }, delay);
    }

    async function commit(action, copyOnly = false) {
        const clip = clips[index];
        if (!clip || working || composing) return;
        const owner = session;
        working = true;
        setError('');
        actions();
        try {
            await request(action, { id: clip.id, copy_only: copyOnly });
            if (owner !== session) return;
            if (action === 'choose') { hide(); return; }
            working = false;
            input.focus();
            search(0, clip.id);
        } catch (e) {
            if (owner !== session) return;
            working = false;
            actions();
            input.focus();
            setError(String(e?.message || e));
        }
    }

    function formats(opener) {
        const clip = clips[index];
        if (!clip || working || composing) return;
        const owner = session;
        PasteAs.open({
            opener,
            destination: destination.textContent + ' · ' + (clip.preview || clip.name || clip.type).slice(0, 100),
            direct: !!session.target,
            restore: input,
            load: () => request('formats', { id: clip.id }),
            choose: async (format, copyOnly) => {
                if (owner !== session) return;
                await request('choose', { id: clip.id, format, copy_only: copyOnly });
                if (owner === session) hide();
            },
            cancel: () => dismiss(),
        });
    }

    function hide(id) {
        if (!session || (id && session.session !== id)) return;
        clearTimeout(timer);
        ++generation;
        PasteAs.close();
        session = null;
        clips = [];
        thumbnails.disconnect();
        list.replaceChildren();
        input.value = '';
        dialog.close();
        dialog.remove();
        lastFocus?.focus?.({ preventScroll: true });
        // A temporary opener such as Compare can own large image buffers.
        lastFocus = null;
        restoreWindow?.();
        restoreWindow = null;
    }

    function dismiss(action = 'cancel') {
        if (!session) return;
        pendingDismissal = request(action).catch(() => {});
        hide();
    }

    async function open(info) {
        if (!info?.session || info.session <= newestSession) return;
        newestSession = info.session;
        PasteAs.close();
        hide();
        lastFocus = document.activeElement;
        session = info;
        if (info.raise) {
            const hidden = document.hidden;
            const rt = window.runtime;
            const minimized = await rt.WindowIsMinimised();
            if (session !== info) return;
            if (minimized) restoreWindow = () => rt.WindowMinimise();
            else if (hidden) restoreWindow = () => rt.WindowHide();
            rt.WindowShow();
            rt.WindowUnminimise();
        }
        working = composing = false;
        modifier = info.platform === 'darwin' ? '⌘' : 'Ctrl+';
        destination.textContent = info.target ? 'Paste into ' + info.target : 'Copy only · Paste with ' + modifier + 'V';
        hint.textContent = info.hint || '';
        hint.hidden = !info.hint;
        if (!dialog.isConnected) document.body.append(dialog);
        dialog.showModal();
        input.focus();
        search();
    }

    input.addEventListener('input', () => { if (!working) search(85); });
    input.addEventListener('compositionstart', () => { composing = true; });
    input.addEventListener('compositionend', () => { composing = false; });
    dialog.addEventListener('cancel', e => { e.preventDefault(); dismiss(); });
    dialog.addEventListener('click', e => { if (e.target === dialog) dismiss(); });
    get('#qp-escape').addEventListener('click', () => dismiss());
    as.addEventListener('click', formats);
    pin.addEventListener('click', () => commit('pin'));
    copy.addEventListener('click', () => commit('choose', true));
    choose.addEventListener('click', () => commit('choose'));
    window.addEventListener('blur', () => dismiss('blur'));
    window.addEventListener('pagehide', () => dismiss('blur'));
    // Keep native paste into the search field, even when an editor or
    // gallery behind the dialog would otherwise import the clipboard.
    window.addEventListener('paste', e => {
        if (session) e.stopImmediatePropagation();
    }, true);
    window.addEventListener('keydown', e => {
        if (!session) return;
        e.stopImmediatePropagation();
        if (composing || e.isComposing || e.keyCode === 229) return;
        const mod = session.platform === 'darwin' ? e.metaKey : e.ctrlKey;
        if (e.key === 'Escape') {
            e.preventDefault();
            dismiss();
        } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
            e.preventDefault();
            if (clips.length && !working) {
                input.focus();
                select((index + (e.key === 'ArrowDown' ? 1 : -1) + clips.length) % clips.length);
            }
        } else if (mod && e.key === 'Enter' && !e.shiftKey) {
            e.preventDefault();
            if (!e.repeat) formats();
        } else if (e.key === 'Enter' && (e.shiftKey || e.target === input)) {
            e.preventDefault();
            if (!e.repeat) commit('choose', e.shiftKey);
        } else if (mod && e.key.toLowerCase() === 'p') {
            e.preventDefault();
            if (!e.repeat) commit('pin');
        } else if (mod && /^[1-9]$/.test(e.key)) {
            e.preventDefault();
            if (input.value.trim() || e.repeat || working) return;
            const i = clips.findIndex(c => c.slot === Number(e.key));
            if (i !== -1) { select(i); commit('choose'); }
        }
    }, true);

    if (native) {
        window.openQuickPaste = open;
        window.hideQuickPaste = hide;
    } else {
        window.runtime?.EventsOn?.('quick-paste:show', open);
        window.runtime?.EventsOn?.('quick-paste:hide', hide);
        tryButton?.addEventListener('click', async () => {
            try {
                // A rapid reopen must not toggle the still-closing session.
                await pendingDismissal;
                open(await service().OpenQuickPaste());
            }
            catch { showToast('Could not open Quick Paste.', 'error'); }
        });
    }
})();
