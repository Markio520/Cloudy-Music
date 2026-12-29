package com.markio520.cloudymusic.ui

import android.app.Application
import com.markio520.cloudymusic.ui.components.FloatingMiniPlayer
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsEnabled
import com.markio520.cloudymusic.ui.player.LyricCardSheet
import com.markio520.cloudymusic.model.LyricDisplayMode
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipeLeft
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.unit.dp
import androidx.compose.foundation.layout.Column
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
    fun privateFmHasPreviousAndQueueButtons() {
        player(fm = true)
        screen.settle()
        assertEquals(1, described("上一首"))
        assertEquals(1, described("播放队列"))
        assertEquals(0, described("下载"))
        assertEquals(0, described("不喜欢（长按少推这位歌手）"))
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
    fun theMiniPlayerAboveTheBarPlaysSkipsAndOpensTheQueue() {
        val done = mutableListOf<String>()
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                Box(Modifier.fillMaxSize()) {
                    Column(Modifier.align(Alignment.BottomCenter)) {
                        FloatingMiniPlayer(
                            tracks[0], false, { 0.3f }, { done += "open" }, { done += "toggle" }, { done += "next" },
                            { done += "queue" }, bottomGap = 6.dp,
                        )
                        CapsuleBottomBar(MainTab.HOME, { done += it.name })
                    }
                }
            }
        }
        screen.settle()
        screen.shot("play-bottom-bar")
        compose.onNodeWithContentDescription("播放").performClick()
        compose.onNodeWithContentDescription("下一首").performClick()
        compose.onNodeWithContentDescription("队列").performClick()
        compose.onNodeWithText("晴天").performClick()
        compose.onNodeWithText("音乐库").performClick()
        assertEquals(listOf("toggle", "next", "queue", "open", "LIBRARY"), done)
    }

    @Test
    fun theQueueHeaderShowsAndChangesThePlayMode() {
        var state by mutableStateOf(playback.copy(queueUndo = null))
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                EnhancedQueueSheet(state, {}, {}, {}, { _, _ -> }, {}, {}, {}, {}, {}, {}, { state = state.copy(playMode = state.playMode.next()) })
            }
        }
        screen.settle()
        compose.onNodeWithContentDescription("播放模式：顺序播放").performClick()
        screen.settle()
        compose.onNodeWithContentDescription("播放模式：列表循环").performClick()
        compose.onNodeWithContentDescription("播放模式：单曲循环").assertExists()
        screen.shot("play-queue-mode", ShadowDialog.getLatestDialog().window!!.decorView)
        compose.onNodeWithContentDescription("播放模式：单曲循环").performClick()
        compose.onNodeWithText("随机").assertExists()
    }

    @Test
    fun theTitleAndTheArtistOpenTheSongMenu() {
        val opened = mutableListOf<String>()
        compose.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                NowPlayingScreen(
                    playback = playback, position = { 61_000L }, isFavorite = false,
                    defaultStage = PlayerStageStyle.entries.first(), swipeToSkip = true,
                    ambient = CoverPaletteExtractor.fallbackFor("shot"),
                    onQueueChange = {}, onDismiss = {}, onCycleStageStyle = {}, onTogglePlay = {},
                    onNext = {}, onPrevious = {}, onSeek = {}, onCyclePlayMode = {},
                    onToggleFavorite = {}, onAddToPlaylist = {},
                    onOpenAlbum = { opened += "专辑 ${it.album}" },
                    onOpenArtist = { opened += "歌手 ${it.artist}" },
                    onShowDetails = { opened += "信息 ${it.title}" },
                )
            }
        }
        screen.settle()
        compose.onNodeWithText("歌曲信息").assertDoesNotExist()
        compose.onNodeWithText("晴天").performClick()
        screen.settle()
        screen.shot("play-song-menu", ShadowDialog.getLatestDialog().window!!.decorView)
        compose.onNodeWithText("歌手：歌手0").performClick()
        screen.settle()
        compose.onNodeWithText("歌手0").performClick()
        compose.onNodeWithText("专辑：专辑").performClick()
        screen.settle()
        compose.onNodeWithText("晴天").performClick()
        compose.onNodeWithText("歌曲信息").performClick()
        assertEquals(listOf("歌手 歌手0", "专辑 专辑", "信息 晴天"), opened)
    }

    @Test
    fun automaticLyricMovementDoesNotLockOutTheNextJump() {
        val lines = List(42) { LyricLine(it * 1_000L, (it + 1) * 1_000L, "第 $it 句", timed = true) }
        val paused = playback.copy(lyrics = lines)
        var position by mutableStateOf(0L)
        compose.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                NowPlayingScreen(
                    playback = paused, position = { position }, isFavorite = false,
                    defaultStage = PlayerStageStyle.LYRICS, swipeToSkip = true,
                    ambient = CoverPaletteExtractor.fallbackFor("sim"),
                    onQueueChange = {}, onDismiss = {}, onCycleStageStyle = {}, onTogglePlay = {},
                    onNext = {}, onPrevious = {}, onSeek = {}, onCyclePlayMode = {},
                    onToggleFavorite = {}, onAddToPlaylist = {},
                    lyricsPrefs = com.markio520.cloudymusic.model.LyricsUserPrefs(wholeLine = true),
                )
            }
        }
        screen.settle()
        for (index in listOf(15, 37, 2)) {
            position = index * 1_000L
            screen.settle()
            compose.onNodeWithText("第 $index 句").assertIsDisplayed()
        }
    }

    @Test
    fun swipingOneQueueRowRemovesItOnceAndOffersUndo() {
        var state by mutableStateOf(playback.copy(queueUndo = null))
        val removed = mutableListOf<Int>()
        var undoCount = 0
        compose.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                EnhancedQueueSheet(
                    state, {}, {}, { index ->
                        removed += index
                        state = state.copy(queue = tracks.filterIndexed { i, _ -> i != index }, queueUndo = QueueUndo("已移除 1 首", 5L))
                    }, { _, _ -> }, {}, {}, {}, {}, {
                        undoCount++
                        state = playback.copy(queueUndo = null)
                    }, {},
                )
            }
        }
        screen.settle()
        compose.onNodeWithText(tracks[1].title).performTouchInput { swipeLeft() }
        screen.settle()
        assertEquals(listOf(1), removed)
        compose.onNodeWithText(tracks[1].title).assertDoesNotExist()
        compose.onNodeWithText("撤销").performClick()
        screen.settle()
        assertEquals(1, undoCount)
        compose.onNodeWithText(tracks[1].title).assertIsDisplayed()
    }

    @Test
    fun shortenedLyricsCannotShareThePreviousCard() {
        var lines by mutableStateOf(playback.lyrics)
        var failed = false
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                LyricCardSheet(
                    tracks.first(), lines, 1, LyricDisplayMode.ORIGINAL,
                    CoverPaletteExtractor.fallbackFor("sim"), onFailed = { failed = true }, onDismiss = {},
                )
            }
        }
        fun awaitPreview() = compose.waitUntil(5_000L) { described("卡片预览") == 1 }
        awaitPreview()
        compose.onNodeWithText("分享").assertIsEnabled()
        lines = listOf(LyricLine(0, 60_000, "替换后的第一句", timed = true))
        screen.settle()
        compose.onNodeWithContentDescription("卡片预览").assertDoesNotExist()
        compose.onNodeWithText("分享").assertIsNotEnabled()
        compose.onNodeWithText("替换后的第一句").performClick()
        awaitPreview()
        compose.onNodeWithText("分享").assertIsEnabled()
        assertEquals(false, failed)
    }
}
