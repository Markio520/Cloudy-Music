package com.markio520.cloudymusic.model

import com.markio520.cloudymusic.core.CloudSong
import java.time.LocalDate
import kotlin.random.Random

/**
 * Unified track entity supporting local files (MediaStore / SAF),
 * Private Cloud synced metadata, and declarative custom sources.
 */
data class TrackItem(
    val identityKey: String,
    val title: String,
    val artist: String,
    val album: String = "",
    val durationMs: Long = 0L,
    val uri: String = "", // content://..., file://..., or resolved stream URL
    val coverUri: String = "",
    val sourceId: String = "local",
    val sourceKey: String = "",
    val format: String = "", // FLAC, WAV, ALAC, MP3, AAC, OGG, M4A
    val bitrateKbps: Int = 0,
    val sampleRateHz: Int = 0,
    val lyricsText: String = "",
    val rawSourceJson: String = "",
    val addedAt: Long = System.currentTimeMillis(),
    /** The chosen folder a scan found this file in. */
    val scanRoot: String = "",
    /** One track of a CUE sheet: the part of the file it covers. [endMs] 0 means to the end. */
    val startMs: Long = 0L,
    val endMs: Long = 0L,
    /** This phone has no decoder for the file. */
    val unsupported: Boolean = false,
    /** A download keeps the identity of the online song it was made from, other devices know it by that. */
    val originSource: String = "",
    val originKey: String = "",
    val discNumber: Int = 1,
    val trackNumber: Int = 0,
    val albumArtist: String = "",
    val year: Int = 0,
    val totalTrackCount: Int = 0,
) {
    val playable: Boolean get() = !unsupported && (uri.isNotBlank() || rawSourceJson.isNotBlank())
    val isLocal: Boolean get() = sourceId == "local"

    // Unknown sample rate means that format may be a filename hint only.
    val isLossless: Boolean get() = sampleRateHz > 0 && when (format.uppercase()) {
        "FLAC", "WAV", "ALAC", "APE", "AIFF", "AIF", "DSD", "DSF", "DFF", "PCM" -> true
        else -> false
    }

    val isHiRes: Boolean get() = isLossless && sampleRateHz > 48_000

    val qualityBadge: String
        get() {
            if (!playable && (identityKey.startsWith("import:") || format.isBlank())) return "待匹配"
            val fmt = format.uppercase()
            return when {
                isHiRes -> "Hi-Res"
                isLossless -> "SQ"
                bitrateKbps >= 320 -> "HQ"
                fmt.isNotBlank() -> fmt.take(4)
                isLocal -> "LOCAL"
                else -> "STD"
            }
        }

    /** What a tap on a song says that cannot be played. */
    val notPlayableReason: String
        get() = if (unsupported) "这台手机放不了这个格式" else "待匹配，请添加对应音频后重新导入歌单"

    /** An online song whose source is no longer installed. It comes back with the source. */
    fun sourceMissing(installed: Set<String>?): Boolean =
        installed != null && uri.isBlank() && rawSourceJson.isNotBlank() && sourceId !in installed

    fun toCloudSong(): CloudSong = CloudSong(
        source = sourceId.ifBlank { "local" },
        key = sourceKey.ifBlank { identityKey },
        title = title,
        artist = artist,
        album = album,
        duration = durationMs,
    )
}

// Sorting by identity first keeps today's selection stable as play history changes order.
internal fun dailyRecommendations(tracks: List<TrackItem>, day: LocalDate): List<TrackItem> =
    tracks.sortedBy { it.identityKey }.shuffled(Random(day.toEpochDay())).take(6)

internal fun TrackItem.librarySource(): String = when {
    identityKey.startsWith("local:ms:") -> "本机扫描"
    identityKey.startsWith("local:saf:") -> "手动导入"
    else -> "其他来源"
}

data class PlaylistItem(
    val id: String,
    val name: String,
    val trackCount: Int = 0,
    val coverUri: String = "",
    val createdAt: Long = System.currentTimeMillis(),
    val updatedAt: Long = System.currentTimeMillis(),
    val description: String = "",
    /** The cover the user picked. [coverUri] already prefers it. */
    val customCoverUri: String = "",
    /** 0 when the playlist is not pinned. */
    val pinnedAt: Long = 0L,
)

data class AlbumSummary(
    val name: String,
    val artist: String,
    val coverUri: String,
    val qualityBadge: String,
    val tracks: List<TrackItem>,
)

data class InstalledSourcePack(
    val id: String,
    val name: String,
    val version: String,
    val origin: String,
    val fingerprint: String,
    val subscription: String,
    val enabled: Boolean,
    val installedAt: Long = System.currentTimeMillis(),
    /** The signed document as imported. */
    val document: String = "",
    /** `[{"id":…,"sourceId":…,"name":…,"origin":…,"enabled":…}]`: the single sources in priority order. */
    val childrenJson: String = "[]",
) {
    /** Ids of the single sources, as songs carry them in [TrackItem.sourceId]. */
    val sourceIds: List<String> by lazy {
        runCatching { org.json.JSONArray(childrenJson).let { list -> List(list.length()) { list.getJSONObject(it).optString("sourceId") } } }
            .getOrDefault(emptyList())
    }
}

data class SyncConflictNotice(
    val id: Long,
    val summary: String,
    val detail: String,
    val createdAt: Long,
)

