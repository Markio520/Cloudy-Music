package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.PlaylistRemoveUndo
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.screens.PlaylistDetailScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h800dp-port-mdpi")
class PolishReviewUndoCardTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules

    @Test
    fun staleUndoTapCannotRestoreTheNewSong() = checkCard(undo = true)

    @Test
    fun staleDismissTapCannotHideTheNewSong() = checkCard(undo = false)

    private fun checkCard(undo: Boolean) {
        val compose = screen.compose
        val playlist = PlaylistItem("p", "测试歌单")
        val old = PlaylistRemoveUndo("p", TrackItem("a", "旧曲", "歌手"), 0, null, null)
        val current = old.copy(removedTrack = TrackItem("b", "新曲", "歌手"))
        val state = MutableStateFlow(MainUiState(playlistRemoveUndo = old))
        var displayed by mutableStateOf(old)
        val attempts = mutableListOf<PlaylistRemoveUndo>()
        val accepted = mutableListOf<String>()
        fun deliver(card: PlaylistRemoveUndo, operation: String) {
            attempts.add(card)
            if (state.claimPlaylistUndo(card)) accepted.add(operation)
        }
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                PlaylistDetailScreen(
                    playlist, null, emptyList(), emptySet(), false, null, false, 0.dp,
                    {}, emptyList(), { _, _ -> }, { _, _ -> }, { _, _ -> }, {}, {}, {}, {}, { _, _ -> },
                    { _, _ -> }, { _, _ -> }, {}, {}, { _, _ -> },
                    removeUndo = displayed,
                    onUndoRemove = { deliver(it, "undo") },
                    onDismissUndoRemove = { deliver(it, "dismiss") },
                )
            }
        }
        fun clickCard() {
            val button = if (undo) compose.onNodeWithText("撤销") else compose.onNodeWithContentDescription("关闭")
            button.assertIsDisplayed().performClick()
            screen.settle()
        }
        compose.onNodeWithText("已移除「旧曲」").assertIsDisplayed()
        // The writer has published B. Delay only the frame that replaces the card for A.
        compose.runOnIdle { state.value = state.value.copy(playlistRemoveUndo = current) }
        clickCard()
        assertSame(old, attempts.single())
        assertSame(current, state.value.playlistRemoveUndo)
        assertEquals(emptyList<String>(), accepted)
        compose.runOnIdle { displayed = current }
        compose.onNodeWithText("已移除「新曲」").assertIsDisplayed()
        clickCard()
        assertEquals(2, attempts.size)
        assertSame(current, attempts.last())
        assertNull(state.value.playlistRemoveUndo)
        assertEquals(listOf(if (undo) "undo" else "dismiss"), accepted)
    }
}
