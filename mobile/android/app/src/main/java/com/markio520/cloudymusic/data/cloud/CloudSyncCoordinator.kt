package com.markio520.cloudymusic.data.cloud

import com.markio520.cloudymusic.core.CloudExtraUploadItem
import com.markio520.cloudymusic.core.CloudProfile
import com.markio520.cloudymusic.core.CloudProfileChild
import com.markio520.cloudymusic.core.CloudProfilePreferences
import com.markio520.cloudymusic.core.CloudProfileSource
import com.markio520.cloudymusic.core.CloudProgressExtra
import com.markio520.cloudymusic.core.CloudQueueExtra
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.data.local.CloudyDatabase
import com.markio520.cloudymusic.data.local.KeyValueStore
import com.markio520.cloudymusic.data.local.asKeyValueStore
import com.markio520.cloudymusic.model.InstalledSourcePack
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import java.nio.file.Files
import java.nio.file.StandardCopyOption
import java.util.Locale
import kotlin.math.abs
import org.json.JSONArray
import org.json.JSONObject

// =============================================================================
// C01: Sync Scope Preferences (Privacy-First Defaults)
// =============================================================================

data class CloudSyncScopePrefs(
    val syncFavorites: Boolean = true,
    val syncPlaylists: Boolean = true,
    val syncPlaylistOrder: Boolean = true,
    val syncHistory: Boolean = false,
    val syncProgress: Boolean = false,
    val syncQueue: Boolean = false,
    val syncLyricOffsets: Boolean = false,
    val syncSources: Boolean = false,
    val syncPreferences: Boolean = false,
    val autoSyncEnabled: Boolean = true,
    val wifiOnlySync: Boolean = false,
) {
    fun hasAnyExtrasEnabled(): Boolean =
        syncHistory || syncProgress || syncQueue || syncLyricOffsets

    fun hasAnyProfileEnabled(): Boolean =
        syncSources || syncPreferences

    fun toJson(): JSONObject = JSONObject().apply {
        put("syncFavorites", syncFavorites)
        put("syncPlaylists", syncPlaylists)
        put("syncPlaylistOrder", syncPlaylistOrder)
        put("syncHistory", syncHistory)
        put("syncProgress", syncProgress)
        put("syncQueue", syncQueue)
        put("syncLyricOffsets", syncLyricOffsets)
        put("syncSources", syncSources)
        put("syncPreferences", syncPreferences)
        put("autoSyncEnabled", autoSyncEnabled)
        put("wifiOnlySync", wifiOnlySync)
    }

    companion object {
        fun fromJson(obj: JSONObject?): CloudSyncScopePrefs {
            if (obj == null) return CloudSyncScopePrefs()
            return CloudSyncScopePrefs(
                syncFavorites = obj.optBoolean("syncFavorites", true),
                syncPlaylists = obj.optBoolean("syncPlaylists", true),
                syncPlaylistOrder = obj.optBoolean("syncPlaylistOrder", true),
                syncHistory = obj.optBoolean("syncHistory", false),
                syncProgress = obj.optBoolean("syncProgress", false),
                syncQueue = obj.optBoolean("syncQueue", false),
                syncLyricOffsets = obj.optBoolean("syncLyricOffsets", false),
                syncSources = obj.optBoolean("syncSources", false),
                syncPreferences = obj.optBoolean("syncPreferences", false),
                autoSyncEnabled = obj.optBoolean("autoSyncEnabled", true),
                wifiOnlySync = obj.optBoolean("wifiOnlySync", false),
            )
        }
    }
}

// =============================================================================
// C02: First-Connect Merge Preview & Local Restore Point
// =============================================================================

data class FirstConnectPreview(
    val localFavoritesCount: Int,
    val cloudFavoritesCount: Int,
    val localPlaylistsCount: Int,
    val cloudPlaylistsCount: Int,
    val localTracksCount: Int = 0,
    val cloudHistoryCount: Int = 0,
    val hasCloudProgress: Boolean = false,
    val hasCloudProfile: Boolean = false,
    val selectedScope: CloudSyncScopePrefs = CloudSyncScopePrefs(),
    val mergeHint: String = DEFAULT_MERGE_HINT,
    val restorePointPath: String? = null,
) {
    companion object {
        const val DEFAULT_MERGE_HINT =
            "首次连接将按勾选范围安全合并本机与云端数据，不会删除未勾选项目；确认前会自动在本地创建恢复点。"
    }
}

// =============================================================================
// C03: Auto Sync Status, Exponential Backoff
// =============================================================================

data class AutoSyncStatus(
    val lastSyncAtMs: Long = 0L,
    val pendingCount: Int = 0,
    val consecutiveFailures: Int = 0,
    val nextRetryAtMs: Long = 0L,
    val lastError: String = "",
    val recoveryHint: String = "",
    val errorCode: String = "",
) {
    /** The cloud went back to an older backup, only starting over helps. */
    val needsRestart: Boolean get() = errorCode == "cursor_rollback"
    /** Trying again changes nothing, the user has to do something first. */
    val isStopped: Boolean get() = errorCode in USER_ACTION_CODES
    val hasError: Boolean get() = lastError.isNotBlank() || consecutiveFailures > 0

    fun toJson(): JSONObject = JSONObject().apply {
        put("lastSyncAtMs", lastSyncAtMs)
        put("pendingCount", pendingCount)
        put("consecutiveFailures", consecutiveFailures)
        put("nextRetryAtMs", nextRetryAtMs)
        put("lastError", lastError)
        put("recoveryHint", recoveryHint)
        put("errorCode", errorCode)
    }

    companion object {
        private val USER_ACTION_CODES = setOf(
            "cursor_rollback", "unauthorized", "credential_error", "account_denied", "account_unsupported", "unsupported", "preview_required",
        )

        fun fromJson(obj: JSONObject?): AutoSyncStatus {
            if (obj == null) return AutoSyncStatus()
            return AutoSyncStatus(
                lastSyncAtMs = obj.optLong("lastSyncAtMs", 0L),
                pendingCount = obj.optInt("pendingCount", 0),
                consecutiveFailures = obj.optInt("consecutiveFailures", 0),
                nextRetryAtMs = obj.optLong("nextRetryAtMs", 0L),
                lastError = obj.optString("lastError", ""),
                recoveryHint = obj.optString("recoveryHint", ""),
                errorCode = obj.optString("errorCode", ""),
            )
        }
    }
}

// =============================================================================
// C04: Cross-Device Continuation (Safe Metadata Only, Never Auto-Hijacks)
// =============================================================================

data class RemoteContinuationInfo(
    val song: CloudSong,
    val positionMs: Long,
    val updatedAtMs: Long,
    val deviceName: String,
    val queueSongs: List<CloudSong>,
    val queueIndex: Int,
    val matchedLocalTrack: TrackItem?,
) {
    /** True when the remote song is not present in the local library and requires user rematch. */
    val needsRematch: Boolean get() = matchedLocalTrack == null

    /** Hard safety invariant: remote continuation never auto-wakes or hijacks local playback. */
    val autoStartPlayback: Boolean get() = false
}

