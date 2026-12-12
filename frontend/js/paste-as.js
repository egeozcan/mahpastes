// Shared by the gallery and Quick Paste, including the standalone macOS panel.
// Each opening owns its async results. No format survives closing the dialog.
const PasteAs = (() => {
    let current;

    function close() {
        if (!current) return;
        const { dialog, restore } = current;
        current = null;
        dialog.close();
        dialog.remove();
        restore?.focus({ preventScroll: true });
    }

    async function open({ opener, destination, direct, restore, load, choose, cancel }) {
        close();
        const dialog = document.createElement('dialog');
        const owner = current = { dialog, restore };
        const title = direct ? 'Paste As' : 'Copy As';
        dialog.className = 'qp-picker paste-as';
        dialog.setAttribute('aria-label', title);
        dialog.innerHTML = `
            <header class="qp-bar"><strong></strong><button type="button" class="pa-back"></button></header>
            <div class="qp-meta"></div>
            <div class="pa-options"></div>
            <div class="pa-status" role="status"></div>
            <footer class="qp-bar"><span class="qp-help">↑ ↓ Move</span></footer>`;
        const get = selector => dialog.querySelector(selector);
        const status = get('.pa-status');
        const list = get('.pa-options');
        const back = get('.pa-back');
        get('strong').textContent = title;
        back.textContent = cancel ? 'Back · Esc' : 'Cancel · Esc';
        get('.qp-meta').textContent = destination;
        let busy = false;
        let selected = 0;
        let buttons = [];
        const copyButtons = [];
        let revision;

        function focusFormat(index, copyOnly) {
            (direct && copyOnly ? copyButtons : buttons)[index].focus();
        }

        function leave() {
            if (busy) {
                if (cancel) cancel();
                return;
            }
            close();
        }
        async function submit(copyOnly) {
            if (busy || !buttons.length || owner !== current) return;
            busy = true;
            back.disabled = !cancel;
            status.textContent = 'Working…';
            try {
                await choose(buttons[selected].dataset.format, copyOnly, revision);
                if (current === owner) close();
            } catch (e) {
                if (current !== owner) return;
                busy = false;
                back.disabled = false;
                status.textContent = String(e?.message || e);
                focusFormat(selected, copyOnly);
            }
        }
        function select(index) {
            selected = index;
            buttons.forEach((button, i) => button.setAttribute('aria-pressed', String(i === index)));
        }
        // The chooser covers its opener. The second click of a double-click
        // can land on a live format, even with detail reset by the new target.
        if (opener?.detail) {
            dialog.addEventListener('click', e => {
                if (!e.detail) return;
                const nearby = Math.hypot(e.clientX - opener.clientX, e.clientY - opener.clientY) <= 8;
                if (nearby && (e.detail > 1 || e.timeStamp - opener.timeStamp < 600)) {
                    e.preventDefault();
                    e.stopImmediatePropagation();
                }
            }, true);
        }
        back.onclick = leave;
        dialog.oncancel = e => { e.preventDefault(); leave(); };
        dialog.onclick = e => { if (e.target === dialog) leave(); };
        document.body.append(dialog);
        dialog.showModal();
        status.textContent = 'Checking formats…';
        owner.key = e => {
            if (e.isComposing || e.keyCode === 229) return;
            if (e.key === 'Escape') {
                e.preventDefault();
                if (!e.repeat) leave();
            } else if (['ArrowDown', 'ArrowUp'].includes(e.key) && buttons.length && !busy) {
                e.preventDefault();
                const next = (selected + (e.key === 'ArrowDown' ? 1 : -1) + buttons.length) % buttons.length;
                focusFormat(next, e.target.classList.contains('pa-copy'));
            } else if (e.key === 'Enter' && (e.shiftKey || list.contains(e.target))) {
                e.preventDefault();
                if (!e.repeat) submit(e.shiftKey || e.target.classList.contains('pa-copy'));
            }
        };
        try {
            const result = await load();
            if (current !== owner) return;
            revision = result.revision;
            status.textContent = '';
            buttons = result.options.map(({ id, label, detail }, index) => {
                const button = document.createElement('button');
                button.type = 'button';
                button.dataset.format = id;
                button.innerHTML = '<strong></strong><small></small>';
                button.firstElementChild.textContent = label;
                button.lastElementChild.textContent = detail;
                button.onfocus = () => { if (!busy) select(index); };
                button.onclick = () => { if (!busy) { select(index); submit(false); } };
                const row = document.createElement('div');
                row.append(button);
                if (direct) {
                    const copy = document.createElement('button');
                    copy.className = 'pa-copy';
                    copy.textContent = 'Copy';
                    copy.setAttribute('aria-label', 'Copy ' + label + ' without pasting');
                    copy.onfocus = button.onfocus;
                    copy.onclick = () => { if (!busy) { select(index); submit(true); } };
                    copyButtons.push(copy);
                    row.append(copy);
                }
                list.append(row);
                return button;
            });
            if (direct) {
                const copy = document.createElement('button');
                copy.className = 'pa-copy';
                copy.textContent = 'Copy only ⇧↵';
                copy.onclick = () => submit(true);
                get('footer').append(copy);
            }
            const action = document.createElement('button');
            action.className = 'pa-action';
            action.textContent = direct ? 'Paste ↵' : 'Copy ↵';
            action.onclick = () => submit(false);
            get('footer').append(action);
            buttons[0].focus();
        } catch (e) {
            if (current === owner) status.textContent = String(e?.message || e);
        }
    }

    window.addEventListener('keydown', e => {
        if (!current) return;
        e.stopImmediatePropagation();
        current.key?.(e);
    }, true);
    window.addEventListener('paste', e => {
        if (current) e.stopImmediatePropagation();
    }, true);

    function gallery(ids) {
        const svc = window.go.main.ClipboardService;
        const summary = ids.slice(0, 3).map(id => {
            const clip = renderedClipsById.get(id);
            return (clip?.preview || clip?.filename || '').slice(0, 48);
        }).filter(Boolean).join(' → ');
        open({
            destination: (ids.length > 1 ? ids.length + ' selected clips' : 'Copy to clipboard') +
                (summary ? ' · ' + summary : ''),
            restore: document.activeElement,
            load: () => svc.CopyAsOptions(ids),
            choose: async (format, _, revision) => {
                await svc.CopyAs(ids, revision, format);
                showToast('Copied to clipboard.');
            },
        });
    }
    return { open, close, gallery };
})();
