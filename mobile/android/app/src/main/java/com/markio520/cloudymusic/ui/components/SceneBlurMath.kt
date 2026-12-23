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
 * Gradient recipes of the final design (gap-report §5.2, design HB1/HB2, 01/02/08), as plain data so
 * the stops can be unit-tested and shared by the Compose renderer.
 *
 * HOME keeps the top ~40% sharp, then frosts the rest with two blur strengths whose masks are
 * smoothstep-eased over long spans (no visible seam where the blur starts). The wash stays light
 * enough that the photo is still recognisable through the frosted part; dark mode dims the whole
 * photo evenly (see [BlurMath.DARK_DIM]) and uses a lighter dark wash instead of a grey one.
 */
object SceneGradients {
    private const val BLACK = 0x000000L
    private const val TINT_LIGHT = 0xF8F5F6L
    private const val TINT_DARK = 0x161416L
    private const val EASE_STEPS = 8

    private fun c(alpha: Float, rgb: Long) = ((alpha.coerceIn(0f, 1f) * 255f).roundToInt().toLong() shl 24) or rgb

    /** Smoothstep 0..1 over [t]. */
    fun smoothstep(t: Float): Float {
        val x = t.coerceIn(0f, 1f)
        return x * x * (3f - 2f * x)
    }

    /** Stops easing [rgb] from alpha [a0] at [from] to [a1] at [to] (smoothstep, [EASE_STEPS] segments). */
    fun eased(from: Float, to: Float, a0: Float, a1: Float, rgb: Long = BLACK, steps: Int = EASE_STEPS): List<SceneStop> =
        (0..steps).map { i ->
            val t = i.toFloat() / steps
            SceneStop(from + (to - from) * t, c(a0 + (a1 - a0) * smoothstep(t), rgb))
        }

    /** Light blur layer ([BlurMath.HOME_BLUR_NEAR_DP]) mask (DstIn): starts at 30%, full from 50%. */
    val homeBlurMaskNear: List<SceneStop> =
        listOf(SceneStop(0f, c(0f, BLACK))) + eased(0.30f, 0.50f, 0f, 1f) + SceneStop(1f, c(1f, BLACK))

    /** Strong blur layer ([BlurMath.HOME_BLUR_DP]) mask, drawn above the light one: 40% → 66%. */
    val homeBlurMaskFar: List<SceneStop> =
        listOf(SceneStop(0f, c(0f, BLACK))) + eased(0.40f, 0.66f, 0f, 1f) + SceneStop(1f, c(1f, BLACK))

    /** Single-layer mask for the API 28–30 fallback (one pre-blurred copy): 32% → 62%. */
    val homeBlurMask: List<SceneStop> =
        listOf(SceneStop(0f, c(0f, BLACK))) + eased(0.32f, 0.62f, 0f, 1f) + SceneStop(1f, c(1f, BLACK))

    /** Soft shade behind the 每日推荐 line (≈32% of the height) so white text stays legible. */
    val homeShadeBand: List<SceneStop> =
        eased(0.18f, 0.31f, 0f, 0.16f) + eased(0.31f, 0.50f, 0.16f, 0f).drop(1)

    /** Status-bar darkening at the top, clear middle, then the light (#F8F5F6) / dark (#161416) frosted wash. */
    fun homeTint(dark: Boolean): List<SceneStop> {
        val tint = if (dark) TINT_DARK else TINT_LIGHT
        val top = if (dark) 0.26f else 0.22f
        val wash = if (dark) floatArrayOf(0.30f, 0.44f, 0.54f) else floatArrayOf(0.62f, 0.78f, 0.86f)
        // Light mode follows mock 01: the wash is already in from 47% and near-opaque below, so a blue photo
        // doesn't leave the frosted area tinted.
        val start = if (dark) 0.36f else 0.34f
        val mid = if (dark) 0.56f else 0.47f
        val low = if (dark) 0.76f else 0.70f
        return eased(0f, 0.16f, top, 0f) +
            eased(start, mid, 0f, wash[0], tint) +
            eased(mid, low, wash[0], wash[1], tint).drop(1) +
            SceneStop(1f, c(wash[2], tint))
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
    /** Strong frosted blur (design: 26px blur, saturate 1.3). */
    const val HOME_BLUR_DP = 26f
    /** Lighter first blur step that feathers the sharp → frosted transition. */
    const val HOME_BLUR_NEAR_DP = 9f
    const val SATURATION = 1.3f
    /** Light mode mutes the frosted copy instead: boosted blue skies turned the white wash bluish. */
    const val SATURATION_LIGHT = 0.6f
    /** Dark mode: every layer's RGB is scaled by this, so the photo dims evenly and keeps its hue. */
    const val DARK_DIM = 0.62f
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
