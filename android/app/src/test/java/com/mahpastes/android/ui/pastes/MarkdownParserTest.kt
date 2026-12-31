package com.mahpastes.android.ui.pastes

import androidx.compose.ui.graphics.Color
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MarkdownParserTest {
    @Test
    fun parsesHeadingsListsQuotesCodeBlocksAndDividers() {
        val md = """
            # Title
            
            A paragraph with **bold** and `code`.
            
            - [x] Done task
            - [ ] Todo task
            - Plain bullet
            1. First item
            
            > Quoted line 1
            > Quoted line 2
            
            ```kotlin
            val x = 1
            ```
            
            ---
        """.trimIndent()

        val blocks = MarkdownParser.parseBlocks(md)
        assertEquals(9, blocks.size)
        assertEquals(MarkdownBlock.Heading(1, "Title"), blocks[0])
        assertEquals(MarkdownBlock.Paragraph("A paragraph with **bold** and `code`."), blocks[1])
        assertEquals(MarkdownBlock.ListItem("☑", "Done task"), blocks[2])
        assertEquals(MarkdownBlock.ListItem("☐", "Todo task"), blocks[3])
        assertEquals(MarkdownBlock.ListItem("•", "Plain bullet"), blocks[4])
        assertEquals(MarkdownBlock.ListItem("1.", "First item"), blocks[5])
        assertEquals(MarkdownBlock.Quote("Quoted line 1\nQuoted line 2"), blocks[6])
        assertEquals(MarkdownBlock.CodeBlock("kotlin", "val x = 1"), blocks[7])
        assertEquals(MarkdownBlock.Divider, blocks[8])
    }

    @Test
    fun parsesHorizontalRuleInLinearTimeWithoutBacktracking() {
        assertTrue(MarkdownParser.isHorizontalRule("---"))
        assertTrue(MarkdownParser.isHorizontalRule("- - -"))
        assertTrue(MarkdownParser.isHorizontalRule("*****"))
        assertTrue(MarkdownParser.isHorizontalRule("_ _ _"))
        assertFalse(MarkdownParser.isHorizontalRule("-*-"))
        assertFalse(MarkdownParser.isHorizontalRule("--"))

        // Pathological non-matching HR candidate that would stall backtracking regexes
        val longCandidate = "- ".repeat(25_000) + "x"
        val startNs = System.nanoTime()
        assertFalse(MarkdownParser.isHorizontalRule(longCandidate))
        val elapsedMs = (System.nanoTime() - startNs) / 1_000_000L
        assertTrue("Expected linear scan (< 200ms), took ${elapsedMs}ms", elapsedMs < 200L)
    }

    @Test
    fun enforcesCharacterAndBlockLimits() {
        val huge = "a".repeat(MarkdownParser.MAX_PREVIEW_CHARS + 1)
        val tooBig = MarkdownParser.parseDocument(huge)
        assertTrue(tooBig.tooLargeForPreview)
        assertTrue(tooBig.truncated)
        assertTrue(tooBig.blocks.isEmpty())

        val manyBlocks = (1..450).joinToString("\n\n") { "Paragraph $it" }
        val capped = MarkdownParser.parseDocument(manyBlocks)
        assertFalse(capped.tooLargeForPreview)
        assertTrue(capped.truncated)
        assertEquals(MarkdownParser.MAX_PREVIEW_BLOCKS, capped.blocks.size)
    }

    @Test
    fun allowsOnlySafeLinkSchemes() {
        assertTrue(MarkdownParser.isSafeLinkUrl("https://mahpastes.com"))
        assertTrue(MarkdownParser.isSafeLinkUrl("http://example.com/path"))
        assertTrue(MarkdownParser.isSafeLinkUrl("mailto:test@example.com"))
        assertFalse(MarkdownParser.isSafeLinkUrl("javascript:alert(1)"))
        assertFalse(MarkdownParser.isSafeLinkUrl("file:///etc/passwd"))
        assertFalse(MarkdownParser.isSafeLinkUrl("intent://foo"))
    }

    @Test
    fun inlineMarkdownHandlesBalancedParensAndBoundedUnmatchedDelimiters() {
        val annotated = buildInlineMarkdown(
            text = "See **bold**, *italic*, ~~old~~, `val x`, [wiki](https://en.wikipedia.org/wiki/Foo_(bar)), and [bad](javascript:alert(1)).",
            codeBg = Color.LightGray,
            linkColor = Color.Blue,
        )
        assertEquals(
            "See bold, italic, old, val x, wiki, and bad.",
            annotated.text,
        )
        val links = annotated.getLinkAnnotations(0, annotated.length)
        assertEquals(1, links.size)

        // Full 128 KiB pathological input of unmatched brackets MUST finish fast under total scan budget
        val fullSizePathological = "[".repeat(MarkdownParser.MAX_PREVIEW_CHARS)
        val startNs = System.nanoTime()
        val out = buildInlineMarkdown(fullSizePathological, Color.LightGray, Color.Blue)
        val elapsedMs = (System.nanoTime() - startNs) / 1_000_000L
        assertEquals(fullSizePathological.length, out.length)
        assertTrue("Expected scan-budgeted parse (< 500ms), took ${elapsedMs}ms", elapsedMs < 500L)

        // Link span budget caps total clickable link annotations per block
        val manyLinks = (1..300).joinToString(" ") { "[l$it](https://example.com/$it)" }
        val linkOut = buildInlineMarkdown(manyLinks, Color.LightGray, Color.Blue)
        assertEquals(
            MarkdownParser.MAX_LINKS_PER_BLOCK,
            linkOut.getLinkAnnotations(0, linkOut.length).size,
        )
    }
}
