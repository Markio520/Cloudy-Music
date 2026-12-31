package com.markio520.cloudymusic.data.download

import org.json.JSONArray
import org.json.JSONObject
import org.json.JSONTokener
import java.io.File
import java.util.Locale

enum class DownloadStatus(val label: String) {
    QUEUED("等待下载"),
    DOWNLOADING("正在下载"),
    PAUSED("已暂停"),
    COMPLETED("已完成"),
    FAILED("下载失败"),
    ;

    companion object {
        fun fromStorage(raw: String): DownloadStatus =
            entries.firstOrNull { it.name.equals(raw, ignoreCase = true) } ?: PAUSED
    }
}

enum class DownloadQuality(val label: String, val coreQuality: String) {
    HIRES_FIRST("Hi-Res 优先", "hires"),
    LOSSLESS_FIRST("无损优先", "lossless"),
    HIGH_QUALITY("高品质", "high"),
    ;

    companion object {
        fun fromStorage(raw: String): DownloadQuality = when (raw.uppercase(Locale.ROOT)) {
            HIRES_FIRST.name, "HIRES" -> HIRES_FIRST
            HIGH_QUALITY.name, "HIGH", "STANDARD" -> HIGH_QUALITY
            else -> LOSSLESS_FIRST
        }
    }
}

enum class EnqueueOutcome {
    ENQUEUED,
    ALREADY_LOCAL,
    ALREADY_DOWNLOADED,
    ALREADY_IN_QUEUE,
    NOT_DOWNLOADABLE,
    NO_SOURCE,
}

