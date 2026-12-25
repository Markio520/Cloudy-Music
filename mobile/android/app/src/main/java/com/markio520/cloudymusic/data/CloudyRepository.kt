package com.markio520.cloudymusic.data

import android.content.Context
import com.markio520.cloudymusic.data.cloud.*
import com.markio520.cloudymusic.data.local.asKeyValueStore
import kotlinx.coroutines.CancellationException
import com.markio520.cloudymusic.model.normalizeTrackKeyPart
import com.markio520.cloudymusic.model.planImport
import com.markio520.cloudymusic.model.removedItems
import com.markio520.cloudymusic.model.songKey
import com.markio520.cloudymusic.model.withoutRemoved
import com.markio520.cloudymusic.model.ImportPlan
import android.net.Uri
import android.os.Build
import androidx.core.database.sqlite.transaction
import com.markio520.cloudymusic.core.ApprovalPollOutcome
import com.markio520.cloudymusic.core.ApprovalRequestInfo
import com.markio520.cloudymusic.core.CloudChange
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.core.CloudyCore
import com.markio520.cloudymusic.core.CoreResult
import com.markio520.cloudymusic.core.ExchangeOutcome
import com.markio520.cloudymusic.core.OrderExchange
import com.markio520.cloudymusic.core.OrderSong
import com.markio520.cloudymusic.core.OrderUpdate
import com.markio520.cloudymusic.core.PairOutcome
import com.markio520.cloudymusic.core.PlaylistImportPreview
import com.markio520.cloudymusic.core.RemoteTrack
import com.markio520.cloudymusic.core.ResolvedStream
import com.markio520.cloudymusic.core.SourcePackPreview
import com.markio520.cloudymusic.core.SourcePackSpec
import com.markio520.cloudymusic.data.local.CloudyDatabase
import com.markio520.cloudymusic.data.local.LocalAudioScanner
import com.markio520.cloudymusic.data.local.LibraryManager
import com.markio520.cloudymusic.data.local.ManagedScanResult
import com.markio520.cloudymusic.data.local.ScanFilterResult
import com.markio520.cloudymusic.data.local.ScanIndex
import com.markio520.cloudymusic.data.local.ScanResultStats
import com.markio520.cloudymusic.data.local.changedScanRows
import com.markio520.cloudymusic.data.security.SecureCredentialStore
import com.markio520.cloudymusic.data.security.CredentialFailure
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.model.InstalledSourcePack
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.SyncConflictNotice
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import java.util.concurrent.atomic.AtomicReference
import java.util.UUID
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

private const val CREDENTIAL_READ_ERROR = "本机登录信息无法读取，请重新连接私人云"
private const val CREDENTIAL_UNAVAILABLE = "本机凭据暂时不可用，请解锁设备后重试"
private const val MAX_SYNC_PAGES = 1000
internal const val STORAGE_FULL = "storage_full"
internal const val STORAGE_FULL_MESSAGE = "私人云空间已满，其他设备的更新已收取，本机改动暂未上传"

internal fun pageStalled(cursor: Long, after: Long, records: Int): Boolean =
    after < cursor || (records > 0 && after == cursor)

/** Every phone numbers its own files, so the same local key can be another song on another phone. */
internal fun sameRecording(a: CloudSong, b: CloudSong): Boolean =
    a.source != "local" || a.title.isBlank() || b.title.isBlank() ||
        normalizeTrackKeyPart(a.title) == normalizeTrackKeyPart(b.title) ||
        // The title may have been edited since the song was uploaded.
        (a.duration > 0L && a.duration == b.duration)

internal fun TrackItem.orderSong(): OrderSong =
    CloudSyncCoordinator.sanitizeSongForCloud(this).let { OrderSong(it.source, it.key) }

internal fun mergePlaylistOrder(tracks: List<TrackItem>, remote: List<OrderSong>): List<String> {
    val local = tracks.groupBy { it.orderSong() }
    val ordered = linkedSetOf<String>()
    for (song in remote) local[song]?.forEach { ordered.add(it.identityKey) }
    for (track in tracks) ordered.add(track.identityKey)
    return ordered.toList()
}

data class PlaybackSnapshot(
    val queue: List<TrackItem>,
    val index: Int,
    val positionMs: Long,
    val playMode: PlayMode,
)

data class SyncSummary(
    val pushed: Int,
    val pulled: Int,
    val conflicts: Int,
    val cursor: Long,
)

/**
 * Central offline-first repository coordinating:
 * - Local SQLite library (tracks, favorites, playlists, recent plays)
 * - Scoped Storage & SAF audio import
 * - Android Keystore-protected Private Cloud credentials & bidirectional sync
 * - Family account & device authorization workflows
 * - Signed declarative source packs (explicitly excluding Windows LX script engine)
 */
class CloudyRepository(private val context: Context) {

    val db = CloudyDatabase(context)
    private val creds = SecureCredentialStore(context)
    private val credentialError = AtomicReference<String?>(null)
    private val syncLock = Mutex()
    val cloud = CloudSyncSession(this, context.filesDir)
    private val libraryLock = Mutex()
    private val reorderLock = Mutex()

    fun defaultDeviceName(): String {
        val model = Build.MODEL?.trim().orEmpty()
        return if (model.isNotBlank()) "Android · $model".take(40) else "Cloudy Android"
    }

    // --- Preferences ---

    fun getThemePreference(): ThemePreference =
        runCatching { ThemePreference.valueOf(db.getState("theme_pref", ThemePreference.SYSTEM.name)) }
            .getOrDefault(ThemePreference.SYSTEM)

    fun setThemePreference(pref: ThemePreference) = db.putState("theme_pref", pref.name)

    fun getAccentPreset(): AccentPreset =
        AccentPreset.fromStorage(db.getState("accent_preset", AccentPreset.CLASSIC_RED.name))

    fun setAccentPreset(preset: AccentPreset) = db.putState("accent_preset", preset.name)

    fun getSurfaceMaterial(): SurfaceMaterial =
        SurfaceMaterial.fromStorage(db.getState("surface_material", SurfaceMaterial.LIQUID.name))

    fun setSurfaceMaterial(material: SurfaceMaterial) = db.putState("surface_material", material.name)

    fun getPlayerStageStyle(): PlayerStageStyle =
        PlayerStageStyle.fromStorage(db.getState("stage_style", PlayerStageStyle.SCENE.name))

    fun setPlayerStageStyle(style: PlayerStageStyle) = db.putState("stage_style", style.name)

    fun getAudioQualityPreference(): AudioQualityPreference =
        AudioQualityPreference.fromStorage(db.getState("audio_quality", AudioQualityPreference.LOSSLESS_FIRST.name))

    fun setAudioQualityPreference(pref: AudioQualityPreference) = db.putState("audio_quality", pref.name)

    fun getSwipeToSkip(): Boolean = db.getState("swipe_to_skip", "true") != "false"

    fun setSwipeToSkip(enabled: Boolean) = db.putState("swipe_to_skip", enabled.toString())

    /** 设置「单击歌曲时」: true = 插播 (play now, keep queue); false = 替换列表 (default). */
    fun getTapSongInserts(): Boolean = db.getState("tap_song_inserts", "false") == "true"

    fun setTapSongInserts(enabled: Boolean) = db.putState("tap_song_inserts", enabled.toString())

    fun getSearchHistory(): List<String> =
        db.getState("search_history", "")
            .lines()
            .map { it.trim() }
            .filter { it.isNotBlank() }
            .take(12)

