package com.markio520.cloudymusic.ui.components

import androidx.compose.animation.core.animate
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.util.VelocityTracker
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType
import kotlin.math.roundToInt

/** Which row of one list is slid open; opening another closes it. */
@Stable
class SwipeRevealState {
    var openKey by mutableStateOf<Any?>(null)
}

/** Scrolling the list closes the open row. */
@Composable
fun rememberSwipeReveal(listState: LazyListState): SwipeRevealState {
    val state = remember { SwipeRevealState() }
    LaunchedEffect(listState) {
        snapshotFlow { listState.isScrollInProgress }.collect { if (it) state.openKey = null }
    }
    return state
}

private val SwipeActionWidth = 64.dp

internal fun swipeNeedsSettle(offset: Float, target: Float, dragging: Boolean) = !dragging && offset != target

/**
 * A song row swiped left shows 下一首 / 加歌单 / 喜欢 over its right end; the song stays readable.
 * The same actions are in the row's ⋯ menu, so nothing depends on the gesture.
 */
@Composable
fun SwipeSongRow(
    key: Any,
    reveal: SwipeRevealState,
    isFavorite: Boolean,
    onPlayNext: () -> Unit,
    onAddToPlaylist: () -> Unit,
    onToggleFavorite: () -> Unit,
    modifier: Modifier = Modifier,
    /** Off while several rows are being selected. */
    enabled: Boolean = true,
    /** Room left at the right for something lying over the list, such as the letter bar. */
    endInset: Dp = 0.dp,
    content: @Composable () -> Unit,
) {
    val c = CloudyTheme.colors
    val haptics = LocalHapticFeedback.current
    val full = with(LocalDensity.current) { (SwipeActionWidth * 3 + endInset).toPx() }
    val revealed by remember(reveal, key) { derivedStateOf { reveal.openKey == key } }
    val target = if (enabled && revealed) -full else 0f
    var offset by remember(key) { mutableFloatStateOf(target) }
    var dragging by remember(key) { mutableStateOf(false) }
    val reduce = LocalReduceMotion.current
    val settle by remember(key, target, enabled) {
        derivedStateOf { swipeNeedsSettle(offset, target, enabled && dragging) }
    }
    if (settle) LaunchedEffect(key, target, reduce) {
        if (reduce) offset = target
        else animate(offset, target) { value, _ -> offset = value }
    }
    if (!enabled && (revealed || dragging)) SideEffect {
        dragging = false
        if (reveal.openKey == key) reveal.openKey = null
    }
    fun run(action: () -> Unit) {
        // An action can still be drawn for a few frames while its row closes.
        if (!enabled || reveal.openKey != key) return
        reveal.openKey = null
        action()
    }
    Box(
        modifier
            .pointerInput(enabled, key, reveal, full, haptics) {
                if (!enabled) return@pointerInput
                val tracker = VelocityTracker()
                val fling = 800.dp.toPx()
                detectHorizontalDragGestures(
                    onDragStart = {
                        dragging = true
                        tracker.resetTracking()
                        if (reveal.openKey != key) reveal.openKey = null
                    },
                    onDragCancel = { dragging = false },
                    onDragEnd = {
                        val velocity = tracker.calculateVelocity().x
                        val open = velocity < -fling || (velocity <= fling && offset < -full * 0.4f)
                        if (open && !revealed) haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                        reveal.openKey = if (open) key else null
                        dragging = false
                    },
                    onHorizontalDrag = { change, delta ->
                        tracker.addPosition(change.uptimeMillis, change.position)
                        offset = (offset + delta).coerceIn(-full, 0f)
                    },
                )
            },
    ) {
        content()
        val showActions by remember(key) { derivedStateOf { offset < 0f } }
        if (showActions) {
            // While open a tap on what shows of the row only closes it.
            Box(Modifier.matchParentSize().clickable(onClickLabel = "收起快捷操作") { reveal.openKey = null })
            Box(Modifier.matchParentSize().clipToBounds()) {
                Row(
                    Modifier
                        .align(Alignment.CenterEnd)
                        .fillMaxHeight()
                        .offset { IntOffset((full + offset).roundToInt(), 0) }
                        .padding(end = endInset),
                ) {
                    SwipeAction(CloudyIcons.PlayNext, "下一首", Color(0xFF5B6579)) { run(onPlayNext) }
                    SwipeAction(CloudyIcons.PlaylistAdd, "加歌单", Color(0xFF79869B)) { run(onAddToPlaylist) }
                    val favorite = withTapFeedback(onToggleFavorite)
                    SwipeAction(
                        if (isFavorite) CloudyIcons.HeartFilled else CloudyIcons.Heart,
                        if (isFavorite) "取消喜欢" else "喜欢",
                        c.heart,
                    ) { run(favorite) }
                }
            }
        }
    }
}

@Composable
private fun SwipeAction(icon: ImageVector, label: String, color: Color, onClick: () -> Unit) {
    Column(
        Modifier
            .width(SwipeActionWidth)
            .fillMaxHeight()
            .background(color)
            .clickable(role = Role.Button, onClickLabel = label, onClick = onClick),
        verticalArrangement = Arrangement.Center,
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Icon(icon, contentDescription = null, tint = Color.White, modifier = Modifier.size(20.dp))
        Text(label, fontSize = CloudyType.Small, color = Color.White, maxLines = 1)
    }
}