data class DownloadTask(
    val id: String,
    val trackIdentityKey: String,
    val title: String,
    val artist: String,
    val album: String = "",
    val coverUri: String = "",
    val durationMs: Long = 0L,
    val sourceId: String = "",
    val sourceKey: String = "",
    val rawSourceJson: String = "",
    val quality: DownloadQuality = DownloadQuality.LOSSLESS_FIRST,
    val format: String = "",
    val status: DownloadStatus = DownloadStatus.QUEUED,
    val downloadedBytes: Long = 0L,
    val totalBytes: Long = 0L,
    val progress: Float = 0f,
    val speedBytesPerSec: Long = 0L,
    val resumable: Boolean = true,
    val errorMessage: String = "",
    val targetUri: String = "",
    val targetDisplayPath: String = "",
    val localFileName: String = "",
    val resolvedUrl: String = "",
    val sourceName: String = "",
    val lyricsSaved: Boolean = false,
    val lyricsUri: String = "",
    val createdAt: Long = System.currentTimeMillis(),
    val updatedAt: Long = System.currentTimeMillis(),
    val completedAt: Long = 0L,
    /** Length and ETag / Last-Modified of the remote file the partial data came from. */
    val partTotalBytes: Long = 0L,
    val partValidator: String = "",
    /** Only library cleanup can be retried. The former path may already name a different file. */
    val fileRemoved: Boolean = false,
) {
    internal val hasCompletedFile: Boolean get() = status == DownloadStatus.COMPLETED && !fileRemoved
    val isActive: Boolean
        get() = status == DownloadStatus.QUEUED ||
            status == DownloadStatus.DOWNLOADING ||
            status == DownloadStatus.PAUSED

    val qualityBadge: String
        get() {
            // Before validation the source's advertised format is only a hint.
            if (status != DownloadStatus.COMPLETED) {
                return if (quality == DownloadQuality.HIGH_QUALITY) "高品质优先" else quality.label
            }
            return when (val fmt = format.trim().uppercase(Locale.ROOT)) {
                "FLAC", "WAV", "ALAC", "APE", "DSD", "DFF", "DSF", "MP3", "AAC",
                "M4A", "OGG", "OPUS", "WMA", "AIFF", "MP4", "WEBM" -> fmt
                else -> "未核验"
            }
        }

    fun toJson(): JSONObject = JSONObject().apply {
        put("id", id)
        put("trackIdentityKey", trackIdentityKey)
        put("title", title)
        put("artist", artist)
        put("album", album)
        put("coverUri", coverUri)
        put("durationMs", durationMs)
        put("sourceId", sourceId)
        put("sourceKey", sourceKey)
        put("rawSourceJson", rawSourceJson)
        put("quality", quality.name)
        put("format", format)
        put("status", status.name)
        put("downloadedBytes", downloadedBytes)
        put("totalBytes", totalBytes)
        put("progress", progress.toDouble())
        put("speedBytesPerSec", speedBytesPerSec)
        put("resumable", resumable)
        put("errorMessage", errorMessage)
        put("targetUri", targetUri)
        put("targetDisplayPath", targetDisplayPath)
        put("localFileName", localFileName)
        // Expiring signed stream URLs must not be persisted or reused after restart.
        put("sourceName", sourceName)
        put("lyricsSaved", lyricsSaved)
        put("lyricsUri", lyricsUri)
        put("createdAt", createdAt)
        put("updatedAt", updatedAt)
        put("completedAt", completedAt)
        put("partTotalBytes", partTotalBytes)
        put("partValidator", partValidator)
        if (fileRemoved) put("fileRemoved", true)
    }

    companion object {
        fun fromJson(obj: JSONObject): DownloadTask? {
            val id = obj.optString("id", "").trim()
            val trackKey = obj.optString("trackIdentityKey", "").trim()
            val title = obj.optString("title", "").trim()
            if (id.isEmpty() || trackKey.isEmpty() || title.isEmpty()) return null
            return DownloadTask(
                id = id,
                trackIdentityKey = trackKey,
                title = title,
                artist = obj.optString("artist", com.markio520.cloudymusic.model.UNKNOWN_ARTIST),
                album = obj.optString("album", ""),
                coverUri = obj.optString("coverUri", ""),
                durationMs = obj.optLong("durationMs", 0L),
                sourceId = obj.optString("sourceId", ""),
                sourceKey = obj.optString("sourceKey", ""),
                rawSourceJson = obj.optString("rawSourceJson", ""),
                quality = DownloadQuality.fromStorage(obj.optString("quality", DownloadQuality.LOSSLESS_FIRST.name)),
                format = obj.optString("format", ""),
                status = DownloadStatus.fromStorage(obj.optString("status", DownloadStatus.PAUSED.name)),
                downloadedBytes = obj.optLong("downloadedBytes", 0L).coerceAtLeast(0L),
                totalBytes = obj.optLong("totalBytes", 0L).coerceAtLeast(0L),
                progress = obj.optDouble("progress", 0.0).toFloat().coerceIn(0f, 1f),
                speedBytesPerSec = obj.optLong("speedBytesPerSec", 0L).coerceAtLeast(0L),
                resumable = obj.optBoolean("resumable", true),
                errorMessage = obj.optString("errorMessage", ""),
                targetUri = obj.optString("targetUri", ""),
                targetDisplayPath = obj.optString("targetDisplayPath", ""),
                localFileName = obj.optString("localFileName", ""),
                resolvedUrl = "",
                sourceName = obj.optString("sourceName", ""),
                lyricsSaved = obj.optBoolean("lyricsSaved", false),
                lyricsUri = obj.optString("lyricsUri", ""),
                createdAt = obj.optLong("createdAt", System.currentTimeMillis()),
                updatedAt = obj.optLong("updatedAt", System.currentTimeMillis()),
                completedAt = obj.optLong("completedAt", 0L),
                partTotalBytes = obj.optLong("partTotalBytes", 0L),
                partValidator = obj.optString("partValidator", ""),
                fileRemoved = obj.optBoolean("fileRemoved", false),
            )
        }
    }
}

data class EnqueueSingleResult(
    val accepted: Boolean,
    val task: DownloadTask? = null,
    val outcome: EnqueueOutcome,
    val message: String,
)

data class BatchEnqueueSummary(
    val enqueuedCount: Int = 0,
    val skippedDownloadedCount: Int = 0,
    val skippedQueuedCount: Int = 0,
    val skippedLocalCount: Int = 0,
    val skippedNotDownloadableCount: Int = 0,
    val totalRequested: Int = 0,
    /** Tasks this call put in the list. */
    val enqueuedIds: Set<String> = emptySet(),
) {
    fun toUserMessage(): String {
        val parts = mutableListOf<String>()
        if (enqueuedCount > 0) parts.add("已加入下载 $enqueuedCount 首")
        if (skippedDownloadedCount > 0) parts.add("已下载跳过 $skippedDownloadedCount 首")
        if (skippedQueuedCount > 0) parts.add("排队中跳过 $skippedQueuedCount 首")
        if (skippedLocalCount > 0) parts.add("本地曲目 $skippedLocalCount 首")
        if (skippedNotDownloadableCount > 0) parts.add("不可下载 $skippedNotDownloadableCount 首")
        return if (parts.isEmpty()) "没有可下载的曲目" else parts.joinToString("，")
    }
}