    fun addSearchHistory(query: String): List<String> {
        val clean = query.trim()
        if (clean.isEmpty()) return getSearchHistory()
        val updated = (listOf(clean) + getSearchHistory().filterNot { it.equals(clean, ignoreCase = true) }).take(12)
        db.putState("search_history", updated.joinToString("\n"))
        return updated
    }

    fun removeSearchHistory(term: String): List<String> {
        val remaining = getSearchHistory().filterNot { it == term }
        db.putState("search_history", remaining.joinToString("\n"))
        return remaining
    }

    fun clearSearchHistory() = db.putState("search_history", "")

    // --- Local Library ---

    suspend fun scanLocalMusic(
        minDurationMs: Long? = null,
        excludedFolders: Set<String>? = null,
    ): List<TrackItem> = withContext(Dispatchers.IO) {
        val scanCfg = com.markio520.cloudymusic.data.local.LibraryManager.loadScanConfig(db)
        val effectiveMinMs = minDurationMs ?: (scanCfg.minDurationSec.coerceAtLeast(0) * 1000L)
        val effectiveExcluded = excludedFolders ?: scanCfg.excludedFolders
        // Files unchanged since the last scan keep their probed format. 「完整重扫」 still reads everything.
        val started = System.currentTimeMillis()
        val since = db.getState("scan_mediastore").toLongOrNull() ?: 0L
        val scanned = LocalAudioScanner.scanMediaStore(
            context = context,
            minDurationMs = effectiveMinMs,
            excludedFolders = effectiveExcluded,
            index = ScanIndex(db.getAllLocalTracks().associateBy { it.uri }, since),
        )
        db.replaceMediaStoreTracks(scanned.accepted, incremental = true)
        db.putState("scan_mediastore", started.toString())
        db.getAllLocalTracks()
    }

    suspend fun importSafAudio(uris: List<Uri>): List<TrackItem> = withContext(Dispatchers.IO) {
        val imported = mutableListOf<TrackItem>()
        for (uri in uris) {
            runCatching {
                context.contentResolver.takePersistableUriPermission(
                    uri,
                    android.content.Intent.FLAG_GRANT_READ_URI_PERMISSION,
                )
            }
            LocalAudioScanner.importSafUri(context, uri)?.let { imported.add(it) }
        }
        db.importSafTracks(imported)
        imported
    }

    suspend fun importSafFolder(treeUri: Uri): List<TrackItem> = withContext(Dispatchers.IO) {
        runCatching {
            context.contentResolver.takePersistableUriPermission(
                treeUri,
                android.content.Intent.FLAG_GRANT_READ_URI_PERMISSION,
            )
        }
        val result = try {
            LocalAudioScanner.importSafFolder(context, treeUri, LibraryManager.loadScanConfig(db))
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            return@withContext emptyList()
        }
        db.importSafTracks(result.accepted)
        result.accepted
    }

    suspend fun rescanManagedFolders(incremental: Boolean): ManagedScanResult = withContext(Dispatchers.IO) {
        val started = System.currentTimeMillis()
        val config = LibraryManager.loadScanConfig(db)
        val folders = LibraryManager.refreshFolderPermissions(context, config.folders)
        val previous = if (incremental) db.getAllLocalTracks().associateBy { it.uri } else emptyMap()
        val scans = linkedMapOf<String, ScanFilterResult>()
        var failed = folders.count { it.enabled && !it.permissionValid }

        // Each source has its own last successful scan. A revoked or unmounted
        // source must not advance its watermark or purge any of its records.
        suspend fun scan(key: String, read: suspend (ScanIndex) -> ScanFilterResult): ScanFilterResult? {
            val since = if (incremental) db.getState(key).toLongOrNull() ?: 0L else 0L
            return try {
                read(ScanIndex(previous, since)).also { scans[key] = it }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                failed++
                null
            }
        }
        val updated = folders.associate { folder ->
            val result = if (folder.enabled && folder.permissionValid) {
                scan("scan_saf:" + LocalAudioScanner.safKeyHash(folder.uri)) {
                    LocalAudioScanner.importSafFolder(context, Uri.parse(folder.uri), config, it)
                }
            } else null
            folder.uri to folder.copy(trackCount = result?.accepted?.size ?: folder.trackCount)
        }
        val media = scan("scan_mediastore") {
            LocalAudioScanner.scanMediaStore(context, config.minDurationSec * 1000L, config.excludedFolders, it)
        }
        val extra = LibraryManager.queryMediaStoreExtraMetadata(context)
        val saved = libraryLock.withLock {
            db.writableDatabase.transaction {
                val before = db.getAllLocalTracks().associateBy { it.identityKey }
                val saf = scans.values.filterNot { it === media }
                val candidates = saf.flatMap { it.accepted }.distinctBy { it.identityKey }
                db.importSafTracks(if (incremental) changedScanRows(candidates, before) else candidates, rescan = true)
                val ignored = saf.flatMapTo(hashSetOf()) { it.filteredUris }
                // Only hide a filtered tree document. Its file and the user's
                // playlist/favorite links survive if the rule is later removed.
                for (track in before.values) {
                    if (track.identityKey.startsWith("local:saf:") && track.uri in ignored) {
                        delete("tracks", "identity_key = ? AND uri = ?", arrayOf(track.identityKey, track.uri))
                    }
                }
                if (media != null) db.replaceMediaStoreTracks(media.accepted, incremental = incremental)
                val after = db.getAllLocalTracks().associateBy { it.identityKey }
                val found = scans.values.asSequence().flatMap { it.accepted.asSequence() }
                    .filter { after[it.identityKey]?.uri == it.uri }.map { it.identityKey }.toSet()
                val stats = ScanResultStats(
                    scannedAt = started,
                    totalFound = found.size,
                    added = found.count { it !in before },
                    updated = found.count { it in before && before[it] != after[it] },
                    skippedShort = scans.values.sumOf { it.skippedShort },
                    skippedExcluded = scans.values.sumOf { it.skippedExcluded },
                    invalidPermissionCount = folders.count { !it.permissionValid },
                )
                val latest = LibraryManager.loadScanConfig(db)
                val merged = latest.folders.map { folder ->
                    updated[folder.uri]?.copy(enabled = folder.enabled) ?: folder
                }
                LibraryManager.saveScanFolders(db, merged)
                LibraryManager.saveLastScanStats(db, stats)
                scans.keys.forEach { db.putState(it, started.toString()) }
                latest.copy(folders = merged, lastStats = stats)
            }
        }
        ManagedScanResult(saved, extra, failed)
    }

    suspend fun getLocalTracks(): List<TrackItem> = withContext(Dispatchers.IO) { db.getAllLocalTracks() }
    suspend fun getAllTracks(): List<TrackItem> = withContext(Dispatchers.IO) { db.getAllTracks() }
    suspend fun getFavoriteKeys(): Set<String> = withContext(Dispatchers.IO) { db.getFavoriteKeys() }
    suspend fun getFavoriteTracks(): List<TrackItem> = withContext(Dispatchers.IO) { db.getFavoriteTracks() }
    suspend fun getRecentTracks(): List<TrackItem> = withContext(Dispatchers.IO) { db.getRecentTracks() }
    suspend fun getRecentTracksWithTimestamps(): List<Pair<TrackItem, Long>> = withContext(Dispatchers.IO) { db.getRecentTracksWithTimestamps() }
    suspend fun deleteRecentPlay(identityKey: String) = withContext(Dispatchers.IO) { db.deleteRecentPlay(identityKey) }
    suspend fun clearRecentPlays() = withContext(Dispatchers.IO) { db.clearRecentPlays() }
    suspend fun restoreRecentPlays(items: List<Pair<TrackItem, Long>>) = withContext(Dispatchers.IO) { db.restoreRecentPlays(items) }
    suspend fun removeTracksFromLibrary(identityKeys: Collection<String>): Int = withContext(Dispatchers.IO) { db.removeTracks(identityKeys) }
    suspend fun updateTrackLyrics(identityKey: String, lyricsText: String) = withContext(Dispatchers.IO) { db.updateTrackLyrics(identityKey, lyricsText) }

