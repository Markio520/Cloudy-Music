package com.markio520.cloudymusic.ui.components

import android.util.LruCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Canvas
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathOperation
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.CanvasDrawScope
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.LayoutDirection
import com.markio520.cloudymusic.data.scene.BuiltinScenes
import kotlin.random.Random

/**
 * Built-in illustrated scenes (晴空 / 海边 / 落日 / 夜空 / 雨天 / 山野), drawn procedurally with layered
 * gradients and simple shapes so no third-party photos ship in the public repository.
 * Scenes are rendered once into an [ImageBitmap] (cached) so they can be cropped, blurred and
 * animated like any photo. All geometry is relative to the canvas, with `u` = width / 400.
 */
object BuiltinSceneArt {
    private val cache = object : LruCache<String, ImageBitmap>(24 * 1024 * 1024) {
        override fun sizeOf(key: String, value: ImageBitmap) = value.width * value.height * 4
    }

    /** Renders (or returns a cached copy of) scene [id] at [width]×[height] pixels. Thread-safe; call off the main thread. */
    fun render(id: String, width: Int, height: Int): ImageBitmap {
        val key = "$id@${width}x$height"
        cache.get(key)?.let { return it }
        val bitmap = ImageBitmap(width.coerceAtLeast(1), height.coerceAtLeast(1))
        CanvasDrawScope().draw(Density(1f), LayoutDirection.Ltr, Canvas(bitmap), Size(width.toFloat(), height.toFloat())) {
            drawScene(id)
        }
        cache.put(key, bitmap)
        return bitmap
    }

    fun DrawScope.drawScene(id: String) {
        when (BuiltinScenes.byId(id)?.id ?: BuiltinScenes.DEFAULT_ID) {
            "seaside" -> seaside()
            "sunset" -> sunset()
            "night" -> night()
            "rain" -> rain()
            "meadow" -> meadow()
            else -> sunny()
        }
    }

    // ---------------------------------------------------------------- scenes

    private fun DrawScope.sunny() {
        val w = size.width
        val h = size.height
        val u = w / 400f
        drawRect(vertical(0f to Color(0xFF2B6BCF), 0.42f to Color(0xFF4F97E2), 0.74f to Color(0xFF9CCDF2), 1f to Color(0xFFD9EEFA)))
        glow(Offset(w * 0.8f, h * 0.12f), w * 0.75f, Color(0xFFFFF7DE), 0.85f)
        drawCircle(Color(0xFFFFFDF3), radius = 26f * u, center = Offset(w * 0.8f, h * 0.12f))
        cloud(Offset(w * 0.22f, h * 0.2f), 1.25f * u, 0.95f)
        cloud(Offset(w * 0.78f, h * 0.33f), 0.9f * u, 0.9f)
        cloud(Offset(w * 0.12f, h * 0.48f), 1.5f * u, 0.92f)
        cloud(Offset(w * 0.86f, h * 0.58f), 1.2f * u, 0.95f)
        cloud(Offset(w * 0.44f, h * 0.7f), 1.9f * u, 0.97f)
        ridge(h * 0.86f, 18f * u, seed = 3, color = Color(0xFF7FA9C4))
        ridge(h * 0.91f, 14f * u, seed = 7, color = Color(0xFF5E8E78))
        ridge(h * 0.95f, 10f * u, seed = 11, color = Color(0xFF41715A))
    }