data class DownloadSettings(
    val wifiOnly: Boolean = true,
    val quality: DownloadQuality = DownloadQuality.LOSSLESS_FIRST,
    val downloadTreeUri: String = "",
    val downloadDirLabel: String = "系统音乐目录 / Cloudy",
)

data class CacheStats(
    val coverCacheBytes: Long = 0L,
    val playbackTempCacheBytes: Long = 0L,
    val totalCacheBytes: Long = 0L,
    val maxCacheMb: Int = 512,
    /** Not cache and not in the total: pictures of downloaded songs and backgrounds the user chose. */
    val offlineCoverBytes: Long = 0L,
    val backgroundBytes: Long = 0L,
    /** Part of playbackTempCacheBytes. Temporary download files are not subject to this limit. */
    val streamCacheBytes: Long = 0L,
    val maxStreamCacheMb: Int = 512,
    val backupBytes: Long = 0L,
    /** Included in playbackTempCacheBytes. Files referenced by the library or player are retained. */
    val externalAudioBytes: Long = 0L,
) {
    val maxCacheBytes: Long
        get() = (maxCacheMb.coerceAtLeast(1).toLong() + maxStreamCacheMb.coerceAtLeast(1)) * 1024L * 1024L

    val usageRatio: Float
        get() = (totalCacheBytes.toFloat() / maxCacheBytes.toFloat()).coerceIn(0f, 1f)
}

data class MobileDataPromptState(
    val visible: Boolean = false,
    val pendingTaskCount: Int = 0,
)

data class LocalHeaderValidation(
    val valid: Boolean,
    val format: String,
    val reason: String,
)

/**
 * Fast local audio magic-byte validation to reject HTML/JSON/XML error pages and tiny files.
 */
object AudioHeaderValidator {
    const val MIN_VALID_AUDIO_BYTES = 1024L