    fun loadPlaylistExtraMeta(): Map<String, com.markio520.cloudymusic.model.PlaylistExtraMeta> = db.getPlaylists().associate {
        it.id to com.markio520.cloudymusic.model.PlaylistExtraMeta(it.id, it.description, it.customCoverUri, it.pinnedAt > 0L, it.pinnedAt)
    }

    fun savePlaylistExtraMeta(meta: com.markio520.cloudymusic.model.PlaylistExtraMeta) =
        db.updatePlaylistDetails(meta.playlistId, meta.description, meta.customCoverUri, if (meta.pinned) meta.pinnedAt else 0L)

    /** Import details are optional: a failed read reports null and never keeps the app from starting. */
    fun loadPlaylistImportRecords(): CloudyDatabase.ImportRecords? = try {
        db.loadImportRecords()
    } catch (_: android.database.sqlite.SQLiteException) {
        null
    }

    fun savePlaylistImportRecord(record: com.markio520.cloudymusic.model.PlaylistImportRecord) = db.saveImportRecord(record)

    fun loadLyricsPrefs(): com.markio520.cloudymusic.model.LyricsUserPrefs =
        com.markio520.cloudymusic.model.LyricsUserPrefs.fromJson(
            db.getState(com.markio520.cloudymusic.model.LyricsUserPrefs.KV_KEY, ""),
        )

    fun saveLyricsPrefs(prefs: com.markio520.cloudymusic.model.LyricsUserPrefs) {
        db.putState(com.markio520.cloudymusic.model.LyricsUserPrefs.KV_KEY, prefs.toJson())
    }

    suspend fun duplicatePlaylist(sourceId: String, newName: String): PlaylistItem = withContext(Dispatchers.IO) {
        val tracks = db.getPlaylistTracks(sourceId)
        val id = generateSyncId()
        val createOp = generateSyncId()
        val trackOps = tracks.map { generateSyncId() }
        libraryLock.withLock {
            db.writableDatabase.transaction {
                val created = newPlaylist(newName, id, createOp)
                created.copy(trackCount = insertSongs(created.id, tracks, trackOps))
            }
        }
    }

    // A missing/deleted destination or changed selection must never result in a partial move.
    suspend fun transferPlaylist(sourceId: String, targetId: String, move: List<TrackItem>? = null): Int? =
        withContext(Dispatchers.IO) {
            if (sourceId == targetId) return@withContext null
            val selected = move?.mapTo(linkedSetOf()) { it.identityKey }
            val pending = (selected ?: db.getPlaylistTracks(sourceId).map { it.identityKey }).associateWith {
                generateSyncId() to if (selected != null) generateSyncId() else null
            }
            libraryLock.withLock {
                db.writableDatabase.transaction {
                    if (!db.playlistExists(sourceId) || !db.playlistExists(targetId)) return@transaction null
                    val source = db.getPlaylistTracks(sourceId).associateBy { it.identityKey }
                    if (!source.keys.containsAll(pending.keys) || (selected == null && source.size != pending.size)) {
                        return@transaction null
                    }
                    val added = insertSongs(targetId, pending.keys.map(source::getValue), pending.values.map { it.first })
                    for ((key, ops) in pending) {
                        val track = source.getValue(key)
                        ops.second?.let { op ->
                            check(targetId in db.playlistsContaining(key))
                            db.removeTrackFromPlaylist(sourceId, key)
                            db.enqueueSyncOp(CloudChange(
                                id = op, kind = "remove", list = sourceId,
                                song = CloudSyncCoordinator.sanitizeSongForCloud(track),
                            ))
                        }
                    }
                    added
                }
            }
        }

    suspend fun addTracksToPlaylist(playlistId: String, tracks: List<TrackItem>): Pair<Int, Int> = withContext(Dispatchers.IO) {
        if (tracks.isEmpty()) return@withContext 0 to 0
        val trackOps = tracks.map { generateSyncId() }
        libraryLock.withLock {
            db.writableDatabase.transaction {
                val added = insertSongs(playlistId, tracks, trackOps)
                added to tracks.size - added
            }
        }
    }

    suspend fun setFavoriteBatch(tracks: List<TrackItem>, liked: Boolean): Int = withContext(Dispatchers.IO) {
        if (tracks.isEmpty()) return@withContext 0
        val opIds = tracks.map { generateSyncId() }
        libraryLock.withLock {
            db.writableDatabase.transaction {
                val current = db.getFavoriteKeys()
                var changed = 0
                tracks.forEachIndexed { idx, track ->
                    val already = track.identityKey in current
                    if (already == liked) return@forEachIndexed
                    db.upsertTracks(listOf(track))
                    db.setFavorite(track.identityKey, liked)
                    if (!track.isLocal || track.sourceKey.isNotBlank()) {
                        db.enqueueSyncOp(
                            CloudChange(
                                id = opIds[idx],
                                kind = if (liked) "add" else "remove",
                                list = "likes",
                                song = CloudSyncCoordinator.sanitizeSongForCloud(track),
                            ),
                        )
                    }
                    changed++
                }
                changed
            }
        }
    }

    suspend fun getPlaylists(): List<PlaylistItem> = withContext(Dispatchers.IO) { db.getPlaylists() }
    suspend fun getPlaylistTracks(playlistId: String): List<TrackItem> = withContext(Dispatchers.IO) { db.getPlaylistTracks(playlistId) }

    suspend fun recordRecentPlay(identityKey: String) = withContext(Dispatchers.IO) {
        db.recordRecentPlay(identityKey)
        db.putState("cloud_local_playback_at", System.currentTimeMillis().toString())
    }

    suspend fun toggleFavorite(track: TrackItem): Boolean = withContext(Dispatchers.IO) {
        val opId = generateSyncId()
        libraryLock.withLock {
            db.writableDatabase.transaction {
                // Read before the track row exists: a kept link to a removed song shows as not liked.
                val isLiked = track.identityKey in db.getFavoriteKeys()
                db.upsertTracks(listOf(track))
                val nextLiked = !isLiked
                db.setFavorite(track.identityKey, nextLiked)
                if (!track.isLocal || track.sourceKey.isNotBlank()) {
                    db.enqueueSyncOp(
                        CloudChange(
                            id = opId,
                            kind = if (nextLiked) "add" else "remove",
                            list = "likes",
                            song = CloudSyncCoordinator.sanitizeSongForCloud(track),
                        ),
                    )
                }
                nextLiked
            }
        }
    }

    suspend fun createPlaylist(name: String): PlaylistItem = withContext(Dispatchers.IO) {
        val id = generateSyncId()
        val op = generateSyncId()
        libraryLock.withLock {
            db.writableDatabase.transaction { newPlaylist(name, id, op) }
        }
    }

    private fun newPlaylist(name: String, id: String, op: String): PlaylistItem {
        val clean = name.trim().ifBlank { "新建歌单" }
        db.upsertPlaylist(id, clean)
        db.enqueueSyncOp(CloudChange(id = op, kind = "create", list = id, name = clean))
        return PlaylistItem(id = id, name = clean)
    }

