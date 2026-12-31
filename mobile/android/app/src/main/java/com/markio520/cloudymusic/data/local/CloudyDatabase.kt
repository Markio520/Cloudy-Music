package com.markio520.cloudymusic.data.local

import android.content.ContentValues
import android.content.Context
import android.database.Cursor
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import androidx.core.database.sqlite.transaction
import com.markio520.cloudymusic.core.CloudChange
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.model.RecentClearUndo
import com.markio520.cloudymusic.model.restoreClearedRecentPlays
import com.markio520.cloudymusic.data.MovedLibrary
import com.markio520.cloudymusic.model.ImportTrackRecord
import com.markio520.cloudymusic.model.InstalledSourcePack
import com.markio520.cloudymusic.model.PlaylistImportRecord
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.SyncConflictNotice
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.UNKNOWN_ARTIST
import com.markio520.cloudymusic.model.normalizeTrackKeyPart
import com.markio520.cloudymusic.model.restoreRemovedOrder
import java.io.File
import kotlin.math.abs
import org.json.JSONObject

// Keep import aliases aligned with TrackItem.toCloudSong and orderSong.
// Older snapshots may have an empty source key even when identityKey is valid.
internal fun alternateKey(source: String, key: String, identity: String) =
    source.ifBlank { "local" } to key.ifBlank { identity }

// The original file size already forms part of LocalAudioScanner's artwork version.
// MediaStore: modified.generation.bytes. SAF: modified.bytes.coverVersion.
private fun scanFileSize(t: TrackItem): Long {
    val version = t.coverUri.substringAfter(";v=", "").substringBefore(":folder:")
    val part = if (t.identityKey.startsWith("local:ms:")) 2 else 1
    return version.split('.').getOrNull(part)?.toLongOrNull()?.coerceAtLeast(0L) ?: 0L
}

private fun TrackItem.isMoveCandidate() =
    isLocal && (identityKey.startsWith("local:ms:") || identityKey.startsWith("local:saf:")) &&
        startMs == 0L && endMs == 0L && '#' !in identityKey && !unsupported &&
        title.isNotBlank() && title != "未知曲目" && artist.isNotBlank() && artist != UNKNOWN_ARTIST

private fun hiddenRecord(t: TrackItem, scanMissing: Boolean): String = JSONObject().apply {
    put("sourceId", t.sourceId)
    put("sourceKey", t.sourceKey)
    put("title", t.title)
    put("artist", t.artist)
    put("album", t.album)
    put("durationMs", t.durationMs)
    put("originSource", t.originSource)
    put("originKey", t.originKey)
    put("discNumber", t.discNumber)
    put("trackNumber", t.trackNumber)
    put("albumArtist", t.albumArtist)
    put("year", t.year)
    put("totalTrackCount", t.totalTrackCount)
    if (scanMissing) {
        put("scanMissing", true)
        put("addedAt", t.addedAt)
        put("format", t.format)
        put("lyricsText", t.lyricsText)
        put("bytes", scanFileSize(t))
    }
    if (t.identityKey.startsWith("local:dl:")) {
        put("uri", t.uri)
        put("coverUri", t.coverUri)
        put("format", t.format)
        put("bitrateKbps", t.bitrateKbps)
        put("sampleRateHz", t.sampleRateHz)
        put("lyricsText", t.lyricsText)
        put("addedAt", t.addedAt)
    }
}.toString()

private fun parseHiddenRecord(
    identityKey: String, record: String, addedAt: Long = System.currentTimeMillis(),
): TrackItem = JSONObject(record).run {
    TrackItem(
        identityKey = identityKey,
        title = getString("title"),
        artist = getString("artist").let { if (it == "未知艺术家") UNKNOWN_ARTIST else it },
        album = optString("album"),
        durationMs = optLong("durationMs"),
        uri = optString("uri"),
        coverUri = optString("coverUri"),
        sourceId = getString("sourceId"),
        sourceKey = getString("sourceKey"),
        format = optString("format"),
        bitrateKbps = optInt("bitrateKbps"),
        sampleRateHz = optInt("sampleRateHz"),
        lyricsText = optString("lyricsText"),
        addedAt = optLong("addedAt", addedAt),
        originSource = optString("originSource"),
        originKey = optString("originKey"),
        discNumber = optInt("discNumber", 1),
        trackNumber = optInt("trackNumber"),
        albumArtist = optString("albumArtist"),
        year = optInt("year"),
        totalTrackCount = optInt("totalTrackCount"),
    )
}

private fun isExistingFile(uri: String): Boolean = uri.startsWith("file:") &&
    runCatching { File(java.net.URI(uri)).isFile }.getOrDefault(false)

/** A change that cannot be uploaded, with the reason to show. [kind] is that of the change, or "order". */
data class BlockedSync(
    val kind: String,
    val list: String,
    val source: String,
    val key: String,
    val title: String,
    val reason: String,
)

/**
 * Offline-first SQLite library database for Cloudy Music Android.
 * Stores local/remote tracks, favorites, playlists, recent history,
 * pending Private Cloud sync ops, installed declarative source packs,
 * and persisted playback state.
 */
class CloudyDatabase(context: Context) : SQLiteOpenHelper(context, DB_NAME, null, DB_VERSION) {

    /** Lets a media button find out without the database whether there is something to resume. */
    private val resumable by lazy { File(filesDir, "resumable_queue") }
    private val filesDir by lazy { context.filesDir }

    override fun onConfigure(db: SQLiteDatabase) {
        super.onConfigure(db)
        db.enableWriteAheadLogging()
        runCatching {
            db.rawQuery("PRAGMA busy_timeout = 5000", null).use { it.moveToFirst() }
        }
    }

    override fun onCreate(db: SQLiteDatabase) = createTables(db)

    override fun onOpen(db: SQLiteDatabase) {
        if (!runCatching { db.isReadOnly }.getOrDefault(false)) ensureSupplementalIndexes(db)
        if (!MovedLibrary.takeForgetFiles(filesDir)) return
        // The songs stay in the lists and get their files back from a scan or from a file like them.
        db.execSQL("UPDATE tracks SET uri = '' WHERE source_id = 'local'")
        resumable.delete()
    }

    private fun ensureSupplementalIndexes(db: SQLiteDatabase) {
        for (sql in SUPPLEMENTAL_INDEXES) db.execSQL(sql)
    }

    override fun onUpgrade(db: SQLiteDatabase, oldVersion: Int, newVersion: Int) {
        if (oldVersion < 3) upgradeToVersion3(db)
        if (oldVersion < 4) {
            for (column in ALBUM_COLUMNS) db.execSQL("ALTER TABLE tracks ADD COLUMN $column")
            // Re-read cached SAF tags once, including CUE parts. MediaStore returns tags on every listing.
            db.execSQL("UPDATE kv_state SET v = '0' WHERE k GLOB 'scan_saf:*'")
        }
    }

    /** The lists stay. The queue, playlist pins and covers, and source packs changed format in v3. */
    private fun upgradeToVersion3(db: SQLiteDatabase) {
        for ((table, columns) in ADDED_COLUMNS) for (column in columns) db.execSQL("ALTER TABLE $table ADD COLUMN $column")
        db.execSQL("UPDATE favorites SET position = -liked_at")
        db.execSQL("DROP TABLE source_packs")
        createTables(db)
        db.execSQL(
            "INSERT INTO hidden_tracks(identity_key, record) SELECT substr(k, 14), v FROM kv_state WHERE k GLOB 'hidden_track:*'",
        )
        db.execSQL(
            "DELETE FROM kv_state WHERE k GLOB 'hidden_track:*'" +
                " OR k IN ('last_queue', 'playlist_extra_meta_v1', 'playlist_import_records_v1')",
        )
    }

    private fun createTables(db: SQLiteDatabase) = SCHEMA.split(";\n").filter { it.isNotBlank() }.forEach(db::execSQL)

    // --- Tracks ---

    private val supportsUpsert by lazy {
        // Some API 28/29 devices still ship SQLite 3.22.
        readableDatabase.rawQuery("SELECT sqlite_version()", null).use {
            it.moveToFirst()
            val version = it.getString(0).split('.')
            version[0].toInt() > 3 || (version[0] == "3" && version[1].toInt() >= 24)
        }
    }

    fun upsertTracks(tracks: List<TrackItem>) {
        if (tracks.isEmpty()) return
        writableDatabase.transaction { mergeTracks(tracks) }
    }

    /** [rescan] is false for files the user picked: those say nothing about other songs. */
    fun importSafTracks(tracks: List<TrackItem>, rescan: Boolean = false) {
        if (tracks.isEmpty()) return
        writableDatabase.transaction {
            restoreHiddenDownloads(tracks.mapTo(hashSetOf()) { it.uri }, rescan)
            // A scan of the download folder finds files that are already in the library as downloads.
            val downloaded = if (rescan) downloadedUris() else emptySet()
            mergeTracks(tracks.filterNot { it.uri in downloaded })
            linkForeignSongs()
        }
        updateResumable()
    }

    private fun SQLiteDatabase.downloadedUris(): Set<String> = buildSet {
        rawQuery("SELECT uri FROM tracks WHERE identity_key GLOB 'local:dl:*' AND uri != ''", null).use { c ->
            while (c.moveToNext()) {
                c.getString(0)?.takeIf { it.isNotBlank() }?.let { add(it) }
            }
        }
    }

    fun replaceMediaStoreTracks(
        tracks: List<TrackItem>,
        preservePredicate: ((TrackItem) -> Boolean)? = null,
        incremental: Boolean = false,
        finishScan: Boolean = true,
        filteredUris: Set<String> = emptySet(),
    ) {
        writableDatabase.transaction {
            restoreHiddenDownloads(tracks.mapTo(hashSetOf()) { it.uri }, rescan = true)
            // Coordinate deduplication with DownloadManager: skip MediaStore rows whose URI
            // is already managed by a `local:dl:*` downloaded track.
            val downloadedUris = downloadedUris()
            val dedupedTracks = if (downloadedUris.isEmpty()) {
                tracks
            } else {
                tracks.filterNot { it.uri in downloadedUris }
            }
            val present = dedupedTracks.mapTo(hashSetOf()) { it.identityKey }

            val existingMs = queryTracksOn(
                this,
                "SELECT * FROM tracks WHERE identity_key GLOB 'local:ms:*'",
                emptyArray(),
            )
            val relocatedKeys = hashSetOf<String>()
            val stale = mutableListOf<String>()
            val filtered = mutableListOf<String>()
            for (existing in existingMs) {
                // Preserve local:ms:* tracks that were manually relocated to SAF/file URIs.
                val isManuallyRelocated = existing.uri.isNotBlank() &&
                    !existing.uri.startsWith("content://media/", ignoreCase = true)
                if (isManuallyRelocated) {
                    relocatedKeys.add(existing.identityKey)
                    continue
                }
                if (preservePredicate != null && preservePredicate(existing)) {
                    continue
                }
                if (existing.identityKey !in present) {
                    if (existing.uri in filteredUris) filtered += existing.identityKey else stale += existing.identityKey
                }
            }

            val toMerge = if (relocatedKeys.isEmpty()) {
                dedupedTracks
            } else {
                dedupedTracks.filterNot { it.identityKey in relocatedKeys }
            }
            mergeTracks(if (incremental) changedScanRows(toMerge, existingMs.associateBy { it.identityKey }) else toMerge)
            // A removable volume may reappear. Keep the user's playlist and
            // favorite links; joins hide them until the recording is available.
            hideTracks(filtered)
            hideTracks(stale, scanMissing = true)
            if (finishScan) linkForeignSongs(existingMs, toMerge)
        }
        updateResumable()
    }

