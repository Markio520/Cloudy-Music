package com.markio520.cloudymusic.data

import android.content.Context
import android.net.Uri
import com.markio520.cloudymusic.core.CloudyCore
import com.markio520.cloudymusic.core.ExportTrackPayload
import com.markio520.cloudymusic.core.PlaylistExportResult
import com.markio520.cloudymusic.model.TrackItem
import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

enum class ExportFormat(
    val id: String,
    val label: String,
    val extension: String,
    val mimeType: String,
) {
    M3U8("m3u8", "M3U8 播放列表", "m3u8", "audio/x-mpegurl"),
    CSV("csv", "CSV 表格", "csv", "text/csv"),
    JSON("json", "JSON 数据", "json", "application/json"),
}

enum class ExportScope(val label: String) {
    FULL("完整歌单"),
    FILTERED("筛选结果"),
    SELECTED("所选歌曲"),
}

/**
 * 歌单真实文件导出器：
 * - 优先委托 Go 共享核心 [CloudyCore.exportPlaylist]；
 * - 在 JVM 单测或原生库不可用时，提供完全一致的纯 Kotlin 回退生成逻辑；
 * - 通过 Android SAF [android.content.ContentResolver.openOutputStream] 写出真实文件。
 */
object PlaylistExporter {

    suspend fun generateExport(
        name: String,
        format: ExportFormat,
        tracks: List<TrackItem>,
        useNativeCore: Boolean = true,
    ): PlaylistExportResult = withContext(Dispatchers.Default) {
        if (useNativeCore) {
            fun field(value: String) = if (format == ExportFormat.CSV) csvText(value) else value
            val payload = tracks.map { t ->
                ExportTrackPayload(
                    title = field(t.title),
                    artist = field(t.artist),
                    album = field(t.album),
                    durationMs = t.durationMs,
                    uri = field(t.uri),
                    sourceId = field(t.sourceId),
                    sourceKey = field(t.sourceKey),
                )
            }
            val coreResult = runCatching {
                CloudyCore.exportPlaylist(
                    name = name,
                    format = format.id,
                    tracks = payload,
                )
            }.getOrNull()
            if (coreResult != null && coreResult.ok && coreResult.data != null) {
                return@withContext coreResult.data!!
            }
        }
        generateFallback(name = name, format = format, tracks = tracks)
    }

    fun generateFallback(
        name: String,
        format: ExportFormat,
        tracks: List<TrackItem>,
    ): PlaylistExportResult {
        val cleanName = name.trim().ifBlank { "Cloudy歌单" }
        return when (format) {
            ExportFormat.M3U8 -> buildM3u8(cleanName, tracks)
            ExportFormat.CSV -> buildCsv(tracks)
            ExportFormat.JSON -> buildJson(cleanName, tracks)
        }
    }

    fun suggestedFileName(playlistName: String, format: ExportFormat): String {
        val sanitized = playlistName
            .trim()
            .replace(Regex("[/\\\\:*?\"<>|\\r\\n]+"), "_")
            .trim('.', ' ')
            .ifBlank { "Cloudy歌单" }
            .take(64)
        return "$sanitized.${format.extension}"
    }

    suspend fun writeExportToUri(
        context: Context,
        uri: Uri,
        content: String,
    ): Result<Unit> = withContext(Dispatchers.IO) {
        runCatching {
            val stream = context.contentResolver.openOutputStream(uri, "wt")
                ?: context.contentResolver.openOutputStream(uri)
                ?: throw IOException("无法打开目标文件写入流")
            stream.use { out ->
                out.write(content.toByteArray(Charsets.UTF_8))
                out.flush()
            }
        }
    }

    private fun buildM3u8(name: String, tracks: List<TrackItem>): PlaylistExportResult {
        val sb = StringBuilder()
        sb.append("#EXTM3U\n")
        sb.append("#PLAYLIST:").append(sanitizeSingleLine(name)).append('\n')
        var count = 0
        var skipped = 0
        for (track in tracks) {
            val uri = track.uri.trim()
            if (uri.isBlank()) {
                skipped++
                continue
            }
            val durationSec = if (track.durationMs > 0L) track.durationMs / 1000L else -1L
            val title = sanitizeSingleLine(track.title.ifBlank { "未知曲目" })
            val artist = sanitizeSingleLine(track.artist)
            val display = if (artist.isNotBlank()) "$artist - $title" else title
            sb.append("#EXTINF:").append(durationSec).append(',').append(display).append('\n')
            sb.append(sanitizeSingleLine(uri)).append('\n')
            count++
        }
        return PlaylistExportResult(
            content = sb.toString(),
            mimeType = ExportFormat.M3U8.mimeType,
            extension = ExportFormat.M3U8.extension,
            count = count,
            skipped = skipped,
        )
    }

    private fun buildCsv(tracks: List<TrackItem>): PlaylistExportResult {
        val sb = StringBuilder()
        sb.append("title,artist,album,duration_ms,uri,source_id,source_key\n")
        for (track in tracks) {
            sb.append(escapeCsv(track.title)).append(',')
            sb.append(escapeCsv(track.artist)).append(',')
            sb.append(escapeCsv(track.album)).append(',')
            sb.append(track.durationMs).append(',')
            sb.append(escapeCsv(track.uri)).append(',')
            sb.append(escapeCsv(track.sourceId)).append(',')
            sb.append(escapeCsv(track.sourceKey)).append('\n')
        }
        return PlaylistExportResult(
            content = sb.toString(),
            mimeType = ExportFormat.CSV.mimeType,
            extension = ExportFormat.CSV.extension,
            count = tracks.size,
            skipped = 0,
        )
    }

    private fun buildJson(name: String, tracks: List<TrackItem>): PlaylistExportResult {
        val arr = JSONArray()
        for (track in tracks) {
            arr.put(
                JSONObject().apply {
                    put("title", track.title)
                    put("artist", track.artist)
                    put("album", track.album)
                    put("durationMs", track.durationMs)
                    put("uri", track.uri)
                    put("sourceId", track.sourceId)
                    put("sourceKey", track.sourceKey)
                },
            )
        }
        val root = JSONObject().apply {
            put("name", name)
            put("format", "cloudy-playlist-v1")
            put("count", tracks.size)
            put("tracks", arr)
        }
        return PlaylistExportResult(
            content = root.toString(2),
            mimeType = ExportFormat.JSON.mimeType,
            extension = ExportFormat.JSON.extension,
            count = tracks.size,
            skipped = 0,
        )
    }

    private fun csvText(raw: String): String =
        if (raw.trimStart().firstOrNull() in listOf('=', '+', '-', '@')) "'$raw" else raw

    internal fun escapeCsv(raw: String): String {
        val value = csvText(raw)
        val needsQuote = value.any { it == ',' || it == '"' || it == '\n' || it == '\r' }
        if (!needsQuote) return value
        return buildString(value.length + 2) {
            append('"')
            for (ch in value) {
                if (ch == '"') append("\"\"") else append(ch)
            }
            append('"')
        }
    }

    private fun sanitizeSingleLine(raw: String): String =
        raw.replace('\r', ' ').replace('\n', ' ').trim()
}
