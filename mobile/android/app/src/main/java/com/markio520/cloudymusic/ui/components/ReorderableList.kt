package com.markio520.cloudymusic.ui.components

import android.annotation.SuppressLint
import androidx.compose.animation.core.animate
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.drag
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyItemScope
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.referentialEqualityPolicy
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChange
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

/** Where a row sits in the viewport; [index] is its place in the reorderable list. */
internal data class RowBounds(val index: Int, val top: Float, val bottom: Float)

internal fun <T> List<T>.moved(from: Int, to: Int): List<T> =
    if (from !in indices || to !in indices || from == to) this else toMutableList().apply { add(to, removeAt(from)) }

/**
 * The place the dragged row takes: past every row whose middle its leading edge has crossed.
 * Comparing edges with middles keeps rows of different heights from swapping back and forth.
 */
internal fun reorderTarget(from: Int, top: Float, bottom: Float, rows: List<RowBounds>): Int {
    val below = rows.filter { it.index > from && bottom > (it.top + it.bottom) / 2 }.maxOfOrNull { it.index }
    val above = rows.filter { it.index < from && top < (it.top + it.bottom) / 2 }.minOfOrNull { it.index }
    return below ?: above ?: from
}

/** Scroll speed while the dragged row is within [edge] of the viewport's start or end; faster the closer it gets. */
internal fun edgeScrollSpeed(top: Float, bottom: Float, start: Float, end: Float, edge: Float, max: Float): Float {
    val up = ((start + edge - top) / edge).coerceIn(0f, 1f)
    val down = ((bottom - (end - edge)) / edge).coerceIn(0f, 1f)
    return (down - up) * max
}

/**
 * Drag sorting for a LazyColumn. While a row is dragged [items] is a working copy; [rememberReorderState]'s
 * `onMove` runs once, on release, with places in the list that was passed in. The caller changes its own list
 * there; without a new list the old order comes back.
 *
 * ```
 * val reorder = rememberReorderState(tracks, listState, key = { it.id }) { from, to -> move(from, to) }
 * LazyColumn(state = listState) {
 *     items(reorder.items, key = { it.id }) { Row(reorderRow(reorder, it.id)) { …; ReorderHandle(reorder, it.id) } }
 * }
 * ```
 * Other rows (headers) may share the LazyColumn as long as their keys differ.
 */
@Stable
class ReorderState<T : Any> internal constructor(
    private val list: LazyListState,
    private val scope: CoroutineScope,
    private val keyOf: (T) -> Any,
    private val edge: Float,
    private val speed: Float,
) {
    private var source = emptyList<T>()
    private var places = emptyMap<Any, Int>()
    // An acknowledged move often equals the preview, but must replace its identity for start().
    var items by mutableStateOf(emptyList<T>(), referentialEqualityPolicy())
        private set
    internal var draggedKey by mutableStateOf<Any?>(null)
        private set
    private var releasedKey by mutableStateOf<Any?>(null)
    private var releasedOffset by mutableFloatStateOf(0f)
    private var top by mutableFloatStateOf(0f)
    private var job: Job? = null
    internal var onMove: (Int, Int) -> Unit = { _, _ -> }
    internal var reduceMotion by mutableStateOf(false)

    internal fun sync(next: List<T>) {
        if (next == source) return
        if (draggedKey != null) job?.cancel()
        draggedKey = null
        source = next
        show(next)
    }

    private fun show(next: List<T>) {
        items = next
        places = buildMap(next.size) { next.forEachIndexed { i, item -> put(keyOf(item), i) } }
    }

    private fun row(key: Any) = list.layoutInfo.visibleItemsInfo.firstOrNull { it.key == key }

    /** Finger position of the row, kept inside the viewport so the row is never scrolled away and disposed. */
    private fun shownTop(size: Int): Float {
        val info = list.layoutInfo
        val min = info.viewportStartOffset.toFloat()
        return top.coerceIn(min, (info.viewportEndOffset - size).toFloat().coerceAtLeast(min))
    }

    internal fun translation(key: Any): Float = when (key) {
        draggedKey -> row(key)?.let { shownTop(it.size) - it.offset } ?: 0f
        releasedKey -> releasedOffset
        else -> 0f
    }

    internal fun start(key: Any): Boolean {
        // The previous move has not reached the caller's list yet.
        if (draggedKey != null || items !== source) return false
        top = (row(key) ?: return false).offset.toFloat()
        job?.cancel() // A previous delayed rollback must never overwrite a new gesture.
        releasedKey = null
        draggedKey = key
        job = scope.launch {
            var last = withFrameNanos { it }
            while (isActive) {
                val now = withFrameNanos { it }
                step((now - last) / 1_000_000_000f)
                last = now
            }
        }
        return true
    }

    internal fun dragBy(delta: Float) {
        top += delta
    }

    private suspend fun step(seconds: Float) {
        val key = draggedKey ?: return
        val size = row(key)?.size ?: return
        val info = list.layoutInfo
        val shown = shownTop(size)
        val pull = edgeScrollSpeed(shown, shown + size, info.viewportStartOffset.toFloat(), info.viewportEndOffset.toFloat(), edge, speed)
        if (pull != 0f) list.scrollBy(pull * seconds)
        val rows = list.layoutInfo.visibleItemsInfo.mapNotNull { item ->
            places[item.key]?.let { RowBounds(it, item.offset.toFloat(), (item.offset + item.size).toFloat()) }
        }
        // Not measured again since the last swap.
        if (rows.zipWithNext().any { (a, b) -> a.index > b.index }) return
        val from = places[key] ?: return
        val to = reorderTarget(from, shown, shown + size, rows)
        if (to == from) return
        // Stay where we are: the list would otherwise follow its first row to that row's new place.
        list.requestScrollToItem(list.firstVisibleItemIndex, list.firstVisibleItemScrollOffset)
        show(items.moved(from, to))
    }

    internal fun finish(key: Any, completed: Boolean) {
        if (draggedKey != key) return
        job?.cancel()
        if (!completed) {
            draggedKey = null
            show(source)
            return
        }
        val offset = translation(key)
        draggedKey = null
        val from = source.indexOfFirst { keyOf(it) == key }
        val to = places[key] ?: from
        if (from >= 0 && from != to) onMove(from, to) else show(source)
        releasedKey = key
        releasedOffset = offset
        job = scope.launch {
            if (!reduceMotion && offset != 0f) animate(offset, 0f, animationSpec = Motion.tween(Motion.QUICK)) { value, _ -> releasedOffset = value }
            releasedKey = null
            delay(SETTLE_MS)
            if (items !== source) show(source)
        }
    }

    internal fun moveBy(key: Any, delta: Int): Boolean {
        if (draggedKey != null || items !== source) return false
        val from = source.indexOfFirst { keyOf(it) == key }
        if (from < 0 || from + delta !in source.indices) return false
        job?.cancel()
        releasedKey = null
        show(source.moved(from, from + delta))
        onMove(from, from + delta)
        job = scope.launch {
            delay(SETTLE_MS)
            if (items !== source) show(source)
        }
        return true
    }
}

