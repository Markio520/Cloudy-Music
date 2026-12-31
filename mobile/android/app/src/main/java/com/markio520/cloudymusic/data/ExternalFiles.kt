package com.markio520.cloudymusic.data

import android.annotation.SuppressLint
import android.content.ContentResolver
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.StatFs
import android.os.storage.StorageManager
import android.provider.OpenableColumns
import java.io.File
import java.io.IOException
import java.security.MessageDigest
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

/** What a file handed over by another app is, judged by its name, then its first bytes, then the stated type. */
internal enum class ExternalKind { PLAYLIST, AUDIO, UNKNOWN }

internal val playlistExtensions = listOf("m3u", "m3u8", "csv", "xlsx", "json", "txt")
internal const val XLSX_MIME = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
private val AudioExtensions = setOf(
    "mp3", "flac", "wav", "m4a", "m4b", "aac", "ogg", "oga", "opus", "ape", "dsf", "dff", "wma", "aif", "aiff", "amr", "mka", "mp4",
)

internal fun externalKind(displayName: String, mime: String, head: ByteArray): ExternalKind {
    val extension = displayName.substringAfterLast('.', "").lowercase()
    if (extension in playlistExtensions) return ExternalKind.PLAYLIST
    if (extension in AudioExtensions) return ExternalKind.AUDIO
    fun has(text: String, at: Int = 0) =
        head.size >= at + text.length && text.indices.all { head[at + it] == text[it].code.toByte() }
    val bom = if (head.size >= 3 && head[0] == 0xEF.toByte() && head[1] == 0xBB.toByte() && head[2] == 0xBF.toByte()) 3 else 0
    if (has("#EXTM3U", bom)) return ExternalKind.PLAYLIST
    val mpegFrame = head.size >= 2 && head[0] == 0xFF.toByte() && (head[1].toInt() and 0xE0) == 0xE0
    if (has("ID3") || has("fLaC") || has("OggS") || has("MAC ") || has("DSD ") || has("FRM8") || has("FORM") ||
        has("RIFF") && has("WAVE", 8) || has("ftyp", 4) || mpegFrame
    ) return ExternalKind.AUDIO
    val type = mime.substringBefore(';').trim().lowercase()
    return when {
        "mpegurl" in type || type in setOf("text/csv", "text/comma-separated-values", "application/json", XLSX_MIME) -> ExternalKind.PLAYLIST
        type.startsWith("audio/") || type == "application/ogg" || type == "application/flac" -> ExternalKind.AUDIO
        else -> ExternalKind.UNKNOWN
    }
}

/** Every file an intent carries, once: the opened one, the shared one(s) and those only in clipData. */
internal fun externalUris(intent: Intent): List<Uri> {
    @Suppress("DEPRECATION")
    val shared = when {
        intent.action == Intent.ACTION_SEND_MULTIPLE && Build.VERSION.SDK_INT >= 33 ->
            intent.getParcelableArrayListExtra(Intent.EXTRA_STREAM, Uri::class.java).orEmpty()
        intent.action == Intent.ACTION_SEND_MULTIPLE -> intent.getParcelableArrayListExtra<Uri>(Intent.EXTRA_STREAM).orEmpty()
        Build.VERSION.SDK_INT >= 33 -> listOfNotNull(intent.getParcelableExtra(Intent.EXTRA_STREAM, Uri::class.java))
        else -> listOfNotNull(intent.getParcelableExtra<Uri>(Intent.EXTRA_STREAM))
    }
    val clip = intent.clipData?.let { data -> (0 until data.itemCount).mapNotNull { data.getItemAt(it).uri } }.orEmpty()
    return (listOfNotNull(intent.data) + shared + clip).distinct()
}

internal fun ContentResolver.displayName(uri: Uri): String {
    val name = if (uri.scheme == "content") runCatching {
        query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { if (it.moveToFirst()) it.getString(0) else null }
    }.getOrNull() else null
    return name?.takeIf { it.isNotBlank() } ?: uri.lastPathSegment.orEmpty().substringAfterLast('/')
}

