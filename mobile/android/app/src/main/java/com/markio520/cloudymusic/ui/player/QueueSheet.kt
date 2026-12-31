package com.markio520.cloudymusic.ui.player

import androidx.compose.material3.Checkbox
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.runtime.key
import com.markio520.cloudymusic.model.PlayMode
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.animate
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.util.VelocityTracker
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.playback.playedRows as computePlayedRows
import com.markio520.cloudymusic.ui.components.AnimatedEqBars
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.CloudyMenuDivider
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import com.markio520.cloudymusic.ui.components.CloudySheet
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.ReorderHandle
import com.markio520.cloudymusic.ui.components.LocalReduceMotion
import com.markio520.cloudymusic.ui.components.Motion
import com.markio520.cloudymusic.ui.components.rememberReorderState
import com.markio520.cloudymusic.ui.components.reorderRow
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import androidx.compose.foundation.layout.RowScope
import androidx.compose.material3.HorizontalDivider
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import com.markio520.cloudymusic.ui.theme.inkOnAccent
import kotlin.math.roundToInt
import kotlinx.coroutines.delay

internal enum class QueueMode { LIST, REORDER, BATCH }

/** What system back does in the sheet: leave searching, selecting or sorting first, then close. */
internal enum class QueueBack { TO_LIST, CLOSE }

internal fun queueBack(mode: QueueMode, searching: Boolean): QueueBack =
    if (mode != QueueMode.LIST || searching) QueueBack.TO_LIST else QueueBack.CLOSE

/** One line of the sheet: its place in the queue and a [key] that stays with the song. */
private data class QueueRow(val key: String, val index: Int, val track: TrackItem)

/** 「32 首 · 2 小时 5 分」, without the length when no song says how long it is. */
internal fun queueSummary(count: Int, totalMs: Long): String {
    val minutes = totalMs / 60_000L
    val length = when {
        minutes <= 0L -> return "$count 首"
        minutes < 60L -> "$minutes 分钟"
        minutes % 60L == 0L -> "${minutes / 60L} 小时"
        else -> "${minutes / 60L} 小时 ${minutes % 60L} 分"
    }
    return "$count 首 · $length"
}

/** How long the sheet offers 撤销 right after a change; the ⋯ menu keeps it until the next one. */
private const val UNDO_STRIP_MS = 6_000L

/** Where the list starts on open: the current song, with the one before it still visible. */
internal fun queueInitialIndex(currentIndex: Int): Int = (currentIndex - 1).coerceAtLeast(0)

/**
 * One key per queue row that stays with its song when rows above are removed, so swipe state never
 * jumps to a neighbour. Repeated songs are told apart by occurrence.
 */
internal fun queueRowKeys(queue: List<TrackItem>): List<String> {
    val seen = HashMap<String, Int>()
    return queue.map { track ->
        val n = seen.getOrDefault(track.identityKey, 0)
        seen[track.identityKey] = n + 1
        "${track.identityKey}#$n"
    }
}

/**
 * Whether releasing a row removes it: a leftward flick, or dragged past 40% of the width without
 * flicking back. [offset] and [velocity] are negative to the left.
 */
internal fun shouldRemoveOnSwipe(offset: Float, width: Float, velocity: Float, flingVelocity: Float): Boolean = when {
    width <= 0f || offset >= 0f -> false
    velocity >= flingVelocity -> false
    velocity <= -flingVelocity -> -offset >= width * 0.15f
    else -> -offset >= width * 0.4f
}

/** The frame of every bottom bar (mock `.bar`): a hairline, then a 63dp row. */
@Composable
private fun QueueBarFrame(horizontal: Dp, gap: Dp = 0.dp, content: @Composable RowScope.() -> Unit) {
    Column(Modifier.fillMaxWidth()) {
        HorizontalDivider(thickness = 1.dp, color = CloudyTheme.colors.hairline)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 63.dp)
                .padding(start = horizontal, end = horizontal, bottom = 4.dp),
            horizontalArrangement = Arrangement.spacedBy(gap),
            verticalAlignment = Alignment.CenterVertically,
            content = content,
        )
    }
}

