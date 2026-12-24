package com.markio520.cloudymusic.data.local

import android.content.ContentValues
import android.content.Context
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import androidx.core.database.sqlite.transaction
import com.markio520.cloudymusic.core.CloudChange
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.model.ImportTrackRecord
import com.markio520.cloudymusic.model.InstalledSourcePack
import com.markio520.cloudymusic.model.PlaylistImportRecord
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.SyncConflictNotice
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.restoreRemovedOrder
import java.io.File
import org.json.JSONObject

// Keep import aliases aligned with TrackItem.toCloudSong and orderSong.
// Older snapshots may have an empty source key even when identityKey is valid.
internal fun alternateKey(source: String, key: String, identity: String) =
    source.ifBlank { "local" } to key.ifBlank { identity }

/** `kv_state` key prefix of songs whose track row is gone while favorites or playlists still hold them. */
private const val HIDDEN_TRACK = "hidden_track:"

private fun hiddenRecord(t: TrackItem): String = JSONObject().apply {
    put("sourceId", t.sourceId)
    put("sourceKey", t.sourceKey)
    put("title", t.title)
    put("artist", t.artist)
    put("album", t.album)
    put("durationMs", t.durationMs)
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

private fun parseHiddenRecord(identityKey: String, record: String): TrackItem = JSONObject(record).run {
    TrackItem(
        identityKey = identityKey,
        title = getString("title"),
        artist = getString("artist"),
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
        addedAt = optLong("addedAt", System.currentTimeMillis()),
    )
}

private fun isExistingFile(uri: String): Boolean = uri.startsWith("file:") &&
    runCatching { File(java.net.URI(uri)).isFile }.getOrDefault(false)

/**
 * Offline-first SQLite library database for Cloudy Music Android.
 * Stores local/remote tracks, favorites, playlists, recent history,
 * pending Private Cloud sync ops, installed declarative source packs,
 * and persisted playback state.
 */
class CloudyDatabase(context: Context) : SQLiteOpenHelper(context, DB_NAME, null, DB_VERSION) {

    override fun onConfigure(db: SQLiteDatabase) {
        super.onConfigure(db)
        db.enableWriteAheadLogging()
        runCatching {
            db.rawQuery("PRAGMA busy_timeout = 5000", null).use { it.moveToFirst() }
        }
    }

    override fun onCreate(db: SQLiteDatabase) {
        db.execSQL(
            """
            CREATE TABLE tracks (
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
                added_at INTEGER NOT NULL DEFAULT 0
            )
            """.trimIndent(),
        )
        db.execSQL(
            """
            CREATE TABLE favorites (
                identity_key TEXT PRIMARY KEY,
                liked_at INTEGER NOT NULL
            )
            """.trimIndent(),
        )
        db.execSQL(
            """
            CREATE TABLE playlists (
                id TEXT PRIMARY KEY,
                name TEXT NOT NULL,
                created_at INTEGER NOT NULL,
                updated_at INTEGER NOT NULL
            )
            """.trimIndent(),
        )
        db.execSQL(
            """
            CREATE TABLE playlist_tracks (
                playlist_id TEXT NOT NULL,
                identity_key TEXT NOT NULL,
                position INTEGER NOT NULL,
                added_at INTEGER NOT NULL,
                PRIMARY KEY (playlist_id, identity_key)
            )
            """.trimIndent(),
        )
        db.execSQL(
            """
            CREATE TABLE recent_plays (
                identity_key TEXT PRIMARY KEY,
                played_at INTEGER NOT NULL
            )
            """.trimIndent(),
        )
        db.execSQL(
            """
            CREATE TABLE sync_pending_ops (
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
            )
            """.trimIndent(),
        )
        db.execSQL(
            """
            CREATE TABLE sync_conflicts (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                summary TEXT NOT NULL,
                detail TEXT NOT NULL,
                created_at INTEGER NOT NULL
            )
            """.trimIndent(),
        )
        db.execSQL(
            """
            CREATE TABLE source_packs (
                id TEXT PRIMARY KEY,
                name TEXT NOT NULL,
                version TEXT NOT NULL,
                origin TEXT NOT NULL,
                fingerprint TEXT NOT NULL,
                subscription TEXT NOT NULL DEFAULT '',
                sources_json TEXT NOT NULL,
                enabled INTEGER NOT NULL DEFAULT 1,
                installed_at INTEGER NOT NULL
            )
            """.trimIndent(),
        )
        db.execSQL(
            """
            CREATE TABLE kv_state (
                k TEXT PRIMARY KEY,
                v TEXT NOT NULL
            )
            """.trimIndent(),
        )
        createImportTables(db)
    }

    override fun onUpgrade(db: SQLiteDatabase, oldVersion: Int, newVersion: Int) {
        // Structure only, so opening the library stays quick and cannot trip over an oversized
        // legacy record. Its content is moved by loadImportRecords().
        if (oldVersion < 2) createImportTables(db)
    }

    /** v2: import details, one row per song, and an index for looking up a song's playlists. */
    private fun createImportTables(db: SQLiteDatabase) {
        db.execSQL(
            """
            CREATE TABLE playlist_imports (
                playlist_id TEXT PRIMARY KEY,
                summary_json TEXT NOT NULL
            )
            """.trimIndent(),
        )
        db.execSQL(
            """
            CREATE TABLE playlist_import_items (
                playlist_id TEXT NOT NULL,
                position INTEGER NOT NULL,
                item_json TEXT NOT NULL,
                PRIMARY KEY (playlist_id, position)
            )
            """.trimIndent(),
        )
        db.execSQL("CREATE INDEX idx_playlist_tracks_identity ON playlist_tracks(identity_key)")
    }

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
        val byUri = tracks.associateBy { it.uri }
        writableDatabase.transaction {
            restoreHiddenDownloads(byUri.keys, rescan)
            // Upgrade only a verified URI match. The previous 32-bit hash may
            // collide with another document selected in this very batch.
            val migrated = mutableMapOf<String, String>()
            rawQuery(
                "SELECT identity_key,uri FROM tracks WHERE identity_key GLOB 'local:saf:*' AND length(identity_key)<=18",
                null,
            ).use { c ->
                while (c.moveToNext()) {
                    val track = byUri[c.getString(1)] ?: continue
                    migrated[c.getString(0)] = track.identityKey
                }
            }
            for ((old, new) in migrated) {
                if (old == new) continue
                val targetExists = rawQuery("SELECT 1 FROM tracks WHERE identity_key = ? LIMIT 1", arrayOf(new))
                    .use { it.moveToFirst() }
                if (targetExists) {
                    // Target primary key already exists: merge auxiliary references without
                    // triggering SQLiteConstraintException and rolling back the batch.
                    for (table in listOf("favorites", "playlist_tracks", "recent_plays")) {
                        execSQL("UPDATE OR IGNORE $table SET identity_key=? WHERE identity_key=?", arrayOf(new, old))
                        delete(table, "identity_key = ?", arrayOf(old))
                    }
                    delete("tracks", "identity_key = ?", arrayOf(old))
                } else {
                    for (table in listOf("tracks", "favorites", "playlist_tracks", "recent_plays")) {
                        execSQL("UPDATE OR IGNORE $table SET identity_key=? WHERE identity_key=?", arrayOf(new, old))
                        delete(table, "identity_key = ?", arrayOf(old))
                    }
                }
                execSQL(
                    "UPDATE sync_pending_ops SET song_key=? WHERE song_source='local' AND song_key=?",
                    arrayOf(tracks.first { it.identityKey == new }.sourceKey, old.removePrefix("local:")),
                )
            }
            if (migrated.isNotEmpty()) {
                val queue = getState("last_queue")
                if (queue.isNotEmpty()) putState("last_queue", queue.lines().joinToString("\n") { migrated[it] ?: it })
            }
            // A scan of the download folder finds files that are already in the library as downloads.
            val downloaded = if (rescan) downloadedUris() else emptySet()
            mergeTracks(tracks.filterNot { it.uri in downloaded })
        }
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
                    stale.add(existing.identityKey)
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
            hideTracks(stale)
        }
    }

    /**
     * Drops track rows but keeps what the cloud calls each linked song, so that changes from other
     * devices and playlist orders still reach it. Downloads keep everything: a scan sees their file
     * under another identity and could not bring them back.
     */
    private fun SQLiteDatabase.hideTracks(keys: Collection<String>): Int {
        var removed = 0
        for (key in keys) {
            val track = queryTracksOn(
                this,
                "SELECT * FROM tracks WHERE identity_key = ? AND (identity_key GLOB 'local:dl:*'" +
                    " OR identity_key IN (SELECT identity_key FROM favorites)" +
                    " OR identity_key IN (SELECT identity_key FROM playlist_tracks))",
                arrayOf(key),
            ).firstOrNull()
            if (track != null && (track.uri.isNotBlank() || getState(HIDDEN_TRACK + key).isEmpty())) {
                putState(HIDDEN_TRACK + key, hiddenRecord(track))
            }
            removed += delete("tracks", "identity_key = ?", arrayOf(key))
        }
        return removed
    }

    private fun SQLiteDatabase.restoreHiddenDownloads(uris: Set<String>, rescan: Boolean) {
        val gone = hiddenRecords("local:dl:").filter { it.uri in uris || (rescan && isExistingFile(it.uri)) }
        if (gone.isNotEmpty()) mergeTracks(gone)
    }

    private fun hiddenRecords(prefix: String): List<TrackItem> {
        val keys = mutableListOf<String>()
        readableDatabase.rawQuery("SELECT k FROM kv_state WHERE k GLOB ?", arrayOf("$HIDDEN_TRACK$prefix*"))
            .use { while (it.moveToNext()) keys += it.getString(0) }
        return keys.mapNotNull { k -> runCatching { parseHiddenRecord(k.removePrefix(HIDDEN_TRACK), getState(k)) }.getOrNull() }
    }

    /** Songs in the favorites or playlists that have no track row at the moment. */
    private fun hiddenTracks(): Map<String, TrackItem> {
        val missing = mutableListOf<String>()
        readableDatabase.rawQuery(
            "SELECT identity_key FROM (SELECT identity_key FROM favorites UNION SELECT identity_key FROM playlist_tracks)" +
                " WHERE identity_key NOT IN (SELECT identity_key FROM tracks)",
            null,
        ).use { while (it.moveToNext()) missing += it.getString(0) }
        if (missing.isEmpty()) return emptyMap()
        val records = hiddenRecords("").associateBy { it.identityKey }
        return missing.mapNotNull { key ->
            // Hidden by an earlier version: scanned files carry their key inside the identity.
            records[key] ?: key.takeIf { it.startsWith("local:ms:") || it.startsWith("local:saf:") }
                ?.let { TrackItem(identityKey = it, title = it, artist = "", sourceKey = it.removePrefix("local:")) }
        }.associateBy { it.identityKey }
    }

    private fun SQLiteDatabase.mergeTracks(tracks: List<TrackItem>) {
        if (tracks.isEmpty()) return
        for (t in tracks) {
            if (supportsUpsert) {
                execSQL(
                    UPSERT_TRACK,
                    arrayOf(t.identityKey, t.title, t.artist, t.album, t.durationMs, t.uri, t.coverUri,
                        t.sourceId, t.sourceKey, t.format, t.bitrateKbps, t.sampleRateHz, t.lyricsText,
                        t.rawSourceJson, t.addedAt),
                )
            } else {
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
                }
                if (update("tracks", cv, "identity_key = ?", arrayOf(t.identityKey)) == 0) {
                    cv.put("added_at", t.addedAt)
                    insertOrThrow("tracks", null, cv)
                }
            }
        }
        execSQL(
            "DELETE FROM kv_state WHERE k GLOB '$HIDDEN_TRACK*'" +
                " AND substr(k, ${HIDDEN_TRACK.length + 1}) IN (SELECT identity_key FROM tracks WHERE uri != '')",
        )
    }

    fun getAllLocalTracks(): List<TrackItem> = queryTracks(
        "SELECT * FROM tracks WHERE source_id = 'local' AND uri != '' ORDER BY added_at DESC, title COLLATE NOCASE ASC",
        emptyArray(),
    )

    fun getAllTracks(): List<TrackItem> = queryTracks(
        "SELECT * FROM tracks ORDER BY added_at DESC, title COLLATE NOCASE ASC",
        emptyArray(),
    )

    fun getTrack(identityKey: String): TrackItem? = queryTracks(
        "SELECT * FROM tracks WHERE identity_key = ? LIMIT 1",
        arrayOf(identityKey),
    ).firstOrNull()

    // Resolve the application's alternate local/import identities once per
    // sync instead of scanning tracks for every incoming add or remove.
    fun alternateTrackKeys(): Map<Pair<String, String>, String> = buildMap {
        readableDatabase.rawQuery(
            "SELECT source_id,source_key,identity_key FROM tracks WHERE identity_key GLOB 'local:*' OR identity_key GLOB 'import:*'",
            null,
        ).use { c ->
            while (c.moveToNext()) {
                val identity = c.getString(2)
                put(alternateKey(c.getString(0), c.getString(1), identity), identity)
            }
        }
        for (track in hiddenTracks().values) {
            val key = alternateKey(track.sourceId, track.sourceKey, track.identityKey)
            if (key !in this) put(key, track.identityKey)
        }
    }

    /** The song as remembered when its track row went away. It has no file until it is found again. */
    fun hiddenTrack(identityKey: String): TrackItem? = getState(HIDDEN_TRACK + identityKey).takeIf { it.isNotEmpty() }
        ?.let { runCatching { parseHiddenRecord(identityKey, it).copy(uri = "") }.getOrNull() }

    fun updateTrackLyrics(identityKey: String, lyricsText: String) {
        val cv = ContentValues().apply { put("lyrics_text", lyricsText) }
        writableDatabase.update("tracks", cv, "identity_key = ?", arrayOf(identityKey))
    }

    private fun queryTracks(sql: String, args: Array<String>): List<TrackItem> =
        queryTracksOn(readableDatabase, sql, args)

    private fun queryTracksOn(db: SQLiteDatabase, sql: String, args: Array<String>): List<TrackItem> {
        val out = mutableListOf<TrackItem>()
        db.rawQuery(sql, args).use { c ->
            while (c.moveToNext()) {
                out.add(
                    TrackItem(
                        identityKey = c.getString(0),
                        title = c.getString(1),
                        artist = c.getString(2),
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
                    ),
                )
            }
        }
        return out
    }

    // --- Favorites ---

    fun favoriteTimes(): Map<String, Long> = buildMap {
        readableDatabase.rawQuery(
            "SELECT f.identity_key, f.liked_at FROM favorites f JOIN tracks t USING(identity_key) ORDER BY liked_at DESC", null,
        ).use { c -> while (c.moveToNext()) put(c.getString(0), c.getLong(1)) }
    }

    fun getFavoriteKeys(): Set<String> {
        val out = linkedSetOf<String>()
        readableDatabase.rawQuery("SELECT f.identity_key FROM favorites f JOIN tracks t USING(identity_key) ORDER BY liked_at DESC", null).use { c ->
            while (c.moveToNext()) out.add(c.getString(0))
        }
        return out
    }

    fun getFavoriteTracks(): List<TrackItem> = queryTracks(
        """
        SELECT t.* FROM tracks t
        INNER JOIN favorites f ON t.identity_key = f.identity_key
        ORDER BY f.liked_at DESC
        """.trimIndent(),
        emptyArray(),
    )

    fun setFavorite(identityKey: String, liked: Boolean) {
        val db = writableDatabase
        if (liked) {
            val cv = ContentValues().apply {
                put("identity_key", identityKey)
                put("liked_at", System.currentTimeMillis())
            }
            db.insertWithOnConflict("favorites", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
        } else {
            db.delete("favorites", "identity_key = ?", arrayOf(identityKey))
        }
    }

    // --- Recent Plays ---

    fun recordRecentPlay(identityKey: String) {
        val cv = ContentValues().apply {
            put("identity_key", identityKey)
            put("played_at", System.currentTimeMillis())
        }
        writableDatabase.insertWithOnConflict("recent_plays", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
    }

    fun getRecentTracks(limit: Int = 60): List<TrackItem> = queryTracks(
        """
        SELECT t.* FROM tracks t
        INNER JOIN recent_plays r ON t.identity_key = r.identity_key
        ORDER BY r.played_at DESC
        LIMIT ?
        """.trimIndent(),
        arrayOf(limit.toString()),
    )

    /** Read after every song, so without lyrics. The player loads those by key. */
    fun getRecentTracksWithTimestamps(limit: Int = 500): List<Pair<TrackItem, Long>> {
        val out = mutableListOf<Pair<TrackItem, Long>>()
        val sql = """
            SELECT t.identity_key, t.title, t.artist, t.album, t.duration_ms, t.uri, t.cover_uri,
                   t.source_id, t.source_key, t.format, t.bitrate_kbps, t.sample_rate_hz,
                   '' AS lyrics_text, t.raw_source_json, t.added_at, r.played_at
            FROM tracks t
            INNER JOIN recent_plays r ON t.identity_key = r.identity_key
            ORDER BY r.played_at DESC
            LIMIT ?
        """.trimIndent()
        readableDatabase.rawQuery(sql, arrayOf(limit.toString())).use { c ->
            while (c.moveToNext()) {
                val track = TrackItem(
                    identityKey = c.getString(0),
                    title = c.getString(1),
                    artist = c.getString(2),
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
                )
                out.add(track to c.getLong(15))
            }
        }
        return out
    }

    fun deleteRecentPlay(identityKey: String) {
        writableDatabase.delete("recent_plays", "identity_key = ?", arrayOf(identityKey))
    }

    fun clearRecentPlays() {
        writableDatabase.delete("recent_plays", null, null)
    }

    fun restoreRecentPlays(items: List<Pair<TrackItem, Long>>) {
        if (items.isEmpty()) return
        writableDatabase.transaction {
            for ((track, playedAt) in items) {
                val cv = ContentValues().apply {
                    put("identity_key", track.identityKey)
                    put("played_at", playedAt)
                }
                insertWithOnConflict("recent_plays", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
            }
        }
    }

    // Same rule as a file that disappears during a scan: only the track row goes. Favorites, playlist
    // positions and recent plays stay and show again once the recording is back. The user's lists are
    // unchanged, so there is nothing to sync.
    fun removeTracks(identityKeys: Collection<String>): Int {
        if (identityKeys.isEmpty()) return 0
        var removed = 0
        writableDatabase.transaction { removed = hideTracks(identityKeys) }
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
                    ORDER BY pt.position ASC LIMIT 1) AS cover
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
                        coverUri = c.getString(5) ?: "",
                    ),
                )
            }
        }
        return out
    }

    fun upsertPlaylist(id: String, name: String) {
        val now = System.currentTimeMillis()
        val cv = ContentValues().apply {
            put("id", id)
            put("name", name)
            put("created_at", now)
            put("updated_at", now)
        }
        check(writableDatabase.insertWithOnConflict("playlists", null, cv, SQLiteDatabase.CONFLICT_REPLACE) != -1L)
    }

    fun renamePlaylist(id: String, newName: String) {
        val cv = ContentValues().apply {
            put("name", newName)
            put("updated_at", System.currentTimeMillis())
        }
        writableDatabase.update("playlists", cv, "id = ?", arrayOf(id))
    }

    /** Call inside a transaction. The songs, their order and the import details go along. */
    fun changePlaylistId(id: String, next: String) {
        val record = loadImportRecords().records[id]
        for ((table, column) in listOf("playlists" to "id", "playlist_tracks" to "playlist_id")) {
            writableDatabase.update(table, ContentValues().apply { put(column, next) }, "$column = ?", arrayOf(id))
        }
        deletePlaylist(id)
        // Row ids start with the playlist id.
        val items = record?.items?.map { if (it.id.startsWith("$id:")) it.copy(id = next + it.id.removePrefix(id)) else it }
        if (record != null) saveImportRecord(record.copy(playlistId = next, items = items.orEmpty()))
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
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
    }

    /** Every liked song, including songs that are not in the library at the moment. */
    fun getFavoriteLinks(): Set<String> = readableDatabase.rawQuery("SELECT identity_key FROM favorites", null)
        .use { rows -> buildSet { while (rows.moveToNext()) add(rows.getString(0)) } }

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

    fun removeTrackFromPlaylist(playlistId: String, identityKey: String) {
        writableDatabase.delete(
            "playlist_tracks",
            "playlist_id = ? AND identity_key = ?",
            arrayOf(playlistId, identityKey),
        )
    }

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
        SELECT t.* FROM tracks t
        INNER JOIN playlist_tracks pt ON t.identity_key = pt.identity_key
        WHERE pt.playlist_id = ?
        ORDER BY pt.position ASC, pt.added_at ASC
        """.trimIndent(),
        arrayOf(playlistId),
    )

    private fun playlistOrder(playlistId: String): List<String> = readableDatabase.rawQuery(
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

    fun enqueueSyncOp(op: CloudChange) {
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

    fun dismissConflictNotice(id: Long) {
        writableDatabase.delete("sync_conflicts", "id = ?", arrayOf(id.toString()))
    }

    // --- Declarative Source Packs ---

    fun upsertSourcePack(pack: InstalledSourcePack) {
        val cv = ContentValues().apply {
            put("id", pack.id)
            put("name", pack.name)
            put("version", pack.version)
            put("origin", pack.origin)
            put("fingerprint", pack.fingerprint)
            put("subscription", pack.subscription)
            put("sources_json", pack.sourcesJson)
            put("enabled", if (pack.enabled) 1 else 0)
            put("installed_at", pack.installedAt)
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
                        sourcesJson = c.getString(6),
                        enabled = c.getInt(7) != 0,
                        installedAt = c.getLong(8),
                    ),
                )
            }
        }
        return out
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
        val db = readableDatabase
        val length = db.rawQuery(
            "SELECT length(v) AS n, CASE WHEN length(v) <= $STATE_CHUNK THEN v END AS v FROM kv_state WHERE k = ? LIMIT 1",
            arrayOf(key),
        ).use { c ->
            if (!c.moveToFirst()) return default
            c.getString(1)?.let { return it }
            c.getInt(0)
        }
        return buildString(length) {
            for (start in 1..length step STATE_CHUNK) {
                db.rawQuery("SELECT substr(v, $start, $STATE_CHUNK) AS part FROM kv_state WHERE k = ?", arrayOf(key))
                    .use { if (it.moveToFirst()) append(it.getString(0)) }
            }
        }
    }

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
    fun savePlaybackSnapshot(queueKeys: List<String>?, index: Int, positionMs: Long, mode: PlayMode) = writableDatabase.transaction {
        if (queueKeys != null) putState("last_queue", queueKeys.joinToString("\n"))
        putState("last_index", index.toString())
        putState("last_pos_ms", positionMs.toString())
        putState("last_play_mode", mode.name)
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

    /** Moves a v1 record into the tables first. Unreadable data is dropped; playlists are never touched. */
    fun loadImportRecords(): ImportRecords {
        var dropped = !migrateLegacyImports()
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

    private fun migrateLegacyImports(): Boolean {
        val key = PlaylistImportRecord.KV_KEY
        val records = try {
            val raw = getState(key)
            if (raw.isEmpty()) return true
            PlaylistImportRecord.mapFromJson(raw).also { if (it.isEmpty() && raw.trim() != "[]") error("unreadable") }
        } catch (_: OutOfMemoryError) {
            null
        } catch (_: IllegalStateException) {
            null
        }
        writableDatabase.transaction {
            // Records of playlists deleted under v1 were never cleaned up. Leave them behind.
            records?.values?.filter { playlistExists(it.playlistId) }?.forEach(::saveImportRecord)
            delete("kv_state", "k = ?", arrayOf(key))
        }
        return records != null
    }

    class ImportRecords(val records: Map<String, PlaylistImportRecord>, val dropped: Boolean)

    companion object {
        private const val DB_NAME = "cloudy_music_library.db"
        private const val DB_VERSION = 2
        private const val STATE_CHUNK = 256 * 1024
        private const val UPSERT_TRACK = """
            INSERT INTO tracks (identity_key,title,artist,album,duration_ms,uri,cover_uri,source_id,source_key,
                format,bitrate_kbps,sample_rate_hz,lyrics_text,raw_source_json,added_at)
            VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
            ON CONFLICT(identity_key) DO UPDATE SET
                title=excluded.title, artist=excluded.artist, album=excluded.album, duration_ms=excluded.duration_ms,
                source_id=excluded.source_id, source_key=excluded.source_key, format=excluded.format,
                bitrate_kbps=excluded.bitrate_kbps, sample_rate_hz=excluded.sample_rate_hz,
                uri=CASE WHEN trim(excluded.uri)='' THEN tracks.uri ELSE excluded.uri END,
                cover_uri=CASE WHEN trim(excluded.cover_uri)='' THEN tracks.cover_uri ELSE excluded.cover_uri END,
                lyrics_text=CASE WHEN trim(excluded.lyrics_text)='' THEN tracks.lyrics_text ELSE excluded.lyrics_text END,
                raw_source_json=CASE WHEN trim(excluded.raw_source_json)='' THEN tracks.raw_source_json ELSE excluded.raw_source_json END
        """
    }
}
