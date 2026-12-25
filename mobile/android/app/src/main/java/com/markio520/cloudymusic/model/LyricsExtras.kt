package com.markio520.cloudymusic.model

import com.markio520.cloudymusic.core.LyricLine

/** Colour of the line sung on the player page. */
enum class LyricColor(val label: String, val argb: Long) {
    WHITE("白色", 0xFFFFFFFF),
    PINK("粉色", 0xFFFF9AA2),
    YELLOW("暖黄", 0xFFFFD76E),
    BLUE("浅蓝", 0xFF93D6FF),
    ;

    companion object {
        fun fromStorage(raw: String): LyricColor = entries.firstOrNull { it.name == raw } ?: WHITE
    }
}

// The same names as the desktop's (internal/lyrics/lyrics.go).
private val CREDIT_NAMES = listOf(
    "作词", "作曲", "编曲", "制作", "监制", "混音", "录音", "母带", "和声", "吉他", "贝斯", "鼓", "键盘", "弦乐", "出品", "发行",
    "OP", "SP", "词", "曲", "Lyrics", "Music", "Composer", "Arranger", "Producer",
)

/** Whether a line names who made the song, as "作词 : 林夕", rather than being sung. */
internal fun isCreditLine(text: String): Boolean {
    val colon = text.indexOfFirst { it == ':' || it == '：' }
    if (colon <= 0 || colon > 12) return false
    val head = text.substring(0, colon).trim()
    // A name of one character, as 词, is the whole of the head.
    return CREDIT_NAMES.any { head == it || it.length > 1 && head.startsWith(it) }
}

/** [lines] without their credits. Lyrics that are only credits stay as they are: better than none. */
internal fun withoutCredits(lines: List<LyricLine>): List<LyricLine> =
    lines.filterNot { isCreditLine(it.text) }.ifEmpty { lines }

/**
 * Standard `.lrc` text of [lines], with the listener's [offsetMs] applied so it matches what was heard.
 * A translation follows its line under the same time. Lyrics without times stay plain text.
 */
internal fun lyricsToLrc(lines: List<LyricLine>, plain: Boolean, offsetMs: Long, title: String, artist: String): String = buildString {
    if (!plain) {
        if (title.isNotBlank()) append("[ti:").append(title).append("]\n")
        if (artist.isNotBlank()) append("[ar:").append(artist).append("]\n")
    }
    for (line in lines) {
        val stamp = if (plain) "" else {
            val at = (line.startMs - offsetMs).coerceAtLeast(0L)
            "[%02d:%02d.%02d]".format(java.util.Locale.ROOT, at / 60_000, at / 1000 % 60, at % 1000 / 10)
        }
        append(stamp).append(line.text).append('\n')
        if (line.translation.isNotBlank()) append(stamp).append(line.translation).append('\n')
    }
}
