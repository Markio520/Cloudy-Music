package com.markio520.cloudymusic.ui.components

import android.content.Context
import android.database.ContentObserver
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import androidx.compose.animation.AnimatedContentTransitionScope
import androidx.compose.animation.ContentTransform
import androidx.compose.animation.EnterTransition
import androidx.compose.animation.ExitTransition
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.AnimationVector1D
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.Easing
import androidx.compose.animation.core.FastOutLinearInEasing
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.LinearOutSlowInEasing
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.ui.graphics.drawscope.ContentDrawScope
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.PointerEvent
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.changedToDownIgnoreConsumed
import androidx.compose.ui.layout.Measurable
import androidx.compose.ui.layout.MeasureResult
import androidx.compose.ui.layout.MeasureScope
import androidx.compose.ui.node.CompositionLocalConsumerModifierNode
import androidx.compose.ui.node.DrawModifierNode
import androidx.compose.ui.node.LayoutModifierNode
import androidx.compose.ui.node.ModifierNodeElement
import androidx.compose.ui.node.PointerInputModifierNode
import androidx.compose.ui.node.currentValueOf
import androidx.compose.ui.node.invalidateDraw
import androidx.compose.ui.node.invalidatePlacement
import androidx.compose.ui.platform.InspectorInfo
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

/**
 * Shared motion vocabulary (decisions.md item 14). Everything animated in the app takes its
 * durations / easings from here so the feel stays consistent: quick (150–350 ms), standard easing,
 * springs only for the heart bounce and the press scale.
 *
 * Accessibility: when the system "remove animations" switch (animator duration scale = 0) is on,
 * [LocalReduceMotion] is true and every helper here degrades to an instant change (no slides, no
 * stagger, no endless rotation). Compose already zeroes tween durations in that case; the flag also
 * stops infinite / frame-loop animations that would otherwise still run.
 */
object Motion {
    const val QUICK = 150
    const val SHORT = 200
    const val MEDIUM = 250
    const val LONG = 300
    const val PLAYER = 350

    /** Standard (material "fast out, slow in"), for things that move on screen. */
    val Standard: Easing = FastOutSlowInEasing

    /** Entering elements: start fast, settle slowly. */
    val Decelerate: Easing = LinearOutSlowInEasing

    /** Leaving elements: speed up out of view. */
    val Accelerate: Easing = FastOutLinearInEasing

    /** Emphasized decelerate (M3) for the player expanding out of the mini player. */
    val Emphasized: Easing = CubicBezierEasing(0.05f, 0.7f, 0.1f, 1f)

    const val PRESS_SCALE = 0.96f

    /** Mini player cover: one turn every 20 s while playing. */
    const val DISC_DEGREES_PER_SECOND = 18f

    const val STAGGER_STEP_MS = 35
    const val STAGGER_MAX_INDEX = 10
    const val STAGGER_ITEM_MS = 260

    /** Items composed later than this after the screen's first frame (i.e. by scrolling) do not animate. */
    const val STAGGER_WINDOW_MS = 700L

    fun <T> tween(durationMillis: Int, easing: Easing = Standard, delayMillis: Int = 0): androidx.compose.animation.core.TweenSpec<T> =
        androidx.compose.animation.core.tween(durationMillis, delayMillis, easing)
}

/** Pure decisions behind the motion helpers (unit-tested in MotionPolicyTest). */
object MotionPolicy {
    /** System "remove animations" sets the animator duration scale to 0. */
    fun reduceMotion(animatorDurationScale: Float): Boolean =
        animatorDurationScale.isNaN() || animatorDurationScale <= 0f

    /** Duration to use: the shared base, or 0 (instant) when motion is reduced. */
    fun duration(base: Int, reduce: Boolean): Int = if (reduce) 0 else base

    /**
     * Delay of the [index]-th item in a first-appearance stagger, or null when the item should
     * simply be shown (motion reduced, or composed after the screen's stagger window closed, i.e.
     * reached by scrolling).
     */
    fun staggerDelayMs(index: Int, reduce: Boolean, windowOpen: Boolean): Int? {
        if (reduce || index < 0 || !windowOpen) return null
        return index.coerceAtMost(Motion.STAGGER_MAX_INDEX) * Motion.STAGGER_STEP_MS
    }

