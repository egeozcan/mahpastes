(function () {
    if (window.mahpastesMode !== 'server') return;

    const api = '/api/v1';
    const jsonHeaders = { 'Content-Type': 'application/json' };

    async function fetchJSON(url, opts = {}) {
        const res = await fetch(url, { ...opts, credentials: 'same-origin' });
        if (res.status === 401) {
            window.location = '/login.html';
            throw new Error('Unauthorized');
        }
        if (!res.ok) {
            let message = `${res.status} ${res.statusText}`;
            try {
                const body = await res.json();
                if (body.error) message = body.error;
            } catch {}
            const err = new Error(message);
            err.status = res.status;
            throw err;
        }
        if (res.status === 204) return opts.withStatus ? { status: 204, body: null } : null;
        const text = await res.text();
        const body = text ? JSON.parse(text) : null;
        return opts.withStatus ? { status: res.status, body } : body;
    }

    const postJSON = (url, body) => fetchJSON(url, { method: 'POST', headers: jsonHeaders, body: JSON.stringify(body || {}) });
    const putJSON = (url, body) => fetchJSON(url, { method: 'PUT', headers: jsonHeaders, body: JSON.stringify(body || {}) });
    const patchJSON = (url, body) => fetchJSON(url, { method: 'PATCH', headers: jsonHeaders, body: JSON.stringify(body || {}) });
    const del = (url) => fetchJSON(url, { method: 'DELETE' });

    function clipQuery(archived, tagIds, hiddenIds, sort, dir) {
        const q = new URLSearchParams();
        q.set('archived', String(!!archived));
        for (const id of tagIds || []) q.append('tag', String(id));
        for (const id of hiddenIds || []) q.append('hidden', String(id));
        if (sort) q.set('sort', sort);
        if (dir) q.set('dir', dir);
        return q.toString();
    }

    function base64ToBlob(base64, contentType) {
        const binary = atob(base64);
        const bytes = new Uint8Array(binary.length);
        for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
        return new Blob([bytes], { type: contentType || 'application/octet-stream' });
    }

    async function downloadBlob(url, filename, opts = {}) {
        const res = await fetch(url, { ...opts, credentials: 'same-origin' });
        if (res.status === 401) {
            window.location = '/login.html';
            throw new Error('Unauthorized');
        }
        if (!res.ok) {
            let message = `${res.status} ${res.statusText}`;
            try {
                const body = await res.json();
                if (body.error) message = body.error;
            } catch {}
            throw new Error(message);
        }
        const blob = await res.blob();
        const objectURL = URL.createObjectURL(blob);
        const link = document.createElement('a');
        link.href = objectURL;
        link.download = filename;
        document.body.appendChild(link);
        link.click();
        link.remove();
        setTimeout(() => URL.revokeObjectURL(objectURL), 1000);
        // Mirror the desktop bindings, which resolve to the saved path ("" on
        // cancel): a browser download has no cancel signal, so report the name.
        return filename;
    }

    // `minutes` is the bottom bar's upload expiry. The upload route takes none,
    // so it is set by a second request, and only on a clip this upload created
    // (201): identical content answers 200 with the clip already stored, and
    // putting an expiry on that would delete something the user meant to keep
    // (the mp CLI follows the same rule).
    async function uploadOne(fileData, autoTagID, minutes) {
        const fd = new FormData();
        fd.append('file', base64ToBlob(fileData.data, fileData.content_type), fileData.name || 'clip');
        const params = new URLSearchParams();
        if (fileData.name) params.set('filename', fileData.name);
        const { status, body: clip } = await fetchJSON(`${api}/clips?${params.toString()}`, { method: 'POST', body: fd, withStatus: true });
        if (autoTagID && clip && clip.id) {
            await putJSON(`${api}/clips/${clip.id}/tags/${autoTagID}`, {});
        }
        if (minutes > 0 && status === 201 && clip && clip.id) {
            try {
                await putJSON(`${api}/clips/${clip.id}/expiration`, { minutes });
            } catch (err) {
                // The clip is stored, and permanent: say exactly that, or the
                // user retries, gets the duplicate back and believes it expires.
                throw new Error(`"${fileData.name || 'clip'}" was uploaded, but its expiry could not be set (${err.message}). It will not delete itself.`);
            }
        }
        return clip;
    }

    // Mirrors the desktop binding's gallery-load supersession: a first page
    // starts a new load and aborts the previous load's requests, so the
    // server's request context cancels a content search still scanning for
    // an older keystroke. Later pages join the current load.
    let galleryLoadAbort = null;
    function galleryLoadSignal(supersede) {
        if (supersede || !galleryLoadAbort) {
            if (galleryLoadAbort) galleryLoadAbort.abort();
            galleryLoadAbort = new AbortController();
        }
        return galleryLoadAbort.signal;
    }

    window.go = { main: {} };
    window.go.main.App = {
        GetClips: async (archived, tagIds, hiddenIds, sort, dir) => (await fetchJSON(`${api}/clips?${clipQuery(archived, tagIds, hiddenIds, sort, dir)}`)).clips || [],
        GetFolderClips: async (archived, tagID, sort, dir) => {
            const q = `${clipQuery(archived, [], [], sort, dir)}&folder_tag=${encodeURIComponent(tagID)}`;
            return (await fetchJSON(`${api}/clips?${q}`)).clips || [];
        },
        GetUntaggedClips: async (archived, hiddenIds, sort, dir) => {
            const q = `${clipQuery(archived, [], hiddenIds, sort, dir)}&untagged=true`;
            return (await fetchJSON(`${api}/clips?${q}`)).clips || [];
        },
        GetClipsDirect: async (archived, tagIds, hiddenIds, sort, dir) => (await fetchJSON(`${api}/clips?${clipQuery(archived, tagIds, hiddenIds, sort, dir)}`)).clips || [],
        SearchClips: async (archived, tagIds, hiddenIds, query, searchContent, sort, dir) => {
            // An empty hiddenIds list is how the caller asks for hidden clips to
            // be included — same contract as the desktop binding.
            const q = `${clipQuery(archived, tagIds, hiddenIds, sort, dir)}`
                + `&search=${encodeURIComponent(query || '')}`
                + `&search_content=${searchContent ? 'true' : 'false'}`;
            return (await fetchJSON(`${api}/clips?${q}`)).clips || [];
        },
        // One page of a gallery listing plus its total — same request shape as
        // the desktop binding. `dir` is always sent so the server takes the
        // App-backed path, which pages in SQL.
        ListClipsPage: async (req) => {
            const r = req || {};
            const q = new URLSearchParams(clipQuery(r.archived, r.mode === 'folder' || r.mode === 'untagged' ? [] : r.tag_ids,
                r.mode === 'folder' ? [] : r.hidden_tag_ids, r.sort_field || 'created_at', r.sort_dir || 'desc'));
            if (r.mode === 'folder') q.set('folder_tag', String(r.folder_tag_id));
            if (r.mode === 'untagged') q.set('untagged', 'true');
            if (r.mode === 'search') {
                q.set('search', r.query || '');
                q.set('search_content', r.search_content ? 'true' : 'false');
            }
            q.set('offset', String(r.offset || 0));
            q.set('limit', String(r.limit || 50));
            const signal = galleryLoadSignal(!(r.offset > 0));
            const body = await fetchJSON(`${api}/clips?${q.toString()}`, { signal });
            const clips = body.clips || [];
            const offset = body.offset || 0;
            const total = typeof body.total === 'number' ? body.total : clips.length;
            return { clips, total, offset, has_more: offset + clips.length < total };
        },
        GetClipData: async (id) => {
            // preview=1: the server refuses (413) a clip over the inline
            // ceiling before sending it, measured on the revision it would serve.
            const res = await fetch(`${api}/clips/${id}/data?preview=1`, { credentials: 'same-origin' });
            if (res.status === 401) window.location = '/login.html';
            if (res.status === 413) {
                const body = await res.json().catch(() => null);
                throw new Error(body?.error || 'clip is too large to preview in the browser — download it instead');
            }
            if (!res.ok) throw new Error(res.statusText);
            const blob = await res.blob();
            // The desktop API returns base64; we mimic that shape. base64 inflates
            // ~33% and the data-URL conversion materializes the whole clip as a
            // string, so an oversized clip can freeze/OOM the tab. Cap it and tell
            // the caller to download instead of previewing inline.
            const MAX_INLINE = 64 * 1024 * 1024; // 64 MB
            if (blob.size > MAX_INLINE) {
                throw new Error(`clip is too large to preview in the browser (${Math.round(blob.size / 1048576)} MB) — download it instead`);
            }
            const data = await new Promise((resolve, reject) => {
                const reader = new FileReader();
                reader.onload = () => resolve(String(reader.result).split(',')[1] || '');
                reader.onerror = () => reject(reader.error || new Error('failed to read clip data'));
                reader.readAsDataURL(blob);
            });
            // No valid_utf8 here on purpose: this path never looks at the bytes,
            // and inventing a value would be a lie in one direction or the other.
            // Text callers use GetClipText below, which computes it server-side.
            return { id, content_type: blob.type || 'application/octet-stream', data, filename: '', data_encoding: 'base64' };
        },
        // Single-query text retrieval for the editor. This is NOT GetClipData with
        // a filename bolted on:
        //
        //   - Atomicity. Composing metadata from GET /clips/{id} with bytes from
        //     the data route lets a concurrent update pair one clip's metadata
        //     with another revision's bytes — config.json metadata over PNG bytes.
        //     The /text endpoint reads all three columns in one row scan, which is
        //     what desktop GetClipData already does.
        //   - Correctness. GetClipData above returns raw base64 in `data` and a
        //     hardcoded empty filename, so server-mode text editing showed base64
        //     and could never detect Markdown. This is the fix for that bug.
        GetClipText: async (id) => {
            const res = await fetch(`${api}/clips/${id}/text`, { credentials: 'same-origin' });
            if (res.status === 401) {
                window.location = '/login.html';
                throw new Error('Unauthorized');
            }
            if (!res.ok) {
                let message = `${res.status} ${res.statusText}`;
                try {
                    const body = await res.json();
                    if (body.error) message = body.error;
                } catch {}
                throw new Error(message);
            }
            return await res.json();
        },
        // Every file is attempted; the ones that failed are reported in the
        // desktop binding's words ("N of M files could not be stored: …"), so
        // the caller knows the rest went in.
        UploadFiles: async (files, minutes, autoTagID) => {
            const list = files || [];
            const results = await Promise.allSettled(list.map((f) => uploadOne(f, autoTagID, minutes)));
            const failed = [];
            results.forEach((r, i) => {
                if (r.status === 'rejected') failed.push(`${list[i].name || 'unnamed clip'} (${(r.reason && r.reason.message) || r.reason})`);
            });
            if (failed.length > 0) {
                const shown = failed.slice(0, 3);
                if (failed.length > 3) shown.push(`and ${failed.length - 3} more`);
                throw new Error(`${failed.length} of ${list.length} files could not be stored: ${shown.join(', ')}`);
            }
            // The stored clips' ids, like the desktop binding.
            return results.map((r) => r.value && r.value.id).filter((id) => id > 0);
        },
        UploadFileAndGetID: async (file) => {
            const clip = await uploadOne(file, 0);
            return clip.id;
        },
        UpdateClipData: (id, contentType, data, filename) => putJSON(`${api}/clips/${id}/data`, { content_type: contentType, data, filename }),
        DeleteClip: (id) => del(`${api}/clips/${id}`),
        RenameClip: (id, filename) => patchJSON(`${api}/clips/${id}`, { filename }),
        ToggleArchive: async (id) => putJSON(`${api}/clips/${id}/archive`, {}),
        BulkDelete: (ids) => postJSON(`${api}/clips/bulk/delete`, { ids }),
        BulkArchive: (ids) => postJSON(`${api}/clips/bulk/archive`, { ids }),
        BulkUnarchive: (ids) => postJSON(`${api}/clips/bulk/unarchive`, { ids }),
        BulkSetExpiration: (ids, minutes) => postJSON(`${api}/clips/bulk/expire`, { ids, minutes }),
        BulkCancelExpiration: (ids) => postJSON(`${api}/clips/bulk/cancel-expire`, { ids }),
        BulkAddTag: (ids, tagID) => postJSON(`${api}/clips/bulk/tag`, { ids, tag_id: tagID }),
        BulkRemoveTag: (ids, tagID) => postJSON(`${api}/clips/bulk/untag`, { ids, tag_id: tagID }),
        BulkDownloadToFile: (ids) => downloadBlob(`${api}/clips/bulk/download`, 'clips.zip', { method: 'POST', headers: jsonHeaders, body: JSON.stringify({ ids }) }),
        SetExpiration: (id, minutes) => putJSON(`${api}/clips/${id}/expiration`, { minutes }),
        CancelExpiration: (id) => del(`${api}/clips/${id}/expiration`),
        GetTags: () => fetchJSON(`${api}/tags`),
        CreateTag: (name) => postJSON(`${api}/tags`, { name }),
        UpdateTag: (id, name, color) => putJSON(`${api}/tags/${id}`, { name, color }),
        DeleteTag: (id) => del(`${api}/tags/${id}`),
        MergeTag: (sourceID, destID) => postJSON(`${api}/tags/${sourceID}/merge`, { dest_id: destID }),
        PreviewMergeTag: (sourceID, destID) => postJSON(`${api}/tags/${sourceID}/merge-preview`, { dest_id: destID }),
        AddTagToClip: (clipID, tagID) => putJSON(`${api}/clips/${clipID}/tags/${tagID}`, {}),
        RemoveTagFromClip: (clipID, tagID) => del(`${api}/clips/${clipID}/tags/${tagID}`),
        // The clip's tags, as the desktop binding returns them (the gallery
        // re-renders a card's pills from this after a tag change on it).
        GetClipTags: async (clipID) => ((await fetchJSON(`${api}/clips/${clipID}`)) || {}).tags || [],
        // One clip as the gallery shows it, expires_at included (null when the
        // clip has none), as in the server listing.
        GetClipPreview: (clipID) => fetchJSON(`${api}/clips/${clipID}`),
        GetChildTags: (id) => fetchJSON(`${api}/tags/${id}/children`),
        // Tags with no existing ancestor, matching the desktop binding.
        GetTopLevelTags: async () => {
            const tags = (await fetchJSON(`${api}/tags`)) || [];
            const names = new Set(tags.map((t) => t.name));
            return tags.filter((t) => {
                for (let i = t.name.lastIndexOf('/'); i > 0; i = t.name.lastIndexOf('/', i - 1)) {
                    if (names.has(t.name.substring(0, i))) return false;
                }
                return true;
            });
        },
        GetDescendantClipCount: async (tagId, archived) => {
            const counts = await window.go.main.App.GetDescendantClipCounts([tagId], archived);
            return Number(counts[tagId]) || 0;
        },
        GetDescendantClipCounts: async (tagIds, archived) => {
            const params = new URLSearchParams();
            params.set('archived', archived ? 'true' : 'false');
            (tagIds || []).forEach((id) => params.append('tag', String(id)));
            return (await fetchJSON(`${api}/tags/clip-counts?${params.toString()}`)) || {};
        },
        GetHiddenClipInfo: async (archived, tagIds, hiddenIds) => {
            const params = new URLSearchParams();
            params.set('archived', archived ? 'true' : 'false');
            (tagIds || []).forEach((id) => params.append('tag', String(id)));
            (hiddenIds || []).forEach((id) => params.append('hidden', String(id)));
            return await fetchJSON(`${api}/clips/hidden-info?${params.toString()}`);
        },
        // Library change counter (refocus reload check). Refused (403) for
        // tag-scoped keys; the caller treats any failure as "reload".
        GetLibraryVersion: async () => (await fetchJSON(`${api}/library/version`)).version,
        GetPluginLibraryWrites: async () => (await fetchJSON(`${api}/library/plugin-writes`)).count,
        GetHiddenTags: async () => (await fetchJSON(`${api}/tags/hidden`)).ids || [],
        SetHiddenTags: (ids) => putJSON(`${api}/tags/hidden`, { ids }),
        GetClipMetadata: (id) => fetchJSON(`${api}/clips/${id}/metadata`),
        SetClipMetadataBulk: (id, metadata) => putJSON(`${api}/clips/${id}/metadata`, metadata),
        GetSetting: async (key) => (await fetchJSON(`${api}/settings/${encodeURIComponent(key)}`)).value || '',
        SetSetting: (key, value) => putJSON(`${api}/settings/${encodeURIComponent(key)}`, { value }),
        GetDuplicateGroups: async () => (await fetchJSON(`${api}/dedup`)).groups || [],
        DeduplicateAll: () => postJSON(`${api}/dedup/all`, {}),
        MergeDuplicates: (clipID) => postJSON(`${api}/dedup/${clipID}/merge`, {}),
        GetRemovableEmptyTags: () => fetchJSON(`${api}/maintenance/empty-tags`),
        RemoveEmptyTags: () => postJSON(`${api}/maintenance/empty-tags`, {}),
        GetDatabaseSize: async () => (await fetchJSON(`${api}/maintenance/database`)).size || 0,
        CompactDatabase: () => postJSON(`${api}/maintenance/database`, {}),
        GetStaleFiles: () => fetchJSON(`${api}/maintenance/stale-files`),
        CleanStaleFiles: () => postJSON(`${api}/maintenance/stale-files/clean`, {}),
        GetOrphanDBRows: () => fetchJSON(`${api}/maintenance/orphan-rows`),
        CleanOrphanDBRows: () => postJSON(`${api}/maintenance/orphan-rows/clean`, {}),
        FindClipsByFilenameAndTag: (filenames, tagID) => postJSON(`${api}/clips/find`, { filenames, tag_id: tagID }),
        GetImageDiff: (a, b, threshold) => postJSON(`${api}/clips/diff`, { clip_id_a: a, clip_id_b: b, threshold }),
        GetWatchedFolders: async () => (await fetchJSON(`${api}/watch`)).folders || [],
        GetWatchStatus: () => fetchJSON(`${api}/watch/status`),
        GetGlobalWatchPaused: async () => (await fetchJSON(`${api}/watch/status`)).global_paused || false,
        SetGlobalWatchPaused: (paused) => paused ? putJSON(`${api}/watch/global-pause`, {}) : del(`${api}/watch/global-pause`),
        AddWatchedFolder: (config) => postJSON(`${api}/watch`, config),
        RemoveWatchedFolder: (id) => del(`${api}/watch/${id}`),
        UpdateWatchedFolder: (id, config) => putJSON(`${api}/watch/${id}`, config),
        SetFolderPaused: (id, paused) => paused ? putJSON(`${api}/watch/${id}/pause`, {}) : del(`${api}/watch/${id}/pause`),
        ProcessExistingFilesInFolder: (id) => postJSON(`${api}/watch/${id}/process`, {}),
        RefreshWatches: () => postJSON(`${api}/watch/refresh`, {}),
        CreateTempFile: async (id) => `${window.location.origin}${api}/clips/${id}/data`,
        DeleteAllTempFiles: () => del(`${api}/temp`),
        SelectFolder: async () => { throw new Error('folder picker is desktop-only in server mode'); },
        IsDirectory: async () => false,
        // Folder import walks the machine's own filesystem, so it has no
        // meaning for a remote browser. The drawer entry is hidden via
        // .desktop-only; these stubs are the second layer for anything that
        // reaches the bindings another way.
        BeginImportSession: async () => { throw new Error('folder import is desktop-only in server mode'); },
        StartImportSession: async () => { throw new Error('folder import is desktop-only in server mode'); },
        ImportInspect: async () => { throw new Error('folder import is desktop-only in server mode'); },
        ImportApply: async () => { throw new Error('folder import is desktop-only in server mode'); },
        EndImportSession: async () => {},
        // Pasted paths name files on the viewer's machine, which the server
        // cannot see — an empty result keeps every paste a text clip.
        ProbeFilePaths: async () => [],
        // Files and links handed over by the OS only reach a desktop window.
        TakeOpenRequests: async () => ({ files: [], skipped: [], links: [], unsupported_links: [], paste_clipboard: false }),
        SaveClipToFile: async (id) => {
            const clip = await fetchJSON(`${api}/clips/${id}`);
            return await downloadBlob(`${api}/clips/${id}/data`, clip.filename || `clip_${id}`);
        },
        RevealInFileManager: async () => { throw new Error('reveal is desktop-only in server mode'); },
        CopyToClipboard: async (text) => {
            // navigator.clipboard is missing outside secure contexts (plain
            // http on the LAN); report that instead of pretending to copy.
            if (!navigator.clipboard) throw new Error('clipboard is unavailable in this browser context');
            return navigator.clipboard.writeText(text);
        },
        OpenLogFolder: async () => { throw new Error('the log folder is on the server in server mode'); },
        ChooseApplication: async () => { throw new Error('application picker is desktop-only in server mode'); },
        OpenClipWithDefaultApp: async (id) => window.open(`${api}/clips/${id}/data`, '_blank', 'noopener'),
        SupportsNativeOpenWith: async () => false,
        ListOpenWithApps: async () => { throw new Error('open-with is desktop-only in server mode'); },
        OpenClipWithDialog: async () => { throw new Error('open-with is desktop-only in server mode'); },
        OpenClipWithApp: async () => { throw new Error('open-with is desktop-only in server mode'); },
        ShowCreateBackupDialog: () => downloadBlob(`${api}/backup`, 'mahpastes-backup.zip'),
        ShowRestoreBackupDialog: async () => null,
        BackupInspect: async () => null,
        ConfirmRestoreBackup: async () => null,
    };

    window.go.main.ServeService = {
        GetServeStatus: async () => (await fetchJSON(`${api}/serve`)).servers || [],
        StartServing: (tagID, port, bindAll, apiAccess) => postJSON(`${api}/serve`, { tag_id: tagID, port, bind_all: bindAll, api_access: apiAccess }),
        StopServing: (tagID) => del(`${api}/serve/${tagID}`),
        GetRandomPort: async () => (await fetchJSON(`${api}/serve/random-port`)).port,
    };
    window.go.main.ShareService = {
        // Tag-scoped keys get 403 from every share route (P2P sharing is
        // instance-global); show them nothing shared rather than an error on
        // every 2s folder-status poll.
        GetShareStatus: () => fetchJSON(`${api}/share`).catch((e) => {
            if (e && e.status === 403) return { shares: [], follows: [], syncs: [] };
            throw e;
        }),
        StartShare: (tagID) => postJSON(`${api}/share/publish`, { tag_id: tagID }),
        StopShare: (tagID) => del(`${api}/share/publish/${tagID}`),
        PauseShare: (tagID) => putJSON(`${api}/share/publish/${tagID}/pause`, {}),
        ResumeShare: (tagID) => del(`${api}/share/publish/${tagID}/pause`),
        Follow: (shareString, localTagName) => postJSON(`${api}/share/follow`, { share_string: shareString, local_tag_name: localTagName }),
        FollowWithoutDial: (shareString, localTagName) => postJSON(`${api}/share/follow-direct`, { share_string: shareString, local_tag_name: localTagName }),
        TestFollowConnection: (shareString) => postJSON(`${api}/share/test-follow`, { share_string: shareString }),
        Unfollow: (id) => del(`${api}/share/follow/${id}`),
        ReconnectFollow: (id) => postJSON(`${api}/share/follow/${id}/reconnect`, {}),
        PauseFollow: (id) => putJSON(`${api}/share/follow/${id}/pause`, {}),
        ResumeFollow: (id) => del(`${api}/share/follow/${id}/pause`),
        UpdateFollowTag: (id, localTagName) => putJSON(`${api}/share/follow/${id}/tag`, { local_tag_name: localTagName }),
        GetShareLogs: (followID, publicationID) => fetchJSON(`${api}/share/logs?follow_id=${followID || 0}&publication_id=${publicationID || 0}`),
        StartSync: (tagID) => postJSON(`${api}/sync/start`, { tag_id: tagID }),
        JoinSync: (inviteString, localTagName) => postJSON(`${api}/sync/join`, { invite_string: inviteString, local_tag_name: localTagName }),
        JoinSyncWithoutDial: (inviteString, localTagName) => postJSON(`${api}/sync/join-direct`, { invite_string: inviteString, local_tag_name: localTagName }),
        TestSyncConnection: (inviteString) => postJSON(`${api}/sync/test-join`, { invite_string: inviteString }),
        StopSync: (id) => del(`${api}/sync/${id}`),
        PauseSync: (id) => putJSON(`${api}/sync/${id}/pause`, {}),
        ResumeSync: (id) => del(`${api}/sync/${id}/pause`),
        ReconnectSync: (id) => postJSON(`${api}/sync/${id}/reconnect`, {}),
        GetSyncLogs: (id) => fetchJSON(`${api}/sync/${id || 0}/logs`),
    };
    window.go.main.LinkService = {
        CreateShareLink: (clipID, name, expiresInSeconds, maxDownloads) => postJSON(`${api}/links`, {
            clip_id: clipID,
            name: name || '',
            expires_in_seconds: expiresInSeconds || 0,
            max_downloads: maxDownloads || 0,
        }),
        ListShareLinks: () => fetchJSON(`${api}/links`),
        RevokeShareLink: (id) => del(`${api}/links/${id}`),
    };
    window.go.main.PluginService = {
        GetPlugins: async () => (await fetchJSON(`${api}/plugins`)).plugins || [],
        GetPluginUIActions: () => fetchJSON(`${api}/plugins/actions`),
        ExecutePluginAction: (pluginID, actionID, clipIDs, options, context) => postJSON(`${api}/plugins/${pluginID}/actions/${actionID}`, { clip_ids: clipIDs, options, context }),
        ConfirmPluginInstall: (source) => postJSON(`${api}/plugins/confirm`, { source }),
        PreviewPluginFromURL: (source) => postJSON(`${api}/plugins/preview`, { source }),
        RemovePlugin: (id) => del(`${api}/plugins/${id}`),
        EnablePlugin: (id) => putJSON(`${api}/plugins/${id}/enable`, {}),
        PreviewInstalledPlugin: (id) => fetchJSON(`${api}/plugins/${id}/review`),
        DisablePlugin: (id) => putJSON(`${api}/plugins/${id}/disable`, {}),
        UpdatePlugin: (id) => postJSON(`${api}/plugins/${id}/update`, {}),
        // The route answers {updates: [...]}; the binding returns the list.
        CheckForUpdates: async () => ((await postJSON(`${api}/plugins/check-updates`, {})) || {}).updates || [],
        ConfirmPluginUpdate: async () => { throw new Error('plugin update confirmation is unavailable in server mode'); },
        GetPluginPermissions: (id) => fetchJSON(`${api}/plugins/${id}/permissions`),
        RevokePluginPermission: (id, type, path) => postJSON(`${api}/plugins/${id}/permissions/revoke`, { type, path }),
        IsPluginURLAllowed: async (id, url, method) => (await postJSON(`${api}/plugins/${id}/url-check`, { url, method })).allowed,
        GetAllPluginStorage: (id) => fetchJSON(`${api}/plugins/${id}/storage`),
        SetPluginStorage: (id, key, value) => putJSON(`${api}/plugins/${id}/storage/${encodeURIComponent(key)}`, { value }),
        SearchPluginOptions: async (id, source, query) => (await postJSON(`${api}/plugins/${id}/search`, { source, query })).choices || [],
        TryAcquireModalGuard: async () => true,
        ImportPlugin: () => new Promise((resolve, reject) => {
            // Headless equivalent of the desktop file dialog: let the browser pick a
            // local .lua file, upload it, and return the permission preview. The caller
            // then reviews it and calls ConfirmPluginInstall(preview.source).
            const input = document.createElement('input');
            input.type = 'file';
            input.accept = '.lua';
            input.style.display = 'none';
            let settled = false;
            const finish = (fn, arg) => { if (!settled) { settled = true; input.remove(); fn(arg); } };
            input.addEventListener('cancel', () => finish(resolve, null));
            input.addEventListener('change', async () => {
                const file = input.files && input.files[0];
                if (!file) { finish(resolve, null); return; }
                try {
                    const fd = new FormData();
                    fd.append('file', file, file.name);
                    const preview = await fetchJSON(`${api}/plugins/upload`, { method: 'POST', body: fd });
                    finish(resolve, preview);
                } catch (err) {
                    finish(reject, err);
                }
            });
            document.body.appendChild(input);
            input.click();
        }),
        GetUpdateCheckInterval: () => window.go.main.App.GetSetting('plugin_update_interval'),
        SetUpdateCheckInterval: (value) => window.go.main.App.SetSetting('plugin_update_interval', value),
    };
    window.go.main.APIService = {
        GetAPIStatus: () => fetchJSON(`${api}/status`),
        CreateAPIKey: (name, role, scopedTagID) => postJSON(`${api}/keys`, { name, role, scoped_tag_id: scopedTagID }),
        ListAPIKeys: () => fetchJSON(`${api}/keys`),
        RevokeAPIKey: (id) => del(`${api}/keys/${id}`),
        StartAPI: async () => { throw new Error('the headless server owns the API listener'); },
        StopAPI: async () => { throw new Error('the headless server owns the API listener'); },
        // "Start on launch" is a desktop setting; the Server section is hidden.
        GetAPIAutostart: async () => false,
        GetAPIPort: async () => 44557,
        SetAPIAutostart: async () => { throw new Error('the headless server owns the API listener'); },
    };
    // System notifications are shown by the desktop app's OS; the section is
    // .desktop-only and the browser has no window focus to report upstream.
    window.go.main.NotificationService = {
        GetNotificationStatus: async () => ({ supported: false, enabled: false, state: 'unsupported', error: '', platform: '' }),
        SetNotificationsEnabled: async () => { throw new Error('system notifications are desktop-only'); },
        SendTestNotification: async () => { throw new Error('system notifications are desktop-only'); },
        ReportWindowFocus: async () => {},
    };
    // The server reports its version through /status; the release check is a
    // desktop-app feature (the toggle is .desktop-only).
    window.go.main.AppInfoService = {
        GetAppInfo: async () => {
            let version = '';
            try { version = (await fetchJSON(`${api}/status`)).version || ''; } catch (e) { /* shown as unknown */ }
            return { version, commit: '', update_check_enabled: false, update: null };
        },
        SetUpdateCheckEnabled: async () => { throw new Error('the release check is desktop-only'); },
    };
    // Clipboard copy targets the host's clipboard, which is meaningless for a
    // remote browser user — desktop-only, like drag-out transfers. The UI
    // surfaces that call these are already hidden in server mode.
    window.go.main.ClipboardService = new Proxy({}, {
        get: () => async () => { throw new Error('clipboard service is desktop-only in server mode'); },
    });
    window.go.main.TransferService = new Proxy({}, {
        get: () => async () => { throw new Error('transfer service is desktop-only in server mode'); },
    });

    const source = new EventSource(`${api}/events`);
    // The browser can't push upstream over SSE, so the desktop "upstream" events
    // the app emits are mapped to dedicated REST calls in server mode.
    const upstreamRoutes = {
        'plugin:modal:acked': `${api}/plugins/modal/ack`,
        'plugin:modal:closed': `${api}/plugins/modal/close`,
    };
    // The event stream is unavailable to tag-scoped keys (403) and rejected for
    // an expired session (401); in both cases EventSource closes without
    // reconnecting. Distinguish the two so an expired session forces re-login
    // (matching fetchJSON), while a valid-but-scoped session simply goes without
    // live updates instead of looping.
    source.onerror = () => {
        if (source.readyState !== EventSource.CLOSED) return; // transient: it will retry
        fetch(`${api}/tags`, { credentials: 'same-origin' })
            .then((res) => { if (res.status === 401) window.location = '/login.html'; })
            .catch(() => {});
    };
    const listeners = new Map();
    window.runtime = {
        EventsOn(name, cb) {
            const wrapped = (event) => cb(JSON.parse(event.data));
            listeners.set(cb, { name, wrapped });
            source.addEventListener(name, wrapped);
        },
        EventsOff(name) {
            for (const [cb, info] of listeners) {
                if (!name || info.name === name) {
                    source.removeEventListener(info.name, info.wrapped);
                    listeners.delete(cb);
                }
            }
        },
        EventsEmit(name) {
            const url = upstreamRoutes[name];
            if (url) postJSON(url, {}).catch(() => {});
        },
        OnFileDrop() { return () => {}; },
    };
})();