/** One of the four equal bottom-bar buttons: icon above label. */
@Composable
private fun RowScope.QueueBarButton(
    label: String,
    icon: ImageVector,
    description: String,
    enabled: Boolean = true,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    Column(
        modifier = Modifier
            .weight(1f)
            .clickable(enabled = enabled, onClickLabel = description, onClick = onClick)
            .heightIn(min = 56.dp)
            .semantics(mergeDescendants = true) { contentDescription = description },
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(3.dp, Alignment.CenterVertically),
    ) {
        Icon(icon, contentDescription = null, tint = if (enabled) c.inkSecondary else c.inkMuted, modifier = Modifier.size(22.dp))
        Text(
            label, fontSize = 11.5.sp, lineHeight = 16.sp, textAlign = TextAlign.Center, maxLines = 2,
            color = if (enabled) c.inkPrimary else c.inkMuted,
        )
    }
}

/**
 * Bottom bar for 顺序播放/随机播放 (queue-1normal, queue-2shuffle): the four direct, 1-tap actions
 * that used to take two taps through the ⋯ menu or live up in the header. The first one is the play
 * order; a tap goes to the next one, like the button of the player.
 */
@Composable
private fun QueueBottomBar(
    playMode: PlayMode,
    canLocate: Boolean,
    onCyclePlayMode: () -> Unit,
    onLocate: () -> Unit,
    onReorder: () -> Unit,
    onBatch: () -> Unit,
) {
    QueueBarFrame(horizontal = 8.dp) {
        QueueBarButton(
            label = when (playMode) {
                PlayMode.SEQUENTIAL -> "顺序"
                PlayMode.SHUFFLE -> "随机"
                PlayMode.REPEAT_ALL -> "循环"
                PlayMode.REPEAT_ONE -> "单曲"
            },
            icon = playModeIcon(playMode),
            description = "播放模式：${playMode.label}，点按切换",
            onClick = onCyclePlayMode,
        )
        QueueBarButton("定位当前", CloudyIcons.Locate, "定位当前播放", enabled = canLocate, onClick = onLocate)
        QueueBarButton("调整顺序", CloudyIcons.Sort, "调整顺序", onClick = onReorder)
        QueueBarButton("批量管理", CloudyIcons.Select, "批量管理", onClick = onBatch)
    }
}

/** A 48dp capsule button of the 批量管理 / 调整顺序 bars (mock `.pill`). */
@Composable
private fun QueuePill(
    label: String,
    modifier: Modifier,
    primary: Boolean,
    enabled: Boolean = true,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    val solid = if (c.isDark) c.accent else c.accentInk
    Box(
        modifier = modifier
            .heightIn(min = 48.dp)
            .clip(CircleShape)
            .background(if (primary && enabled) solid else c.hoverVeil)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .padding(horizontal = 12.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            label, fontSize = 14.sp, fontWeight = FontWeight.SemiBold,
            color = when {
                !enabled -> c.inkMuted
                primary -> inkOnAccent(solid)
                else -> c.inkPrimary
            },
        )
    }
}

/** Bottom bar while QueueMode.REORDER: a full-width 完成. */
@Composable
private fun ReorderBottomBar(onDone: () -> Unit) {
    QueueBarFrame(horizontal = 16.dp) {
        QueuePill("完成", Modifier.weight(1f), primary = true, onClick = onDone)
    }
}

/** Bottom bar while QueueMode.BATCH: gray 完成 and the large red 移除 N 首 (grayed at 0). */
@Composable
private fun BatchBottomBar(selectedCount: Int, onRemove: () -> Unit, onDone: () -> Unit) {
    QueueBarFrame(horizontal = 16.dp, gap = 12.dp) {
        QueuePill("完成", Modifier.width(112.dp), primary = false, onClick = onDone)
        QueuePill("移除 $selectedCount 首", Modifier.weight(1f), primary = true, enabled = selectedCount > 0, onClick = onRemove)
    }
}

/**
 * Option C's one-line control (queue-2shuffle): "按随机顺序排列" / right-aligned "看原顺序" link with a
 * sort icon, in a slim ~36dp bar — replacing the old segmented tabs/pills. It is a toggle, not a
 * one-way link: once viewing the original order the label and link swap meaning so tapping again
 * returns to the shuffle order.
 */