    /** Fraction of cruising speed. Reversing play/pause continues from the current speed. */
    fun discSpeed(speed: Float, elapsedNanos: Long, playing: Boolean): Float {
        val delta = elapsedNanos.coerceAtLeast(0L) / if (playing) 420_000_000f else -760_000_000f
        return (speed + delta).coerceIn(0f, 1f)
    }

    /** Disc angle after [elapsedNanos] at [Motion.DISC_DEGREES_PER_SECOND], kept in 0..360. */
    fun advanceDiscAngle(angle: Float, elapsedNanos: Long): Float {
        val next = angle + elapsedNanos.coerceAtLeast(0L) / 1_000_000_000f * Motion.DISC_DEGREES_PER_SECOND
        return ((next % 360f) + 360f) % 360f
    }

    /** Page navigation direction from the (tab, sub-page depth) before and after. */
    fun navDirection(fromTab: Any, fromDepth: Int, toTab: Any, toDepth: Int): NavDirection = when {
        fromTab != toTab && (fromDepth == 0 || toDepth == 0) -> NavDirection.SWITCH
        toDepth > fromDepth -> NavDirection.FORWARD
        toDepth < fromDepth -> NavDirection.BACK
        else -> NavDirection.SWITCH
    }
}

enum class NavDirection { FORWARD, BACK, SWITCH }

/** True when the system asks for reduced motion (animator duration scale 0). Provided at the app root. */
val LocalReduceMotion = compositionLocalOf { false }

/** 界面动画「精简」: decorative motion that only runs for its looks stands still; transitions stay. */
val LocalCalmMotion = compositionLocalOf { false }

/** Whether decorative motion stands still. */
@Composable
fun stillDecor(): Boolean = LocalReduceMotion.current || LocalCalmMotion.current

/** True for the pages and bars underneath the fully opened player: nothing there is visible, so nothing animates. */
val LocalCoveredByPlayer = compositionLocalOf { false }

/** Reads the animator duration scale and follows changes while composed. */
@Composable
fun rememberSystemReduceMotion(): Boolean {
    val context = LocalContext.current
    var reduce by remember { mutableStateOf(MotionPolicy.reduceMotion(animatorScale(context))) }
    DisposableEffect(context) {
        val observer = object : ContentObserver(Handler(Looper.getMainLooper())) {
            override fun onChange(selfChange: Boolean) {
                reduce = MotionPolicy.reduceMotion(animatorScale(context))
            }
        }
        val uri = Settings.Global.getUriFor(Settings.Global.ANIMATOR_DURATION_SCALE)
        runCatching { context.contentResolver.registerContentObserver(uri, false, observer) }
        onDispose { runCatching { context.contentResolver.unregisterContentObserver(observer) } }
    }
    return reduce
}

private fun animatorScale(context: Context): Float =
    runCatching { Settings.Global.getFloat(context.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) }
        .getOrDefault(1f)

/**
 * Page transition for the root page switcher: sub-pages slide in from the right and leave to the
 * right on back (the page underneath shifts a quarter width); tab switches cross-fade.
 */
fun AnimatedContentTransitionScope<*>.navTransform(direction: NavDirection, reduce: Boolean): ContentTransform {
    if (reduce) return EnterTransition.None togetherWith ExitTransition.None
    return when (direction) {
        NavDirection.FORWARD ->
            (slideInHorizontally(Motion.tween(Motion.LONG, Motion.Standard)) { it } +
                fadeIn(Motion.tween(Motion.QUICK))) togetherWith
                (slideOutHorizontally(Motion.tween(Motion.LONG, Motion.Standard)) { -it / 4 } +
                    fadeOut(Motion.tween(Motion.LONG, Motion.Accelerate), targetAlpha = 0.6f))
        NavDirection.BACK ->
            ContentTransform(
                targetContentEnter = slideInHorizontally(Motion.tween(Motion.LONG, Motion.Standard)) { -it / 4 } +
                    fadeIn(Motion.tween(Motion.LONG), initialAlpha = 0.6f),
                initialContentExit = slideOutHorizontally(Motion.tween(Motion.LONG, Motion.Standard)) { it },
                // The leaving page stays on top while it slides away.
                targetContentZIndex = -1f,
            )
        NavDirection.SWITCH ->
            fadeIn(Motion.tween(Motion.MEDIUM, Motion.Decelerate, delayMillis = 50)) togetherWith
                fadeOut(Motion.tween(Motion.QUICK, Motion.Accelerate))
    }
}

