package com.markio520.cloudymusic.ui

import android.app.Application
import android.graphics.Bitmap
import android.graphics.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.*
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.CapsuleBottomBar
import com.markio520.cloudymusic.ui.components.LocalInstalledSources
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.screens.RecentPlaysScreen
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

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w320dp-h720dp-port-mdpi", fontScale = 1.4f)
class PolishMainTrackContrastTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose
    private val plain = TrackItem("local:1", "清晨", "演奏者甲", uri = "content://test/1")
    private val high = plain.copy(identityKey = "local:2", title = "树林", artist = "演奏者乙",
        uri = "content://test/2", format = "FLAC", sampleRateHz = 96_000)
    private val missing = TrackItem("src:1:x:3", "晚风", "演奏者丙", sourceId = "x", sourceKey = "3", rawSourceJson = "{}")
    private val records = listOf(plain, high, missing).mapIndexed { i, song -> song to 1_609_459_200_000L - i }
    private var night by mutableStateOf(true)

    private fun showHistory() {
        ui.setContent {
            CloudyMusicTheme(if (night) ThemePreference.DARK else ThemePreference.LIGHT) {
                CompositionLocalProvider(LocalInstalledSources provides emptySet()) {
                    RecentPlaysScreen(
                        recentItems = records, favoriteKeys = emptySet(), currentPlayingKey = null,
                        isPlaying = false, bottomContentPadding = 16.dp,
                        onBack = {}, onPlayTrack = { _, _ -> }, onPlayNext = {}, onToggleFavorite = {},
                        onAddToPlaylist = {}, onRemoveItem = {}, onClearAll = {}, onBatchPlayNext = {},
                        onBatchRemove = {}, onBatchAddToPlaylist = { _, _ -> },
                    )
                }
            }
        }
        ui.onNodeWithText(plain.title).assertIsDisplayed()
        ui.onNodeWithContentDescription("批量管理").performClick()
        ui.onNodeWithText(high.title).performClick()
        screen.settle()
    }

    private fun ink(label: String): Color {
        val result = mutableListOf<TextLayoutResult>()
        ui.onNodeWithText(label, useUnmergedTree = true).assertIsDisplayed()
            .performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(result) }
        return result.single().layoutInput.style.color
    }

    private fun background(label: String, tab: Boolean = false): Color {
        val row = ui.onNodeWithText(label, useUnmergedTree = tab).fetchSemanticsNode().boundsInRoot
        return ui.runOnIdle {
            val page = ui.activity.window.decorView
            val bitmap = Bitmap.createBitmap(page.width, page.height, Bitmap.Config.ARGB_8888)
            try {
                page.draw(Canvas(bitmap))
                // Use row padding or the space immediately left of the bottom tab label.
                val x = if (tab) row.left.toInt() - 4 else row.right.toInt() - 5
                Color(bitmap.getPixel(x, row.center.y.toInt()))
            } finally {
                bitmap.recycle()
            }
        }
    }

    @Test fun titleAndArtistReadAgainstTheDrawnGlassAndSelection() {
        showHistory()
        val ratios = mutableListOf<Double>()
        for (dark in listOf(true, false)) {
            ui.runOnIdle { night = dark }
            screen.settle()
            screen.shot(if (dark) "M-track-choice-320-dark-140" else "M-track-choice-320-light-140")
            for (track in listOf(plain, high)) {
                val surface = background(track.title)
                for (text in listOf(track.title, track.artist)) {
                    val ratio = contrastRatio(ink(text).compositeOver(surface), surface)
                    println("recent dark=$dark $text bg=$surface contrast=$ratio")
                    ratios += ratio
                }
            }
        }
        assertTrue(ratios.toString(), ratios.all { it >= 4.5 })
    }

    @Test fun wholeRowReportsCheckboxStateAndTogglesExactlyOnce() {
        showHistory()
        val checkbox = SemanticsMatcher.expectValue(SemanticsProperties.Role, Role.Checkbox)
        ui.onAllNodes(checkbox).assertCountEquals(records.size)
        val row = ui.onNode(hasText(plain.title) and checkbox)
        row.assertIsOff().assertHeightIsAtLeast(48.dp).performClick()
        row.assertIsOn()
        ui.onNodeWithText("已选 2 首").assertIsDisplayed()
        ui.onNode(hasText(high.title) and checkbox).assertIsOn().performTouchInput { click() }
        ui.onNodeWithText("已选 1 首").assertIsDisplayed()
    }

    @Test fun compactRowsRepeatTheNormalListBadgesAndKeepMissingSourceInformation() {
        showHistory()
        ui.onNodeWithText("LOCAL").assertDoesNotExist()
        ui.onNodeWithText("STD").assertDoesNotExist()
        ui.onNodeWithText("Hi-Res").assertIsDisplayed()
        ui.onNodeWithText("音源已移除").assertIsDisplayed()
        ui.onNodeWithContentDescription("退出批量选择").performClick()
        ui.onNodeWithText("音源已移除").assertIsDisplayed()
    }

    @Test fun activeTabUsesReadableTextAndKeepsItsSelection() {
        var selected by mutableStateOf(MainTab.HOME)
        ui.setContent {
            CloudyMusicTheme(if (night) ThemePreference.DARK else ThemePreference.LIGHT) {
                Column(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) {
                    CapsuleBottomBar(selected, { selected = it }, track = high, progress = { 0.4f })
                }
            }
        }
        val ratios = mutableListOf<Double>()
        for (dark in listOf(false, true)) {
            ui.runOnIdle { night = dark }
            for (label in listOf("首页", "音乐库", "搜索", "我的")) {
                ui.onNodeWithContentDescription("打开播放页").assertIsDisplayed()
                ui.onNodeWithText(label).performClick().assertIsSelected()
                val surface = background(label, tab = true)
                ratios += contrastRatio(ink(label).compositeOver(surface), surface)
            }
        }
        println("active navigation $ratios")
        assertTrue(ratios.all { it >= 4.5 })
    }

    @Test fun playingTitleReasonAndQualityStayLegibleOnThePlayingTint() {
        var material by mutableStateOf(SurfaceMaterial.LIQUID)
        var preset by mutableStateOf(AccentPreset.CLASSIC_RED)
        ui.setContent {
            CloudyMusicTheme(if (night) ThemePreference.DARK else ThemePreference.LIGHT, preset, material) {
                Column(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) {
                    TrackRow(high, isPlaying = true, isActuallyPlaying = false, isFavorite = false,
                        onClick = {}, onToggleFavorite = {}, recommendationReason = "近期新加入曲库")
                }
            }
        }
        val ratios = mutableListOf<Double>()
        for (dark in listOf(false, true)) for (finish in SurfaceMaterial.entries) for (accent in AccentPreset.entries) {
            ui.runOnIdle { night = dark; material = finish; preset = accent }
            if (finish == SurfaceMaterial.LIQUID && accent == AccentPreset.CLASSIC_RED) {
                screen.shot(if (dark) "M-track-badge-320-dark-140" else "M-track-badge-320-light-140")
            }
            val c = buildCloudyColors(dark, accent, finish)
            val surface = c.accent.copy(alpha = 0.07f).compositeOver(c.background)
            for (text in listOf(high.title, "新入库", "Hi-Res")) {
                ratios += contrastRatio(ink(text).compositeOver(surface), surface)
            }
            val selected = c.accentSoft.compositeOver(c.background)
            ratios += contrastRatio(ink("Hi-Res").compositeOver(selected), selected)
        }
        println("playing ratios n=${ratios.size} min=${ratios.minOrNull()} below=${ratios.count { it < 4.5 }}")
        assertTrue(ratios.all { it >= 4.5 })
    }
}
