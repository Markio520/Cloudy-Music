package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.*
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.model.*
import com.markio520.cloudymusic.ui.screens.*
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

/** Screenshots of the sort panels outside 歌单详情 (those are in RefineAfterDetailShots). Not part of the app. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h844dp-port-xhdpi")
class RefineSortShots {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose

    private val songs = List(12) { TrackItem("$it", "歌曲 $it", "歌手 $it", "专辑", 200_000L, uri = "file:///$it.flac", format = "FLAC") }

    private fun page(content: @Composable () -> Unit) {
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) { content() }
            }
        }
        load()
    }
    private fun load() { repeat(8) { screen.settle(); Thread.sleep(150) } }
    private fun sheet(name: String) = screen.shot(name, ShadowDialog.getLatestDialog().window!!.decorView)

    private fun library() = page {
        LibraryScreen(
            MainUiState(libraryReady = true, localTracks = songs, playlists = listOf(PlaylistItem("p", "通勤", trackCount = 3), PlaylistItem("q", "睡前", trackCount = 2))),
            null, false, 0.dp, {}, {}, {}, { _, _ -> }, onOpenAlbum = {}, onOpenArtistCollection = { _, _ -> },
            onOpenSourceCollection = { _, _ -> }, onToggleFavorite = {}, onPlayNext = {}, onBatchPlayNext = {}, onRequestAddToPlaylist = {},
        )
    }

    @Test fun librarySongs() {
        library()
        ui.onNodeWithText("歌曲").performClick(); load()
        ui.onNodeWithText("添加时间", substring = true).performClick(); load()
        sheet("sort-library-songs")
    }

    @Test fun libraryPlaylists() {
        library()
        ui.onNodeWithText("歌单").performClick(); load()
        ui.onNodeWithContentDescription("歌单排序", substring = true).performClick(); load()
        sheet("sort-library-playlists")
    }

    @Test fun smartPlaylist() {
        page { CustomSmartPlaylistEditorDialog(null, com.markio520.cloudymusic.data.discovery.DiscoveryContext(songs), {}, {}, { _, _ -> }) }
        ui.onNodeWithText("排序方式").performScrollTo().performClick(); load()
        sheet("sort-smart")
    }
}