/** Pressed feedback for buttons / tiles / cards: scales to 0.96 with a spring while a finger is down. */
fun Modifier.pressScale(enabled: Boolean = true): Modifier = if (!enabled) this else this then PressScaleElement

private data object PressScaleElement : ModifierNodeElement<PressScaleNode>() {
    override fun create(): PressScaleNode = PressScaleNode()
    override fun update(node: PressScaleNode) = Unit
    override fun InspectorInfo.inspectableProperties() {
        name = "pressScale"
    }
}

private class PressScaleNode :
    Modifier.Node(),
    LayoutModifierNode,
    PointerInputModifierNode,
    CompositionLocalConsumerModifierNode {

    private var pressed = false
    private var anim: Animatable<Float, AnimationVector1D>? = null
    private var animJob: Job? = null

    override fun onPointerEvent(
        pointerEvent: PointerEvent,
        pass: PointerEventPass,
        bounds: IntSize,
    ) {
        if (pass != PointerEventPass.Main) return
        if (!pressed && pointerEvent.changes.any { it.changedToDownIgnoreConsumed() }) {
            if (currentValueOf(LocalReduceMotion)) return
            pressed = true
            animateTo(Motion.PRESS_SCALE)
        } else if (pressed && (pointerEvent.changes.none { it.pressed } || pointerEvent.changes.any { it.isConsumed })) {
            release()
        }
    }

    override fun onCancelPointerInput() {
        release()
    }

    override fun onDetach() {
        animJob?.cancel()
        animJob = null
        anim = null
        pressed = false
    }

    private fun release() {
        if (!pressed) return
        pressed = false
        animateTo(1f)
    }

    private fun animateTo(target: Float) {
        if (!isAttached) return
        val current = anim ?: Animatable(1f).also {
            anim = it
            invalidatePlacement()
        }
        animJob?.cancel()
        animJob = coroutineScope.launch {
            try {
                current.animateTo(
                    targetValue = target,
                    animationSpec = spring(
                        dampingRatio = Spring.DampingRatioMediumBouncy,
                        stiffness = Spring.StiffnessMediumLow,
                    ),
                )
            } finally {
                if (isAttached && !pressed && anim === current && current.value == 1f) {
                    anim = null
                    invalidatePlacement()
                }
            }
        }
    }

    override fun MeasureScope.measure(measurable: Measurable, constraints: Constraints): MeasureResult {
        val placeable = measurable.measure(constraints)
        val currentAnim = anim
        return layout(placeable.width, placeable.height) {
            if (currentAnim == null) {
                placeable.placeRelative(0, 0)
            } else {
                placeable.placeRelativeWithLayer(0, 0) {
                    val s = currentAnim.value
                    scaleX = s
                    scaleY = s
                }
            }
        }
    }
}

/**
 * Heart toggle bounce: when [liked] turns on, the icon pops (1 → 1.3 → 1 with a bouncy spring);
 * turning off gives a small dip. Nothing happens on first composition.
 */
fun Modifier.heartBounce(liked: Boolean, key: Any? = null): Modifier = this then HeartBounceElement(liked, key)

private data class HeartBounceElement(
    val liked: Boolean,
    val key: Any?,
) : ModifierNodeElement<HeartBounceNode>() {
    override fun create(): HeartBounceNode = HeartBounceNode(liked, key)
    override fun update(node: HeartBounceNode) {
        node.update(liked, key)
    }
    override fun InspectorInfo.inspectableProperties() {
        name = "heartBounce"
        properties["liked"] = liked
        properties["key"] = key
    }
}

