package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.*
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.SearchScope
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.playback.QueueUndo
import com.markio520.cloudymusic.ui.player.EnhancedQueueSheet
import com.markio520.cloudymusic.ui.screens.SearchScreen
import com.markio520.cloudymusic.ui.screens.validSourceSubscription
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.buildCloudyColors
import com.markio520.cloudymusic.ui.theme.contrastRatio
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w320dp-h720dp-port-mdpi", fontScale = 1.4f)
class PolishMainQueueSearchTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose
    private val tracks = listOf("晨风", "海风", "晚风", "山风").mapIndexed { i, name ->
        TrackItem("local:$i", name, "演奏者$i", uri = "content://fixture/$i",
            lyricsText = if (i == 0) "风向标 01" else "", durationMs = 90_000L)
    }
    private val current = tracks.first()

    private fun layout(label: String): TextLayoutResult {
        val results = mutableListOf<TextLayoutResult>()
        ui.onAllNodesWithText(label, useUnmergedTree = true).onLast().assertIsDisplayed()
            .performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(results) }
        return results.single()
    }

    private fun ratio(ink: Color, background: Color) = contrastRatio(ink.compositeOver(background), background)

    @Test fun sourceAddressChecksSyntaxLocallyAndPreservesLoopbackSupport() {
        listOf("https://example.invalid/pack", "http://127.0.0.1:8080/test", "http://[::1]/pack").forEach {
            assertTrue(it, validSourceSubscription(it))
        }
        listOf(
            "https://", "http://example.invalid/pack", "https://name@example.invalid/pack",
            "https://example.invalid:99999/pack", "https://example.invalid/pack?k=v",
            "https://example.invalid/test#id", "https://example.invalid/../pack", "file:///pack",
        ).forEach { assertFalse(it, validSourceSubscription(it)) }
    }

    @Test fun typingAndChoosingSuggestionsStayLocalAndFiltersStackUntilDone() {
        var state by mutableStateOf(MainUiState(libraryReady = true, searchHistory = listOf("风铃")))
        val context = DiscoveryContext(tracks)
        var submits = 0
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                SearchScreen(
                    state, null, false, 0.dp, null, { state = state.copy(searchQuery = it) },
                    { state = state.copy(searchScope = it) }, { submits++ }, {}, {},
                    { _, _ -> }, { _, _ -> }, {}, {}, {}, {}, discoveryContext = context,
                )
            }
        }
        ui.onNode(hasSetTextAction()).performTextInput("风")
        ui.onNodeWithText("风铃").performClick()
        assertEquals("风铃", state.searchQuery)
        // 稿：范围在标题行，漏斗只管排序/音质/来源；音质单选，来源仍可多选。
        ui.onNodeWithContentDescription("搜索范围：全部").assertIsDisplayed()
        ui.onNodeWithContentDescription("筛选：排序与音质").performClick()
        // 「本地」在标题行和面板里各有一个，面板在后面的窗口。
        fun option(name: String) = ui.onAllNodesWithText(name).onLast()
        listOf("Hi-Res", "无损 SQ+", "本地", "已下载").forEach { option(it).performScrollTo().performClick() }
        listOf("无损 SQ+", "本地", "已下载").forEach { option(it).assertIsSelected() }
        option("Hi-Res").assertIsNotSelected()
        ui.onNodeWithText("完成").performClick()
        ui.onNodeWithText("来源 · 可多选").assertDoesNotExist()
        assertEquals(0, submits)
    }

    @Test fun queueTitleAndUndoRemainReadableAndUndoOnlyOnce() {
        var night by mutableStateOf(false)
        var undo by mutableStateOf<QueueUndo?>(null)
        var calls = 0
        ui.setContent {
            CloudyMusicTheme(if (night) ThemePreference.DARK else ThemePreference.LIGHT) {
                val state = PlaybackUiState(currentTrack = current, queue = tracks, currentIndex = 0,
                    queueTotalDurationMs = 360_000L, queueUndo = undo)
                EnhancedQueueSheet(state, {}, {}, {}, { _, _ -> }, {}, {}, {}, {}, { calls++ }, {})
            }
        }
        screen.settle()
        ui.runOnIdle { undo = QueueUndo("已移除 1 首", 11L) }
        val ratios = mutableListOf<Double>()
        for (dark in listOf(false, true)) {
            ui.runOnIdle { night = dark }
            screen.settle()
            screen.shot(if (dark) "M-queue-text-320-dark-140" else "M-queue-text-320-light-140",
                ShadowDialog.getLatestDialog().window!!.decorView)
            val c = buildCloudyColors(dark)
            val sheet = c.surface.compositeOver(c.background)
            ratios += ratio(layout(current.title).layoutInput.style.color, sheet)
            ratios += ratio(layout("撤销").layoutInput.style.color, c.hoverVeil.compositeOver(sheet))
        }
        println("queue title/undo light/dark $ratios")
        ui.onNodeWithText("撤销").assertHeightIsAtLeast(48.dp).performTouchInput { click() }
        assertEquals(1, calls)
        assertTrue(ratios.toString(), ratios.all { it >= 4.5 })
    }

    private fun showSearch(onChange: (String) -> Unit = {}) {
        val context = DiscoveryContext(tracks)
        val state = MainUiState(libraryReady = true, localTracks = tracks, searchQuery = "风",
            searchScope = SearchScope.LOCAL, submitted = true)
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) {
                    SearchScreen(state, current.identityKey, false, 0.dp, {}, onChange, {}, {}, {}, {},
                        { _, _ -> }, { _, _ -> }, {}, {}, {}, {}, discoveryContext = context)
                }
            }
        }
        ui.waitUntil(10_000) { ui.onAllNodesWithText("歌词：风向标 01").fetchSemanticsNodes().isNotEmpty() }
        screen.settle()
    }

    // 稿去掉了「不会向在线音源发送」横幅：本地范围靠标题行的选中项表明，且没有「搜在线」。
    @Test fun localScopeIsShownOnTheTitleRowWithoutEllipsisOrOnlineAction() {
        showSearch()
        ui.onNodeWithText("搜在线").assertDoesNotExist()
        ui.onNodeWithText("不会向在线音源发送", substring = true).assertDoesNotExist()
        listOf("搜索", "全部", "本地", "在线").forEach { label ->
            val result = layout(label)
            assertEquals(label, 1, result.lineCount)
            assertFalse(label, result.isLineEllipsized(0))
            assertEquals(label, label.length, result.getLineEnd(0, visibleEnd = true))
        }
        val parts = listOf(ui.onNodeWithText("搜索"), ui.onNodeWithContentDescription("搜索范围：全部"),
            ui.onNodeWithContentDescription("搜索范围：本地"), ui.onNodeWithContentDescription("搜索范围：在线"),
            ui.onNodeWithContentDescription("筛选：排序与音质")).map { it.assertIsDisplayed().fetchSemanticsNode().boundsInRoot }
        assertTrue(parts.toString(), parts.zipWithNext().all { (a, b) -> a.right <= b.left })
        assertTrue(parts.toString(), parts.last().right <= ui.onRoot().fetchSemanticsNode().boundsInRoot.right)
    }

    @Test fun historyClearDoesNotTriggerTheFirstQuery() {
        val actions = mutableListOf<String>()
        val state = MainUiState(libraryReady = true, searchHistory = listOf("风", "晨"))
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                SearchScreen(state, null, false, 0.dp, {}, { actions += it }, {}, {},
                    { actions += "clear" }, { actions += "remove" }, { _, _ -> }, { _, _ -> }, {}, {}, {}, {},
                    discoveryContext = DiscoveryContext(emptyList()))
            }
        }
        screen.settle()
        // 稿：单条删除要先点「编辑」。
        ui.onNodeWithContentDescription("删除搜索记录「风」").assertDoesNotExist()
        ui.onNodeWithText("编辑").performClick()
        screen.settle()
        screen.shot("M-search-history-320-light-140")
        val clear = ui.onNodeWithText("清空")
        val first = ui.onNodeWithContentDescription("删除搜索记录「风」")
        val area = clear.fetchSemanticsNode().boundsInRoot
        println("history clear=$area")
        assertTrue(area.bottom <= first.fetchSemanticsNode().boundsInRoot.top)
        clear.assertHeightIsAtLeast(48.dp).assertWidthIsAtLeast(48.dp).performTouchInput { click() }
        assertEquals(listOf("clear"), actions)
    }

    @Test fun scopeMatchedCharactersAndLyricSnippetUseReadableInk() {
        showSearch()
        screen.shot("M-search-text-320-light-140")
        val c = buildCloudyColors(false)
        val hit = layout(current.title).layoutInput
        val span = hit.text.spanStyles.single { it.start == 1 && it.end == 2 }
        val ratios = listOf(
            ratio(layout("本地").layoutInput.style.color, c.background),
            ratio(hit.style.color, c.background),
            ratio(span.item.color, c.background),
            ratio(layout("歌词：风向标 01").layoutInput.style.color, c.background),
        )
        println("search scope/title/match/snippet $ratios")
        assertTrue(ratios.toString(), ratios.all { it >= 4.5 })
    }

    @Test fun expandingResultsAndUsingASuggestionHaveSeparateTouchAreas() {
        val changes = mutableListOf<String>()
        showSearch { changes += it }
        val more = ui.onNodeWithText("展开")
        val suggestion = ui.onAllNodesWithText(current.title).onFirst()
        val first = suggestion.fetchSemanticsNode().boundsInRoot
        val second = more.fetchSemanticsNode().boundsInRoot
        println("suggestion=$first expand=$second")
        assertTrue(first.bottom <= second.top)
        more.assertHeightIsAtLeast(48.dp).performTouchInput { click() }
        ui.onNodeWithText("展开").assertDoesNotExist()
        assertTrue(changes.isEmpty())
        suggestion.assertHeightIsAtLeast(48.dp).assertWidthIsAtLeast(48.dp).performTouchInput { click() }
        assertEquals(listOf(current.title), changes)
    }

    @Test fun smallTextColorCoversCustomAndArtworkColorsOnActualSheetSurfaces() {
        val samples = listOf(Color(0xff10d4bd), Color(0xff764aff), Color(0xffe68f39), Color(0xff777777))
        val ratios = mutableListOf<Double>()
        for (dark in listOf(false, true)) for (material in SurfaceMaterial.entries) {
            for (preset in listOf(AccentPreset.COVER, AccentPreset.CUSTOM)) for (color in samples) {
                val c = buildCloudyColors(dark, preset, material, color, color, color)
                val sheet = c.surface.compositeOver(c.background)
                for (base in listOf(sheet, c.hoverVeil.compositeOver(sheet), c.accentSoft.compositeOver(c.background))) {
                    ratios += ratio(c.accentInk, base)
                }
            }
        }
        println("artwork and custom n=${ratios.size} min=${ratios.minOrNull()} below=${ratios.count { it < 4.5 }}")
        assertTrue(ratios.toString(), ratios.all { it >= 4.5 })
    }
}
