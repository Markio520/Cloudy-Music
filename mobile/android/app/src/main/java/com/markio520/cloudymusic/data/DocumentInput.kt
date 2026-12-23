package com.markio520.cloudymusic.data

import android.content.Context
import android.net.Uri
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.InputStream

internal const val PLAYLIST_LIMIT = 16 * 1024 * 1024
internal const val LYRICS_LIMIT = 2 * 1024 * 1024
internal const val SOURCE_LIMIT = 1024 * 1024

internal fun InputStream.readDocumentText(limit: Int): String {
    val output = ByteArrayOutputStream()
    val chunk = ByteArray(8192)
    while (true) {
        val count = read(chunk, 0, minOf(chunk.size, limit - output.size() + 1))
        if (count < 0) break
        require(count > 0 && output.size() + count <= limit)
        output.write(chunk, 0, count)
    }
    return output.toString("UTF-8")
}

// External file managers may still send file:// URIs. Never let them select
// a file in our private data directory or re-export our own provider.
internal fun Context.acceptExternalUri(uri: Uri): Boolean = when (uri.scheme) {
    "content" -> !uri.authority.isNullOrBlank() && !uri.authority.orEmpty().substringAfterLast('@').startsWith("$packageName.")
    "file" -> runCatching {
        val file = File(requireNotNull(uri.path)).canonicalFile
        file.isFile && file.canRead() && !file.startsWith(dataDir.canonicalFile) &&
            (file.startsWith(File("/storage")) || file.startsWith(File("/mnt/media_rw")))
    }.getOrDefault(false)
    else -> false
}
