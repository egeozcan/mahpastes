import { test, expect } from '../../fixtures/test-fixtures';
import { createTempFile, generateTestImage } from '../../helpers/test-data';
import { selectors } from '../../helpers/selectors';

/**
 * System-wide shortcuts: "save clipboard" and "save clipboard and edit it".
 *
 * The e2e instances run headless, where the backend registers nothing with the
 * OS (several instances run at once and must not grab keys system-wide), so a
 * shortcut cannot actually be pressed here. Go tests cover press → open
 * request; these cover the settings and what the window does with the
 * request (`handleOpenRequests({ paste_clipboard, edit_clipboard })`).
 */

const gs = selectors.globalShortcuts;

type Settings = {
  platform: string;
  supported: boolean;
  shortcuts: { id: string; combo: string; default_combo: string; active: boolean; error: string }[];
};

async function getSettings(app: any): Promise<Settings> {
  return app.page.evaluate(() => (window as any).go.main.GlobalShortcutService.GetGlobalShortcuts());
}

// What the settings badge shows for a combination.
function display(combo: string, platform: string): string {
  if (!combo) return 'None';
  const parts = combo.split('+');
  const key = parts.pop()!;
  const keyLabel = key === 'space' ? 'Space' : key.toUpperCase();
  if (platform === 'darwin') {
    const sym: Record<string, string> = { ctrl: '⌃', alt: '⌥', shift: '⇧', super: '⌘' };
    return parts.map(m => sym[m]).join('') + keyLabel;
  }
  const names: Record<string, string> = { ctrl: 'Ctrl', alt: 'Alt', shift: 'Shift', super: platform === 'windows' ? 'Win' : 'Super' };
  return [...parts.map(m => names[m]), keyLabel].join('+');
}

