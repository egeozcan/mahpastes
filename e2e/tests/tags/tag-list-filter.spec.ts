import { test, expect } from '../../fixtures/test-fixtures';
import { createTempFile, generateTestImage } from '../../helpers/test-data';
import { selectors } from '../../helpers/selectors';
import * as path from 'path';

// Both tag lists were a short scroll box over every tag, with no way to
// narrow them by typing.
test.describe('Type to narrow a tag list', () => {
  test('a closed filter defers row creation and opens with the latest tags', async ({ app }) => {
    await app.createTag('photos');
    await app.page.reload();
    await app.waitForReady();
    const rows = app.page.locator('#tag-filter-list [data-tag-name]');
    await expect(rows).toHaveCount(0);
    await app.createTag('photos/trips');
    await app.openTagFilterDropdown();
    await expect(rows).toHaveCount(2);
    await expect(rows.first()).toBeFocused();
    await expect(rows.last()).toHaveAttribute('data-tag-name', 'photos/trips');
  });

  test('toggling a filter keeps the current rows and keyboard focus', async ({ app }) => {
    await app.createTag('books');
    await app.createTag('music');
    // Start with a settled tag tree, free of queued tag:created events.
    await app.page.reload();
    await app.waitForReady();
    await app.openTagFilterDropdown();
    const row = app.page.locator('#tag-filter-list [data-tag-name="music"]');
    const original = await row.elementHandle();
    if (!original) throw new Error('Missing music tag row');
    await row.focus();
    await app.page.keyboard.press('Enter');
    await expect(row.locator('input')).toBeChecked();
    await expect(row).toBeFocused();
    expect(await original.evaluate(el => el.isConnected)).toBe(true);
    await app.page.keyboard.press('Enter');
    await expect(row.locator('input')).not.toBeChecked();
  });

  test('the filter dropdown narrows as you type, keeping the parents of a match', async ({ app }) => {
    for (const name of ['work', 'work/client', 'work/client/alpha', 'home', 'travel']) await app.createTag(name);
    await app.openTagFilterDropdown();
    const row = (name: string) => app.page.locator(`#tag-filter-list [data-tag-name="${name}"]`);
    const search = app.page.locator('[data-testid="tag-filter-search"]');

    await search.fill('ALPHA');
    await expect(row('work/client/alpha')).toBeVisible();
    await expect(row('work/client')).toBeVisible();
    await expect(row('work')).toBeVisible();
    await expect(row('home')).toBeHidden();
    await expect(row('travel')).toBeHidden();

    // Down from the field lands on the first row left.
    await app.page.keyboard.press('ArrowDown');
    await expect(row('work')).toBeFocused();

    await search.fill('zzz');
    await expect(app.page.locator('#tag-filter-list')).toContainText('No tag matches.');
    await search.fill('');
    await expect(row('home')).toBeVisible();
    await expect(app.page.locator('#tag-filter-list')).not.toContainText('No tag matches.');
  });

  test('the query does not outlive the dropdown', async ({ app }) => {
    await app.createTag('home');
    await app.createTag('travel');
    await app.openTagFilterDropdown();
    await app.page.locator('[data-testid="tag-filter-search"]').fill('home');
    await app.page.keyboard.press('Escape');
    await app.openTagFilterDropdown();
    await expect(app.page.locator('[data-testid="tag-filter-search"]')).toHaveValue('');
    await expect(app.page.locator('#tag-filter-list [data-tag-name="travel"]')).toBeVisible();
  });

  test('the card popover narrows from its field, and Enter on an existing name sets that tag', async ({ app }) => {
    for (const name of ['invoices', 'receipts', 'travel']) await app.createTag(name);
    const filePath = await createTempFile(generateTestImage(), 'png');
    const filename = path.basename(filePath);
    await app.uploadFile(filePath);
    const card = await app.getClipByFilename(filename);
    await card.hover();
    await card.locator(selectors.clipActions.menuTrigger).click();
    await app.page.locator('.card-menu-dropdown [data-action="tags"]').click();

    const field = app.page.locator('[data-testid="create-tag-input"]');
    const row = (name: string) => app.page.locator(`#tag-popover-list [data-tag-name="${name}"]`);
    await field.fill('rec');
    await expect(row('receipts')).toBeVisible();
    await expect(row('invoices')).toBeHidden();

    await field.fill('receipts');
    await app.page.keyboard.press('Enter');
    await expect(app.page.locator('#tag-popover [data-testid="tag-checkbox-receipts"]')).toBeChecked();
    await expect(field).toHaveValue('');
    await expect(row('invoices')).toBeVisible();
    await expect(card).toContainText('receipts');
  });

  // A tag could be renamed or hidden only from its folder card in folder
  // mode; its row here offered Merge alone, behind a right-click.
  test('a tag row has its own menu: rename and hide from where the tag is listed', async ({ app }) => {
    await app.createTag('drafts');
    const filePath = await createTempFile(generateTestImage(), 'png');
    const filename = path.basename(filePath);
    await app.uploadFile(filePath);
    await app.addTagToClip(filename, 'drafts');
    await app.openTagFilterDropdown();
    const row = app.page.locator('#tag-filter-list [data-tag-name="drafts"]');
    const checkbox = row.locator('input[type="checkbox"]');

    // The menu button does not tick the row's filter checkbox.
    await row.locator('[data-tag-menu]').click();
    await expect(checkbox).not.toBeChecked();
    await expect(app.page.locator('.card-menu-dropdown [data-action="rename"]')).toBeVisible();
    await expect(app.page.locator('.card-menu-dropdown [data-action="merge-into"]')).toBeVisible();

    await app.page.locator('.card-menu-dropdown [data-action="rename"]').click();
    await expect(app.page.locator(selectors.prompt.title)).toHaveText('Rename Tag');
    await app.page.locator(selectors.prompt.input).fill('sketches');
    await app.page.locator(selectors.prompt.saveButton).click();
    await expect(app.page.locator('#tag-filter-list [data-tag-name="sketches"]')).toHaveCount(1);
    await expect(await app.getClipByFilename(filename)).toContainText('sketches');

    // Hide from the same menu, opened with the keyboard's menu key this time.
    await app.openTagFilterDropdown();
    const renamed = app.page.locator('#tag-filter-list [data-tag-name="sketches"]');
    await renamed.focus();
    await app.page.keyboard.press('Shift+F10');
    await app.page.locator('.card-menu-dropdown [data-action="hide"]').click();
    await app.waitForToast(/Tag hidden/);
    // The normal listing hides clips carrying a hidden tag.
    await app.expectClipCount(0);
    expect(await app.page.evaluate(() => (window as any).getHiddenTags().length)).toBe(1);
  });
});
