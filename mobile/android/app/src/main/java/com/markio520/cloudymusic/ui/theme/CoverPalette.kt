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
 * Generates serene, low-saturation ambient gradient colors and calibrated
 * light/dark dynamic accents from an album cover Bitmap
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
        val request = ImageRequest.Builder(context).data(uri).size(128).allowHardware(false).build()
        val image = context.imageLoader.execute(request).drawable as? BitmapDrawable
        extractFromBitmap(image?.bitmap)
    }

    fun extractFromBitmap(bitmap: Bitmap?): AmbientPalette? {
        if (bitmap == null || bitmap.isRecycled || bitmap.width <= 0 || bitmap.height <= 0) return null
        val stepX = (bitmap.width / 12).coerceAtLeast(1)
        val stepY = (bitmap.height / 12).coerceAtLeast(1)
        var rSum = 0L
        var gSum = 0L
        var bSum = 0L
        var count = 0L
        var vibrantR = 180
        var vibrantG = 72
        var vibrantB = 82
        var bestScore = -1

        var y = 0
        while (y < bitmap.height) {
            var x = 0
            while (x < bitmap.width) {
                val px = bitmap.getPixel(x, y)
                // Transparent padding is not part of the art: sampling its RGB
                // as black would darken the entire player and bias the accent.
                val alpha = px ushr 24
                if (alpha == 0) {
                    x += stepX
                    continue
                }
                val r = (px shr 16) and 0xFF
                val g = (px shr 8) and 0xFF
                val b = px and 0xFF
                rSum += r * alpha
                gSum += g * alpha
                bSum += b * alpha
                count += alpha
                val maxC = maxOf(r, g, b)
                val minC = minOf(r, g, b)
                val sat = maxC - minC
                val lum = (r * 299 + g * 587 + b * 114) / 1000
                // Favor rich mid-tone colors for ambient glow & cover accent
                val score = if (lum in 35..215) (sat * 2 + (128 - abs(lum - 120))) * alpha else 0
                if (score > bestScore) {
                    bestScore = score
                    vibrantR = r
                    vibrantG = g
                    vibrantB = b
                }
                x += stepX
            }
            y += stepY
        }
        if (count == 0L) return null
        val avgR = (rSum / count).toInt()
        val avgG = (gSum / count).toInt()
        val avgB = (bSum / count).toInt()

        // Clamp luminance softly so player foreground text always stays ultra-legible.
        val p1 = Color(
            red = (vibrantR * 0.52f / 255f).coerceIn(0.06f, 0.42f),
            green = (vibrantG * 0.52f / 255f).coerceIn(0.06f, 0.42f),
            blue = (vibrantB * 0.52f / 255f).coerceIn(0.08f, 0.48f),
            alpha = 1f,
        )
        val p2 = Color(
            red = (avgR * 0.30f / 255f).coerceIn(0.04f, 0.24f),
            green = (avgG * 0.30f / 255f).coerceIn(0.04f, 0.24f),
            blue = (avgB * 0.30f / 255f).coerceIn(0.05f, 0.28f),
            alpha = 1f,
        )
        val base = Color(
            red = (avgR * 0.08f / 255f).coerceIn(0.03f, 0.09f),
            green = (avgG * 0.08f / 255f).coerceIn(0.03f, 0.09f),
            blue = (avgB * 0.08f / 255f).coerceIn(0.04f, 0.11f),
            alpha = 1f,
        )

        // Calibrate readable light & dark cover accent colors
        val vr = vibrantR / 255f
        val vg = vibrantG / 255f
        val vb = vibrantB / 255f
        val accentLight = Color(
            red = (vr * 0.78f).coerceIn(0.14f, 0.80f),
            green = (vg * 0.78f).coerceIn(0.14f, 0.72f),
            blue = (vb * 0.78f).coerceIn(0.16f, 0.82f),
            alpha = 1f,
        )
        val accentDark = Color(
            red = (vr * 0.85f + 0.18f).coerceIn(0.32f, 0.94f),
            green = (vg * 0.85f + 0.18f).coerceIn(0.32f, 0.90f),
            blue = (vb * 0.85f + 0.18f).coerceIn(0.36f, 0.95f),
            alpha = 1f,
        )
        return AmbientPalette(
            primaryGlow = p1,
            secondaryGlow = p2,
            deepBase = base,
            accentLight = accentLight,
            accentDark = accentDark,
        )
    }
}
