package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.*
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.data.LyricVersion
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.playback.SleepTimerMode
import com.markio520.cloudymusic.playback.SleepTimerState
import com.markio520.cloudymusic.playback.formatSleepTimerSummary
import com.markio520.cloudymusic.ui.player.LyricCardSheet
import com.markio520.cloudymusic.ui.player.PlayerMoreBottomSheet
import com.markio520.cloudymusic.ui.player.PlayerMoreSubPanel
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CoverPaletteExtractor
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
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi", fontScale = 1.4f)
class PolishPlayerSheetReadabilityTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose
    private val song = TrackItem("sheet", "样本歌曲", "演奏者", uri = "file:///fixture.wav")
    private val lines = List(6) { LyricLine(it * 1000L, (it + 1) * 1000L, "测试语句 ${it + 1}", timed = true) }
    private val summary = formatSleepTimerSummary(SleepTimerMode.DURATION, 43_200_000L, 0)
    private val timer = SleepTimerState(true, SleepTimerMode.DURATION, 43_200_000L, summaryText = summary)
    private val actions = mutableListOf<String>()
    private var dark = false

    private fun panel(which: PlayerMoreSubPanel) {
        var prefs by mutableStateOf(LyricsUserPrefs())
        ui.setContent {
            CloudyMusicTheme(if (dark) ThemePreference.DARK else ThemePreference.LIGHT) {
                PlayerMoreBottomSheet(
                    track = song, playback = PlaybackUiState(currentTrack = song, lyrics = lines, playbackSpeed = 1.5f),
                    sleepTimer = timer, lyricsPrefs = prefs, isDownloaded = false, initialPanel = which,
                    onDismiss = {}, onSelectPlayMode = {},
                    onStartSleepMinutes = { m, fade -> actions += "$m/$fade" },
                    onStartSleepAfterCurrent = { actions += "end/$it" },
                    onStartSleepAfterTracks = { n, fade -> actions += "tracks/$n/$fade" },
                    onToggleSleepFade = {}, onExtendSleepTimer = { actions += "extend" },
                    onCancelSleepTimer = { actions += "cancel" },
                    onSetSpeed = { s, _ -> actions += "speed/$s" }, onResetSpeed = { actions += "reset" },
                    onBindLocalLyrics = {}, onUnbindLocalLyrics = {}, onSetLyricFontScale = {},
                    onSetLyricDisplayMode = { actions += it.label }, onRefetchLyrics = { actions += "match" },
                    onCopyLyricsFeedback = {}, onOpenAudioEffects = {}, onDownloadTrack = {},
                    onUpdateLyricsPrefs = { prefs = it(prefs) }, onExportLyrics = { actions += "export" },
                    loadLyricVersions = { listOf(LyricVersion("样本版本", "内嵌", "text", false, false)) },
                    loadPickedLyrics = { "text" }, onPickLyrics = { actions += it },
                )
            }
        }
        screen.settle()
    }

    private fun shot(name: String) {
        screen.settle()
        screen.shot("B-sheet-$name", ShadowDialog.getLatestDialog().window!!.decorView)
    }

    private fun readable(label: String, tinted: Boolean = false) {
        val results = mutableListOf<TextLayoutResult>()
        val node = ui.onNodeWithText(label, useUnmergedTree = true).assertIsDisplayed()
        node.performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(results) }
        val layout = results.single()
        val bounds = node.fetchSemanticsNode().boundsInRoot
        val c = buildCloudyColors(dark)
        val card = c.surface.compositeOver(c.background)
        val bg = if (tinted) c.accent.copy(alpha = .12f).compositeOver(card) else card
        val ratio = contrastRatio(layout.layoutInput.style.color.compositeOver(bg), bg)
        println("$label lines=${layout.lineCount} visible=$bounds contrast=$ratio")
        assertEquals(label, 1, layout.lineCount)
        // Rounded paragraph widths can report overflow even when the final glyph fits.
        // Require the full visible UTF-16 range, its end glyph, and the actual line box.
        assertEquals(label, label.length, layout.getLineEnd(0, visibleEnd = true))
        assertFalse(label, layout.isLineEllipsized(0))
        val last = layout.getBoundingBox(label.lastIndex)
        assertTrue("$label last=$last bounds=$bounds", last.left >= -1f && last.right <= bounds.width + 1f)
        assertTrue(label, layout.getLineLeft(0) >= -1f && layout.getLineTop(0) >= -1f)
        assertTrue(label, layout.getLineBottom(0) <= bounds.height + 1f)
        assertTrue(label, layout.getLineRight(0) <= bounds.width + 1f)
        assertTrue("$label contrast=$ratio", ratio >= 4.5)
    }

    private fun action(label: String) = ui.onNodeWithText(label).performScrollTo()
        .assertIsDisplayed().assertWidthIsAtLeast(48.dp).assertHeightIsAtLeast(48.dp)

    private fun timerPanel(name: String) {
        panel(PlayerMoreSubPanel.SLEEP_TIMER)
        shot(name)
        readable(summary, true)
        readable("+10 分钟", true)
        readable("取消定时", true)
        val extend = action("+10 分钟")
        val cancel = action("取消定时")
        assertFalse(extend.fetchSemanticsNode().boundsInRoot.overlaps(cancel.fetchSemanticsNode().boundsInRoot))
        extend.performTouchInput { click() }
        cancel.performTouchInput { click() }
        action("90 分钟").performTouchInput { click() }
        action("播完当前歌曲后停止").performClick()
        ui.onAllNodesWithText("开始").onFirst().performScrollTo().assertHeightIsAtLeast(48.dp).performClick()
        assertEquals(listOf("extend", "cancel", "90/true", "end/true", "tracks/3/true"), actions)
    }

    @Test fun activeTimerPortrait() = timerPanel("timer-320-light-140")

    @Test
    @Config(qualifiers = "zh-rCN-w640dp-h320dp-land-mdpi", fontScale = 1.4f)
    fun activeTimerLandscape() {
        dark = true
        timerPanel("timer-640x320-dark-140")
    }

    @Test fun selectedVersionAndSearch() {
        panel(PlayerMoreSubPanel.LYRIC_VERSIONS)
        shot("versions-320-light-140")
        readable("样本版本")
        readable("搜索")
        action("搜索").performClick()
        action("恢复默认歌词").performClick()
        assertEquals(listOf(""), actions)
    }

    @Test fun lyricControlsAndBottomActions() {
        panel(PlayerMoreSubPanel.LYRICS)
        shot("lyrics-320-light-140")
        action("本曲").performClick()
        ui.onNodeWithText("导出为 .lrc").performScrollTo()
        shot("lyrics-bottom-320-light-140")
        readable("导出为 .lrc")
        action("导出为 .lrc").performClick()
        action("重新匹配").performClick()
        action("显示").performClick()
        action("原文").performClick()
        ui.onNodeWithContentDescription("歌词颜色：浅蓝").performScrollTo().assertHeightIsAtLeast(48.dp)
            .assertWidthIsAtLeast(48.dp).performClick().assertIsSelected()
        assertEquals(listOf("export", "match", "原文"), actions)
    }

    @Test fun speedCanBeResetAndPresetsStayReachable() {
        panel(PlayerMoreSubPanel.SPEED)
        shot("speed-320-light-140")
        readable("恢复 1.0×")
        action("恢复 1.0×").performClick()
        action("2.0×").performClick()
        assertEquals(listOf("reset", "speed/2.0"), actions)
    }

    private fun card(name: String) {
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                LyricCardSheet(song, lines, 0, LyricDisplayMode.ORIGINAL, CoverPaletteExtractor.fallbackFor("card"),
                    onFailed = { actions += "failed" }, onDismiss = {})
            }
        }
        ui.waitUntil(5_000) { ui.onAllNodesWithContentDescription("卡片预览").fetchSemanticsNodes().size == 1 }
        shot(name)
        ui.onNodeWithText(lines.first().text).assertIsDisplayed().assertHeightIsAtLeast(48.dp)
        readable("分享")
        ui.onNodeWithText("分享").assertIsEnabled().assertHeightIsAtLeast(48.dp)
        ui.onNodeWithText(lines.first().text).assertIsOn().performTouchInput { click() }
        // The only selected line must stay selected.
        ui.onNodeWithText(lines.first().text).assertIsOn()
        ui.onNodeWithText("分享").assertIsEnabled()
        ui.onNodeWithText(lines.last().text).let {
            ui.onNode(hasScrollToIndexAction()).performScrollToIndex(lines.lastIndex)
            it.assertIsDisplayed().performClick().assertIsOn()
        }
        ui.waitUntil(5_000) { ui.onAllNodesWithContentDescription("卡片预览").fetchSemanticsNodes().size == 1 }
        ui.onNodeWithText("分享").assertIsEnabled()
        assertTrue(actions.isEmpty())
    }

    @Test fun lyricCardShareAndSelection() = card("card-320-light-140")

    @Test
    @Config(qualifiers = "zh-rCN-w640dp-h320dp-land-mdpi", fontScale = 1.4f)
    fun lyricCardLandscapeReachesLastLine() = card("card-640x320-light-140")
}
