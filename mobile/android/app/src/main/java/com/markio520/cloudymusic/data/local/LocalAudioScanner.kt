package com.markio520.cloudymusic.data.local

import com.markio520.cloudymusic.data.LYRICS_LIMIT
import com.markio520.cloudymusic.data.readDocumentText
import android.annotation.SuppressLint
import android.content.ContentUris
import android.content.Context
import android.content.pm.PackageManager
import android.graphics.drawable.BitmapDrawable
import android.media.MediaExtractor
import android.media.MediaFormat
import android.media.MediaMetadataRetriever
import android.net.Uri
import android.os.Build
import android.provider.DocumentsContract
import android.provider.MediaStore
import android.provider.OpenableColumns
import android.provider.Settings
import android.util.Size
import coil.decode.DataSource
import coil.decode.ImageSource
import coil.fetch.DrawableResult
import coil.fetch.Fetcher
import coil.fetch.SourceResult
import coil.ImageLoader
import coil.request.Options
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import java.security.MessageDigest
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okio.Buffer

/**
 * Offline-first local audio scanner supporting:
 * 1. Android Scoped Storage (MediaStore.Audio.Media)
 * 2. Storage Access Framework (SAF) document URIs selected by the user
 * Also detects sidecar `.lrc` lyrics when accessible.
 */
object LocalAudioScanner {

    private val albumArtUri: Uri by lazy { Uri.parse("content://media/external/audio/albumart") }

    private const val ARTWORK_FRAGMENT = "cloudy-audio-cover"

    private fun artworkUri(uri: Uri): String = uri.buildUpon().fragment(ARTWORK_FRAGMENT).build().toString()