/** 设置「单击歌曲时」. */
enum class TapSongMode(val label: String) {
    BY_CONTEXT("按场景"),
    INSERT("插播"),
    REPLACE("替换列表"),
    ;

    companion object {
        fun fromStorage(value: String): TapSongMode = entries.firstOrNull { it.name == value } ?: BY_CONTEXT
    }
}

/**
 * Whether a tap on a song row only inserts it (play now, keep the queue). By context that is so in search results
 * and 最近播放 ([keepsQueue]); in playlists, albums, artists and song lists the list becomes the queue.
 */
fun tapInserts(mode: TapSongMode, keepsQueue: Boolean): Boolean = when (mode) {
    TapSongMode.BY_CONTEXT -> keepsQueue
    TapSongMode.INSERT -> true
    TapSongMode.REPLACE -> false
}

enum class PlayMode(val label: String, val description: String) {
    SEQUENTIAL("顺序播放", "播放至最后一首后停止"),
    REPEAT_ALL("列表循环", "播完后自动从第一首继续"),
    REPEAT_ONE("单曲循环", "循环播放当前歌曲"),
    SHUFFLE("随机播放", "随机顺序播放队列歌曲"),
    ;

    fun next(): PlayMode = when (this) {
        SEQUENTIAL -> REPEAT_ALL
        REPEAT_ALL -> REPEAT_ONE
        REPEAT_ONE -> SHUFFLE
        SHUFFLE -> SEQUENTIAL
    }

    companion object {
        fun fromStorage(raw: String): PlayMode =
            entries.firstOrNull { it.name.equals(raw, ignoreCase = true) } ?: SEQUENTIAL
    }
}

enum class PlayerStageStyle(val label: String) {
    SCENE("沉浸场景"),
    VINYL("黑胶"),
    LYRICS("流光"),
    ;

    fun next(): PlayerStageStyle = when (this) {
        SCENE -> VINYL
        VINYL -> LYRICS
        LYRICS -> SCENE
    }

    companion object {
        fun fromStorage(raw: String): PlayerStageStyle = when (raw.uppercase()) {
            "SCENE", "MINIMAL_COVER" -> SCENE
            "VINYL" -> VINYL
            "LYRICS" -> LYRICS
            else -> SCENE
        }
    }
}

enum class ThemePreference(val label: String) {
    LIGHT("浅色"),
    DARK("深色"),
    SYSTEM("系统"),
}

/**
 * Desktop-aligned 8 preset accents + Cover dynamic accent.
 * Matches `internal/app/ui_accent.go` with calibrated light/dark hexes.
 */
enum class AccentPreset(
    val id: String,
    val label: String,
    val swatchHex: Long,
    val lightHex: Long,
    val darkHex: Long,
) {
    CLASSIC_RED("", "经典红", 0xFFE14249, 0xFFE14249, 0xFFF0585B),
    CLAY("clay", "陶土", 0xFFD97757, 0xFFC46343, 0xFFE38A6B),
    AMBER("amber", "琥珀", 0xFFE0A526, 0xFFB87D0E, 0xFFEAB543),
    GREEN("green", "青草", 0xFF4E9E60, 0xFF3B854B, 0xFF62B874),
    TEAL("teal", "湖水", 0xFF2E9191, 0xFF207A7A, 0xFF45B0B0),
    BLUE("blue", "海蓝", 0xFF3D7BD9, 0xFF2E6AC6, 0xFF5A97F0),
    VIOLET("violet", "紫罗兰", 0xFF7C5CD6, 0xFF6A4BC2, 0xFF967AE6),
    ROSE("rose", "玫瑰", 0xFFD6608E, 0xFFC24877, 0xFFE676A1),
    COVER("cover", "封面取色", 0xFFE14249, 0xFFE14249, 0xFFF0585B),
    /** The colour the listener picked; the hexes are only the default before one is picked. */
    CUSTOM("custom", "自定义", 0xFFE14249, 0xFFE14249, 0xFFF0585B),
    ;

    companion object {
        fun fromStorage(raw: String): AccentPreset =
            entries.firstOrNull { it.name.equals(raw, ignoreCase = true) || it.id.equals(raw, ignoreCase = true) }
                ?: CLASSIC_RED
    }
}

enum class SurfaceMaterial(val label: String) {
    SOLID("纯色"),
    FROSTED("柔和磨砂"),
    LIQUID("通透玻璃"),
    ;

    companion object {
        fun fromStorage(raw: String): SurfaceMaterial =
            entries.firstOrNull { it.name.equals(raw, ignoreCase = true) } ?: LIQUID
    }
}

enum class AudioQualityPreference(val label: String) {
    HIRES_FIRST("Hi-Res 优先"),
    LOSSLESS_FIRST("无损优先"),
    HIGH_QUALITY("高品质"),
    STANDARD("标准省流"),
    ;

    companion object {
        fun fromStorage(raw: String): AudioQualityPreference = when (raw.uppercase()) {
            HIGH_QUALITY.name, STANDARD.name -> HIGH_QUALITY
            HIRES_FIRST.name -> HIRES_FIRST
            else -> LOSSLESS_FIRST
        }
    }
}

enum class SearchScope(val label: String) {
    ALL("全部"),
    LOCAL("仅本地"),
    REMOTE("在线音源"),
}
