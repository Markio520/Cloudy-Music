package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.runtime.Composable
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.*
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.data.audio.*
import com.markio520.cloudymusic.core.*
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.overlay.FloatingLyricsConfig
import com.markio520.cloudymusic.playback.AudioEffectState
import com.markio520.cloudymusic.playback.SleepTimerState
import com.markio520.cloudymusic.ui.screens.*
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog
import java.io.File

/** The 设置 pages and sheets as implemented (batch 2 design), synthetic data. Not part of the app. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h844dp-port-xhdpi")
class RefineAfterSettingsShots {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose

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
    private fun Settings(onQuality: (AudioQualityPreference) -> Unit = {}) = SettingsScreen(
        ui = state, onBack = {}, onSelectTheme = {}, onSelectAccent = {}, onSelectMaterial = {},
        onOpenScenePicker = {}, onSelectStageStyle = {}, onToggleSwipeToSkip = {}, onSetTapSongMode = {},
        fadeOnPlayPause = true, onSetFadeOnPlayPause = {}, onOpenPrivateCloud = {}, cacheBytes = 1_288_000_000L, onSetAudioQuality = onQuality,
    )

    private fun tap(text: String) { ui.onAllNodesWithText(text).onLast().performClick(); load() }
    private fun settings(vararg path: String) { content { Settings() }; path.forEach { tap(it) } }
    private fun search(q: String) { content { Settings() }; ui.onNode(hasSetTextAction()).performTextInput(q); load() }

    @Test fun main() {
        settings()
        for (row in listOf("悬浮岛", "导出诊断", "关于")) ui.onNodeWithText(row).assertIsDisplayed()
        ui.onNodeWithText("高级与诊断").assertDoesNotExist()
        screen.shot("set-main")
    }
    @Test fun appearance() {
        settings("外观")
        // Two even rows of five.
        val at = AccentPreset.entries.map { ui.onNodeWithContentDescription(it.label).fetchSemanticsNode().boundsInRoot }
        assertEquals(listOf(5, 5), at.groupBy { it.top }.values.map { it.size })
        assertEquals(at.take(5).map { it.left }, at.drop(5).map { it.left })
        screen.shot("set-appearance")
    }
    @Test fun playback() {
        var picked: AudioQualityPreference? = null
        content { Settings { picked = it } }
        tap("播放")
        screen.shot("set-playback")
        tap("在线音质")
        screen.shot("set-quality", window())
        tap("Hi-Res 优先")
        assertEquals(AudioQualityPreference.HIRES_FIRST, picked)
    }
    @Test fun stageMenu() {
        settings("播放", "播放页默认舞台")
        ui.onAllNodesWithText("播放页默认舞台").assertCountEquals(2)
        ui.onNodeWithText("播放页样式").assertDoesNotExist()
        screen.shot("set-stage", window())
    }
    @Test fun islandSheet() {
        settings("悬浮岛")
        ui.onNodeWithText("通知设置").assertExists()
        ui.onNodeWithText("悬浮岛由系统绘制", substring = true).assertDoesNotExist()
        screen.shot("set-island", window())
    }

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
    private fun tab(text: String) = ui.onNode(hasText(text) and SemanticsMatcher.expectValue(SemanticsProperties.Role, Role.Tab))

    @Test fun audioEq() {
        content { Audio() }
        tab("均衡器").assertIsSelected()
        screen.shot("set-audio-eq", window())
    }
    @Test fun audioLoudness() {
        content { Audio() }
        tab("响度").performClick(); load()
        tab("响度").assertIsSelected()
        screen.shot("set-audio-loudness", window())
    }
    @Test fun audioPlayback() {
        content { Audio() }
        tab("播放").performClick(); load()
        tab("播放").assertIsSelected()
        screen.shot("set-audio-playback", window())
    }
    @Test @Config(qualifiers = "zh-rCN-w360dp-h800dp-port-xhdpi", fontScale = 1.3f) fun audioLargeType() {
        content { Audio() }
        for (name in listOf("均衡器", "响度", "播放")) tab(name).assertIsDisplayed()
        screen.shot("set-audio-large", window())
    }

    @Test fun lyrics() {
        content { LyricsSettingsScreen(LyricsUserPrefs(), {}, {}, {}, {}, {}) }
        ui.onNodeWithText("播放页歌词").assertIsDisplayed()
        ui.onNodeWithText("时间偏移", substring = true).assertDoesNotExist()
        screen.shot("set-lyrics")
    }
    @Test fun desktopLyrics() {
        content { DesktopLyricsScreen(FloatingLyricsConfig(enabled = true), true, {}, {}, {}) }
        ui.onAllNodesWithText("样式").assertCountEquals(1)
        screen.shot("set-desk")
    }
}
