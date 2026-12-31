package com.mahpastes.android.data

import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.util.Base64

class MahpastesApiClientTest {
    private lateinit var server: MockWebServer
    private lateinit var client: MahpastesApiClient

    @Before
    fun setUp() {
        server = MockWebServer()
        server.start()
        val baseUrl = server.url("").toString().trimEnd('/')
        client = MahpastesApiClient(baseUrl = baseUrl, token = "secret-token")
    }

    @After
    fun tearDown() {
        server.shutdown()
    }

    @Test
    fun getClipTextDecodesGoJsonEnvelopeForUnicodeEmptyInvalidUtf8AndTooLarge() = runTest {
        // 1. Unicode text + round-trip edit/save check
        val originalText = "hello 🌍 日本語\nline 2"
        val b64 = Base64.getEncoder().encodeToString(originalText.encodeToByteArray())
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setBody(
                    """
                    {
                      "id": 1,
                      "filename": "note.txt",
                      "content_type": "text/plain",
                      "data": "$b64",
                      "valid_utf8": true,
                      "data_encoding": "base64",
                      "size": ${originalText.encodeToByteArray().size},
                      "content_hash": "abc123"
                    }
                    """.trimIndent()
                )
        )
        val decoded = client.getClipText(1L)
        assertEquals(originalText, decoded.text)
        assertTrue(decoded.isEditable)
        assertEquals("abc123", decoded.contentHash)

        // Round-trip save with expected_content_hash sends original bytes (not JSON envelope!).
        server.enqueue(MockResponse().setResponseCode(204))
        client.updateClipData(
            id = 1L,
            contentType = "text/plain",
            bytes = decoded.text.encodeToByteArray(),
            filename = "note.txt",
            expectedContentHash = decoded.contentHash,
        )
        server.takeRequest() // GET /text
        val putReq = server.takeRequest()
        val putBody = putReq.body.readUtf8()
        assertTrue(putBody.contains("\"data\":\"$b64\""))
        assertTrue(putBody.contains("\"expected_content_hash\":\"abc123\""))

