package com.markio520.cloudymusic.data.local

import android.content.Context
import android.media.AudioFormat
import android.media.MediaExtractor
import android.media.MediaFormat
import android.media.MediaMetadataRetriever
import android.net.Uri
import android.os.Build
import android.provider.MediaStore
import android.provider.OpenableColumns
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import java.net.URLDecoder
import com.markio520.cloudymusic.data.discovery.SearchNormalizer
import com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine
import java.text.CollationKey
import java.text.Collator
import java.util.Locale
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

// =============================================================================
// L01 文件夹浏览
// =============================================================================

data class FolderNode(
    val path: String,
    val name: String,
    val parentPath: String,
    val trackCount: Int,
    val subFolders: List<FolderNode>,
    val tracks: List<TrackItem>,
)

// =============================================================================
// L02 扫描管理
// =============================================================================

data class ScanFolderEntry(
    val uri: String,
    val displayName: String,
    val enabled: Boolean = true,
    val permissionValid: Boolean = true,
    val trackCount: Int = 0,
)

data class ScanResultStats(
    val scannedAt: Long = 0L,
    val totalFound: Int = 0,
    val added: Int = 0,
    val updated: Int = 0,
    val skippedShort: Int = 0,
    val skippedExcluded: Int = 0,
    val invalidPermissionCount: Int = 0,
    val removed: Int = 0,
    val skippedBroken: Int = 0,
    val unsupported: Int = 0,
)

data class ScanConfig(
    val folders: List<ScanFolderEntry> = emptyList(),
    val excludedFolders: Set<String> = emptySet(),
    val minDurationSec: Int = LibraryManager.DEFAULT_MIN_DURATION_SEC,
    val lastStats: ScanResultStats? = null,
    val minFileSizeKb: Int = 0,
)

data class ScanFilterResult(
    val accepted: List<TrackItem>,
    val skippedShort: Int,
    val skippedExcluded: Int,
    val filteredUris: Set<String> = emptySet(),
)

data class ManagedScanResult(
    val config: ScanConfig,
    val extra: MediaStoreExtraMetadata,
    /** Folders the user still allows but that could not be read, for example on a card that was taken out. */
    val unreadableFolders: Int = 0,
    val noAudioPermission: Boolean = false,
    val mediaFailed: Boolean = false,
    /** Songs that were in the library before and are not any more. */
    val removedKeys: Set<String> = emptySet(),
)

internal class ScanIndex(
    private val previous: Map<String, TrackItem> = emptyMap(),
    private val lastScannedAt: Long = 0L,
) {
    fun cached(uri: String, modifiedMs: Long): TrackItem? =
        if (modifiedMs > 0 && modifiedMs < lastScannedAt - 1000L) previous[uri] else null
}

internal fun changedScanRows(
    candidates: List<TrackItem>,
    previous: Map<String, TrackItem>,
): List<TrackItem> = candidates.filter { row ->
    val old = previous[row.identityKey] ?: return@filter true
    row !== old && row.copy(
        addedAt = old.addedAt,
        lyricsText = row.lyricsText.ifBlank { old.lyricsText },
        rawSourceJson = row.rawSourceJson.ifBlank { old.rawSourceJson },
        coverUri = row.coverUri.ifBlank { old.coverUri },
    ) != old
}

// =============================================================================
// L03 排序与筛选
// =============================================================================

enum class LibrarySortField(val label: String) {
    TITLE("歌曲名称"),
    ARTIST("歌手"),
    ALBUM("专辑"),
    ADDED_AT("添加时间"),
    FILE_SIZE("文件大小"),
    DURATION("播放时长"),
    RECENT_PLAYED("最近播放时间"),
    ALBUM_TRACK_ORDER("专辑曲目顺序"),
    PLAY_COUNT("播放次数"),
    YEAR("年份"),
    ;

    companion object {
        fun fromStorage(raw: String): LibrarySortField =
            entries.firstOrNull { it.name.equals(raw, ignoreCase = true) } ?: ADDED_AT
    }
}

enum class LibraryQualityFilter(val label: String) {
    ALL("全部音质"),
    LOSSLESS("无损"),
    HI_RES("Hi-Res"),
    ;

    companion object {
        fun fromStorage(raw: String): LibraryQualityFilter =
            entries.firstOrNull { it.name.equals(raw, ignoreCase = true) } ?: ALL
    }
}

data class CategorySortFilterPrefs(
    val sortField: LibrarySortField = LibrarySortField.ADDED_AT,
    val ascending: Boolean = false,
    val qualityFilter: LibraryQualityFilter = LibraryQualityFilter.ALL,
    val formatFilter: String = "",
)

// =============================================================================
// L04 歌曲详细信息
// =============================================================================

data class TrackAudioDetails(
    val title: String,
    val artist: String,
    val album: String,
    val trackNumber: Int? = null,
    val year: String? = null,
    val genre: String? = null,
    val fileName: String? = null,
    val displayLocation: String? = null,
    val fileSizeBytes: Long? = null,
    val durationMs: Long,
    val codec: String? = null,
    val bitrateKbps: Int? = null,
    val sampleRateHz: Int? = null,
    val bitDepth: Int? = null,
    val channelCount: Int? = null,
    val sourceName: String,
    val sourceType: String,
    val isDownloaded: Boolean,
    val hasCover: Boolean,
    val hasLyrics: Boolean,
)

// =============================================================================
// L05 曲库维护
// =============================================================================

data class MediaStoreExtraMetadata(
    val folderPaths: Map<String, String>,
    val fileSizes: Map<String, Long>,
    val trackNumbers: Map<String, Int>,
    val years: Map<String, Int> = emptyMap(),
    val discNumbers: Map<String, Int> = emptyMap(),
    val albumArtists: Map<String, String> = emptyMap(),
) {
    /** Older library rows can lack tags until their next scan. Keep local edits when present. */
    internal fun enrich(track: TrackItem): TrackItem {
        val id = track.identityKey
        val disc = if (track.discNumber > 1) track.discNumber else discNumbers[id] ?: 1
        val number = track.trackNumber.takeIf { it > 0 } ?: trackNumbers[id] ?: 0
        val year = track.year.takeIf { it > 0 } ?: years[id] ?: 0
        val artist = track.albumArtist.ifBlank { albumArtists[id].orEmpty() }
        if (disc == track.discNumber && number == track.trackNumber && year == track.year && artist == track.albumArtist) return track
        return track.copy(discNumber = disc, trackNumber = number, year = year, albumArtist = artist)
    }
}

