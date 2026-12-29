package com.markio520.cloudymusic.data.local

import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.asFlow
import kotlinx.coroutines.flow.flatMapMerge
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.launch

internal const val SCAN_READERS = 4
internal const val SCAN_BATCH = 50

internal fun observeExternalAudio(
    resolver: android.content.ContentResolver,
    changed: () -> Unit,
): android.database.ContentObserver? {
    val observer = object : android.database.ContentObserver(android.os.Handler(android.os.Looper.getMainLooper())) {
        override fun onChange(selfChange: Boolean) = changed()
    }
    return try {
        resolver.registerContentObserver(android.provider.MediaStore.Audio.Media.EXTERNAL_CONTENT_URI, true, observer)
        observer
    } catch (_: SecurityException) {
        null
    }
}

/** [total] counts the files that have to be opened; the rest is known from the last scan. */
data class ScanProgress(val done: Int, val total: Int)

/** What one source contains, before any file is opened. */
internal class SourceListing(
    val ready: List<TrackItem>,
    val pending: List<PendingFile>,
    val skippedShort: Int,
    val skippedExcluded: Int,
    val filteredUris: Set<String> = emptySet(),
    /** Lyrics files by folder and name without extension, see [sidecarName]. */
    val sidecars: Map<String, Sidecar> = emptyMap(),
    /** The same name for the songs of the system library, by identity. */
    val names: Map<String, String> = emptyMap(),
    /** Where the songs of the system library lie, by identity, see [storagePlace]. */
    val places: Map<String, String> = emptyMap(),
    /** Files of a folder that a CUE sheet may split into songs, see [storagePlace]. */
    val sheetPlaces: Set<String> = emptySet(),
    /** Files of a folder that were left to the system library. */
    val leftToSystem: Int = 0,
)

/** [known] is what can be shown before the file was read, null when that is not enough for a song. */
internal class PendingFile(val known: TrackItem?, val read: suspend () -> FileResult)

internal sealed interface FileResult {
    class Songs(val tracks: List<TrackItem>) : FileResult
    class TooShort(val uri: String) : FileResult

    /** Empty, or without any sound the system or a known container could name. */
    object Broken : FileResult
}

internal class Sidecar(val modifiedMs: Long, val read: () -> String)

internal fun mediaMusicSelection(api: Int): String = if (api >= 31) {
    "is_music != 0 AND (is_recording IS NULL OR is_recording = 0)"
} else "is_music != 0"

/** Preserve the original LRC preference even if a provider returns files in a different order. */
private val lyricFormats = listOf("lrc", "yrc", "srt", "ttml")
internal fun lyricSidecarRank(name: String) = lyricFormats.indexOf(name.substringAfterLast('.', "").lowercase())

internal fun isHiddenScanFolder(path: String) = path.split('/').any { it.startsWith('.') && it != "." }

internal fun excludedTreePath(documentId: String): String {
    val path = if (documentId.startsWith("home:")) "Documents/" + documentId.substringAfter(':') else documentId
    return LibraryManager.normalizeFolderPath(path)
}

/** Name shared by a song and the lyrics file next to it. */
internal fun sidecarName(folder: String, fileName: String): String =
    "${LibraryManager.normalizeFolderPath(folder)}/${fileName.substringBeforeLast('.')}".lowercase()

/**
 * Reads [files] with a few readers at once and hands the results over in groups, so that songs show up
 * while a long scan runs. Cancelling keeps the groups that were handed over.
 */
@OptIn(ExperimentalCoroutinesApi::class)
internal suspend fun readFiles(
    files: List<PendingFile>,
    readers: Int = SCAN_READERS,
    batch: Int = SCAN_BATCH,
    onBatch: suspend (results: List<FileResult>, done: Int) -> Unit,
) {
    val group = ArrayList<FileResult>(batch)
    var done = 0
    files.asFlow()
        .flatMapMerge(readers) { file -> flow { emit(file.read()) }.flowOn(Dispatchers.IO) }
        .collect { result ->
            group += result
            done++
            if (group.size == batch) {
                onBatch(group.toList(), done)
                group.clear()
            }
        }
    if (group.isNotEmpty()) onBatch(group, done)
}

