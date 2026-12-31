package com.mahpastes.android.ui.pastes

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.mahpastes.android.ui.theme.MahpastesThemeTokens
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

internal sealed interface MarkdownBlock {
    data class Heading(val level: Int, val text: String) : MarkdownBlock
    data class Paragraph(val text: String) : MarkdownBlock
    data class CodeBlock(val language: String, val code: String) : MarkdownBlock
    data class Quote(val text: String) : MarkdownBlock
    data class ListItem(val bullet: String, val text: String) : MarkdownBlock
    data object Divider : MarkdownBlock
}

internal data class MarkdownParseResult(
    val blocks: List<MarkdownBlock>,
    val truncated: Boolean = false,
    val tooLargeForPreview: Boolean = false,
)

private sealed interface RenderedMarkdownBlock {
    data class Heading(val level: Int, val text: AnnotatedString) : RenderedMarkdownBlock
    data class Paragraph(val text: AnnotatedString) : RenderedMarkdownBlock
    data class CodeBlock(val language: String, val code: String) : RenderedMarkdownBlock
    data class Quote(val text: AnnotatedString) : RenderedMarkdownBlock
    data class ListItem(val bullet: String, val text: AnnotatedString) : RenderedMarkdownBlock
    data object Divider : RenderedMarkdownBlock
}

private data class RenderedMarkdownState(
    val loading: Boolean = true,
    val blocks: List<RenderedMarkdownBlock> = emptyList(),
    val truncated: Boolean = false,
    val tooLargeForPreview: Boolean = false,
)

internal object MarkdownParser {
    const val MAX_PREVIEW_CHARS = 128 * 1024
    const val MAX_PREVIEW_BLOCKS = 400
    const val MAX_INLINE_SCAN_WINDOW = 2048
    const val MAX_TOTAL_INLINE_SCAN_STEPS = 250_000
    const val MAX_LINKS_PER_BLOCK = 200

    private val HEADING_REGEX = Regex("^(#{1,6})\\s+(.*)$")
    private val TASK_REGEX = Regex("^\\s*[-*+]\\s+\\[([ xX])\\]\\s+(.*)$")
    private val UNORDERED_LIST_REGEX = Regex("^\\s*[-*+]\\s+(.*)$")
    private val ORDERED_LIST_REGEX = Regex("^\\s*(\\d+\\.)\\s+(.*)$")

    /**
     * Linear-time horizontal rule check (avoids catastrophic backtracking on long inputs).
     */
    internal fun isHorizontalRule(trimmed: String): Boolean {
        if (trimmed.length < 3) return false
        var marker: Char? = null
        var count = 0
        for (ch in trimmed) {
            if (ch == ' ' || ch == '\t') continue
            if (ch != '-' && ch != '*' && ch != '_') return false
            if (marker == null) {
                marker = ch
            } else if (marker != ch) {
                return false
            }
            count++
        }
        return count >= 3
    }