/**
 * Minimal key-value storage abstraction backed by `CloudyDatabase.kv_state`
 * in production and in-memory maps in JVM unit tests.
 */
interface KeyValueStore {
    fun get(key: String, default: String = ""): String
    fun put(key: String, value: String)
}

fun CloudyDatabase.asKeyValueStore(): KeyValueStore = object : KeyValueStore {
    override fun get(key: String, default: String): String = getState(key, default)
    override fun put(key: String, value: String) = putState(key, value)
}

/**
 * Local music library management utilities covering:
 * - L01: Folder tree browsing, navigation, recursive playback collection, in-folder search
 * - L02: Scan folder authorization, exclusion rules, min duration filter, SAF permission checks
 * - L03: 8-field sorting, quality/format filtering, per-category persistence
 * - L04: Truthful audio file inspection via MediaMetadataRetriever / MediaExtractor / OpenableColumns
 * - L05: Broken track detection, multi-signal duplicate detection, safe index removal & system-confirmed deletion
 */
object LibraryManager {

    const val DEFAULT_MIN_DURATION_SEC = 30
    const val KEY_SCAN_FOLDERS = "scan_folders_json"
    const val KEY_EXCLUDED_FOLDERS = "scan_excluded_folders_json"
    const val KEY_MIN_DURATION_SEC = "scan_min_duration_sec"
    private const val KEY_MIN_FILE_SIZE_KB = "scan_min_file_size_kb"
    const val KEY_LAST_SCAN_STATS = "scan_last_stats_json"
    private const val KEY_SORT_FILTER_PREFIX = "library_sort_filter:"

    /** Stands for songs of the system library whose folder is unknown. */
    private const val MEDIA_LIBRARY_FOLDER = "本机媒体库"
    private const val DUPLICATE_DURATION_TOLERANCE_MS = 3_000L

    private val chinese: Collator =
        Collator.getInstance(Locale.CHINA).apply { strength = Collator.PRIMARY }

    /** First character of each pinyin initial, for characters missing from the search table. */
    private const val INITIAL_STARTS = "阿八擦搭蛾发噶哈击喀垃妈拿哦啪期然撒塌挖昔压匝"
    private const val INITIALS = "ABCDEFGHJKLMNOPQRSTWXYZ"

    /** The letter a name is filed under: A–Z by pinyin or spelling, # for digits and everything else. */
    fun nameLetter(name: String): Char {
        val first = name.trim().firstOrNull { it.isLetterOrDigit() } ?: return '#'
        val letter = SearchNormalizer.charToPinyinInitial(first)?.uppercaseChar()
            ?: INITIALS.getOrNull(INITIAL_STARTS.indexOfLast { synchronized(chinese) { chinese.compare(it.toString(), first.toString()) } <= 0 })
        return letter?.takeIf { it in 'A'..'Z' } ?: '#'
    }

    /** One order for all names: by letter, Chinese and Latin together, # last. For one sort at a time. */
    fun nameOrder(): Comparator<String> {
        class Key(val letter: Int, val text: CollationKey)
        val keys = hashMapOf<String, Key>()
        fun key(name: String) = keys.getOrPut(name) {
            val letter = nameLetter(name)
            Key(if (letter == '#') Int.MAX_VALUE else letter.code, synchronized(chinese) { chinese.getCollationKey(name.trim()) })
        }
        return Comparator { a, b ->
            val x = key(a)
            val y = key(b)
            if (x.letter != y.letter) x.letter.compareTo(y.letter) else x.text.compareTo(y.text)
        }
    }

    // -------------------------------------------------------------------------
    // L01: Folder Tree Browsing
    // -------------------------------------------------------------------------

    // Strip aliases that can occur in file URIs and previously stored folder names.
    // These are input spellings only. Never use them to locate storage on the device.
    private val storagePrefixes = listOf("storage/emulated/0/", "sdcard/")

    fun normalizeFolderPath(raw: String): String {
        var cleaned = raw.trim().replace('\\', '/')
        if (cleaned.startsWith("file://", ignoreCase = true)) {
            cleaned = cleaned.substring("file://".length)
        }
        cleaned = cleaned.trimStart('/')
        for (prefix in storagePrefixes) {
            if (cleaned.startsWith(prefix, ignoreCase = true)) {
                cleaned = cleaned.substring(prefix.length)
                break
            }
        }
        // Strip SAF volume prefix like "primary:" or "1A2B-3C4D:"
        val colonIdx = cleaned.indexOf(':')
        if (colonIdx in 1..20 && !cleaned.substring(0, colonIdx).contains('/')) {
            cleaned = cleaned.substring(colonIdx + 1)
        }
        return cleaned
            .split('/')
            .map { it.trim() }
            .filter { it.isNotEmpty() && it != "." }
            .joinToString("/")
    }

    /**
     * Pure path extractor from optional `folderPathMap` or track URI
     * (supports MediaStore RELATIVE_PATH, SAF tree/document URIs, and `file://` URIs).
     */
    fun resolveTrackFolderPath(
        track: TrackItem,
        folderPathMap: Map<String, String> = emptyMap(),
    ): String {
        val mapped = folderPathMap[track.identityKey] ?: folderPathMap[track.uri]
        if (!mapped.isNullOrBlank()) {
            return normalizeFolderPath(mapped)
        }

        val uri = track.uri.trim()
        if (uri.isEmpty()) return ""

        // 1. file:// URI or plain filesystem path
        if (uri.startsWith("file://", ignoreCase = true) || uri.startsWith("/")) {
            // A plain filesystem path already contains the literal folder name.
            val decoded = if (uri.startsWith("/")) uri else {
                decodeUrlSafe(uri.substring("file://".length).substringBefore('?').substringBefore('#'))
            }
            val withoutFile = decoded.substringBeforeLast('/', "")
            return normalizeFolderPath(withoutFile)
        }

        // 2. SAF content URI with /document/<docId> or /tree/<treeId>
        if (uri.startsWith("content://", ignoreCase = true)) {
            val docMarker = "/document/"
            val docIdx = uri.indexOf(docMarker)
            if (docIdx >= 0) {
                val rawDocId = uri.substring(docIdx + docMarker.length).substringBefore('?').substringBefore('#')
                val decoded = decodeUrlSafe(rawDocId)
                val withoutVolume = if (decoded.contains(':')) decoded.substringAfter(':') else decoded
                val parentPart = withoutVolume.substringBeforeLast('/', "")
                return normalizeFolderPath(parentPart)
            }
            val treeMarker = "/tree/"
            val treeIdx = uri.indexOf(treeMarker)
            if (treeIdx >= 0) {
                val rawTreeId = uri.substring(treeIdx + treeMarker.length).substringBefore('/').substringBefore('?')
                val decoded = decodeUrlSafe(rawTreeId)
                val withoutVolume = if (decoded.contains(':')) decoded.substringAfter(':') else decoded
                return normalizeFolderPath(withoutVolume)
            }
            if (uri.contains("content://media/", ignoreCase = true)) {
                return MEDIA_LIBRARY_FOLDER
            }
        }

        return ""
    }

