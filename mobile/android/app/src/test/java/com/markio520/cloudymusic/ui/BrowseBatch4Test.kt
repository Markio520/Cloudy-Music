package com.markio520.cloudymusic.ui

import androidx.compose.ui.test.isSelectable
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.semantics.SemanticsProperties
import android.app.Application
import androidx.activity.ComponentDialog
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.isToggleable
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipeLeft
import androidx.compose.ui.test.swipeRight
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.data.local.CategorySortFilterPrefs
import com.markio520.cloudymusic.data.stats.TrackPlayStats
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.SearchScope
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.screens.LibraryScreen
import com.markio520.cloudymusic.ui.screens.PlaylistDetailScreen
import com.markio520.cloudymusic.ui.screens.PlaylistImportSheet
import com.markio520.cloudymusic.ui.screens.SearchScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w400dp-h860dp-xhdpi")
class BrowseBatch4Test {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose

    private fun song(id: String, title: String, artist: String) =
        TrackItem(id, title, artist, "专辑", 200_000L, uri = "file:///$id", format = "FLAC", addedAt = id.toLong())

    private val songs = listOf(song("1", "晴天", "周杰伦"), song("2", "稻香", "周杰伦"), song("3", "晴天 (Live)", "周杰伦"))

    private fun show(content: @Composable () -> Unit) = compose.setContent {
        CloudyMusicTheme(ThemePreference.LIGHT) {
            Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background).statusBarsPadding()) { content() }
        }
    }

    private fun sheetShot(name: String) {
        screen.settle()
        screen.shot(name, (ShadowDialog.getLatestDialog() as ComponentDialog).window!!.decorView)
    }

    private fun plays(id: String, count: Int) = TrackPlayStats(id, count, count, count, 0, 0, 0L, 0L, 0L)

    private fun present(text: String) = compose.onAllNodesWithText(text).fetchSemanticsNodes().isNotEmpty()

    @Test
    fun aLibraryRowSlidesOpenForItsThreeActions() {
        val done = mutableListOf<String>()
        show {
            LibraryScreen(
                MainUiState(libraryReady = true, localTracks = songs, favoriteKeys = setOf("2")), null, false, 0.dp, {}, {}, {},
                { _, _ -> done += "play" }, onOpenAlbum = {}, onOpenArtistCollection = { _, _ -> }, onOpenSourceCollection = { _, _ -> },
                onToggleFavorite = { done += "like ${it.identityKey}" }, onPlayNext = { done += "next ${it.identityKey}" },
                onBatchPlayNext = {}, onRequestAddToPlaylist = { done += "add ${it.identityKey}" },
            )
        }
        compose.onNodeWithText("歌曲").performClick()
        compose.waitUntil(5_000) { present("稻香") }
        compose.onNodeWithText("下一首").assertDoesNotExist()
        compose.onNodeWithText("稻香").performTouchInput { swipeLeft() }
        screen.settle()
        screen.shot("曲库-左滑")
        compose.onNodeWithText("取消喜欢").assertIsDisplayed()
        compose.onNodeWithText("下一首").performClick()
        screen.settle()
        assertEquals(listOf("next 2"), done)
        compose.onNodeWithText("下一首").assertDoesNotExist()

        // Opening another row closes the first; swiping back closes without doing anything.
        compose.onNodeWithText("稻香").performTouchInput { swipeLeft() }
        screen.settle()
        compose.onNodeWithText("晴天").performTouchInput { swipeLeft() }
        screen.settle()
        assertEquals(1, compose.onAllNodesWithText("加歌单").fetchSemanticsNodes().size)
        compose.onNodeWithText("加歌单").performClick()
        screen.settle()
        compose.onNodeWithText("晴天").performTouchInput { swipeLeft() }
        screen.settle()
        compose.onNodeWithText("晴天").performTouchInput { swipeRight() }
        screen.settle()
        compose.onNodeWithText("加歌单").assertDoesNotExist()
        assertEquals(listOf("next 2", "add 1"), done)
    }

    @Test
    fun theActionsStayClearOfTheLetterBar() {
        val many = (0 until 60).map { song("$it", "${'A' + it % 26} 歌 $it", "歌手") }
        val byTitle = CategorySortFilterPrefs(com.markio520.cloudymusic.data.local.LibrarySortField.TITLE, ascending = true)
        show {
            LibraryScreen(
                MainUiState(libraryReady = true, localTracks = many, categorySortFilter = mapOf("songs" to byTitle)), null, false, 0.dp,
                {}, {}, {}, { _, _ -> }, onOpenAlbum = {}, onOpenArtistCollection = { _, _ -> }, onOpenSourceCollection = { _, _ -> },
                onToggleFavorite = {}, onPlayNext = {}, onBatchPlayNext = {}, onRequestAddToPlaylist = {},
            )
        }
        compose.onNodeWithText("歌曲").performClick()
        compose.waitUntil(5_000) { compose.onAllNodesWithContentDescription("按首字母跳转").fetchSemanticsNodes().isNotEmpty() }
        compose.onNodeWithText("A 歌 0").performTouchInput { swipeLeft() }
        screen.settle()
        screen.shot("曲库-左滑-字母条")
        val bar = compose.onNodeWithContentDescription("按首字母跳转").fetchSemanticsNode().boundsInRoot
        val like = compose.onNodeWithText("喜欢").fetchSemanticsNode().boundsInRoot
        org.junit.Assert.assertTrue(like.right <= bar.left)
    }

    private fun direction(now: String) = compose.onNodeWithText(now)
        .assert(SemanticsMatcher.expectValue(SemanticsProperties.StateDescription, "当前$now，点按切换"))

    @Test
    fun theLibrarySortSheetHasADirection() {
        var prefs by mutableStateOf(CategorySortFilterPrefs())
        show {
            LibraryScreen(
                MainUiState(libraryReady = true, localTracks = songs, categorySortFilter = mapOf("songs" to prefs)), null, false, 0.dp,
                {}, {}, {}, { _, _ -> }, onOpenAlbum = {}, onOpenArtistCollection = { _, _ -> }, onOpenSourceCollection = { _, _ -> },
                onToggleFavorite = {}, onPlayNext = {}, onBatchPlayNext = {}, onRequestAddToPlaylist = {},
                onUpdateCategoryPrefs = { _, p -> prefs = p },
            )
        }
        compose.onNodeWithText("歌曲").performClick()
        compose.onNodeWithText("歌曲").assertIsSelected()
        // 漏斗按钮已按稿去掉，工具条上的排序文字是唯一入口。
        fun open(label: String) {
            compose.onNodeWithText(label, substring = true).performClick()
            screen.settle()
        }
        open("添加时间")
        sheetShot("曲库-排序")
        compose.onNodeWithText("年份").assertIsDisplayed()
        compose.onNodeWithText("完成").assertDoesNotExist()
        // 添加时间默认倒序；方向按钮立即生效，面板不收起。
        direction("倒序").performClick()
        assertEquals(true, prefs.ascending)
        direction("正序")
        // 筛选也不收起。
        compose.onNode(hasText("无损") and isSelectable()).performClick().assertIsSelected()
        assertEquals(com.markio520.cloudymusic.data.local.LibraryQualityFilter.LOSSLESS, prefs.qualityFilter)
        // 点当前项只收起，不换方向。
        compose.onNode(hasText("添加时间") and isSelectable()).assertIsSelected().performClick()
        screen.settle()
        compose.onNodeWithText("年份").assertDoesNotExist()
        assertEquals(true, prefs.ascending)
        // 点别的项生效并收起，按该项的默认方向。
        open("添加时间")
        compose.onNodeWithText("播放次数").performClick()
        screen.settle()
        compose.onNodeWithText("年份").assertDoesNotExist()
        assertEquals(com.markio520.cloudymusic.data.local.LibrarySortField.PLAY_COUNT, prefs.sortField)
        assertEquals(false, prefs.ascending)
    }

    @Test
    fun aPlaylistSortsByPlaysAndCanBeTurnedAround() {
        var played: List<String>? = null
        val stats = MutableStateFlow(mapOf("2" to plays("2", 9), "3" to plays("3", 4)))
        show {
            PlaylistDetailScreen(
                PlaylistItem("p", "通勤", trackCount = 3), null, songs, emptySet(), false, null, false, 0.dp, {}, songs,
                { _, _ -> }, { _, _ -> }, { list, _ -> played = list.map { it.identityKey } }, {}, {}, {}, {}, { _, _ -> },
                { _, _ -> }, { _, _ -> }, {}, {}, { _, _ -> }, playStats = stats,
            )
        }
        fun open() {
            compose.onNodeWithContentDescription("更多").performClick()
            compose.onNodeWithText("排序").performClick()
        }
        open()
        sheetShot("歌单-排序")
        compose.onNodeWithText("播放次数").performClick()
        screen.settle()
        compose.onNodeWithText("默认顺序").assertDoesNotExist()
        screen.shot("歌单-按播放次数")
        compose.onNodeWithText("播放全部").performClick()
        assertEquals(listOf("2", "3", "1"), played)

        open()
        // 播放次数默认倒序；方向按钮切回正序，面板还在；点当前项只收起。
        direction("倒序").performClick()
        direction("正序")
        compose.onNode(hasText("播放次数") and isSelectable()).assertIsSelected().performClick()
        screen.settle()
        compose.onNodeWithText("默认顺序").assertDoesNotExist()
        compose.onNodeWithText("播放全部").performClick()
        assertEquals(listOf("1", "3", "2"), played)
    }

    @Test
    fun theOrderCanBeSavedOnlyOnceItChanged() {
        var saved: List<String>? = null
        show {
            PlaylistDetailScreen(
                PlaylistItem("p", "通勤", trackCount = 3), null, songs, emptySet(), false, null, false, 0.dp, {}, songs,
                { _, _ -> }, { _, _ -> }, { _, _ -> }, {}, {}, {}, {}, { _, _ -> },
                { _, _ -> }, { _, _ -> }, {}, {}, { _, _ -> }, onSaveOrder = { list -> saved = list.map { it.identityKey } },
            )
        }
        fun open() {
            compose.onNodeWithContentDescription("更多").performClick()
            compose.onNodeWithText("排序").performClick()
        }
        open()
        compose.onNodeWithText("按此顺序保存").assertDoesNotExist()
        // 默认顺序也能倒序；倒过来就算改过。
        direction("正序").performClick()
        compose.onNodeWithText("按此顺序保存").assertIsDisplayed()
        direction("倒序").performClick()
        compose.onNodeWithText("按此顺序保存").assertDoesNotExist()
        // 换排序项时方向回到正序。
        direction("正序").performClick()
        compose.onNodeWithText("时长").performClick()
        screen.settle()
        open()
        direction("正序")
        sheetShot("歌单-排序-可保存")
        compose.onNodeWithText("按此顺序保存").performClick()
        screen.settle()
        assertEquals(3, saved?.size)
        compose.onNodeWithText("默认顺序").assertDoesNotExist()
    }

    @Test
    fun aPlaylistRowSlidesOpenToo() {
        var next: String? = null
        show {
            PlaylistDetailScreen(
                PlaylistItem("p", "通勤", trackCount = 3), null, songs, emptySet(), false, null, false, 0.dp, {}, songs,
                { _, _ -> }, { _, _ -> }, { _, _ -> }, {}, { next = it.identityKey }, {}, {}, { _, _ -> },
                { _, _ -> }, { _, _ -> }, {}, {}, { _, _ -> },
            )
        }
        compose.onNodeWithText("稻香").performTouchInput { swipeLeft() }
        screen.settle()
        screen.shot("歌单-左滑")
        compose.onNodeWithText("下一首").performClick()
        assertEquals("2", next)
    }

    @Test
    fun pastedTextIsImportedFromTheSheet() {
        var text by mutableStateOf("")
        var matched: String? = null
        var picked = false
        show { PlaylistImportSheet(text, { text = it }, { matched = it }, { picked = true }, {}) }
        screen.settle()
        compose.onNodeWithText("匹配").assertIsNotEnabled()
        compose.onNodeWithText("从剪贴板粘贴").performClick()
        compose.onNodeWithText("剪贴板里没有文字").assertIsDisplayed()
        sheetShot("导入-空")
        compose.runOnUiThread {
            compose.activity.getSystemService(android.content.ClipboardManager::class.java)
                .setPrimaryClip(android.content.ClipData.newPlainText("歌单", "夜航星 - 林予安\n海边的信 - 白鸟乐队"))
        }
        compose.onNodeWithText("从剪贴板粘贴").performClick()
        sheetShot("导入-粘贴")
        compose.onNodeWithText("匹配").performClick()
        assertEquals("夜航星 - 林予安\n海边的信 - 白鸟乐队", matched)
        compose.onNodeWithText("从文件导入").performClick()
        sheetShot("导入-文件")
        compose.onNodeWithText("选择文件").performClick()
        assertEquals(true, picked)
    }

    @Test
    fun searchResultsAreSelectedTogether() {
        var next: List<String>? = null
        var downloaded: List<String>? = null
        show {
            SearchScreen(
                MainUiState(libraryReady = true, localTracks = songs, searchQuery = "周杰伦", searchScope = SearchScope.LOCAL, submitted = true),
                null, false, 0.dp, {}, {}, {}, {}, {}, {}, { _, _ -> }, { _, _ -> }, {}, {}, {}, {},
                discoveryContext = DiscoveryContext(songs),
                onBatchPlayNext = { list -> next = list.map { it.identityKey }.sorted() },
                onBatchDownload = { list -> downloaded = list.map { it.identityKey } },
            )
        }
        compose.waitUntil(5_000) { compose.onAllNodesWithContentDescription("多选").fetchSemanticsNodes().isNotEmpty() }
        compose.onNodeWithContentDescription("多选").performClick()
        screen.settle()
        compose.onNodeWithText("已选 0 / 3 首").assertIsDisplayed()
        compose.onNode(androidx.compose.ui.test.hasText("晴天") and androidx.compose.ui.test.hasClickAction()).performClick()
        compose.onNodeWithText("稻香").performClick()
        screen.shot("搜索-多选")
        compose.onNodeWithText("下一首").performClick()
        screen.settle()
        assertEquals(listOf("1", "2"), next)
        compose.onNodeWithText("已选", substring = true).assertDoesNotExist()
        assertNull(downloaded)

        compose.onNodeWithContentDescription("多选").performClick()
        compose.onNodeWithText("全选").performClick()
        compose.onAllNodes(isToggleable()).onFirst().assertIsDisplayed()
        compose.onNodeWithText("下载").performClick()
        assertEquals(3, downloaded?.size)
    }
}
