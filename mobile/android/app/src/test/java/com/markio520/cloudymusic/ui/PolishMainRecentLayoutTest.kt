package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.*
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.screens.RecentPlaysScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi", fontScale = 1.4f)
class PolishMainRecentLayoutTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose

    @Test fun hiddenHistoryIsIncludedInTheConfirmationAndCanBeRestored() {
        var count by mutableStateOf(1_000)
        var clears = 0
        var undos = 0
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                RecentPlaysScreen(
                    recentItems = emptyList(), favoriteKeys = emptySet(), currentPlayingKey = null,
                    isPlaying = false, bottomContentPadding = 64.dp,
                    onBack = {}, onPlayTrack = { _, _ -> }, onPlayNext = {}, onToggleFavorite = {},
                    onAddToPlaylist = {}, onRemoveItem = {}, onClearAll = { clears++; count = 0 },
                    totalRecordCount = count, undoBannerVisible = count == 0, undoClearedCount = 1_000,
                    onUndoClear = { undos++; count = 1_000 }, onDismissUndo = {},
                )
            }
        }
        ui.onNodeWithText("曲目暂时不在曲库中").assertIsDisplayed()
        ui.onNodeWithContentDescription("更多").performClick()
        ui.onNodeWithText("清空全部…").performClick()
        ui.onNodeWithText("全部 1000 条", substring = true).assertIsDisplayed()
        screen.shot("M-recent-confirm-320-light-140", ShadowDialog.getLatestDialog().window!!.decorView)
        ui.onNodeWithText("取消").assertHeightIsAtLeast(48.dp)
        ui.onNodeWithText("清空").assertHeightIsAtLeast(48.dp).performClick()
        screen.shot("M-recent-undo-320-light-140")
        val banner = mutableListOf<TextLayoutResult>()
        ui.onNodeWithText("已清空 1000 条", useUnmergedTree = true)
            .performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(banner) }
        assertEquals(1, banner.single().lineCount)
        ui.onNodeWithText("撤销").assertHeightIsAtLeast(48.dp).performClick()
        ui.onNodeWithContentDescription("更多").assertIsDisplayed()
        assertEquals(1, clears)
        assertEquals(1, undos)
    }

    @Test fun maximumDisplayedHistoryPageCanSelectInvertAndCancel() {
        val records = List(500) { i ->
            TrackItem("local:$i", "样本 $i", "曲库", uri = "content://test/$i", addedAt = 0L) to (1_609_459_200_000L - i)
        }
        ui.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                RecentPlaysScreen(
                    recentItems = records, favoriteKeys = emptySet(), currentPlayingKey = null,
                    isPlaying = false, bottomContentPadding = 64.dp,
                    onBack = {}, onPlayTrack = { _, _ -> }, onPlayNext = {}, onToggleFavorite = {},
                    onAddToPlaylist = {}, onRemoveItem = {}, onClearAll = {}, onBatchPlayNext = {},
                    onBatchRemove = {}, onBatchAddToPlaylist = { _, _ -> },
                )
            }
        }
        ui.waitUntil(10_000) { ui.onAllNodesWithText("样本 0").fetchSemanticsNodes().isNotEmpty() }
        ui.onNodeWithContentDescription("批量管理").performClick()
        ui.onNodeWithText("已选 0 / 500 首").assertIsDisplayed()
        ui.onNodeWithText("全选").performClick()
        ui.onNodeWithText("样本 0").performClick()
        screen.shot("M-recent-499-320-dark-140")
        val count = ui.onNodeWithText("已选 499 首", useUnmergedTree = true).assertIsDisplayed()
        val layout = mutableListOf<TextLayoutResult>()
        count.performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(layout) }
        assertEquals(1, layout.single().lineCount)
        assertFalse(layout.single().isLineEllipsized(0))
        ui.onNodeWithText("反选").assertIsDisplayed().performClick()
        ui.onNodeWithText("已选 1 首").assertIsDisplayed()
        ui.onNodeWithContentDescription("退出批量选择").assertIsDisplayed().performClick()
        ui.onNodeWithText("最近播放").assertIsDisplayed()
    }
}
