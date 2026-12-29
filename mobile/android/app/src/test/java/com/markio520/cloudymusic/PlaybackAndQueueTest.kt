package com.markio520.cloudymusic.playback

import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import android.media.AudioDeviceInfo
import com.markio520.cloudymusic.data.audio.AudioOutputDeviceType
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PlaybackAndQueueTest {

    private fun track(id: String, title: String = "歌曲-$id", durationMs: Long = 180_000L, isLocal: Boolean = true) =
        TrackItem(
            identityKey = id,
            title = title,
            artist = "歌手",
            durationMs = durationMs,
            uri = if (isLocal) "content://media/$id" else "",
            sourceId = if (isLocal) "local" else "remote",
            rawSourceJson = if (isLocal) "" else """{"id":"$id"}""",
        )

    // --- P01: PlayMode ---

    @Test
    fun playModeCyclesAllFourModesAndMapsPlayerFlagsCorrectly() {
        assertEquals(PlayMode.REPEAT_ALL, PlayMode.SEQUENTIAL.next())
        assertEquals(PlayMode.REPEAT_ONE, PlayMode.REPEAT_ALL.next())
        assertEquals(PlayMode.SHUFFLE, PlayMode.REPEAT_ONE.next())
        assertEquals(PlayMode.SEQUENTIAL, PlayMode.SHUFFLE.next())

        // SEQUENTIAL must use REPEAT_MODE_OFF so playback stops after the last track.
        assertEquals(false to Player.REPEAT_MODE_OFF, playerFlagsForPlayMode(PlayMode.SEQUENTIAL))
        assertEquals(false to Player.REPEAT_MODE_ALL, playerFlagsForPlayMode(PlayMode.REPEAT_ALL))
        assertEquals(false to Player.REPEAT_MODE_ONE, playerFlagsForPlayMode(PlayMode.REPEAT_ONE))
        assertEquals(true to Player.REPEAT_MODE_ALL, playerFlagsForPlayMode(PlayMode.SHUFFLE))

        for (mode in PlayMode.entries) {
            val (shuffle, repeat) = playerFlagsForPlayMode(mode)
            assertEquals(mode, playModeFromPlayer(shuffle, repeat))
            assertEquals(mode, PlayMode.fromStorage(mode.name))
            assertEquals(mode, PlayMode.fromStorage(mode.name.lowercase()))
        }
        assertEquals(PlayMode.SEQUENTIAL, PlayMode.fromStorage("unknown_mode"))
    }

    // --- P02: SleepTimerManager ---

    @Test
    fun sleepTimerFadesOnlyTheFinalTrackAndRestoresAfterSeekingOrCompletion() {
        var volume = 0.8f
        var pauses = 0
        val timer = SleepTimerManager(CoroutineScope(Dispatchers.Unconfined), { pauses++ }, { volume = it }, { volume })
        timer.startAfterTracks(2)
        assertEquals("剩 2 首", timer.state.value.badgeText())
        timer.onTrackProgress(59_000, 60_000)
        assertEquals(0.8f, volume, 0.001f)
        assertFalse(timer.onTrackCompleted())
        assertEquals("剩 1 首", timer.state.value.badgeText())
        timer.onTrackProgress(55_000, 60_000)
        assertEquals(0.4f, volume, 0.001f)
        timer.onTrackProgress(5_000, 60_000)
        assertEquals(0.8f, volume, 0.001f)
        timer.onTrackProgress(60_000, 60_000)
        assertEquals(0f, volume, 0.001f)
        assertEquals(0, pauses)
        assertTrue(timer.onTrackCompleted())
        assertEquals(1, pauses)
        assertEquals(0.8f, volume, 0.001f)
        assertEquals("", timer.state.value.badgeText())
    }

    @Test
    fun currentTrackFadeHonoursDisabledUnknownDurationAndMute() {
        var volume = 0.6f
        val timer = SleepTimerManager(CoroutineScope(Dispatchers.Unconfined), {}, { volume = it }, { volume })
        timer.startAfterCurrentTrack()
        timer.onTrackProgress(55_000, 60_000)
        assertEquals(0.3f, volume, 0.001f)
        timer.onTrackProgress(55_000, -1)
        assertEquals(0.6f, volume, 0.001f)
        timer.onTrackProgress(55_000, 60_000)
        timer.setFadeOutEnabled(false)
        timer.onTrackProgress(59_000, 60_000)
        assertEquals(0.6f, volume, 0.001f)
        volume = 0f
        timer.setFadeOutEnabled(true)
        timer.onTrackProgress(59_000, 60_000)
        assertEquals(0f, volume, 0.001f)
        timer.cancel()
        assertEquals(0f, volume, 0.001f)
    }

    @Test
    fun sleepTimerDurationCountdownFadeOutAndVolumeRestore() {
        var now = 1_000_000L
        var paused = false
        var volume = 0.8f
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        try {
            assertEquals(listOf(10, 15, 30, 45, 60, 90), SleepTimerManager.PRESET_MINUTES)

            val manager = SleepTimerManager(
                scope = scope,
                onPausePlayback = { paused = true },
                onSetVolume = { volume = it },
                onGetVolume = { volume },
                nowMs = { now },
                tickMs = { _, _ -> 60_000L }, // drive deterministically via tick()
            )
            manager.startDuration(minutes = 1, fadeOut = true)
            assertTrue(manager.state.value.active)
            assertEquals(SleepTimerMode.DURATION, manager.state.value.mode)
            assertEquals(60_000L, manager.state.value.remainingMs)
            assertEquals("01:00", manager.state.value.badgeText())
            assertTrue(manager.state.value.summaryText.contains("后停止"))

            // 30 seconds left: outside 10s fade window, volume unchanged.
            now += 30_000L
            assertFalse(manager.tick(now))
            assertFalse(paused)
            assertEquals(0.8f, volume, 0.001f)

            // 5 seconds left: half-way through 10s fade window -> 0.4f.
            now += 25_000L
            assertFalse(manager.tick(now))
            assertFalse(paused)
            assertTrue(manager.isFadingOut())
            assertEquals(0.4f, volume, 0.01f)

            // Time expired: pause playback and restore original volume (0.8f).
            now += 5_000L
            assertTrue(manager.tick(now))
            assertTrue(paused)
            assertFalse(manager.state.value.active)
            assertEquals(SleepTimerMode.OFF, manager.state.value.mode)
            assertEquals(0.8f, volume, 0.001f)
            assertFalse(manager.isFadingOut())
        } finally {
            scope.cancel()
        }
    }

    @Test
    fun sleepTimerCancelDuringFadeOutRestoresVolume() {
        var now = 5_000_000L
        var paused = false
        var volume = 0.9f
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        try {
            val manager = SleepTimerManager(
                scope = scope,
                onPausePlayback = { paused = true },
                onSetVolume = { volume = it },
                onGetVolume = { volume },
                nowMs = { now },
                tickMs = { _, _ -> 60_000L },
            )
            manager.startDuration(minutes = 1, fadeOut = true)
            now += 55_000L
            manager.tick(now)
            assertTrue(volume < 0.9f)

            manager.cancel()
            assertFalse(paused)
            assertFalse(manager.state.value.active)
            assertEquals(0.9f, volume, 0.001f)
        } finally {
            scope.cancel()
        }
    }

    @Test
    fun sleepTimerAfterCurrentTrackAndAfterNTracksDecrementCorrectly() {
        var pauseCount = 0
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        try {
            val manager = SleepTimerManager(
                scope = scope,
                onPausePlayback = { pauseCount++ },
                onSetVolume = {},
            )
            manager.startAfterCurrentTrack()
            assertTrue(manager.state.value.active)
            assertEquals(SleepTimerMode.AFTER_CURRENT_TRACK, manager.state.value.mode)
            assertEquals(1, manager.state.value.remainingTracks)
            assertTrue(manager.onTrackCompleted())
            assertEquals(1, pauseCount)
            assertFalse(manager.state.value.active)

            manager.startAfterTracks(3)
            assertEquals(SleepTimerMode.AFTER_N_TRACKS, manager.state.value.mode)
            assertEquals(3, manager.state.value.remainingTracks)
            assertFalse(manager.onTrackCompleted())
            assertEquals(2, manager.state.value.remainingTracks)
            assertFalse(manager.onTrackCompleted())
            assertEquals(1, manager.state.value.remainingTracks)
            assertTrue(manager.onTrackCompleted())
            assertEquals(2, pauseCount)
            assertFalse(manager.state.value.active)
        } finally {
            scope.cancel()
        }
    }

    // --- P03: Playback Speed ---

    @Test
    fun playbackSpeedClampingAndPitchCalculation() {
        assertEquals(listOf(0.5f, 0.75f, 1.0f, 1.25f, 1.5f, 1.75f, 2.0f), PlaybackController.SPEED_PRESETS)
        assertEquals(0.5f, clampPlaybackSpeed(0.1f), 0.0001f)
        assertEquals(2.0f, clampPlaybackSpeed(3.5f), 0.0001f)
        assertEquals(1.0f, clampPlaybackSpeed(Float.NaN), 0.0001f)
        assertEquals(1.25f, clampPlaybackSpeed(1.25f), 0.0001f)

        assertEquals(1.0f, pitchForSpeed(1.5f, preservePitch = true), 0.0001f)
        assertEquals(1.5f, pitchForSpeed(1.5f, preservePitch = false), 0.0001f)
        assertEquals(2.0f, pitchForSpeed(4.0f, preservePitch = false), 0.0001f)
    }

    // --- P04: Failure Classification & Anti-Loop ---

    @Test
    fun playbackFailureClassificationAndAutoSkipLoopGuard() {
        val localTrack = track("local:1", "本地无损", isLocal = true)
        val remoteTrack = track("remote:1", "在线曲目", isLocal = false)

        val (localMsg, localHint) = classifyPlaybackError(localTrack, PlaybackException.ERROR_CODE_IO_FILE_NOT_FOUND)
        assertTrue(localMsg.contains("本地文件不存在"))
        assertTrue(localHint.contains("重新扫描"))

        val (netMsg, netHint) = classifyPlaybackError(remoteTrack, PlaybackException.ERROR_CODE_IO_NETWORK_CONNECTION_FAILED)
        assertTrue(netMsg.contains("网络"))
        assertTrue(netHint.contains("重试"))

        val (srcMsg, srcHint) = classifyPlaybackError(remoteTrack, PlaybackException.ERROR_CODE_IO_BAD_HTTP_STATUS)
        assertTrue(srcMsg.contains("音源"))
        assertTrue(srcHint.isNotBlank())

        val (fmtMsg, fmtHint) = classifyPlaybackError(localTrack, PlaybackException.ERROR_CODE_DECODING_FORMAT_UNSUPPORTED)
        assertTrue(fmtMsg.contains("音频格式"))
        assertTrue(fmtHint.isNotBlank())

        // Anti-loop guard
        assertFalse(shouldAutoSkipAfterFailure(1, queueSize = 1, hasNextItem = true, repeatMode = Player.REPEAT_MODE_ALL))
        assertFalse(shouldAutoSkipAfterFailure(1, queueSize = 3, hasNextItem = true, repeatMode = Player.REPEAT_MODE_ONE))
        assertTrue(shouldAutoSkipAfterFailure(1, queueSize = 3, hasNextItem = true, repeatMode = Player.REPEAT_MODE_ALL))
        assertTrue(shouldAutoSkipAfterFailure(2, queueSize = 3, hasNextItem = true, repeatMode = Player.REPEAT_MODE_OFF))
        assertFalse(shouldAutoSkipAfterFailure(3, queueSize = 3, hasNextItem = true, repeatMode = Player.REPEAT_MODE_ALL))
        assertFalse(shouldAutoSkipAfterFailure(1, queueSize = 3, hasNextItem = false, repeatMode = Player.REPEAT_MODE_OFF))
    }

    // --- Q01～Q04: Queue Core Operations ---

    @Test
    fun queueInsertAppendReorderRemoveAndUndoSnapshot() {
        val t1 = track("t1", durationMs = 100_000L)
        val t2 = track("t2", durationMs = 200_000L)
        val t3 = track("t3", durationMs = 300_000L)
        val t4 = track("t4", durationMs = 150_000L)

        // Append unique
        val base = listOf(t1, t2)
        val appended = base.appendUnique(listOf(t2, t3, t3, t4))
        assertEquals(listOf("t1", "t2", "t3", "t4"), appended.map { it.identityKey })
        assertEquals(750_000L, appended.totalDurationMs())

        // Insert next (new item and existing item)
        val inserted = listOf(t1, t2, t3).insertNext(0, t4)
        assertEquals(listOf("t1", "t4", "t2", "t3"), inserted.map { it.identityKey })
        val movedNext = inserted.insertNext(0, t3)
        assertEquals(listOf("t1", "t3", "t4", "t2"), movedNext.map { it.identityKey })

        // Reorder: move current track itself (index 1 -> 3)
        val moveCurrent = reorderQueue(appended, currentIndex = 1, fromIndex = 1, toIndex = 3)
        assertNotNull(moveCurrent)
        assertEquals(listOf("t1", "t3", "t4", "t2"), moveCurrent!!.queue.map { it.identityKey })
        assertEquals(3, moveCurrent.currentIndex)

        // Reorder: move item before current to after current (0 -> 2, current=1 => new current=0)
        val moveAcrossForward = reorderQueue(appended, currentIndex = 1, fromIndex = 0, toIndex = 2)!!
        assertEquals(listOf("t2", "t3", "t1", "t4"), moveAcrossForward.queue.map { it.identityKey })
        assertEquals(0, moveAcrossForward.currentIndex)

        // Reorder: move item after current to before current (3 -> 0, current=1 => new current=2)
        val moveAcrossBack = reorderQueue(appended, currentIndex = 1, fromIndex = 3, toIndex = 0)!!
        assertEquals(listOf("t4", "t1", "t2", "t3"), moveAcrossBack.queue.map { it.identityKey })
        assertEquals(2, moveAcrossBack.currentIndex)

        // Invalid reorder
        assertNull(reorderQueue(appended, currentIndex = 1, fromIndex = 1, toIndex = 1))
        assertNull(reorderQueue(appended, currentIndex = 1, fromIndex = -1, toIndex = 2))

        // Batch remove by identity
        val removed = removeTracksByIdentity(appended, currentIndex = 2, identityKeys = setOf("t1", "t4"))
        assertEquals(2, removed.removedCount)
        assertEquals(listOf(0, 3), removed.removedIndices)
        assertEquals(listOf("t2", "t3"), removed.queue.map { it.identityKey })
        assertEquals(1, removed.currentIndex) // t3 was at 2, t1 removed before it -> now 1

        // Remove all
        val removedAll = removeTracksByIdentity(appended, currentIndex = 1, identityKeys = setOf("t1", "t2", "t3", "t4"))
        assertTrue(removedAll.queue.isEmpty())
        assertEquals(-1, removedAll.currentIndex)

        // Clear other tracks / Clear played tracks semantics
        val keepOnlyCurrent = listOf(appended[2])
        assertEquals(listOf("t3"), keepOnlyCurrent.map { it.identityKey })
        val dropPlayed = appended.drop(2)
        assertEquals(listOf("t3", "t4"), dropPlayed.map { it.identityKey })

        // Undo snapshot preserves queue, index, and position
        val snapshot = QueueUndoSnapshot(queue = appended, currentIndex = 2, positionMs = 45_000L)
        assertEquals(4, snapshot.queue.size)
        assertEquals(2, snapshot.currentIndex)
        assertEquals(45_000L, snapshot.positionMs)
    }

    // --- E02: Audio Effects ---

    @Test
    fun audioEffectPresetsClampingBalanceAndPersistence() {
        val store = mutableMapOf<String, String>()
        val manager = AudioEffectManager(
            getState = { k, d -> store[k] ?: d },
            putState = { k, v -> store[k] = v },
        )

        assertFalse(manager.state.value.enabled)
        assertEquals(AudioEffectPreset.FLAT, manager.state.value.preset)

        manager.setEnabled(true)
        manager.selectPreset(AudioEffectPreset.ROCK)
        assertTrue(manager.state.value.enabled)
        assertEquals(AudioEffectPreset.ROCK, manager.state.value.preset)
        assertEquals(AudioEffectPreset.ROCK.gainsMb, manager.state.value.bands.map { it.levelMb })

        // Custom band adjustment clamps to [min, max] and switches preset to CUSTOM
        manager.setBandLevel(0, 9999)
        assertEquals(AudioEffectPreset.CUSTOM, manager.state.value.preset)
        assertEquals(DEFAULT_MAX_BAND_MB, manager.state.value.bands[0].levelMb)
        manager.setBandLevel(1, -9999)
        assertEquals(DEFAULT_MIN_BAND_MB, manager.state.value.bands[1].levelMb)

        // Bass boost & channel balance clamping
        manager.setBassBoostStrength(1500)
        assertEquals(1000, manager.state.value.bassBoostStrength)
        manager.setBassBoostStrength(-50)
        assertEquals(0, manager.state.value.bassBoostStrength)
        manager.setBassBoostStrength(600)

        manager.setChannelBalance(-2.5f)
        assertEquals(-1.0f, manager.state.value.channelBalance, 0.0001f)
        manager.setChannelBalance(0.5f)
        assertEquals(0.5f, manager.state.value.channelBalance, 0.0001f)

        // Reload from persisted kv_state
        val reloaded = AudioEffectManager(
            getState = { k, d -> store[k] ?: d },
            putState = { k, v -> store[k] = v },
        )
        assertTrue(reloaded.state.value.enabled)
        assertEquals(AudioEffectPreset.CUSTOM, reloaded.state.value.preset)
        assertEquals(600, reloaded.state.value.bassBoostStrength)
        assertEquals(0.5f, reloaded.state.value.channelBalance, 0.0001f)
        assertEquals(DEFAULT_MAX_BAND_MB, reloaded.state.value.bands[0].levelMb)

        // Reset to default
        reloaded.resetToDefault()
        assertFalse(reloaded.state.value.enabled)
        assertEquals(AudioEffectPreset.FLAT, reloaded.state.value.preset)
        assertEquals(0, reloaded.state.value.bassBoostStrength)
        assertEquals(0f, reloaded.state.value.channelBalance, 0.0001f)
        assertTrue(reloaded.state.value.bands.all { it.levelMb == 0 })

        // Band resampling & stereo balance gain helpers
        val tenBand = mapPresetGainsToBandCount(AudioEffectPreset.BASS.gainsMb, 10, -1000, 1000)
        assertEquals(10, tenBand.size)
        assertTrue(tenBand.all { it in -1000..1000 })

        assertEquals(1.0f to 1.0f, channelGainsForBalance(0f))
        assertEquals(1.0f to 0.0f, channelGainsForBalance(-1.0f))
        assertEquals(0.0f to 1.0f, channelGainsForBalance(1.0f))
        val (l, r) = channelGainsForBalance(0.5f)
        assertEquals(0.5f, l, 0.001f)
        assertEquals(1.0f, r, 0.001f)
    }

    // --- S04: Bluetooth & Headset Policy ---

    // Pausing itself is ExoPlayer's setHandleAudioBecomingNoisy. While waiting for the network nothing plays, so the
    // app has to end the wait: the song must never come back through the speaker.
    @Test
    fun unpluggingEndsTheNetworkWaitOnlyForTheOutputInUse() {
        val wired = listOf(AudioDeviceInfo.TYPE_WIRED_HEADPHONES)
        val bluetooth = listOf(AudioDeviceInfo.TYPE_BLUETOOTH_A2DP)
        assertTrue(currentOutputRemoved(AudioOutputDeviceType.WIRED_HEADSET, wired))
        assertTrue(currentOutputRemoved(AudioOutputDeviceType.BLUETOOTH, bluetooth))
        assertFalse("正用蓝牙听，拔掉没在用的有线耳机不算", currentOutputRemoved(AudioOutputDeviceType.BLUETOOTH, wired))
        assertFalse(currentOutputRemoved(AudioOutputDeviceType.WIRED_HEADSET, bluetooth))
        assertFalse(currentOutputRemoved(AudioOutputDeviceType.SPEAKER, wired))
        assertFalse(currentOutputRemoved(AudioOutputDeviceType.WIRED_HEADSET, listOf(AudioDeviceInfo.TYPE_BUILTIN_SPEAKER)))
    }

    @Test
    fun savedCurveKeepsEveryHardwareBandAfterRestart() {
        val saved = listOf(0, 0, 0, 900, 0, 0, -300, 0, 0, 0)
        val store = mutableMapOf(AudioEffectManager.KEY_FX_PRESET to "CUSTOM", AudioEffectManager.KEY_FX_BAND_LEVELS to saved.joinToString(","))
        val manager = AudioEffectManager(getState = { k, d -> store[k] ?: d }, putState = { k, v -> store[k] = v })
        fun hardware() = manager.resolveBandLevelsForHardware(manager.state.value, 10, -1500, 1500)
        assertEquals(saved, hardware())
        manager.setEnabled(true)
        assertEquals(saved, hardware())
        manager.selectPreset(AudioEffectPreset.FLAT)
        assertEquals(List(10) { 0 }, hardware())
    }

    @Test
    fun removedHeadphonesAreToldFromTheSpeaker() {
        assertEquals(AudioOutputDeviceType.BLUETOOTH, audioOutputOf(listOf(AudioDeviceInfo.TYPE_BLUETOOTH_A2DP)))
        assertEquals(AudioOutputDeviceType.WIRED_HEADSET, audioOutputOf(listOf(AudioDeviceInfo.TYPE_USB_HEADSET)))
        assertEquals(AudioOutputDeviceType.SPEAKER, audioOutputOf(listOf(AudioDeviceInfo.TYPE_BUILTIN_MIC, AudioDeviceInfo.TYPE_REMOTE_SUBMIX)))
    }
}
