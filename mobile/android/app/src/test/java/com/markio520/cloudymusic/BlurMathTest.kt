package com.markio520.cloudymusic

import com.markio520.cloudymusic.ui.components.BlurMath
import com.markio520.cloudymusic.ui.components.SceneGradients
import com.markio520.cloudymusic.ui.components.SceneTintPalette
import com.markio520.cloudymusic.ui.components.StackBlur
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class BlurMathTest {
    private fun gray(v: Int) = (0xFF shl 24) or (v shl 16) or (v shl 8) or v
    private fun red(p: Int) = (p ushr 16) and 0xFF
    private fun alpha(p: Int) = (p ushr 24) and 0xFF

    @Test fun blurKeepsDimensionsAndUniformImages() {
        val w = 7
        val h = 5
        val flat = IntArray(w * h) { gray(120) }
        val out = StackBlur.blur(flat, w, h, 3)
        assertEquals(w * h, out.size)
        assertArrayEquals(flat, out)
        // Radius 0 is a copy, not the same array.
        val copy = StackBlur.blur(flat, w, h, 0)
        assertArrayEquals(flat, copy)
        assertTrue(copy !== flat)
        assertEquals(0, StackBlur.blur(IntArray(0), 0, 0, 4).size)
    }

    @Test fun edgesClampInsteadOfFadingToTransparent() {
        val w = 12
        val h = 3
        val half = IntArray(w * h) { i -> if (i % w < w / 2) gray(255) else gray(0) }
        val out = StackBlur.blur(half, w, h, 4)
        for (y in 0 until h) {
            assertEquals(255, red(out[y * w]))
            assertEquals(0, red(out[y * w + w - 1]))
            assertEquals(255, alpha(out[y * w]))
            // Monotonic falloff across the boundary.
            for (x in 1 until w) assertTrue(red(out[y * w + x]) <= red(out[y * w + x - 1]))
        }
        // A radius larger than the image still works.
        assertEquals(w * h, StackBlur.blur(half, w, h, 50).size)
    }

    @Test fun pointSpreadsSymmetricallyWithTriangularWeights() {
        val n = 15
        val line = IntArray(n).also { it[7] = 160 }
        val out = IntArray(n)
        StackBlur.blurLine(line, out, n, 3)
        // Weights 1,2,3,4,3,2,1 over 16.
        assertEquals(listOf(0, 0, 0, 0, 10, 20, 30, 40, 30, 20, 10, 0, 0, 0, 0), out.toList())
        val img = IntArray(n * n) { gray(0) }.also { it[7 * n + 7] = gray(255) }
        val blurred = StackBlur.blur(img, n, n, 2)
        assertEquals(red(blurred[7 * n + 5]), red(blurred[7 * n + 9]))
        assertEquals(red(blurred[5 * n + 7]), red(blurred[9 * n + 7]))
        assertTrue(red(blurred[7 * n + 7]) > red(blurred[6 * n + 6]))
    }

    @Test fun progressiveMaskStops() {
        // Top ~30% stays sharp; the light blur is fully in by 47%, the strong one by 58%.
        val near = SceneGradients.homeBlurMaskNear
        val far = SceneGradients.homeBlurMaskFar
        for (mask in listOf(near, far)) {
            assertEquals(0f, SceneGradients.alphaAt(mask, 0f), 1e-4f)
            assertEquals(0f, SceneGradients.alphaAt(mask, 0.30f), 1e-4f)
            assertEquals(1f, SceneGradients.alphaAt(mask, 0.9f), 1e-4f)
            assertMonotonic(mask)
        }
        assertEquals(0.5f, SceneGradients.alphaAt(near, 0.385f), 0.01f)
        assertEquals(1f, SceneGradients.alphaAt(near, 0.47f), 1e-4f)
        assertEquals(0f, SceneGradients.alphaAt(far, 0.38f), 1e-4f)
        assertEquals(0.5f, SceneGradients.alphaAt(far, 0.48f), 0.01f)
        assertEquals(1f, SceneGradients.alphaAt(far, 0.58f), 1e-4f)
        for (stops in listOf(near, far, SceneGradients.homeShadeBand, SceneGradients.homeTint(false), SceneGradients.homeTint(true), SceneGradients.playerShade)) {
            assertEquals(stops.map { it.position }.sorted(), stops.map { it.position })
            assertTrue(stops.all { it.position in 0f..1f })
        }
    }

    @Test fun easedRampsHaveNoHardEdge() {
        // Smoothstep: flat at both ends, so the start of the blur shows no line; no step exceeds ~1/5 of the ramp.
        assertEquals(0f, SceneGradients.smoothstep(0f), 1e-6f)
        assertEquals(0.5f, SceneGradients.smoothstep(0.5f), 1e-6f)
        assertEquals(1f, SceneGradients.smoothstep(1f), 1e-6f)
        val ramp = SceneGradients.eased(0.30f, 0.50f, 0f, 1f)
        assertEquals(9, ramp.size)
        assertTrue(ramp[1].alpha < 0.05f)
        assertTrue(ramp.zipWithNext().all { (a, b) -> b.alpha - a.alpha <= 0.2f })
    }

    @Test fun shadeAndTintFollowTheDesign() {
        val band = SceneGradients.homeShadeBand
        assertEquals(0f, SceneGradients.alphaAt(band, 0.15f), 1e-4f)
        assertEquals(0.20f, SceneGradients.alphaAt(band, 0.315f), 0.005f)
        assertEquals(0f, SceneGradients.alphaAt(band, 0.45f), 1e-4f)
        val light = SceneGradients.homeTint(dark = false)
        val dark = SceneGradients.homeTint(dark = true)
        assertEquals(0.20f, SceneGradients.alphaAt(light, 0f), 0.005f)
        // The sharp scenic window (13%–35%) is left completely clear, never colliding with the hero shade.
        for (t in listOf(0.15f, 0.24f, 0.35f)) {
            assertEquals(0f, SceneGradients.alphaAt(light, t), 1e-4f)
            assertEquals(0f, SceneGradients.alphaAt(dark, t), 1e-4f)
        }
        assertEquals(0.56f, SceneGradients.alphaAt(light, 0.46f), 0.005f)
        assertEquals(0.95f, SceneGradients.alphaAt(light, 0.57f), 0.005f)
        assertEquals(1f, SceneGradients.alphaAt(light, 0.65f), 0.005f)
        assertEquals(1f, SceneGradients.alphaAt(light, 1f), 0.005f)
        assertEquals(0.62f, SceneGradients.alphaAt(dark, 0.48f), 0.005f)
        assertEquals(1f, SceneGradients.alphaAt(dark, 1f), 0.005f)
        assertTrue(BlurMath.SATURATION_LIGHT < 1f)
        assertTrue(BlurMath.LIGHT_BLUR_LIFT > 1f)
        assertEquals(0xF5F8FCL, light.last().argb and 0xFFFFFF)
        assertEquals(0x0C121BL, dark.last().argb and 0xFFFFFF)
        assertTrue(BlurMath.DARK_DIM in 0.7f..0.9f)
        for (id in listOf("sunny", "sunset", "night", "seaside", "rain", "meadow", null)) {
            val lp = SceneTintPalette.forScene(id, dark = false)
            val dp = SceneTintPalette.forScene(id, dark = true)
            assertTrue(lp.canvasRgb > 0xE0E0E0L)
            assertTrue(dp.canvasRgb < 0x202020L)
        }
        val player = SceneGradients.playerShade
        assertEquals(0.42f, SceneGradients.alphaAt(player, 0f), 0.005f)
        assertEquals(0f, SceneGradients.alphaAt(player, 0.55f), 1e-4f)
        assertEquals(0.65f, SceneGradients.alphaAt(player, 1f), 0.005f)
    }

    private fun assertMonotonic(stops: List<com.markio520.cloudymusic.ui.components.SceneStop>) {
        assertTrue(stops.zipWithNext().all { (a, b) -> b.alpha >= a.alpha - 1e-4f })
    }

    @Test fun fallbackSizing() {
        assertEquals(135 to 300, BlurMath.downscaledSize(1080, 2400))
        assertEquals(1 to 1, BlurMath.downscaledSize(3, 5))
        assertEquals(136 to 301, BlurMath.downscaledSize(1081, 2401))
        // 26dp at 2.75x density on a 1/8 bitmap ≈ 9px; never below 1.
        assertEquals(9, BlurMath.fallbackRadius(26f, 2.75f))
        assertEquals(1, BlurMath.fallbackRadius(1f, 1f))
        val m = BlurMath.saturationMatrix(1f)
        assertArrayEquals(floatArrayOf(1f, 0f, 0f, 0f, 0f, 0f, 1f, 0f, 0f, 0f, 0f, 0f, 1f, 0f, 0f, 0f, 0f, 0f, 1f, 0f), m, 1e-5f)
        // Rows of a saturation matrix keep gray gray.
        val s = BlurMath.saturationMatrix(1.3f)
        for (row in 0 until 3) assertEquals(1f, s[row * 5] + s[row * 5 + 1] + s[row * 5 + 2], 1e-4f)
    }
}
