package com.markio520.cloudymusic.data.local

import android.content.ContentValues
import android.content.Context
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import com.markio520.cloudymusic.core.CloudChange
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.model.InstalledSourcePack
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.SyncConflictNotice
import com.markio520.cloudymusic.model.TrackItem

/**
 * Offline-first SQLite library database for Cloudy Music Android.
 * Stores local/remote tracks, favorites, playlists, recent history,
 * pending Private Cloud sync ops, installed declarative source packs,
 * and persisted playback state.
 */
class CloudyDatabase(context: Context) : SQLiteOpenHelper(context, DB_NAME, null, DB_VERSION) {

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
    }

    override fun onUpgrade(db: SQLiteDatabase, oldVersion: Int, newVersion: Int) {
        // Reserved for future schema migrations.
    }

    // --- Tracks ---

    fun upsertTracks(tracks: List<TrackItem>) {
        if (tracks.isEmpty()) return
        val db = writableDatabase
        db.beginTransaction()
        try {
            for (t in tracks) {
                val cv = ContentValues().apply {
                    put("identity_key", t.identityKey)
                    put("title", t.title)
                    put("artist", t.artist)
                    put("album", t.album)
                    put("duration_ms", t.durationMs)
                    put("uri", t.uri)
                    put("cover_uri", t.coverUri)
                    put("source_id", t.sourceId)
                    put("source_key", t.sourceKey)
                    put("format", t.format)
                    put("bitrate_kbps", t.bitrateKbps)
                    put("sample_rate_hz", t.sampleRateHz)
                    put("lyrics_text", t.lyricsText)
                    put("raw_source_json", t.rawSourceJson)
                    put("added_at", t.addedAt)
                }
                db.insertWithOnConflict("tracks", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
            }
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
    }

    fun getAllLocalTracks(): List<TrackItem> = queryTracks(
        "SELECT * FROM tracks WHERE source_id = 'local' ORDER BY added_at DESC, title COLLATE NOCASE ASC",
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

    fun updateTrackLyrics(identityKey: String, lyricsText: String) {
        val cv = ContentValues().apply { put("lyrics_text", lyricsText) }
        writableDatabase.update("tracks", cv, "identity_key = ?", arrayOf(identityKey))
    }

    private fun queryTracks(sql: String, args: Array<String>): List<TrackItem> {
        val out = mutableListOf<TrackItem>()
        readableDatabase.rawQuery(sql, args).use { c ->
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

    fun getFavoriteKeys(): Set<String> {
        val out = linkedSetOf<String>()
        readableDatabase.rawQuery("SELECT identity_key FROM favorites ORDER BY liked_at DESC", null).use { c ->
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

    // --- Playlists ---

    fun getPlaylists(): List<PlaylistItem> {
        val out = mutableListOf<PlaylistItem>()
        val sql = """
            SELECT p.id, p.name, p.created_at, p.updated_at,
                   (SELECT COUNT(*) FROM playlist_tracks pt WHERE pt.playlist_id = p.id) AS cnt,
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
        writableDatabase.insertWithOnConflict("playlists", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
    }

    fun renamePlaylist(id: String, newName: String) {
        val cv = ContentValues().apply {
            put("name", newName)
            put("updated_at", System.currentTimeMillis())
        }
        writableDatabase.update("playlists", cv, "id = ?", arrayOf(id))
    }

    fun deletePlaylist(id: String) {
        val db = writableDatabase
        db.beginTransaction()
        try {
            db.delete("playlist_tracks", "playlist_id = ?", arrayOf(id))
            db.delete("playlists", "id = ?", arrayOf(id))
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
    }

    fun addTrackToPlaylist(playlistId: String, identityKey: String) {
        val db = writableDatabase
        val pos = readableDatabase.rawQuery(
            "SELECT COALESCE(MAX(position), -1) + 1 FROM playlist_tracks WHERE playlist_id = ?",
            arrayOf(playlistId),
        ).use { if (it.moveToFirst()) it.getInt(0) else 0 }
        val cv = ContentValues().apply {
            put("playlist_id", playlistId)
            put("identity_key", identityKey)
            put("position", pos)
            put("added_at", System.currentTimeMillis())
        }
        db.insertWithOnConflict("playlist_tracks", null, cv, SQLiteDatabase.CONFLICT_IGNORE)
        val upd = ContentValues().apply { put("updated_at", System.currentTimeMillis()) }
        db.update("playlists", upd, "id = ?", arrayOf(playlistId))
    }

    fun removeTrackFromPlaylist(playlistId: String, identityKey: String) {
        writableDatabase.delete(
            "playlist_tracks",
            "playlist_id = ? AND identity_key = ?",
            arrayOf(playlistId, identityKey),
        )
    }

    fun reorderPlaylistTracks(playlistId: String, orderedKeys: List<String>) {
        if (orderedKeys.isEmpty()) return
        val db = writableDatabase
        db.beginTransaction()
        try {
            orderedKeys.forEachIndexed { idx, key ->
                val cv = ContentValues().apply { put("position", idx) }
                db.update(
                    "playlist_tracks",
                    cv,
                    "playlist_id = ? AND identity_key = ?",
                    arrayOf(playlistId, key),
                )
            }
            val upd = ContentValues().apply { put("updated_at", System.currentTimeMillis()) }
            db.update("playlists", upd, "id = ?", arrayOf(playlistId))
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
        writableDatabase.insertWithOnConflict("sync_pending_ops", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
    }

    fun getPendingSyncOps(): List<CloudChange> {
        val out = mutableListOf<CloudChange>()
        readableDatabase.rawQuery("SELECT * FROM sync_pending_ops ORDER BY created_at ASC", null).use { c ->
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

    fun getState(key: String, default: String = ""): String {
        readableDatabase.rawQuery("SELECT v FROM kv_state WHERE k = ? LIMIT 1", arrayOf(key)).use { c ->
            return if (c.moveToFirst()) c.getString(0) else default
        }
    }

    fun putState(key: String, value: String) {
        val cv = ContentValues().apply {
            put("k", key)
            put("v", value)
        }
        writableDatabase.insertWithOnConflict("kv_state", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
    }

    fun getSyncCursor(): Long = getState("sync_cursor", "0").toLongOrNull() ?: 0L
    fun setSyncCursor(cursor: Long) = putState("sync_cursor", cursor.toString())

    fun savePlaybackSnapshot(queueKeys: List<String>, index: Int, positionMs: Long, mode: PlayMode) {
        putState("last_queue", queueKeys.joinToString("\n"))
        putState("last_index", index.toString())
        putState("last_pos_ms", positionMs.toString())
        putState("last_play_mode", mode.name)
    }

    companion object {
        private const val DB_NAME = "cloudy_music_library.db"
        private const val DB_VERSION = 1
    }
}