private class HeartBounceNode(
    private var liked: Boolean,
    private var key: Any?,
) : Modifier.Node(), DrawModifierNode, CompositionLocalConsumerModifierNode {

    private var factor: Animatable<Float, AnimationVector1D>? = null
    private var bounceJob: Job? = null

    fun update(newLiked: Boolean, newKey: Any?) {
        if (!isAttached) {
            liked = newLiked
            key = newKey
            return
        }
        if (newKey != key) {
            key = newKey
            liked = newLiked
            bounceJob?.cancel()
            bounceJob = null
            if (factor != null) {
                factor = null
                invalidateDraw()
            }
            return
        }
        if (newLiked == liked) return
        liked = newLiked
        if (currentValueOf(LocalReduceMotion) || currentValueOf(LocalCalmMotion)) {
            bounceJob?.cancel()
            bounceJob = null
            if (factor != null) {
                factor = null
                invalidateDraw()
            }
            return
        }
        val anim = factor ?: Animatable(1f).also { factor = it }
        invalidateDraw()
        bounceJob?.cancel()
        bounceJob = coroutineScope.launch {
            try {
                if (newLiked) {
                    anim.animateTo(1.3f, spring(dampingRatio = 1f, stiffness = Spring.StiffnessHigh))
                } else {
                    anim.animateTo(0.82f, spring(dampingRatio = 1f, stiffness = Spring.StiffnessHigh))
                }
                anim.animateTo(1f, spring(dampingRatio = 0.35f, stiffness = Spring.StiffnessMediumLow))
            } finally {
                if (factor === anim && anim.value == 1f) {
                    factor = null
                }
            }
        }
    }

    override fun onDetach() {
        bounceJob?.cancel()
        bounceJob = null
        factor = null
    }

    override fun ContentDrawScope.draw() {
        val value = factor?.value ?: 1f
        if (value == 1f) {
            drawContent()
        } else {
            scale(value) { this@draw.drawContent() }
        }
    }
}

/**
 * Per-screen gate for [staggerIn]. The window stays open for [Motion.STAGGER_WINDOW_MS] of frame
 * time after the screen's first frame (so a slow first layout still staggers); once closed it is
 * remembered across tab switches.
 */
class StaggerGate internal constructor(alreadyPlayed: Boolean) {
    internal var open by mutableStateOf(!alreadyPlayed)
    fun delayFor(index: Int, reduce: Boolean): Int? = MotionPolicy.staggerDelayMs(index, reduce, open)
}

@Composable
fun rememberStaggerGate(): StaggerGate {
    var played by rememberSaveable { mutableStateOf(false) }
    val gate = remember { StaggerGate(played) }
    LaunchedEffect(Unit) {
        delay(Motion.STAGGER_WINDOW_MS)
        gate.open = false
        played = true
    }
    return gate
}

/**
 * First-appearance stagger for list items: fade in + 12 dp rise, delayed by [index]. Only items
 * composed while the screen is first appearing animate; items reached later by scrolling (or the
 * same screen shown again after a tab switch) appear as-is.
 */
fun Modifier.staggerIn(gate: StaggerGate, index: Int): Modifier = this then StaggerInElement(gate, index)

private data class StaggerInElement(
    val gate: StaggerGate,
    val index: Int,
) : ModifierNodeElement<StaggerInNode>() {
    override fun create(): StaggerInNode = StaggerInNode(gate, index)
    override fun update(node: StaggerInNode) {
        node.update(gate, index)
    }
    override fun InspectorInfo.inspectableProperties() {
        name = "staggerIn"
        properties["index"] = index
    }
}

