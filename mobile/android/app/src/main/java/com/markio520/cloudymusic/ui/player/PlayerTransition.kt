package com.markio520.cloudymusic.ui.player

import androidx.activity.compose.PredictiveBackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.AnimationVector1D
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.layout.onPlaced
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.PointerInputScope
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.ui.components.LocalReduceMotion
import com.markio520.cloudymusic.ui.components.Motion
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull

/**
 * Pure geometry / thresholds of the now-playing open, close and drag-dismiss (unit-tested).
 *
 * Only the artwork expands out of its source (the mini player cover): at progress 0
 * it is uniformly scaled to the source width and placed on the source, clipped to the source height
 * with the source's corner radius; at 1 it fills the artwork slot.
 */
object PlayerMotionMath {
    fun contentAlpha(progress: Float) = (2f * progress - 1f).coerceIn(0f, 1f)

    fun swipeTarget(offset: Float, threshold: Float, width: Float) = when {
        offset < -threshold -> -width
        offset > threshold -> width
        else -> 0f
    }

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
        val s0 = source.width / width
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

/** Keep the gesture surface still and move only the stage. Leaving the stage cancels pending skips. */
internal suspend fun PointerInputScope.detectStageSwipe(
    enabled: Boolean,
    offset: Animatable<Float, AnimationVector1D>,
    currentSong: () -> String,
    reduceMotion: () -> Boolean,
    onSkip: (forward: Boolean) -> Unit,
) = coroutineScope {
    if (!enabled) {
        // Consume drags beyond touch slop so they cannot become taps.
        detectHorizontalDragGestures { change, _ -> change.consume() }
        return@coroutineScope
    }
    val threshold = 56.dp.toPx()
    var settling: Job? = null
    var song = currentSong()
    var distance = 0f
    var tracking = false
    fun release(cancelled: Boolean) {
        if (!tracking) return
        tracking = false
        val target = PlayerMotionMath.swipeTarget(distance, threshold, size.width.toFloat())
        settling = launch {
            val reduce = reduceMotion()
            if (!cancelled && target != 0f && song == currentSong()) {
                if (!reduce) offset.animateTo(target, Motion.tween(140, Motion.Accelerate))
                if (song == currentSong()) {
                    onSkip(target < 0f)
                    // At a queue boundary the song may stay put. Return it from its original side.
                    if (!reduce) {
                        val changed = withTimeoutOrNull(300) { snapshotFlow(currentSong).first { it != song } }
                        if (changed != null) offset.snapTo(-target)
                    }
                }
            }
            offset.animateTo(0f, Motion.tween(if (reduce) 0 else Motion.SHORT, Motion.Decelerate))
        }
    }
    detectHorizontalDragGestures(
        onDragStart = {
            tracking = settling?.isActive != true
            if (tracking) {
                song = currentSong()
                distance = 0f
            }
        },
        onDragEnd = { release(false) },
        onDragCancel = { release(true) },
        onHorizontalDrag = { _, delta ->
            if (tracking) {
                val width = size.width.toFloat()
                distance = (distance + delta).coerceIn(-width, width)
                launch { offset.snapTo(distance) }
            }
        },
    )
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

internal class PlayerExpansion(val source: Rect?, val progress: () -> Float)

internal val LocalPlayerExpansion = compositionLocalOf { PlayerExpansion(null) { 1f } }

/** Measure the resting slot before transforming the artwork. Never scale text or controls. */
@Composable
internal fun Modifier.playerCoverMotion(transient: Boolean = false): Modifier {
    val expansion = LocalPlayerExpansion.current
    val origin = remember { mutableStateOf(Offset.Zero) }
    return onPlaced { origin.value = it.positionInRoot() }.graphicsLayer {
        val p = expansion.progress()
        val source = expansion.source?.translate(-origin.value)
        val frame = PlayerMotionMath.frame(p, source, size.width, size.height, 0f)
        transformOrigin = TransformOrigin(0f, 0f)
        scaleX = frame.scale
        scaleY = frame.scale
        translationX = frame.translationX
        translationY = frame.translationY
        alpha = frame.alpha * if (transient) 1f - PlayerMotionMath.contentAlpha(p) else 1f
        clip = p < 1f
        if (clip) shape = MorphShape(frame.clipHeight, frame.cornerRadius)
    }
}

/** The host moves only for a drag or predictive back. Children follow the same expansion clock. */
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

    val expansion = remember(source) { PlayerExpansion(source) { progress.value } }
    CompositionLocalProvider(LocalPlayerExpansion provides expansion) {
        Box(
            Modifier
                .fillMaxSize()
                .graphicsLayer {
                    translationY = drag.offset.value * progress.value
                    clip = translationY > 0f
                    if (clip) shape = MorphShape(size.height, 28.dp.toPx())
                },
        ) {
            content()
        }
    }
}