    /**
     * Drops track rows but keeps what the cloud calls each linked song, so that changes from other
     * devices and playlist orders still reach it. Downloads keep everything: a scan sees their file
     * under another identity and could not bring them back.
     */
    private fun SQLiteDatabase.hideTracks(keys: Collection<String>, scanMissing: Boolean = false): Int {
        val distinctKeys = keys.distinct()
        if (distinctKeys.isEmpty()) return 0
        val retained = if (scanMissing) localHistoryKeys() else emptySet()
        var removed = 0
        compileStatement("INSERT OR REPLACE INTO hidden_tracks(identity_key, record) VALUES (?, ?)").use { insertHidden ->
            for (chunk in distinctKeys.chunked(QUERY_KEYS)) {
                val placeholders = chunk.joinToString(",") { "?" }
                val args = chunk.toTypedArray()
                val rows = queryTracksOn(this, "SELECT * FROM tracks WHERE identity_key IN ($placeholders)", args)
                if (rows.isNotEmpty()) {
                    val referenced = hashSetOf<String>()
                    rawQuery("SELECT identity_key FROM favorites WHERE identity_key IN ($placeholders)", args).use { c ->
                        while (c.moveToNext()) referenced.add(c.getString(0))
                    }
                    rawQuery("SELECT DISTINCT identity_key FROM playlist_tracks WHERE identity_key IN ($placeholders)", args).use { c ->
                        while (c.moveToNext()) referenced.add(c.getString(0))
                    }
                    val blankUriKeys = rows.mapNotNull { it.identityKey.takeIf { _ -> it.uri.isBlank() } }
                    val existingHidden = if (blankUriKeys.isEmpty()) {
                        emptySet()
                    } else {
                        buildSet {
                            val hp = blankUriKeys.joinToString(",") { "?" }
                            rawQuery(
                                "SELECT identity_key FROM hidden_tracks WHERE identity_key IN ($hp)",
                                blankUriKeys.toTypedArray(),
                            ).use { c ->
                                while (c.moveToNext()) add(c.getString(0))
                            }
                        }
                    }
                    for (track in rows) {
                        val key = track.identityKey
                        val keepHidden = key in retained || key.startsWith("local:dl:") || key in referenced
                        if (keepHidden && (track.uri.isNotBlank() || key !in existingHidden)) {
                            insertHidden.clearBindings()
                            insertHidden.bindString(1, key)
                            insertHidden.bindString(2, hiddenRecord(track, scanMissing && track.isMoveCandidate()))
                            insertHidden.executeInsert()
                        }
                    }
                }
                removed += delete("tracks", "identity_key IN ($placeholders)", args)
            }
        }
        // Nothing refers to these any more. A download has to be found again by its file.
        delete(
            "hidden_tracks",
            "identity_key NOT GLOB 'local:dl:*' AND identity_key NOT IN (SELECT identity_key FROM favorites)" +
                " AND identity_key NOT IN (SELECT identity_key FROM playlist_tracks)" +
                " AND record NOT LIKE '%\"scanMissing\":true%'",
            null,
        )
        return removed
    }

    private fun SQLiteDatabase.restoreHiddenDownloads(uris: Set<String>, rescan: Boolean) {
        val gone = hiddenRecords("local:dl:*").filter { it.uri in uris || (rescan && isExistingFile(it.uri)) }
        if (gone.isNotEmpty()) mergeTracks(gone)
    }

    private fun hiddenRecords(glob: String): List<TrackItem> = buildList {
        readableDatabase.rawQuery("SELECT identity_key, record FROM hidden_tracks WHERE identity_key GLOB ?", arrayOf(glob)).use { c ->
            while (c.moveToNext()) runCatching { parseHiddenRecord(c.getString(0), c.getString(1)) }.getOrNull()?.let(::add)
        }
    }

    /** Songs in the favorites or playlists that have no track row at the moment. */
    private fun hiddenTracks(): Map<String, TrackItem> {
        val out = linkedMapOf<String, TrackItem>()
        readableDatabase.rawQuery(
            """
            SELECT m.identity_key AS identity_key, h.record AS record
            FROM (SELECT identity_key FROM favorites UNION SELECT identity_key FROM playlist_tracks) m
            LEFT JOIN hidden_tracks h ON h.identity_key = m.identity_key
            WHERE m.identity_key NOT IN (SELECT identity_key FROM tracks)
            """.trimIndent(),
            null,
        ).use { c ->
            while (c.moveToNext()) {
                val key = c.getString(0)
                val track = c.getString(1)?.let { runCatching { parseHiddenRecord(key, it) }.getOrNull() }
                    // Without a record: scanned files carry their key inside the identity.
                    ?: key.takeIf { it.startsWith("local:ms:") || it.startsWith("local:saf:") }
                        ?.let { TrackItem(identityKey = it, title = it, artist = "", sourceKey = it.removePrefix("local:")) }
                if (track != null) out[key] = track
            }
        }
        return out
    }

    private fun SQLiteDatabase.mergeTracks(tracks: List<TrackItem>) {
        if (tracks.isEmpty()) return
        val linked = linkedSongs()
        if (supportsUpsert) {
            compileStatement(UPSERT_TRACK).use { stmt ->
                for (track in tracks) {
                    // The file belongs to the other row, see [linkedSongs].
                    val t = if (track.identityKey in linked) track.copy(uri = "") else track
                    stmt.clearBindings()
                    stmt.bindString(1, t.identityKey)
                    stmt.bindString(2, t.title)
                    stmt.bindString(3, t.artist)
                    stmt.bindString(4, t.album)
                    stmt.bindLong(5, t.durationMs)
                    stmt.bindString(6, t.uri)
                    stmt.bindString(7, t.coverUri)
                    stmt.bindString(8, t.sourceId)
                    stmt.bindString(9, t.sourceKey)
                    stmt.bindString(10, t.format)
                    stmt.bindLong(11, t.bitrateKbps.toLong())
                    stmt.bindLong(12, t.sampleRateHz.toLong())
                    stmt.bindString(13, t.lyricsText)
                    stmt.bindString(14, t.rawSourceJson)
                    stmt.bindLong(15, t.addedAt)
                    stmt.bindString(16, t.scanRoot)
                    stmt.bindLong(17, t.startMs)
                    stmt.bindLong(18, t.endMs)
                    stmt.bindLong(19, if (t.unsupported) 1L else 0L)
                    stmt.bindString(20, t.originSource)
                    stmt.bindString(21, t.originKey)
                    stmt.bindLong(22, t.discNumber.toLong())
                    stmt.bindLong(23, t.trackNumber.toLong())
                    stmt.bindString(24, t.albumArtist)
                    stmt.bindLong(25, t.year.toLong())
                    stmt.bindLong(26, t.totalTrackCount.toLong())
                    stmt.execute()
                }
            }
        } else {
            for (track in tracks) {
                val t = if (track.identityKey in linked) track.copy(uri = "") else track
                val cv = ContentValues().apply {
                    put("identity_key", t.identityKey)
                    put("title", t.title)
                    put("artist", t.artist)
                    put("album", t.album)
                    put("duration_ms", t.durationMs)
                    if (t.uri.isNotBlank()) put("uri", t.uri)
                    if (t.coverUri.isNotBlank()) put("cover_uri", t.coverUri)
                    put("source_id", t.sourceId)
                    put("source_key", t.sourceKey)
                    put("format", t.format)
                    put("bitrate_kbps", t.bitrateKbps)
                    put("sample_rate_hz", t.sampleRateHz)
                    if (t.lyricsText.isNotBlank()) put("lyrics_text", t.lyricsText)
                    if (t.rawSourceJson.isNotBlank()) put("raw_source_json", t.rawSourceJson)
                    if (t.scanRoot.isNotBlank()) put("scan_root", t.scanRoot)
                    put("start_ms", t.startMs)
                    put("end_ms", t.endMs)
                    put("unsupported", if (t.unsupported) 1 else 0)
                    put("disc_number", t.discNumber)
                    put("track_number", t.trackNumber)
                    put("album_artist", t.albumArtist)
                    put("year", t.year)
                    put("total_track_count", t.totalTrackCount)
                    if (t.originKey.isNotBlank()) {
                        put("origin_source", t.originSource)
                        put("origin_key", t.originKey)
                    }
                }
                if (update("tracks", cv, "identity_key = ?", arrayOf(t.identityKey)) == 0) {
                    cv.put("added_at", t.addedAt)
                    insertOrThrow("tracks", null, cv)
                }
            }
        }
        execSQL("DELETE FROM hidden_tracks WHERE identity_key IN (SELECT identity_key FROM tracks WHERE uri != '')")
    }

    fun getAllLocalTracks(): List<TrackItem> = queryTracks(
        "SELECT $LIST_TRACK_COLUMNS FROM tracks WHERE source_id = 'local' AND uri != '' ORDER BY added_at DESC, title COLLATE NOCASE ASC",
        emptyArray(),
    )

    fun getAllTracks(): List<TrackItem> = queryTracks(
        "SELECT $LIST_TRACK_COLUMNS FROM tracks ORDER BY added_at DESC, title COLLATE NOCASE ASC",
        emptyArray(),
    )

    fun getTrack(identityKey: String): TrackItem? = queryTracks(
        "SELECT * FROM tracks WHERE identity_key = ? LIMIT 1",
        arrayOf(identityKey),
        includeLyrics = true,
    ).firstOrNull()

    /** Returns identity_key -> lyrics_text for local playable tracks that have stored lyrics. */
    fun localTrackLyrics(): Map<String, String> = buildMap {
        readableDatabase.rawQuery(
            "SELECT identity_key, lyrics_text FROM tracks WHERE source_id = 'local' AND uri != '' AND lyrics_text != ''",
            null,
        ).use { c ->
            while (c.moveToNext()) put(c.getString(0), c.getString(1))
        }
    }

