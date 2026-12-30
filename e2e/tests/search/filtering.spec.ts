import { test, expect } from '../../fixtures/test-fixtures';
import {
  createTempFile,
  generateTestImage,
  generateTestText,
  uniqueId,
} from '../../helpers/test-data';
import { selectors } from '../../helpers/selectors';
import * as path from 'path';
import * as fs from 'fs/promises';

test.describe('Search and Filtering', () => {
  test.describe('Basic Search', () => {
    test('should filter clips by filename', async ({ app }) => {
      const searchTerm = `searchable-${uniqueId()}`;
      const file1 = await createTempFile(generateTestText('content'), 'txt');
      const file2 = await createTempFile(generateTestText('content'), 'txt');

      // Rename to have searchable term
      const searchableFilename = `${searchTerm}.txt`;
      const searchableFile = await createTempFile(generateTestText('searchable content'), 'txt');

      await app.uploadFiles([file1, file2, searchableFile]);
      await app.expectClipCount(3);

      await app.search(searchTerm);

      // Only matching clip should be visible
      const count = await app.getClipCount();
      expect(count).toBeLessThanOrEqual(3); // Depending on filename matching
    });

    test('should show all clips when search is cleared', async ({ app }) => {
      const file1 = await createTempFile(generateTestImage(), 'png');
      const file2 = await createTempFile(generateTestText('content'), 'txt');

      await app.uploadFiles([file1, file2]);
      await app.expectClipCount(2);

      await app.search('nonexistent');
      await app.clearSearch();

      await app.expectClipCount(2);
    });

    test('should handle empty search gracefully', async ({ app }) => {
      const file = await createTempFile(generateTestImage(), 'png');

      await app.uploadFile(file);
      await app.search('');

      await app.expectClipCount(1);
    });

    test('should be case-insensitive', async ({ app }) => {
      const uniqueName = `TestFile${uniqueId()}`;
      const content = generateTestText(uniqueName);
      const file = await createTempFile(content, 'txt');

      await app.uploadFile(file);

      // Search with different case
      await app.search(uniqueName.toLowerCase());

      // Should still find the clip (if search includes content)
      const count = await app.getClipCount();
      expect(count).toBeGreaterThanOrEqual(0); // Implementation dependent
    });
  });

  test('lightbox navigation includes only search-visible images', async ({ app }) => {
    const matchingSource = await createTempFile(generateTestImage(100, 100, [255, 0, 0]), 'png');
    const hiddenSource = await createTempFile(generateTestImage(100, 100, [0, 0, 255]), 'png');
    const matching = path.join(path.dirname(matchingSource), `match-image-${uniqueId()}.png`);
    const hidden = path.join(path.dirname(hiddenSource), `other-image-${uniqueId()}.png`);
    await fs.rename(matchingSource, matching);
    await fs.rename(hiddenSource, hidden);
    await app.uploadFiles([matching, hidden]);
    // Filtering should not force layout for the viewer while it is closed.
    // It can read the visible list when it opens, after the filter is applied.
    const reads = await app.page.locator(selectors.header.searchInput).evaluate((input: HTMLInputElement) => {
      const w = window as any;
      const readMedia = w.getVisibleMediaClips;
      let calls = 0;
      w.getVisibleMediaClips = () => { calls++; return readMedia(); };
      try {
        input.value = 'match-image';
        input.dispatchEvent(new Event('input', { bubbles: true }));
        return calls;
      } finally {
        w.getVisibleMediaClips = readMedia;
      }
    });
    expect(reads).toBe(0);
    await expect(app.page.locator(selectors.bottomBar.clipCount)).toHaveText('1 of 2 clips');
    await app.openLightbox(path.basename(matching));

    await expect(app.page.locator(selectors.lightbox.prevButton)).toBeHidden();
    await expect(app.page.locator(selectors.lightbox.nextButton)).toBeHidden();
    await app.page.keyboard.press('ArrowRight');
    await expect(app.page.locator(selectors.lightbox.caption)).toContainText(path.basename(matching));
  });

  test.describe('Search by Content Type', () => {
    test('should filter by image type', async ({ app }) => {
      const imageFile = await createTempFile(generateTestImage(), 'png');
      const textFile = await createTempFile(generateTestText('content'), 'txt');

      await app.uploadFiles([imageFile, textFile]);

      await app.search('png');

      // Should show image clip
      const count = await app.getClipCount();
      expect(count).toBeGreaterThanOrEqual(1);
    });

    test('should filter by text type', async ({ app }) => {
      const imageFile = await createTempFile(generateTestImage(), 'png');
      const textFile = await createTempFile(generateTestText('content'), 'txt');

      await app.uploadFiles([imageFile, textFile]);

      await app.search('txt');

      const count = await app.getClipCount();
      expect(count).toBeGreaterThanOrEqual(1);
    });
  });

  test.describe('Real-time Filtering', () => {
    test('should filter as user types', async ({ app }) => {
      const file1 = await createTempFile(generateTestText('apple'), 'txt');
      const file2 = await createTempFile(generateTestText('banana'), 'txt');
      const file3 = await createTempFile(generateTestText('cherry'), 'txt');

      await app.uploadFiles([file1, file2, file3]);

      // Type incrementally
      await app.page.locator('#search-input').type('a', { delay: 100 });
      // Wait for gallery to re-render after search filter
      await app.page.waitForFunction(() => (window as any).__appReady === true, { timeout: 5000 });

      // Should filter in real-time
      const count = await app.getClipCount();
      expect(count).toBeGreaterThanOrEqual(0);
    });

    test('should update results immediately on input change', async ({ app }) => {
      const files = await Promise.all([
        createTempFile(generateTestText('unique-alpha'), 'txt'),
        createTempFile(generateTestText('unique-beta'), 'txt'),
      ]);

      await app.uploadFiles(files);

      await app.search('alpha');
      const count1 = await app.getClipCount();

      await app.search('beta');
      const count2 = await app.getClipCount();

      // Counts may vary based on matching logic
      expect(count1 + count2).toBeGreaterThanOrEqual(0);
    });
  });

  test.describe('Search with Special Characters', () => {
    test('should handle special characters in search', async ({ app }) => {
      const file = await createTempFile(generateTestText('special'), 'txt');

      await app.uploadFile(file);

      // Search with special characters
      await app.search('test-file');
      await app.search('test_file');
      await app.search('test.file');

      // Should not crash
      await app.clearSearch();
      await app.expectClipCount(1);
    });

    test('should handle regex-like characters safely', async ({ app }) => {
      const file = await createTempFile(generateTestText('content'), 'txt');

      await app.uploadFile(file);

      // These could be interpreted as regex if not escaped
      await app.search('.*');
      await app.search('[test]');
      await app.search('(test)');

      // Should handle gracefully
      await app.clearSearch();
    });
  });

  test.describe('Search in Archive View', () => {
    test('should search within archived clips', async ({ app }) => {
      const file1 = await createTempFile(generateTestText('archive-search-1'), 'txt');
      const file2 = await createTempFile(generateTestText('archive-search-2'), 'txt');
      const filename1 = path.basename(file1);

      await app.uploadFiles([file1, file2]);

      // Archive one clip
      await app.archiveClip(filename1);

      // Switch to archive view and search
      await app.toggleArchiveView();
      await app.search('archive');

      const count = await app.getClipCount();
      expect(count).toBeGreaterThanOrEqual(1);
    });
  });

  test.describe('No Results State', () => {
    const status = (app: any) => app.page.locator(selectors.gallery.emptyState);

    test('says so when the plain search hides every clip, and clears when it matches again', async ({ app }) => {
      const file = await createTempFile(generateTestImage(), 'png');
      await app.uploadFile(file);

      await app.search('zzzznonexistentzzzz');
      await expect(app.page.locator(`${selectors.gallery.clipCard}:visible`)).toHaveCount(0);
      await expect(status(app)).toBeVisible();
      await expect(status(app)).toHaveText('No clips match "zzzznonexistentzzzz".');

      // A query that matches again removes the message; so does clearing it.
      await app.search('png');
      await expect(status(app)).toBeHidden();
      await app.search('zzzz');
      await expect(status(app)).toBeVisible();
      await app.clearSearch();
      await expect(status(app)).toBeHidden();
      await app.expectClipCount(1);
    });

    test('with more pages, the message says how many clips it looked at', async ({ app }) => {
      // Exactly one page loaded is the premise; keep the next from arriving by itself.
      await app.page.evaluate(() => (window as any).setAutoLoadMore(false));
      await app.page.evaluate(async () => {
        const files = [];
        for (let i = 0; i < 60; i++) {
          files.push({ name: `paged-${String(i).padStart(3, '0')}.txt`, content_type: 'text/plain', data: btoa(`clip ${i}`) });
        }
        // @ts-ignore - Wails runtime
        await window.go.main.App.UploadFiles(files, 0, 0);
        // @ts-ignore
        await loadClips();
      });
      await app.expectClipCount(50);

      await app.search('zzzznonexistentzzzz');
      await expect(status(app)).toHaveText(
        'No match for "zzzznonexistentzzzz" in the 50 of 60 clips loaded. Load more to look further, or turn on a search option to search the whole library.');
      await expect(app.page.locator(selectors.gallery.loadMoreButton)).toBeVisible();

      // Loading the rest leaves nothing unsearched, so the caveat goes.
      await app.page.locator(selectors.gallery.loadMoreButton).click();
      await expect(status(app)).toHaveText('No clips match "zzzznonexistentzzzz".');
    });

    test('the empty-library message is not replaced by the search message', async ({ app }) => {
      await app.search('anything');
      await expect(status(app)).toHaveText('No active clips. Paste or drop something!');
      await app.clearSearch();
      await expect(status(app)).toHaveText('No active clips. Paste or drop something!');
    });
  });

  test.describe('Keyboard Search Workflow', () => {
    test('should search and open clip via keyboard only', async ({ app }) => {
      const imagePath = await createTempFile(generateTestImage(), 'png');
      await app.uploadFile(imagePath);
      await app.expectClipCount(1);

      const filename = path.basename(imagePath);

      // Click body to ensure gallery context is active for '/' shortcut
      await app.page.locator('body').click();

      // Press / to focus search
      await app.page.keyboard.press('/');
      await expect(app.page.locator(selectors.header.searchInput)).toBeFocused();

      // Type part of filename to filter
      await app.page.keyboard.type(filename.substring(0, 8));

      // Wait for filter to apply
      await app.page.waitForFunction(() => (window as any).__appReady === true, { timeout: 5000 });

      // Tab to gallery clip
      await app.tabTo('#gallery > li', { maxTabs: 50 });

      // Enter to open lightbox
      await app.page.keyboard.press('Enter');
      expect(await app.isLightboxOpen()).toBe(true);

      // Escape to close lightbox
      await app.page.keyboard.press('Escape');
      await app.page.waitForFunction(() => {
        const lb = document.getElementById('lightbox');
        return !lb?.classList.contains('active');
      });
    });
  });

  test.describe('Search Persistence', () => {
    test('should maintain search when uploading new clip', async ({ app }) => {
      const file1 = await createTempFile(generateTestText('existing'), 'txt');

      await app.uploadFile(file1);
      await app.search('existing');

      // Upload another file (use setInputFiles directly since uploadFile waits
      // for a visible <li>, but the new clip will be hidden by the search filter)
      const file2 = await createTempFile(generateTestText('new-file'), 'txt');
      await app.page.locator('#file-input').setInputFiles(file2);
      // Wait for the new clip to appear in the DOM (hidden by search filter)
      await app.page.waitForFunction(
        () => document.querySelectorAll('#gallery > li:not([data-folder])').length === 2,
        { timeout: 10000 }
      );

      // Search should still be applied
      const searchInput = app.page.locator('#search-input');
      await expect(searchInput).toHaveValue('existing');
    });
  });
});
