package com.markio520.cloudymusic

import android.app.ActivityManager
import androidx.camera.core.CameraState
import androidx.media3.common.MediaItem
import androidx.media3.common.Player
import androidx.media3.common.Timeline
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.overlay.FloatingLyricsConfig
import com.markio520.cloudymusic.playback.NETWORK_WAIT_LIMIT_MS
import com.markio520.cloudymusic.playback.NetworkBack
import com.markio520.cloudymusic.playback.PlayTap
import com.markio520.cloudymusic.playback.SleepTimerManager
import com.markio520.cloudymusic.playback.countsAsOffline
import com.markio520.cloudymusic.playback.insertAllNext
import com.markio520.cloudymusic.playback.insertNext
import com.markio520.cloudymusic.playback.isOnlineScheme
import com.markio520.cloudymusic.playback.networkBackAction
import com.markio520.cloudymusic.playback.playTapAction
import com.markio520.cloudymusic.playback.progressIntervalMs
import com.markio520.cloudymusic.playback.shuffleOrderOf
import com.markio520.cloudymusic.ui.approvalPollDelayMs
import com.markio520.cloudymusic.ui.approvalWaitMs
import com.markio520.cloudymusic.ui.AppOverlay
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.screens.cameraErrorText
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PlaybackRulesTest {
    private fun track(id: String) = TrackItem(identityKey = id, title = id, artist = "歌手", uri = "content://media/$id")

    @Test
    fun allSelectedSongsFollowTheCurrentOneInOrder() {
        val queue = listOf("current", "next").map(::track)
        val result = queue.insertAllNext(0, "ABCDE".map { track("$it") })
        assertEquals(listOf("current", "A", "B", "C", "D", "E", "next"), result.queue.map { it.identityKey })
        assertEquals(5, result.inserted.size)

        // Songs already queued move, the playing one and repeats are left out.
        val moved = listOf("A", "current", "B", "C").map(::track).insertAllNext(1, listOf("C", "A", "current", "C").map(::track))
        assertEquals(listOf("current", "C", "A", "B"), moved.queue.map { it.identityKey })
        assertEquals(0, moved.currentIndex)
        assertEquals(listOf(0, 3), moved.removedIndices)
        assertEquals(2, moved.inserted.size)
        assertEquals(listOf("A"), emptyList<TrackItem>().insertAllNext(-1, listOf(track("A"))).queue.map { it.identityKey })
        assertArrayEquals(intArrayOf(5, 0, 1, 2, 3, 4), insertNext(intArrayOf(2, 0, 1), 1, 3))
    }

    @Test
    fun playbackResumesByItselfOnlyWhereAllowedAndForTenMinutes() {
        val top = ActivityManager.RunningAppProcessInfo.IMPORTANCE_FOREGROUND
        val overlay = ActivityManager.RunningAppProcessInfo.IMPORTANCE_FOREGROUND_SERVICE
        val background = ActivityManager.RunningAppProcessInfo.IMPORTANCE_CACHED
        assertEquals(NetworkBack.RESUME, networkBackAction(60_000L, 35, top))
        assertEquals(NetworkBack.RESUME, networkBackAction(60_000L, 35, overlay))
        assertEquals(NetworkBack.RESUME, networkBackAction(60_000L, 30, background))
        assertEquals(NetworkBack.ASK, networkBackAction(60_000L, 31, background))
        assertEquals(NetworkBack.ASK, networkBackAction(60_000L, 35, background))
        assertEquals(NetworkBack.ASK, networkBackAction(60_000L, 35, top, wasPlaying = false))
        assertEquals(NetworkBack.EXPIRED, networkBackAction(NETWORK_WAIT_LIMIT_MS + 1, 35, top))
    }

    @Test
    fun aResumedQueueKeepsItsShuffleOrder() {
        val order = intArrayOf(2, 0, 3, 1)
        val timeline = object : Timeline() {
            override fun getWindowCount() = order.size
            override fun getPeriodCount() = order.size
            override fun getWindow(index: Int, window: Window, projection: Long): Window {
                window.mediaItem = MediaItem.Builder().setMediaId("song$index").build()
                return window
            }
            override fun getPeriod(index: Int, period: Period, setIds: Boolean) = period
            override fun getIndexOfPeriod(uid: Any) = -1
            override fun getUidOfPeriod(index: Int): Any = index
            override fun getFirstWindowIndex(shuffle: Boolean) = if (shuffle) order.first() else 0
            override fun getNextWindowIndex(index: Int, repeatMode: Int, shuffle: Boolean) =
                (if (shuffle) order.getOrNull(order.indexOf(index) + 1) else index + 1) ?: -1
        }
        val (ids, kept) = shuffleOrderOf(timeline)!!
        assertEquals(List(4) { "song$it" }, ids)
        assertArrayEquals(order, kept)
    }

    @Test
    fun oneTapMatchesTheButton() {
        fun tap(ready: Boolean = true, failed: Boolean = false, state: Int = Player.STATE_READY, held: Boolean = false, call: Boolean = false) =
            playTapAction(ready, failed, state, held, call)
        assertEquals(PlayTap.PAUSE, tap())
        assertEquals(PlayTap.PAUSE, tap(state = Player.STATE_BUFFERING))
        assertEquals(PlayTap.START, tap(ready = false))
        assertEquals(PlayTap.START, tap(failed = true))
        assertEquals(PlayTap.START, tap(state = Player.STATE_ENDED))
        assertEquals(PlayTap.START, tap(held = true))
        assertEquals(PlayTap.WAIT, tap(held = true, call = true))
    }

    @Test
    fun onlyALostConnectionStopsTheQueue() {
        assertTrue(countsAsOffline(connected = false, validated = false, networkError = false, reachable = false))
        assertTrue(countsAsOffline(connected = true, validated = false, networkError = true, reachable = false))
        assertFalse("单首失败应跳过", countsAsOffline(connected = true, validated = true, networkError = true, reachable = false))
        assertFalse(countsAsOffline(connected = true, validated = false, networkError = false, reachable = false))
        assertFalse("系统说未验证但连得上，也是这首歌的问题", countsAsOffline(connected = true, validated = false, networkError = true, reachable = true))
    }

    @Test
    fun hiddenScreensUpdateSlowly() {
        assertEquals(60L, progressIntervalMs(screenVisible = true, overlayVisible = true))
        assertEquals(250L, progressIntervalMs(screenVisible = false, overlayVisible = true))
        assertEquals(1_000L, progressIntervalMs(screenVisible = false, overlayVisible = false))
        assertTrue(isOnlineScheme("https"))
        assertFalse(isOnlineScheme("content"))
        assertFalse(isOnlineScheme(null))
    }

    @Test
    fun thePlayerStopsInsideTheLastSongOfTheTimer() {
        val timer = SleepTimerManager(CoroutineScope(Dispatchers.Unconfined), {}, {}, { 1f })
        assertFalse(timer.stopsAfterThisTrack)
        timer.startAfterTracks(2)
        assertFalse(timer.stopsAfterThisTrack)
        timer.onTrackCompleted()
        assertTrue(timer.stopsAfterThisTrack)
        assertTrue(timer.onTrackCompleted())
        assertFalse(timer.stopsAfterThisTrack)
        timer.startAfterCurrentTrack()
        assertTrue(timer.stopsAfterThisTrack)
        timer.cancel()
    }

    @Test
    fun floatingLyricsEditsKeepEveryOtherSavedSetting() {
        val saved = FloatingLyricsConfig(enabled = true, fontSizeSp = 24f, textColorHex = "#FF0000", posY = 400)
        val stale = FloatingLyricsConfig()
        assertEquals(saved.copy(twoLines = false), saved.withEdit(stale, stale.copy(twoLines = false)))
        assertEquals(saved.copy(enabled = false), saved.withEdit(saved, saved.copy(enabled = false, posY = 0)))
        assertEquals(0.8f, FloatingLyricsConfig(locked = true, alpha = 0.95f).windowAlpha(0.8f))
        assertEquals(0.55f, FloatingLyricsConfig(locked = true, alpha = 0.55f).windowAlpha(0.8f))
        assertEquals(0.95f, FloatingLyricsConfig(alpha = 0.95f).windowAlpha(0.8f))
    }

    @Test
    fun coveredPlaylistComesBackAfterTheSecondOne() {
        val a = PlaylistItem("a", "甲")
        val b = PlaylistItem("b", "乙")
        val songs = listOf(track("1"))
        val first = MainUiState().openDetail(a, songs, null)
        val stacked = first.push(AppOverlay.MUSIC_DETAIL).openDetail(b, listOf(track("2")), null)
        assertEquals(b, stacked.activePlaylist)
        val back = stacked.pop().pop()
        assertEquals(a, back.activePlaylist)
        assertEquals(songs, back.activePlaylistTracks)
        assertEquals(MainUiState(), back.pop())
        assertTrue(stacked.clearOverlays().detailsBelow.isEmpty())
    }

    @Test
    fun approvalPollingBacksOffAndEnds() {
        assertEquals(listOf(2_500L, 5_000L, 10_000L, 20_000L, 30_000L, 30_000L), listOf(0, 1, 2, 3, 4, 50).map(::approvalPollDelayMs))
        assertEquals(300_000L, approvalWaitMs(expiresSec = 1_300L, nowMs = 1_000_000L))
        assertEquals(600_000L, approvalWaitMs(expiresSec = 1_300L, nowMs = 9_000_000L))
    }

    @Test
    fun cameraFailuresSayWhy() {
        assertEquals("相机正被其他应用使用", cameraErrorText(CameraState.ERROR_CAMERA_IN_USE))
        assertEquals("相机已被系统停用", cameraErrorText(CameraState.ERROR_CAMERA_DISABLED))
        assertEquals("无法打开相机", cameraErrorText(CameraState.ERROR_CAMERA_FATAL_ERROR))
    }
}
