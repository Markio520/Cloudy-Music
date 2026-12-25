package com.markio520.cloudymusic.data.audio

import java.io.IOException
import java.nio.ByteBuffer
import java.nio.channels.FileChannel
import java.nio.charset.Charset
import java.nio.charset.StandardCharsets
import java.util.Locale

/** Bytes at any position of a file. Short at the end, empty past it. */
interface AudioBytes {
    val size: Long
    fun read(position: Long, count: Int): ByteArray
}

class ArrayAudioBytes(private val bytes: ByteArray) : AudioBytes {
    override val size get() = bytes.size.toLong()
    override fun read(position: Long, count: Int): ByteArray {
        if (position !in 0L until size || count <= 0) return ByteArray(0)
        return bytes.copyOfRange(position.toInt(), minOf(size, position + count).toInt())
    }
}

class FileAudioBytes(private val channel: FileChannel) : AudioBytes {
    override val size: Long = channel.size()
    override fun read(position: Long, count: Int): ByteArray {
        val length = minOf(count.toLong(), size - position).coerceAtLeast(0L).toInt()
        if (position < 0 || length == 0) return ByteArray(0)
        val buffer = ByteBuffer.allocate(length)
        while (buffer.hasRemaining()) if (channel.read(buffer, position + buffer.position()) <= 0) break
        return if (buffer.hasRemaining()) buffer.array().copyOf(buffer.position()) else buffer.array()
    }
}

/**
 * Finds the loudness tags by following the structure of the file, stepping over pictures and audio whatever their
 * size. Reads FLAC, Ogg (Vorbis and Opus), ID3v2, MP4 and APEv2, at most [LIMIT] bytes in all.
 */
object ReplayGainReader {
    private const val LIMIT = 2 * 1024 * 1024
    private const val TAG_LIMIT = 1024 * 1024
    private const val UNKNOWN_SCAN = 256 * 1024
    private const val TEXT_LIMIT = 4096

    /** R128 tags aim at −23 LUFS, ReplayGain at the equivalent of −18. */
    private const val R128_OFFSET_DB = 5f

    private val keyValue = Regex(
        "(REPLAYGAIN_(?:TRACK|ALBUM)_(?:GAIN|PEAK))=([+-]?\\d+(?:\\.\\d+)?(?:\\s*dB)?)",
        RegexOption.IGNORE_CASE,
    )

    fun read(source: AudioBytes): ReplayGainInfo {
        val tags = Tags()
        try {
            Scan(source, tags).run()
        } catch (_: IOException) {
            // Damaged or cut off: what was found so far counts.
        }
        return tags.info()
    }

    private class Tags {
        private val found = HashMap<String, String>()

        fun put(name: String, value: String) {
            val key = name.trim().uppercase(Locale.ROOT)
            if (key.startsWith("REPLAYGAIN_") || key.startsWith("R128_")) found.putIfAbsent(key, value.trim().trimEnd('\u0000'))
        }

        fun info() = ReplayGainInfo(
            trackGainDb = gain("REPLAYGAIN_TRACK_GAIN") ?: r128("R128_TRACK_GAIN"),
            trackPeak = peak("REPLAYGAIN_TRACK_PEAK"),
            albumGainDb = gain("REPLAYGAIN_ALBUM_GAIN") ?: r128("R128_ALBUM_GAIN"),
            albumPeak = peak("REPLAYGAIN_ALBUM_PEAK"),
        )

        private fun number(raw: String?): Float? = raw?.replace("dB", "", ignoreCase = true)?.trim()?.toFloatOrNull()?.takeIf { it.isFinite() }
        private fun gain(key: String) = number(found[key])
        private fun peak(key: String) = number(found[key])?.takeIf { it > 0f }
        private fun r128(key: String) = found[key]?.toIntOrNull()?.let { it / 256f + R128_OFFSET_DB }
    }

    private class Scan(private val source: AudioBytes, private val tags: Tags) {
        private var spent = 0

        fun bytes(position: Long, count: Int): ByteArray {
            if (count < 0 || spent + count > LIMIT) throw IOException("limit")
            return source.read(position, count).also { spent += it.size }
        }

