package com.markio520.cloudymusic.data.cloud

import androidx.core.database.sqlite.transaction
import com.markio520.cloudymusic.core.*
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.IMPORTS_CURSOR
import com.markio520.cloudymusic.data.IMPORTS_NOTICE
import com.markio520.cloudymusic.data.SyncSummary
import com.markio520.cloudymusic.data.local.asKeyValueStore
import com.markio520.cloudymusic.model.*
import java.io.File
import kotlinx.coroutines.flow.MutableStateFlow
import org.json.JSONArray
import org.json.JSONException
import org.json.JSONObject
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator as Coordinator

internal class CloudSyncFailure(message: String, val code: String = "") : Exception(message)
internal fun <T> CoreResult<T>.checked(): T = data?.takeIf { ok }
    ?: throw CloudSyncFailure(error.ifBlank { "无法获取云端数据" }, code)

internal fun CloudSyncScopePrefs.includesList(list: String) =
    if (list == "likes") syncFavorites else syncPlaylists

// Server sequence numbers are contiguous within one member. A disabled scope
// must keep its own watermark so re-enabling it can fetch the missing changes.
internal data class LibraryCursors(val likes: Long, val playlists: Long) {
    fun forList(list: String) = if (list == "likes") likes else playlists
    fun start(prefs: CloudSyncScopePrefs) = when {
        !prefs.syncPlaylists -> likes
        !prefs.syncFavorites -> playlists
        else -> minOf(likes, playlists)
    }
}

internal const val LIKES = "likes"
internal const val PLAYLISTS = "playlists"
internal fun kindOf(list: String) = if (list == "likes") LIKES else PLAYLISTS

/** What the cloud holds after its whole history, the way every device reads it. */
internal class CloudLibrary {
    /** Names by ID, without deleted playlists. */
    val playlists = linkedMapOf<String, String>()
    val deleted = mutableSetOf<String>()
    private val content = hashMapOf<String, LinkedHashMap<Pair<String, String>, CloudSong>>()

    fun songs(list: String): Collection<CloudSong> = content[list]?.values.orEmpty()

    fun apply(change: CloudChange) {
        val list = change.list
        if (list in deleted || change.kind != "create" && list != "likes" && list !in playlists) return
        when (change.kind) {
            "create", "rename" -> if (list != "likes" && (change.name.isNotBlank() || list !in playlists)) playlists[list] = change.name
            "delete" -> {
                playlists.remove(list)
                content.remove(list)
                deleted += list
            }
            "add" -> change.song?.let { content.getOrPut(list) { linkedMapOf() }.putIfAbsent(it.source to it.key, it) }
            "remove" -> change.song?.let { content[list]?.remove(it.source to it.key) }
        }
    }
}

internal class PreviewCounts {
    val favorites = mutableSetOf<Pair<String, String>>()
    val playlists = mutableSetOf<String>()
    fun apply(change: CloudChange) {
        if (change.list == "likes") {
            val song = change.song ?: return
            when (change.kind) {
                "add" -> favorites.add(song.source to song.key)
                "remove" -> favorites.remove(song.source to song.key)
            }
        } else when (change.kind) {
            "create" -> playlists.add(change.list)
            "delete" -> playlists.remove(change.list)
        }
    }
}

private const val REJOIN = "cloud_rejoin"
private const val NOTICE_RANGES = "cloud_notice_ranges"
private const val RESTORED = "cloud_restored_playlists:"
private const val LAST_MEMBER = "cloud_last_member"

class CloudSyncSession(private val repo: CloudyRepository, val filesDir: File) {
    private val db = repo.db
    private val store = db.asKeyValueStore()
    val history = MutableStateFlow<List<CloudSong>>(emptyList())
    val continuation = MutableStateFlow<RemoteContinuationInfo?>(null)
    val confirmed get() = Coordinator.isFirstConnectConfirmed(store)
    @Volatile internal var connectionVersion = 0L
        private set
    @Volatile private var resetting = false

    private fun requireConnection(expected: Long) {
        if (resetting || expected != connectionVersion) throw CloudSyncFailure("私人云连接已改变，请重新确认")
    }

    internal fun cursors(): LibraryCursors {
        val prior = db.getSyncCursor()
        return LibraryCursors(db.getState("likes_cursor").toLongOrNull() ?: prior, prior)
    }