test.describe('Global shortcut settings', () => {
  test('lists all actions with their defaults', async ({ app }) => {
    const settings = await getSettings(app);
    expect(settings.supported).toBe(true);
    await app.openSettingsModal();

    await expect(app.page.locator(gs.section)).toBeVisible();
    for (const id of ['capture', 'capture_edit', 'quick_paste']) {
      const sc = settings.shortcuts.find(s => s.id === id)!;
      expect(sc.combo).toBe(sc.default_combo);
      await expect(app.page.locator(gs.badge(id))).toHaveText(display(sc.default_combo, settings.platform));
      // Already the default: nothing to reset to.
      await expect(app.page.locator(gs.reset(id))).toHaveCount(0);
    }
    await expect(app.page.locator(gs.note)).toContainText('System Notifications');
  });

  test('records a new combination, then resets it to the default', async ({ app }) => {
    const before = await getSettings(app);
    await app.openSettingsModal();
    const badge = app.page.locator(gs.badge('capture'));

    await badge.click();
    await expect(badge).toHaveText('Press keys…');
    await app.page.keyboard.press('Control+Alt+K');

    await expect(badge).toHaveText(display('ctrl+alt+k', before.platform));
    const after = await getSettings(app);
    expect(after.shortcuts.find(s => s.id === 'capture')).toMatchObject({ combo: 'ctrl+alt+k', active: true });

    await app.page.locator(gs.reset('capture')).click();
    const defaultCombo = before.shortcuts.find(s => s.id === 'capture')!.default_combo;
    await expect(badge).toHaveText(display(defaultCombo, before.platform));
    await expect.poll(async () => (await getSettings(app)).shortcuts.find(s => s.id === 'capture')!.combo).toBe(defaultCombo);
  });

  test('releases the shortcuts while recording, so the current ones can be pressed', async ({ app }) => {
    await app.page.evaluate(() => {
      const svc = (window as any).go.main.GlobalShortcutService;
      const original = svc.PauseForRecording;
      (window as any).__pauses = [];
      svc.PauseForRecording = (paused: boolean) => {
        (window as any).__pauses.push(paused);
        return original(paused);
      };
    });
    await app.openSettingsModal();
    const badge = app.page.locator(gs.badge('capture_edit'));

    await badge.click();
    await expect(badge).toHaveText('Press keys…');
    await app.page.keyboard.press('Escape');

    const settings = await getSettings(app);
    const sc = settings.shortcuts.find(s => s.id === 'capture_edit')!;
    await expect(badge).toHaveText(display(sc.default_combo, settings.platform));
    expect(sc.combo).toBe(sc.default_combo);
    expect(await app.page.evaluate(() => (window as any).__pauses)).toEqual([true, false]);
    // Escape ended the recording, not the Settings dialog.
    await expect(app.page.locator(`${selectors.settings.modal}.opacity-100`)).toBeVisible();
  });

  test('refuses a combination without Ctrl, Alt or the system key', async ({ app }) => {
    const before = await getSettings(app);
    await app.openSettingsModal();
    const badge = app.page.locator(gs.badge('capture'));

    await badge.click();
    await app.page.keyboard.press('Shift+K');

    await expect(app.page.locator(gs.error('capture'))).toContainText('Could not use');
    const sc = (await getSettings(app)).shortcuts.find(s => s.id === 'capture')!;
    expect(sc).toMatchObject({ combo: before.shortcuts[0].combo, active: true });
    await expect(badge).toHaveText(display(sc.combo, before.platform));
  });

  test('refuses the other action\'s combination', async ({ app }) => {
    const settings = await getSettings(app);
    const editCombo = settings.shortcuts.find(s => s.id === 'capture_edit')!.combo;
    const refused = await app.page.evaluate(async (combo) => {
      try {
        await (window as any).go.main.GlobalShortcutService.SetGlobalShortcut('capture', combo);
        return '';
      } catch (e: any) {
        return String(e?.message || e);
      }
    }, editCombo);
    expect(refused).toContain('already used for');
  });

  test('removes a shortcut', async ({ app }) => {
    await app.openSettingsModal();

    await app.page.locator(gs.clear('capture')).click();

    await expect(app.page.locator(gs.badge('capture'))).toHaveText('None');
    await expect(app.page.locator(gs.clear('capture'))).toHaveCount(0);
    expect((await getSettings(app)).shortcuts.find(s => s.id === 'capture')).toMatchObject({ combo: '', active: false });
  });
});

