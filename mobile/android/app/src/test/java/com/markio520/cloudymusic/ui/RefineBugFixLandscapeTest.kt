package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.ui.test.*
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.screens.LibraryScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** 音乐库 with its taller pinned header, on a phone held sideways. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w800dp-h360dp-land-xhdpi")
class RefineBugFixLandscapeTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose

    @Test
    fun locateBringsThePlayingSongIntoSight() {
        val songs = (10 until 70).map { TrackItem("$it", "歌$it", "手", "专", 200_000L, uri = "file:///$it", addedAt = (100 - it).toLong()) }
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                LibraryScreen(
                    MainUiState(libraryReady = true, localTracks = songs), songs.first { it.title == "歌40" }.identityKey, true, androidx.compose.ui.unit.Dp(70f), {}, {}, {},
                    { _, _ -> }, onOpenAlbum = {}, onOpenArtistCollection = { _, _ -> }, onOpenSourceCollection = { _, _ -> },
                    onToggleFavorite = {}, onPlayNext = {}, onBatchPlayNext = {}, onRequestAddToPlaylist = {},
                )
            }
        }
        ui.onNodeWithText("歌曲").performClick()
        ui.waitUntil(5_000) { ui.onAllNodesWithText("播放全部").fetchSemanticsNodes().isNotEmpty() }
        screen.settle()
        ui.onNodeWithContentDescription("定位", substring = true).performClick()
        screen.settle()
        screen.shot("landscape-locate")
        val row = ui.onNodeWithText("歌40").fetchSemanticsNode()
        val box = row.boundsInRoot
        val height = ui.onRoot().fetchSemanticsNode().boundsInRoot.bottom
        val header = ui.onNodeWithText("播放全部").fetchSemanticsNode().boundsInRoot
        println("LOCATE row=$box screen=$height headerBar=$header")
        org.junit.Assert.assertTrue("row=$box screen=$height bar=$header", box.height > 0f && box.top >= header.bottom && box.bottom <= height - 140)
    }
}