    /**
     * Pure function constructing a hierarchical [FolderNode] tree from tracks and optional path map.
     * Root node has `path = ""` and `name = "全部文件夹"`.
     */
    fun buildFolderTree(
        tracks: List<TrackItem>,
        folderPathMap: Map<String, String> = emptyMap(),
    ): FolderNode {
        class MutableFolder(val path: String, val name: String, val parentPath: String) {
            val subFolders = linkedMapOf<String, MutableFolder>()
            val directTracks = mutableListOf<TrackItem>()
        }

        val root = MutableFolder(path = "", name = "全部文件夹", parentPath = "")

        for (track in tracks) {
            val folderPath = resolveTrackFolderPath(track, folderPathMap)
            if (folderPath.isEmpty()) {
                root.directTracks.add(track)
                continue
            }
            val segments = folderPath.split('/').filter { it.isNotBlank() }
            var current = root
            var currentPath = ""
            for (seg in segments) {
                val nextPath = if (currentPath.isEmpty()) seg else "$currentPath/$seg"
                val child = current.subFolders.getOrPut(seg) {
                    MutableFolder(path = nextPath, name = seg, parentPath = currentPath)
                }
                current = child
                currentPath = nextPath
            }
            current.directTracks.add(track)
        }

        val names = nameOrder()

        fun freeze(node: MutableFolder): FolderNode {
            val frozenSubs = node.subFolders.values
                .map { freeze(it) }
                .sortedWith { a, b -> names.compare(a.name, b.name) }
            val totalCount = node.directTracks.size + frozenSubs.sumOf { it.trackCount }
            return FolderNode(
                path = node.path,
                name = node.name,
                parentPath = node.parentPath,
                trackCount = totalCount,
                subFolders = frozenSubs,
                tracks = node.directTracks.toList(),
            )
        }

        return freeze(root)
    }

    /** Folders with songs, for picking what to leave out of scans: path and number of songs in it. */
    fun folderChoices(tracks: List<TrackItem>, folderPathMap: Map<String, String>): List<Pair<String, Int>> = buildList {
        fun add(node: FolderNode) {
            if (node.path.isNotEmpty() && node.path != MEDIA_LIBRARY_FOLDER) add(node.path to node.trackCount)
            node.subFolders.forEach(::add)
        }
        add(buildFolderTree(tracks, folderPathMap))
    }

    fun findFolder(root: FolderNode, path: String): FolderNode? {
        val target = normalizeFolderPath(path)
        if (target.isEmpty() || target == root.path) return root
        var current = root
        val segments = target.split('/').filter { it.isNotBlank() }
        for (seg in segments) {
            current = current.subFolders.firstOrNull { it.name == seg } ?: return null
        }
        return current
    }

    fun getFolderContents(root: FolderNode, currentPath: String): Pair<List<FolderNode>, List<TrackItem>> {
        val node = findFolder(root, currentPath) ?: return emptyList<FolderNode>() to emptyList()
        return node.subFolders to node.tracks
    }

    fun collectAllTracks(node: FolderNode): List<TrackItem> {
        val out = mutableListOf<TrackItem>()
        fun dfs(cur: FolderNode) {
            out.addAll(cur.tracks)
            for (sub in cur.subFolders) dfs(sub)
        }
        dfs(node)
        return out
    }

    fun getParentFolderPath(currentPath: String): String {
        val normalized = normalizeFolderPath(currentPath)
        if (normalized.isEmpty() || !normalized.contains('/')) return ""
        return normalized.substringBeforeLast('/')
    }

    fun searchInFolder(node: FolderNode, query: String): List<TrackItem> {
        val q = query.trim()
        val all = collectAllTracks(node)
        if (q.isEmpty()) return all
        return all.filter { track ->
            track.title.contains(q, ignoreCase = true) ||
                track.artist.contains(q, ignoreCase = true) ||
                track.album.contains(q, ignoreCase = true)
        }
    }

    /**
     * Queries MediaStore extra metadata (relative folder path, file size, track number)
     * for local MediaStore tracks so Folder browsing and Sorting can use real device values.
     */
    suspend fun queryMediaStoreExtraMetadata(context: Context): MediaStoreExtraMetadata = withContext(Dispatchers.IO) {
        val folderPaths = mutableMapOf<String, String>()
        val fileSizes = mutableMapOf<String, Long>()
        val trackNumbers = mutableMapOf<String, Int>()
        val years = mutableMapOf<String, Int>()
        val discNumbers = mutableMapOf<String, Int>()
        val albumArtists = mutableMapOf<String, String>()

        val collection = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            MediaStore.Audio.Media.getContentUri(MediaStore.VOLUME_EXTERNAL)
        } else {
            MediaStore.Audio.Media.EXTERNAL_CONTENT_URI
        }

