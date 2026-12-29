package com.markio520.cloudymusic.ui.player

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
import androidx.compose.foundation.layout.BoxWithConstraints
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
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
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

/** The play order in the queue header; a tap goes to the next one, like the button of the player. */
@Composable
private fun PlayModeChip(mode: PlayMode, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .clickable(onClickLabel = "切换播放模式", onClick = onClick)
            .heightIn(min = 48.dp)
            .padding(vertical = 6.dp)
            .clip(CircleShape)
            .background(c.hoverVeil)
            .padding(horizontal = 7.dp)
            .semantics(mergeDescendants = true) { contentDescription = "播放模式：${mode.label}" },
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(playModeIcon(mode), contentDescription = null, tint = c.inkPrimary, modifier = Modifier.size(15.dp))
        Spacer(Modifier.width(5.dp))
        Text(
            when (mode) {
                PlayMode.SEQUENTIAL -> "顺序"
                PlayMode.SHUFFLE -> "随机"
                PlayMode.REPEAT_ALL -> "循环"
                PlayMode.REPEAT_ONE -> "单曲"
            },
            fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = c.inkPrimary, maxLines = 1,
        )
    }
}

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
    val queueState = rememberLazyListState(initialFirstVisibleItemIndex = queueInitialIndex(playback.currentIndex))
    var mode by rememberSaveable { mutableStateOf(QueueMode.LIST) }
    var searching by rememberSaveable { mutableStateOf(false) }
    var query by rememberSaveable { mutableStateOf("") }
    var menuOpen by remember { mutableStateOf(false) }
    var selectedKeys by remember(playback.queue) { mutableStateOf(setOf<String>()) }
    var confirmClearAction by remember(playback.queue, playback.currentIndex) { mutableStateOf<String?>(null) } // "all" | "others" | "played"
    var showSaveDialog by rememberSaveable { mutableStateOf(false) }
    var saveName by rememberSaveable { mutableStateOf("当前队列") }

    // Keep the full queue and its scroll position while narrowing the visible results.
    val allRows = remember(playback.queue) {
        val keys = queueRowKeys(playback.queue)
        playback.queue.mapIndexed { i, item -> QueueRow(keys[i], i, item) }
    }
    val revision = remember(allRows) { Any() }
    val q = query.trim()
    val rows = remember(allRows, q) {
        if (q.isEmpty()) allRows else allRows.filter {
            it.track.title.contains(q, true) || it.track.artist.contains(q, true)
        }
    }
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

    CloudySheet(
        onDismiss = onDismiss,
        onBack = {
            val inside = queueBack(mode, searching) == QueueBack.TO_LIST
            if (inside) toList()
            inside
        },
    ) {
        val canLocate = mode == QueueMode.LIST && playback.currentIndex in playback.queue.indices
        val headerButtons: @Composable () -> Unit = {
            if (mode == QueueMode.LIST && playback.queue.isNotEmpty()) {
                PlayModeChip(playback.playMode, onCyclePlayMode)
                Text(
                    "停止并清空",
                    modifier = Modifier.padding(start = 6.dp).clickable { confirmClearAction = "all" }
                        .heightIn(min = 48.dp).padding(vertical = 6.dp)
                        .clip(CircleShape).background(c.hoverVeil).padding(horizontal = 7.dp).wrapContentHeight(),
                    fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = c.inkPrimary, maxLines = 1,
                )
            }
        }
        BoxWithConstraints(Modifier.fillMaxWidth()) {
            // Two 48dp actions, icons, spacing and padding, plus the title and six action characters.
            val separateActions = maxWidth < (206 + 150 * LocalDensity.current.fontScale).dp
            Column {
                Row(
                    modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp).padding(start = 16.dp, end = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(
                        Modifier.weight(1f).then(
                            if (canLocate) Modifier.clickable(onClickLabel = "定位当前播放") {
                                toList()
                                queueState.requestScrollToItem(playback.currentIndex)
                            } else Modifier,
                        ).heightIn(min = 48.dp),
                        verticalArrangement = Arrangement.Center,
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text("播放队列", fontSize = 18.sp, fontWeight = FontWeight.Bold, color = c.inkPrimary, maxLines = 1)
                            if (canLocate) {
                                Spacer(Modifier.width(4.dp))
                                Icon(CloudyIcons.Locate, "定位当前播放", tint = c.accentInk, modifier = Modifier.size(16.dp))
                            }
                        }
                        Text(
                            if (q.isEmpty()) queueSummary(playback.queue.size, playback.queueTotalDurationMs)
                            else "匹配 ${rows.size} 首 · 共 ${playback.queue.size} 首",
                            fontSize = 12.sp, color = c.inkSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis,
                        )
                    }
                    if (!separateActions) headerButtons()
                    if (mode != QueueMode.LIST) {
                        TextButton(onClick = toList, modifier = Modifier.heightIn(min = 48.dp)) { Text("完成", color = c.accentInk) }
                    } else if (playback.queue.isNotEmpty()) {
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

                if (separateActions && mode == QueueMode.LIST && playback.queue.isNotEmpty()) {
                    Row(Modifier.fillMaxWidth().padding(start = 16.dp, end = 24.dp, bottom = 4.dp), Arrangement.End) { headerButtons() }
                }
            }
        }

        if (canLocate && !searching && playback.playMode == PlayMode.SHUFFLE &&
            playback.queue.size > 1 && playback.shuffleOrder.size == playback.queue.size
        ) {
            val order = playback.shuffleOrder
            val current = remember(order, playback.currentIndex) { order.indexOf(playback.currentIndex) }
            if (current >= 0) key(order, current) {
                Row(Modifier.fillMaxWidth().padding(start = 16.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text("接下来", color = c.inkSecondary, fontSize = 12.sp)
                    LazyRow(Modifier.weight(1f)) {
                        items(order.size - 1) { offset ->
                            val index = order[(current + 1 + offset) % order.size]
                            val track = playback.queue.getOrNull(index) ?: return@items
                            Text(
                                "${offset + 1} · ${track.title}",
                                modifier = Modifier.clickable { onSelectIndex(index) }.widthIn(min = 48.dp, max = 180.dp)
                                    .heightIn(min = 48.dp).padding(horizontal = 10.dp).wrapContentHeight(),
                                color = c.accentInk, fontSize = 13.sp, maxLines = 1, overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }
            }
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

        if (mode == QueueMode.BATCH) {
            val hiddenCount = remember(rows, selectedKeys) {
                if (q.isEmpty()) 0 else selectedKeys.size - rows.count { it.key in selectedKeys }
            }
            Row(
                modifier = Modifier.fillMaxWidth().padding(start = 24.dp, end = 16.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Column(Modifier.weight(1f)) {
                    Text("已选 ${selectedKeys.size} 首", fontSize = 13.sp, color = c.inkSecondary)
                    if (hiddenCount > 0) {
                        Text("含筛选外 $hiddenCount 首", fontSize = 12.sp, color = c.inkSecondary)
                    }
                }
                TextButton(
                    modifier = Modifier.heightIn(min = 48.dp),
                    enabled = selectedKeys.isNotEmpty(),
                    onClick = {
                        onRemoveRows(allRows.filter { it.key in selectedKeys }.mapTo(HashSet()) { it.index })
                        toList()
                    },
                ) {
                    Text("批量移除", color = if (selectedKeys.isEmpty()) c.inkMuted else c.accentInk)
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
                        modifier = reorderRow(reorder, key, enabled = mode == QueueMode.REORDER),
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 58.dp)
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
                                .padding(start = 16.dp, end = if (mode == QueueMode.LIST) 6.dp else 14.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            if (mode == QueueMode.BATCH) {
                                Icon(
                                    imageVector = if (checked) CloudyIcons.Select else CloudyIcons.Square,
                                    contentDescription = if (checked) "已选" else "未选",
                                    tint = if (checked) c.accent else c.inkMuted,
                                    modifier = Modifier.size(20.dp),
                                )
                                Spacer(Modifier.width(12.dp))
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
                            if (mode == QueueMode.LIST) {
                                IconButton(onClick = { onRemoveIndex(realIdx) }, modifier = Modifier.size(48.dp)) {
                                    Icon(CloudyIcons.Close, "移除第 ${realIdx + 1} 首：${item.title}", tint = c.inkSecondary, modifier = Modifier.size(18.dp))
                                }
                            }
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
                TextButton(onClick = onUndo, modifier = Modifier.heightIn(min = 48.dp)) { Text("撤销", color = c.accentInk) }
            }
        }
    }

    CloudyMenuSheet(expanded = menuOpen, onDismissRequest = { menuOpen = false }, title = "队列操作") {
        fun pick(action: () -> Unit): () -> Unit = {
            menuOpen = false
            action()
        }
        CloudyMenuItem("搜索队列", CloudyIcons.Search, pick { searching = true })
        CloudyMenuItem("调整顺序", CloudyIcons.Sort, pick {
            mode = QueueMode.REORDER
            searching = false
            query = ""
        })
        CloudyMenuItem("批量管理", CloudyIcons.Select, pick { mode = QueueMode.BATCH })
        CloudyMenuItem("存为歌单…", CloudyIcons.PlaylistAdd, pick { showSaveDialog = true })
        CloudyMenuDivider()
        if (playback.queueUndo != null) {
            CloudyMenuItem("撤销上次改动", CloudyIcons.Undo, pick(onUndo))
        }
        if (playback.currentIndex > 0) {
            CloudyMenuItem("清除已播放…", CloudyIcons.DoneAll, pick { confirmClearAction = "played" })
        }
        if (playback.queue.size > 1) {
            CloudyMenuItem("清除当前以外…", CloudyIcons.Funnel, pick { confirmClearAction = "others" })
        }
        CloudyMenuItem("停止并清空队列…", CloudyIcons.Trash, pick { confirmClearAction = "all" }, isDanger = true)
    }

    confirmClearAction?.let { action ->
        val (title, msg) = when (action) {
            "all" -> "停止并清空队列" to "可以撤销。"
            "others" -> "清除当前以外的歌曲" to "将移除 ${playback.queue.size - 1} 首，可以撤销。"
            else -> "清除已播放歌曲" to "将移除 ${playback.currentIndex} 首，可以撤销。"
        }
        CloudyDialog(
            title = title,
            subtitle = msg,
            onDismissRequest = { confirmClearAction = null },
            confirmLabel = "确认",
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