// =============================================================================
// C05: Sync Conflict Copy Management
// =============================================================================

data class ConflictCopyRecord(
    val id: String,
    val title: String,
    val summary: String,
    val detail: String,
    val playlistId: String,
    val localSnapshotJson: String,
    val remoteSnapshotJson: String,
    val createdAtMs: Long,
    val resolved: Boolean = false,
) {
    fun toJson(): JSONObject = JSONObject().apply {
        put("id", id)
        put("title", title)
        put("summary", summary)
        put("detail", detail)
        put("playlistId", playlistId)
        put("localSnapshotJson", localSnapshotJson)
        put("remoteSnapshotJson", remoteSnapshotJson)
        put("createdAtMs", createdAtMs)
        put("resolved", resolved)
    }

    companion object {
        fun fromJson(obj: JSONObject): ConflictCopyRecord = ConflictCopyRecord(
            id = obj.optString("id", ""),
            title = obj.optString("title", ""),
            summary = obj.optString("summary", ""),
            detail = obj.optString("detail", ""),
            playlistId = obj.optString("playlistId", ""),
            localSnapshotJson = obj.optString("localSnapshotJson", "{}"),
            remoteSnapshotJson = obj.optString("remoteSnapshotJson", "{}"),
            createdAtMs = obj.optLong("createdAtMs", 0L),
            resolved = obj.optBoolean("resolved", false),
        )
    }
}

// =============================================================================
// C06: Personal Backup & Restore (Strictly Credential-Free & Path-Free)
// =============================================================================

data class PortableSourceRef(
    val id: String,
    val fingerprint: String,
    val enabled: Boolean,
    val children: List<CloudProfileChild> = emptyList(),
)

data class PersonalBackupPreferences(
    val appearance: String = "SYSTEM",
    val accentPreset: String = "CLASSIC_RED",
    val accentCustom: Long = 0L,
    val surfaceMaterial: String = "LIQUID",
    val stageStyle: String = "SCENE",
    val audioQuality: String = "LOSSLESS_FIRST",
    val swipeToSkip: Boolean = true,
    val lyricTrans: Boolean = true,
    val fadeOnPlayPause: Boolean = true,
    val lyricDisplayMode: String = "",
) {
    fun toJson(): JSONObject = JSONObject().apply {
        put("appearance", appearance)
        put("accentPreset", accentPreset)
        put("accentCustom", accentCustom)
        put("surfaceMaterial", surfaceMaterial)
        put("stageStyle", stageStyle)
        put("audioQuality", audioQuality)
        put("swipeToSkip", swipeToSkip)
        put("lyricTrans", lyricTrans)
        put("fadeOnPlayPause", fadeOnPlayPause)
        put("lyricDisplayMode", lyricDisplayMode)
    }

    fun toCloudProfilePreferences(): CloudProfilePreferences = CloudProfilePreferences(
        appearance = appearance.lowercase(Locale.ROOT).takeIf { it in setOf("system", "light", "dark") } ?: "system",
        motion = "",
        liquidGlass = surfaceMaterial == SurfaceMaterial.LIQUID.name,
        glassPanels = surfaceMaterial != SurfaceMaterial.SOLID.name,
        lyricTrans = lyricTrans,
        lyricDisplayMode = lyricDisplayMode.lowercase(Locale.ROOT),
        // What a phone does not have starts as on a new computer.
        sidebarGlass = true,
        mainGlass = true,
        lyricBlur = true,
    )

    /** These settings with those the cloud has too taken from there. */
    internal fun withCloud(cloud: CloudProfilePreferences) = copy(
        appearance = cloud.appearance.uppercase(Locale.ROOT).ifBlank { appearance },
        surfaceMaterial = when {
            cloud.liquidGlass -> SurfaceMaterial.LIQUID
            cloud.glassPanels -> SurfaceMaterial.FROSTED
            else -> SurfaceMaterial.SOLID
        }.name,
        lyricTrans = cloud.lyricTrans,
        lyricDisplayMode = cloud.lyricDisplayMode.uppercase(Locale.ROOT),
    )

    companion object {
        fun fromJson(obj: JSONObject?): PersonalBackupPreferences {
            if (obj == null) return PersonalBackupPreferences()
            return PersonalBackupPreferences(
                appearance = obj.optString("appearance", "SYSTEM"),
                accentPreset = obj.optString("accentPreset", "CLASSIC_RED"),
                accentCustom = obj.optLong("accentCustom"),
                surfaceMaterial = obj.optString("surfaceMaterial", "LIQUID"),
                stageStyle = obj.optString("stageStyle", "SCENE"),
                audioQuality = obj.optString("audioQuality", "LOSSLESS_FIRST"),
                swipeToSkip = obj.optBoolean("swipeToSkip", true),
                lyricTrans = obj.optBoolean("lyricTrans", true),
                fadeOnPlayPause = obj.optBoolean("fadeOnPlayPause", true),
                lyricDisplayMode = obj.optString("lyricDisplayMode", ""),
            )
        }
    }
}

/** Favorites ([LIKES]) or one playlist, the songs in their order as the cloud knows them. */
data class BackupList(
    val id: String,
    val name: String,
    val description: String = "",
    val pinnedAt: Long = 0L,
    val songs: List<CloudSong> = emptyList(),
) {
    fun toJson(): JSONObject = JSONObject().put("id", id).put("name", name).put("description", description)
        .put("pinnedAt", pinnedAt).put("songs", JSONArray(songs.map(CloudSyncCoordinator::cloudSongToJson)))

    companion object {
        fun fromJson(obj: JSONObject): BackupList {
            val songs = obj.getJSONArray("songs")
            return BackupList(
                obj.getString("id"), obj.getString("name"), obj.optString("description"), obj.optLong("pinnedAt"),
                List(songs.length()) { i ->
                    songs.getJSONObject(i).let {
                        CloudSong(it.getString("source"), it.getString("key"), it.optString("title"), it.optString("artist"),
                            it.optString("album"), it.optLong("duration"))
                    }
                },
            )
        }
    }
}

data class PersonalBackupSnapshot(
    val schemaVersion: Int = CloudSyncCoordinator.BACKUP_SCHEMA_VERSION,
    val createdAtMs: Long,
    val deviceName: String = "",
    val preferences: PersonalBackupPreferences = PersonalBackupPreferences(),
    val syncScope: CloudSyncScopePrefs = CloudSyncScopePrefs(),
    val portableSources: List<PortableSourceRef> = emptyList(),
    /** Null in snapshots of the settings alone. */
    val library: List<BackupList>? = null,
) {
    val favoritesCount get() = library?.firstOrNull { it.id == LIKES }?.songs.orEmpty().size
    val playlistsCount get() = library.orEmpty().count { it.id != LIKES }
}

data class BackupCleanValidation(
    val isClean: Boolean,
    val violations: List<String> = emptyList(),
)

