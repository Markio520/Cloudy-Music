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
import androidx.compose.animation.core.AnimationSpec
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.Easing
import androidx.compose.animation.core.FastOutLinearInEasing
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.LinearOutSlowInEasing
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.waitForUpOrCancellation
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
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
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
fun Modifier.pressScale(enabled: Boolean = true): Modifier = if (!enabled) this else composed {
    if (LocalReduceMotion.current) return@composed this
    var pressed by remember { mutableStateOf(false) }
    val scale by animateFloatAsState(
        targetValue = if (pressed) Motion.PRESS_SCALE else 1f,
        animationSpec = spring(dampingRatio = Spring.DampingRatioMediumBouncy, stiffness = Spring.StiffnessMediumLow),
        label = "pressScale",
    )
    this
        .graphicsLayer {
            scaleX = scale
            scaleY = scale
        }
        .pointerInput(Unit) {
            // Observes the press without consuming it, so the clickable after this modifier still works.
            awaitEachGesture {
                awaitFirstDown(requireUnconsumed = false)
                pressed = true
                waitForUpOrCancellation()
                pressed = false
            }
        }
}

/**
 * Heart toggle bounce: when [liked] turns on, the icon pops (1 → 1.3 → 1 with a bouncy spring);
 * turning off gives a small dip. Nothing happens on first composition.
 */
fun Modifier.heartBounce(liked: Boolean, key: Any? = null): Modifier = composed {
    if (stillDecor()) return@composed this
    val factor = remember(key) { Animatable(1f) }
    var previous by remember(key) { mutableStateOf(liked) }
    LaunchedEffect(liked, key) {
        if (previous == liked) return@LaunchedEffect
        previous = liked
        if (liked) {
            factor.animateTo(1.3f, spring(dampingRatio = 1f, stiffness = Spring.StiffnessHigh))
        } else {
            factor.animateTo(0.82f, spring(dampingRatio = 1f, stiffness = Spring.StiffnessHigh))
        }
        factor.animateTo(1f, spring(dampingRatio = 0.35f, stiffness = Spring.StiffnessMediumLow))
    }
    drawWithContent {
        val value = factor.value
        if (value == 1f) drawContent() else scale(value) { this@drawWithContent.drawContent() }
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
fun Modifier.staggerIn(gate: StaggerGate, index: Int): Modifier = composed {
    val reduce = stillDecor()
    val delayMs = remember(gate) { gate.delayFor(index, reduce) } ?: return@composed this
    var finished by remember(gate) { mutableStateOf(false) }
    if (finished) return@composed this
    val progress = remember { Animatable(0f) }
    LaunchedEffect(gate, reduce) {
        if (!reduce) progress.animateTo(1f, tween(Motion.STAGGER_ITEM_MS, delayMs, Motion.Decelerate))
        finished = true
    }
    val rise = with(LocalDensity.current) { 12.dp.toPx() }
    graphicsLayer {
        alpha = progress.value
        translationY = (1f - progress.value) * rise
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