    fun parseDocument(
        markdown: String,
        maxChars: Int = MAX_PREVIEW_CHARS,
        maxBlocks: Int = MAX_PREVIEW_BLOCKS,
    ): MarkdownParseResult {
        if (markdown.length > maxChars) {
            return MarkdownParseResult(
                blocks = emptyList(),
                truncated = true,
                tooLargeForPreview = true,
            )
        }
        val lines = markdown.replace("\r\n", "\n").split("\n")
        val blocks = mutableListOf<MarkdownBlock>()
        var truncated = false
        var i = 0
        while (i < lines.size) {
            if (blocks.size >= maxBlocks) {
                truncated = true
                break
            }
            val line = lines[i]
            val trimmed = line.trim()

            if (trimmed.isEmpty()) {
                i++
                continue
            }

            if (trimmed.startsWith("```") || trimmed.startsWith("~~~")) {
                val fence = trimmed.take(3)
                val lang = trimmed.drop(3).trim()
                val codeLines = mutableListOf<String>()
                i++
                while (i < lines.size && !lines[i].trim().startsWith(fence)) {
                    codeLines.add(lines[i])
                    i++
                }
                if (i < lines.size) i++
                blocks.add(MarkdownBlock.CodeBlock(lang, codeLines.joinToString("\n")))
                continue
            }

            if (isHorizontalRule(trimmed)) {
                blocks.add(MarkdownBlock.Divider)
                i++
                continue
            }

            val headingMatch = HEADING_REGEX.matchEntire(trimmed)
            if (headingMatch != null) {
                blocks.add(
                    MarkdownBlock.Heading(
                        level = headingMatch.groupValues[1].length,
                        text = headingMatch.groupValues[2].trim(),
                    )
                )
                i++
                continue
            }

            if (trimmed.startsWith(">")) {
                val quoteLines = mutableListOf<String>()
                while (i < lines.size && lines[i].trim().startsWith(">")) {
                    quoteLines.add(lines[i].trim().removePrefix(">").trimStart())
                    i++
                }
                blocks.add(MarkdownBlock.Quote(quoteLines.joinToString("\n")))
                continue
            }

            val taskMatch = TASK_REGEX.matchEntire(line)
            if (taskMatch != null) {
                val checked = taskMatch.groupValues[1].equals("x", ignoreCase = true)
                blocks.add(MarkdownBlock.ListItem(if (checked) "☑" else "☐", taskMatch.groupValues[2]))
                i++
                continue
            }

            val ulMatch = UNORDERED_LIST_REGEX.matchEntire(line)
            if (ulMatch != null) {
                blocks.add(MarkdownBlock.ListItem("•", ulMatch.groupValues[1]))
                i++
                continue
            }

            val olMatch = ORDERED_LIST_REGEX.matchEntire(line)
            if (olMatch != null) {
                blocks.add(MarkdownBlock.ListItem(olMatch.groupValues[1], olMatch.groupValues[2]))
                i++
                continue
            }

            val paraLines = mutableListOf(line)
            i++
            while (i < lines.size) {
                val next = lines[i]
                val nextTrim = next.trim()
                if (nextTrim.isEmpty() ||
                    nextTrim.startsWith("```") ||
                    nextTrim.startsWith("~~~") ||
                    nextTrim.startsWith(">") ||
                    isHorizontalRule(nextTrim) ||
                    HEADING_REGEX.matches(nextTrim) ||
                    TASK_REGEX.matches(next) ||
                    UNORDERED_LIST_REGEX.matches(next) ||
                    ORDERED_LIST_REGEX.matches(next)
                ) {
                    break
                }
                paraLines.add(next)
                i++
            }
            blocks.add(MarkdownBlock.Paragraph(paraLines.joinToString("\n")))
        }
        return MarkdownParseResult(blocks = blocks, truncated = truncated, tooLargeForPreview = false)
    }

    fun parseBlocks(markdown: String): List<MarkdownBlock> = parseDocument(markdown).blocks

    internal fun isSafeLinkUrl(url: String): Boolean {
        val lower = url.trim().lowercase()
        return lower.startsWith("https://") || lower.startsWith("http://") || lower.startsWith("mailto:")
    }
}

