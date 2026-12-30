package com.markio520.cloudymusic.ui

import androidx.compose.ui.test.onNodeWithContentDescription
import android.app.Application
import com.markio520.cloudymusic.ui.screens.SleepTimerSheet
import com.markio520.cloudymusic.ui.screens.DesktopLyricsScreen
import com.markio520.cloudymusic.playback.SleepTimerState
import com.markio520.cloudymusic.overlay.FloatingLyricsConfig
import androidx.compose.ui.test.isToggleable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.getValue
import android.appwidget.AppWidgetManager
import androidx.compose.ui.test.hasScrollAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToNode
import androidx.test.core.app.ApplicationProvider
import com.markio520.cloudymusic.model.TapSongMode
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.tapInserts
import com.markio520.cloudymusic.ui.screens.SettingsRow
import com.markio520.cloudymusic.ui.screens.SettingsScreen
import com.markio520.cloudymusic.ui.screens.WidgetPickerSheet
import com.markio520.cloudymusic.ui.screens.requestPinWidget
import com.markio520.cloudymusic.ui.screens.widgetChoices
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

/** 设置 as a way to 定时关闭 / 桌面歌词 / 小组件, and what a tap on a song does. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h800dp-xhdpi")
class QuickEntriesTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose

    @Test
    fun aTapKeepsTheQueueOnlyWhereTheSettingSaysSo() {
        assertFalse(tapInserts(TapSongMode.BY_CONTEXT, keepsQueue = false))
        assertTrue(tapInserts(TapSongMode.BY_CONTEXT, keepsQueue = true))
        assertTrue(tapInserts(TapSongMode.INSERT, keepsQueue = false))
        assertFalse(tapInserts(TapSongMode.REPLACE, keepsQueue = true))
        assertEquals(TapSongMode.BY_CONTEXT, TapSongMode.fromStorage(""))
        assertEquals(TapSongMode.INSERT, TapSongMode.fromStorage("INSERT"))
    }

    @Test
    fun settingsSearchFindsTheNewRows() {
        assertEquals(setOf(SettingsRow.SLEEP), SettingsRow.matching("定时"))
        assertEquals(setOf(SettingsRow.DESKTOP_LYRICS), SettingsRow.matching("桌面歌词"))
        assertEquals(setOf(SettingsRow.WIDGET), SettingsRow.matching("小组件"))
        assertEquals(setOf(SettingsRow.DESKTOP_LYRICS, SettingsRow.WIDGET), SettingsRow.matching("桌面"))
    }

    @Test
    fun settingsOpenTimerLyricsWidgetAndOfferThreeTapModes() {
        val done = mutableListOf<String>()
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                SettingsScreen(
                    ui = MainUiState(), onBack = {}, onSelectTheme = {}, onSelectAccent = {}, onSelectMaterial = {},
                    onOpenScenePicker = {}, onSelectStageStyle = {}, onToggleSwipeToSkip = {},
                    onSetTapSongMode = { done += it.name }, fadeOnPlayPause = true, onSetFadeOnPlayPause = {},
                    onOpenPrivateCloud = {},
                    onOpenSleepTimer = { done += "sleep" }, onOpenDesktopLyrics = { done += "lyrics" },
                    onAddWidget = { done += "widget" },
                )
            }
        }
        fun scrollTo(text: String) = compose.onNode(hasScrollAction()).performScrollToNode(hasText(text))
        compose.onNodeWithText("播放").performClick()
        screen.settle()
        scrollTo("单击歌曲时")
        compose.onNodeWithText("按场景").assertExists()
        compose.onNodeWithText("插播").performClick()
        compose.onNodeWithContentDescription("返回").performClick()
        screen.settle()
        scrollTo("桌面小组件")
        screen.shot("设置-快捷")
        compose.onNodeWithText("定时关闭").performClick()
        compose.onNodeWithText("桌面歌词").performClick()
        compose.onNodeWithText("桌面小组件").performClick()
        assertEquals(listOf("INSERT", "sleep", "lyrics", "widget"), done)
    }

    @Test
    fun theWidgetPickerAsksTheLauncherForTheChosenSize() {
        val context = ApplicationProvider.getApplicationContext<Application>()
        val launcher = shadowOf(AppWidgetManager.getInstance(context))
        launcher.setRequestPinAppWidgetSupported(false)
        assertFalse(requestPinWidget(context, widgetChoices[0].second))
        launcher.setRequestPinAppWidgetSupported(true)
        assertTrue(requestPinWidget(context, widgetChoices[0].second))
        var refused = false
        var closed = false
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) { WidgetPickerSheet({ closed = true }, { refused = true }) }
        }
        screen.settle()
        screen.shot("设置-小组件", ShadowDialog.getLatestDialog().window!!.decorView)
        compose.onNodeWithText("中 · 4×1").performClick()
        assertTrue(closed)
        assertFalse(refused)
    }

    @Test
    fun theDesktopLyricsPageAsksForThePermissionBeforeSwitchingOn() {
        var asked = false
        var saved: FloatingLyricsConfig? = null
        var allowed by mutableStateOf(false)
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                DesktopLyricsScreen(FloatingLyricsConfig(), allowed, { saved = it }, { asked = true }, {})
            }
        }
        screen.settle()
        compose.onAllNodes(isToggleable())[0].performClick()
        assertTrue(asked)
        assertEquals(null, saved)
        allowed = true
        screen.settle()
        compose.onAllNodes(isToggleable())[0].performClick()
        assertEquals(true, saved?.enabled)
    }

    @Test
    fun theTimerSheetStartsATimer() {
        var minutes = 0
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                SleepTimerSheet(SleepTimerState(), {}, { m, _ -> minutes = m }, {}, { _, _ -> }, {}, {}, {})
            }
        }
        screen.settle()
        screen.shot("设置-定时关闭", ShadowDialog.getLatestDialog().window!!.decorView)
        compose.onNodeWithText("30", substring = true).performClick()
        assertEquals(30, minutes)
    }
}
