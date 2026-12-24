package com.markio520.cloudymusic.ui.player

import androidx.compose.animation.core.animate
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.draggable
import androidx.compose.foundation.gestures.rememberDraggableState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ArrowDownward
import androidx.compose.material.icons.rounded.ArrowUpward
import androidx.compose.material.icons.rounded.CheckBox
import androidx.compose.material.icons.rounded.CheckBoxOutlineBlank
import androidx.compose.material.icons.rounded.DoneAll
import androidx.compose.material.icons.rounded.FilterList
import androidx.compose.material.icons.rounded.MoreHoriz
import androidx.compose.material.icons.rounded.SwapVert
import androidx.compose.material.icons.rounded.Undo
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.customActions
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
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlin.math.roundToInt

private enum class QueueMode { LIST, REORDER, BATCH }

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

@Composable
fun EnhancedQueueSheet(
    playback: PlaybackUiState,
    onDismiss: () -> Unit,
    onSelectIndex: (Int) -> Unit,
    onRemoveIndex: (Int) -> Unit,
    onMoveItem: (Int, Int) -> Unit,
    onRemoveBatch: (Set<String>) -> Unit,
    onClearAll: () -> Unit,
    onClearOthers: () -> Unit,
    onClearPlayed: () -> Unit,
    onUndoClear: () -> Unit,
    onSaveAsPlaylist: (String) -> Unit,
) {
    val c = CloudyTheme.colors
    val listState = rememberLazyListState(initialFirstVisibleItemIndex = queueInitialIndex(playback.currentIndex))
    var mode by remember { mutableStateOf(QueueMode.LIST) }
    var searching by remember { mutableStateOf(false) }
    var query by remember { mutableStateOf("") }
    var menuOpen by remember { mutableStateOf(false) }
    var selectedKeys by remember { mutableStateOf(setOf<String>()) }
    var confirmClearAction by remember { mutableStateOf<String?>(null) } // "all" | "others" | "played"
    var showSaveDialog by remember { mutableStateOf(false) }
    var saveName by remember { mutableStateOf("当前队列") }

    val rowKeys = remember(playback.queue) { queueRowKeys(playback.queue) }
    val indexedQueue = remember(playback.queue, query) {
        val q = query.trim()
        playback.queue.mapIndexedNotNull { idx, item ->
            if (q.isEmpty() || item.title.contains(q, true) || item.artist.contains(q, true)) {
                idx to item
            } else null
        }
    }

    CloudySheet(onDismiss = onDismiss) {
        Row(
            modifier = Modifier.fillMaxWidth().height(48.dp).padding(start = 24.dp, end = 16.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text("播放队列", fontSize = 18.sp, fontWeight = FontWeight.Bold, color = c.inkPrimary)
            Spacer(Modifier.width(8.dp))
            Text("${playback.queue.size}", fontSize = 14.sp, color = c.inkMuted)
            Spacer(Modifier.weight(1f))
            if (mode != QueueMode.LIST) {
                TextButton(onClick = {
                    mode = QueueMode.LIST
                    selectedKeys = emptySet()
                }) { Text("完成", color = c.accent) }
            } else if (playback.queue.isNotEmpty()) {
                IconButton(onClick = { menuOpen = true }, modifier = Modifier.size(40.dp)) {
                    Icon(Icons.Rounded.MoreHoriz, contentDescription = "队列操作", tint = c.inkSecondary, modifier = Modifier.size(22.dp))
                }
            }
        }

        if (searching && playback.queue.isNotEmpty()) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 18.dp, vertical = 4.dp)
                    .height(38.dp)
                    .clip(CircleShape)
                    .background(c.hoverVeil)
                    .padding(horizontal = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(CloudyIcons.Search, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(6.dp))
                Box(Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                    if (query.isEmpty()) Text("搜索队列", fontSize = 12.5.sp, color = c.inkMuted)
                    BasicTextField(
                        value = query,
                        onValueChange = { query = it },
                        singleLine = true,
                        textStyle = MaterialTheme.typography.bodyMedium.copy(color = c.inkPrimary),
                        cursorBrush = SolidColor(c.accent),
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
                IconButton(
                    onClick = {
                        query = ""
                        searching = false
                    },
                    modifier = Modifier.size(28.dp),
                ) {
                    Icon(CloudyIcons.Close, contentDescription = "关闭搜索", tint = c.inkMuted, modifier = Modifier.size(15.dp))
                }
            }
        }

        if (mode == QueueMode.BATCH) {
            Row(
                modifier = Modifier.fillMaxWidth().padding(start = 24.dp, end = 16.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text("已选 ${selectedKeys.size} 首", fontSize = 13.sp, color = c.inkSecondary)
                TextButton(
                    enabled = selectedKeys.isNotEmpty(),
                    onClick = {
                        onRemoveBatch(selectedKeys)
                        selectedKeys = emptySet()
                        mode = QueueMode.LIST
                    },
                ) {
                    Text("批量移除", color = if (selectedKeys.isEmpty()) c.inkMuted else c.accent)
                }
            }
        }

        if (indexedQueue.isEmpty()) {
            Column(
                modifier = Modifier.fillMaxWidth().padding(vertical = 36.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Text(
                    text = if (playback.queue.isEmpty()) "播放队列为空" else "未找到匹配曲目",
                    fontSize = 13.5.sp,
                    color = c.inkMuted,
                )
                if (playback.queue.isEmpty() && playback.canUndoQueueClear) {
                    TextButton(onClick = onUndoClear) { Text("撤销清空", color = c.accent) }
                }
            }
        } else {
            LazyColumn(
                state = listState,
                modifier = Modifier.fillMaxWidth().weight(1f, fill = false),
                contentPadding = PaddingValues(bottom = 16.dp),
            ) {
                itemsIndexed(indexedQueue, key = { _, pair -> rowKeys[pair.first] }) { _, (realIdx, item) ->
                    val active = realIdx == playback.currentIndex
                    val checked = item.identityKey in selectedKeys
                    SwipeToRemoveRow(enabled = mode == QueueMode.LIST, onRemove = { onRemoveIndex(realIdx) }) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(58.dp)
                                .clickable {
                                    when (mode) {
                                        QueueMode.BATCH -> selectedKeys =
                                            if (checked) selectedKeys - item.identityKey else selectedKeys + item.identityKey
                                        QueueMode.LIST -> onSelectIndex(realIdx)
                                        QueueMode.REORDER -> Unit
                                    }
                                }
                                .padding(horizontal = 24.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            if (mode == QueueMode.BATCH) {
                                Icon(
                                    imageVector = if (checked) Icons.Rounded.CheckBox else Icons.Rounded.CheckBoxOutlineBlank,
                                    contentDescription = if (checked) "已选" else "未选",
                                    tint = if (checked) c.accent else c.inkMuted,
                                    modifier = Modifier.size(20.dp),
                                )
                                Spacer(Modifier.width(12.dp))
                            }
                            Column(Modifier.weight(1f)) {
                                Text(
                                    text = item.title,
                                    fontSize = 15.sp,
                                    fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                                    color = if (active) c.accent else c.inkPrimary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                Text(
                                    text = item.artist,
                                    fontSize = 12.sp,
                                    color = c.inkMuted,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            if (mode == QueueMode.REORDER) {
                                IconButton(
                                    onClick = { onMoveItem(realIdx, realIdx - 1) },
                                    enabled = realIdx > 0,
                                    modifier = Modifier.size(34.dp),
                                ) {
                                    Icon(Icons.Rounded.ArrowUpward, contentDescription = "上移", tint = c.inkPrimary, modifier = Modifier.size(18.dp))
                                }
                                IconButton(
                                    onClick = { onMoveItem(realIdx, realIdx + 1) },
                                    enabled = realIdx < playback.queue.lastIndex,
                                    modifier = Modifier.size(34.dp),
                                ) {
                                    Icon(Icons.Rounded.ArrowDownward, contentDescription = "下移", tint = c.inkPrimary, modifier = Modifier.size(18.dp))
                                }
                            } else if (active) {
                                AnimatedEqBars(isPlaying = playback.isPlaying, color = c.accent)
                            }
                        }
                    }
                }
            }
        }
    }

    CloudyMenuSheet(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
        fun pick(action: () -> Unit): () -> Unit = {
            menuOpen = false
            action()
        }
        CloudyMenuItem("搜索队列", CloudyIcons.Search, pick { searching = true })
        CloudyMenuItem("调整顺序", Icons.Rounded.SwapVert, pick {
            mode = QueueMode.REORDER
            searching = false
            query = ""
        })
        CloudyMenuItem("批量管理", Icons.Rounded.CheckBox, pick { mode = QueueMode.BATCH })
        CloudyMenuItem("存为歌单…", CloudyIcons.PlaylistAdd, pick { showSaveDialog = true })
        CloudyMenuDivider()
        if (playback.canUndoQueueClear) {
            CloudyMenuItem("撤销清空", Icons.Rounded.Undo, pick(onUndoClear))
        }
        if (playback.currentIndex > 0) {
            CloudyMenuItem("清除已播放…", Icons.Rounded.DoneAll, pick { confirmClearAction = "played" })
        }
        if (playback.queue.size > 1) {
            CloudyMenuItem("清除当前以外…", Icons.Rounded.FilterList, pick { confirmClearAction = "others" })
        }
        CloudyMenuItem("停止并清空队列…", CloudyIcons.Trash, pick { confirmClearAction = "all" }, isDanger = true)
    }

    confirmClearAction?.let { action ->
        val (title, msg) = when (action) {
            "all" -> "停止并清空队列" to "可以撤销。"
            "others" -> "清除当前以外的歌曲" to "将移除 ${playback.queue.size - 1} 首。"
            else -> "清除已播放歌曲" to "将移除 ${playback.currentIndex} 首。"
        }
        CloudyDialog(
            title = title,
            subtitle = msg,
            onDismissRequest = { confirmClearAction = null },
            confirmLabel = "确认",
            onConfirm = {
                when (action) {
                    "all" -> {
                        mode = QueueMode.LIST
                        searching = false
                        query = ""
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
private fun SwipeToRemoveRow(enabled: Boolean, onRemove: () -> Unit, content: @Composable () -> Unit) {
    val c = CloudyTheme.colors
    val density = LocalDensity.current
    val fling = with(density) { 800.dp.toPx() }
    val remove by rememberUpdatedState(onRemove)
    var offset by remember { mutableFloatStateOf(0f) }
    var width by remember { mutableIntStateOf(0) }
    val drag = rememberDraggableState { delta -> offset = (offset + delta).coerceIn(-width.toFloat(), 0f) }
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .height(58.dp)
            .clipToBounds()
            .onSizeChanged { width = it.width }
            .semantics {
                if (enabled) {
                    customActions = listOf(CustomAccessibilityAction("从队列移除") { remove(); true })
                }
            }
            .draggable(
                state = drag,
                orientation = Orientation.Horizontal,
                enabled = enabled,
                onDragStopped = { velocity ->
                    val gone = shouldRemoveOnSwipe(offset, width.toFloat(), velocity, fling)
                    animate(offset, if (gone) -width.toFloat() else 0f) { v, _ -> offset = v }
                    if (gone) {
                        remove()
                        offset = 0f
                    }
                },
            ),
    ) {
        if (offset < 0f) {
            Box(
                modifier = Modifier
                    .align(Alignment.CenterEnd)
                    .width(with(density) { -offset.toDp() })
                    .fillMaxHeight()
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
