package com.markio520.cloudymusic.playback

import android.content.Context
import android.content.ContextWrapper
import android.media.AudioDeviceInfo
import androidx.media3.common.Player
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.audio.AudioOutputDeviceType
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import kotlinx.coroutines.yield
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.rules.TemporaryFolder

@OptIn(ExperimentalCoroutinesApi::class)
class PlaybackLifecycleTest {
    private val a = TrackItem("a", "A", "artist", uri = "content://test/a")
    private val b = TrackItem("b", "B", "artist", uri = "content://test/b")
    private val paused = PlaybackUiState(
        queue = listOf(a, b, a), currentIndex = 2, currentTrack = a, positionMs = 32_000L,
    )

    @Test
    fun controlsRetireVoiceResultsBeforeAConnectionOrFadeCanChangeUiState() {
        val folder = TemporaryFolder().apply { create() }
        val context = object : ContextWrapper(null) {
            override fun getDatabasePath(name: String) = File(folder.root, name)
            override fun getFilesDir(): File = folder.root
            override fun getApplicationContext(): Context = this
        }
        Dispatchers.setMain(StandardTestDispatcher())
        try {
            val repo = CloudyRepository(context)
            try {
                val playback = PlaybackController(context, repo, proAudioProvider = { null })
                var checkedAt = -1L
                playback.connectAllowed = {
                    checkedAt = playback.controlRevision
                    false // No controller, service, focus or audio can start.
                }
                val initial = playback.controlRevision
                playback.connect()
                assertEquals(initial, playback.controlRevision)
                val before = playback.state.value
                fun checkCommand(command: () -> Unit) {
                    val voice = playback.controlRevision
                    command()
                    assertTrue(checkedAt > voice)
                    assertEquals(before, playback.state.value)
                }
                checkCommand(playback::togglePlayPause)
                checkCommand(playback::skipToNext)
                checkCommand { playback.seekTo(2_000L) }
                checkCommand { playback.playQueue(listOf(a)) }
                val pending = playback.controlRevision
                playback.release()
                assertTrue(playback.controlRevision > pending)
            } finally {
                repo.db.close()
            }
        } finally {
            Dispatchers.resetMain()
            folder.delete()
        }
    }

    @Test
    fun passiveBindingBeforeConsentCannotBuildPlaybackResources() {
        val gate = PlaybackServiceGate()
        var starts = 0
        repeat(3) { assertFalse(gate.ensureStarted(false) { starts++ }) }
        assertEquals(0, starts)
        // A later controller or media-button start on the same service initializes once.
        assertTrue(gate.ensureStarted(true) { starts++ })
        assertTrue(gate.ensureStarted(true) { starts++ })
        assertFalse(gate.ensureStarted(false) { starts++ })
        assertEquals(1, starts)
    }

    @Test
    fun mediaButtonFirstAndNestedSessionRequestsDoNotBuildASecondPlayer() {
        val gate = PlaybackServiceGate()
        val actions = mutableListOf<String>()
        assertTrue(gate.ensureStarted(true) {
            actions += "media-button"
            assertFalse(gate.ensureStarted(true) { actions += "nested" })
        })
        assertTrue(gate.ensureStarted(true) { actions += "session" })
        gate.close()
        assertFalse(gate.ensureStarted(true) { actions += "late" })
        assertEquals(listOf("media-button"), actions)
    }

    @Test
    fun autoSearchOnlyReturnsPlayableMatchesBeforeApplyingTheLimit() {
        val unavailable = a.copy(title = "sample", unsupported = true)
        val found = b.copy(title = "Sample")
        val library = List(52) { unavailable.copy(identityKey = "$it") } +
            listOf(a, found.copy(uri = ""), found)
        assertEquals(listOf(found), CloudyAutoBrowseTree.searchPlayable(library, " sample "))
        assertTrue(CloudyAutoBrowseTree.searchPlayable(listOf(unavailable, b), "sample").isEmpty())
        assertTrue(CloudyAutoBrowseTree.searchPlayable(library, "   ").isEmpty())
        assertEquals(50, CloudyAutoBrowseTree.searchPlayable(List(60) { found }, "sample").size)
    }

