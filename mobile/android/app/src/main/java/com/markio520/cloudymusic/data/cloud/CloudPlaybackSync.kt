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

private fun CloudExtraUploadItem.signature(): String {
    val content = JSONObject(payloadJson).apply { remove("updatedAt") }.toString()
    return java.util.Base64.getEncoder().encodeToString(MessageDigest.getInstance("SHA-256").digest(content.toByteArray()))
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
    if (exchangePlayback(repo, prefs, upload, connected, check, exchange)) {
        exchangePlayback(repo, prefs, upload, connected, check, exchange)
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
): Boolean {
    val db = repo.db
    val version = JSONObject(db.getState("cloud_optional", "{}"))
    val now = System.currentTimeMillis() / 1000
    // Earlier versions did not keep the cloud's offsets: read them once more before sending any.
    var rereading = prefs.syncLyricOffsets && version.optLong("after") > 0 && !version.has(OFFSETS)
    val after = if (rereading) 0L else version.optLong("after")
    val boundAt = db.getState("cloud_bound_at").toLongOrNull() ?: 0L
    val uploads = mutableListOf<CloudExtraUploadItem>()
    val recent = db.getRecentTracksWithTimestamps(100).filter { it.second >= boundAt }
    val playback = if (prefs.syncProgress || prefs.syncQueue) repo.loadPlaybackSnapshot() else null
    // One song the cloud refuses would fail the whole request: leave it out.
    val listed = (if (prefs.syncHistory) recent.map { it.first } else emptyList()) + playback?.queue.orEmpty()
    val checks = check(listed.map(repo::cloudSong).distinctBy { it.portableId() }.map {
        CloudChange(id = newSyncId(), kind = "add", list = LIKES, song = it)
    }).checked()
    val fine = checks.filter { it.reason.isEmpty() }.mapNotNull { it.change.song }.associateBy { it.portableId() }
    fun songOf(track: TrackItem): CloudSong? = fine[repo.cloudSong(track).portableId()]
    if (prefs.syncHistory && recent.isNotEmpty()) {
        val songs = JSONArray()
        for ((track, _) in recent) songOf(track)?.let { songs.put(Coordinator.cloudSongToJson(it)) }
        val data = JSONObject().put("songs", songs).put("updatedAt", now)
        uploads += CloudExtraUploadItem("history", now, data.toString())
    }
    if (playback != null && db.getState("cloud_local_playback_at").toLongOrNull()?.let { it >= boundAt } == true) {
        val current = songOf(playback.queue[playback.index])
        if (prefs.syncProgress && current != null) {
            uploads += Coordinator.buildProgressExtraItem(current, playback.positionMs, repo.defaultDeviceName(), now)
        }
        if (prefs.syncQueue) {
            val before = playback.queue.take(playback.index).mapNotNull(::songOf)
            val songs = before + playback.queue.drop(playback.index).mapNotNull(::songOf)
            val start = (before.size - 249).coerceIn(0, (songs.size - 500).coerceAtLeast(0))
            val part = songs.drop(start).take(500)
            if (part.isNotEmpty()) uploads += Coordinator.buildQueueExtraItem(
                part, (before.size - start).coerceAtMost(part.lastIndex), playback.positionMs, now,
            )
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
    if (!response.supported) throw CloudSyncFailure("当前服务器不支持扩展同步")
    if (!connected()) return false
    val local by lazy { db.getAllTracks().filter(TrackItem::playable) }
    val received = System.currentTimeMillis()
    fun foreign(kind: String) = response.origin[kind]?.own != true
    // Ages come from the server's clock alone, so a wrong clock on either device does not matter.
    fun takenAt(kind: String) = received - (response.origin[kind]?.ageSeconds ?: 0L) * 1000
    val progress = response.progress?.takeIf { prefs.syncProgress && foreign("progress") }?.copy(updatedAt = takenAt("progress"))
    val queue = response.queue?.takeIf { prefs.syncQueue && foreign("queue") }?.copy(updatedAt = takenAt("queue"))
    // The cloud kept what another device had sent. Send ours again, unless that is newer.
    val playedAt = db.getState("cloud_local_playback_at").toLongOrNull() ?: 0L
    val refused = buildSet {
        for (item in changed) when (item.kind) {
            "history" -> if (response.history != null && foreign(item.kind)) add(item.kind)
            "progress" -> if (progress != null && takenAt(item.kind) < playedAt) add(item.kind)
            "queue" -> if (queue != null && takenAt(item.kind) < playedAt) add(item.kind)
        }
    }
    if (!rereading && (progress != null || queue != null)) continuation.value = Coordinator.resolveRemoteContinuation(progress, queue, local)
    if (prefs.syncHistory) response.history?.let { history.value = it.songs }
    var waiting = false
    db.writableDatabase.transaction {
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
    if (storageFull) throw CloudSyncFailure(STORAGE_FULL_MESSAGE, STORAGE_FULL)
    return upload && (rereading || waiting || refused.isNotEmpty())
}
