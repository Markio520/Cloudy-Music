package com.markio520.cloudymusic.data.audio

import android.app.RecoverableSecurityException
import android.content.Context
import android.content.IntentSender
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.os.Build
import android.os.ParcelFileDescriptor
import android.provider.DocumentsContract
import android.provider.MediaStore
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.core.CloudyCore
import com.markio520.cloudymusic.data.sampleSize
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import java.io.IOException
import java.nio.ByteBuffer
import java.nio.channels.FileChannel
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

internal data class TagDraft(
    val title: String,
    val artist: String,
    val album: String,
    val year: String,
    val number: String,
    val cover: String = "",
) {
    fun error(): String? = when {
        title.isBlank() -> "请填写歌曲名称"
        year.isNotBlank() && (year.toIntOrNull() ?: 0) !in 1..9999 -> "年份应为 1 到 9999"
        number.isNotBlank() && ((number.substringBefore('/').toIntOrNull() ?: 0) !in 1..9999 ||
            '/' in number && (number.substringAfter('/').toIntOrNull() ?: 0) !in (number.substringBefore('/').toIntOrNull() ?: 1)..9999) ->
            "曲目编号请填写 1 到 9999，或使用 3/12 这样的格式"
        else -> null
    }

    fun applyTo(track: TrackItem, artwork: String?) = track.copy(
        title = title.trim(), artist = artist.trim(), album = album.trim(),
        year = year.toIntOrNull() ?: 0, trackNumber = number.substringBefore('/').toIntOrNull() ?: 0,
        totalTrackCount = number.substringAfter('/', "").toIntOrNull() ?: 0,
        coverUri = artwork ?: track.coverUri,
    )
}

internal fun TrackItem.tagExtension(): String? {
    val cueNumber = identityKey.substringAfterLast('#', "").toIntOrNull()
    if (!isLocal || startMs != 0L || endMs != 0L || cueNumber != null && sourceKey.endsWith("#$cueNumber")) return null
    if (!uri.startsWith("content://") && !uri.startsWith("file://")) return null
    return format.ifBlank { uri.substringAfterLast('.') }.lowercase().takeIf { it == "mp3" || it == "flac" }
}

internal class TagWritePermission(val sender: IntentSender?) : Exception()
internal class TagWriteFailure(message: String, val retainBackup: Boolean = false) : Exception(message)

internal fun sameTagDocument(original: Uri, selected: Uri): Boolean = original == selected ||
    original.authority == selected.authority && original.scheme == "content" && selected.scheme == "content" &&
        runCatching { DocumentsContract.getDocumentId(original) == DocumentsContract.getDocumentId(selected) }.getOrDefault(false)

private fun openWritable(context: Context, uri: Uri): ParcelFileDescriptor {
    val resolver = context.contentResolver
    try {
        return resolver.openFileDescriptor(uri, "rw") ?: throw IOException()
    } catch (e: SecurityException) {
        val sender = when {
            Build.VERSION.SDK_INT >= 30 && uri.authority == MediaStore.AUTHORITY ->
                runCatching { MediaStore.createWriteRequest(resolver, listOf(uri)).intentSender }.getOrNull()
            Build.VERSION.SDK_INT >= 29 && e is RecoverableSecurityException -> e.userAction.actionIntent.intentSender
            else -> null
        }
        throw TagWritePermission(sender)
    }
}

private fun saveArtwork(context: Context, source: Uri): File {
    val resolver = context.contentResolver
    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    resolver.openInputStream(source).use { BitmapFactory.decodeStream(it, null, bounds) }
    if (bounds.outWidth < 1 || bounds.outHeight < 1) throw IOException()
    val options = BitmapFactory.Options().apply {
        inSampleSize = sampleSize(bounds.outWidth, bounds.outHeight, 1280)
        while (maxOf(bounds.outWidth, bounds.outHeight) / inSampleSize > 2048) inSampleSize *= 2
    }
    val bitmap = resolver.openInputStream(source).use { BitmapFactory.decodeStream(it, null, options) } ?: throw IOException()
    val file = File.createTempFile("cover-", ".jpg", File(context.filesDir, "tag-covers").apply { mkdirs() })
    try {
        file.outputStream().use { if (!bitmap.compress(Bitmap.CompressFormat.JPEG, 92, it)) throw IOException() }
        return file
    } catch (e: Exception) {
        file.delete()
        throw e
    } finally {
        bitmap.recycle()
    }
}

private fun FileChannel.matches(file: File): Boolean {
    if (size() != file.length()) return false
    position(0L)
    val buffer = ByteBuffer.allocate(64 * 1024)
    val expected = ByteBuffer.allocate(buffer.capacity())
    file.inputStream().use { source ->
        while (true) {
            buffer.clear()
            val n = read(buffer)
            if (n < 0) return source.channel.position() == file.length()
            if (n == 0) return false
            expected.clear()
            expected.limit(n)
            while (expected.hasRemaining()) if (source.channel.read(expected) <= 0) return false
            buffer.flip()
            expected.flip()
            if (buffer != expected) return false
        }
    }
}

