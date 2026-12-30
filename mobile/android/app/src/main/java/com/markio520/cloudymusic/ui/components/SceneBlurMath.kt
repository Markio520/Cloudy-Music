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
 * Per-scene harmonic palette for the Plan A+ home cloud-mist dissolve:
 * - [canvasRgb]: clean page tint the lower half dissolves into (100% opaque below ~68%)
 * - [glowRgb]: soft atmospheric halo hovering behind the four entry tiles
 * - [scrimRgb]: hue-matched shadow behind white hero text (replaces flat grey/black clashes)
 */
data class SceneTintPalette(
    val canvasRgb: Long,
    val glowRgb: Long,
    val scrimRgb: Long,
) {
    companion object {
        fun forScene(sceneId: String?, dark: Boolean): SceneTintPalette = if (!dark) {
            when (sceneId) {
                "sunny" -> SceneTintPalette(0xF5F8FCL, 0xBCDDF8L, 0x123866L)
                "sunset" -> SceneTintPalette(0xFAF7F6L, 0xF2C6BAL, 0x2E243AL)
                "night" -> SceneTintPalette(0xF4F6FBL, 0xB0C4F0L, 0x0A142CL)
                "seaside" -> SceneTintPalette(0xF3F8F9L, 0xB2DCE4L, 0x103640L)
                "rain" -> SceneTintPalette(0xF4F7FAL, 0xB8CCE0L, 0x142638L)
                "meadow" -> SceneTintPalette(0xF4F8F5L, 0xC2DEC8L, 0x1C3428L)
                else -> SceneTintPalette(0xF6F8FBL, 0xD4DFEEL, 0x18202CL)
            }
        } else {
            when (sceneId) {
                "sunny" -> SceneTintPalette(0x0C121BL, 0x386EAEL, 0x080D14L)
                "sunset" -> SceneTintPalette(0x131017L, 0xA46A70L, 0x100B12L)
                "night" -> SceneTintPalette(0x0A0E18L, 0x4264A8L, 0x060A12L)
                "seaside" -> SceneTintPalette(0x0B1317L, 0x327684L, 0x081014L)
                "rain" -> SceneTintPalette(0x0D131AL, 0x46688AL, 0x090E14L)
                "meadow" -> SceneTintPalette(0x0D1511L, 0x3E765AL, 0x09100CL)
                else -> SceneTintPalette(0x0F1116L, 0x485670L, 0x0A0C10L)
            }
        }
    }
}

/**
 * Gradient recipes for the home & player scenes, kept as plain data so stops can be unit-tested
 * and shared by the Compose renderer.
 *
 * HOME (Plan A+ optical cloud-mist dissolve): the upper ~30% stays completely sharp and clear;
 * a hue-matched shade band sits strictly behind the 每日推荐 hero (never overlapping the light wash,
 * preventing any muddy grey stripe); below the subtitle (~36%), two progressive blur copies with
 * subtle light lift dissolve smoothly via S-curve ramps into a clean, scene-tinted page canvas.
 */
object SceneGradients {
    private const val BLACK = 0x000000L
    private const val TINT_LIGHT = 0xF5F8FCL
    private const val TINT_DARK = 0x0C121BL
    private const val SCRIM_LIGHT = 0x123866L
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

    /** Light blur layer ([BlurMath.HOME_BLUR_NEAR_DP]) mask (DstIn): starts at 30%, full from 47%. */
    val homeBlurMaskNear: List<SceneStop> =
        listOf(SceneStop(0f, c(0f, BLACK))) + eased(0.30f, 0.47f, 0f, 1f) + SceneStop(1f, c(1f, BLACK))

    /** Strong blur layer ([BlurMath.HOME_BLUR_DP]) mask, drawn above the light one: 38% → 58%. */
    val homeBlurMaskFar: List<SceneStop> =
        listOf(SceneStop(0f, c(0f, BLACK))) + eased(0.38f, 0.58f, 0f, 1f) + SceneStop(1f, c(1f, BLACK))

    /** Soft hue-matched shade strictly behind the 每日推荐 line (ends before the light wash starts). */
    fun homeShadeBand(scrimRgb: Long = SCRIM_LIGHT, peak: Float = 0.22f): List<SceneStop> =
        eased(0.19f, 0.315f, 0f, peak, scrimRgb) + eased(0.315f, 0.39f, peak, 0f, scrimRgb).drop(1)

    val homeShadeBand: List<SceneStop> = homeShadeBand(BLACK, 0.20f)

