import { expect, request, test, type Page } from '@playwright/test';
import { authedRequestContext, spawnServer, type ServerHandle } from '../../fixtures/server-fixtures';
import { selectors } from '../../helpers/selectors';
import { generateTestImage } from '../../helpers/test-data';

const { comparison } = selectors;

async function selectPair(page: Page, server: ServerHandle, images: Buffer[]) {
  const ctx = await authedRequestContext(request, server);
  const ids: number[] = [];
  try {
    for (const [i, buffer] of images.entries()) {
      const name = `version-${i}.png`;
      const result = await ctx.post('/api/v1/clips?filename=' + name, {
        multipart: { file: { name, mimeType: 'image/png', buffer } },
      });
      expect(result.status()).toBe(201);
      ids.push((await result.json()).id);
    }
  } finally {
    await ctx.dispose();
  }

  await page.goto(server.url);
  await page.locator('#api-key').fill(server.bootstrapKey);
  await page.getByRole('button', { name: /sign in/i }).click();
  await page.waitForURL(server.url + '/');
  for (const id of ids) {
    await page.locator(`#gallery > li[data-id="${id}"] .clip-checkbox`).check({ force: true });
  }
  return ids;
}

async function compare(page: Page) {
  await page.locator(selectors.bulk.moreButton).click();
  await page.locator('.card-menu-dropdown [data-action="compare"]').click();
}

test('the embedded viewer uses protected full images and measures locally, even for a one-level change', async ({ page }) => {
  const server = await spawnServer();
  try {
    const ids = await selectPair(page, server, [
      generateTestImage(120, 80, [131, 80, 45]),
      generateTestImage(120, 80, [132, 80, 45]),
    ]);
    const requests: string[] = [];
    page.on('request', req => requests.push(req.url()));
    const viewer = page.locator(comparison.viewer);
    let release!: () => void;
    const loading = new Promise<void>(resolve => { release = resolve; });
    await page.route('**/dist/image-compare.bundle.js', async route => {
      await loading;
      await route.continue();
    });
    try {
      await compare(page);
      await expect(page.locator(comparison.status)).toContainText('Loading');
      await expect(viewer).toHaveCount(0);
      await page.keyboard.press('3');
    } finally {
      release();
    }
    await expect(viewer.locator(comparison.metrics)).toHaveText('100% changed');
    expect(requests).toContain(server.url + '/dist/image-compare.bundle.js');
    for (const id of ids) {
      expect(requests).toContain(`${server.url}/api/v1/clips/${id}/data?preview=1`);
    }
    expect(requests.filter(url => url.includes('/clips/diff') || /\/data$/.test(url))).toEqual([]);
    await page.keyboard.press('Escape');

    // The existing 64 MiB ceiling must apply before handing any URL to the component.
    await page.locator(`#gallery > li[data-id="${ids[0]}"]`).evaluate(el => {
      (el as HTMLElement).dataset.size = String(65 * 1024 * 1024);
    });
    requests.length = 0;
    await compare(page);
    await expect(page.locator(comparison.status)).toContainText('too large to preview');
    await expect(viewer).toHaveCount(0);
    expect(requests.some(url => url.includes(`/clips/${ids[0]}/data`))).toBe(false);
    await page.keyboard.press('Escape');
    await expect(page.locator(selectors.bulk.moreButton)).toBeFocused();
  } finally {
    await server.stop();
  }
});

test('a failed viewer download or image request is recoverable on the same page', async ({ page }) => {
  const server = await spawnServer();
  try {
    const ids = await selectPair(page, server, [generateTestImage(), generateTestImage(200, 150, 'green')]);
    await page.route('**/dist/image-compare.bundle.js', route => route.abort(), { times: 1 });
    await compare(page);
    await expect(page.locator(comparison.status)).toContainText('Could not load the image viewer');
    await page.locator(comparison.closeButton).click();

    const url = `**/clips/${ids[1]}/data?preview=1`;
    await page.route(url, route => route.abort());
    await compare(page);
    const viewer = page.locator(comparison.viewer);
    const retry = viewer.getByRole('button', { name: /retry/i });
    await expect(retry).toBeVisible();
    await page.unroute(url);
    await retry.click();
    await expect(page.locator(comparison.imageInfo)).toContainText('200×150');
    await viewer.getByRole('button', { name: 'Diff', exact: true }).click();
    await expect(viewer.locator(comparison.metrics)).toHaveText('100% changed');
  } finally {
    await server.stop();
  }
});

test('a sampled black-on-black result stays explicitly inconclusive', async ({ page }) => {
  const server = await spawnServer();
  try {
    // Different alpha, identical on the black matte. Avoid allocating large
    // JavaScript pixel arrays for a pair beyond the exact 2048² pixel budget.
    const sources = await page.evaluate(() => {
      const canvas = document.createElement('canvas');
      canvas.width = canvas.height = 2100;
      const transparent = canvas.toDataURL();
      canvas.getContext('2d')!.fillRect(0, 0, canvas.width, canvas.height);
      return [transparent, canvas.toDataURL()];
    });
    await selectPair(page, server, sources.map(url => Buffer.from(url.split(',')[1], 'base64')));
    await compare(page);
    const viewer = page.locator(comparison.viewer);
    await viewer.getByRole('button', { name: 'Diff', exact: true }).click();
    await expect(viewer.locator(comparison.metrics)).toHaveText(/sampled.*inconclusive/i);
  } finally {
    await server.stop();
  }
});