        // 2. Empty text
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setBody("""{"id":2,"filename":"empty.txt","content_type":"text/plain","data":"","valid_utf8":true,"data_encoding":"base64","size":0}""")
        )
        val empty = client.getClipText(2L)
        assertEquals("", empty.text)
        assertTrue(empty.isEditable)

        // 3. Invalid UTF-8
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setBody("""{"id":3,"filename":"bad.txt","content_type":"text/plain","data":"//8=","valid_utf8":false,"data_encoding":"base64","size":2}""")
        )
        val invalid = client.getClipText(3L)
        assertFalse(invalid.validUtf8)
        assertFalse(invalid.isEditable)

        // 4. Oversized text clip
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setBody("""{"id":4,"filename":"huge.log","content_type":"text/plain","data":"","valid_utf8":false,"data_encoding":"base64","size":20000000,"too_large":true}""")
        )
        val tooLarge = client.getClipText(4L)
        assertTrue(tooLarge.tooLarge)
        assertFalse(tooLarge.isEditable)
    }

    @Test
    fun listClipsSendsAuthAndParsesPreviewAndTags() = runTest {
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setBody(
                    """
                    {
                      "clips": [
                        {
                          "id": 7,
                          "filename": "note.txt",
                          "content_type": "text/plain",
                          "size": 12,
                          "is_archived": false,
                          "created_at": "2026-12-31T05:00:00Z",
                          "preview": "hello synced",
                          "tags": [{"id": 3, "name": "work", "color": "#10B981", "count": 1}]
                        }
                      ],
                      "total": 1,
                      "limit": 100,
                      "offset": 0
                    }
                    """.trimIndent()
                )
        )

        val resp = client.listClips(tagId = 3, search = "hello")
        assertEquals(1, resp.clips.size)
        assertEquals("hello synced", resp.clips[0].preview)
        assertEquals("work", resp.clips[0].tags[0].name)

        val recorded = server.takeRequest()
        assertEquals("Bearer secret-token", recorded.getHeader("Authorization"))
        assertEquals("/api/v1/clips", recorded.requestUrl?.encodedPath)
        assertEquals("3", recorded.requestUrl?.queryParameter("tag"))
        assertEquals("hello", recorded.requestUrl?.queryParameter("search"))
        assertEquals("true", recorded.requestUrl?.queryParameter("search_content"))
    }

    @Test
    fun uploadClipAttachesRequestedTagsAndPreservesDuplicateSameTreePlacement() = runTest {
        val knownTags = listOf(
            Tag(1, "work"),
            Tag(2, "work/private"),
            Tag(3, "personal"),
        )

        // New clip (201) attaches requested tag.
        server.enqueue(
            MockResponse()
                .setResponseCode(201)
                .setBody("""{"id": 42, "filename": "clip.txt", "content_type": "text/plain", "size": 5, "tags": []}""")
        )
        server.enqueue(MockResponse().setResponseCode(204))
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setBody("""{"id": 42, "filename": "clip.txt", "content_type": "text/plain", "size": 5, "tags": [{"id": 2, "name": "work/private"}]}""")
        )
        val createdRes = client.uploadClip(
            bytes = "hello".encodeToByteArray(),
            filename = "clip.txt",
            contentType = "text/plain",
            tagIds = listOf(1L, 2L), // same tree -> deduplicated to 2L
            knownTags = knownTags,
        )
        assertTrue(createdRes.created)
        assertEquals(listOf(2L), createdRes.appliedTagIds)
        server.takeRequest() // POST /clips
        val tagReq = server.takeRequest()
        assertEquals("/api/v1/clips/42/tags/2", tagReq.path)
        server.takeRequest() // GET /clips/42

        // Duplicate clip (200) already in work/private: requesting "work" (same root) MUST be skipped,
        // while "personal" (different root) IS applied.
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setBody("""{"id": 42, "filename": "clip.txt", "content_type": "text/plain", "size": 5, "tags": [{"id": 2, "name": "work/private"}]}""")
        )
        server.enqueue(MockResponse().setResponseCode(204))
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setBody("""{"id": 42, "filename": "clip.txt", "content_type": "text/plain", "size": 5, "tags": [{"id": 2, "name": "work/private"}, {"id": 3, "name": "personal"}]}""")
        )
        val dupRes = client.uploadClip(
            bytes = "hello".encodeToByteArray(),
            filename = "clip.txt",
            contentType = "text/plain",
            tagIds = listOf(1L, 3L),
            knownTags = knownTags,
        )
        assertFalse(dupRes.created)
        assertEquals(listOf(1L), dupRes.skippedTagIds)
        assertEquals(listOf(3L), dupRes.appliedTagIds)
        server.takeRequest() // POST /clips
        val secondTagReq = server.takeRequest()
        assertEquals("/api/v1/clips/42/tags/3", secondTagReq.path)
    }

    @Test
    fun uploadClipReportsPartialTaggingFailure() = runTest {
        server.enqueue(
            MockResponse()
                .setResponseCode(201)
                .setBody("""{"id": 50, "filename": "a.txt", "content_type": "text/plain", "size": 1, "tags": []}""")
        )
        server.enqueue(
            MockResponse()
                .setResponseCode(400)
                .setBody("""{"error":"tag not found"}""")
        )
        val res = client.uploadClip(
            bytes = "a".encodeToByteArray(),
            filename = "a.txt",
            contentType = "text/plain",
            tagIds = listOf(99L),
        )
        assertTrue(res.created)
        assertTrue(res.appliedTagIds.isEmpty())
        assertEquals(listOf(99L), res.failedTagIds)
        assertEquals(1, res.taggingErrors.size)
        assertTrue(res.taggingErrors[0].contains("tag not found"))
    }

    @Test
    fun uploadClipCommitsClipEvenWhenTaggingHitsIoException() = runTest {
        val noRetryClient = MahpastesApiClient(
            baseUrl = server.url("").toString().trimEnd('/'),
            token = "secret-token",
            httpClient = MahpastesApiClient.defaultClient("secret-token").newBuilder()
                .retryOnConnectionFailure(false)
                .build(),
        )
        server.enqueue(
            MockResponse()
                .setResponseCode(201)
                .setBody("""{"id": 51, "filename": "b.txt", "content_type": "text/plain", "size": 1, "tags": []}""")
        )
        // Drop the socket after receiving PUT /tags/77 so addTagToClip throws IOException.
        server.enqueue(
            MockResponse().setSocketPolicy(okhttp3.mockwebserver.SocketPolicy.DISCONNECT_AFTER_REQUEST)
        )
        val res = noRetryClient.uploadClip(
            bytes = "b".encodeToByteArray(),
            filename = "b.txt",
            contentType = "text/plain",
            tagIds = listOf(77L),
        )
        assertTrue(res.created)
        assertEquals(51L, res.clip.id)
        assertEquals(listOf(77L), res.failedTagIds)
        assertEquals(1, res.taggingErrors.size)
    }

    @Test
    fun syncEndpointsDecodeStatusAndJoin() = runTest {
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setBody(
                    """
                    {
                      "shares": [],
                      "follows": [],
                      "syncs": [
                        {
                          "id": 11,
                          "local_tag_id": 5,
                          "local_tag_name": "work",
                          "invite_string": "mp-sync:v1:abc123",
                          "status": "synced",
                          "paused": false,
                          "online_peers": 1,
                          "known_peers": 2,
                          "clip_count": 4,
                          "last_synced_at": 1700000000,
                          "created_at": 1699999000
                        }
                      ]
                    }
                    """.trimIndent()
                )
        )
        val status = client.getShareStatus()
        assertEquals(1, status.syncs.size)
        assertTrue(status.hasActiveBackgroundWork)
        assertEquals("work", status.syncs[0].localTagName)
        assertEquals("mp-sync:v1:abc123", status.syncs[0].inviteString)

        server.enqueue(
            MockResponse()
                .setResponseCode(201)
                .setBody("""{"id": 12, "local_tag_id": 6, "local_tag_name": "phone", "invite_string": "mp-sync:v1:xyz", "status": "waiting"}""")
        )
        val joined = client.joinSync("mp-sync:v1:xyz", "phone", withoutDial = true)
        assertEquals(12L, joined.id)
        server.takeRequest() // GET /api/v1/share
        val joinCall = server.takeRequest()
        assertEquals("/api/v1/sync/join-direct", joinCall.path)
        assertTrue(joinCall.body.readUtf8().contains("\"local_tag_name\":\"phone\""))
    }

    @Test
    fun propagatesServerErrorMessage() = runTest {
        server.enqueue(
            MockResponse()
                .setResponseCode(409)
                .setBody("""{"error":"clip was modified by another peer"}""")
        )

        var thrown: ApiException? = null
        try {
            client.updateClipData(1L, "text/plain", "x".encodeToByteArray(), "x.txt", expectedContentHash = "old")
        } catch (e: ApiException) {
            thrown = e
        }
        assertEquals(409, thrown?.statusCode)
        assertEquals("clip was modified by another peer", thrown?.message)
    }

    @Test
    fun uploadClipFileStreamsTempFileAndSupportsOffsetPagination() = runTest {
        val tmp = java.io.File.createTempFile("mp_stream_test_", ".txt")
        try {
            tmp.writeText("streamed content 123")
            server.enqueue(
                MockResponse()
                    .setResponseCode(201)
                    .setBody("""{"id": 88, "filename": "stream.txt", "content_type": "text/plain", "size": 20, "tags": []}""")
            )
            val res = client.uploadClipFile(
                file = tmp,
                filename = "stream.txt",
                contentType = "text/plain",
                tagIds = emptyList(),
            )
            assertTrue(res.created)
            assertEquals(88L, res.clip.id)
            val req = server.takeRequest()
            assertTrue(req.body.readUtf8().contains("streamed content 123"))

            // Verify offset pagination query parameters.
            server.enqueue(
                MockResponse()
                    .setResponseCode(200)
                    .setBody("""{"clips":[],"total":250,"limit":50,"offset":200}""")
            )
            val page = client.listClips(limit = 50, offset = 200)
            assertEquals(250, page.total)
            val pageReq = server.takeRequest()
            assertEquals("50", pageReq.requestUrl?.queryParameter("limit"))
            assertEquals("200", pageReq.requestUrl?.queryParameter("offset"))
        } finally {
            tmp.delete()
        }
    }

    @Test
    fun distinguishesSyncedAndPublishedTags() {
        val tags = listOf(
            Tag(1, "work"),
            Tag(2, "work/notes"),
            Tag(3, "public"),
            Tag(4, "public/feed"),
            Tag(5, "paused-pub"),
            Tag(6, "local-only"),
        )
        val status = ShareStatus(
            syncs = listOf(SyncInfo(id = 1, localTagId = 1, localTagName = "work")),
            shares = listOf(
                ShareInfo(id = 10, tagId = 3, tagName = "public", status = "active"),
                ShareInfo(id = 11, tagId = 5, tagName = "paused-pub", status = "paused"),
            ),
        )
        val synced = SyncStatusHelper.activeSyncedTagIds(tags, status)
        val published = SyncStatusHelper.activePublishedTagIds(tags, status)
        assertEquals(setOf(1L, 2L), synced)
        assertEquals(setOf(3L, 4L), published)
        assertFalse(5L in published)
        assertFalse(6L in synced)
        assertFalse(6L in published)
    }

    @Test
    fun listClipsBoundedFetchesAndRespectsCallTimeout() = runTest {
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setBody("""{"clips":[{"id":9,"filename":"recent.txt","content_type":"text/plain","size":4}],"total":1,"limit":4,"offset":0}""")
        )
        val ok = client.listClipsBounded(limit = 4, callTimeoutMs = 1_500L)
        assertEquals(1, ok.clips.size)
        assertEquals("recent.txt", ok.clips[0].filename)

        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setHeadersDelay(1_200, java.util.concurrent.TimeUnit.MILLISECONDS)
                .setBody("""{"clips":[],"total":0,"limit":4,"offset":0}""")
        )
        var timedOut = false
        try {
            client.listClipsBounded(limit = 4, callTimeoutMs = 200L)
        } catch (_: java.io.IOException) {
            timedOut = true
        }
        assertTrue("Expected bounded request to fail on short call timeout", timedOut)
    }
}