    private fun DrawScope.seaside() {
        val w = size.width
        val h = size.height
        val u = w / 400f
        val horizon = h * 0.56f
        drawRect(vertical(0f to Color(0xFF5FAEE3), 0.3f to Color(0xFF93CBEE), 0.5f to Color(0xFFDCEEF4), 0.56f to Color(0xFFF6E7D2), 1f to Color(0xFFF6E7D2)))
        cloud(Offset(w * 0.75f, h * 0.18f), 1.0f * u, 0.85f)
        cloud(Offset(w * 0.2f, h * 0.3f), 0.8f * u, 0.7f)
        glow(Offset(w * 0.3f, horizon - 30f * u), w * 0.5f, Color(0xFFFFF1D0), 0.8f)
        drawCircle(Color(0xFFFFF8E6), radius = 18f * u, center = Offset(w * 0.3f, horizon - 30f * u))
        // Sea
        drawRect(
            brush = vertical(0f to Color(0xFF6CC0D6), 0.4f to Color(0xFF3796B8), 1f to Color(0xFF1C6A90), top = horizon, bottom = h * 0.82f),
            topLeft = Offset(0f, horizon),
            size = Size(w, h * 0.82f - horizon),
        )
        // Sun glitter
        val rnd = Random(5)
        for (i in 0 until 46) {
            val t = i / 46f
            val y = horizon + 4f * u + t * (h * 0.24f)
            val len = (10f + rnd.nextFloat() * 26f) * u * (1f - t * 0.4f)
            val x = w * 0.3f + (rnd.nextFloat() - 0.5f) * (20f + 90f * t) * u
            drawLine(Color.White.copy(alpha = 0.55f * (1f - t)), Offset(x - len / 2, y), Offset(x + len / 2, y), strokeWidth = 1.6f * u, cap = StrokeCap.Round)
        }
        // Wave lines
        for (i in 0 until 40) {
            val y = horizon + rnd.nextFloat() * (h * 0.82f - horizon)
            val depth = (y - horizon) / (h * 0.82f - horizon)
            val len = (12f + rnd.nextFloat() * 40f) * u * (0.5f + depth)
            val x = rnd.nextFloat() * w
            drawLine(Color.White.copy(alpha = 0.10f + 0.18f * depth), Offset(x, y), Offset(x + len, y), strokeWidth = (0.8f + depth * 1.6f) * u, cap = StrokeCap.Round)
        }
        // Wet sand, foam line, dry sand
        val shore = ridgePath(h * 0.81f, 8f * u, seed = 9)
        drawPath(shore, vertical(0f to Color(0xFFCDB48A), 1f to Color(0xFFE2C995), top = h * 0.8f, bottom = h))
        val dry = ridgePath(h * 0.86f, 10f * u, seed = 4)
        drawPath(dry, vertical(0f to Color(0xFFEBD7AE), 1f to Color(0xFFDCC092), top = h * 0.85f, bottom = h))
        drawPath(ridgeLine(h * 0.81f, 8f * u, seed = 9), Color.White.copy(alpha = 0.75f), style = androidx.compose.ui.graphics.drawscope.Stroke(width = 3f * u, cap = StrokeCap.Round))
    }

