package com.markio520.cloudymusic.data

import android.content.Context
import android.net.Uri
import android.os.Build
import com.markio520.cloudymusic.core.AccountProfile
import com.markio520.cloudymusic.core.ApprovalPollOutcome
import com.markio520.cloudymusic.core.ApprovalRequestInfo
import com.markio520.cloudymusic.core.AuthorizedDevice
import com.markio520.cloudymusic.core.CloudChange
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.core.CloudyCore
import com.markio520.cloudymusic.core.CoreResult
import com.markio520.cloudymusic.core.DevicePairingInvite
import com.markio520.cloudymusic.core.PairOutcome
import com.markio520.cloudymusic.core.PlaylistImportPreview
import com.markio520.cloudymusic.core.RemoteTrack
import com.markio520.cloudymusic.core.ResolvedStream
import com.markio520.cloudymusic.core.SourcePackPreview
import com.markio520.cloudymusic.data.local.CloudyDatabase
import com.markio520.cloudymusic.data.local.LocalAudioScanner
import com.markio520.cloudymusic.data.security.SecureCredentialStore
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.model.InstalledSourcePack
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.SyncConflictNotice
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import java.util.UUID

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

    fun getSwipeDownNextTrack(): Boolean = db.getState("swipe_down_next", "true") != "false"

    fun setSwipeDownNextTrack(enabled: Boolean) = db.putState("swipe_down_next", enabled.toString())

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

    fun clearSearchHistory() = db.putState("search_history", "")

    // --- Local Library ---

    suspend fun scanLocalMusic(): List<TrackItem> = withContext(Dispatchers.IO) {
        val scanned = LocalAudioScanner.scanMediaStore(context)
        if (scanned.isNotEmpty()) {
            db.upsertTracks(scanned)
        }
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
        if (imported.isNotEmpty()) db.upsertTracks(imported)
        imported
    }

    suspend fun importSafFolder(treeUri: Uri): List<TrackItem> = withContext(Dispatchers.IO) {
        runCatching {
            context.contentResolver.takePersistableUriPermission(
                treeUri,
                android.content.Intent.FLAG_GRANT_READ_URI_PERMISSION,
            )
        }
        val imported = LocalAudioScanner.importSafFolder(context, treeUri)
        if (imported.isNotEmpty()) db.upsertTracks(imported)
        imported
    }

    suspend fun getLocalTracks(): List<TrackItem> = withContext(Dispatchers.IO) { db.getAllLocalTracks() }
    suspend fun getAllTracks(): List<TrackItem> = withContext(Dispatchers.IO) { db.getAllTracks() }
    suspend fun getFavoriteKeys(): Set<String> = withContext(Dispatchers.IO) { db.getFavoriteKeys() }
    suspend fun getFavoriteTracks(): List<TrackItem> = withContext(Dispatchers.IO) { db.getFavoriteTracks() }
    suspend fun getRecentTracks(): List<TrackItem> = withContext(Dispatchers.IO) { db.getRecentTracks() }
    suspend fun getPlaylists(): List<PlaylistItem> = withContext(Dispatchers.IO) { db.getPlaylists() }
    suspend fun getPlaylistTracks(playlistId: String): List<TrackItem> = withContext(Dispatchers.IO) { db.getPlaylistTracks(playlistId) }

    suspend fun recordRecentPlay(identityKey: String) = withContext(Dispatchers.IO) {
        db.recordRecentPlay(identityKey)
    }

    suspend fun upsertTrack(track: TrackItem) = withContext(Dispatchers.IO) {
        db.upsertTracks(listOf(track))
    }

    suspend fun toggleFavorite(track: TrackItem): Boolean = withContext(Dispatchers.IO) {
        db.upsertTracks(listOf(track))
        val isLiked = track.identityKey in db.getFavoriteKeys()
        val nextLiked = !isLiked
        db.setFavorite(track.identityKey, nextLiked)
        if (!track.isLocal || track.sourceKey.isNotBlank()) {
            val opId = generateSyncId()
            db.enqueueSyncOp(
                CloudChange(
                    id = opId,
                    kind = if (nextLiked) "add" else "remove",
                    list = "likes",
                    song = track.toCloudSong(),
                ),
            )
        }
        nextLiked
    }

    suspend fun createPlaylist(name: String): PlaylistItem = withContext(Dispatchers.IO) {
        val id = generateSyncId()
        val clean = name.trim().ifBlank { "新建歌单" }
        db.upsertPlaylist(id, clean)
        db.enqueueSyncOp(CloudChange(id = generateSyncId(), kind = "create", list = id, name = clean))
        PlaylistItem(id = id, name = clean)
    }

    suspend fun renamePlaylist(id: String, newName: String) = withContext(Dispatchers.IO) {
        val clean = newName.trim()
        if (clean.isEmpty()) return@withContext
        db.renamePlaylist(id, clean)
        db.enqueueSyncOp(CloudChange(id = generateSyncId(), kind = "rename", list = id, name = clean))
    }

    suspend fun deletePlaylist(id: String) = withContext(Dispatchers.IO) {
        db.deletePlaylist(id)
        db.enqueueSyncOp(CloudChange(id = generateSyncId(), kind = "delete", list = id))
    }

    suspend fun addTrackToPlaylist(playlistId: String, track: TrackItem) = withContext(Dispatchers.IO) {
        db.upsertTracks(listOf(track))
        db.addTrackToPlaylist(playlistId, track.identityKey)
        db.enqueueSyncOp(
            CloudChange(
                id = generateSyncId(),
                kind = "add",
                list = playlistId,
                song = track.toCloudSong(),
            ),
        )
    }

    suspend fun removeTrackFromPlaylist(playlistId: String, track: TrackItem) = withContext(Dispatchers.IO) {
        db.removeTrackFromPlaylist(playlistId, track.identityKey)
        db.enqueueSyncOp(
            CloudChange(
                id = generateSyncId(),
                kind = "remove",
                list = playlistId,
                song = track.toCloudSong(),
            ),
        )
    }

    suspend fun reorderPlaylistTracks(playlistId: String, orderedKeys: List<String>) = withContext(Dispatchers.IO) {
        db.reorderPlaylistTracks(playlistId, orderedKeys)
    }

    // --- Playlist Import (via Go shared core) ---

    suspend fun previewPlaylistImport(input: String, name: String): CoreResult<PlaylistImportPreview> =
        CloudyCore.parsePlaylistImport(input, name)

    suspend fun commitPlaylistImport(preview: PlaylistImportPreview): PlaylistItem = withContext(Dispatchers.IO) {
        val pl = createPlaylist(preview.name.ifBlank { "导入歌单" })
        val localTracks = db.getAllTracks()
        for (entry in preview.entries) {
            if (entry.title.isBlank()) continue
            val matched = localTracks.firstOrNull {
                it.title.equals(entry.title, ignoreCase = true) &&
                    (entry.artists.isEmpty() || entry.artists.any { a -> it.artist.contains(a, ignoreCase = true) })
            }
            val track = matched ?: TrackItem(
                identityKey = "import:${entry.sourceId.ifBlank { "ext" }}:${entry.sourceKey.ifBlank { "${entry.pos}-${entry.title.hashCode()}" }}",
                title = entry.title,
                artist = entry.artists.joinToString(" / ").ifBlank { "未知艺术家" },
                album = entry.album,
                durationMs = entry.durationMs,
                sourceId = entry.sourceId.ifBlank { "import" },
                sourceKey = entry.sourceKey.ifBlank { "imp-${entry.pos}-${entry.title.hashCode()}" },
            )
            addTrackToPlaylist(pl.id, track)
        }
        pl.copy(trackCount = preview.entries.size)
    }

    // --- Playback Snapshot ---

    fun savePlaybackSnapshot(queueKeys: List<String>, index: Int, positionMs: Long, mode: PlayMode) {
        db.savePlaybackSnapshot(queueKeys, index, positionMs, mode)
    }

    suspend fun loadPlaybackSnapshot(): PlaybackSnapshot? = withContext(Dispatchers.IO) {
        val raw = db.getState("last_queue", "")
        if (raw.isBlank()) return@withContext null
        val keys = raw.lines().filter { it.isNotBlank() }
        val tracks = keys.mapNotNull { db.getTrack(it) }
        if (tracks.isEmpty()) return@withContext null
        val idx = (db.getState("last_index", "0").toIntOrNull() ?: 0).coerceIn(0, tracks.lastIndex)
        val pos = db.getState("last_pos_ms", "0").toLongOrNull() ?: 0L
        val mode = runCatching { PlayMode.valueOf(db.getState("last_play_mode", PlayMode.SEQUENTIAL.name)) }
            .getOrDefault(PlayMode.SEQUENTIAL)
        PlaybackSnapshot(tracks, idx, pos, mode)
    }

    // --- Private Cloud & Family Auth ---

    fun loadSavedCloudDevice(): CloudDevice? = creds.loadDevice()

    fun saveCloudDevice(device: CloudDevice) {
        creds.saveDevice(device)
    }

    fun clearCloudDeviceLocal() {
        creds.clearDevice()
        db.setSyncCursor(0L)
    }

    suspend fun pairWithCloud(invite: String, deviceName: String = defaultDeviceName()): CoreResult<PairOutcome> {
        val res = CloudyCore.pair(invite, deviceName)
        val outcome = res.data
        if (res.ok && outcome != null) {
            creds.saveDevice(outcome.device)
            db.setSyncCursor(0L)
        }
        return res
    }

    suspend fun loginWithPassword(
        base: String,
        username: String,
        password: String,
        deviceName: String = defaultDeviceName(),
    ): CoreResult<CloudDevice> {
        val res = CloudyCore.login(base, username, password, deviceName)
        val device = res.data
        if (res.ok && device != null) {
            creds.saveDevice(device)
            db.setSyncCursor(0L)
        }
        return res
    }

    suspend fun pollPendingApproval(base: String, pollToken: String): CoreResult<ApprovalPollOutcome> {
        val res = CloudyCore.pollApproval(base, pollToken)
        val data = res.data
        if (res.ok && data != null && data.status == "approved" && data.token.isNotBlank() && data.library.isNotBlank()) {
            creds.saveDevice(CloudDevice(base = base.trimEnd('/'), token = data.token, library = data.library))
            db.setSyncCursor(0L)
        }
        return res
    }

    suspend fun fetchAccountProfile(): CoreResult<AccountProfile> {
        val dev = creds.loadDevice() ?: return CoreResult(false, error = "尚未连接私人云")
        return CloudyCore.accountInfo(dev)
    }

    suspend fun fetchMyDevices(): CoreResult<List<AuthorizedDevice>> {
        val dev = creds.loadDevice() ?: return CoreResult(false, error = "尚未连接私人云")
        return CloudyCore.myDevices(dev)
    }

    suspend fun updateNickname(nickname: String): CoreResult<Boolean> {
        val dev = creds.loadDevice() ?: return CoreResult(false, error = "尚未连接私人云")
        return CloudyCore.updateNickname(dev, nickname)
    }

    suspend fun setInitialPassword(username: String, password: String, nickname: String = ""): CoreResult<Boolean> {
        val dev = creds.loadDevice() ?: return CoreResult(false, error = "尚未连接私人云")
        return CloudyCore.setInitialPassword(dev, username, password, nickname)
    }

    suspend fun changePassword(currentPassword: String, newPassword: String): CoreResult<Boolean> {
        val dev = creds.loadDevice() ?: return CoreResult(false, error = "尚未连接私人云")
        return CloudyCore.changePassword(dev, currentPassword, newPassword)
    }

    suspend fun resetPasswordWithCode(base: String, username: String, code: String, newPassword: String): CoreResult<Boolean> =
        CloudyCore.resetPasswordWithCode(base, username, code, newPassword)

    suspend fun renameDevice(hash: String, name: String): CoreResult<Boolean> {
        val dev = creds.loadDevice() ?: return CoreResult(false, error = "尚未连接私人云")
        return CloudyCore.renameDevice(dev, hash, name)
    }

    suspend fun removeDevice(hash: String): CoreResult<Boolean> {
        val dev = creds.loadDevice() ?: return CoreResult(false, error = "尚未连接私人云")
        return CloudyCore.removeDevice(dev, hash)
    }

    suspend fun createDeviceInvite(): CoreResult<DevicePairingInvite> {
        val dev = creds.loadDevice() ?: return CoreResult(false, error = "尚未连接私人云")
        return CloudyCore.inviteDevice(dev)
    }

    suspend fun resolveDeviceApproval(approvalId: String, approve: Boolean): CoreResult<Boolean> {
        val dev = creds.loadDevice() ?: return CoreResult(false, error = "尚未连接私人云")
        return CloudyCore.resolveApproval(dev, approvalId, approve)
    }

    suspend fun requestQuotaIncrease(requestedLimit: Int, reason: String): CoreResult<ApprovalRequestInfo> {
        val dev = creds.loadDevice() ?: return CoreResult(false, error = "尚未连接私人云")
        return CloudyCore.requestQuotaIncrease(dev, requestedLimit, reason)
    }

    suspend fun requestQuotaWithLogin(
        base: String,
        username: String,
        password: String,
        requestedLimit: Int,
        reason: String,
    ): CoreResult<ApprovalRequestInfo> =
        CloudyCore.requestQuotaWithLogin(base, username, password, requestedLimit, reason)

    suspend fun logoutCloud(): CoreResult<Boolean> {
        val dev = creds.loadDevice() ?: return CoreResult(true, data = true)
        val res = CloudyCore.logout(dev)
        clearCloudDeviceLocal()
        return res
    }

    suspend fun syncWithCloud(): CoreResult<SyncSummary> = withContext(Dispatchers.IO) {
        val dev = creds.loadDevice() ?: return@withContext CoreResult(false, error = "尚未连接私人云")
        val pending = db.getPendingSyncOps()
        var cursor = db.getSyncCursor()
        var pushed = 0
        var pulled = 0
        var conflicts = 0
        val pendingListTargets = pending.map { it.list }.toSet()

        // Push pending ops in first batch, then drain remaining remote pages.
        var toSend = pending
        while (true) {
            val res = CloudyCore.exchange(dev, cursor, toSend)
            val batch = res.data
            if (!res.ok || batch == null) {
                return@withContext CoreResult(false, error = res.error, code = res.code)
            }
            if (toSend.isNotEmpty()) {
                db.clearPendingSyncOps(toSend.map { it.id })
                pushed += toSend.size
                toSend = emptyList()
            }
            for (ch in batch.changes) {
                if (ch.list in pendingListTargets && (ch.kind == "rename" || ch.kind == "delete")) {
                    conflicts++
                    db.addConflictNotice(
                        summary = "歌单同步修订冲突已自动合并",
                        detail = "远端设备对歌单 ${ch.name.ifBlank { ch.list.take(8) }} 执行了 ${ch.kind}，已保留最新远端修订。",
                    )
                }
                applyRemoteChange(ch)
                pulled++
            }
            cursor = batch.after
            db.setSyncCursor(cursor)
            if (batch.changes.size < 100) break
        }
        db.putState("last_sync_at", System.currentTimeMillis().toString())
        CoreResult(true, data = SyncSummary(pushed, pulled, conflicts, cursor))
    }

    private fun applyRemoteChange(ch: CloudChange) {
        when (ch.kind) {
            "create" -> db.upsertPlaylist(ch.list, ch.name.ifBlank { "云端歌单" })
            "rename" -> db.renamePlaylist(ch.list, ch.name.ifBlank { "云端歌单" })
            "delete" -> db.deletePlaylist(ch.list)
            "add" -> {
                val s = ch.song ?: return
                val idKey = "src:${s.source.length}:${s.source}:${s.key}"
                if (db.getTrack(idKey) == null) {
                    db.upsertTracks(
                        listOf(
                            TrackItem(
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
                val idKey = "src:${s.source.length}:${s.source}:${s.key}"
                if (ch.list == "likes") {
                    db.setFavorite(idKey, false)
                } else {
                    db.removeTrackFromPlaylist(ch.list, idKey)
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
            name = preview.sourceNames.firstOrNull() ?: preview.id,
            version = preview.version,
            origin = preview.origin,
            fingerprint = preview.fingerprint,
            subscription = preview.subscription,
            sourcesJson = preview.sourcesJson,
            enabled = true,
        )
        db.upsertSourcePack(pack)
        pack
    }

    suspend fun getSourcePacks(): List<InstalledSourcePack> = withContext(Dispatchers.IO) { db.getSourcePacks() }
    suspend fun setSourcePackEnabled(id: String, enabled: Boolean) = withContext(Dispatchers.IO) { db.setSourcePackEnabled(id, enabled) }
    suspend fun deleteSourcePack(id: String) = withContext(Dispatchers.IO) { db.deleteSourcePack(id) }

    private fun enabledSourcesJson(): String {
        val enabledPacks = db.getSourcePacks().filter { it.enabled }
        val combined = JSONArray()
        for (p in enabledPacks) {
            runCatching {
                val arr = JSONArray(p.sourcesJson)
                for (i in 0 until arr.length()) combined.put(arr.get(i))
            }
        }
        return combined.toString()
    }

    suspend fun searchDeclarativeSources(query: String): CoreResult<List<RemoteTrack>> = withContext(Dispatchers.IO) {
        val sourcesJson = enabledSourcesJson()
        if (sourcesJson == "[]") {
            return@withContext CoreResult(false, error = "请先在「音源」中导入并启用至少一个声明式音源包")
        }
        CloudyCore.searchDeclarativeSources(query, sourcesJson)
    }

    suspend fun resolveDeclarativeTrack(track: TrackItem): ResolvedStream? = withContext(Dispatchers.IO) {
        val sourcesJson = enabledSourcesJson()
        if (sourcesJson == "[]" || track.rawSourceJson.isBlank()) return@withContext null
        val res = CloudyCore.resolveDeclarativeStream(track.rawSourceJson, sourcesJson)
        if (res.ok) res.data else null
    }

    suspend fun fetchDeclarativeLyrics(track: TrackItem): String? = withContext(Dispatchers.IO) {
        val sourcesJson = enabledSourcesJson()
        if (sourcesJson == "[]" || track.rawSourceJson.isBlank()) return@withContext null
        val res = CloudyCore.fetchDeclarativeLyrics(track.rawSourceJson, sourcesJson)
        if (res.ok) res.data else null
    }

    private suspend fun generateSyncId(): String {
        val res = CloudyCore.newCloudId()
        if (res.ok && !res.data.isNullOrBlank()) return res.data!!
        val raw = (UUID.randomUUID().toString() + UUID.randomUUID().toString()).replace("-", "")
        return raw.take(48).lowercase()
    }
}
