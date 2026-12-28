package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.recommend.PrivateFmEngine
import com.markio520.cloudymusic.data.recommend.RecommendationPreferences
import com.markio520.cloudymusic.data.stats.ListeningPlaySources
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.playback.QueueUndoSnapshot
import com.markio520.cloudymusic.playback.reconnectedSource
import com.markio520.cloudymusic.playback.restoringQueue
import com.markio520.cloudymusic.ui.FmFeedbackActions
import com.markio520.cloudymusic.ui.fmRefill
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PolishCoreFmRevisionTest {
    private val a = TrackItem("a", "同名曲", "甲", uri = "file:///fixture/a.wav", addedAt = 0L)
    private val b = a.copy(identityKey = "b", artist = "乙", uri = "file:///fixture/b.wav")
    private val fm = PrivateFmEngine()
    private val actions = FmFeedbackActions(fm)
    private val undone = mutableListOf<RecommendationPreferences>()
    private val reduced = mutableListOf<String>()

    private fun dislike(track: TrackItem): () -> Unit {
        val (_, token) = fm.dislikeTrack(track)
        return actions.bind(token, track.artist, { undone.add(it) }, { reduced.add(it) })
    }

    @Test
    fun reconnectKeepsFmOnlyForTheSameOrderedQueue() {
        val state = PlaybackUiState(queue = listOf(a, b, a), playSource = ListeningPlaySources.FM)
        assertEquals(ListeningPlaySources.FM, state.reconnectedSource(listOf(a, b.copy(title = "已改标签"), a)))
        assertEquals(ListeningPlaySources.OTHER, state.reconnectedSource(listOf(b, a, a)))
        assertEquals(ListeningPlaySources.OTHER, state.reconnectedSource(listOf(a, b)))
        assertEquals(ListeningPlaySources.OTHER, PlaybackUiState().reconnectedSource(state.queue))
    }

    @Test
    fun undoRestoresFmAndRefillsOnlyOnceTheRestoredRowIsCurrent() {
        val saved = QueueUndoSnapshot(listOf(a, b), 1, 12345L, playSource = ListeningPlaySources.FM)
        val manual = PlaybackUiState(queue = listOf(a), currentTrack = a, currentIndex = 0)
        val pending = manual.restoringQueue(saved, null)
        assertEquals(ListeningPlaySources.FM, pending.playSource)
        assertEquals(12345L, pending.positionMs)
        assertNull(pending.fmRefill())
        val restored = pending.copy(currentTrack = b)
        assertEquals(saved.queue to 1, restored.fmRefill())
        val back = restored.restoringQueue(saved.copy(playSource = ListeningPlaySources.OTHER), 1)
        assertNull(back.fmRefill())
        assertEquals(12345L, back.positionMs)
        assertNull(restored.copy(currentIndex = -1, currentTrack = null).fmRefill())
    }

    @Test
    fun sameTitleArtistActionBelongsOnlyToTheDisplayedFeedback() {
        val older = dislike(a)
        val firstArtist = requireNotNull(actions.artistAction(older))
        val latest = dislike(b)
        assertNull(actions.artistAction(older))
        firstArtist.second()
        assertTrue(reduced.isEmpty())
        val nextArtist = requireNotNull(actions.artistAction(latest))
        nextArtist.second()
        nextArtist.second()
        latest()
        assertEquals(listOf("乙"), reduced)
        assertTrue(undone.isEmpty())
    }

    @Test
    fun sameTrackAgainDoesNotReactivatePreviousUndo() {
        val first = dislike(a)
        first()
        val next = dislike(a)
        first()
        assertEquals(setOf("a"), fm.currentPreferences().dislikedTrackKeys)
        next()
        next()
        assertEquals(2, undone.size)
        assertTrue(fm.currentPreferences().dislikedTrackKeys.isEmpty())
    }

    @Test
    fun preferenceChangeInvalidatesBothActionsButDailyUpdatesPreserveThem() {
        val old = dislike(a)
        val secondary = requireNotNull(actions.artistAction(old))
        actions.clear()
        old()
        secondary.second()
        assertTrue(undone.isEmpty() && reduced.isEmpty())
        val latest = dislike(b)
        fm.updatePreferences(fm.currentPreferences().copy(dailyBatch = 4))
        latest()
        assertEquals(4, undone.single().dailyBatch)
        assertEquals(setOf("a"), undone.single().dislikedTrackKeys)
    }
}
