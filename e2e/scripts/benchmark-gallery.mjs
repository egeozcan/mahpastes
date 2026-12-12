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
  for (const name of ['utils', 'roving-tabindex', 'tags', 'ui']) {
    await page.addScriptTag({ path: frontend('js/' + name + '.js') });
  }
  // Supply the globals normally created by app.js and its backend bindings.
  await page.addScriptTag({ content: `
    const gallery = document.getElementById('gallery'), selectedIds = new Set(), isViewingArchive = false;
    const bulkToolbar = document.getElementById('bulk-toolbar'), selectedCountEl = document.createElement('span');
    const bulkArchiveText = document.createElement('span'), selectAllCheckbox = document.getElementById('select-all-checkbox');
    let allTags = [], activeTagFilters = [];
    function getHiddenTags() { return []; }
    function isFolderMode() { return false; }
    function canDragOut() { return false; }
  ` });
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
    return result;
  });
  if (errors.length) throw errors[0];
  console.log(JSON.stringify(results));
} finally {
  await browser.close();
}
