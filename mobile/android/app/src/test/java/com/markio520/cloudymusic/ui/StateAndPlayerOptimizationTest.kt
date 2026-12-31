package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithText
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackProgress
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.playback.SleepTimerMode
import com.markio520.cloudymusic.playback.SleepTimerState
import com.markio520.cloudymusic.ui.components.GlassStyles
import com.markio520.cloudymusic.ui.player.NowPlayingScreen
import com.markio520.cloudymusic.ui.player.cachedLyricBlurEffect
import com.markio520.cloudymusic.ui.screens.SettingsScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CoverPaletteExtractor
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h800dp-xhdpi")
class StateAndPlayerOptimizationTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose

    @Test
    fun sleepTimerTicksDoNotRecomposeSettingsRootScope() {
        val sleepFlow = MutableStateFlow(
            SleepTimerState(active = true, mode = SleepTimerMode.DURATION, remainingMs = 60_000L, summaryText = "01:00"),
        )
        var rootRecompositions = 0
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                SideEffect { rootRecompositions++ }
                SettingsScreen(
                    ui = MainUiState(),
                    onBack = {},
                    onSelectTheme = {},
                    onSelectAccent = {},
                    onSelectMaterial = {},
                    onOpenScenePicker = {},
                    onSelectStageStyle = {},
                    onToggleSwipeToSkip = {},
                    onSetTapSongMode = {},
                    fadeOnPlayPause = true,
                    onSetFadeOnPlayPause = {},
                    onOpenPrivateCloud = {},
                    sleepTimerFlow = sleepFlow,
                )
            }
        }
        screen.settle()
        val baseline = rootRecompositions
        compose.onNodeWithText("01:00").assertIsDisplayed()

        sleepFlow.value = SleepTimerState(active = true, mode = SleepTimerMode.DURATION, remainingMs = 59_000L, summaryText = "00:59")
        screen.settle()
        sleepFlow.value = SleepTimerState(active = true, mode = SleepTimerMode.DURATION, remainingMs = 58_000L, summaryText = "00:58")
        screen.settle()
        sleepFlow.value = SleepTimerState(active = true, mode = SleepTimerMode.DURATION, remainingMs = 57_000L, summaryText = "00:57")
        screen.settle()

        compose.onNodeWithText("00:57").assertIsDisplayed()
        assertEquals("Sleep timer ticks must not recompose outer root scope", baseline, rootRecompositions)
    }

    @Test
    fun sleepTimerTicksDoNotRecomposeNowPlayingRootScope() {
        val track = TrackItem(identityKey = "k1", title = "晴天", artist = "周杰伦", durationMs = 269_000L)
        val playback = PlaybackUiState(currentTrack = track, queue = listOf(track), currentIndex = 0, durationMs = 269_000L)
        val sleepFlow = MutableStateFlow(
            SleepTimerState(active = true, mode = SleepTimerMode.DURATION, remainingMs = 120_000L, summaryText = "02:00"),
        )
        var rootRecompositions = 0
        compose.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                SideEffect { rootRecompositions++ }
                NowPlayingScreen(
                    playback = playback,
                    position = { 10_000L },
                    isFavorite = false,
                    defaultStage = PlayerStageStyle.VINYL,
                    swipeToSkip = true,
                    ambient = CoverPaletteExtractor.fallbackFor("k1"),
                    onQueueChange = {},
                    onDismiss = {},
                    onTogglePlay = {},
                    onNext = {},
                    onPrevious = {},
                    onSeek = {},
                    onCyclePlayMode = {},
                    onToggleFavorite = {},
                    onAddToPlaylist = {},
                    sleepTimerFlow = sleepFlow,
                )
            }
        }
        screen.settle()
        val baseline = rootRecompositions

        sleepFlow.value = SleepTimerState(active = true, mode = SleepTimerMode.DURATION, remainingMs = 119_000L, summaryText = "01:59")
        screen.settle()
        sleepFlow.value = SleepTimerState(active = true, mode = SleepTimerMode.DURATION, remainingMs = 118_000L, summaryText = "01:58")
        screen.settle()

        assertEquals("Sleep timer ticks must not recompose NowPlaying outer root scope", baseline, rootRecompositions)
    }

    @Test
    fun proAudioTrackSubscriptionSkipsHighFrequencyProgressUpdates() {
        val songA = TrackItem(identityKey = "a", title = "Song A", artist = "Artist A")
        val songB = TrackItem(identityKey = "b", title = "Song B", artist = "Artist B")
        val playbackFlow = MutableStateFlow(PlaybackUiState(currentTrack = songA, positionMs = 0L))
        val progressFlow = MutableStateFlow(PlaybackProgress(positionMs = 0L, bufferedPositionMs = 0L))
        var panelRecompositions = 0

        @Composable
        fun TrackOnlyObserver(stateFlow: StateFlow<PlaybackUiState>) {
            val trackFlow = remember(stateFlow) {
                stateFlow.map { it.currentTrack }.distinctUntilChanged()
            }
            val track by trackFlow.collectAsStateWithLifecycle(initialValue = null)
            SideEffect { panelRecompositions++ }
            Text(track?.title.orEmpty())
        }

        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                TrackOnlyObserver(playbackFlow)
            }
        }
        screen.settle()
        val baseline = panelRecompositions
        compose.onNodeWithText("Song A").assertIsDisplayed()

        // Simulate 16Hz progress ticks on both progressFlow and playbackFlow without changing currentTrack.
        for (tick in 1..10) {
            progressFlow.value = PlaybackProgress(positionMs = tick * 60L, bufferedPositionMs = tick * 120L)
            playbackFlow.value = playbackFlow.value.copy(positionMs = tick * 60L, bufferedPositionMs = tick * 120L)
        }
        screen.settle()
        assertEquals("Progress updates must not recompose track-only ProAudioPanel observer", baseline, panelRecompositions)

        // Switching to a different track must update and recompose once.
        playbackFlow.value = playbackFlow.value.copy(currentTrack = songB)
        screen.settle()
        compose.onNodeWithText("Song B").assertIsDisplayed()
        assertEquals(baseline + 1, panelRecompositions)
    }

    @Test
    fun frostedGlassUsesTighterBlurMarginThanLiquid() {
        var frostedMargin = 0f
        var liquidMargin = 0f
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT, material = SurfaceMaterial.FROSTED) {
                frostedMargin = GlassStyles.pane(CloudyTheme.colors).blurMarginFactor
            }
            CloudyMusicTheme(ThemePreference.LIGHT, material = SurfaceMaterial.LIQUID) {
                liquidMargin = GlassStyles.pane(CloudyTheme.colors).blurMarginFactor
            }
        }
        screen.settle()
        assertEquals(2f, frostedMargin, 0.001f)
        assertEquals(3f, liquidMargin, 0.001f)
    }

    @Test
    fun lyricBlurEffectCacheQuantizesAndReusesInstances() {
        assertNull(cachedLyricBlurEffect(0f))
        assertNull(cachedLyricBlurEffect(0.3f))
        val first = cachedLyricBlurEffect(2.0f)
        val sameQuarter = cachedLyricBlurEffect(2.05f)
        val different = cachedLyricBlurEffect(3.0f)
        assertNotNull(first)
        assertSame("Same 0.25px bucket should reuse cached BlurEffect instance", first, sameQuarter)
        assertNotSame("Different blur radius should return distinct BlurEffect instance", first, different)
    }
}
