package com.markio520.cloudymusic.ui.player

import androidx.activity.compose.PredictiveBackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.ui.components.LocalReduceMotion
import com.markio520.cloudymusic.ui.components.Motion
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch

/**
 * Pure geometry / thresholds of the now-playing open, close and drag-dismiss (unit-tested).
 *
 * The player expands out of its source (the mini player cover): at progress 0
 * it is uniformly scaled to the source width and placed on the source, clipped to the source height
 * with the source's corner radius; at 1 it fills the screen.
 */
object PlayerMotionMath {
    /** Fraction of the screen height the player must be dragged down before release closes it. */
    const val DISMISS_FRACTION = 0.22f

    /** A downward fling faster than this (dp/s) closes the player even with a short drag. */
    const val FLING_DP_PER_S = 1100f

    /** Minimum drag (dp) for a fling to count. */
    const val FLING_MIN_DP = 24f

    /** Back-gesture preview: the player follows the back progress down by up to this many dp. */
    const val BACK_PREVIEW_DP = 96f

    fun shouldDismiss(offsetPx: Float, velocityPxPerS: Float, heightPx: Float, density: Float): Boolean {
        if (offsetPx <= 0f) return false
        if (offsetPx >= heightPx * DISMISS_FRACTION) return true
        return velocityPxPerS >= FLING_DP_PER_S * density && offsetPx >= FLING_MIN_DP * density
    }

    /** Drag offset after a finger move: the player only moves down, never above its resting place. */
    fun dragTo(current: Float, delta: Float): Float = (current + delta).coerceAtLeast(0f)

    data class Frame(
        val scale: Float,
        val translationX: Float,
        val translationY: Float,
        /** Visible height in the player's own (unscaled) coordinates, from the top. */
        val clipHeight: Float,
        /** Corner radius in the player's own coordinates. */
        val cornerRadius: Float,
        val alpha: Float,
    )

    /**
     * Frame for [progress] (0 = collapsed into [source], 1 = full screen) inside a [width]×[height]
     * container, with the player additionally dragged down by [dragY]. With no source it slides up
     * from the bottom edge instead.
     */
    fun frame(progress: Float, source: Rect?, width: Float, height: Float, dragY: Float): Frame {
        val p = progress.coerceIn(0f, 1f)
        val alpha = (p * 3f).coerceAtMost(1f)
        if (source == null || source.width <= 0f || width <= 0f || height <= 0f) {
            return Frame(1f, 0f, (1f - p) * height + dragY * p, height, 0f, alpha)
        }
        val s0 = (source.width / width).coerceIn(0.05f, 1f)
        val scale = lerp(s0, 1f, p)
        val clip0 = (source.height / s0).coerceAtMost(height)
        val radius0 = (minOf(source.width, source.height) / 2f) / s0
        return Frame(
            scale = scale,
            translationX = lerp(source.left, 0f, p),
            translationY = lerp(source.top, 0f, p) + dragY * p,
            clipHeight = lerp(clip0, height, p),
            cornerRadius = lerp(radius0, 0f, p),
            alpha = alpha,
        )
    }

    private fun lerp(a: Float, b: Float, t: Float) = a + (b - a) * t
}

/** Drag-down state shared by the player content (which detects the gesture) and its host. */
@Stable
class PlayerDragState {
    val offset = Animatable(0f)
}

/** Clip used while morphing: top [heightPx] of the layer with [radiusPx] corners. */
private class MorphShape(private val heightPx: Float, private val radiusPx: Float) : Shape {
    override fun createOutline(size: Size, layoutDirection: LayoutDirection, density: Density): Outline =
        Outline.Rounded(RoundRect(0f, 0f, size.width, heightPx.coerceAtMost(size.height), CornerRadius(radiusPx)))
}

/**
 * Hosts the full-screen player: opens by expanding from [source] (bounds in root coordinates of the
 * mini-player cover that was tapped), closes by shrinking back into it from wherever the drag
 * left it. A predictive back gesture pulls the player down with the finger; completing it closes.
 */
@Composable
fun PlayerExpandHost(
    visible: Boolean,
    source: Rect?,
    drag: PlayerDragState,
    onClose: () -> Unit,
    content: @Composable () -> Unit,
) {
    val reduce = LocalReduceMotion.current
    val progress = remember { Animatable(if (visible) 1f else 0f) }
    val scope = rememberCoroutineScope()
    val density = LocalDensity.current
    val close by rememberUpdatedState(onClose)
    LaunchedEffect(visible, reduce) {
        if (visible) {
            if (reduce) drag.offset.snapTo(0f)
            else if (drag.offset.value != 0f) launch { drag.offset.animateTo(0f, tween(Motion.SHORT)) }
            if (reduce) progress.snapTo(1f) else progress.animateTo(1f, tween(Motion.PLAYER, easing = Motion.Emphasized))
        } else {
            if (reduce) progress.snapTo(0f) else progress.animateTo(0f, tween(Motion.LONG, easing = Motion.Standard))
            drag.offset.snapTo(0f)
        }
    }
    val shown by remember { derivedStateOf { progress.value > 0f } }
    if (!visible && !shown) return

    PredictiveBackHandler(enabled = visible) { events ->
        val preview = if (reduce) 0f else with(density) { PlayerMotionMath.BACK_PREVIEW_DP.dp.toPx() }
        try {
            events.collect { e -> drag.offset.snapTo(e.progress * preview) }
            close()
        } catch (e: CancellationException) {
            scope.launch { drag.offset.animateTo(0f, spring()) }
            throw e
        }
    }

    BoxWithConstraints(Modifier.fillMaxSize()) {
        val w = constraints.maxWidth.toFloat()
        val h = constraints.maxHeight.toFloat()
        Box(
            Modifier
                .fillMaxSize()
                .graphicsLayer {
                    val f = PlayerMotionMath.frame(progress.value, source, w, h, drag.offset.value)
                    transformOrigin = TransformOrigin(0f, 0f)
                    scaleX = f.scale
                    scaleY = f.scale
                    translationX = f.translationX
                    translationY = f.translationY
                    alpha = f.alpha
                    if (progress.value < 1f || drag.offset.value > 0f) {
                        val r = if (drag.offset.value > 0f) maxOf(f.cornerRadius, 28.dp.toPx()) else f.cornerRadius
                        shape = MorphShape(f.clipHeight, r)
                        clip = true
                    } else {
                        clip = false
                    }
                },
        ) {
            content()
        }
    }
}
