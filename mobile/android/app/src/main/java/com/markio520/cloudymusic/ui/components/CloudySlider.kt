package com.markio520.cloudymusic.ui.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.disabled
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.setProgress
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlin.math.roundToInt

private val KnobRadius = 9.dp

/** Position of [value] inside [range] as 0..1. */
internal fun sliderFraction(value: Float, range: ClosedFloatingPointRange<Float>): Float {
    val span = range.endInclusive - range.start
    return if (span <= 0f) 0f else ((value - range.start) / span).coerceIn(0f, 1f)
}

/**
 * Value under the finger at [x]. The knob centre travels from [knobRadius] to `width - knobRadius`;
 * [steps] is the number of intermediate stops (0 = continuous), as in Material's Slider.
 */
internal fun sliderValueAt(
    x: Float,
    width: Float,
    knobRadius: Float,
    range: ClosedFloatingPointRange<Float>,
    steps: Int = 0,
): Float {
    var f = ((x - knobRadius) / (width - knobRadius * 2).coerceAtLeast(1f)).coerceIn(0f, 1f)
    if (steps > 0) f = (f * (steps + 1)).roundToInt().toFloat() / (steps + 1)
    return range.start + (range.endInclusive - range.start) * f
}

/** The settings / effects slider: 6dp accent track and an 18dp white knob with a soft shadow. */
@Composable
fun CloudySlider(
    value: Float,
    onValueChange: (Float) -> Unit,
    modifier: Modifier = Modifier,
    valueRange: ClosedFloatingPointRange<Float> = 0f..1f,
    steps: Int = 0,
    enabled: Boolean = true,
    gradientColors: List<Color>? = null,
    onValueChangeFinished: () -> Unit = {},
) {
    val c = CloudyTheme.colors
    val change by rememberUpdatedState(onValueChange)
    val finished by rememberUpdatedState(withTapFeedback(onValueChangeFinished))
    val cancelled by rememberUpdatedState(onValueChangeFinished)
    val range by rememberUpdatedState(valueRange)
    val stops by rememberUpdatedState(steps)
    val track = (if (c.isDark) Color.White else Color.Black).copy(alpha = if (c.isDark) 0.13f else 0.08f)
    val knobPaint = remember {
        android.graphics.Paint(android.graphics.Paint.ANTI_ALIAS_FLAG).apply { color = android.graphics.Color.WHITE }
    }
    val gestures = if (!enabled) {
        Modifier
    } else {
        Modifier
            .pointerInput(Unit) {
                detectTapGestures { offset ->
                    change(sliderValueAt(offset.x, size.width.toFloat(), KnobRadius.toPx(), range, stops))
                    finished()
                }
            }
            .pointerInput(Unit) {
                fun move(x: Float) = change(sliderValueAt(x, size.width.toFloat(), KnobRadius.toPx(), range, stops))
                detectHorizontalDragGestures(
                    onDragStart = { move(it.x) },
                    onDragEnd = { finished() },
                    onDragCancel = { cancelled() },
                    onHorizontalDrag = { event, _ ->
                        event.consume()
                        move(event.position.x)
                    },
                )
            }
    }
    Canvas(
        modifier
            .fillMaxWidth()
            .height(32.dp)
            .alpha(if (enabled) 1f else 0.4f)
            .semantics {
                progressBarRangeInfo = ProgressBarRangeInfo(value.coerceIn(valueRange), valueRange, steps)
                if (!enabled) disabled()
                setProgress { target ->
                    if (!enabled) return@setProgress false
                    change(target.coerceIn(range))
                    finished()
                    true
                }
            }
            .then(gestures),
    ) {
        val h = (if (gradientColors == null) 6.dp else 10.dp).toPx()
        val r = KnobRadius.toPx()
        val x = r + (size.width - r * 2) * sliderFraction(value, valueRange)
        val top = Offset(0f, center.y - h / 2)
        val corner = CornerRadius(h / 2)
        if (gradientColors == null) {
            drawRoundRect(track, top, Size(size.width, h), corner)
            drawRoundRect(c.accent, top, Size(x, h), corner)
        } else {
            val brush = Brush.horizontalGradient(gradientColors, startX = r, endX = (size.width - r).coerceAtLeast(r + 1f))
            drawRoundRect(brush, top, Size(size.width, h), corner)
        }
        drawIntoCanvas {
            knobPaint.setShadowLayer(7.dp.toPx(), 0f, 2.dp.toPx(), Color.Black.copy(alpha = if (c.isDark) 0.55f else 0.24f).toArgb())
            it.nativeCanvas.drawCircle(x, center.y, r, knobPaint)
        }
        drawCircle(Color.Black.copy(alpha = 0.06f), r, Offset(x, center.y), style = Stroke(0.5.dp.toPx()))
    }
}
