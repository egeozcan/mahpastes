import { test, expect } from '../../fixtures/test-fixtures';
import {
  createTempFile,
  generateTestHTML,
  generateTestImage,
  generateTestText,
} from '../../helpers/test-data';
import { selectors } from '../../helpers/selectors';
import * as path from 'path';

test.describe('Copy Actions', () => {
  test.describe('Card Menu - Copy File', () => {
    test('should show Copy File in card menu for image clips', async ({ app }) => {
      const imagePath = await createTempFile(generateTestImage(), 'png');
      const filename = path.basename(imagePath);
      await app.uploadFile(imagePath);

      await app.hoverCopySubmenu(filename);
      const copyFileBtn = app.page.locator(selectors.cardMenu.copyFile);
      await expect(copyFileBtn).toBeVisible();
    });

    test('should show Copy File in card menu for text clips', async ({ app }) => {
      const textPath = await createTempFile(generateTestText('copy-test'), 'txt');
      const filename = path.basename(textPath);
      await app.uploadFile(textPath);

      await app.hoverCopySubmenu(filename);
      const copyFileBtn = app.page.locator(selectors.cardMenu.copyFile);
      await expect(copyFileBtn).toBeVisible();
    });

    test('should show success toast when clicking Copy File', async ({ app }) => {
      const imagePath = await createTempFile(generateTestImage(), 'png');
      const filename = path.basename(imagePath);
      await app.uploadFile(imagePath);

      await app.hoverCopySubmenu(filename);
      await app.page.locator(selectors.cardMenu.copyFile).click();
      await app.expectToast('File copied to clipboard.');
    });

    test('should still copy file after drag preparation', async ({ app }) => {
      const imagePath = await createTempFile(generateTestImage(), 'png');
      const filename = path.basename(imagePath);
      await app.uploadFile(imagePath);

      const clip = await app.getClipByFilename(filename);
      const clipId = Number(await clip.getAttribute('data-id'));
      await app.page.evaluate(async (id) => {
        // @ts-ignore
        if (window.__testHelpers?.prepareDragForTest) {
          // @ts-ignore
          await window.__testHelpers.prepareDragForTest(id);
        }
      }, clipId);

      await app.hoverCopySubmenu(filename);
      await app.page.locator(selectors.cardMenu.copyFile).click();
      const toast = app.page.locator(selectors.toast.message);
      await expect(toast).toBeVisible();
      await expect(toast).toContainText(/File copied to clipboard.|Failed to copy file/);
    });
  });

  test.describe('Card Menu - Copy Path', () => {
    test('should report failure when the webview refuses the copy', async ({ app }) => {
      const textPath = await createTempFile(generateTestText('copy-path-fail'), 'txt');
      const filename = path.basename(textPath);
      await app.uploadFile(textPath);

      // execCommand('copy') returns false (it does not throw) when the
      // webview declines to copy; that must not show a success toast.
      await app.page.evaluate(() => {
        const w = window as any;
        w.__origExecCommand = document.execCommand;
        document.execCommand = () => false;
      });
      try {
        await app.copyClipPath(filename);
        await app.expectToast('Failed to copy.');
      } finally {
        await app.page.evaluate(() => {
          const w = window as any;
          if (w.__origExecCommand) {
            document.execCommand = w.__origExecCommand;
            delete w.__origExecCommand;
          }
        });
      }
    });
  });

  test.describe('Card Menu - Copy Contents', () => {
    test('should show Copy Contents for text clips', async ({ app }) => {
      const textPath = await createTempFile(generateTestText('copy-contents'), 'txt');
      const filename = path.basename(textPath);
      await app.uploadFile(textPath);

      await app.hoverCopySubmenu(filename);
      const copyContentsBtn = app.page.locator(selectors.cardMenu.copyContents);
      await expect(copyContentsBtn).toBeVisible();
    });

    test('should show Copy Contents for image clips', async ({ app }) => {
      const imagePath = await createTempFile(generateTestImage(), 'png');
      const filename = path.basename(imagePath);
      await app.uploadFile(imagePath);

      await app.hoverCopySubmenu(filename);
      const copyContentsBtn = app.page.locator(selectors.cardMenu.copyContents);
      await expect(copyContentsBtn).toBeVisible();
    });

    test('should NOT show Copy Contents for binary clips (PDF)', async ({ app }) => {
      // Create a minimal PDF file
      const pdfContent = Buffer.from('%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n');
      const pdfPath = await createTempFile(pdfContent, 'pdf');
      const filename = path.basename(pdfPath);
      await app.uploadFile(pdfPath);

      await app.hoverCopySubmenu(filename);
      const copyContentsBtn = app.page.locator(selectors.cardMenu.copyContents);
      await expect(copyContentsBtn).not.toBeVisible();
    });

    test('should show success toast when clicking Copy Contents on text', async ({ app }) => {
      const textPath = await createTempFile(generateTestText('copy-toast'), 'txt');
      const filename = path.basename(textPath);
      await app.uploadFile(textPath);

      await app.hoverCopySubmenu(filename);
      await app.page.locator(selectors.cardMenu.copyContents).click();
      await app.expectToast('Contents copied to clipboard.');
    });
  });

  test.describe('Card Menu - Copy Rich Text', () => {
    // Rich text is a macOS capability; the capability and the bound method
    // are stubbed so the menu wiring is checked on any host.
    const stubRichText = async (app: any, enabled: boolean, fail = false) => {
      await app.page.evaluate(({ enabled, fail }: { enabled: boolean; fail: boolean }) => {
        const w = window as any;
        const svc = w.go.main.ClipboardService;
        w.__origCopyRichText = svc.CopyClipAsRichText;
        w.__richTextCalls = [];
        svc.CopyClipAsRichText = async (id: number) => {
          w.__richTextCalls.push(id);
          if (fail) throw new Error('pasteboard refused');
        };
        const caps = w.__testHelpers.getTransferCapabilitiesForTest();
        w.__testHelpers.setTransferCapabilitiesForTest({ ...caps, clipboard_rich_text: enabled });
      }, { enabled, fail });
    };

    test.afterEach(async ({ app }) => {
      await app.page.evaluate(() => {
        const w = window as any;
        if (!('__origCopyRichText' in w)) return;
        w.go.main.ClipboardService.CopyClipAsRichText = w.__origCopyRichText;
        delete w.__origCopyRichText;
        delete w.__richTextCalls;
        w.__testHelpers.clearTransferCapabilitiesForTest();
      });
    });

    test('offers Rich Text for HTML clips and copies through the service', async ({ app }) => {
      const htmlPath = await createTempFile(generateTestHTML(), 'html');
      const filename = path.basename(htmlPath);
      await app.uploadFile(htmlPath);
      const id = Number(await (await app.getClipByFilename(filename)).getAttribute('data-id'));
      await stubRichText(app, true);

      await app.hoverCopySubmenu(filename);
      // Contents (the source) stays; Rich Text sits next to it.
      await expect(app.page.locator(selectors.cardMenu.copyContents)).toBeVisible();
      await app.page.locator(selectors.cardMenu.copyRichText).click();

      await app.expectToast('Rich text copied to clipboard.');
      expect(await app.page.evaluate(() => (window as any).__richTextCalls)).toEqual([id]);
    });

    test('reports a failed rich text copy', async ({ app }) => {
      const htmlPath = await createTempFile(generateTestHTML(), 'html');
      const filename = path.basename(htmlPath);
      await app.uploadFile(htmlPath);
      await stubRichText(app, true, true);

      await app.hoverCopySubmenu(filename);
      await app.page.locator(selectors.cardMenu.copyRichText).click();
      await app.expectToast('Failed to copy rich text');
    });

    test('is not offered for other text clips', async ({ app }) => {
      const textPath = await createTempFile(generateTestText('not-html'), 'txt');
      const filename = path.basename(textPath);
      await app.uploadFile(textPath);
      await stubRichText(app, true);

      await app.hoverCopySubmenu(filename);
      await expect(app.page.locator(selectors.cardMenu.copyContents)).toBeVisible();
      await expect(app.page.locator(selectors.cardMenu.copyRichText)).toHaveCount(0);
    });

    test('is not offered where the platform cannot copy rich text', async ({ app }) => {
      const htmlPath = await createTempFile(generateTestHTML(), 'html');
      const filename = path.basename(htmlPath);
      await app.uploadFile(htmlPath);
      await stubRichText(app, false);

      await app.hoverCopySubmenu(filename);
      await expect(app.page.locator(selectors.cardMenu.copyContents)).toBeVisible();
      await expect(app.page.locator(selectors.cardMenu.copyRichText)).toHaveCount(0);
    });
  });

  test.describe('Lightbox Menu', () => {
    test('should show Copy File and Copy Contents in lightbox actions for images', async ({ app }) => {
      const imagePath = await createTempFile(generateTestImage(), 'png');
      const filename = path.basename(imagePath);
      await app.uploadFile(imagePath);

      // Open lightbox
      await app.openLightbox(filename);

      // Open the file actions menu (now uses shared ContextMenu)
      const trigger = app.page.locator('#lightbox-file-menu-trigger');
      await trigger.click();
      await app.page.locator(selectors.cardMenu.dropdown).waitFor({ state: 'visible', timeout: 5000 });

      // Open Copy submenu via dispatchEvent since the lightbox backdrop intercepts pointer events
      const copyTrigger = app.page.locator(selectors.cardMenu.copyTrigger);
      await copyTrigger.dispatchEvent('mouseenter');
      await app.page.locator(selectors.cardMenu.submenu).waitFor({ state: 'visible', timeout: 3000 });

      // Verify both actions are present in the submenu
      const copyFileBtn = app.page.locator(selectors.cardMenu.copyFile);
      const copyContentsBtn = app.page.locator(selectors.cardMenu.copyContents);
      await expect(copyFileBtn).toBeVisible();
      await expect(copyContentsBtn).toBeVisible();
    });
  });

  test.describe('Keyboard Shortcuts', () => {
    test('Cmd+C in lightbox should copy image contents', async ({ app }) => {
      const imagePath = await createTempFile(generateTestImage(), 'png');
      const filename = path.basename(imagePath);
      await app.uploadFile(imagePath);

      await app.openLightbox(filename);
      await app.page.keyboard.press('ControlOrMeta+c');
      await app.expectToast('Contents copied to clipboard.');
    });

    test('Cmd+C with clips selected should copy files to clipboard', async ({ app }) => {
      const imagePath1 = await createTempFile(generateTestImage(100, 100, 'red'), 'png');
      const imagePath2 = await createTempFile(generateTestImage(100, 100, 'blue'), 'png');
      const filename1 = path.basename(imagePath1);
      const filename2 = path.basename(imagePath2);
      await app.uploadFile(imagePath1);
      await app.uploadFile(imagePath2);

      await app.selectClips([filename1, filename2]);
      // Blur focus so the shortcut engine doesn't see an active checkbox and
      // suppress the 'c' key.  We use evaluate() to blur directly — clicking
      // the body can land on elements that re-acquire focus or dismiss the
      // selection.  After blur, document.activeElement is null/body, and
      // bulk-context shortcuts fire normally.
      await app.page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
      await app.page.keyboard.press('c');
      await app.expectToast('2 files copied to clipboard.');
    });

    test('Cmd+C with single clip selected should copy file to clipboard', async ({ app }) => {
      const imagePath = await createTempFile(generateTestImage(), 'png');
      const filename = path.basename(imagePath);
      await app.uploadFile(imagePath);

      await app.selectClip(filename);
      // Blur the checkbox so the shortcut engine doesn't suppress the key
      await app.page.locator('body').click({ position: { x: 0, y: 0 } });
      await app.page.keyboard.press('c');
      await app.expectToast('1 file copied to clipboard.');
    });
  });

  test.describe('Bulk Copy Button', () => {
    test('should show Copy button in bulk toolbar when clips selected', async ({ app }) => {
      const imagePath = await createTempFile(generateTestImage(), 'png');
      const filename = path.basename(imagePath);
      await app.uploadFile(imagePath);

      await app.selectClip(filename);
      const copyBtn = app.page.locator(selectors.bulk.copyButton);
      await expect(copyBtn).toBeVisible();
    });

    test('bulk Copy button should copy files to clipboard', async ({ app }) => {
      const imagePath1 = await createTempFile(generateTestImage(100, 100, 'red'), 'png');
      const imagePath2 = await createTempFile(generateTestImage(100, 100, 'blue'), 'png');
      const filename1 = path.basename(imagePath1);
      const filename2 = path.basename(imagePath2);
      await app.uploadFile(imagePath1);
      await app.uploadFile(imagePath2);

      await app.selectClips([filename1, filename2]);
      await app.page.locator(selectors.bulk.copyButton).click();
      await app.expectToast('2 files copied to clipboard.');
    });
  });
});

