package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.*
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.PlaylistSort
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.ui.screens.LibraryScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w320dp-h720dp-port-mdpi", fontScale = 1.4f)
class PolishDailyPlaylistHeaderTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose
    private val events = mutableListOf<String>()
    private var sort by mutableStateOf(PlaylistSort.RECENT)
    private val sortLabel get() = "歌单排序，当前" + sort.label

    private fun show(count: Int = 3, theme: ThemePreference = ThemePreference.LIGHT) {
        val state = MainUiState(
            libraryReady = true,
            playlists = List(count) { i -> PlaylistItem("id$i", "合成歌单 $i", trackCount = i + 1) },
        )
        ui.setContent {
            CloudyMusicTheme(theme) {
                LibraryScreen(
                    state.copy(playlistSort = sort), null, false, 100.dp, {}, {}, {}, { _, _ -> },
                    onOpenAlbum = {}, onOpenArtistCollection = { _, _ -> }, onOpenSourceCollection = { _, _ -> },
                    onToggleFavorite = {}, onPlayNext = {}, onBatchPlayNext = {}, onRequestAddToPlaylist = {},
                    onSortPlaylists = { sort = it; events.add("sort:" + it.name) },
                    onCreatePlaylist = { events.add("create:$it") },
                    onMovePlaylist = { _, _ -> events.add("move") },
                )
            }
        }
        ui.onNodeWithText("歌单").performClick()
        ui.onNodeWithText("歌单").assertIsSelected()
        ui.waitUntil(10_000) { ui.onAllNodesWithContentDescription(sortLabel).fetchSemanticsNodes().isNotEmpty() }
        screen.settle()
    }

    private fun button(node: SemanticsNodeInteraction) = node.assertIsDisplayed().assertHasClickAction()
        .assertWidthIsAtLeast(48.dp).assertHeightIsAtLeast(48.dp)
        .assert(SemanticsMatcher.expectValue(SemanticsProperties.Role, Role.Button))

    @Test
    fun largeCountAndBothSmallGlyphsHaveSeparateFullSizeTargets() {
        show(100_000)
        screen.shot("A-playlist-header-320-light-140")
        val title = "我创建的 · 100000"
        val text = ui.onNodeWithText(title).assertIsDisplayed()
        val layouts = mutableListOf<TextLayoutResult>()
        text.performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(layouts) }
        val layout = layouts.single()
        assertEquals(1, layout.lineCount)
        assertFalse(layout.isLineEllipsized(0))
        assertEquals(title.length, layout.getLineEnd(0, visibleEnd = true))
        val rects = listOf(sortLabel, "新建歌单").map { label ->
            val control = ui.onNodeWithContentDescription(label)
            val bounds = control.fetchSemanticsNode().boundsInRoot
            println("$label $bounds")
            // 稿：排序按钮带文字（最近更新/名称/手动），只有新建还是 18dp 纯图标。
            if (label == "新建歌单") ui.onNodeWithContentDescription(label, useUnmergedTree = true)
                .assertWidthIsEqualTo(18.dp).assertHeightIsEqualTo(18.dp)
            button(control)
            bounds
        }
        // 稿：排序在「N 个歌单」行，小 ＋ 在「我创建的」行；仍要求三者互不重叠。
        val titleBounds = text.fetchSemanticsNode().boundsInRoot
        assertTrue(rects.toString(), rects.first().bottom <= titleBounds.top && rects.first().bottom <= rects.last().top)
        assertTrue(rects.toString(), titleBounds.right <= rects.last().left)
    }

    @Test
    fun oppositeEdgesOpenOnlyTheirOwnActionOnce() {
        show()
        ui.onNodeWithContentDescription(sortLabel).performTouchInput { click(centerRight - Offset(4f, 0f)) }
        ui.onNodeWithText("名称").performClick()
        screen.settle()
        assertEquals(listOf("sort:NAME"), events)
        ui.onNodeWithContentDescription("新建歌单").performTouchInput { click(centerLeft + Offset(4f, 0f)) }
        ui.onNode(hasSetTextAction()).performTextReplacement("白昼")
        ui.onNodeWithText("创建").performClick()
        screen.settle()
        ui.onNodeWithText("创建").assertDoesNotExist()
        assertEquals(listOf("sort:NAME", "create:白昼"), events)
    }

    private fun enterOrder() {
        ui.onNodeWithContentDescription(sortLabel).performClick()
        ui.onNodeWithText("调整顺序").performClick()
        screen.settle()
        ui.onNodeWithText("完成").assertIsDisplayed()
    }

    @Test
    fun doneRestoresTheHeaderAndDoesNotMoveAnyRows() {
        show(theme = ThemePreference.DARK)
        enterOrder()
        screen.shot("A-playlist-order-320-dark-140")
        button(ui.onNodeWithText("完成")).performClick()
        screen.settle()
        ui.onNodeWithText("完成").assertDoesNotExist()
        ui.onNodeWithContentDescription("新建歌单").assertIsDisplayed()
        ui.onNodeWithContentDescription("歌单排序，当前手动").assertIsDisplayed()
        assertEquals(listOf("sort:MANUAL"), events)
    }

    @Test
    fun backExitsOrderingBeforeLeavingThePlaylistSegment() {
        show()
        enterOrder()
        ui.runOnIdle { ui.activity.onBackPressedDispatcher.onBackPressed() }
        ui.onNodeWithText("完成").assertDoesNotExist()
        ui.onNodeWithText("我创建的 · 3").assertIsDisplayed()
        assertEquals(listOf("sort:MANUAL"), events)
    }
}
