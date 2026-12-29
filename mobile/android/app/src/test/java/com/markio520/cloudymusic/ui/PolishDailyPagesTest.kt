package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.*
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.data.discovery.AlbumDetailModel
import com.markio520.cloudymusic.data.discovery.ArtistDetailModel
import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.data.download.CacheStats
import com.markio520.cloudymusic.data.download.DownloadSettings
import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.data.download.DownloadTask
import com.markio520.cloudymusic.data.download.MobileDataPromptState
import com.markio520.cloudymusic.data.local.ScanConfig
import com.markio520.cloudymusic.data.local.ScanFolderEntry
import com.markio520.cloudymusic.data.recommend.RecommendedTrack
import com.markio520.cloudymusic.data.scene.SceneSource
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.InstalledSourcePack
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.SearchScope
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.Backdrop
import com.markio520.cloudymusic.ui.components.LocalSceneFallbackSink
import com.markio520.cloudymusic.ui.components.rememberBackdrop
import com.markio520.cloudymusic.ui.screens.*
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi")
class PolishDailyPagesTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose
    private val song = TrackItem("sim", "长夜的云 · 合成现场录音", "合成演奏者", uri = "file:///sim.wav")
    private val tracks = listOf(song, song.copy(identityKey = "alt", title = "晨光", uri = "file:///alt.wav"))

    private fun show(theme: ThemePreference = ThemePreference.LIGHT, content: @Composable () -> Unit) {
        compose.setContent {
            CloudyMusicTheme(theme) {
                Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) { content() }
            }
        }
    }

    private fun target(name: String) = compose.onNodeWithContentDescription(name)
        .assertIsDisplayed().assertWidthIsAtLeast(48.dp).assertHeightIsAtLeast(48.dp)

    private fun intact(text: String, node: SemanticsNodeInteraction = compose.onNodeWithText(text, useUnmergedTree = true)) {
        val results = mutableListOf<TextLayoutResult>()
        node.assertIsDisplayed()
        val bounds = node.fetchSemanticsNode().boundsInRoot
        node.performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(results) }
        val layout = results.single()
        // Compose also flags unused paragraph width (e.g. 69px paragraph, 51px ink and
        // 51px node). Check every drawn line, its last character and the actual clipped node.
        println("$text bounds=$bounds paragraph=${layout.multiParagraph.width} flag=${layout.hasVisualOverflow}")
        for (line in 0 until layout.lineCount) {
            assertFalse(text, layout.isLineEllipsized(line))
            assertTrue(text, layout.getLineLeft(line) >= -1f && layout.getLineRight(line) <= bounds.width + 1f)
            assertTrue(text, layout.getLineTop(line) >= -1f && layout.getLineBottom(line) <= bounds.height + 1f)
        }
        if (text == "文件夹" || text in listOf("我喜欢", "私人 FM", "最近添加", "无损音乐")) {
            assertEquals(text, 1, layout.lineCount)
        }
        assertEquals(text, text.length, layout.getLineEnd(layout.lineCount - 1, visibleEnd = true))
    }

    private fun home(empty: Boolean, onAdd: () -> Unit = {}, onPlay: (List<TrackItem>) -> Unit = {}) {
        lateinit var sink: Backdrop
        show(if (empty) ThemePreference.LIGHT else ThemePreference.DARK) {
            sink = rememberBackdrop()
            CompositionLocalProvider(LocalSceneFallbackSink provides sink) {
                DiscoverScreen(
                    MainUiState(libraryReady = true, localTracks = if (empty) emptyList() else tracks),
                    HomeLibrary(), null, false, 144.dp, SceneSource.Builtin("sunny"), false,
                    if (empty) emptyList() else listOf(RecommendedTrack(song, 1.0, "最近常听")), null,
                    {}, onPlay, {}, {}, {}, {}, {}, {}, { _, _ -> }, {}, {}, onAdd, {},
                )
            }
        }
        compose.waitUntil(10_000) { sink.fallbackScene != null }
        screen.settle()
    }

    @Test
    @Config(fontScale = 1.4f)
    fun homeHasFourDistinctEntryActionsAboveTheReservedPlayerArea() {
        var played = emptyList<TrackItem>()
        home(false, onPlay = { played = it })
        screen.shot("A-home-320-dark-140")
        val entries = listOf("我喜欢", "私人 FM", "最近添加", "无损音乐")
        val bounds = entries.map {
            intact(it)
            compose.onNodeWithText(it).assertHasClickAction().fetchSemanticsNode().boundsInRoot
        }
        assertTrue(bounds.toString(), bounds.zipWithNext().all { (a, b) -> a.right <= b.left })
        assertTrue(bounds.toString(), bounds.all { it.bottom <= 640 - 144 })
        target("播放每日推荐").performClick()
        assertEquals(listOf(song), played)
    }

    @Test
    @Config(qualifiers = "zh-rCN-w360dp-h800dp-port-mdpi", fontScale = 1f)
    fun emptyHomeOpensLocalImportWithoutCloud() {
        var added = 0
        home(true, onAdd = { added++ })
        screen.shot("A-home-empty-360-light")
        compose.onNodeWithText("添加音乐…").assertIsDisplayed().assertHeightIsAtLeast(48.dp).performClick()
        assertEquals(1, added)
    }

    @Test
    @Config(fontScale = 1.4f)
    fun expiredFolderOpensReauthorizationWithoutChangingOtherFolders() {
        val expired = ScanFolderEntry("content://test/expired", "合成音乐", permissionValid = false, trackCount = 234)
        var request: ScanFolderEntry? = null
        show {
            ScanManageScreen(
                ScanConfig(folders = listOf(expired)), false, {}, {}, { _, _ -> }, {}, { request = it },
                {}, {}, {}, {}, {}, {},
            )
        }
        compose.onNodeWithText(expired.displayName).performScrollTo().performClick()
        assertEquals(expired, request)
        screen.settle()
        screen.shot("A-scan-expired-320-light-140")
        target("文件夹操作").performClick()
        compose.onNodeWithText("重新授权…").assertExists()
        compose.onNodeWithText("移除…").assertExists()
    }

    @Test
    @Config(fontScale = 1.4f)
    fun mineHasCompleteOfflineStatusAndSeparateAvatarAction() {
        var cloud = 0
        var avatar = 0
        show {
            MineScreen(MainUiState(), 76.dp, {}, {}, { cloud++ }, {}, {}, {}, onPickAvatar = { avatar++ }, downloadedCount = 12_345)
        }
        screen.settle()
        screen.shot("A-mine-320-light-140")
        intact("仅本地 · 连接私人云")
        compose.onNodeWithText("我").performClick()
        assertEquals(1, avatar)
        assertEquals(0, cloud)
        compose.onNodeWithText("仅本地 · 连接私人云").performClick()
        assertEquals(1, cloud)
    }

    @Test
    @Config(fontScale = 1.4f)
    fun typingAfterAnEmptyPasteClearsItsError() {
        show(ThemePreference.DARK) {
            Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(20.dp)) {
                CloudPairingSection(false, {}, {}, { _, _, _ -> }, { _, _ -> })
            }
        }
        compose.onNodeWithText("粘贴").performScrollTo().performClick()
        compose.onNodeWithText("剪贴板里没有配对码或链接").assertExists()
        compose.onNodeWithContentDescription("6 位配对码").performClick().performTextInput("012345")
        compose.onNodeWithText("剪贴板里没有配对码或链接").assertDoesNotExist()
        compose.onNodeWithText("确认配对").performScrollTo().assertIsNotEnabled()
        screen.shot("A-pair-320-dark-140")
        compose.onNodeWithText("账号登录").performScrollTo().performClick()
        compose.onNodeWithText("忘记密码…").performScrollTo()
        screen.shot("A-login-320-dark-140")
        intact("服务器地址")
        compose.onNodeWithContentDescription("服务器地址").assertHeightIsAtLeast(48.dp).performTextInput("example.invalid")
        compose.onNodeWithContentDescription("服务器地址").assertTextContains("example.invalid")
        intact("登录并授权此设备")
    }

    @Test
    @Config(fontScale = 1.4f)
    fun searchFailureCanRetryWithoutReenteringQuery() {
        var searches = 0
        val source = InstalledSourcePack("s", "合成音源", "1", "", "", "", enabled = true)
        val state = MainUiState(
            libraryReady = true, sourcesReady = true, sourcePacks = listOf(source), submitted = true,
            searchQuery = "晨光", searchScope = SearchScope.REMOTE, searchError = "网络不可用，请检查连接后重试",
        )
        show {
            SearchScreen(
                state, null, false, 0.dp, {}, {}, {}, { searches++ }, {}, {}, { _, _ -> }, { _, _ -> },
                {}, {}, {}, {}, discoveryContext = DiscoveryContext(tracks),
            )
        }
        screen.settle()
        screen.shot("A-search-error-320-light-140")
        target("清空")
        assertEquals(0, searches)
        target("重试在线搜索").performClick()
        assertEquals(1, searches)
    }

    @Test
    @Config(fontScale = 1.4f)
    fun settingsSwatchesDoNotShareTheSameTouchArea() {
        var picked: AccentPreset? = null
        show(ThemePreference.DARK) {
            SettingsScreen(
                ui = MainUiState(), onBack = {}, onSelectTheme = {}, onSelectAccent = { picked = it }, onSelectMaterial = {},
                onOpenScenePicker = {}, onSelectStageStyle = {}, onToggleSwipeToSkip = {}, onSetTapSongMode = {},
                fadeOnPlayPause = true, onSetFadeOnPlayPause = {}, onOpenPrivateCloud = {},
            )
        }
        compose.onNodeWithContentDescription("搜索设置").performTextReplacement("主题色")
        screen.settle()
        screen.shot("A-settings-320-dark-140")
        val swatches = AccentPreset.entries.map { target(it.label).fetchSemanticsNode().boundsInRoot }
        swatches.forEachIndexed { index, area ->
            assertTrue(swatches.toString(), swatches.drop(index + 1).none { it.overlaps(area) })
        }
        target(AccentPreset.CLAY.label).performClick()
        assertEquals(AccentPreset.CLAY, picked)
    }

    @Test
    @Config(fontScale = 1.4f)
    fun libraryBackLeavesSelectionBeforeClearingTheFilter() {
        var changes = 0
        val state = MainUiState(libraryReady = true, localTracks = tracks, libraryQuery = "晨光")
        show {
            LibraryScreen(
                state, null, false, 0.dp, { changes++ }, {}, {}, { _, _ -> },
                onOpenAlbum = {}, onOpenArtistCollection = { _, _ -> }, onOpenSourceCollection = { _, _ -> },
                onToggleFavorite = {}, onPlayNext = {}, onBatchPlayNext = {}, onRequestAddToPlaylist = {},
            )
        }
        compose.onNodeWithText("歌曲").performClick()
        compose.waitUntil(5_000) { compose.onAllNodesWithContentDescription("多选").fetchSemanticsNodes().isNotEmpty() }
        screen.shot("A-library-320-light-140")
        intact("文件夹")
        target("随机播放")
        target("多选").performClick()
        compose.onNodeWithContentDescription("退出批量选择").assertExists()
        compose.runOnIdle { compose.activity.onBackPressedDispatcher.onBackPressed() }
        compose.onNodeWithContentDescription("退出批量选择").assertDoesNotExist()
        assertEquals(0, changes)
        compose.runOnIdle { compose.activity.onBackPressedDispatcher.onBackPressed() }
        assertEquals(1, changes)
    }

    @Test
    @Config(fontScale = 1.4f)
    fun playlistBackLeavesEachModeInTurnEvenWhenFilteringAllSongsOut() {
        var exits = 0
        show(ThemePreference.DARK) {
            PlaylistDetailScreen(
                PlaylistItem("p", "夜间歌单", trackCount = 2), null, tracks, emptySet(), false, null, false, 0.dp,
                { exits++ }, tracks, { _, _ -> }, { _, _ -> }, { _, _ -> }, {}, {}, {}, {}, { _, _ -> },
                { _, _ -> }, { _, _ -> }, {}, {}, { _, _ -> },
            )
        }
        target("搜索歌单内歌曲").performClick()
        compose.onNodeWithContentDescription("筛选歌单内歌曲").assertIsFocused()
        target("更多").performClick()
        compose.onNodeWithText("多选").performClick()
        compose.onNodeWithContentDescription("筛选歌单内歌曲").performTextReplacement("无匹配")
        screen.settle()
        screen.shot("A-playlist-filter-320-dark-140")
        compose.onNodeWithContentDescription("退出批量选择").assertExists()
        target("返回").performClick()
        compose.onNodeWithContentDescription("退出批量选择").assertDoesNotExist()
        compose.onNodeWithContentDescription("筛选歌单内歌曲").assertExists()
        target("返回").performClick()
        compose.onNodeWithContentDescription("筛选歌单内歌曲").assertDoesNotExist()
        assertEquals(0, exits)
        target("返回").performClick()
        assertEquals(1, exits)
    }

    @Test
    @Config(qualifiers = "zh-rCN-w412dp-h880dp-port-mdpi")
    fun filteredPlaylistRestoresTheSameRecordingAfterAnAsyncReload() {
        val many = List(1_000) { i ->
            song.copy(identityKey = "sim-$i", title = "同名录音", artist = "演奏者 $i", uri = "file:///sim-$i.wav")
        }
        val page = PlaylistItem("long", "千首合成歌单", trackCount = many.size)
        val open = mutableStateOf(true)
        val visits = mutableListOf<String>()
        show {
            val pages = rememberSaveableStateHolder()
            if (open.value) pages.SaveableStateProvider("playlist") {
                PlaylistDetailScreen(
                    page, null, many, emptySet(), false, null, false, 0.dp, {}, many, { _, _ -> },
                    { list, i -> visits.add(list[i].identityKey); open.value = false }, { _, _ -> },
                    {}, {}, {}, {}, { _, _ -> }, { _, _ -> }, { _, _ -> }, {}, {}, { _, _ -> },
                )
            }
        }
        target("搜索歌单内歌曲").performClick()
        compose.onNodeWithContentDescription("筛选歌单内歌曲").performTextReplacement("同名")
        compose.waitUntil(5_000) { compose.onAllNodesWithText("演奏者 0").fetchSemanticsNodes().isNotEmpty() }
        compose.onNode(hasScrollToIndexAction()).performScrollToKey(playlistRows(many, "同名").keys[783])
        screen.settle()
        val target = "演奏者 784"
        val before = compose.onNodeWithText(target).assertIsDisplayed().fetchSemanticsNode().boundsInRoot
        compose.onNodeWithText(target).performClick()
        compose.onNodeWithText(target).assertDoesNotExist()
        compose.runOnIdle { open.value = true }
        compose.waitUntil(5_000) { compose.onAllNodesWithText(target).fetchSemanticsNodes().isNotEmpty() }
        screen.settle()
        screen.shot("A-playlist-return-412-light")
        val restored = compose.onNodeWithText(target).assertIsDisplayed()
        assertEquals(before, restored.fetchSemanticsNode().boundsInRoot)
        restored.performClick()
        assertEquals(listOf("sim-784", "sim-784"), visits)
    }

    @Test
    @Config(fontScale = 1.4f)
    fun downloadsKeepRetryPauseResumeAndDeleteDistinct() = downloads(short = false)

    @Test
    @Config(qualifiers = "zh-rCN-w640dp-h320dp-land-mdpi", fontScale = 1.3f)
    fun mobileDataPromptAndDownloadTasksRemainReachableInLandscape() = downloads(short = true)

    private fun downloads(short: Boolean) {
        val actions = mutableListOf<String>()
        val tasks = listOf(DownloadStatus.FAILED, DownloadStatus.DOWNLOADING, DownloadStatus.PAUSED).mapIndexed { i, status ->
            DownloadTask("id$i", "key$i", song.title, song.artist, status = status, errorMessage = "无法连接到服务器")
        }
        show {
            DownloadsScreen(
                tasks, DownloadSettings(), CacheStats(), MobileDataPromptState(visible = short, pendingTaskCount = 3),
                {}, { actions.add("pause:$it") },
                { actions.add("resume:$it") }, { actions.add("cancel:$it") }, { actions.add("retry:$it") },
                {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {},
                bottomContentPadding = if (short) 88.dp else 0.dp,
            )
        }
        screen.settle()
        screen.shot(if (short) "A-download-prompt-640x320-light-130" else "A-download-320-light-140")
        val list = compose.onNode(hasScrollToIndexAction())
        if (short) {
            compose.onNodeWithText("本次允许流量下载").performScrollTo().assertIsDisplayed()
        } else {
            // A long title is cut to one line; the quality tag keeps its place after it.
            val title = compose.onAllNodesWithText(song.title, useUnmergedTree = true).onFirst().assertIsDisplayed()
                .fetchSemanticsNode().boundsInRoot
            val badge = compose.onAllNodesWithText("无损优先", useUnmergedTree = true).onFirst().assertIsDisplayed()
                .fetchSemanticsNode().boundsInRoot
            assertTrue(badge.left >= title.right && badge.center.y in title.top..title.bottom)
            intact("下载 0 B")
            intact("缓存 0 B")
            target("重试")
            target("删除记录")
        }
        listOf("重试", "暂停", "继续").forEach { action ->
            list.performScrollToNode(hasContentDescription(action))
            compose.onNodeWithContentDescription(action).performScrollTo().assertIsDisplayed().performClick()
        }
        if (short) screen.shot("A-download-actions-640x320-light-130")
        assertEquals(listOf("retry:id0", "pause:id1", "resume:id2"), actions)
    }

    @Test
    @Config(fontScale = 1.4f)
    fun albumKeepsAllActionsAndTheArtistLink() {
        val album = AlbumDetailModel("album", "合成专辑与加长版", "演奏者", 2026, "", 490_000, mapOf(1 to tracks), false, false)
        var artist = ""
        show {
            AlbumDetailScreen(
                album, null, false, emptySet(), false, {}, { artist = it }, {}, {}, {}, { _, _ -> }, {}, {}, onMore = {},
            )
        }
        screen.settle()
        screen.shot("A-album-320-light-140")
        listOf("随机播放", "下载整张专辑", "收藏专辑").forEach { target(it) }
        compose.onNodeWithText(album.albumArtist).performClick()
        assertEquals(album.albumArtist, artist)
    }

    @Test
    @Config(qualifiers = "zh-rCN-w640dp-h320dp-land-mdpi", fontScale = 1.3f)
    fun artistPlayActionWorksWithoutAPhotoInLandscape() {
        val artist = ArtistDetailModel("合成组合 / The Synthetic Ensemble", "", tracks, emptyList(), tracks, emptyList(), emptyList())
        var played = emptyList<TrackItem>()
        show(ThemePreference.DARK) {
            ArtistDetailScreen(artist, null, false, emptySet(), {}, { played = it }, {}, {}, { _, _ -> }, {}, {}, onMore = {})
        }
        screen.settle()
        screen.shot("A-artist-640x320-dark-130")
        target("播放全部").performClick()
        assertEquals(tracks, played)
    }
}