data class LocalBackupEntry(
    val fileName: String,
    val filePath: String,
    val createdAtMs: Long,
    val sizeBytes: Long,
    val label: String,
    val schemaVersion: Int,
)

data class BackupRestoreScope(
    val restorePreferences: Boolean = true,
    val restoreSyncScope: Boolean = true,
    val restoreSources: Boolean = true,
    val restoreLibrary: Boolean = true,
) {
    fun hasAnySelected(): Boolean = restorePreferences || restoreSyncScope || restoreSources || restoreLibrary

    /** An empty user playlist is meaningful. An empty favorites list has nothing to merge. */
    internal fun availableIn(backup: PersonalBackupSnapshot): BackupRestoreScope = copy(
        restoreSources = restoreSources && backup.portableSources.isNotEmpty(),
        restoreLibrary = restoreLibrary && backup.library.orEmpty().any { it.id != LIKES || it.songs.isNotEmpty() },
    )
}

data class RestoreResult(
    val ok: Boolean,
    val rollbackFile: File? = null,
    /** The parsed source of the restore. Membership in this snapshot does not imply the field was selected. */
    val restoredSnapshot: PersonalBackupSnapshot? = null,
    val error: String = "",
    val skippedSources: Int = 0,
)

// =============================================================================
// CloudSyncCoordinator
// =============================================================================

object CloudSyncCoordinator {

    const val BACKUP_SCHEMA_VERSION = 1
    const val KEY_SYNC_SCOPE_PREFS = "cloud_sync_scope_prefs_json"
    const val KEY_AUTO_SYNC_STATUS = "cloud_auto_sync_status_json"
    const val KEY_CONFLICT_COPIES = "cloud_sync_conflict_copies_json"
    const val KEY_FIRST_CONNECT_CONFIRMED = "cloud_first_connect_confirmed"

    internal const val BACKUPS_DIR_NAME = "backups"
    internal const val LOCAL_BACKUP_LIMIT = 10
    private const val MAX_IMPORT_BYTES = 16 * 1024 * 1024
    private const val CONFLICTS_DIR_NAME = "conflicts"
    private const val BACKOFF_BASE_MS = 5_000L
    private const val BACKOFF_MAX_MS = 30L * 60L * 1_000L
    private const val RECONNECT_DELAY_MS = 3_000L
    private const val DURATION_MATCH_TOLERANCE_MS = 3_000L

    private val libraryNameKeys = setOf("name", "description", "title", "artist", "album")

    private val forbiddenBackupKeyTokens = listOf(
        "token",
        "secret",
        "password",
        "passwd",
        "pwd",
        "cookie",
        "authorization",
        "apikey",
        "api_key",
        "privatekey",
        "private_key",
        "credential",
        "sessionid",
        "session_id",
        "localpath",
        "local_path",
        "filepath",
        "file_path",
        "rawuri",
        "raw_uri",
    )

    private val windowsAbsolutePathRegex = Regex("""[A-Za-z]:[/\\]""")
    private val unixAbsolutePathRegex = Regex("""(^|[\s"'=])/(storage|sdcard|data|mnt|Users|home|var|etc)/""")
    private val uriSchemeRegex = Regex("""(?i)\b(file|content|http|https)://""")
    private val credentialPatternRegex = Regex(
        """(?i)(bearer\s+[A-Za-z0-9._\-+/=]+|set-cookie\s*:|[?&](token|access_token|auth|sig|signature|key|password|secret)=[^&\s"']+|://[^/\s:@]+:[^/\s@]+@)""",
    )

    // -------------------------------------------------------------------------
    // C01: Load / Save Sync Scope Prefs
    // -------------------------------------------------------------------------

    fun loadScopePrefs(db: CloudyDatabase): CloudSyncScopePrefs =
        loadScopePrefs(db.asKeyValueStore())

    private fun storedScope(store: KeyValueStore): CloudSyncScopePrefs? {
        val raw = store.get(KEY_SYNC_SCOPE_PREFS, "").trim()
        if (raw.isEmpty()) return null
        return runCatching { checkedScope(JSONObject(raw)) }.getOrNull()
    }

    // Never treat an unreadable consent record as permission to enable automatic uploads.
    private fun checkedScope(obj: JSONObject): CloudSyncScopePrefs {
        require(CloudSyncScopePrefs().toJson().keys().asSequence().all { obj.opt(it) is Boolean }) {
            "同步范围不完整，请重新确认"
        }
        return CloudSyncScopePrefs.fromJson(obj)
    }

    fun loadScopePrefs(store: KeyValueStore): CloudSyncScopePrefs =
        storedScope(store) ?: if (hasConsent(store)) CloudSyncScopePrefs(
            syncFavorites = false, syncPlaylists = false, syncPlaylistOrder = false, autoSyncEnabled = false,
        ) else CloudSyncScopePrefs()

    fun saveScopePrefs(db: CloudyDatabase, prefs: CloudSyncScopePrefs) =
        saveScopePrefs(db.asKeyValueStore(), prefs)

    fun saveScopePrefs(store: KeyValueStore, prefs: CloudSyncScopePrefs) {
        store.put(KEY_SYNC_SCOPE_PREFS, prefs.toJson().toString())
    }

    private fun hasConsent(store: KeyValueStore): Boolean =
        store.get(KEY_FIRST_CONNECT_CONFIRMED, "false").equals("true", ignoreCase = true)

    fun isFirstConnectConfirmed(store: KeyValueStore): Boolean = hasConsent(store) && storedScope(store) != null

    fun markFirstConnectConfirmed(store: KeyValueStore, confirmed: Boolean = true) {
        store.put(KEY_FIRST_CONNECT_CONFIRMED, confirmed.toString())
    }

    // -------------------------------------------------------------------------
    // C02: First-Connect Preview & Local Restore Point
    // -------------------------------------------------------------------------

    fun buildFirstConnectPreview(
        localFavoritesCount: Int,
        cloudFavoritesCount: Int,
        localPlaylistsCount: Int,
        cloudPlaylistsCount: Int,
        localTracksCount: Int = 0,
        cloudHistoryCount: Int = 0,
        hasCloudProgress: Boolean = false,
        hasCloudProfile: Boolean = false,
        initialScope: CloudSyncScopePrefs = CloudSyncScopePrefs(),
    ): FirstConnectPreview = FirstConnectPreview(
        localFavoritesCount = localFavoritesCount.coerceAtLeast(0),
        cloudFavoritesCount = cloudFavoritesCount.coerceAtLeast(0),
        localPlaylistsCount = localPlaylistsCount.coerceAtLeast(0),
        cloudPlaylistsCount = cloudPlaylistsCount.coerceAtLeast(0),
        localTracksCount = localTracksCount.coerceAtLeast(0),
        cloudHistoryCount = cloudHistoryCount.coerceAtLeast(0),
        hasCloudProgress = hasCloudProgress,
        hasCloudProfile = hasCloudProfile,
        selectedScope = initialScope,
        mergeHint = FirstConnectPreview.DEFAULT_MERGE_HINT,
    )