    private fun DrawScope.sunset() {
        val w = size.width
        val h = size.height
        val u = w / 400f
        drawRect(vertical(0f to Color(0xFF231F4E), 0.28f to Color(0xFF5E3577), 0.46f to Color(0xFFB64E6E), 0.6f to Color(0xFFEE8450), 0.72f to Color(0xFFFFC56E), 1f to Color(0xFFFFC56E)))
        val sun = Offset(w * 0.52f, h * 0.68f)
        glow(sun, w * 0.95f, Color(0xFFFFD58A), 0.9f)
        drawCircle(Color(0xFFFFEBC0), radius = 52f * u, center = sun)
        // Cloud streaks
        val rnd = Random(21)
        for (i in 0 until 9) {
            val y = h * (0.3f + rnd.nextFloat() * 0.32f)
            val x = rnd.nextFloat() * w * 0.8f - w * 0.1f
            val len = (90f + rnd.nextFloat() * 160f) * u
            drawLine(Color(0xFFFFB38A).copy(alpha = 0.08f + rnd.nextFloat() * 0.14f), Offset(x, y), Offset(x + len, y), strokeWidth = (2.5f + rnd.nextFloat() * 4f) * u, cap = StrokeCap.Round)
        }
        ridge(h * 0.7f, 26f * u, seed = 2, color = Color(0xFF8C3F63).copy(alpha = 0.9f))
        ridge(h * 0.76f, 20f * u, seed = 6, color = Color(0xFF4D2448))
        ridge(h * 0.84f, 16f * u, seed = 14, color = Color(0xFF26142F))
        // Tree silhouettes on the front ridge
        for (i in 0 until 7) {
            val x = w * (0.62f + i * 0.045f)
            val base = h * 0.84f - 6f * u
            val r = (9f + (i % 3) * 4f) * u
            drawLine(Color(0xFF1A0E22), Offset(x, base), Offset(x, base - r * 2.2f), strokeWidth = 2.4f * u)
            drawCircle(Color(0xFF1A0E22), radius = r, center = Offset(x, base - r * 2.4f))
        }
        // Birds
        for ((bx, by, s) in listOf(Triple(0.24f, 0.36f, 1f), Triple(0.3f, 0.33f, 0.8f), Triple(0.35f, 0.38f, 0.7f))) {
            val c = Offset(w * bx, h * by)
            val r = 7f * u * s
            drawLine(Color(0xFF2A1A35), c, Offset(c.x - r, c.y - r * 0.6f), strokeWidth = 1.8f * u, cap = StrokeCap.Round)
            drawLine(Color(0xFF2A1A35), c, Offset(c.x + r, c.y - r * 0.6f), strokeWidth = 1.8f * u, cap = StrokeCap.Round)
        }
    }

    private fun DrawScope.night() {
        val w = size.width
        val h = size.height
        val u = w / 400f
        drawRect(vertical(0f to Color(0xFF040716), 0.45f to Color(0xFF0D1940), 0.75f to Color(0xFF213872), 1f to Color(0xFF2C477E)))
        // Milky way: a rotated, squashed radial glow
        rotate(-28f, pivot = Offset(w * 0.5f, h * 0.38f)) {
            scale(1f, 0.22f, pivot = Offset(w * 0.5f, h * 0.38f)) {
                drawCircle(
                    Brush.radialGradient(
                        listOf(Color(0x55A9B8FF), Color(0x22808FD8), Color.Transparent),
                        center = Offset(w * 0.5f, h * 0.38f),
                        radius = w * 1.1f,
                    ),
                    radius = w * 1.1f,
                    center = Offset(w * 0.5f, h * 0.38f),
                )
            }
        }
        val rnd = Random(42)
        for (i in 0 until 220) {
            val x = rnd.nextFloat() * w
            val y = rnd.nextFloat() * h * 0.78f
            val r = (0.5f + rnd.nextFloat() * rnd.nextFloat() * 1.6f) * u
            drawCircle(Color.White.copy(alpha = 0.25f + rnd.nextFloat() * 0.75f), radius = r, center = Offset(x, y))
        }
        for (i in 0 until 6) {
            val c = Offset(rnd.nextFloat() * w, rnd.nextFloat() * h * 0.6f)
            glow(c, 10f * u, Color(0xFFDDE6FF), 0.7f)
            drawCircle(Color.White, radius = 1.8f * u, center = c)
        }
        // Crescent moon
        val moon = Offset(w * 0.74f, h * 0.16f)
        val mr = 26f * u
        glow(moon, mr * 4f, Color(0xFFFFF4D6), 0.35f)
        val crescent = Path().apply {
            op(
                Path().apply { addOval(androidx.compose.ui.geometry.Rect(moon, mr)) },
                Path().apply { addOval(androidx.compose.ui.geometry.Rect(Offset(moon.x + mr * 0.45f, moon.y - mr * 0.25f), mr * 0.92f)) },
                PathOperation.Difference,
            )
        }
        drawPath(crescent, Color(0xFFFFF3CF))
        // Mountains and a still lake
        peaks(h * 0.78f, listOf(0f to 0.70f, 0.18f to 0.62f, 0.34f to 0.69f, 0.55f to 0.58f, 0.75f to 0.67f, 1f to 0.6f), Color(0xFF182650))
        peaks(h * 0.84f, listOf(0f to 0.76f, 0.22f to 0.7f, 0.45f to 0.77f, 0.68f to 0.69f, 0.88f to 0.75f, 1f to 0.72f), Color(0xFF0A1230))
        drawRect(vertical(0f to Color(0xFF0E1A3C), 1f to Color(0xFF060A1C), top = h * 0.84f, bottom = h), topLeft = Offset(0f, h * 0.84f), size = Size(w, h * 0.16f))
        for (i in 0 until 14) {
            val y = h * (0.86f + i * 0.009f)
            val len = (30f + rnd.nextFloat() * 60f) * u
            drawLine(Color(0xFFFFF3CF).copy(alpha = 0.16f * (1f - i / 14f)), Offset(moon.x - len / 2, y), Offset(moon.x + len / 2, y), strokeWidth = 1.4f * u, cap = StrokeCap.Round)
        }
    }