    @Test
    fun autoSelectionCannotTransferARequestedRowToItsNeighbour() {
        val requested = listOf(a, null, a.copy(unsupported = true), b, a)
        for (index in listOf(1, 2, 5)) {
            assertTrue(CloudyAutoBrowseTree.playableSelection(requested, index).tracks.isEmpty())
        }
        val selected = CloudyAutoBrowseTree.playableSelection(requested, 3)
        assertEquals(listOf(a, b, a), selected.tracks)
        assertEquals(1, selected.index)
        assertEquals(b, selected.tracks[selected.index])
        assertEquals(2, CloudyAutoBrowseTree.playableSelection(requested, 4).index)
    }

    @Test
    fun confirmedStartIsDistinctFromAnOrdinaryTapEvenAtZero() {
        val track = a.copy(durationMs = 120_000L)
        assertNull(track.confirmedStartPosition(null))
        assertEquals(0L, track.confirmedStartPosition(0L))
        assertEquals(0L, track.confirmedStartPosition(-1L))
        assertEquals(3_000L, track.confirmedStartPosition(3_000L))
        assertEquals(120_000L, track.confirmedStartPosition(140_000L))
        assertEquals(140_000L, a.copy(durationMs = 0L).confirmedStartPosition(140_000L))
    }

    @Test
    fun sameItemSystemSeekStaysPausedAndIgnoresStaleOrRepeatedRows() {
        val restart = paused.atPlayerPosition(2, "a", 0L)!!
        assertEquals(0L, restart.positionMs)
        assertFalse(restart.isPlaying)
        assertFalse(restart.isActive)
        assertNull(restart.atPlayerPosition(0, "a", 11_000L))
        assertNull(restart.atPlayerPosition(2, "b", 22_000L))
        assertNull(restart.copy(queue = listOf(a)).atPlayerPosition(2, "a", 9_000L))
    }

    @Test
    fun carInsertionAndMovesUseTheAcceptedTimelineAndPreserveRepeatedItems() {
        val c = a.copy(identityKey = "c", title = "C")
        val added = externalQueueOrder(paused.queue, listOf(c), listOf("a", "c", "b", "a"))
        assertEquals(listOf(a, c, b, a), added)
        assertEquals(listOf(a, a, b), externalQueueOrder(paused.queue, emptyList(), listOf("a", "a", "b")))
        assertNull(externalQueueOrder(paused.queue, listOf(c), listOf("a", "unknown", "c")))
        assertEquals(emptyList<TrackItem>(), externalQueueOrder(paused.queue, emptyList(), emptyList()))
    }

    @Test
    fun pauseUsesPlayerPositionAndOnlyChangedDataReachesStorage() {
        val writes = mutableListOf<List<Any?>>()
        val saver = PlaybackSnapshotWriter { keys, index, position, mode ->
            writes.add(listOf(keys, index, position, mode))
        }
        saver.save(paused)
        val stopped = paused.atPlayerPosition(2, "a", 32_916L)!!
        saver.save(stopped)
        saver.save(stopped.copy(isBuffering = true))
        saver.save(stopped.copy(playMode = PlayMode.SHUFFLE))
        saver.save(PlaybackUiState())
        assertEquals(
            listOf(
                listOf(listOf("a", "b", "a"), 2, 32_000L, PlayMode.SEQUENTIAL),
                listOf(null, 2, 32_916L, PlayMode.SEQUENTIAL),
                listOf(null, 2, 32_916L, PlayMode.SHUFFLE),
                listOf(emptyList<String>(), 0, 0L, PlayMode.SEQUENTIAL),
            ), writes,
        )
    }

    @Test
    fun failedCheckpointIsRetriedIncludingQueueAndInvalidRowsNeverReplaceIt() {
        var attempts = 0
        val saver = PlaybackSnapshotWriter { keys, _, _, _ ->
            assertEquals(listOf("a", "b", "a"), keys)
            if (++attempts == 1) error("synthetic write failure")
        }
        saver.save(paused.copy(currentIndex = 1))
        assertEquals(0, attempts)
        assertTrue(runCatching { saver.save(paused) }.exceptionOrNull() is IllegalStateException)
        saver.save(paused)
        assertEquals(2, attempts)
    }

