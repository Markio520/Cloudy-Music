package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithText
import com.markio520.cloudymusic.data.recommend.RecommendationPreferences
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi", fontScale = 1.4f)
class PolishPlayerLabelTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules

    @Test
    fun reasonSitsRightOfTheTitleUntilExactlySevenDays() {
        val expiry = 1_798_000_000_000L
        val song = TrackItem(
            "sample", "长标题与高解析音质不可挤掉推荐理由", "合成演奏者", album = "示例专辑",
            uri = "file:///sample.flac", format = "FLAC", sampleRateHz = 96_000, addedAt = expiry - 7 * 86_400_000L,
        )
        fun reason(now: Long) = stableDaily(
            listOf(song), emptySet(), emptyMap(), RecommendationPreferences(personalizedEnabled = false),
            "2026-12-23", nowMs = now,
        ).single().reason
        var label by mutableStateOf(reason(expiry - 1))
        screen.compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                Column(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) {
                    TrackRow(song, false, isFavorite = false, onClick = {}, onToggleFavorite = {}, onMoreClick = {}, recommendationReason = label)
                }
            }
        }
        screen.settle()
        screen.shot("B-reason-320-light-140")
        fun bounds(text: String) = screen.compose.onNodeWithText(text, useUnmergedTree = true)
            .assertIsDisplayed().fetchSemanticsNode().boundsInRoot
        val title = bounds(song.title)
        val badge = bounds("新入库")
        val quality = bounds("Hi-Res")
        assertTrue(title.width > 0f && badge.left >= title.right && badge.center.y in title.top..title.bottom)
        assertTrue(quality.top >= title.bottom)
        label = reason(expiry)
        screen.settle()
        screen.shot("B-reason-expired-320-light-140")
        screen.compose.onNodeWithText("新入库", useUnmergedTree = true).assertDoesNotExist()
        bounds("精选")
    }
}