private class StaggerInNode(
    private var gate: StaggerGate,
    private var index: Int,
) : Modifier.Node(), LayoutModifierNode, CompositionLocalConsumerModifierNode {

    private var progress: Animatable<Float, AnimationVector1D>? = null
    private var staggerJob: Job? = null
    private var playedForGate: StaggerGate? = null

    override fun onAttach() {
        startIfEligible()
    }

    fun update(newGate: StaggerGate, newIndex: Int) {
        val gateChanged = newGate !== gate
        gate = newGate
        index = newIndex
        if (gateChanged && isAttached) {
            startIfEligible()
        }
    }

    private fun startIfEligible() {
        if (playedForGate === gate) return
        playedForGate = gate
        val reduce = currentValueOf(LocalReduceMotion) || currentValueOf(LocalCalmMotion)
        val delayMs = gate.delayFor(index, reduce) ?: return
        val anim = Animatable(0f)
        progress = anim
        invalidatePlacement()
        staggerJob?.cancel()
        staggerJob = coroutineScope.launch {
            try {
                anim.animateTo(1f, tween(Motion.STAGGER_ITEM_MS, delayMs, Motion.Decelerate))
            } finally {
                if (progress === anim) {
                    progress = null
                    if (isAttached) invalidatePlacement()
                }
            }
        }
    }

    override fun onDetach() {
        staggerJob?.cancel()
        staggerJob = null
        progress = null
    }

    override fun MeasureScope.measure(measurable: Measurable, constraints: Constraints): MeasureResult {
        val placeable = measurable.measure(constraints)
        val currentProgress = progress
        return layout(placeable.width, placeable.height) {
            if (currentProgress == null) {
                placeable.placeRelative(0, 0)
            } else {
                val rise = 12.dp.toPx()
                placeable.placeRelativeWithLayer(0, 0) {
                    val p = currentProgress.value
                    alpha = p
                    translationY = (1f - p) * rise
                }
            }
        }
    }
}

/**
 * Rotation of a now-playing disc in degrees: ramps to 20 s per revolution while [playing], coasts
 * to rest on pause, and stays still when motion is reduced. Read the returned state inside
 * a graphicsLayer block so the frames do not recompose the caller.
 */
@Composable
fun rememberDiscRotation(playing: Boolean, key: Any? = null): androidx.compose.runtime.State<Float> {
    val reduce = stillDecor()
    val angle = remember(key) { mutableFloatStateOf(0f) }
    var speed by remember(key) { mutableFloatStateOf(0f) }
    val covered = LocalCoveredByPlayer.current
    LaunchedEffect(playing, reduce, covered, key) {
        if (reduce || covered) {
            speed = 0f
            return@LaunchedEffect
        }
        if (!playing && speed == 0f) return@LaunchedEffect
        var last = withFrameNanos { it }
        while (isActive && (playing || speed > 0f)) {
            // A 20-second revolution needs at most 60 updates/s, even on 120 Hz displays.
            delay(16)
            withFrameNanos { now ->
                val elapsed = (now - last).coerceIn(0L, 100_000_000L)
                val nextSpeed = MotionPolicy.discSpeed(speed, elapsed, playing)
                val cruisingNanos = (elapsed * ((speed + nextSpeed) / 2f)).toLong()
                angle.floatValue = MotionPolicy.advanceDiscAngle(angle.floatValue, cruisingNanos)
                speed = nextSpeed
                last = now
            }
        }
    }
    return angle
}

/**
 * Smoothly follows a playback progress fraction; jumps (new track, seek back) settle quickly.
 * Read the returned state while drawing: neither the ticks nor the frames recompose the caller.
 */
@Composable
fun animatedProgress(progress: () -> Float): androidx.compose.runtime.State<Float> {
    val still = LocalReduceMotion.current || LocalCoveredByPlayer.current
    val latest by androidx.compose.runtime.rememberUpdatedState(progress)
    val value = remember { Animatable(progress().coerceIn(0f, 1f)) }
    LaunchedEffect(still) {
        androidx.compose.runtime.snapshotFlow { latest().coerceIn(0f, 1f) }.collectLatest { target ->
            if (value.value == target) return@collectLatest
            if (still) value.snapTo(target)
            else value.animateTo(target, tween(Motion.PLAYER, easing = androidx.compose.animation.core.LinearEasing))
        }
    }
    return value.asState()
}

/** Scale + fade entrance used by dialogs (the dialog window itself only fades). */
fun Modifier.dialogEnter(): Modifier = composed {
    val reduce = LocalReduceMotion.current
    val progress = remember { Animatable(if (reduce) 1f else 0f) }
    LaunchedEffect(reduce) {
        if (reduce) progress.snapTo(1f)
        else progress.animateTo(1f, tween(Motion.MEDIUM, easing = Motion.Decelerate))
    }
    graphicsLayer {
        val p = progress.value
        alpha = p
        val s = 0.9f + 0.1f * p
        scaleX = s
        scaleY = s
    }
}
