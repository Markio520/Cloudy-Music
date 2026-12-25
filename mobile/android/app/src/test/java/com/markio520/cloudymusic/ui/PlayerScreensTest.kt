package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.playback.QueueUndo
import com.markio520.cloudymusic.ui.components.CapsuleBottomBar
import com.markio520.cloudymusic.ui.theme.CoverPaletteExtractor
import com.markio520.cloudymusic.ui.player.EnhancedQueueSheet
import com.markio520.cloudymusic.ui.player.NowPlayingScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h800dp-xhdpi")
class PlayerScreensTest {
    private val screen = ComposeScreen()
    private val compose = screen.compose

    @get:Rule
    val rules = screen.rules

    private val tracks = listOf("晴天", "一首名字特别长的歌曲用来看它怎样截断显示", "夜曲").mapIndexed { index, title ->
        TrackItem(identityKey = "k$index", title = title, artist = "歌手$index", album = "专辑", uri = "file:///$index.mp3", durationMs = 215_000L)
    }
    private val playback = PlaybackUiState(
        currentTrack = tracks[0],
        queue = tracks,
        currentIndex = 0,
        durationMs = 215_000L,
        lyrics = listOf(LyricLine(0L, 60_000L, "第一句歌词", timed = true), LyricLine(60_000L, 120_000L, "第二句歌词", timed = true)),
        queueUndo = QueueUndo("已移除 1 首", 1L),
        queueTotalDurationMs = 645_000L,
    )

    private fun player(fm: Boolean) = compose.setContent {
        CloudyMusicTheme(ThemePreference.DARK) {
            NowPlayingScreen(
                playback = playback,
                position = { 61_000L },
                isFavorite = false,
                defaultStage = PlayerStageStyle.entries.first(),
                swipeToSkip = true,
                ambient = CoverPaletteExtractor.fallbackFor("shot"),
                onQueueChange = {}, onDismiss = {}, onCycleStageStyle = {}, onTogglePlay = {},
                onNext = {}, onPrevious = {}, onSeek = {}, onCyclePlayMode = {},
                onToggleFavorite = {}, onAddToPlaylist = {},
                isPrivateFm = fm,
            )
        }
    }

    private fun described(text: String) = compose.onAllNodesWithContentDescription(text).fetchSemanticsNodes().size

    @Test
    fun playPageHasAPreviousButton() {
        player(fm = false)
        screen.settle()
        assertEquals(1, described("上一首"))
        screen.shot("play-now-playing")
    }

    @Test
    fun privateFmHasNoPreviousButton() {
        player(fm = true)
        screen.settle()
        assertEquals(0, described("上一首"))
        screen.shot("play-now-playing-fm")
    }

    @Test
    fun queueShowsItsLengthAndTheUndoBar() {
        // The bar is offered for a change made while the sheet is open.
        var state by mutableStateOf(playback.copy(queueUndo = null))
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                EnhancedQueueSheet(state, {}, {}, {}, { _, _ -> }, {}, {}, {}, {}, {}, {})
            }
        }
        screen.settle()
        state = playback
        screen.settle()
        assertTrue(compose.onAllNodesWithText("撤销").fetchSemanticsNodes().isNotEmpty())
        screen.shot("play-queue", ShadowDialog.getLatestDialog().window!!.decorView)
    }

    @Test
    fun bottomBarWithASongPaused() {
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                Box(Modifier.fillMaxSize()) {
                    CapsuleBottomBar(
                        selectedTab = MainTab.entries.first(),
                        currentTrack = tracks[0],
                        isPlaying = false,
                        isActive = false,
                        progress = { 0.3f },
                        onSelectTab = {}, onAddMusic = {}, onTogglePlay = {}, onOpenPlayer = {},
                        modifier = Modifier.align(Alignment.BottomCenter),
                    )
                }
            }
        }
        screen.settle()
        screen.shot("play-bottom-bar")
    }
}