        val projection = mutableListOf(
            MediaStore.Audio.Media._ID,
            MediaStore.Audio.Media.SIZE,
            MediaStore.Audio.Media.TRACK,
            MediaStore.Audio.Media.YEAR,
        )
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            projection.add(MediaStore.MediaColumns.ALBUM_ARTIST)
            projection.add(MediaStore.MediaColumns.DISC_NUMBER)
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            projection.add(MediaStore.Audio.Media.RELATIVE_PATH)
        } else {
            @Suppress("DEPRECATION")
            projection.add(MediaStore.Audio.Media.DATA)
        }

        runCatching {
            context.contentResolver.query(
                collection,
                projection.toTypedArray(),
                mediaMusicSelection(Build.VERSION.SDK_INT),
                null,
                null,
            )?.use { c ->
                val idCol = c.getColumnIndex(MediaStore.Audio.Media._ID)
                val sizeCol = c.getColumnIndex(MediaStore.Audio.Media.SIZE)
                val trackCol = c.getColumnIndex(MediaStore.Audio.Media.TRACK)
                val yearCol = c.getColumnIndex(MediaStore.Audio.Media.YEAR)
                val discCol = if (Build.VERSION.SDK_INT >= 30) c.getColumnIndex(MediaStore.MediaColumns.DISC_NUMBER) else -1
                val artistCol = if (Build.VERSION.SDK_INT >= 30) c.getColumnIndex(MediaStore.MediaColumns.ALBUM_ARTIST) else -1
                val pathCol = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    c.getColumnIndex(MediaStore.Audio.Media.RELATIVE_PATH)
                } else {
                    @Suppress("DEPRECATION")
                    c.getColumnIndex(MediaStore.Audio.Media.DATA)
                }
                while (c.moveToNext()) {
                    if (idCol < 0) continue
                    val id = c.getLong(idCol)
                    val key = "local:ms:$id"
                    if (sizeCol >= 0) {
                        val size = c.getLong(sizeCol)
                        if (size > 0L) fileSizes[key] = size
                    }
                    val rawTrack = if (trackCol >= 0) c.getInt(trackCol) else 0
                    val disc = mediaStoreDiscNumber(rawTrack, if (discCol >= 0) c.getString(discCol) else null)
                    if (disc > 1) discNumbers[key] = disc
                    val parsedTrack = mediaStoreTrackNumber(rawTrack)
                    if (parsedTrack > 0) trackNumbers[key] = parsedTrack
                    if (artistCol >= 0) c.getString(artistCol)?.trim()?.takeIf { it.isNotEmpty() && it != "<unknown>" }
                        ?.let { albumArtists[key] = it }
                    if (yearCol >= 0) {
                        val year = c.getInt(yearCol)
                        if (year > 0) years[key] = year
                    }
                    if (pathCol >= 0) {
                        val rawPath = c.getString(pathCol).orEmpty()
                        val folder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                            normalizeFolderPath(rawPath)
                        } else {
                            normalizeFolderPath(rawPath.substringBeforeLast('/', ""))
                        }
                        if (folder.isNotEmpty()) folderPaths[key] = folder
                    }
                }
            }
        }

        MediaStoreExtraMetadata(
            folderPaths = folderPaths,
            fileSizes = fileSizes,
            trackNumbers = trackNumbers,
            years = years,
            discNumbers = discNumbers,
            albumArtists = albumArtists,
        )
    }

    // -------------------------------------------------------------------------
    // L02: Scan Management & Persistence
    // -------------------------------------------------------------------------

    fun encodeScanFolders(folders: List<ScanFolderEntry>): String {
        val arr = JSONArray()
        for (entry in folders) {
            arr.put(
                JSONObject().apply {
                    put("uri", entry.uri)
                    put("displayName", entry.displayName)
                    put("enabled", entry.enabled)
                    put("permissionValid", entry.permissionValid)
                    put("trackCount", entry.trackCount)
                },
            )
        }
        return arr.toString()
    }

    fun decodeScanFolders(raw: String): List<ScanFolderEntry> {
        if (raw.isBlank()) return emptyList()
        return runCatching {
            val arr = JSONArray(raw)
            buildList {
                for (i in 0 until arr.length()) {
                    val obj = arr.optJSONObject(i) ?: continue
                    val uri = obj.optString("uri", "")
                    if (uri.isBlank()) continue
                    add(
                        ScanFolderEntry(
                            uri = uri,
                            displayName = obj.optString("displayName", "").ifBlank { uri },
                            enabled = obj.optBoolean("enabled", true),
                            permissionValid = obj.optBoolean("permissionValid", true),
                            trackCount = obj.optInt("trackCount", 0).coerceAtLeast(0),
                        ),
                    )
                }
            }
        }.getOrDefault(emptyList())
    }

    fun encodeExcludedFolders(excluded: Set<String>): String {
        val arr = JSONArray()
        excluded.map { normalizeFolderPath(it) }.filter { it.isNotEmpty() }.distinct().sorted().forEach {
            arr.put(it)
        }
        return arr.toString()
    }

    fun decodeExcludedFolders(raw: String): Set<String> {
        if (raw.isBlank()) return emptySet()
        return runCatching {
            val arr = JSONArray(raw)
            linkedSetOf<String>().apply {
                for (i in 0 until arr.length()) {
                    val value = normalizeFolderPath(arr.optString(i, ""))
                    if (value.isNotEmpty()) add(value)
                }
            }
        }.getOrDefault(emptySet())
    }

    fun encodeScanStats(stats: ScanResultStats): String = JSONObject().apply {
        put("scannedAt", stats.scannedAt)
        put("totalFound", stats.totalFound)
        put("added", stats.added)
        put("updated", stats.updated)
        put("skippedShort", stats.skippedShort)
        put("skippedExcluded", stats.skippedExcluded)
        put("invalidPermissionCount", stats.invalidPermissionCount)
        put("removed", stats.removed)
        put("skippedBroken", stats.skippedBroken)
        put("unsupported", stats.unsupported)
    }.toString()

    fun decodeScanStats(raw: String): ScanResultStats? {
        if (raw.isBlank()) return null
        return runCatching {
            val obj = JSONObject(raw)
            ScanResultStats(
                scannedAt = obj.optLong("scannedAt", 0L),
                totalFound = obj.optInt("totalFound", 0),
                added = obj.optInt("added", 0),
                updated = obj.optInt("updated", 0),
                skippedShort = obj.optInt("skippedShort", 0),
                skippedExcluded = obj.optInt("skippedExcluded", 0),
                invalidPermissionCount = obj.optInt("invalidPermissionCount", 0),
                removed = obj.optInt("removed", 0),
                skippedBroken = obj.optInt("skippedBroken", 0),
                unsupported = obj.optInt("unsupported", 0),
            )
        }.getOrNull()
    }

    fun loadScanConfig(store: KeyValueStore): ScanConfig = ScanConfig(
        folders = decodeScanFolders(store.get(KEY_SCAN_FOLDERS)),
        excludedFolders = decodeExcludedFolders(store.get(KEY_EXCLUDED_FOLDERS)),
        minDurationSec = store.get(KEY_MIN_DURATION_SEC, DEFAULT_MIN_DURATION_SEC.toString())
            .toIntOrNull()?.coerceAtLeast(0) ?: DEFAULT_MIN_DURATION_SEC,
        lastStats = decodeScanStats(store.get(KEY_LAST_SCAN_STATS)),
        minFileSizeKb = store.get(KEY_MIN_FILE_SIZE_KB).toIntOrNull()?.coerceAtLeast(0) ?: 0,
    )

    fun loadScanConfig(db: CloudyDatabase): ScanConfig = loadScanConfig(db.asKeyValueStore())

    fun saveScanFolders(store: KeyValueStore, folders: List<ScanFolderEntry>) {
        store.put(KEY_SCAN_FOLDERS, encodeScanFolders(folders))
    }

    fun saveScanFolders(db: CloudyDatabase, folders: List<ScanFolderEntry>) =
        saveScanFolders(db.asKeyValueStore(), folders)

    fun saveExcludedFolders(store: KeyValueStore, excluded: Set<String>) {
        store.put(KEY_EXCLUDED_FOLDERS, encodeExcludedFolders(excluded))
    }

    fun saveExcludedFolders(db: CloudyDatabase, excluded: Set<String>) =
        saveExcludedFolders(db.asKeyValueStore(), excluded)

    fun saveMinDurationSec(store: KeyValueStore, seconds: Int) {
        store.put(KEY_MIN_DURATION_SEC, seconds.coerceAtLeast(0).toString())
    }

    fun saveMinDurationSec(db: CloudyDatabase, seconds: Int) =
        saveMinDurationSec(db.asKeyValueStore(), seconds)

    fun saveMinFileSizeKb(store: KeyValueStore, kb: Int) {
        store.put(KEY_MIN_FILE_SIZE_KB, kb.coerceAtLeast(0).toString())
    }

    fun saveLastScanStats(store: KeyValueStore, stats: ScanResultStats) {
        store.put(KEY_LAST_SCAN_STATS, encodeScanStats(stats))
    }

    fun saveLastScanStats(db: CloudyDatabase, stats: ScanResultStats) =
        saveLastScanStats(db.asKeyValueStore(), stats)

    fun addOrUpdateScanFolder(store: KeyValueStore, entry: ScanFolderEntry): List<ScanFolderEntry> {
        val current = decodeScanFolders(store.get(KEY_SCAN_FOLDERS)).toMutableList()
        val idx = current.indexOfFirst { it.uri == entry.uri }
        if (idx >= 0) current[idx] = entry else current.add(entry)
        saveScanFolders(store, current)
        return current
    }

    /**
     * Safety guarantee: removes a folder only from the authorized scan list;
     * NEVER deletes any original music files on device storage.
     */
    fun removeScanFolder(store: KeyValueStore, uri: String): List<ScanFolderEntry> {
        val updated = decodeScanFolders(store.get(KEY_SCAN_FOLDERS)).filterNot { it.uri == uri }
        saveScanFolders(store, updated)
        return updated
    }

    fun toggleScanFolderEnabled(store: KeyValueStore, uri: String, enabled: Boolean): List<ScanFolderEntry> {
        val updated = decodeScanFolders(store.get(KEY_SCAN_FOLDERS)).map {
            if (it.uri == uri) it.copy(enabled = enabled) else it
        }
        saveScanFolders(store, updated)
        return updated
    }

    fun addExcludedFolder(store: KeyValueStore, folderRule: String): Set<String> {
        val normalized = normalizeFolderPath(folderRule)
        val current = decodeExcludedFolders(store.get(KEY_EXCLUDED_FOLDERS)).toMutableSet()
        if (normalized.isNotEmpty()) current.add(normalized)
        saveExcludedFolders(store, current)
        return current
    }

    fun removeExcludedFolder(store: KeyValueStore, folderRule: String): Set<String> {
        val normalized = normalizeFolderPath(folderRule)
        val current = decodeExcludedFolders(store.get(KEY_EXCLUDED_FOLDERS))
            .filterNot { it.equals(normalized, ignoreCase = true) }
            .toSet()
        saveExcludedFolders(store, current)
        return current
    }

    /**
     * Checks whether [folderPath] matches any exclusion rule (by path prefix or exact directory segment name).
     */
    fun isFolderExcluded(folderPath: String, excludedFolders: Set<String>): Boolean {
        if (excludedFolders.isEmpty()) return false
        val normalizedPath = normalizeFolderPath(folderPath)
        if (normalizedPath.isEmpty()) return false
        val pathLower = normalizedPath.lowercase(Locale.ROOT)
        val segmentsLower = pathLower.split('/').filter { it.isNotEmpty() }

        for (rawRule in excludedFolders) {
            val rule = normalizeFolderPath(rawRule).lowercase(Locale.ROOT)
            if (rule.isEmpty()) continue
            if (rule.contains('/')) {
                if (pathLower == rule || pathLower.startsWith("$rule/")) return true
            } else {
                if (pathLower == rule || pathLower.startsWith("$rule/") || rule in segmentsLower) return true
            }
        }
        return false
    }

    fun isDurationEligible(durationMs: Long, minDurationSec: Int): Boolean {
        if (minDurationSec <= 0) return true
        return durationMs >= minDurationSec * 1000L
    }

    // A DocumentsProvider may not know the size until a remote file has been opened.
    internal fun isSizeEligible(bytes: Long?, minFileSizeKb: Int) =
        minFileSizeKb <= 0 || bytes == null || bytes < 0 || bytes >= minFileSizeKb * 1024L

    fun filterScannedTracks(
        candidates: List<TrackItem>,
        folderPathMap: Map<String, String> = emptyMap(),
        excludedFolders: Set<String> = emptySet(),
        minDurationSec: Int = DEFAULT_MIN_DURATION_SEC,
        fileSizes: Map<String, Long> = emptyMap(),
        minFileSizeKb: Int = 0,
    ): ScanFilterResult {
        val accepted = mutableListOf<TrackItem>()
        var skippedShort = 0
        var skippedExcluded = 0
        for (track in candidates) {
            val folderPath = resolveTrackFolderPath(track, folderPathMap)
            if (isFolderExcluded(folderPath, excludedFolders) || !isSizeEligible(fileSizes[track.identityKey], minFileSizeKb)) {
                skippedExcluded++
                continue
            }
            if (!isDurationEligible(track.durationMs, minDurationSec)) {
                skippedShort++
                continue
            }
            accepted.add(track)
        }
        return ScanFilterResult(
            accepted = accepted,
            skippedShort = skippedShort,
            skippedExcluded = skippedExcluded,
        )
    }

    fun hasPersistedReadPermission(context: Context, uriString: String): Boolean {
        val target = runCatching { Uri.parse(uriString) }.getOrNull() ?: return false
        return runCatching {
            context.contentResolver.persistedUriPermissions.any { perm ->
                perm.uri == target && perm.isReadPermission
            }
        }.getOrDefault(false)
    }

    /**
     * Checks persisted SAF URI permissions against `contentResolver.persistedUriPermissions`
     * and marks revoked/expired folders with `permissionValid = false`.
     */
    fun refreshFolderPermissions(context: Context, folders: List<ScanFolderEntry>): List<ScanFolderEntry> {
        val persistedReadUris = runCatching {
            context.contentResolver.persistedUriPermissions
                .filter { it.isReadPermission }
                .map { it.uri.toString() }
                .toSet()
        }.getOrDefault(emptySet())

        return folders.map { entry ->
            entry.copy(permissionValid = entry.uri in persistedReadUris)
        }
    }

    // -------------------------------------------------------------------------
    // L03: Sorting & Filtering
    // -------------------------------------------------------------------------

    fun encodeSortFilterPrefs(prefs: CategorySortFilterPrefs): String = JSONObject().apply {
        put("sortField", prefs.sortField.name)
        put("ascending", prefs.ascending)
        put("qualityFilter", prefs.qualityFilter.name)
        put("formatFilter", prefs.formatFilter.trim().uppercase(Locale.ROOT))
    }.toString()

    fun decodeSortFilterPrefs(raw: String): CategorySortFilterPrefs {
        if (raw.isBlank()) return CategorySortFilterPrefs()
        return runCatching {
            val obj = JSONObject(raw)
            CategorySortFilterPrefs(
                sortField = LibrarySortField.fromStorage(obj.optString("sortField", "")),
                ascending = obj.optBoolean("ascending", false),
                qualityFilter = LibraryQualityFilter.fromStorage(obj.optString("qualityFilter", "")),
                formatFilter = obj.optString("formatFilter", "").trim().uppercase(Locale.ROOT),
            )
        }.getOrDefault(CategorySortFilterPrefs())
    }

    fun loadCategorySortFilter(store: KeyValueStore, categoryKey: String): CategorySortFilterPrefs =
        decodeSortFilterPrefs(store.get("$KEY_SORT_FILTER_PREFIX$categoryKey"))

    fun loadCategorySortFilter(db: CloudyDatabase, categoryKey: String): CategorySortFilterPrefs =
        loadCategorySortFilter(db.asKeyValueStore(), categoryKey)

    fun saveCategorySortFilter(store: KeyValueStore, categoryKey: String, prefs: CategorySortFilterPrefs) {
        store.put("$KEY_SORT_FILTER_PREFIX$categoryKey", encodeSortFilterPrefs(prefs))
    }

    fun saveCategorySortFilter(db: CloudyDatabase, categoryKey: String, prefs: CategorySortFilterPrefs) =
        saveCategorySortFilter(db.asKeyValueStore(), categoryKey, prefs)

    fun isHiResTrack(track: TrackItem): Boolean = track.isHiRes

    fun isLosslessTrack(track: TrackItem): Boolean = track.isLossless

    fun matchesFormatFilter(track: TrackItem, formatFilter: String): Boolean {
        return matchesNormalizedFormat(track, formatFilter.trim().uppercase(Locale.ROOT))
    }

    private fun matchesNormalizedFormat(track: TrackItem, target: String) =
        target.isEmpty() || track.format.trim().uppercase(Locale.ROOT) == target

    /**
     * Pure sorting & filtering function supporting 8 sort fields, ascending/descending,
     * Chinese/English collator ordering, quality filter (ALL/LOSSLESS/HI_RES), and format filter.
     */
    fun sortAndFilterTracks(
        tracks: List<TrackItem>,
        prefs: CategorySortFilterPrefs,
        recentPlayTimes: Map<String, Long> = emptyMap(),
        trackFileSizes: Map<String, Long> = emptyMap(),
        trackNumbers: Map<String, Int> = emptyMap(),
        playCounts: Map<String, Int> = emptyMap(),
        trackYears: Map<String, Int> = emptyMap(),
    ): List<TrackItem> {
        // Sort only our own buffer. The source may be a shared immutable library snapshot.
        val format = prefs.formatFilter.trim().uppercase(Locale.ROOT)
        val filtered = if (format.isEmpty() && prefs.qualityFilter == LibraryQualityFilter.ALL) {
            ArrayList(tracks)
        } else tracks.filterTo(ArrayList()) { track ->
            val qualityOk = when (prefs.qualityFilter) {
                LibraryQualityFilter.ALL -> true
                LibraryQualityFilter.LOSSLESS -> isLosslessTrack(track)
                LibraryQualityFilter.HI_RES -> isHiResTrack(track)
            }
            qualityOk && matchesNormalizedFormat(track, format)
        }

        val names = nameOrder()
        val direction = if (prefs.ascending) 1 else -1

        fun cmpText(a: String, b: String): Int = names.compare(a, b)
        fun year(track: TrackItem) = trackYears[track.identityKey] ?: track.year
        fun number(track: TrackItem) = (trackNumbers[track.identityKey] ?: track.trackNumber).takeIf { it > 0 } ?: Int.MAX_VALUE
        val albumKeys = hashMapOf<String, String>()
        fun albumKey(track: TrackItem) = albumKeys.getOrPut(track.identityKey) { SmartDiscoveryEngine.resolveAlbumKey(track) }

        val comparator = Comparator<TrackItem> { a, b ->
            // Songs without a year stay at the end in either direction.
            if (prefs.sortField == LibrarySortField.YEAR && (year(a) > 0) != (year(b) > 0)) {
                return@Comparator if (year(a) > 0) -1 else 1
            }
            val primary = when (prefs.sortField) {
                LibrarySortField.TITLE -> cmpText(a.title, b.title)
                LibrarySortField.ARTIST -> {
                    val c1 = cmpText(a.artist, b.artist)
                    if (c1 != 0) c1 else cmpText(a.title, b.title)
                }
                LibrarySortField.PLAY_COUNT -> (playCounts[a.identityKey] ?: 0).compareTo(playCounts[b.identityKey] ?: 0)
                LibrarySortField.YEAR -> year(a).compareTo(year(b))
                LibrarySortField.ADDED_AT -> a.addedAt.compareTo(b.addedAt)
                LibrarySortField.FILE_SIZE -> {
                    val s1 = trackFileSizes[a.identityKey] ?: 0L
                    val s2 = trackFileSizes[b.identityKey] ?: 0L
                    s1.compareTo(s2)
                }
                LibrarySortField.DURATION -> a.durationMs.compareTo(b.durationMs)
                LibrarySortField.RECENT_PLAYED -> {
                    val t1 = recentPlayTimes[a.identityKey] ?: 0L
                    val t2 = recentPlayTimes[b.identityKey] ?: 0L
                    t1.compareTo(t2)
                }
                LibrarySortField.ALBUM, LibrarySortField.ALBUM_TRACK_ORDER ->
                    cmpText(a.album, b.album).takeIf { it != 0 }
                        ?: albumKey(a).compareTo(albumKey(b)).takeIf { it != 0 }
                        ?: a.discNumber.coerceAtLeast(1).compareTo(b.discNumber.coerceAtLeast(1)).takeIf { it != 0 }
                        ?: number(a).compareTo(number(b)).takeIf { it != 0 }
                        ?: cmpText(a.title, b.title)
            }
            if (primary != 0) {
                primary * direction
            } else {
                val titleFallback = cmpText(a.title, b.title)
                if (titleFallback != 0) titleFallback else a.identityKey.compareTo(b.identityKey)
            }
        }

        filtered.sortWith(comparator)
        return filtered
    }

    // -------------------------------------------------------------------------
    // L04: Truthful Track Audio Details Inspection
    // -------------------------------------------------------------------------

    /**
     * Inspects a track using [MediaMetadataRetriever], [MediaExtractor], and [OpenableColumns].
     * Truthfulness rule: any field not actually read from the file or metadata MUST remain `null`.
     * Never fabricates audio quality parameters.
     */
    suspend fun inspectTrackDetails(
        context: Context,
        track: TrackItem,
        isDownloaded: Boolean = false,
    ): TrackAudioDetails = withContext(Dispatchers.IO) {
        var trackNumber: Int? = null
        var year: String? = null
        var genre: String? = null
        var fileName: String? = null
        var displayLocation: String? = null
        var fileSizeBytes: Long? = null
        var durationMs: Long = track.durationMs
        var codec: String? = null
        var bitrateKbps: Int? = null
        var sampleRateHz: Int? = null
        var bitDepth: Int? = null
        var channelCount: Int? = null
        var hasEmbeddedCover = false

        val uriStr = track.uri.trim()
        val parsedUri = if (uriStr.isNotEmpty()) runCatching { Uri.parse(uriStr) }.getOrNull() else null

        // 1. OpenableColumns / File metadata
        if (parsedUri != null) {
            when (parsedUri.scheme?.lowercase(Locale.ROOT)) {
                "file" -> {
                    val path = parsedUri.path
                    if (!path.isNullOrBlank()) {
                        val file = File(path)
                        if (file.exists()) {
                            fileName = file.name.takeIf { it.isNotBlank() }
                            fileSizeBytes = file.length().takeIf { it > 0L }
                            displayLocation = normalizeFolderPath(file.parent.orEmpty()).ifBlank { file.parent }
                        }
                    }
                }
                "content" -> {
                    runCatching {
                        val cols = mutableListOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE)
                        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q &&
                            uriStr.contains("content://media/", ignoreCase = true)
                        ) {
                            cols.add(MediaStore.Audio.Media.RELATIVE_PATH)
                        }
                        context.contentResolver.query(parsedUri, cols.toTypedArray(), null, null, null)?.use { c ->
                            if (c.moveToFirst()) {
                                val nameIdx = c.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                                if (nameIdx >= 0) {
                                    fileName = c.getString(nameIdx)?.takeIf { it.isNotBlank() }
                                }
                                val sizeIdx = c.getColumnIndex(OpenableColumns.SIZE)
                                if (sizeIdx >= 0 && !c.isNull(sizeIdx)) {
                                    val size = c.getLong(sizeIdx)
                                    if (size > 0L) fileSizeBytes = size
                                }
                                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                                    val relIdx = c.getColumnIndex(MediaStore.Audio.Media.RELATIVE_PATH)
                                    if (relIdx >= 0) {
                                        val rel = normalizeFolderPath(c.getString(relIdx).orEmpty())
                                        if (rel.isNotBlank()) displayLocation = rel
                                    }
                                }
                            }
                        }
                    }
                    if (displayLocation == null) {
                        val inferred = resolveTrackFolderPath(track)
                        if (inferred.isNotBlank()) displayLocation = inferred
                    }
                }
            }
        }

        // 2. MediaMetadataRetriever for tags, bitrate, embedded artwork
        if (parsedUri != null && parsedUri.scheme?.lowercase(Locale.ROOT) in setOf("content", "file")) {
            val retriever = MediaMetadataRetriever()
            try {
                if (parsedUri.scheme.equals("file", ignoreCase = true) && !parsedUri.path.isNullOrBlank()) {
                    retriever.setDataSource(parsedUri.path)
                } else {
                    retriever.setDataSource(context, parsedUri)
                }
                trackNumber = parseTrackNumber(
                    retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_CD_TRACK_NUMBER),
                )
                year = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_YEAR)
                    ?.trim()?.takeIf { it.isNotEmpty() && it != "0" }
                genre = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_GENRE)
                    ?.trim()?.takeIf { it.isNotEmpty() }
                val dur = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_DURATION)?.toLongOrNull()
                if (dur != null && dur > 0L) durationMs = dur
                val br = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_BITRATE)?.toIntOrNull()
                if (br != null && br > 0) bitrateKbps = br / 1000
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                    val sr = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_SAMPLERATE)?.toIntOrNull()
                    if (sr != null && sr > 0) sampleRateHz = sr
                    val bps = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_BITS_PER_SAMPLE)?.toIntOrNull()
                    if (bps != null && bps > 0) bitDepth = bps
                }
                val mime = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_MIMETYPE)
                if (!mime.isNullOrBlank()) {
                    codec = mimeToCodecLabel(mime)
                }
                hasEmbeddedCover = retriever.embeddedPicture != null
            } catch (_: Throwable) {
                // Keep unreadable fields null.
            } finally {
                runCatching { retriever.release() }
            }
        }

        // 3. MediaExtractor for sample rate, channel count, PCM bit depth, codec
        if (parsedUri != null && parsedUri.scheme?.lowercase(Locale.ROOT) in setOf("content", "file")) {
            val extractor = MediaExtractor()
            try {
                if (parsedUri.scheme.equals("file", ignoreCase = true) && !parsedUri.path.isNullOrBlank()) {
                    extractor.setDataSource(parsedUri.path!!)
                } else {
                    extractor.setDataSource(context, parsedUri, null)
                }
                for (i in 0 until extractor.trackCount) {
                    val fmt = extractor.getTrackFormat(i)
                    val mime = fmt.getString(MediaFormat.KEY_MIME).orEmpty()
                    if (!mime.startsWith("audio/", ignoreCase = true)) continue
                    val formatCodec = mimeToCodecLabel(mime)
                    if (formatCodec != null) codec = formatCodec

                    if (fmt.containsKey(MediaFormat.KEY_SAMPLE_RATE)) {
                        val sr = fmt.getInteger(MediaFormat.KEY_SAMPLE_RATE)
                        if (sr > 0) sampleRateHz = sr
                    }
                    if (fmt.containsKey(MediaFormat.KEY_CHANNEL_COUNT)) {
                        val ch = fmt.getInteger(MediaFormat.KEY_CHANNEL_COUNT)
                        if (ch > 0) channelCount = ch
                    }
                    if (bitDepth == null && fmt.containsKey(MediaFormat.KEY_PCM_ENCODING)) {
                        bitDepth = pcmEncodingToBitDepth(fmt.getInteger(MediaFormat.KEY_PCM_ENCODING))
                    }
                    if (bitrateKbps == null && fmt.containsKey(MediaFormat.KEY_BIT_RATE)) {
                        val br = fmt.getInteger(MediaFormat.KEY_BIT_RATE)
                        if (br > 0) bitrateKbps = br / 1000
                    }
                    break
                }
            } catch (_: Throwable) {
                // Keep unreadable fields null.
            } finally {
                runCatching { extractor.release() }
            }
        }

        // Fall back only to non-zero / non-blank values already stored on TrackItem (never fabricate).
        if (codec == null && track.format.isNotBlank() && !track.format.equals("AUDIO", ignoreCase = true)) {
            codec = track.format.trim().uppercase(Locale.ROOT)
        }
        if (bitrateKbps == null && track.bitrateKbps > 0) {
            bitrateKbps = track.bitrateKbps
        }
        if (sampleRateHz == null && track.sampleRateHz > 0) {
            sampleRateHz = track.sampleRateHz
        }

        val (sourceName, sourceType) = resolveSourceDescription(track)
        val hasCover = hasEmbeddedCover || (
            track.coverUri.isNotBlank() && !track.coverUri.contains("#cloudy-audio-cover")
        )

        TrackAudioDetails(
            title = track.title,
            artist = track.artist,
            album = track.album,
            trackNumber = trackNumber,
            year = year,
            genre = genre,
            fileName = fileName,
            displayLocation = displayLocation,
            fileSizeBytes = fileSizeBytes,
            durationMs = durationMs,
            codec = codec,
            bitrateKbps = bitrateKbps,
            sampleRateHz = sampleRateHz,
            bitDepth = bitDepth,
            channelCount = channelCount,
            sourceName = sourceName,
            sourceType = sourceType,
            isDownloaded = isDownloaded,
            hasCover = hasCover,
            hasLyrics = track.lyricsText.isNotBlank(),
        )
    }

    internal fun pcmEncodingToBitDepth(pcmEncoding: Int): Int? = when {
        pcmEncoding == AudioFormat.ENCODING_PCM_8BIT -> 8
        pcmEncoding == AudioFormat.ENCODING_PCM_16BIT -> 16
        pcmEncoding == AudioFormat.ENCODING_PCM_FLOAT -> 32
        Build.VERSION.SDK_INT >= Build.VERSION_CODES.S &&
            pcmEncoding == AudioFormat.ENCODING_PCM_24BIT_PACKED -> 24
        Build.VERSION.SDK_INT >= Build.VERSION_CODES.S &&
            pcmEncoding == AudioFormat.ENCODING_PCM_32BIT -> 32
        else -> null
    }

    internal fun parseTrackNumber(raw: String?): Int? {
        val text = raw?.trim().orEmpty()
        if (text.isEmpty()) return null
        val numberPart = text.substringBefore('/').trim()
        return numberPart.toIntOrNull()?.takeIf { it > 0 }
    }

    private fun mimeToCodecLabel(mime: String): String? {
        val lower = mime.lowercase(Locale.ROOT)
        return when {
            lower.contains("flac") -> "FLAC"
            lower.contains("alac") -> "ALAC"
            lower.contains("mpeg") || lower.contains("mp3") -> "MP3"
            lower.contains("mp4a") || lower.contains("aac") -> "AAC"
            lower.contains("opus") -> "OPUS"
            lower.contains("vorbis") -> "VORBIS"
            lower.contains("ogg") -> "OGG"
            lower.contains("wav") || lower.contains("raw") -> "PCM / WAV"
            lower.contains("dsd") || lower.contains("dsf") -> "DSD"
            lower.contains("ape") -> "APE"
            else -> null
        }
    }

    private fun resolveSourceDescription(track: TrackItem): Pair<String, String> = when {
        track.identityKey.startsWith("local:ms:") -> "本机扫描" to "MediaStore 媒体库"
        track.identityKey.startsWith("local:saf:") -> "手动导入" to "SAF 授权文件"
        track.isLocal -> "本地文件" to "本机存储"
        track.sourceId.equals("cloud", ignoreCase = true) -> "私人云" to "Cloudy Server"
        else -> (track.sourceId.ifBlank { "外部音源" }) to "在线 / 扩展音源"
    }

    // -------------------------------------------------------------------------
    // L05: Library Maintenance (safe removal from the index; files are never touched)
    // -------------------------------------------------------------------------

    /**
     * Safely removes track entries from the local SQLite library index only.
     * NEVER touches or deletes files on device storage.
     */
    fun removeTracksFromLibraryIndex(db: CloudyDatabase, identityKeys: List<String>): Int {
        if (identityKeys.isEmpty()) return 0
        var removed = 0
        val writable = db.writableDatabase
        writable.beginTransaction()
        try {
            for (key in identityKeys) {
                removed += writable.delete("tracks", "identity_key = ?", arrayOf(key))
            }
            writable.setTransactionSuccessful()
        } finally {
            writable.endTransaction()
        }
        return removed
    }

    private fun decodeUrlSafe(value: String): String = runCatching {
        // URI path segments are not form fields. A literal plus is part of the name.
        URLDecoder.decode(value.replace("+", "%2B"), "UTF-8")
    }.getOrDefault(value)
}