/** Whether this phone can turn [mime] into sound. Sample rate and channels are left out: stated limits are often too low. */
internal fun canDecode(mime: String, decoderTypes: Set<String>): Boolean =
    mime.isBlank() || mime.lowercase() == "audio/raw" || mime.lowercase() in decoderTypes

/** Containers of real audio files that neither the system nor the player opens. */
internal fun unplayableContainer(head: ByteArray): String? {
    fun at(offset: Int, text: String) = head.size >= offset + text.length && text.indices.all { head[offset + it] == text[it].code.toByte() }
    return when {
        at(0, "MAC ") -> "APE"
        at(0, "DSD ") -> "DSF"
        at(0, "FRM8") -> "DFF"
        at(0, "FORM") && (at(8, "AIFF") || at(8, "AIFC")) -> "AIFF"
        head.size >= 4 && head[0] == 0x30.toByte() && head[1] == 0x26.toByte() && head[2] == 0xB2.toByte() && head[3] == 0x75.toByte() -> "WMA"
        else -> null
    }
}

/** How a scan may start: ask first, scan everything, only the chosen folders, or nothing. */
enum class ScanStart { ASK, EVERYTHING, FOLDERS_ONLY, NOTHING }

internal fun scanStart(granted: Boolean, justDenied: Boolean, hasFolders: Boolean): ScanStart = when {
    granted -> ScanStart.EVERYTHING
    !justDenied -> ScanStart.ASK
    hasFolders -> ScanStart.FOLDERS_ONLY
    else -> ScanStart.NOTHING
}

/** One line about a finished scan. */
internal fun scanMessage(result: ManagedScanResult): String {
    val stats = result.config.lastStats ?: return "扫描完成"
    return buildList {
        add("扫描完成，共 ${stats.totalFound} 首")
        if (stats.added > 0) add("新增 ${stats.added} 首")
        if (stats.removed > 0) add("移除 ${stats.removed} 首已删除的")
        if (stats.skippedBroken > 0) add("跳过 ${stats.skippedBroken} 个损坏文件")
        if (stats.unsupported > 0) add("${stats.unsupported} 首这台手机放不了")
        if (result.unreadableFolders > 0) add("${result.unreadableFolders} 个文件夹读取失败")
        if (stats.invalidPermissionCount > 0) add("${stats.invalidPermissionCount} 个文件夹需重新授权")
        if (result.mediaFailed) add("系统媒体库读取失败")
        if (result.noAudioPermission) add("没有音频权限，只扫描了选过的文件夹")
    }.joinToString("，")
}

/** Older MediaStore versions pack disc and track together. Explicit disc tags can contain "2/3". */
internal fun mediaStoreDiscNumber(rawTrack: Int, disc: String?): Int =
    LibraryManager.parseTrackNumber(disc) ?: (rawTrack / 1000).coerceAtLeast(1)

internal fun mediaStoreTrackNumber(rawTrack: Int): Int = rawTrack.coerceAtLeast(0) % 1000

internal fun totalTracksFromTag(tag: String?): Int {
    val number = LibraryManager.parseTrackNumber(tag) ?: return 0
    return tag?.substringAfter('/', "")?.trim()?.toIntOrNull()?.takeIf { it >= number } ?: 0
}

internal fun metadataYear(raw: String?): Int =
    raw?.trim()?.take(4)?.toIntOrNull()?.takeIf { it in 1000..9999 } ?: 0

/** One track of a CUE sheet. [endMs] 0 means up to the end of the file. */
internal data class CueTrack(
    val number: Int, val title: String, val artist: String, val album: String,
    val startMs: Long, val endMs: Long, val albumArtist: String = "", val year: Int = 0,
    val totalTrackCount: Int = 0,
)

