package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.test.assertWidthIsAtLeast
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTextReplacement
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.data.scene.SceneSource
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.components.CapsuleBottomBar
import com.markio520.cloudymusic.ui.components.FloatingMiniPlayer
import com.markio520.cloudymusic.ui.player.EnhancedQueueSheet
import com.markio520.cloudymusic.ui.player.NowPlayingScreen
import com.markio520.cloudymusic.ui.screens.CloudPairingSection
import com.markio520.cloudymusic.ui.screens.DiscoverScreen
import com.markio520.cloudymusic.ui.screens.HomeLibrary
import com.markio520.cloudymusic.ui.screens.MineScreen
import com.markio520.cloudymusic.ui.screens.IslandHelpSheet
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CoverPaletteExtractor
import org.junit.Assert.assertTrue
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import androidx.compose.runtime.CompositionLocalProvider
import com.markio520.cloudymusic.ui.components.Backdrop
import com.markio520.cloudymusic.ui.components.LocalSceneFallbackSink
import com.markio520.cloudymusic.ui.components.rememberBackdrop
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

/** Native Robolectric views. With CLOUDY_SHOTS, keep the pixels alongside the layout checks. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class VisualMatrixTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose
    private val song = TrackItem(
        "sim", "云层之上 · Long live recording with an unusually long bilingual title",
        "合成演奏者与特别嘉宾 / The Synthetic Ensemble", uri = "file:///sim.wav", durationMs = 39_723_000L,
    )
    private val state = PlaybackUiState(
        currentTrack = song, currentIndex = 0, queue = listOf(song), durationMs = song.durationMs,
        queueTotalDurationMs = song.durationMs, lyrics = listOf(LyricLine(0, song.durationMs, "越过云层", timed = true)),
    )

    private fun readable(label: String, singleLine: Boolean = false) {
        val layouts = mutableListOf<TextLayoutResult>()
        val node = compose.onNodeWithText(label, useUnmergedTree = true).assertIsDisplayed()
        node.performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(layouts) }
        val layout = layouts.single()
        val bounds = node.fetchSemanticsNode().boundsInRoot
        val last = layout.lineCount - 1
        val metrics = "$label bounds=$bounds layout=${layout.size} overflow=${layout.hasVisualOverflow} " +
            "line=${layout.getLineLeft(last)}..${layout.getLineRight(last)} " +
            "text=${layout.multiParagraph.width}x${layout.multiParagraph.height} bottom=${layout.getLineBottom(last)}"
        println(metrics)
        if (singleLine) assertEquals(metrics, 1, layout.lineCount)
        // Compare the actual line boxes against the clipped node, including the last glyph.
        assertEquals(metrics, label.length, layout.getLineEnd(last, visibleEnd = true))
        for (line in 0..last) {
            assertFalse(metrics, layout.isLineEllipsized(line))
            assertTrue(metrics, layout.getLineLeft(line) >= -1f && layout.getLineRight(line) <= bounds.width + 1f)
        }
        assertTrue(metrics, layout.getLineTop(0) >= -1f && layout.getLineBottom(last) <= bounds.height + 1f)
    }

    private fun player(name: String, stage: PlayerStageStyle, error: Boolean, theme: ThemePreference) {
        compose.setContent {
            CloudyMusicTheme(theme) {
                NowPlayingScreen(
                    playback = if (error) state.copy(
                        errorMessage = "网络已断开，当前歌曲暂时无法播放", recoveryHint = "联网后将自动继续", waitingForNetwork = true,
                    ) else state,
                    position = { 37_123_000L }, isFavorite = false, defaultStage = stage, swipeToSkip = true,
                    ambient = CoverPaletteExtractor.fallbackFor("sim"), onQueueChange = {}, onDismiss = {},
                    onCycleStageStyle = {}, onTogglePlay = {}, onNext = {}, onPrevious = {}, onSeek = {},
                    onCyclePlayMode = {}, onToggleFavorite = {}, onAddToPlaylist = {},
                )
            }
        }
        screen.settle()
        screen.shot("D-player-$name")
        compose.onNodeWithText(song.title).assertIsDisplayed()
        compose.onNodeWithText(song.artist).assertIsDisplayed()
        listOf("上一首", "播放", "下一首", "播放队列").forEach {
            compose.onNodeWithContentDescription(it).assertIsDisplayed().assertWidthIsAtLeast(48.dp)
        }
        compose.onNodeWithContentDescription("播放进度").assertIsDisplayed().assertWidthIsAtLeast(64.dp)
        readable("10:18:43")
        readable("11:02:03")
        if (stage == PlayerStageStyle.VINYL) readable("越过云层")
        if (error) {
            readable("跳过")
            readable("重试")
            compose.onNodeWithContentDescription("关闭提示").assertIsDisplayed()
        }
    }

    @Test
    @Config(qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi", fontScale = 1.3f)
    fun narrowLongAudio() = player("320-dark-130", PlayerStageStyle.VINYL, true, ThemePreference.DARK)

    @Test
    @Config(qualifiers = "zh-rCN-w640dp-h320dp-land-mdpi", fontScale = 1.3f)
    fun shortLongAudio() = player("640x320-light-130", PlayerStageStyle.LYRICS, true, ThemePreference.LIGHT)

    @Test
    @Config(qualifiers = "zh-rCN-w412dp-h880dp-port-mdpi")
    fun longAudio() = player("412-light", PlayerStageStyle.SCENE, false, ThemePreference.LIGHT)

    @Test
    @Config(qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi", fontScale = 1.3f)
    fun homeAndMiniPlayer() {
        lateinit var sink: Backdrop
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                sink = rememberBackdrop()
                Box(Modifier.fillMaxSize()) {
                    CompositionLocalProvider(LocalSceneFallbackSink provides sink) {
                        DiscoverScreen(
                            MainUiState(libraryReady = true, localTracks = listOf(song)), HomeLibrary(), song.identityKey,
                            false, 144.dp, SceneSource.Builtin("sunny"), false, emptyList(), null,
                            {}, {}, {}, {}, {}, {}, {}, {}, { _, _ -> }, {}, {}, {}, {},
                        )
                    }
                    Column(Modifier.align(Alignment.BottomCenter)) {
                        FloatingMiniPlayer(song, false, { 0.45f }, {}, {}, {}, {}, bottomGap = 6.dp)
                        CapsuleBottomBar(MainTab.HOME, {})
                    }
                }
            }
        }
        compose.waitUntil(10_000) { sink.fallbackScene != null }
        screen.settle()
        screen.shot("D-home-320-light-130")
        val entries = listOf("我喜欢", "私人 FM", "最近添加", "无损音乐")
        (entries + listOf("首页", "音乐库", "搜索", "我的")).forEach { readable(it, singleLine = true) }
        val bottoms = entries.map { compose.onNodeWithText(it).fetchSemanticsNode().boundsInRoot.bottom }
        assertTrue("Entry subtitles must align: $bottoms", bottoms.max() - bottoms.min() <= 1f)
        compose.onNodeWithContentDescription("队列").assertIsDisplayed()
    }

    @Test
    @Config(qualifiers = "zh-rCN-w360dp-h800dp-port-mdpi", fontScale = 1.3f)
    fun queueAndEmptyResults() {
        compose.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                EnhancedQueueSheet(state, {}, {}, {}, { _, _ -> }, {}, {}, {}, {}, {}, {})
            }
        }
        screen.settle()
        screen.shot("D-queue-360-dark-130", ShadowDialog.getLatestDialog().window!!.decorView)
        readable("1 首 · 11 小时 2 分")
        compose.onNodeWithContentDescription("搜索队列").performClick()
        screen.settle()
        compose.onNode(hasSetTextAction()).assertIsFocused().performTextReplacement("无匹配")
        screen.shot("D-queue-empty-360-dark-130", ShadowDialog.getLatestDialog().window!!.decorView)
        readable("未找到匹配曲目")
        compose.onNodeWithContentDescription("关闭搜索").performClick()
        compose.onNodeWithText(song.title).assertIsDisplayed()
    }

    @Test
    @Config(qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi", fontScale = 1.3f)
    fun cloudLogin() {
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                Column(Modifier.fillMaxSize().background(CloudyTheme.colors.background).verticalScroll(rememberScrollState()).padding(20.dp)) {
                    CloudPairingSection(false, {}, {}, { _, _, _ -> }, { _, _ -> })
                }
            }
        }
        compose.onNodeWithText("账号登录").performScrollTo().performClick()
        compose.onNodeWithText("忘记密码…").performScrollTo()
        screen.shot("D-cloud-320-light-130")
        readable("登录并授权此设备")
        readable("忘记密码…")
    }

    @Test
    @Config(qualifiers = "zh-rCN-w800dp-h360dp-land-mdpi", fontScale = 1.3f)
    fun islandHelpScrollsToSettings() {
        compose.setContent { CloudyMusicTheme(ThemePreference.DARK) { IslandHelpSheet({}, {}) } }
        compose.onNodeWithText("通知设置").performScrollTo()
        screen.shot("D-island-800x360-dark-130", ShadowDialog.getLatestDialog().window!!.decorView)
        readable("通知设置")
    }

    @Test
    @Config(qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi", fontScale = 1.3f)
    fun mineTileCountsRemainReadable() {
        compose.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                MineScreen(MainUiState(), 76.dp, {}, {}, {}, {}, {}, {}, downloadedCount = 12_345)
            }
        }
        screen.settle()
        screen.shot("D-mine-320-dark-130")
        listOf("我喜欢", "最近播放", "本地音乐", "已下载", "12,345 首").forEach { readable(it, singleLine = true) }
    }
}