    internal fun advance(initial: LibraryCursors, prefs: CloudSyncScopePrefs, after: Long) {
        db.putState("likes_cursor", (if (prefs.syncFavorites) maxOf(initial.likes, after) else initial.likes).toString())
        if (prefs.syncPlaylists) db.setSyncCursor(maxOf(initial.playlists, after))
    }

    /** Kept until the merge is saved, also for a kind that is not synced at the moment. */
    internal fun requestRejoin() {
        Coordinator.saveLocalBackup(filesDir, snapshot(library = true), "pre_restart")
        db.writableDatabase.transaction {
            db.putState(REJOIN, "$LIKES $PLAYLISTS")
            db.putState(IMPORTS_CURSOR, "")
        }
    }

    internal fun rejoining(prefs: CloudSyncScopePrefs): Set<String> =
        db.getState(REJOIN).split(' ').filterTo(linkedSetOf()) {
            it == LIKES && prefs.syncFavorites || it == PLAYLISTS && prefs.syncPlaylists
        }

    internal fun finishRejoin(kinds: Set<String>, head: Long) {
        val prior = cursors()
        db.putState("likes_cursor", (if (LIKES in kinds) head else prior.likes).toString())
        if (PLAYLISTS in kinds) db.setSyncCursor(head)
        db.putState(REJOIN, (db.getState(REJOIN).split(' ') - kinds).joinToString(" "))
    }

    // Do not upload pending operations from a previously bound household member.
    internal fun pendingForMember(): (String) -> Boolean {
        val library = db.getState("cloud_member")
        val assigned = JSONObject(db.getState("cloud_pending_owners", "{}"))
        return { id -> assigned.optString(id, library) == library }
    }

    /** IDs from backups that had to change on this phone, to the playlist that stands for each now. Every member has their own. */
    internal fun restoredPlaylists(): Map<String, String> = restoredBy(db.getState("cloud_member"))

    private fun restoredBy(member: String): Map<String, String> {
        val ids = JSONObject(db.getState(RESTORED + member, "{}"))
        return ids.keys().asSequence().associateWith(ids::getString)
    }

    private fun restoringMembers() = db.stateKeys(RESTORED).map { it.removePrefix(RESTORED) }

    /**
     * Playlists stay on the phone after leaving the cloud, so without a connection those of every member
     * count. The member who was here last comes first.
     */
    internal fun restoredByAnyMember(): Map<String, List<String>> =
        (listOf(db.getState(LAST_MEMBER)) + restoringMembers()).distinct()
            .flatMap { restoredBy(it).entries }.groupBy({ it.key }, { it.value })

    /** Call inside the transaction that makes the change. */
    internal fun rememberRestored(id: String, next: String) =
        saveRestored(db.getState("cloud_member"), movedAlong(restoredPlaylists(), id, next) + (id to next))

    /** The playlist [id] of this phone goes on as [next], for every member. Call inside the transaction that makes the change. */
    internal fun playlistIdChanged(id: String, next: String) {
        for (member in restoringMembers()) {
            val ids = restoredBy(member)
            if (id in ids.values) saveRestored(member, movedAlong(ids, id, next))
        }
        rememberRestored(id, next)
    }

    private fun movedAlong(ids: Map<String, String>, id: String, next: String) =
        ids.mapValues { if (it.value == id) next else it.value }

    private fun saveRestored(member: String, ids: Map<String, String>) =
        db.putState(RESTORED + member, JSONObject(ids).toString())

    private fun noticeRanges(): JSONArray? = try {
        val ranges = JSONArray(db.getState(NOTICE_RANGES, "[]"))
        var end = 0L
        for (i in 0 until ranges.length()) {
            val row = ranges.getJSONObject(i)
            row.getString("member")
            val next = row.getLong("end")
            if (next <= end) throw JSONException("Invalid notice range")
            end = next
        }
        ranges
    } catch (_: JSONException) {
        null
    }

    // IDs are AUTOINCREMENT. Close one range on disconnect, without deleting another
    // member's notices or relying on the wall clock to distinguish adjacent logins.
    private fun closeNoticeRange(member: String) {
        val end = db.readableDatabase.rawQuery("SELECT COALESCE(MAX(id),0) AS last_id FROM sync_conflicts", null)
            .use { if (it.moveToFirst()) it.getLong(0) else 0L }
        if (end == 0L) return
        val ranges = noticeRanges() ?: return
        if (ranges.length() > 0 && end <= ranges.getJSONObject(ranges.length() - 1).getLong("end")) return
        ranges.put(JSONObject().put("end", end).put("member", member))
        db.putState(NOTICE_RANGES, ranges.toString())
    }