    fun createLocalRestorePoint(
        filesDir: File,
        snapshotJson: String,
        label: String = "pre_merge",
        nowMs: Long = System.currentTimeMillis(),
    ): File {
        val backupsDir = ensureBackupsDir(filesDir)
        val safeLabel = sanitizeFileLabel(label).ifBlank { "restore_point" }
        return writeLocalBackup(backupsDir, "restore_${safeLabel}_$nowMs", snapshotJson)
    }

    // -------------------------------------------------------------------------
    // C03: Auto Sync Status & Exponential Backoff
    // -------------------------------------------------------------------------

    fun loadAutoSyncStatus(db: CloudyDatabase): AutoSyncStatus =
        loadAutoSyncStatus(db.asKeyValueStore())

    fun loadAutoSyncStatus(store: KeyValueStore): AutoSyncStatus {
        val raw = store.get(KEY_AUTO_SYNC_STATUS, "").trim()
        if (raw.isEmpty()) return AutoSyncStatus()
        return runCatching { AutoSyncStatus.fromJson(JSONObject(raw)) }
            .getOrDefault(AutoSyncStatus())
    }

    fun saveAutoSyncStatus(db: CloudyDatabase, status: AutoSyncStatus) =
        saveAutoSyncStatus(db.asKeyValueStore(), status)

    fun saveAutoSyncStatus(store: KeyValueStore, status: AutoSyncStatus) {
        store.put(KEY_AUTO_SYNC_STATUS, status.toJson().toString())
    }

    /**
     * Exponential backoff starting at 5 seconds (5s, 10s, 20s, 40s, ...) capped at 30 minutes.
     */
    fun computeBackoffMs(failures: Int): Long {
        if (failures <= 0) return 0L
        val shift = (failures - 1).coerceAtMost(12)
        val computed = BACKOFF_BASE_MS shl shift
        return computed.coerceIn(BACKOFF_BASE_MS, BACKOFF_MAX_MS)
    }

    fun recordSyncSuccess(
        status: AutoSyncStatus,
        nowMs: Long = System.currentTimeMillis(),
    ): AutoSyncStatus = status.copy(
        lastSyncAtMs = nowMs,
        pendingCount = 0,
        consecutiveFailures = 0,
        nextRetryAtMs = 0L,
        lastError = "",
        recoveryHint = "",
        errorCode = "",
    )

    fun recordSyncFailure(
        status: AutoSyncStatus,
        errorMessage: String,
        errorCode: String = "",
        nowMs: Long = System.currentTimeMillis(),
    ): AutoSyncStatus {
        val nextFailures = (status.consecutiveFailures + 1).coerceAtLeast(1)
        val backoff = computeBackoffMs(nextFailures)
        return status.copy(
            consecutiveFailures = nextFailures,
            nextRetryAtMs = nowMs + backoff,
            lastError = errorMessage.trim().ifBlank { "同步失败" },
            recoveryHint = buildRecoveryHint(errorCode, errorMessage),
            errorCode = errorCode,
        )
    }

    /** The network is back: what failed for lack of it need not wait any longer. */
    fun afterReconnect(status: AutoSyncStatus, nowMs: Long = System.currentTimeMillis()): AutoSyncStatus =
        if (status.consecutiveFailures == 0 || status.isStopped || status.errorCode == "storage_full" ||
            status.nextRetryAtMs <= nowMs + RECONNECT_DELAY_MS) status
        else status.copy(consecutiveFailures = 1, nextRetryAtMs = nowMs + RECONNECT_DELAY_MS)

    fun buildRecoveryHint(errorCode: String, errorMessage: String): String {
        val lower = "${errorCode.lowercase(Locale.ROOT)} ${errorMessage.lowercase(Locale.ROOT)}"
        return when {
            errorCode == "storage_full" ->
                "请联系管理员调高容量，之后会自动补传。删除歌曲不会腾出空间。"
            errorCode == "cursor_rollback" ->
                "云端恢复过旧备份。点「重新开始同步」合并两边内容，不会删除歌曲和歌单。"
            errorCode == "server_busy" ->
                "稍后会自动重试，也可手动点击立即同步。"
            errorCode == "unsupported" || errorCode == "account_unsupported" ->
                "私人云和本机版本不匹配，请更新后重试。"
            errorCode == "credential_error" || errorCode == "account_denied" || "unauthorized" in lower || "401" in lower || "token" in lower || "revoked" in lower ->
                "设备授权已失效，请重新登录私人云或在设备管理中确认授权。"
            "device_limit" in lower ->
                "已达到成员设备上限，请移除闲置设备或申请提高设备配额。"
            "timeout" in lower || "network" in lower || "connect" in lower || "offline" in lower || "dns" in lower ->
                "当前网络不可达，恢复连接后将自动重试，期间本地播放不受影响。"
            else ->
                "已自动进入退避重试，稍后将继续同步，也可手动点击立即同步。"
        }
    }

    // -------------------------------------------------------------------------
    // C04: Cross-Device Continuation & Strict Cloud Song Sanitization
    // -------------------------------------------------------------------------

    fun sanitizeSongForCloud(track: TrackItem): CloudSong {
        fun clean(value: String): String = stripCredentials(value).trim().takeUnless(::containsPathOrUrlOrCredential).orEmpty()
        val safeTitle = clean(track.title)
        val safeArtist = clean(track.artist)
        val safeAlbum = clean(track.album)
        val safeDuration = track.durationMs.coerceAtLeast(0L)

        // A download is still the online song everywhere else.
        if (track.originSource.isNotBlank() && track.originKey.isNotBlank() &&
            !containsPathOrUrlOrCredential(track.originSource) && !containsPathOrUrlOrCredential(track.originKey)) {
            return CloudSong(track.originSource, track.originKey, safeTitle, safeArtist, safeAlbum, safeDuration)
        }

        val rawSource = track.sourceId.trim()
        val safeSource = if (rawSource.isBlank() || containsPathOrUrlOrCredential(rawSource)) {
            "local"
        } else {
            rawSource
        }

        val candidateKeys = listOf(track.sourceKey.trim(), track.identityKey.trim())
        val safeKey = candidateKeys.firstOrNull { key ->
            key.isNotBlank() && !containsPathOrUrlOrCredential(key)
        } ?: buildMetadataFingerprintKey(safeTitle, safeArtist, safeDuration)

        return CloudSong(
            source = safeSource,
            key = safeKey,
            title = safeTitle,
            artist = safeArtist,
            album = safeAlbum,
            duration = safeDuration,
        )
    }

