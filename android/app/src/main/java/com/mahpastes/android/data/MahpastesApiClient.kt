package com.mahpastes.android.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import okhttp3.Call
import okhttp3.Callback
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.asRequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import java.io.File
import java.io.IOException
import java.util.Base64
import java.util.concurrent.TimeUnit
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

class ApiException(val statusCode: Int, message: String) : IOException(message)

class MahpastesApiClient(
    val baseUrl: String,
    val token: String,
    val httpClient: OkHttpClient = defaultClient(token),
) {
    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
        coerceInputValues = true
    }

    private val jsonMediaType = "application/json; charset=utf-8".toMediaType()

    companion object {
        const val MAX_UPLOAD_BYTES = 100L * 1024L * 1024L

        fun defaultClient(token: String): OkHttpClient = OkHttpClient.Builder()
            .connectTimeout(10, TimeUnit.SECONDS)
            .readTimeout(60, TimeUnit.SECONDS)
            .writeTimeout(120, TimeUnit.SECONDS)
            .addInterceptor { chain ->
                val req = chain.request().newBuilder()
                    .header("Authorization", "Bearer $token")
                    .build()
                chain.proceed(req)
            }
            .build()
    }

    fun clipThumbUrl(clipId: Long, contentHash: String = ""): String {
        val base = "$baseUrl/api/v1/clips/$clipId/thumb"
        return if (contentHash.isNotBlank()) "$base?h=$contentHash" else base
    }

    fun clipDataUrl(clipId: Long): String = "$baseUrl/api/v1/clips/$clipId/data"

    // --- Clips ---

    suspend fun listClips(
        archived: Boolean = false,
        tagId: Long? = null,
        search: String = "",
        limit: Int = 100,
        offset: Int = 0,
    ): ClipListResponse = withContext(Dispatchers.IO) {
        val urlBuilder = "$baseUrl/api/v1/clips".toHttpUrl().newBuilder()
            .addQueryParameter("sort", "created_at")
            .addQueryParameter("dir", "desc")
            .addQueryParameter("archived", archived.toString())
            .addQueryParameter("limit", limit.toString())
            .addQueryParameter("offset", offset.toString())
        if (tagId != null && tagId > 0L) {
            urlBuilder.addQueryParameter("tag", tagId.toString())
        }
        if (search.isNotBlank()) {
            urlBuilder.addQueryParameter("search", search.trim())
            urlBuilder.addQueryParameter("search_content", "true")
        }
        val req = Request.Builder().url(urlBuilder.build()).get().build()
        executeJson(req)
    }

    /**
     * Short-timeout, cooperatively cancellable clip listing for time-bounded callers
     * such as Android AppWidget broadcast updates.
     */
    suspend fun listClipsBounded(
        archived: Boolean = false,
        limit: Int = 4,
        offset: Int = 0,
        callTimeoutMs: Long = 3_000L,
    ): ClipListResponse {
        val url = "$baseUrl/api/v1/clips".toHttpUrl().newBuilder()
            .addQueryParameter("sort", "created_at")
            .addQueryParameter("dir", "desc")
            .addQueryParameter("archived", archived.toString())
            .addQueryParameter("limit", limit.toString())
            .addQueryParameter("offset", offset.toString())
            .build()
        val req = Request.Builder().url(url).get().build()
        val boundedClient = httpClient.newBuilder()
            .connectTimeout(minOf(callTimeoutMs, 2_000L), TimeUnit.MILLISECONDS)
            .readTimeout(callTimeoutMs, TimeUnit.MILLISECONDS)
            .callTimeout(callTimeoutMs, TimeUnit.MILLISECONDS)
            .build()
        return suspendCancellableCoroutine { cont ->
            val call = boundedClient.newCall(req)
            cont.invokeOnCancellation { call.cancel() }
            call.enqueue(object : Callback {
                override fun onFailure(call: Call, e: IOException) {
                    if (cont.isActive) cont.resumeWithException(e)
                }

                override fun onResponse(call: Call, response: Response) {
                    response.use { resp ->
                        val raw = runCatching { resp.body?.string().orEmpty() }.getOrElse { err ->
                            if (cont.isActive) cont.resumeWithException(err)
                            return
                        }
                        if (!resp.isSuccessful) {
                            if (cont.isActive) cont.resumeWithException(parseError(resp.code, raw))
                            return
                        }
                        val parsed = runCatching { json.decodeFromString<ClipListResponse>(raw) }
                        if (cont.isActive) {
                            parsed.fold(
                                onSuccess = { cont.resume(it) },
                                onFailure = { cont.resumeWithException(it) },
                            )
                        }
                    }
                }
            })
        }
    }

    suspend fun getClip(id: Long): Clip = withContext(Dispatchers.IO) {
        val req = Request.Builder().url("$baseUrl/api/v1/clips/$id").get().build()
        executeJson(req)
    }

    /**
     * Fetches and decodes `GET /api/v1/clips/{id}/text`, which returns a JSON
     * envelope containing base64-encoded bytes, UTF-8 validity, size, and `too_large`.
     */
    suspend fun getClipText(id: Long): ClipTextResult = withContext(Dispatchers.IO) {
        val req = Request.Builder().url("$baseUrl/api/v1/clips/$id/text").get().build()
        val envelope: ClipTextApiResponse = executeJson(req)
        if (envelope.tooLarge) {
            return@withContext ClipTextResult(
                text = "",
                validUtf8 = envelope.validUtf8,
                tooLarge = true,
                size = envelope.size,
                contentHash = envelope.contentHash,
                filename = envelope.filename,
                contentType = envelope.contentType,
            )
        }
        val rawBytes = if (envelope.dataEncoding.equals("base64", ignoreCase = true)) {
            if (envelope.data.isEmpty()) ByteArray(0) else Base64.getDecoder().decode(envelope.data)
        } else {
            envelope.data.encodeToByteArray()
        }
        val decodedText = if (envelope.validUtf8) rawBytes.decodeToString() else ""
        ClipTextResult(
            text = decodedText,
            validUtf8 = envelope.validUtf8,
            tooLarge = false,
            size = envelope.size,
            contentHash = envelope.contentHash,
            filename = envelope.filename,
            contentType = envelope.contentType,
        )
    }

    suspend fun downloadClipToFile(id: Long, destFile: File) = withContext(Dispatchers.IO) {
        val req = Request.Builder().url("$baseUrl/api/v1/clips/$id/data").get().build()
        httpClient.newCall(req).execute().use { resp ->
            if (!resp.isSuccessful) {
                val errBody = resp.body?.string().orEmpty()
                throw parseError(resp.code, errBody)
            }
            val body = resp.body ?: throw ApiException(resp.code, "Empty response body")
            destFile.parentFile?.mkdirs()
            body.byteStream().use { input ->
                destFile.outputStream().use { output ->
                    input.copyTo(output, bufferSize = 32 * 1024)
                }
            }
        }
    }

    /**
     * Uploads a clip from in-memory [bytes] and attaches [tagIds] while preserving
     * existing root-tree placement for duplicate uploads (HTTP 200) and reporting
     * per-tag errors.
     */
    suspend fun uploadClip(
        bytes: ByteArray,
        filename: String,
        contentType: String,
        tagIds: List<Long> = emptyList(),
        knownTags: List<Tag> = emptyList(),
    ): UploadClipResult = withContext(Dispatchers.IO) {
        if (bytes.size.toLong() > MAX_UPLOAD_BYTES) {
            throw ApiException(413, "File exceeds 100 MB limit")
        }
        val mediaType = runCatching { contentType.toMediaType() }
            .getOrElse { "application/octet-stream".toMediaType() }
        uploadClipRequestBody(
            fileBody = bytes.toRequestBody(mediaType),
            filename = filename,
            contentType = contentType,
            tagIds = tagIds,
            knownTags = knownTags,
        )
    }

    /**
     * Streams a staged [file] directly to the Go API via OkHttp without
     * materializing the file into a Java heap byte array.
     */
    suspend fun uploadClipFile(
        file: File,
        filename: String,
        contentType: String,
        tagIds: List<Long> = emptyList(),
        knownTags: List<Tag> = emptyList(),
    ): UploadClipResult = withContext(Dispatchers.IO) {
        if (file.length() > MAX_UPLOAD_BYTES) {
            throw ApiException(413, "File exceeds 100 MB limit")
        }
        val mediaType = runCatching { contentType.toMediaType() }
            .getOrElse { "application/octet-stream".toMediaType() }
        uploadClipRequestBody(
            fileBody = file.asRequestBody(mediaType),
            filename = filename,
            contentType = contentType,
            tagIds = tagIds,
            knownTags = knownTags,
        )
    }

    private suspend fun uploadClipRequestBody(
        fileBody: RequestBody,
        filename: String,
        contentType: String,
        tagIds: List<Long>,
        knownTags: List<Tag>,
    ): UploadClipResult {
        val safeFilename = filename.ifBlank {
            if (contentType.startsWith("image/")) "image.png" else "paste.txt"
        }
        val body = MultipartBody.Builder()
            .setType(MultipartBody.FORM)
            .addFormDataPart("file", safeFilename, fileBody)
            .addFormDataPart("content_type", contentType)
            .build()
        val req = Request.Builder()
            .url("$baseUrl/api/v1/clips")
            .post(body)
            .build()

        val (statusCode, uploadedClip) = executeJsonWithStatus<Clip>(req)
        val created = statusCode == 201

        val normalizedTags = TagTreeHelper.deduplicateByRootTree(tagIds, knownTags)
        val existingRoots = uploadedClip.tags.map { TagTreeHelper.rootSegment(it.name) }.toSet()
        val knownById = knownTags.associateBy { it.id }

        val applied = mutableListOf<Long>()
        val skipped = mutableListOf<Long>()
        val failedTagIds = mutableListOf<Long>()
        val errors = mutableListOf<String>()

        for (tid in normalizedTags) {
            if (!created) {
                val alreadyHasId = uploadedClip.tags.any { it.id == tid }
                val tagRoot = knownById[tid]?.let { TagTreeHelper.rootSegment(it.name) }
                val existingSameRoot = tagRoot != null && tagRoot in existingRoots
                if (alreadyHasId || existingSameRoot) {
                    skipped.add(tid)
                    continue
                }
            }
            try {
                addTagToClip(uploadedClip.id, tid)
                applied.add(tid)
            } catch (e: IOException) {
                // Keep the already-created clip committed even if tagging hits a transient
                // IOException or ApiException, so callers retry only the missing tags.
                failedTagIds.add(tid)
                val label = knownById[tid]?.name ?: "#$tid"
                errors.add("Tag $label: ${e.message ?: "network error"}")
            }
        }

        val finalClip = if (applied.isNotEmpty()) {
            runCatching { getClip(uploadedClip.id) }.getOrDefault(uploadedClip)
        } else {
            uploadedClip
        }
        return UploadClipResult(
            clip = finalClip,
            created = created,
            appliedTagIds = applied,
            skippedTagIds = skipped,
            failedTagIds = failedTagIds,
            taggingErrors = errors,
        )
    }

    suspend fun updateClipData(
        id: Long,
        contentType: String,
        bytes: ByteArray,
        filename: String,
        expectedContentHash: String? = null,
    ) = withContext(Dispatchers.IO) {
        val b64 = Base64.getEncoder().encodeToString(bytes)
        val fields = mutableMapOf(
            "content_type" to JsonPrimitive(contentType),
            "data" to JsonPrimitive(b64),
            "filename" to JsonPrimitive(filename),
        )
        if (!expectedContentHash.isNullOrBlank()) {
            fields["expected_content_hash"] = JsonPrimitive(expectedContentHash)
        }
        val payload = JsonObject(fields)
        val req = Request.Builder()
            .url("$baseUrl/api/v1/clips/$id/data")
            .put(json.encodeToString(payload).toRequestBody(jsonMediaType))
            .build()
        executeEmpty(req)
    }

    suspend fun renameClip(id: Long, filename: String) = withContext(Dispatchers.IO) {
        val payload = JsonObject(mapOf("filename" to JsonPrimitive(filename)))
        val req = Request.Builder()
            .url("$baseUrl/api/v1/clips/$id")
            .patch(json.encodeToString(payload).toRequestBody(jsonMediaType))
            .build()
        executeEmpty(req)
    }

    suspend fun deleteClip(id: Long) = withContext(Dispatchers.IO) {
        val req = Request.Builder().url("$baseUrl/api/v1/clips/$id").delete().build()
        executeEmpty(req)
    }

    suspend fun setArchived(id: Long, archived: Boolean) = withContext(Dispatchers.IO) {
        val builder = Request.Builder().url("$baseUrl/api/v1/clips/$id/archive")
        val req = if (archived) builder.put(emptyBody()).build() else builder.delete().build()
        executeEmpty(req)
    }

    suspend fun addTagToClip(clipId: Long, tagId: Long) = withContext(Dispatchers.IO) {
        val req = Request.Builder()
            .url("$baseUrl/api/v1/clips/$clipId/tags/$tagId")
            .put(emptyBody())
            .build()
        executeEmpty(req)
    }

    suspend fun removeTagFromClip(clipId: Long, tagId: Long) = withContext(Dispatchers.IO) {
        val req = Request.Builder()
            .url("$baseUrl/api/v1/clips/$clipId/tags/$tagId")
            .delete()
            .build()
        executeEmpty(req)
    }

    // --- Tags ---

    suspend fun listTags(): List<Tag> = withContext(Dispatchers.IO) {
        val req = Request.Builder().url("$baseUrl/api/v1/tags").get().build()
        executeJson(req)
    }

    suspend fun createTag(name: String): Tag = withContext(Dispatchers.IO) {
        val payload = JsonObject(mapOf("name" to JsonPrimitive(name.trim())))
        val req = Request.Builder()
            .url("$baseUrl/api/v1/tags")
            .post(json.encodeToString(payload).toRequestBody(jsonMediaType))
            .build()
        executeJson(req)
    }

    suspend fun updateTag(id: Long, name: String, color: String) = withContext(Dispatchers.IO) {
        val payload = JsonObject(
            mapOf(
                "name" to JsonPrimitive(name.trim()),
                "color" to JsonPrimitive(color),
            )
        )
        val req = Request.Builder()
            .url("$baseUrl/api/v1/tags/$id")
            .put(json.encodeToString(payload).toRequestBody(jsonMediaType))
            .build()
        executeEmpty(req)
    }

    suspend fun deleteTag(id: Long) = withContext(Dispatchers.IO) {
        val req = Request.Builder().url("$baseUrl/api/v1/tags/$id").delete().build()
        executeEmpty(req)
    }

    // --- Sync & Share ---

    suspend fun getShareStatus(): ShareStatus = withContext(Dispatchers.IO) {
        val req = Request.Builder().url("$baseUrl/api/v1/share").get().build()
        executeJson(req)
    }

    suspend fun startSync(tagId: Long): SyncInfo = withContext(Dispatchers.IO) {
        val payload = JsonObject(mapOf("tag_id" to JsonPrimitive(tagId)))
        val req = Request.Builder()
            .url("$baseUrl/api/v1/sync/start")
            .post(json.encodeToString(payload).toRequestBody(jsonMediaType))
            .build()
        executeJson(req)
    }

    suspend fun testSyncConnection(inviteString: String) = withContext(Dispatchers.IO) {
        val payload = JsonObject(mapOf("invite_string" to JsonPrimitive(inviteString.trim())))
        val req = Request.Builder()
            .url("$baseUrl/api/v1/sync/test-join")
            .post(json.encodeToString(payload).toRequestBody(jsonMediaType))
            .build()
        executeEmpty(req)
    }

    suspend fun joinSync(
        inviteString: String,
        localTagName: String,
        withoutDial: Boolean = false,
    ): SyncInfo = withContext(Dispatchers.IO) {
        val path = if (withoutDial) "/api/v1/sync/join-direct" else "/api/v1/sync/join"
        val payload = JsonObject(
            mapOf(
                "invite_string" to JsonPrimitive(inviteString.trim()),
                "local_tag_name" to JsonPrimitive(localTagName.trim()),
            )
        )
        val req = Request.Builder()
            .url("$baseUrl$path")
            .post(json.encodeToString(payload).toRequestBody(jsonMediaType))
            .build()
        executeJson(req)
    }

    suspend fun stopSync(syncId: Long) = withContext(Dispatchers.IO) {
        val req = Request.Builder().url("$baseUrl/api/v1/sync/$syncId").delete().build()
        executeEmpty(req)
    }

    suspend fun setSyncPaused(syncId: Long, paused: Boolean) = withContext(Dispatchers.IO) {
        val builder = Request.Builder().url("$baseUrl/api/v1/sync/$syncId/pause")
        val req = if (paused) builder.put(emptyBody()).build() else builder.delete().build()
        executeEmpty(req)
    }

    suspend fun reconnectSync(syncId: Long) = withContext(Dispatchers.IO) {
        val req = Request.Builder()
            .url("$baseUrl/api/v1/sync/$syncId/reconnect")
            .post(emptyBody())
            .build()
        executeEmpty(req)
    }

    suspend fun getSyncLogs(syncId: Long): List<ShareLogEntry> = withContext(Dispatchers.IO) {
        val req = Request.Builder().url("$baseUrl/api/v1/sync/$syncId/logs").get().build()
        executeJson(req)
    }

    suspend fun startShare(tagId: Long): ShareInfo = withContext(Dispatchers.IO) {
        val payload = JsonObject(mapOf("tag_id" to JsonPrimitive(tagId)))
        val req = Request.Builder()
            .url("$baseUrl/api/v1/share/publish")
            .post(json.encodeToString(payload).toRequestBody(jsonMediaType))
            .build()
        executeJson(req)
    }

    suspend fun stopShare(tagId: Long) = withContext(Dispatchers.IO) {
        val req = Request.Builder().url("$baseUrl/api/v1/share/publish/$tagId").delete().build()
        executeEmpty(req)
    }

    suspend fun setSharePaused(tagId: Long, paused: Boolean) = withContext(Dispatchers.IO) {
        val builder = Request.Builder().url("$baseUrl/api/v1/share/publish/$tagId/pause")
        val req = if (paused) builder.put(emptyBody()).build() else builder.delete().build()
        executeEmpty(req)
    }

    suspend fun testFollowConnection(shareString: String) = withContext(Dispatchers.IO) {
        val payload = JsonObject(mapOf("share_string" to JsonPrimitive(shareString.trim())))
        val req = Request.Builder()
            .url("$baseUrl/api/v1/share/test-follow")
            .post(json.encodeToString(payload).toRequestBody(jsonMediaType))
            .build()
        executeEmpty(req)
    }

    suspend fun follow(
        shareString: String,
        localTagName: String,
        withoutDial: Boolean = false,
    ): FollowInfo = withContext(Dispatchers.IO) {
        val path = if (withoutDial) "/api/v1/share/follow-direct" else "/api/v1/share/follow"
        val payload = JsonObject(
            mapOf(
                "share_string" to JsonPrimitive(shareString.trim()),
                "local_tag_name" to JsonPrimitive(localTagName.trim()),
            )
        )
        val req = Request.Builder()
            .url("$baseUrl$path")
            .post(json.encodeToString(payload).toRequestBody(jsonMediaType))
            .build()
        executeJson(req)
    }

    suspend fun unfollow(followId: Long) = withContext(Dispatchers.IO) {
        val req = Request.Builder().url("$baseUrl/api/v1/share/follow/$followId").delete().build()
        executeEmpty(req)
    }

    suspend fun setFollowPaused(followId: Long, paused: Boolean) = withContext(Dispatchers.IO) {
        val builder = Request.Builder().url("$baseUrl/api/v1/share/follow/$followId/pause")
        val req = if (paused) builder.put(emptyBody()).build() else builder.delete().build()
        executeEmpty(req)
    }

    suspend fun reconnectFollow(followId: Long) = withContext(Dispatchers.IO) {
        val req = Request.Builder()
            .url("$baseUrl/api/v1/share/follow/$followId/reconnect")
            .post(emptyBody())
            .build()
        executeEmpty(req)
    }

    suspend fun getShareLogs(followId: Long = 0L, publicationId: Long = 0L): List<ShareLogEntry> =
        withContext(Dispatchers.IO) {
            val url = "$baseUrl/api/v1/share/logs".toHttpUrl().newBuilder()
                .addQueryParameter("follow_id", followId.toString())
                .addQueryParameter("publication_id", publicationId.toString())
                .build()
            val req = Request.Builder().url(url).get().build()
            executeJson(req)
        }

    // --- Internals ---

    private fun emptyBody(): RequestBody = ByteArray(0).toRequestBody(null)

    private inline fun <reified T> executeJson(req: Request): T {
        val (_, parsed) = executeJsonWithStatus<T>(req)
        return parsed
    }

    private inline fun <reified T> executeJsonWithStatus(req: Request): Pair<Int, T> {
        httpClient.newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) {
                throw parseError(resp.code, raw)
            }
            return resp.code to json.decodeFromString(raw)
        }
    }

    private fun executeEmpty(req: Request) {
        httpClient.newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) {
                throw parseError(resp.code, raw)
            }
        }
    }

    private fun parseError(code: Int, raw: String): ApiException {
        val msg = runCatching {
            json.decodeFromString<ApiErrorBody>(raw).error
        }.getOrNull()?.takeIf { it.isNotBlank() }
            ?: raw.trim().takeIf { it.isNotBlank() }
            ?: "HTTP $code"
        return ApiException(code, msg)
    }
}
