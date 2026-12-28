package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.*
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.components.*
import com.markio520.cloudymusic.ui.player.NowPlayingScreen
import com.markio520.cloudymusic.ui.screens.ConsentDialog
import com.markio520.cloudymusic.ui.screens.ConsentStep
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CoverPaletteExtractor
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

/** Unchanged inputs for the public baseline and candidate. Each shot precedes the regression assertions. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi", fontScale = 1.4f)
class PolishMainMatrixTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose

    private fun readable(label: String, lines: Int) {
        val data = mutableListOf<TextLayoutResult>()
        val child = ui.onNodeWithText(label, useUnmergedTree = true).assertIsDisplayed()
        child.performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(data) }
        val bounds = child.fetchSemanticsNode().boundsInRoot
        val layout = data.single()
        val info = "$label ${layout.lineCount} lines in $bounds"
        assertTrue(info, layout.lineCount <= lines)
        assertEquals(info, label.length, layout.getLineEnd(layout.lineCount - 1, visibleEnd = true))
        for (i in 0 until layout.lineCount) {
            assertFalse(info, layout.isLineEllipsized(i))
            assertTrue(info, layout.getLineLeft(i) >= -1 && layout.getLineRight(i) <= bounds.width + 1)
            assertTrue(info, layout.getLineBottom(i) <= bounds.height + 1)
        }
    }

    @Test fun largeQueueCountStillAllowsExitAndInvert() {
        val events = mutableListOf<String>()
        ui.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                val c = CloudyTheme.colors
                Box(Modifier.fillMaxSize().background(c.background)) {
                    Column {
                        PageTopBar({ events += "back" })
                        PageTitle("本地音乐")
                        GroupHeader("音乐库")
                        GroupCard {
                            GroupRow(
                                "本地与扫描", value = "12 个文件夹", onClick = { events += "scan" },
                                leading = { IconTile(CloudyIcons.Clock, c.accent) },
                            )
                            GroupRow("下载与缓存", value = "1,024 首已下载", divider = true, onClick = {})
                            GroupRow("播放", value = "顺序", divider = true, onClick = {})
                        }
                        GroupNote("从曲库移除后，原文件仍保留在设备上。")
                    }
                    BatchActionBar(
                        selectedCount = 99_999, totalVisibleCount = 100_000, onToggleSelectAll = {},
                        onExit = { events += "exit" }, onPlayNext = { events += "next" }, onAppendToQueue = {},
                        onAddToPlaylist = {}, onFavorite = {}, onInvert = { events += "invert" },
                        onRemove = {}, modifier = Modifier.align(Alignment.BottomCenter).padding(12.dp),
                    )
                }
            }
        }
        screen.shot("M-batch-320-dark-140")
        readable("本地与扫描", 1)
        readable("12 个文件夹", 1)
        readable("1,024 首已下载", 1)
        readable("已选 99999 / 100000 首", 2)
        ui.onNodeWithContentDescription("返回").assertWidthIsAtLeast(48.dp).assertHeightIsAtLeast(48.dp).performClick()
        ui.onNodeWithText("本地与扫描").performClick()
        ui.onNodeWithText("反选").assertIsDisplayed().performClick()
        ui.onNodeWithText("下一首").assertHeightIsAtLeast(48.dp).performClick()
        ui.onNodeWithContentDescription("退出批量选择").assertIsDisplayed().assertWidthIsAtLeast(48.dp).performClick()
        assertEquals(listOf("back", "scan", "invert", "next", "exit"), events)
    }

    @Test
    @Config(qualifiers = "zh-rCN-w640dp-h320dp-land-mdpi", fontScale = 1.4f)
    fun declineAndReturnInLandscape() {
        var step by mutableStateOf(ConsentStep.WELCOME)
        var accepted = 0
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                ConsentDialog(step, { accepted++ }, { step = ConsentStep.REQUIRED }, {}, { step = ConsentStep.WELCOME }, {}, {})
            }
        }
        screen.settle()
        screen.shot("M-welcome-640x320-light-140", ShadowDialog.getLatestDialog().window!!.decorView)
        ui.onNodeWithText("不同意").performClick()
        screen.shot("M-declined-640x320-light-140", ShadowDialog.getLatestDialog().window!!.decorView)
        assertEquals(0, accepted)
        ui.onNodeWithText("返回查看").assertIsDisplayed().performClick()
        ui.onNodeWithText("同意并继续").assertIsDisplayed().assertHeightIsAtLeast(48.dp).performClick()
        assertEquals(1, accepted)
    }

    private fun player(name: String, theme: ThemePreference, stage: PlayerStageStyle) {
        val track = TrackItem("ui-probe", "云隙 · 合成录音 — A long title for a two-language preview", "合成演奏组", uri = "file:///sample.wav")
        val state = PlaybackUiState(
            currentTrack = track, currentIndex = 0, queue = listOf(track), durationMs = 46_800_000L,
            lyrics = List(8) { i ->
                LyricLine(i * 4000L, (i + 1L) * 4000L, "测试文本 ${i + 1} · 双语显示", timed = true, translation = "Layout sample ${i + 1}")
            },
        )
        var tapped = 0
        ui.setContent {
            CloudyMusicTheme(theme) {
                NowPlayingScreen(
                    playback = state, position = { 9_600L }, isFavorite = true, defaultStage = stage,
                    swipeToSkip = true, ambient = CoverPaletteExtractor.fallbackFor("ui-probe"),
                    onQueueChange = {}, onDismiss = {}, onCycleStageStyle = {}, onTogglePlay = { tapped++ },
                    onNext = {}, onPrevious = {}, onSeek = {}, onCyclePlayMode = {}, onToggleFavorite = {}, onAddToPlaylist = {},
                )
            }
        }
        screen.settle()
        screen.shot("M-player-$name")
        ui.onNodeWithText(track.title).assertIsDisplayed()
        ui.onNodeWithText("Layout sample 3").assertIsDisplayed()
        ui.onNodeWithContentDescription("播放进度").assertIsDisplayed()
        ui.onNodeWithContentDescription("播放").assertIsDisplayed().assertWidthIsAtLeast(48.dp).performClick()
        assertEquals(1, tapped)
    }

    @Test @Config(qualifiers = "zh-rCN-w360dp-h740dp-port-mdpi", fontScale = 1.4f)
    fun lyrics() = player("360-dark-140", ThemePreference.DARK, PlayerStageStyle.LYRICS)

    @Test @Config(qualifiers = "zh-rCN-w412dp-h880dp-port-mdpi", fontScale = 1.0f)
    fun scene() = player("412-light-100", ThemePreference.LIGHT, PlayerStageStyle.SCENE)

    @Test @Config(qualifiers = "zh-rCN-w740dp-h360dp-land-mdpi", fontScale = 1.4f)
    fun wide() = player("740x360-light-140", ThemePreference.LIGHT, PlayerStageStyle.LYRICS)
}