    suspend fun renamePlaylist(id: String, newName: String) = withContext(Dispatchers.IO) {
        val clean = newName.trim()
        if (clean.isEmpty()) return@withContext
        val opId = generateSyncId()
        libraryLock.withLock {
            db.writableDatabase.transaction {
                db.renamePlaylist(id, clean)
                db.enqueueSyncOp(CloudChange(id = opId, kind = "rename", list = id, name = clean))
            }
        }
    }

    suspend fun deletePlaylist(id: String) = withContext(Dispatchers.IO) {
        val opId = generateSyncId()
        libraryLock.withLock {
            db.writableDatabase.transaction {
                db.deletePlaylist(id)
                db.enqueueSyncOp(CloudChange(id = opId, kind = "delete", list = id))
            }
        }
    }

    suspend fun addTrackToPlaylist(playlistId: String, track: TrackItem) = withContext(Dispatchers.IO) {
        val op = generateSyncId()
        libraryLock.withLock {
            db.writableDatabase.transaction { insertSong(playlistId, track, op) }
        }
    }

    private fun insertSong(playlistId: String, track: TrackItem, op: String): Boolean =
        insertSongs(playlistId, listOf(track), listOf(op)) > 0

    /** Call inside a transaction. Returns how many songs became visible in the playlist. */
    private fun insertSongs(playlistId: String, tracks: List<TrackItem>, ops: List<String>): Int {
        val linked = db.playlistKeys(playlistId)
        val (known, fresh) = tracks.distinctBy { it.identityKey }.partition { it.identityKey in linked }
        // Linked but removed from the library: bring the recording back at its old position.
        val hidden = known.filter { db.getTrack(it.identityKey) == null }
        db.upsertTracks(fresh + hidden)
        val added = db.addTracksToPlaylist(playlistId, fresh.map { it.identityKey })
        fresh.forEachIndexed { index, track ->
            if (track.identityKey !in added) return@forEachIndexed
            db.enqueueSyncOp(
                CloudChange(
                    id = ops[index],
                    kind = "add",
                    list = playlistId,
                    song = CloudSyncCoordinator.sanitizeSongForCloud(track),
                ),
            )
        }
        return added.size + hidden.size
    }

    suspend fun removeTrackFromPlaylist(playlistId: String, track: TrackItem) =
        removeTracksFromPlaylist(playlistId, listOf(track))

    /** All or nothing: a failure leaves the whole playlist as it was. */
    suspend fun removeTracksFromPlaylist(playlistId: String, tracks: List<TrackItem>) = withContext(Dispatchers.IO) {
        val ops = tracks.map { generateSyncId() }
        libraryLock.withLock {
            db.writableDatabase.transaction { removeSongs(playlistId, tracks, ops) }
        }
    }

    private fun removeSongs(playlistId: String, tracks: List<TrackItem>, ops: List<String>) {
        tracks.forEachIndexed { index, track ->
            db.removeTrackFromPlaylist(playlistId, track.identityKey)
            db.enqueueSyncOp(
                CloudChange(
                    id = ops[index],
                    kind = "remove",
                    list = playlistId,
                    song = CloudSyncCoordinator.sanitizeSongForCloud(track),
                ),
            )
        }
    }

    suspend fun reorderPlaylistTracks(playlistId: String, orderedKeys: List<String>) = reorderLock.withLock {
        withContext(Dispatchers.IO) {
            // Persist the edit with an idempotency key. The next sync publishes
            // the latest order after playlist creates/adds reach the server.
            db.reorderPlaylistTracks(playlistId, orderedKeys, generateSyncId())
        }
    }

    // --- Playlist Import (via Go shared core) ---

    suspend fun previewPlaylistImport(input: String, name: String): CoreResult<PlaylistImportPreview> =
        CloudyCore.parsePlaylistImport(input, name)

    internal suspend fun planImport(preview: PlaylistImportPreview) = withContext(Dispatchers.IO) {
        preview.planImport(db.getAllTracks())
    }

    internal suspend fun commitPlaylistImport(
        name: String,
        plan: ImportPlan,
        record: ((PlaylistItem) -> com.markio520.cloudymusic.model.PlaylistImportRecord)? = null,
    ) = withContext(Dispatchers.IO) {
        require(plan.tracks.isNotEmpty())
        val id = generateSyncId()
        val op = generateSyncId()
        val ops = plan.tracks.map { generateSyncId() }
        libraryLock.withLock {
            db.writableDatabase.transaction {
                val playlist = newPlaylist(name, id, op)
                check(insertSongs(playlist.id, plan.tracks, ops) == plan.tracks.size)
                val count = db.getPlaylistTracks(playlist.id).size
                check(count == plan.tracks.size)
                record?.let { db.saveImportRecord(it(playlist)) }
                playlist.copy(trackCount = count)
            }
        }
    }

    /** [skipped] counts the songs that were left out because the user had removed them. */
    internal class ReimportResult(
        val total: Int,
        val skipped: Int,
        val record: com.markio520.cloudymusic.model.PlaylistImportRecord,
    )

    /**
     * Replaces an imported playlist in one transaction, keeping manual additions and locked matches.
     * Songs the user has removed from the playlist stay out.
     */
    internal suspend fun reimportPlaylist(
        previous: com.markio520.cloudymusic.model.PlaylistImportRecord,
        plan: ImportPlan,
        record: com.markio520.cloudymusic.model.PlaylistImportRecord,
    ): ReimportResult = withContext(Dispatchers.IO) {
        val id = previous.playlistId
        val addOps = plan.tracks.map { generateSyncId() }
        val orderOp = generateSyncId()
        libraryLock.withLock {
            val existing = db.getPlaylistLinks(id)
            val here = existing.map { it.identityKey }
            val gone = previous.removedItems(here)
            val wanted = plan.tracks.withoutRemoved(gone, id, here)
            val next = if (gone.isEmpty()) record else {
                // Rows of removed songs stay, so that later imports skip them too.
                val skipped = (plan.tracks - wanted.toSet()).mapTo(hashSetOf()) { it.identityKey }
                record.copy(items = record.items.filterNot { it in gone || it.songKey(id) in skipped } + gone).recalculateCounts()
            }
            val merged = com.markio520.cloudymusic.model.mergeReimportKeepingManual(
                existingTrackKeys = here,
                importRecord = previous.copy(items = previous.items - gone.toSet()),
                newPlanTracks = wanted,
            )
            val keep = merged.toHashSet()
            val removed = existing.filterNot { it.identityKey in keep }
            val removeOps = removed.map { generateSyncId() }
            db.writableDatabase.transaction {
                check(db.playlistExists(id))
                removeSongs(id, removed, removeOps)
                insertSongs(id, plan.tracks.filter { it.identityKey in keep }, addOps)
                db.reorderPlaylistTracks(id, merged, orderOp)
                db.saveImportRecord(next)
            }
            ReimportResult(merged.size, plan.tracks.size - wanted.size, next)
        }
    }

    // --- Playback Snapshot ---

    fun savePlaybackSnapshot(queueKeys: List<String>?, index: Int, positionMs: Long, mode: PlayMode) {
        db.savePlaybackSnapshot(queueKeys, index, positionMs, mode)
    }

    /** Whether a saved queue has at least one song that can still be played. */
    fun hasResumableQueue(): Boolean =
        db.hasResumableQueue()

