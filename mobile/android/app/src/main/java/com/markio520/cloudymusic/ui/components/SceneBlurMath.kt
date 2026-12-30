package com.markio520.cloudymusic.ui.components

import kotlin.math.abs
import kotlin.math.max
import kotlin.math.pow
import kotlin.math.roundToInt

/**
 * Pure-Kotlin stack blur, the same on every Android version. Works on ARGB ints (each channel blurred independently) with
 * clamped edges, so borders never fade to transparent. Kept free of Android types for JVM tests.
 */
object StackBlur {
    fun blur(pixels: IntArray, width: Int, height: Int, radius: Int): IntArray {
        require(width >= 0 && height >= 0 && pixels.size == width * height) { "pixel buffer does not match ${width}x$height" }
        if (radius < 1 || width == 0 || height == 0) return pixels.copyOf()
        val out = IntArray(pixels.size)
        val line = IntArray(max(width, height))
        val blurred = IntArray(max(width, height))
        // Reuse the horizontal scratch buffer for all four channels. Pack
        // each vertical pass straight into the output, leaving pixels intact.
        val horizontal = IntArray(pixels.size)
        for (shift in 0..24 step 8) {
            for (y in 0 until height) {
                val row = y * width
                for (x in 0 until width) line[x] = (pixels[row + x] ushr shift) and 0xFF
                blurLine(line, blurred, width, radius)
                blurred.copyInto(horizontal, row, 0, width)
            }
            for (x in 0 until width) {
                for (y in 0 until height) line[y] = horizontal[y * width + x]
                blurLine(line, blurred, height, radius)
                for (y in 0 until height) {
                    val i = y * width + x
                    out[i] = out[i] or (blurred[y] shl shift)
                }
            }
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

    /** Light blur layer ([BlurMath.HOME_BLUR_NEAR_DP]) mask (DstIn): starts at 20%, full from 40%. */
    val homeBlurMaskNear: List<SceneStop> =
        listOf(SceneStop(0f, c(0f, BLACK))) + eased(0.20f, 0.40f, 0f, 1f) + SceneStop(1f, c(1f, BLACK))

    /** Strong blur layer ([BlurMath.HOME_BLUR_DP]) mask, drawn above the light one: 30% → 56%. */
    val homeBlurMaskFar: List<SceneStop> =
        listOf(SceneStop(0f, c(0f, BLACK))) + eased(0.30f, 0.56f, 0f, 1f) + SceneStop(1f, c(1f, BLACK))

    /** Soft shade behind the 每日推荐 line (≈20% of the height) so white text stays legible. */
    val homeShadeBand: List<SceneStop> =
        eased(0.06f, 0.19f, 0f, 0.16f) + eased(0.19f, 0.38f, 0.16f, 0f).drop(1)

    /** Status-bar darkening at the top, clear middle, then the light (#F8F5F6) / dark (#161416) frosted wash. */
    fun homeTint(dark: Boolean): List<SceneStop> {
        val tint = if (dark) TINT_DARK else TINT_LIGHT
        val top = if (dark) 0.26f else 0.22f
        val wash = if (dark) floatArrayOf(0.30f, 0.44f, 0.54f) else floatArrayOf(0.62f, 0.78f, 0.86f)
        // Light mode follows mock 01: the wash is already in from 35% and near-opaque below, so a blue photo
        // doesn't leave the frosted area tinted.
        val start = if (dark) 0.24f else 0.22f
        val mid = if (dark) 0.44f else 0.35f
        val low = if (dark) 0.64f else 0.58f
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

/** Sizing helpers for downscale + stack blur. */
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
    /** A stack blur needs this much more radius to look as soft as the system blur the design was tuned with. */
    const val STACK_BLUR_GAIN = 1.4f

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

/** How light a picture is from top to bottom: one sRGB value (0..1) per row, that of its lighter parts. */
class SceneLightness(internal val rows: FloatArray) {
    fun between(from: Float, to: Float): Float {
        if (rows.isEmpty()) return 0f
        val first = (from * rows.size).toInt().coerceIn(0, rows.lastIndex)
        val last = (to * rows.size).toInt().coerceIn(first, rows.lastIndex)
        return (first..last).maxOf { rows[it] }
    }

    companion object {
        /** Text may stand anywhere in a row, so the lighter pixels count, not the average. */
        private const val PERCENTILE = 0.9f
        private const val ROWS = 48

        /** [pixels] are ARGB; only what a centred crop to [aspect] (width / height) shows is looked at. */
        fun of(pixels: IntArray, width: Int, height: Int, aspect: Float): SceneLightness {
            val w = minOf(width, (height * aspect).roundToInt().coerceAtLeast(1))
            val h = minOf(height, (width / aspect).roundToInt().coerceAtLeast(1))
            val left = (width - w) / 2
            val top = (height - h) / 2
            val count = minOf(ROWS, h)
            val values = FloatArray(w * ((h + count - 1) / count))
            return SceneLightness(
                FloatArray(count) { row ->
                    var size = 0
                    for (y in top + h * row / count until top + h * (row + 1) / count) {
                        for (x in left until left + w) values[size++] = luminance(pixels[y * width + x])
                    }
                    // sRGB is monotone, so only the selected pixel needs conversion.
                    values.sort(0, size)
                    toSrgb(values[((size - 1) * PERCENTILE).roundToInt()])
                },
            )
        }

        private val linear = FloatArray(256) {
            val s = it / 255f
            if (s <= 0.04045f) s / 12.92f else ((s + 0.055f) / 1.055f).pow(2.4f)
        }

        internal fun luminance(argb: Int): Float =
            0.2126f * linear[(argb ushr 16) and 0xFF] + 0.7152f * linear[(argb ushr 8) and 0xFF] + 0.0722f * linear[argb and 0xFF]

        internal fun toSrgb(linear: Float): Float =
            if (linear <= 0.0031308f) linear * 12.92f else 1.055f * linear.pow(1 / 2.4f) - 0.055f
    }
}

/**
 * Black added behind white text on light pictures, so that it reaches 4.5:1 (large text 3:1). Dark pictures get
 * none and keep the look of the design.
 */
object SceneShade {
    const val TEXT_CONTRAST = 4.5f
    const val LARGE_TEXT_CONTRAST = 3f

    private const val FADE = 0.09f

    private class Band(val from: Float, val to: Float, val contrast: Float)

    /** Status bar and greeting; 每日推荐. */
    private val home = listOf(Band(0f, 0.09f, LARGE_TEXT_CONTRAST), Band(0.22f, 0.30f, TEXT_CONTRAST))

    /** Title and artist; the lyric; the controls. */
    private val player = listOf(
        Band(0.03f, 0.11f, TEXT_CONTRAST),
        Band(0.15f, 0.36f, TEXT_CONTRAST),
        Band(0.80f, 0.97f, TEXT_CONTRAST),
    )

    fun extra(lightness: SceneLightness, mode: SceneMode, dark: Boolean): List<SceneStop> {
        val bands = if (mode == SceneMode.HOME) home else player
        val tint = if (mode == SceneMode.HOME) SceneGradients.homeTint(dark) else emptyList()
        val shades = bands.map { band ->
            val picture = lightness.between(band.from, band.to) * if (mode == SceneMode.HOME && dark) BlurMath.DARK_DIM else 1f
            (0..4).maxOf { step ->
                val at = band.from + (band.to - band.from) * step / 4
                val shade = if (mode == SceneMode.HOME) SceneGradients.alphaAt(SceneGradients.homeShadeBand, at) else SceneGradients.alphaAt(SceneGradients.playerShade, at)
                val top = if (mode == SceneMode.HOME && at < 0.16f) SceneGradients.alphaAt(tint, at) else 0f
                // The light wash over the lower part comes on top and lightens what is behind the text further.
                val wash = if (mode == SceneMode.HOME && at > 0.18f && !dark) SceneGradients.alphaAt(tint, at) else 0f
                val through = (1 - shade) * (1 - top)
                if (needed(picture, through, band.contrast) == 0f) 0f
                else needed(picture * through * (1 - wash) + wash, 1f, band.contrast)
            }
        }
        if (shades.all { it == 0f }) return emptyList()
        fun black(alpha: Float) = (alpha * 255).roundToInt().toLong() shl 24
        val stops = ArrayList<SceneStop>()
        bands.forEachIndexed { i, band ->
            if (i == 0 && band.from > 0f) stops += SceneStop(0f, black(shades[i]))
            // Far apart, the picture between two texts stays clear.
            val gap = if (i == 0) 0f else band.from - bands[i - 1].to
            if (gap > 2 * FADE) {
                stops += SceneStop(bands[i - 1].to + FADE, 0L)
                stops += SceneStop(band.from - FADE, 0L)
            }
            stops += SceneStop(band.from, black(shades[i]))
            stops += SceneStop(band.to, black(shades[i]))
        }
        if (mode == SceneMode.HOME) stops += SceneStop(bands.last().to + FADE, 0L)
        if (stops.last().position < 1f) stops += SceneStop(1f, stops.last().argb)
        return stops
    }

    /**
     * Whether anywhere the lyrics stand, the open list's lower part included, the picture itself is too light for
     * small white text.
     */
    fun lightUnderLyrics(lightness: SceneLightness): Boolean = needed(lightness.between(0.15f, 0.82f), 1f, TEXT_CONTRAST) > 0f

    /** Alpha of black over a picture of sRGB value [picture], of which existing shades let [through] pass. */
    internal fun needed(picture: Float, through: Float, contrast: Float): Float {
        val allowed = SceneLightness.toSrgb(1.05f / contrast - 0.05f)
        val now = picture * through
        return if (now <= allowed) 0f else 1f - allowed / now
    }
}
