package com.markio520.cloudymusic

import com.markio520.cloudymusic.ui.components.BlurMath
import com.markio520.cloudymusic.ui.components.SceneGradients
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
        val mask = SceneGradients.homeBlurMask
        assertEquals(0f, SceneGradients.alphaAt(mask, 0f), 1e-4f)
        assertEquals(0f, SceneGradients.alphaAt(mask, 0.30f), 1e-4f)
        assertEquals(0.5f, SceneGradients.alphaAt(mask, 0.37f), 1e-3f)
        assertEquals(1f, SceneGradients.alphaAt(mask, 0.44f), 1e-4f)
        assertEquals(1f, SceneGradients.alphaAt(mask, 0.9f), 1e-4f)
        for (stops in listOf(mask, SceneGradients.homeShadeBand, SceneGradients.homeTint(false), SceneGradients.homeTint(true), SceneGradients.playerShade)) {
            assertEquals(stops.map { it.position }.sorted(), stops.map { it.position })
            assertTrue(stops.all { it.position in 0f..1f })
        }
    }

    @Test fun shadeAndTintFollowTheDesign() {
        val band = SceneGradients.homeShadeBand
        assertEquals(0f, SceneGradients.alphaAt(band, 0.1f), 1e-4f)
        assertEquals(0.26f, SceneGradients.alphaAt(band, 0.33f), 0.005f)
        assertEquals(0f, SceneGradients.alphaAt(band, 0.6f), 1e-4f)
        val light = SceneGradients.homeTint(dark = false)
        val dark = SceneGradients.homeTint(dark = true)
        assertEquals(0.28f, SceneGradients.alphaAt(light, 0f), 0.005f)
        assertEquals(0.62f, SceneGradients.alphaAt(light, 0.47f), 0.005f)
        assertEquals(0.86f, SceneGradients.alphaAt(dark, 1f), 0.005f)
        assertEquals(0xF8F5F6L, light.last().argb and 0xFFFFFF)
        assertEquals(0x161416L, dark.last().argb and 0xFFFFFF)
        val player = SceneGradients.playerShade
        assertEquals(0.42f, SceneGradients.alphaAt(player, 0f), 0.005f)
        assertEquals(0f, SceneGradients.alphaAt(player, 0.55f), 1e-4f)
        assertEquals(0.65f, SceneGradients.alphaAt(player, 1f), 0.005f)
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