    suspend fun loadPlaybackSnapshot(): PlaybackSnapshot? = withContext(Dispatchers.IO) {
        val keys = db.queueKeys()
        val tracks = db.getTracks(keys)
        if (tracks.isEmpty()) return@withContext null
        val known = tracks.mapTo(hashSetOf()) { it.identityKey }
        val savedIndex = (db.getState("last_index", "0").toIntOrNull() ?: 0).coerceAtLeast(0)
        val idx = keys.take(savedIndex).count { it in known }.coerceAtMost(tracks.lastIndex)
        val pos = if (keys.getOrNull(savedIndex) in known) db.getState("last_pos_ms", "0").toLongOrNull() ?: 0L else 0L
        val mode = runCatching { PlayMode.valueOf(db.getState("last_play_mode", PlayMode.SEQUENTIAL.name)) }
            .getOrDefault(PlayMode.SEQUENTIAL)
        PlaybackSnapshot(tracks, idx, pos, mode)
    }

    // --- Private Cloud & Family Auth ---

    fun loadSavedCloudDevice(): CloudDevice? {
        val result = creds.loadDevice()
        credentialError.set(result.exceptionOrNull()?.let {
            if (CredentialFailure.classify(it) == CredentialFailure.TEMPORARY) CREDENTIAL_UNAVAILABLE else CREDENTIAL_READ_ERROR
        })
        return result.getOrNull()
    }

    fun takeCredentialError(): String? = credentialError.getAndSet(null)

    fun clearCloudDeviceLocal(): CoreResult<Boolean> {
        if (creds.clearDevice().isFailure) {
            return CoreResult(false, error = "无法清除本机登录信息，请重试", code = "credential_error")
        }
        resetSyncCursors()
        return CoreResult(true, true)
    }

    private fun resetSyncCursors() {
        cloud.resetConnection()
        db.setSyncCursor(0L)
        db.putState("order_cursor", "0")
        db.putState("last_sync_at", "0")
    }

    private fun <T> saveLogin(device: CloudDevice, response: CoreResult<T>): CoreResult<T> {
        // Invalidate the previous consent before storing a new credential.
        resetSyncCursors()
        if (creds.saveDevice(device).isFailure) {
            return CoreResult(false, error = "本机无法安全保存登录信息，请重新连接", code = "credential_error")
        }
        return response
    }

    private suspend fun <T> withCloudDevice(
        action: suspend (CloudDevice) -> CoreResult<T>,
    ): CoreResult<T> = withContext(Dispatchers.IO) {
        val device = creds.loadDevice().getOrElse {
            if (CredentialFailure.classify(it) == CredentialFailure.TEMPORARY) {
                return@withContext CoreResult(false, error = CREDENTIAL_UNAVAILABLE, code = "credential_unavailable")
            }
            return@withContext CoreResult(false, error = CREDENTIAL_READ_ERROR, code = "credential_error")
        } ?: return@withContext CoreResult(false, error = "尚未连接私人云")
        action(device)
    }

    suspend fun pairWithCloud(invite: String, deviceName: String = defaultDeviceName()): CoreResult<PairOutcome> =
        withContext(Dispatchers.IO) {
            val res = CloudyCore.pair(invite, deviceName)
            val outcome = res.data
            if (res.ok && outcome != null) saveLogin(outcome.device, res) else res
        }

    suspend fun loginWithPassword(
        base: String,
        username: String,
        password: String,
        deviceName: String = defaultDeviceName(),
    ): CoreResult<CloudDevice> = withContext(Dispatchers.IO) {
        val res = CloudyCore.login(base, username, password, deviceName)
        val device = res.data
        if (res.ok && device != null) saveLogin(device, res) else res
    }

    suspend fun pollPendingApproval(base: String, pollToken: String): CoreResult<ApprovalPollOutcome> =
        withContext(Dispatchers.IO) {
            val res = CloudyCore.pollApproval(base, pollToken)
            val data = res.data
            if (res.ok && data != null && data.status == "approved" && data.token.isNotBlank() && data.library.isNotBlank()) {
                saveLogin(CloudDevice(base = base.trimEnd('/'), token = data.token, library = data.library), res)
            } else res
        }

    suspend fun fetchAccountProfile() = withCloudDevice { CloudyCore.accountInfo(it) }

    suspend fun fetchMyDevices() = withCloudDevice { CloudyCore.myDevices(it) }

    suspend fun updateNickname(nickname: String) = withCloudDevice { CloudyCore.updateNickname(it, nickname) }

    suspend fun setInitialPassword(username: String, password: String, nickname: String = "") =
        withCloudDevice { CloudyCore.setInitialPassword(it, username, password, nickname) }

    suspend fun changePassword(currentPassword: String, newPassword: String) =
        withCloudDevice { CloudyCore.changePassword(it, currentPassword, newPassword) }

    suspend fun resetPasswordWithCode(base: String, username: String, code: String, newPassword: String): CoreResult<Boolean> =
        CloudyCore.resetPasswordWithCode(base, username, code, newPassword)

    suspend fun renameDevice(hash: String, name: String) = withCloudDevice { CloudyCore.renameDevice(it, hash, name) }

    suspend fun removeDevice(hash: String) = withCloudDevice { CloudyCore.removeDevice(it, hash) }

    suspend fun createDeviceInvite() = withCloudDevice { CloudyCore.inviteDevice(it) }

    suspend fun resolveDeviceApproval(approvalId: String, approve: Boolean) =
        withCloudDevice { CloudyCore.resolveApproval(it, approvalId, approve) }

    suspend fun requestQuotaIncrease(requestedLimit: Int, reason: String) =
        withCloudDevice { CloudyCore.requestQuotaIncrease(it, requestedLimit, reason) }

    suspend fun requestQuotaWithLogin(
        base: String,
        username: String,
        password: String,
        requestedLimit: Int,
        reason: String,
    ): CoreResult<ApprovalRequestInfo> =
        CloudyCore.requestQuotaWithLogin(base, username, password, requestedLimit, reason)

    suspend fun logoutCloud(): CoreResult<Boolean> = withContext(Dispatchers.IO) {
        val dev = creds.loadDevice().getOrNull()
        val result = dev?.let { CloudyCore.logout(it) }
        val cleared = clearCloudDeviceLocal()
        if (!cleared.ok) return@withContext cleared
        if (result != null && (result.ok && result.data == true || result.code == "unauthorized")) {
            CoreResult(true, true)
        } else {
            CoreResult(false, error = "仅本机已断开，远端设备名额尚未释放", code = result?.code.orEmpty())
        }
    }

    /** Merges the whole library with the cloud again, then syncs as usual. Nothing is removed on either side. */
    suspend fun restartSync(): CoreResult<SyncSummary> = syncWithCloud(restart = true)

    suspend fun syncWithCloud(restart: Boolean = false): CoreResult<SyncSummary> = syncLock.withLock {
        withCloudDevice { dev ->
            val prefs = CloudSyncCoordinator.loadScopePrefs(db)
            if (!CloudSyncCoordinator.isFirstConnectConfirmed(db.asKeyValueStore())) {
                return@withCloudDevice CoreResult(false, error = "请先确认首次合并范围", code = "preview_required")
            }
            val res = try {
                if (restart) cloud.requestRejoin()
                val library = syncLibrary(dev, prefs)
                if (library.ok && stillConnected(dev, prefs)) {
                    cloud.syncOptional(dev, prefs)
                } else if (library.code == STORAGE_FULL && stillConnected(dev, prefs)) {
                    // The library result already tells the user what to do.
                    try {
                        cloud.syncOptional(dev, prefs, upload = false)
                    } catch (_: CloudSyncFailure) {
                    }
                }
                library
            } catch (e: CancellationException) {
                throw e
            } catch (e: CloudSyncFailure) {
                CoreResult(false, error = e.message.orEmpty(), code = e.code)
            } catch (_: Exception) {
                CoreResult(false, error = "同步中断，未提交的操作会保留在本机")
            }
            if (stillConnected(dev, prefs)) {
                try {
                    cloud.recordResult(res)
                } catch (_: android.database.sqlite.SQLiteException) {
                    return@withCloudDevice CoreResult(false, error = "无法保存同步状态，请检查本机存储")
                }
            }
            res
        }
    }

