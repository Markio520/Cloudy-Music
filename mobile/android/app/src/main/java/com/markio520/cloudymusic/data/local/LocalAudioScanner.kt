package com.markio520.cloudymusic.data.local

import com.markio520.cloudymusic.core.CloudyCore
import com.markio520.cloudymusic.data.LYRICS_LIMIT
import com.markio520.cloudymusic.data.displayName
import com.markio520.cloudymusic.data.readDocumentText
import android.annotation.SuppressLint
import android.content.ContentUris
import android.content.Context
import android.content.pm.PackageManager
import android.graphics.drawable.BitmapDrawable
import android.media.MediaCodecList
import android.media.MediaExtractor
import android.media.MediaFormat
import android.media.MediaMetadataRetriever
import android.net.Uri
import android.os.Build
import android.provider.DocumentsContract
import android.provider.MediaStore
import android.provider.OpenableColumns
import android.provider.Settings
import coil.size.Dimension
import coil.decode.DataSource
import coil.fetch.DrawableResult
import coil.fetch.Fetcher
import coil.ImageLoader
import coil.request.Options
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.UNKNOWN_ARTIST
import com.markio520.cloudymusic.model.isUnknownArtist
import java.io.File
import java.security.MessageDigest
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext

/**
 * Offline-first local audio scanner supporting:
 * 1. Android Scoped Storage (MediaStore.Audio.Media)
 * 2. Storage Access Framework (SAF) document URIs selected by the user
 * Also detects sidecar lyrics when accessible.
 */
object LocalAudioScanner {

    private val albumArtUri: Uri by lazy { Uri.parse("content://media/external/audio/albumart") }

    private const val MEDIA_URI = "content://media/"
    private const val ARTWORK_FRAGMENT = "cloudy-audio-cover"

    private const val FOLDER_COVER = ":folder:"
    internal val missingArtwork = MissingArtwork()
    private val requests = ArtworkRequests<android.graphics.Bitmap>()

    /** Version only the image model. The original audio URI, album id and track identity stay intact. */
    internal fun artworkUri(uri: Uri, version: String, folderCover: Uri? = null, albumId: Long = 0L): String =
        buildString {
            append(uri.buildUpon().fragment(ARTWORK_FRAGMENT).build())
            if (albumId > 0) append(":$albumId")
            append(";v=$version")
            if (folderCover != null) append(FOLDER_COVER).append(Uri.encode(folderCover.toString()))
        }

    // Fetch on demand through Coil so scans do not decode thousands of images.
    class ArtworkFetcherFactory : Fetcher.Factory<Uri> {
        override fun create(data: Uri, options: Options, imageLoader: ImageLoader): Fetcher? {
            val fragment = data.fragment ?: return null
            val model = fragment.substringBefore(FOLDER_COVER).substringBefore(";v=")
            if (data.scheme != "content" || model.substringBefore(':') != ARTWORK_FRAGMENT) return null
            val uri = data.buildUpon().fragment(null).build()
            val folderCover = fragment.substringAfter(FOLDER_COVER, "").takeIf { it.isNotEmpty() }?.let(Uri::parse)
            // Before Android 10 the system kept one picture per album, which may come from the folder.
            val albumCover = model.substringAfter(':', "").toLongOrNull()
                ?.takeIf { Build.VERSION.SDK_INT < Build.VERSION_CODES.Q }?.let { ContentUris.withAppendedId(albumArtUri, it) }
            val side = artworkSide((options.size.width as? Dimension.Pixels)?.px, (options.size.height as? Dimension.Pixels)?.px)
            return Fetcher {
                val key = data.toString()
                val bitmap = requests.load(key, side) {
                    readArtwork(options.context, key, uri, folderCover ?: albumCover, side)
                }
                DrawableResult(BitmapDrawable(options.context.resources, bitmap), true, DataSource.DISK)
            }
        }
    }

    /**
     * Lyrics inside the file of [track], read when it plays and nothing else has any. They are not saved: the
     * file always has them, and a `.lrc` that turns up later has to win.
     */
    suspend fun embeddedLyrics(context: Context, track: TrackItem): String = withContext(Dispatchers.IO) {
        // Those of an album file are for all of its songs.
        if (track.uri.isBlank() || track.startMs > 0L || track.endMs > 0L) return@withContext ""
        val uri = Uri.parse(track.uri)
        val name = context.contentResolver.displayName(uri)
        try {
            context.contentResolver.openFileDescriptor(uri, "r")?.use { CloudyCore.readTrackTags(it.fd, name).data?.lyrics }.orEmpty()
        } catch (e: java.io.IOException) {
            ""
        } catch (e: SecurityException) {
            ""
        }
    }

