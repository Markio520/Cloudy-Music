package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.*
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.model.*
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.playback.SleepTimerState
import com.markio520.cloudymusic.ui.components.AddToPlaylistFlow
import com.markio520.cloudymusic.ui.player.*
import com.markio520.cloudymusic.ui.screens.LibraryScreen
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

private const val PHONE = "zh-rCN-w393dp-h852dp-port-xhdpi"
private const val NARROW = "zh-rCN-w320dp-h720dp-port-xhdpi"

/** 音乐库分段与文件夹头部、添加到歌单弹层、私人 FM 播放页。 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = PHONE)
class LibraryAndAddSheetTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose

    private val longTitle = "周末下午在家慢慢听的钢琴曲和一些名字很长很长的现场录音版本 2026"
    private fun song(id: String, title: String) =
        TrackItem(id, title, "未知艺术家", "Demo", 215_000L, uri = "file:///Music/$id.flac", format = "FLAC")

    private val songs = listOf(song("1", "Starlight_Piano"), song("2", longTitle), song("3", "Night_Rain"))
    private val playlists = listOf(
        PlaylistItem("a", "深夜无损精选", trackCount = 3),
        PlaylistItem("b", "通勤路上", trackCount = 42),
        PlaylistItem("c", "周末下午在家慢慢听的钢琴曲和一些很长很长名字的合集 2026 年度版", trackCount = 128),
        PlaylistItem("d", "跑步", trackCount = 18),
    )

    private fun show(theme: ThemePreference = ThemePreference.LIGHT, content: @Composable () -> Unit) = compose.setContent {
        CloudyMusicTheme(theme) {
            Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background).statusBarsPadding()) { content() }
        }
    }

    private fun sheetShot(name: String) {
        screen.settle()
        screen.shot(name, ShadowDialog.getLatestDialog().window!!.decorView)
    }

    private fun library() = show { Library(MainUiState(libraryReady = true, localTracks = songs, playlists = playlists)) }

    @Composable
    private fun Library(ui: MainUiState) = LibraryScreen(
        ui, null, false, 0.dp, {}, {}, {}, { _, _ -> }, onOpenAlbum = {}, onOpenArtistCollection = { _, _ -> },
        onOpenSourceCollection = { _, _ -> }, onToggleFavorite = {}, onPlayNext = {}, onBatchPlayNext = {}, onRequestAddToPlaylist = {},
    )

    private fun left(text: String) = compose.onNodeWithText(text).fetchSemanticsNode().boundsInRoot.left

    private fun libraryOpensOnPlaylists(shot: String) {
        library()
        screen.settle()
        val order = listOf("歌单", "歌曲", "专辑", "歌手", "文件夹").map(::left)
        assertEquals(order.sorted(), order)
        compose.onNodeWithText("通勤路上").assertIsDisplayed()
        compose.onNodeWithContentDescription("新建或导入歌单").assertIsDisplayed()
        screen.shot(shot)
    }

    @Test fun libraryOpensOnPlaylistsFirst() = libraryOpensOnPlaylists("a3-library")

    @Test @Config(qualifiers = NARROW, fontScale = 1.4f)
    fun libraryOpensOnPlaylistsFirstWithLargeText() = libraryOpensOnPlaylists("a3-library-big")

    @Test
    fun anEmptyLibraryOpensOnSongsAndStaysThereAfterAdding() {
        var state by mutableStateOf(MainUiState(playlists = playlists))
        show { Library(state) }
        screen.settle()
        // Not read yet: neither page, so 歌单 does not flash before 歌曲.
        compose.onAllNodes(isSelected()).assertCountEquals(0)
        compose.onNodeWithText("通勤路上").assertDoesNotExist()
        state = state.copy(libraryReady = true)
        screen.settle()
        compose.onNodeWithText("歌曲").assertIsSelected()
        compose.onNodeWithText("添加音乐", substring = true).assertIsDisplayed()
        state = state.copy(localTracks = songs)
        screen.settle()
        compose.onNodeWithText("歌曲").assertIsSelected()
    }

    @Test
    fun aLibraryWithSongsStaysOnPlaylistsWhenItIsEmptied() {
        var state by mutableStateOf(MainUiState(playlists = playlists))
        show { Library(state) }
        state = state.copy(libraryReady = true, localTracks = songs)
        screen.settle()
        compose.onNodeWithText("歌单").assertIsSelected()
        state = state.copy(localTracks = emptyList())
        screen.settle()
        compose.onNodeWithText("歌单").assertIsSelected()
    }

    private fun openFolder(shot: String) {
        library()
        compose.onNodeWithText("文件夹").performClick()
        compose.waitUntil(5_000) { compose.onAllNodesWithText("Music").fetchSemanticsNodes().isNotEmpty() }
        compose.onNodeWithText("Music").performClick()
        compose.waitUntil(5_000) { compose.onAllNodesWithText("Starlight_Piano").fetchSemanticsNodes().isNotEmpty() }
        screen.settle()
        val back = compose.onNodeWithContentDescription("返回上级").assertWidthIsAtLeast(48.dp).assertHeightIsAtLeast(48.dp)
        val head = compose.onNodeWithText("3 首 · 全部文件夹").assertIsDisplayed().fetchSemanticsNode().boundsInRoot
        val playAll = compose.onNodeWithText("播放全部").fetchSemanticsNode().boundsInRoot
        assertTrue(head.bottom <= playAll.top)
        screen.shot(shot)
        back.performClick()
        screen.settle()
        assertEquals(0, compose.onAllNodesWithContentDescription("返回上级").fetchSemanticsNodes().size)
    }

    @Test fun folderHeaderSitsAbovePlayAllAndGoesUp() = openFolder("a2-folder")

    @Test @Config(qualifiers = NARROW, fontScale = 1.4f)
    fun folderHeaderWithLargeText() = openFolder("a2-folder-big")

    private val picked = mutableListOf<String>()

    private fun addSheet(
        included: Set<String>?, title: String = "添加到歌单", subtitle: String = "$longTitle · 未知艺术家",
        theme: ThemePreference = ThemePreference.LIGHT, list: List<PlaylistItem> = playlists,
    ) = show(theme) {
        AddToPlaylistFlow(
            title, subtitle, "", "seed", list, included, "新建歌单并加入",
            onCreate = { picked += "new:$it" }, onPick = { picked += it.id }, onDismiss = { picked += "dismiss" },
        )
    }

    @Test
    fun aPlaylistThatHasTheSongCannotBePickedAgain() {
        addSheet(setOf("b"))
        screen.settle()
        sheetShot("a5-add")
        compose.onNodeWithText("已添加", useUnmergedTree = true).assertExists()
        compose.onNodeWithText("通勤路上").assertIsNotEnabled()
        compose.onNodeWithText("跑步").performClick()
        assertEquals(listOf("d"), picked)
    }

    @Test
    fun nothingCanBePickedWhileMembershipIsUnknown() {
        addSheet(null)
        screen.settle()
        compose.onNodeWithText("跑步").assertIsNotEnabled()
        compose.onNodeWithText("新建歌单").assertIsEnabled()
    }

    @Test
    fun newPlaylistAsksForANameAndCanGoBack() {
        addSheet(emptySet())
        screen.settle()
        compose.onNodeWithText("新建歌单").performClick()
        screen.settle()
        compose.onNodeWithText("新建并加入").assertIsNotEnabled()
        compose.onNodeWithText("返回").performClick()
        screen.settle()
        compose.onNodeWithText("新建歌单").performClick()
        screen.settle()
        compose.onNode(hasSetTextAction()).performTextInput("路上听")
        screen.settle()
        sheetShot("a5-add-name")
        compose.onNodeWithText("新建并加入").performClick()
        assertEquals(listOf("new:路上听"), picked)
    }

    @Test
    fun batchSheetShowsTheSameList() {
        addSheet(emptySet(), "批量添加到歌单", "12 首歌曲")
        screen.settle()
        sheetShot("a5-batch")
        compose.onNodeWithText("12 首歌曲").assertIsDisplayed()
        compose.onNodeWithText("通勤路上").performClick()
        assertEquals(listOf("b"), picked)
    }

    @Test @Config(qualifiers = NARROW, fontScale = 1.4f)
    fun addSheetWithLargeText() { addSheet(setOf("b")); sheetShot("a5-add-big") }

    @Test
    fun addSheetInTheDark() { addSheet(setOf("b"), theme = ThemePreference.DARK); sheetShot("a5-add-dark") }

    @Test @Config(qualifiers = NARROW, fontScale = 1.4f)
    fun batchSheetWithLargeText() { addSheet(emptySet(), "批量添加到歌单", "12 首歌曲"); sheetShot("a5-batch-big") }

    private val playback = PlaybackUiState(
        currentTrack = songs[1], queue = songs, currentIndex = 1, durationMs = 215_000L,
        lyrics = listOf(LyricLine(0L, 60_000L, "第一句歌词", timed = true), LyricLine(60_000L, 120_000L, "第二句歌词", timed = true)),
    )

    private fun fmPlayer(shot: String) {
        val done = mutableListOf<String>()
        compose.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                NowPlayingScreen(
                    playback = playback, position = { 61_000L }, isFavorite = false,
                    defaultStage = PlayerStageStyle.entries.first(), swipeToSkip = true,
                    ambient = CoverPaletteExtractor.fallbackFor("shot"),
                    onQueueChange = { done += "queue:$it" }, onDismiss = {}, onCycleStageStyle = {}, onTogglePlay = {},
                    onNext = {}, onPrevious = { done += "previous:$it" }, onSeek = {}, onCyclePlayMode = {},
                    onToggleFavorite = {}, onAddToPlaylist = {}, isPrivateFm = true,
                )
            }
        }
        screen.settle()
        screen.shot(shot)
        compose.onNodeWithContentDescription("上一首").assertIsDisplayed().performClick()
        compose.onNodeWithContentDescription("播放队列").assertIsDisplayed().performClick()
        screen.settle()
        assertEquals(listOf("previous:false", "queue:true"), done)
    }

    @Test fun fmPlayerHasPreviousAndQueue() = fmPlayer("a4-fm")

    @Test @Config(qualifiers = NARROW, fontScale = 1.4f)
    fun fmPlayerWithLargeText() = fmPlayer("a4-fm-big")

    private val feedback = mutableListOf<String>()

    private fun more(fm: Boolean) = show(ThemePreference.DARK) {
        PlayerMoreBottomSheet(
            track = songs[1], playback = playback, sleepTimer = SleepTimerState(), lyricsPrefs = LyricsUserPrefs(),
            isDownloaded = false, onDismiss = {}, onSelectPlayMode = {}, onStartSleepMinutes = { _, _ -> },
            onStartSleepAfterCurrent = {}, onStartSleepAfterTracks = { _, _ -> }, onToggleSleepFade = {},
            onExtendSleepTimer = {}, onCancelSleepTimer = {}, onSetSpeed = { _, _ -> }, onResetSpeed = {},
            onBindLocalLyrics = {}, onUnbindLocalLyrics = {}, onSetLyricFontScale = {}, onSetLyricDisplayMode = {},
            onRefetchLyrics = {}, onCopyLyricsFeedback = {}, onOpenAudioEffects = {}, onDownloadTrack = {},
            onAddToPlaylist = {},
            onFmDislike = if (fm) ({ feedback += "dislike" }) else null,
            onFmReduceArtist = { feedback += "artist" },
        )
    }

    private fun fmMenu(shot: String) {
        more(fm = true)
        screen.settle()
        sheetShot(shot)
        compose.onNodeWithText("不喜欢这首").performScrollTo().assertIsDisplayed().performClick()
        compose.onNodeWithText("少推这位歌手").performScrollTo().assertIsDisplayed().performClick()
        assertEquals(listOf("dislike", "artist"), feedback)
    }

    @Test fun fmMenuHasTheTwoDislikes() = fmMenu("a6-more")

    @Test @Config(qualifiers = NARROW, fontScale = 1.4f)
    fun fmMenuWithLargeText() = fmMenu("a6-more-big")

    @Test
    fun theMenuOfOtherSongsHasNoDislike() {
        more(fm = false)
        screen.settle()
        assertEquals(0, compose.onAllNodesWithText("不喜欢这首").fetchSemanticsNodes().size)
    }
}
