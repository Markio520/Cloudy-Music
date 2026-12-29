package com.markio520.cloudymusic.ui.player

import androidx.compose.runtime.compositionLocalOf
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Paint
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.drawText
import androidx.compose.ui.unit.dp

/**
 * Whether the scene behind the lyrics is too light for the small, faint letters of a translation even under its
 * shades. A translation then is drawn stronger, over a very light shadow; the picture and its shades stay as they are.
 */
internal val LocalLightScene = compositionLocalOf { false }

/**
 * A very light shadow about the letters of [of], to be drawn under them. None of it lies under the letters
 * themselves, which would dim them where they let what is behind through.
 */
internal fun DrawScope.softShadow(of: TextLayoutResult, at: Offset = Offset.Zero, compact: Boolean = false) {
    val reach = 8.dp.toPx()
    val canvas = drawContext.canvas
    canvas.saveLayer(Rect(at.x - reach, at.y - reach, at.x + of.size.width + reach, at.y + of.size.height + reach), Paint())
    // Animated lines need a tighter edge so the shadow does not darken the surrounding image.
    val blur = if (compact) 1.65.dp else 3.dp
    val alpha = if (compact) 0.72f else SHADOW
    drawText(of, Color.Black, at, shadow = Shadow(Color.Black.copy(alpha = alpha), Offset.Zero, blur.toPx()))
    drawText(of, Color.Black, at, shadow = Shadow.None, blendMode = BlendMode.DstOut)
    canvas.restore()
}

private const val SHADOW = 0.5f
