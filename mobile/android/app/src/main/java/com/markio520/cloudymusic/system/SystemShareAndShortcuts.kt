package com.markio520.cloudymusic.system

import android.content.ClipData
import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.core.content.FileProvider
import androidx.core.content.pm.ShortcutInfoCompat
import androidx.core.content.pm.ShortcutManagerCompat
import androidx.core.graphics.drawable.IconCompat
import com.markio520.cloudymusic.MainActivity
import com.markio520.cloudymusic.R
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.TrackItem
import java.io.File

/**
 * N03: System sharing (track info, authorized audio file, playlist export file)
 * and home screen / app-icon shortcuts.
 */
object SystemShareAndShortcuts {

    const val ACTION_SHORTCUT_SEARCH = "com.markio520.cloudymusic.action.SHORTCUT_SEARCH"
    const val ACTION_SHORTCUT_FAVORITES = "com.markio520.cloudymusic.action.SHORTCUT_FAVORITES"
    const val ACTION_SHORTCUT_RECENT = "com.markio520.cloudymusic.action.SHORTCUT_RECENT"
    const val ACTION_SHORTCUT_FM = "com.markio520.cloudymusic.action.SHORTCUT_FM"
    const val ACTION_SHORTCUT_PLAYLIST = "com.markio520.cloudymusic.action.SHORTCUT_PLAYLIST"
    const val EXTRA_PLAYLIST_ID = "extra_playlist_id"

    private const val FILE_PROVIDER_SUFFIX = ".fileprovider"

    /**
     * Shares plain-text track metadata (never leaks device-local absolute paths or tokens).
     */
    fun shareTrackInfo(context: Context, track: TrackItem): Boolean {
        val text = buildString {
            append(track.title)
            if (track.artist.isNotBlank()) append(" - ").append(track.artist)
            if (track.album.isNotBlank()) append("\n专辑：").append(track.album)
            append("\n来自 Cloudy")
        }
        return shareText(context, track.title, text)
    }

    /** False when nothing on the phone can take it. */
    fun shareText(context: Context, subject: String, text: String): Boolean {
        val intent = Intent(Intent.ACTION_SEND).apply {
            type = "text/plain"
            putExtra(Intent.EXTRA_SUBJECT, subject)
            putExtra(Intent.EXTRA_TEXT, text)
        }
        return runCatching {
            context.startActivity(Intent.createChooser(intent, subject).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            true
        }.getOrDefault(false)
    }

    /**
     * Checks whether a track has a local/authorized audio file eligible for sharing.
     * Unlicensed online streams or pending placeholders are rejected.
     */
    fun canShareAudioFile(track: TrackItem): Boolean {
        if (track.identityKey.startsWith("import:") || track.uri.isBlank()) return false
        return track.uri.startsWith("content://") || track.uri.startsWith("file://") || File(track.uri).isFile
    }

    /**
     * Shares a local audio file that the user owns/authorized via content URI or FileProvider.
     */
    fun shareAudioFile(context: Context, track: TrackItem): Result<Unit> {
        if (!canShareAudioFile(track)) {
            return Result.failure(IllegalStateException("当前曲目不是本机可分享的音频文件"))
        }
        return runCatching {
            val shareUri: Uri = when {
                track.uri.startsWith("content://") -> Uri.parse(track.uri)
                else -> {
                    val file = if (track.uri.startsWith("file://")) {
                        File(Uri.parse(track.uri).path ?: "")
                    } else {
                        File(track.uri)
                    }
                    require(file.isFile) { "本地音频文件不存在" }
                    FileProvider.getUriForFile(context, context.packageName + FILE_PROVIDER_SUFFIX, file)
                }
            }
            val intent = Intent(Intent.ACTION_SEND).apply {
                type = "audio/*"
                putExtra(Intent.EXTRA_STREAM, shareUri)
                clipData = ClipData.newRawUri(track.title, shareUri)
                putExtra(Intent.EXTRA_SUBJECT, track.title)
                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            }
            context.startActivity(Intent.createChooser(intent, "分享音频文件").addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        }
    }

    /**
     * Shares an exported playlist file (M3U8/CSV/JSON) written into cacheDir/shared_exports/.
     */
    fun sharePlaylistFile(
        context: Context,
        playlistName: String,
        content: String,
        extension: String,
        mimeType: String,
    ): Result<Unit> {
        if (content.isBlank()) return Result.failure(IllegalArgumentException("歌单导出内容为空"))
        return runCatching {
            require(extension.lowercase() in setOf("m3u8", "csv", "json", "m3u")) { "不支持的歌单格式" }
            val dir = exportDir(context)
            val safeName = playlistName.replace(Regex("[\\\\/:*?\"<>|\\s]+"), "_").ifBlank { "cloudy_playlist" }
            val outFile = File.createTempFile("${safeName.take(48)}-pl-", ".$extension", dir)
            outFile.writeText(content, Charsets.UTF_8)
            val uri = FileProvider.getUriForFile(context, context.packageName + FILE_PROVIDER_SUFFIX, outFile)
            val intent = Intent(Intent.ACTION_SEND).apply {
                type = mimeType
                putExtra(Intent.EXTRA_STREAM, uri)
                clipData = ClipData.newRawUri(playlistName, uri)
                putExtra(Intent.EXTRA_SUBJECT, "$playlistName.$extension")
                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            }
            context.startActivity(Intent.createChooser(intent, "分享歌单文件").addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        }
    }

    /** The folder for shared files, without those older than a day. */
    private fun exportDir(context: Context): File {
        val dir = File(context.cacheDir, "shared_exports").apply { mkdirs() }
        val cutoff = System.currentTimeMillis() - 24L * 3600L * 1000L
        dir.listFiles()?.forEach { f ->
            if (f.lastModified() < cutoff) f.delete()
        }
        return dir
    }

    /** Hands a picture to the system share sheet. Writes a file: not for the main thread. */
    fun shareImage(context: Context, image: android.graphics.Bitmap, title: String): Result<Unit> = runCatching {
        val file = File.createTempFile("lyrics-", ".png", exportDir(context))
        file.outputStream().use { check(image.compress(android.graphics.Bitmap.CompressFormat.PNG, 100, it)) }
        val uri = FileProvider.getUriForFile(context, context.packageName + FILE_PROVIDER_SUFFIX, file)
        val intent = Intent(Intent.ACTION_SEND).apply {
            type = "image/png"
            putExtra(Intent.EXTRA_STREAM, uri)
            clipData = android.content.ClipData.newRawUri(title, uri)
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        }
        context.startActivity(Intent.createChooser(intent, title).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }

    /**
     * Pins a user playlist as a home-screen shortcut via ShortcutManagerCompat.
     */
    fun pinPlaylistShortcut(context: Context, playlist: PlaylistItem): Result<Boolean> {
        if (!ShortcutManagerCompat.isRequestPinShortcutSupported(context)) {
            return Result.success(false)
        }
        return runCatching {
            val intent = Intent(context, MainActivity::class.java).apply {
                action = ACTION_SHORTCUT_PLAYLIST
                putExtra(EXTRA_PLAYLIST_ID, playlist.id)
                addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP)
            }
            val shortcut = ShortcutInfoCompat.Builder(context, "playlist_${playlist.id}")
                .setShortLabel(playlist.name.take(16).ifBlank { "歌单" })
                .setLongLabel("${playlist.name} (${playlist.trackCount}首)")
                .setIcon(IconCompat.createWithResource(context, R.mipmap.ic_launcher))
                .setIntent(intent)
                .build()
            ShortcutManagerCompat.requestPinShortcut(context, shortcut, null)
        }
    }
}
