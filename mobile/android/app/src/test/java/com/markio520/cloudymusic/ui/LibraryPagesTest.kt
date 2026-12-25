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
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.core.PlaylistImportEntry
import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.data.local.ScanConfig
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
        compose.waitUntil(5_000) { compose.onAllNodesWithContentDescription("按首字母跳转").fetchSemanticsNodes().isNotEmpty() }
        screen.shot("曲库-歌曲")
        compose.onNodeWithContentDescription("定位正在播放").performClick()
        screen.settle()
        screen.shot("曲库-定位")
        compose.onNode(hasText("Z 歌 25", substring = true)).assertIsDisplayed()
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
    private fun Library(ui: MainUiState, playing: String?) = LibraryScreen(
        ui, playing, playing != null, 0.dp, {}, {}, {}, { _, _ -> }, onOpenAlbum = {}, onOpenArtistCollection = { _, _ -> },
        onOpenSourceCollection = { _, _ -> }, onToggleFavorite = {}, onPlayNext = {}, onBatchPlayNext = {}, onRequestAddToPlaylist = {},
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
    }

    @Test
    fun searchingOnlineWithoutASourceSaysSo() {
        var sources = false
        show {
            SearchScreen(
                MainUiState(libraryReady = true, sourcesReady = true, searchQuery = "晴天", searchScope = SearchScope.REMOTE, submitted = true),
                null, false, 0.dp, {}, {}, {}, {}, {}, {}, {}, { _, _ -> }, {}, {}, {}, {},
                discoveryContext = DiscoveryContext(songs), onOpenSources = { sources = true },
            )
        }
        screen.shot("搜索-没有音源")
        compose.onNodeWithText("没有启用的音源").assertIsDisplayed()
        compose.onNodeWithText("去添加").performClick()
        assertTrue(sources)
    }
}
