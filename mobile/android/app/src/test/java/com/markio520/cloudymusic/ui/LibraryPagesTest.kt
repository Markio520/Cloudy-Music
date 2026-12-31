package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.performScrollToIndex
import androidx.compose.ui.test.performScrollToKey
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.click
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.core.PlaylistImportEntry
import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.data.discovery.ArtistDetailModel
import com.markio520.cloudymusic.ui.screens.ArtistDetailScreen
import com.markio520.cloudymusic.data.local.ScanConfig
import com.markio520.cloudymusic.data.local.LocalAudioScanner
import com.markio520.cloudymusic.data.local.ScanFolderEntry
import com.markio520.cloudymusic.data.local.ScanProgress
import com.markio520.cloudymusic.data.local.ScanResultStats
import com.markio520.cloudymusic.model.ImportPlan
import com.markio520.cloudymusic.model.ImportRow
import com.markio520.cloudymusic.model.ImportTrackStatus
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.SearchScope
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.data.local.CategorySortFilterPrefs
import com.markio520.cloudymusic.data.local.LibrarySortField
import com.markio520.cloudymusic.model.importRecord
import com.markio520.cloudymusic.ui.screens.LibraryScreen
import com.markio520.cloudymusic.ui.screens.PlaylistDetailScreen
import com.markio520.cloudymusic.ui.screens.PlaylistImportManageScreen
import com.markio520.cloudymusic.ui.screens.ScanManageScreen
import com.markio520.cloudymusic.ui.screens.SearchScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "w400dp-h860dp-xhdpi")
class LibraryPagesTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose

    private fun song(id: String, title: String, artist: String, playable: Boolean = true) =
        TrackItem(id, title, artist, "专辑", 200_000L, uri = if (playable) "file:///$id" else "", format = "FLAC")

    private val songs = listOf(
        song("1", "晴天", "周杰伦"), song("2", "稻香", "周杰伦"), song("3", "Hello", "Adele"),
        song("4", "夜曲", "周杰伦").copy(format = "APE", unsupported = true),
    )
    private val playlist = PlaylistItem("p", "通勤", trackCount = 4)

    private fun show(content: @Composable () -> Unit) = compose.setContent {
        CloudyMusicTheme(ThemePreference.LIGHT) {
            Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background).statusBarsPadding()) { content() }
        }
    }

    @Test
    fun aPlaylistWithSongsTakesMoreAndIsArrangedByHand() {
        show {
            PlaylistDetailScreen(
                playlist, null, songs, emptySet(), false, "2", true, 0.dp, {}, songs + song("5", "Yellow", "Coldplay"), { _, _ -> }, { _, _ -> },
                { _, _ -> }, {}, {}, {}, {}, { _, _ -> }, { _, _ -> }, { _, _ -> }, {}, {}, { _, _ -> },
            )
        }
        screen.shot("歌单详情")
        compose.onNodeWithContentDescription("添加歌曲").assertIsDisplayed()
        compose.onNode(hasText("这台手机放不了", substring = true)).assertIsDisplayed()
        compose.onNodeWithContentDescription("更多").performClick()
        compose.onNodeWithText("调整顺序").performClick()
        compose.onAllNodesWithContentDescription("拖动调整顺序").onFirst().assertIsDisplayed()
        screen.shot("歌单-调整顺序")
    }

    @Test
    fun aLongLibraryHasLettersAndFindsThePlayingSong() {
        val many = (0 until 80).map { song("t$it", "${'A' + it % 26} 歌 $it", "歌手") }
        val byTitle = CategorySortFilterPrefs(LibrarySortField.TITLE, ascending = true)
        show { Library(MainUiState(libraryReady = true, localTracks = many, categorySortFilter = mapOf("songs" to byTitle)), "t25") }
        compose.onNodeWithText("歌曲").performClick()
        compose.waitUntil(5_000) { compose.onAllNodesWithContentDescription("按首字母跳转").fetchSemanticsNodes().isNotEmpty() }
        screen.shot("曲库-歌曲")
        compose.onNodeWithContentDescription("定位正在播放").performClick()
        screen.settle()
        screen.shot("曲库-定位")
        compose.onNode(hasText("Z 歌 25", substring = true)).assertIsDisplayed()
    }

    @Test
    fun lastSongMenuClearsLocateButton() = verifyLastSongMenu(0.dp, "400")

    @Test
    @Config(qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi", fontScale = 1.3f)
    fun lastSongMenuClearsLocateButtonAboveMiniPlayerAtLargeFont() = verifyLastSongMenu(166.dp, "320-130")

    private fun verifyLastSongMenu(bottom: Dp, variant: String) {
        val many = List(80) { song("menu-$it", "A 歌 ${it.toString().padStart(2, '0')}", "演唱者") }
        val byTitle = CategorySortFilterPrefs(LibrarySortField.TITLE, ascending = true)
        val ui = MainUiState(libraryReady = true, localTracks = many, categorySortFilter = mapOf("songs" to byTitle))
        val playing = androidx.compose.runtime.mutableStateOf<String?>("menu-40")
        var opened = ""
        show { Library(ui, playing.value, bottom = bottom, onMore = { opened = it.identityKey }) }
        compose.onNodeWithText("歌曲").performClick()
        compose.waitUntil(5_000) { compose.onAllNodesWithContentDescription("定位正在播放").fetchSemanticsNodes().isNotEmpty() }
        val list = compose.onNode(hasScrollToIndexAction())
        list.performScrollToKey("lib_menu-79")
        screen.settle()
        compose.onNodeWithText("A 歌 79").assertIsDisplayed()
        val locate = compose.onNodeWithContentDescription("定位正在播放").assertIsDisplayed()
        val more = compose.onAllNodesWithContentDescription("更多操作").onLast().assertIsDisplayed()
        val button = locate.fetchSemanticsNode().boundsInRoot
        val menu = more.fetchSemanticsNode().boundsInRoot
        assertTrue("menu=$menu locate=$button", menu.bottom <= button.top)
        screen.shot("A-library-last-menu-$variant")
        more.performTouchInput { click() }
        assertEquals("menu-79", opened)
        locate.performTouchInput { click() }
        screen.settle()
        compose.onNodeWithText("A 歌 40").assertIsDisplayed()
        compose.runOnIdle { playing.value = null }
        list.performScrollToKey("lib_menu-79")
        screen.settle()
        compose.onNodeWithContentDescription("定位正在播放").assertDoesNotExist()
        val unreserved = compose.onAllNodesWithContentDescription("更多操作").onLast().fetchSemanticsNode().boundsInRoot
        assertTrue("extra footer left behind: $menu -> $unreserved", unreserved.bottom > button.top)
        println("last menu $variant: menu=$menu locate=$button unreserved=$unreserved opened=$opened")
    }

    @Test
    fun switchingSegmentsRestoresThePreviousTenThousandSongPosition() {
        val many = List(10_000) { song("s$it", "曲目 $it", "演唱者").copy(addedAt = it.toLong()) }
        val ui = MainUiState(libraryReady = true, localTracks = many, playlists = listOf(playlist))
        show { Library(ui, null) }
        compose.onNodeWithText("歌曲").performClick()
        compose.waitUntil(10_000) { compose.onAllNodesWithText("曲目 9999").fetchSemanticsNodes().isNotEmpty() }
        compose.onNode(hasScrollToIndexAction()).performScrollToKey("lib_s99")
        screen.settle()
        // The sticky heading can cover the first row. Check its successor.
        compose.onNodeWithText("曲目 96").assertIsDisplayed()
        compose.onNodeWithText("歌单").performClick()
        compose.onNodeWithText("通勤").assertIsDisplayed()
        compose.onNodeWithText("歌曲").performClick()
        screen.settle()
        compose.onNodeWithText("曲目 96").assertIsDisplayed()
    }

    @Test
    fun artistFavoritesComposeOnlyTheViewportAndPlayTheTappedSong() {
        val many = List(10_000) { song("s$it", "收藏曲目 $it", "演唱者") }
        val favorites = many.mapTo(hashSetOf()) { it.identityKey }
        val artist = ArtistDetailModel("演唱者", "", many, emptyList(), many, emptyList(), emptyList())
        var tapped = ""
        show {
            ArtistDetailScreen(
                artist, null, false, favorites, {}, {}, {}, {},
                { song, list -> assertTrue(many === list); tapped = song.identityKey }, {}, {}, onMore = {},
            )
        }
        compose.onNodeWithText("喜欢").performClick()
        screen.settle()
        val firstPage = compose.onAllNodesWithText("收藏曲目 ", substring = true).fetchSemanticsNodes().size
        assertTrue("composed=$firstPage", firstPage in 1..30)
        println("artist favorites semantic rows on first page=$firstPage / ${many.size}")
        compose.onNode(hasScrollToIndexAction()).performScrollToIndex(9996)
        screen.settle()
        compose.onNodeWithText("收藏曲目 9998").performClick()
        assertEquals("s9998", tapped)
    }

    @Test
    fun albumsWithTheSameLabelsAndDistinctMediaIdsCanShareOneScreen() {
        val sameNames = List(4) { i ->
            song("a$i", "曲目 $i", "演唱者").copy(coverUri = "content://media/external/audio/media/$i#cloudy-audio-cover:${i + 1}")
        }
        val ui = MainUiState(libraryReady = true, localTracks = sameNames)
        val missing = LocalAudioScanner.missingArtwork
        try {
            sameNames.forEach { missing.record(it.coverUri) }
            show { Library(ui, null) }
            compose.onNodeWithText("专辑").performClick()
            compose.waitUntil(5_000) { compose.onAllNodesWithText("4 张专辑").fetchSemanticsNodes().isNotEmpty() }
            screen.shot("曲库-同名专辑网格")
            compose.onNodeWithContentDescription("切换到列表视图").assertIsDisplayed().performClick()
            screen.settle()
            assertEquals(4, compose.onAllNodesWithText("演唱者 · 1 首").fetchSemanticsNodes().size)
            screen.shot("曲库-同名专辑列表")
        } finally {
            missing.clear()
        }
    }

    @Test
    fun playlistsCanBeSorted() {
        show { Library(MainUiState(libraryReady = true, localTracks = songs, playlists = listOf(playlist, playlist.copy(id = "q", name = "跑步"))), null) }
        compose.onNodeWithText("歌单").performClick()
        compose.waitUntil(5_000) { compose.onAllNodesWithContentDescription("歌单操作").fetchSemanticsNodes().isNotEmpty() }
        screen.shot("曲库-歌单")
        compose.onNodeWithText("通勤").assertIsDisplayed()
    }

    @Composable
    private fun Library(
        ui: MainUiState,
        playing: String?,
        onPlay: (List<TrackItem>, Int) -> Unit = { _, _ -> },
        onTap: (List<TrackItem>, Int) -> Unit = { _, _ -> },
        bottom: Dp = 0.dp,
        onMore: (TrackItem) -> Unit = {},
    ) = LibraryScreen(
        ui, playing, playing != null, bottom, {}, {}, {}, onPlay, onTapTrack = onTap, onOpenAlbum = {}, onOpenArtistCollection = { _, _ -> },
        onOpenSourceCollection = { _, _ -> }, onToggleFavorite = {}, onPlayNext = {}, onBatchPlayNext = {}, onRequestAddToPlaylist = {},
        onOpenTrackActions = onMore,
    )

    @Test
    fun aRunningScanShowsHowFarItIsAndCanBeStopped() {
        var stopped = false
        val config = ScanConfig(
            listOf(ScanFolderEntry("content://a", "音乐", trackCount = 320)), setOf("Music/铃声"),
            lastStats = ScanResultStats(1L, 320, added = 12, removed = 2, skippedBroken = 1, unsupported = 3),
        )
        show {
            ScanManageScreen(config, true, {}, {}, { _, _ -> }, {}, {}, {}, {}, {}, {}, {}, { stopped = true }, ScanProgress(1200, 5000), trackCount = 320)
        }
        screen.shot("扫描")
        compose.onNode(hasText("1200/5000", substring = true)).assertIsDisplayed()
        compose.onNode(hasText("停止", substring = true)).performClick()
        assertTrue(stopped)
    }

    @Test
    fun theImportPageCountsItsRowsAndOffersTheSimilarOnesFirst() {
        fun entry(pos: Int, title: String) = PlaylistImportEntry(pos, title, listOf("周杰伦"), "", 0, "", "")
        val rows = listOf(
            ImportRow(entry(1, "晴天"), ImportTrackStatus.MATCHED, songs[0]),
            ImportRow(entry(2, "稻香 (Live)"), ImportTrackStatus.PENDING, song("import:x", "稻香 (Live)", "周杰伦", playable = false)),
            ImportRow(entry(3, "晴天"), ImportTrackStatus.DUPLICATE),
            ImportRow(entry(4, ""), ImportTrackStatus.FAILED),
        )
        val record = ImportPlan(rows.mapNotNull { it.track }, 1, 1, rows).importRecord("p", null, "通勤", 1L)
        assertEquals(listOf(1, 1, 1, 1), listOf(record.matchedCount, record.pendingCount, record.duplicateCount, record.failedCount))
        show {
            PlaylistImportManageScreen("通勤", record, songs, 0.dp, {}, { _, _ -> }, {}, {}, false, {}, {}, suggest = { listOf(songs[1]) })
        }
        screen.shot("导入管理")
        compose.onNode(hasText("稻香 (Live)", substring = true)).assertIsDisplayed()
        compose.onNodeWithContentDescription("重新导入").assertIsDisplayed()
        compose.onNodeWithContentDescription("待匹配 1").performClick()
        compose.onNodeWithText("晴天").assertDoesNotExist()
        compose.onNodeWithContentDescription("全部 4").performClick()
        compose.onNodeWithContentDescription("待匹配 1").assertIsDisplayed()
    }

    @Test
    fun importSearchUsesOnlineCandidatesOnlyAfterAnExplicitTap() {
        val placeholder = song("import:x", "待查", "合成", playable = false)
        val record = ImportPlan(listOf(placeholder), 0, 0).importRecord("p", null, "合成", 1L)
        val remote = placeholder.copy(identityKey = "remote", title = "在线候选", rawSourceJson = "{}")
        val queries = mutableListOf<String>()
        var replacement: TrackItem? = null
        var rematches = 0
        show {
            PlaylistImportManageScreen(
                "合成", record, songs, 0.dp, {}, { _, candidate -> replacement = candidate }, {}, {}, false, {}, {},
                suggest = { emptyList() }, onRematchOnline = { rematches++ },
                searchOnline = { query -> queries += query; listOf(remote) },
            )
        }
        compose.onNodeWithText("联网重配").performClick()
        assertEquals(1, rematches)
        compose.onNodeWithContentDescription("手动替换匹配").performClick()
        screen.settle()
        assertTrue(queries.isEmpty())
        compose.onNodeWithText("联网搜索").performClick()
        screen.settle()
        assertEquals(listOf("待查"), queries)
        compose.onNodeWithText("在线候选").performClick()
        assertEquals(remote, replacement)
    }

    @Test
    fun theSongsPageShufflesTheWholeLibraryInOneTap() {
        val played = mutableListOf<List<TrackItem>>()
        val many = (0 until 20).map { song("s$it", "歌 $it", "歌手") }
        show { Library(MainUiState(libraryReady = true, localTracks = many), null, onPlay = { list, i -> assertEquals(0, i); played += list }) }
        compose.onNodeWithText("歌曲").performClick()
        compose.waitUntil(5_000) { compose.onAllNodesWithText("歌 0").fetchSemanticsNodes().isNotEmpty() }
        screen.shot("曲库-随机")
        compose.onNodeWithContentDescription("随机播放").performClick()
        compose.onNodeWithContentDescription("随机播放").performClick()
        assertEquals(2, played.size)
        played.forEach { assertEquals(many.map(TrackItem::identityKey).toSet(), it.map(TrackItem::identityKey).toSet()) }
        assertTrue("两次顺序应不同", played[0] != played[1])
    }

    @Test
    fun foldersAreASegmentOfTheLibrary() {
        val tracks = listOf(
            song("1", "晴天", "周杰伦").copy(uri = "file:///storage/emulated/0/Music/a.flac"),
            song("2", "稻香", "周杰伦").copy(uri = "file:///storage/emulated/0/Download/b.flac"),
        )
        var tapped = ""
        show { Library(MainUiState(libraryReady = true, localTracks = tracks), null, onTap = { list, i -> tapped = list[i].title }) }
        compose.onNodeWithText("文件夹").performClick()
        compose.waitUntil(5_000) { compose.onAllNodesWithText("1 首").fetchSemanticsNodes().isNotEmpty() }
        screen.shot("曲库-文件夹")
        // Down to the folder that holds the song.
        repeat(6) {
            if (compose.onAllNodesWithText("晴天").fetchSemanticsNodes().isNotEmpty()) return@repeat
            val next = listOf("Music", "0", "emulated", "storage").first { compose.onAllNodesWithText(it).fetchSemanticsNodes().isNotEmpty() }
            compose.onNodeWithText(next).performClick()
            screen.settle()
        }
        screen.shot("曲库-文件夹内")
        compose.onNodeWithText("晴天").performClick()
        assertEquals("晴天", tapped)
    }

    @Test
    fun aSearchResultTapHandsOverTheResultsAndTheRow() {
        var tapped: Pair<List<String>, Int>? = null
        val library = listOf(song("a", "晴天", "周杰伦"), song("b", "晴天 (Live)", "周杰伦"))
        show {
            SearchScreen(
                MainUiState(libraryReady = true, localTracks = library, searchQuery = "晴天", searchScope = SearchScope.LOCAL, submitted = true),
                null, false, 0.dp, {}, {}, {}, {}, {}, {}, { list, i -> tapped = list.map { it.title } to i }, { _, _ -> }, {}, {}, {}, {},
                discoveryContext = DiscoveryContext(library),
            )
        }
        compose.waitUntil(5_000) { compose.onAllNodesWithText("晴天 (Live)").fetchSemanticsNodes().isNotEmpty() }
        screen.shot("搜索-结果")
        compose.onAllNodesWithText("晴天 (Live)").onLast().performClick() // the first is the suggestion chip
        assertEquals(listOf("晴天", "晴天 (Live)") to 1, tapped)
    }

    @Test
    fun searchingOnlineWithoutASourceSaysSo() {
        var sources = false
        show {
            SearchScreen(
                MainUiState(libraryReady = true, sourcesReady = true, searchQuery = "晴天", searchScope = SearchScope.REMOTE, submitted = true),
                null, false, 0.dp, {}, {}, {}, {}, {}, {}, { _, _ -> }, { _, _ -> }, {}, {}, {}, {},
                discoveryContext = DiscoveryContext(songs), onOpenSources = { sources = true },
            )
        }
        screen.shot("搜索-没有音源")
        compose.onNodeWithText("没有启用的音源").assertIsDisplayed()
        compose.onNodeWithText("去添加").performClick()
        assertTrue(sources)
    }
}
