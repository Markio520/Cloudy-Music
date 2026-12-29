package com.markio520.cloudymusic.ui

import android.app.Application
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.data.scene.SceneSource
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.components.BuiltinSceneAssets
import com.markio520.cloudymusic.ui.player.NowPlayingScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CoverPaletteExtractor
import java.io.File
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** A controlled local cover, one built-in scene and translated synthetic text. No player or audio service. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w412dp-h880dp-port-mdpi")
class PolishMainArtworkTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose

    private fun syntheticCover(): Bitmap {
        val bitmap = Bitmap.createBitmap(180, 180, Bitmap.Config.ARGB_8888)
        val pixels = IntArray(180 * 180) { i ->
            val x = i % 180
            val y = i / 180
            when {
                (x - 118) * (x - 118) + (y - 60) * (y - 60) <= 27 * 27 -> 0xffffd595.toInt()
                y > 133 + x / 5 - x % 7 -> 0xff163958.toInt()
                y > 152 - x / 3 -> 0xff266b86.toInt()
                y > 89 + x / 3 -> 0xff37a1af.toInt()
                else -> Color.rgb(232, 88 + y / 2, 88 + y / 3)
            }
        }
        bitmap.setPixels(pixels, 0, 180, 0, 0, 180, 180)
        return bitmap
    }

    private fun sample(check: (Int) -> Boolean): Int = ui.runOnIdle {
        val view = ui.activity.window.decorView
        val buffer = Bitmap.createBitmap(view.width, view.height, Bitmap.Config.ARGB_8888)
        try {
            view.draw(Canvas(buffer))
            var count = 0
            for (x in 0 until view.width step 4) for (y in 0 until view.height step 4) {
                if (check(buffer.getPixel(x, y))) count++
            }
            count
        } finally {
            buffer.recycle()
        }
    }

    private fun setup(stage: PlayerStageStyle, backdrop: SceneSource? = null) {
        val art = syntheticCover()
        val palette = checkNotNull(CoverPaletteExtractor.extractFromBitmap(art))
        val file = File(ui.activity.cacheDir, "fixture-cover.png")
        file.outputStream().use { check(art.compress(Bitmap.CompressFormat.PNG, 100, it)) }
        art.recycle()
        val song = TrackItem("fixture", "海面 · 合成录音", "测试演奏组", uri = "file:///fixture.wav", coverUri = file.toURI().toString())
        val state = PlaybackUiState(
            currentTrack = song, currentIndex = 0, queue = listOf(song), durationMs = 240_000L,
            lyrics = List(7) { i ->
                LyricLine(i * 6000L, (i + 1L) * 6000L, "双语排版样本 ${i + 1}", timed = true, translation = "Type specimen ${i + 1}")
            },
        )
        var ready by mutableStateOf(false)
        ui.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                NowPlayingScreen(
                    playback = if (ready) state else state.copy(currentTrack = song.copy(coverUri = "")),
                    position = { 15_200L }, isFavorite = false, defaultStage = stage,
                    swipeToSkip = true, ambient = palette, onQueueChange = {}, onDismiss = {},
                    onTogglePlay = {}, onNext = {}, onPrevious = {},
                    onSeek = {}, onCyclePlayMode = {}, onToggleFavorite = {}, onAddToPlaylist = {},
                    sceneSource = backdrop,
                )
            }
        }
        screen.settle()
        ui.runOnIdle { ready = true }
        screen.settle()
    }

    @Test fun vinylContainsTheLocalCoverAndReturnsFromLyrics() {
        setup(PlayerStageStyle.VINYL)
        // Exact fixture colours prove that we are not inspecting the fallback.
        fun loaded() = sample { it == 0xff266b86.toInt() || it == 0xff37a1af.toInt() } > 50
        ui.waitUntil(10_000) { loaded() }
        screen.shot("M-art-vinyl-412-dark-100")
        ui.onNodeWithText("双语排版样本 3").performClick()
        screen.settle()
        screen.shot("M-art-expanded-412-dark-100")
        ui.onNodeWithText("Type specimen 3").assertIsDisplayed()
        ui.runOnIdle { ui.activity.onBackPressedDispatcher.onBackPressed() }
        ui.waitUntil(10_000) { loaded() }
        screen.shot("M-art-return-412-dark-100")
        ui.onNodeWithContentDescription("播放").assertIsDisplayed()
    }

    @Test fun sceneUsesTheBundledSkyAndKeepsControls() {
        BuiltinSceneAssets.clear()
        val first = checkNotNull(BuiltinSceneAssets.scene(ui.activity, "sunny", 412, 880))
        assertSame(first, BuiltinSceneAssets.scene(ui.activity, "sunny", 412, 880))
        setup(PlayerStageStyle.SCENE, SceneSource.Builtin("sunny"))
        ui.waitUntil(10_000) { sample { Color.blue(it) - Color.red(it) > 65 } > 1000 }
        screen.shot("M-art-scene-412-dark-100")
        ui.onNodeWithText("Type specimen 3").assertIsDisplayed()
        ui.onNodeWithContentDescription("播放进度").assertIsDisplayed()
        ui.onNodeWithContentDescription("播放队列").assertIsDisplayed()
    }

    @Test fun complementaryCoverKeepsBothHuesAndDarkBackground() {
        val bitmap = Bitmap.createBitmap(12, 12, Bitmap.Config.ARGB_8888)
        bitmap.eraseColor(Color.RED)
        for (x in 8 until 12) for (y in 0 until 12) bitmap.setPixel(x, y, Color.CYAN)
        val palette = checkNotNull(CoverPaletteExtractor.extractFromBitmap(bitmap))
        assertTrue(palette.primaryGlow.red > 0.4f && palette.primaryGlow.green < 0.15f)
        assertTrue(palette.secondaryGlow.green > 0.24f && palette.secondaryGlow.red < 0.12f)
        assertTrue(palette.secondaryGlow.blue > 0.24f)
        assertTrue(palette.deepBase.red < 0.12f)
        bitmap.eraseColor(Color.WHITE)
        val neutral = checkNotNull(CoverPaletteExtractor.extractFromBitmap(bitmap))
        assertEquals(neutral.primaryGlow.red, neutral.primaryGlow.blue, 0.03f)
        bitmap.recycle()
    }

    @Test fun transparentAreaDoesNotChangeThePaletteAndEmptyArtworkFallsBack() {
        val bmp = Bitmap.createBitmap(24, 24, Bitmap.Config.ARGB_8888)
        assertNull(CoverPaletteExtractor.extractFromBitmap(bmp))
        val visible = 0xff25bc9e.toInt()
        for (x in 8 until 16) for (y in 8 until 16) bmp.setPixel(x, y, visible)
        val withBorder = CoverPaletteExtractor.extractFromBitmap(bmp)
        bmp.eraseColor(visible)
        val full = CoverPaletteExtractor.extractFromBitmap(bmp)
        assertNotNull(full)
        assertEquals(full, withBorder)
        bmp.recycle()
        assertNull(CoverPaletteExtractor.extractFromBitmap(bmp))
    }
}
