package com.markio520.cloudymusic.data.cloud

import androidx.core.database.sqlite.transaction
import com.markio520.cloudymusic.core.*
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.STORAGE_FULL
import com.markio520.cloudymusic.data.STORAGE_FULL_MESSAGE
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.TrackItem
import java.security.MessageDigest
import org.json.JSONArray
import org.json.JSONObject
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator as Coordinator

internal fun CloudSong.portableId() = "$source\u0000$key"

private fun CloudExtraUploadItem.signature(): String {
    val content = JSONObject(payloadJson).apply { remove("updatedAt") }.toString()
    return android.util.Base64.encodeToString(
        MessageDigest.getInstance("SHA-256").digest(content.toByteArray()), android.util.Base64.NO_WRAP,
    )
}

// No foreign history is inserted in the listening ledger. The server carries
// only the order of songs, not a play timestamp or duration for each entry.
internal suspend fun CloudSyncSession.syncPlayback(
    repo: CloudyRepository,
    device: CloudDevice,
    prefs: CloudSyncScopePrefs,
    upload: Boolean = true,
) {
    val db = repo.db
    val version = JSONObject(db.getState("cloud_optional", "{}"))
    val now = System.currentTimeMillis() / 1000
    val after = version.optLong("after")
    val boundAt = db.getState("cloud_bound_at").toLongOrNull() ?: 0L
    val uploads = mutableListOf<CloudExtraUploadItem>()
    val recent = db.getRecentTracksWithTimestamps(100).filter { it.second >= boundAt }
    if (prefs.syncHistory && recent.isNotEmpty()) {
        val songs = JSONArray()
        for ((track, _) in recent) songs.put(Coordinator.cloudSongToJson(Coordinator.sanitizeSongForCloud(track)))
        val data = JSONObject().put("songs", songs).put("updatedAt", now)
        uploads += CloudExtraUploadItem("history", now, data.toString())
    }
    val playback = if (prefs.syncProgress || prefs.syncQueue) repo.loadPlaybackSnapshot() else null
    if (playback != null && db.getState("cloud_local_playback_at").toLongOrNull()?.let { it >= boundAt } == true) {
        val current = playback.queue[playback.index]
        if (prefs.syncProgress) {
            uploads += Coordinator.buildProgressExtraItem(current, playback.positionMs, repo.defaultDeviceName(), now)
        }
        if (prefs.syncQueue) {
            val start = (playback.index - 249).coerceIn(0, (playback.queue.size - 500).coerceAtLeast(0))
            uploads += Coordinator.buildQueueExtraItem(
                playback.queue.drop(start).take(500), playback.index - start, playback.positionMs, now,
            )
        }
    }
    val lyrics = repo.loadLyricsPrefs()
    if (prefs.syncLyricOffsets) {
        val offsets = JSONObject()
        for ((key, value) in lyrics.trackOffsetsMs.entries.take(2000)) {
            val track = db.getTrack(key) ?: continue
            offsets.put(Coordinator.sanitizeSongForCloud(track).portableId(), value)
        }
        if (offsets.length() > 0) {
            val data = JSONObject().put("offsets", offsets).put("updatedAt", now)
            uploads += CloudExtraUploadItem("lyric_offset", now, data.toString())
        }
    }
    var changed = if (!upload) emptyList() else uploads.filter { version.optString(it.kind) != it.signature() }
    if (!repo.stillConnected(device, prefs)) return
    var result = CloudyCore.exchangeExtras(device, after, changed)
    val storageFull = result.code == STORAGE_FULL && changed.isNotEmpty()
    if (storageFull) {
        // No space for this device's data. Still receive what the others left.
        changed = emptyList()
        result = CloudyCore.exchangeExtras(device, after, changed)
    }
    val response = result.checked()
    if (!response.supported) throw CloudSyncFailure("当前服务器不支持扩展同步")
    if (!repo.stillConnected(device, prefs)) return
    val local by lazy { db.getAllTracks().filter(TrackItem::playable) }
    val active = playback?.queue?.get(playback.index)?.let(Coordinator::sanitizeSongForCloud)
    val progress = response.progress?.takeIf {
        prefs.syncProgress && !(it.deviceName == repo.defaultDeviceName() && it.song == active &&
            it.positionMs == playback?.positionMs)
    }
    val queue = response.queue?.takeIf {
        prefs.syncQueue && !(it.songs.getOrNull(it.index) == active && it.positionMs == playback?.positionMs)
    }
    if (progress != null || queue != null) continuation.value = Coordinator.resolveRemoteContinuation(progress, queue, local)
    if (prefs.syncHistory) response.history?.let { history.value = it.songs }
    db.writableDatabase.transaction {
        if (prefs.syncLyricOffsets && response.lyricOffset != null) {
            val mapped = db.alternateTrackKeys()
            val current = repo.loadLyricsPrefs()
            val merged = current.trackOffsetsMs.toMutableMap()
            for ((k, v) in response.lyricOffset!!.offsets) {
                val key = mapped[k.substringBefore('\u0000') to k.substringAfter('\u0000')] ?: continue
                if (current.trackOffsetsMs[key] != lyrics.trackOffsetsMs[key]) continue
                merged[key] = v.toLong().coerceIn(LyricsUserPrefs.MIN_OFFSET_MS, LyricsUserPrefs.MAX_OFFSET_MS)
            }
            repo.saveLyricsPrefs(current.copy(trackOffsetsMs = merged))
        }
        changed.forEach { version.put(it.kind, it.signature()) }
        db.putState("cloud_optional", version.put("after", response.after).toString())
    }
    if (storageFull) throw CloudSyncFailure(STORAGE_FULL_MESSAGE, STORAGE_FULL)
}