/** Both channels refer to the same seekable document. Never open a provider in truncating mode. */
internal fun replaceTagBytes(input: FileChannel, output: FileChannel, backup: File, edited: File) {
    fun write(file: File) {
        output.position(0L)
        val buffer = ByteBuffer.allocate(64 * 1024)
        file.inputStream().use { source ->
            while (true) {
                buffer.clear()
                val n = source.channel.read(buffer)
                if (n < 0) break
                buffer.flip()
                while (buffer.hasRemaining()) if (output.write(buffer) <= 0) throw IOException()
            }
        }
        output.truncate(file.length())
        output.force(true)
        if (!input.matches(file)) throw IOException()
    }
    if (edited.length() == 0L || !input.matches(backup)) throw TagWriteFailure("文件已发生变化，请重新打开歌曲详情")
    try {
        write(edited)
    } catch (failure: Exception) {
        try {
            write(backup)
        } catch (_: Exception) {
            throw TagWriteFailure("写入中断，原件备份已保留在 ${backup.absolutePath}", retainBackup = true)
        }
        throw TagWriteFailure("写入失败，已恢复原文件，请检查存储空间与写入权限")
    }
}

private val tagWriteLock = Mutex()

internal suspend fun saveTrackTags(
    app: CloudyApp,
    track: TrackItem,
    initial: TagDraft,
    draft: TagDraft,
    writeFile: Boolean,
    selected: Uri?,
): TrackItem = withContext(Dispatchers.IO) {
    tagWriteLock.withLock {
        draft.error()?.let { throw TagWriteFailure(it) }
        val artwork = draft.cover.takeIf { it.isNotBlank() }?.let {
            try {
                saveArtwork(app, Uri.parse(it))
            } catch (_: Exception) {
                throw TagWriteFailure("无法读取封面，请重新选择图片并检查存储空间")
            }
        }
        var keepArtwork = false
        try {
            val cover = artwork?.let { Uri.fromFile(it).toString() }
            val updated = draft.applyTo(track, cover)
            if (writeFile) {
                val ext = track.tagExtension() ?: throw TagWriteFailure("仅支持完整的本地 MP3 或 FLAC 文件")
                val original = Uri.parse(track.uri)
                if (selected != null && !sameTagDocument(original, selected)) throw TagWriteFailure("请选择原来的音频文件")
                val db = app.repository.db
                if (db.getTrack(track.identityKey)?.uri != track.uri) throw TagWriteFailure("曲库记录已变化，请重新扫描后再试")
                openWritable(app, selected ?: original).use { descriptor ->
                    val backup = File.createTempFile("original-", ".$ext", app.noBackupFilesDir)
                    var retainBackup = false
                    try {
                        ParcelFileDescriptor.AutoCloseInputStream(ParcelFileDescriptor.dup(descriptor.fileDescriptor)).use { input ->
                            if (input.channel.size() <= 0L) throw TagWriteFailure("文件为空或存储位置不支持安全写入")
                            backup.outputStream().use { out -> input.copyTo(out); out.fd.sync() }
                            val edited = File.createTempFile("tags-", ".$ext", app.cacheDir)
                            try {
                                backup.copyTo(edited, overwrite = true)
                                val result = CloudyCore.writeTrackTags(
                                    edited.path, ext, updated.title, updated.artist, updated.album,
                                    coverPath = artwork?.path.orEmpty(), year = updated.year, trackNumber = updated.trackNumber,
                                    totalTrackCount = updated.totalTrackCount, edit = true,
                                    preserveYear = initial.year == draft.year && app.proAudio.getTagOverride(track.identityKey)?.year.isNullOrBlank(),
                                    preserveTrack = initial.number == draft.number && app.proAudio.getTagOverride(track.identityKey)?.trackNumber.isNullOrBlank(),
                                )
                                if (!result.ok) throw TagWriteFailure(result.error.ifBlank { "无法写入这个文件的标签" })
                                ParcelFileDescriptor.AutoCloseOutputStream(ParcelFileDescriptor.dup(descriptor.fileDescriptor)).use { output ->
                                    try {
                                        replaceTagBytes(input.channel, output.channel, backup, edited)
                                    } catch (failure: TagWriteFailure) {
                                        retainBackup = failure.retainBackup
                                        throw failure
                                    }
                                }
                            } finally {
                                edited.delete()
                            }
                        }
                    } finally {
                        if (!retainBackup) backup.delete()
                    }
                }
            }
            withContext(NonCancellable) {
                try {
                    if (writeFile) {
                        val stored = app.repository.db.getTrack(track.identityKey)
                        if (stored?.uri != track.uri) throw IOException()
                        app.repository.db.upsertTracks(listOf(draft.applyTo(stored, cover)))
                        keepArtwork = true
                    }
                    app.proAudio.saveEditedTags(updated, writeFile, artwork != null)
                    keepArtwork = true
                } catch (_: Exception) {
                    throw TagWriteFailure(if (writeFile) "文件已写入，曲库同步失败，请重新扫描" else "未能保存本地修改，请检查存储空间")
                }
            }
            updated
        } finally {
            if (!keepArtwork) artwork?.delete()
        }
    }
}