    /** Returns identity_key -> lyrics_text for local playable tracks whose lyrics contain [query]. */
    fun searchLocalLyrics(query: String): Map<String, String> {
        val trimmed = query.trim()
        if (trimmed.isEmpty()) return emptyMap()
        val escaped = trimmed.replace("\\", "\\\\").replace("%", "\\%").replace("_", "\\_")
        return buildMap {
            readableDatabase.rawQuery(
                "SELECT identity_key, lyrics_text FROM tracks WHERE source_id = 'local' AND uri != '' AND lyrics_text != '' AND lyrics_text LIKE ? ESCAPE '\\'",
                arrayOf("%$escaped%"),
            ).use { c ->
                while (c.moveToNext()) put(c.getString(0), c.getString(1))
            }
        }
    }

    fun localTrackKeysByScanRoot(scanRoot: String): Set<String> = buildSet {
        readableDatabase.rawQuery(
            "SELECT identity_key FROM tracks WHERE scan_root = ? AND source_id = 'local' AND uri != ''",
            arrayOf(scanRoot),
        ).use { c ->
            while (c.moveToNext()) add(c.getString(0))
        }
    }

    internal fun trackUrisByKeys(keys: List<String>): Map<String, String> {
        if (keys.isEmpty()) return emptyMap()
        val out = hashMapOf<String, String>()
        for (part in keys.distinct().chunked(QUERY_KEYS)) {
            val placeholders = part.joinToString(",") { "?" }
            readableDatabase.rawQuery(
                "SELECT identity_key, uri FROM tracks WHERE identity_key IN ($placeholders)",
                part.toTypedArray(),
            ).use { c ->
                while (c.moveToNext()) out[c.getString(0)] = c.getString(1)
            }
        }
        return out
    }

    /** Covers of all known songs, also of those hidden from the library. */
    fun coverUris(): Set<String> = buildSet {
        readableDatabase.rawQuery("SELECT DISTINCT cover_uri FROM tracks WHERE cover_uri != ''", null)
            .use { c -> while (c.moveToNext()) add(c.getString(0)) }
        readableDatabase.rawQuery("SELECT record FROM hidden_tracks", null)
            .use { c -> while (c.moveToNext()) runCatching { JSONObject(c.getString(0)).optString("coverUri") }.getOrNull()?.let(::add) }
    }

    /** Addresses of all known files, also of songs that are hidden from the library. */
    fun contentUris(): Set<String> = buildSet {
        readableDatabase.rawQuery("SELECT uri FROM tracks WHERE uri GLOB 'content://*'", null)
            .use { c -> while (c.moveToNext()) add(c.getString(0)) }
        readableDatabase.rawQuery("SELECT record FROM hidden_tracks", null)
            .use { c -> while (c.moveToNext()) runCatching { JSONObject(c.getString(0)).optString("uri") }.getOrNull()?.let(::add) }
    }

    /** Songs by key, in the order of [keys]. A repeated key comes back as often, an unknown one is left out. */
    fun getTracks(keys: List<String>): List<TrackItem> {
        val found = tracksByKey(keys, linked = true)
        return keys.mapNotNull { found[it] }
    }

    /** The rows as they are stored, without the files, covers and lyrics that songs borrow from another row. */
    internal fun storedTracks(keys: List<String>): Map<String, TrackItem> = tracksByKey(keys, linked = false)

    private fun tracksByKey(keys: List<String>, linked: Boolean): Map<String, TrackItem> {
        val found = hashMapOf<String, TrackItem>()
        for (part in keys.distinct().chunked(QUERY_KEYS)) {
            val rows = queryTracksOn(readableDatabase,
                "SELECT * FROM tracks WHERE identity_key IN (${part.joinToString { "?" }})", part.toTypedArray())
            (if (linked) withLinkedFiles(rows) else rows).associateByTo(found) { it.identityKey }
        }
        return found
    }

    /**
     * Hides the songs of one scanned folder that are not in [keep]. Call with the found songs after a complete
     * scan, without [keep] when the folder is taken off the list. Favorites and playlists keep their entries.
     */
    fun removeScannedTracks(scanRoot: String, keep: Set<String>? = null): Int {
        val gone = mutableListOf<String>()
        readableDatabase.rawQuery("SELECT identity_key FROM tracks WHERE scan_root = ?", arrayOf(scanRoot))
            .use { c -> while (c.moveToNext()) c.getString(0).let { if (it !in keep.orEmpty()) gone += it } }
        if (keep == null) return removeTracks(gone)
        return writableDatabase.transaction { hideTracks(gone, scanMissing = true) }.also {
            if (it > 0) updateResumable()
        }
    }

    /**
     * Songs of other devices that play a file of this phone: their key to the key of the file's own row.
     * Both rows keep their identity, only the file is shared.
     */
    fun linkedSongs(): Map<String, String> = buildMap {
        readableDatabase.rawQuery("SELECT identity_key, local_key FROM track_links", null)
            .use { c -> while (c.moveToNext()) put(c.getString(0), c.getString(1)) }
    }

