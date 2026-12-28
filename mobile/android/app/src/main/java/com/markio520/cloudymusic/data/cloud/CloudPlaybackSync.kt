package com.markio520.cloudymusic.data.cloud

import androidx.core.database.sqlite.transaction
import com.markio520.cloudymusic.core.*
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.STORAGE_FULL
import com.markio520.cloudymusic.data.STORAGE_FULL_MESSAGE
import com.markio520.cloudymusic.data.newSyncId
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.TrackItem
import java.security.MessageDigest
import org.json.JSONArray
import org.json.JSONObject
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator as Coordinator

internal fun CloudSong.portableId() = "$source\u0000$key"

internal data class ContinuationQueue(val tracks: List<TrackItem>, val index: Int)

/**
 * Recheck the identity at confirmation time. A rescan may have removed or replaced the
 * file while the prompt was open. Only the confirmed row may use the preview's match.
 * Other rows need an exact portable identity; unavailable neighbours are simply omitted.
 */
internal fun RemoteContinuationInfo.localQueue(library: List<TrackItem>): ContinuationQueue? {
    val preview = matchedLocalTrack ?: return null
    val current = Coordinator.matchLocalTrack(song, library) ?: return null
    if (current.identityKey != preview.identityKey || current.uri != preview.uri ||
        current.title != preview.title || current.artist != preview.artist || current.durationMs != preview.durationMs ||
        current.startMs != preview.startMs || current.endMs != preview.endMs) return null
    if (queueSongs.isEmpty()) return ContinuationQueue(listOf(current), 0)
    if (queueSongs.getOrNull(queueIndex)?.portableId() != song.portableId()) return null
    val wanted = queueSongs.mapTo(hashSetOf()) { it.source to it.key }
    val byKey = hashMapOf<Pair<String, String>, TrackItem>()
    for (track in library) {
        if (!track.playable) continue
        val id = track.sourceId to track.sourceKey
        if (id in wanted) byKey.putIfAbsent(id, track)
        if (track.originKey.isNotEmpty()) {
            val origin = track.originSource to track.originKey
            if (origin in wanted) byKey[origin] = track
        }
    }
    var index = 0
    val tracks = buildList {
        for ((i, row) in queueSongs.withIndex()) {
            if (i == queueIndex) index = size
            if (row.portableId() == song.portableId()) add(current)
            else byKey[row.source to row.key]?.let { track ->
                if (Coordinator.matchLocalTrack(row, listOf(track)) != null) add(track)
            }
        }
    }
    return ContinuationQueue(tracks, index)
}

private fun CloudExtraUploadItem.signature(): String {
    val content = JSONObject(payloadJson).apply { remove("updatedAt") }.toString()
    return java.util.Base64.getEncoder().encodeToString(MessageDigest.getInstance("SHA-256").digest(content.toByteArray()))
}

// A stale cursor can return the previous write of this very device. Ownership
// alone is not an acknowledgement of edits made after losing that reply.
private fun CloudExtrasOutcome.echo(item: CloudExtraUploadItem): Boolean? {
    val received = when (item.kind) {
        "progress" -> progress?.let {
            Coordinator.buildProgressExtraItem(it.song, it.positionMs, it.deviceName, it.updatedAt)
        }
        "queue" -> queue?.let {
            Coordinator.buildQueueExtraItem(it.songs, it.index, it.positionMs, it.updatedAt)
        }
        "history" -> history?.let {
            val songs = JSONArray()
            it.songs.forEach { song -> songs.put(Coordinator.cloudSongToJson(song)) }
            CloudExtraUploadItem("history", it.updatedAt, JSONObject().put("songs", songs).toString())
        }
        else -> null
    } ?: return null
    return received.signature() == item.signature()
}

/** Keep the selected occurrence, including for repeated songs and unusually long Unicode tags. */
internal fun queueWindow(songs: List<CloudSong>, index: Int, position: Long, now: Long): CloudExtraUploadItem {
    require(index in songs.indices)
    var size = minOf(500, songs.size)
    while (true) {
        val start = (index - (size - 1) / 2).coerceIn(0, songs.size - size)
        val item = Coordinator.buildQueueExtraItem(songs.subList(start, start + size), index - start, position, now)
        // Match the per-item payload ceiling in privatecloud.ValidateExtra.
        if (item.payloadJson.toByteArray().size <= 256 * 1024) return item
        if (size == 1) throw CloudSyncFailure("当前曲目信息过长，播放队列已保留在本机")
        size /= 2
    }
}

