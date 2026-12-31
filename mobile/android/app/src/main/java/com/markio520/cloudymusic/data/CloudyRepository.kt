package com.markio520.cloudymusic.data

import com.markio520.cloudymusic.model.TapSongMode
import com.markio520.cloudymusic.core.CheckedChange
import com.markio520.cloudymusic.data.local.BlockedSync
import java.io.IOException
import com.markio520.cloudymusic.core.PlaylistMatch
import com.markio520.cloudymusic.core.PlaylistImportEntry
import android.content.Context
import com.markio520.cloudymusic.data.cloud.*
import com.markio520.cloudymusic.data.local.asKeyValueStore
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.ensureActive
import com.markio520.cloudymusic.model.certain
import com.markio520.cloudymusic.model.normalizeTrackKeyPart
import com.markio520.cloudymusic.model.toEntry
import com.markio520.cloudymusic.model.toLibrarySong
import com.markio520.cloudymusic.model.manifest
import com.markio520.cloudymusic.model.planImport
import com.markio520.cloudymusic.model.record
import com.markio520.cloudymusic.model.removedItems
import com.markio520.cloudymusic.model.rowsOfRemoved
import com.markio520.cloudymusic.model.songKey
import com.markio520.cloudymusic.model.ImportPlan
import android.net.Uri
import android.os.Build
import androidx.core.database.sqlite.transaction
import com.markio520.cloudymusic.core.ApprovalPollOutcome
import com.markio520.cloudymusic.core.ApprovalRequestInfo
import com.markio520.cloudymusic.core.CloudChange
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.core.CloudProfileChild
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.core.CloudyCore
import com.markio520.cloudymusic.core.CoreResult
import com.markio520.cloudymusic.core.ExchangeOutcome
import com.markio520.cloudymusic.core.ImportManifest
import com.markio520.cloudymusic.core.ImportsOutcome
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
import com.markio520.cloudymusic.data.local.storagePlace
import com.markio520.cloudymusic.data.local.LibraryManager
import com.markio520.cloudymusic.data.local.ManagedScanResult
import com.markio520.cloudymusic.data.local.FileResult
import com.markio520.cloudymusic.data.local.ScanProgress
import com.markio520.cloudymusic.data.local.SourceListing
import com.markio520.cloudymusic.data.local.readFiles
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
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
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

internal const val IMPORTS_CURSOR = "cloud_imports_cursor"
internal const val IMPORTS_NOTICE = "cloud_imports_notice"
private const val MAX_NAME_BYTES = 1024
private val syncRandom = java.security.SecureRandom()

/** IDs of changes and playlists: 24 random bytes in hex, as the cloud expects them. */
internal fun newSyncId(): String = ByteArray(24).also(syncRandom::nextBytes).joinToString("") { "%02x".format(it) }

/** The cloud takes at most 1024 bytes for the name of a playlist. */
internal fun playlistName(raw: String): String {
    val clean = raw.trim()
    var end = minOf(clean.length, MAX_NAME_BYTES)
    if (end < clean.length && clean[end].isLowSurrogate()) end--
    while (clean.substring(0, end).toByteArray().size > MAX_NAME_BYTES) end = clean.offsetByCodePoints(end, -1)
    return clean.substring(0, end).trimEnd()
}

/** Every phone numbers its own files, so the same local key can be another song on another phone. */
internal fun sameRecording(a: CloudSong, b: CloudSong): Boolean =
    a.source != "local" || a.title.isBlank() || b.title.isBlank() ||
        normalizeTrackKeyPart(a.title) == normalizeTrackKeyPart(b.title) ||
        // The title may have been edited since the song was uploaded.
        (a.duration > 0L && a.duration == b.duration)

internal fun CloudSong.orderSong() = OrderSong(source, key)

internal fun RemoteTrack.toSearchTrack() = TrackItem(
    identityKey = "src:${sourceId.toByteArray().size}:$sourceId:$key",
    title = title,
    artist = artists.joinToString(" / ").ifBlank { com.markio520.cloudymusic.model.UNKNOWN_ARTIST },
    album = album,
    durationMs = durationMs,
    coverUri = coverUrl,
    sourceId = sourceId,
    sourceKey = key,
    format = codec.uppercase(),
    bitrateKbps = bitrate,
    rawSourceJson = rawJson,
)

internal fun mergePlaylistOrder(
    tracks: List<TrackItem>,
    remote: List<OrderSong>,
    cloudSong: (TrackItem) -> CloudSong = CloudSyncCoordinator::sanitizeSongForCloud,
): List<String> {
    val local = tracks.groupBy { cloudSong(it).orderSong() }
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
    /** Other devices changed the rows of imported playlists. */
    val importsChanged: Boolean = false,
)

private fun String.stopsAuthorization() = this == "unauthorized" || this == "credential_error" || this == "account_denied"

