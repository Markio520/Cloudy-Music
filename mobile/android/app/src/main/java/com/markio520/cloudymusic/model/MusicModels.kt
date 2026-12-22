package com.markio520.cloudymusic.model

import com.markio520.cloudymusic.core.CloudSong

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
) {
    val isLocal: Boolean get() = sourceId == "local"

    val qualityBadge: String
        get() {
            val fmt = format.uppercase()
            return when {
                sampleRateHz > 48000 || fmt == "DSD" || fmt == "DFF" || fmt == "DSF" -> "Hi-Res"
                fmt == "FLAC" || fmt == "WAV" || fmt == "ALAC" || fmt == "APE" -> "SQ"
                bitrateKbps >= 320 -> "HQ"
                fmt.isNotBlank() -> fmt.take(4)
                isLocal -> "LOCAL"
                else -> "STD"
            }
        }

    fun toCloudSong(): CloudSong = CloudSong(
        source = sourceId.ifBlank { "local" },
        key = sourceKey.ifBlank { identityKey },
        title = title,
        artist = artist,
        album = album,
        duration = durationMs,
    )
}

data class PlaylistItem(
    val id: String,
    val name: String,
    val trackCount: Int = 0,
    val coverUri: String = "",
    val createdAt: Long = System.currentTimeMillis(),
    val updatedAt: Long = System.currentTimeMillis(),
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
    val sourcesJson: String,
    val enabled: Boolean,
    val installedAt: Long = System.currentTimeMillis(),
)

data class SyncConflictNotice(
    val id: Long,
    val summary: String,
    val detail: String,
    val createdAt: Long,
)

enum class PlayMode {
    SEQUENTIAL,
    REPEAT_ONE,
    SHUFFLE,
}

enum class PlayerStageStyle(val label: String) {
    SCENE("换景"),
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
    LOSSLESS_FIRST("无损优先"),
    HIGH_QUALITY("高清 320k"),
    STANDARD("标准省流"),
    ;

    companion object {
        fun fromStorage(raw: String): AudioQualityPreference =
            entries.firstOrNull { it.name.equals(raw, ignoreCase = true) } ?: LOSSLESS_FIRST
    }
}

enum class SearchScope(val label: String) {
    ALL("全部源"),
    LOCAL("仅本地"),
    REMOTE("声明式源"),
}