    @Test
    fun replayingTheSameIdOrExplicitlySeekingCancelsOlderResumeReads() = runTest {
        val pending = PendingResume(this)
        val applied = mutableListOf<Long>()
        val first = CompletableDeferred<Long>()
        pending.read({ first.await() }) { applied.add(it) }
        yield()
        pending.read({ 8_000L }) { applied.add(it) }
        first.complete(12_000L)
        yield()
        assertEquals(listOf(8_000L), applied)
        val second = CompletableDeferred<Long>()
        pending.read({ second.await() }) { applied.add(it) }
        yield()
        pending.cancel()
        second.complete(45_000L)
        yield()
        assertEquals(listOf(8_000L), applied)
    }

    @Test
    fun explicitPauseDiscardsTheDelayedHeadsetToggleAndResetsClickCount() = runTest {
        val commands = mutableListOf<Int>()
        val keys = HeadsetClicks(this, 300L) { commands.add(it) }
        keys.click()
        advanceTimeBy(250L)
        keys.cancel()
        advanceTimeBy(100L)
        assertTrue(commands.isEmpty())
        keys.click()
        keys.click()
        advanceTimeBy(301L)
        assertEquals(listOf(2), commands)
    }

    @Test
    fun releasingWhileFadingRestoresVolumeAndBlocksLateTimerAndResume() = runTest {
        var volume = 0.8f
        var pauses = 0
        val timer = SleepTimerManager(
            this, { pauses++ }, { volume = it }, { volume }, { testScheduler.currentTime },
        )
        val pending = PendingResume(this)
        val read = CompletableDeferred<Long>()
        var state = paused
        pending.read({ read.await() }) { state = state.copy(positionMs = it) }
        timer.startDuration(1)
        advanceTimeBy(55_000L)
        runCurrent()
        assertEquals(0.4f, volume, .001f)
        timer.release()
        pending.cancel()
        read.complete(99_000L)
        advanceTimeBy(10_000L)
        assertEquals(0, pauses)
        assertEquals(0.8f, volume, .001f)
        assertFalse(timer.state.value.active)
        assertEquals(paused, state)
    }

    @Test
    fun completedTrackStopsAtTheLimitAndLateCompletionDoesNotPauseAgain() = runTest {
        var pauses = 0
        val timer = SleepTimerManager(this, { pauses++ }, {})
        timer.startAfterTracks(2)
        assertFalse(timer.onTrackCompleted())
        assertTrue(timer.stopsAfterThisTrack)
        assertTrue(timer.onTrackCompleted())
        assertFalse(timer.onTrackCompleted())
        assertEquals(1, pauses)
    }

    @Test
    fun interruptedFailuresCannotAutoSkipOrRestart() {
        assertTrue(canRecoverPlayback(true, Player.PLAYBACK_SUPPRESSION_REASON_NONE, false))
        assertFalse(canRecoverPlayback(false, Player.PLAYBACK_SUPPRESSION_REASON_NONE, false))
        assertFalse(canRecoverPlayback(true, Player.PLAYBACK_SUPPRESSION_REASON_TRANSIENT_AUDIO_FOCUS_LOSS, false))
        assertFalse(canRecoverPlayback(true, Player.PLAYBACK_SUPPRESSION_REASON_NONE, true))
    }

    @Test
    fun serviceKeepsOnlyLiveOrBufferingPlaybackAfterTaskRemoval() {
        assertTrue(keepPlaybackService(true, 1, Player.STATE_READY))
        assertTrue(keepPlaybackService(true, 1, Player.STATE_BUFFERING))
        assertFalse(keepPlaybackService(false, 1, Player.STATE_READY))
        assertFalse(keepPlaybackService(true, 1, Player.STATE_IDLE))
        assertFalse(keepPlaybackService(true, 1, Player.STATE_ENDED))
        assertFalse(keepPlaybackService(true, 0, Player.STATE_BUFFERING))
    }

    @Test
    fun unplugBatchMayContainMoreThanOneOutput() {
        val removed = listOf(AudioDeviceInfo.TYPE_WIRED_HEADSET, AudioDeviceInfo.TYPE_BLUETOOTH_A2DP)
        assertTrue(currentOutputRemoved(AudioOutputDeviceType.WIRED_HEADSET, removed))
        assertTrue(currentOutputRemoved(AudioOutputDeviceType.BLUETOOTH, removed))
        assertFalse(currentOutputRemoved(AudioOutputDeviceType.SPEAKER, removed))
    }
}