// Library transactions are already committed. Additional steps cannot undo them.
// Preserve the summary so both manual and background sync refresh those rows.
internal suspend fun finishLibrarySync(
    library: CoreResult<SyncSummary>,
    imports: suspend () -> Boolean,
    optional: suspend (upload: Boolean) -> Unit,
): CoreResult<SyncSummary> {
    var summary = library.data ?: return library
    if (!library.ok && library.code != STORAGE_FULL) return library
    return try {
        if (library.ok && imports()) summary = summary.copy(importsChanged = true)
        optional(library.ok)
        library.copy(data = summary)
    } catch (e: CancellationException) {
        throw e
    } catch (e: CloudSyncFailure) {
        if (!library.ok && !e.code.stopsAuthorization()) library
        else CoreResult(false, data = summary, error = e.message.orEmpty(), code = e.code)
    } catch (_: Exception) {
        if (!library.ok) library
        else CoreResult(false, data = summary, error = "附加同步中断，已保留曲库更新和未提交操作")
    }
}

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
    val network = NetworkMonitor(context)
    private val creds = SecureCredentialStore(context)
    private val credentialError = AtomicReference<String?>(null)
    private val syncLock = Mutex()
    val cloud = CloudSyncSession(this, context.filesDir)
    private val libraryLock = Mutex()
    private val reorderLock = Mutex()

    /** The core opens its own connections and sees neither the proxy of the network nor that it changed. */
    @OptIn(kotlinx.coroutines.DelicateCoroutinesApi::class)
    fun passNetworkToCore() = kotlinx.coroutines.GlobalScope.launch(Dispatchers.Default) {
        // Sources that failed for want of a connection are asked again on the next one.
        launch {
            network.state.map { if (it.online) it.network else null }.distinctUntilChanged().drop(1)
                .collect { if (it != null) CloudyCore.resetSourceStatus() }
        }
        network.state.map { it.proxy to it.proxyBypass }.distinctUntilChanged()
            .collect { (proxy, bypass) -> CloudyCore.setProxy(proxy, bypass) }
    }

    fun defaultDeviceName(): String {
        val model = Build.MODEL?.trim().orEmpty()
        return if (model.isNotBlank()) "Android · $model".take(40) else "Cloudy Android"
    }

    /** Only local rows can supply the URI. Never open an address from the sync payload. */
    internal fun canResume(track: TrackItem): Boolean {
        if (!track.playable) return false
        if (track.rawSourceJson.isNotBlank() && track.sourceId != "device-file") return true
        val uri = Uri.parse(track.uri)
        return try {
            when (uri.scheme) {
                "content" -> context.contentResolver.openAssetFileDescriptor(uri, "r")?.use { true } == true
                "file" -> uri.path?.let { java.io.File(it).run { isFile && canRead() } } == true
                else -> false
            }
        } catch (_: IOException) {
            false
        } catch (_: SecurityException) {
            false
        }
    }

    // --- Preferences ---

    fun getThemePreference(): ThemePreference =
        runCatching { ThemePreference.valueOf(db.getState("theme_pref", ThemePreference.SYSTEM.name)) }
            .getOrDefault(ThemePreference.SYSTEM)

    fun setThemePreference(pref: ThemePreference) = db.putState("theme_pref", pref.name)

    /** ARGB of the picked 主题色, used while the preset is CUSTOM. */
    fun getCustomAccent(): Long = db.getState("accent_custom", "").toLongOrNull() ?: AccentPreset.CUSTOM.swatchHex

    fun setCustomAccent(argb: Long) = db.putState("accent_custom", argb.toString())

    fun selectCustomAccent(argb: Long) = db.writableDatabase.transaction {
        setCustomAccent(argb)
        setAccentPreset(AccentPreset.CUSTOM)
    }

    fun getAccentPreset(): AccentPreset =
        AccentPreset.fromStorage(db.getState("accent_preset", AccentPreset.CLASSIC_RED.name))

    fun setAccentPreset(preset: AccentPreset) = db.putState("accent_preset", preset.name)

    fun getSurfaceMaterial(): SurfaceMaterial =
        SurfaceMaterial.fromStorage(db.getState("surface_material", SurfaceMaterial.LIQUID.name))

    fun setSurfaceMaterial(material: SurfaceMaterial) = db.putState("surface_material", material.name)

    fun getPlayerStageStyle(): PlayerStageStyle =
        PlayerStageStyle.fromStorage(db.getState("stage_style", PlayerStageStyle.SCENE.name))

    fun setPlayerStageStyle(style: PlayerStageStyle) = db.putState("stage_style", style.name)

    /** 无法播放时换源: ask the other sources when the song's own cannot give a playable address. */
    fun getSourceFailover(): Boolean = db.getState("source_failover", "true") == "true"

    fun setSourceFailover(on: Boolean) = db.putState("source_failover", on.toString())

    fun getAudioQualityPreference(): AudioQualityPreference =
        AudioQualityPreference.fromStorage(db.getState("audio_quality", AudioQualityPreference.LOSSLESS_FIRST.name))

    fun setAudioQualityPreference(pref: AudioQualityPreference) = db.putState("audio_quality", pref.name)

    fun getSwipeToSkip(): Boolean = db.getState("swipe_to_skip", "true") != "false"

    fun setSwipeToSkip(enabled: Boolean) = db.putState("swipe_to_skip", enabled.toString())

    fun getTapSongMode(): TapSongMode = TapSongMode.fromStorage(db.getState("tap_song_mode", TapSongMode.BY_CONTEXT.name))

    fun setTapSongMode(mode: TapSongMode) = db.putState("tap_song_mode", mode.name)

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

    /**
     * Reads the system library and all chosen folders. Known songs are there at once, files that have to
     * be opened follow in groups. [onProgress] comes after each group was saved, first with 0.
     */
    suspend fun rescanManagedFolders(
        incremental: Boolean,
        onProgress: (ScanProgress) -> Unit = {},
    ): ManagedScanResult = withContext(Dispatchers.IO) {
        val started = System.currentTimeMillis()
        val config = LibraryManager.loadScanConfig(db)
        val folders = LibraryManager.refreshFolderPermissions(context, config.folders)
        val before = db.getAllLocalTracks()
        val byUri = before.associateBy { it.uri }
        val partsByUri = before.filter { it.identityKey.startsWith("local:saf:") }.groupBy { it.uri }
        val sources = linkedMapOf<String, SourceListing>()

        // Each source has its own last successful scan. A revoked or unmounted
        // source must not advance its watermark or purge any of its records.
        suspend fun list(key: String, read: suspend (ScanIndex) -> SourceListing): SourceListing? {
            val since = if (incremental) db.getState(key).toLongOrNull() ?: 0L else 0L
            return try {
                read(ScanIndex(if (incremental) byUri else emptyMap(), since)).also { sources[key] = it }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                null
            }
        }
        val allowed = LocalAudioScanner.hasAudioPermission(context)
        val media = if (!allowed) null else list("scan_mediastore") {
            LocalAudioScanner.listMediaStore(context, config.minDurationSec * 1000L, config.excludedFolders, it, byUri, config.minFileSizeKb)
        }
        if (media != null) libraryLock.withLock {
            db.replaceMediaStoreTracks(
                media.ready + media.pending.mapNotNull { it.known },
                incremental = true, finishScan = false, filteredUris = media.filteredUris,
            )
        }
        val bound = loadLyricsPrefs().boundLocalLyricsUri
        // A file of a chosen folder can be in the system library too. It is one song: the one the library
        // has already, else that of the system library.
        val folderPlaces = partsByUri.keys.mapTo(hashSetOf(), ::storagePlace).apply { remove("") }
        val systemPlaces = media?.places?.values.orEmpty().filterTo(hashSetOf()) { it !in folderPlaces }
        val scanned = linkedMapOf<String, SourceListing>()
        for (folder in folders) {
            if (!folder.enabled || !folder.permissionValid) continue
            list("scan_saf:" + LocalAudioScanner.safKeyHash(folder.uri)) {
                LocalAudioScanner.listSafFolder(
                    context, Uri.parse(folder.uri), config, it, partsByUri, systemPlaces = systemPlaces,
                )
            }?.let { scanned[folder.uri] = it }
        }

        val pending = sources.values.sumOf { it.pending.size }
        onProgress(ScanProgress(0, pending))
        val songs = sources.values.associateWithTo(LinkedHashMap()) { it.ready.toMutableList() }
        val filtered = sources.values.flatMapTo(hashSetOf()) { it.filteredUris }
        var finished = 0
        var short = sources.values.sumOf { it.skippedShort }
        var broken = 0
        for ((source, found) in songs) {
            readFiles(source.pending) { results, done ->
                val read = results.flatMap { (it as? FileResult.Songs)?.tracks.orEmpty() }
                    .map { if (it.identityKey in bound) it.copy(lyricsText = "") else it }
                found += read
                results.forEach {
                    if (it is FileResult.TooShort) { short++; filtered += it.uri }
                    if (it === FileResult.Broken) broken++
                }
                libraryLock.withLock {
                    // Rows the library left out on purpose, such as downloads, are not brought back here.
                    if (source === media) {
                        val storedUris = db.trackUrisByKeys(read.map { it.identityKey })
                        db.upsertTracks(read.filter { storedUris[it.identityKey] == it.uri })
                    } else db.importSafTracks(read, rescan = true)
                }
                onProgress(ScanProgress(finished + done, pending))
            }
            finished += source.pending.size
        }
        if (media != null) {
            val known = before.mapTo(hashSetOf()) { it.identityKey }
            val inFolders = scanned.values.flatMapTo(HashSet(folderPlaces)) { it.sheetPlaces }
            songs[media] = media.withSidecars(songs.getValue(media), scanned.values, before)
                .apply { removeAll { it.identityKey !in known && media.places[it.identityKey] in inFolders } }
        }

        val extra = LibraryManager.queryMediaStoreExtraMetadata(context)
        var left = emptySet<String>()
        val saved = libraryLock.withLock {
            db.writableDatabase.transaction {
                val now = db.getAllLocalTracks().associateBy { it.identityKey }
                val candidates = scanned.values.flatMap { songs.getValue(it) }.distinctBy { it.identityKey }
                db.importSafTracks(changedScanRows(candidates, now), rescan = true)
                // Only hide a filtered tree document. Its file and the user's
                // playlist/favorite links survive if the rule is later removed.
                for (track in now.values) {
                    if (track.identityKey.startsWith("local:saf:") && track.uri in filtered) {
                        delete("tracks", "identity_key = ? AND uri = ?", arrayOf(track.identityKey, track.uri))
                    }
                }
                // A folder that was read to the end no longer has the files that did not turn up.
                for ((root, source) in scanned) {
                    db.removeScannedTracks(root, songs.getValue(source).mapTo(hashSetOf()) { it.identityKey })
                }
                if (media != null) db.replaceMediaStoreTracks(
                    songs.getValue(media), incremental = true, finishScan = false, filteredUris = filtered,
                )
                val moves = db.linkForeignSongs(before, songs.values.flatten())
                if (moves.isNotEmpty()) db.updateResumable()
                val after = db.getAllLocalTracks().associateBy { it.identityKey }
                val old = before.associateBy { it.identityKey }
                val found = songs.values.asSequence().flatten()
                    .mapNotNull { row ->
                        val key = moves[row.identityKey] ?: row.identityKey
                        key.takeIf { after[key]?.uri == row.uri }
                    }.toSet()
                val stats = ScanResultStats(
                    scannedAt = started,
                    totalFound = found.size,
                    added = found.count { it !in old },
                    updated = found.count { it in old && old[it] != after[it] },
                    skippedShort = short,
                    skippedExcluded = sources.values.sumOf { it.skippedExcluded },
                    invalidPermissionCount = folders.count { !it.permissionValid },
                    removed = old.keys.count { it !in after },
                    skippedBroken = broken,
                    unsupported = found.count { after.getValue(it).unsupported },
                )
                left = old.keys - after.keys
                val latest = LibraryManager.loadScanConfig(db)
                val merged = latest.folders.map { folder ->
                    val checked = folders.firstOrNull { it.uri == folder.uri } ?: return@map folder
                    folder.copy(
                        permissionValid = checked.permissionValid,
                        trackCount = scanned[folder.uri]?.let { songs.getValue(it).size + it.leftToSystem } ?: folder.trackCount,
                    )
                }
                LibraryManager.saveScanFolders(db, merged)
                LibraryManager.saveLastScanStats(db, stats)
                sources.keys.forEach { db.putState(it, started.toString()) }
                latest.copy(folders = merged, lastStats = stats)
            }
        }
        ManagedScanResult(
            saved, extra,
            unreadableFolders = folders.count { it.enabled && it.permissionValid && it.uri !in scanned },
            noAudioPermission = !allowed,
            mediaFailed = allowed && media == null,
            removedKeys = left,
        )
    }

    /**
     * Songs of the system library take the `.lrc` next to them when it lies in a chosen folder: the audio
     * permission does not cover lyrics files. Lyrics the user bound stay.
     */
    private fun SourceListing.withSidecars(tracks: List<TrackItem>, folders: Collection<SourceListing>, before: List<TrackItem>): MutableList<TrackItem> {
        val bound = loadLyricsPrefs().boundLocalLyricsUri
        val since = db.getState("scan_mediastore").toLongOrNull() ?: 0L
        return tracks.mapTo(mutableListOf()) { track ->
            val name = names[track.identityKey]
            val lyrics = folders.firstNotNullOfOrNull { it.sidecars[name] } ?: return@mapTo track
            val current = db.getTrack(track.identityKey)?.lyricsText.orEmpty()
            val fresh = current.isBlank() || lyrics.modifiedMs == 0L || lyrics.modifiedMs >= since - 1000L
            if (!fresh || track.identityKey in bound) track else track.copy(lyricsText = lyrics.read())
        }
    }

    /** Takes a chosen folder off the list, together with its songs. The files stay. */
    suspend fun removeScanFolder(uri: String): Pair<List<com.markio520.cloudymusic.data.local.ScanFolderEntry>, Set<String>> = withContext(Dispatchers.IO) {
        val removed = libraryLock.withLock {
            val songs = db.localTrackKeysByScanRoot(uri)
            db.removeScannedTracks(uri)
            songs
        }
        db.putState("scan_saf:" + LocalAudioScanner.safKeyHash(uri), "")
        LibraryManager.removeScanFolder(db.asKeyValueStore(), uri) to removed
    }

    suspend fun getLocalTracks(): List<TrackItem> = withContext(Dispatchers.IO) { db.getAllLocalTracks() }
    suspend fun getAllTracks(): List<TrackItem> = withContext(Dispatchers.IO) { db.getAllTracks() }
    suspend fun getFavoriteKeys(): Set<String> = withContext(Dispatchers.IO) { db.getFavoriteKeys() }
    suspend fun getFavoriteTracks(): List<TrackItem> = withContext(Dispatchers.IO) { db.getFavoriteTracks() }
    suspend fun getFavoriteTracksWithTimes(): List<Pair<TrackItem, Long>> = withContext(Dispatchers.IO) { db.getFavoriteTracksWithTimes() }
    suspend fun getLocalTrackLyrics(): Map<String, String> = withContext(Dispatchers.IO) { db.localTrackLyrics() }
    suspend fun searchLocalLyrics(query: String): Map<String, String> = withContext(Dispatchers.IO) { db.searchLocalLyrics(query) }
    suspend fun getRecentTracks(): List<TrackItem> = withContext(Dispatchers.IO) { db.getRecentTracks() }
    suspend fun getRecentTracksWithTimestamps(): List<Pair<TrackItem, Long>> = withContext(Dispatchers.IO) { db.getRecentTracksWithTimestamps() }
    suspend fun deleteRecentPlays(keys: Collection<String>) = withContext(Dispatchers.IO) { db.deleteRecentPlays(keys) }
    suspend fun clearRecentPlays() = withContext(Dispatchers.IO) { db.clearRecentPlays() }
    suspend fun restoreRecentPlays(undo: com.markio520.cloudymusic.model.RecentClearUndo<String>) =
        withContext(Dispatchers.IO) { db.restoreRecentPlays(undo) }
    suspend fun removeTracksFromLibrary(identityKeys: Collection<String>): Int = withContext(Dispatchers.IO) { db.removeTracks(identityKeys) }

    internal suspend fun takeFromLibrary(identityKeys: Collection<String>) = withContext(Dispatchers.IO) {
        libraryLock.withLock { db.takeLibraryTracks(identityKeys) }
    }

    suspend fun restoreToLibrary(tracks: List<TrackItem>) = withContext(Dispatchers.IO) {
        libraryLock.withLock { db.restoreMissingTracks(tracks) }
    }
    suspend fun updateTrackLyrics(identityKey: String, lyricsText: String) = withContext(Dispatchers.IO) { db.updateTrackLyrics(identityKey, lyricsText) }

    /** The lyrics version chosen by hand for a song, "" when none. Kept apart so that scans do not replace it. */
    fun pickedLyrics(identityKey: String): String = db.getState("lyric_pick:$identityKey", "")

    fun setPickedLyrics(identityKey: String, lyricsText: String) = db.putState("lyric_pick:$identityKey", lyricsText)

    fun loadPlaylistExtraMeta(): Map<String, com.markio520.cloudymusic.model.PlaylistExtraMeta> = db.getPlaylists().associate {
        it.id to com.markio520.cloudymusic.model.PlaylistExtraMeta(it.id, it.description, it.customCoverUri, it.pinnedAt > 0L, it.pinnedAt)
    }

    fun savePlaylistExtraMeta(meta: com.markio520.cloudymusic.model.PlaylistExtraMeta) =
        db.updatePlaylistDetails(meta.playlistId, meta.description, meta.customCoverUri, if (meta.pinned) meta.pinnedAt else 0L)

    /** Import details are optional: a failed read reports null and never keeps the app from starting. */
    fun loadPlaylistImportRecords(): CloudyDatabase.ImportRecords? = try {
        db.loadImportRecords().let { read ->
            CloudyDatabase.ImportRecords(read.records.mapValues { it.value.withUniqueIds() }, read.dropped)
        }
    } catch (_: android.database.sqlite.SQLiteException) {
        null
    }

    fun savePlaylistImportRecord(record: com.markio520.cloudymusic.model.PlaylistImportRecord) = db.saveImportRecord(record)

    fun loadLyricsPrefs(): com.markio520.cloudymusic.model.LyricsUserPrefs =
        com.markio520.cloudymusic.model.LyricsUserPrefs.fromJson(
            db.getState(com.markio520.cloudymusic.model.LyricsUserPrefs.KV_KEY, ""),
        )

    /** Every saved change, for screens and windows that are already open. */
    internal val lyricsPrefs = kotlinx.coroutines.flow.MutableSharedFlow<com.markio520.cloudymusic.model.LyricsUserPrefs>(
        extraBufferCapacity = 1,
        onBufferOverflow = kotlinx.coroutines.channels.BufferOverflow.DROP_OLDEST,
    )

    fun saveLyricsPrefs(prefs: com.markio520.cloudymusic.model.LyricsUserPrefs) {
        db.putState(com.markio520.cloudymusic.model.LyricsUserPrefs.KV_KEY, prefs.toJson())
        lyricsPrefs.tryEmit(prefs)
    }

    suspend fun duplicatePlaylist(sourceId: String, newName: String): PlaylistItem = withContext(Dispatchers.IO) {
        val tracks = db.getPlaylistTracks(sourceId)
        libraryLock.withLock {
            db.writableDatabase.transaction {
                val created = newPlaylist(newName)
                created.copy(trackCount = insertSongs(created.id, tracks))
            }
        }
    }

    // A missing/deleted destination or changed selection must never result in a partial move.
    suspend fun transferPlaylist(sourceId: String, targetId: String, move: List<TrackItem>? = null): Int? =
        withContext(Dispatchers.IO) {
            if (sourceId == targetId) return@withContext null
            val selected = move?.mapTo(linkedSetOf()) { it.identityKey }
            val keys = selected ?: db.getPlaylistTracks(sourceId).mapTo(linkedSetOf()) { it.identityKey }
            libraryLock.withLock {
                db.writableDatabase.transaction {
                    if (!db.playlistExists(sourceId) || !db.playlistExists(targetId)) return@transaction null
                    val source = db.getPlaylistTracks(sourceId).associateBy { it.identityKey }
                    if (!source.keys.containsAll(keys) || (selected == null && source.size != keys.size)) {
                        return@transaction null
                    }
                    val added = insertSongs(targetId, keys.map(source::getValue))
                    if (selected != null) {
                        for (key in keys) check(db.isLinked(targetId, key))
                        removeSongs(sourceId, keys.map(source::getValue))
                    }
                    added
                }
            }
        }

    data class PlaylistMembership(val complete: Set<String>, val partial: Set<String>)

    suspend fun playlistMembership(tracks: List<TrackItem>) = withContext(Dispatchers.IO) {
        val keys = tracks.mapTo(linkedSetOf()) { it.identityKey }
        val counts = mutableMapOf<String, Int>()
        // Count visible songs only, with room below the SQLite parameter limit on older devices.
        libraryLock.withLock {
            for (chunk in keys.chunked(500)) {
                val params = chunk.joinToString(",") { "?" }
                db.readableDatabase.rawQuery(
                    "SELECT pt.playlist_id, COUNT(*) FROM playlist_tracks pt JOIN tracks t ON t.identity_key=pt.identity_key " +
                        "WHERE pt.identity_key IN ($params) GROUP BY pt.playlist_id",
                    chunk.toTypedArray(),
                ).use { rows ->
                    while (rows.moveToNext()) {
                        val id = rows.getString(0)
                        counts[id] = counts.getOrDefault(id, 0) + rows.getInt(1)
                    }
                }
            }
        }
        PlaylistMembership(counts.filterValues { it == keys.size }.keys, counts.filterValues { it < keys.size }.keys)
    }

    suspend fun updatePlaylistMembership(tracks: List<TrackItem>, add: Set<String>, remove: Set<String>) =
        withContext(Dispatchers.IO) {
            val songs = tracks.distinctBy { it.identityKey }
            require(songs.isNotEmpty() && add.none { it in remove })
            libraryLock.withLock {
                db.writableDatabase.transaction {
                    // A scan may have hidden a selected track since the picker opened. Keep its saved links.
                    if (remove.isNotEmpty()) check(db.storedTracks(songs.map { it.identityKey }).size == songs.size)
                    for (id in add) insertSongs(id, songs)
                    for (id in remove) {
                        // Removing an old selection must not delete the remaining subset after a concurrent edit.
                        check(db.playlistExists(id) && removeSongs(id, songs).size == songs.size)
                    }
                }
            }
        }

    suspend fun addTracksToPlaylist(playlistId: String, tracks: List<TrackItem>): Pair<Int, Int> = withContext(Dispatchers.IO) {
        if (tracks.isEmpty()) return@withContext 0 to 0
        libraryLock.withLock {
            db.writableDatabase.transaction {
                val added = insertSongs(playlistId, tracks)
                added to tracks.size - added
            }
        }
    }

    suspend fun setFavoriteBatch(tracks: List<TrackItem>, liked: Boolean): Int = withContext(Dispatchers.IO) {
        if (tracks.isEmpty()) return@withContext 0
        libraryLock.withLock {
            db.writableDatabase.transaction {
                val current = db.getFavoriteKeys()
                val changes = tracks.distinctBy { it.identityKey }.filter { (it.identityKey in current) != liked }
                db.addListedTracks(changes)
                for (track in latest(changes)) setLiked(track, liked)
                changes.size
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
        libraryLock.withLock {
            db.writableDatabase.transaction {
                // Read before the track row exists: a kept link to a removed song shows as not liked.
                val isLiked = db.isFavorite(track.identityKey)
                db.addListedTracks(listOf(track))
                val nextLiked = !isLiked
                setLiked(latest(listOf(track)).single(), nextLiked)
                nextLiked
            }
        }
    }

    /**
     * The library's own records of [tracks], which may be newer than what a page or an undo still holds.
     * Nothing borrowed from the file of another row is in them, so an undo can store them again.
     */
    private fun latest(tracks: List<TrackItem>): List<TrackItem> {
        val rows = db.storedTracks(tracks.map { it.identityKey })
        return tracks.map { rows[it.identityKey] ?: it }
    }

    private fun setLiked(track: TrackItem, liked: Boolean) {
        db.setFavorite(track.identityKey, liked)
        if (!track.isLocal || track.sourceKey.isNotBlank()) queueSong(if (liked) "add" else "remove", "likes", track)
    }

    /** The song as the cloud knows it. */
    internal fun cloudSong(track: TrackItem): CloudSong {
        val song = CloudSyncCoordinator.sanitizeSongForCloud(track)
        return if (song.key.startsWith("meta:")) song.copy(key = db.inventedCloudKey(track.identityKey) ?: song.key) else song
    }

    /** Leaves an edit of the user for the next sync. Call inside the transaction of that edit. */
    private fun queueSong(kind: String, list: String, track: TrackItem) {
        val song = cloudSong(track)
        if (kind == "remove") {
            // A playlist may contain both the online row and its download.
            // Moving one row must not remove the other. The cloud has one
            // membership, which ends only after the last local row leaves.
            for (key in db.downloadsOf(song.source, song.key) + fallbackKey(song)) {
                if (key == track.identityKey) continue
                if (list == "likes") db.setFavorite(key, false) else if (db.isLinked(list, key)) return
            }
            // It never got there.
            if (db.unblockSync("add", list, song.source, song.key)) return
        }
        db.enqueueSyncOp(CloudChange(id = newSyncId(), kind = kind, list = list, song = song), track.identityKey)
    }

    suspend fun createPlaylist(name: String): PlaylistItem = withContext(Dispatchers.IO) {
        libraryLock.withLock {
            db.writableDatabase.transaction { newPlaylist(name) }
        }
    }

    private fun newPlaylist(name: String, id: String = newSyncId()): PlaylistItem {
        val clean = playlistName(name).ifBlank { "新建歌单" }
        db.upsertPlaylist(id, clean)
        db.enqueueSyncOp(CloudChange(id = newSyncId(), kind = "create", list = id, name = clean))
        return PlaylistItem(id = id, name = clean)
    }

    /** A conflict copy can only be consumed by the connection that displayed it. */
    internal suspend fun restoreConflictPlaylist(name: String, tracks: List<TrackItem>, finish: () -> Unit) =
        withContext(Dispatchers.IO) {
            libraryLock.withLock {
                db.writableDatabase.transaction {
                    val playlist = newPlaylist(name)
                    check(insertSongs(playlist.id, tracks) == tracks.size)
                    finish()
                }
            }
        }

    suspend fun renamePlaylist(id: String, newName: String) = withContext(Dispatchers.IO) {
        val clean = playlistName(newName)
        if (clean.isEmpty()) return@withContext
        libraryLock.withLock {
            db.writableDatabase.transaction {
                db.renamePlaylist(id, clean)
                db.enqueueSyncOp(CloudChange(id = newSyncId(), kind = "rename", list = id, name = clean))
            }
        }
    }

    suspend fun deletePlaylist(id: String) = withContext(Dispatchers.IO) {
        libraryLock.withLock {
            db.writableDatabase.transaction {
                db.deletePlaylist(id)
                db.enqueueSyncOp(CloudChange(id = newSyncId(), kind = "delete", list = id))
            }
        }
    }

    suspend fun addTrackToPlaylist(playlistId: String, track: TrackItem) = withContext(Dispatchers.IO) {
        libraryLock.withLock {
            db.writableDatabase.transaction { insertSongs(playlistId, listOf(track)) > 0 }
        }
    }

    /** Call inside a transaction. Returns how many songs became visible in the playlist. */
    private fun insertSongs(playlistId: String, tracks: List<TrackItem>): Int {
        check(db.playlistExists(playlistId)) { "Playlist no longer exists" }
        val linked = db.playlistKeys(playlistId)
        val (known, fresh) = tracks.distinctBy { it.identityKey }.partition { it.identityKey in linked }
        // Linked but removed from the library: bring the recording back at its old position.
        val existingKnown = if (known.isEmpty()) emptySet() else db.trackUrisByKeys(known.map { it.identityKey }).keys
        val hidden = known.filter { it.identityKey !in existingKnown }
        db.addListedTracks(fresh + hidden)
        val added = db.addTracksToPlaylist(playlistId, fresh.map { it.identityKey })
        // All these identities were absent when this transaction began. A missing insert
        // cannot be a duplicate and must not commit the other rows or their sync operations.
        check(added.size == fresh.size) { "Incomplete playlist insertion" }
        for (track in latest(fresh)) queueSong("add", playlistId, track)
        return added.size + hidden.size
    }

    suspend fun removeTrackFromPlaylist(playlistId: String, track: TrackItem) =
        removeTracksFromPlaylist(playlistId, listOf(track))

    data class PlaylistRemoval(val before: List<String>, val removed: List<TrackItem>)

    /** Take the undo snapshot in the same transaction as the actual changes. */
    suspend fun removeTracksFromPlaylist(playlistId: String, tracks: List<TrackItem>) = withContext(Dispatchers.IO) {
        libraryLock.withLock {
            db.writableDatabase.transaction {
                PlaylistRemoval(db.playlistOrder(playlistId), removeSongs(playlistId, tracks))
            }
        }
    }

    private fun removeSongs(playlistId: String, tracks: List<TrackItem>): List<TrackItem> = buildList {
        for (track in latest(tracks)) {
            if (!db.removeTrackFromPlaylist(playlistId, track.identityKey)) continue
            queueSong("remove", playlistId, track)
            add(track)
        }
    }

    /** Restore membership and order together. A later manual re-add keeps its position. */
    internal suspend fun undoPlaylistRemoval(
        playlistId: String,
        removed: List<TrackItem>,
        restoreOrder: (List<String>) -> List<String>,
    ) = withContext(Dispatchers.IO) {
        libraryLock.withLock {
            db.writableDatabase.transaction {
                check(db.playlistExists(playlistId))
                val current = db.playlistOrder(playlistId)
                val linked = current.toHashSet()
                val missing = removed.filterNot { it.identityKey in linked }
                if (missing.isEmpty()) return@transaction
                val restored = restoreOrder(current)
                check(restored.size == current.size + missing.size)
                check(insertSongs(playlistId, missing) == missing.size)
                db.reorderPlaylistTracks(playlistId, restored, newSyncId())
            }
        }
    }

    suspend fun reorderPlaylistTracks(playlistId: String, orderedKeys: List<String>) = reorderLock.withLock {
        withContext(Dispatchers.IO) {
            // Persist the edit with an idempotency key. The next sync publishes
            // the latest order after playlist creates/adds reach the server.
            db.reorderPlaylistTracks(playlistId, orderedKeys, newSyncId())
        }
    }

    /** Arranges the favorites from top to bottom. */
    suspend fun reorderFavorites(orderedKeys: List<String>) = reorderLock.withLock {
        withContext(Dispatchers.IO) { db.reorderFavorites(orderedKeys, newSyncId()) }
    }

    fun savePlaylistArrangement(sort: com.markio520.cloudymusic.model.PlaylistSort, order: List<String>) {
        db.writableDatabase.transaction {
            db.putState("playlist_sort", sort.name)
            db.putState("playlist_order", JSONArray(order).toString())
        }
    }

    fun loadPlaylistArrangement(): Pair<com.markio520.cloudymusic.model.PlaylistSort, List<String>> {
        val sort = com.markio520.cloudymusic.model.PlaylistSort.entries.firstOrNull { it.name == db.getState("playlist_sort") }
            ?: com.markio520.cloudymusic.model.PlaylistSort.RECENT
        val order = runCatching { JSONArray(db.getState("playlist_order", "[]")).let { list -> List(list.length()) { list.getString(it) } } }
        return sort to order.getOrDefault(emptyList())
    }

    // --- Playlist Import (via Go shared core) ---

    suspend fun previewPlaylistFile(bytes: ByteArray, fileName: String, name: String): CoreResult<PlaylistImportPreview> =
        CloudyCore.parsePlaylistFile(bytes, fileName, name)

    suspend fun previewPlaylistText(text: String): CoreResult<PlaylistImportPreview> =
        CloudyCore.parsePlaylistImport(text)

    /** Songs an imported line can stand for, and for each of [entries] which of them do. */
    private suspend fun matchLibrary(entries: List<PlaylistImportEntry>): Pair<List<TrackItem>, List<PlaylistMatch>> = withContext(Dispatchers.IO) {
        val library = db.getAllTracks().filter { it.playable }
        val paths = LocalAudioScanner.filePaths(context, library)
        val result = CloudyCore.matchPlaylist(entries, library.map { it.toLibrarySong(paths[it.identityKey].orEmpty()) })
        library to (result.data?.takeIf { result.ok } ?: throw IOException(result.error))
    }

    internal suspend fun planImport(preview: PlaylistImportPreview): ImportPlan {
        val (library, matches) = matchLibrary(preview.entries)
        return preview.planImport(library, matches)
    }

    /** The certain songs for the pending rows of [record] by row id, and how many other rows have similar songs. */
    internal suspend fun matchPending(
        record: com.markio520.cloudymusic.model.PlaylistImportRecord,
        online: (suspend (String) -> List<TrackItem>)? = null,
    ): Pair<Map<String, TrackItem>, Int> {
        val rows = record.items.filter { it.status == com.markio520.cloudymusic.model.ImportTrackStatus.PENDING && !it.locked }
        if (rows.isEmpty()) return emptyMap<String, TrackItem>() to 0
        val (library, matches) = matchLibrary(rows.map { it.toEntry() })
        val found = mutableMapOf<String, TrackItem>()
        var similar = 0
        for ((index, row) in rows.withIndex()) {
            val local = matches.getOrNull(index)
            var song = local?.certain(library)
            var ambiguous = local?.status == "pending"
            if (song == null && online != null && row.rawTitle.isNotBlank()) {
                val entry = row.toEntry()
                // Send only title and artist. Paths and source keys stay in the local matcher.
                val candidates = online((listOf(entry.title) + entry.artists).joinToString(" ").trim())
                if (candidates.isNotEmpty()) {
                    val result = CloudyCore.matchPlaylist(listOf(entry), candidates.map { it.toLibrarySong("") })
                    val match = result.data?.singleOrNull()?.takeIf { result.ok } ?: throw IOException(result.error)
                    song = match.certain(candidates)
                    ambiguous = ambiguous || match.status == "pending"
                }
            }
            if (song != null) found[row.id] = song else if (ambiguous) similar++
        }
        return found to similar
    }

    internal suspend fun searchImportSources(query: String): List<TrackItem> = withContext(Dispatchers.IO) {
        val packs = enabledSources().filter { it.children.isNotEmpty() }
        if (query.isBlank() || packs.isEmpty()) return@withContext emptyList()
        val result = CloudyCore.searchSources(query.trim(), packs)
        val songs = result.data?.takeIf { result.ok } ?: throw IOException(result.error)
        if (packs != enabledSources().filter { it.children.isNotEmpty() }) return@withContext emptyList()
        songs.filter { it.sourceId.isNotBlank() && it.key.isNotBlank() }.map { it.toSearchTrack() }.distinctBy { it.identityKey }
    }

    /** Songs [row] may stand for, the most similar first. */
    internal suspend fun matchCandidates(row: com.markio520.cloudymusic.model.ImportTrackRecord): List<TrackItem> {
        val (library, matches) = matchLibrary(listOf(row.toEntry()))
        return matches.firstOrNull()?.tracks.orEmpty().mapNotNull(library::getOrNull)
    }

    internal suspend fun createPopulatedPlaylist(name: String, tracks: List<TrackItem>): PlaylistItem =
        withContext(Dispatchers.IO) {
            val plan = ImportPlan(tracks.distinctBy { it.identityKey }, 0, 0)
            commitPlaylistImport(name, plan)
        }

    internal suspend fun commitPlaylistImport(
        name: String,
        plan: ImportPlan,
        record: ((PlaylistItem) -> com.markio520.cloudymusic.model.PlaylistImportRecord)? = null,
    ) = withContext(Dispatchers.IO) {
        require(plan.tracks.isNotEmpty())
        libraryLock.withLock {
            db.writableDatabase.transaction {
                val playlist = newPlaylist(name)
                check(insertSongs(playlist.id, plan.tracks) == plan.tracks.size)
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
        libraryLock.withLock {
            val existing = db.getPlaylistLinks(id)
            val here = existing.map { it.identityKey }
            val gone = previous.removedItems(here)
            // Rows of removed songs stay, so that later imports skip them too.
            val skipped = record.rowsOfRemoved(gone, here)
            val next = if (gone.isEmpty()) record else {
                val dropped = (skipped + gone).mapTo(hashSetOf()) { it.id }
                record.copy(items = record.items.filterNot { it.id in dropped } + gone).recalculateCounts()
            }
            val merged = com.markio520.cloudymusic.model.mergeReimportKeepingManual(
                existingTrackKeys = here,
                importRecord = previous.copy(items = previous.items - gone.toSet()),
                next = next.items - gone.toSet(),
            )
            val keep = merged.toHashSet()
            val removed = existing.filterNot { it.identityKey in keep }
            db.writableDatabase.transaction {
                check(db.playlistExists(id))
                removeSongs(id, removed)
                insertSongs(id, plan.tracks.filter { it.identityKey in keep })
                db.reorderPlaylistTracks(id, merged, newSyncId())
                db.saveImportRecord(next)
            }
            ReimportResult(merged.size, skipped.mapTo(hashSetOf()) { it.songKey }.size, next)
        }
    }

    /**
     * Puts new matches in the place of the songs they replace and saves [record], all in one transaction.
     * [swaps] pairs the old song or placeholder, if there was one, with the new song.
     */
    internal suspend fun replaceImportedSongs(
        record: com.markio520.cloudymusic.model.PlaylistImportRecord,
        swaps: List<Pair<String?, TrackItem>>,
    ) = withContext(Dispatchers.IO) {
        val id = record.playlistId
        libraryLock.withLock {
            db.writableDatabase.transaction {
                check(db.playlistExists(id))
                // Links also cover songs that are hidden from the library.
                val before = db.getPlaylistLinks(id)
                val inUse = record.items.mapNotNullTo(hashSetOf()) { it.songKey }
                val replaced = swaps.mapNotNullTo(hashSetOf()) { it.first } - inUse
                val old = before.filter { it.identityKey in replaced }
                removeSongs(id, old)
                insertSongs(id, swaps.map { it.second })
                val byOld = swaps.mapNotNull { (key, song) -> key?.let { it to song.identityKey } }.toMap()
                val order = before.mapNotNullTo(linkedSetOf()) { row ->
                    byOld[row.identityKey]?.takeIf { row.identityKey in replaced } ?: row.identityKey.takeIf { it !in replaced }
                }
                swaps.mapTo(order) { it.second.identityKey }
                db.reorderPlaylistTracks(id, order.toList(), newSyncId())
                db.saveImportRecord(record)
            }
        }
    }

    // --- Playback Snapshot ---

    fun savePlaybackSnapshot(queueKeys: List<String>?, index: Int, positionMs: Long, mode: PlayMode) {
        db.savePlaybackSnapshot(queueKeys, index, positionMs, mode)
    }

    /** Whether a saved queue has at least one song that can still be played. */
    fun hasResumableQueue(): Boolean =
        db.hasResumableQueue()

    suspend fun loadPlaybackSnapshot(requireSavedSelection: Boolean = false): PlaybackSnapshot? = withContext(Dispatchers.IO) {
        // The background writer can replace the queue while a sync or restoration is reading it.
        db.readableDatabase.transaction(exclusive = false) {
            val keys = db.queueKeys()
            val tracks = db.getTracks(keys)
            if (tracks.isEmpty()) return@transaction null
            val state = db.queueState()
            val known = tracks.mapTo(hashSetOf()) { it.identityKey }
            val savedIndex = state["last_index"]?.toIntOrNull() ?: -1
            val selected = keys.getOrNull(savedIndex) in known
            if (requireSavedSelection && !selected) return@transaction null
            val idx = keys.asSequence().take(savedIndex.coerceAtLeast(0)).count { it in known }.coerceAtMost(tracks.lastIndex)
            val pos = if (selected) state["last_pos_ms"]?.toLongOrNull()?.coerceAtLeast(0L) ?: 0L else 0L
            val mode = PlayMode.entries.firstOrNull { it.name == state["last_play_mode"] } ?: PlayMode.SEQUENTIAL
            PlaybackSnapshot(tracks, idx, pos, mode)
        }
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

    // Always bind outgoing account actions to the device that owned the form,
    // even when an IO dispatcher or a queued sync starts work much later.
    internal class Binding(val device: CloudDevice?, val version: Long) {
        fun matches(current: CloudDevice?, revision: Long) = version == revision && device == current
    }

    private fun <T> superseded() = CoreResult<T>(false, error = "私人云连接已改变，请重新操作", code = "superseded")

    private fun resetConnectionSafely(): Boolean = try {
        cloud.resetConnection()
        true
    } catch (e: CancellationException) {
        throw e
    } catch (_: Exception) {
        // An interrupted state transaction must leave the previous ownership
        // and scope intact. Never continue into the credential write.
        false
    }

    internal suspend fun clearCloudDeviceLocal(owner: Binding): CoreResult<Boolean> = withContext(Dispatchers.IO) {
        syncLock.withLock {
            if (owner.device == null || owner.version != cloud.connectionVersion) return@withLock superseded()
            val saved = creds.loadDevice().getOrElse {
                if (CredentialFailure.classify(it) == CredentialFailure.TEMPORARY) {
                    return@withLock CoreResult(false, error = "暂时无法读取登录信息，请重试", code = "credential_error")
                }
                // The store clears permanently unreadable credentials itself.
                null
            }
            if (saved != null && saved != owner.device) return@withLock superseded()
            // Clear sync consent first. If clearing storage fails, no other
            // member can inherit the previous set of cursors or grants.
            if (!resetConnectionSafely()) {
                return@withLock CoreResult(false, error = "无法保存退出状态，请检查存储空间后重试", code = "credential_error")
            }
            if (creds.clearDevice().isFailure) {
                CoreResult(false, error = "无法清除本机登录信息，请重试", code = "credential_error")
            } else CoreResult(true, true)
        }
    }

    private suspend fun <T> saveLogin(device: CloudDevice, response: CoreResult<T>, expected: Long): CoreResult<T> {
        val stored = syncLock.withLock {
            kotlinx.coroutines.currentCoroutineContext().ensureActive()
            if (expected != cloud.connectionVersion) return superseded()
            // Invalidate previous consent before saving a different member.
            resetConnectionSafely() && creds.saveDevice(device).isSuccess
        }
        if (!stored) {
            CloudyCore.logout(device)
            return CoreResult(false, error = "本机无法安全保存登录信息，请重新连接", code = "credential_error")
        }
        return response
    }

    private suspend fun <T> withCloudDevice(
        owner: Binding,
        action: suspend (CloudDevice) -> CoreResult<T>,
    ): CoreResult<T> = withContext(Dispatchers.IO) {
        val device = creds.loadDevice().getOrElse {
            if (CredentialFailure.classify(it) == CredentialFailure.TEMPORARY) {
                return@withContext CoreResult(false, error = CREDENTIAL_UNAVAILABLE, code = "credential_unavailable")
            }
            return@withContext CoreResult(false, error = CREDENTIAL_READ_ERROR, code = "credential_error")
        } ?: return@withContext CoreResult(false, error = "尚未连接私人云")
        if (!owner.matches(device, cloud.connectionVersion)) return@withContext superseded()
        action(device)
    }

    suspend fun pairWithCloud(invite: String, deviceName: String = defaultDeviceName(), expected: Long = cloud.connectionVersion): CoreResult<PairOutcome> =
        withContext(Dispatchers.IO) {
            val res = CloudyCore.pair(invite, deviceName)
            val outcome = res.data
            if (res.ok && outcome != null) saveLogin(outcome.device, res, expected) else res
        }

    suspend fun loginWithPassword(
        base: String,
        username: String,
        password: String,
        deviceName: String = defaultDeviceName(),
        expected: Long = cloud.connectionVersion,
    ): CoreResult<CloudDevice> = withContext(Dispatchers.IO) {
        val res = CloudyCore.login(base, username, password, deviceName)
        val device = res.data
        if (res.ok && device != null) saveLogin(device, res, expected) else res
    }

    suspend fun pollPendingApproval(base: String, pollToken: String): CoreResult<ApprovalPollOutcome> =
        CloudyCore.pollApproval(base, pollToken)

    /** The UI checks that the approval is still pending before accepting this reply. */
    internal suspend fun acceptApproval(base: String, data: ApprovalPollOutcome, expected: Long): CoreResult<CloudDevice> =
        withContext(Dispatchers.IO) {
            if (data.status != "approved" || data.token.isBlank() || data.library.isBlank()) {
                return@withContext CoreResult(false, error = "未能确认授权结果，请重新登录")
            }
            val device = CloudDevice(base = base.trimEnd('/'), token = data.token, library = data.library)
            saveLogin(device, CoreResult(true, device), expected)
        }

    internal suspend fun fetchAccountProfile(owner: Binding) = withCloudDevice(owner) { CloudyCore.accountInfo(it) }

    internal suspend fun fetchMyDevices(owner: Binding) = withCloudDevice(owner) { CloudyCore.myDevices(it) }

    internal suspend fun updateNickname(owner: Binding, nickname: String) = withCloudDevice(owner) { CloudyCore.updateNickname(it, nickname) }

    internal suspend fun setInitialPassword(owner: Binding, username: String, password: String, nickname: String = "") =
        withCloudDevice(owner) { CloudyCore.setInitialPassword(it, username, password, nickname) }

    internal suspend fun changePassword(owner: Binding, currentPassword: String, newPassword: String) =
        withCloudDevice(owner) { CloudyCore.changePassword(it, currentPassword, newPassword) }

    suspend fun resetPasswordWithCode(base: String, username: String, code: String, newPassword: String): CoreResult<Boolean> =
        CloudyCore.resetPasswordWithCode(base, username, code, newPassword)

    internal suspend fun renameDevice(owner: Binding, hash: String, name: String) = withCloudDevice(owner) { CloudyCore.renameDevice(it, hash, name) }

    internal suspend fun removeDevice(owner: Binding, hash: String) = withCloudDevice(owner) { CloudyCore.removeDevice(it, hash) }

    internal suspend fun createDeviceInvite(owner: Binding) = withCloudDevice(owner) { CloudyCore.inviteDevice(it) }

    internal suspend fun resolveDeviceApproval(owner: Binding, approvalId: String, approve: Boolean) =
        withCloudDevice(owner) { CloudyCore.resolveApproval(it, approvalId, approve) }

    internal suspend fun requestQuotaIncrease(owner: Binding, requestedLimit: Int, reason: String) =
        withCloudDevice(owner) { CloudyCore.requestQuotaIncrease(it, requestedLimit, reason) }

    suspend fun requestQuotaWithLogin(
        base: String,
        username: String,
        password: String,
        requestedLimit: Int,
        reason: String,
    ): CoreResult<ApprovalRequestInfo> =
        CloudyCore.requestQuotaWithLogin(base, username, password, requestedLimit, reason)

    internal suspend fun logoutCloud(owner: Binding): CoreResult<Boolean> = withContext(Dispatchers.IO) {
        val result = withCloudDevice(owner) { CloudyCore.logout(it) }
        val cleared = clearCloudDeviceLocal(owner)
        if (!cleared.ok) return@withContext cleared
        if (result.ok && result.data == true || result.code == "unauthorized") {
            CoreResult(true, true)
        } else {
            CoreResult(false, error = "仅本机已断开，远端设备名额尚未释放", code = "local_only")
        }
    }

    /** Merges the whole library with the cloud again, then syncs as usual. Nothing is removed on either side. */
    internal suspend fun syncWithCloud(
        restart: Boolean = false,
        automaticFor: CloudDevice? = null,
        requestedScope: CloudSyncScopePrefs? = null,
        owner: Binding,
    ): CoreResult<SyncSummary> = syncLock.withLock {
        withCloudDevice(owner) { dev ->
            val prefs = CloudSyncCoordinator.loadScopePrefs(db)
            if (automaticFor != null) {
                // The job may have waited for a manual request which revoked the device.
                val status = CloudSyncCoordinator.loadAutoSyncStatus(db)
                val route = network.now()
                if (dev != automaticFor || prefs != requestedScope || !prefs.autoSyncEnabled ||
                    status.isStopped || status.nextRetryAtMs > System.currentTimeMillis() ||
                    !route.online || prefs.wifiOnlySync && !route.wifi) {
                    return@withCloudDevice CoreResult(false, error = "已取消过期的自动同步", code = "superseded")
                }
            }
            if (!CloudSyncCoordinator.isFirstConnectConfirmed(db.asKeyValueStore())) {
                return@withCloudDevice CoreResult(false, error = "请先确认首次合并范围", code = "preview_required")
            }
            val res = try {
                if (restart) cloud.requestRejoin()
                finishLibrarySync(
                    syncLibrary(dev, prefs),
                    imports = { prefs.syncPlaylists && stillConnected(dev, prefs) && syncImports(dev, prefs) },
                    optional = { upload -> if (stillConnected(dev, prefs)) cloud.syncOptional(dev, prefs, upload) },
                )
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
                    return@withCloudDevice if (res.code.stopsAuthorization()) res
                        else CoreResult(false, data = res.data, error = "无法保存同步状态，请检查本机存储")
                }
            }
            res
        }
    }

    internal fun stillConnected(dev: CloudDevice, prefs: CloudSyncScopePrefs): Boolean =
        creds.loadDevice().getOrNull() == dev && CloudSyncCoordinator.loadScopePrefs(db) == prefs

    /**
     * The original rows of imported playlists. The songs are done by then, so a failure here only waits for
     * the next sync. Returns whether something changed on this phone.
     */
    internal suspend fun syncImports(
        dev: CloudDevice,
        prefs: CloudSyncScopePrefs,
        exchange: suspend (CloudDevice, List<String>, Map<String, ImportManifest>, String) -> CoreResult<ImportsOutcome> =
            CloudyCore::syncImports,
        stillConnected: (CloudDevice, CloudSyncScopePrefs) -> Boolean = this::stillConnected,
    ): Boolean {
        val sent = db.loadImportRecords().records
        val result = exchange(dev, db.getPlaylists().map { it.id }, sent.mapValues { it.value.manifest() }, db.getState(IMPORTS_CURSOR))
        if (!result.ok && result.code.stopsAuthorization()) {
            throw CloudSyncFailure(result.error.ifBlank { "设备授权已失效，请重新登录私人云" }, result.code)
        }
        val got = result.data?.takeIf { result.ok } ?: return false
        libraryLock.withLock {
            if (!stillConnected(dev, prefs)) return false
            db.writableDatabase.transaction {
                val playlists = db.getPlaylists().associateBy { it.id }
                val now = db.loadImportRecords().records
                for ((id, revision) in got.revisions) {
                    val record = now[id] ?: continue
                    db.saveImportRecord(record.copy(syncRev = revision.first, syncHash = revision.second))
                }
                var waiting = false
                for ((id, manifest) in got.lists) {
                    val playlist = playlists[id] ?: continue
                    // Changed during the request: compare again next time.
                    if (now[id] != sent[id]) {
                        waiting = true
                        continue
                    }
                    db.saveImportRecord(manifest.record(playlist, now[id], db.getPlaylistLinks(id), ::cloudSong))
                }
                if (!waiting && got.cursorJson.isNotEmpty()) db.putState(IMPORTS_CURSOR, got.cursorJson)
                db.putState(IMPORTS_NOTICE, got.notice)
            }
        }
        return got.lists.isNotEmpty()
    }

    internal suspend fun syncLibrary(
        dev: CloudDevice,
        prefs: CloudSyncScopePrefs,
        exchange: suspend (CloudDevice, Long, List<CloudChange>) -> CoreResult<ExchangeOutcome> = CloudyCore::exchange,
        exchangeOrder: suspend (CloudDevice, Long, List<OrderUpdate>) -> CoreResult<OrderExchange> = CloudyCore::exchangeOrder,
        check: suspend (List<CloudChange>) -> CoreResult<List<CheckedChange>> = CloudyCore::checkChanges,
        stillConnected: (CloudDevice, CloudSyncScopePrefs) -> Boolean = this::stillConnected,
    ): CoreResult<SyncSummary> {
        val rejoining = cloud.rejoining(prefs)
        if (rejoining.isNotEmpty()) {
            val joined = rejoinLibrary(dev, prefs, rejoining, exchange, stillConnected)
            if (!joined.ok) return CoreResult(false, error = joined.error, code = joined.code)
        }
        val include = cloud.pendingForMember()
        val checked = checkPending(db.getPendingSyncOps().filter { include(it.id) && prefs.includesList(it.list) }, check)
        if (!checked.ok) return CoreResult(false, error = checked.error, code = checked.code)
        val pending = checked.data.orEmpty()
        val copied = hashSetOf<String>()
        val cursors = cloud.cursors()
        var cursor = cursors.start(prefs)
        var pulled = 0
        var conflicts = 0
        val editedLists = pending.map { it.list }.toSet() + db.pendingOrders().filterValues(include).keys
        val alternateKeys by lazy { db.alternateTrackKeys() }
        val sent = linkedSetOf<String>()
        // Edits of this phone the cloud has already shown in its history.
        val confirmed = hashSetOf<String>()
        var pages = 0
        // The cloud refused uploads for lack of space. Keep receiving, local edits stay queued.
        var storageFull = false
        var more = prefs.syncFavorites || prefs.syncPlaylists
        while (more) {
            if (!stillConnected(dev, prefs)) return CoreResult(false, error = "连接或范围已变更，请重新同步")
            if (++pages > MAX_SYNC_PAGES) return CoreResult(false, error = "本次同步内容较多，请再次同步以继续")
            val toSend = if (storageFull) emptyList() else {
                pending.asSequence().filter { it.id !in sent && it.id !in confirmed }.take(100).toList()
            }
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
            toSend.mapTo(sent) { it.id }
            libraryLock.withLock {
                if (!stillConnected(dev, prefs)) return CoreResult(false, error = "连接或范围已变更，请重新同步")
                db.writableDatabase.transaction {
                    // Read again: the user may have edited something during the request. These edits are
                    // already done here and come later in the cloud's history than anything seen before
                    // them, so until the cloud shows them they win over changes to the same thing.
                    val open = OpenEdits(db.getPendingSyncOps().filter { include(it.id) })
                    val shown = mutableListOf<String>()
                    for ((index, ch) in batch.changes.withIndex()) {
                        if (open.confirm(ch.id)) {
                            shown += ch.id
                            continue
                        }
                        if (!prefs.includesList(ch.list) || cursor + index + 1L <= cursors.forList(ch.list)) continue
                        val mine = open.against(ch)
                        if (mine != null) {
                            if (mine.disagrees(ch)) {
                                conflicts++
                                noteKeptEdit(mine, ch)
                            }
                            continue
                        }
                        if (ch.list != "likes" && ch.kind in setOf("delete", "rename", "remove") &&
                            (ch.list in editedLists || open.edits(ch.list))) {
                            if (copied.add(ch.list)) cloud.saveConflict(ch.list, ch.kind)
                            if (ch.kind != "remove") {
                                conflicts++
                                db.addConflictNotice(
                                    summary = "歌单同步修订冲突已自动合并",
                                    detail = "其他设备修改了歌单 ${ch.name.ifBlank { ch.list.take(8) }}，已保留最新远端修订。",
                                )
                            }
                        }
                        applyRemoteChange(ch) { source, key -> alternateKeys[source to key] }
                        pulled++
                    }
                    confirmed += shown
                    more = batch.changes.isNotEmpty() ||
                        !storageFull && pending.any { it.id !in sent && it.id !in confirmed }
                    // What the cloud took without showing it was already in its history before.
                    db.clearPendingSyncOps(if (more) shown else (shown + sent))
                    cloud.advance(cursors, prefs, batch.after)
                }
            }
            cursor = batch.after
        }
        if (pulled > 0) db.linkForeignSongs()

        val summary = SyncSummary(sent.size, pulled, conflicts, cursor)
        val orders = syncOrders(dev, prefs, include, storageFull, copied, exchangeOrder, stillConnected)
        val total = summary.copy(conflicts = conflicts + (orders.data ?: 0))
        return when {
            orders.code.stopsAuthorization() -> CoreResult(false, data = total, error = orders.error, code = orders.code)
            orders.code == STORAGE_FULL || storageFull -> CoreResult(false, data = total, error = STORAGE_FULL_MESSAGE, code = STORAGE_FULL)
            !orders.ok -> CoreResult(false, data = total, error = orders.error, code = orders.code)
            else -> CoreResult(true, data = total)
        }
    }

    /** Edits made here that the cloud has not shown yet. Between two edits of the same thing the later one counts. */
    private class OpenEdits(ops: List<CloudChange>) {
        private val byId = ops.associateByTo(linkedMapOf()) { it.id }
        private val byTarget = ops.groupByTo(hashMapOf(), ::target)
        private val listed = ops.groupingBy { it.list }.eachCountTo(hashMapOf())

        private fun target(op: CloudChange): List<String> = when (op.kind) {
            "add", "remove" -> listOf(op.list, op.song?.source.orEmpty(), op.song?.key.orEmpty())
            "delete" -> listOf(op.list, "delete")
            else -> listOf(op.list, "name")
        }

        fun confirm(id: String): Boolean {
            val op = byId.remove(id) ?: return false
            byTarget[target(op)]?.remove(op)
            listed.merge(op.list, -1, Int::plus)
            return true
        }

        fun edits(list: String) = (listed[list] ?: 0) > 0

        /** The edit that makes [ch] obsolete. */
        fun against(ch: CloudChange): CloudChange? = when (ch.kind) {
            // A deleted playlist never comes back.
            "delete" -> null
            else -> byTarget[listOf(ch.list, "delete")]?.lastOrNull()
                ?: byTarget[target(ch)]?.lastOrNull { op ->
                    val mine = op.song
                    val theirs = ch.song
                    mine == null || theirs == null || sameRecording(mine, theirs)
                }
        }
    }

    private fun CloudChange.disagrees(other: CloudChange) = when (kind) {
        "add", "remove" -> kind != other.kind
        "delete" -> true
        else -> name != other.name
    }

    private fun noteKeptEdit(mine: CloudChange, theirs: CloudChange) = when (mine.kind) {
        "delete" -> db.addConflictNotice(
            summary = "歌单同步冲突已保留本地删除",
            detail = "同步期间本机已删除歌单 ${theirs.name.ifBlank { theirs.list.take(8) }}，已跳过远端变更。",
        )
        "add", "remove" -> db.addConflictNotice(
            summary = "曲目同步冲突已保留本地修订",
            detail = "同步期间本机已编辑《${theirs.song?.title.orEmpty().ifBlank { theirs.song?.key.orEmpty() }}》，已保留本机操作。",
        )
        else -> db.addConflictNotice(
            summary = "歌单重命名冲突已保留本地修订",
            detail = "同步期间本机修改了歌单 ${theirs.name.ifBlank { theirs.list.take(8) }} 的名称，已保留本机最新名称。",
        )
    }

    /** Sets aside what the cloud would refuse, as one refused change fails the whole upload, and returns the rest. */
    private suspend fun checkPending(
        ops: List<CloudChange>,
        check: suspend (List<CloudChange>) -> CoreResult<List<CheckedChange>>,
    ): CoreResult<List<CloudChange>> {
        val fine = mutableListOf<CloudChange>()
        for (part in ops.chunked(500)) {
            val res = check(part.map { it.copy(name = playlistName(it.name)) })
            val results = res.data
            if (!res.ok || results?.size != part.size) return CoreResult(false, error = res.error.ifBlank { "无法检查本机改动" }, code = res.code)
            db.writableDatabase.transaction {
                for (result in results) {
                    val op = result.change
                    if (result.reason.isEmpty()) {
                        fine += op
                        continue
                    }
                    val source = op.song?.source.orEmpty()
                    val key = op.song?.key.orEmpty()
                    // The cloud cannot have such a song, so there is nothing to remove from it.
                    if (op.kind == "remove") db.unblockSync("add", op.list, source, key)
                    else db.blockSync(BlockedSync(op.kind, op.list, source, key, op.song?.title ?: op.name, result.reason))
                    db.clearPendingSyncOps(listOf(op.id))
                }
            }
        }
        return CoreResult(true, data = fine)
    }

    /** The songs of a list in the order the cloud keeps: playlists from the top, favorites from the oldest. */
    private fun cloudOrder(list: String): List<TrackItem> =
        if (list == "likes") db.getFavoriteLinkTracks().reversed() else db.getPlaylistLinks(list)

    /** Returns how many orders of this phone gave way to another device's. */
    private suspend fun syncOrders(
        dev: CloudDevice,
        prefs: CloudSyncScopePrefs,
        include: (String) -> Boolean,
        full: Boolean,
        copied: MutableSet<String>,
        exchangeOrder: suspend (CloudDevice, Long, List<OrderUpdate>) -> CoreResult<OrderExchange>,
        stillConnected: (CloudDevice, CloudSyncScopePrefs) -> Boolean,
    ): CoreResult<Int> {
        var conflicts = 0
        var storageFull = full
        var cursor = db.getState("order_cursor").toLongOrNull() ?: 0L
        val pending = db.pendingOrders().filter { (list, id) -> include(id) && prefs.includesList(list) }.entries.toList()
        var sent = 0
        var pages = 0
        var more = prefs.syncPlaylistOrder && (prefs.syncPlaylists || prefs.syncFavorites)
        while (more) {
            if (!stillConnected(dev, prefs)) return CoreResult(false, error = "连接或范围已变更，请重新同步")
            if (++pages > MAX_SYNC_PAGES) return CoreResult(false, error = "歌单排序较多，请再次同步以继续")
            val updates = (if (storageFull) emptyList() else pending.subList(sent, minOf(sent + 64, pending.size))).map { (list, id) ->
                OrderUpdate(id, list, cloudOrder(list).map { cloudSong(it).orderSong() }.distinct())
            }
            val res = exchangeOrder(dev, cursor, updates)
            if (res.code == STORAGE_FULL && updates.isNotEmpty()) {
                storageFull = true
                continue
            }
            val batch = res.data
            if (!res.ok || batch == null) return CoreResult(false, error = res.error, code = res.code)
            if (!batch.supported) {
                if (pending.isNotEmpty()) return CoreResult(false, error = "当前服务端暂不支持同步排序，已保留本机调整", code = "unsupported")
                break
            }
            // The core sends as many as fit in one request.
            val taken = updates.take(batch.used ?: updates.size)
            if (pageStalled(cursor, batch.after, batch.records.size) || updates.isNotEmpty() && taken.isEmpty()) {
                return CoreResult(false, error = "歌单排序同步进度异常，请稍后重试")
            }
            if (!stillConnected(dev, prefs)) return CoreResult(false, error = "连接或范围已变更，请重新同步")
            db.writableDatabase.transaction {
                val blocked = batch.blocked.associate { it.id to it.reason }
                for (update in taken) {
                    val reason = blocked[update.id]
                    if (reason == null) db.unblockSync("order", update.list)
                    else db.blockSync(BlockedSync("order", update.list, "", "", "", reason))
                    db.acknowledgeOrder(update.list, update.id)
                }
                for (rec in batch.records) {
                    // Preserve edits made during the request and unsent local orders.
                    if (!prefs.includesList(rec.list) || db.getState("pending_order:${rec.list}").isNotEmpty()) continue
                    val tracks = cloudOrder(rec.list)
                    val keys = mergePlaylistOrder(tracks, rec.songs, ::cloudSong)
                    if (keys != tracks.map { it.identityKey }) {
                        if (taken.any { it.list == rec.list } && rec.list != "likes" && copied.add(rec.list)) {
                            cloud.saveConflict(rec.list, "order")
                            conflicts++
                        }
                        if (rec.list == "likes") db.reorderFavorites(keys.reversed()) else db.reorderPlaylistTracks(rec.list, keys)
                    }
                }
                db.putState("order_cursor", batch.after.toString())
            }
            sent += taken.size
            cursor = batch.after
            // Replies may be truncated by byte size before reaching 100 records.
            more = (!storageFull && sent < pending.size) || batch.records.isNotEmpty()
        }
        return if (storageFull && !full) CoreResult(false, data = conflicts, error = STORAGE_FULL_MESSAGE, code = STORAGE_FULL)
            else CoreResult(true, data = conflicts)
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
                        db.getFavoriteLinkTracks().reversed()
                    }
                    db.getFavoriteLinkTracks().map { it.identityKey }.let { if (it.size > 1) db.reorderFavorites(it, newSyncId()) }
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
                            id = newSyncId()
                            db.changePlaylistId(playlist.id, id)
                            cloud.playlistIdChanged(playlist.id, id)
                        }
                        if (cloudName == null) {
                            db.enqueueSyncOp(CloudChange(id = newSyncId(), kind = "create", list = id, name = playlist.name))
                        } else if (cloudName != playlist.name) {
                            db.enqueueSyncOp(CloudChange(id = newSyncId(), kind = "rename", list = id, name = playlist.name))
                        }
                        val order = db.getPlaylistLinks(id).map { it.identityKey }
                        mergeSongs(id, remote.songs(id), removals, alternate) { db.getPlaylistLinks(id) }
                        if (order.size > 1) db.reorderPlaylistTracks(id, order, newSyncId())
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
            if (song == null || identitiesOf(song, find).any { it in keys }) db.clearPendingSyncOps(listOf(op.id))
        }
        val shared = hashSetOf<String>()
        for (song in remote) {
            val change = CloudChange(id = "", kind = "add", list = list, song = song)
            val known = identitiesOf(song, find).filter { it in keys }
            when {
                known.isNotEmpty() -> shared += known
                gone.mapNotNull { it.song }.any { it.source == song.source && it.key == song.key && sameRecording(it, song) } -> Unit
                else -> applyRemoteChange(change, find)
            }
        }
        for (track in here) {
            if (track.identityKey in shared || list == "likes" && track.isLocal && track.sourceKey.isBlank()) continue
            queueSong("add", list, track)
        }
    }

    private fun fallbackKey(s: CloudSong) = "src:${s.source.toByteArray().size}:${s.source}:${s.key}"

    /** Every identity [s] may have on this device, best first, without those that are a different recording here. */
    private fun identitiesOf(s: CloudSong, alternateKey: (String, String) -> String?): List<String> = listOfNotNull(
        alternateKey(s.source, s.key),
        fallbackKey(s),
        // Two other phones may both use this key.
        if (s.source == "local") "${fallbackKey(s)}:${normalizeTrackKeyPart(s.title)}" else null,
    ).filter { holds(it, s) }

    /** False only when [identityKey] is known here as a different recording than [s]. */
    private fun holds(identityKey: String, s: CloudSong): Boolean {
        if (s.source != "local") return true
        val track = db.getTrack(identityKey) ?: db.hiddenTrack(identityKey) ?: return true
        return sameRecording(cloudSong(track), s)
    }

    /** Favorites and every playlist, the songs as the cloud knows them. */
    internal fun backupLibrary(): List<BackupList> {
        val likes = BackupList(LIKES, "我喜欢的音乐", songs = db.getFavoriteLinkTracks().map(::cloudSong))
        return listOf(likes) + db.getPlaylists().map { p ->
            BackupList(p.id, p.name, p.description, p.pinnedAt, db.getPlaylistLinks(p.id).map(::cloudSong))
        }
    }

    /**
     * Adds what [lists] have and this phone has not. Nothing here is removed or renamed. Songs already in
     * a list keep their order, the others follow in the order of the backup. Playlists are the same only by
     * ID, never by name. With [sameIds] a missing playlist gets its old ID back; a cloud that saw it deleted
     * would not take that ID again, so there it gets a new one, which later restores find again, also after
     * leaving that cloud.
     * Call inside a transaction.
     */
    internal fun mergeBackup(lists: List<BackupList>, sameIds: Boolean) {
        val alternate = db.alternateTrackKeys()
        fun track(s: CloudSong): TrackItem? {
            val keys = identitiesOf(s) { source, key -> alternate[source to key] }
            return keys.firstNotNullOfOrNull { db.getTrack(it) ?: db.hiddenTrack(it) }
                ?: (keys.firstOrNull { it != alternate[s.source to s.key] })?.let { foreignTrack(it, s) }
        }
        val restored = if (sameIds) cloud.restoredByAnyMember() else cloud.restoredPlaylists().mapValues { listOf(it.value) }
        // A playlist here stands for one of the backup only, first of all for the one with its ID.
        val taken = lists.mapTo(hashSetOf()) { it.id }
        for (list in lists) {
            val tracks = list.songs.mapNotNull(::track).distinctBy { it.identityKey }
            if (list.id == LIKES) {
                val before = db.getFavoriteLinkTracks().map { it.identityKey }
                val added = tracks.filterNot { db.isLinked(LIKES, it.identityKey) }
                db.upsertTracks(added.filter { db.getTrack(it.identityKey) == null && db.hiddenTrack(it.identityKey) == null })
                added.forEach { setLiked(it, true) }
                if (added.isNotEmpty()) db.reorderFavorites(before + added.map { it.identityKey }, newSyncId())
                continue
            }
            val target = list.id.takeIf(db::playlistExists)
                ?: restored[list.id]?.firstOrNull { it !in taken && db.playlistExists(it) }
                ?: newPlaylist(list.name, if (sameIds) list.id else newSyncId()).id.also {
                    db.updatePlaylistDetails(it, list.description, "", list.pinnedAt)
                    if (!sameIds) cloud.rememberRestored(list.id, it)
                }
            taken += target
            val before = db.playlistOrder(target)
            if (insertSongs(target, tracks) == 0) continue
            db.reorderPlaylistTracks(target, before + tracks.map { it.identityKey }.filterNot(before::contains), newSyncId())
        }
    }

    private fun foreignTrack(identityKey: String, s: CloudSong) = TrackItem(
        identityKey = identityKey,
        title = s.title.ifBlank { s.key },
        artist = s.artist.ifBlank { com.markio520.cloudymusic.model.UNKNOWN_ARTIST },
        album = s.album,
        durationMs = s.duration,
        sourceId = s.source,
        sourceKey = s.key,
    )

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
                val keys = identitiesOf(s, alternateKey)
                // Also when the song is only hidden from the library: leave it hidden.
                if (keys.any { db.isLinked(ch.list, it) }) return
                val known = keys.firstNotNullOfOrNull { db.getTrack(it) ?: db.hiddenTrack(it) }
                val idKey = known?.identityKey ?: keys.firstOrNull { it != alternateKey(s.source, s.key) } ?: return
                if (known == null || db.getTrack(idKey) == null) {
                    db.upsertTracks(listOf(known ?: foreignTrack(idKey, s)))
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
                for (idKey in identitiesOf(s, alternateKey)) {
                    if (ch.list == "likes") db.setFavorite(idKey, false) else db.removeTrackFromPlaylist(ch.list, idKey)
                }
            }
        }
    }

    suspend fun getConflictNotices(): List<SyncConflictNotice> = withContext(Dispatchers.IO) { cloud.currentConflictNotices() }
    internal suspend fun dismissConflictNotice(id: Long, owner: Binding): List<SyncConflictNotice>? =
        withContext(Dispatchers.IO) {
            db.writableDatabase.transaction {
                val member = owner.device?.library
                if (member.isNullOrBlank() || owner.version != cloud.connectionVersion ||
                    db.getState("cloud_member") != member
                ) return@transaction null
                val visible = cloud.currentConflictNotices()
                if (visible.none { it.id == id }) return@transaction visible
                check(db.dismissConflictNotice(id) == 1)
                // Refill the bounded page, still applying the current member's notice ranges.
                cloud.currentConflictNotices()
            }
        }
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

    /** Restore the switches and order together. Unmentioned sources keep their state at the end. */
    internal fun restoreSourceState(pack: InstalledSourcePack, enabled: Boolean, children: List<CloudProfileChild>): Boolean {
        val rows = JSONArray(pack.childrenJson)
        val byId = (0 until rows.length()).map(rows::getJSONObject).associateBy { it.getString("id") }
        val named = children.distinctBy { it.id }.mapNotNull { c -> byId[c.id]?.put("enabled", c.enabled) }
        val order = JSONArray(named + (byId.values - named.toSet())).toString()
        return db.restoreSourceState(pack.id, pack.fingerprint, enabled, order)
    }

    suspend fun getSourcePacks(): List<InstalledSourcePack> = withContext(Dispatchers.IO) { db.getSourcePacks() }
    suspend fun setSourcePackEnabled(id: String, enabled: Boolean) = withContext(Dispatchers.IO) { db.setSourcePackEnabled(id, enabled) }
    suspend fun deleteSourcePack(id: String) = withContext(Dispatchers.IO) { db.deleteSourcePack(id) }

    /** What every call to a source takes. The core checks the signature of each package again. */
    private fun enabledSources(): List<SourcePackSpec> = db.getSourcePacks().filter { it.enabled }.map { pack ->
        SourcePackSpec(pack.document, enabledChildren(pack).map { it.getString("id") })
    }

    private fun enabledChildren(pack: InstalledSourcePack): List<JSONObject> = JSONArray(pack.childrenJson).let { children ->
        List(children.length()) { children.getJSONObject(it) }.filter { it.getBoolean("enabled") }
    }

    /** Ids of the enabled packages none of whose sources can be asked now, after failing again and again. */
    suspend fun unavailableSourcePacks(): Set<String> = withContext(Dispatchers.IO) {
        val waiting = CloudyCore.sourceStatus(enabledSources()).data.orEmpty()
            .filter { it.retryAt > System.currentTimeMillis() }.mapTo(hashSetOf()) { it.id }
        if (waiting.isEmpty()) return@withContext emptySet()
        db.getSourcePacks().filter { it.enabled }.filter { pack ->
            enabledChildren(pack).let { all -> all.isNotEmpty() && all.all { it.getString("sourceId") in waiting } }
        }.mapTo(hashSetOf()) { it.id }
    }

    suspend fun searchDeclarativeSources(query: String): CoreResult<List<RemoteTrack>> = withContext(Dispatchers.IO) {
        CloudyCore.searchSources(query, enabledSources())
    }

    /** [exclude] are sources whose address for this song did not play. */
    suspend fun resolveDeclarativeTrack(track: TrackItem, exclude: Set<String> = emptySet()): ResolvedStream? = withContext(Dispatchers.IO) {
        if (track.rawSourceJson.isBlank()) return@withContext null
        val quality = when (getAudioQualityPreference()) {
            AudioQualityPreference.HIRES_FIRST -> "hires"
            AudioQualityPreference.LOSSLESS_FIRST -> "lossless"
            else -> "high"
        }
        CloudyCore.resolveSourceStream(track.rawSourceJson, enabledSources(), quality, getSourceFailover(), exclude).data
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
}
