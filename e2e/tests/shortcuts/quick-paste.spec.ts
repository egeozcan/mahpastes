import { test, expect } from '../../fixtures/test-fixtures';
import { createTempFile, generateTestImage } from '../../helpers/test-data';
import type { Page } from '@playwright/test';

// Exercise the real session, DB and pinning, but never touch a developer's clipboard.
async function interceptChoice(page: Page) {
  await page.evaluate(() => {
    const w = window as any;
    const svc = w.go.main.QuickPasteService;
    const request = svc.Request;
    w.qpCalls = [];
    svc.Request = (r: any) => {
      if (r.action !== 'choose') return request(r);
      w.qpCalls.push(r);
      return request({ ...r, action: 'cancel' });
    };
    w.restoreQuickPaste = () => { svc.Request = request; };
  });
}
test.afterEach(async ({ app }) => {
  await app.page.keyboard.press('Escape');
  await app.page.evaluate(() => (window as any).restoreQuickPaste?.());
});

test('finds text, shows thumbnails and preserves settings and gallery focus', async ({ app }) => {
  const { page } = app;
  await app.pasteText('Example <b>label</b> for quick paste');
  await app.uploadFile(await createTempFile(generateTestImage(), 'png'));
  await app.openSettingsModal();
  const launch = page.locator('#try-quick-paste');
  await launch.click();
  const input = page.locator('#qp-search');
  await expect(input).toBeFocused();
  await expect(page.locator('#qp-list img')).toBeVisible();
  await expect(page.locator('#qp-destination')).toContainText('Copy only');
  await page.keyboard.press('ArrowDown');
  await expect(page.locator('#qp-row-1')).toHaveAttribute('aria-selected', 'true');
  await input.fill('unknown text');
  await expect(page.locator('.qp-state')).toContainText('No matching clips');
  await input.fill('Example');
  await expect(page.locator('#qp-list').getByRole('option')).toContainText('<b>label</b>');
  await expect(page.locator('#qp-list b')).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(launch).toBeFocused();
  await app.closeSettingsModal();
  await app.expectClipCount(2);
});

test('pins a result, reopens and chooses its stable number', async ({ app }) => {
  const { page } = app;
  await app.pasteText('Saved quick reply');
  await interceptChoice(page);
  await app.openSettingsModal();
  const launch = page.locator('#try-quick-paste');
  await launch.click();
  const row = page.locator('#qp-row-0');
  await expect(row).toContainText('Saved quick reply');
  await page.locator('#qp-pin').click();
  await expect(row.locator('kbd')).toContainText('1');
  await expect(page.locator('#qp-search')).toBeFocused();
  await page.keyboard.press('Escape');
  await launch.click();
  await expect(row.locator('kbd')).toContainText('1');
  const mod = (await row.locator('kbd').textContent())?.includes('⌘') ? 'Meta' : 'Control';
  await page.keyboard.press(mod + '+1');
  await expect(page.locator('.qp-picker')).not.toBeVisible();
  expect(await page.evaluate(() => (window as any).qpCalls)).toHaveLength(1);
});

test('ignores stale results and blocks enter until the current query resolves', async ({ app }) => {
  const { page } = app;
  await app.pasteText('Fresh value');
  await interceptChoice(page);
  await app.openSettingsModal();
  await page.locator('#try-quick-paste').click();
  await expect(page.locator('#qp-row-0')).toBeVisible();
  await page.evaluate(() => {
    const w = window as any;
    const svc = w.go.main.QuickPasteService;
    const request = svc.Request;
    const held: (() => void)[] = [];
    let released = false;
    w.hasOld = () => held.length > 0;
    w.releaseOld = () => {
      released = true;
      for (const resolve of held.splice(0)) resolve();
    };
    svc.Request = (r: any) => !released && r.query === 'old'
      ? new Promise(resolve => { held.push(() => resolve({ clips: [] })); })
      : request(r);
  });
  const input = page.locator('#qp-search');
  await input.fill('old');
  await page.waitForFunction(() => (window as any).hasOld());
  await page.keyboard.press('Enter');
  await input.fill('fresh');
  await expect(page.locator('#qp-row-0')).toContainText('Fresh value');
  await page.evaluate(() => (window as any).releaseOld());
  await expect(page.locator('#qp-row-0')).toContainText('Fresh value');
  await page.locator('#qp-choose').focus();
  await page.evaluate(() => {
    const data = new DataTransfer();
    data.setData('text/plain', 'Must stay out of gallery');
    document.activeElement!.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true }));
  });
  await page.keyboard.press('Shift+Enter');
  await expect(page.locator('.qp-picker')).not.toBeVisible();
  await app.expectClipCount(1);
  expect(await page.evaluate(() => (window as any).qpCalls.map((r: any) => r.copy_only))).toEqual([true]);
});

