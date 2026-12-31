package com.markio520.cloudymusic.ui.player

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListLayoutInfo
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.BlurEffect
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.GraphicsLayerScope
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.TileMode
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.model.LinePose
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.LyricFrame
import com.markio520.cloudymusic.model.LyricMotionStyle
import com.markio520.cloudymusic.ui.components.sceneMask
import kotlin.math.roundToInt

/**
 * Where the list's lines are drawn. The list itself only jumps, once a line, to where the reading is; that a line
 * comes from the place before is drawn, from the media time, so that nothing is laid out for it. While the listener
 * looks through the list the lines stay where it has them.
 */
@Stable
private class LyricFlow(val state: LyricMotionState, val list: LazyListState) {
    /** Of what shows, in px: how high, where the line sung begins, and how much is laid out beyond either end. */
    var height = 0
    var lead = 0
    var beyond = 0

    /** How much of the space between two lines may be taken up while they arrive one by one. */
    var near = 0f

    var browsing by mutableStateOf(false)

    /** What a jump left of the way, and how much of it is still to go. */
    private var left = 0f
    private var rest by mutableFloatStateOf(0f)
    var jumps by mutableIntStateOf(0)
        private set

    private var forLayout: LazyListLayoutInfo? = null
    private var forFrame: LyricFrame? = null
    private var base = 0f
    private var travel = 0f

    /** A line of many rows begins higher, for its last to be seen too. */
    private fun raise(height: Int): Int = (lead + height - (this.height * 0.84f).toInt()).coerceIn(0, (lead - this.height * 0.14f).toInt().coerceAtLeast(0))

    private fun LazyListLayoutInfo.item(index: Int) = visibleItemsInfo.firstOrNull { it.index == index }

    private fun measure(frame: LyricFrame) {
        val info = list.layoutInfo
        if (info === forLayout && frame == forFrame) return
        forLayout = info
        forFrame = frame
        val to = info.item(frame.anchor)
        val from = info.item(frame.from)
        base = if (to == null) 0f else (-raise(to.size) - to.offset).toFloat()
        travel = if (to == null || from == null) 0f else (to.offset - from.offset + raise(to.size) - raise(from.size)).toFloat()
    }

    /** How far below its place in the list [line], which is [lag] behind, is drawn. */
    fun offset(line: Int, lag: Double): Float {
        if (browsing) return 0f
        measure(state.frame)
        return base + way(line, lag) + left * rest
    }

    /** What [line] still has to go. In 行间波浪 the one sung goes first, but never so far as to run into the others. */
    private fun way(line: Int, lag: Double): Float {
        val own = travel * lag.toFloat()
        val rows = line - state.frame.anchor
        if (state.config.style != LyricMotionStyle.LINE_WAVE || rows == 0) return own
        val first = travel * lagOf(state.frame.anchor).toFloat()
        return if (rows < 0) minOf(own, first - rows * near) else maxOf(own, first - rows * near)
    }

    /** Whether the line to come has room under the one sung, in 双行接唱. */
    fun nextFits(frame: LyricFrame, scale: Double): Boolean {
        val info = list.layoutInfo
        val next = info.item(frame.next) ?: return true
        val to = info.item(frame.anchor) ?: return true
        return lead - raise(to.size) + (next.offset - to.offset) + next.size * (1 + scale) / 2 <= height * 0.92f
    }

    private val pose = LinePose()

    private fun lagOf(line: Int): Double {
        state.track.line(state.config, state.pos, line, pose)
        return pose.lag
    }

    /** The reading goes to [next]: the list with it, unless the listener is looking through it. */
    fun move(next: LyricFrame, jump: Boolean) {
        if (browsing || next.anchor < 0) return
        if (jump) leaveFrom(next.anchor)
        val size = list.layoutInfo.item(next.anchor)?.size ?: 0
        list.requestScrollToItem(next.anchor, raise(size))
    }

    /** Remembers how far off [line] shows from where it belongs, to go on from there. One jump replaces another. */
    private fun leaveFrom(line: Int) {
        val most = beyond.toFloat()
        val shown = list.layoutInfo.item(line)
        val off = if (shown == null) {
            // Too far to have been in sight: only the direction it lies in.
            if (line > list.firstVisibleItemIndex) most / 2 else -most / 2
        } else {
            shown.offset + offset(line, lagOf(line)) + raise(shown.size)
        }
        left = off.coerceIn(-most, most)
        rest = state.config.redirect(0.0).toFloat()
        jumps++
    }

    suspend fun settle() {
        if (rest <= 0f) return
        val start = withFrameNanos { it }
        while (rest > 0f) withFrameNanos { state.frames++; rest = state.config.redirect((it - start) / 1e6).toFloat() }
    }

    fun browse(on: Boolean) {
        if (on == browsing) return
        val anchor = state.frame.anchor
        if (on) {
            // The lines stay under the finger: what they were drawn off by, the list now has.
            val off = offset(anchor, lagOf(anchor))
            rest = 0f
            browsing = true
            if (off != 0f) list.dispatchRawDelta(-off)
        } else {
            val shown = list.layoutInfo.item(anchor)
            leaveFrom(anchor)
            browsing = false
            list.requestScrollToItem(anchor, raise(shown?.size ?: 0))
        }
    }
}