        fun exactly(position: Long, count: Int): ByteArray =
            bytes(position, count).also { if (it.size < count) throw IOException("end") }

        fun run() {
            val head = bytes(0L, 12)
            val audio = if (head.starts("ID3")) id3(head) else 0L
            val start = if (audio == 0L) head else bytes(audio, 12)
            when {
                start.starts("fLaC") -> flac(audio + 4)
                start.starts("OggS") -> ogg(audio)
                start.starts("ftyp", 4) -> mp4(0L, source.size, listOf("moov", "udta", "meta", "ilst"))
                head.starts("ID3") || source.size >= 32 && apeFooter() != null -> Unit
                else -> text(bytes(0L, UNKNOWN_SCAN))
            }
            ape()
        }

        private fun text(bytes: ByteArray) {
            for (match in keyValue.findAll(String(bytes, StandardCharsets.ISO_8859_1))) tags.put(match.groupValues[1], match.groupValues[2])
        }

        // ---- ID3v2 ----

        /** Returns where the tag ends. */
        private fun id3(head: ByteArray): Long {
            val version = head[3].toInt()
            val end = 10L + head.syncSafe(6)
            if (version !in 3..4) return end
            var pos = 10L
            if (head[5].toInt() and 0x40 != 0) {
                val size = exactly(pos, 4)
                pos += if (version == 4) size.syncSafe(0) else size.int(0) + 4
            }
            while (pos + 10 <= end) {
                val frame = exactly(pos, 10)
                if (frame[0].toInt() == 0) break
                val size = if (version == 4) frame.syncSafe(4) else frame.int(4)
                pos += 10
                if (size <= 0 || size > end - pos) break
                if (frame.starts("TXXX") && size <= TEXT_LIMIT) userText(exactly(pos, size))
                pos += size
            }
            return end
        }

        private fun userText(frame: ByteArray) {
            val charset: Charset = when (frame[0].toInt()) {
                0 -> StandardCharsets.ISO_8859_1
                1 -> StandardCharsets.UTF_16
                2 -> StandardCharsets.UTF_16BE
                3 -> StandardCharsets.UTF_8
                else -> return
            }
            val step = if (frame[0].toInt() in 1..2) 2 else 1
            val split = (1..frame.size - step).step(step).firstOrNull { i -> (0 until step).all { frame[i + it].toInt() == 0 } } ?: return
            tags.put(String(frame, 1, split - 1, charset), String(frame, split + step, frame.size - split - step, charset))
        }

        // ---- FLAC and Ogg ----

        private fun flac(from: Long) {
            var pos = from
            while (true) {
                val header = exactly(pos, 4)
                val size = header.int(0) and 0xFFFFFF
                if (header[0].toInt() and 0x7F == 4) return comments(bytes(pos + 4, minOf(size, TAG_LIMIT)), 0)
                if (header[0].toInt() and 0x80 != 0) return
                pos += 4 + size
            }
        }

        /** The comments are the second packet and may run over many pages. */
        private fun ogg(from: Long) {
            var pos = from
            var packet = 0
            var collected = ByteArray(0)
            while (packet < 2) {
                val page = exactly(pos, 27)
                if (!page.starts("OggS")) return
                val segments = exactly(pos + 27, page[26].toInt() and 0xFF)
                pos += 27 + segments.size
                var length = 0
                for (segment in segments) {
                    val size = segment.toInt() and 0xFF
                    length += size
                    if (size == 255) continue
                    if (packet == 1) collected += exactly(pos, length)
                    pos += length
                    length = 0
                    if (++packet == 2) break
                }
                if (packet == 1) collected += exactly(pos, length)
                pos += length
            }
            val start = when {
                collected.starts("OpusTags") -> 8
                collected.starts("vorbis", 1) -> 7
                else -> return
            }
            comments(collected, start)
        }