private const val OFFSETS = "offsets"
private const val OFFSETS_ELSEWHERE = "offsetsElsewhere"
private const val OFFSETS_RESEND = "offsetsResend"
private const val MAX_OFFSETS = 2000
private val PLAYBACK_KINDS = listOf("history", "progress", "queue")

private fun JSONObject.offsets(name: String): Map<String, Long>? = optJSONObject(name)?.let { map ->
    map.keys().asSequence().associateWith { map.optLong(it) }
}

/**
 * Lyric offsets by portable song ID. [base] is the cloud's whole map as last seen, or null before the
 * first read. What this phone changed since then stays, everything else follows [remote].
 */
internal fun mergeLyricOffsets(base: Map<String, Long>?, local: Map<String, Long>, remote: Map<String, Long>): Map<String, Long> {
    if (base == null) return local + remote
    val merged = local.toMutableMap()
    for (id in base.keys + remote.keys) {
        if (local[id] != base[id]) continue
        val value = remote[id]
        if (value == null) merged.remove(id) else merged[id] = value
    }
    return merged
}

// No foreign history is inserted in the listening ledger. The server carries
// only the order of songs, not a play timestamp or duration for each entry.
internal suspend fun CloudSyncSession.syncPlayback(
    repo: CloudyRepository,
    device: CloudDevice,
    prefs: CloudSyncScopePrefs,
    upload: Boolean = true,
    connected: () -> Boolean = { repo.stillConnected(device, prefs) },
    check: suspend (List<CloudChange>) -> CoreResult<List<CheckedChange>> = CloudyCore::checkChanges,
    exchange: suspend (Long, List<CloudExtraUploadItem>) -> CoreResult<CloudExtrasOutcome> = { after, items ->
        CloudyCore.exchangeExtras(device, after, items)
    },
) {
    // The cloud skips an upload that was made without knowing its newest content. After reading that, try once more.
    val expected = connectionVersion
    val isCurrent = { connectionVersion == expected && connected() }
    if (exchangePlayback(repo, prefs, upload, isCurrent, check, exchange, expected) && connectionVersion == expected) {
        exchangePlayback(repo, prefs, upload, isCurrent, check, exchange, expected)
    }
}