/** Tracks by the file they belong to, as the sheet names it. Sheets without usable times give nothing. */
internal fun parseCue(text: String): Map<String, List<CueTrack>> {
    class Draft(val file: String, val number: Int) {
        var title = ""
        var artist = ""
        var start = -1L
        var year = 0
    }
    val drafts = mutableListOf<Draft>()
    var album = ""
    var albumArtist = ""
    var year = 0
    var file = ""
    for (raw in text.removePrefix("\uFEFF").lineSequence()) {
        val line = raw.trim()
        val word = line.substringBefore(' ').uppercase()
        val rest = line.substringAfter(' ', "").trim()
        val value = if (rest.startsWith('"')) rest.drop(1).substringBefore('"') else rest
        val track = drafts.lastOrNull()?.takeIf { it.file == file }
        when (word) {
            "REM" -> if (rest.substringBefore(' ').equals("DATE", ignoreCase = true)) {
                val date = metadataYear(rest.substringAfter(' ').trim().trim('"'))
                if (track == null) year = date else track.year = date
            }
            "FILE" -> file = if (rest.startsWith('"')) value else rest.substringBeforeLast(' ')
            "TRACK" -> if (rest.uppercase().endsWith("AUDIO")) drafts += Draft(file, rest.substringBefore(' ').toIntOrNull() ?: (drafts.size + 1))
            "TITLE" -> if (track == null) album = value else track.title = value
            "PERFORMER" -> if (track == null) albumArtist = value else track.artist = value
            "INDEX" -> if (track != null && rest.substringBefore(' ') == "01") track.start = cueTime(rest.substringAfter(' ')) ?: -1L
        }
    }
    val total = if (drafts.withIndex().all { (index, t) -> t.number == index + 1 }) drafts.size else 0
    return drafts.groupBy { it.file }.mapValues { (_, tracks) ->
        val valid = tracks.isNotEmpty() && tracks.all { it.start >= 0 } && tracks.zipWithNext().all { (a, b) -> a.start < b.start }
        if (!valid) emptyList() else tracks.mapIndexed { i, t ->
            CueTrack(
                t.number, t.title.ifBlank { "音轨 ${t.number}" }, t.artist.ifBlank { albumArtist },
                album, t.start, tracks.getOrNull(i + 1)?.start ?: 0L, albumArtist,
                t.year.takeIf { it > 0 } ?: year, total,
            )
        }
    }.filterValues { it.isNotEmpty() }
}

/** `mm:ss:ff` with 75 frames a second. */
private fun cueTime(text: String): Long? {
    val (minutes, seconds, frames) = text.trim().split(':').map { it.toLongOrNull() ?: return null }.takeIf { it.size == 3 } ?: return null
    return (minutes * 60 + seconds) * 1000 + frames * 1000 / 75
}

/** The songs of one audio file with a CUE sheet. All share the file, each has its own part of it. */
internal fun TrackItem.splitBy(cue: List<CueTrack>): List<TrackItem> = cue.map { part ->
    val end = part.endMs.takeIf { it > 0 } ?: durationMs
    copy(
        identityKey = "$identityKey#${part.number}",
        sourceKey = "$sourceKey#${part.number}",
        title = part.title,
        artist = part.artist.ifBlank { artist },
        album = part.album.ifBlank { album },
        trackNumber = part.number,
        totalTrackCount = part.totalTrackCount,
        albumArtist = part.albumArtist.ifBlank { albumArtist },
        year = part.year.takeIf { it > 0 } ?: year,
        durationMs = (end - part.startMs).coerceAtLeast(0L),
        startMs = part.startMs,
        endMs = part.endMs,
        lyricsText = "",
    )
}

/** Runs one scan at a time. A scan asked for meanwhile follows once, however often it was asked for. */
internal class ScanQueue(
    private val scope: CoroutineScope,
    private val settleMs: Long = 1_000L,
    private val scan: suspend (incremental: Boolean) -> Unit,
) {
    private var running: Job? = null
    private var last: Job? = null
    private var settling: Job? = null
    private var next: Boolean? = null

    val isRunning: Boolean get() = running?.isActive == true

    fun request(incremental: Boolean) {
        next = incremental && next != false
        if (isRunning) return
        val stopped = last
        running = scope.launch {
            stopped?.join()
            while (true) {
                val mode = next ?: break
                next = null
                scan(mode)
            }
        }
        last = running
    }

    /** After a changed rule: several changes in a row give one scan. */
    fun requestSoon() {
        settling?.cancel()
        settling = scope.launch {
            delay(settleMs)
            request(incremental = true)
        }
    }

    fun stop() {
        next = null
        settling?.cancel()
        running?.cancel()
        running = null
    }
}