    fun validateBytes(header: ByteArray, fileSizeBytes: Long): LocalHeaderValidation {
        if (fileSizeBytes < MIN_VALID_AUDIO_BYTES) {
            return LocalHeaderValidation(
                valid = false,
                format = "",
                reason = "文件过小（${fileSizeBytes} B），疑似无效或残缺音频",
            )
        }
        if (header.size < 4) {
            return LocalHeaderValidation(
                valid = false,
                format = "",
                reason = "音频文件头长度不足",
            )
        }

        val textHead = header.toString(Charsets.UTF_8).trimStart('\uFEFF', ' ', '\t', '\r', '\n')
        val lowerHead = textHead.lowercase(Locale.ROOT)
        if (
            lowerHead.startsWith("<!doctype") ||
            lowerHead.startsWith("<html") ||
            lowerHead.startsWith("<head") ||
            lowerHead.startsWith("<body") ||
            lowerHead.startsWith("<script")
        ) {
            return LocalHeaderValidation(false, "", "返回内容为 HTML 错误页，非音频文件")
        }
        if (lowerHead.startsWith("<?xml") || lowerHead.startsWith("<error") || lowerHead.startsWith("<response")) {
            return LocalHeaderValidation(false, "", "返回内容为 XML 错误响应，非音频文件")
        }
        if (textHead.startsWith("{") || textHead.startsWith("[")) {
            return LocalHeaderValidation(false, "", "返回内容为 JSON 错误响应，非音频文件")
        }

        // FLAC: "fLaC"
        if (header[0] == 0x66.toByte() && header[1] == 0x4C.toByte() &&
            header[2] == 0x61.toByte() && header[3] == 0x43.toByte()
        ) {
            return LocalHeaderValidation(true, "FLAC", "")
        }

        // WAV: "RIFF"...."WAVE"
        if (header.size >= 12 &&
            header[0] == 0x52.toByte() && header[1] == 0x49.toByte() &&
            header[2] == 0x46.toByte() && header[3] == 0x46.toByte() &&
            header[8] == 0x57.toByte() && header[9] == 0x41.toByte() &&
            header[10] == 0x56.toByte() && header[11] == 0x45.toByte()
        ) {
            return LocalHeaderValidation(true, "WAV", "")
        }

        // OGG: "OggS"
        if (header[0] == 0x4F.toByte() && header[1] == 0x67.toByte() &&
            header[2] == 0x67.toByte() && header[3] == 0x53.toByte()
        ) {
            return LocalHeaderValidation(true, "OGG", "")
        }

        // MP3 with ID3v2 tag: "ID3"
        if (header[0] == 0x49.toByte() && header[1] == 0x44.toByte() && header[2] == 0x33.toByte()) {
            return LocalHeaderValidation(true, "MP3", "")
        }

        // M4A / MP4 / ALAC container: bytes 4..7 == "ftyp"
        if (header.size >= 8 &&
            header[4] == 0x66.toByte() && header[5] == 0x74.toByte() &&
            header[6] == 0x79.toByte() && header[7] == 0x70.toByte()
        ) {
            return LocalHeaderValidation(true, "M4A", "")
        }

        // APE: "MAC "
        if (header[0] == 0x4D.toByte() && header[1] == 0x41.toByte() &&
            header[2] == 0x43.toByte() && header[3] == 0x20.toByte()
        ) {
            return LocalHeaderValidation(true, "APE", "")
        }

        // AIFF: "FORM"...."AIFF"/"AIFC"
        if (header.size >= 12 &&
            header[0] == 0x46.toByte() && header[1] == 0x4F.toByte() &&
            header[2] == 0x52.toByte() && header[3] == 0x4D.toByte() &&
            header[8] == 0x41.toByte() && header[9] == 0x49.toByte() &&
            header[10] == 0x46.toByte() && (header[11] == 0x46.toByte() || header[11] == 0x43.toByte())
        ) {
            return LocalHeaderValidation(true, "AIFF", "")
        }

        // DSF: "DSD " / DFF: "FRM8"
        if ((header[0] == 0x44.toByte() && header[1] == 0x53.toByte() &&
                header[2] == 0x44.toByte() && header[3] == 0x20.toByte()) ||
            (header[0] == 0x46.toByte() && header[1] == 0x52.toByte() &&
                header[2] == 0x4D.toByte() && header[3] == 0x38.toByte())
        ) {
            return LocalHeaderValidation(true, "DSD", "")
        }

        // Matroska / WebM audio (EBML)
        if (header[0] == 0x1A.toByte() && header[1] == 0x45.toByte() &&
            header[2] == 0xDF.toByte() && header[3] == 0xA3.toByte()
        ) {
            return LocalHeaderValidation(true, "WEBM", "")
        }

        // Raw ADTS AAC or MPEG Audio frame sync (0xFF Ex / 0xFF Fx)
        val b0 = header[0].toInt() and 0xFF
        val b1 = header[1].toInt() and 0xFF
        if (b0 == 0xFF && (b1 and 0xE0) == 0xE0) {
            val layer = (b1 shr 1) and 0x03
            if (layer == 0x00 && (b1 and 0xF6) == 0xF0) {
                return LocalHeaderValidation(true, "AAC", "")
            }
            if (layer != 0x00) {
                return LocalHeaderValidation(true, "MP3", "")
            }
        }

        return LocalHeaderValidation(
            valid = false,
            format = "",
            reason = "未识别的音频文件头，已拦截保存",
        )
    }
}

/**
 * Filename sanitization and conflict numbering (`name (1).ext`, `name (2).ext`).
 */
object DownloadFileNameHelper {
    private val ILLEGAL_CHARS = Regex("""[\\/:*?"<>|\u0000-\u001F]""")
    private val MULTI_SPACE = Regex("""\s+""")

    fun sanitizeSegment(raw: String): String {
        val cleaned = raw
            .replace(ILLEGAL_CHARS, "_")
            .replace(MULTI_SPACE, " ")
            .trim()
            .trim('.')
        return cleaned
    }

    fun normalizeExtension(ext: String): String {
        val clean = ext.trim().trimStart('.').lowercase(Locale.ROOT)
        return when (clean) {
            "flac", "wav", "mp3", "m4a", "aac", "ogg", "opus", "alac", "ape", "aiff", "dsf", "dff", "webm" -> clean
            "mpeg", "mpga" -> "mp3"
            "mp4" -> "m4a"
            else -> "mp3"
        }
    }

