package com.markio520.cloudymusic.data.docs

import android.content.Context
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.util.concurrent.ConcurrentHashMap

/** A block of a bundled document, ready to be laid out by the 关于 sub-pages. */
sealed interface DocBlock {
    data class Heading(val level: Int, val text: String) : DocBlock
    /** Inline `**bold**` spans are kept as markers for the renderer; links are reduced to their text. */
    data class Paragraph(val text: String) : DocBlock
    data class ListItem(val marker: String, val text: String) : DocBlock
    data class Table(val header: List<String>, val rows: List<List<String>>) : DocBlock
}

/** Small Markdown subset used by docs/legal, docs/credits.md and the changelog: no HTML, no nesting. */
object DocText {
    private val LINK = Regex("""\[([^\]]+)]\(([^)]*)\)""")
    private val CODE = Regex("`([^`]*)`")
    private val ORDERED = Regex("""^(\d+)[.)]\s+(.*)$""")
    private val BULLET = Regex("""^[-*+]\s+(.*)$""")
    private val HEADING = Regex("""^(#{1,6})\s+(.*)$""")
    private val FENCE = Regex("""^(```|~~~)""")

    fun inline(text: String): String = text
        .replace(LINK) { it.groupValues[1] }
        .replace(CODE) { it.groupValues[1] }
        .replace(Regex("\\s+"), " ")
        .trim()

    fun parseMarkdown(source: String): List<DocBlock> {
        val out = ArrayList<DocBlock>()
        val para = StringBuilder()
        var inFence = false
        var item: Pair<String, StringBuilder>? = null
        var tableLines = ArrayList<String>()

        fun flushPara() {
            if (para.isNotBlank()) out += DocBlock.Paragraph(inline(para.toString()))
            para.setLength(0)
        }
        fun flushItem() {
            item?.let { (marker, text) -> out += DocBlock.ListItem(marker, inline(text.toString())) }
            item = null
        }
        fun flushTable() {
            if (tableLines.isEmpty()) return
            val cells = tableLines
                .map { line -> line.trim().removePrefix("|").removeSuffix("|").split("|").map { inline(it) } }
                .filterNot { row -> row.all { it.matches(Regex("^:?-{2,}:?$")) } }
            if (cells.isNotEmpty()) out += DocBlock.Table(cells.first(), cells.drop(1))
            tableLines = ArrayList()
        }
        fun flushAll() {
            flushPara()
            flushItem()
            flushTable()
        }

        for (raw in source.replace("\r\n", "\n").lines()) {
            val line = raw.trimEnd()
            if (FENCE.containsMatchIn(line.trimStart())) {
                // Fenced text (licence texts in credits.md) is shown as reflowed paragraphs.
                flushAll()
                inFence = !inFence
                continue
            }
            if (inFence) {
                if (line.isBlank()) flushPara() else para.append(line.trim()).append(' ')
                continue
            }
            val trimmed = line.trim()
            when {
                trimmed.isEmpty() -> flushAll()
                trimmed.startsWith("|") -> {
                    flushPara()
                    flushItem()
                    tableLines += trimmed
                }
                HEADING.matches(trimmed) -> {
                    flushAll()
                    val m = HEADING.find(trimmed)!!
                    out += DocBlock.Heading(m.groupValues[1].length, inline(m.groupValues[2]))
                }
                BULLET.matches(trimmed) && !line.startsWith("    ") -> {
                    flushAll()
                    item = "•" to StringBuilder(BULLET.find(trimmed)!!.groupValues[1]).append(' ')
                }
                ORDERED.matches(trimmed) -> {
                    flushAll()
                    val m = ORDERED.find(trimmed)!!
                    item = "${m.groupValues[1]}." to StringBuilder(m.groupValues[2]).append(' ')
                }
                item != null -> item!!.second.append(trimmed).append(' ')
                else -> {
                    flushTable()
                    para.append(trimmed).append(' ')
                }
            }
        }
        flushAll()
        return out
    }

    /** Plain text (LICENSE): blank-line separated paragraphs, hard line breaks joined. */
    fun reflowPlain(source: String): List<String> = source.replace("\r\n", "\n")
        .split(Regex("\n\\s*\n"))
        .map { it.replace(Regex("\\s+"), " ").trim() }
        .filter { it.isNotEmpty() }
}

data class ChangelogEntry(val version: String, val items: List<String>)

object Changelog {
    /** `## 1.0.0` sections followed by `- item` bullets; anything else is ignored. */
    fun parse(source: String): List<ChangelogEntry> {
        val entries = ArrayList<ChangelogEntry>()
        var version: String? = null
        var items = ArrayList<String>()
        fun flush() {
            version?.let { entries += ChangelogEntry(it, items) }
            items = ArrayList()
        }
        for (line in source.lines().map { it.trim() }) {
            when {
                line.startsWith("## ") -> {
                    flush()
                    version = line.removePrefix("## ").trim()
                }
                version != null && (line.startsWith("- ") || line.startsWith("* ")) -> items += DocText.inline(line.drop(2))
            }
        }
        flush()
        return entries
    }
}

/** Documents bundled by the `bundleDocs` Gradle task (single sources: LICENSE, docs/credits.md, docs/legal, docs/mobile). */
enum class BundledDoc(val assetPath: String) {
    LICENSE("licenses/LICENSE.txt"),
    CREDITS("licenses/credits.md"),
    PRIVACY("legal/privacy.md"),
    TERMS("legal/terms.md"),
    CHANGELOG("changelog.md"),
}

object BundledDocs {
    private val cache = ConcurrentHashMap<BundledDoc, String>()

    suspend fun read(context: Context, doc: BundledDoc): String = cache[doc] ?: withContext(Dispatchers.IO) {
        runCatching { context.assets.open(doc.assetPath).bufferedReader().use { it.readText() } }
            .getOrDefault("")
            .also { if (it.isNotEmpty()) cache[doc] = it }
    }
}
