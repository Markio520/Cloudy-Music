package com.markio520.cloudymusic.data

import android.content.Context
import android.net.Uri
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.InputStream
import java.nio.ByteBuffer
import java.nio.charset.CharacterCodingException
import java.nio.charset.Charset

internal const val PLAYLIST_LIMIT = 16 * 1024 * 1024
internal const val LYRICS_LIMIT = 2 * 1024 * 1024
internal const val SOURCE_LIMIT = 1024 * 1024

internal fun InputStream.readDocumentText(limit: Int): String = decodeText(readDocument(limit))

internal fun InputStream.readDocument(limit: Int): ByteArray {
    val output = ByteArrayOutputStream()
    val chunk = ByteArray(8192)
    while (true) {
        val count = read(chunk, 0, minOf(chunk.size, limit - output.size() + 1))
        if (count < 0) break
        require(count > 0 && output.size() + count <= limit)
        output.write(chunk, 0, count)
    }
    return output.toByteArray()
}

/** Same rule as the desktop version: byte order mark, then strict UTF-8, else GB18030. */
internal fun decodeText(bytes: ByteArray): String {
    fun startsWith(vararg mark: Int) = bytes.size >= mark.size && mark.indices.all { bytes[it] == mark[it].toByte() }
    return when {
        startsWith(0xEF, 0xBB, 0xBF) -> String(bytes, 3, bytes.size - 3, Charsets.UTF_8)
        startsWith(0xFF, 0xFE) -> String(bytes, 2, bytes.size - 2, Charsets.UTF_16LE)
        startsWith(0xFE, 0xFF) -> String(bytes, 2, bytes.size - 2, Charsets.UTF_16BE)
        else -> try {
            Charsets.UTF_8.newDecoder().decode(ByteBuffer.wrap(bytes)).toString()
        } catch (_: CharacterCodingException) {
            String(bytes, Charset.forName("GB18030"))
        }
    }
}

// Other apps may still send file:// URIs. Never let them select a file of our own, in private or shared
// storage (SD cards included), or re-export our own provider.
internal fun Context.acceptExternalUri(uri: Uri): Boolean = when (uri.scheme) {
    "content" -> {
        val authority = uri.authority.orEmpty().substringAfterLast('@')
        authority.isNotBlank() && !authority.startsWith("$packageName.") &&
            packageManager.resolveContentProvider(authority, 0)?.packageName != packageName
    }
    "file" -> runCatching {
        val file = File(requireNotNull(uri.path))
        isForeignFile(file, ownDirectories()) && file.isFile && file.canRead()
    }.getOrDefault(false)
    else -> false
}

private fun Context.ownDirectories(): List<File> = listOf(dataDir, createDeviceProtectedStorageContext().dataDir) +
    // `…/Android/data/<package>/files` on every volume; its parent is the whole directory of the app.
    getExternalFilesDirs(null).mapNotNull { it?.parentFile } +
    externalMediaDirs.filterNotNull() + obbDirs.filterNotNull()

/** Whether [file], links resolved, is on shared storage and outside every one of [own]. */
internal fun isForeignFile(
    file: File,
    own: List<File>,
    storage: List<File> = listOf(File("/storage"), File("/mnt/media_rw")),
): Boolean {
    val real = file.canonicalFile
    return storage.any { real.startsWith(it) } && own.none { real.startsWith(it.canonicalFile) }
}