    internal fun currentConflictNotices(): List<SyncConflictNotice> = db.writableDatabase.transaction(exclusive = false) {
        val member = db.getState("cloud_member")
        if (member.isBlank()) return@transaction emptyList()
        val ranges = noticeRanges() ?: return@transaction emptyList()
        val owners = List(ranges.length()) { ranges.getJSONObject(it) }
        db.getConflictNotices().filter { notice ->
            val prior = owners.firstOrNull { notice.id <= it.getLong("end") }
            prior == null || prior.getString("member") == member
        }
    }

    // Playback replies publish under this same monitor. Other writes check resetting
    // inside their SQLite transaction, including the gap between COMMIT and publication.
    @Synchronized
    internal fun resetConnection() {
        check(!db.writableDatabase.inTransaction())
        resetting = true
        try {
            clearStoredConnection()
            connectionVersion++
            continuation.value = null
            history.value = emptyList()
        } finally {
            resetting = false
        }
    }

    private fun clearStoredConnection() {
        db.writableDatabase.transaction {
            val member = db.getState("cloud_member")
            closeNoticeRange(member)
            if (member.isNotBlank()) {
                val assigned = JSONObject(db.getState("cloud_pending_owners", "{}"))
                val owners = JSONObject()
                val ids = db.getPendingSyncOps().map { it.id } + db.pendingOrders().values
                ids.forEach { owners.put(it, assigned.optString(it, member)) }
                db.putState("cloud_pending_owners", owners.toString())
                db.putState("cloud_member", "")
                db.putState(LAST_MEMBER, member)
            }
            Coordinator.markFirstConnectConfirmed(store, false)
            Coordinator.saveAutoSyncStatus(store, AutoSyncStatus())
            Coordinator.saveScopePrefs(store, CloudSyncScopePrefs())
            db.putState(Coordinator.KEY_CONFLICT_COPIES, "")
            db.putState("likes_cursor", "0")
            db.setSyncCursor(0L)
            db.putState("order_cursor", "0")
            db.putState("last_sync_at", "0")
            db.putState(IMPORTS_NOTICE, "")
            db.putState(REJOIN, "")
            db.putState("cloud_optional", "{}")
            db.putState(IMPORTS_CURSOR, "")
            db.putState("cloud_profile_sent", "")
            db.putState("cloud_pre_merge", "")
            db.putState("cloud_bound_at", System.currentTimeMillis().toString())
        }
    }

    internal fun updateScope(next: CloudSyncScopePrefs, expected: Long) {
        commitScopeChange(expected, next) {}
    }

    // A scope change can be part of a larger first-merge or restore transaction.
    // Keep the current offer until every write in that transaction has committed.
    @Synchronized
    private fun commitScopeChange(expected: Long, next: CloudSyncScopePrefs?, write: () -> Unit) {
        val old = db.writableDatabase.transaction {
            requireConnection(expected)
            val previous = if (next == null) null else Coordinator.loadScopePrefs(store)
            write()
            if (previous != null && next != null) saveScope(previous, next)
            previous
        }
        if (old == null || next == null) return
        if (!next.syncHistory) history.value = emptyList()
        if (next.syncProgress != old.syncProgress || next.syncQueue != old.syncQueue) continuation.value = null
    }

    private fun saveScope(old: CloudSyncScopePrefs, next: CloudSyncScopePrefs) {
        if ((next.syncHistory && !old.syncHistory) || (next.syncProgress && !old.syncProgress) ||
            (next.syncQueue && !old.syncQueue) || (next.syncLyricOffsets && !old.syncLyricOffsets)) {
            db.putState("cloud_optional", "{}")
            db.putState(IMPORTS_CURSOR, "")
        }
        // The order of a list that was left out has been skipped so far.
        if (next.syncPlaylistOrder && (!old.syncPlaylistOrder || next.syncFavorites && !old.syncFavorites ||
                next.syncPlaylists && !old.syncPlaylists)) db.putState("order_cursor", "0")
        Coordinator.saveScopePrefs(store, next)
    }

