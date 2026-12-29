package com.markio520.cloudymusic.data

import android.content.Context
import android.net.Uri
import com.markio520.cloudymusic.core.CloudyCore
import com.markio520.cloudymusic.core.CoreResult
import com.markio520.cloudymusic.core.ExportTrackPayload
import com.markio520.cloudymusic.core.PlaylistExportResult
import com.markio520.cloudymusic.data.local.LocalAudioScanner
import com.markio520.cloudymusic.model.TrackItem
import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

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

/** Playlist files. Their text is made by the shared core, the same as on the desktop. */
object PlaylistExporter {
    fun summary(result: PlaylistExportResult): String =
        if (result.skipped > 0) "${result.count} 首，跳过 ${result.skipped} 首无路径歌曲" else "共 ${result.count} 首"


    /** The clipboard passes everything through one small system buffer; a larger text ends the app. */
    fun fitsClipboard(text: String): Boolean = text.toByteArray().size <= 200 * 1024

    /** With the places of the files, for other players and for importing it again. */
    suspend fun export(context: Context, name: String, format: ExportFormat, tracks: List<TrackItem>): CoreResult<PlaylistExportResult> =
        withContext(Dispatchers.IO) { export(name, format, tracks, LocalAudioScanner.filePaths(context, tracks)) }

    suspend fun export(name: String, format: ExportFormat, tracks: List<TrackItem>, paths: Map<String, String> = emptyMap()): CoreResult<PlaylistExportResult> =
        CloudyCore.exportPlaylist(
            name = name,
            format = format.id,
            tracks = tracks.map { t ->
                ExportTrackPayload(
                    title = t.title,
                    artist = t.artist,
                    album = t.album,
                    durationMs = t.durationMs,
                    path = paths[t.identityKey].orEmpty(),
                    sourceId = t.sourceId,
                    sourceKey = t.sourceKey,
                )
            },
        )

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
}
