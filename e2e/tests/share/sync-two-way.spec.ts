/**
 * sync-two-way.spec.ts
 *
 * End-to-end tests for P2P Two-Way Tag Sync through the unified Share UI:
 *   1. Creating a two-way sync via #add-sync-btn -> mp-sync:v1: invite string
 *   2. Joining via #add-follow-btn (auto-detecting mp-sync:v1:) with historical
 *      clips + subtag hierarchy mapped under peer B's chosen local root tag
 *   3. Bidirectional CRUD (create on B -> appears on A, delete on A -> removed on B)
 *   4. Offline conflict resolution (pause B -> divergent edits -> resume -> winner + conflict copy)
 *   5. Stop sync preserves local clips
 */

import { test, expect } from '../../fixtures/test-fixtures.js';
import { createTempFile } from '../../helpers/test-data.js';

test.describe('Two-Way P2P Tag Sync', () => {
  test.setTimeout(240000);

  test('initial sync, two-way CRUD, offline conflict copy, and stop preserving clips', async ({ app }, testInfo) => {
    // 1. Seed Peer A with root tag, subtag, and an existing text clip BEFORE starting sync.
    await app.createTag('sync-work');
    await app.createTag('sync-work/notes');
    const existingFile = await createTempFile(Buffer.from('hello from A'), 'txt');
    const existingName = existingFile.split('/').pop()!;
    await app.uploadFile(existingFile);
    await app.addTagToClip(existingName, 'sync-work/notes');

    // Start two-way sync via unified Create modal.
    const { inviteString, syncID: syncIDA } = await app.startSync('sync-work');
    expect(inviteString).toMatch(/^mp-sync:v1:/);
    expect(syncIDA).toBeGreaterThan(0);

    // 2. Spawn Peer B and join via unified Follow/Join modal.
    const secondary = await app.spawnSecondary(testInfo.parallelIndex);
    try {
      await secondary.app.joinSync(inviteString, 'remote/work');

      // Peer B receives the pre-existing clip under its mapped local subtag remote/work/notes.
      await expect.poll(
        async () => {
          const clips: any[] = await secondary.app.page.evaluate(() =>
            (window as any).go.main.App.GetClips(false, [], [], 'date', 'desc'),
          );
          return clips.find((c) => c.filename === existingName) || null;
        },
        { timeout: 90000, intervals: [1000, 2000, 3000] },
      ).not.toBeNull();

      const tagsOnB: string[] = await secondary.app.page.evaluate(async (fn) => {
        const clips: any[] = await (window as any).go.main.App.GetClips(false, [], [], 'date', 'desc');
        const c = clips.find((x) => x.filename === fn);
        if (!c) return [];
        const tags: any[] = await (window as any).go.main.App.GetClipTags(c.id);
        return tags.map((t) => t.name);
      }, existingName);
      expect(tagsOnB).toEqual(['remote/work/notes']);

      // 3. Two-way create: Peer B uploads a clip in remote/work -> appears on Peer A.
      const fromBFile = await createTempFile(Buffer.from('created on B'), 'txt');
      const fromBName = fromBFile.split('/').pop()!;
      await secondary.app.uploadFile(fromBFile);
      await secondary.app.addTagToClip(fromBName, 'remote/work');

      await expect.poll(
        async () => {
          const clips: any[] = await app.page.evaluate(() =>
            (window as any).go.main.App.GetClips(false, [], [], 'date', 'desc'),
          );
          return clips.some((c) => c.filename === fromBName);
        },
        { timeout: 30000, intervals: [500, 1000, 2000] },
      ).toBe(true);

      // 4. Offline conflict copy: pause sync on B, edit existing clip on both A and B, resume B.
      const statusB = await secondary.app.getShareStatus();
      const syncIDB = statusB.syncs[0].id;
      await secondary.app.page.evaluate((id) => (window as any).go.main.ShareService.PauseSync(id), syncIDB);

      await app.page.evaluate(async (fn) => {
        const clips: any[] = await (window as any).go.main.App.GetClips(false, [], [], 'date', 'desc');
        const c = clips.find((x) => x.filename === fn);
        await (window as any).go.main.App.UpdateClipData(c.id, 'text/plain', btoa('edit from A'), fn);
      }, existingName);
      await secondary.app.page.evaluate(async (fn) => {
        const clips: any[] = await (window as any).go.main.App.GetClips(false, [], [], 'date', 'desc');
        const c = clips.find((x) => x.filename === fn);
        await (window as any).go.main.App.UpdateClipData(c.id, 'text/plain', btoa('edit from B'), fn);
      }, existingName);

      await secondary.app.page.evaluate((id) => (window as any).go.main.ShareService.ResumeSync(id), syncIDB);

      // Both peers converge to a conflict copy.
      await expect.poll(
        async () => {
          const clipsA: any[] = await app.page.evaluate(() =>
            (window as any).go.main.App.GetClips(false, [], [], 'date', 'desc'),
          );
          const clipsB: any[] = await secondary.app.page.evaluate(() =>
            (window as any).go.main.App.GetClips(false, [], [], 'date', 'desc'),
          );
          const hasConflictA = clipsA.some((c) => String(c.filename).includes('(conflict '));
          const hasConflictB = clipsB.some((c) => String(c.filename).includes('(conflict '));
          return hasConflictA && hasConflictB;
        },
        { timeout: 30000, intervals: [500, 1000, 2000] },
      ).toBe(true);

      // 5. Two-way delete: A deletes fromBName -> removed on B.
      await app.page.evaluate(async (fn) => {
        const clips: any[] = await (window as any).go.main.App.GetClips(false, [], [], 'date', 'desc');
        const c = clips.find((x) => x.filename === fn);
        if (c) await (window as any).go.main.App.DeleteClip(c.id);
      }, fromBName);
      await expect.poll(
        async () => {
          const clips: any[] = await secondary.app.page.evaluate(() =>
            (window as any).go.main.App.GetClips(false, [], [], 'date', 'desc'),
          );
          return clips.some((c) => c.filename === fromBName);
        },
        { timeout: 30000, intervals: [500, 1000, 2000] },
      ).toBe(false);

      // 6. Stop sync on B preserves local clips.
      await secondary.app.stopSync(syncIDB);
      const remainingOnB: any[] = await secondary.app.page.evaluate(() =>
        (window as any).go.main.App.GetClips(false, [], [], 'date', 'desc'),
      );
      expect(remainingOnB.some((c) => c.filename === existingName)).toBe(true);
    } finally {
      await secondary.cleanup();
      await app.stopSync(syncIDA);
    }
  });
});