    /**
     * Status-bar darkening at the top (0%–13%), crystal-clear scenic window (13%–36%), then an
     * optical S-curve cloud-mist dissolve into a clean, scene-harmonized canvas below.
     */
    fun homeTint(
        dark: Boolean,
        canvasRgb: Long = if (dark) TINT_DARK else TINT_LIGHT,
        scrimRgb: Long = if (dark) BLACK else SCRIM_LIGHT,
    ): List<SceneStop> {
        val top = if (dark) 0.26f else 0.20f
        return if (!dark) {
            eased(0f, 0.13f, top, 0f, scrimRgb) +
                eased(0.365f, 0.46f, 0f, 0.56f, canvasRgb) +
                eased(0.46f, 0.57f, 0.56f, 0.95f, canvasRgb).drop(1) +
                eased(0.57f, 0.65f, 0.95f, 1f, canvasRgb).drop(1) +
                SceneStop(1f, c(1f, canvasRgb))
        } else {
            eased(0f, 0.13f, top, 0f, BLACK) +
                eased(0.355f, 0.48f, 0f, 0.62f, canvasRgb) +
                eased(0.48f, 0.62f, 0.62f, 0.95f, canvasRgb).drop(1) +
                eased(0.62f, 0.74f, 0.95f, 1f, canvasRgb).drop(1) +
                SceneStop(1f, c(1f, canvasRgb))
        }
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
    /** Strong frosted blur (design: 28dp blur for silky cloud mist). */
    const val HOME_BLUR_DP = 28f
    /** Lighter first blur step that feathers the sharp → frosted transition. */
    const val HOME_BLUR_NEAR_DP = 10f
    const val SATURATION = 1.24f
    /** Light mode keeps gentle airy color without muddying into grey. */
    const val SATURATION_LIGHT = 0.92f
    /** Light mode lifts the blurred mist slightly so clouds dissolve into bright sunlit silk. */
    const val LIGHT_BLUR_LIFT = 1.08f
    /** Dark mode: keeps the top hero luminous and jewel-like instead of dull grey-dark. */
    const val DARK_DIM = 0.80f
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

    private const val FADE = 0.08f

    private class Band(val from: Float, val to: Float, val contrast: Float)

    /** Status bar and greeting; 每日推荐. */
    private val home = listOf(Band(0f, 0.11f, LARGE_TEXT_CONTRAST), Band(0.28f, 0.37f, TEXT_CONTRAST))

    /** Title and artist; the lyric; the controls. */
    private val player = listOf(
        Band(0.03f, 0.11f, TEXT_CONTRAST),
        Band(0.15f, 0.36f, TEXT_CONTRAST),
        Band(0.80f, 0.97f, TEXT_CONTRAST),
    )

    fun extra(
        lightness: SceneLightness,
        mode: SceneMode,
        dark: Boolean,
        scrimRgb: Long = 0x000000L,
        includeHeroBand: Boolean = true,
    ): List<SceneStop> {
        val bands = if (mode == SceneMode.HOME) {
            if (includeHeroBand) home else home.take(1)
        } else player
        val tint = if (mode == SceneMode.HOME) SceneGradients.homeTint(dark) else emptyList()
        val shades = bands.map { band ->
            val picture = lightness.between(band.from, band.to) * if (mode == SceneMode.HOME && dark) BlurMath.DARK_DIM else 1f
            (0..4).maxOf { step ->
                val at = band.from + (band.to - band.from) * step / 4
                val shade = if (mode == SceneMode.HOME) SceneGradients.alphaAt(SceneGradients.homeShadeBand, at) else SceneGradients.alphaAt(SceneGradients.playerShade, at)
                val top = if (mode == SceneMode.HOME && at < 0.13f) SceneGradients.alphaAt(tint, at) else 0f
                // The light wash over the lower part comes on top and lightens what is behind the text further.
                val wash = if (mode == SceneMode.HOME && at > 0.35f && !dark) SceneGradients.alphaAt(tint, at) else 0f
                val through = (1 - shade) * (1 - top)
                if (needed(picture, through, band.contrast) == 0f) 0f
                else needed(picture * through * (1 - wash) + wash, 1f, band.contrast)
            }
        }
        if (shades.all { it == 0f }) return emptyList()
        val rgb = scrimRgb and 0xFFFFFFL
        fun veil(alpha: Float) = ((alpha.coerceIn(0f, 1f) * 255).roundToInt().toLong() shl 24) or rgb
        val stops = ArrayList<SceneStop>()
        fun append(list: List<SceneStop>) {
            for (s in list) {
                if (stops.isEmpty() || s.position > stops.last().position + 1e-4f) stops += s
            }
        }
        bands.forEachIndexed { i, band ->
            if (i == 0 && band.from > 0f) append(listOf(SceneStop(0f, veil(shades[i]))))
            if (i > 0) {
                val prev = bands[i - 1]
                val gap = band.from - prev.to
                if (gap > 2 * FADE) {
                    append(SceneGradients.eased(prev.to, prev.to + FADE, shades[i - 1], 0f, rgb, steps = 5))
                    append(SceneGradients.eased(band.from - FADE, band.from, 0f, shades[i], rgb, steps = 5))
                } else {
                    append(SceneGradients.eased(prev.to, band.from, shades[i - 1], shades[i], rgb, steps = 5))
                }
            }
            append(listOf(SceneStop(band.from, veil(shades[i])), SceneStop(band.to, veil(shades[i]))))
        }
        if (mode == SceneMode.HOME) {
            val end = (bands.last().to + FADE).coerceAtMost(1f)
            append(SceneGradients.eased(bands.last().to, end, shades.last(), 0f, rgb, steps = 5))
        }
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
