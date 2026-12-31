package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.runtime.Composable
import androidx.compose.ui.test.*
import com.markio520.cloudymusic.data.audio.*
import com.markio520.cloudymusic.core.*
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.overlay.FloatingLyricsConfig
import com.markio520.cloudymusic.playback.AudioEffectState
import com.markio520.cloudymusic.playback.SleepTimerState
import com.markio520.cloudymusic.ui.screens.*
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog
import java.io.File

/** Current look of 设置 and its sub pages and sheets, synthetic data. Not part of the app. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h844dp-port-xhdpi")
class RefineB2SettingsShots {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose

    @get:Rule val outputDir = BeforeShotsDir()
    private val state = MainUiState(
        cloudDevice = CloudDevice("https://cloud.example.org", "synthetic", "family"),
    )

    private fun load() { repeat(5) { screen.settle(); Thread.sleep(120) } }
    private fun window() = ShadowDialog.getLatestDialog().window!!.decorView
    private fun content(block: @Composable () -> Unit) {
        ui.setContent { CloudyMusicTheme(ThemePreference.LIGHT) { block() } }
        load()
    }

    @Composable
    private fun Settings() = SettingsScreen(
        ui = state, onBack = {}, onSelectTheme = {}, onSelectAccent = {}, onSelectMaterial = {},
        onOpenScenePicker = {}, onSelectStageStyle = {}, onToggleSwipeToSkip = {}, onSetTapSongMode = {},
        fadeOnPlayPause = true, onSetFadeOnPlayPause = {}, onOpenPrivateCloud = {}, cacheBytes = 1_288_000_000L,
    )

    private fun tap(text: String) { ui.onAllNodesWithText(text).onLast().performClick(); load() }
    private fun settings(vararg path: String) { content { Settings() }; path.forEach { tap(it) } }
    private fun search(q: String) { content { Settings() }; ui.onNode(hasSetTextAction()).performTextInput(q); load() }

    @Test fun main() { settings(); screen.shot("set-main") }
    @Test fun appearance() { settings("外观"); screen.shot("set-appearance") }
    @Test fun playback() { settings("播放"); screen.shot("set-playback") }
    @Test fun advanced() {
        settings()
        ui.onNodeWithText("悬浮岛").assertIsDisplayed()
        ui.onNodeWithText("导出诊断").assertIsDisplayed()
        screen.shot("set-advanced")
    }
    @Test fun searchLyrics() { search("歌词"); screen.shot("set-search") }
    @Test fun searchSleep() { search("定时"); screen.shot("set-search-sleep") }
    @Test @Config(qualifiers = "zh-rCN-w390dp-h1400dp-port-xhdpi") fun tallAppearance() { settings("外观"); screen.shot("set-tall-appearance") }
    @Test @Config(qualifiers = "zh-rCN-w390dp-h1400dp-port-xhdpi") fun tallPlayback() { settings("播放"); screen.shot("set-tall-playback") }

    @Test fun stageMenu() { settings("播放", "播放页默认舞台"); screen.shot("set-stage", window()) }
    @Test fun qualitySheet() { search("音质"); tap("在线音质"); screen.shot("set-quality", window()) }
    @Test fun fontSizeSheet() { settings("外观", "字号"); screen.shot("set-fontsize", window()) }
    @Test fun fontSheet() { settings("外观", "字体"); screen.shot("set-font", window()) }
    @Test fun iconSheet() { settings("外观", "应用图标"); screen.shot("set-icon", window()) }
    @Test fun accentSheet() {
        settings("外观"); ui.onNodeWithContentDescription("自定义").performClick(); load(); screen.shot("set-accent", window())
    }
    @Test fun islandSheet() { settings("悬浮岛"); screen.shot("set-island", window()) }
    @Test fun sleepSheet() {
        content { Settings(); SleepTimerSheet(SleepTimerState(), {}, { _, _ -> }, {}, { _, _ -> }, {}, {}, {}) }
        screen.shot("set-sleep", window())
    }
    @Test fun widgetSheet() { content { Settings(); WidgetPickerSheet({}, {}) }; screen.shot("set-widget", window()) }

    @Composable
    private fun Audio() {
        Settings()
        val type = AudioOutputDeviceType.entries.first()
        ProAudioControlSheet(
            activeDeviceType = type, selectedDeviceProfile = DeviceAudioProfile.defaultFor(type),
            playbackConfig = AdvancedPlaybackConfig(), onDismiss = {}, onSelectDeviceProfile = {},
            onUpdateDeviceProfile = {}, onDisableDeviceEffects = {}, onResetDeviceProfile = {}, onUpdatePlaybackConfig = {},
            equalizer = { EqualizerContent(AudioEffectState(supported = true, bassBoostSupported = true, enabled = true), {}, {}, { _, _ -> }, {}, {}) },
        )
    }
    @Test fun audioEq() { content { Audio() }; screen.shot("set-audio-eq", window()) }
    @Test fun audioLoudness() { content { Audio() }; tap("响度"); screen.shot("set-audio-loudness", window()) }
    @Test fun audioPlayback() {
        content { Audio() }
        ui.onAllNodesWithText("播放").onLast().performClick(); load(); screen.shot("set-audio-playback", window())
    }

    @Test fun lyrics() { content { LyricsSettingsScreen(LyricsUserPrefs(), {}, {}, {}, {}, {}) }; screen.shot("set-lyrics") }
    @Test fun desktopLyrics() {
        content { DesktopLyricsScreen(FloatingLyricsConfig(enabled = true), true, {}, {}, {}) }; screen.shot("set-desk")
    }
    @Test @Config(qualifiers = "zh-rCN-w390dp-h1400dp-port-xhdpi") fun tallDesktopLyrics() {
        content { DesktopLyricsScreen(FloatingLyricsConfig(enabled = true), true, {}, {}, {}) }; screen.shot("set-tall-desk")
    }
    @Test fun about() {
        content { AboutScreen("1.0.0", UpdateUiState.Idle, {}, {}, {}, {}, {}, {}, {}, {}) }; screen.shot("set-about")
    }
}