    private fun sanitizeIncomingCloudSong(song: CloudSong): CloudSong {
        val safeTitle = stripCredentials(song.title).trim()
        val safeArtist = stripCredentials(song.artist).trim()
        val safeAlbum = stripCredentials(song.album).trim()
        val safeDuration = song.duration.coerceAtLeast(0L)
        val safeSource = if (song.source.isBlank() || containsPathOrUrlOrCredential(song.source)) {
            "local"
        } else {
            song.source.trim()
        }
        val safeKey = if (song.key.isBlank() || containsPathOrUrlOrCredential(song.key)) {
            buildMetadataFingerprintKey(safeTitle, safeArtist, safeDuration)
        } else {
            song.key.trim()
        }
        return CloudSong(
            source = safeSource,
            key = safeKey,
            title = safeTitle,
            artist = safeArtist,
            album = safeAlbum,
            duration = safeDuration,
        )
    }

    fun resolveRemoteContinuation(
        progress: CloudProgressExtra?,
        queue: CloudQueueExtra?,
        localTracks: List<TrackItem>,
    ): RemoteContinuationInfo? {
        // Queue and progress are independently optional. Never combine a position with
        // another song, including when a delayed reply names a previous queue.
        val validQueue = queue?.takeIf { it.index in it.songs.indices }
        val latest = progress?.takeIf { validQueue == null || it.updatedAt >= validQueue.updatedAt }
        val primarySong = sanitizeIncomingCloudSong(latest?.song ?: validQueue?.let { it.songs[it.index] } ?: return null)
        val sameQueue = validQueue?.takeIf {
            sanitizeIncomingCloudSong(it.songs[it.index]).portableId() == primarySong.portableId()
        }
        val positionMs = (latest?.positionMs ?: sameQueue?.positionMs ?: 0L).coerceAtLeast(0L)
        val updatedAtMs = latest?.updatedAt ?: sameQueue?.updatedAt ?: 0L
        val deviceName = stripCredentials(latest?.deviceName.orEmpty()).trim()

        val matched = matchLocalTrack(primarySong, localTracks)

        return RemoteContinuationInfo(
            song = primarySong,
            positionMs = positionMs,
            updatedAtMs = if (updatedAtMs in 1..9_999_999_999L) updatedAtMs * 1000 else updatedAtMs,
            deviceName = deviceName,
            queueSongs = sameQueue?.songs.orEmpty().map(::sanitizeIncomingCloudSong),
            queueIndex = sameQueue?.index ?: 0,
            matchedLocalTrack = matched,
        )
    }

    internal fun matchLocalTrack(song: CloudSong, localTracks: List<TrackItem>): TrackItem? {
        if (localTracks.isEmpty()) return null
        // A cloud device-file key identifies a particular file. The database may
        // already have linked that row to a local URI. A namesake is insufficient.
        if (song.source == "device-file") return localTracks.firstOrNull {
            it.sourceId == song.source && it.sourceKey == song.key && it.playable && it.uri.isNotBlank()
        }
        localTracks.firstOrNull {
            it.originSource == song.source && it.originKey == song.key && it.playable
        }?.let { return it }

        // 1. Direct portable source/key match (never match raw foreign filesystem paths).
        if (!song.key.startsWith("meta:") && !containsPathOrUrlOrCredential(song.key)) {
            localTracks.firstOrNull { track ->
                val trackSource = track.sourceId.ifBlank { "local" }
                val sameSource = trackSource == song.source
                val sameKey = track.sourceKey == song.key || trackSource == "local" && track.identityKey == song.key
                sameSource && sameKey && track.playable &&
                    (trackSource != "local" || normalizeMeta(song.title) == normalizeMeta(track.title) &&
                        (song.artist.isBlank() || normalizeMeta(song.artist) == normalizeMeta(track.artist)) &&
                        (song.duration <= 0 || track.durationMs <= 0 || abs(track.durationMs - song.duration) <= DURATION_MATCH_TOLERANCE_MS))
            }?.let { return it }
        }

        // 2. Only local files can have device-specific keys. An unavailable online
        // recording must not transfer its seek position to a namesake.
        if (song.source != "local") return null
        val targetTitle = normalizeMeta(song.title)
        if (targetTitle.isEmpty()) return null
        val targetArtist = normalizeMeta(song.artist)

        val candidates = localTracks.filter { track ->
            track.playable && normalizeMeta(track.title) == targetTitle &&
                (targetArtist.isEmpty() || normalizeMeta(track.artist) == targetArtist)
        }
        if (candidates.isEmpty()) return null

        val timed = if (song.duration > 0L) candidates.filter { track ->
            track.durationMs > 0L && abs(track.durationMs - song.duration) <= DURATION_MATCH_TOLERANCE_MS
        } else emptyList()
        if (timed.isNotEmpty()) return timed.singleOrNull()
        return candidates.singleOrNull { song.duration <= 0L || it.durationMs <= 0L }
    }

    fun buildProgressExtraItem(
        song: CloudSong,
        positionMs: Long,
        deviceName: String,
        updatedAtMs: Long = System.currentTimeMillis(),
    ): CloudExtraUploadItem {
        val payload = JSONObject().apply {
            put("song", cloudSongToJson(song))
            put("positionMs", positionMs.coerceAtLeast(0L))
            put("updatedAt", updatedAtMs)
            put("deviceName", stripCredentials(deviceName).trim())
        }
        return CloudExtraUploadItem(
            kind = "progress",
            updatedAt = updatedAtMs,
            payloadJson = payload.toString(),
        )
    }

    fun buildQueueExtraItem(
        songs: List<CloudSong>,
        index: Int,
        positionMs: Long,
        updatedAtMs: Long = System.currentTimeMillis(),
    ): CloudExtraUploadItem {
        val arr = JSONArray()
        songs.forEach { arr.put(cloudSongToJson(it)) }
        val payload = JSONObject().apply {
            put("songs", arr)
            put("index", index.coerceAtLeast(0))
            put("positionMs", positionMs.coerceAtLeast(0L))
            put("updatedAt", updatedAtMs)
        }
        return CloudExtraUploadItem(
            kind = "queue",
            updatedAt = updatedAtMs,
            payloadJson = payload.toString(),
        )
    }

    internal fun cloudSongToJson(song: CloudSong): JSONObject = JSONObject().apply {
        put("source", song.source)
        put("key", song.key)
        put("title", song.title)
        put("artist", song.artist)
        put("album", song.album)
        put("duration", song.duration)
    }

    // -------------------------------------------------------------------------
    // C05: Sync Conflict Copy Save & Restore
    // -------------------------------------------------------------------------

    fun saveConflictCopy(
        filesDir: File,
        db: CloudyDatabase,
        record: ConflictCopyRecord,
    ): File = saveConflictCopy(filesDir, db.asKeyValueStore(), record)

    fun saveConflictCopy(
        filesDir: File,
        store: KeyValueStore,
        record: ConflictCopyRecord,
    ): File {
        val conflictsDir = File(ensureBackupsDir(filesDir), CONFLICTS_DIR_NAME).apply { mkdirs() }
        val safeId = sanitizeFileLabel(record.id).ifBlank { "conflict_${record.createdAtMs}" }
        val file = writeSnapshot(conflictsDir, "conflict_$safeId", record.toJson().toString(2), replace = true)

        val current = listConflictCopies(store).filterNot { it.id == record.id }
        val updated = listOf(record) + current
        persistConflictCopies(store, updated)
        return file
    }