    /** Where the files of [tracks] lie below the music folder. Without those of songs that have no readable place. */
    fun filePaths(context: Context, tracks: Collection<TrackItem>): Map<String, String> {
        val media = hashMapOf<String, String>()
        if (tracks.any { it.uri.startsWith(MEDIA_URI) }) runCatching {
            val folder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) MediaStore.Audio.Media.RELATIVE_PATH else MediaStore.Audio.Media.DATA
            context.contentResolver.query(
                MediaStore.Audio.Media.EXTERNAL_CONTENT_URI,
                arrayOf(MediaStore.Audio.Media._ID, folder, MediaStore.Audio.Media.DISPLAY_NAME), null, null, null,
            )?.use { c ->
                while (c.moveToNext()) {
                    val place = c.getString(1).orEmpty()
                    media[c.getString(0)] = musicPath(if (folder == MediaStore.Audio.Media.DATA) place else place + c.getString(2).orEmpty())
                }
            }
        }
        return buildMap {
            for (track in tracks) {
                val path = if (track.uri.startsWith(MEDIA_URI)) media[track.uri.substringAfterLast('/')] else documentPath(track.uri)
                if (!path.isNullOrBlank()) put(track.identityKey, path)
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

    private class Probe(val codec: String, val sampleRateHz: Int, val mime: String, val container: String = "")

    private val decoderTypes: Set<String> by lazy {
        MediaCodecList(MediaCodecList.REGULAR_CODECS).codecInfos.filterNot { it.isEncoder }
            .flatMapTo(hashSetOf()) { info -> info.supportedTypes.map { it.lowercase() } }
    }

    /** Null when the file is empty or holds no sound. A file that cannot be opened right now throws. */
    private fun probe(context: Context, uri: Uri): Probe? {
        val head = ByteArray(12)
        val length = requireNotNull(context.contentResolver.openInputStream(uri)).use { input ->
            var read = 0
            while (read < head.size) {
                val count = input.read(head, read, head.size - read)
                if (count < 0) break
                read += count
            }
            read
        }
        if (length == 0) return null
        val extractor = MediaExtractor()
        try {
            extractor.setDataSource(context, uri, null)
            for (i in 0 until extractor.trackCount) {
                val format = extractor.getTrackFormat(i)
                val mime = format.getString(MediaFormat.KEY_MIME).orEmpty()
                if (mime.startsWith("audio/")) {
                    val rate = if (format.containsKey(MediaFormat.KEY_SAMPLE_RATE)) format.getInteger(MediaFormat.KEY_SAMPLE_RATE) else 0
                    return Probe(com.markio520.cloudymusic.data.audio.RealAudioProbe.codecFromMime(mime), rate.coerceAtLeast(0), mime)
                }
            }
        } catch (_: java.io.IOException) {
            // The system knows no such container.
        } finally {
            runCatching { extractor.release() }
        }
        return unplayableContainer(head.copyOf(length))?.let { Probe("UNKNOWN", 0, "", it) }
    }

    private fun TrackItem.with(probe: Probe, fileName: String, mime: String): TrackItem = copy(
        format = probe.container.ifEmpty {
            if (probe.codec == "UNKNOWN" && probe.sampleRateHz == 0) inferFormat(fileName, mime) else probe.codec
        },
        sampleRateHz = probe.sampleRateHz,
        unsupported = probe.container.isNotEmpty() || !canDecode(probe.mime, decoderTypes),
    )

    /** A file that is there but cannot be opened at the moment stays as it is known. */
    private inline fun readOr(known: TrackItem?, read: () -> FileResult): FileResult = try {
        read()
    } catch (e: kotlinx.coroutines.CancellationException) {
        throw e
    } catch (_: Exception) {
        if (known != null) FileResult.Songs(listOf(known)) else FileResult.Broken
    }

    internal fun hasAudioPermission(context: Context): Boolean =
        context.checkSelfPermission(audioPermission) == PackageManager.PERMISSION_GRANTED

    private val audioPermission: String
        get() = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            android.Manifest.permission.READ_MEDIA_AUDIO
        } else android.Manifest.permission.READ_EXTERNAL_STORAGE

    @Suppress("DEPRECATION")
    internal suspend fun listMediaStore(
        context: Context,
        minDurationMs: Long = LibraryManager.DEFAULT_MIN_DURATION_SEC * 1000L,
        excludedFolders: Set<String> = emptySet(),
        index: ScanIndex = ScanIndex(),
        /** What the library knows about a file, shown until it was read again. */
        known: Map<String, TrackItem> = emptyMap(),
        minFileSizeKb: Int = 0,
    ): SourceListing = withContext(Dispatchers.IO) {
        check(hasAudioPermission(context))
        missingArtwork.clear()
        val scanTime = System.currentTimeMillis()
        val ready = mutableListOf<TrackItem>()
        val pending = mutableListOf<PendingFile>()
        val names = hashMapOf<String, String>()
        val places = hashMapOf<String, String>()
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
            MediaStore.Audio.Media.TRACK,
            MediaStore.Audio.Media.YEAR,
            MediaStore.Audio.Media.DURATION,
            MediaStore.Audio.Media.DISPLAY_NAME,
            MediaStore.Audio.Media.MIME_TYPE,
            MediaStore.Audio.Media.DATE_ADDED,
            MediaStore.Audio.Media.DATE_MODIFIED,
            MediaStore.Audio.Media.SIZE,
        )

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            projection.add(MediaStore.Audio.Media.RELATIVE_PATH)
            projection.add(MediaStore.MediaColumns.VOLUME_NAME)
        } else {
            projection.add(MediaStore.Audio.Media.DATA)
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            projection.add(MediaStore.Audio.Media.BITRATE)
            projection.add(MediaStore.MediaColumns.ALBUM_ARTIST)
            projection.add(MediaStore.MediaColumns.DISC_NUMBER)
            projection.add(MediaStore.MediaColumns.CD_TRACK_NUMBER)
            projection.add(MediaStore.MediaColumns.GENERATION_MODIFIED)
        }
        val effectiveMinMs = minDurationMs.coerceAtLeast(0L)
        var short = 0
        var excluded = 0
        // Keep filtered URIs separate from missing files, so a filter cannot trigger move recovery.
        val filteredUris = mutableSetOf<String>()
        if (Build.VERSION.SDK_INT >= 31) projection.add(MediaStore.Audio.Media.IS_RECORDING)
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
            val trackCol = c.getColumnIndex(MediaStore.Audio.Media.TRACK)
            val cdTrackCol = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                c.getColumnIndex(MediaStore.MediaColumns.CD_TRACK_NUMBER)
            } else -1
            val yearCol = c.getColumnIndex(MediaStore.Audio.Media.YEAR)
            val discCol = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                c.getColumnIndex(MediaStore.MediaColumns.DISC_NUMBER)
            } else -1
            val albumArtistCol = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                c.getColumnIndex(MediaStore.MediaColumns.ALBUM_ARTIST)
            } else -1
            val durCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.DURATION)
            val nameCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.DISPLAY_NAME)
            val mimeCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.MIME_TYPE)
            val addedCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.DATE_ADDED)
            val modifiedCol = c.getColumnIndexOrThrow(MediaStore.Audio.Media.DATE_MODIFIED)
            val sizeCol = c.getColumnIndex(MediaStore.Audio.Media.SIZE)
            val recordingCol = if (Build.VERSION.SDK_INT >= 31) c.getColumnIndex(MediaStore.Audio.Media.IS_RECORDING) else -1
            val relPathCol = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                c.getColumnIndex(MediaStore.Audio.Media.RELATIVE_PATH)
            } else -1
            val dataCol = if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) {
                c.getColumnIndex(MediaStore.Audio.Media.DATA)
            } else -1
            val volumeCol = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                c.getColumnIndex(MediaStore.MediaColumns.VOLUME_NAME)
            } else -1

            val bitrateCol = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                c.getColumnIndex(MediaStore.Audio.Media.BITRATE)
            } else -1
            val generationCol = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                c.getColumnIndex(MediaStore.MediaColumns.GENERATION_MODIFIED)
            } else -1
            while (c.moveToNext()) {
                ensureActive()
                val durationMs = c.getLong(durCol).coerceAtLeast(0L)
                val folderPath = when {
                    relPathCol >= 0 -> c.getString(relPathCol).orEmpty()
                    dataCol >= 0 -> File(c.getString(dataCol).orEmpty()).parent.orEmpty()
                    else -> ""
                }
                val sizeBytes = if (sizeCol >= 0 && !c.isNull(sizeCol)) c.getLong(sizeCol) else null
                val id = c.getLong(idCol)
                val contentUri = ContentUris.withAppendedId(collection, id)
                if ((recordingCol >= 0 && c.getInt(recordingCol) != 0) ||
                    LibraryManager.isFolderExcluded(folderPath, excludedFolders) ||
                    !LibraryManager.isSizeEligible(sizeBytes, minFileSizeKb)) {
                    excluded++
                    filteredUris.add(contentUri.toString())
                    continue
                }
                if (durationMs < effectiveMinMs) {
                    short++
                    filteredUris.add(contentUri.toString())
                    continue
                }

                val displayName = c.getString(nameCol).orEmpty()
                val title = c.getString(titleCol).orEmpty().ifBlank {
                    displayName.substringBeforeLast('.').ifBlank { "未知曲目" }
                }
                val rawArtist = c.getString(artistCol).orEmpty()
                val artist = cleanArtistTag(rawArtist).ifBlank { UNKNOWN_ARTIST }
                val rawTrack = if (trackCol >= 0) c.getInt(trackCol) else 0
                val cdTrack = if (cdTrackCol >= 0) c.getString(cdTrackCol) else null
                val rawAlbum = c.getString(albumCol).orEmpty()
                val album = if (rawAlbum == "<unknown>") "" else rawAlbum
                val albumId = c.getLong(albumIdCol)
                val modified = c.getLong(modifiedCol)
                val generation = if (generationCol >= 0) c.getLong(generationCol) else 0L
                val bytes = sizeBytes ?: 0L
                val version = if (modified <= 0 && generation <= 0) "scan$scanTime" else "$modified.$generation.$bytes"
                val coverUri = artworkUri(contentUri, version, albumId = albumId)
                val mime = c.getString(mimeCol).orEmpty()
                val cached = index.cached(contentUri.toString(), modified * 1000L)
                    ?.takeIf { ";v=" !in it.coverUri || it.coverUri == coverUri }
                val earlier = cached ?: known[contentUri.toString()]
                val addedSec = c.getLong(addedCol)
                val track = TrackItem(
                        identityKey = "local:ms:$id",
                        title = title,
                        artist = artist,
                        album = album,
                        discNumber = mediaStoreDiscNumber(rawTrack, if (discCol >= 0) c.getString(discCol) else null),
                        trackNumber = mediaStoreTrackNumber(rawTrack).takeIf { it > 0 } ?: LibraryManager.parseTrackNumber(cdTrack) ?: 0,
                        totalTrackCount = totalTracksFromTag(cdTrack),
                        albumArtist = if (albumArtistCol >= 0) cleanArtistTag(c.getString(albumArtistCol)) else "",
                        year = if (yearCol >= 0) metadataYear(c.getString(yearCol)) else 0,
                        durationMs = durationMs,
                        uri = contentUri.toString(),
                        coverUri = coverUri,
                        sourceId = "local",
                        sourceKey = "ms:$device:$id",
                        format = earlier?.format ?: inferFormat(displayName, mime),
                        bitrateKbps = if (bitrateCol >= 0) (c.getLong(bitrateCol) / 1000).toInt() else 0,
                        sampleRateHz = earlier?.sampleRateHz ?: 0,
                        addedAt = if (addedSec > 0) addedSec * 1000L else System.currentTimeMillis(),
                        unsupported = earlier?.unsupported ?: false,
                )
                names[track.identityKey] = sidecarName(folderPath, displayName)
                val volume = if (volumeCol >= 0) c.getString(volumeCol).orEmpty() else ""
                when {
                    dataCol >= 0 -> filePlace(c.getString(dataCol).orEmpty())
                    volume.isEmpty() || folderPath.isEmpty() -> ""
                    else -> storagePlace(
                        if (volume == MediaStore.VOLUME_EXTERNAL_PRIMARY) "primary" else volume, folderPath + displayName,
                    )
                }.takeIf { it.isNotEmpty() }?.let { places[track.identityKey] = it }
                if (cached != null) ready += track else pending += PendingFile(track) {
                    readOr(track) {
                        probe(context, contentUri)?.let { FileResult.Songs(listOf(track.with(it, displayName, mime))) } ?: FileResult.Broken
                    }
                }
            }
        }
        check(hasAudioPermission(context))
        SourceListing(ready, pending, short, excluded, filteredUris, names = names, places = places)
    }

    /** Null for an empty or broken file. */
    suspend fun importSafUri(context: Context, uri: Uri): TrackItem? = withContext(Dispatchers.IO) {
        try {
            readSaf(context, uri, artworkUri(uri, System.currentTimeMillis().toString()))
        } catch (e: kotlinx.coroutines.CancellationException) {
            throw e
        } catch (_: Exception) {
            null
        }
    }

    private fun cleanArtistTag(raw: String?): String =
        raw.orEmpty().trim().takeUnless { it.isUnknownArtist() }.orEmpty()

    private fun readSaf(context: Context, uri: Uri, coverUri: String): TrackItem? {
        val resolver = context.contentResolver
        var displayName = ""
        resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
            if (c.moveToFirst()) displayName = c.getString(0).orEmpty()
        }
        if (displayName.isBlank() && uri.scheme == "file") displayName = uri.lastPathSegment.orEmpty()
        val mime = resolver.getType(uri).orEmpty()
        var title = ""
        var artist = ""
        var album = ""
        var albumArtist = ""
        var trackNumber = 0
        var totalTrackCount = 0
        var discNumber = 1
        var year = 0
        var durationMs = 0L
        var bitrateKbps = 0
        val probe = probe(context, uri) ?: return null
        val retriever = MediaMetadataRetriever()
        try {
            retriever.setDataSource(context, uri)
            title = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_TITLE).orEmpty()
            artist = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_ARTIST).orEmpty()
            album = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_ALBUM).orEmpty()
            durationMs = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_DURATION)?.toLongOrNull() ?: 0L
            bitrateKbps = (retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_BITRATE)?.toIntOrNull() ?: 0) / 1000
            val cdTrack = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_CD_TRACK_NUMBER)
            trackNumber = LibraryManager.parseTrackNumber(cdTrack) ?: 0
            totalTrackCount = totalTracksFromTag(cdTrack)
            discNumber = LibraryManager.parseTrackNumber(retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_DISC_NUMBER)) ?: 1
            albumArtist = cleanArtistTag(retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_ALBUMARTIST))
            year = metadataYear(retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_YEAR))
        } catch (e: kotlinx.coroutines.CancellationException) {
            throw e
        } catch (_: RuntimeException) {
            // Fall back to filename metadata.
        } finally {
            runCatching { retriever.release() }
        }

        val cleanTitle = title.ifBlank {
            displayName.substringBeforeLast('.').ifBlank { uri.lastPathSegment ?: "本地音频" }
        }
        val cleanArtist = cleanArtistTag(artist).ifBlank { UNKNOWN_ARTIST }
        val keyHash = safKeyHash(uri.toString())
        return TrackItem(
            identityKey = "local:saf:$keyHash",
            title = cleanTitle,
            artist = cleanArtist,
            album = album,
            discNumber = discNumber,
            trackNumber = trackNumber,
            totalTrackCount = totalTrackCount,
            albumArtist = albumArtist,
            year = year,
            durationMs = durationMs,
            uri = uri.toString(),
            coverUri = coverUri,
            sourceId = "local",
            sourceKey = "saf:${deviceTag(context)}:$keyHash",
            bitrateKbps = bitrateKbps,
            addedAt = System.currentTimeMillis(),
        ).with(probe, displayName, mime)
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
     * Lists a chosen folder with everything below it. Lyrics and CUE sheets belong to the audio
     * file of the same name next to them. Files at a place in [systemPlaces] are left to the system library,
     * except those a CUE sheet may split.
     */
    internal suspend fun listSafFolder(
        context: Context,
        treeUri: Uri,
        config: ScanConfig,
        index: ScanIndex = ScanIndex(),
        known: Map<String, List<TrackItem>> = emptyMap(),
        maxDepth: Int = 8,
        systemPlaces: Set<String> = emptySet(),
    ): SourceListing = withContext(Dispatchers.IO) {
        val resolver = context.contentResolver
        missingArtwork.clear()
        val scanTime = System.currentTimeMillis()
        val root = treeUri.toString()
        val rootDocId = DocumentsContract.getTreeDocumentId(treeUri)
        val ready = mutableListOf<TrackItem>()
        val pending = mutableListOf<PendingFile>()
        val filteredUris = mutableSetOf<String>()
        val sidecars = hashMapOf<String, Sidecar>()
        var short = 0
        var excluded = 0
        val sheetPlaces = hashSetOf<String>()
        val ignoredFolders = hashSetOf<String>()
        var leftToSystem = 0
        class Document(val uri: Uri, val name: String, val modifiedMs: Long, val bytes: Long) {
            val version get() = if (modifiedMs <= 0) "scan$scanTime" else "$modifiedMs.$bytes"
        }

        fun text(doc: Document): String = runCatching {
            resolver.openInputStream(doc.uri)?.use { it.readDocumentText(LYRICS_LIMIT) }
        }.getOrNull().orEmpty()

        fun walk(parentDocId: String, path: String, depth: Int) {
            if (depth > maxDepth || isHiddenScanFolder(path)) {
                ignoredFolders.add(parentDocId)
                return
            }
            ensureActive()
            val childrenUri = DocumentsContract.buildChildDocumentsUriUsingTree(treeUri, parentDocId)
            val projection = arrayOf(
                DocumentsContract.Document.COLUMN_DOCUMENT_ID,
                DocumentsContract.Document.COLUMN_DISPLAY_NAME,
                DocumentsContract.Document.COLUMN_MIME_TYPE,
                DocumentsContract.Document.COLUMN_LAST_MODIFIED,
                DocumentsContract.Document.COLUMN_SIZE,
            )
            val audio = mutableListOf<Document>()
            val lyrics = hashMapOf<String, Document>()
            val sheets = mutableListOf<Document>()
            val covers = mutableListOf<Document>()
            val folders = mutableListOf<Pair<String, String>>()
            val skipFolder = LibraryManager.isFolderExcluded(path, config.excludedFolders)
            val cursor = resolver.query(childrenUri, projection, null, null, null)
                ?: error("无法读取授权目录")
            cursor.use { c ->
                // A DocumentsProvider may return a partial (even empty) cursor while fetching.
                // Only a complete listing may advance the scan or remove previously known rows.
                val extras = c.extras
                check(!extras.getBoolean(DocumentsContract.EXTRA_LOADING) &&
                    extras.getString(DocumentsContract.EXTRA_ERROR).isNullOrBlank()
                ) { "授权目录尚未完整加载" }
                val modified = c.getColumnIndex(DocumentsContract.Document.COLUMN_LAST_MODIFIED)
                val size = c.getColumnIndex(DocumentsContract.Document.COLUMN_SIZE)
                while (c.moveToNext()) {
                    ensureActive()
                    val docId = checkNotNull(c.getString(0)) { "无法识别授权目录中的文件" }
                    val name = c.getString(1).orEmpty()
                    val mime = c.getString(2).orEmpty()
                    // No tracks, child folders or sidecars from this directory have been published yet.
                    if (name.equals(".nomedia", ignoreCase = true)) {
                        ignoredFolders.add(parentDocId)
                        return
                    }
                    if (mime == DocumentsContract.Document.MIME_TYPE_DIR) {
                        if (name.startsWith('.')) ignoredFolders.add(docId) else folders.add(docId to name)
                        continue
                    }
                    val uri = DocumentsContract.buildDocumentUriUsingTree(treeUri, docId)
                    val doc = Document(uri, name, if (modified >= 0) c.getLong(modified) else 0,
                        if (size >= 0 && !c.isNull(size)) c.getLong(size) else -1L)
                    val rank = lyricSidecarRank(name)
                    when {
                        rank >= 0 -> {
                            val stem = name.substringBeforeLast('.').lowercase()
                            val previous = lyrics[stem]
                            if (previous == null || rank < lyricSidecarRank(previous.name)) lyrics[stem] = doc
                        }
                        name.endsWith(".cue", ignoreCase = true) -> sheets.add(doc)
                        isFolderCover(name) -> covers.add(doc)
                        isSupportedAudioFile(name, mime) -> audio.add(doc)
                    }
                }
            }
            if (!skipFolder) for (doc in lyrics.values) {
                sidecars[sidecarName(path, doc.name)] = Sidecar(doc.modifiedMs) { text(doc) }
            }
            // The sheet names its files; after a conversion only the name without extension still fits.
            fun sheetFor(doc: Document): Document? {
                val stem = doc.name.substringBeforeLast('.')
                return sheets.firstOrNull { it.name.substringBeforeLast('.').equals(stem, true) || it.name.substringBeforeLast('.').equals(doc.name, true) }
                    ?: sheets.singleOrNull()?.takeIf { audio.size == 1 }
            }
            val cover = covers.minByOrNull { FOLDER_COVER_NAMES.indexOf(it.name.substringBeforeLast('.').lowercase()) }
            for (doc in audio) {
                ensureActive()
                val key = doc.uri.toString()
                if (skipFolder || !LibraryManager.isSizeEligible(doc.bytes, config.minFileSizeKb)) {
                    excluded++
                    filteredUris.add(key)
                    continue
                }
                val lrc = lyrics[doc.name.substringBeforeLast('.').lowercase()]
                val sheet = sheetFor(doc)
                val place = storagePlace(key)
                if (sheet != null) sheetPlaces += place
                else if (place in systemPlaces) {
                    leftToSystem++
                    continue
                }
                val stamps = listOfNotNull(doc, lrc, sheet, cover).map { it.modifiedMs }
                val changed = if (stamps.any { it == 0L }) 0L else stamps.max()
                val before = known[key].orEmpty()
                val coverUri = artworkUri(doc.uri, "${doc.version}.${cover?.version ?: "none"}", cover?.uri)
                val cached = before.takeIf { it.isNotEmpty() && index.cached(key, changed) != null }
                    ?.takeIf { ";v=" !in it.first().coverUri || it.first().coverUri == coverUri }
                    ?.takeIf { (sheet != null) == (it.first().startMs > 0 || it.first().endMs > 0 || it.size > 1) }
                if (cached != null) {
                    if (cached.sumOf { it.durationMs } < config.minDurationSec * 1000L) {
                        short++
                        filteredUris.add(key)
                    } else ready += cached.map { it.copy(scanRoot = root, coverUri = coverUri) }
                    continue
                }
                pending += PendingFile(null) {
                    val result = readOr(null) { FileResult.Songs(listOfNotNull(readSaf(context, doc.uri, coverUri))) }
                    val song = (result as? FileResult.Songs)?.tracks?.singleOrNull()
                    val parts = song?.let { sheet?.let(::text)?.let(::parseCue)?.let { cue -> cue.entries.firstOrNull { it.key.equals(doc.name, true) } ?: cue.entries.singleOrNull() }?.value }
                    when {
                        song == null && before.isNotEmpty() && result === FileResult.Broken -> FileResult.Songs(before)
                        song == null -> FileResult.Broken
                        !LibraryManager.isDurationEligible(song.durationMs, config.minDurationSec) -> FileResult.TooShort(key)
                        parts != null && parts.size > 1 -> FileResult.Songs(song.copy(scanRoot = root).splitBy(parts))
                        else -> FileResult.Songs(listOf(song.copy(scanRoot = root, lyricsText = lrc?.let(::text).orEmpty())))
                    }
                }
            }
            for ((subId, name) in folders) walk(subId, "$path/$name", depth + 1)
        }

        walk(rootDocId, excludedTreePath(rootDocId), 0)
        if (ignoredFolders.isNotEmpty()) for ((uri, tracks) in known) {
            if (tracks.none { it.scanRoot == root }) continue
            val id = runCatching { DocumentsContract.getDocumentId(Uri.parse(uri)) }.getOrNull() ?: continue
            if (rootDocId in ignoredFolders || id.split('/').dropLast(1).runningReduce { a, b -> "$a/$b" }.any { it in ignoredFolders }) {
                filteredUris.add(uri)
                excluded++
            }
        }
        SourceListing(
            ready, pending, short, excluded, filteredUris, sidecars,
            sheetPlaces = sheetPlaces, leftToSystem = leftToSystem,
        )
    }
}