    private fun DrawScope.rain() {
        val w = size.width
        val h = size.height
        val u = w / 400f
        drawRect(vertical(0f to Color(0xFF36424F), 0.4f to Color(0xFF5E6D7E), 0.68f to Color(0xFF8D9AA7), 1f to Color(0xFF46515D)))
        // Heavy clouds
        val rnd = Random(8)
        for (i in 0 until 26) {
            val c = Offset(rnd.nextFloat() * w * 1.2f - w * 0.1f, h * (0.02f + rnd.nextFloat() * 0.22f))
            drawCircle(Color(0xFF2B3542).copy(alpha = 0.35f + rnd.nextFloat() * 0.3f), radius = (40f + rnd.nextFloat() * 70f) * u, center = c)
        }
        // Distant skyline in the mist
        var x = -10f * u
        val base = h * 0.74f
        while (x < w) {
            val bw = (18f + rnd.nextFloat() * 34f) * u
            val bh = (40f + rnd.nextFloat() * 150f) * u
            drawRect(Color(0xFF56626F).copy(alpha = 0.9f), topLeft = Offset(x, base - bh), size = Size(bw, bh + h))
            for (k in 0 until (bh / (14f * u)).toInt()) {
                if (rnd.nextFloat() < 0.25f) {
                    drawRect(Color(0xFFF3D48C).copy(alpha = 0.55f), topLeft = Offset(x + 4f * u + rnd.nextFloat() * (bw - 10f * u), base - bh + 8f * u + k * 14f * u), size = Size(3f * u, 4f * u))
                }
            }
            x += bw + 2f * u
        }
        drawRect(vertical(0f to Color(0x00DDE4EA), 1f to Color(0x4DDDE4EA), top = h * 0.52f, bottom = base), topLeft = Offset(0f, h * 0.52f), size = Size(w, base - h * 0.52f))
        // Wet street with reflections
        drawRect(vertical(0f to Color(0xFF4F5B68), 1f to Color(0xFF2B333C), top = base, bottom = h), topLeft = Offset(0f, base), size = Size(w, h - base))
        for (i in 0 until 30) {
            val rx = rnd.nextFloat() * w
            val len = (20f + rnd.nextFloat() * 80f) * u
            drawLine(Color(0xFFF3D48C).copy(alpha = 0.05f + rnd.nextFloat() * 0.08f), Offset(rx, base + 6f * u), Offset(rx, base + 6f * u + len), strokeWidth = (1f + rnd.nextFloat() * 1.5f) * u, cap = StrokeCap.Round)
        }
        // Rain streaks
        for (i in 0 until 320) {
            val sx = rnd.nextFloat() * (w + 60f * u)
            val sy = rnd.nextFloat() * h
            val len = (14f + rnd.nextFloat() * 26f) * u
            drawLine(Color.White.copy(alpha = 0.10f + rnd.nextFloat() * 0.22f), Offset(sx, sy), Offset(sx - len * 0.26f, sy + len), strokeWidth = (0.6f + rnd.nextFloat() * 0.8f) * u, cap = StrokeCap.Round)
        }
    }

