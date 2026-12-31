/**
 * share-ui.spec.ts
 *
 * Single-instance UI smoke tests for the Share tab.
 *
 * WHAT IS TESTED:
 *   - The sidebar 2×2 grid contains all four tabs (Clips, Watch, Serve, Share).
 *   - Clicking the Share tab activates its view.
 *   - The "Share a Tag" modal opens on clicking "+ Share a Tag".
 *   - The "Follow a Share" modal opens on clicking "+ Follow a Share".
 *   - The follow-modal client-side validation rejects malformed share strings and
 *     shows an error, then hides it when the field is cleared.
 */

import { test, expect } from '../../fixtures/test-fixtures.js';
import { selectors } from '../../helpers/selectors.js';

test.describe('Share - UI smoke tests', () => {

  // One case below stubs a ShareService binding in-page. The page is
  // worker-scoped and outlives this file, so hand the real bindings back
  // afterwards rather than leaking a stub into whatever runs next.
  test.beforeEach(async ({ app }) => {
    await app.page.evaluate(() => {
      const w = window as any;
      const svc = w.go?.main?.ShareService;
      if (!svc) return;
      if (!w.__realShareService) w.__realShareService = { ...svc };
      Object.assign(svc, w.__realShareService);
    }).catch(() => {});
  });

  test.afterEach(async ({ app }) => {
    await app.page.evaluate(() => {
      const w = window as any;
      if (w.__realShareService && w.go?.main?.ShareService) {
        Object.assign(w.go.main.ShareService, w.__realShareService);
      }
    }).catch(() => {});
  });

  test('sidebar 2×2 grid has all four tabs', async ({ app }) => {
    await app.openDrawer();
    await expect(app.page.locator('#view-tab-clips')).toBeVisible();
    await expect(app.page.locator('#view-tab-watch')).toBeVisible();
    await expect(app.page.locator('#view-tab-serve')).toBeVisible();
    await expect(app.page.locator('#view-tab-share')).toBeVisible();
  });

  test('Share tab activates the share view', async ({ app }) => {
    await app.openDrawer();
    await app.page.click('#view-tab-share');
    // The share-view section should become visible (hidden class removed).
    await app.page.waitForFunction(
      () => !(document.getElementById('share-view')?.classList.contains('hidden') ?? true),
      { timeout: 5000 },
    );
    await expect(app.page.locator('#share-view')).toBeVisible();
    // The clips view should be hidden.
    await expect(app.page.locator('#view-tab-share')).toHaveAttribute('aria-selected', 'true');
  });

  test('"Share a Tag" modal opens and closes', async ({ app }) => {
    // Requires at least one tag so the picker is populated.
    await app.createTag('ui-test-share-tag');

    await app.openDrawer();
    await app.page.click('#view-tab-share');
    await app.page.waitForFunction(
      () => !(document.getElementById('share-view')?.classList.contains('hidden') ?? true),
      { timeout: 5000 },
    );

    // Open the modal.
    await app.page.click('#add-share-btn');
    await app.page.waitForFunction(
      () => !(document.getElementById('create-share-modal')?.classList.contains('hidden') ?? true),
      { timeout: 5000 },
    );
    await expect(app.page.locator('#create-share-modal')).toBeVisible();
    await expect(app.page.locator('#create-share-tag-select')).toBeVisible();

    // Close via Cancel button.
    await app.page.click('.create-share-close');
    await app.page.waitForFunction(
      () => document.getElementById('create-share-modal')?.classList.contains('hidden') ?? true,
      { timeout: 5000 },
    );
    await expect(app.page.locator('#create-share-modal')).toBeHidden();
  });

  test('"Follow a Share" modal opens and closes', async ({ app }) => {
    await app.openDrawer();
    await app.page.click('#view-tab-share');
    await app.page.waitForFunction(
      () => !(document.getElementById('share-view')?.classList.contains('hidden') ?? true),
      { timeout: 5000 },
    );

    // Open the follow modal.
    await app.page.click('#add-follow-btn');
    await app.page.waitForFunction(
      () => !(document.getElementById('follow-share-modal')?.classList.contains('hidden') ?? true),
      { timeout: 5000 },
    );
    await expect(app.page.locator('#follow-share-modal')).toBeVisible();
    await expect(app.page.locator('#follow-share-string')).toBeVisible();

    // Tag section should be hidden until a valid string is entered.
    await expect(app.page.locator('#follow-share-tag-section')).toBeHidden();

    // Close via Cancel button.
    await app.page.click('.follow-share-close');
    await app.page.waitForFunction(
      () => document.getElementById('follow-share-modal')?.classList.contains('hidden') ?? true,
      { timeout: 5000 },
    );
    await expect(app.page.locator('#follow-share-modal')).toBeHidden();
  });

  test('follow-modal validation rejects malformed strings', async ({ app }) => {
    await app.openDrawer();
    await app.page.click('#view-tab-share');
    await app.page.waitForFunction(
      () => !(document.getElementById('share-view')?.classList.contains('hidden') ?? true),
      { timeout: 5000 },
    );
    await app.page.click('#add-follow-btn');
    await app.page.waitForFunction(
      () => !(document.getElementById('follow-share-modal')?.classList.contains('hidden') ?? true),
      { timeout: 5000 },
    );

    // Stub TestFollowConnection so the happy-path case doesn't actually dial
    // (this test is about the UI gating, not real peer discovery).
    await app.page.evaluate(() => {
      (window as any).go.main.ShareService.TestFollowConnection = async () => undefined;
    });

    const textarea = app.page.locator('#follow-share-string');
    const invalidEl = app.page.locator('#follow-share-invalid');
    const tagSection = app.page.locator('#follow-share-tag-section');
    const confirmBtn = app.page.locator('#follow-share-confirm-btn');

    // Case 1: plainly wrong string — client-side parse fails → invalidFormat state.
    await textarea.fill('not-a-share-link');
    await app.page.evaluate(() =>
      document.getElementById('follow-share-string')?.dispatchEvent(new Event('input', { bubbles: true })),
    );
    await expect(invalidEl).toBeVisible();
    await expect(tagSection).toBeHidden();
    await expect(confirmBtn).toBeDisabled();

    // Case 2: correct prefix but invalid base64url chars — also fails client-side.
    await textarea.fill('mp-share:v1:!@#$%');
    await app.page.evaluate(() =>
      document.getElementById('follow-share-string')?.dispatchEvent(new Event('input', { bubbles: true })),
    );
    await expect(invalidEl).toBeVisible();
    await expect(tagSection).toBeHidden();
    await expect(confirmBtn).toBeDisabled();

    // Case 3: empty field — no error block visible, confirm still disabled.
    await textarea.fill('');
    await app.page.evaluate(() =>
      document.getElementById('follow-share-string')?.dispatchEvent(new Event('input', { bubbles: true })),
    );
    await expect(invalidEl).toBeHidden();
    await expect(confirmBtn).toBeDisabled();

    // Case 4: valid prefix + base64url blob — passes client parse, stubbed
    // TestFollowConnection resolves, tag section appears. Tag input is empty
    // so confirm stays disabled until user types a tag.
    await textarea.fill('mp-share:v1:AAABBBCCC');
    await app.page.evaluate(() =>
      document.getElementById('follow-share-string')?.dispatchEvent(new Event('input', { bubbles: true })),
    );
    // Tag section appears after the 400ms input debounce + stubbed resolve.
    await expect(tagSection).toBeVisible({ timeout: 3000 });
    // Type a tag — confirm should enable.
    await app.page.locator('#follow-share-local-tag').fill('some-tag');
    await expect(confirmBtn).toBeEnabled();
  });

  test('Sync and Share cards expose a QR code modal with focus restoration and cleanup', async ({ app }) => {
    const syncTag = await app.createTag('qr-sync-tag');
    await app.createTag('qr-share-tag');

    // Create two-way sync through the UI to verify immediate QR display, Copy focus, and DOM cleanup.
    await app.openDrawer();
    await app.page.click('#view-tab-share');
    await expect(app.page.locator(selectors.shareView.section)).toBeVisible();

    await app.page.click(selectors.shareView.addSyncButton);
    await expect(app.page.locator(selectors.shareView.createModal)).toBeVisible();
    await app.page.selectOption(selectors.shareView.createTagSelect, String(syncTag.tagID));
    await app.page.click(selectors.shareView.createConfirmButton);

    await expect(app.page.locator(selectors.shareView.createResultSection)).toBeVisible({ timeout: 15000 });
    await expect(app.page.locator(`${selectors.shareView.createQRBox} svg`)).toBeVisible();
    await expect(app.page.locator(selectors.shareView.createCopyButton)).toBeFocused();
    const inviteString = (await app.page.locator(selectors.shareView.createStringBox).textContent()) || '';
    expect(inviteString).toMatch(/^mp-sync:v1:/);

    await app.page.locator(selectors.shareView.createCloseButton).last().click();
    await expect(app.page.locator(selectors.shareView.createModal)).toBeHidden();
    await expect(app.page.locator(selectors.shareView.createStringBox)).toHaveText('');

    const status = await app.getShareStatus();
    const syncID = status.syncs.find((s: any) => s.local_tag_id === syncTag.tagID)!.id;
    const { shareString, tagID: shareTagID } = await app.startShare('qr-share-tag');
    try {
      await app.page.evaluate(() => (window as any).ShareView.refresh());

      // Two-Way Sync card QR button opens #share-qr-modal with an SVG QR and invite string.
      const syncQRBtn = app.page.locator(selectors.shareView.syncQRButton).first();
      await expect(syncQRBtn).toBeVisible();
      await syncQRBtn.click();

      const qrModal = app.page.locator(selectors.shareView.qrModal);
      await expect(qrModal).toBeVisible();
      await expect(app.page.locator(selectors.shareView.qrStringBox)).toHaveText(inviteString);
      await expect(app.page.locator(`${selectors.shareView.qrCodeBox} svg`)).toBeVisible();

      // Trigger a live list refresh while the modal is open, then close via Escape
      // and verify credential DOM cleanup + focus restoration to the card's QR button.
      await app.page.evaluate(() => (window as any).ShareView.refresh());
      await app.page.keyboard.press('Escape');
      await expect(qrModal).toBeHidden();
      await expect(app.page.locator(selectors.shareView.qrStringBox)).toHaveText('');
      await expect(app.page.locator(`${selectors.shareView.qrCodeBox} svg`)).toHaveCount(0);
      await expect(app.page.locator(selectors.shareView.syncQRButton).first()).toBeFocused();

      // One-Way Share card QR button also opens #share-qr-modal with the share link.
      const pubQRBtn = app.page.locator(selectors.shareView.pubQRButton).first();
      await expect(pubQRBtn).toBeVisible();
      await pubQRBtn.click();
      await expect(qrModal).toBeVisible();
      await expect(app.page.locator(selectors.shareView.qrStringBox)).toHaveText(shareString);
      await expect(app.page.locator(`${selectors.shareView.qrCodeBox} svg`)).toBeVisible();
      await qrModal.locator(selectors.shareView.qrCloseButton).last().click();
      await expect(qrModal).toBeHidden();
      await expect(app.page.locator(selectors.shareView.qrStringBox)).toHaveText('');
    } finally {
      await app.stopSync(syncID);
      await app.stopShare(shareTagID);
    }
  });

  test('delayed StartSync resolution does not overwrite a reopened create modal', async ({ app }) => {
    const t1 = await app.createTag('race-sync-1');
    const t2 = await app.createTag('race-sync-2');

    await app.openDrawer();
    await app.page.click('#view-tab-share');
    await expect(app.page.locator(selectors.shareView.section)).toBeVisible();

    await app.page.evaluate(() => {
      const w = window as any;
      w.__resolveDelayedSync = null;
      w.go.main.ShareService.StartSync = () => new Promise((resolve) => {
        w.__resolveDelayedSync = resolve;
      });
    });

    // Start creating for tag 1, close while in flight, reopen for tag 2, then resolve tag 1.
    await app.page.click(selectors.shareView.addSyncButton);
    await app.page.selectOption(selectors.shareView.createTagSelect, String(t1.tagID));
    await app.page.click(selectors.shareView.createConfirmButton);
    await app.page.locator(selectors.shareView.createCloseButton).first().click();
    await expect(app.page.locator(selectors.shareView.createModal)).toBeHidden();

    await app.page.click(selectors.shareView.addSyncButton);
    await app.page.selectOption(selectors.shareView.createTagSelect, String(t2.tagID));
    await app.page.evaluate(() => {
      (window as any).__resolveDelayedSync?.({ invite_string: 'mp-sync:v1:STALE_TAG1' });
    });
    await app.page.waitForTimeout(200);

    // Picker must remain visible with tag 2 selected, never overwritten by stale tag 1 result.
    await expect(app.page.locator(selectors.shareView.createResultSection)).toBeHidden();
    await expect(app.page.locator(selectors.shareView.createStringBox)).toHaveText('');
    await app.page.locator(selectors.shareView.createCloseButton).first().click();
  });

  test('Desktop QR modals meet scannability, contrast, form a11y, and sync/share parity requirements', async ({ app }) => {
    const shareTag = await app.createTag('qr-parity-share');
    await app.openDrawer();
    await app.page.click('#view-tab-share');
    await expect(app.page.locator(selectors.shareView.section)).toBeVisible();

    // Form labels must be explicitly associated with their inputs via `for`.
    await expect(app.page.locator('label[for="create-share-tag-select"]')).toHaveCount(1);
    await expect(app.page.locator('label[for="follow-share-string"]')).toHaveCount(1);
    await expect(app.page.locator('label[for="follow-share-local-tag"]')).toHaveCount(1);
    await expect(app.page.locator('label[for="edit-follow-tag-input"]')).toHaveCount(1);

    // Modal headings must meet contrast (text-stone-600, not text-stone-400).
    await expect(app.page.locator('#create-share-title')).toHaveClass(/text-stone-600/);
    await expect(app.page.locator('#share-qr-title')).toHaveClass(/text-stone-600/);

    // Opening in sync mode adapts heading and submit CTA.
    await app.page.click(selectors.shareView.addSyncButton);
    await expect(app.page.locator(selectors.shareView.createModal)).toBeVisible();
    await expect(app.page.locator('#create-share-title')).toHaveText(/Sync a tag/i);
    await expect(app.page.locator(selectors.shareView.createConfirmButton)).toHaveText(/Start Sync/i);

    // Clicking backdrop closes #create-share-modal.
    await app.page.locator(selectors.shareView.createModal).click({ position: { x: 4, y: 4 } });
    await expect(app.page.locator(selectors.shareView.createModal)).toBeHidden();

    // Creating a one-way share also auto-shows a scalable QR SVG with accessible title and 4-module quiet zone.
    await app.page.click(selectors.shareView.addShareButton);
    await expect(app.page.locator('#create-share-title')).toHaveText(/Share a tag/i);
    await expect(app.page.locator(selectors.shareView.createConfirmButton)).toHaveText(/Start Share/i);
    await app.page.selectOption(selectors.shareView.createTagSelect, String(shareTag.tagID));
    await app.page.click(selectors.shareView.createConfirmButton);

    try {
      await expect(app.page.locator(selectors.shareView.createResultSection)).toBeVisible({ timeout: 15000 });
      const qrSvg = app.page.locator(`${selectors.shareView.createQRBox} svg`);
      await expect(qrSvg).toBeVisible();
      // Scalable SVG omits fixed width/height pixel attributes so it never overflows the modal.
      expect(await qrSvg.getAttribute('width')).toBeNull();
      expect(await qrSvg.getAttribute('viewBox')).toBeTruthy();
      await expect(app.page.locator('#create-share-qr-toggle-btn')).toHaveAttribute('aria-expanded', 'true');
      await expect(app.page.locator('#create-share-qr-toggle-btn')).toHaveAttribute('aria-controls', 'create-share-qr-box');
      await expect(app.page.locator(selectors.shareView.createStringBox)).toHaveClass(/select-all/);

      // Toggling QR updates aria-expanded.
      await app.page.click('#create-share-qr-toggle-btn');
      await expect(app.page.locator('#create-share-qr-toggle-btn')).toHaveAttribute('aria-expanded', 'false');
      await app.page.locator(selectors.shareView.createCloseButton).last().click();
    } finally {
      await app.stopShare(shareTag.tagID).catch(() => {});
    }
  });
});