test.describe('Saving the clipboard from a global shortcut', () => {
  const handle = (app: any, batch: Record<string, unknown>) =>
    app.page.evaluate((b: any) => (window as any).__testHelpers.handleOpenRequests(b), batch);

  async function stubClipboard(app: any, clip: { text?: string; image?: string }) {
    await app.page.evaluate((c: any) => {
      const api = (window as any).go.main.App;
      api.GetClipboardImage = async () => {
        if (!c.image) throw new Error('no image in clipboard');
        return { data: c.image, content_type: 'image/png' };
      };
      api.GetClipboardText = async () => c.text || '';
      (window as any).__captureReports = [];
      (window as any).go.main.GlobalShortcutService.ReportBackgroundCapture = async (ok: boolean, detail: string) => {
        (window as any).__captureReports.push({ ok, detail });
      };
    }, clip);
  }

  const reports = (app: any) => app.page.evaluate(() => (window as any).__captureReports);

  test('saves the clipboard text and reports it for a notification', async ({ app }) => {
    await stubClipboard(app, { text: 'meeting notes\nsecond line' });

    await handle(app, { paste_clipboard: true });

    await expect.poll(() => app.getClipCountFromDB()).toBe(1);
    await expect.poll(() => reports(app)).toEqual([{ ok: true, detail: 'Saved "meeting notes".' }]);
    // Saving alone does not open anything.
    await expect(app.page.locator(`${selectors.editor.modal}.active`)).toHaveCount(0);
  });

  test('reports an empty clipboard as a failure', async ({ app }) => {
    await stubClipboard(app, {});

    await handle(app, { paste_clipboard: true });

    await expect.poll(() => reports(app)).toEqual([
      { ok: false, detail: 'The clipboard is empty or holds nothing mahpastes can save.' },
    ]);
    expect(await app.getClipCountFromDB()).toBe(0);
  });

  test('save and edit opens the saved text in the editor', async ({ app }) => {
    await stubClipboard(app, { text: 'edit me after saving' });

    await handle(app, { paste_clipboard: true, edit_clipboard: true });

    await app.page.waitForSelector(`${selectors.textEditor.modal}.active`);
    await app.expectTextEditorContent('edit me after saving');
    expect(await app.getClipCountFromDB()).toBe(1);
    // The window was brought forward by the request; nothing to notify.
    expect(await reports(app)).toEqual([]);
  });

  test('save and edit opens a saved image in the image editor', async ({ app }) => {
    const image = generateTestImage(40, 30, 'red').toString('base64');
    await stubClipboard(app, { image });

    await handle(app, { paste_clipboard: true, edit_clipboard: true });

    await app.page.waitForSelector(`${selectors.editor.modal}.active`);
    await expect(app.page.locator('#image-editor-view')).toBeVisible();
    await expect(app.page.locator('#text-editor-view')).toBeHidden();
    expect(await app.getClipCountFromDB()).toBe(1);
  });

  test('save and edit of an image already in the library opens that clip', async ({ app }) => {
    const image = generateTestImage(36, 36, 'blue').toString('base64');
    await stubClipboard(app, { image });
    await handle(app, { paste_clipboard: true });
    await expect.poll(() => app.getClipCountFromDB()).toBe(1);
    const existingId = await app.page.evaluate(async () => {
      const clips = await (window as any).go.main.App.GetClips(false, [], [], '', '');
      return clips[0].id;
    });

    await handle(app, { paste_clipboard: true, edit_clipboard: true });

    await app.page.waitForSelector(`${selectors.editor.modal}.active`);
    expect(await app.page.evaluate('editorClipId')).toBe(existingId);
    expect(await app.getClipCountFromDB()).toBe(1);
  });

  test('a capture in the background brings the window up when it has to ask', async ({ app }) => {
    // A copied path that names a real file asks whether to keep the text or
    // import the file; with the window behind another app nobody would see it.
    const filePath = await createTempFile('a file behind a copied path', 'txt');
    await stubClipboard(app, { text: filePath });
    await app.page.evaluate(() => {
      (window as any).__shown = 0;
      (window as any).go.main.App.ShowWindow = async () => { (window as any).__shown++; };
      Object.defineProperty(document, 'hasFocus', { value: () => false, configurable: true });
    });
    try {
      const capture = handle(app, { paste_clipboard: true });
      await expect(app.page.locator('#path-paste-dialog')).toHaveClass(/opacity-100/);
      expect(await app.page.evaluate(() => (window as any).__shown)).toBe(1);

      await app.page.locator('#path-paste-text-btn').click();
      await capture;
      await expect.poll(() => reports(app)).toHaveLength(1);
      expect((await reports(app))[0].ok).toBe(true);
    } finally {
      await app.page.evaluate(() => { delete (document as any).hasFocus; });
    }
  });

  test('a capture with the window in front does not ask for it again', async ({ app }) => {
    const filePath = await createTempFile('another file behind a path', 'txt');
    await stubClipboard(app, { text: filePath });
    await app.page.evaluate(() => {
      (window as any).__shown = 0;
      (window as any).go.main.App.ShowWindow = async () => { (window as any).__shown++; };
      Object.defineProperty(document, 'hasFocus', { value: () => true, configurable: true });
    });
    try {
      const capture = handle(app, { paste_clipboard: true });
      await expect(app.page.locator('#path-paste-dialog')).toHaveClass(/opacity-100/);
      await app.page.locator('#path-paste-text-btn').click();
      await capture;
      expect(await app.page.evaluate(() => (window as any).__shown)).toBe(0);
    } finally {
      await app.page.evaluate(() => { delete (document as any).hasFocus; });
    }
  });
});
