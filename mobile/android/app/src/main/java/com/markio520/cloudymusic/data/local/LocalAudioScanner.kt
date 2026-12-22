package com.markio520.cloudymusic.data.local

import android.content.ContentUris
import android.content.Context
import android.media.MediaMetadataRetriever
import android.net.Uri
import android.os.Build
import android.provider.DocumentsContract
import android.provider.MediaStore
import android.provider.OpenableColumns
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File

/**
 * Offline-first local audio scanner supporting:
 * 1. Android Scoped Storage (MediaStore.Audio.Media)
 * 2. Storage Access Framework (SAF) document URIs selected by the user
 * Also detects sidecar `.lrc` lyrics when accessible.
 */
object LocalAudioScanner {

    private val albumArtUri: Uri by lazy { Uri.parse("content://media/external/audio/albumart") }

    suspend fun scanMediaStore(context: Context): List<TrackItem> = withContext(Dispatchers.IO) {
        val tracks = mutableListOf<TrackItem>()
        val collection = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            MediaStore.Audio.Media.getContentUri(MediaStore.VOLUME_EXTERNAL)
        } else {
            MediaStore.Audio.Media.EXTERNAL_CONTENT_URI
        }

        val projection = arrayOf(
            MediaStore.Audio.Media._ID,
            MediaStore.Audio.Media.TITLE,
            MediaStore.Audio.Media.ARTIST,
            MediaStore.Audio.Media.ALBUM,
            MediaStore.Audio.Media.ALBUM_ID,
            MediaStore.Audio.Media.DURATION,
            MediaStore.Audio.Media.DISPLAY_NAME,
            MediaStore.Audio.Media.MIME_TYPE,
            MediaStore.Audio.Media.DATE_ADDED,
        )

        val selection = "${MediaStore.Audio.Media.IS_MUSIC} != 0 AND ${MediaStore.Audio.Media.DURATION} >= 5000"
        val sortOrder = "${MediaStore.Audio.Media.DATE_ADDED} DESC"