    internal fun stillConnected(dev: CloudDevice, prefs: CloudSyncScopePrefs): Boolean =
        creds.loadDevice().getOrNull() == dev && CloudSyncCoordinator.loadScopePrefs(db) == prefs

    internal suspend fun syncLibrary(
        dev: CloudDevice,
        prefs: CloudSyncScopePrefs,
        exchange: suspend (CloudDevice, Long, List<CloudChange>) -> CoreResult<ExchangeOutcome> = CloudyCore::exchange,
        exchangeOrder: suspend (CloudDevice, Long, List<OrderUpdate>) -> CoreResult<OrderExchange> = CloudyCore::exchangeOrder,
        stillConnected: (CloudDevice, CloudSyncScopePrefs) -> Boolean = this::stillConnected,
    ): CoreResult<SyncSummary> {
        val rejoining = cloud.rejoining(prefs)
        if (rejoining.isNotEmpty()) {
            val joined = rejoinLibrary(dev, prefs, rejoining, exchange, stillConnected)
            if (!joined.ok) return CoreResult(false, error = joined.error, code = joined.code)
        }
        val include = cloud.pendingForMember()
        val pending = db.getPendingSyncOps().filter { include(it.id) && prefs.includesList(it.list) }
        val copied = hashSetOf<String>()
        val cursors = cloud.cursors()
        var cursor = cursors.start(prefs)
        var pushed = 0
        var pulled = 0
        var conflicts = 0
        val pendingListTargets = pending.map { it.list }.toSet() + db.pendingOrders().filterValues(include).keys
        val pendingIds = pending.mapTo(hashSetOf()) { it.id }
        val alternateKeys by lazy { db.alternateTrackKeys() }
        var pages = 0
        // The cloud refused uploads for lack of space. Keep receiving, local edits stay queued.
        var storageFull = false
        var more = prefs.syncFavorites || prefs.syncPlaylists
        while (more) {
            if (!stillConnected(dev, prefs)) return CoreResult(false, error = "连接或范围已变更，请重新同步")
            if (++pages > MAX_SYNC_PAGES) return CoreResult(false, error = "本次同步内容较多，请再次同步以继续")
            val toSend = if (storageFull) emptyList() else pending.subList(pushed, minOf(pushed + 100, pending.size))
            val res = exchange(dev, cursor, toSend)
            if (res.code == STORAGE_FULL && toSend.isNotEmpty()) {
                storageFull = true
                continue
            }
            val batch = res.data
            if (!res.ok || batch == null) return CoreResult(false, error = res.error, code = res.code)
            if (pageStalled(cursor, batch.after, batch.changes.size)) {
                return CoreResult(false, error = "云端同步进度异常，请稍后重试")
            }
            libraryLock.withLock {
                if (!stillConnected(dev, prefs)) return CoreResult(false, error = "连接或范围已变更，请重新同步")
                db.writableDatabase.transaction {
                    // Re-query latest pending ops right before applying remote changes so local
                    // edits made during the network call are not silently overwritten.
                    val latestPending = db.getPendingSyncOps().filter { include(it.id) }
                    val sentIds = toSend.mapTo(hashSetOf()) { it.id }
                    val unsentPending = latestPending.filter { it.id !in sentIds }
                    val unsentByList = unsentPending.groupBy { it.list }
                    val knownLocalIds = pendingIds + latestPending.map { it.id }
                    val affectedLists = pendingListTargets + unsentByList.keys

                    for ((index, ch) in batch.changes.withIndex()) {
                        if (!prefs.includesList(ch.list) || cursor + index + 1L <= cursors.forList(ch.list)) continue
                        val isRemote = ch.id !in knownLocalIds
                        val unsentForList = unsentByList[ch.list].orEmpty()
                        if (isRemote && ch.list != "likes" && ch.list in affectedLists &&
                            ch.kind in setOf("delete", "rename", "remove") && copied.add(ch.list)) {
                            cloud.saveConflict(ch.list, ch.kind)
                        }
                        if (isRemote && unsentForList.isNotEmpty()) {
                            val hasLocalDelete = unsentForList.any { it.kind == "delete" }
                            if (hasLocalDelete && ch.kind != "delete") {
                                conflicts++
                                db.addConflictNotice(
                                    summary = "歌单同步冲突已保留本地删除",
                                    detail = "同步期间本机已删除歌单 ${ch.name.ifBlank { ch.list.take(8) }}，已跳过远端变更。",
                                )
                                continue
                            }
                            if (ch.kind == "rename" && unsentForList.any { it.kind == "rename" }) {
                                conflicts++
                                db.addConflictNotice(
                                    summary = "歌单重命名冲突已保留本地修订",
                                    detail = "同步期间本机修改了歌单 ${ch.name.ifBlank { ch.list.take(8) }} 的名称，已保留本机最新名称。",
                                )
                                continue
                            }
                            if (ch.kind == "add" || ch.kind == "remove") {
                                val song = ch.song
                                if (song != null) {
                                    val hasLocalSongEdit = unsentForList.any { op ->
                                        val edited = op.song
                                        (op.kind == "add" || op.kind == "remove") && edited != null &&
                                            edited.source == song.source && edited.key == song.key &&
                                            sameRecording(edited, song)
                                    }
                                    if (hasLocalSongEdit) {
                                        conflicts++
                                        db.addConflictNotice(
                                            summary = "曲目同步冲突已保留本地修订",
                                            detail = "同步期间本机已编辑《${song.title.ifBlank { song.key }}》，已保留本机操作。",
                                        )
                                        continue
                                    }
                                }
                            }
                        }

                        if (isRemote && ch.list in affectedLists && (ch.kind == "rename" || ch.kind == "delete")) {
                            conflicts++
                            db.addConflictNotice(
                                summary = "歌单同步修订冲突已自动合并",
                                detail = "其他设备修改了歌单 ${ch.name.ifBlank { ch.list.take(8) }}，已保留最新远端修订。",
                            )
                        }
                        applyRemoteChange(ch) { source, key -> alternateKeys[source to key] }
                        pulled++
                    }
                    // An upload whose reply was lost may come back here and needs no second one.
                    db.clearPendingSyncOps(toSend.map { it.id } + if (storageFull) batch.changes.map { it.id } else emptyList())
                    cloud.advance(cursors, prefs, batch.after)
                }
            }
            pushed += toSend.size
            cursor = batch.after
            more = (!storageFull && pushed < pending.size) || batch.changes.isNotEmpty()
        }

        var orderCursor = db.getState("order_cursor").toLongOrNull() ?: 0L
        val pendingOrders = db.pendingOrders().filterValues(include).entries.toList()
        var sent = 0
        pages = 0
        more = prefs.syncPlaylistOrder && prefs.syncPlaylists
        while (more) {
            if (!stillConnected(dev, prefs)) return CoreResult(false, error = "连接或范围已变更，请重新同步")
            if (++pages > MAX_SYNC_PAGES) return CoreResult(false, error = "歌单排序较多，请再次同步以继续")
            val updates = (if (storageFull) emptyList() else pendingOrders.subList(sent, minOf(sent + 64, pendingOrders.size))).map { (list, id) ->
                OrderUpdate(id, list, db.getPlaylistLinks(list).map { it.orderSong() }.distinct())
            }
            val res = exchangeOrder(dev, orderCursor, updates)
            if (res.code == STORAGE_FULL && updates.isNotEmpty()) {
                storageFull = true
                continue
            }
            val batch = res.data
            if (!res.ok || batch == null) return CoreResult(false, error = res.error, code = res.code)
            if (!batch.supported) {
                if (pendingOrders.isNotEmpty()) return CoreResult(false, error = "当前服务端暂不支持同步排序，已保留本机调整")
                break
            }
            if (pageStalled(orderCursor, batch.after, batch.records.size)) {
                return CoreResult(false, error = "歌单排序同步进度异常，请稍后重试")
            }
            if (!stillConnected(dev, prefs)) return CoreResult(false, error = "连接或范围已变更，请重新同步")
            db.writableDatabase.transaction {
                updates.forEach { db.acknowledgeOrder(it.list, it.id) }
                for (rec in batch.records) {
                    // Preserve edits made during the request and unsent local orders.
                    if (rec.list == "likes" || db.getState("pending_order:${rec.list}").isNotEmpty()) continue
                    val tracks = db.getPlaylistLinks(rec.list)
                    val keys = mergePlaylistOrder(tracks, rec.songs)
                    if (keys != tracks.map { it.identityKey }) {
                        if (updates.any { it.list == rec.list } && copied.add(rec.list)) {
                            cloud.saveConflict(rec.list, "order")
                            conflicts++
                        }
                        db.reorderPlaylistTracks(rec.list, keys)
                    }
                }
                db.putState("order_cursor", batch.after.toString())
            }
            sent += updates.size
            orderCursor = batch.after
            // Replies may be truncated by byte size before reaching 100 records.
            more = (!storageFull && sent < pendingOrders.size) || batch.records.isNotEmpty()
        }

        val summary = SyncSummary(pushed, pulled, conflicts, cursor)
        return if (storageFull) CoreResult(false, data = summary, error = STORAGE_FULL_MESSAGE, code = STORAGE_FULL)
            else CoreResult(true, data = summary)
    }

