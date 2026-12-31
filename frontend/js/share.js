// Share view renderer + modal logic. Depends on window.go.main.ShareService
// and the vendored qrcode global.
(function () {
  const syncList = document.getElementById('share-syncs-list');
  const pubList = document.getElementById('share-publications-list');
  const followList = document.getElementById('share-follows-list');
  const shareIndicator = document.getElementById('share-indicator');

  const createModal = document.getElementById('create-share-modal');
  const createTitle = document.getElementById('create-share-title');
  const createForm = document.getElementById('create-share-form');
  const pickerSec = document.getElementById('create-share-picker-section');
  const resultSec = document.getElementById('create-share-result-section');
  const tagSelect = document.getElementById('create-share-tag-select');
  const modeShareRadio = document.getElementById('create-share-mode-share');
  const modeSyncRadio = document.getElementById('create-share-mode-sync');
  const resultLabel = document.getElementById('create-share-result-label');
  const resultDesc = document.getElementById('create-share-result-desc');
  const resultWarn = document.getElementById('create-share-result-warn');
  const stringBox = document.getElementById('create-share-string-box');
  const qrBox = document.getElementById('create-share-qr-box');
  const confirmBtn = document.getElementById('create-share-confirm-btn');
  const copyBtn = document.getElementById('create-share-copy-btn');
  const qrToggleBtn = document.getElementById('create-share-qr-toggle-btn');
  const liveStatus = document.getElementById('share-live-status');

  const followModal = document.getElementById('follow-share-modal');
  const followString = document.getElementById('follow-share-string');
  const followTagSec = document.getElementById('follow-share-tag-section');
  const followTagInput = document.getElementById('follow-share-local-tag');
  const followErr = document.getElementById('follow-share-error');
  const followConfirmBtn = document.getElementById('follow-share-confirm-btn');
  const followInvalid = document.getElementById('follow-share-invalid');
  const followSelf = document.getElementById('follow-share-self');
  const followSyncNotice = document.getElementById('follow-sync-notice');
  const followConnecting = document.getElementById('follow-share-connecting');
  const followUnreachable = document.getElementById('follow-share-unreachable');
  const followUnreachableMsg = document.getElementById('follow-share-unreachable-msg');
  const followRetryBtn = document.getElementById('follow-share-retry-btn');
  const followAnywayBtn = document.getElementById('follow-share-follow-anyway-btn');

  const addSyncBtn = document.getElementById('add-sync-btn');
  const addShareBtn = document.getElementById('add-share-btn');
  const addFollowBtn = document.getElementById('add-follow-btn');

  const createShareFocus = createModalFocus(createModal);
  const followModalFocus = createModalFocus(followModal);
  let createShareOpGen = 0;
  let createCopyDefaultLabel = 'Copy link';

  function announceLive(msg) {
    if (!liveStatus) return;
    liveStatus.textContent = '';
    requestAnimationFrame(() => { liveStatus.textContent = msg; });
  }

  function setWarningContent(el, message) {
    if (!el) return;
    el.innerHTML = `<span aria-hidden="true">⚠ </span>${escapeHTML(message)}`;
  }

  function syncCreateModalModeLabels() {
    const isSync = !!(modeSyncRadio && modeSyncRadio.checked);
    if (createTitle) createTitle.textContent = isSync ? 'Sync a tag' : 'Share a tag';
    if (confirmBtn) confirmBtn.textContent = isSync ? 'Start Sync' : 'Start Share';
    createCopyDefaultLabel = isSync ? 'Copy invite' : 'Copy link';
    if (copyBtn) copyBtn.textContent = createCopyDefaultLabel;
  }

  function escapeHTML(s) {
    return String(s).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  }

  function relTime(sec) {
    const d = Math.floor(Date.now() / 1000) - sec;
    if (d < 60) return `${d}s ago`;
    if (d < 3600) return `${Math.floor(d / 60)}m ago`;
    if (d < 86400) return `${Math.floor(d / 3600)}h ago`;
    return `${Math.floor(d / 86400)}d ago`;
  }

  function updateIndicator(hasAny) {
    if (!shareIndicator) return;
    if (hasAny) shareIndicator.classList.remove('hidden');
    else shareIndicator.classList.add('hidden');
  }

  // Small factored button snippets to keep the card templates readable and
  // consistent. All use text-[11px] / py-1.5 px-3 per the design system.
  const ICON_REFRESH = '<svg class="w-3 h-3 opacity-60" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 1 0 3-6.7"/><path d="M3 4v5h5"/></svg>';
  const ICON_PAUSE   = '<svg class="w-3 h-3 opacity-60" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="6" y="5" width="4" height="14" rx="1"/><rect x="14" y="5" width="4" height="14" rx="1"/></svg>';
  const ICON_PLAY    = '<svg class="w-3 h-3 opacity-60" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M6 4l14 8-14 8z"/></svg>';
  const ICON_LOGS    = '<svg class="w-3 h-3 opacity-60" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M5 5h14v14H5z"/><path d="M8 9h8M8 12h8M8 15h5"/></svg>';
  const ICON_QR      = '<svg class="w-3 h-3 opacity-60" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><path d="M14 14h3v3h-3zM20 14v3h-1M14 20h3M20 20h1"/></svg>';

  function renderQRInto(el, text, cellSize = 4) {
    if (!el || !text) return false;
    try {
      if (typeof window.qrcode !== 'function') throw new Error('QR library unavailable');
      const qr = window.qrcode(0, 'M');
      qr.addData(text);
      qr.make();
      // ISO 18004 requires a 4-module quiet zone; scalable omits fixed px dimensions so it fits any modal cleanly.
      el.innerHTML = qr.createSvgTag({
        cellSize,
        margin: cellSize * 4,
        scalable: true,
        title: 'Sync or share QR code',
      });
      return true;
    } catch (err) {
      console.error('share: QR render failed', err);
      el.innerHTML = '<p class="text-xs text-stone-500 text-center px-3">Could not render QR code. Copy the link below instead.</p>';
      return false;
    }
  }

  function pubStatusPill(s) {
    if (s.status === 'paused') return '<span class="inline-block w-1.5 h-1.5 rounded-full bg-amber-500 mr-1.5"></span>Paused';
    if (s.status === 'invalid') return '<span class="text-amber-700">(Re-share needed)</span>';
    return '';
  }

  function followStatusPill(f) {
    if (f.paused) return '<span class="inline-block w-1.5 h-1.5 rounded-full bg-amber-500 mr-1.5"></span>Paused';
    if (f.status === 'connecting') return '<span class="inline-block w-1.5 h-1.5 rounded-full bg-stone-400 mr-1.5"></span>Connecting…';
    if (f.status === 'connected') return '<span class="inline-block w-1.5 h-1.5 rounded-full bg-emerald-500 mr-1.5"></span>Connected';
    if (f.status === 'connected_relayed') return '<span class="inline-block w-1.5 h-1.5 rounded-full bg-emerald-500 mr-1.5"></span>Connected (relayed)';
    return '<span class="inline-block w-1.5 h-1.5 rounded-full bg-stone-400 mr-1.5"></span>Offline · will resume';
  }

  // A list with nothing in it says what would be in it.
  function emptyRow(text) {
    const li = document.createElement('li');
    li.className = 'text-xs text-stone-400 py-2';
    li.setAttribute('data-share-empty', '');
    li.textContent = text;
    return li;
  }

  function renderPublications(shares) {
    pubList.innerHTML = '';
    if (shares.length === 0) {
      pubList.appendChild(emptyRow('Nothing shared yet. Sharing a tag gives you a link; whoever follows it gets that tag\'s clips, and new ones as you add them.'));
    }
    shares.forEach(s => {
      const li = document.createElement('li');
      li.className = 'bg-white border border-stone-200 rounded-md px-4 py-3 flex items-center justify-between gap-3';
      const statusPill = pubStatusPill(s);
      const statusPrefix = statusPill ? `${statusPill} · ` : '';
      const paused = s.status === 'paused';
      const canTogglePause = s.status === 'active' || s.status === 'paused';
      const pauseBtn = canTogglePause
        ? `<button class="share-toggle-pause border border-stone-200 hover:border-stone-300 hover:bg-stone-100 text-stone-600 text-[11px] font-medium py-1.5 px-3 rounded-md inline-flex items-center gap-1" data-tagid="${s.tag_id}" data-paused="${paused ? '1' : '0'}" aria-label="${paused ? 'Resume share' : 'Pause share'}" title="${paused ? 'Resume share' : 'Pause share'}">${paused ? ICON_PLAY : ICON_PAUSE}${paused ? 'Resume' : 'Pause'}</button>`
        : '';
      // Server mode redacts share_string for non-admin keys; nothing to copy.
      const qrBtn = s.share_string
        ? `<button class="share-show-qr border border-stone-200 hover:border-stone-300 hover:bg-stone-100 text-stone-600 text-[11px] font-medium py-1.5 px-3 rounded-md inline-flex items-center gap-1" data-id="${s.id}" data-name="${escapeHTML(s.tag_name)}" data-share="${escapeHTML(s.share_string)}" aria-label="Show QR code" title="Show QR code">${ICON_QR}QR</button>`
        : '';
      const copyLinkBtn = s.share_string
        ? `<button class="share-copy-link border border-stone-200 hover:bg-stone-100 text-stone-600 text-[11px] font-medium py-1.5 px-3 rounded-md" data-id="${s.id}" data-share="${escapeHTML(s.share_string)}">Copy link</button>`
        : '';
      const nameSuffix = s.status === 'invalid' ? ` <span class="text-amber-700">(Re-share needed)</span>` : '';
      li.innerHTML = `
        <div class="min-w-0 flex-1">
          <div class="text-sm font-medium text-stone-800 truncate">${escapeHTML(s.tag_name)}${nameSuffix}</div>
          <div class="text-[11px] text-stone-500">${statusPrefix}${s.followers} followers · ${s.clips_pushed} clips pushed · since ${relTime(s.created_at)}</div>
        </div>
        <div class="flex gap-2 shrink-0 flex-wrap justify-end">
          <button class="share-logs-pub border border-stone-200 hover:border-stone-300 hover:bg-stone-100 text-stone-600 text-[11px] font-medium py-1.5 px-3 rounded-md inline-flex items-center gap-1" data-pubid="${s.id}" data-name="${escapeHTML(s.tag_name)}" aria-label="View logs" title="View logs">${ICON_LOGS}Logs</button>
          ${pauseBtn}
          ${qrBtn}
          ${copyLinkBtn}
          <button class="share-stop border border-stone-200 hover:bg-red-50 hover:border-red-300 text-stone-600 hover:text-red-600 text-[11px] font-medium py-1.5 px-3 rounded-md" data-tagid="${s.tag_id}">Stop</button>
        </div>`;
      pubList.appendChild(li);
    });
  }

  function renderFollows(follows) {
    followList.innerHTML = '';
    if (follows.length === 0) {
      followList.appendChild(emptyRow('Not following anyone. Paste a share link someone gave you to receive their clips into a tag here.'));
    }
    follows.forEach(f => {
      const li = document.createElement('li');
      li.className = 'bg-white border border-stone-200 rounded-md px-4 py-3 flex items-center justify-between gap-3';
      const status = followStatusPill(f);
      // Hide Refresh when paused — reconnect has no effect on a paused follow.
      const refreshBtn = f.paused
        ? ''
        : `<button class="share-reconnect border border-stone-200 hover:border-stone-300 hover:bg-stone-100 text-stone-600 text-[11px] font-medium py-1.5 px-3 rounded-md inline-flex items-center gap-1" data-id="${f.id}" aria-label="Reconnect now" title="Reconnect now">${ICON_REFRESH}Refresh</button>`;
      const pauseBtn = `<button class="share-toggle-follow-pause border border-stone-200 hover:border-stone-300 hover:bg-stone-100 text-stone-600 text-[11px] font-medium py-1.5 px-3 rounded-md inline-flex items-center gap-1" data-id="${f.id}" data-paused="${f.paused ? '1' : '0'}" aria-label="${f.paused ? 'Resume follow' : 'Pause follow'}" title="${f.paused ? 'Resume follow' : 'Pause follow'}">${f.paused ? ICON_PLAY : ICON_PAUSE}${f.paused ? 'Resume' : 'Pause'}</button>`;
      li.innerHTML = `
        <div class="min-w-0 flex-1">
          <div class="text-sm font-medium text-stone-800 truncate">${escapeHTML(f.local_tag_name)}</div>
          <div class="text-[11px] text-stone-500">${status} · ${f.clips_received} clips received · since ${relTime(f.created_at)}</div>
        </div>
        <div class="flex gap-2 shrink-0">
          <button class="share-logs-follow border border-stone-200 hover:border-stone-300 hover:bg-stone-100 text-stone-600 text-[11px] font-medium py-1.5 px-3 rounded-md inline-flex items-center gap-1" data-id="${f.id}" data-name="${escapeHTML(f.local_tag_name)}" aria-label="View logs" title="View logs">${ICON_LOGS}Logs</button>
          ${refreshBtn}
          ${pauseBtn}
          <button class="share-edit-follow border border-stone-200 hover:border-stone-300 hover:bg-stone-100 text-stone-600 text-[11px] font-medium py-1.5 px-3 rounded-md" data-id="${f.id}" data-tag="${escapeHTML(f.local_tag_name)}">Edit</button>
          <button class="share-unfollow border border-stone-200 hover:bg-red-50 hover:border-red-300 text-stone-600 hover:text-red-600 text-[11px] font-medium py-1.5 px-3 rounded-md" data-id="${f.id}">Unfollow</button>
        </div>`;
      followList.appendChild(li);
    });
  }

  function syncStatusPill(s) {
    if (s.paused || s.status === 'paused') return '<span class="inline-block w-1.5 h-1.5 rounded-full bg-amber-500 mr-1.5"></span>Paused';
    if (s.status === 'syncing') return '<span class="inline-block w-1.5 h-1.5 rounded-full bg-sky-500 mr-1.5 animate-pulse"></span>Syncing…';
    if (s.status === 'synced') return `<span class="inline-block w-1.5 h-1.5 rounded-full bg-emerald-500 mr-1.5"></span>Synced · ${s.online_peers} peer${s.online_peers === 1 ? '' : 's'} online`;
    if (s.known_peers > 0) return `<span class="inline-block w-1.5 h-1.5 rounded-full bg-stone-400 mr-1.5"></span>Waiting for peers · ${s.known_peers} known`;
    return '<span class="inline-block w-1.5 h-1.5 rounded-full bg-stone-400 mr-1.5"></span>Waiting for peers';
  }

  function renderSyncs(syncs) {
    if (!syncList) return;
    syncList.innerHTML = '';
    if (syncs.length === 0) {
      syncList.appendChild(emptyRow('No two-way synced tags yet. Sync a tag to keep its clips, subtags, edits, and deletes in sync across devices.'));
      return;
    }
    syncs.forEach(s => {
      const li = document.createElement('li');
      li.className = 'bg-white border border-stone-200 rounded-md px-4 py-3 flex items-center justify-between gap-3';
      const status = syncStatusPill(s);
      const lastSync = s.last_synced_at ? `last synced ${relTime(s.last_synced_at)}` : `since ${relTime(s.created_at)}`;
      const refreshBtn = s.paused
        ? ''
        : `<button class="sync-reconnect border border-stone-200 hover:border-stone-300 hover:bg-stone-100 text-stone-600 text-[11px] font-medium py-1.5 px-3 rounded-md inline-flex items-center gap-1" data-id="${s.id}" aria-label="Sync now" title="Sync now">${ICON_REFRESH}Sync now</button>`;
      const pauseBtn = `<button class="sync-toggle-pause border border-stone-200 hover:border-stone-300 hover:bg-stone-100 text-stone-600 text-[11px] font-medium py-1.5 px-3 rounded-md inline-flex items-center gap-1" data-id="${s.id}" data-paused="${s.paused ? '1' : '0'}" aria-label="${s.paused ? 'Resume sync' : 'Pause sync'}" title="${s.paused ? 'Resume sync' : 'Pause sync'}">${s.paused ? ICON_PLAY : ICON_PAUSE}${s.paused ? 'Resume' : 'Pause'}</button>`;
      const qrBtn = s.invite_string
        ? `<button class="sync-show-qr border border-stone-200 hover:border-stone-300 hover:bg-stone-100 text-stone-600 text-[11px] font-medium py-1.5 px-3 rounded-md inline-flex items-center gap-1" data-id="${s.id}" data-name="${escapeHTML(s.local_tag_name)}" data-invite="${escapeHTML(s.invite_string)}" aria-label="Show QR code" title="Show QR code">${ICON_QR}QR</button>`
        : '';
      const copyInviteBtn = s.invite_string
        ? `<button class="sync-copy-invite border border-stone-200 hover:bg-stone-100 text-stone-600 text-[11px] font-medium py-1.5 px-3 rounded-md" data-id="${s.id}" data-invite="${escapeHTML(s.invite_string)}">Copy invite</button>`
        : '';
      li.innerHTML = `
        <div class="min-w-0 flex-1">
          <div class="flex items-center gap-2 min-w-0">
            <span class="text-sm font-medium text-stone-800 truncate">${escapeHTML(s.local_tag_name)}</span>
            <span class="text-[10px] font-medium text-stone-500 bg-stone-100 border border-stone-200 rounded px-1.5 py-0.5 shrink-0">Two-way</span>
          </div>
          <div class="text-[11px] text-stone-500">${status} · ${s.clip_count} clip${s.clip_count === 1 ? '' : 's'} · ${lastSync}</div>
        </div>
        <div class="flex gap-2 shrink-0 flex-wrap justify-end">
          <button class="sync-logs border border-stone-200 hover:border-stone-300 hover:bg-stone-100 text-stone-600 text-[11px] font-medium py-1.5 px-3 rounded-md inline-flex items-center gap-1" data-id="${s.id}" data-name="${escapeHTML(s.local_tag_name)}" aria-label="View logs" title="View logs">${ICON_LOGS}Logs</button>
          ${refreshBtn}
          ${pauseBtn}
          ${qrBtn}
          ${copyInviteBtn}
          <button class="sync-stop border border-stone-200 hover:bg-red-50 hover:border-red-300 text-stone-600 hover:text-red-600 text-[11px] font-medium py-1.5 px-3 rounded-md" data-id="${s.id}">Stop</button>
        </div>`;
      syncList.appendChild(li);
    });
  }

  async function refresh() {
    try {
      const status = await window.go.main.ShareService.GetShareStatus();
      renderSyncs(status.syncs || []);
      renderPublications(status.shares || []);
      renderFollows(status.follows || []);
      updateIndicator(
        (status.syncs && status.syncs.length > 0) ||
        (status.shares && status.shares.length > 0) ||
        (status.follows && status.follows.length > 0)
      );
    } catch (e) {
      console.error('share: refresh failed', e);
      // Blank lists read as "nothing shared"; say the load failed instead.
      // Only over lists that show nothing real: a transient failure must not
      // replace what a later refresh will confirm.
      const showsNothing = (list) => !list || !list.querySelector('li:not([data-share-empty])');
      if (showsNothing(syncList) && showsNothing(pubList) && showsNothing(followList)) {
        if (syncList) syncList.innerHTML = '';
        pubList.innerHTML = '';
        followList.innerHTML = '';
        pubList.appendChild(emptyRow('Could not load sharing status: ' + ((e && e.message) || String(e))));
      }
    }
  }

  // Open create-share modal: fill tag picker fresh each time.
  // Extracted so folder-context-menu (Share action) can open the modal
  // with a tag pre-selected via openShareFlowForTag(tagID).
  async function openShareModalForTag(preselectTagID, defaultMode = 'share') {
    try {
      const tags = await window.go.main.App.GetTags();
      if (!tags || tags.length === 0) {
        // An empty picker whose only answer was "Pick a tag first".
        if (typeof showToast === 'function') {
          showToast('No tags yet. Tag a clip from its menu (Tags), or create a folder in folder mode, then share it here.');
        }
        return;
      }
      tagSelect.innerHTML = '';
      (tags || []).forEach(t => {
        const o = document.createElement('option');
        o.value = t.id;
        o.textContent = t.name;
        tagSelect.appendChild(o);
      });
      if (preselectTagID !== undefined && preselectTagID !== null) {
        tagSelect.value = String(preselectTagID);
      }
      if (modeShareRadio && modeSyncRadio) {
        modeSyncRadio.checked = (defaultMode === 'sync');
        modeShareRadio.checked = (defaultMode !== 'sync');
      }
      syncCreateModalModeLabels();
      createShareOpGen++;
      confirmBtn.disabled = false;
      pickerSec.classList.remove('hidden');
      resultSec.classList.add('hidden');
      if (stringBox) stringBox.textContent = '';
      qrBox.classList.add('hidden');
      qrBox.innerHTML = '';
      if (qrToggleBtn) {
        qrToggleBtn.textContent = 'Show QR';
        qrToggleBtn.setAttribute('aria-expanded', 'false');
      }
      createModal.removeAttribute('inert');
      createModal.classList.remove('hidden');
      createShareFocus.open(tagSelect);
    } catch (e) {
      console.error(e);
    }
  }

  if (modeShareRadio) modeShareRadio.addEventListener('change', syncCreateModalModeLabels);
  if (modeSyncRadio) modeSyncRadio.addEventListener('change', syncCreateModalModeLabels);

  if (addSyncBtn) addSyncBtn.addEventListener('click', () => openShareModalForTag(null, 'sync'));
  addShareBtn.addEventListener('click', () => openShareModalForTag(null, 'share'));

  async function openShareFlowForTag(tagID) {
    if (typeof switchView === 'function') switchView('share');
    await openShareModalForTag(tagID, 'share');
  }
  window.openShareFlowForTag = openShareFlowForTag;

  function closeCreateShareModal() {
    createShareOpGen++;
    confirmBtn.disabled = false;
    createModal.classList.add('hidden');
    createModal.setAttribute('inert', '');
    if (stringBox) stringBox.textContent = '';
    if (qrBox) {
      qrBox.innerHTML = '';
      qrBox.classList.add('hidden');
    }
    if (qrToggleBtn) {
      qrToggleBtn.textContent = 'Show QR';
      qrToggleBtn.setAttribute('aria-expanded', 'false');
    }
    createShareFocus.close();
  }

  document.querySelectorAll('.create-share-close').forEach(b => b.addEventListener('click', closeCreateShareModal));
  if (createModal) {
    createModal.addEventListener('click', (e) => {
      if (e.target === createModal) closeCreateShareModal();
    });
  }

  async function submitCreateShare() {
    const tagID = parseInt(tagSelect.value, 10);
    if (!(tagID > 0)) {
      if (typeof showToast === 'function') showToast('Pick a tag first.', 'error');
      return;
    }
    const isSyncMode = !!(modeSyncRadio && modeSyncRadio.checked);
    // A second click while StartShare/StartSync is in flight would start it twice.
    if (confirmBtn.disabled) return;
    confirmBtn.disabled = true;
    const myGen = ++createShareOpGen;
    try {
      const selectedTagLabel = tagSelect.options[tagSelect.selectedIndex]?.textContent || 'this tag';
      if (isSyncMode) {
        const info = await window.go.main.ShareService.StartSync(tagID);
        await refresh();
        if (myGen !== createShareOpGen) return;
        const tagName = info.local_tag_name || selectedTagLabel;
        stringBox.textContent = info.invite_string;
        createCopyDefaultLabel = 'Copy invite';
        if (copyBtn) copyBtn.textContent = createCopyDefaultLabel;
        if (resultLabel) resultLabel.textContent = 'Sync invite link';
        if (resultDesc) resultDesc.textContent = `On Android, open Sync → Scan QR. Your tag name ("${tagName}") will be suggested and can be customized locally.`;
        setWarningContent(resultWarn, 'Treat this like a password. Anyone with this invite link can read, edit, and delete clips in this synced tag.');
        renderQRInto(qrBox, info.invite_string, 4);
        qrBox.classList.remove('hidden');
        if (qrToggleBtn) {
          qrToggleBtn.textContent = 'Hide QR';
          qrToggleBtn.setAttribute('aria-expanded', 'true');
        }
      } else {
        const info = await window.go.main.ShareService.StartShare(tagID);
        await refresh();
        if (myGen !== createShareOpGen) return;
        stringBox.textContent = info.share_string;
        createCopyDefaultLabel = 'Copy link';
        if (copyBtn) copyBtn.textContent = createCopyDefaultLabel;
        if (resultLabel) resultLabel.textContent = 'Share link';
        if (resultDesc) resultDesc.textContent = "On Android, open Sync → Scan QR, or paste this link on another device. Forward-only — followers won't see past clips.";
        setWarningContent(resultWarn, 'Treat this like a password. It contains the decryption key.');
        renderQRInto(qrBox, info.share_string, 4);
        qrBox.classList.remove('hidden');
        if (qrToggleBtn) {
          qrToggleBtn.textContent = 'Hide QR';
          qrToggleBtn.setAttribute('aria-expanded', 'true');
        }
      }
      pickerSec.classList.add('hidden');
      resultSec.classList.remove('hidden');
      requestAnimationFrame(() => {
        if (myGen === createShareOpGen && copyBtn) copyBtn.focus();
      });
    } catch (e) {
      if (myGen !== createShareOpGen) return;
      // Surface the Go error via toast — alert() is unreliable in the
      // Wails webview on macOS and silently swallows the message.
      const msg = (e && e.message) ? e.message : String(e);
      console.error('share: create failed', e);
      if (typeof showToast === 'function') showToast(msg, 'error');
    } finally {
      if (myGen === createShareOpGen) {
        confirmBtn.disabled = false;
      }
    }
  }

  if (createForm) {
    createForm.addEventListener('submit', (e) => {
      e.preventDefault();
      submitCreateShare();
    });
  } else {
    confirmBtn.addEventListener('click', submitCreateShare);
  }

  copyBtn.addEventListener('click', async () => {
    const text = stringBox.textContent;
    if (await copyTextQuietly(text)) {
      copyBtn.textContent = 'Copied';
      announceLive('Copied to clipboard');
      setTimeout(() => { copyBtn.textContent = createCopyDefaultLabel; }, 1500);
    } else if (typeof showToast === 'function') {
      showToast('Could not copy the link.', 'error');
    }
  });

  qrToggleBtn.addEventListener('click', () => {
    if (!qrBox.classList.contains('hidden')) {
      qrBox.classList.add('hidden');
      qrBox.innerHTML = '';
      qrToggleBtn.textContent = 'Show QR';
      qrToggleBtn.setAttribute('aria-expanded', 'false');
      return;
    }
    const text = stringBox.textContent;
    renderQRInto(qrBox, text, 4);
    qrBox.classList.remove('hidden');
    qrToggleBtn.textContent = 'Hide QR';
    qrToggleBtn.setAttribute('aria-expanded', 'true');
  });

  // Two-Way Sync list actions (delegation).
  if (syncList) syncList.addEventListener('click', async (e) => {
    const qrBtn = e.target.closest('.sync-show-qr');
    if (qrBtn) {
      const sid = qrBtn.dataset.id || '';
      const tagName = qrBtn.dataset.name || 'sync';
      openShareQRModal({
        title: `Sync invite QR · ${tagName}`,
        subtitle: `On Android, open Sync → Scan QR. Your tag name ("${tagName}") will be suggested and can be customized locally.`,
        value: qrBtn.dataset.invite || '',
        warn: 'Treat this like a password. Anyone with this invite link can read, edit, and delete clips in this synced tag.',
        copyLabel: 'Copy invite',
        returnSelector: sid ? `#share-syncs-list .sync-show-qr[data-id="${sid}"]` : '',
      });
      return;
    }
    const logsBtn = e.target.closest('.sync-logs');
    if (logsBtn) {
      openShareLogsModal({
        syncID: parseInt(logsBtn.dataset.id, 10),
        title: `Sync logs · ${logsBtn.dataset.name || 'sync'}`,
      });
      return;
    }
    const reconnect = e.target.closest('.sync-reconnect');
    if (reconnect) {
      const sid = parseInt(reconnect.dataset.id, 10);
      reconnect.disabled = true;
      reconnect.classList.add('opacity-50');
      try {
        await window.go.main.ShareService.ReconnectSync(sid);
        if (typeof showToast === 'function') showToast('Syncing now…');
      } catch (err) {
        const msg = (err && err.message) ? err.message : String(err);
        if (typeof showToast === 'function') showToast('Sync refresh failed: ' + msg, 'error');
      } finally {
        setTimeout(() => {
          reconnect.disabled = false;
          reconnect.classList.remove('opacity-50');
        }, 1200);
      }
      return;
    }
    const togglePause = e.target.closest('.sync-toggle-pause');
    if (togglePause) {
      const sid = parseInt(togglePause.dataset.id, 10);
      const paused = togglePause.dataset.paused === '1';
      togglePause.disabled = true;
      try {
        if (paused) {
          await window.go.main.ShareService.ResumeSync(sid);
          if (typeof showToast === 'function') showToast('Sync resumed.');
        } else {
          await window.go.main.ShareService.PauseSync(sid);
          if (typeof showToast === 'function') showToast('Sync paused.');
        }
        await refresh();
      } catch (err) {
        const msg = (err && err.message) ? err.message : String(err);
        if (typeof showToast === 'function') showToast((paused ? 'Resume' : 'Pause') + ' failed: ' + msg, 'error');
      } finally {
        setTimeout(() => { togglePause.disabled = false; }, 800);
      }
      return;
    }
    const copy = e.target.closest('.sync-copy-invite');
    if (copy) {
      if (await copyTextQuietly(copy.dataset.invite)) {
        copy.textContent = 'Copied';
        announceLive('Sync invite copied to clipboard');
        setTimeout(() => copy.textContent = 'Copy invite', 1500);
      } else if (typeof showToast === 'function') {
        showToast('Could not copy the invite link.', 'error');
      }
      return;
    }
    const stop = e.target.closest('.sync-stop');
    if (stop) {
      const sid = parseInt(stop.dataset.id, 10);
      if (stop.dataset.arm !== '1') {
        stop.dataset.arm = '1';
        const orig = stop.textContent;
        stop.textContent = 'Click again to stop';
        announceLive('Click again within 4 seconds to stop syncing');
        const timer = setTimeout(() => {
          stop.dataset.arm = '';
          stop.textContent = orig;
        }, 4000);
        stop.dataset.armTimer = String(timer);
        return;
      }
      clearTimeout(parseInt(stop.dataset.armTimer, 10));
      try {
        await window.go.main.ShareService.StopSync(sid);
        if (typeof showToast === 'function') showToast('Sync stopped. Local clips were kept.');
        await refresh();
      } catch (err) {
        const msg = (err && err.message) ? err.message : String(err);
        if (typeof showToast === 'function') showToast('Stop sync failed: ' + msg, 'error');
      }
    }
  });

  // Publication list actions (delegation).
  pubList.addEventListener('click', async (e) => {
    const logsBtn = e.target.closest('.share-logs-pub');
    if (logsBtn) {
      openShareLogsModal({
        publicationID: parseInt(logsBtn.dataset.pubid, 10),
        title: `Logs · ${logsBtn.dataset.name || 'share'}`,
      });
      return;
    }
    const togglePause = e.target.closest('.share-toggle-pause');
    if (togglePause) {
      const tagID = parseInt(togglePause.dataset.tagid, 10);
      const paused = togglePause.dataset.paused === '1';
      togglePause.disabled = true;
      try {
        if (paused) {
          await window.go.main.ShareService.ResumeShare(tagID);
          if (typeof showToast === 'function') showToast('Share resumed.');
        } else {
          await window.go.main.ShareService.PauseShare(tagID);
          if (typeof showToast === 'function') showToast('Share paused.');
        }
      } catch (err) {
        const msg = (err && err.message) ? err.message : String(err);
        console.error('share: pause/resume share failed', err);
        if (typeof showToast === 'function') showToast((paused ? 'Resume' : 'Pause') + ' failed: ' + msg, 'error');
      } finally {
        setTimeout(() => { togglePause.disabled = false; }, 800);
      }
      return;
    }
    const qrBtn = e.target.closest('.share-show-qr');
    if (qrBtn) {
      const pid = qrBtn.dataset.id || '';
      const tagName = qrBtn.dataset.name || 'share';
      openShareQRModal({
        title: `Share link QR · ${tagName}`,
        subtitle: `On Android, open Sync → Scan QR to follow this one-way broadcast ("${tagName}").`,
        value: qrBtn.dataset.share || '',
        warn: 'Treat this like a password. It contains the decryption key.',
        copyLabel: 'Copy link',
        returnSelector: pid ? `#share-publications-list .share-show-qr[data-id="${pid}"]` : '',
      });
      return;
    }
    const copy = e.target.closest('.share-copy-link');
    const stop = e.target.closest('.share-stop');
    if (copy) {
      if (await copyTextQuietly(copy.dataset.share)) {
        copy.textContent = 'Copied';
        announceLive('Share link copied to clipboard');
        setTimeout(() => copy.textContent = 'Copy link', 1500);
      } else if (typeof showToast === 'function') {
        showToast('Could not copy the link.', 'error');
      }
      return;
    }
    if (stop) {
      const tagID = parseInt(stop.dataset.tagid, 10);
      // Two-step confirm: first click asks, second click within 4s commits.
      // Native confirm() is unreliable inside the Wails webview on macOS.
      if (stop.dataset.arm !== '1') {
        stop.dataset.arm = '1';
        const orig = stop.textContent;
        stop.textContent = 'Click again to stop';
        const timer = setTimeout(() => {
          stop.dataset.arm = '';
          stop.textContent = orig;
        }, 4000);
        stop.dataset.armTimer = String(timer);
        return;
      }
      clearTimeout(parseInt(stop.dataset.armTimer, 10));
      try {
        await window.go.main.ShareService.StopShare(tagID);
        if (typeof showToast === 'function') showToast('Share stopped.');
        await refresh();
      } catch (err) {
        const msg = (err && err.message) ? err.message : String(err);
        console.error('share: StopShare failed', err);
        if (typeof showToast === 'function') showToast('Stop failed: ' + msg, 'error');
      }
    }
  });

  // --- Unified Follow / Join Sync modal ---

  // Client-side format check for mp-share:v1: or mp-sync:v1: links.
  // Returns 'share' | 'sync' | null.
  function detectLinkMode(s) {
    if (!s) return null;
    if (s.startsWith('mp-share:v1:')) {
      const blob = s.substring('mp-share:v1:'.length);
      return (blob && /^[A-Za-z0-9_-]+$/.test(blob)) ? 'share' : null;
    }
    if (s.startsWith('mp-sync:v1:')) {
      const blob = s.substring('mp-sync:v1:'.length);
      return (blob && /^[A-Za-z0-9_-]+$/.test(blob)) ? 'sync' : null;
    }
    return null;
  }

  // Translate a raw error message from the Wails boundary into a UI state.
  // Wails serializes Go errors to plain strings so we pattern-match on
  // stable substrings produced by share_manager.go and sync_manager.go.
  function mapShareError(raw) {
    const s = String((raw && raw.message) || raw || '').toLowerCase();
    if (s.includes('cannot follow your own share') || s.includes("can't join yourself")) {
      return { kind: 'self', msg: "This is your own link — you can't connect to yourself." };
    }
    if (s.includes('invalid share string') || s.includes('invalid sync invite') || s.includes('peer id')) {
      return { kind: 'invalid', msg: 'Not a valid share or sync link.' };
    }
    if (s.includes('already syncing this group')) {
      return { kind: 'generic', msg: String((raw && raw.message) || raw) };
    }
    if (s.includes('initial dial') || s.includes('dht find peer') ||
        s.includes('dial') || s.includes('connect')) {
      return { kind: 'unreachable', msg: "Can't reach that peer right now. They may be offline or on a different network." };
    }
    return { kind: 'generic', msg: String((raw && raw.message) || raw || 'Unknown error') };
  }

  // Modal state machine. `followAnywayArmed` is a sticky flag that lets the
  // user proceed through the tag-picker after an unreachable error.
  let followState = 'idle';
  let followMode = 'share'; // 'share' | 'sync'
  let followAnywayArmed = false;
  let latestReqID = 0;         // race guard — stale probe results are discarded
  let connectDebounceTimer = null;
  let autocompleteHandle = null;

  function hide(...els) { els.forEach(el => el && el.classList.add('hidden')); }
  function show(...els) { els.forEach(el => el && el.classList.remove('hidden')); }

  function syncModeButtonLabels() {
    if (followMode === 'sync') {
      followConfirmBtn.textContent = 'Join Sync';
      if (followAnywayBtn) followAnywayBtn.textContent = 'Join anyway';
    } else {
      followConfirmBtn.textContent = 'Follow';
      if (followAnywayBtn) followAnywayBtn.textContent = 'Follow anyway';
    }
  }

  function updateConfirmEnabled() {
    const tagOK = window.TagAutocomplete && window.TagAutocomplete.isCreatableName(followTagInput.value);
    const canCommit = (followState === 'connected' || (followState === 'unreachable' && followAnywayArmed));
    followConfirmBtn.disabled = !(canCommit && tagOK);
  }

  function setFollowState(s, ctx) {
    followState = s;
    hide(followInvalid, followSelf, followSyncNotice, followConnecting, followUnreachable, followTagSec, followErr);
    followAnywayArmed = false;
    syncModeButtonLabels();

    switch (s) {
      case 'idle':
        break;
      case 'invalidFormat':
        show(followInvalid);
        break;
      case 'connecting':
        if (followMode === 'sync') show(followSyncNotice);
        show(followConnecting);
        break;
      case 'connected':
        if (followMode === 'sync') show(followSyncNotice);
        show(followTagSec);
        requestAnimationFrame(() => followTagInput.focus());
        break;
      case 'selfFollow':
        show(followSelf);
        break;
      case 'unreachable':
        if (followMode === 'sync') show(followSyncNotice);
        if (ctx && ctx.msg) followUnreachableMsg.textContent = ctx.msg;
        show(followUnreachable);
        break;
      case 'error':
        if (ctx && ctx.msg) followErr.textContent = ctx.msg;
        show(followErr);
        break;
      case 'committing':
        break;
    }
    updateConfirmEnabled();
  }

  function armFollowAnyway() {
    if (followState !== 'unreachable') return;
    followAnywayArmed = true;
    show(followTagSec);
    requestAnimationFrame(() => followTagInput.focus());
    updateConfirmEnabled();
  }

  function resetFollowModal() {
    latestReqID++;      // invalidate any pending dial
    clearTimeout(connectDebounceTimer);
    followString.value = '';
    followTagInput.value = '';
    followMode = 'share';
    followAnywayArmed = false;
    syncModeButtonLabels();
    setFollowState('idle');
    if (autocompleteHandle) { autocompleteHandle.destroy(); autocompleteHandle = null; }
  }

  async function runConnect(linkStr, mode) {
    const my = ++latestReqID;
    followMode = mode;
    setFollowState('connecting');
    try {
      if (mode === 'sync') {
        await window.go.main.ShareService.TestSyncConnection(linkStr);
      } else {
        await window.go.main.ShareService.TestFollowConnection(linkStr);
      }
      if (my !== latestReqID) return;
      setFollowState('connected');
    } catch (e) {
      if (my !== latestReqID) return;
      const mapped = mapShareError(e);
      if (mapped.kind === 'self') setFollowState('selfFollow');
      else if (mapped.kind === 'invalid') setFollowState('invalidFormat');
      else if (mapped.kind === 'generic') setFollowState('error', { msg: mapped.msg });
      else setFollowState('unreachable', { msg: mapped.msg });
    }
  }

  // --- Listeners ---

  addFollowBtn.addEventListener('click', () => {
    resetFollowModal();
    followModal.removeAttribute('inert');
    followModal.classList.remove('hidden');
    followModalFocus.open(followString);
    // Attach autocomplete once per open — it destroys on close.
    if (window.TagAutocomplete && !autocompleteHandle) {
      autocompleteHandle = window.TagAutocomplete.attach(followTagInput, {
        getTags: async () => window.go.main.App.GetTags(),
        onSelect: (val) => {
          followTagInput.value = val;
          updateConfirmEnabled();
        },
      });
    }
  });

  function closeFollowShareModal() {
    followModal.classList.add('hidden');
    followModal.setAttribute('inert', '');
    resetFollowModal();
    followModalFocus.close();
  }

  document.querySelectorAll('.follow-share-close').forEach(b => b.addEventListener('click', closeFollowShareModal));
  if (followModal) {
    followModal.addEventListener('click', (e) => {
      if (e.target === followModal) closeFollowShareModal();
    });
  }

  followString.addEventListener('input', () => {
    // Bump immediately so any in-flight dial is discarded the moment the user edits.
    latestReqID++;
    clearTimeout(connectDebounceTimer);

    const val = followString.value.trim();
    if (!val) { followMode = 'share'; setFollowState('idle'); return; }
    const mode = detectLinkMode(val);
    if (!mode) { followMode = 'share'; setFollowState('invalidFormat'); return; }
    followMode = mode;
    // Clear any prior connected/unreachable state immediately so stale
    // buttons cannot fire during the 400ms debounce window.
    setFollowState('idle');

    // 400ms debounce before hitting the backend — pastes land as a single
    // input event so the delay only matters if the user keeps typing.
    connectDebounceTimer = setTimeout(() => runConnect(val, mode), 400);
  });

  followTagInput.addEventListener('input', updateConfirmEnabled);

  followRetryBtn.addEventListener('click', () => {
    const val = followString.value.trim();
    const mode = detectLinkMode(val);
    if (!val || !mode) return;
    runConnect(val, mode);
  });

  followAnywayBtn.addEventListener('click', () => {
    armFollowAnyway();
  });

  followConfirmBtn.addEventListener('click', async () => {
    const s = followString.value.trim();
    const tagName = followTagInput.value.trim();
    if (!tagName) {
      followErr.textContent = 'Local tag name required';
      show(followErr);
      return;
    }
    const mode = detectLinkMode(s) || followMode;
    const usingFallback = (followState === 'unreachable' && followAnywayArmed);
    const prevState = followState;
    setFollowState('committing');
    followConfirmBtn.disabled = true;
    const origLabel = followConfirmBtn.textContent;
    followConfirmBtn.textContent = mode === 'sync' ? 'Joining…' : 'Following…';
    try {
      if (mode === 'sync') {
        if (usingFallback) {
          await window.go.main.ShareService.JoinSyncWithoutDial(s, tagName);
        } else {
          await window.go.main.ShareService.JoinSync(s, tagName);
        }
      } else {
        if (usingFallback) {
          await window.go.main.ShareService.FollowWithoutDial(s, tagName);
        } else {
          await window.go.main.ShareService.Follow(s, tagName);
        }
      }
      closeFollowShareModal();
      await refresh();
      if (typeof loadTags === 'function') loadTags();
    } catch (e) {
      const mapped = mapShareError(e);
      setFollowState(prevState);
      followConfirmBtn.textContent = origLabel;
      if (mapped.kind === 'unreachable') {
        setFollowState('unreachable', { msg: mapped.msg });
      } else {
        if (usingFallback && prevState === 'unreachable') {
          armFollowAnyway();
        }
        followErr.textContent = mapped.msg;
        show(followErr);
      }
      updateConfirmEnabled();
    }
  });

  followList.addEventListener('click', async (e) => {
    const logsBtn = e.target.closest('.share-logs-follow');
    if (logsBtn) {
      openShareLogsModal({
        followID: parseInt(logsBtn.dataset.id, 10),
        title: `Logs · ${logsBtn.dataset.name || 'follow'}`,
      });
      return;
    }
    const togglePause = e.target.closest('.share-toggle-follow-pause');
    if (togglePause) {
      const id = parseInt(togglePause.dataset.id, 10);
      const paused = togglePause.dataset.paused === '1';
      togglePause.disabled = true;
      try {
        if (paused) {
          await window.go.main.ShareService.ResumeFollow(id);
          if (typeof showToast === 'function') showToast('Follow resumed.');
        } else {
          await window.go.main.ShareService.PauseFollow(id);
          if (typeof showToast === 'function') showToast('Follow paused.');
        }
      } catch (err) {
        const msg = (err && err.message) ? err.message : String(err);
        console.error('share: pause/resume follow failed', err);
        if (typeof showToast === 'function') showToast((paused ? 'Resume' : 'Pause') + ' failed: ' + msg, 'error');
      } finally {
        setTimeout(() => { togglePause.disabled = false; }, 800);
      }
      return;
    }
    const edit = e.target.closest('.share-edit-follow');
    if (edit) {
      openEditFollowModal(parseInt(edit.dataset.id, 10), edit.dataset.tag || '');
      return;
    }
    const reconnect = e.target.closest('.share-reconnect');
    if (reconnect) {
      const rid = parseInt(reconnect.dataset.id, 10);
      reconnect.disabled = true;
      reconnect.classList.add('opacity-50');
      try {
        await window.go.main.ShareService.ReconnectFollow(rid);
        if (typeof showToast === 'function') showToast('Reconnecting…');
      } catch (err) {
        const msg = (err && err.message) ? err.message : String(err);
        console.error('share: ReconnectFollow failed', err);
        if (typeof showToast === 'function') showToast('Reconnect failed: ' + msg, 'error');
      } finally {
        // The share:follow-updated event will typically re-render this list
        // and replace the button, so re-enabling here is mostly defensive in
        // case the backend emits no status change (e.g. already offline).
        setTimeout(() => {
          reconnect.disabled = false;
          reconnect.classList.remove('opacity-50');
        }, 1500);
      }
      return;
    }
    const un = e.target.closest('.share-unfollow');
    if (!un) return;
    const id = parseInt(un.dataset.id, 10);
    // Same two-step confirm as share-stop: first click arms, second commits.
    if (un.dataset.arm !== '1') {
      un.dataset.arm = '1';
      const orig = un.textContent;
      un.textContent = 'Click again to unfollow';
      const timer = setTimeout(() => {
        un.dataset.arm = '';
        un.textContent = orig;
      }, 4000);
      un.dataset.armTimer = String(timer);
      return;
    }
    clearTimeout(parseInt(un.dataset.armTimer, 10));
    try {
      await window.go.main.ShareService.Unfollow(id);
      if (typeof showToast === 'function') showToast('Unfollowed.');
      await refresh();
    } catch (err) {
      const msg = (err && err.message) ? err.message : String(err);
      console.error('share: Unfollow failed', err);
      if (typeof showToast === 'function') showToast('Unfollow failed: ' + msg, 'error');
    }
  });

  // --- Edit follow tag modal ---

  const editFollowModal = document.getElementById('edit-follow-modal');
  const editFollowInput = document.getElementById('edit-follow-tag-input');
  const editFollowErr = document.getElementById('edit-follow-error');
  const editFollowSaveBtn = document.getElementById('edit-follow-save-btn');

  let editFollowID = null;
  let editFollowOriginalTag = '';
  let editFollowAutocomplete = null;
  const editFollowFocus = createModalFocus(editFollowModal);

  function openEditFollowModal(id, currentTag) {
    editFollowID = id;
    editFollowOriginalTag = currentTag || '';
    editFollowInput.value = editFollowOriginalTag;
    editFollowErr.classList.add('hidden');
    editFollowErr.textContent = '';
    editFollowSaveBtn.textContent = 'Save';
    updateEditSaveEnabled();
    editFollowModal.removeAttribute('inert');
    editFollowModal.classList.remove('hidden');
    if (window.TagAutocomplete && !editFollowAutocomplete) {
      editFollowAutocomplete = window.TagAutocomplete.attach(editFollowInput, {
        getTags: async () => window.go.main.App.GetTags(),
        onSelect: (val) => {
          editFollowInput.value = val;
          updateEditSaveEnabled();
        },
      });
    }
    editFollowFocus.open(editFollowInput);
  }

  function closeEditFollowModal() {
    editFollowModal.classList.add('hidden');
    editFollowModal.setAttribute('inert', '');
    if (editFollowAutocomplete) { editFollowAutocomplete.destroy(); editFollowAutocomplete = null; }
    editFollowID = null;
    editFollowOriginalTag = '';
    editFollowFocus.close();
  }

  function updateEditSaveEnabled() {
    const v = editFollowInput.value.trim();
    const tagOK = window.TagAutocomplete && window.TagAutocomplete.isCreatableName(v);
    // Disable if invalid (empty or empty path segments) or unchanged.
    editFollowSaveBtn.disabled = !tagOK || v === editFollowOriginalTag;
  }

  document.querySelectorAll('.edit-follow-close').forEach(b => b.addEventListener('click', closeEditFollowModal));
  if (editFollowModal) {
    editFollowModal.addEventListener('click', (e) => {
      if (e.target === editFollowModal) closeEditFollowModal();
    });
  }
  editFollowInput.addEventListener('input', updateEditSaveEnabled);

  editFollowSaveBtn.addEventListener('click', async () => {
    if (editFollowID == null) return;
    const newTag = editFollowInput.value.trim();
    if (!newTag) return;
    editFollowSaveBtn.disabled = true;
    const orig = editFollowSaveBtn.textContent;
    editFollowSaveBtn.textContent = 'Saving…';
    try {
      await window.go.main.ShareService.UpdateFollowTag(editFollowID, newTag);
      if (typeof showToast === 'function') showToast('Tag updated.');
      closeEditFollowModal();
      await refresh();
    } catch (e) {
      const msg = (e && e.message) ? e.message : String(e);
      console.error('share: UpdateFollowTag failed', e);
      editFollowErr.textContent = msg;
      editFollowErr.classList.remove('hidden');
      editFollowSaveBtn.textContent = orig;
      updateEditSaveEnabled();
    }
  });

  // --- Share Logs modal ---

  const shareLogsModal = document.getElementById('share-logs-modal');
  const shareLogsList = document.getElementById('share-logs-list');
  const shareLogsTitle = document.getElementById('share-logs-title');
  const shareLogsSubtitle = document.getElementById('share-logs-subtitle');
  const shareLogsRefreshBtn = document.getElementById('share-logs-refresh-btn');

  // State of the currently open logs view so Refresh knows what to re-fetch.
  let shareLogsFilter = { followID: 0, publicationID: 0, syncID: 0 };
  const shareLogsFocus = createModalFocus(shareLogsModal);

  function levelStyles(level) {
    if (level === 'error') return 'text-red-600';
    if (level === 'warn') return 'text-amber-700';
    return 'text-stone-700';
  }

  function fmtLogTime(sec) {
    const d = new Date(sec * 1000);
    // Use locale time formatting but keep it compact — HH:MM:SS.
    return d.toLocaleTimeString([], { hour12: false });
  }

  async function loadShareLogs() {
    try {
      let entries;
      if (shareLogsFilter.syncID > 0) {
        entries = await window.go.main.ShareService.GetSyncLogs(shareLogsFilter.syncID);
      } else {
        entries = await window.go.main.ShareService.GetShareLogs(
          shareLogsFilter.followID || 0,
          shareLogsFilter.publicationID || 0,
        );
      }
      renderShareLogs(entries || []);
    } catch (e) {
      console.error('share: GetShareLogs failed', e);
      shareLogsList.innerHTML = `<li class="text-red-600">Failed to load logs: ${escapeHTML((e && e.message) || String(e))}</li>`;
    }
  }

  function renderShareLogs(entries) {
    if (!entries.length) {
      shareLogsList.innerHTML = '<li class="text-stone-400">No log entries yet.</li>';
      return;
    }
    shareLogsList.innerHTML = entries.map(e => {
      const levelLabel = (e.level || 'info').toUpperCase();
      return `<li class="flex gap-2"><span class="text-stone-400 shrink-0">${fmtLogTime(e.timestamp)}</span><span class="${levelStyles(e.level)} shrink-0 w-10">${levelLabel}</span><span class="text-stone-700 break-words">${escapeHTML(e.message || '')}</span></li>`;
    }).join('');
  }

  function openShareLogsModal({ followID = 0, publicationID = 0, syncID = 0, title = 'Share logs' } = {}) {
    shareLogsFilter = { followID, publicationID, syncID };
    shareLogsTitle.textContent = title;
    shareLogsSubtitle.textContent = (followID || publicationID || syncID)
      ? 'Filtered log entries, newest first. In-memory only — cleared on app restart.'
      : 'Recent share-system events, newest first. In-memory only — cleared on app restart.';
    shareLogsModal.removeAttribute('inert');
    shareLogsModal.classList.remove('hidden');
    shareLogsFocus.open();
    loadShareLogs();
  }

  function closeShareLogsModal() {
    shareLogsModal.classList.add('hidden');
    shareLogsModal.setAttribute('inert', '');
    shareLogsList.innerHTML = '';
    shareLogsFocus.close();
  }

  document.querySelectorAll('.share-logs-close').forEach(b => b.addEventListener('click', closeShareLogsModal));
  if (shareLogsRefreshBtn) shareLogsRefreshBtn.addEventListener('click', loadShareLogs);
  shareLogsModal.addEventListener('click', (e) => {
    if (e.target === shareLogsModal) closeShareLogsModal();
  });

  // --- Share / Sync QR modal ---

  const shareQRModal = document.getElementById('share-qr-modal');
  const shareQRTitle = document.getElementById('share-qr-title');
  const shareQRSubtitle = document.getElementById('share-qr-subtitle');
  const shareQRCodeBox = document.getElementById('share-qr-code-box');
  const shareQRStringBox = document.getElementById('share-qr-string-box');
  const shareQRWarn = document.getElementById('share-qr-warn');
  const shareQRCopyBtn = document.getElementById('share-qr-copy-btn');

  let shareQRValue = '';
  let shareQRCopyLabel = 'Copy link';
  let shareQRReturnSelector = '';
  const shareQRFocus = shareQRModal ? createModalFocus(shareQRModal) : null;

  function openShareQRModal({ title, subtitle, value, warn, copyLabel = 'Copy link', returnSelector = '' } = {}) {
    if (!shareQRModal || !value) return;
    shareQRValue = value;
    shareQRCopyLabel = copyLabel;
    shareQRReturnSelector = returnSelector;
    if (shareQRTitle) shareQRTitle.textContent = title || 'QR Code';
    if (shareQRSubtitle) shareQRSubtitle.textContent = subtitle || 'On Android, open Sync → Scan QR to connect over Wi-Fi or the internet.';
    if (shareQRStringBox) shareQRStringBox.textContent = value;
    if (shareQRWarn && warn) setWarningContent(shareQRWarn, warn);
    if (shareQRCopyBtn) shareQRCopyBtn.textContent = copyLabel;
    renderQRInto(shareQRCodeBox, value, 4);
    shareQRModal.removeAttribute('inert');
    shareQRModal.classList.remove('hidden');
    if (shareQRFocus) shareQRFocus.open(shareQRCopyBtn);
  }

  function closeShareQRModal() {
    if (!shareQRModal) return;
    shareQRModal.classList.add('hidden');
    shareQRModal.setAttribute('inert', '');
    if (shareQRCodeBox) shareQRCodeBox.innerHTML = '';
    if (shareQRStringBox) shareQRStringBox.textContent = '';
    shareQRValue = '';
    const selector = shareQRReturnSelector;
    shareQRReturnSelector = '';
    if (shareQRFocus) shareQRFocus.close();
    if (selector) {
      const target = document.querySelector(selector);
      if (target && typeof target.focus === 'function') {
        target.focus();
      }
    }
  }

  if (shareQRModal) {
    document.querySelectorAll('.share-qr-close').forEach(b => b.addEventListener('click', closeShareQRModal));
    shareQRModal.addEventListener('click', (e) => {
      if (e.target === shareQRModal) closeShareQRModal();
    });
  }
  if (shareQRCopyBtn) {
    shareQRCopyBtn.addEventListener('click', async () => {
      if (!shareQRValue) return;
      if (await copyTextQuietly(shareQRValue)) {
        shareQRCopyBtn.textContent = 'Copied';
        announceLive('Copied to clipboard');
        setTimeout(() => { shareQRCopyBtn.textContent = shareQRCopyLabel; }, 1500);
      } else if (typeof showToast === 'function') {
        showToast('Could not copy the link.', 'error');
      }
    });
  }

  // Re-render on backend events.
  if (window.runtime && window.runtime.EventsOn) {
    window.runtime.EventsOn('share:publication-updated', refresh);
    window.runtime.EventsOn('share:publication-removed', refresh);
    window.runtime.EventsOn('share:follow-updated', refresh);
    window.runtime.EventsOn('share:follow-removed', refresh);
    window.runtime.EventsOn('share:sync-updated', refresh);

    // Coalesce live two-way sync gallery/tag updates so bursts trigger one reload.
    let syncUITimer = null;
    let syncNeedClips = false;
    let syncNeedTags = false;
    const scheduleSyncUIRefresh = (clips, tags) => {
      if (clips) syncNeedClips = true;
      if (tags) syncNeedTags = true;
      if (syncUITimer) return;
      syncUITimer = setTimeout(() => {
        syncUITimer = null;
        const doClips = syncNeedClips;
        const doTags = syncNeedTags;
        syncNeedClips = false;
        syncNeedTags = false;
        refresh();
        if (doTags && typeof loadTags === 'function') loadTags();
        if (doClips && typeof loadClips === 'function') loadClips();
      }, 250);
    };
    window.runtime.EventsOn('clip:created', (d) => { if (d && d.source === 'sync') scheduleSyncUIRefresh(true, false); });
    window.runtime.EventsOn('clip:updated', (d) => { if (d && d.source === 'sync') scheduleSyncUIRefresh(true, false); });
    window.runtime.EventsOn('clip:deleted', (d) => { if (d && d.source === 'sync') scheduleSyncUIRefresh(true, false); });
    window.runtime.EventsOn('tag:changed', (d) => { if (d && d.source === 'sync') scheduleSyncUIRefresh(true, true); });

    // A clip arrived from a followed share — refresh both the share
    // view (bumps clips_received on the follow row, and the nav
    // indicator, so this is not gated on the view being open) and the
    // clips gallery so the new clip shows up without a manual reload.
    //
    // The backend emits once per clip, so a follow catching up on a
    // backlog fires hundreds of these back to back. Coalesce a burst
    // into one refresh, one gallery reload and one summary toast: a
    // trailing debounce, capped so a steady trickle still lands at
    // least every SHARE_RECEIVED_MAX_WAIT_MS.
    const SHARE_RECEIVED_DEBOUNCE_MS = 300;
    const SHARE_RECEIVED_MAX_WAIT_MS = 2000;
    let shareReceivedTimer = null;
    let shareReceivedFirstAt = 0;
    let shareReceivedCount = 0;
    const flushShareReceived = () => {
      clearTimeout(shareReceivedTimer);
      shareReceivedTimer = null;
      shareReceivedFirstAt = 0;
      const count = shareReceivedCount;
      shareReceivedCount = 0;
      if (count === 0) return;
      refresh();
      if (typeof loadClips === 'function') loadClips();
      if (typeof showToast === 'function') {
        showToast(count === 1 ? 'Received shared clip' : `Received ${count} shared clips`);
      }
    };
    window.runtime.EventsOn('share:clip-received', () => {
      shareReceivedCount++;
      const now = Date.now();
      if (!shareReceivedFirstAt) shareReceivedFirstAt = now;
      clearTimeout(shareReceivedTimer);
      const wait = Math.min(SHARE_RECEIVED_DEBOUNCE_MS, Math.max(0, shareReceivedFirstAt + SHARE_RECEIVED_MAX_WAIT_MS - now));
      shareReceivedTimer = setTimeout(flushShareReceived, wait);
    });
  }

  // Expose for the view switcher, and the modal closers for ShortcutManager's
  // Escape handling.
  window.ShareView = {
    refresh,
    openLogs: openShareLogsModal,
    openQR: openShareQRModal,
    closeCreate: closeCreateShareModal,
    closeFollow: closeFollowShareModal,
    closeEditFollow: closeEditFollowModal,
    closeLogs: closeShareLogsModal,
    closeQR: closeShareQRModal,
  };

  // Back button behaves like other views — flip to clips.
  const backBtn = document.getElementById('share-back-btn');
  if (backBtn) backBtn.addEventListener('click', () => {
    if (typeof switchView === 'function') switchView('clips');
  });
})();
