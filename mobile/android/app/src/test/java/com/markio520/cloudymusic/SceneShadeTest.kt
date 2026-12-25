package com.markio520.cloudymusic

import com.markio520.cloudymusic.ui.components.BlurMath
import com.markio520.cloudymusic.ui.components.SceneGradients
import com.markio520.cloudymusic.ui.components.SceneLightness
import com.markio520.cloudymusic.ui.components.SceneMode
import com.markio520.cloudymusic.ui.components.SceneShade
import kotlin.math.pow
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class SceneShadeTest {
    private fun gray(v: Int) = (0xFF shl 24) or (v shl 16) or (v shl 8) or v
    private fun picture(v: Int) = SceneLightness.of(IntArray(45 * 100) { gray(v) }, 45, 100, 0.45f)

    /** Contrast of white text at height [t] over a picture of gray [v] with all shades drawn. */
    private fun contrast(v: Int, t: Float, mode: SceneMode, dark: Boolean): Float {
        var s = v / 255f
        if (mode == SceneMode.HOME && dark) s *= BlurMath.DARK_DIM
        if (mode == SceneMode.HOME) {
            s *= 1 - SceneGradients.alphaAt(SceneGradients.homeShadeBand, t)
            val tint = SceneGradients.alphaAt(SceneGradients.homeTint(dark), t)
            s = if (t < 0.16f) s * (1 - tint) else s * (1 - tint) + tint * if (dark) 0.08f else 0.97f
        } else s *= 1 - SceneGradients.alphaAt(SceneGradients.playerShade, t)
        val extra = SceneShade.extra(picture(v), mode, dark)
        if (extra.isNotEmpty()) s *= 1 - SceneGradients.alphaAt(extra, t)
        val linear = if (s <= 0.04045f) s / 12.92f else ((s + 0.055f) / 1.055f).pow(2.4f)
        return 1.05f / (linear + 0.05f)
    }

    @Test
    fun whiteTextIsReadableOnLightPictures() {
        for (v in listOf(255, 225, 190)) {
            for (t in listOf(0.03f, 0.07f, 0.11f, 0.16f, 0.25f, 0.35f, 0.82f, 0.95f)) {
                assertTrue("player $v at $t", contrast(v, t, SceneMode.PLAYER, true) >= 4.4f)
            }
            for (dark in listOf(true, false)) {
                for (t in listOf(0f, 0.05f, 0.09f)) assertTrue("home $v at $t", contrast(v, t, SceneMode.HOME, dark) >= 2.95f)
                for (t in listOf(0.35f, 0.38f, 0.41f)) assertTrue("home $v at $t", contrast(v, t, SceneMode.HOME, dark) >= 4.4f)
            }
        }
        // Without the extra shade white on white stays far below that.
        assertTrue(1 - SceneGradients.alphaAt(SceneGradients.playerShade, 0.3f) > 0.8f)
    }

    @Test
    fun darkPicturesKeepTheDesign() {
        for (mode in SceneMode.entries) for (dark in listOf(true, false)) {
            assertTrue(SceneShade.extra(picture(70), mode, dark).isEmpty())
        }
    }

    @Test
    fun theLighterPartsOfARowCountNotItsAverage() {
        // One fifth of each row is white, the rest black.
        val striped = SceneLightness.of(IntArray(50 * 100) { if (it % 50 < 10) gray(255) else gray(0) }, 50, 100, 0.5f)
        assertEquals(1f, striped.between(0.2f, 0.4f), 0.01f)
    }

    @Test
    fun onlyTheVisiblePartIsLookedAt() {
        // Twice as wide as the view: white left and right of what the crop shows.
        val wide = SceneLightness.of(IntArray(100 * 100) { if (it % 100 in 25 until 75) gray(20) else gray(255) }, 100, 100, 0.5f)
        assertTrue(wide.between(0f, 1f) < 0.1f)
    }

    @Test
    fun stopsAreInOrder() {
        for (mode in SceneMode.entries) {
            val stops = SceneShade.extra(picture(255), mode, false)
            assertEquals(stops.map { it.position }.sorted(), stops.map { it.position })
            assertTrue(stops.all { it.position in 0f..1f && it.alpha in 0f..0.8f })
        }
    }
}