    fun listConflictCopies(db: CloudyDatabase): List<ConflictCopyRecord> =
        listConflictCopies(db.asKeyValueStore())

    fun listConflictCopies(store: KeyValueStore): List<ConflictCopyRecord> {
        val raw = store.get(KEY_CONFLICT_COPIES, "").trim()
        if (raw.isEmpty()) return emptyList()
        return runCatching {
            val arr = JSONArray(raw)
            List(arr.length()) { i -> ConflictCopyRecord.fromJson(arr.getJSONObject(i)) }
                .sortedByDescending { it.createdAtMs }
        }.getOrDefault(emptyList())
    }

    fun restoreConflictCopy(
        filesDir: File,
        db: CloudyDatabase,
        conflictId: String,
        preferLocal: Boolean = true,
    ): String? = restoreConflictCopy(filesDir, db.asKeyValueStore(), conflictId, preferLocal)

    fun restoreConflictCopy(
        filesDir: File,
        store: KeyValueStore,
        conflictId: String,
        preferLocal: Boolean = true,
    ): String? {
        val existing = listConflictCopies(store)
        val target = existing.firstOrNull { it.id == conflictId } ?: run {
            val safeId = sanitizeFileLabel(conflictId)
            val fallbackFile = File(File(ensureBackupsDir(filesDir), CONFLICTS_DIR_NAME), "conflict_$safeId.json")
            if (!fallbackFile.isFile) return null
            runCatching { ConflictCopyRecord.fromJson(JSONObject(fallbackFile.readText(Charsets.UTF_8))) }
                .getOrNull() ?: return null
        }

        val updated = existing.map { item ->
            if (item.id == target.id) item.copy(resolved = true) else item
        }
        if (existing.isNotEmpty()) {
            persistConflictCopies(store, updated)
        }
        return if (preferLocal) target.localSnapshotJson else target.remoteSnapshotJson
    }

    fun dismissConflictCopy(
        filesDir: File,
        db: CloudyDatabase,
        conflictId: String,
    ): Boolean = dismissConflictCopy(filesDir, db.asKeyValueStore(), conflictId)

    fun dismissConflictCopy(
        filesDir: File,
        store: KeyValueStore,
        conflictId: String,
    ): Boolean {
        val existing = listConflictCopies(store)
        val filtered = existing.filterNot { it.id == conflictId }
        val removedFromStore = filtered.size != existing.size
        if (removedFromStore) {
            persistConflictCopies(store, filtered)
        }
        val safeId = sanitizeFileLabel(conflictId)
        val file = File(File(ensureBackupsDir(filesDir), CONFLICTS_DIR_NAME), "conflict_$safeId.json")
        val deletedFile = if (file.isFile) file.delete() else false
        return removedFromStore || deletedFile
    }

    private fun persistConflictCopies(store: KeyValueStore, records: List<ConflictCopyRecord>) {
        val arr = JSONArray()
        for (rec in records) {
            arr.put(rec.toJson())
        }
        store.put(KEY_CONFLICT_COPIES, arr.toString())
    }

    // -------------------------------------------------------------------------
    // C06: Personal Backup & Restore (Zero-Credential Guarantee + Rollback)
    // -------------------------------------------------------------------------

    fun createBackupSnapshot(
        preferences: PersonalBackupPreferences,
        syncScope: CloudSyncScopePrefs,
        installedSources: List<InstalledSourcePack> = emptyList(),
        deviceName: String = "",
        library: List<BackupList>? = null,
        nowMs: Long = System.currentTimeMillis(),
    ): PersonalBackupSnapshot {
        // Only retain signed portable source ID + fingerprint + enabled state.
        // Never persist subscription URLs, raw scripts, cookies, tokens, or local paths.
        val portableSources = installedSources
            .filter { it.id.isNotBlank() && it.fingerprint.isNotBlank() }
            .filterNot { containsPathOrUrlOrCredential(it.id) || containsPathOrUrlOrCredential(it.fingerprint) }
            .map { pack ->
                PortableSourceRef(
                    id = pack.id.trim(),
                    fingerprint = pack.fingerprint.trim(),
                    enabled = pack.enabled,
                    children = childrenOf(JSONArray(pack.childrenJson)),
                )
            }
            .distinctBy { it.id }

        return PersonalBackupSnapshot(
            schemaVersion = BACKUP_SCHEMA_VERSION,
            createdAtMs = nowMs,
            deviceName = stripCredentials(deviceName).trim(),
            preferences = preferences,
            syncScope = syncScope,
            portableSources = portableSources,
            library = library,
        )
    }

    private fun childrenOf(rows: JSONArray?): List<CloudProfileChild> = if (rows == null) emptyList() else
        List(rows.length()) { i -> rows.getJSONObject(i).let { CloudProfileChild(it.getString("id"), it.optBoolean("enabled", true)) } }

    fun toCloudProfile(snapshot: PersonalBackupSnapshot, version: Long = 0L): CloudProfile =
        CloudProfile(
            version = version,
            preferences = if (snapshot.syncScope.syncPreferences) {
                snapshot.preferences.toCloudProfilePreferences()
            } else {
                null
            },
            sources = if (snapshot.syncScope.syncSources) {
                snapshot.portableSources.map { ref ->
                    CloudProfileSource(
                        id = ref.id,
                        fingerprint = ref.fingerprint,
                        enabled = ref.enabled,
                        children = ref.children,
                    )
                }
            } else {
                null
            },
        )

    fun serializeBackupSnapshot(snapshot: PersonalBackupSnapshot): String {
        val obj = JSONObject().apply {
            put("schemaVersion", snapshot.schemaVersion)
            put("createdAtMs", snapshot.createdAtMs)
            put("deviceName", stripCredentials(snapshot.deviceName).trim())
            put("preferences", snapshot.preferences.toJson())
            put("syncScope", snapshot.syncScope.toJson())
            put("portableSources", JSONArray().apply {
                for (src in snapshot.portableSources) {
                    put(JSONObject().apply {
                        put("id", src.id)
                        put("fingerprint", src.fingerprint)
                        put("enabled", src.enabled)
                        put("children", JSONArray().apply {
                            for (c in src.children) put(JSONObject().put("id", c.id).put("enabled", c.enabled))
                        })
                    })
                }
            })
            snapshot.library?.let { put("library", JSONArray(it.map(BackupList::toJson))) }
        }
        return obj.toString()
    }

    private fun backupObject(json: String): JSONObject {
        val input = org.json.JSONTokener(json)
        val obj = JSONObject(input)
        require(input.nextClean() == '\u0000') { "备份文件末尾有额外内容" }
        return obj
    }

    fun parseBackupSnapshot(json: String): PersonalBackupSnapshot = parseBackupSnapshot(backupObject(json))

