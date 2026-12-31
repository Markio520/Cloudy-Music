package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.*
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.SearchScope
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.screens.PlaylistDetailScreen
import com.markio520.cloudymusic.ui.screens.SearchScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w400dp-h860dp-xhdpi")
class RefineBugFixTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose

    private fun song(id: String, title: String) = TrackItem(id, title, "手", "专", 200_000L, uri = "file:///$id", format = "FLAC")

    private fun tap(text: String) = ui.onNodeWithText(text).performClick().also { screen.settle() }

    @Test
    fun draggingStartsFromTheSavedOrderEvenAfterSorting() {
        val songs = listOf(song("1", "C"), song("2", "A"), song("3", "B"))
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                PlaylistDetailScreen(
                    playlist = PlaylistItem("p", "歌单", trackCount = 3), collection = null, tracks = songs,
                    favoriteKeys = emptySet(), cloudConnected = false, currentPlayingKey = null, isPlaying = false,
                    bottomContentPadding = androidx.compose.ui.unit.Dp(0f), onBack = {}, choices = emptyList(),
                    onAddSongs = { _, _ -> }, onPlayRow = { _, _ -> }, onPlayTracks = { _, _ -> }, onToggleFavorite = {},
                    onPlayNext = {}, onBatchPlayNext = {}, onRequestAddToPlaylist = {}, onRemoveFromPlaylist = null,
                    onMoveTrack = { _, _ -> }, onRenamePlaylist = null, onDeletePlaylist = null,
                    onExportedNotice = {}, onCopyM3u8 = { _, _ -> },
                )
            }
        }
        fun order(): List<String> {
            screen.settle()
            return listOf("A", "B", "C").sortedBy { ui.onNodeWithText(it).fetchSemanticsNode().boundsInRoot.top }
        }
        fun openMenu() {
            ui.onNodeWithContentDescription("更多").performClick()
            screen.settle()
        }
        openMenu()
        tap("排序")
        tap("歌名")
        ui.waitUntil(5_000) { order() == listOf("A", "B", "C") }
        openMenu()
        tap("调整顺序")
        assertEquals(listOf("C", "A", "B"), order())
    }

    @Test
    fun historyEmptiedWhileEditingDoesNotStayInEditMode() {
        var state by mutableStateOf(MainUiState(libraryReady = true, searchHistory = listOf("旧词"), searchScope = SearchScope.ALL))
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                SearchScreen(
                    ui = state, currentPlayingKey = null, isPlaying = false, bottomContentPadding = androidx.compose.ui.unit.Dp(0f),
                    onBack = null, onQueryChange = {}, onSelectScope = {}, onSearchSubmit = {},
                    onClearHistory = { state = state.copy(searchHistory = emptyList()) }, onRemoveHistory = {},
                    onTapResult = { _, _ -> }, onPlayTracks = { _, _ -> }, onOpenAlbum = {}, onToggleFavorite = {},
                    onPlayNext = {}, onRequestAddToPlaylist = {},
                    discoveryContext = com.markio520.cloudymusic.data.discovery.DiscoveryContext(emptyList()),
                )
            }
        }
        screen.settle()
        tap("编辑")
        tap("清空")
        state = state.copy(searchHistory = listOf("新词"))
        screen.settle()
        ui.onNodeWithText("编辑").assertIsDisplayed()
        ui.onNodeWithContentDescription("删除搜索记录「新词」").assertDoesNotExist()
    }
}