    fun status(prefs: CloudSyncScopePrefs): AutoSyncStatus {
        val include = pendingForMember()
        val pending = db.getPendingSyncOps().count { include(it.id) && prefs.includesList(it.list) } +
            if (prefs.syncPlaylistOrder) db.pendingOrders().count { (list, id) -> include(id) && prefs.includesList(list) } else 0
        return Coordinator.loadAutoSyncStatus(store).copy(pendingCount = pending)
    }

    /** What cannot be synced, one line per song or playlist: its name and the reason. */
    fun blocked(): List<Pair<String, String>> {
        val names = db.getPlaylists().associate { it.id to it.name } + (LIKES to "我喜欢的音乐")
        return db.getBlockedSync().map { b ->
            (if (b.kind == "order") "「${names[b.list].orEmpty()}」的顺序" else b.title.ifBlank { b.key }) to b.reason
        }.distinct() + db.getState(IMPORTS_NOTICE).let { if (it.isBlank()) emptyList() else listOf("歌单导入明细" to it) }
    }

    fun discardConflict(record: ConflictCopyRecord, expected: Long = connectionVersion) = db.writableDatabase.transaction {
        requireConnection(expected)
        record in Coordinator.listConflictCopies(store) && Coordinator.dismissConflictCopy(filesDir, store, record.id)
    }

    /** The user did something with the player here. */
    fun playbackTouched() = db.putState("cloud_local_playback_at", System.currentTimeMillis().toString())

    fun networkIsBack() {
        val old = Coordinator.loadAutoSyncStatus(store)
        val next = Coordinator.afterReconnect(old)
        if (next != old) Coordinator.saveAutoSyncStatus(store, next)
    }

    internal fun recordResult(result: CoreResult<SyncSummary>) {
        val old = Coordinator.loadAutoSyncStatus(store)
        val next = if (result.ok) Coordinator.recordSyncSuccess(old)
            else Coordinator.recordSyncFailure(old, result.error, result.code)
        Coordinator.saveAutoSyncStatus(store, next)
        db.putState("last_sync_at", next.lastSyncAtMs.toString())
    }

    suspend fun preview(device: CloudDevice): FirstConnectPreview {
        var cursor = 0L
        val counts = PreviewCounts()
        do {
            val batch = CloudyCore.exchange(device, cursor, emptyList()).checked()
            if (batch.changes.isEmpty()) break
            if (batch.after <= cursor) throw CloudSyncFailure("无法核对云端数量，请稍后重试")
            batch.changes.forEach(counts::apply)
            cursor = batch.after
        } while (true)
        val remote = CloudyCore.previewRestore(device).checked()
        return Coordinator.buildFirstConnectPreview(
            db.getFavoriteLinks().size, counts.favorites.size, db.getPlaylists().size, counts.playlists.size,
            db.getAllLocalTracks().size, remote.extras.history?.songs?.size ?: 0,
            remote.extras.progress != null, remote.profile?.preferences != null, Coordinator.loadScopePrefs(store),
        )
    }

    fun confirm(device: CloudDevice, prefs: CloudSyncScopePrefs, expected: Long = connectionVersion) {
        check(repo.loadSavedCloudDevice() == device)
        val current = snapshot(library = true)
        Coordinator.saveLocalBackup(filesDir, current, "pre_merge")
        // Store IDs only inside this device's database, never in a portable profile.
        commitScopeChange(expected, prefs) {
            val lists = JSONArray()
            if (prefs.syncFavorites && current.favoritesCount > 0) lists.put(listSnapshot("我喜欢", db.getFavoriteLinkTracks()))
            if (prefs.syncPlaylists) db.getPlaylists().forEach {
                lists.put(listSnapshot(it.name, db.getPlaylistLinks(it.id)))
            }
            db.putState("cloud_pre_merge", lists.toString())
            db.putState("cloud_member", device.library)
            Coordinator.markFirstConnectConfirmed(store)
        }
    }

    private fun listSnapshot(title: String, tracks: List<TrackItem>) =
        JSONObject().put("title", title).put("keys", JSONArray(tracks.map { it.identityKey }))

    fun preMergeCopies(): List<ConflictCopyRecord> {
        val lists = JSONArray(db.getState("cloud_pre_merge").ifBlank { "[]" })
        return List(lists.length()) { index ->
            val list = lists.getJSONObject(index)
            ConflictCopyRecord("pre_merge_$index", list.getString("title"),
                "合并前的本机歌曲与顺序", "pre_merge", "", list.toString(), "{}", 0L)
        }
    }