    /**
     * Starts [kinds] over against the whole cloud history, because the cloud no longer knows this
     * device's position. Songs only in the cloud come here, songs only here are queued for upload.
     */
    private suspend fun rejoinLibrary(
        dev: CloudDevice,
        prefs: CloudSyncScopePrefs,
        kinds: Set<String>,
        exchange: suspend (CloudDevice, Long, List<CloudChange>) -> CoreResult<ExchangeOutcome>,
        stillConnected: (CloudDevice, CloudSyncScopePrefs) -> Boolean,
    ): CoreResult<Unit> {
        val remote = CloudLibrary()
        var head = 0L
        while (true) {
            if (!stillConnected(dev, prefs)) return CoreResult(false, error = "连接或范围已变更，请重新同步")
            val res = exchange(dev, head, emptyList())
            val batch = res.data
            if (!res.ok || batch == null) return CoreResult(false, error = res.error, code = res.code)
            if (batch.changes.isEmpty()) break
            if (batch.after <= head) return CoreResult(false, error = "云端同步进度异常，请稍后重试")
            batch.changes.forEach(remote::apply)
            head = batch.after
        }
        libraryLock.withLock {
            if (!stillConnected(dev, prefs)) return CoreResult(false, error = "连接或范围已变更，请重新同步")
            db.writableDatabase.transaction {
                val include = cloud.pendingForMember()
                val waiting = db.getPendingSyncOps().filter { include(it.id) && kindOf(it.list) in kinds }
                // Everything else that waits follows from comparing both sides.
                val removals = waiting.filter { it.kind == "remove" || it.kind == "delete" }
                db.clearPendingSyncOps((waiting - removals.toSet()).map { it.id })
                val alternate = db.alternateTrackKeys()
                if (LIKES in kinds) {
                    mergeSongs("likes", remote.songs("likes"), removals, alternate) {
                        (db.getFavoriteKeys() + db.getFavoriteLinks()).mapNotNull { db.getTrack(it) ?: db.hiddenTrack(it) }.reversed()
                    }
                }
                if (PLAYLISTS in kinds) {
                    val here = db.getPlaylists().reversed()
                    val deleted = removals.filter { it.kind == "delete" }.mapTo(hashSetOf()) { it.list }
                    for ((id, name) in remote.playlists) {
                        if (id in deleted || here.any { it.id == id }) continue
                        db.upsertPlaylist(id, name.ifBlank { "云端歌单" })
                        mergeSongs(id, remote.songs(id), removals, alternate) { emptyList() }
                    }
                    for (playlist in here) {
                        var id = playlist.id
                        val cloudName = remote.playlists[id]
                        if (id in remote.deleted) {
                            // Deleted there but still here: it goes up again as a new playlist.
                            id = randomSyncId()
                            db.changePlaylistId(playlist.id, id)
                        }
                        if (cloudName == null) {
                            db.enqueueSyncOp(CloudChange(id = randomSyncId(), kind = "create", list = id, name = playlist.name))
                        } else if (cloudName != playlist.name) {
                            db.enqueueSyncOp(CloudChange(id = randomSyncId(), kind = "rename", list = id, name = playlist.name))
                        }
                        val order = db.getPlaylistLinks(id).map { it.identityKey }
                        mergeSongs(id, remote.songs(id), removals, alternate) { db.getPlaylistLinks(id) }
                        if (order.size > 1) db.reorderPlaylistTracks(id, order, randomSyncId())
                    }
                    db.putState("order_cursor", "0")
                }
                cloud.finishRejoin(kinds, head)
            }
        }
        return CoreResult(true, data = Unit)
    }

    /** Brings [list] and its cloud content together. Songs whose removal still waits stay removed. */
    private fun mergeSongs(
        list: String,
        remote: Collection<CloudSong>,
        removals: List<CloudChange>,
        alternate: Map<Pair<String, String>, String>,
        local: () -> List<TrackItem>,
    ) {
        val here = local()
        val keys = here.mapTo(hashSetOf()) { it.identityKey }
        val find = { source: String, key: String -> alternate[source to key] }
        val gone = removals.filter { it.list == list && it.kind == "remove" }
        for (op in gone) {
            // Added again after the removal: the song is here, so that removal is over.
            val song = op.song
            if (song == null || op.identitiesOf(song, find).any { it in keys }) db.clearPendingSyncOps(listOf(op.id))
        }
        val shared = hashSetOf<String>()
        for (song in remote) {
            val change = CloudChange(id = "", kind = "add", list = list, song = song)
            val known = change.identitiesOf(song, find).filter { it in keys }
            when {
                known.isNotEmpty() -> shared += known
                gone.mapNotNull { it.song }.any { it.source == song.source && it.key == song.key && sameRecording(it, song) } -> Unit
                else -> applyRemoteChange(change, find)
            }
        }
        for (track in here) {
            if (track.identityKey in shared || list == "likes" && track.isLocal && track.sourceKey.isBlank()) continue
            db.enqueueSyncOp(
                CloudChange(id = randomSyncId(), kind = "add", list = list, song = CloudSyncCoordinator.sanitizeSongForCloud(track)),
            )
        }
    }

    private fun CloudChange.fallbackKey(s: CloudSong) = "src:${s.source.toByteArray().size}:${s.source}:${s.key}"

    /** Every identity [s] may have on this device, best first, without those that are a different recording here. */
    private fun CloudChange.identitiesOf(s: CloudSong, alternateKey: (String, String) -> String?): List<String> = listOfNotNull(
        alternateKey(s.source, s.key),
        fallbackKey(s),
        // Two other phones may both use this key.
        if (s.source == "local") "${fallbackKey(s)}:${normalizeTrackKeyPart(s.title)}" else null,
    ).filter { holds(it, s) }

