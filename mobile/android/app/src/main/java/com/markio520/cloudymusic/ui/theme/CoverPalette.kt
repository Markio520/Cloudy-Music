package com.markio520.cloudymusic.ui.theme

import android.content.Context
import android.graphics.Bitmap
import android.graphics.drawable.BitmapDrawable
import androidx.compose.ui.graphics.Color
import coil.imageLoader
import coil.request.ImageRequest
import kotlin.math.abs
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/**
 * Generates dark ambient gradients and light/dark accents from the strongest
 * hue groups of an album cover Bitmap
 * (or a deterministic harmonic palette when no cover image is embedded).
 */
data class AmbientPalette(
    val primaryGlow: Color,
    val secondaryGlow: Color,
    val deepBase: Color,
    val accentLight: Color = Color(0xFFE14249),
    val accentDark: Color = Color(0xFFF0585B),
)

object CoverPaletteExtractor {

    private val harmonicSeeds = listOf(
        AmbientPalette(Color(0xFF1F3B63), Color(0xFF16253E), Color(0xFF090D16), Color(0xFF2E6AC6), Color(0xFF5A97F0)),
        AmbientPalette(Color(0xFF3E294D), Color(0xFF21182F), Color(0xFF0C0A12), Color(0xFF6A4BC2), Color(0xFF967AE6)),
        AmbientPalette(Color(0xFF1A4346), Color(0xFF11282B), Color(0xFF080F11), Color(0xFF207A7A), Color(0xFF45B0B0)),
        AmbientPalette(Color(0xFF4A3123), Color(0xFF281B15), Color(0xFF0F0B0A), Color(0xFFC46343), Color(0xFFE38A6B)),
        AmbientPalette(Color(0xFF273754), Color(0xFF182233), Color(0xFF0A0D14), Color(0xFF3D6AA8), Color(0xFF6FA3E8)),
        AmbientPalette(Color(0xFF442636), Color(0xFF25151E), Color(0xFF0D090C), Color(0xFFC24877), Color(0xFFE676A1)),
    )

    fun fallbackFor(seed: String): AmbientPalette {
        val idx = abs(seed.hashCode() % harmonicSeeds.size)
        return harmonicSeeds[idx]
    }

    suspend fun load(context: Context, uri: String): AmbientPalette? = withContext(Dispatchers.IO) {
        val request = ImageRequest.Builder(context).data(uri).size(128).allowHardware(false).crossfade(false).build()
        val image = context.imageLoader.execute(request).drawable as? BitmapDrawable
        extractFromBitmap(image?.bitmap)
    }

    fun extractFromBitmap(bitmap: Bitmap?): AmbientPalette? {
        if (bitmap == null || bitmap.isRecycled || bitmap.width <= 0 || bitmap.height <= 0) return null
        val stepX = (bitmap.width / 12).coerceAtLeast(1)
        val stepY = (bitmap.height / 12).coerceAtLeast(1)
        // Group by hue before averaging. Complementary colours must not cancel to grey.
        val weights = FloatArray(12)
        val hues = FloatArray(12)
        val saturations = FloatArray(12)
        val values = FloatArray(12)
        val hsv = FloatArray(3)
        var visible = false
        for (y in 0 until bitmap.height step stepY) {
            for (x in 0 until bitmap.width step stepX) {
                val pixel = bitmap.getPixel(x, y)
                val alpha = pixel ushr 24
                if (alpha == 0) continue
                visible = true
                android.graphics.Color.colorToHSV(pixel, hsv)
                val chroma = hsv[1] * hsv[2]
                if (chroma < 0.06f) continue
                val index = (hsv[0] / 30f).toInt().coerceIn(0, 11)
                val weight = alpha * chroma
                weights[index] += weight
                hues[index] += hsv[0] * weight
                saturations[index] += hsv[1] * weight
                values[index] += hsv[2] * weight
            }
        }
        if (!visible) return null
        val main = weights.indices.maxBy { weights[it] }
        if (weights[main] == 0f) {
            // Monochrome artwork has no reliable hue.
            return AmbientPalette(Color(0xFF404045), Color(0xFF25252A), Color(0xFF101013))
        }
        val second = weights.indices.filter { abs(it - main) in 2..10 }
            .maxBy { weights[it] }.takeIf { weights[it] >= weights[main] * 0.18f } ?: main
        fun tone(index: Int, saturation: Float, value: Float): Color {
            val weight = weights[index]
            val hue = hues[index] / weight
            val sat = (saturations[index] / weight).coerceIn(0.36f, 0.84f)
            return Color.hsv(hue.coerceIn(0f, 360f), sat * saturation, value)
        }
        val brightness = (values[main] / weights[main] * 0.48f).coerceIn(0.32f, 0.48f)
        return AmbientPalette(
            primaryGlow = tone(main, 1f, brightness),
            secondaryGlow = tone(second, 0.88f, brightness * 0.63f),
            deepBase = tone(main, 0.67f, 0.095f),
            accentLight = tone(main, 1f, 0.72f),
            accentDark = tone(main, 0.75f, 0.94f),
        )
    }
}
