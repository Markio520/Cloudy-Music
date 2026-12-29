package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.ui.test.*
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

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi", fontScale = 1.4f)
class PolishMainBatchUiTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose
    private val records = listOf("山岚", "晨光", "山岚", "薄雾").mapIndexed { i, name ->
        TrackItem(name, name, "合成歌手", addedAt = 0) to (1_609_459_200_000L - i * 1000)
    }
    private val completions = mutableListOf<() -> Unit>()
    private val requests = mutableListOf<List<String>>()
    private val exit get() = ui.onNodeWithContentDescription("退出批量选择")

    private fun open() {
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                RecentPlaysScreen(
                    recentItems = records, favoriteKeys = emptySet(), currentPlayingKey = null,
                    isPlaying = false, bottomContentPadding = 0.dp,
                    onBack = {}, onPlayTrack = { _, _ -> }, onPlayNext = {}, onToggleFavorite = {},
                    onAddToPlaylist = {}, onRemoveItem = {}, onClearAll = {}, onBatchPlayNext = {},
                    onBatchRemove = {}, onBatchAddToPlaylist = { tracks, done ->
                        requests += tracks.map { it.identityKey }
                        completions += done
                    },
                )
            }
        }
        enter()
    }

    private fun enter() {
        ui.onNodeWithContentDescription("批量管理").performClick()
        screen.settle()
    }

    @Test fun aDelayedSuccessCannotExitASecondSelectionOfTheSameTrack() {
        open()
        ui.onNodeWithText("晨光").performClick()
        ui.onNodeWithText("加歌单").performClick()
        assertEquals(listOf(listOf("晨光")), requests)
        exit.performClick()
        enter()
        ui.onNodeWithText("晨光").performClick()
        screen.settle()
        ui.runOnIdle { completions.first()() }
        screen.shot("M-recent-late-320-light-140")
        exit.assertIsDisplayed()
        ui.onNodeWithText("加歌单").performClick()
        assertEquals(2, completions.size)
        ui.runOnIdle { completions.last()() }
        ui.onNodeWithContentDescription("批量管理").assertIsDisplayed()
    }

    @Test fun repeatRowsRetainOrderAndUseAccessibleSelectionButtons() {
        open()
        ui.onNodeWithText("晨光").performClick()
        screen.shot("M-recent-part-320-light-140")
        ui.onNodeWithText("已选 1 / 4 首").assertIsDisplayed()
        ui.onNodeWithText("全选").performClick()
        screen.shot("M-recent-all-320-light-140")
        ui.onNodeWithText("加歌单").performClick()
        assertEquals(listOf("山岚", "晨光", "山岚", "薄雾"), requests.single())
        ui.onNodeWithText("取消全选").assertIsDisplayed().assertHeightIsAtLeast(48.dp)
        ui.onNodeWithText("反选").assertDoesNotExist()
        ui.onNodeWithText("取消全选").performClick()
        ui.onNodeWithText("晨光").performClick()
        ui.onNodeWithText("反选").assertHeightIsAtLeast(48.dp).assertWidthIsAtLeast(48.dp).performClick()
        ui.onNodeWithText("下一首").assertHeightIsAtLeast(48.dp)
        ui.onNodeWithText("加歌单").performClick()
        assertEquals(listOf("山岚", "山岚", "薄雾"), requests.last())
    }
}