/** Picture sizes for lists, cards and the player; [requested] null is the original size. */
internal fun artworkSide(requested: Int?): Int = when {
    requested == null || requested > 320 -> 768
    requested > 128 -> 320
    else -> 128
}

internal fun artworkSide(width: Int?, height: Int?): Int = artworkSide(
    if (width == null) height else if (height == null) width else maxOf(width, height),
)

/** A short lifetime allows for media edited outside the app. No files, bitmaps or contexts are retained. */
internal class MissingArtwork(private val now: () -> Long = System::nanoTime) {
    private val misses = LinkedHashMap<String, Long>(64, 0.75f, true)
    @Volatile var generation = 0L
        private set

    @Synchronized fun contains(uri: String): Boolean {
        val at = misses[uri] ?: return false
        if (now() - at < 30_000_000_000L) return true
        misses.remove(uri)
        return false
    }

    @Synchronized fun record(uri: String, started: Long = generation) {
        if (started != generation) return
        misses[uri] = now()
        if (misses.size > 512) misses.remove(misses.keys.first())
    }

    @Synchronized fun clear() {
        generation++
        misses.clear()
    }
}

internal val FOLDER_COVER_NAMES = listOf("cover", "folder", "front")

/** The picture a folder of songs keeps for all of them. */
internal fun isFolderCover(fileName: String): Boolean =
    fileName.substringBeforeLast('.').lowercase() in FOLDER_COVER_NAMES &&
        fileName.substringAfterLast('.', "").lowercase() in setOf("jpg", "jpeg", "png", "webp")

/** A path below the music folder, as other phones and players have it too. */
internal fun musicPath(path: String): String = path
    .replace(Regex("^/storage/(emulated/\\d+|[^/]+)/"), "")
    .trimStart('/')
    .replace(Regex("^Music/", RegexOption.IGNORE_CASE), "")

/** The path in the address of a picked document, `…/document/primary%3AMusic%2F歌.flac`; empty when it has only a number. */
internal fun documentPath(uri: String): String {
    val id = uri.substringBefore('#').substringAfter("/document/", "")
    val path = runCatching { java.net.URLDecoder.decode(id.replace("+", "%2B"), "UTF-8") }.getOrDefault("").substringAfter(':', "")
    return if ('.' in path.substringAfterLast('/')) musicPath(path) else ""
}

/**
 * Where a file lies in the phone's storage, `primary:Music/a.flac` or `1234-abcd:Music/a.flac`. The system
 * library and a chosen folder give the same file different addresses; this is what they share.
 */
internal fun storagePlace(volume: String, path: String): String = "${volume.lowercase()}:${path.trimStart('/')}"

/** The [storagePlace] a document of the phone's storage names in its address, empty for other documents. */
internal fun storagePlace(uri: String): String {
    if (!uri.startsWith("content://com.android.externalstorage.documents/")) return ""
    val id = uri.substringBefore('#').substringAfter("/document/", "")
    val decoded = runCatching { java.net.URLDecoder.decode(id.replace("+", "%2B"), "UTF-8") }.getOrDefault("")
    if (':' !in decoded) return ""
    val volume = decoded.substringBefore(':')
    val path = decoded.substringAfter(':')
    // "home" is how the picker names the Documents folder.
    return if (volume == "home") storagePlace("primary", "Documents/$path") else storagePlace(volume, path)
}

/** The [storagePlace] of a file system path, as the system library gives it before Android 10. */
internal fun filePlace(file: String): String {
    val match = Regex("^/storage/(emulated/\\d+|[^/]+)/(.+)$").find(file) ?: return ""
    val (volume, path) = match.destructured
    return storagePlace(if (volume.startsWith("emulated/")) "primary" else volume, path)
}
