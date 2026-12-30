package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.*
import androidx.compose.ui.text.TextLayoutResult
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.player.PlayerMoreBottomSheet
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import com.markio520.cloudymusic.data.audio.DuplicateCategory
import com.markio520.cloudymusic.data.audio.SmartDuplicateGroup
import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.SleepTimerState
import com.markio520.cloudymusic.ui.screens.CustomSmartPlaylistEditorDialog
import com.markio520.cloudymusic.ui.screens.PlaylistDetailScreen
import com.markio520.cloudymusic.ui.screens.SleepTimerSheet
import com.markio520.cloudymusic.ui.screens.SmartDuplicateManagerScreen
import com.markio520.cloudymusic.ui.screens.SmartPlaylistDetailScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w393dp-h852dp-port-xhdpi")
class ApprovedSheetsAndStatesTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose

    private val song = TrackItem("1", "晴天", "周杰伦", uri = "file:///Music/1.flac", format = "FLAC")

    private fun show(content: @Composable () -> Unit) {
        ui.setContent { CloudyMusicTheme(ThemePreference.LIGHT, content = content) }
        screen.settle()
    }

    @Test fun theTimerSheetTakesTypedMinutesAndATrackCount() {
        val started = mutableListOf<String>()
        show {
            SleepTimerSheet(SleepTimerState(), {}, { m, _ -> started += "minutes $m" }, {}, { n, _ -> started += "tracks $n" }, {}, {}, {})
        }
        ui.onNodeWithText("返回").assertDoesNotExist()
        ui.onNodeWithContentDescription("自定义分钟").performTextInput("25")
        ui.onAllNodesWithText("开始").onLast().performClick()
        ui.onAllNodesWithText("开始").onFirst().performClick()
        assertEquals(listOf("minutes 25", "tracks 3"), started)
    }

    @Test fun anEmptyPlaylistOffersToAddSongsInItsEmptyState() {
        show {
            PlaylistDetailScreen(
                PlaylistItem("p", "通勤路上", trackCount = 0), null, emptyList(), emptySet(), false, null, false, androidx.compose.ui.unit.Dp(0f), {}, listOf(song),
                { _, _ -> }, { _, _ -> }, { _, _ -> }, {}, {}, {}, {}, { _, _ -> }, { _, _ -> }, { _, _ -> }, {}, {}, { _, _ -> },
            )
        }
        ui.onNodeWithText("列表暂无歌曲").assertIsDisplayed()
        ui.onAllNodesWithText("添加歌曲").assertCountEquals(1)
        ui.onNodeWithText("添加歌曲").performClick()
        screen.settle()
        ui.onNodeWithText("晴天").assertExists()
    }

    @Test fun aSmartCollectionPlaysShufflesAndSavesFromItsActionBar() {
        val done = mutableListOf<String>()
        show {
            SmartPlaylistDetailScreen(
                "最近添加", "最近 30 天", tracks = listOf(song), currentTrackId = null, isActuallyPlaying = false, favoriteIds = emptySet(),
                onBack = { done += "back" }, onPlayAll = { done += "all" }, onShufflePlay = { done += "shuffle" },
                onSaveAsRegularPlaylist = { _, _ -> done += "save" }, onPlayTrack = { _, _ -> }, onToggleFavorite = {}, onMore = {},
            )
        }
        ui.onNodeWithText("智能集合 · 1 首", substring = true).assertIsDisplayed()
        ui.onNodeWithText("播放全部").performClick()
        ui.onNodeWithContentDescription("随机播放").performClick()
        ui.onNodeWithContentDescription("存为歌单").performClick()
        ui.onNodeWithContentDescription("返回").performClick()
        assertEquals(listOf("all", "shuffle", "save", "back"), done)
    }

    @Test fun theSmartEditorCannotSaveAnEmptyResultAsAPlaylist() {
        show { CustomSmartPlaylistEditorDialog(null, DiscoveryContext(emptyList()), {}, {}, { _, _ -> }) }
        ui.onNodeWithText("存为普通歌单").assertIsNotEnabled()
        ui.onNodeWithText("取消").assertDoesNotExist()
        ui.onNodeWithContentDescription("关闭").assertDoesNotExist()
    }

    /** On screen, on one line, without an ellipsis. */
    private fun whole(label: String) {
        val results = mutableListOf<TextLayoutResult>()
        ui.onNodeWithText(label, useUnmergedTree = true).assertIsDisplayed().performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(results) }
        val layout = results.single()
        assertEquals(label, 1, layout.lineCount)
        assertFalse(label, layout.isLineEllipsized(0))
    }

    private fun top(label: String) = ui.onNodeWithText(label, useUnmergedTree = true).fetchSemanticsNode().boundsInRoot.top

    private fun moreMenu() = show {
        PlayerMoreBottomSheet(
            track = song.copy(album = "叶惠美"), playback = PlaybackUiState(currentTrack = song), sleepTimer = SleepTimerState(),
            lyricsPrefs = LyricsUserPrefs(), isDownloaded = false, onDismiss = {}, onSelectPlayMode = {}, onStartSleepMinutes = { _, _ -> },
            onStartSleepAfterCurrent = {}, onStartSleepAfterTracks = { _, _ -> }, onToggleSleepFade = {}, onExtendSleepTimer = {},
            onCancelSleepTimer = {}, onSetSpeed = { _, _ -> }, onResetSpeed = {}, onBindLocalLyrics = {}, onUnbindLocalLyrics = {},
            onSetLyricFontScale = {}, onSetLyricDisplayMode = {}, onRefetchLyrics = {}, onCopyLyricsFeedback = {},
            onOpenAudioEffects = {}, onDownloadTrack = {},
        )
    }

    @Test @Config(qualifiers = "zh-rCN-w320dp-h700dp-port-xhdpi", fontScale = 2f)
    fun theMoreMenuKeepsItsLabelsWholeOnANarrowScreenWithLargeText() {
        moreMenu()
        listOf("歌手", "专辑", "下载", "音效", "定时关闭", "分享…").forEach(::whole)
        ui.onNodeWithContentDescription("歌曲信息").assertIsDisplayed()
        ui.onNodeWithText("加到歌单").assertDoesNotExist()
        assertTrue(top("分享…") > top("歌手"))
        assertTrue(top("定时关闭") > top("下载"))
    }

    @Test fun theMoreMenuKeepsOneRowOfChipsAndTilesAtNormalSize() {
        moreMenu()
        assertEquals(top("歌手"), top("分享…"))
        assertEquals(top("下载"), top("定时关闭"))
    }

    @Test @Config(qualifiers = "zh-rCN-w320dp-h700dp-port-xhdpi", fontScale = 2f)
    fun theSmartEditorWrapsRatherThanCutsOnANarrowScreenWithLargeText() {
        show { CustomSmartPlaylistEditorDialog(null, DiscoveryContext(listOf(song)), {}, {}, { _, _ -> }) }
        listOf("满足全部", "满足任一", "添加条件").forEach(::whole)
    }

    @Test fun duplicateFiltersAppearOnlyWithResults() {
        var groups by androidx.compose.runtime.mutableStateOf(emptyList<SmartDuplicateGroup>())
        show { SmartDuplicateManagerScreen(groups, {}, { _, _, _ -> }, {}, {}) }
        ui.onNodeWithText("分类").assertDoesNotExist()
        groups = listOf(SmartDuplicateGroup("g", DuplicateCategory.entries.first(), "相同", listOf(song, song.copy(identityKey = "2"))))
        screen.settle()
        ui.onNodeWithText("全部（1）").assertIsDisplayed()
    }
}