        try {
            context.contentResolver.query(collection, projection, selection, null, sortOrder)?.use { c ->
                val idCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media._ID)
                val titleCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.TITLE)
                val artistCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.ARTIST)
                val albumCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.ALBUM)
                val albumIdCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.ALBUM_ID)
                val durCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.DURATION)
                val nameCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.DISPLAY_NAME)
                val mimeCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.MIME_TYPE)
                val addedCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.DATE_ADDED)

                while (c.moveToNext()) {
                    val id = c.getLong(idCol)
                    val contentUri = ContentUris.withAppendedId(collection, id)
                    val displayName = c.getString(nameCol).orEmpty()
                    val title = c.getString(titleCol).orEmpty().ifBlank {
                        displayName.substringBeforeLast('.').ifBlank { "未知曲目" }
                    }
                    val rawArtist = c.getString(artistCol).orEmpty()
                    val artist = if (rawArtist.isBlank() || rawArtist == "<unknown>") "未知艺术家" else rawArtist
                    val rawAlbum = c.getString(albumCol).orEmpty()
                    val album = if (rawAlbum == "<unknown>") "" else rawAlbum
                    val albumId = c.getLong(albumIdCol)
                    val coverUri = if (albumId > 0L) ContentUris.withAppendedId(albumArtUri, albumId).toString() else ""
                    val durationMs = c.getLong(durCol).coerceAtLeast(0L)
                    val mime = c.getString(mimeCol).orEmpty()
                    val format = inferFormat(displayName, mime)
                    val addedSec = c.getLong(addedCol)

                    tracks.add(
                        TrackItem(
                            identityKey = "local:ms:$id",
                            title = title,
                            artist = artist,
                            album = album,
                            durationMs = durationMs,
                            uri = contentUri.toString(),
                            coverUri = coverUri,
                            sourceId = "local",
                            sourceKey = "ms:$id",
                            format = format,
                            addedAt = if (addedSec > 0) addedSec * 1000L else System.currentTimeMillis(),
                        ),
                    )
                }
            }
        } catch (_: SecurityException) {
            // Permission not granted yet; user can grant or use SAF picker.
        }
        tracks
    }

    suspend fun importSafUri(context: Context, uri: Uri): TrackItem? = withContext(Dispatchers.IO) {
        val resolver = context.contentResolver
        var displayName = ""
        resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
            if (c.moveToFirst()) displayName = c.getString(0).orEmpty()
        }
        val mime = resolver.getType(uri).orEmpty()
        val retriever = MediaMetadataRetriever()
        var title = ""
        var artist = ""
        var album = ""
        var durationMs = 0L
        var bitrateKbps = 0
        var sampleRateHz = 0
        try {
            retriever.setDataSource(context, uri)
            title = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_TITLE).orEmpty()
            artist = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_ARTIST).orEmpty()
            album = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_ALBUM).orEmpty()
            durationMs = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_DURATION)?.toLongOrNull() ?: 0L
            bitrateKbps = (retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_BITRATE)?.toIntOrNull() ?: 0) / 1000
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                sampleRateHz = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_SAMPLERATE)?.toIntOrNull() ?: 0
            }
        } catch (_: Throwable) {
            // Fall back to filename metadata.
        } finally {
            runCatching { retriever.release() }
        }

        val cleanTitle = title.ifBlank {
            displayName.substringBeforeLast('.').ifBlank { uri.lastPathSegment ?: "本地音频" }
        }
        val cleanArtist = artist.ifBlank { "未知艺术家" }
        val keyHash = uri.toString().hashCode().toUInt().toString(16)
        TrackItem(
            identityKey = "local:saf:$keyHash",
            title = cleanTitle,
            artist = cleanArtist,
            album = album,
            durationMs = durationMs,
            uri = uri.toString(),
            coverUri = "",
            sourceId = "local",
            sourceKey = "saf:$keyHash",
            format = inferFormat(displayName, mime),
            bitrateKbps = bitrateKbps,
            sampleRateHz = sampleRateHz,
            addedAt = System.currentTimeMillis(),
        )
    }

    fun inferFormat(fileName: String, mimeType: String): String {
        val ext = File(fileName).extension.uppercase()
        if (ext in setOf("FLAC", "WAV", "ALAC", "APE", "DSF", "DFF", "MP3", "AAC", "M4A", "OGG", "OPUS")) {
            return ext
        }
        return when {
            mimeType.contains("flac", true) -> "FLAC"
            mimeType.contains("wav", true) -> "WAV"
            mimeType.contains("mpeg", true) -> "MP3"
            mimeType.contains("mp4", true) || mimeType.contains("aac", true) -> "AAC"
            mimeType.contains("ogg", true) -> "OGG"
            mimeType.contains("opus", true) -> "OPUS"
            else -> "AUDIO"
        }
    }

    private val supportedAudioExts = setOf("FLAC", "WAV", "ALAC", "APE", "DSF", "DFF", "MP3", "AAC", "M4A", "OGG", "OPUS")

    fun isSupportedAudioFile(fileName: String, mimeType: String): Boolean {
        val ext = File(fileName).extension.uppercase()
        if (ext in supportedAudioExts) return true
        return mimeType.startsWith("audio/", ignoreCase = true)
    }

    /**
     * Recursively scans a user-selected SAF folder tree (`OpenDocumentTree`) for audio files
     * and attaches matching sidecar `.lrc` lyrics in the same folder when present.
     */
    suspend fun importSafFolder(context: Context, treeUri: Uri, maxDepth: Int = 8): List<TrackItem> = withContext(Dispatchers.IO) {
        val resolver = context.contentResolver
        val rootDocId = runCatching { DocumentsContract.getTreeDocumentId(treeUri) }.getOrNull() ?: return@withContext emptyList()
        val imported = mutableListOf<TrackItem>()

        suspend fun walk(parentDocId: String, depth: Int) {
            if (depth > maxDepth) return
            val childrenUri = DocumentsContract.buildChildDocumentsUriUsingTree(treeUri, parentDocId)
            val projection = arrayOf(
                DocumentsContract.Document.COLUMN_DOCUMENT_ID,
                DocumentsContract.Document.COLUMN_DISPLAY_NAME,
                DocumentsContract.Document.COLUMN_MIME_TYPE,
            )
            val audioFiles = mutableListOf<Pair<Uri, String>>()
            val lrcFiles = mutableMapOf<String, Uri>()
            val subDirs = mutableListOf<String>()

            runCatching {
                resolver.query(childrenUri, projection, null, null, null)?.use { c ->
                    while (c.moveToNext()) {
                        val docId = c.getString(0) ?: continue
                        val name = c.getString(1).orEmpty()
                        val mime = c.getString(2).orEmpty()
                        when {
                            mime == DocumentsContract.Document.MIME_TYPE_DIR -> subDirs.add(docId)
                            name.endsWith(".lrc", ignoreCase = true) -> {
                                val docUri = DocumentsContract.buildDocumentUriUsingTree(treeUri, docId)
                                lrcFiles[name.substringBeforeLast('.').lowercase()] = docUri
                            }
                            isSupportedAudioFile(name, mime) -> {
                                val docUri = DocumentsContract.buildDocumentUriUsingTree(treeUri, docId)
                                audioFiles.add(docUri to name)
                            }
                        }
                    }
                }
            }

            for ((docUri, name) in audioFiles) {
                val track = importSafUri(context, docUri) ?: continue
                val stem = name.substringBeforeLast('.').lowercase()
                val lrcUri = lrcFiles[stem]
                val lyrics = if (lrcUri != null) {
                    runCatching {
                        resolver.openInputStream(lrcUri)?.bufferedReader()?.use { it.readText() }
                    }.getOrNull().orEmpty()
                } else ""
                imported.add(if (lyrics.isNotBlank()) track.copy(lyricsText = lyrics) else track)
            }
            for (subId in subDirs) {
                walk(subId, depth + 1)
            }
        }

        walk(rootDocId, 0)
        imported
    }
}
