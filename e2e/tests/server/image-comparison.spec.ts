import { expect, request, test, type Page } from '@playwright/test';
import { authedRequestContext, spawnServer, type ServerHandle } from '../../fixtures/server-fixtures';
import { selectors } from '../../helpers/selectors';
import { generateTestImage } from '../../helpers/test-data';

const { comparison, gallery } = selectors;

async function selectPair(page: Page, server: ServerHandle, images: Buffer[], format: 'png' | 'svg' = 'png') {
  const ctx = await authedRequestContext(request, server);
  const ids: number[] = [];
  try {
    for (const [i, buffer] of images.entries()) {
      const name = `version-${i}.${format}`;
      const mimeType = format === 'svg' ? 'image/svg+xml' : 'image/png';
      const result = await ctx.post('/api/v1/clips?filename=' + name, {
        multipart: { file: { name, mimeType, buffer } },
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
  await checkPair(page, ids);
  return ids;
}

async function checkPair(page: Page, ids: number[]) {
  for (const id of ids) {
    await page.locator(gallery.clipCardById(String(id))).locator(gallery.clipCheckbox).check({ force: true });
  }
}

function disableCustomStates() {
  if (window.ElementInternals) Reflect.deleteProperty(ElementInternals.prototype, 'states');
}

async function compare(page: Page) {
  await page.locator(selectors.bulk.moreButton).click();
  await page.getByRole('menuitem', { name: 'Compare', exact: true }).click();
}

async function holdRequests(page: Page, url: string) {
  let release!: () => void;
  const pending = new Promise<void>(resolve => { release = resolve; });
  await page.route(url, async route => {
    await pending;
    await route.continue();
  });
  return release;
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
    const releaseBundle = await holdRequests(page, '**/dist/image-compare.bundle.js');
    const releasePreview = await holdRequests(page, `**/clips/${ids[1]}/data?preview=1`);
    try {
      await compare(page);
      await expect(page.locator(comparison.status)).toBeVisible();
      await expect(page.locator(comparison.status)).toContainText('Loading');
      await expect(viewer).toHaveCount(0);
      await page.keyboard.press('3');
      releaseBundle();
      await expect(viewer).toBeVisible();
      await expect(page.locator(comparison.status)).toBeInViewport();
    } finally {
      releaseBundle();
      releasePreview();
    }
    await expect(viewer.locator(comparison.metrics)).toHaveText('100% changed');
    await expect(page.locator(comparison.status)).toBeHidden();
    expect(requests).toContain(server.url + '/dist/image-compare.bundle.js');
    for (const id of ids) {
      expect(requests).toContain(`${server.url}/api/v1/clips/${id}/data?preview=1`);
    }
    expect(requests.filter(url => url.includes('/clips/diff') || /\/data$/.test(url))).toEqual([]);
    await page.keyboard.press('Escape');

    // The existing 64 MiB ceiling must apply before handing any URL to the component.
    await page.locator(gallery.clipCardById(String(ids[0]))).evaluate(el => {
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
    await expect(page.locator(comparison.status)).toBeHidden();
    await page.unroute(url);
    // Let revalidation succeed while the first image load still fails.
    // Metadata must come from the same load that eventually renders.
    let attempts = 0;
    await page.route(url, route => {
      if (route.request().resourceType() === 'image' && ++attempts === 1) return route.abort();
      return route.continue();
    });
    await retry.click();
    await expect.poll(() => attempts).toBe(1);
    await retry.click();
    await expect(page.locator(comparison.imageInfo)).toContainText('200×150');
    await viewer.getByRole('button', { name: 'Diff', exact: true }).click();
    await expect(viewer.locator(comparison.metrics)).toHaveText('100% changed');
  } finally {
    await server.stop();
  }
});

test('closing during Retry stops the detached viewer from requesting another preview', async ({ page }) => {
  const server = await spawnServer();
  try {
    const ids = await selectPair(page, server, [generateTestImage(), generateTestImage(200, 150, 'green')]);
    const url = `**/clips/${ids[1]}/data?preview=1`;
    await page.route(url, route => route.abort());
    await compare(page);
    const viewer = page.locator(comparison.viewer);
    const retry = viewer.getByRole('button', { name: /retry/i });
    await expect(retry).toBeVisible();
    await page.unroute(url);

    // Let Retry's cache revalidation finish only after the viewer is gone.
    const requests: string[] = [];
    let release!: () => void;
    const paused = new Promise<void>(resolve => { release = resolve; });
    await page.route(url, async route => {
      requests.push(route.request().resourceType());
      await paused;
      await route.continue();
    });
    const revalidation = page.waitForResponse(url);
    try {
      await retry.click();
      await expect.poll(() => requests).toEqual(['fetch']);
      await page.keyboard.press('Escape');
      await expect(viewer).toHaveCount(0);
    } finally {
      release();
    }
    await (await revalidation).finished();
    // Let the response handler and any image load it schedules run.
    await page.evaluate(async () => {
      await new Promise(requestAnimationFrame);
      await new Promise(requestAnimationFrame);
    });
    expect(requests).toEqual(['fetch']);
    await expect(page.locator(comparison.imageInfo)).toBeEmpty();
  } finally {
    await server.stop();
  }
});

test('SVGs use their own dimensions even when WebKit lays out a loading pair', async ({ page }) => {
  const server = await spawnServer();
  try {
    // At this width, showing the result wraps the controls onto another
    // line, changing the display resolution used to measure the SVGs.
    await page.setViewportSize({ width: 1280, height: 800 });
    const images = [75, 75.5].map(radius => Buffer.from(
      `<svg xmlns="http://www.w3.org/2000/svg" width="600" height="320">
        <rect width="100%" height="100%" fill="white"/>
        <circle cx="300" cy="170" r="${radius}" fill="navy"/>
      </svg>`,
    ));
    const ids = await selectPair(page, server, images, 'svg');
    // Older webviews don't expose :state(loading). Without waiting for both
    // images before layout, WebKit can measure the 800×600 placeholder.
    await page.evaluate(disableCustomStates);
    const release = await holdRequests(page, `**/clips/${ids[1]}/data?preview=1`);
    const viewer = page.locator(comparison.viewer);
    try {
      await compare(page);
      await expect(viewer).toBeVisible();
      await expect(page.locator(comparison.status)).toBeInViewport();
    } finally {
      release();
    }
    await expect(page.locator(comparison.status)).toBeHidden();
    await viewer.getByRole('button', { name: 'Diff', exact: true }).click();
    // Both have the same size. Only a narrow ring should differ.
    await expect(viewer.locator(comparison.statusBar)).toContainText('2 images · 600×320');
    const metrics = viewer.locator(comparison.metrics);
    await expect(metrics).toHaveText(/^0\.\d+% changed$/);
    // A single text assertion also passes while the badge is blinking.
    // The result should settle and stay visible through successive paints.
    await expect.poll(() => metrics.evaluate(async el => {
      for (let frame = 0; frame < 12; frame++) {
        await new Promise(requestAnimationFrame);
        if (!el.getClientRects().length) return false;
      }
      return true;
    })).toBe(true);
    const changed = await metrics.innerText();
    const details = viewer.getByText('Diff Breakdown', { exact: true });
    await details.click();
    await expect(viewer.getByRole('table')).toBeVisible();
    await details.click();
    await expect(metrics).toBeVisible();

    // Reload to restore the browser's built-in custom states. The same
    // viewport and pair should produce the same result with or without them.
    await page.reload();
    await checkPair(page, ids);
    await compare(page);
    await viewer.getByRole('button', { name: 'Diff', exact: true }).click();
    await expect(viewer.locator(comparison.statusBar)).toContainText('2 images · 600×320');
    await expect(metrics).toHaveText(changed);
  } finally {
    await server.stop();
  }
});

test('focus stays in Compare while an SVG retry is waiting for the server', async ({ page }) => {
  const server = await spawnServer();
  try {
    const images = ['red', 'blue'].map(fill => Buffer.from(
      `<svg xmlns="http://www.w3.org/2000/svg" width="600" height="320"><rect width="100%" height="100%" fill="${fill}"/></svg>`,
    ));
    const ids = await selectPair(page, server, images, 'svg');
    await page.evaluate(disableCustomStates);
    const url = `**/clips/${ids[1]}/data?preview=1`;
    await page.route(url, route => route.abort());
    await compare(page);
    const viewer = page.locator(comparison.viewer);
    const retry = viewer.getByRole('button', { name: /retry/i });
    await expect(retry).toBeVisible();
    await page.unroute(url);
    const release = await holdRequests(page, url);
    try {
      await retry.press('Enter');
      await expect(page.locator(comparison.closeButton)).toBeFocused();
      await expect(page.locator(comparison.status)).toBeInViewport();
      await page.keyboard.press('Tab');
      await expect(viewer.getByRole('button', { name: 'Side-by-Side' })).toBeFocused();
    } finally {
      release();
    }
    await expect(page.locator(comparison.imageInfo)).toContainText(/600×320.*600×320/);
    await expect(page.locator(comparison.status)).toBeHidden();
    await page.keyboard.press('3');
    await expect(viewer.locator(comparison.statusBar)).toContainText('2 images · 600×320');
    await expect(viewer.locator(comparison.metrics)).toHaveText('100% changed');
  } finally {
    await server.stop();
  }
});

// Different alpha, identical on the black matte. Avoid large JS pixel arrays.
async function blackPair(page: Page, width: number, height: number) {
  const sources = await page.evaluate(({ width, height }) => {
    const canvas = document.createElement('canvas');
    canvas.width = width;
    canvas.height = height;
    const transparent = canvas.toDataURL();
    canvas.getContext('2d')!.fillRect(0, 0, width, height);
    return [transparent, canvas.toDataURL()];
  }, { width, height });
  return sources.map(url => Buffer.from(url.split(',')[1], 'base64'));
}

test('a sampled black-on-black result stays explicitly inconclusive', async ({ page }) => {
  const server = await spawnServer();
  try {
    await selectPair(page, server, await blackPair(page, 2100, 2100));
    await compare(page);
    const viewer = page.locator(comparison.viewer);
    await viewer.getByRole('button', { name: 'Diff', exact: true }).click();
    await expect(viewer.locator(comparison.metrics)).toHaveText(/sampled.*inconclusive/i);
    await expect(page.locator(comparison.notice)).toBeEmpty();
  } finally {
    await server.stop();
  }
});

// The images load but their animation check cannot verify a static frame.
async function forceFrozenPreview(page: Page) {
  await page.route('**/clips/*/data?preview=1', route =>
    route.request().resourceType() === 'fetch' ? route.abort() : route.continue());
}

test('a wide frozen preview qualifies a zero result even below the sampling budget', async ({ page }) => {
  const server = await spawnServer();
  try {
    await selectPair(page, server, await blackPair(page, 4096, 128));
    const viewer = page.locator(comparison.viewer);
    const notice = page.locator(comparison.notice);
    // At full resolution the same pair needs no reduction warning.
    await compare(page);
    await page.keyboard.press('3');
    await expect(viewer.locator(comparison.metrics)).toHaveText('0% changed');
    await expect(notice).toBeEmpty();
    await page.keyboard.press('Escape');

    await forceFrozenPreview(page);
    await compare(page);
    await viewer.getByRole('button', { name: 'Diff', exact: true }).click();
    await expect(viewer.getByRole('button', { name: 'Animation Frozen' })).toBeVisible();
    await expect(viewer.locator(comparison.metrics)).toHaveText('0% changed');
    await expect(notice).toContainText('scaled-down frozen frame');
    await expect(notice).toBeInViewport();
    await page.keyboard.press('1');
    await expect(viewer).toHaveJSProperty('mode', 'fade');
    await expect(notice).toBeEmpty();
    await page.keyboard.press('3');
    await expect(notice).toBeVisible();
    await viewer.getByRole('button', { name: 'Wipe', exact: true }).click();
    await expect(notice).toBeEmpty();
    await page.keyboard.press('Escape');
    await expect(notice).toBeEmpty();
  } finally {
    await server.stop();
  }
});

test('the frozen frame warning clears after a static image check even when the percentage stays the same', async ({ page }) => {
  const server = await spawnServer();
  try {
    await selectPair(page, server, [generateTestImage(4096, 128, 'red'), generateTestImage(4096, 128, 'blue')]);
    let release!: () => void;
    const inspecting = new Promise<void>(resolve => { release = resolve; });
    await page.route('**/clips/*/data?preview=1', async route => {
      if (route.request().resourceType() === 'fetch') await inspecting;
      await route.continue();
    });
    const viewer = page.locator(comparison.viewer);
    const notice = page.locator(comparison.notice);
    try {
      await compare(page);
      await page.keyboard.press('3');
      await expect(viewer.locator(comparison.metrics)).toHaveText('100% changed');
      await expect(notice).toContainText('scaled-down frozen frame');
    } finally {
      release();
    }
    await expect(viewer.getByRole('button', { name: 'Animation Frozen' })).toBeHidden();
    await expect(notice).toBeEmpty();
    await expect(viewer.locator(comparison.metrics)).toHaveText('100% changed');
  } finally {
    await server.stop();
  }
});
