package com.markio520.cloudymusic.system

import android.content.ContentUris
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.media.RingtoneManager
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import android.provider.OpenableColumns
import android.provider.Settings
import android.webkit.MimeTypeMap
import androidx.annotation.RequiresApi
import java.io.File
import java.io.FileInputStream
import java.io.IOException
import java.io.InputStream

enum class RingtoneKind(val label: String, internal val type: Int, internal val folder: String) {
    CALL("来电铃声", RingtoneManager.TYPE_RINGTONE, Environment.DIRECTORY_RINGTONES),
    ALARM("闹钟铃声", RingtoneManager.TYPE_ALARM, Environment.DIRECTORY_ALARMS),
}

/**
 * Makes a song the system ringtone. The system can only play a ringtone it can read, so the file is copied
 * into the shared Ringtones / Alarms folder (no storage permission needed from Android 10), and changing the
 * default takes 「修改系统设置」, which only the user can switch on in system settings.
 */
object Ringtones {

    val supported: Boolean get() = Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q

    fun canWrite(context: Context): Boolean = Settings.System.canWrite(context)

    fun permissionIntent(context: Context): Intent =
        Intent(Settings.ACTION_MANAGE_WRITE_SETTINGS, Uri.parse("package:" + context.packageName))

    /** File name of the copy: the song, safe for any file system, with the source's own extension. */
    internal fun fileName(title: String, artist: String, extension: String): String {
        val name = listOf(artist, title).filter { it.isNotBlank() }.joinToString(" - ")
            .replace(Regex("[\\\\/:*?\"<>|\\p{Cntrl}]+"), "_").trim().take(80).ifBlank { "Cloudy" }
        return if (extension.isBlank()) name else "$name.$extension"
    }

    /** Copies [source] (content://, file:// or a path) and makes it the default. Not for the main thread. */
    @RequiresApi(Build.VERSION_CODES.Q)
    fun set(context: Context, source: String, title: String, artist: String, kind: RingtoneKind): Result<Unit> = runCatching {
        check(canWrite(context)) { "还没有允许修改系统设置" }
        val uri = copy(context, source, title, artist, kind)
        RingtoneManager.setActualDefaultRingtoneUri(context, kind.type, uri)
    }

    @RequiresApi(Build.VERSION_CODES.Q)
    internal fun copy(context: Context, source: String, title: String, artist: String, kind: RingtoneKind): Uri {
        val resolver = context.contentResolver
        val from = Uri.parse(source)
        val isContent = from.scheme == "content"
        val file = if (isContent) null else File(if (from.scheme == "file") from.path.orEmpty() else source)
        val sourceName = file?.name ?: resolver.query(from, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)
            ?.use { c -> if (c.moveToFirst()) c.getString(0) else null }.orEmpty()
        val extension = sourceName.substringAfterLast('.', "").lowercase()
        val mime = (if (isContent) resolver.getType(from) else null)
            ?: MimeTypeMap.getSingleton().getMimeTypeFromExtension(extension)
            ?: "audio/mpeg"
        val input: InputStream = if (file != null) {
            FileInputStream(file)
        } else {
            resolver.openInputStream(from) ?: throw IOException("读不到这首歌的文件")
        }
        val values = ContentValues().apply {
            put(MediaStore.Audio.Media.DISPLAY_NAME, fileName(title, artist, extension))
            put(MediaStore.Audio.Media.TITLE, title)
            put(MediaStore.Audio.Media.MIME_TYPE, mime)
            put(MediaStore.Audio.Media.RELATIVE_PATH, kind.folder + "/Cloudy")
            put(MediaStore.Audio.Media.IS_MUSIC, 0)
            put(MediaStore.Audio.Media.IS_RINGTONE, if (kind == RingtoneKind.CALL) 1 else 0)
            put(MediaStore.Audio.Media.IS_ALARM, if (kind == RingtoneKind.ALARM) 1 else 0)
            put(MediaStore.Audio.Media.IS_PENDING, 1)
        }
        return input.use { stream ->
            val target = resolver.insert(MediaStore.Audio.Media.getContentUri(MediaStore.VOLUME_EXTERNAL_PRIMARY), values)
                ?: throw IOException("系统没有接受这个文件")
            try {
                resolver.openOutputStream(target)?.use { stream.copyTo(it) } ?: throw IOException("铃声文件写不进去")
                resolver.update(target, ContentValues().apply { put(MediaStore.Audio.Media.IS_PENDING, 0) }, null, null)
            } catch (e: Exception) {
                resolver.delete(target, null, null)
                throw e
            }
            ContentUris.withAppendedId(MediaStore.Audio.Media.EXTERNAL_CONTENT_URI, ContentUris.parseId(target))
        }
    }
}
