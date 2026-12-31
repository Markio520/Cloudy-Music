package com.markio520.cloudymusic.ui

import android.app.Application
import com.markio520.cloudymusic.ui.components.FloatingMiniPlayer
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.hasAnyDescendant
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsEnabled
import com.markio520.cloudymusic.ui.player.LyricCardSheet
import com.markio520.cloudymusic.model.LyricDisplayMode
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipeLeft
import androidx.compose.ui.test.swipeRight
import androidx.compose.ui.test.longClick
import androidx.compose.ui.test.click
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import com.markio520.cloudymusic.model.PlayMode
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.unit.dp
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
import com.markio520.cloudymusic.playback.SleepTimerMode
import com.markio520.cloudymusic.playback.SleepTimerState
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

    private fun player(
        fm: Boolean,
        buffering: Boolean = false,
        actions: MutableList<String> = mutableListOf(),
        sleepTimer: SleepTimerState = SleepTimerState(),
    ) = compose.setContent {
        CloudyMusicTheme(ThemePreference.DARK) {
            NowPlayingScreen(
                playback = playback.copy(isBuffering = buffering),
                sleepTimer = sleepTimer,
                onOpenMore = { actions += it.name },
                bufferedPosition = { 100_000L },
                position = { 61_000L },
                isFavorite = false,
                defaultStage = PlayerStageStyle.entries.first(),
                swipeToSkip = true,
                ambient = CoverPaletteExtractor.fallbackFor("shot"),
                onQueueChange = {}, onDismiss = {}, onTogglePlay = {},
                onNext = {}, onPrevious = {}, onSeek = {}, onCyclePlayMode = {},
                onToggleFavorite = { actions += "heart" }, onAddToPlaylist = { actions += "add" },
                onDownload = { actions += "download" }, onFmDislike = { actions += "dislike" },
                isPrivateFm = fm,
            )
        }
    }

    private fun described(text: String) = compose.onAllNodesWithContentDescription(text).fetchSemanticsNodes().size

    @Test
    fun sleepTimerBadgeOpensTimerControls() {
        val actions = mutableListOf<String>()
        player(
            fm = false, actions = actions,
            sleepTimer = SleepTimerState(active = true, mode = SleepTimerMode.AFTER_N_TRACKS, remainingTracks = 3),
        )
        screen.settle()
        compose.onNodeWithText("剩 3 首").assertIsDisplayed().performClick()
        assertEquals(listOf("SLEEP_TIMER"), actions)
    }

    @Test
    fun playerSplitsOnLandscapeAndUnfoldedTablets() {
        assertTrue(com.markio520.cloudymusic.ui.player.playerUsesTwoColumns(840, 1100))
        assertTrue(com.markio520.cloudymusic.ui.player.playerUsesTwoColumns(640, 360))
        assertTrue(!com.markio520.cloudymusic.ui.player.playerUsesTwoColumns(360, 840))
        assertTrue(!com.markio520.cloudymusic.ui.player.playerUsesTwoColumns(360, 420))
    }

    @Test
    fun playPageHasAPreviousButton() {
        player(fm = false)
        screen.settle()
        assertEquals(1, described("上一首"))
        screen.shot("play-now-playing")
    }

    @Test
    fun privateFmExposesFeedbackAndDownloadAlongsideTransport() {
        val actions = mutableListOf<String>()
        player(fm = true, actions = actions)
        screen.settle()
        assertEquals(1, described("上一首"))
        assertEquals(1, described("播放队列"))
        listOf("喜欢", "加到歌单", "下载", "不喜欢这首").forEach {
            compose.onNodeWithContentDescription(it).assertIsDisplayed().performClick()
        }
        assertEquals(listOf("heart", "add", "download", "dislike"), actions)
        screen.shot("play-now-playing-fm")
    }

    @Test
    fun bufferingKeepsProgressAndTransportOnTheSameRow() {
        player(fm = false, buffering = true)
        screen.settle()
        compose.onNodeWithContentDescription("正在缓冲").assertIsDisplayed()
        val elapsed = compose.onNodeWithText("1:01").fetchSemanticsNode().boundsInRoot
        val row = listOf("播放进度", "上一首", "播放", "下一首").map {
            compose.onNodeWithContentDescription(it).assertIsDisplayed().fetchSemanticsNode().boundsInRoot
        }
        assertTrue(elapsed.right <= row.first().left)
        row.forEach { assertEquals(elapsed.center.y, it.center.y, 2f) }
        row.zipWithNext().forEach { (left, right) -> assertTrue(left.right <= right.left) }
        val actions = listOf("播放模式：顺序播放", "加到歌单", "喜欢", "播放队列").map {
            compose.onNodeWithContentDescription(it).assertIsDisplayed().fetchSemanticsNode().boundsInRoot
        }
        actions.forEach {
            assertEquals(actions.first().center.y, it.center.y, 2f)
            assertTrue(it.bottom <= row.first().top + 1f)
        }
        actions.zipWithNext().forEach { (left, right) -> assertTrue(left.right <= right.left) }
        assertEquals(0, described("不喜欢这首"))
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
    fun secondaryMiniPlayerAndPrimaryDiscKeepTheirOwnActions() {
        val done = mutableListOf<String>()
        var secondary by mutableStateOf(true)
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                Box(Modifier.fillMaxSize()) {
                    if (secondary) {
                        FloatingMiniPlayer(
                            tracks[0], false, { 0.3f }, { done += "open" }, { done += "toggle" }, { done += "next" },
                            { done += "queue" }, Modifier.align(Alignment.BottomCenter),
                        )
                    } else {
                        CapsuleBottomBar(
                            MainTab.HOME, { done += it.name }, Modifier.align(Alignment.BottomCenter),
                            track = tracks[0], progress = { 0.3f },
                            onOpenPlayer = { done += "open" }, onTogglePlay = { done += "toggle" },
                            onPrevious = { done += "previous" }, onNext = { done += "next" },
                        )
                    }
                }
            }
        }
        screen.settle()
        screen.shot("play-secondary-mini")
        compose.onNodeWithContentDescription("播放").performClick()
        compose.onNodeWithContentDescription("下一首").performClick()
        compose.onNodeWithContentDescription("队列").assertIsDisplayed().performClick()
        compose.onNodeWithText("晴天").performClick()
        compose.runOnIdle { secondary = false }
        screen.settle()
        screen.shot("play-bottom-bar")
        compose.onNodeWithText("音乐库").performClick()
        assertEquals(listOf("toggle", "next", "queue", "open", "LIBRARY"), done)
        compose.onNodeWithContentDescription("队列").assertDoesNotExist()
        val disc = compose.onNodeWithContentDescription("打开播放页")
        disc.performTouchInput { click() }
        disc.performTouchInput { longClick() }
        disc.performTouchInput { swipeLeft() }
        disc.performTouchInput { swipeRight() }
        assertEquals(listOf("open", "toggle", "next", "previous"), done.drop(5))
    }

    @Test
    fun emptyQueueOffersImportOrLocalShuffle() {
        val done = mutableListOf<String>()
        var hasTracks by mutableStateOf(false)
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                CapsuleBottomBar(
                    MainTab.LIBRARY, {}, hasLocalTracks = hasTracks,
                    onAddMusic = { done += "add" }, onShuffle = { done += "shuffle" },
                )
            }
        }
        compose.onNodeWithContentDescription("添加音乐").performClick()
        compose.runOnIdle { hasTracks = true }
        compose.onNodeWithContentDescription("随机播放").performClick()
        assertEquals(listOf("add", "shuffle"), done)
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
        compose.onNodeWithContentDescription("播放模式：顺序播放", substring = true).performClick()
        screen.settle()
        compose.onNodeWithContentDescription("播放模式：列表循环", substring = true).performClick()
        compose.onNodeWithContentDescription("播放模式：单曲循环", substring = true).assertExists()
        screen.shot("play-queue-mode", ShadowDialog.getLatestDialog().window!!.decorView)
        compose.onNodeWithContentDescription("播放模式：单曲循环", substring = true).performClick()
        compose.onNodeWithText("随机").assertExists()
        compose.onNodeWithText("接下来").assertDoesNotExist()
    }

    @Test
    fun shufflePreviewWrapsAndKeepsDuplicatePositions() {
        var state by mutableStateOf(playback.copy(
            queue = tracks + tracks[0], currentIndex = 0, playMode = PlayMode.SHUFFLE,
            shuffleOrder = listOf(2, 1, 0, 3),
        ))
        val selected = mutableListOf<Int>()
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                EnhancedQueueSheet(state, {}, { selected += it }, {}, { _, _ -> }, {}, {}, {}, {}, {}, {})
            }
        }
        screen.settle()
        // 稿（方案 C）：随机时列表本身按随机顺序排，不再有「接下来」横条。
        compose.onNodeWithText("按随机顺序排列").assertIsDisplayed()
        val long = tracks[1].title
        fun top(node: androidx.compose.ui.test.SemanticsNodeInteraction) = node.fetchSemanticsNode().boundsInRoot.top
        val sunny = compose.onAllNodesWithText("晴天").assertCountEquals(2)
        // shuffleOrder 2,1,0,3：夜曲、长名、晴天、重复的晴天。
        val ys = listOf(top(compose.onNodeWithText("夜曲")), top(compose.onNodeWithText(long)), top(sunny[0]), top(sunny[1]))
        assertEquals(ys.sorted(), ys)
        sunny[1].performClick()
        compose.onNodeWithText("夜曲").performClick()
        assertEquals(listOf(3, 2), selected)
        compose.runOnIdle { state = state.copy(shuffleOrder = listOf(0, 1)) }
        screen.settle()
        // 过期的随机顺序不可用：退回原顺序，不显示切换行。
        compose.onNodeWithText("按随机顺序排列").assertDoesNotExist()
        assertTrue(top(compose.onAllNodesWithText("晴天")[0]) < top(compose.onNodeWithText("夜曲")))
    }

    @Test
    fun locateLeavesSearchAndTargetsTheCurrentOccurrence() {
        val queue = listOf(tracks.first()) + List(30) { tracks.last() } + tracks.first()
        var state by mutableStateOf(playback.copy(queue = queue))
        val removed = mutableListOf<Int>()
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                EnhancedQueueSheet(state, {}, {}, { removed += it }, { _, _ -> }, {}, {}, {}, {}, {}, {})
            }
        }
        screen.settle()
        compose.onNodeWithContentDescription("搜索队列").performClick()
        compose.onNodeWithContentDescription("按歌名或歌手搜索队列").performTextInput("夜曲")
        compose.runOnIdle { state = state.copy(currentIndex = queue.lastIndex) }
        compose.onNodeWithText("晴天").assertDoesNotExist()
        compose.onNodeWithContentDescription("定位当前播放").performClick()
        screen.settle()
        compose.onNodeWithContentDescription("关闭搜索").assertDoesNotExist()
        // 行尾 × 已按稿去掉：定位到的当前行要可见，移除走左滑（这里用同一个无障碍动作）。
        val current = SemanticsMatcher.expectValue(SemanticsProperties.StateDescription, "当前曲目")
        compose.onNode(current).assertIsDisplayed()
        val actions = compose.onNode(SemanticsMatcher.keyIsDefined(SemanticsActions.CustomActions) and hasAnyDescendant(current), useUnmergedTree = true)
            .fetchSemanticsNode().config[SemanticsActions.CustomActions]
        compose.runOnIdle { actions.single { it.label == "从队列移除" }.action() }
        screen.settle()
        assertEquals(listOf(queue.lastIndex), removed)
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
                    onQueueChange = {}, onDismiss = {}, onTogglePlay = {},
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
                    onQueueChange = {}, onDismiss = {}, onTogglePlay = {},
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