    fun saveConflict(id: String, kind: String) {
        val playlist = db.getPlaylists().firstOrNull { it.id == id } ?: return
        val local = listSnapshot(playlist.name, db.getPlaylistLinks(id))
        val record = ConflictCopyRecord(java.util.UUID.randomUUID().toString(), playlist.name,
            "已保存同步前的本机歌曲与顺序", kind, id, local.toString(), "{}", System.currentTimeMillis())
        Coordinator.saveConflictCopy(filesDir, store, record)
    }

    suspend fun restoreConflict(record: ConflictCopyRecord, expected: Long = connectionVersion) {
        requireConnection(expected)
        val available = if (record.detail == "pre_merge") preMergeCopies() else Coordinator.listConflictCopies(store)
        if (record !in available) throw CloudSyncFailure("副本已变化，请刷新后重试")
        val keys = JSONObject(record.localSnapshotJson).getJSONArray("keys")
        val tracks = db.getTracks(List(keys.length()) { keys.getString(it) })
        if (tracks.size != keys.length()) throw CloudSyncFailure("部分歌曲已不在曲库，已保留副本，请重新导入歌曲后重试")
        val name = record.title.take(100) + " · 恢复副本"
        repo.restoreConflictPlaylist(name, tracks) {
            requireConnection(expected)
            val latest = if (record.detail == "pre_merge") preMergeCopies() else Coordinator.listConflictCopies(store)
            if (record !in latest) throw CloudSyncFailure("副本已变化，请刷新后重试")
            if (record.detail != "pre_merge") Coordinator.restoreConflictCopy(filesDir, store, record.id)
        }
    }

    fun snapshot(library: Boolean = false): PersonalBackupSnapshot =
        if (library) db.writableDatabase.transaction(exclusive = false) { readSnapshot(true) }
        else readSnapshot(false)

    private fun readSnapshot(library: Boolean): PersonalBackupSnapshot {
        val display = repo.loadLyricsPrefs().displayMode
        return Coordinator.createBackupSnapshot(
            PersonalBackupPreferences(
                appearance = repo.getThemePreference().name,
                accentPreset = repo.getAccentPreset().name,
                accentCustom = repo.getCustomAccent(),
                surfaceMaterial = repo.getSurfaceMaterial().name,
                stageStyle = repo.getPlayerStageStyle().name,
                audioQuality = repo.getAudioQualityPreference().name,
                swipeToSkip = repo.getSwipeToSkip(),
                lyricTrans = display in setOf(LyricDisplayMode.BILINGUAL, LyricDisplayMode.TRANSLATION),
                lyricDisplayMode = display.name,
                fadeOnPlayPause = db.getState("fade_on_play_pause", "true") == "true",
            ),
            Coordinator.loadScopePrefs(store), db.getSourcePacks(), repo.defaultDeviceName(),
            if (library) repo.backupLibrary() else null,
        )
    }

    fun restore(json: String, scope: BackupRestoreScope, expected: Long = connectionVersion): RestoreResult {
        requireConnection(expected)
        var committedLyrics: LyricsUserPrefs? = null
        val result = Coordinator.restoreWithRollback(
            filesDir, snapshot(library = true), json, scope, transactionalApply = true,
        ) { target, selected ->
            commitScopeChange(expected, target.syncScope.takeIf { selected.restoreSyncScope }) {
                if (selected.restoreLibrary) target.library?.let { repo.mergeBackup(it, sameIds = !confirmed) }
                if (selected.restorePreferences) with(target.preferences) {
                    repo.setThemePreference(ThemePreference.valueOf(appearance.uppercase()))
                    repo.setAccentPreset(AccentPreset.fromStorage(accentPreset))
                    if (accentCustom != 0L) repo.setCustomAccent(accentCustom)
                    repo.setSurfaceMaterial(SurfaceMaterial.fromStorage(surfaceMaterial))
                    repo.setPlayerStageStyle(PlayerStageStyle.fromStorage(stageStyle))
                    repo.setAudioQualityPreference(AudioQualityPreference.fromStorage(audioQuality))
                    repo.setSwipeToSkip(swipeToSkip)
                    val lyrics = repo.loadLyricsPrefs()
                    db.putState("fade_on_play_pause", fadeOnPlayPause.toString())
                    val mode = if (lyricDisplayMode.isNotBlank()) LyricDisplayMode.fromStorage(lyricDisplayMode)
                        else if (lyricTrans) LyricDisplayMode.BILINGUAL else LyricDisplayMode.ORIGINAL
                    val next = lyrics.copy(displayMode = mode)
                    db.putState(LyricsUserPrefs.KV_KEY, next.toJson())
                    committedLyrics = next
                }
                if (selected.restoreSources) {
                    val installed = db.getSourcePacks().associateBy { it.id }
                    for (source in target.portableSources) {
                        val pack = installed[source.id]
                        if (pack == null || pack.fingerprint != source.fingerprint ||
                            !repo.restoreSourceState(pack, source.enabled, source.children)
                        ) throw CloudSyncFailure("本机音源已改变或无法写入，请重新预览")
                    }
                }
            }
        }
        if (!result.ok) throw CloudSyncFailure(result.error)
        committedLyrics?.let { repo.lyricsPrefs.tryEmit(it) }
        return result
    }