/** The lyric list in one of the styles of docs/architecture/lyric-motion.md. 经典 has its own. */
@OptIn(ExperimentalFoundationApi::class)
@Composable
internal fun LyricMotionList(
    lines: List<LyricLine>,
    source: LyricMotionSource,
    list: LazyListState,
    /** The listener is looking through the list, or has just been. */
    browsing: Boolean,
    displayMode: LyricDisplayMode,
    main: TextStyle,
    sub: TextStyle,
    ink: Color,
    shadow: Shadow?,
    centered: Boolean,
    blurOthers: Boolean,
    side: androidx.compose.ui.unit.Dp,
    mask: Brush,
    onLine: (Int) -> Unit,
    onHold: (Int) -> Unit,
    onTapEmpty: () -> Unit,
    modifier: Modifier = Modifier,
    state: LyricMotionState = rememberLyricMotion(lines, source),
) {
    val flow = remember(state, list) { LyricFlow(state, list) }
    val light = LocalLightScene.current
    val shared = remember(state, ink, shadow, light) { LyricInk(state, ink, shadow, light) }
    val texts = remember(lines, displayMode) { arrayOfNulls<LyricText>(lines.size) }
    SideEffect { state.onMove = flow::move }
    LaunchedEffect(flow, browsing) { flow.browse(browsing) }
    LaunchedEffect(flow, flow.jumps) { flow.settle() }

    BoxWithConstraints(modifier.fillMaxSize().sceneMask(mask).clipToBounds()) {
        val density = LocalDensity.current
        val height = constraints.maxHeight
        val beyond = height / 2
        flow.height = height
        flow.lead = (height * 0.38f).toInt()
        flow.beyond = beyond
        remember(flow, height) {
            (!browsing && state.frame.anchor >= 0).also { if (it) list.requestScrollToItem(state.frame.anchor) }
        }
        val em = with(density) { main.fontSize.toPx() }
        val edge = with(density) { 6.dp.toPx() }
        // Of the 18 dp that part two lines whatever the size of the letters.
        flow.near = with(density) { 8.dp.toPx() }
        LazyColumn(
            state = list,
            // Laid out past what shows, for the lines still leaving it.
            modifier = Modifier
                .layout { measurable, room ->
                    val tall = measurable.measure(Constraints.fixed(room.maxWidth, height + 2 * beyond))
                    layout(room.maxWidth, height) { tall.place(0, -beyond) }
                }
                .pointerInput(Unit) { detectTapGestures(onTap = { onTapEmpty() }) },
            contentPadding = with(density) {
                PaddingValues(start = side, end = side, top = (flow.lead + beyond).toDp(), bottom = (beyond + height * 0.7f).toDp())
            },
        ) {
            itemsIndexed(lines, key = { index, line -> "${line.startMs}_$index" }) { index, line ->
                // It only ends the line before it.
                if (line.text.isBlank()) {
                    Spacer(Modifier)
                    return@itemsIndexed
                }
                val text = texts[index] ?: lyricText(line, displayMode).also { texts[index] = it }
                val pose = remember { LinePose() }
                val shows by remember(state, index) {
                    derivedStateOf {
                        flow.browsing || state.config.style != LyricMotionStyle.PAIR ||
                            index == state.frame.anchor || index == state.frame.next
                    }
                }
                LyricMotionLine(
                    index, text, shared, main, sub,
                    Modifier
                        .graphicsLayer {
                            state.track.line(state.config, state.pos, index, pose)
                            var light = pose.alpha.toFloat()
                            if (flow.browsing) light = maxOf(light, 0.5f)
                            else if (index == state.frame.next && state.config.style == LyricMotionStyle.PAIR && !flow.nextFits(state.frame, pose.scale)) light = 0f
                            translationY = flow.offset(index, pose.lag) + if (flow.browsing) 0f else pose.shift.toFloat() * em
                            val blur = if (!blurOthers || flow.browsing) 0f else lineBlur(state, index, pose)
                            show(light, pose.scale.toFloat(), centered, text.rtl, edge, blur.dp.toPx())
                        }
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(14.dp))
                        .combinedClickable(
                            enabled = shows,
                            onClickLabel = "从这句播放",
                            onLongClickLabel = "复制或分享这句",
                            onLongClick = { onHold(index) },
                        ) { onLine(index) }
                        .padding(horizontal = 6.dp, vertical = 9.dp),
                )
            }
        }
    }
}

/** 模糊其余歌词, passed on from line to line with the light; 聚焦 has its own measure. In dp. */
private fun lineBlur(state: LyricMotionState, index: Int, pose: LinePose): Float {
    val frame = state.frame
    if (state.config.style == LyricMotionStyle.FOCUS) return (pose.blur * 3f).toFloat()
    val lag = pose.lag.toFloat()
    val far = lyricBlurRadius(index - frame.anchor).value * (1 - lag) + lyricBlurRadius(index - frame.from).value * lag
    return far * (1 - pose.focus.toFloat())
}