    private fun DrawScope.meadow() {
        val w = size.width
        val h = size.height
        val u = w / 400f
        drawRect(vertical(0f to Color(0xFF6DB6E4), 0.35f to Color(0xFFB4DDF2), 0.55f to Color(0xFFF2EFE2), 1f to Color(0xFFF2EFE2)))
        cloud(Offset(w * 0.3f, h * 0.14f), 0.9f * u, 0.8f)
        cloud(Offset(w * 0.82f, h * 0.24f), 0.7f * u, 0.7f)
        // Snowy range
        val farPeaks = listOf(0f to 0.5f, 0.14f to 0.41f, 0.27f to 0.47f, 0.42f to 0.35f, 0.58f to 0.45f, 0.74f to 0.38f, 0.9f to 0.46f, 1f to 0.43f)
        peaks(h * 0.62f, farPeaks, Color(0xFF8DA3BC))
        for (i in 1 until farPeaks.size - 1) {
            val (px, py) = farPeaks[i]
            val (lx, ly) = farPeaks[i - 1]
            val (rx, ry) = farPeaks[i + 1]
            if (py > ly || py > ry) continue
            val cap = 0.28f
            val tip = Offset(w * px, h * py)
            val left = Offset(w * (px + (lx - px) * cap), h * (py + (ly - py) * cap))
            val right = Offset(w * (px + (rx - px) * cap), h * (py + (ry - py) * cap))
            val snow = Path().apply {
                moveTo(tip.x, tip.y)
                lineTo(right.x, right.y)
                lineTo((tip.x + right.x) / 2f, right.y - 4f * u)
                lineTo(tip.x, (tip.y + left.y) / 2f + 6f * u)
                lineTo((tip.x + left.x) / 2f, left.y - 3f * u)
                lineTo(left.x, left.y)
                close()
            }
            drawPath(snow, Color(0xFFF7FAFC))
        }
        peaks(h * 0.66f, listOf(0f to 0.56f, 0.2f to 0.5f, 0.38f to 0.57f, 0.6f to 0.49f, 0.8f to 0.56f, 1f to 0.52f), Color(0xFF6C88A2))
        ridge(h * 0.64f, 16f * u, seed = 5, color = Color(0xFFA5C985))
        ridge(h * 0.72f, 20f * u, seed = 13, color = Color(0xFF79AD5F))
        // Conifers on the middle hill
        val rnd = Random(17)
        for (i in 0 until 16) {
            val tx = rnd.nextFloat() * w
            val ty = h * (0.73f + rnd.nextFloat() * 0.04f)
            val th = (18f + rnd.nextFloat() * 22f) * u
            val tree = Path().apply {
                moveTo(tx, ty - th)
                lineTo(tx + th * 0.32f, ty)
                lineTo(tx - th * 0.32f, ty)
                close()
            }
            drawPath(tree, Color(0xFF2F5E36))
        }
        ridge(h * 0.8f, 16f * u, seed = 23, color = Color(0xFF55904A))
        drawRect(vertical(0f to Color(0x0045803F), 1f to Color(0xFF3C7438), top = h * 0.8f, bottom = h), topLeft = Offset(0f, h * 0.8f), size = Size(w, h * 0.2f))
        // Flowers in the foreground
        val flowerColors = listOf(Color(0xFFFFFFFF), Color(0xFFFFE27A), Color(0xFFF7A8C4))
        for (i in 0 until 90) {
            val fx = rnd.nextFloat() * w
            val fy = h * (0.84f + rnd.nextFloat() * 0.16f)
            drawCircle(flowerColors[i % 3].copy(alpha = 0.85f), radius = (1.2f + rnd.nextFloat() * 1.8f) * u * (fy / h), center = Offset(fx, fy))
        }
    }