    fun restoreProfile(profile: CloudProfile, scope: BackupRestoreScope, expected: Long = connectionVersion): RestoreResult {
        requireConnection(expected)
        val current = snapshot()
        val preferences = profile.preferences
        val target = current.copy(
            preferences = preferences?.let(current.preferences::withCloud) ?: current.preferences,
            portableSources = profile.sources.orEmpty().map { PortableSourceRef(it.id, it.fingerprint, it.enabled, it.children) },
        )
        return restore(Coordinator.serializeBackupSnapshot(target), scope.copy(
            restoreSyncScope = false,
            restoreLibrary = false,
            restorePreferences = scope.restorePreferences && preferences != null,
            restoreSources = scope.restoreSources && !profile.sources.isNullOrEmpty(),
        ), expected)
    }

    suspend fun publishProfile(device: CloudDevice, manual: Boolean = true, expected: Long = connectionVersion) {
        requireConnection(expected)
        val current = snapshot()
        if (!current.syncScope.hasAnyProfileEnabled()) throw CloudSyncFailure("请先在同步范围中开启偏好或音源配置")
        val incoming = Coordinator.toCloudProfile(current)
        val signature = incoming.toString()
        if (!manual && db.getState("cloud_profile_sent") == signature) return
        val remote = CloudyCore.loadProfile(device).checked()
        requireConnection(expected)
        if (!remote.supported) throw CloudSyncFailure("当前服务器不支持个人配置")
        val prior = remote.profile ?: CloudProfile()
        if (!repo.stillConnected(device, current.syncScope)) throw CloudSyncFailure("连接或范围已改变")
        val merged = mergeProfile(prior, incoming)
        // Existing cloud settings must be previewed before a new phone replaces them.
        if (manual || prior.version == 0L || db.getState("cloud_profile_sent").isNotEmpty()) {
            if (merged != prior) CloudyCore.saveProfile(device, merged).checked()
        }
        db.writableDatabase.transaction {
            requireConnection(expected)
            if (!repo.stillConnected(device, current.syncScope)) throw CloudSyncFailure("连接或范围已改变")
            db.putState("cloud_profile_sent", signature)
        }
    }

    internal suspend fun syncOptional(device: CloudDevice, prefs: CloudSyncScopePrefs, upload: Boolean = true) {
        if (prefs.hasAnyExtrasEnabled()) syncPlayback(repo, device, prefs, upload)
        if (upload && prefs.hasAnyProfileEnabled() && repo.stillConnected(device, prefs)) publishProfile(device, manual = false)
    }
}

internal fun mergeProfile(prior: CloudProfile, incoming: CloudProfile): CloudProfile {
    val p = incoming.preferences
    val preferences = if (p == null) prior.preferences else prior.preferences?.copy(
        appearance = p.appearance, liquidGlass = p.liquidGlass, glassPanels = p.glassPanels,
        lyricTrans = p.lyricTrans, lyricDisplayMode = p.lyricDisplayMode,
    ) ?: p
    val sources = if (incoming.sources == null) prior.sources else {
        val existing = prior.sources.orEmpty()
        val enabled = incoming.sources.orEmpty().associateBy { it.id to it.fingerprint }
        existing.map { source ->
            enabled[source.id to source.fingerprint]?.let { mine ->
                source.copy(enabled = mine.enabled, children = mine.children.ifEmpty { source.children })
            } ?: source
        } + incoming.sources.orEmpty().filter { candidate -> existing.none { it.id == candidate.id } }
    }
    return prior.copy(preferences = preferences, sources = sources)
}