private const val MAX_CACHED_BLUR_QUARTERS = 128
private val lyricBlurEffectCache = arrayOfNulls<BlurEffect>(MAX_CACHED_BLUR_QUARTERS + 1)

/** Quantizes blur radius to 0.25px steps and caches [BlurEffect] instances to avoid per-frame allocations. */
internal fun cachedLyricBlurEffect(blurPx: Float): BlurEffect? {
    val quarters = (blurPx * 4f).roundToInt()
    if (quarters < 2) return null
    if (quarters <= MAX_CACHED_BLUR_QUARTERS) {
        return lyricBlurEffectCache[quarters] ?: BlurEffect(quarters / 4f, quarters / 4f, TileMode.Decal).also {
            lyricBlurEffectCache[quarters] = it
        }
    }
    val soft = quarters / 4f
    return BlurEffect(soft, soft, TileMode.Decal)
}

private fun GraphicsLayerScope.show(light: Float, size: Float, centered: Boolean, rtl: Boolean, edge: Float, blur: Float) {
    alpha = light
    scaleX = size
    scaleY = size
    // From the side it is read from, so that lines keep one edge.
    val side = edge / this.size.width.coerceAtLeast(1f)
    transformOrigin = TransformOrigin(if (centered) 0.5f else if (rtl) 1 - side else side, 0.5f)
    // Letters over their own shadow only: no buffer for it.
    compositingStrategy = CompositingStrategy.ModulateAlpha
    renderEffect = cachedLyricBlurEffect(blur)
}

/**
 * The line sung on the open stage, with its translation or the line to come under it. It holds three lines at the
 * most, so they are placed here rather than by a list.
 */
@Composable
internal fun LyricMotionHeadline(
    lines: List<LyricLine>,
    source: LyricMotionSource,
    displayMode: LyricDisplayMode,
    main: TextStyle,
    sub: TextStyle,
    ink: Color,
    shadow: Shadow?,
    modifier: Modifier = Modifier,
    centered: Boolean = false,
) {
    val state = rememberLyricMotion(lines, source)
    val light = LocalLightScene.current
    val shared = remember(state, ink, shadow, light) { LyricInk(state, ink, shadow, light) }
    val texts = remember(lines, displayMode) { HashMap<Int, LyricText>() }
    val pose = remember { LinePose() }
    val frame = state.frame
    if (frame.anchor < 0) return
    val text = { i: Int -> texts.getOrPut(i) { lyricText(lines[i], displayMode) } }
    val pair = source.config.style == LyricMotionStyle.PAIR
    val leaving by remember(state) {
        derivedStateOf {
            state.track.line(state.config, state.pos, state.frame.from, pose)
            state.frame.from != state.frame.anchor && pose.lag > 0
        }
    }
    val em = with(LocalDensity.current) { main.fontSize.toPx() }
    val shown = buildList {
        add(frame.anchor)
        if (frame.next >= 0 && (pair || text(frame.anchor).sub.isBlank())) add(frame.next)
        if (leaving) add(frame.from)
    }
    var turn by remember { mutableIntStateOf(0) }
    Layout(
        content = {
            for (i in shown) key(i) {
                val own = remember { LinePose() }
                val hidden = i != frame.anchor && i != frame.next
                LyricMotionLine(
                    i, text(i), shared, main, sub,
                    Modifier
                        .graphicsLayer {
                            state.track.line(state.config, state.pos, i, own)
                            val lag = own.lag.toFloat()
                            // Three seats only: who has none comes and goes with the turn.
                            val seat = when {
                                pair || i == frame.anchor -> 1f
                                i == frame.next -> 1 - lag
                                else -> lag * lag
                            }
                            translationY = turn * lag + own.shift.toFloat() * em
                            show(own.alpha.toFloat() * seat, own.scale.toFloat(), centered, text(i).rtl, 0f, 0f)
                        }
                        .then(if (hidden) Modifier.clearAndSetSemantics {} else Modifier),
                )
            }
        },
        modifier = modifier,
    ) { measurables, room ->
        val each = measurables.map { it.measure(Constraints(maxWidth = room.maxWidth)) }
        val gap = 14.dp.roundToPx()
        val first = each[0].height
        val before = shown.indexOf(frame.from).takeIf { leaving && it >= 0 }?.let { each[it].height + gap } ?: 0
        turn = before
        val next = shown.indexOf(frame.next).takeIf { it > 0 }
        val under = if (next == null) 0 else gap + each[next].height
        val fits = !room.hasBoundedHeight || first + under <= room.maxHeight
        layout(room.maxWidth, if (fits) first + under else minOf(first, room.maxHeight)) {
            shown.forEachIndexed { k, i ->
                when (i) {
                    frame.anchor -> each[k].place(0, 0)
                    frame.next -> if (fits) each[k].place(0, first + gap)
                    else -> each[k].place(0, -before)
                }
            }
        }
    }
}