    private fun parseBackupSnapshot(obj: JSONObject): PersonalBackupSnapshot {
        require(obj.optInt("schemaVersion", -1) == BACKUP_SCHEMA_VERSION &&
            obj.has("preferences") && obj.has("syncScope")) { "不支持此备份格式" }
        val srcArr = obj.optJSONArray("portableSources") ?: JSONArray()
        val sources = List(srcArr.length()) { i ->
            val s = srcArr.getJSONObject(i)
            PortableSourceRef(
                id = s.optString("id", ""),
                fingerprint = s.optString("fingerprint", ""),
                enabled = s.optBoolean("enabled", false),
                children = childrenOf(s.optJSONArray("children")),
            )
        }.filter { it.id.isNotBlank() && it.fingerprint.isNotBlank() }

        return PersonalBackupSnapshot(
            schemaVersion = obj.optInt("schemaVersion", BACKUP_SCHEMA_VERSION),
            createdAtMs = obj.optLong("createdAtMs", 0L),
            deviceName = obj.optString("deviceName", ""),
            preferences = PersonalBackupPreferences.fromJson(obj.getJSONObject("preferences")),
            syncScope = checkedScope(obj.getJSONObject("syncScope")),
            portableSources = sources,
            library = obj.optJSONArray("library")?.let { lists -> List(lists.length()) { BackupList.fromJson(lists.getJSONObject(it)) } },
        )
    }

    /**
     * Strictly asserts that a serialized backup JSON contains zero credentials, tokens,
     * passwords, cookies, or local absolute paths.
     */
    fun validateBackupClean(json: String): BackupCleanValidation {
        val root = runCatching { backupObject(json) }.getOrElse {
            return BackupCleanValidation(isClean = false, violations = listOf("无效的 JSON 格式"))
        }
        return validateBackupClean(root)
    }

    private fun validateBackupClean(root: JSONObject): BackupCleanValidation {
        val violations = mutableListOf<String>()
        fun inspectValue(path: String, value: Any?) {
            when (value) {
                is JSONObject -> {
                    val keys = value.keys()
                    while (keys.hasNext()) {
                        val key = keys.next()
                        val normalizedKey = key.lowercase(Locale.ROOT)
                        if (forbiddenBackupKeyTokens.any { normalizedKey.contains(it) }) {
                            violations.add("包含敏感字段名: $path.$key")
                        }
                        // Names of songs and playlists may look like anything, for example "AC/DC".
                        if (path.startsWith("$.library[") && key in libraryNameKeys) continue
                        inspectValue("$path.$key", value.opt(key))
                    }
                }
                is JSONArray -> {
                    for (i in 0 until value.length()) {
                        inspectValue("$path[$i]", value.opt(i))
                    }
                }
                is String -> {
                    if (windowsAbsolutePathRegex.containsMatchIn(value) ||
                        unixAbsolutePathRegex.containsMatchIn(value) ||
                        uriSchemeRegex.containsMatchIn(value)
                    ) {
                        violations.add("包含本地路径或链接: $path")
                    }
                    if (credentialPatternRegex.containsMatchIn(value)) {
                        violations.add("包含凭据或令牌特征: $path")
                    }
                }
            }
        }

        inspectValue("$", root)
        return BackupCleanValidation(isClean = violations.isEmpty(), violations = violations)
    }

    fun saveLocalBackup(
        filesDir: File,
        snapshot: PersonalBackupSnapshot,
        label: String = "manual",
    ): File {
        val json = serializeBackupSnapshot(snapshot)
        val validation = validateBackupClean(json)
        require(validation.isClean) {
            "备份校验失败，检测到敏感信息: ${validation.violations.joinToString("; ")}"
        }
        val backupsDir = ensureBackupsDir(filesDir)
        val safeLabel = sanitizeFileLabel(label).ifBlank { "manual" }
        return writeLocalBackup(backupsDir, "backup_${safeLabel}_${snapshot.createdAtMs}", json)
    }

    // Both manual saves and automatic restore points share a budget. Prune only after publication.
    @Synchronized
    private fun writeLocalBackup(dir: File, name: String, json: String): File {
        val saved = writeSnapshot(dir, name, json)
        val previous = dir.listFiles().orEmpty().filter {
            it != saved && it.isFile && it.extension == "json" &&
                (it.name.startsWith("backup_") || it.name.startsWith("restore_"))
        }
        previous.sortedWith(compareByDescending<File> { it.lastModified() }.thenByDescending { it.name })
            .drop(LOCAL_BACKUP_LIMIT - 1).forEach { it.delete() }
        return saved
    }

    private fun localFile(filesDir: File, entry: LocalBackupEntry): File {
        val dir = File(filesDir, BACKUPS_DIR_NAME)
        val file = File(dir, entry.fileName)
        require(file.name == entry.fileName && file.extension == "json" && file.absolutePath == entry.filePath &&
            file.canonicalFile.parentFile == dir.canonicalFile && !Files.isSymbolicLink(file.toPath()) &&
            file.isFile && file.length() == entry.sizeBytes) { "本地备份已改变，请重新预览" }
        return file
    }

    @Synchronized
    internal fun deleteLocalBackup(filesDir: File, entry: LocalBackupEntry): Boolean =
        localFile(filesDir, entry).delete()

    internal fun readLocalBackup(filesDir: File, entry: LocalBackupEntry): String =
        localFile(filesDir, entry).readText(Charsets.UTF_8)

    internal fun exportLocalBackup(filesDir: File, entry: LocalBackupEntry): String {
        val obj = backupObject(readLocalBackup(filesDir, entry))
        require(validateBackupClean(obj).isClean)
        return serializeBackupSnapshot(parseBackupSnapshot(obj))
    }

    internal fun readExternalBackup(input: java.io.InputStream): PersonalBackupSnapshot {
        val bytes = java.io.ByteArrayOutputStream()
        val buffer = ByteArray(DEFAULT_BUFFER_SIZE)
        while (true) {
            val count = input.read(buffer)
            if (count < 0) break
            if (bytes.size() + count > MAX_IMPORT_BYTES) throw CloudSyncFailure("备份文件超过 16 MB")
            bytes.write(buffer, 0, count)
        }
        val json = bytes.toByteArray().decodeToString(throwOnInvalidSequence = true).removePrefix("\uFEFF")
        val obj = backupObject(json)
        require(validateBackupClean(obj).isClean)
        require(obj.getLong("createdAtMs") > 0L)
        require(!obj.has("library") || obj.optJSONArray("library") != null)
        require(!obj.has("portableSources") || obj.optJSONArray("portableSources") != null)
        val prefs = obj.getJSONObject("preferences")
        val defaults = PersonalBackupPreferences().toJson()
        for (key in defaults.keys()) {
            if (key == "lyricDisplayMode" && !prefs.has(key)) continue
            val value = prefs.opt(key)
            require(when (defaults.get(key)) {
                is Boolean -> value is Boolean
                is Number -> value is Number
                else -> value is String
            })
        }
        return parseBackupSnapshot(obj)
    }

