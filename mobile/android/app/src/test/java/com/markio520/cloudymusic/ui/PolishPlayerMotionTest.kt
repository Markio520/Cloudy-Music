package com.markio520.cloudymusic.ui

import android.app.Application
import android.view.View
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTouchInput
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.components.FloatingMiniPlayer
import com.markio520.cloudymusic.ui.components.moved
import com.markio520.cloudymusic.ui.player.EnhancedQueueSheet
import com.markio520.cloudymusic.ui.player.NowPlayingScreen
import com.markio520.cloudymusic.ui.player.PlayerDragState
import com.markio520.cloudymusic.ui.player.PlayerExpandHost
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CoverPaletteExtractor
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

/** Uses the same public controls and fixed frame clock on both sides of a visual comparison. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h720dp-port-mdpi")
class PolishPlayerMotionTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose
    private val tracks = listOf("原点", "远山", "微光", "日出").mapIndexed { i, title ->
        TrackItem("motion$i", title, "合成样本 $i", uri = "file:///motion$i.wav", durationMs = 60_000L)
    }
    private var index by mutableStateOf(0)
    private var position by mutableStateOf(0L)
    private var playing by mutableStateOf(false)
    private var favorite by mutableStateOf(false)
    private val seeks = mutableListOf<Long>()
    private val likes = mutableListOf<String>()
    private var open by mutableStateOf(true)
    private val drag = PlayerDragState()
    private var sheet: View? = null

    private fun frame(name: String, ms: Long) {
        // Apply pending snapshots before advancing the frame clock. The activity and a
        // newly created dialog each need their own traversal on the main looper.
        if (ms > 0) {
            screen.settle()
            compose.mainClock.advanceTimeBy(ms)
        }
        screen.settle()
        val window = sheet
        if (window == null) screen.shot("B-$name") else screen.shot("B-$name", window)
    }

    private fun player(stage: PlayerStageStyle = PlayerStageStyle.VINYL, mini: Boolean = false) {
        open = !mini
        var source by mutableStateOf<Rect?>(null)
        compose.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background), contentAlignment = Alignment.BottomCenter) {
                    val song = tracks[index]
                    if (mini) FloatingMiniPlayer(
                        song, false, { .4f }, { open = true }, {}, {}, {}, onCoverBounds = { source = it },
                    )
                    PlayerExpandHost(open, source, drag, { open = false }) {
                        NowPlayingScreen(
                            playback = PlaybackUiState(
                                currentTrack = song, queue = tracks, currentIndex = index,
                                durationMs = song.durationMs, isPlaying = playing,
                                lyrics = listOf(
                                    LyricLine(0, 2_400, "第${index + 1}组样本", timed = true, translation = "Sample ${index + 1}"),
                                    LyricLine(2_400, 5_000, "第二行", timed = true, translation = "Second line"),
                                ),
                            ),
                            position = { position }, isFavorite = favorite, defaultStage = stage, swipeToSkip = true,
                            ambient = CoverPaletteExtractor.fallbackFor(song.identityKey),
                            onQueueChange = {}, onDismiss = { open = false },
                            onTogglePlay = { playing = !playing }, onNext = { index++ }, onPrevious = { index-- },
                            onSeek = { seeks += it; position = it }, onCyclePlayMode = {},
                            onToggleFavorite = { likes += it.identityKey; favorite = !favorite },
                            onAddToPlaylist = {}, dragState = drag,
                        )
                    }
                }
            }
        }
        screen.settle()
        compose.mainClock.autoAdvance = false
    }

    private fun click(label: String) = compose.onNodeWithContentDescription(label).performClick()

    @Test
    fun expandReverseAndReopen() {
        player(mini = true)
        frame("expand-0", 0)
        compose.onNodeWithText(tracks[0].title).performClick()
        frame("expand-1", 80)
        compose.onNodeWithContentDescription("收起播放页").assertExists()
        compose.runOnIdle { open = false }
        frame("expand-reverse", 112)
        compose.runOnIdle { open = true }
        frame("expand-2", 480)
        compose.onNodeWithContentDescription("收起播放页").assertIsDisplayed()
        assertEquals(0f, drag.offset.value)
        click("收起播放页")
        frame("expand-return", 416)
        compose.onNodeWithContentDescription("收起播放页").assertDoesNotExist()
        compose.onNodeWithText(tracks[0].title).assertIsDisplayed()
    }

    @Test
    fun stageSwipeCancelsThenSlidesInBothDirections() {
        player(PlayerStageStyle.SCENE)
        compose.runOnIdle { position = 100L }
        frame("stage-start", 400)
        val first = compose.onNodeWithText("Sample 1")
        first.performTouchInput {
            down(center)
            moveBy(Offset(-96f, 0f))
            cancel()
        }
        frame("stage-cancel", 320)
        assertEquals(0, index)
        first.performTouchInput {
            down(center)
            moveBy(Offset(-96f, 0f))
            up()
        }
        frame("stage-exit", 64)
        assertEquals(0, index)
        frame("stage-enter", 160)
        frame("stage-next", 480)
        assertEquals(1, index)
        compose.onNodeWithText("Sample 2").performTouchInput {
            down(center)
            moveBy(Offset(96f, 0f))
            up()
        }
        frame("stage-previous", 640)
        assertEquals(0, index)
        first.assertIsDisplayed()
    }

    @Test
    fun needleHeartAndTrackReversal() {
        player()
        frame("needle-0", 0)
        click("播放")
        click("喜欢")
        frame("needle-1", 112)
        click("取消喜欢")
        frame("heart-reverse", 80)
        frame("needle-2", 720)
        assertEquals(listOf("motion0", "motion0"), likes)
        compose.onNodeWithContentDescription("喜欢").assertIsDisplayed()
        click("暂停")
        frame("needle-parked", 512)
        click("下一首")
        frame("track-1", 128)
        compose.onNodeWithText("远山").assertIsDisplayed()
        click("上一首")
        frame("track-reverse", 96)
        frame("track-2", 720)
        compose.onNodeWithText("原点").assertIsDisplayed()
        compose.onNodeWithText("远山").assertDoesNotExist()
        assertEquals(0, index)
    }

    @Test
    fun timedBilingualLineAndSeekBack() {
        player(PlayerStageStyle.SCENE)
        frame("lyric-0", 0)
        compose.runOnIdle { position = 100L }
        frame("lyric-1", 64)
        compose.runOnIdle { position = 2_300L }
        frame("lyric-2", 96)
        compose.onNodeWithText("Sample 1").assertIsDisplayed()
        compose.runOnIdle { position = 2_600L }
        frame("lyric-next", 128)
        val outgoing = compose.onAllNodesWithText("Sample 1").fetchSemanticsNodes().size
        val incoming = compose.onAllNodesWithText("Second line").fetchSemanticsNodes().size
        compose.runOnIdle { position = 0L }
        frame("lyric-reverse", 448)
        compose.onNodeWithText("Sample 1").assertIsDisplayed()
        compose.onNodeWithText("Second line").assertDoesNotExist()
        assertEquals("Incoming translation", 1, incoming)
        assertEquals("Overlapping old translation", 0, outgoing)
    }

    @Test
    fun cancelledScrubThenOneCompletedDrag() {
        player()
        frame("scrub-0", 0)
        val bar = compose.onNodeWithContentDescription("播放进度")
        bar.performTouchInput {
            down(centerLeft)
            moveTo(center)
        }
        frame("scrub-1", 112)
        bar.performTouchInput { cancel() }
        frame("scrub-cancel", 480)
        val cancelled = seeks.toList()
        bar.performTouchInput {
            down(centerLeft)
            moveTo(center)
            up()
        }
        frame("scrub-2", 480)
        assertTrue("Cancelled seek committed $cancelled", cancelled.isEmpty())
        assertEquals(1, seeks.size)
        assertTrue(seeks.single() in 29_000L..31_000L)
    }

    @Test
    fun queueAppearsReorderCancelsThenCommits() {
        var shown by mutableStateOf(false)
        var queue by mutableStateOf(tracks)
        val moves = mutableListOf<Pair<Int, Int>>()
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background))
                if (shown) EnhancedQueueSheet(
                    PlaybackUiState(currentTrack = tracks[0], queue = queue, currentIndex = 0),
                    { shown = false }, {}, {}, { from, to -> moves += from to to; queue = queue.moved(from, to) },
                    {}, {}, {}, {}, {}, {},
                )
            }
        }
        screen.settle()
        compose.mainClock.autoAdvance = false
        frame("queue-0", 0)
        compose.runOnIdle { shown = true }
        repeat(4) {
            screen.settle()
            compose.mainClock.advanceTimeByFrame()
        }
        screen.settle()
        sheet = checkNotNull(ShadowDialog.getLatestDialog()) { "Queue dialog did not attach" }.window!!.decorView
        frame("queue-1", 80)
        val entering = compose.onNodeWithText("播放队列").fetchSemanticsNode().boundsInRoot.top
        frame("queue-2", 720)
        val settled = compose.onNodeWithText("播放队列").fetchSemanticsNode().boundsInRoot.top
        assertTrue("Queue stopped at $settled after entering at $entering", entering > settled)
        val locate = compose.onNodeWithContentDescription("定位当前播放").fetchSemanticsNode().boundsInRoot
        val search = compose.onNodeWithContentDescription("搜索队列").fetchSemanticsNode().boundsInRoot
        val more = compose.onNodeWithContentDescription("队列操作").fetchSemanticsNode().boundsInRoot
        assertTrue("Queue actions should share the header at 360dp", search.center.y in more.top..more.bottom)
        assertTrue("定位当前 sits on the second row", locate.top >= more.bottom)
        click("队列操作")
        screen.settle()
        compose.mainClock.advanceTimeBy(640)
        screen.settle()
        compose.onNodeWithText("调整顺序").performClick()
        frame("reorder-0", 640)
        compose.onNodeWithContentDescription("移除第 1 首：原点").assertDoesNotExist()
        val handle = compose.onAllNodesWithContentDescription("拖动调整顺序", useUnmergedTree = true)[1]
        fun preview() {
            handle.performTouchInput { down(center); moveTo(center + Offset(0f, 58f)) }
            compose.mainClock.advanceTimeBy(160)
        }
        preview()
        frame("reorder-1", 0)
        handle.performTouchInput { cancel() }
        frame("reorder-cancel", 480)
        assertTrue(moves.isEmpty())
        assertEquals(tracks, queue)
        preview()
        handle.performTouchInput { up() }
        frame("reorder-2", 480)
        assertEquals(listOf(1 to 2), moves)
        assertEquals(tracks.moved(1, 2), queue)
    }
}
