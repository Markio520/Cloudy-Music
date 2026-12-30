package com.markio520.cloudymusic.ui

import androidx.compose.ui.test.onNodeWithContentDescription
import org.robolectric.shadows.ShadowDialog
import com.markio520.cloudymusic.ui.screens.ProAudioControlSheet
import com.markio520.cloudymusic.ui.screens.EqualizerContent
import com.markio520.cloudymusic.playback.AudioEffectState
import com.markio520.cloudymusic.data.audio.DeviceAudioProfile
import com.markio520.cloudymusic.data.audio.AudioOutputDeviceType
import com.markio520.cloudymusic.data.audio.AdvancedPlaybackConfig
import androidx.compose.ui.test.performScrollTo
import androidx.activity.ComponentDialog
import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import androidx.compose.ui.test.hasScrollAction
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.StateRestorationTester
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.height
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.CapsuleBottomBar
import com.markio520.cloudymusic.ui.components.FloatingMiniPlayer
import com.markio520.cloudymusic.ui.screens.AboutScreen
import com.markio520.cloudymusic.ui.screens.SettingsScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "w400dp-h860dp-xhdpi")
class ShellPagesTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose

    private var opened = ""

    @Composable
    private fun Settings() = CloudyMusicTheme(ThemePreference.LIGHT) {
        SettingsScreen(
            ui = MainUiState(), onBack = {}, onSelectTheme = {}, onSelectAccent = {}, onSelectMaterial = {},
            onOpenScenePicker = { opened = "场景" }, onSelectStageStyle = {}, onToggleSwipeToSkip = {}, onSetTapSongMode = { opened = "点歌 $it" },
            fadeOnPlayPause = true, onSetFadeOnPlayPause = { opened = "淡入淡出 $it" }, onOpenPrivateCloud = {},
            onExportDiagnostics = { opened = "诊断" },
        )
    }

    private fun scrollTo(text: String) = compose.onNode(hasScrollAction()).performScrollToNode(hasText(text))

    /** The one audio panel both Settings and the player open: loudness and the equalizer of one output. */
    @Test
    fun oneAudioPanelHoldsLoudnessAndEqualizer() {
        var disabled: AudioOutputDeviceType? = null
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                ProAudioControlSheet(
                    activeDeviceType = AudioOutputDeviceType.SPEAKER,
                    selectedDeviceProfile = DeviceAudioProfile.defaultFor(AudioOutputDeviceType.SPEAKER),
                    playbackConfig = AdvancedPlaybackConfig(), onDismiss = {}, onSelectDeviceProfile = {},
                    onUpdateDeviceProfile = {}, onDisableDeviceEffects = { disabled = it }, onResetDeviceProfile = {},
                    onUpdatePlaybackConfig = {},
                    equalizer = {
                        EqualizerContent(AudioEffectState(supported = true, bassBoostSupported = true, enabled = true), {}, {}, { _, _ -> }, {}, {})
                    },
                )
            }
        }
        screen.settle()
        screen.shot("音效面板", (ShadowDialog.getLatestDialog() as ComponentDialog).window!!.decorView)
        compose.onNodeWithText("预设").assertExists()
        compose.onNodeWithText("响度").performClick()
        compose.onNodeWithText("响度平衡").assertExists()
        compose.onNodeWithText("一键关闭音效").performScrollTo().performClick()
        assertEquals(AudioOutputDeviceType.SPEAKER, disabled)
    }

    @Test
    fun settingsOpenTheSceneAndFade() {
        compose.setContent { Settings() }
        screen.shot("设置-上")
        compose.onNodeWithText("外观").performClick()
        screen.settle()
        compose.onNodeWithText("场景").performClick()
        assertEquals("场景", opened)
        compose.onNodeWithContentDescription("返回").performClick()
        screen.settle()
        compose.onNodeWithText("播放").performClick()
        screen.settle()
        scrollTo("播放暂停淡入淡出")
        compose.onNodeWithText("播放暂停淡入淡出").performClick()
        assertEquals("淡入淡出 false", opened)
        compose.onNodeWithContentDescription("返回").performClick()
        screen.settle()
        scrollTo("高级与诊断")
        compose.onNodeWithText("导出诊断").assertDoesNotExist()
        compose.onNodeWithText("高级与诊断").performClick()
        screen.settle()
        compose.onNodeWithText("悬浮岛").assertIsDisplayed()
        compose.onNodeWithText("导出诊断").assertIsDisplayed()
        screen.shot("设置-下")
        compose.onNodeWithText("导出诊断").performClick()
        assertEquals("诊断", opened)
    }

    @Test
    fun settingsSearchSurvivesARestartAndShowsOnlyTheRow() {
        val restart = StateRestorationTester(compose)
        restart.setContent { Settings() }
        compose.onNode(hasSetTextAction()).performTextInput("换场景")
        restart.emulateSavedInstanceStateRestore()
        compose.onNodeWithText("场景").assertIsDisplayed()
        compose.onNodeWithText("材质").assertDoesNotExist()
        screen.shot("设置-搜换场景")
    }

    @Test
    fun backFromASettingSearchClearsTheFilterFirst() {
        compose.setContent { Settings() }
        compose.onNode(hasSetTextAction()).performTextInput("换场景")
        compose.onNodeWithText("私人云").assertDoesNotExist()
        compose.runOnUiThread { compose.activity.onBackPressedDispatcher.onBackPressed() }
        screen.settle()
        compose.onNodeWithText("外观").assertIsDisplayed()
        compose.onNodeWithText("材质").assertDoesNotExist()
        compose.onNodeWithText("私人云").assertDoesNotExist()
        compose.onNode(hasSetTextAction()).performTextInput("配对")
        compose.onNodeWithText("私人云").assertIsDisplayed()
    }

    @Test
    fun aboutShowsTheOfficialIcon() {
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                AboutScreen("1.0.0", UpdateUiState.UpToDate, {}, {}, {}, {}, {}, {}, {}, {})
            }
        }
        screen.shot("关于")
        compose.onNodeWithText("已是最新版本").assertIsDisplayed()
    }

    @Test
    @Config(qualifiers = "w360dp-h800dp-xhdpi")
    fun barsGrowWithTheLargestFont() {
        val track = TrackItem(identityKey = "k", title = "晴天", artist = "周杰伦", album = "", uri = "")
        var bar by mutableStateOf(true)
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                CompositionLocalProvider(LocalDensity provides Density(LocalDensity.current.density, 2f)) {
                    Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) {
                        if (bar) CapsuleBottomBar(MainTab.HOME, {}, Modifier.align(Alignment.BottomCenter), track = track)
                        else FloatingMiniPlayer(track, false, { 0.3f }, {}, {}, {}, {}, Modifier.align(Alignment.BottomCenter))
                    }
                }
            }
        }
        screen.shot("大字-底栏")
        val label = compose.onNodeWithText("音乐库", useUnmergedTree = true).getUnclippedBoundsInRoot()
        assertTrue("$label", label.height >= 27.dp)
        val layouts = mutableListOf<TextLayoutResult>()
        compose.onNodeWithText("音乐库", useUnmergedTree = true)
            .performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(layouts) }
        assertEquals(1, layouts.single().lineCount)
        val layout = layouts.single()
        assertTrue("音乐库 clipped at 360dp / 2x: $layout", !layout.hasVisualOverflow && !layout.isLineEllipsized(0))
        bar = false
        screen.settle()
        screen.shot("大字-迷你条")
        val title = compose.onNodeWithText("晴天", useUnmergedTree = true).getUnclippedBoundsInRoot()
        val artist = compose.onNodeWithText("周杰伦", useUnmergedTree = true).getUnclippedBoundsInRoot()
        assertTrue("$title $artist", title.height >= 30.dp && artist.top >= title.bottom - 1.dp)
    }

    @Test
    @Config(fontScale = 2f)
    fun settingsStayReadableWithTheLargestFont() {
        compose.setContent { Settings() }
        screen.shot("大字-设置")
        compose.onNodeWithText("外观").performClick()
        screen.settle()
        scrollTo("场景")
        compose.onNodeWithText("场景").assertExists()
    }
}