/** Returns whether something from this phone still has to be sent. */
private suspend fun CloudSyncSession.exchangePlayback(
    repo: CloudyRepository,
    prefs: CloudSyncScopePrefs,
    upload: Boolean,
    connected: () -> Boolean,
    check: suspend (List<CloudChange>) -> CoreResult<List<CheckedChange>>,
    exchange: suspend (Long, List<CloudExtraUploadItem>) -> CoreResult<CloudExtrasOutcome>,
    expected: Long,
): Boolean {
    val db = repo.db
    val version = JSONObject(db.getState("cloud_optional", "{}"))
    val now = System.currentTimeMillis() / 1000
    // Earlier versions did not keep the cloud's offsets: read them once more before sending any.
    var rereading = prefs.syncLyricOffsets && version.optLong("after") > 0 && !version.has(OFFSETS)
    val after = if (rereading) 0L else version.optLong("after")
    val boundAt = db.getState("cloud_bound_at").toLongOrNull() ?: 0L
    val uploads = mutableListOf<CloudExtraUploadItem>()
    val sending = upload && !rereading
    val recent = if (sending && prefs.syncHistory) db.getRecentTracksWithTimestamps(100).filter { it.second >= boundAt }
        else emptyList()
    val playback = if (sending && (prefs.syncProgress || prefs.syncQueue) &&
        db.getState("cloud_local_playback_at").toLongOrNull()?.let { it >= boundAt } == true) {
        repo.loadPlaybackSnapshot(requireSavedSelection = true)
    } else null
    // One song the cloud refuses would fail the whole request: leave it out.
    val listed = recent.asSequence().map { it.first } + when {
        playback == null -> emptySequence()
        prefs.syncQueue -> playback.queue.asSequence()
        else -> sequenceOf(playback.queue[playback.index])
    }
    val identities = hashMapOf<String, String>()
    val fine = hashMapOf<String, CloudSong>()
    val seen = hashSetOf<String>()
    val unique = listed.filter { it.identityKey !in identities }.map { track ->
        repo.cloudSong(track).also { identities[track.identityKey] = it.portableId() }
    }.filter { seen.add(it.portableId()) }
    for (chunk in unique.chunked(256)) {
        val checked = check(chunk.map { CloudChange(id = newSyncId(), kind = "add", list = LIKES, song = it) }).checked()
        if (checked.size != chunk.size) throw CloudSyncFailure("同步检查未完成，已保留本机队列")
        for (row in checked) if (row.reason.isEmpty()) row.change.song?.let { fine[it.portableId()] = it }
    }
    fun songOf(track: TrackItem): CloudSong? = identities[track.identityKey]?.let(fine::get)
    if (prefs.syncHistory && recent.isNotEmpty()) {
        val songs = JSONArray()
        for ((track, _) in recent) songOf(track)?.let { songs.put(Coordinator.cloudSongToJson(it)) }
        val data = JSONObject().put("songs", songs).put("updatedAt", now)
        uploads += CloudExtraUploadItem("history", now, data.toString())
    }
    if (playback != null) {
        val current = songOf(playback.queue[playback.index])
        if (prefs.syncProgress && current != null) {
            uploads += Coordinator.buildProgressExtraItem(current, playback.positionMs, repo.defaultDeviceName(), now)
        }
        if (prefs.syncQueue && current != null) {
            // A rejected current item must never lend its position to its next (or previous) neighbour.
            val songs = ArrayList<CloudSong>()
            var index = 0
            playback.queue.forEachIndexed { i, track ->
                if (i == playback.index) index = songs.size
                songOf(track)?.let(songs::add)
            }
            uploads += queueWindow(songs, index, playback.positionMs, now)
        }
    }
    val alternate by lazy { db.alternateTrackKeys() }
    fun trackKey(id: String): String? {
        val source = id.substringBefore('\u0000')
        val key = id.substringAfter('\u0000')
        return (alternate[source to key] ?: "src:${source.toByteArray().size}:$source:$key").takeIf { db.getTrack(it) != null }
    }
    val base = version.offsets(OFFSETS)
    val elsewhere = version.optJSONObject(OFFSETS_ELSEWHERE)
    // The cloud's map as this phone would have it. Offsets of songs that are not here stay as they are,
    // also when such a song has only just arrived: that is not a reset made on this phone.
    fun offsetsHere(prefs: LyricsUserPrefs): Map<String, Long> {
        val mine = buildMap {
            for ((key, value) in prefs.trackOffsetsMs) {
                db.getTrack(key)?.let { put(repo.cloudSong(it).portableId(), value) }
            }
        }
        return mine + base.orEmpty().filterKeys { it !in mine && (elsewhere?.has(it) == true || trackKey(it) == null) }
    }
    val offsets = if (prefs.syncLyricOffsets) offsetsHere(repo.loadLyricsPrefs()) else emptyMap()
    if (prefs.syncLyricOffsets && base != null && (offsets != base || version.has(OFFSETS_RESEND)) && offsets.size <= MAX_OFFSETS) {
        val data = JSONObject().put("offsets", JSONObject(offsets)).put("updatedAt", now)
        uploads += CloudExtraUploadItem("lyric_offset", now, data.toString(), clear = offsets.isEmpty())
    }
    var changed = if (!upload || rereading) emptyList() else uploads.filter { version.optString(it.kind) != it.signature() }
    if (!connected()) return false
    var result = exchange(after, changed)
    val storageFull = result.code == STORAGE_FULL && changed.isNotEmpty()
    if (storageFull) {
        // No space for this device's data. Still receive what the others left.
        if (!connected()) return false
        changed = emptyList()
        result = exchange(after, changed)
    }
    // The cloud was put back from a backup and is behind what this phone saw. Read it from the start:
    // what is here stays, what only the cloud has is added, and this phone's data goes up again.
    val putBack = result.code == "cursor_rollback" && after > 0
    if (putBack) {
        if (!connected()) return false
        rereading = true
        changed = emptyList()
        result = exchange(0L, changed)
        PLAYBACK_KINDS.forEach(version::remove)
    }
    val response = result.checked()
    if (!response.supported) throw CloudSyncFailure("当前服务器不支持扩展同步，请更新服务器或关闭相应同步项", "unsupported")
    if (!connected()) return false
    val local by lazy { db.getAllTracks() }
    val received = System.currentTimeMillis()
    val echoes = changed.mapNotNull { item -> response.echo(item)?.let { item.kind to it } }.toMap()
    fun foreign(kind: String) = response.origin[kind]?.own != true && echoes[kind] != true
    // Ages come from the server's clock alone, so a wrong clock on either device does not matter.
    fun takenAt(kind: String) = received - (response.origin[kind]?.ageSeconds ?: 0L) * 1000
    val progress = response.progress?.takeIf { prefs.syncProgress && foreign("progress") }?.copy(updatedAt = takenAt("progress"))
    val queue = response.queue?.takeIf { prefs.syncQueue && foreign("queue") }?.copy(updatedAt = takenAt("queue"))
    // The cloud kept what another device had sent. Send ours again, unless that is newer.
    val playedAt = db.getState("cloud_local_playback_at").toLongOrNull() ?: 0L
    val refused = buildSet {
        for (item in changed) {
            if (echoes[item.kind] != false) continue
            if (response.origin[item.kind]?.own == true || item.kind == "history" || takenAt(item.kind) < playedAt) {
                add(item.kind)
            }
        }
    }
    var waiting = false
    db.writableDatabase.transaction {
        if (connectionVersion != expected) return@transaction
        if (prefs.syncLyricOffsets) {
            val cloud = response.lyricOffset?.offsets?.filterValues { it != 0 }
                ?.mapValues { it.value.toLong().coerceIn(LyricsUserPrefs.MIN_OFFSET_MS, LyricsUserPrefs.MAX_OFFSET_MS) }
                ?: if (putBack) emptyMap() else if (changed.any { it.kind == "lyric_offset" }) offsets else base.orEmpty()
            val current = repo.loadLyricsPrefs()
            val before = offsetsHere(current)
            val merged = if (putBack) cloud + before else mergeLyricOffsets(base, before, cloud)
            val next = current.trackOffsetsMs.toMutableMap()
            for (id in before.keys + merged.keys) {
                val key = trackKey(id) ?: continue
                val value = merged[id]
                if (value == null) next.remove(key) else next[key] = value
            }
            if (next != current.trackOffsetsMs) repo.saveLyricsPrefs(current.copy(trackOffsetsMs = next))
            val known = if (putBack) merged else cloud
            version.put(OFFSETS, JSONObject(known))
            version.put(OFFSETS_ELSEWHERE, JSONObject(known.filterKeys { trackKey(it) == null }))
            if (putBack) version.put(OFFSETS_RESEND, true) else if (changed.any { it.kind == "lyric_offset" }) version.remove(OFFSETS_RESEND)
            waiting = merged != cloud && merged.size <= MAX_OFFSETS
        }
        changed.filter { it.kind !in refused && it.kind != "lyric_offset" }.forEach { version.put(it.kind, it.signature()) }
        db.putState("cloud_optional", version.put("after", response.after).toString())
    }
    if (!connected()) return false
    val replaceOffer = putBack || !rereading && (response.progress != null || response.queue != null)
    val offer = if (replaceOffer && !putBack) {
        val p = progress?.takeUnless { "progress" in refused }
        val q = queue?.takeUnless { "queue" in refused }
        if (p == null && q == null) null else Coordinator.resolveRemoteContinuation(p, q, local)
    } else null
    synchronized(this) {
        if (connectionVersion != expected) return false
        if (replaceOffer) continuation.value = offer
        if (prefs.syncHistory && "history" !in refused) response.history?.let { history.value = it.songs }
    }
    if (storageFull) throw CloudSyncFailure(STORAGE_FULL_MESSAGE, STORAGE_FULL)
    return upload && (rereading || waiting || refused.isNotEmpty())
}