    fun sanitizeFileName(title: String, artist: String, ext: String): String {
        val safeTitle = sanitizeSegment(title).ifBlank { "未知曲目" }
        val safeArtist = sanitizeSegment(artist)
        val safeExt = normalizeExtension(ext)
        val room = stemBytes(".$safeExt", RESERVED_NUMBER)
        val fittedTitle = fitBytes(safeTitle, room)
        // A long list of artists gives way first, so the title stays complete.
        val fittedArtist = fitBytes(safeArtist, room - fittedTitle.utf8Size() - ARTIST_SEPARATOR.length)
        return (if (fittedArtist.isNotBlank()) "$fittedArtist$ARTIST_SEPARATOR$fittedTitle" else fittedTitle) + ".$safeExt"
    }

    /** Whether a created document still ends like the requested [wanted] name. */
    fun keepsExtension(wanted: String, actual: String?): Boolean =
        actual == null || actual.endsWith(wanted.substring(wanted.lastIndexOf('.')), ignoreCase = true)

    /** Bytes left for the name itself. The lyrics file next to the song has to fit as well. */
    private fun stemBytes(ext: String, number: String): Int =
        MAX_NAME_BYTES - number.length - maxOf(ext.utf8Size(), ".lrc".length)

    /** Cuts between complete characters as seen by the reader, a combined emoji is never split. */
    private fun fitBytes(text: String, maxBytes: Int): String {
        if (text.utf8Size() <= maxBytes) return text
        val kept = StringBuilder()
        var size = 0
        for (character in COMPLETE_CHARACTER.findAll(text)) {
            size += character.value.utf8Size()
            if (size > maxBytes) break
            kept.append(character.value)
        }
        return kept.toString().trimEnd(' ', '.')
    }

    private fun String.utf8Size() = toByteArray(Charsets.UTF_8).size

    private const val ARTIST_SEPARATOR = " - "
    private const val RESERVED_NUMBER = " (9999)"
    private const val MAX_NAME_BYTES = 255
    private val COMPLETE_CHARACTER = Regex("\\X", RegexOption.DOT_MATCHES_ALL)

    fun resolveConflictName(desiredFileName: String, existingNames: Set<String>): String {
        val normalizedExisting = existingNames.mapTo(HashSet()) { it.lowercase(Locale.ROOT) }
        val dotIdx = desiredFileName.lastIndexOf('.')
        val stem = if (dotIdx > 0) desiredFileName.substring(0, dotIdx) else desiredFileName
        val ext = if (dotIdx > 0) desiredFileName.substring(dotIdx) else ""
        fun numbered(number: String) = fitBytes(stem, stemBytes(ext, number)) + number + ext
        var index = 0
        while (index < 10_000) {
            val candidate = numbered(if (index == 0) "" else " ($index)")
            if (candidate.lowercase(Locale.ROOT) !in normalizedExisting) {
                return candidate
            }
            index++
        }
        return numbered(" (${System.currentTimeMillis()})")
    }

    fun mimeTypeForExtension(ext: String): String = when (normalizeExtension(ext)) {
        "flac" -> "audio/flac"
        "wav" -> "audio/wav"
        "m4a", "alac" -> "audio/mp4"
        "aac" -> "audio/aac"
        "ogg", "opus" -> "audio/ogg"
        "webm" -> "audio/webm"
        else -> "audio/mpeg"
    }
}

/**
 * Pure JSON codec and restart recovery rules for download tasks.
 */
object DownloadStateCodec {
    fun encodeTasks(tasks: List<DownloadTask>): String {
        val arr = JSONArray()
        for (task in tasks) {
            arr.put(task.toJson())
        }
        return arr.toString()
    }

    fun decodeTasks(raw: String): List<DownloadTask> = decodeSnapshot(raw)?.tasks.orEmpty()

    internal data class Snapshot(val tasks: List<DownloadTask>, val complete: Boolean)

    /** A valid empty array is authoritative. A damaged document must not trigger orphan cleanup. */
    internal fun decodeSnapshot(raw: String): Snapshot? {
        if (raw.isBlank()) return null
        return runCatching {
            val input = JSONTokener(raw)
            val arr = JSONArray(input)
            val tasks = buildList<DownloadTask>(arr.length()) {
                for (i in 0 until arr.length()) {
                    val obj = arr.optJSONObject(i) ?: continue
                    DownloadTask.fromJson(obj)?.let { add(it) }
                }
            }
            Snapshot(tasks, tasks.size == arr.length() && input.nextClean() == '\u0000')
        }.getOrNull()
    }

