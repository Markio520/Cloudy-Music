package com.markio520.cloudymusic.ui

import com.markio520.cloudymusic.data.recommend.PrivateFmEngine
import com.markio520.cloudymusic.model.PlaylistRemoveUndo
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class PolishReviewUndoTest {
    private val first = TrackItem("a", "同名", "歌手甲")
    private val second = TrackItem("b", "同名", "歌手乙")

    @Test
    fun stalePlaylistCardCannotClaimAnEqualButNewRemovalOrAnotherPlaylist() {
        val old = PlaylistRemoveUndo("one", first, 1, "prev", "next")
        val fresh = old.copy()
        assertEquals(old, fresh)
        assertNotSame(old, fresh)
        for (current in listOf(fresh, old.copy(playlistId = "two"), old.copy(removedTrack = second))) {
            val state = MutableStateFlow(MainUiState(playlistRemoveUndo = current, libraryQuery = "保留"))
            assertFalse(state.claimPlaylistUndo(old))
            assertSame(current, state.value.playlistRemoveUndo)
            assertTrue(state.claimPlaylistUndo(current))
            assertNull(state.value.playlistRemoveUndo)
            assertEquals("保留", state.value.libraryQuery)
            assertFalse(state.claimPlaylistUndo(current))
        }
    }

    @Test
    fun snackbarRequiresBothDisplayedMessageAndOriginalActionObject() {
        val message = "已从歌单移除 1 首"
        val action: Pair<String, () -> Unit> = "撤销" to {}
        val state = MutableStateFlow(MainUiState(snackbarMessage = message, snackbarAction = action))
        assertFalse(state.consumeSnackbar("旧提示", action))
        assertFalse(state.consumeSnackbar(message, null))
        assertFalse(state.consumeSnackbar(message, action.copy()))
        assertSame(action, state.value.snackbarAction)
        assertTrue(state.consumeSnackbar(message, action))
        assertNull(state.value.snackbarAction)
        assertNull(state.value.snackbarMessage)
        assertFalse(state.consumeSnackbar(message, action))
    }

    @Test
    fun sameTitleFeedbackCannotHijackTheEarlierUndoOrArtistButton() {
        val engine = PrivateFmEngine(randomSeed = 17L)
        val actions = FmFeedbackActions(engine)
        val restored = mutableListOf<Set<String>>()
        val reduced = mutableListOf<String>()
        val state = MutableStateFlow(MainUiState())
        fun dislike(track: TrackItem): Pair<String, () -> Unit> {
            val token = engine.dislikeTrack(track).second
            val undo = actions.bind(token, track.artist, { restored.add(it.dislikedTrackKeys) }, { reduced.add(it) })
            val displayed = "撤销" to undo
            state.value = state.value.copy(snackbarMessage = token.label, snackbarAction = displayed)
            return displayed
        }
        val old = dislike(first)
        val oldLabel = requireNotNull(state.value.snackbarMessage)
        val oldArtist = requireNotNull(actions.artistAction(old.second))
        val current = dislike(second)
        assertEquals(oldLabel, state.value.snackbarMessage)
        assertNotSame(old.second, current.second)
        assertFalse(state.consumeSnackbar(oldLabel, old))
        old.second()
        oldArtist.second()
        assertTrue(restored.isEmpty())
        assertTrue(reduced.isEmpty())
        assertEquals(setOf("a", "b"), engine.currentPreferences().dislikedTrackKeys)
        assertSame(current, state.value.snackbarAction)
        assertTrue(state.consumeSnackbar(oldLabel, current))
        current.second()
        assertEquals(listOf(setOf("a")), restored)
        assertEquals(setOf("a"), engine.currentPreferences().dislikedTrackKeys)
    }
}
