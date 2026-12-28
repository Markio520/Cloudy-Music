package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.recommend.RecommendationPreferences
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.awaitFmBatch
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.async
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class PolishCoreFmRaceTest {
    private val first = TrackItem("a", "同名曲", "甲", uri = "file:///fixture/a.wav", addedAt = 0)
    private val second = first.copy(identityKey = "b", artist = "乙 / 丙", uri = "file:///fixture/b.wav")
    private val third = first.copy(identityKey = "c", artist = "丁", uri = "file:///fixture/c.wav")
    private val start = PlaybackUiState(queue = listOf(first), currentIndex = 0, currentTrack = first)
    private var state = start
    private var revision = 0L
    private var preferences = RecommendationPreferences()

    private fun delayed(change: () -> Unit, expected: List<TrackItem>?) = runTest {
        val done = CompletableDeferred<List<TrackItem>>()
        val result = async(start = CoroutineStart.UNDISPATCHED) {
            awaitFmBatch(state, revision, { state }, { revision }, { preferences }) { done.await() }
        }
        change()
        done.complete(listOf(first, second, third))
        if (expected == null) assertNull(result.await()) else assertEquals(expected, result.await())
    }

    @Test
    fun delayedFmCannotReplaceAnotherQueueWithTheSameTitle() = delayed({
        state = start.copy(currentTrack = second, queue = listOf(second))
    }, null)

    @Test
    fun laterPauseOrSelectionWinsBeforeMediaAcknowledgement() = delayed({ revision++ }, null)

    @Test
    fun changedSourceRejectsRefillEvenIfTheSongsStayTheSame() = delayed({
        state = start.copy(playSource = "search")
    }, null)

    @Test
    fun changedFeedbackFiltersAlreadyScoredResultsInOrder() = delayed({
        preferences = preferences.copy(dislikedTrackKeys = setOf("a"), reducedArtists = setOf("丙"))
    }, listOf(third))

    @Test
    fun restoringAPausedQueueDoesNotCancelTheLauncherShortcut() {
        state = PlaybackUiState()
        delayed({ state = start }, listOf(first, second, third))
    }

    @Test
    fun progressTicksDoNotInvalidateTheRequest() = delayed({
        state = start.copy(positionMs = 12345, isBuffering = false)
    }, listOf(first, second, third))
}
