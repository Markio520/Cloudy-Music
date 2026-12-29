package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.*
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.TrackActionBottomSheet
import com.markio520.cloudymusic.ui.screens.PlaylistDetailScreen
import com.markio520.cloudymusic.ui.screens.RecentPlaysScreen
import com.markio520.cloudymusic.ui.screens.recentRows
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h720dp-port-mdpi")
class RecentPlaylistActionsTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose
    private val songs = List(80) { TrackItem("local:$it", "歌曲 $it", "合成歌手", uri = "content://test/$it", addedAt = 1L) }
    private val actions = mutableListOf<String>()

    private fun playlist() {
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                PlaylistDetailScreen(
                    playlist = PlaylistItem("p", "通勤", trackCount = songs.size), collection = null, tracks = songs,
                    favoriteKeys = emptySet(), cloudConnected = false, currentPlayingKey = songs[50].identityKey,
                    isPlaying = false, bottomContentPadding = 64.dp, onBack = {}, choices = songs,
                    onAddSongs = { _, _ -> }, onPlayRow = { _, _ -> actions += "play" }, onPlayTracks = { _, _ -> },
                    onToggleFavorite = {}, onPlayNext = {}, onBatchPlayNext = {}, onRequestAddToPlaylist = {},
                    onRemoveFromPlaylist = null, onMoveTrack = null, onRenamePlaylist = { _, title -> actions += title },
                    onDeletePlaylist = { actions += "delete" }, onExportedNotice = {}, onCopyM3u8 = { _, _ -> },
                    onPickCustomCover = { actions += "cover:$it" },
                )
            }
        }
        screen.settle()
    }

    @Test fun playlistHeaderEditsOnlyTheTappedField() {
        playlist()
        ui.onNodeWithContentDescription("更换歌单封面").performClick()
        assertEquals(listOf("cover:p"), actions)
        ui.onNodeWithText("通勤").performClick()
        screen.settle()
        ui.onNode(hasSetTextAction()).performTextReplacement("夜色")
        ui.onNodeWithText("保存").performClick()
        assertEquals(listOf("cover:p", "夜色"), actions)
    }

    @Test fun deletingRequiresManagementThenConfirmation() {
        playlist()
        ui.onNodeWithContentDescription("更多").performClick()
        screen.settle()
        ui.onNodeWithText("删除歌单").assertDoesNotExist()
        ui.onNodeWithText("管理歌单…").performClick()
        ui.onNodeWithText("删除歌单").performClick()
        screen.settle()
        assertEquals(emptyList<String>(), actions)
        ui.onNodeWithText("删除").performClick()
        assertEquals(listOf("delete"), actions)
    }

    @Test fun locateThenLongPressDoesNotStartPlayback() {
        playlist()
        ui.onNodeWithContentDescription("定位正在播放").performClick()
        screen.settle()
        ui.onNodeWithText("歌曲 50").assertIsDisplayed().performTouchInput { longClick() }
        screen.settle()
        ui.onNodeWithText("已选 1 / 80 首").assertIsDisplayed()
        assertEquals(emptyList<String>(), actions)
    }

    @Test fun recentActionsUseTheSelectedRowEvenAcrossDayHeadings() {
        val records = songs.mapIndexed { i, song -> song to (1_700_000_000_000L - i * 86_400_000L) }
        val target = songs[50]
        val projection = recentRows(records, "")
        assertEquals(101, projection.listIndexOf(target.identityKey))
        assertEquals(-1, projection.listIndexOf("absent"))
        var chosen by mutableStateOf<TrackItem?>(null)
        ui.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                RecentPlaysScreen(
                    records, emptySet(), target.identityKey, false, 60.dp, {}, { _, _ -> actions += "play" },
                    {}, {}, {}, {}, {}, onOpenTrackActions = { chosen = it },
                )
                chosen?.let { track ->
                    TrackActionBottomSheet(
                        track, false, false, onDismiss = { chosen = null }, onPlayNext = {}, onAppendToQueue = {},
                        onToggleFavorite = {}, onAddToPlaylist = {}, onDownload = {}, onShowDetails = {},
                        onRemoveFromRecent = { actions += track.identityKey },
                    )
                }
            }
        }
        screen.settle()
        ui.onNodeWithContentDescription("定位正在播放").performClick()
        screen.settle()
        ui.onNodeWithText(target.title).assertIsDisplayed()
        ui.onAllNodesWithContentDescription("更多操作").onFirst().performClick()
        screen.settle()
        ui.onNodeWithText("从曲库移除（保留文件）").assertDoesNotExist()
        ui.onNodeWithText("从最近播放移除").performScrollTo().performClick()
        screen.settle()
        assertEquals(listOf(target.identityKey), actions)
        ui.onNodeWithText(target.title).performTouchInput { longClick() }
        screen.settle()
        ui.onNodeWithText("已选 1 / 80 首").assertIsDisplayed()
        assertEquals(listOf(target.identityKey), actions)
    }
}