/**
 * Songs opened from another app whose permission ends with this run are copied here before playing. A copy
 * stays while its song is in the queue or in the library (「加入曲库」); everything else is removed.
 */
internal class ExternalAudioCopies(
    private val dir: File,
    private val limitBytes: Long = 1L shl 30,
    private val storageManager: StorageManager? = null,
) {
    // A copy isn't visible in either the queue or the library until the importing operation finishes.
    internal val operations = Mutex()

    suspend fun pruneUnused(app: CloudyApp) = withContext(Dispatchers.IO) {
        if (app.playback.awaitConnected() == null || !dir.isDirectory) return@withContext
        operations.withLock {
            val library = app.repository.getAllTracks()
            prune(library, app.playback.state.value)
        }
    }

    internal fun prune(library: List<TrackItem>, playback: PlaybackUiState) {
        val keep = library.mapTo(HashSet()) { it.uri }
        playback.queue.mapTo(keep) { it.uri }
        playback.currentTrack?.let { keep.add(it.uri) }
        prune(keep)
    }

    /** Returns null when there is no room left; the song then plays from where it is. */
    @Synchronized
    fun copy(source: String, displayName: String, open: () -> java.io.InputStream?): File? {
        val folder = File(dir, key(source))
        folder.listFiles()?.firstOrNull { it.isFile && it.length() > 0 && !it.name.endsWith(PART) }?.let { return it }
        if (!folder.isDirectory && !folder.mkdirs()) return null
        val name = displayName.replace(Regex("[\\\\/:*?\"<>|\\p{Cntrl}]"), "_").takeLast(80).trimStart('.').ifBlank { "audio" }
        val part = File(folder, "audio$PART")
        // An interrupted large transfer must not consume its own retry quota.
        if (part.exists() && (!part.isFile || !part.delete())) return null
        var room = minOf(limitBytes - size(), allocatableSpaceBytes(dir) - SPARE)
        val whole = try {
            open()?.use { input ->
                part.outputStream().use { output ->
                    val buffer = ByteArray(64 * 1024)
                    while (true) {
                        val count = input.read(buffer)
                        if (count < 0) break
                        room -= count
                        if (room < 0) return@use false
                        output.write(buffer, 0, count)
                    }
                    part.length() > 0L
                }
            } == true
        } catch (_: IOException) {
            false
        } catch (_: SecurityException) {
            false
        }
        val file = File(folder, if (name.endsWith(PART)) "$name.audio" else name)
        if (whole && part.renameTo(file)) return file
        part.delete()
        folder.delete() // only if empty
        return null
    }

    /** [inUse]: the `file://` addresses of the queue and the library. */
    @Synchronized
    fun prune(inUse: Set<String>) {
        dir.listFiles()?.forEach { folder ->
            if (folder.listFiles().orEmpty().none { Uri.fromFile(it).toString() in inUse }) folder.deleteRecursively()
        }
    }

    fun size() = dir.walkTopDown().filter { it.isFile }.sumOf { it.length() }

    @SuppressLint("UsableSpace")
    private fun allocatableSpaceBytes(path: File): Long {
        val manager = storageManager
        if (manager != null) {
            val allocatable = runCatching { manager.getAllocatableBytes(manager.getUuidForPath(path)) }.getOrNull()
            if (allocatable != null && allocatable > 0L) return allocatable
        }
        val statBytes = runCatching { StatFs(path.path).availableBytes }.getOrNull()
        if (statBytes != null && statBytes > 0L) return statBytes
        return path.usableSpace
    }

    private fun key(source: String) =
        MessageDigest.getInstance("SHA-256").digest(source.toByteArray()).take(12).joinToString("") { "%02x".format(it) }

    companion object {
        private const val PART = ".part"
        private const val SPARE = 64L shl 20

        fun of(context: Context) = ExternalAudioCopies(
            dir = File(context.filesDir, "external_audio"),
            storageManager = runCatching { context.getSystemService(StorageManager::class.java) }.getOrNull(),
        )
    }
}