        private fun comments(block: ByteArray, from: Int) {
            if (from + 4 > block.size) return
            val vendor = block.intLe(from)
            if (vendor < 0 || vendor > block.size - from - 8) return
            var pos = from + 4 + vendor + 4
            while (pos + 4 <= block.size) {
                val size = block.intLe(pos)
                pos += 4
                if (size < 0 || size > block.size - pos) return
                if (size <= TEXT_LIMIT) {
                    val entry = String(block, pos, size, StandardCharsets.UTF_8)
                    if ('=' in entry) tags.put(entry.substringBefore('='), entry.substringAfter('='))
                }
                pos += size
            }
        }

        // ---- MP4 ----

        private fun mp4(from: Long, to: Long, path: List<String>) {
            var pos = from
            while (pos + 8 <= to) {
                val header = exactly(pos, 8)
                var body = pos + 8
                val size = when (val short = header.int(0).toLong() and 0xFFFFFFFFL) {
                    0L -> to - pos
                    1L -> exactly(body, 8).let { (it.int(0).toLong() shl 32) or (it.int(4).toLong() and 0xFFFFFFFFL) }.also { body += 8 }
                    else -> short
                }
                val end = pos + size
                if (size < body - pos || end > to) return
                if (path.isEmpty()) {
                    if (header.starts("----", 4) && size <= TEXT_LIMIT) freeform(body, end)
                } else if (header.starts(path.first(), 4)) {
                    return mp4(if (path.first() == "meta") body + 4 else body, end, path.drop(1))
                }
                pos = end
            }
        }

        private fun freeform(from: Long, to: Long) {
            var name = ""
            var pos = from
            while (pos + 8 <= to) {
                val header = exactly(pos, 8)
                val size = header.int(0)
                if (size < 12 || pos + size > to) return
                if (header.starts("name", 4)) name = String(exactly(pos + 12, size - 12), StandardCharsets.UTF_8)
                if (header.starts("data", 4) && size > 16) tags.put(name, String(exactly(pos + 16, size - 16), StandardCharsets.UTF_8))
                pos += size
            }
        }

        // ---- APEv2, at the end or in front of an ID3v1 tag ----

        private fun apeFooter(): Pair<Long, ByteArray>? {
            for (end in longArrayOf(source.size, source.size - 128)) {
                if (end < 32) continue
                val footer = bytes(end - 32, 32)
                if (footer.starts("APETAGEX")) return end - 32 to footer
            }
            return null
        }

        private fun ape() {
            val (footerAt, footer) = apeFooter() ?: return
            var pos = footerAt + 32 - (footer.intLe(12).toLong() and 0xFFFFFFFFL)
            if (pos < 0) return
            repeat(footer.intLe(16).coerceIn(0, 1000)) {
                if (pos + 9 > footerAt) return
                val head = bytes(pos, 8 + 256)
                val size = head.intLe(0)
                val keyEnd = (8 until head.size).firstOrNull { head[it].toInt() == 0 } ?: return
                val valueAt = pos + keyEnd + 1
                if (size < 0 || valueAt + size > footerAt) return
                if (size <= TEXT_LIMIT) {
                    val key = String(head, 8, keyEnd - 8, StandardCharsets.US_ASCII)
                    if (key.startsWith("REPLAYGAIN_", ignoreCase = true)) tags.put(key, String(exactly(valueAt, size), StandardCharsets.UTF_8))
                }
                pos = valueAt + size
            }
        }
    }

    private fun ByteArray.starts(text: String, at: Int = 0): Boolean =
        size >= at + text.length && text.indices.all { this[at + it].toInt() == text[it].code }

    private fun ByteArray.u(at: Int) = this[at].toInt() and 0xFF
    private fun ByteArray.int(at: Int) = (u(at) shl 24) or (u(at + 1) shl 16) or (u(at + 2) shl 8) or u(at + 3)
    private fun ByteArray.intLe(at: Int) = u(at) or (u(at + 1) shl 8) or (u(at + 2) shl 16) or (u(at + 3) shl 24)
    private fun ByteArray.syncSafe(at: Int) =
        ((u(at) and 0x7F) shl 21) or ((u(at + 1) and 0x7F) shl 14) or ((u(at + 2) and 0x7F) shl 7) or (u(at + 3) and 0x7F)
}
