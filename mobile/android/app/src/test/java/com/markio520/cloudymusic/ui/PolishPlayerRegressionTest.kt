package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.activity.ComponentDialog
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.Text
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertHeightIsAtLeast
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertWidthIsAtLeast
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipeLeft
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.components.LocalReduceMotion
import com.markio520.cloudymusic.ui.components.ReorderState
import com.markio520.cloudymusic.ui.components.SwipeRevealState
import com.markio520.cloudymusic.ui.components.SwipeSongRow
import com.markio520.cloudymusic.ui.components.rememberReorderState
import com.markio520.cloudymusic.ui.player.EnhancedQueueSheet
import com.markio520.cloudymusic.ui.player.NowPlayingScreen
import com.markio520.cloudymusic.ui.player.shownLyricText
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CoverPaletteExtractor
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi", fontScale = 1.4f)
class PolishPlayerRegressionTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose
    private val songs = List(3) { TrackItem("k$it", "测试曲目 $it", "合成歌手", uri = "file:///$it.wav") }
    private val plain = LyricLine(0, 0, "无时间轴", roman = "wu shi jian zhou")
    private val initial = PlaybackUiState(
        queue = songs, currentTrack = songs[0], currentIndex = 0, durationMs = 39_723_000L,
        lyrics = listOf(plain, LyricLine(0, 0, "合成文本")), lyricsPlain = true,
    )
    private var playback by mutableStateOf(initial)
    private val actions = mutableListOf<String>()

    private fun screenWithPlayer() {
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                CompositionLocalProvider(LocalReduceMotion provides true) {
                    NowPlayingScreen(
                        playback, { 37_123_000L }, false, PlayerStageStyle.LYRICS, true,
                        CoverPaletteExtractor.fallbackFor("motion"), onQueueChange = {}, onDismiss = {}, onTogglePlay = {},
                        onNext = { actions += "next" }, onPrevious = {}, onSeek = { actions += "seek" },
                        onCyclePlayMode = {}, onToggleFavorite = {}, onAddToPlaylist = {},
                        onRetryPlayback = { actions += "retry" }, onDismissError = { actions += "close" },
                    )
                }
            }
        }
        screen.settle()
    }

    @Test
    fun errorActionsHaveFullTargetsAndDistinctEffects() {
        playback = initial.copy(errorMessage = "网络已断开，当前歌曲暂时无法播放", recoveryHint = "联网后将自动继续", waitingForNetwork = true)
        screenWithPlayer()
        screen.shot("B-error-320-light-140")
        listOf(
            compose.onNodeWithText("重试"), compose.onNodeWithText("跳过"),
            compose.onNodeWithContentDescription("关闭提示"),
        ).forEach { it.assertIsDisplayed().assertWidthIsAtLeast(48.dp).assertHeightIsAtLeast(48.dp).performClick() }
        assertEquals(listOf("retry", "next", "close"), actions)
        compose.onNodeWithText("10:18:43").assertIsDisplayed()
        compose.onNodeWithText("11:02:03").assertIsDisplayed()
    }

    @Test
    fun untimedLyricsKeepCopyAndCardWithoutSeekingToZero() {
        screenWithPlayer()
        compose.onNodeWithText(plain.text).performClick()
        screen.settle()
        compose.onNodeWithText("从这句播放").assertDoesNotExist()
        compose.onNodeWithText("复制这句").assertIsDisplayed()
        compose.onNodeWithText("歌词卡片").assertIsDisplayed()
        assertTrue(actions.isEmpty())
        assertEquals("无时间轴\nwu shi jian zhou", shownLyricText(plain, LyricDisplayMode.BILINGUAL))
    }

    @Test
    fun aSongSwitchDismissesThePreviousMenuAndDropsItsSeek() {
        screenWithPlayer()
        val bar = compose.onNodeWithContentDescription("播放进度")
        bar.performTouchInput { down(centerLeft); moveTo(center) }
        playback = initial.copy(currentTrack = songs[1], currentIndex = 1)
        screen.settle()
        bar.performTouchInput { up() }
        screen.settle()
        assertTrue(actions.isEmpty())
        compose.onNodeWithText(songs[1].title).performClick()
        screen.settle()
        compose.onNodeWithText("歌曲信息").assertIsDisplayed()
        playback = initial
        screen.settle()
        compose.onNodeWithText("歌曲信息").assertDoesNotExist()
    }

    @Test
    fun swipeCancellationKeepsTheRowAndDoubleBackDismissesOnce() {
        compose.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                EnhancedQueueSheet(initial, { actions += "dismiss" }, {}, { actions += "remove" }, { _, _ -> }, {}, {}, {}, {}, {}, {})
            }
        }
        screen.settle()
        val row = compose.onNodeWithText(songs[1].title)
        row.performTouchInput { down(centerRight); moveTo(centerLeft); cancel() }
        screen.settle()
        assertTrue(actions.isEmpty())
        row.assertIsDisplayed()
        val dialog = ShadowDialog.getLatestDialog() as ComponentDialog
        compose.runOnIdle { repeat(2) { dialog.onBackPressedDispatcher.onBackPressed() } }
        screen.settle()
        assertEquals(listOf("dismiss"), actions)
    }

    @Test
    fun cancelledRowSwipeDoesNotExposeActionsAndDoubleTapOnlyRunsOnce() {
        val reveal = SwipeRevealState()
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                SwipeSongRow("k0", reveal, false, {}, {}, { actions += "like" }) {
                    Text("列表歌曲", Modifier.fillMaxWidth().height(60.dp))
                }
            }
        }
        screen.settle()
        val row = compose.onNodeWithText("列表歌曲")
        row.performTouchInput { down(centerRight); moveTo(centerLeft); cancel() }
        screen.settle()
        compose.onNodeWithText("喜欢").assertDoesNotExist()
        row.performTouchInput { swipeLeft() }
        screen.settle()
        compose.mainClock.autoAdvance = false
        repeat(2) { compose.onNodeWithText("喜欢").performClick() }
        compose.mainClock.advanceTimeBy(1_200)
        screen.settle()
        assertEquals(listOf("like"), actions)
        compose.onNodeWithText("喜欢").assertDoesNotExist()
    }

    @Test
    fun accessibleReorderWaitsForAcknowledgementAndRollsBackIfRefused() {
        lateinit var state: ReorderState<String>
        val ids = songs.map { it.identityKey }
        compose.setContent {
            val list = rememberLazyListState()
            state = rememberReorderState(ids, list, { it }) { from, to -> actions += "$from:$to" }
            LazyColumn(state = list) {
                items(state.items, key = { it }) { Box(Modifier.fillMaxWidth().height(56.dp)) }
            }
        }
        screen.settle()
        compose.mainClock.autoAdvance = false
        compose.runOnIdle {
            assertTrue(state.moveBy("k0", 1))
            assertFalse(state.moveBy("k0", 1))
            assertFalse(state.start("k1"))
            assertEquals(listOf("k1", "k0", "k2"), state.items)
        }
        compose.mainClock.advanceTimeBy(1_200)
        compose.runOnIdle {
            assertEquals(listOf("0:1"), actions)
            assertEquals(ids, state.items)
        }
    }
}