test('empty state, recoverable error and mouse choice', async ({ app }) => {
  const { page } = app;
  await app.openSettingsModal();
  await page.locator('#try-quick-paste').click();
  await expect(page.locator('.qp-state')).toContainText('No active clips');
  await page.keyboard.press('Escape');
  await app.closeSettingsModal();
  await app.pasteText('Click me');
  await interceptChoice(page);
  await app.openSettingsModal();
  await page.locator('#try-quick-paste').click();
  await page.evaluate(() => {
    const svc = (window as any).go.main.QuickPasteService;
    const request = svc.Request;
    let first = true;
    svc.Request = (r: any) => {
      if (first && r.action === 'choose') { first = false; return Promise.reject('Retry copy'); }
      return request(r);
    };
  });
  await page.locator('#qp-row-0').click();
  await expect(page.locator('.qp-error')).toHaveText('Retry copy');
  await page.locator('#qp-row-0').click();
  await expect(page.locator('.qp-picker')).not.toBeVisible();
});

test('Copy As returns to the same result and submits only the chosen format', async ({ app }) => {
  const { page } = app;
  await app.pasteText('https://example.org/one?utm_source=two');
  await interceptChoice(page);
  await app.openSettingsModal();
  await page.locator('#try-quick-paste').click();
  const search = page.locator('#qp-search');
  await search.fill('example.org');
  await expect(page.locator('#qp-row-0')).toContainText('example.org');
  await page.locator('#qp-as').click();
  await expect(page.locator('[data-format="clean"]')).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(search).toBeFocused();
  await expect(search).toHaveValue('example.org');
  const mod = (await page.locator('#qp-as kbd').textContent())?.includes('⌘') ? 'Meta' : 'Control';
  await page.keyboard.press(mod + '+Enter');
  await expect(page.locator('[data-format="clean"]')).toBeFocused();
  await page.keyboard.press('ArrowUp');
  await page.keyboard.press('Shift+Enter');
  await expect(page.locator('#qp-search')).not.toBeVisible();
  expect(await page.evaluate(() => (window as any).qpCalls)).toMatchObject([{ format: 'domain', copy_only: true }]);
});

async function openWithMockDestination(app: import('../../fixtures/test-fixtures').AppHelper) {
  const { page } = app;
  await app.pasteText('https://example.org/article');
  await interceptChoice(page);
  await app.openSettingsModal();
  // Simulate only the destination label. The actual session is copy-only
  // and interceptChoice prevents any external clipboard write.
  await page.evaluate(() => {
    const svc = (window as any).go.main.QuickPasteService;
    const open = svc.OpenQuickPaste;
    svc.OpenQuickPaste = async () => {
      svc.OpenQuickPaste = open;
      return { ...await open(), target: 'Notes' };
    };
  });
  await page.locator('#try-quick-paste').click();
}

test('crossing the Paste As edge or double-clicking it never chooses a clip', async ({ app }) => {
  const { page } = app;
  await openWithMockDestination(app);
  const row = page.locator('#qp-row-0');
  await row.hover();
  const opener = row.locator('.qp-row-as');
  const box = (await opener.boundingBox())!;
  const x = box.x + 3;
  const y = box.y + box.height / 2;
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.move(x - 6, y);
  await page.mouse.up();
  expect(await page.evaluate(() => (window as any).qpCalls)).toEqual([]);
  await page.mouse.dblclick(x, y, { delay: 75 });
  await expect(page.locator('[data-format="clean"]')).toBeVisible();
  expect(await page.evaluate(() => (window as any).qpCalls)).toEqual([]);
  await page.locator('[data-format="domain"]').click();
  await expect(page.locator('#qp-search')).not.toBeVisible();
  expect(await page.evaluate(() => (window as any).qpCalls)).toMatchObject([{ format: 'domain', copy_only: false }]);
});

test('a pointer can copy a different format without sending to the destination', async ({ app }) => {
  const { page } = app;
  await openWithMockDestination(app);
  await page.locator('#qp-as').click();
  await expect(page.locator('.paste-as .qp-meta')).toContainText('Paste into Notes');
  await page.evaluate(() => {
    const svc = (window as any).go.main.QuickPasteService;
    const request = svc.Request;
    svc.Request = (r: any) => {
      if (r.action !== 'choose') return request(r);
      svc.Request = request;
      return Promise.reject(r.copy_only && r.format === 'domain' ? 'Copy failed' : 'Unexpected paste');
    };
  });
  const copy = page.getByRole('button', { name: 'Copy Domain without pasting' });
  await copy.click();
  await expect(page.locator('.pa-status')).toHaveText('Copy failed');
  await expect(copy).toBeFocused();
  await page.keyboard.press('ArrowUp');
  await expect(page.getByRole('button', { name: 'Copy Markdown link without pasting' })).toBeFocused();
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('Enter');
  await expect(page.locator('#qp-search')).not.toBeVisible();
  expect(await page.evaluate(() => (window as any).qpCalls)).toMatchObject([{ format: 'domain', copy_only: true }]);
});
