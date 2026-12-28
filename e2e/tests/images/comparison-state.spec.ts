import { test, expect } from '../../fixtures/test-fixtures';
import { selectors } from '../../helpers/selectors';
import { generateTestImage } from '../../helpers/test-data';

const { comparison } = selectors;

test.describe('Comparison state', () => {
  test.beforeEach(async ({ app }) => {
    await app.page.locator(selectors.upload.fileInput).setInputFiles(
      ['red', 'green', 'blue'].map((color, i) => ({
        name: color + '.png', mimeType: 'image/png', buffer: generateTestImage(120 + i * 10, 90, color),
      })),
    );
    await app.expectClipCount(3);
    await app.selectClips(['red.png', 'green.png']);
  });

  test('comparison keys control the viewer once, but native inputs keep their own keys', async ({ app }) => {
    const keys = app.page.keyboard;
    await app.tabTo(`${selectors.bulk.toolbar} button`, { maxTabs: 50 });
    await keys.press('Home');
    await expect(app.page.locator(selectors.bulk.moreButton)).toBeFocused();
    await keys.press('Enter');
    await expect(app.page.getByRole('menuitem', { name: 'Compare', exact: true })).toBeFocused();
    await keys.press('Enter');
    const viewer = app.page.locator(comparison.viewer);
    await expect(viewer).toHaveJSProperty('mode', 'fade');
    await expect(app.page.locator(comparison.closeButton)).toBeFocused();
    await keys.press('ArrowRight');
    await expect(viewer).toHaveJSProperty('fade', 55);
    await keys.press('2');
    await expect(viewer).toHaveJSProperty('mode', 'wipe');
    await keys.press('ArrowLeft');
    await expect(viewer).toHaveJSProperty('wipe', 45);
    await keys.down('s');
    await keys.down('s'); // A held key repeats without another deliberate swap.
    await keys.up('s');
    await expect(viewer).toHaveJSProperty('activeIndex', 1);
    await expect(app.page.locator(comparison.imageInfo)).toContainText(/green\.png.*red\.png/);
    await viewer.getByRole('button', { name: 'Swap Base and Compare' }).focus();
    await keys.down('Enter');
    await keys.down('Enter');
    await keys.up('Enter');
    await expect(viewer).toHaveJSProperty('activeIndex', 0);
    await keys.press('3');
    await expect(viewer.locator(comparison.metrics)).toHaveText('100% changed');
    await keys.press('ArrowRight');
    await expect(viewer).toHaveJSProperty('diffGain', 2);
    await keys.press('1');
    await expect(viewer).toHaveJSProperty('mode', 'fade');
    await keys.press('+');
    const zoomedIn = await viewer.evaluate((el: any) => el.zoom);
    expect(zoomedIn).toBeGreaterThan(0);
    await keys.press('-');
    expect(await viewer.evaluate((el: any) => el.zoom)).toBeLessThan(zoomedIn);
    await keys.press('0');
    await expect(viewer).toHaveJSProperty('zoom', 0);
    const slider = viewer.getByRole('slider', { name: 'Fade' });
    await slider.fill('40');
    await slider.press('ArrowLeft');
    await expect(viewer).toHaveJSProperty('fade', 39);
    await keys.press('3');
    await expect(viewer).toHaveJSProperty('mode', 'fade');
    await viewer.getByRole('button', { name: 'Transform & Align' }).click();
    const offset = viewer.getByRole('spinbutton').first();
    await offset.fill('32');
    await offset.press('Enter');
    await expect(offset).toHaveValue('32');
    await expect(viewer).toHaveJSProperty('mode', 'fade');
    await keys.down('Escape');
    await keys.down('Escape');
    await keys.up('Escape');
    await expect(app.page.locator(selectors.bulk.moreButton)).toBeFocused();
    expect(await app.getSelectedCount()).toBe(2);
    await keys.press('Escape');
    expect(await app.getSelectedCount()).toBe(0);
  });

  test('holding the key that opens More keeps Compare focused until a new press', async ({ app }) => {
    const keys = app.page.keyboard;
    const more = app.page.locator(selectors.bulk.moreButton);
    await more.focus();
    for (const key of ['Enter', 'Space']) {
      await keys.down(key);
      await keys.down(key);
      await keys.up(key);
      await expect(app.page.getByRole('menuitem', { name: 'Compare', exact: true })).toBeFocused();
      await keys.press('Escape');
      await expect(more).toBeFocused();
    }
  });

  test('holding Enter on Compare or Close cannot immediately undo the action', async ({ app }) => {
    const keys = app.page.keyboard;
    const more = app.page.locator(selectors.bulk.moreButton);
    const close = app.page.locator(comparison.closeButton);
    await more.press('Enter');
    await expect(app.page.getByRole('menuitem', { name: 'Compare', exact: true })).toBeFocused();
    await keys.down('Enter');
    await expect(close).toBeFocused();
    await keys.press('Shift'); // A different key doesn't release Enter.
    await keys.down('Enter');
    await keys.up('Enter');
    await expect(close).toBeFocused();
    await keys.down('Enter');
    await expect(more).toBeFocused();
    await keys.down('Enter');
    await keys.up('Enter');
    await expect(more).toBeFocused();
    expect(await app.getSelectedCount()).toBe(2);
  });

  test('pasting into alignment fields never sends clipboard contents to the gallery', async ({ app }) => {
    const viewer = await app.openComparison();
    await viewer.getByRole('button', { name: 'Transform & Align' }).click();
    const offset = viewer.getByRole('spinbutton').first();
    await offset.focus();
    const result = await offset.evaluate(field => {
      const w = window as any;
      const { handlePastedText, handlePastedFiles } = w;
      let captures = 0;
      w.handlePastedText = w.handlePastedFiles = () => { captures++; };
      try {
        const text = new DataTransfer();
        text.setData('text/plain', '37');
        const files = new DataTransfer();
        files.items.add(new File(['sample'], 'sample.txt'));
        const allowed = [text, files].map(clipboardData => field.dispatchEvent(new ClipboardEvent('paste', {
          clipboardData, bubbles: true, composed: true, cancelable: true,
        })));
        return { captures, allowed };
      } finally {
        Object.assign(w, { handlePastedText, handlePastedFiles });
      }
    });
    expect(result).toEqual({ captures: 0, allowed: [true, true] });
  });

  test('dismissing a stacked dialog restores the focused control inside the viewer', async ({ app }) => {
    const viewer = await app.openComparison();
    await viewer.getByRole('button', { name: 'Transform & Align' }).click();
    const offset = viewer.getByRole('spinbutton').first();
    await offset.focus();
    await app.page.evaluate(() => (window as any).showConfirmDialog('Continue?', 'Check alignment.', () => {}));
    await expect(app.page.locator(selectors.confirm.cancelButton)).toBeFocused();
    await app.page.keyboard.press('Escape');
    await expect(offset).toBeFocused();
    await app.page.keyboard.press('Tab');
    await expect(viewer.locator(':focus')).toHaveCount(1);
    await app.page.keyboard.press('Escape');
    await expect(app.page.locator(selectors.bulk.moreButton)).toBeFocused();
  });

  test('closing the editor after Save and Edit returns to the focused comparison control', async ({ app }) => {
    const { page } = app;
    const clip = await app.getClipByFilename('blue.png');
    const id = Number(await clip.getAttribute('data-id'));
    const viewer = await app.openComparison();
    const swap = viewer.getByRole('button', { name: 'Swap Base and Compare' });
    await swap.focus();
    await page.evaluate(id => (window as any).openCapturedClipForEditing(id), id);
    await expect(page.locator('.editor-tool-btn.active')).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(swap).toBeFocused();
    await page.keyboard.press('Tab');
    await expect(viewer.locator(':focus')).toHaveCount(1);
    await page.keyboard.press('Escape');
    await expect(page.locator(selectors.bulk.moreButton)).toBeFocused();
  });

  test('Quick Paste returns focus to Compare and releases the viewer when it closes', async ({ app }) => {
    const { page } = app;
    const viewer = await app.openComparison();
    const swap = viewer.getByRole('button', { name: 'Swap Base and Compare' });
    await swap.focus();
    // Use the desktop picker without moving focus to its Settings launcher.
    await page.getByText('Try Quick Paste', { exact: true }).evaluate((button: HTMLButtonElement) => button.click());
    await expect(page.getByRole('combobox', { name: 'Search active clips' })).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(swap).toBeFocused();
    const ref = await viewer.evaluateHandle(el => new WeakRef(el));
    await page.keyboard.press('Escape');
    await expect(page.locator(selectors.bulk.moreButton)).toBeFocused();
    await expect.poll(async () => {
      await page.requestGC();
      return ref.evaluate(weak => !weak.deref());
    }).toBe(true);
    await ref.dispose();
  });

  test('cancelling a pasted path prompt returns to the focused viewer button', async ({ app }) => {
    const viewer = await app.openComparison();
    const align = viewer.getByRole('button', { name: 'Transform & Align' });
    await align.focus();
    const choice = app.page.evaluate(() => (window as any).showPathPasteDialog([
      { path: '/tmp/image.png', name: 'image.png', size: 1024 },
    ]));
    await expect(app.page.locator(selectors.pathPaste.fileButton)).toBeFocused();
    await app.page.keyboard.press('Escape');
    expect(await choice).toBeNull();
    await expect(align).toBeFocused();
  });

  test('the alignment panel scrolls inside the locked comparison dialog', async ({ app }) => {
    const viewer = await app.openComparison();
    await viewer.getByRole('button', { name: 'Transform & Align' }).click();
    const panel = viewer.locator(comparison.inspector);
    const pageY = await app.page.evaluate(() => window.scrollY);
    // Target the panel itself. Locating a lower control would auto-scroll it
    // into view even when the document's scroll lock blocks the wheel.
    await panel.hover();
    await app.page.mouse.wheel(0, 650);
    await expect.poll(() => panel.evaluate(el => el.scrollTop)).toBeGreaterThan(0);
    await expect(viewer.getByRole('spinbutton').last()).toBeInViewport();
    expect(await app.page.evaluate(() => window.scrollY)).toBe(pageY);
  });

  test('Tab wraps through the shadow controls, including the expanded inspector', async ({ app }) => {
    const viewer = await app.openComparison();
    const close = app.page.locator(comparison.closeButton);
    const keys = app.page.keyboard;
    await keys.press('Tab');
    await expect(viewer.getByRole('button', { name: 'Side-by-Side' })).toBeFocused();
    await keys.press('Shift+Tab');
    await expect(close).toBeFocused();
    await keys.press('Shift+Tab');
    await expect(viewer.getByRole('button', { name: 'Stretch to match' })).toBeFocused();
    await keys.press('Tab');
    await expect(close).toBeFocused();
    // Clicking a filename focuses the dialog, just before its first tab stop.
    await app.page.locator(comparison.imageInfo).getByTitle('red.png').click();
    await keys.press('Shift+Tab');
    await expect(viewer.getByRole('button', { name: 'Stretch to match' })).toBeFocused();
    await keys.press('Tab');
    await expect(close).toBeFocused();
    await viewer.getByRole('button', { name: 'Transform & Align' }).click();
    await viewer.getByRole('button', { name: 'Stretch', exact: true }).click();
    await close.focus();
    await keys.press('Shift+Tab');
    await expect(viewer.locator(comparison.inspector).locator(':focus')).toHaveCount(1);
    await keys.press('Tab');
    await expect(close).toBeFocused();
    await keys.press('Escape');
    await expect(viewer).toHaveCount(0);
  });

  test('custom Diff and Close shortcuts work from the viewport without reaching the gallery', async ({ app }) => {
    const viewer = await app.openComparison();
    const manager = await app.page.evaluateHandle(() => {
      // @ts-ignore - classic script global
      return ShortcutManager;
    });
    try {
      await manager.evaluate(async m => {
        m.setOverride('compare-mode-diff', 'k');
        await m.saveUserOverrides();
        await m.loadUserOverrides();
      });
      const stage = viewer.locator(comparison.viewport);
      await stage.press('3');
      await expect(viewer).toHaveJSProperty('mode', 'fade');
      await stage.press('k');
      await expect(viewer).toHaveJSProperty('mode', 'difference');
      await stage.press('2');
      await expect(viewer).toHaveJSProperty('mode', 'wipe');
      await expect(viewer).toHaveJSProperty('activeIndex', 0);
      // The gallery also uses this key for Select All. Holding a rebound
      // Close key must not hand the repeat to the newly focused toolbar.
      await manager.evaluate(m => m.setOverride('compare-close', 'mod+a'));
      const keys = app.page.keyboard;
      await keys.down('ControlOrMeta');
      await keys.down('a');
      await keys.down('a');
      await keys.up('a');
      await keys.up('ControlOrMeta');
      await expect(viewer).toHaveCount(0);
      expect(await app.getSelectedCount()).toBe(2);
    } finally {
      await manager.evaluate(m => {
        m.setOverride('compare-mode-diff', '3');
        m.setOverride('compare-close', 'Escape');
      });
      await manager.dispose();
    }
  });

  test('completion of a closed comparison cannot replace a new pair', async ({ app }) => {
    const finish = await app.page.evaluateHandle(() => {
      const w = window as any;
      const original = w.getImageDataUrl;
      let release!: () => void;
      const blocked = new Promise<void>(resolve => { release = resolve; });
      w.getImageDataUrl = async (id: number) => { await blocked; return original(id); };
      const opening = w.openComparisonModal();
      w.getImageDataUrl = original;
      return async () => { release(); await opening; };
    });
    await expect(app.page.locator(comparison.status)).toContainText('Loading');
    await app.page.keyboard.press('Escape');
    await app.deselectClip('red.png');
    await app.selectClip('blue.png');
    const viewer = await app.openComparison();
    await app.page.keyboard.press('3');
    await finish.evaluate(fn => fn());
    await finish.dispose();
    await expect(viewer).toHaveCount(1);
    await expect(viewer).toHaveJSProperty('mode', 'difference');
    await expect(app.page.locator(comparison.imageInfo)).toContainText(/green\.png.*blue\.png/);
    await expect(viewer.locator(comparison.metrics)).toHaveText('100% changed');
  });

  test('an immediate reopen starts at Fit in Fade with the original order', async ({ app }) => {
    const viewer = await app.openComparison();
    await app.page.keyboard.press('s');
    await app.page.keyboard.press('3');
    await app.page.keyboard.press('+');
    await expect.poll(() => viewer.evaluate((el: any) => el.zoom)).toBeGreaterThan(0);
    await app.page.evaluate(() => {
      (window as any).closeComparisonModal();
      return (window as any).openComparisonModal();
    });
    await expect(viewer).toHaveCount(1);
    await expect(viewer).toHaveJSProperty('zoom', 0);
    await expect(viewer).toHaveJSProperty('mode', 'fade');
    await expect(viewer).toHaveJSProperty('activeIndex', 0);
    await expect(viewer.getByRole('slider', { name: 'Fade' })).toHaveValue('50');
    await expect(app.page.locator(comparison.imageInfo)).toContainText(/120×90.*130×90/);
  });
});
