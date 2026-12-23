package com.markio520.cloudymusic.ui.components

import kotlin.math.abs
import kotlin.math.max
import kotlin.math.roundToInt

/**
 * Pure-Kotlin stack blur used on API 28–30, where `RenderEffect` is unavailable and
 * `Modifier.blur` is a no-op. Works on ARGB ints (each channel blurred independently) with
 * clamped edges, so borders never fade to transparent. Kept free of Android types for JVM tests.
 */
object StackBlur {
    fun blur(pixels: IntArray, width: Int, height: Int, radius: Int): IntArray {
        require(width >= 0 && height >= 0 && pixels.size == width * height) { "pixel buffer does not match ${width}x$height" }
        if (radius < 1 || width == 0 || height == 0) return pixels.copyOf()
        val out = IntArray(pixels.size)
        val line = IntArray(max(width, height))
        val blurred = IntArray(max(width, height))
        val channels = Array(4) { IntArray(pixels.size) }
        for (i in pixels.indices) {
            val p = pixels[i]
            channels[0][i] = (p ushr 24) and 0xFF
            channels[1][i] = (p ushr 16) and 0xFF
            channels[2][i] = (p ushr 8) and 0xFF
            channels[3][i] = p and 0xFF
        }
        for (ch in channels) {
            // Horizontal pass
            for (y in 0 until height) {
                val row = y * width
                for (x in 0 until width) line[x] = ch[row + x]
                blurLine(line, blurred, width, radius)
                for (x in 0 until width) ch[row + x] = blurred[x]
            }
            // Vertical pass
            for (x in 0 until width) {
                for (y in 0 until height) line[y] = ch[y * width + x]
                blurLine(line, blurred, height, radius)
                for (y in 0 until height) ch[y * width + x] = blurred[y]
            }
        }
        for (i in out.indices) {
            out[i] = (channels[0][i] shl 24) or (channels[1][i] shl 16) or (channels[2][i] shl 8) or channels[3][i]
        }
        return out
    }

    /**
     * Triangular ("stack") kernel: weight r+1-|i| for offsets -r..r, normalised by (r+1)².
     * Uses running sums so the cost is O(n) per line regardless of the radius.
     */
    internal fun blurLine(input: IntArray, output: IntArray, n: Int, r: Int) {
        fun v(i: Int) = input[i.coerceIn(0, n - 1)]
        val div = (r + 1) * (r + 1)
        var sum = 0L
        for (i in -r..r) sum += (r + 1 - abs(i)).toLong() * v(i)
        var ahead = 0L // Σ v(x+1 .. x+r+1)
        for (j in 1..r + 1) ahead += v(j)
        var behind = 0L // Σ v(x-r .. x)
        for (j in -r..0) behind += v(j)
        for (x in 0 until n) {
            output[x] = ((sum + div / 2) / div).toInt().coerceIn(0, 255)
            sum += ahead - behind
            ahead += v(x + r + 2) - v(x + 1)
            behind += v(x + 1) - v(x - r)
        }
    }
}

/** A gradient stop as (position 0..1, ARGB color). */
data class SceneStop(val position: Float, val argb: Long) {
    val alpha: Float get() = ((argb ushr 24) and 0xFF).toFloat() / 255f
}

/**
 * Gradient recipes of the final design (gap-report §5.2, design 01/02/08), as plain data so the
 * stops can be unit-tested and shared by the Compose renderer.
 */
object SceneGradients {
    private const val BLACK = 0x000000L
    private const val TINT_LIGHT = 0xF8F5F6L
    private const val TINT_DARK = 0x161416L

    private fun c(alpha: Float, rgb: Long) = ((alpha * 255f).roundToInt().toLong() shl 24) or rgb

    /** Progressive blur mask (DstIn): blurred copy invisible above 30%, fully shown from 44%. */
    val homeBlurMask = listOf(
        SceneStop(0f, c(0f, BLACK)),
        SceneStop(0.30f, c(0f, BLACK)),
        SceneStop(0.44f, c(1f, BLACK)),
        SceneStop(1f, c(1f, BLACK)),
    )

    /** Soft shade band behind the 每日推荐 line so white text stays legible on bright scenes. */
    val homeShadeBand = listOf(
        SceneStop(0.20f, c(0f, BLACK)),
        SceneStop(0.33f, c(0.26f, BLACK)),
        SceneStop(0.40f, c(0.20f, BLACK)),
        SceneStop(0.47f, c(0f, BLACK)),
    )

    /** Top darkening for the status bar, then the light (#F8F5F6) / dark (#161416) content wash. */
    fun homeTint(dark: Boolean): List<SceneStop> {
        val tint = if (dark) TINT_DARK else TINT_LIGHT
        return listOf(
            SceneStop(0f, c(0.28f, BLACK)),
            SceneStop(0.18f, c(0f, BLACK)),
            SceneStop(0.28f, c(0f, tint)),
            SceneStop(0.34f, c(0f, tint)),
            SceneStop(0.47f, c(0.62f, tint)),
            SceneStop(0.70f, c(0.78f, tint)),
            SceneStop(1f, c(0.86f, tint)),
        )
    }

    /** 沉浸场景 player: darken the header, keep the middle clear, darken the controls area. */
    val playerShade = listOf(
        SceneStop(0f, c(0.42f, BLACK)),
        SceneStop(0.34f, c(0.12f, BLACK)),
        SceneStop(0.55f, c(0f, BLACK)),
        SceneStop(0.85f, c(0.50f, BLACK)),
        SceneStop(1f, c(0.65f, BLACK)),
    )

    /** Linear alpha of a stop list at [t] (clamped to the first / last stop). */
    fun alphaAt(stops: List<SceneStop>, t: Float): Float {
        require(stops.isNotEmpty())
        if (t <= stops.first().position) return stops.first().alpha
        if (t >= stops.last().position) return stops.last().alpha
        val i = stops.indexOfFirst { it.position >= t }
        val a = stops[i - 1]
        val b = stops[i]
        val span = b.position - a.position
        if (span <= 0f) return b.alpha
        return a.alpha + (b.alpha - a.alpha) * (t - a.position) / span
    }
}

/** Sizing helpers for the API 28–30 downscale + stack-blur fallback. */
object BlurMath {
    const val HOME_BLUR_DP = 26f
    const val SATURATION = 1.3f
    const val FALLBACK_DOWNSCALE = 8

    /** Size of the small working bitmap (at least 1×1). */
    fun downscaledSize(width: Int, height: Int, factor: Int = FALLBACK_DOWNSCALE): Pair<Int, Int> {
        require(factor >= 1)
        return max(1, (width + factor - 1) / factor) to max(1, (height + factor - 1) / factor)
    }

    /** Blur radius in pixels of the downscaled bitmap that matches [blurDp] at full size. */
    fun fallbackRadius(blurDp: Float, density: Float, factor: Int = FALLBACK_DOWNSCALE): Int =
        max(1, (blurDp * density / factor).roundToInt())

    /** Row-major saturation color matrix (4×5) as used by Android's ColorMatrix.setSaturation. */
    fun saturationMatrix(s: Float): FloatArray {
        val ir = 0.213f * (1 - s)
        val ig = 0.715f * (1 - s)
        val ib = 0.072f * (1 - s)
        return floatArrayOf(
            ir + s, ig, ib, 0f, 0f,
            ir, ig + s, ib, 0f, 0f,
            ir, ig, ib + s, 0f, 0f,
            0f, 0f, 0f, 1f, 0f,
        )
    }
}