    fun linkSong(identityKey: String, localKey: String) {
        val cv = ContentValues().apply {
            put("identity_key", identityKey)
            put("local_key", localKey)
        }
        writableDatabase.insertWithOnConflict("track_links", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
    }

    /**
     * Lets songs that are files of another device play this phone's file of the same recording. Only when
     * exactly one file has the same title, artist and length: with several there is nothing to choose by.
     */
    fun linkForeignSongs() {
        val here = getAllLocalTracks()
        val present = here.associateBy { it.identityKey }
        val links = linkedSongs()
        val foreign = queryTracksOn(
            readableDatabase, "SELECT * FROM tracks WHERE uri = '' AND source_id IN ('local', 'device-file')", emptyArray(),
        ).filter { song ->
            song.title.isNotBlank() && song.durationMs > 0L &&
                present[links[song.identityKey]]?.let { sameLinkedFile(song, it) } != true
        }
        if (foreign.isEmpty()) return
        fun name(t: TrackItem) = normalizeTrackKeyPart(t.title) to normalizeTrackKeyPart(t.artist)
        val files = here.groupBy(::name)
        writableDatabase.transaction {
            for (song in foreign) {
                val same = files[name(song)].orEmpty().filter { abs(it.durationMs - song.durationMs) <= SAME_LENGTH_MS }
                same.singleOrNull()?.let { linkSong(song.identityKey, it.identityKey) }
            }
        }
    }

    // Resolve the application's alternate local/import identities once per
    // sync instead of scanning tracks for every incoming add or remove.
    fun alternateTrackKeys(): Map<Pair<String, String>, String> = buildMap {
        readableDatabase.rawQuery(
            "SELECT source_id, source_key, identity_key, origin_source, origin_key FROM tracks" +
                " WHERE identity_key GLOB 'local:*' OR identity_key GLOB 'import:*'",
            null,
        ).use { c ->
            while (c.moveToNext()) {
                val identity = c.getString(2)
                put(alternateKey(c.getString(0), c.getString(1), identity), identity)
                if (c.getString(4).isNotEmpty()) put(c.getString(3) to c.getString(4), identity)
            }
        }
        for (track in hiddenTracks().values) {
            val key = alternateKey(track.sourceId, track.sourceKey, track.identityKey)
            if (key !in this) put(key, track.identityKey)
            val origin = track.originSource to track.originKey
            if (track.originKey.isNotEmpty() && origin !in this) put(origin, track.identityKey)
        }
        // What this phone uploaded itself is certain, everything above is derived.
        readableDatabase.rawQuery("SELECT source, song_key, identity_key FROM cloud_keys", null)
            .use { c -> while (c.moveToNext()) put(c.getString(0) to c.getString(1), c.getString(2)) }
    }

    private fun SQLiteDatabase.localHistoryKeys(): Set<String> = buildSet {
        rawQuery(
            "SELECT identity_key FROM recent_plays UNION SELECT identity_key FROM play_queue" +
                " UNION SELECT substr(k, 12) FROM kv_state WHERE k GLOB 'lyric_pick:*' AND v != ''",
            null,
        ).use { c -> while (c.moveToNext()) add(c.getString(0)) }
        val prefs = LyricsUserPrefs.fromJson(getState(LyricsUserPrefs.KV_KEY))
        addAll(prefs.boundLocalLyricsUri.keys)
        addAll(prefs.trackOffsetsMs.keys)
    }

    /**
     * Called inside the scan transaction after all sources have reported, never on a partial batch.
     * Reuse the original row key so queue, favorites, order, history and lyric choices stay together.
     * Returns the provisional scanner keys that were replaced, for the scan statistics.
     */
    internal fun linkForeignSongs(before: List<TrackItem>, scanned: List<TrackItem>): Map<String, String> =
        writableDatabase.transaction {
            val moved = recoverScannedMoves(before, scanned)
            linkForeignSongs()
            moved
        }

    private fun SQLiteDatabase.recoverScannedMoves(before: List<TrackItem>, scanned: List<TrackItem>): Map<String, String> {
        if (scanned.isEmpty()) return emptyMap()
        val missing = buildList<Pair<TrackItem, Long>> {
            rawQuery(
                "SELECT identity_key, record FROM hidden_tracks WHERE record LIKE '%\"scanMissing\":true%'",
                null,
            ).use { c ->
                while (c.moveToNext()) {
                    val key = c.getString(0)
                    val raw = c.getString(1)
                    runCatching { parseHiddenRecord(key, raw) to JSONObject(raw).optLong("bytes") }.getOrNull()?.let(::add)
                }
            }
        }
        if (missing.isEmpty()) return emptyMap()
        fun fingerprint(t: TrackItem) = normalizeTrackKeyPart(t.title) to normalizeTrackKeyPart(t.artist)
        val files = getAllLocalTracks().filter { it.isMoveCandidate() }.groupBy(::fingerprint)
        val candidates = scanned.associateBy { it.identityKey }
        val previous = before.mapTo(hashSetOf()) { it.identityKey }
        val oldCounts = before.filter { it.isMoveCandidate() }.groupingBy(::fingerprint).eachCount()
        val protectedKeys = localHistoryKeys() + getFavoriteLinks() + buildSet<String> {
            rawQuery("SELECT identity_key FROM playlist_tracks GROUP BY identity_key", null)
                .use { c -> while (c.moveToNext()) add(c.getString(0)) }
        }
        val moved = mutableMapOf<String, String>()
        val recovered = mutableListOf<TrackItem>()
        for ((name, group) in missing.groupBy { fingerprint(it.first) }) {
            val (old, bytes) = group.singleOrNull() ?: continue
            val file = files[name]?.singleOrNull() ?: continue
            if ((oldCounts[name] ?: 0) > 1) continue
            if (file.identityKey in previous || file.identityKey in protectedKeys || candidates[file.identityKey]?.uri != file.uri) continue
            if (old.identityKey in candidates || old.identityKey == file.identityKey) continue
            if (old.identityKey.startsWith("local:ms:") != file.identityKey.startsWith("local:ms:")) continue
            if (old.album.isNotBlank() && file.album.isNotBlank() && normalizeTrackKeyPart(old.album) != normalizeTrackKeyPart(file.album)) continue
            if (old.format.isNotBlank() && file.format.isNotBlank() && !old.format.equals(file.format, ignoreCase = true)) continue
            val newBytes = scanFileSize(file)
            val sizeKnown = bytes > 0 && newBytes > 0
            if (sizeKnown && bytes != newBytes) continue
            if (old.durationMs > 0 && file.durationMs > 0) {
                if (old.durationMs != file.durationMs) continue
            } else if (!sizeKnown) continue
            val fileLyrics = if (old.lyricsText.isNotBlank()) "" else {
                candidates[file.identityKey]?.lyricsText.orEmpty().ifBlank { getTrack(file.identityKey)?.lyricsText.orEmpty() }
            }
            if (delete("tracks", "identity_key = ? AND uri = ?", arrayOf(file.identityKey, file.uri)) != 1) continue
            // A cloud sync may have recreated a placeholder and borrowed this file during the scan.
            delete("track_links", "identity_key = ?", arrayOf(old.identityKey))
            execSQL("UPDATE track_links SET local_key = ? WHERE local_key = ?", arrayOf(old.identityKey, file.identityKey))
            recovered += file.copy(
                identityKey = old.identityKey, sourceKey = old.sourceKey, addedAt = old.addedAt,
                lyricsText = old.lyricsText.ifBlank { fileLyrics },
            )
            moved[file.identityKey] = old.identityKey
        }
        mergeTracks(recovered)
        return moved
    }

    /** The song as remembered when its track row went away. It has no file until it is found again. */
    fun hiddenTrack(identityKey: String): TrackItem? = readableDatabase.rawQuery(
        "SELECT record FROM hidden_tracks WHERE identity_key = ?", arrayOf(identityKey),
    ).use { c -> if (c.moveToFirst()) runCatching { parseHiddenRecord(identityKey, c.getString(0)).copy(uri = "") }.getOrNull() else null }

    /** The online queue writer and the lyric resolver run independently. Either can finish first. */
    fun storeTrackLyrics(track: TrackItem, lyricsText: String) {
        writableDatabase.transaction {
            if (!track.isLocal && getTrack(track.identityKey) == null) mergeTracks(listOf(track))
            updateTrackLyrics(track.identityKey, lyricsText)
        }
    }

    fun updateTrackLyrics(identityKey: String, lyricsText: String) {
        val cv = ContentValues().apply { put("lyrics_text", lyricsText) }
        writableDatabase.update("tracks", cv, "identity_key = ?", arrayOf(identityKey))
    }

    private fun queryTracks(sql: String, args: Array<String>, includeLyrics: Boolean = false): List<TrackItem> =
        withLinkedFiles(queryTracksOn(readableDatabase, sql, args), includeLyrics = includeLyrics)

    // A MediaStore row or a folder URI can be reused after deleting a file.
    // A persistent alias must not quietly start playing a different recording.
    private fun sameLinkedFile(song: TrackItem, file: TrackItem): Boolean =
        file.isLocal && file.uri.isNotBlank() && file.playable &&
            normalizeTrackKeyPart(song.title) == normalizeTrackKeyPart(file.title) &&
            normalizeTrackKeyPart(song.artist) == normalizeTrackKeyPart(file.artist) &&
            (song.durationMs <= 0 || file.durationMs > 0 && abs(file.durationMs - song.durationMs) <= SAME_LENGTH_MS)

    /** Fills in the file of songs that play a recording of this phone. */
    private fun withLinkedFiles(tracks: List<TrackItem>, includeLyrics: Boolean = true): List<TrackItem> {
        if (tracks.all { it.playable }) return tracks
        val links = linkedSongs()
        val wanted = tracks.mapNotNull { if (it.playable) null else links[it.identityKey] }
        if (wanted.isEmpty()) return tracks
        // Resolve exactly one hop. Old or corrupt cyclic links have no physical file.
        val files = tracksByKey(wanted, linked = false)
        return tracks.map { t ->
            val file = (if (t.playable) null else files[links[t.identityKey]]) ?: return@map t
            if (!sameLinkedFile(t, file)) return@map t
            t.copy(
                uri = file.uri, coverUri = t.coverUri.ifBlank { file.coverUri }, format = file.format,
                bitrateKbps = file.bitrateKbps, sampleRateHz = file.sampleRateHz,
                lyricsText = if (includeLyrics) t.lyricsText.ifBlank { file.lyricsText } else "",
                startMs = file.startMs, endMs = file.endMs, unsupported = file.unsupported,
                discNumber = file.discNumber, trackNumber = file.trackNumber,
                totalTrackCount = file.totalTrackCount,
                albumArtist = t.albumArtist.ifBlank { file.albumArtist },
                year = t.year.takeIf { it > 0 } ?: file.year,
            )
        }
    }

    private fun queryTracksOn(db: SQLiteDatabase, sql: String, args: Array<String>): List<TrackItem> =
        db.rawQuery(sql, args).use { c -> buildList { while (c.moveToNext()) add(readTrack(c)) } }

    /** Reads the columns of `SELECT * FROM tracks`. */
    private fun readTrack(c: Cursor) = TrackItem(
        identityKey = c.getString(0),
        title = c.getString(1),
        artist = c.getString(2).let { if (it == "未知艺术家") UNKNOWN_ARTIST else it },
        album = c.getString(3),
        durationMs = c.getLong(4),
        uri = c.getString(5),
        coverUri = c.getString(6),
        sourceId = c.getString(7),
        sourceKey = c.getString(8),
        format = c.getString(9),
        bitrateKbps = c.getInt(10),
        sampleRateHz = c.getInt(11),
        lyricsText = c.getString(12),
        rawSourceJson = c.getString(13),
        addedAt = c.getLong(14),
        scanRoot = c.getString(15),
        startMs = c.getLong(16),
        endMs = c.getLong(17),
        unsupported = c.getInt(18) != 0,
        originSource = c.getString(19),
        originKey = c.getString(20),
        discNumber = c.getInt(21),
        trackNumber = c.getInt(22),
        albumArtist = c.getString(23),
        year = c.getInt(24),
        totalTrackCount = c.getInt(25),
    )

    // --- Favorites ---

    fun favoriteTimes(): Map<String, Long> = buildMap {
        readableDatabase.rawQuery(
            "SELECT f.identity_key, f.liked_at FROM favorites f JOIN tracks t USING(identity_key) ORDER BY f.position", null,
        ).use { c -> while (c.moveToNext()) put(c.getString(0), c.getLong(1)) }
    }

    fun getFavoriteKeys(): Set<String> {
        val out = linkedSetOf<String>()
        readableDatabase.rawQuery("SELECT f.identity_key FROM favorites f JOIN tracks t USING(identity_key) ORDER BY f.position", null).use { c ->
            while (c.moveToNext()) out.add(c.getString(0))
        }
        return out
    }

    fun isFavorite(identityKey: String): Boolean = readableDatabase.rawQuery(
        "SELECT 1 FROM favorites f JOIN tracks t USING(identity_key) WHERE f.identity_key = ? LIMIT 1",
        arrayOf(identityKey),
    ).use { it.moveToFirst() }

    fun getFavoriteTracks(): List<TrackItem> = queryTracks(
        """
        SELECT $LIST_TRACK_COLUMNS_T FROM tracks t
        INNER JOIN favorites f ON t.identity_key = f.identity_key
        ORDER BY f.position
        """.trimIndent(),
        emptyArray(),
    )

    fun getFavoriteTracksWithTimes(): List<Pair<TrackItem, Long>> {
        val times = mutableListOf<Long>()
        val sql = """
            SELECT $LIST_TRACK_COLUMNS_T, f.liked_at
            FROM tracks t
            INNER JOIN favorites f ON t.identity_key = f.identity_key
            ORDER BY f.position
        """.trimIndent()
        val tracks = readableDatabase.rawQuery(sql, null).use { c ->
            buildList {
                while (c.moveToNext()) {
                    add(readTrack(c))
                    times += c.getLong(26)
                }
            }
        }
        return withLinkedFiles(tracks, includeLyrics = false).zip(times)
    }

    fun setFavorite(identityKey: String, liked: Boolean) {
        val db = writableDatabase
        if (liked) {
            val cv = ContentValues().apply {
                put("identity_key", identityKey)
                put("liked_at", System.currentTimeMillis())
                put("position", db.rawQuery("SELECT COALESCE(MIN(position), 0) - 1 AS top FROM favorites", null)
                    .use { it.moveToFirst(); it.getLong(0) })
            }
            db.insertWithOnConflict("favorites", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
        } else {
            db.delete("favorites", "identity_key = ?", arrayOf(identityKey))
        }
    }

    /** The favorites from top to bottom, including songs that are not in the library at the moment. */
    private fun favoriteOrder(): List<String> = readableDatabase.rawQuery("SELECT identity_key FROM favorites ORDER BY position", null)
        .use { rows -> buildList { while (rows.moveToNext()) add(rows.getString(0)) } }

    fun getFavoriteLinkTracks(): List<TrackItem> {
        val visible = getFavoriteTracks()
        val order = favoriteOrder()
        if (order.size == visible.size) return visible
        val byKey = visible.associateBy { it.identityKey }
        val hidden = hiddenTracks()
        return order.mapNotNull { byKey[it] ?: hidden[it] }
    }

    /** Arranges the favorites. [pendingId] marks an order of the user that still has to reach the cloud. */
    fun reorderFavorites(orderedKeys: List<String>, pendingId: String? = null) {
        if (orderedKeys.isEmpty()) return
        writableDatabase.transaction {
            val linked = favoriteOrder()
            val listed = orderedKeys.toHashSet()
            restoreRemovedOrder(orderedKeys, linked, linked.filterNot { it in listed }).forEachIndexed { index, key ->
                val cv = ContentValues().apply { put("position", index) }
                update("favorites", cv, "identity_key = ?", arrayOf(key))
            }
            if (pendingId != null) putState("pending_order:likes", pendingId)
        }
    }

    // --- Recent Plays ---

    fun recordRecentPlay(identityKey: String) {
        val cv = ContentValues().apply {
            put("identity_key", identityKey)
            put("played_at", System.currentTimeMillis())
        }
        writableDatabase.transaction {
            insertWithOnConflict("recent_plays", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
            execSQL(
                "DELETE FROM recent_plays WHERE identity_key IN" +
                    " (SELECT identity_key FROM recent_plays ORDER BY played_at DESC LIMIT -1 OFFSET $RECENT_KEPT)",
            )
        }
    }

    fun getRecentTracks(limit: Int = 60): List<TrackItem> = queryTracks(
        """
        SELECT $LIST_TRACK_COLUMNS_T FROM tracks t
        INNER JOIN recent_plays r ON t.identity_key = r.identity_key
        ORDER BY r.played_at DESC
        LIMIT ?
        """.trimIndent(),
        arrayOf(limit.toString()),
    )

    /** Read after every song, so without lyrics. The player loads those by key. */
    fun getRecentTracksWithTimestamps(limit: Int = 500): List<Pair<TrackItem, Long>> {
        val times = mutableListOf<Long>()
        val sql = """
            SELECT $LIST_TRACK_COLUMNS_T, r.played_at
            FROM tracks t
            INNER JOIN recent_plays r ON t.identity_key = r.identity_key
            ORDER BY r.played_at DESC
            LIMIT ?
        """.trimIndent()
        val tracks = readableDatabase.rawQuery(sql, arrayOf(limit.toString())).use { c ->
            buildList {
                while (c.moveToNext()) {
                    add(readTrack(c))
                    times += c.getLong(26)
                }
            }
        }
        return withLinkedFiles(tracks, includeLyrics = false).zip(times)
    }

    fun deleteRecentPlays(keys: Collection<String>): Int = writableDatabase.transaction {
        keys.distinct().sumOf { key -> delete("recent_plays", "identity_key = ?", arrayOf(key)) }
    }

    fun recentPlayCount(): Int = android.database.DatabaseUtils.queryNumEntries(readableDatabase, "recent_plays").toInt()

    // The screen only shows a page of playable tracks. Keep all identity and time pairs,
    // including links to recordings temporarily missing from the library.
    private fun SQLiteDatabase.recentTimes(): List<Pair<String, Long>> =
        rawQuery("SELECT identity_key, played_at FROM recent_plays", null).use { rows ->
            buildList { while (rows.moveToNext()) add(rows.getString(0) to rows.getLong(1)) }
        }

    fun clearRecentPlays(): RecentClearUndo<String> = writableDatabase.transaction {
        val snapshot = RecentClearUndo(recentTimes())
        check(delete("recent_plays", null, null) == snapshot.clearedItems.size)
        snapshot
    }

    fun restoreRecentPlays(undo: RecentClearUndo<String>) {
        writableDatabase.transaction {
            val current = recentTimes()
            val existing = current.toMap()
            for ((key, playedAt) in restoreClearedRecentPlays(current, undo) { it }) {
                if (existing[key] == playedAt) continue
                val cv = ContentValues().apply {
                    put("identity_key", key)
                    put("played_at", playedAt)
                }
                check(insertWithOnConflict("recent_plays", null, cv, SQLiteDatabase.CONFLICT_REPLACE) != -1L)
            }
        }
    }

    // Same rule as a file that disappears during a scan: only the track row goes. Favorites, playlist
    // positions and recent plays stay and show again once the recording is back. The user's lists are
    // unchanged, so there is nothing to sync.
    /** Snapshot raw rows in the same write transaction. A linked file URI belongs to another row. */
    internal fun takeLibraryTracks(identityKeys: Collection<String>): List<TrackItem> {
        val keys = identityKeys.distinct()
        if (keys.isEmpty()) return emptyList()
        val removed = writableDatabase.transaction {
            val rows = tracksByKey(keys, linked = false)
            val before = keys.mapNotNull(rows::get)
            if (before.isNotEmpty()) check(hideTracks(rows.keys) == before.size)
            before
        }
        if (removed.isNotEmpty()) updateResumable()
        return removed
    }

    internal fun restoreMissingTracks(tracks: List<TrackItem>) {
        if (tracks.isEmpty()) return
        writableDatabase.transaction {
            // A scan or reimport after removal owns its newer metadata and file location.
            val existing = tracksByKey(tracks.map { it.identityKey }, linked = false)
            mergeTracks(tracks.filterNot { it.identityKey in existing })
        }
        updateResumable()
    }

    /**
     * Makes sure that songs about to join a list have a row. The caller's copy may be older than a scan or
     * a relocation since, so an existing row keeps all it has and only takes what it lacks. The same goes for
     * what is remembered of a song that is hidden from the library.
     */
    internal fun addListedTracks(tracks: List<TrackItem>) {
        if (tracks.isEmpty()) return
        writableDatabase.transaction {
            val existing = tracksByKey(tracks.map { it.identityKey }, linked = false)
            // Those show the file of another row, nothing of it belongs in their own.
            val linked = if (existing.isEmpty()) emptyMap() else linkedSongs()
            val missingKeys = tracks.mapNotNull { it.identityKey.takeIf { key -> key !in existing } }
            val hiddenRaw = hiddenRecordsByKeys(missingKeys)
            mergeTracks(tracks.mapNotNull { track ->
                val row = existing[track.identityKey] ?: return@mapNotNull broughtBack(track, hiddenRaw[track.identityKey])
                if (track.identityKey in linked) null else completed(row, track).takeIf { it != row }
            })
        }
    }

    private fun SQLiteDatabase.hiddenRecordsByKeys(keys: List<String>): Map<String, String> {
        if (keys.isEmpty()) return emptyMap()
        val out = hashMapOf<String, String>()
        for (part in keys.distinct().chunked(QUERY_KEYS)) {
            val placeholders = part.joinToString(",") { "?" }
            rawQuery(
                "SELECT identity_key, record FROM hidden_tracks WHERE identity_key IN ($placeholders)",
                part.toTypedArray(),
            ).use { c ->
                while (c.moveToNext()) out[c.getString(0)] = c.getString(1)
            }
        }
        return out
    }

    /** [track] joins a list while it has no row: what was remembered when it was hidden is newer. */
    private fun broughtBack(track: TrackItem, rawRecord: String?): TrackItem {
        val hidden = rawRecord?.let {
            runCatching { parseHiddenRecord(track.identityKey, it, track.addedAt) }.getOrNull()
        } ?: return track
        // The record does not say these. They still hold while the file is the same.
        val row = if (hidden.uri != track.uri) hidden else hidden.copy(
            scanRoot = track.scanRoot, startMs = track.startMs, endMs = track.endMs, unsupported = track.unsupported,
        )
        // Without an address the caller does not bring the file back, see [hiddenTrack].
        return completed(row, track).let { if (track.uri.isBlank()) it.copy(uri = "") else it }
    }

    private fun completed(row: TrackItem, from: TrackItem): TrackItem {
        // Format, range and folder describe one file and stay together.
        val file = if (row.uri.isBlank() && from.uri.isNotBlank()) row.copy(
            uri = from.uri, format = from.format, bitrateKbps = from.bitrateKbps, sampleRateHz = from.sampleRateHz,
            scanRoot = from.scanRoot, startMs = from.startMs, endMs = from.endMs, unsupported = from.unsupported,
        ) else if (row.uri.isBlank() && row.format.isBlank()) row.copy(
            format = from.format, bitrateKbps = from.bitrateKbps, sampleRateHz = from.sampleRateHz,
        ) else row
        val origin = if (row.originKey.isBlank()) from else row
        return file.copy(
            artist = row.artist.ifBlank { from.artist },
            album = row.album.ifBlank { from.album },
            discNumber = if (row.trackNumber == 0 && row.discNumber == 1) from.discNumber else row.discNumber,
            trackNumber = row.trackNumber.takeIf { it > 0 } ?: from.trackNumber,
            totalTrackCount = row.totalTrackCount.takeIf { it > 0 } ?: from.totalTrackCount,
            albumArtist = row.albumArtist.ifBlank { from.albumArtist },
            year = row.year.takeIf { it > 0 } ?: from.year,
            durationMs = if (row.durationMs > 0L) row.durationMs else from.durationMs,
            coverUri = row.coverUri.ifBlank { from.coverUri },
            lyricsText = row.lyricsText.ifBlank { from.lyricsText },
            rawSourceJson = row.rawSourceJson.ifBlank { from.rawSourceJson },
            originSource = origin.originSource,
            originKey = origin.originKey,
        )
    }

    fun removeTracks(identityKeys: Collection<String>): Int {
        if (identityKeys.isEmpty()) return 0
        var removed = 0
        writableDatabase.transaction { removed = hideTracks(identityKeys) }
        updateResumable()
        return removed
    }

    fun updateTrackUri(identityKey: String, newUri: String) {
        val cv = ContentValues().apply { put("uri", newUri) }
        writableDatabase.update("tracks", cv, "identity_key = ?", arrayOf(identityKey))
    }

    // --- Playlists ---

    fun getPlaylists(): List<PlaylistItem> {
        val out = mutableListOf<PlaylistItem>()
        val sql = """
            SELECT p.id, p.name, p.created_at, p.updated_at,
                   (SELECT COUNT(*) FROM playlist_tracks pt JOIN tracks t USING(identity_key) WHERE pt.playlist_id = p.id) AS cnt,
                   (SELECT t.cover_uri FROM playlist_tracks pt
                    INNER JOIN tracks t ON t.identity_key = pt.identity_key
                    WHERE pt.playlist_id = p.id AND t.cover_uri != ''
                    ORDER BY pt.position ASC LIMIT 1) AS cover,
                   p.description, p.cover_uri, p.pinned_at
            FROM playlists p
            ORDER BY p.updated_at DESC
        """.trimIndent()
        readableDatabase.rawQuery(sql, null).use { c ->
            while (c.moveToNext()) {
                out.add(
                    PlaylistItem(
                        id = c.getString(0),
                        name = c.getString(1),
                        createdAt = c.getLong(2),
                        updatedAt = c.getLong(3),
                        trackCount = c.getInt(4),
                        coverUri = c.getString(7).ifBlank { c.getString(5).orEmpty() },
                        description = c.getString(6),
                        customCoverUri = c.getString(7),
                        pinnedAt = c.getLong(8),
                    ),
                )
            }
        }
        return out
    }

    fun upsertPlaylist(id: String, name: String) {
        val now = System.currentTimeMillis()
        val cv = ContentValues().apply {
            put("name", name)
            put("updated_at", now)
        }
        if (writableDatabase.update("playlists", cv, "id = ?", arrayOf(id)) > 0) return
        cv.put("id", id)
        cv.put("created_at", now)
        writableDatabase.insertOrThrow("playlists", null, cv)
    }

    /** Description, own cover and pin. They stay on this phone and go with the playlist row. */
    fun updatePlaylistDetails(id: String, description: String, customCoverUri: String, pinnedAt: Long) {
        val cv = ContentValues().apply {
            put("description", description)
            put("cover_uri", customCoverUri)
            put("pinned_at", pinnedAt)
        }
        writableDatabase.update("playlists", cv, "id = ?", arrayOf(id))
    }

    fun renamePlaylist(id: String, newName: String) {
        val cv = ContentValues().apply {
            put("name", newName)
            put("updated_at", System.currentTimeMillis())
        }
        writableDatabase.update("playlists", cv, "id = ?", arrayOf(id))
    }

    /** Everything that belongs to the playlist goes along: songs, order, import details and waiting uploads. */
    fun changePlaylistId(id: String, next: String) = writableDatabase.transaction {
        val record = loadImportRecord(id)
        for ((table, column) in PLAYLIST_ID_COLUMNS) {
            update(table, ContentValues().apply { put(column, next) }, "$column = ?", arrayOf(id))
        }
        pendingOrders()[id]?.let { putState("pending_order:$next", it) }
        delete("kv_state", "k = ?", arrayOf("pending_order:$id"))
        // Row ids start with the playlist id.
        if (record != null) saveImportRecord(record.copy(playlistId = next, items = record.items.map {
            if (it.id.startsWith("$id:")) it.copy(id = next + it.id.removePrefix(id)) else it
        }))
    }

    fun deletePlaylist(id: String) {
        val db = writableDatabase
        db.beginTransaction()
        try {
            db.delete("playlist_tracks", "playlist_id = ?", arrayOf(id))
            db.delete("playlists", "id = ?", arrayOf(id))
            db.delete("kv_state", "k = ?", arrayOf("pending_order:$id"))
            db.delete("playlist_imports", "playlist_id = ?", arrayOf(id))
            db.delete("playlist_import_items", "playlist_id = ?", arrayOf(id))
            db.delete("sync_blocked", "list_id = ?", arrayOf(id))
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
    }

    /** Every liked song, including songs that are not in the library at the moment. */
    fun getFavoriteLinks(): Set<String> = readableDatabase.rawQuery("SELECT identity_key FROM favorites", null)
        .use { rows -> buildSet { while (rows.moveToNext()) add(rows.getString(0)) } }

    /** Whether a song is in the favorites or a playlist, also while it is not in the library. */
    fun isLinked(list: String, identityKey: String): Boolean = (
        if (list == "likes") readableDatabase.rawQuery("SELECT 1 FROM favorites WHERE identity_key = ?", arrayOf(identityKey))
        else readableDatabase.rawQuery(
            "SELECT 1 FROM playlist_tracks WHERE playlist_id = ? AND identity_key = ?", arrayOf(list, identityKey),
        )
    ).use { it.moveToFirst() }

    /** The downloads of an online song. */
    fun downloadsOf(source: String, key: String): List<String> = readableDatabase.rawQuery(
        "SELECT identity_key FROM tracks WHERE origin_source = ? AND origin_key = ?", arrayOf(source, key),
    ).use { rows -> buildList { while (rows.moveToNext()) add(rows.getString(0)) } }

    fun playlistsContaining(identityKey: String): Set<String> = readableDatabase.rawQuery(
        "SELECT playlist_id FROM playlist_tracks WHERE identity_key=?", arrayOf(identityKey)
    ).use { rows -> buildSet { while (rows.moveToNext()) add(rows.getString(0)) } }

    fun playlistExists(playlistId: String): Boolean = readableDatabase.rawQuery(
        "SELECT 1 FROM playlists WHERE id = ? LIMIT 1",
        arrayOf(playlistId),
    ).use { it.moveToFirst() }

    fun addTrackToPlaylist(playlistId: String, identityKey: String): Boolean =
        identityKey in addTracksToPlaylist(playlistId, listOf(identityKey))

    /** Appends the songs that are not in the playlist yet and returns them. */
    fun addTracksToPlaylist(playlistId: String, identityKeys: List<String>): Set<String> {
        return writableDatabase.transaction {
            if (!playlistExists(playlistId)) return@transaction emptySet()
            // Read the end of the list once. Looking it up per song made large imports quadratic.
            var pos = rawQuery(
                "SELECT COALESCE(MAX(position), -1) + 1 FROM playlist_tracks WHERE playlist_id = ?",
                arrayOf(playlistId),
            ).use { if (it.moveToFirst()) it.getInt(0) else 0 }
            val now = System.currentTimeMillis()
            val added = linkedSetOf<String>()
            for (key in identityKeys) {
                val cv = ContentValues().apply {
                    put("playlist_id", playlistId)
                    put("identity_key", key)
                    put("position", pos)
                    put("added_at", now)
                }
                if (insertWithOnConflict("playlist_tracks", null, cv, SQLiteDatabase.CONFLICT_IGNORE) == -1L) continue
                added.add(key)
                pos++
            }
            if (added.isNotEmpty()) {
                val upd = ContentValues().apply { put("updated_at", now) }
                update("playlists", upd, "id = ?", arrayOf(playlistId))
            }
            added
        }
    }

    /** Every song linked to the playlist, including songs whose recording is currently missing. */
    fun playlistKeys(playlistId: String): Set<String> = readableDatabase.rawQuery(
        "SELECT identity_key FROM playlist_tracks WHERE playlist_id = ?", arrayOf(playlistId),
    ).use { rows -> buildSet { while (rows.moveToNext()) add(rows.getString(0)) } }

    fun removeTrackFromPlaylist(playlistId: String, identityKey: String): Boolean =
        writableDatabase.delete(
            "playlist_tracks",
            "playlist_id = ? AND identity_key = ?",
            arrayOf(playlistId, identityKey),
        ) > 0

    fun reorderPlaylistTracks(playlistId: String, orderedKeys: List<String>, pendingId: String? = null) {
        if (orderedKeys.isEmpty()) return
        val db = writableDatabase
        db.beginTransaction()
        try {
            // Songs the caller does not list, usually hidden ones, stay behind their neighbour.
            val linked = playlistOrder(playlistId)
            val listed = orderedKeys.toHashSet()
            restoreRemovedOrder(orderedKeys, linked, linked.filterNot { it in listed }).forEachIndexed { idx, key ->
                val cv = ContentValues().apply { put("position", idx) }
                db.update(
                    "playlist_tracks",
                    cv,
                    "playlist_id = ? AND identity_key = ?",
                    arrayOf(playlistId, key),
                )
            }
            val upd = ContentValues().apply { put("updated_at", System.currentTimeMillis()) }
            if (db.update("playlists", upd, "id = ?", arrayOf(playlistId)) == 1 && pendingId != null) {
                putState("pending_order:$playlistId", pendingId)
            }
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
    }

    fun getPlaylistTracks(playlistId: String): List<TrackItem> = queryTracks(
        """
        SELECT $LIST_TRACK_COLUMNS_T FROM tracks t
        INNER JOIN playlist_tracks pt ON t.identity_key = pt.identity_key
        WHERE pt.playlist_id = ?
        ORDER BY pt.position ASC, pt.added_at ASC
        """.trimIndent(),
        arrayOf(playlistId),
    )

    internal fun playlistOrder(playlistId: String): List<String> = readableDatabase.rawQuery(
        "SELECT identity_key FROM playlist_tracks WHERE playlist_id = ? ORDER BY position ASC, added_at ASC",
        arrayOf(playlistId),
    ).use { rows -> buildList { while (rows.moveToNext()) add(rows.getString(0)) } }

    /** Like [getPlaylistTracks], but includes songs that are not in the library at the moment. */
    fun getPlaylistLinks(playlistId: String): List<TrackItem> {
        val visible = getPlaylistTracks(playlistId)
        val order = playlistOrder(playlistId)
        if (order.size == visible.size) return visible
        val byKey = visible.associateBy { it.identityKey }
        val hidden = hiddenTracks()
        return order.mapNotNull { byKey[it] ?: hidden[it] }
    }

    fun pendingOrders(): Map<String, String> = buildMap {
        readableDatabase.rawQuery("SELECT k,v FROM kv_state WHERE k GLOB 'pending_order:*' ORDER BY k", null).use { c ->
            while (c.moveToNext()) put(c.getString(0).removePrefix("pending_order:"), c.getString(1))
        }
    }

    fun acknowledgeOrder(playlistId: String, pendingId: String) {
        writableDatabase.delete("kv_state", "k = ? AND v = ?", arrayOf("pending_order:$playlistId", pendingId))
    }

    // --- Sync Pending Ops & Conflicts ---

    /** [identityKey] is the song here. It is remembered, so that the same change is recognized when it comes back. */
    fun enqueueSyncOp(op: CloudChange, identityKey: String? = null) {
        op.song?.let { if (identityKey != null) rememberCloudKey(it.source, it.key, identityKey) }
        val cv = ContentValues().apply {
            put("op_id", op.id)
            put("kind", op.kind)
            put("list_id", op.list)
            put("name", op.name)
            put("song_source", op.song?.source ?: "")
            put("song_key", op.song?.key ?: "")
            put("song_title", op.song?.title ?: "")
            put("song_artist", op.song?.artist ?: "")
            put("song_album", op.song?.album ?: "")
            put("song_duration", op.song?.duration ?: 0L)
            put("created_at", System.currentTimeMillis())
        }
        check(writableDatabase.insertWithOnConflict("sync_pending_ops", null, cv, SQLiteDatabase.CONFLICT_REPLACE) != -1L)
    }

    fun rememberCloudKey(source: String, key: String, identityKey: String) {
        val cv = ContentValues().apply {
            put("source", source)
            put("song_key", key)
            put("identity_key", identityKey)
        }
        writableDatabase.insertWithOnConflict("cloud_keys", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
    }

    /** Sets a change aside that the cloud would refuse, so that the others get through. */
    fun blockSync(op: BlockedSync) {
        val cv = ContentValues().apply {
            put("kind", op.kind)
            put("list_id", op.list)
            put("song_source", op.source)
            put("song_key", op.key)
            put("title", op.title)
            put("reason", op.reason)
            put("created_at", System.currentTimeMillis())
        }
        writableDatabase.insertWithOnConflict("sync_blocked", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
    }

    fun getBlockedSync(): List<BlockedSync> = readableDatabase.rawQuery(
        "SELECT kind, list_id, song_source, song_key, title, reason FROM sync_blocked ORDER BY created_at, rowid", null,
    ).use { c ->
        buildList {
            while (c.moveToNext()) {
                add(BlockedSync(c.getString(0), c.getString(1), c.getString(2), c.getString(3), c.getString(4), c.getString(5)))
            }
        }
    }

    /** Call when the user has undone or changed what could not be synced. */
    fun unblockSync(kind: String, list: String, source: String = "", key: String = ""): Boolean =
        writableDatabase.delete(
            "sync_blocked", "kind = ? AND list_id = ? AND song_source = ? AND song_key = ?", arrayOf(kind, list, source, key),
        ) > 0

    /** The made-up key a song without a usable one was uploaded under. Its name may have changed since. */
    fun inventedCloudKey(identityKey: String): String? = readableDatabase.rawQuery(
        "SELECT song_key FROM cloud_keys WHERE identity_key = ? AND song_key GLOB 'meta:*' LIMIT 1", arrayOf(identityKey),
    ).use { if (it.moveToFirst()) it.getString(0) else null }

    fun getPendingSyncOps(): List<CloudChange> {
        val out = mutableListOf<CloudChange>()
        readableDatabase.rawQuery("SELECT * FROM sync_pending_ops ORDER BY created_at ASC, rowid ASC", null).use { c ->
            while (c.moveToNext()) {
                val src = c.getString(4)
                val key = c.getString(5)
                val song = if (src.isNotEmpty() && key.isNotEmpty()) {
                    CloudSong(
                        source = src,
                        key = key,
                        title = c.getString(6),
                        artist = c.getString(7),
                        album = c.getString(8),
                        duration = c.getLong(9),
                    )
                } else null
                out.add(
                    CloudChange(
                        id = c.getString(0),
                        kind = c.getString(1),
                        list = c.getString(2),
                        name = c.getString(3),
                        song = song,
                    ),
                )
            }
        }
        return out
    }

    fun clearPendingSyncOps(ids: List<String>) {
        if (ids.isEmpty()) return
        val db = writableDatabase
        db.beginTransaction()
        try {
            for (id in ids) {
                db.delete("sync_pending_ops", "op_id = ?", arrayOf(id))
            }
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
    }

    fun addConflictNotice(summary: String, detail: String) {
        val cv = ContentValues().apply {
            put("summary", summary)
            put("detail", detail)
            put("created_at", System.currentTimeMillis())
        }
        writableDatabase.insert("sync_conflicts", null, cv)
    }

    fun getConflictNotices(): List<SyncConflictNotice> {
        val out = mutableListOf<SyncConflictNotice>()
        readableDatabase.rawQuery("SELECT id, summary, detail, created_at FROM sync_conflicts ORDER BY created_at DESC LIMIT 20", null).use { c ->
            while (c.moveToNext()) {
                out.add(SyncConflictNotice(c.getLong(0), c.getString(1), c.getString(2), c.getLong(3)))
            }
        }
        return out
    }

    fun dismissConflictNotice(id: Long): Int =
        writableDatabase.delete("sync_conflicts", "id = ?", arrayOf(id.toString()))

    // --- Declarative Source Packs ---

    fun upsertSourcePack(pack: InstalledSourcePack) {
        val cv = ContentValues().apply {
            put("id", pack.id)
            put("name", pack.name)
            put("version", pack.version)
            put("origin", pack.origin)
            put("fingerprint", pack.fingerprint)
            put("subscription", pack.subscription)
            put("enabled", if (pack.enabled) 1 else 0)
            put("installed_at", pack.installedAt)
            put("document", pack.document)
            put("children_json", pack.childrenJson)
        }
        writableDatabase.insertWithOnConflict("source_packs", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
    }

    fun getSourcePacks(): List<InstalledSourcePack> {
        val out = mutableListOf<InstalledSourcePack>()
        readableDatabase.rawQuery("SELECT * FROM source_packs ORDER BY installed_at DESC", null).use { c ->
            while (c.moveToNext()) {
                out.add(
                    InstalledSourcePack(
                        id = c.getString(0),
                        name = c.getString(1),
                        version = c.getString(2),
                        origin = c.getString(3),
                        fingerprint = c.getString(4),
                        subscription = c.getString(5),
                        enabled = c.getInt(6) != 0,
                        installedAt = c.getLong(7),
                        document = c.getString(8),
                        childrenJson = c.getString(9),
                    ),
                )
            }
        }
        return out
    }

    internal fun restoreSourceState(id: String, fingerprint: String, enabled: Boolean, childrenJson: String): Boolean {
        val cv = ContentValues().apply {
            put("enabled", if (enabled) 1 else 0)
            put("children_json", childrenJson)
        }
        return writableDatabase.update("source_packs", cv, "id = ? AND fingerprint = ?", arrayOf(id, fingerprint)) == 1
    }

    fun setSourcePackEnabled(id: String, enabled: Boolean) {
        val cv = ContentValues().apply { put("enabled", if (enabled) 1 else 0) }
        writableDatabase.update("source_packs", cv, "id = ?", arrayOf(id))
    }

    fun deleteSourcePack(id: String) {
        writableDatabase.delete("source_packs", "id = ?", arrayOf(id))
    }

    // --- KV State (Sync Cursor, Theme, Stage Style, Last Queue/Progress) ---

    // A row beyond the ~2 MB cursor window cannot be read whole, so long values come back in pieces.
    fun getState(key: String, default: String = ""): String {
        readableDatabase.rawQuery(
            "SELECT length(v) AS n, CASE WHEN length(v) <= $STATE_CHUNK THEN v END AS v FROM kv_state WHERE k = ? LIMIT 1",
            arrayOf(key),
        ).use { c ->
            if (!c.moveToFirst()) return default
            c.getString(1)?.let { return it }
        }
        return readLongState(key, default)
    }

    private fun readLongState(key: String, default: String): String = writableDatabase.transaction(exclusive = false) {
        // One transaction, so that a write in between cannot mix two values.
        val length = rawQuery("SELECT length(v) AS n FROM kv_state WHERE k = ?", arrayOf(key))
            .use { if (it.moveToFirst()) it.getInt(0) else return@transaction default }
        buildString(length) {
            for (start in 1..length step STATE_CHUNK) {
                rawQuery("SELECT substr(v, $start, $STATE_CHUNK) AS part FROM kv_state WHERE k = ?", arrayOf(key))
                    .use { if (it.moveToFirst()) append(it.getString(0)) }
            }
        }
    }

    internal fun stateKeys(prefix: String): List<String> = readableDatabase.rawQuery(
        "SELECT k FROM kv_state WHERE k GLOB ? ORDER BY k", arrayOf("$prefix*"),
    ).use { c -> buildList { while (c.moveToNext()) add(c.getString(0)) } }

    fun putState(key: String, value: String) {
        val cv = ContentValues().apply {
            put("k", key)
            put("v", value)
        }
        check(writableDatabase.insertWithOnConflict("kv_state", null, cv, SQLiteDatabase.CONFLICT_REPLACE) != -1L)
    }

    fun getSyncCursor(): Long = getState("sync_cursor", "0").toLongOrNull() ?: 0L
    fun setSyncCursor(cursor: Long) = putState("sync_cursor", cursor.toString())

    /** Pass null for [queueKeys] when only the position moved: the saved queue is left untouched. */
    fun savePlaybackSnapshot(queueKeys: List<String>?, index: Int, positionMs: Long, mode: PlayMode) {
        writableDatabase.transaction {
            if (queueKeys != null) saveQueue(queueKeys)
            putState("last_index", index.toString())
            putState("last_pos_ms", positionMs.toString())
            putState("last_play_mode", mode.name)
        }
        if (queueKeys != null) updateResumable()
    }

    /** Rewrites only what follows the first difference. */
    private fun SQLiteDatabase.saveQueue(keys: List<String>) {
        val saved = queueKeys()
        var same = 0
        while (same < saved.size && same < keys.size && saved[same] == keys[same]) same++
        if (same < saved.size) delete("play_queue", "position >= ?", arrayOf(same.toString()))
        if (same < keys.size) {
            compileStatement("INSERT INTO play_queue(position, identity_key) VALUES (?, ?)").use { stmt ->
                for (index in same until keys.size) {
                    stmt.clearBindings()
                    stmt.bindLong(1, index.toLong())
                    stmt.bindString(2, keys[index])
                    stmt.executeInsert()
                }
            }
        }
    }

    fun queueKeys(): List<String> = readableDatabase.rawQuery("SELECT identity_key FROM play_queue ORDER BY position", null)
        .use { c -> buildList { while (c.moveToNext()) add(c.getString(0)) } }

    /** All three values are tiny. Never put a corrupt, unbounded settings row in the cursor window. */
    internal fun queueState(): Map<String, String> = readableDatabase.rawQuery(
        "SELECT k, v FROM kv_state WHERE k IN ('last_index','last_pos_ms','last_play_mode') AND length(v) <= 64", null,
    ).use { c -> buildMap { while (c.moveToNext()) put(c.getString(0), c.getString(1)) } }

    /** Whether a saved queue has at least one song that can still be played. Never opens the database. */
    fun hasResumableQueue(): Boolean = resumable.exists()

    /** Call after songs lost or got back their file. */
    fun updateResumable() {
        val playable = readableDatabase.rawQuery(
            "SELECT 1 AS found FROM play_queue q JOIN tracks t USING(identity_key) LEFT JOIN track_links l USING(identity_key)" +
                " WHERE t.uri != '' OR t.raw_source_json != ''" +
                " OR l.local_key IN (SELECT identity_key FROM tracks WHERE uri != '') LIMIT 1",
            null,
        ).use { it.moveToFirst() }
        runCatching { if (playable) resumable.createNewFile() else resumable.delete() }
    }

    // --- Playlist import details ---

    fun saveImportRecord(record: PlaylistImportRecord) {
        writableDatabase.transaction {
            delete("playlist_import_items", "playlist_id = ?", arrayOf(record.playlistId))
            val summary = ContentValues().apply {
                put("playlist_id", record.playlistId)
                put("summary_json", record.copy(items = emptyList()).toJson().toString())
            }
            insertWithOnConflict("playlist_imports", null, summary, SQLiteDatabase.CONFLICT_REPLACE)
            record.items.forEachIndexed { index, item ->
                val row = ContentValues().apply {
                    put("playlist_id", record.playlistId)
                    put("position", index)
                    put("item_json", item.toJson().toString())
                }
                insertOrThrow("playlist_import_items", null, row)
            }
        }
    }

    /** Unreadable rows are dropped; playlists are never touched. */
    fun loadImportRecords(): ImportRecords {
        var dropped = false
        val items = hashMapOf<String, MutableList<ImportTrackRecord>>()
        readableDatabase.rawQuery(
            "SELECT playlist_id,item_json FROM playlist_import_items ORDER BY playlist_id,position", null,
        ).use { c ->
            while (c.moveToNext()) {
                val item = runCatching { ImportTrackRecord.fromJson(JSONObject(c.getString(1))) }.getOrNull()
                if (item == null) dropped = true
                else items.getOrPut(c.getString(0)) { mutableListOf() }.add(item)
            }
        }
        val records = linkedMapOf<String, PlaylistImportRecord>()
        readableDatabase.rawQuery("SELECT playlist_id,summary_json FROM playlist_imports", null).use { c ->
            while (c.moveToNext()) {
                val id = c.getString(0)
                val summary = runCatching { PlaylistImportRecord.fromJson(JSONObject(c.getString(1))) }.getOrNull()
                if (summary == null) dropped = true
                else records[id] = summary.copy(items = items[id].orEmpty())
            }
        }
        return ImportRecords(records, dropped)
    }

    private fun loadImportRecord(id: String): PlaylistImportRecord? {
        val summary = readableDatabase.rawQuery(
            "SELECT summary_json FROM playlist_imports WHERE playlist_id = ? LIMIT 1",
            arrayOf(id),
        ).use { c ->
            if (c.moveToFirst()) runCatching { PlaylistImportRecord.fromJson(JSONObject(c.getString(0))) }.getOrNull() else null
        } ?: return null
        val items = mutableListOf<ImportTrackRecord>()
        readableDatabase.rawQuery(
            "SELECT item_json FROM playlist_import_items WHERE playlist_id = ? ORDER BY position",
            arrayOf(id),
        ).use { c ->
            while (c.moveToNext()) {
                runCatching { ImportTrackRecord.fromJson(JSONObject(c.getString(0))) }.getOrNull()?.let(items::add)
            }
        }
        return summary.copy(items = items)
    }

    class ImportRecords(val records: Map<String, PlaylistImportRecord>, val dropped: Boolean)

    companion object {
        internal const val DB_NAME = "cloudy_music_library.db"
        private const val DB_VERSION = 4

        /** Since this version the app leaves a marker that is not copied to another phone. */
        internal const val FIRST_MARKED_VERSION = 3
        private const val STATE_CHUNK = 256 * 1024
        private const val QUERY_KEYS = 500
        private const val RECENT_KEPT = 1000
        private const val SAME_LENGTH_MS = 3_000L

        private val PLAYLIST_ID_COLUMNS = listOf(
            "playlists" to "id", "playlist_tracks" to "playlist_id", "playlist_imports" to "playlist_id",
            "playlist_import_items" to "playlist_id", "sync_pending_ops" to "list_id", "sync_blocked" to "list_id",
        )

        // New columns go to the end of both this list and the table, reads rely on the same order.
        private val ADDED_COLUMNS = listOf(
            "tracks" to listOf(
                "scan_root TEXT NOT NULL DEFAULT ''",
                "start_ms INTEGER NOT NULL DEFAULT 0",
                "end_ms INTEGER NOT NULL DEFAULT 0",
                "unsupported INTEGER NOT NULL DEFAULT 0",
                "origin_source TEXT NOT NULL DEFAULT ''",
                "origin_key TEXT NOT NULL DEFAULT ''",
            ),
            "favorites" to listOf("position INTEGER NOT NULL DEFAULT 0"),
            "playlists" to listOf(
                "description TEXT NOT NULL DEFAULT ''",
                "cover_uri TEXT NOT NULL DEFAULT ''",
                "pinned_at INTEGER NOT NULL DEFAULT 0",
            ),
        )

        private val ALBUM_COLUMNS = listOf(
            "disc_number INTEGER NOT NULL DEFAULT 1",
            "track_number INTEGER NOT NULL DEFAULT 0",
            "album_artist TEXT NOT NULL DEFAULT ''",
            "year INTEGER NOT NULL DEFAULT 0",
            "total_track_count INTEGER NOT NULL DEFAULT 0",
        )

        private val SCHEMA = """
CREATE TABLE IF NOT EXISTS tracks (
    identity_key TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    artist TEXT NOT NULL,
    album TEXT NOT NULL DEFAULT '',
    duration_ms INTEGER NOT NULL DEFAULT 0,
    uri TEXT NOT NULL DEFAULT '',
    cover_uri TEXT NOT NULL DEFAULT '',
    source_id TEXT NOT NULL DEFAULT 'local',
    source_key TEXT NOT NULL DEFAULT '',
    format TEXT NOT NULL DEFAULT '',
    bitrate_kbps INTEGER NOT NULL DEFAULT 0,
    sample_rate_hz INTEGER NOT NULL DEFAULT 0,
    lyrics_text TEXT NOT NULL DEFAULT '',
    raw_source_json TEXT NOT NULL DEFAULT '',
    added_at INTEGER NOT NULL DEFAULT 0,
    scan_root TEXT NOT NULL DEFAULT '',
    start_ms INTEGER NOT NULL DEFAULT 0,
    end_ms INTEGER NOT NULL DEFAULT 0,
    unsupported INTEGER NOT NULL DEFAULT 0,
    origin_source TEXT NOT NULL DEFAULT '',
    origin_key TEXT NOT NULL DEFAULT '',
    ${ALBUM_COLUMNS.joinToString(",\n    ")}
);
CREATE TABLE IF NOT EXISTS hidden_tracks (
    identity_key TEXT PRIMARY KEY,
    record TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS track_links (
    identity_key TEXT PRIMARY KEY,
    local_key TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS favorites (
    identity_key TEXT PRIMARY KEY,
    liked_at INTEGER NOT NULL,
    position INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS playlists (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    cover_uri TEXT NOT NULL DEFAULT '',
    pinned_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS playlist_tracks (
    playlist_id TEXT NOT NULL,
    identity_key TEXT NOT NULL,
    position INTEGER NOT NULL,
    added_at INTEGER NOT NULL,
    PRIMARY KEY (playlist_id, identity_key)
);
CREATE TABLE IF NOT EXISTS playlist_imports (
    playlist_id TEXT PRIMARY KEY,
    summary_json TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS playlist_import_items (
    playlist_id TEXT NOT NULL,
    position INTEGER NOT NULL,
    item_json TEXT NOT NULL,
    PRIMARY KEY (playlist_id, position)
);
CREATE TABLE IF NOT EXISTS recent_plays (
    identity_key TEXT PRIMARY KEY,
    played_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS play_queue (
    position INTEGER PRIMARY KEY,
    identity_key TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sync_pending_ops (
    op_id TEXT PRIMARY KEY,
    kind TEXT NOT NULL,
    list_id TEXT NOT NULL,
    name TEXT NOT NULL DEFAULT '',
    song_source TEXT NOT NULL DEFAULT '',
    song_key TEXT NOT NULL DEFAULT '',
    song_title TEXT NOT NULL DEFAULT '',
    song_artist TEXT NOT NULL DEFAULT '',
    song_album TEXT NOT NULL DEFAULT '',
    song_duration INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS sync_blocked (
    kind TEXT NOT NULL,
    list_id TEXT NOT NULL,
    song_source TEXT NOT NULL,
    song_key TEXT NOT NULL,
    title TEXT NOT NULL,
    reason TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (kind, list_id, song_source, song_key)
);
CREATE TABLE IF NOT EXISTS cloud_keys (
    source TEXT NOT NULL,
    song_key TEXT NOT NULL,
    identity_key TEXT NOT NULL,
    PRIMARY KEY (source, song_key)
);
CREATE TABLE IF NOT EXISTS sync_conflicts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    summary TEXT NOT NULL,
    detail TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS source_packs (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    version TEXT NOT NULL,
    origin TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    subscription TEXT NOT NULL DEFAULT '',
    enabled INTEGER NOT NULL DEFAULT 1,
    installed_at INTEGER NOT NULL,
    document TEXT NOT NULL DEFAULT '',
    children_json TEXT NOT NULL DEFAULT '[]'
);
CREATE TABLE IF NOT EXISTS kv_state (
    k TEXT PRIMARY KEY,
    v TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tracks_source ON tracks(source_id, added_at);
CREATE INDEX IF NOT EXISTS idx_tracks_scan_root ON tracks(scan_root);
CREATE INDEX IF NOT EXISTS idx_favorites_position ON favorites(position);
CREATE INDEX IF NOT EXISTS idx_recent_plays_time ON recent_plays(played_at);
CREATE INDEX IF NOT EXISTS idx_playlist_tracks_identity ON playlist_tracks(identity_key);
CREATE INDEX IF NOT EXISTS idx_playlist_tracks_position ON playlist_tracks(playlist_id, position);
CREATE INDEX IF NOT EXISTS idx_cloud_keys_identity ON cloud_keys(identity_key);
CREATE INDEX IF NOT EXISTS idx_tracks_origin ON tracks(origin_source, origin_key);
CREATE INDEX IF NOT EXISTS idx_track_links_local ON track_links(local_key);
CREATE INDEX IF NOT EXISTS idx_tracks_uri ON tracks(uri);
"""
        private val SUPPLEMENTAL_INDEXES = listOf(
            "CREATE INDEX IF NOT EXISTS idx_tracks_origin ON tracks(origin_source, origin_key)",
            "CREATE INDEX IF NOT EXISTS idx_track_links_local ON track_links(local_key)",
            "CREATE INDEX IF NOT EXISTS idx_tracks_uri ON tracks(uri)",
        )

        private const val LIST_TRACK_COLUMNS =
            "identity_key, title, artist, album, duration_ms, uri, cover_uri, " +
                "source_id, source_key, format, bitrate_kbps, sample_rate_hz, " +
                "'' AS lyrics_text, raw_source_json, added_at, scan_root, start_ms, end_ms, " +
                "unsupported, origin_source, origin_key, " +
                "disc_number, track_number, album_artist, year, total_track_count"

        private const val LIST_TRACK_COLUMNS_T =
            "t.identity_key, t.title, t.artist, t.album, t.duration_ms, t.uri, t.cover_uri, " +
                "t.source_id, t.source_key, t.format, t.bitrate_kbps, t.sample_rate_hz, " +
                "'' AS lyrics_text, t.raw_source_json, t.added_at, t.scan_root, t.start_ms, t.end_ms, " +
                "t.unsupported, t.origin_source, t.origin_key, " +
                "t.disc_number, t.track_number, t.album_artist, t.year, t.total_track_count"
        private const val UPSERT_TRACK = """
            INSERT INTO tracks (identity_key,title,artist,album,duration_ms,uri,cover_uri,source_id,source_key,
                format,bitrate_kbps,sample_rate_hz,lyrics_text,raw_source_json,added_at,
                scan_root,start_ms,end_ms,unsupported,origin_source,origin_key,disc_number,track_number,album_artist,year,total_track_count)
            VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
            ON CONFLICT(identity_key) DO UPDATE SET
                title=excluded.title, artist=excluded.artist, album=excluded.album, duration_ms=excluded.duration_ms,
                source_id=excluded.source_id, source_key=excluded.source_key, format=excluded.format,
                bitrate_kbps=excluded.bitrate_kbps, sample_rate_hz=excluded.sample_rate_hz,
                uri=CASE WHEN trim(excluded.uri)='' THEN tracks.uri ELSE excluded.uri END,
                cover_uri=CASE WHEN trim(excluded.cover_uri)='' THEN tracks.cover_uri ELSE excluded.cover_uri END,
                lyrics_text=CASE WHEN trim(excluded.lyrics_text)='' THEN tracks.lyrics_text ELSE excluded.lyrics_text END,
                raw_source_json=CASE WHEN trim(excluded.raw_source_json)='' THEN tracks.raw_source_json ELSE excluded.raw_source_json END,
                scan_root=CASE WHEN excluded.scan_root='' THEN tracks.scan_root ELSE excluded.scan_root END,
                start_ms=excluded.start_ms, end_ms=excluded.end_ms, unsupported=excluded.unsupported,
                disc_number=excluded.disc_number, track_number=excluded.track_number,
                album_artist=excluded.album_artist, year=excluded.year,
                total_track_count=excluded.total_track_count,
                origin_source=CASE WHEN excluded.origin_key='' THEN tracks.origin_source ELSE excluded.origin_source END,
                origin_key=CASE WHEN excluded.origin_key='' THEN tracks.origin_key ELSE excluded.origin_key END
        """
    }
}