@Composable
fun MarkdownPreview(
    markdown: String,
    modifier: Modifier = Modifier,
) {
    val extColors = MahpastesThemeTokens.colors
    val codeBg = extColors.codeSurface
    val linkColor = extColors.infoText

    // Both block parsing AND inline tokenization run off the main thread on Dispatchers.Default.
    val renderedState by produceState(
        initialValue = RenderedMarkdownState(loading = true),
        key1 = markdown,
        key2 = codeBg,
        key3 = linkColor,
    ) {
        val computed = withContext(Dispatchers.Default) {
            val doc = MarkdownParser.parseDocument(markdown)
            if (doc.tooLargeForPreview) {
                RenderedMarkdownState(
                    loading = false,
                    blocks = emptyList(),
                    truncated = true,
                    tooLargeForPreview = true,
                )
            } else {
                val preRendered = doc.blocks.map { block ->
                    when (block) {
                        is MarkdownBlock.Heading -> RenderedMarkdownBlock.Heading(
                            block.level,
                            buildInlineMarkdown(block.text, codeBg, linkColor),
                        )
                        is MarkdownBlock.Paragraph -> RenderedMarkdownBlock.Paragraph(
                            buildInlineMarkdown(block.text, codeBg, linkColor),
                        )
                        is MarkdownBlock.CodeBlock -> RenderedMarkdownBlock.CodeBlock(block.language, block.code)
                        is MarkdownBlock.Quote -> RenderedMarkdownBlock.Quote(
                            buildInlineMarkdown(block.text, codeBg, linkColor),
                        )
                        is MarkdownBlock.ListItem -> RenderedMarkdownBlock.ListItem(
                            block.bullet,
                            buildInlineMarkdown(block.text, codeBg, linkColor),
                        )
                        is MarkdownBlock.Divider -> RenderedMarkdownBlock.Divider
                    }
                }
                RenderedMarkdownState(
                    loading = false,
                    blocks = preRendered,
                    truncated = doc.truncated,
                    tooLargeForPreview = false,
                )
            }
        }
        value = computed
    }

    Surface(
        shape = RoundedCornerShape(10.dp),
        color = MaterialTheme.colorScheme.surface,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        modifier = modifier.fillMaxWidth(),
    ) {
        when {
            renderedState.loading -> {
                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(20.dp),
                ) {
                    CircularProgressIndicator(
                        modifier = Modifier
                            .size(20.dp)
                            .semantics { contentDescription = "Rendering Markdown preview" },
                    )
                }
            }
            renderedState.tooLargeForPreview -> {
                Text(
                    text = "This Markdown file is larger than ${MarkdownParser.MAX_PREVIEW_CHARS / 1024} KB. Switch to Raw view or open it in an external app for smooth reading.",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(14.dp),
                )
            }
            renderedState.blocks.isEmpty() -> {
                Text(
                    text = "(empty markdown)",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(14.dp),
                )
            }
            else -> {
                SelectionContainer {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(14.dp),
                    ) {
                        renderedState.blocks.forEach { block ->
                            when (block) {
                                is RenderedMarkdownBlock.Heading -> {
                                    val style = when (block.level) {
                                        1 -> MaterialTheme.typography.titleLarge
                                        2 -> MaterialTheme.typography.titleMedium
                                        else -> MaterialTheme.typography.titleSmall
                                    }
                                    Text(text = block.text, style = style)
                                }
                                is RenderedMarkdownBlock.Paragraph -> {
                                    Text(text = block.text, style = MaterialTheme.typography.bodyMedium)
                                }
                                is RenderedMarkdownBlock.CodeBlock -> {
                                    Surface(
                                        shape = RoundedCornerShape(8.dp),
                                        color = codeBg,
                                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                                        modifier = Modifier.fillMaxWidth(),
                                    ) {
                                        Column(modifier = Modifier.padding(10.dp)) {
                                            if (block.language.isNotBlank()) {
                                                Text(
                                                    text = block.language.uppercase(),
                                                    style = MaterialTheme.typography.labelSmall,
                                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                    modifier = Modifier.padding(bottom = 4.dp),
                                                )
                                            }
                                            Text(
                                                text = block.code,
                                                fontFamily = FontFamily.Monospace,
                                                fontSize = 12.sp,
                                                lineHeight = 17.sp,
                                                modifier = Modifier
                                                    .fillMaxWidth()
                                                    .horizontalScroll(rememberScrollState()),
                                            )
                                        }
                                    }
                                }
                                is RenderedMarkdownBlock.Quote -> {
                                    Row(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .height(IntrinsicSize.Min),
                                    ) {
                                        Box(
                                            modifier = Modifier
                                                .width(3.dp)
                                                .fillMaxHeight()
                                                .clip(RoundedCornerShape(2.dp))
                                                .background(MaterialTheme.colorScheme.outline),
                                        )
                                        Text(
                                            text = block.text,
                                            style = MaterialTheme.typography.bodyMedium,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            modifier = Modifier.padding(start = 10.dp, top = 2.dp, bottom = 2.dp),
                                        )
                                    }
                                }
                                is RenderedMarkdownBlock.ListItem -> {
                                    Row(
                                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .padding(start = 4.dp),
                                    ) {
                                        Text(
                                            text = block.bullet,
                                            style = MaterialTheme.typography.bodyMedium,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                        Text(
                                            text = block.text,
                                            style = MaterialTheme.typography.bodyMedium,
                                            modifier = Modifier.weight(1f),
                                        )
                                    }
                                }
                                is RenderedMarkdownBlock.Divider -> {
                                    HorizontalDivider(color = MaterialTheme.colorScheme.outline)
                                }
                            }
                        }

                        if (renderedState.truncated) {
                            HorizontalDivider(color = MaterialTheme.colorScheme.outline)
                            Text(
                                text = "Preview truncated at ${MarkdownParser.MAX_PREVIEW_BLOCKS} blocks. Switch to Raw view to see the entire document.",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }
        }
    }
}

private class ScanBudget(var remaining: Int)

private fun boundedIndexOf(text: String, target: Char, startIndex: Int, limit: Int, budget: ScanBudget): Int {
    val end = minOf(text.length, limit)
    var p = startIndex
    while (p < end && budget.remaining > 0) {
        budget.remaining--
        if (text[p] == target) return p
        p++
    }
    return -1
}

private fun boundedIndexOf(text: String, target: String, startIndex: Int, limit: Int, budget: ScanBudget): Int {
    val end = minOf(text.length, limit)
    val len = target.length
    if (len == 0) return startIndex
    var p = startIndex
    while (p + len <= end && budget.remaining > 0) {
        budget.remaining--
        if (text.regionMatches(p, target, 0, len)) return p
        p++
    }
    return -1
}

internal fun buildInlineMarkdown(
    text: String,
    codeBg: Color,
    linkColor: Color,
    maxScanSteps: Int = MarkdownParser.MAX_TOTAL_INLINE_SCAN_STEPS,
    maxLinks: Int = MarkdownParser.MAX_LINKS_PER_BLOCK,
): AnnotatedString = buildAnnotatedString {
    var i = 0
    val n = text.length
    val window = MarkdownParser.MAX_INLINE_SCAN_WINDOW
    val budget = ScanBudget(maxScanSteps)
    var linkCount = 0

    while (i < n) {
        // If total scan budget is exhausted on a pathological input, emit the remaining tail
        // directly as plain text in O(1) slice time so rendering never stalls.
        if (budget.remaining <= 0) {
            append(text.substring(i))
            break
        }
        val scanLimit = i + window

        // Inline code: `code`
        if (text[i] == '`') {
            val end = boundedIndexOf(text, '`', i + 1, scanLimit, budget)
            if (end > i + 1) {
                pushStyle(SpanStyle(fontFamily = FontFamily.Monospace, background = codeBg))
                append(text.substring(i + 1, end))
                pop()
                i = end + 1
                continue
            }
        }

        // Link: [label](url) — bounded scan & span count, supports balanced parens in URLs
        if (text[i] == '[') {
            val closeBracket = boundedIndexOf(text, ']', i + 1, scanLimit, budget)
            if (closeBracket > i + 1 && closeBracket + 1 < n && text[closeBracket + 1] == '(') {
                var depth = 1
                var p = closeBracket + 2
                val urlLimit = minOf(n, closeBracket + 2 + window)
                while (p < urlLimit && depth > 0 && budget.remaining > 0) {
                    budget.remaining--
                    when (text[p]) {
                        '(' -> depth++
                        ')' -> depth--
                    }
                    if (depth > 0) p++
                }
                val closeParen = if (depth == 0) p else -1
                if (closeParen > closeBracket + 2) {
                    val label = text.substring(i + 1, closeBracket)
                    val url = text.substring(closeBracket + 2, closeParen).trim()
                    if (linkCount < maxLinks && MarkdownParser.isSafeLinkUrl(url)) {
                        linkCount++
                        pushLink(
                            LinkAnnotation.Url(
                                url = url,
                                styles = TextLinkStyles(
                                    style = SpanStyle(
                                        color = linkColor,
                                        textDecoration = TextDecoration.Underline,
                                    )
                                ),
                            )
                        )
                        append(label)
                        pop()
                    } else {
                        append(label)
                    }
                    i = closeParen + 1
                    continue
                }
            }
        }

        // Bold: **text** or __text__
        if (i + 1 < n && ((text[i] == '*' && text[i + 1] == '*') || (text[i] == '_' && text[i + 1] == '_'))) {
            val delim = text.substring(i, i + 2)
            val end = boundedIndexOf(text, delim, i + 2, scanLimit, budget)
            if (end > i + 2) {
                pushStyle(SpanStyle(fontWeight = FontWeight.SemiBold))
                append(text.substring(i + 2, end))
                pop()
                i = end + 2
                continue
            }
        }

        // Strikethrough: ~~text~~
        if (i + 1 < n && text[i] == '~' && text[i + 1] == '~') {
            val end = boundedIndexOf(text, "~~", i + 2, scanLimit, budget)
            if (end > i + 2) {
                pushStyle(SpanStyle(textDecoration = TextDecoration.LineThrough))
                append(text.substring(i + 2, end))
                pop()
                i = end + 2
                continue
            }
        }

        // Italic: *text*
        if (text[i] == '*' && (i + 1 < n && text[i + 1] != ' ' && text[i + 1] != '*')) {
            val end = boundedIndexOf(text, '*', i + 1, scanLimit, budget)
            if (end > i + 1) {
                pushStyle(SpanStyle(fontStyle = FontStyle.Italic))
                append(text.substring(i + 1, end))
                pop()
                i = end + 1
                continue
            }
        }

        append(text[i])
        i++
    }
}
