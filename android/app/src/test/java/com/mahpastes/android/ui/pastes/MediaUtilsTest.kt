package com.mahpastes.android.ui.pastes

import com.mahpastes.android.core.AndroidContentHelper
import com.mahpastes.android.data.Clip
import com.mahpastes.android.data.Tag
import com.mahpastes.android.widget.MahpastesWidgetProvider
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class MediaUtilsTest {
    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun detectsMarkdownAndPdfClipsByMimeOrExtension() {
        assertTrue(Clip(id = 1, filename = "notes.md", contentType = "text/plain").isMarkdown)
        assertTrue(Clip(id = 2, filename = "readme", contentType = "text/markdown").isMarkdown)
        assertFalse(Clip(id = 3, filename = "notes.txt", contentType = "text/plain").isMarkdown)

        assertTrue(Clip(id = 4, filename = "doc.pdf", contentType = "application/octet-stream").isPdf)
        assertTrue(Clip(id = 5, filename = "report", contentType = "application/pdf").isPdf)
        assertFalse(Clip(id = 6, filename = "photo.png", contentType = "image/png").isPdf)
    }

    @Test
    fun boundsPdfRenderSizeForNormalOversizedAndInvalidPages() {
        // Normal US Letter page (612 x 792 pt): upscaled cleanly within 1440px and 2.5M pixels
        val letter = computePdfRenderSize(612, 792)
        assertNotNull(letter)
        assertTrue(letter!!.width <= 1440 && letter.height <= 1440)
        assertTrue(letter.width.toLong() * letter.height.toLong() <= 2_500_000L)

        // Huge square page (10,000 x 10,000): MUST downscale below 1.0x
        val huge = computePdfRenderSize(10_000, 10_000)
        assertNotNull(huge)
        assertTrue(huge!!.width <= 1440 && huge.height <= 1440)
        assertTrue(huge.width.toLong() * huge.height.toLong() <= 2_500_000L)

        // Tall narrow page (500 x 50,000): height capped at 1440
        val tall = computePdfRenderSize(500, 50_000)
        assertNotNull(tall)
        assertTrue(tall!!.height <= 1440 && tall.width >= 1)
        assertTrue(tall.width.toLong() * tall.height.toLong() <= 2_500_000L)

        // Invalid dimensions
        assertNull(computePdfRenderSize(0, 100))
        assertNull(computePdfRenderSize(-10, 100))
        assertNull(computePdfRenderSize(100, 0))
    }

    @Test
    fun formatsMediaDuration() {
        assertEquals("0:00", formatMediaDurationMs(-500))
        assertEquals("0:05", formatMediaDurationMs(5_000))
        assertEquals("1:23", formatMediaDurationMs(83_400))
        assertEquals("12:00", formatMediaDurationMs(720_000))
    }

    @Test
    fun sanitizesExportFilenamesAndAvoidsOverwritingExistingFiles() {
        assertEquals("report_2026.pdf", AndroidContentHelper.sanitizeExportFilename("report/2026.pdf", "application/pdf"))
        assertEquals("a_b_c.txt", AndroidContentHelper.sanitizeExportFilename("a:b*c.txt", "text/plain"))
        val fallback = AndroidContentHelper.sanitizeExportFilename("   ", "image/png")
        assertTrue(fallback.endsWith(".png"))

        val dir = tempFolder.newFolder("exports")
        val first = AndroidContentHelper.resolveUniqueFile(dir, "clip.txt")
        assertEquals("clip.txt", first.name)
        first.writeText("v1")

        val second = AndroidContentHelper.resolveUniqueFile(dir, "clip.txt")
        assertEquals("clip_2.txt", second.name)
        second.writeText("v2")

        val third = AndroidContentHelper.resolveUniqueFile(dir, "clip.txt")
        assertEquals("clip_3.txt", third.name)
    }

    @Test
    fun widgetRetainsCachedClipsOnTransientErrorsAndFormatsMeta() {
        val clip = Clip(
            id = 7,
            filename = "spec.pdf",
            contentType = "application/pdf",
            size = 2048,
            tags = listOf(Tag(id = 1, name = "work/specs")),
        )
        val meta = MahpastesWidgetProvider.formatClipMeta(clip)
        assertTrue(meta.contains("PDF"))
        assertTrue(meta.contains("2.0 KB"))
        assertTrue(meta.contains("#work/specs"))

        // Transient error preserves cached clips instead of flashing empty state
        val preserved = MahpastesWidgetProvider.resolveRenderDecision(
            outcome = MahpastesWidgetProvider.FetchOutcome.TransientError,
            cachedClips = listOf(clip),
        )
        assertEquals(listOf(clip), preserved.clips)
        assertNull(preserved.emptyMessage)

        // Genuine empty success shows empty state
        val empty = MahpastesWidgetProvider.resolveRenderDecision(
            outcome = MahpastesWidgetProvider.FetchOutcome.Success(emptyList()),
            cachedClips = listOf(clip),
        )
        assertTrue(empty.clips.isEmpty())
        assertTrue(empty.emptyMessage!!.contains("No pastes yet"))
    }
}