    /** False only when [identityKey] is known here as a different recording than [s]. */
    private fun holds(identityKey: String, s: CloudSong): Boolean {
        if (s.source != "local") return true
        val track = db.getTrack(identityKey) ?: db.hiddenTrack(identityKey) ?: return true
        return sameRecording(CloudSyncCoordinator.sanitizeSongForCloud(track), s)
    }

    internal fun applyRemoteChange(ch: CloudChange, alternateKey: (String, String) -> String?) {
        when (ch.kind) {
            "create" -> if (!db.playlistExists(ch.list)) db.upsertPlaylist(ch.list, ch.name.ifBlank { "云端歌单" })
            "rename" -> db.renamePlaylist(ch.list, ch.name.ifBlank { "云端歌单" })
            "delete" -> db.deletePlaylist(ch.list)
            "add" -> {
                val s = ch.song ?: return
                if (ch.list != "likes" && !db.playlistExists(ch.list)) {
                    // Safely skip remote add for a playlist that has already been deleted locally.
                    return
                }
                val idKey = ch.identitiesOf(s, alternateKey).firstOrNull() ?: return
                if (db.getTrack(idKey) == null) {
                    // Already in the list and only hidden from the library: leave it hidden.
                    if (idKey in (if (ch.list == "likes") db.getFavoriteLinks() else db.playlistKeys(ch.list))) return
                    db.upsertTracks(
                        listOf(
                            db.hiddenTrack(idKey) ?: TrackItem(
                                identityKey = idKey,
                                title = s.title.ifBlank { s.key },
                                artist = s.artist.ifBlank { "未知艺术家" },
                                album = s.album,
                                durationMs = s.duration,
                                sourceId = s.source,
                                sourceKey = s.key,
                            ),
                        ),
                    )
                }
                if (ch.list == "likes") {
                    db.setFavorite(idKey, true)
                } else {
                    db.addTrackToPlaylist(ch.list, idKey)
                }
            }
            "remove" -> {
                val s = ch.song ?: return
                // Earlier versions may have added the same song a second time under the fallback key.
                for (idKey in ch.identitiesOf(s, alternateKey)) {
                    if (ch.list == "likes") db.setFavorite(idKey, false) else db.removeTrackFromPlaylist(ch.list, idKey)
                }
            }
        }
    }

    suspend fun getConflictNotices(): List<SyncConflictNotice> = withContext(Dispatchers.IO) { db.getConflictNotices() }
    suspend fun dismissConflictNotice(id: Long) = withContext(Dispatchers.IO) { db.dismissConflictNotice(id) }
    fun getLastSyncTimestamp(): Long = db.getState("last_sync_at", "0").toLongOrNull() ?: 0L

    // --- Declarative Sources (Excludes Windows LX Script Engine) ---

    suspend fun previewSourceUrl(url: String): CoreResult<SourcePackPreview> = CloudyCore.previewSourceUrl(url)
    suspend fun previewSourceContent(content: String): CoreResult<SourcePackPreview> = CloudyCore.previewSourceBytes(content)

    suspend fun installSourcePack(preview: SourcePackPreview): InstalledSourcePack = withContext(Dispatchers.IO) {
        val pack = InstalledSourcePack(
            id = preview.id,
            name = preview.children.firstOrNull()?.name ?: preview.id,
            version = preview.version,
            origin = preview.origin,
            fingerprint = preview.fingerprint,
            subscription = preview.subscription,
            sourcesJson = "[]",
            enabled = true,
            document = preview.document,
            childrenJson = JSONArray().apply {
                for (child in preview.children) put(
                    JSONObject().put("id", child.id).put("sourceId", child.sourceId).put("name", child.name)
                        .put("origin", child.origin).put("permissions", JSONArray(child.permissions))
                        .put("codecs", JSONArray(child.codecs)).put("enabled", true),
                )
            }.toString(),
        )
        db.upsertSourcePack(pack)
        pack
    }

    suspend fun getSourcePacks(): List<InstalledSourcePack> = withContext(Dispatchers.IO) { db.getSourcePacks() }
    suspend fun setSourcePackEnabled(id: String, enabled: Boolean) = withContext(Dispatchers.IO) { db.setSourcePackEnabled(id, enabled) }
    suspend fun deleteSourcePack(id: String) = withContext(Dispatchers.IO) { db.deleteSourcePack(id) }

    /** What every call to a source takes. The core checks the signature of each package again. */
    private fun enabledSources(): List<SourcePackSpec> = db.getSourcePacks().filter { it.enabled }.map { pack ->
        val children = JSONArray(pack.childrenJson)
        val disabled = (0 until children.length()).map(children::getJSONObject)
            .filterNot { it.optBoolean("enabled", true) }.mapTo(hashSetOf()) { it.getString("id") }
        SourcePackSpec(pack.document, disabled)
    }

    /** Ids of the enabled packages none of whose sources can be asked now, after failing again and again. */
    suspend fun unavailableSourcePacks(): Set<String> = withContext(Dispatchers.IO) {
        val waiting = CloudyCore.sourceStatus(enabledSources()).data.orEmpty()
            .filter { it.retryAt > System.currentTimeMillis() }.mapTo(hashSetOf()) { it.id }
        if (waiting.isEmpty()) return@withContext emptySet()
        db.getSourcePacks().filter { it.enabled }.filter { pack ->
            val children = JSONArray(pack.childrenJson)
            (0 until children.length()).map(children::getJSONObject)
                .filter { it.optBoolean("enabled", true) }.all { it.getString("sourceId") in waiting }
        }.mapTo(hashSetOf()) { it.id }
    }

    suspend fun searchDeclarativeSources(query: String): CoreResult<List<RemoteTrack>> = withContext(Dispatchers.IO) {
        CloudyCore.searchSources(query, enabledSources())
    }

    suspend fun resolveDeclarativeTrack(track: TrackItem): ResolvedStream? = withContext(Dispatchers.IO) {
        if (track.rawSourceJson.isBlank()) return@withContext null
        val quality = if (getAudioQualityPreference() == AudioQualityPreference.LOSSLESS_FIRST) "lossless" else "high"
        CloudyCore.resolveSourceStream(track.rawSourceJson, enabledSources(), quality).data
    }

    /** Null when the source cannot answer now, a stream that is not downloadable when it refuses. */
    suspend fun resolveForDownload(track: TrackItem, quality: String): ResolvedStream? = withContext(Dispatchers.IO) {
        if (track.rawSourceJson.isBlank()) return@withContext null
        val res = CloudyCore.resolveSourceDownload(track.rawSourceJson, enabledSources(), quality)
        if (res.code == "download_denied") ResolvedStream("", "", 0, 0, "", downloadable = false) else res.data
    }

    suspend fun fetchDeclarativeLyrics(track: TrackItem): String? = withContext(Dispatchers.IO) {
        if (track.rawSourceJson.isBlank()) return@withContext null
        CloudyCore.fetchSourceLyrics(track.rawSourceJson, enabledSources()).data
    }

    private suspend fun generateSyncId(): String {
        val res = CloudyCore.newCloudId()
        if (res.ok && !res.data.isNullOrBlank()) return res.data!!
        return randomSyncId()
    }

    /** For use inside a transaction, which must not suspend. */
    private fun randomSyncId(): String =
        (UUID.randomUUID().toString() + UUID.randomUUID().toString()).replace("-", "").take(48).lowercase()
}