private const val SETTLE_MS = 1_000L

@Composable
fun <T : Any> rememberReorderState(
    items: List<T>,
    listState: LazyListState,
    key: (T) -> Any,
    onMove: (from: Int, to: Int) -> Unit,
): ReorderState<T> {
    val scope = rememberCoroutineScope()
    val density = LocalDensity.current
    val latest by rememberUpdatedState(onMove)
    val state = remember(listState, density.density) {
        with(density) { ReorderState(listState, scope, key, edge = 56.dp.toPx(), speed = 900.dp.toPx()) }.also { created ->
            created.onMove = { from, to -> latest(from, to) }
            created.sync(items)
        }
    }
    val reduce = LocalReduceMotion.current
    SideEffect {
        state.reduceMotion = reduce
        state.sync(items)
    }
    return state
}

/** Goes on the row: lifts it while dragged, slides the others aside and offers 上移 / 下移 to screen readers. */
// Retains LazyItemScope receiver so it can apply Modifier.animateItem(...) inside LazyColumn items.
@SuppressLint("ModifierFactoryExtensionFunction")
fun LazyItemScope.reorderRow(state: ReorderState<*>, key: Any, enabled: Boolean = true, draggedAlpha: Float = 0.92f): Modifier {
    if (!enabled) return Modifier
    val dragged = state.draggedKey == key
    return Modifier
        .then(if (!state.reduceMotion && state.draggedKey != null && !dragged) Modifier.animateItem(fadeInSpec = null, fadeOutSpec = null) else Modifier)
        .zIndex(if (dragged) 1f else 0f)
        .graphicsLayer {
            translationY = state.translation(key)
            alpha = if (dragged) draggedAlpha else 1f
        }
        .semantics {
            customActions = listOf(
                CustomAccessibilityAction("上移") { state.moveBy(key, -1) },
                CustomAccessibilityAction("下移") { state.moveBy(key, 1) },
            )
        }
}

/** The grip at the end of a row. Dragging starts as soon as it is touched. */
@Composable
fun ReorderHandle(state: ReorderState<*>, key: Any, modifier: Modifier = Modifier) {
    val tint = CloudyTheme.colors.inkMuted
    val haptics = LocalHapticFeedback.current
    Box(
        modifier = modifier
            .size(48.dp)
            .semantics { contentDescription = "拖动调整顺序" }
            .pointerInput(state, key) {
                awaitEachGesture {
                    val down = awaitFirstDown()
                    down.consume()
                    if (!state.start(key)) return@awaitEachGesture
                    var completed = false
                    try {
                        haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                        completed = drag(down.id) { change ->
                            state.dragBy(change.positionChange().y)
                            change.consume()
                        }
                    } finally {
                        state.finish(key, completed)
                    }
                }
            },
        contentAlignment = Alignment.Center,
    ) {
        Canvas(Modifier.size(18.dp)) {
            for (line in 0..2) {
                val y = size.height * (0.25f + 0.25f * line)
                drawLine(tint, Offset(0f, y), Offset(size.width, y), 1.8.dp.toPx(), StrokeCap.Round)
            }
        }
    }
}