    // ---------------------------------------------------------------- helpers

    private fun DrawScope.vertical(vararg stops: Pair<Float, Color>, top: Float = 0f, bottom: Float = size.height): Brush =
        Brush.verticalGradient(colorStops = stops, startY = top, endY = bottom)

    private fun DrawScope.glow(center: Offset, radius: Float, color: Color, alpha: Float) {
        drawCircle(
            Brush.radialGradient(listOf(color.copy(alpha = alpha), color.copy(alpha = alpha * 0.35f), color.copy(alpha = 0f)), center = center, radius = radius),
            radius = radius,
            center = center,
        )
    }

    /** A puffy cumulus: soft bottom shade, then overlapping white lobes. [s] is pixels per design unit. */
    private fun DrawScope.cloud(center: Offset, s: Float, alpha: Float) {
        val lobes = listOf(
            Triple(-46f, 6f, 26f), Triple(-20f, -12f, 34f), Triple(14f, -20f, 38f),
            Triple(46f, -4f, 30f), Triple(70f, 10f, 22f), Triple(-66f, 16f, 18f),
        )
        for ((dx, dy, r) in lobes) {
            drawCircle(Color(0xFFB9C9DA).copy(alpha = alpha * 0.55f), radius = r * s, center = Offset(center.x + dx * s, center.y + (dy + 6f) * s))
        }
        for ((dx, dy, r) in lobes) {
            drawCircle(Color.White.copy(alpha = alpha), radius = r * s, center = Offset(center.x + dx * s, center.y + dy * s))
        }
        drawRoundRect(
            Color.White.copy(alpha = alpha),
            topLeft = Offset(center.x - 70f * s, center.y),
            size = Size(146f * s, 24f * s),
            cornerRadius = androidx.compose.ui.geometry.CornerRadius(12f * s),
        )
    }

    private fun DrawScope.ridgePoints(baseY: Float, amp: Float, seed: Int): List<Offset> {
        val rnd = Random(seed)
        val n = 7
        return (0..n).map { i -> Offset(size.width * i / n, baseY + (rnd.nextFloat() - 0.5f) * 2f * amp) }
    }

    /** Smooth open ridge line across the full width. */
    private fun DrawScope.ridgeLine(baseY: Float, amp: Float, seed: Int): Path {
        val pts = ridgePoints(baseY, amp, seed)
        return Path().apply {
            moveTo(pts[0].x - 2f, pts[0].y)
            for (i in 1 until pts.size) {
                val prev = pts[i - 1]
                val cur = pts[i]
                quadraticTo(prev.x, prev.y, (prev.x + cur.x) / 2f, (prev.y + cur.y) / 2f)
            }
            lineTo(pts.last().x + 2f, pts.last().y)
        }
    }

    /** Smooth ridge closed down to the bottom edge. */
    private fun DrawScope.ridgePath(baseY: Float, amp: Float, seed: Int): Path = ridgeLine(baseY, amp, seed).apply {
        lineTo(size.width + 2f, size.height + 2f)
        lineTo(-2f, size.height + 2f)
        close()
    }

    private fun DrawScope.ridge(baseY: Float, amp: Float, seed: Int, color: Color) {
        drawPath(ridgePath(baseY, amp, seed), color)
    }

    /** Straight-edged mountain range through (x fraction, y fraction) points, closed to [bottom]. */
    private fun DrawScope.peaks(bottom: Float, points: List<Pair<Float, Float>>, color: Color) {
        val path = Path().apply {
            moveTo(-2f, bottom)
            points.forEach { (x, y) -> lineTo(size.width * x, size.height * y) }
            lineTo(size.width + 2f, bottom)
            lineTo(size.width + 2f, size.height + 2f)
            lineTo(-2f, size.height + 2f)
            close()
        }
        drawPath(path, color)
    }
}