@Composable
private fun ShuffleOrderBar(viewingOriginal: Boolean, onToggle: () -> Unit) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier.fillMaxWidth().heightIn(min = 36.dp).padding(horizontal = 16.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            if (viewingOriginal) "按原顺序排列" else "按随机顺序排列",
            modifier = Modifier.weight(1f),
            fontSize = 13.sp, color = c.inkSecondary,
        )
        val label = if (viewingOriginal) "看随机顺序" else "看原顺序"
        Row(
            modifier = Modifier
                .clickable(onClickLabel = label, onClick = onToggle)
                .heightIn(min = 36.dp)
                .padding(start = 4.dp)
                .semantics(mergeDescendants = true) { contentDescription = label },
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            Icon(CloudyIcons.Sort, contentDescription = null, tint = c.accentInk, modifier = Modifier.size(15.dp))
            Text(label, color = c.accentInk, fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun EnhancedQueueSheet(
    playback: PlaybackUiState,
    onDismiss: () -> Unit,
    onSelectIndex: (Int) -> Unit,
    onRemoveIndex: (Int) -> Unit,
    onMoveItem: (Int, Int) -> Unit,
    onRemoveRows: (Set<Int>) -> Unit,
    onClearAll: () -> Unit,
    onClearOthers: () -> Unit,
    onClearPlayed: () -> Unit,
    onUndo: () -> Unit,
    onSaveAsPlaylist: (String) -> Unit,
    onCyclePlayMode: () -> Unit = {},
) {
    val c = CloudyTheme.colors
    var mode by rememberSaveable { mutableStateOf(QueueMode.LIST) }
    var searching by rememberSaveable { mutableStateOf(false) }
    var query by rememberSaveable { mutableStateOf("") }
    var menuOpen by remember { mutableStateOf(false) }
    var selectedKeys by remember(playback.queue) { mutableStateOf(setOf<String>()) }
    var confirmClearAction by remember(playback.queue, playback.currentIndex) { mutableStateOf<String?>(null) } // "all" | "others" | "played"
    var showSaveDialog by rememberSaveable { mutableStateOf(false) }
    var saveName by rememberSaveable { mutableStateOf("当前队列") }
    // "随机顺序" is selected by default on entering shuffle; resets whenever play mode changes so the
    // next time shuffle turns on it again starts on the shuffle order, not a stale 原顺序 choice.
    var shuffleViewOriginal by rememberSaveable(playback.playMode) { mutableStateOf(false) }

    // Keep the full queue and its scroll position while narrowing the visible results.
    val allRows = remember(playback.queue) {
        val keys = queueRowKeys(playback.queue)
        playback.queue.mapIndexed { i, item -> QueueRow(keys[i], i, item) }
    }
    val revision = remember(allRows) { Any() }
    // The shuffle order is only trustworthy once it has been recomputed for this exact queue; until
    // then (just after a reshuffle) fall back to showing the original order, per the edge case called
    // out in notes/queue.md. 调整顺序 always drags the original order, never the derived shuffle one.
    val shuffleReady = playback.playMode == PlayMode.SHUFFLE && playback.shuffleOrder.size == allRows.size
    val showShuffleOrder = mode != QueueMode.REORDER && shuffleReady && !shuffleViewOriginal
    val orderedRows = remember(allRows, showShuffleOrder, playback.shuffleOrder) {
        if (showShuffleOrder) playback.shuffleOrder.mapNotNull { allRows.getOrNull(it) } else allRows
    }
    val q = query.trim()
    val rows = remember(orderedRows, q) {
        if (q.isEmpty()) orderedRows else orderedRows.filter {
            it.track.title.contains(q, true) || it.track.artist.contains(q, true)
        }
    }
    val initialDisplayIndex = remember {
        if (playback.playMode == PlayMode.SHUFFLE && playback.shuffleOrder.size == playback.queue.size) {
            playback.shuffleOrder.indexOf(playback.currentIndex).takeIf { it >= 0 } ?: playback.currentIndex
        } else playback.currentIndex
    }
    val queueState = rememberLazyListState(initialFirstVisibleItemIndex = queueInitialIndex(initialDisplayIndex))
    val listState = if (q.isEmpty()) queueState else key(q) { rememberLazyListState() }
    val reorder = rememberReorderState(rows, listState, key = { it.key }) { from, to -> onMoveItem(rows[from].index, rows[to].index) }
    val seenUndo = remember { playback.queueUndo?.id }
    var undoShown by remember { mutableStateOf(false) }
    LaunchedEffect(playback.queueUndo?.id) {
        undoShown = playback.queueUndo != null && playback.queueUndo.id != seenUndo
        if (undoShown) {
            delay(UNDO_STRIP_MS)
            undoShown = false
        }
    }
    val toList = {
        mode = QueueMode.LIST
        selectedKeys = emptySet()
        searching = false
        query = ""
    }
    // Which rows 清除已播放 would remove: shuffle-order "already played" in shuffle mode (the real
    // fix — it used to just take everything before currentIndex in queue order, which in shuffle
    // mode clears unplayed songs and misses played ones), original order otherwise.
    val playedRows = remember(playback.queue.size, playback.currentIndex, playback.playMode, playback.shuffleOrder) {
        computePlayedRows(playback.queue.size, playback.currentIndex, playback.playMode, playback.shuffleOrder)
    }

    CloudySheet(
        onDismiss = onDismiss,
        onBack = {
            val inside = queueBack(mode, searching) == QueueBack.TO_LIST
            if (inside) toList()
            inside
        },
    ) {
        val canLocate = mode == QueueMode.LIST && playback.currentIndex in playback.queue.indices
        val hiddenCount = remember(rows, selectedKeys, q) {
            if (q.isEmpty()) 0 else selectedKeys.size - rows.count { it.key in selectedKeys }
        }
        // Title, search and … on the first line; everything else (play mode, 定位当前, 调整顺序,
        // 批量管理, 完成) now lives in the bottom bar below the list. 全选 sits where search and … were.
        Row(
            modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp).padding(start = 16.dp, end = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            FlowRow(Modifier.weight(1f), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                val title = when (mode) {
                    QueueMode.LIST -> "播放队列"
                    QueueMode.BATCH -> "批量管理"
                    QueueMode.REORDER -> "调整顺序"
                }
                Text(title, Modifier.alignByBaseline(), fontSize = 18.sp, fontWeight = FontWeight.Bold, color = c.inkPrimary, maxLines = 1)
                Text(
                    when {
                        mode == QueueMode.BATCH -> "已选 ${selectedKeys.size} 首"
                        q.isEmpty() -> queueSummary(playback.queue.size, playback.queueTotalDurationMs)
                        else -> "匹配 ${rows.size} 首 · 共 ${playback.queue.size} 首"
                    },
                    modifier = Modifier.alignByBaseline(),
                    fontSize = 12.sp, color = c.inkSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis,
                )
                if (mode == QueueMode.BATCH && hiddenCount > 0) {
                    Text("含筛选外 $hiddenCount 首", Modifier.alignByBaseline(), fontSize = 12.sp, color = c.inkSecondary)
                }
            }
            if (mode == QueueMode.BATCH && rows.isNotEmpty()) {
                val allSelected = rows.all { it.key in selectedKeys }
                TextButton(
                    onClick = {
                        selectedKeys = if (allSelected) selectedKeys - rows.map { it.key }.toSet()
                        else selectedKeys + rows.map { it.key }
                    },
                    modifier = Modifier.heightIn(min = 48.dp),
                ) { Text(if (allSelected) "取消全选" else "全选", color = c.accentInk) }
            }
            if (mode == QueueMode.LIST && playback.queue.isNotEmpty()) {
                if (!searching) {
                    IconButton(onClick = { searching = true }, modifier = Modifier.size(48.dp)) {
                        Icon(CloudyIcons.Search, contentDescription = "搜索队列", tint = c.inkSecondary, modifier = Modifier.size(20.dp))
                    }
                }
                IconButton(onClick = { menuOpen = true }, modifier = Modifier.size(48.dp)) {
                    Icon(CloudyIcons.More, contentDescription = "队列操作", tint = c.inkSecondary, modifier = Modifier.size(22.dp))
                }
            }
        }

        if (mode != QueueMode.REORDER && !searching && shuffleReady && playback.queue.size > 1) {
            ShuffleOrderBar(viewingOriginal = shuffleViewOriginal) { shuffleViewOriginal = !shuffleViewOriginal }
        }

        if (searching && playback.queue.isNotEmpty()) {
            val searchField = remember { FocusRequester() }
            LaunchedEffect(Unit) { searchField.requestFocus() }
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 18.dp, vertical = 4.dp)
                    .heightIn(min = 48.dp)
                    .clip(CircleShape)
                    .background(c.hoverVeil)
                    .padding(horizontal = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(CloudyIcons.Search, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(6.dp))
                Box(Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                    if (query.isEmpty()) Text("搜索队列", fontSize = 12.5.sp, color = c.inkSecondary)
                    BasicTextField(
                        value = query,
                        onValueChange = { query = it },
                        singleLine = true,
                        textStyle = MaterialTheme.typography.bodyMedium.copy(color = c.inkPrimary),
                        cursorBrush = SolidColor(c.accent),
                        decorationBox = { editor ->
                            Box(Modifier.fillMaxWidth().heightIn(min = 48.dp), contentAlignment = Alignment.CenterStart) {
                                editor()
                            }
                        },
                        modifier = Modifier.fillMaxWidth().focusRequester(searchField)
                            .semantics { contentDescription = "按歌名或歌手搜索队列" },
                    )
                }
                IconButton(
                    onClick = {
                        query = ""
                        searching = false
                    },
                    modifier = Modifier.size(48.dp),
                ) {
                    Icon(CloudyIcons.Close, contentDescription = "关闭搜索", tint = c.inkSecondary, modifier = Modifier.size(20.dp))
                }
            }
        }

        if (rows.isEmpty()) {
            Column(
                modifier = Modifier.fillMaxWidth().padding(vertical = 36.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Text(
                    text = if (playback.queue.isEmpty()) "播放队列为空" else "未找到匹配曲目",
                    fontSize = 13.5.sp,
                    color = c.inkSecondary,
                )
                if (playback.queue.isEmpty() && playback.queueUndo != null) {
                    TextButton(onClick = onUndo, modifier = Modifier.heightIn(min = 48.dp)) { Text("撤销清空", color = c.accentInk) }
                }
            }
        } else {
            LazyColumn(
                state = listState,
                modifier = Modifier.fillMaxWidth().weight(1f, fill = false),
                contentPadding = PaddingValues(bottom = 16.dp),
            ) {
                items(reorder.items, key = { it.key }) { (key, realIdx, item) ->
                    val active = realIdx == playback.currentIndex
                    val checked = key in selectedKeys
                    SwipeToRemoveRow(
                        enabled = mode == QueueMode.LIST,
                        revision = revision,
                        onRemove = { onRemoveIndex(realIdx) },
                        // The row being dragged lifts off the list (queue-4reorder), so its neighbours never show through.
                        modifier = reorderRow(reorder, key, enabled = mode == QueueMode.REORDER, draggedAlpha = 1f).then(
                            if (reorder.draggedKey == key) Modifier.shadow(8.dp).background(c.surfaceElevated) else Modifier,
                        ),
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 58.dp)
                                .background(if (active) c.accentSoft else Color.Transparent)
                                .semantics {
                                    if (active) stateDescription = "当前曲目"
                                    if (mode == QueueMode.BATCH) selected = checked
                                }
                                .clickable(enabled = mode != QueueMode.REORDER) {
                                    when (mode) {
                                        QueueMode.BATCH -> selectedKeys =
                                            if (checked) selectedKeys - key else selectedKeys + key
                                        QueueMode.LIST -> onSelectIndex(realIdx)
                                        QueueMode.REORDER -> Unit
                                    }
                                }
                                .padding(start = 16.dp, end = 16.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            if (mode == QueueMode.BATCH) {
                                // The row takes the tap; the box is the same one every multi-select list uses.
                                Checkbox(
                                    checked = checked, onCheckedChange = null,
                                    modifier = Modifier.semantics { contentDescription = if (checked) "已选" else "未选" },
                                )
                                Spacer(Modifier.width(10.dp))
                            }
                            CoverArt(item.coverUri, 40.dp, cornerRadius = 8.dp, seed = item.title + item.artist)
                            Spacer(Modifier.width(12.dp))
                            Column(Modifier.weight(1f)) {
                                Text(
                                    text = item.title,
                                    fontSize = 15.sp,
                                    fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                                    color = if (active) c.accentInk else c.inkPrimary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                Text(
                                    text = item.artist,
                                    fontSize = 12.sp,
                                    color = c.inkSecondary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            if (mode == QueueMode.REORDER) {
                                ReorderHandle(reorder, key)
                            } else if (active) {
                                Spacer(Modifier.width(8.dp))
                                AnimatedEqBars(isPlaying = playback.isPlaying, color = c.accent)
                            }
                            // The trailing × was removed: swipe-to-remove (still on this row) and 批量管理
                            // are the only ways to remove a song now — fewer accidental taps while scrolling.
                        }
                    }
                }
            }
        }

        AnimatedVisibility(undoShown && playback.queue.isNotEmpty() && playback.queueUndo != null) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(start = 18.dp, end = 18.dp, bottom = 10.dp)
                    .clip(CircleShape)
                    .background(c.hoverVeil)
                    .padding(start = 16.dp, end = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = playback.queueUndo?.label.orEmpty(),
                    fontSize = 13.sp,
                    color = c.inkSecondary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f).semantics { liveRegion = LiveRegionMode.Polite },
                )
                TextButton(onClick = onUndo, modifier = Modifier.heightIn(min = 48.dp)) {
                    Text("撤销", fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = c.accentInk)
                }
            }
        }

        if (playback.queue.isNotEmpty()) {
            when (mode) {
                QueueMode.LIST -> QueueBottomBar(
                    playMode = playback.playMode,
                    canLocate = canLocate,
                    onCyclePlayMode = onCyclePlayMode,
                    onLocate = {
                        searching = false
                        query = ""
                        val target = orderedRows.indexOfFirst { it.index == playback.currentIndex }.takeIf { it >= 0 }
                            ?: playback.currentIndex
                        queueState.requestScrollToItem(target)
                    },
                    onReorder = {
                        mode = QueueMode.REORDER
                        searching = false
                        query = ""
                    },
                    onBatch = { mode = QueueMode.BATCH },
                )
                QueueMode.REORDER -> ReorderBottomBar(onDone = toList)
                QueueMode.BATCH -> BatchBottomBar(
                    selectedCount = selectedKeys.size,
                    onRemove = {
                        onRemoveRows(allRows.filter { it.key in selectedKeys }.mapTo(HashSet()) { it.index })
                        toList()
                    },
                    onDone = toList,
                )
            }
        }
    }

    // 搜索队列/调整顺序/批量管理 are now direct 1-tap bottom-bar entries; keep them out of this menu
    // so they are not offered twice.
    CloudyMenuSheet(expanded = menuOpen, onDismissRequest = { menuOpen = false }, title = "队列操作") {
        fun pick(action: () -> Unit): () -> Unit = {
            menuOpen = false
            action()
        }
        CloudyMenuItem("存为歌单…", CloudyIcons.PlaylistAdd, pick { showSaveDialog = true })
        CloudyMenuDivider()
        if (playback.queueUndo != null) {
            CloudyMenuItem("撤销上次改动", CloudyIcons.Undo, pick(onUndo))
        }
        if (playedRows.isNotEmpty()) {
            CloudyMenuItem("清除已播放…", CloudyIcons.DoneAll, pick { confirmClearAction = "played" })
        }
        if (playback.queue.size > 1) {
            // 漏斗（筛选）图标看不懂，换成「列表＋叉」（设计稿 queue-6menu）。
            CloudyMenuItem("清除当前以外…", CloudyIcons.ClearOthers, pick { confirmClearAction = "others" })
        }
        CloudyMenuItem("停止并清空队列…", CloudyIcons.Trash, pick { confirmClearAction = "all" }, isDanger = true)
    }

    confirmClearAction?.let { action ->
        val (title, msg) = when (action) {
            "all" -> "停止并清空队列？" to "可以撤销。"
            "others" -> "清除当前以外的歌曲？" to "将移除 ${playback.queue.size - 1} 首，可以撤销。"
            else -> "清除已播放歌曲？" to "将移除 ${playedRows.size} 首，可以撤销。"
        }
        CloudyDialog(
            title = title,
            subtitle = msg,
            onDismissRequest = { confirmClearAction = null },
            confirmLabel = if (action == "all") "清空" else "清除",
            isDanger = action == "all",
            onConfirm = {
                when (action) {
                    "all" -> {
                        toList()
                        onClearAll()
                    }
                    "others" -> onClearOthers()
                    "played" -> onClearPlayed()
                }
                confirmClearAction = null
            },
        ) {}
    }

    if (showSaveDialog) {
        CloudyDialog(
            title = "将队列保存为歌单",
            onDismissRequest = { showSaveDialog = false },
            confirmLabel = "保存",
            onConfirm = {
                onSaveAsPlaylist(saveName)
                showSaveDialog = false
            },
        ) {
            CloudyTextField(value = saveName, onValueChange = { saveName = it }, placeholder = "歌单名称")
        }
    }
}

/** Swipe left to remove; the red strip with the bin grows from the right edge as the row moves. */
@Composable
private fun SwipeToRemoveRow(
    enabled: Boolean,
    revision: Any,
    onRemove: () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    val c = CloudyTheme.colors
    val density = LocalDensity.current
    val fling = with(density) { 800.dp.toPx() }
    val remove by rememberUpdatedState(onRemove)
    val reduce = LocalReduceMotion.current
    var offset by remember(enabled, revision) { mutableFloatStateOf(0f) }
    var width by remember { mutableIntStateOf(0) }
    var removing by remember(enabled, revision) { mutableStateOf(false) }
    var dragging by remember(enabled, revision) { mutableStateOf(false) }
    // A cancelled gesture must never be interpreted as a zero-velocity release past 40%.
    // Discard the pending removal too if the queue changes while the row is sliding out.
    if (removing || (!dragging && offset != 0f)) LaunchedEffect(revision, removing, reduce) {
        if (!reduce) animate(offset, if (removing) -width.toFloat() else 0f, animationSpec = Motion.tween(Motion.QUICK)) { v, _ ->
            offset = v
        }
        if (removing) remove()
        offset = 0f
        removing = false
    }
    Box(
        modifier = modifier
            .fillMaxWidth()
            .clipToBounds()
            .onSizeChanged { width = it.width }
            .semantics {
                if (enabled && !removing) {
                    customActions = listOf(CustomAccessibilityAction("从队列移除") {
                        if (removing || dragging) false else {
                            removing = true
                            true
                        }
                    })
                }
            }
            .pointerInput(enabled, revision, removing) {
                if (!enabled || removing) return@pointerInput
                val tracker = VelocityTracker()
                detectHorizontalDragGestures(
                    onDragStart = {
                        dragging = true
                        tracker.resetTracking()
                    },
                    onDragCancel = { dragging = false },
                    onDragEnd = {
                        removing = shouldRemoveOnSwipe(offset, width.toFloat(), tracker.calculateVelocity().x, fling)
                        dragging = false
                    },
                    onHorizontalDrag = { change, delta ->
                        tracker.addPosition(change.uptimeMillis, change.position)
                        offset = (offset + delta).coerceIn(-width.toFloat(), 0f)
                    },
                )
            },
    ) {
        if (offset < 0f) {
            Box(
                modifier = Modifier
                    .matchParentSize()
                    .padding(start = with(density) { (width + offset).coerceAtLeast(0f).toDp() })
                    .clipToBounds()
                    .background(c.danger),
                contentAlignment = Alignment.Center,
            ) {
                Icon(CloudyIcons.Trash, contentDescription = null, tint = Color.White, modifier = Modifier.size(20.dp))
            }
        }
        Box(Modifier.offset { IntOffset(offset.roundToInt(), 0) }) { content() }
    }
}
