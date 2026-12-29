import { test, expect, type AppHelper } from '../../fixtures/test-fixtures';
import { generateTestImage } from '../../helpers/test-data';
import { selectors } from '../../helpers/selectors';

const { comparison } = selectors;

async function holdEscape({ page }: AppHelper) {
  await page.keyboard.down('Escape');
  await page.keyboard.down('Escape');
  await page.keyboard.up('Escape');
}

async function selectImages(
  app: AppHelper,
  a = generateTestImage(200, 150, 'red'),
  b = generateTestImage(200, 150, 'green'),
  names = ['original.png', 'revision.png'],
) {
  await app.page.locator(selectors.upload.fileInput).setInputFiles(
    [a, b].map((buffer, i) => ({ name: names[i], mimeType: 'image/png', buffer })),
  );
  await app.expectClipCount(2);
  await app.selectClips(names);
}

test.describe('Image comparison', () => {
  test('More opens the selected desktop images in Fade and returns focus on close', async ({ app }) => {
    await selectImages(app);
    const viewer = await app.openComparison();
    const modal = app.page.getByRole('dialog', { name: 'Image Comparison' });
    await expect(modal).toBeVisible();
    await expect(app.page.locator(comparison.closeButton)).toBeFocused();
    await expect(viewer).toHaveJSProperty('mode', 'fade');
    await expect(viewer).toHaveJSProperty('zoom', 0);
    await expect(viewer.getByRole('img', { name: 'original.png' })).toHaveAttribute('src', /^blob:/);
    const urls = await viewer.evaluate(el => Array.from(el.querySelectorAll('img'), img => img.src));
    expect(urls).toHaveLength(2);
    for (const url of urls) {
      expect(await app.page.evaluate(async src => (await fetch(src)).headers.get('Content-Type'), url)).toBe('image/png');
    }
    const slider = viewer.getByRole('slider', { name: 'Fade' });
    await expect(slider).toHaveValue('50');
    for (const value of [0, 75, 100]) {
      await slider.fill(String(value));
      await expect(viewer).toHaveJSProperty('fade', value);
    }
    await app.closeComparison();
    await expect(viewer).toHaveCount(0);
    for (const url of urls) {
      expect(await app.page.evaluate(src => fetch(src).then(() => true, () => false), url)).toBe(false);
    }
    await expect(app.page.locator(comparison.modal)).toHaveAttribute('inert', '');
    await expect(app.page.locator(selectors.bulk.moreButton)).toBeFocused();
    expect(await app.getSelectedCount()).toBe(2);
  });

  test('right-click Compare offers Wipe by pointer and keyboard', async ({ app }) => {
    await selectImages(app);
    const original = await app.getClipByFilename('original.png');
    await app.page.locator(selectors.header.searchInput).focus();
    await app.clickBulkContextMenuItem('original.png', 'bulk-compare');
    const viewer = app.page.locator(comparison.viewer);
    await viewer.getByRole('button', { name: 'Wipe', exact: true }).click();
    const divider = viewer.getByRole('slider', { name: 'Wipe divider' });
    await expect(divider).toBeEnabled();
    await expect(divider).toHaveValue('50');
    const viewport = viewer.locator(comparison.viewport);
    const box = (await viewport.boundingBox())!;
    await viewport.click({ position: { x: box.width * 0.3, y: box.height / 2 } });
    await expect(viewer).toHaveJSProperty('wipe', 30);
    const handle = viewer.locator(comparison.wipeHandle);
    await handle.hover();
    await app.page.mouse.down();
    try {
      await app.page.mouse.move(box.x + box.width * 0.6, box.y + box.height / 2);
      await expect(viewer).toHaveJSProperty('wipe', 60);
      await holdEscape(app);
    } finally {
      await app.page.mouse.up();
    }
    await expect(viewer).toHaveJSProperty('wipe', 30);
    await divider.press('ArrowRight');
    await expect(viewer).toHaveJSProperty('wipe', 32);
    await divider.press('Home');
    await expect(viewer).toHaveJSProperty('wipe', 1);
    await divider.press('End');
    await expect(viewer).toHaveJSProperty('wipe', 99);
    await app.page.keyboard.press('Escape');
    await expect(viewer).toHaveCount(0);
    await expect(original).toBeFocused();
  });

  test('Diff measures pixels locally, shows regions, and keeps Gain separate from the result', async ({ app }) => {
    // Half the reference is dim red on black. Leave headroom for 7× Gain.
    await selectImages(app, generateTestImage(100, 100, 'black'), generateTestImage(50, 100, [24, 0, 0]));
    const viewer = await app.openComparison();
    // Sample the composited map, including the viewer's filters.
    const centerRed = async () => {
      const box = (await viewer.locator(comparison.viewport).boundingBox())!;
      const pixel = await app.page.screenshot({
        clip: { x: Math.floor(box.x + box.width / 2), y: Math.floor(box.y + box.height / 2), width: 1, height: 1 },
        scale: 'css',
      });
      return app.page.evaluate(async data => {
        const img = new Image();
        img.src = 'data:image/png;base64,' + data;
        await img.decode();
        const ctx = document.createElement('canvas').getContext('2d')!;
        ctx.drawImage(img, 0, 0);
        return ctx.getImageData(0, 0, 1, 1).data[0];
      }, pixel.toString('base64'));
    };
    const calls = await app.page.evaluateHandle(() => {
      const api = window.go.main.App;
      const original = api.GetImageDiff;
      let count = 0;
      api.GetImageDiff = () => { count++; throw new Error('Unexpected backend diff'); };
      return { read: () => count, restore: () => { api.GetImageDiff = original; } };
    });
    try {
      await viewer.getByRole('button', { name: 'Diff', exact: true }).click();
      const metrics = viewer.locator(comparison.metrics);
      await expect(metrics).toHaveText('50% changed');
      await expect(viewer.locator(comparison.statusBar)).toContainText('Dimensions differ');
      await expect.poll(centerRed).toBe(24);
      const gain = viewer.getByRole('slider', { name: 'Gain' });
      await gain.fill('7');
      await expect(viewer).toHaveJSProperty('diffGain', 7);
      await expect.poll(centerRed).toBe(168);
      await expect(metrics).toHaveText('50% changed');
      await viewer.getByText('Diff Breakdown', { exact: true }).click();
      await expect(viewer.getByRole('table').locator('tbody tr')).toHaveCount(9);
      await viewer.getByRole('button', { name: 'Invert' }).click();
      await expect(metrics).toHaveText('50% changed');
      await viewer.getByRole('button', { name: 'Stretch to match' }).click();
      await expect(metrics).toHaveText('100% changed');
      expect(await calls.evaluate(c => c.read())).toBe(0);
    } finally {
      await calls.evaluate(c => c.restore());
      await calls.dispose();
    }
  });

  test('equal pixels with different PNG encodings give a zero difference', async ({ app }) => {
    const encoded = await app.page.evaluate(() => {
      const canvas = document.createElement('canvas');
      canvas.width = canvas.height = 60;
      const ctx = canvas.getContext('2d')!;
      ctx.fillStyle = 'red';
      ctx.fillRect(0, 0, 60, 60);
      return canvas.toDataURL().split(',')[1];
    });
    await selectImages(app, generateTestImage(60, 60, 'red'), Buffer.from(encoded, 'base64'));
    const viewer = await app.openComparison();
    await app.page.keyboard.press('3');
    await expect(viewer.locator(comparison.metrics)).toHaveText('0% changed');
  });

  test('black matting does not hide a size mismatch or claim identical files', async ({ app }) => {
    await selectImages(app, generateTestImage(120, 90, 'black'), generateTestImage(80, 60, 'black'));
    const viewer = await app.openComparison();
    await app.page.keyboard.press('3');
    await expect(viewer.locator(comparison.metrics)).toHaveText('0% changed');
    await expect(viewer.locator(comparison.statusBar)).toContainText('Dimensions differ');
    const info = app.page.locator(comparison.imageInfo);
    await expect(info).toContainText(/120×90.*80×60/);
    await viewer.getByRole('button', { name: 'Swap Base and Compare' }).click();
    await expect(info).toContainText(/revision\.png.*80×60.*original\.png.*120×90/);
    await expect(viewer).toHaveJSProperty('activeIndex', 1);
  });

  test('zoom, drag and keyboard pan move both images, Fit recenters them', async ({ app }) => {
    await selectImages(app, generateTestImage(640, 480, 'red'), generateTestImage(640, 480, 'green'));
    const viewer = await app.openComparison();
    const viewport = viewer.locator(comparison.viewport);
    const images = viewport.getByRole('img');
    await expect(images).toHaveCount(2);
    const origin = (await images.first().boundingBox())!;
    await viewer.getByRole('button', { name: 'Zoom in', exact: true }).click();
    await expect.poll(() => images.first().evaluate(img => img.getBoundingClientRect().width)).toBeGreaterThan(origin.width);
    await viewer.getByRole('button', { name: 'Zoom out', exact: true }).click();
    await viewport.hover();
    await app.page.keyboard.down('Control');
    await app.page.mouse.wheel(0, -600);
    await app.page.keyboard.up('Control');
    await expect.poll(() => images.first().evaluate(img => img.getBoundingClientRect().width)).toBeGreaterThan(1500);
    const start = (await images.first().boundingBox())!;
    const stage = (await viewport.boundingBox())!;
    await app.page.mouse.move(stage.x + 450, stage.y + 250);
    await app.page.mouse.down();
    await app.page.mouse.move(stage.x + 380, stage.y + 190, { steps: 4 });
    await app.page.mouse.up();
    const moved = (await images.first().boundingBox())!;
    expect(moved.x).toBeLessThan(start.x);
    expect(moved.y).toBeLessThan(start.y);
    expect(await images.last().boundingBox()).toEqual(moved);
    await viewport.press('ArrowRight');
    await expect.poll(() => images.first().evaluate(img => img.getBoundingClientRect().left)).toBeLessThan(moved.x);
    await expect(viewer).toHaveJSProperty('fade', 50);
    const inspector = viewer.getByRole('button', { name: 'Transform & Align' });
    await inspector.click();
    await viewer.getByRole('button', { name: 'Align top left' }).click();
    const left = (await images.first().boundingBox())!.x;
    await viewer.getByRole('button', { name: 'Pan left' }).click();
    await expect.poll(() => images.first().evaluate(img => img.getBoundingClientRect().left)).toBeGreaterThan(left);
    await viewer.getByRole('button', { name: 'Pan right' }).click();
    await expect.poll(() => images.first().evaluate(img => img.getBoundingClientRect().left)).toBeCloseTo(left, 0);
    await inspector.click();
    await app.page.keyboard.press('0');
    await expect(viewer).toHaveJSProperty('zoom', 0);
    await expect.poll(() => images.first().boundingBox()).toEqual(origin);
  });

  test('Side-by-Side, Toggle and Onion share a pair and its alignment', async ({ app }) => {
    await selectImages(app);
    const viewer = await app.openComparison();
    await viewer.getByRole('button', { name: 'Side-by-Side' }).click();
    await expect(viewer.locator(comparison.pane).filter({ visible: true })).toHaveCount(2);
    const cursor = viewer.getByRole('button', { name: 'Crosshair Cursor' });
    await cursor.click();
    await expect(cursor).toHaveAttribute('aria-pressed', 'true');
    await holdEscape(app);
    await expect(cursor).toHaveAttribute('aria-pressed', 'false');
    await viewer.getByRole('button', { name: 'Toggle', exact: true }).click();
    await viewer.locator(comparison.viewport).press('Space');
    await expect(viewer).toHaveJSProperty('activeIndex', 1);
    await expect(app.page.locator(comparison.imageInfo)).toContainText(/original.*revision/);
    await viewer.getByRole('button', { name: 'Onion', exact: true }).click();
    await viewer.getByRole('slider', { name: 'Opacity' }).fill('80');
    await expect(viewer).toHaveJSProperty('onionOpacity', 80);
    await viewer.getByRole('button', { name: 'Transform & Align' }).click();
    await viewer.getByRole('button', { name: 'Align top left' }).click();
    await expect(viewer).toHaveJSProperty('anchor', 'top-left');
    await viewer.getByRole('button', { name: 'Fade', exact: true }).click();
    await expect(viewer).toHaveJSProperty('anchor', 'top-left');
  });

  test('a long filename leaves room for a short one and both sets of dimensions after Swap', async ({ app }) => {
    const names = ['city-map-' + 'transport_revision_'.repeat(11) + '.png', 'b.png'];
    await selectImages(app, undefined, undefined, names);
    await app.openComparison();
    const info = app.page.locator(comparison.imageInfo);
    const original = app.page.viewportSize()!;
    try {
      await app.page.setViewportSize({ width: 1024, height: 700 });
      await expect(info).toContainText(/200×150.*200×150/);
      for (const name of names) {
        await expect(info.locator('span').first()).toHaveText(name);
        expect(await info.getByTitle('b.png').evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true);
        expect(await info.locator('div').evaluateAll(entries =>
          entries.every(entry => entry.scrollWidth <= entry.clientWidth),
        )).toBe(true);
        await app.page.keyboard.press('s');
      }
      await app.closeComparison();
    } finally {
      await app.page.setViewportSize(original);
    }
  });

  test('long names stay distinct and alignment stays reachable in a narrow window', async ({ app }) => {
    const names = ['draft', 'final'].map(version => `transit-network-${version}-north-quarter-detail.png`);
    await selectImages(app, undefined, undefined, names);
    const viewer = await app.openComparison();
    const original = app.page.viewportSize()!;
    try {
      await app.page.setViewportSize({ width: 360, height: 640 });
      await viewer.getByRole('button', { name: 'Diff', exact: true }).click();
      await expect(viewer.locator(comparison.metrics)).toBeVisible();
      await expect(viewer.locator(comparison.metrics)).toHaveText('100% changed');
      const info = app.page.locator(comparison.imageInfo);
      for (const [index, name] of names.entries()) {
        await expect(info.getByTitle(name)).toHaveText(`${index + 1} · ${name}`);
      }
      const metadata = info.locator('span + span');
      await expect(metadata).toHaveCount(2);
      expect(await metadata.evaluateAll(spans => spans.every(span => span.scrollWidth <= span.clientWidth))).toBe(true);
      const roles = viewer.locator(comparison.roles);
      await expect(roles).toContainText(/Base: 1 · .*Compare: 2 · /);
      await viewer.getByRole('button', { name: 'Transform & Align' }).click();
      await viewer.getByRole('button', { name: 'Align top left' }).click();
      await expect(viewer).toHaveJSProperty('anchor', 'top-left');
      expect(await viewer.evaluate(el => el.parentElement!.scrollWidth)).toBeLessThanOrEqual(360);
      expect(await app.page.locator(comparison.modal).evaluate(el => el.scrollWidth)).toBeLessThanOrEqual(360);
      expect((await viewer.locator(comparison.viewport).boundingBox())!.height).toBeGreaterThan(200);
      await expect(app.page.locator(comparison.closeButton)).toBeInViewport();
      await app.closeComparison();
    } finally {
      await app.page.setViewportSize(original);
    }
  });
});