    fun listLocalBackups(filesDir: File): List<LocalBackupEntry> {
        val backupsDir = File(filesDir, BACKUPS_DIR_NAME)
        if (!backupsDir.isDirectory) return emptyList()
        val files = backupsDir.listFiles { f -> f.isFile && f.name.endsWith(".json") } ?: return emptyList()
        return files.map { file ->
            val parsed = runCatching {
                val obj = JSONObject(file.readText(Charsets.UTF_8))
                obj.optLong("createdAtMs", file.lastModified()) to obj.optInt("schemaVersion", BACKUP_SCHEMA_VERSION)
            }.getOrDefault(file.lastModified() to BACKUP_SCHEMA_VERSION)

            val label = when {
                file.name.startsWith("backup_pre_merge_") -> "合并前配置"
                file.name.startsWith("restore_") -> "自动恢复点"
                file.name.startsWith("backup_manual_") -> "手动备份"
                file.name.startsWith("backup_cloud_") -> "云端快照"
                else -> "本地备份"
            }

            LocalBackupEntry(
                fileName = file.name,
                filePath = file.absolutePath,
                createdAtMs = parsed.first,
                sizeBytes = file.length(),
                label = label,
                schemaVersion = parsed.second,
            )
        }.sortedByDescending { it.createdAtMs }
    }

    fun restoreWithRollback(
        filesDir: File,
        currentSnapshot: PersonalBackupSnapshot,
        targetBackupJson: String,
        scope: BackupRestoreScope = BackupRestoreScope(),
        nowMs: Long = System.currentTimeMillis(),
        transactionalApply: Boolean = false,
        apply: (PersonalBackupSnapshot, BackupRestoreScope) -> Unit,
    ): RestoreResult {
        if (!scope.hasAnySelected()) {
            return RestoreResult(ok = false, error = "请至少选择一项要恢复的范围")
        }

        val targetValidation = validateBackupClean(targetBackupJson)
        if (!targetValidation.isClean) {
            return RestoreResult(
                ok = false,
                error = "目标备份未通过安全校验: ${targetValidation.violations.joinToString("；")}",
            )
        }

        val parsedTarget = runCatching { parseBackupSnapshot(targetBackupJson) }.getOrElse { err ->
            return RestoreResult(ok = false, error = "解析备份失败: ${err.message ?: "格式错误"}")
        }

        // Restrict both writes to what this preview can change. Keep the complete recovery point on disk.
        val requested = scope.availableIn(parsedTarget)
        val installed = if (requested.restoreSources) currentSnapshot.portableSources.associateBy { it.id } else emptyMap()
        val matches = if (requested.restoreSources) parsedTarget.portableSources.filter {
            installed[it.id]?.fingerprint == it.fingerprint
        } else emptyList()
        val skipped = if (requested.restoreSources) parsedTarget.portableSources.size - matches.size else 0
        val selected = requested.copy(restoreSources = matches.isNotEmpty())
        if (!selected.hasAnySelected()) {
            val reason = if (skipped > 0) "本机没有匹配的音源，请确认已安装同一发布者的对应音源包" else "没有可恢复的内容，请重新选择"
            return RestoreResult(ok = false, error = reason)
        }

        val currentJson = serializeBackupSnapshot(currentSnapshot)
        val rollbackFile = runCatching {
            createLocalRestorePoint(
                filesDir = filesDir,
                snapshotJson = currentJson,
                label = "pre_restore",
                nowMs = nowMs,
            )
        }.getOrElse { err ->
            return RestoreResult(ok = false, error = "无法创建恢复前快照: ${err.message ?: "存储失败"}")
        }

        return try {
            apply(if (selected.restoreSources) parsedTarget.copy(portableSources = matches) else parsedTarget, selected)
            RestoreResult(
                ok = true,
                rollbackFile = rollbackFile,
                restoredSnapshot = parsedTarget,
                skippedSources = skipped,
            )
        } catch (t: Throwable) {
            // A failed SQLite transaction rolls back its own writes. Replaying an earlier snapshot
            // as a new merge could recreate unrelated playlists changed after it was taken.
            if (transactionalApply) {
                val reason = (t as? CloudSyncFailure)?.message ?: "请检查存储空间后重试"
                return RestoreResult(ok = false, rollbackFile = rollbackFile, error = "恢复未完成，已保留恢复点。$reason")
            }
            val rollback = runCatching {
                val original = if (selected.restoreSources) {
                    currentSnapshot.copy(portableSources = matches.map { installed.getValue(it.id) })
                } else currentSnapshot
                apply(original, selected)
            }
            RestoreResult(
                ok = false,
                rollbackFile = rollbackFile,
                error = if (rollback.isSuccess) "恢复过程中发生错误并已自动回滚: ${t.message ?: "未知错误"}"
                    else "恢复失败，自动回滚失败。已保留恢复点，请检查存储空间后在本地备份中重试。",
            )
        }
    }

    // -------------------------------------------------------------------------
    // Internal Helpers
    // -------------------------------------------------------------------------

    // A failed write must leave neither a selectable partial backup nor a truncated previous copy.
    @Synchronized
    private fun writeSnapshot(dir: File, name: String, json: String, replace: Boolean = false): File {
        val tmp = File.createTempFile(".snapshot-", ".tmp", dir)
        try {
            tmp.outputStream().use {
                it.write(json.toByteArray(Charsets.UTF_8))
                it.fd.sync()
            }
            var file = File(dir, "$name.json")
            var suffix = 0
            while (!replace && file.exists()) file = File(dir, "${name}_${++suffix}.json")
            Files.move(tmp.toPath(), file.toPath(), StandardCopyOption.ATOMIC_MOVE, StandardCopyOption.REPLACE_EXISTING)
            return file
        } finally {
            tmp.delete()
        }
    }

    private fun ensureBackupsDir(filesDir: File): File =
        File(filesDir, BACKUPS_DIR_NAME).apply { mkdirs() }

    private fun sanitizeFileLabel(raw: String): String =
        raw.trim().replace(Regex("[^A-Za-z0-9_-]"), "_").take(32)

    private fun containsPathOrUrlOrCredential(value: String): Boolean {
        if (value.isBlank()) return false
        return windowsAbsolutePathRegex.containsMatchIn(value) ||
            unixAbsolutePathRegex.containsMatchIn(value) ||
            uriSchemeRegex.containsMatchIn(value) ||
            credentialPatternRegex.containsMatchIn(value) ||
            value.startsWith("/") ||
            value.startsWith("\\")
    }

    private fun stripCredentials(raw: String): String =
        credentialPatternRegex.replace(raw, "").trim()

    private fun normalizeMeta(raw: String): String =
        raw.trim().lowercase(Locale.ROOT).replace(Regex("""\s+"""), " ")

    private fun buildMetadataFingerprintKey(title: String, artist: String, durationMs: Long): String =
        "meta:${normalizeMeta(title)}|${normalizeMeta(artist)}|$durationMs"
}