    // Fetch on demand through Coil so scans do not decode thousands of images.
    class ArtworkFetcherFactory : Fetcher.Factory<Uri> {
        override fun create(data: Uri, options: Options, imageLoader: ImageLoader): Fetcher? {
            if (data.scheme != "content" || data.fragment?.substringBefore(':') != ARTWORK_FRAGMENT) return null
            val uri = data.buildUpon().fragment(null).build()
            return Fetcher {
                val context = options.context
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    val thumbnail = runCatching {
                        context.contentResolver.loadThumbnail(uri, Size(768, 768), null)
                    }.getOrNull()
                    if (thumbnail != null) {
                        return@Fetcher DrawableResult(BitmapDrawable(context.resources, thumbnail), true, DataSource.DISK)
                    }
                }
                val retriever = MediaMetadataRetriever()
                val art = try {
                    retriever.setDataSource(context, uri)
                    retriever.embeddedPicture
                } finally {
                    runCatching { retriever.release() }
                } ?: throw java.io.IOException("音频没有嵌入封面")
                SourceResult(ImageSource(Buffer().write(art), context), null, DataSource.DISK)
            }
        }
    }

    internal fun safKeyHash(uri: String): String =
        MessageDigest.getInstance("SHA-256").digest(uri.toByteArray(Charsets.UTF_8))
            .take(16).joinToString("") { "%02x".format(it) }

    /**
     * Keeps this phone's file numbers apart from those of other phones in the same cloud library.
     * It survives a reinstall, as the numbers do; the system's own id never leaves the phone.
     */
    @SuppressLint("HardwareIds")
    private fun deviceTag(context: Context): String =
        deviceTag(Settings.Secure.getString(context.contentResolver, Settings.Secure.ANDROID_ID).orEmpty())

    internal fun deviceTag(androidId: String): String = safKeyHash("cloudy-local:$androidId").take(12)

    private fun probeAudioFormat(context: Context, uri: Uri): Pair<String, Int> {
        val extractor = MediaExtractor()
        return try {
            extractor.setDataSource(context, uri, null)
            for (i in 0 until extractor.trackCount) {
                val format = extractor.getTrackFormat(i)
                val mime = format.getString(MediaFormat.KEY_MIME).orEmpty()
                if (mime.startsWith("audio/")) {
                    val codec = com.markio520.cloudymusic.data.audio.RealAudioProbe.codecFromMime(mime)
                    val rate = if (format.containsKey(MediaFormat.KEY_SAMPLE_RATE)) format.getInteger(MediaFormat.KEY_SAMPLE_RATE) else 0
                    return codec to rate.coerceAtLeast(0)
                }
            }
            "UNKNOWN" to 0
        } catch (_: Exception) {
            "UNKNOWN" to 0
        } finally {
            runCatching { extractor.release() }
        }
    }

    @Suppress("DEPRECATION")
    internal suspend fun scanMediaStore(
        context: Context,
        minDurationMs: Long = 0L,
        excludedFolders: Set<String> = emptySet(),
        index: ScanIndex = ScanIndex(),
    ): ScanFilterResult = withContext(Dispatchers.IO) {
        val permission = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            android.Manifest.permission.READ_MEDIA_AUDIO
        } else android.Manifest.permission.READ_EXTERNAL_STORAGE
        check(context.checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED)
        val tracks = mutableListOf<TrackItem>()
        val device = deviceTag(context)
        val collection = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            MediaStore.Audio.Media.getContentUri(MediaStore.VOLUME_EXTERNAL)
        } else {
            MediaStore.Audio.Media.EXTERNAL_CONTENT_URI
        }

        val projection = mutableListOf(
            MediaStore.Audio.Media._ID,
            MediaStore.Audio.Media.TITLE,
            MediaStore.Audio.Media.ARTIST,
            MediaStore.Audio.Media.ALBUM,
            MediaStore.Audio.Media.ALBUM_ID,
            MediaStore.Audio.Media.DURATION,
            MediaStore.Audio.Media.DISPLAY_NAME,
            MediaStore.Audio.Media.MIME_TYPE,
            MediaStore.Audio.Media.DATE_ADDED,
            MediaStore.Audio.Media.DATE_MODIFIED,
        )

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            projection.add(MediaStore.Audio.Media.RELATIVE_PATH)
        } else {
            projection.add(MediaStore.Audio.Media.DATA)
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            projection.add(MediaStore.Audio.Media.BITRATE)
        }
        val effectiveMinMs = minDurationMs.coerceAtLeast(0L)
        var short = 0
        var excluded = 0
        val selection = "${MediaStore.Audio.Media.IS_MUSIC} != 0"
        val selectionArgs: Array<String>? = null
        val sortOrder = "${MediaStore.Audio.Media.DATE_ADDED} DESC"

        val cursor = context.contentResolver.query(collection, projection.toTypedArray(), selection, selectionArgs, sortOrder)
            ?: error("未能读取本机音乐，请稍后重试")
        cursor.use { c ->
            val idCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media._ID)
            val titleCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.TITLE)
            val artistCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.ARTIST)
            val albumCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.ALBUM)
            val albumIdCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.ALBUM_ID)
            val durCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.DURATION)
            val nameCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.DISPLAY_NAME)
            val mimeCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.MIME_TYPE)
            val addedCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.DATE_ADDED)
            val modifiedCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.DATE_MODIFIED)
            val relPathCol = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                c.getColumnIndex(MediaStore.Audio.Media.RELATIVE_PATH)
            } else -1
            val dataCol = if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) {
                c.getColumnIndex(MediaStore.Audio.Media.DATA)
            } else -1

            val bitrateCol = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                c.getColumnIndex(MediaStore.Audio.Media.BITRATE)
            } else -1
            while (c.moveToNext()) {
                val durationMs = c.getLong(durCol).coerceAtLeast(0L)


                if (excludedFolders.isNotEmpty()) {
                    val folderPath = when {
                        relPathCol >= 0 -> c.getString(relPathCol).orEmpty()
                        dataCol >= 0 -> File(c.getString(dataCol).orEmpty()).parent.orEmpty()
                        else -> ""
                    }
                    if (LibraryManager.isFolderExcluded(folderPath, excludedFolders)) {
                        excluded++
                        continue
                    }
                }
                if (durationMs < effectiveMinMs) {
                    short++
                    continue
                }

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
                val coverUri = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q || albumId <= 0) {
                    if (albumId > 0) "${artworkUri(contentUri)}:$albumId" else artworkUri(contentUri)
                } else ContentUris.withAppendedId(albumArtUri, albumId).toString()
                val mime = c.getString(mimeCol).orEmpty()
                val cached = index.cached(contentUri.toString(), c.getLong(modifiedCol) * 1000L)
                val (codec, sampleRateHz) = if (cached == null) probeAudioFormat(context, contentUri)
                    else cached.format to cached.sampleRateHz
                val addedSec = c.getLong(addedCol)
                val format = if (codec == "UNKNOWN" && sampleRateHz == 0) inferFormat(displayName, mime) else codec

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
                        sourceKey = "ms:$device:$id",
                        format = format,
                        bitrateKbps = if (bitrateCol >= 0) (c.getLong(bitrateCol) / 1000).toInt() else 0,
                        sampleRateHz = sampleRateHz,
                        addedAt = if (addedSec > 0) addedSec * 1000L else System.currentTimeMillis(),
                    ),
                )
            }
        }
        check(context.checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED)
        ScanFilterResult(tracks, short, excluded)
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
        val (codec, sampleRateHz) = probeAudioFormat(context, uri)
        try {
            retriever.setDataSource(context, uri)
            title = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_TITLE).orEmpty()
            artist = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_ARTIST).orEmpty()
            album = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_ALBUM).orEmpty()
            durationMs = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_DURATION)?.toLongOrNull() ?: 0L
            bitrateKbps = (retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_BITRATE)?.toIntOrNull() ?: 0) / 1000
        } catch (_: Throwable) {
            // Fall back to filename metadata.
        } finally {
            runCatching { retriever.release() }
        }

        val cleanTitle = title.ifBlank {
            displayName.substringBeforeLast('.').ifBlank { uri.lastPathSegment ?: "本地音频" }
        }
        val cleanArtist = artist.ifBlank { "未知艺术家" }
        val keyHash = safKeyHash(uri.toString())
        TrackItem(
            identityKey = "local:saf:$keyHash",
            title = cleanTitle,
            artist = cleanArtist,
            album = album,
            durationMs = durationMs,
            uri = uri.toString(),
            coverUri = artworkUri(uri),
            sourceId = "local",
            sourceKey = "saf:${deviceTag(context)}:$keyHash",
            format = if (codec == "UNKNOWN" && sampleRateHz == 0) inferFormat(displayName, mime) else codec,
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
    internal suspend fun importSafFolder(
        context: Context,
        treeUri: Uri,
        config: ScanConfig,
        index: ScanIndex = ScanIndex(),
        maxDepth: Int = 8,
    ): ScanFilterResult = withContext(Dispatchers.IO) {
        val resolver = context.contentResolver
        val rootDocId = DocumentsContract.getTreeDocumentId(treeUri)
        val imported = mutableListOf<TrackItem>()
        val filteredUris = mutableSetOf<String>()
        var short = 0
        var excluded = 0
        data class Document(val uri: Uri, val name: String, val modifiedMs: Long)

        suspend fun walk(parentDocId: String, path: String, depth: Int) {
            if (depth > maxDepth) return
            val childrenUri = DocumentsContract.buildChildDocumentsUriUsingTree(treeUri, parentDocId)
            val projection = arrayOf(
                DocumentsContract.Document.COLUMN_DOCUMENT_ID,
                DocumentsContract.Document.COLUMN_DISPLAY_NAME,
                DocumentsContract.Document.COLUMN_MIME_TYPE,
                DocumentsContract.Document.COLUMN_LAST_MODIFIED,
            )
            val audio = mutableListOf<Document>()
            val lyrics = mutableMapOf<String, Document>()
            val folders = mutableListOf<Pair<String, String>>()
            val skipFolder = LibraryManager.isFolderExcluded(path, config.excludedFolders)
            val cursor = resolver.query(childrenUri, projection, null, null, null)
                ?: error("无法读取授权目录")
            cursor.use { c ->
                val modified = c.getColumnIndex(DocumentsContract.Document.COLUMN_LAST_MODIFIED)
                while (c.moveToNext()) {
                    val docId = c.getString(0) ?: continue
                    val name = c.getString(1).orEmpty()
                    val mime = c.getString(2).orEmpty()
                    if (mime == DocumentsContract.Document.MIME_TYPE_DIR) {
                        folders.add(docId to name)
                        continue
                    }
                    val uri = DocumentsContract.buildDocumentUriUsingTree(treeUri, docId)
                    val doc = Document(uri, name, if (modified >= 0) c.getLong(modified) else 0)
                    when {
                        name.endsWith(".lrc", ignoreCase = true) -> lyrics[name.substringBeforeLast('.').lowercase()] = doc
                        isSupportedAudioFile(name, mime) -> audio.add(doc)
                    }
                }
            }
            for (doc in audio) {
                val key = doc.uri.toString()
                if (skipFolder) {
                    excluded++
                    filteredUris.add(key)
                    continue
                }
                val lrc = lyrics[doc.name.substringBeforeLast('.').lowercase()]
                val changed = when {
                    lrc == null -> doc.modifiedMs
                    doc.modifiedMs == 0L || lrc.modifiedMs == 0L -> 0L
                    else -> maxOf(doc.modifiedMs, lrc.modifiedMs)
                }
                val cached = index.cached(key, changed)
                val track = cached ?: importSafUri(context, doc.uri) ?: continue
                if (!LibraryManager.isDurationEligible(track.durationMs, config.minDurationSec)) {
                    short++
                    filteredUris.add(key)
                    continue
                }
                val text = if (cached == null && lrc != null) {
                    runCatching { resolver.openInputStream(lrc.uri)?.use { it.readDocumentText(LYRICS_LIMIT) } }
                        .getOrNull().orEmpty()
                } else ""
                imported.add(if (text.isNotBlank()) track.copy(lyricsText = text) else track)
            }
            for ((subId, name) in folders) walk(subId, "$path/$name", depth + 1)
        }

        walk(rootDocId, LibraryManager.normalizeFolderPath(rootDocId), 0)
        ScanFilterResult(imported, short, excluded, filteredUris)
    }
}
