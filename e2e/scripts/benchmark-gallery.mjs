// Standalone Chromium measurements of the gallery UI. No app, database, or
// network required. Run with node e2e/scripts/benchmark-gallery.mjs.
import { chromium } from '@playwright/test';
import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';

const frontend = path => fileURLToPath(new URL('../../frontend/' + path, import.meta.url));
const html = await readFile(frontend('index.html'), 'utf8');
const browser = await chromium.launch();
try {
  const page = await browser.newPage();
  const errors = [];
  page.on('pageerror', error => errors.push(error));
  // Use the real markup and code without starting Wails or loading remote fonts.
  await page.setContent(html.replace(/<script[\s\S]*?<\/script>|<link[^>]*>/gi, ''));
  for (const path of ['dist/output.css', 'css/main.css', 'css/modals.css']) {
    await page.addStyleTag({ path: frontend(path) });
  }
  // Inject after the load event so app.js wires up the real DOM and viewer
  // without running the startup requests.
  for (const name of ['utils', 'wails-api', 'roving-tabindex', 'tags', 'ui', 'lightbox', 'modals', 'app']) {
    await page.addScriptTag({ path: frontend('js/' + name + '.js') });
  }
  const results = await page.evaluate(async () => {
    function medianMs(fn, n = 7) {
      fn();
      const samples = [];
      for (let i = 0; i < n; i++) {
        const start = performance.now();
        fn();
        samples.push(performance.now() - start);
      }
      return Number(samples.sort((a, b) => a - b)[Math.floor(n / 2)].toFixed(2));
    }

    for (let id = 1; id <= 500; id++) {
      await createClipCard({
        id, filename: 'file-' + id + '.txt', content_type: 'text/plain', size: 128,
        created_at: '2026-03-20T14:00:00Z', preview: 'hello', tags: [],
      });
      selectedIds.add(id);
    }
    let lookups = 0;
    const query = gallery.querySelector.bind(gallery);
    gallery.querySelector = selector => {
      if (selector.includes('li[data-id=')) lookups++;
      return query(selector);
    };
    updateBulkToolbar();
    const result = { lookups, toolbar500Ms: medianMs(updateBulkToolbar) };
    allTags = Array.from({ length: 2000 }, (_, i) => ({ id: i + 1, name: 'tag-' + i, color: '#123456', count: 1 }));
    result.closedDropdown2000Ms = medianMs(renderTagFilterDropdown, 3);
    result.rowsWhileClosed = document.querySelectorAll('#tag-filter-list label').length;
    const start = performance.now();
    openTagFilterDropdown();
    result.firstOpenMs = Number((performance.now() - start).toFixed(2));
    if (document.querySelectorAll('#tag-filter-list label').length !== allTags.length) throw Error('Missing rows');

    // Measure the change to the list itself, independent of gallery reloads.
    window.loadClips = () => {};
    window.updateActiveTagsDisplay = () => {};
    result.toggleMs = medianMs(() => {
      const input = document.querySelector('[data-tag-id="1000"] input');
      input.checked = !input.checked;
      input.dispatchEvent(new Event('change', { bubbles: true }));
    }, 3);
    closeTagFilterDropdown();
    const list = document.createElement('div');
    list.innerHTML = Array.from({ length: 5000 }, (_, i) =>
      '<label data-tag-name="folder-' + (i % 2500) + (i < 2500 ? '' : '/match') + '"></label>').join('');
    result.filter5000Ms = medianMs(() => filterTagRows(list, 'match'));
    if (list.querySelector('[style*="none"]')) throw Error('Missing ancestor');

    delete gallery.querySelector;
    selectedIds.clear();
    updateBulkToolbar();

    // Half the loaded cards expired while the window was hidden. Keep the
    // library version stable so this measures patching, not fetching a page.
    window.go = { main: { App: { GetLibraryVersion: async () => 1 } } };
    _galleryLibraryVersion = 1;
    _galleryView = { request: { mode: 'all' }, loaded: 500, total: 500, hasMore: false };
    for (const card of gallery.querySelectorAll(':scope > li:nth-child(odd)')) {
      card.dataset.expiresAt = new Date(0).toISOString();
    }
    window.__galleryRover = RovingTabindex.create({ container: gallery, itemSelector: ':scope > li', orientation: 'grid' });
    const before = window.__galleryRenderSeq || 0;
    const refocusStart = performance.now();
    const outcome = await refocusGallery();
    void gallery.offsetHeight;
    result.expire250of500Ms = Number((performance.now() - refocusStart).toFixed(2));
    result.expiryRenders = window.__galleryRenderSeq - before;
    if (outcome !== 'patched' || gallery.childElementCount !== 250) throw Error('Wrong expiry result');
    window.__galleryRover.destroy();
    window.__galleryRover = null;

    // Type a MIME type that keeps all cards visible. Exclude image decoding.
    gallery.replaceChildren();
    clearRenderedClips();
    window.loadMediaForCard = () => {};
    for (let id = 1; id <= 500; id++) {
      await createClipCard({ id, filename: 'file-' + id + '.png', content_type: 'image/png' });
    }
    _galleryView.loaded = _galleryView.total = 500;
    result.search500ImagesMs = medianMs(() => {
      for (const query of ['i', 'im', 'ima', 'imag', 'image', 'image/', 'image/p', 'image/pn', 'image/png', '']) {
        searchInput.value = query;
        applySearchFilter();
      }
      void gallery.offsetHeight;
    });
    return result;
  });
  if (errors.length) throw errors[0];
  console.log(JSON.stringify(results));
} finally {
  await browser.close();
}
