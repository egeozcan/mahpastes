import { expect, request, test } from '@playwright/test';
import { execFile } from 'child_process';
import { join } from 'path';
import { promisify } from 'util';
import { authedRequestContext, spawnServer } from '../../fixtures/server-fixtures';

const execFileAsync = promisify(execFile);

/**
 * The web UI's search options reach the backend through these query params, so
 * server mode gets the same two widenings the desktop app does. `search_content`
 * is what switches the endpoint from the older preview-only post-filter to the
 * database-side search — its presence, not its value.
 */
test('search_content decides whether clip bodies are searched', async () => {
  const server = await spawnServer();
  try {
    const ctx = await authedRequestContext(request, server);
    try {
      const upload = await ctx.post('/api/v1/clips?filename=minutes.txt', {
        multipart: {
          file: {
            name: 'minutes.txt',
            mimeType: 'text/plain',
            buffer: Buffer.from('agenda item: pelican migration'),
          },
        },
      });
      expect(upload.status()).toBe(201);
      const clip = await upload.json();

      const shallow = await ctx.get('/api/v1/clips?search=pelican&search_content=false');
      expect(shallow.status()).toBe(200);
      expect((await shallow.json()).clips.some((c: any) => c.id === clip.id)).toBe(false);

      const deep = await ctx.get('/api/v1/clips?search=pelican&search_content=true');
      expect(deep.status()).toBe(200);
      expect((await deep.json()).clips.some((c: any) => c.id === clip.id)).toBe(true);

      // The filename remains searchable either way.
      const byName = await ctx.get('/api/v1/clips?search=minutes&search_content=false');
      expect((await byName.json()).clips.some((c: any) => c.id === clip.id)).toBe(true);
    } finally {
      await ctx.dispose();
    }
  } finally {
    await server.stop();
  }
});

/**
 * Content search runs on an index that catches up in the background, and what it
 * finds must not depend on whether it has. The first round searches clips that
 * are still waiting. Compacting wakes the indexer, and once its queue is empty
 * the same questions go to the index.
 */
test('content search follows uploads, edits and deletes before and after indexing', async () => {
  const server = await spawnServer();
  try {
    const ctx = await authedRequestContext(request, server);
    try {
      const upload = async (name: string, body: string): Promise<number> => {
        const res = await ctx.post('/api/v1/clips', {
          multipart: { file: { name, mimeType: 'text/plain', buffer: Buffer.from(body) } },
        });
        expect(res.status()).toBe(201);
        return (await res.json()).id;
      };
      const find = async (query: string): Promise<number[]> => {
        const res = await ctx.get(
          `/api/v1/clips?search=${encodeURIComponent(query)}&search_content=true`,
        );
        expect(res.status()).toBe(200);
        return (await res.json()).clips.map((c: any) => c.id).sort((a: number, b: number) => a - b);
      };

      const first = await upload('a.txt', 'Quarterly PELICAN report, 100%_done');
      const second = await upload('b.txt', 'the pelican flew; caf\u00e9 \u6f22\u5b57\u691c\u7d22');
      const edit = async (id: number, body: string) => {
        const res = await ctx.put(`/api/v1/clips/${id}/data`, {
          data: { content_type: 'text/plain', data: Buffer.from(body).toString('base64') },
        });
        expect(res.ok()).toBe(true);
      };
      const indexed = async () => {
        expect((await ctx.post('/api/v1/maintenance/vacuum')).ok()).toBe(true);
        const db = join(server.dataDir, 'clips.db');
        await expect
          .poll(async () => (await execFileAsync('sqlite3', [db, 'SELECT COUNT(*) FROM clip_search_pending'])).stdout.trim())
          .toBe('0');
      };

      const check = async () => {
        expect(await find('pelican')).toEqual([first, second]);
        expect(await find('elica')).toEqual([first, second]);
        expect(await find('100%_done')).toEqual([first]);
        expect(await find('100%Xdone')).toEqual([]);
        expect(await find('\u6f22\u5b57\u691c')).toEqual([second]);
        expect(await find('pelican report')).toEqual([first]);
        expect(await find('report pelican')).toEqual([]);
        expect(await find('pe')).toEqual([first, second]);
      };
      await check();
      await indexed();
      await check();

      await edit(first, 'a heron instead');
      expect((await ctx.delete(`/api/v1/clips/${second}`)).ok()).toBe(true);
      const checkChanged = async () => {
        expect(await find('pelican')).toEqual([]);
        expect(await find('heron')).toEqual([first]);
      };
      await checkChanged();
      await indexed();
      await checkChanged();
    } finally {
      await ctx.dispose();
    }
  } finally {
    await server.stop();
  }
});