    /**
     * A download that was running when the process ended waits in the queue again and continues
     * from its saved part. Only the user pauses downloads.
     */
    fun restoreTasksAfterRestart(tasks: List<DownloadTask>): List<DownloadTask> = tasks.map { task ->
        when (task.status) {
            DownloadStatus.DOWNLOADING -> task.copy(
                status = DownloadStatus.QUEUED,
                resolvedUrl = "",
                speedBytesPerSec = 0L,
            )
            DownloadStatus.QUEUED, DownloadStatus.PAUSED -> task.copy(
                speedBytesPerSec = 0L,
            )
            else -> task
        }
    }
}

/**
 * Strict boundary enforcement between app cache directories and user download/local music directories.
 */
object CacheDirectoryPolicy {
    const val COVER_CACHE_DIR = "image_cache"
    const val DOWNLOAD_TMP_DIR = "download_tmp"
    const val PLAYBACK_TMP_DIR = "playback_cache"

    fun isInsideCacheRoot(target: File, cacheRoot: File): Boolean {
        val rootPath = runCatching { cacheRoot.canonicalPath }.getOrNull() ?: return false
        val targetPath = runCatching { target.canonicalPath }.getOrNull() ?: return false
        if (targetPath == rootPath) return false
        val prefix = if (rootPath.endsWith(File.separator)) rootPath else rootPath + File.separator
        return targetPath.startsWith(prefix)
    }

    fun calculateDirectorySize(dir: File): Long {
        if (!dir.exists()) return 0L
        if (dir.isFile) return dir.length().coerceAtLeast(0L)
        var total = 0L
        val stack = ArrayDeque<File>()
        stack.add(dir)
        while (stack.isNotEmpty()) {
            val current = stack.removeLast()
            val children = current.listFiles() ?: continue
            for (child in children) {
                if (child.isDirectory) {
                    stack.add(child)
                } else {
                    total += child.length().coerceAtLeast(0L)
                }
            }
        }
        return total
    }

    /**
     * Clears files strictly inside [targetDir] only if [targetDir] is verified to reside inside [cacheRoot].
     * Never deletes files in [protectedFileNames] (e.g. currently active `.part` files) or outside [cacheRoot].
     */
    fun clearDirContentsSafely(
        targetDir: File,
        cacheRoot: File,
        protectedFileNames: Set<String> = emptySet(),
    ): Long {
        if (!isInsideCacheRoot(targetDir, cacheRoot)) return 0L
        if (!targetDir.exists() || !targetDir.isDirectory) return 0L
        var freed = 0L
        val children = targetDir.listFiles() ?: return 0L
        for (child in children) {
            if (child.name in protectedFileNames) continue
            if (child.isDirectory) {
                freed += clearDirContentsSafely(child, cacheRoot, protectedFileNames)
                if (child.listFiles().isNullOrEmpty()) {
                    child.delete()
                }
            } else {
                val size = child.length().coerceAtLeast(0L)
                if (child.delete()) {
                    freed += size
                }
            }
        }
        return freed
    }
}

fun formatByteSize(bytes: Long): String {
    val safe = bytes.coerceAtLeast(0L)
    return when {
        safe >= 1024L * 1024L * 1024L -> String.format(Locale.US, "%.2f GB", safe / (1024.0 * 1024.0 * 1024.0))
        safe >= 1024L * 1024L -> String.format(Locale.US, "%.1f MB", safe / (1024.0 * 1024.0))
        safe >= 1024L -> String.format(Locale.US, "%.0f KB", safe / 1024.0)
        else -> "$safe B"
    }
}

fun formatTransferSpeed(bytesPerSec: Long): String {
    if (bytesPerSec <= 0L) return ""
    return "${formatByteSize(bytesPerSec)}/s"
}

/** Files are named after their task. [used] are the file names songs refer to. */
internal fun orphanCovers(names: List<String>, used: Set<String>, taskIds: Set<String>): List<String> =
    names.filter { it !in used && it.substringBefore('.') !in taskIds }
