package com.markio520.cloudymusic

import com.markio520.cloudymusic.core.*
import com.markio520.cloudymusic.data.SyncSummary
import com.markio520.cloudymusic.data.cloud.*
import com.markio520.cloudymusic.data.finishLibrarySync
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.screens.canApplyContinuation
import com.markio520.cloudymusic.ui.screens.playbackMark
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class CloudContinuationTest {
    private val primary = CloudSong("device-file", "a", "同名", "合成歌手", "", 50_000)
    private val local = TrackItem("alias", primary.title, primary.artist, durationMs = primary.duration,
        uri = "content://example/a", sourceId = primary.source, sourceKey = primary.key)
    private val other = local.copy(identityKey = "other", uri = "content://example/b", sourceKey = "b")
    private val here = listOf(other, local)

    @Test fun onlyTheExactDeviceRowMayReceiveItsProgress() {
        val progress = CloudProgressExtra(primary, 5000, 100)
        val missing = CloudSyncCoordinator.resolveRemoteContinuation(progress, null, listOf(other))!!
        assertTrue(missing.needsRematch)
        assertFalse(missing.autoStartPlayback)
        assertNull(missing.localQueue(here))
        val info = CloudSyncCoordinator.resolveRemoteContinuation(progress, null, here)!!
        assertEquals(listOf(local), info.localQueue(here)!!.tracks)
        assertNull(info.localQueue(listOf(other)))
        assertNull(info.localQueue(listOf(local.copy(uri = "content://example/changed"))))
        assertNull(info.localQueue(listOf(local.copy(uri = "", rawSourceJson = "{}"))))
    }

    @Test fun repeatedRowsSurviveFilteringAndKeepTheirOccurrence() {
        val queue = CloudQueueExtra(listOf(primary, primary.copy(key = "gone"), primary.copy(key = "b"), primary), 3, 0L, 100)
        val info = CloudSyncCoordinator.resolveRemoteContinuation(null, queue, here)!!
        assertEquals(0L, info.positionMs)
        val plan = info.localQueue(here)!!
        assertEquals(listOf(local, other, local), plan.tracks)
        assertEquals(2, plan.index)
        assertNull(CloudSyncCoordinator.resolveRemoteContinuation(null, queue.copy(index = 4), here))
        assertNull(CloudSyncCoordinator.resolveRemoteContinuation(null, queue.copy(index = -1), here))
    }

    @Test fun independentRepliesCannotCombineTwoSongs() {
        val progress = CloudProgressExtra(primary, 2500L, 123)
        val queue = CloudQueueExtra(listOf(primary.copy(key = "b")), 0, 7000L, 124)
        val newest = CloudSyncCoordinator.resolveRemoteContinuation(progress, queue, here)!!
        assertEquals(7000L, newest.positionMs)
        assertEquals(other, newest.matchedLocalTrack)
        val earlier = CloudSyncCoordinator.resolveRemoteContinuation(progress, queue.copy(updatedAt = 122), here)!!
        assertEquals(2500L, earlier.positionMs)
        assertEquals(local, earlier.matchedLocalTrack)
        assertTrue(earlier.queueSongs.isEmpty())
        val fallback = CloudSyncCoordinator.resolveRemoteContinuation(progress.copy(song = primary.copy(source = "local", key = "unknown")), null, here)!!
        assertTrue(fallback.needsRematch)
    }

    @Test fun onlySafeOriginFieldsCanLeaveThePhone() {
        val downloaded = local.copy(originSource = "catalog", originKey = "7")
        assertEquals("catalog", CloudSyncCoordinator.sanitizeSongForCloud(downloaded).source)
        val clean = CloudSyncCoordinator.sanitizeSongForCloud(downloaded.copy(originKey = "file:///tmp/test.wav"))
        assertEquals(primary, clean)
    }

    @Test fun selectedQueueWindowRespectsItemAndByteLimits() {
        val library = List(1200) { primary.copy(key = it.toString()) }
        for (index in listOf(0, 249, 620, 1188, 1199)) {
            val payload = JSONObject(queueWindow(library, index, 3000L, 1L).payloadJson)
            val songs = payload.getJSONArray("songs")
            assertEquals(500, songs.length())
            assertEquals(index.toString(), songs.getJSONObject(payload.getInt("index")).getString("key"))
            if (index == 620) assertEquals(249, payload.getInt("index"))
        }
        val large = library.map { it.copy(title = "长".repeat(256)) }
        val small = queueWindow(large, 573, 200L, 1L)
        assertTrue(small.payloadJson.toByteArray().size <= 256 * 1024)
        val payload = JSONObject(small.payloadJson)
        assertEquals("573", payload.getJSONArray("songs").getJSONObject(payload.getInt("index")).getString("key"))
    }

    @Test fun pausedSeekAndRepeatedSongChangeTheSyncMarkWithoutTickNoise() {
        val initial = PlaybackUiState(local, listOf(local, other, local), 0, positionMs = 510L)
        for (changed in listOf(initial.copy(positionMs = 0), initial.copy(currentIndex = 2))) {
            assertNotEquals(playbackMark(initial), playbackMark(changed))
            assertFalse(canApplyContinuation(initial, changed))
        }
        val running = initial.copy(isActive = true, isPlaying = true)
        assertEquals(playbackMark(running), playbackMark(running.copy(positionMs = 550L)))
        assertFalse(canApplyContinuation(initial, running))
        assertFalse(canApplyContinuation(initial, initial.copy(waitingForNetwork = true)))
    }

    @Test fun committedRowsSurviveOptionalFailureAndRevocationWins() = runBlocking {
        val summary = SyncSummary(0, 3, 0, 9)
        val partial = finishLibrarySync(CoreResult(true, summary), { true }) { throw CloudSyncFailure("offline", "network") }
        assertFalse(partial.ok)
        assertEquals("network", partial.code)
        assertEquals(summary.copy(importsChanged = true), partial.data)
        val quota = CoreResult(false, summary, code = "storage_full")
        val revoked = finishLibrarySync(quota, { error("quota must not upload") }) { upload ->
            assertFalse(upload)
            throw CloudSyncFailure("revoked", "unauthorized")
        }
        assertEquals("unauthorized", revoked.code)
        assertEquals(summary, revoked.data)
        assertEquals(revoked, finishLibrarySync(revoked, { error("revoked") }) { error("revoked") })
        val status = CloudSyncCoordinator.recordSyncFailure(AutoSyncStatus(), revoked.error, revoked.code)
        assertTrue(status.isStopped)
        assertEquals(status, CloudSyncCoordinator.afterReconnect(status))
    }
}