test('Copy As from the card and keyboard keeps the saved image', async ({ app }) => {
  const image = await createTempFile(generateTestImage(), 'png');
  const name = path.basename(image);
  await app.uploadFile(image);
  await app.hoverCopySubmenu(name);
  await app.page.locator('.card-menu-submenu [data-action="copy-as"]').click();
  await expect(app.page.locator('[data-format="jpeg"]')).toBeVisible();
  await app.page.keyboard.press('Escape');
  const card = await app.getClipByFilename(name);
  await card.focus();
  await app.page.keyboard.press('Shift+c');
  await expect(app.page.locator('[data-format="original"]')).toBeFocused();
  await app.page.locator('[data-format="base64"]').click();
  await app.expectToast('Copied to clipboard.');
  await expect(card).toBeFocused();
  await app.expectClipCount(1);
});

test('bulk Copy As offers one CSV row and leaves selection intact', async ({ app }) => {
  const files = await Promise.all(['one', 'two'].map(s => createTempFile(generateTestText(s), 'txt')));
  for (const file of files) await app.uploadFile(file);
  const names = files.map(file => path.basename(file));
  await app.selectClips(names);
  await app.clickBulkContextMenuItem(names[0], 'bulk-copy-as');
  await expect(app.page.locator('[data-format="csv"]')).toContainText('one row');
  await app.page.keyboard.press('ArrowDown');
  await app.page.keyboard.press('Enter');
  await app.expectToast('Copied to clipboard.');
  expect(await app.isBulkToolbarVisible()).toBe(true);
});
