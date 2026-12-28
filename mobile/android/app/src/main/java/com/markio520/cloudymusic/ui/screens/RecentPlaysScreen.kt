package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.ui.components.CloudyIcons
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import com.markio520.cloudymusic.ui.icons.Icons
import com.markio520.cloudymusic.ui.icons.automirrored.rounded.QueueMusic
import com.markio520.cloudymusic.ui.icons.rounded.CheckBox
import com.markio520.cloudymusic.ui.icons.rounded.CheckBoxOutlineBlank
import com.markio520.cloudymusic.ui.icons.rounded.Checklist
import com.markio520.cloudymusic.ui.icons.rounded.History
import com.markio520.cloudymusic.ui.icons.rounded.Replay
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.RecentPlayGroup
import com.markio520.cloudymusic.model.BatchSelectionState
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.groupRecentPlaysByDate
import com.markio520.cloudymusic.ui.components.BatchSelectionButton
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.LocalInstalledSources
import com.markio520.cloudymusic.ui.components.QualityBadge
import com.markio520.cloudymusic.ui.components.listBadge
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme

internal class RecentRows(val groups: List<RecentPlayGroup>) {
    val tracks = groups.flatMap { group -> group.items.asSequence().map { it.first } }
    val keys = com.markio520.cloudymusic.ui.player.queueRowKeys(tracks)
    val offsets = IntArray(groups.size).also { starts ->
        for (i in 1 until groups.size) starts[i] = starts[i - 1] + groups[i - 1].items.size
    }
}

internal fun recentRows(items: List<Pair<TrackItem, Long>>, query: String): RecentRows {
    val q = query.trim()
    val filtered = if (q.isEmpty()) items else items.filter { (track, _) ->
        track.title.contains(q, true) || track.artist.contains(q, true) || track.album.contains(q, true)
    }
    return RecentRows(groupRecentPlaysByDate(filtered))
}

/**
 * B05 最近播放管理页：
 * - 顶部搜索过滤播放历史
 * - 按本地日期分组（「今天」「昨天」「yyyy年M月d日」），不伪造播放次数或听歌时长
 * - 支持单条删除、清空全部（二次确认，筛选状态下明确标注清空范围与总数）、清空后撤销横幅
 * - 支持点击重播、添加到歌单、以及遵循可见范围规则的批量操作
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun RecentPlaysScreen(
    recentItems: List<Pair<TrackItem, Long>>,
    favoriteKeys: Set<String>,
    currentPlayingKey: String?,
    isPlaying: Boolean,
    bottomContentPadding: Dp,
    onBack: () -> Unit,
    onPlayTrack: (List<TrackItem>, Int) -> Unit,
    onPlayNext: (TrackItem) -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onAddToPlaylist: (TrackItem) -> Unit,
    onRemoveItem: (TrackItem) -> Unit,
    onClearAll: () -> Unit,
    undoBannerVisible: Boolean = false,
    undoClearedCount: Int = 0,
    onUndoClear: (() -> Unit)? = null,
    onDismissUndo: (() -> Unit)? = null,
    onBatchPlayNext: ((List<TrackItem>) -> Unit)? = null,
    /** Second argument: call once the songs were added (leaves multi-select). */
    onBatchAddToPlaylist: ((List<TrackItem>, () -> Unit) -> Unit)? = null,
    onBatchRemove: ((List<TrackItem>) -> Unit)? = null,
    onOpenTrackActions: ((TrackItem) -> Unit)? = null,
    totalRecordCount: Int = recentItems.size,
) {
    val c = CloudyTheme.colors
    var searchQuery by rememberSaveable { mutableStateOf("") }
    var clearRequest by remember { mutableStateOf<Any?>(null) }
    val selectionState = remember { mutableStateOf(BatchSelectionState()) }
    var batchState by selectionState
    var pruneNotice by remember { mutableStateOf<String?>(null) }

    val rows = rememberRows(recentItems.size, SnapshotRef(recentItems), searchQuery.trim()) {
        recentRows(recentItems, searchQuery)
    }
    val visibleTracks = rows?.tracks.orEmpty()
    val orderedSelected = remember(batchState, rows) { batchState.orderedSelected(visibleTracks) }
    val normalState = rememberLazyListState()
    val listState = if (searchQuery.isBlank()) normalState else rememberLazyListState()

    // 切换搜索筛选后自动剔除隐藏项的选中状态；计算中不清掉仍可能命中的选择。
    LaunchedEffect(rows, batchState.active) {
        if (batchState.active && rows != null) {
            val pruned = batchState.pruneToVisible(visibleTracks)
            if (pruned.prunedCount > 0) {
                batchState = pruned.state
                pruneNotice = pruned.notice
            }
        }
    }

    androidx.activity.compose.BackHandler(enabled = batchState.active) {
        batchState = batchState.exit()
        pruneNotice = null
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding().sideInsets(),
        ) {
            // 顶部栏
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 12.dp, vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CircularIconButton(
                    icon = if (batchState.active) CloudyIcons.Close else CloudyIcons.Back,
                    size = 48.dp,
                    contentDescription = if (batchState.active) "退出批量选择" else "返回",
                    onClick = {
                        if (batchState.active) {
                            batchState = batchState.exit()
                            pruneNotice = null
                        } else {
                            onBack()
                        }
                    },
                )
                Spacer(Modifier.width(6.dp))
                // Keep the count whole. If the actions cannot fit, move the group to a second row.
                FlowRow(
                    modifier = Modifier.weight(1f),
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Column {
                        val picked = if (rows == null) batchState.count else orderedSelected.size
                        Text(
                            text = if (batchState.active) "已选 $picked 首" else "最近播放",
                            style = MaterialTheme.typography.titleLarge,
                            color = c.inkPrimary,
                        )
                        Text(
                            text = if (searchQuery.isNotBlank() || totalRecordCount != recentItems.size) {
                                "${visibleTracks.size} / $totalRecordCount"
                            } else {
                                "${recentItems.size} 首"
                            },
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkSecondary,
                        )
                    }
                    if (totalRecordCount > 0 && !batchState.active) {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            if (recentItems.isNotEmpty()) CircularIconButton(
                                icon = Icons.Rounded.Checklist,
                                size = 48.dp,
                                contentDescription = "批量管理",
                                onClick = { batchState = batchState.enter() },
                            )
                            CircularIconButton(
                                icon = CloudyIcons.Trash,
                                size = 48.dp,
                                contentDescription = "清空全部",
                                tint = c.dangerInk,
                                onClick = { clearRequest = Any() },
                            )
                        }
                    } else if (batchState.active && rows != null) {
                        val allSelected = visibleTracks.isNotEmpty() && orderedSelected.size == visibleTracks.size
                        Row {
                            BatchSelectionButton(
                                if (allSelected) "取消全选" else "全选当前(${visibleTracks.size})",
                                enabled = visibleTracks.isNotEmpty(),
                            ) { batchState = batchState.toggleSelectAll(visibleTracks) }
                            if (orderedSelected.size in 1 until visibleTracks.size) {
                                BatchSelectionButton("反选", true) { batchState = batchState.invert(visibleTracks) }
                            }
                        }
                    }
                }
            }

            // 顶部搜索框
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CloudyTextField(
                    value = searchQuery,
                    onValueChange = { searchQuery = it },
                    placeholder = "搜索",
                    leadingIcon = CloudyIcons.Search,
                    modifier = Modifier.weight(1f),
                )
                if (searchQuery.isNotBlank()) {
                    Spacer(Modifier.width(6.dp))
                    CircularIconButton(
                        icon = CloudyIcons.Close,
                        contentDescription = "清除搜索",
                        size = 32.dp,
                        iconSize = 16.dp,
                        onClick = { searchQuery = "" },
                    )
                }
            }

            // 批量选择范围剔除提示
            AnimatedVisibility(visible = pruneNotice != null && batchState.active, enter = fadeIn(), exit = fadeOut()) {
                val msg = pruneNotice.orEmpty()
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 4.dp)
                        .clip(RoundedCornerShape(CloudyCorners.Small))
                        .background(c.accentSoft)
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = msg,
                        style = MaterialTheme.typography.labelMedium,
                        color = c.accentInk,
                        modifier = Modifier.weight(1f),
                    )
                    IconButton(onClick = { pruneNotice = null }, modifier = Modifier.size(48.dp)) {
                        Icon(CloudyIcons.Close, contentDescription = "关闭提示", tint = c.accentInk, modifier = Modifier.size(16.dp))
                    }
                }
            }

            // 清空后撤销横幅（保留期间新播放记录）
            AnimatedVisibility(
                visible = undoBannerVisible && onUndoClear != null,
                enter = fadeIn(),
                exit = fadeOut(),
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 6.dp)
                        .clip(RoundedCornerShape(CloudyCorners.Card))
                        .background(c.surfaceElevated)
                        .border(1.dp, c.hairline, RoundedCornerShape(CloudyCorners.Card))
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(
                        imageVector = Icons.Rounded.Replay,
                        contentDescription = null,
                        tint = c.accent,
                        modifier = Modifier.size(18.dp),
                    )
                    Spacer(Modifier.width(8.dp))
                    Text(
                        text = "已清空 $undoClearedCount 条",
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkPrimary,
                        modifier = Modifier.weight(1f),
                    )
                    BatchSelectionButton("撤销", onUndoClear != null) { onUndoClear?.invoke() }
                    if (onDismissUndo != null) {
                        IconButton(onClick = onDismissUndo, modifier = Modifier.size(48.dp)) {
                            Icon(
                                imageVector = CloudyIcons.Close,
                                contentDescription = "关闭",
                                tint = c.inkMuted,
                                modifier = Modifier.size(16.dp),
                            )
                        }
                    }
                }
            }

            // 列表主体
            if (rows == null) {
                Box(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) {
                    androidx.compose.material3.CircularProgressIndicator()
                }
            } else if (rows.groups.isEmpty()) {
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .padding(bottom = bottomContentPadding),
                    contentAlignment = Alignment.Center,
                ) {
                    EmptyStateView(
                        icon = Icons.Rounded.History,
                        title = when {
                            searchQuery.isNotBlank() -> "未找到匹配的播放记录"
                            totalRecordCount > 0 -> "曲目暂时不在曲库中"
                            else -> "还没有最近播放记录"
                        },
                        actionLabel = if (searchQuery.isNotBlank()) "清除搜索" else null,
                        onAction = if (searchQuery.isNotBlank()) ({ searchQuery = "" }) else null,
                    )
                }
            } else {
                LazyColumn(
                    state = listState,
                    modifier = Modifier.weight(1f),
                    contentPadding = PaddingValues(
                        start = 12.dp,
                        end = 12.dp,
                        top = 6.dp,
                        bottom = if (batchState.active) 16.dp else bottomContentPadding + 24.dp,
                    ),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    rows.groups.forEachIndexed { groupIndex, group ->
                        val start = rows.offsets[groupIndex]
                        item(key = "header_${group.dateLabel}", contentType = "day") {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 8.dp, vertical = 8.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Text(
                                    text = group.dateLabel,
                                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Bold),
                                    color = c.inkSecondary,
                                )
                                Text(
                                    text = "${group.items.size} 首",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = c.inkMuted,
                                )
                            }
                        }

                        itemsIndexed(
                            items = group.items,
                            key = { index, _ -> "recent_${rows.keys[start + index]}" },
                            contentType = { _, _ -> "song" },
                        ) { index, (track, _) ->
                            if (batchState.active) {
                                SelectableRecentRow(
                                    track = track,
                                    selected = batchState.isSelected(track.identityKey),
                                    onToggle = { batchState = batchState.toggle(track.identityKey) },
                                )
                            } else {
                                TrackRow(
                                    track = track,
                                    isPlaying = currentPlayingKey == track.identityKey,
                                    isActuallyPlaying = currentPlayingKey == track.identityKey && isPlaying,
                                    isFavorite = track.identityKey in favoriteKeys,
                                    onClick = { onPlayTrack(visibleTracks, start + index) },
                                    onToggleFavorite = { onToggleFavorite(track) },
                                    onPlayNext = { onPlayNext(track) },
                                    onAddToPlaylist = { onAddToPlaylist(track) },
                                    onRemove = { onRemoveItem(track) },
                                    onMoreClick = onOpenTrackActions?.let { cb -> { cb(track) } },
                                    contentPadding = PaddingValues(start = 8.dp),
                                )
                            }
                        }
                    }
                }
            }

            // 批量操作底部栏
            if (batchState.active && rows != null) {
                val actions = BatchActions(selectionState, orderedSelected)
                val hasSelected = orderedSelected.isNotEmpty()
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(c.navBarSurface)
                        .border(1.dp, c.hairline)
                        .padding(horizontal = 16.dp, vertical = 10.dp)
                        .padding(bottom = bottomContentPadding),
                    horizontalArrangement = Arrangement.SpaceEvenly,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    if (onBatchPlayNext != null) {
                        BatchActionItem(
                            icon = Icons.AutoMirrored.Rounded.QueueMusic,
                            label = "下一首播",
                            enabled = hasSelected,
                            onClick = { actions.submit(onBatchPlayNext) },
                        )
                    }
                    if (onBatchAddToPlaylist != null) {
                        BatchActionItem(
                            icon = CloudyIcons.PlaylistAdd,
                            label = "加入歌单",
                            enabled = hasSelected,
                            onClick = { actions.choosePlaylist(onBatchAddToPlaylist) },
                        )
                    }
                    if (onBatchRemove != null) {
                        BatchActionItem(
                            icon = CloudyIcons.Trash,
                            label = "删除记录",
                            enabled = hasSelected,
                            isDanger = true,
                            onClick = { actions.submit(onBatchRemove) },
                        )
                    }
                }
            }
        }
    }

    clearRequest?.let { request ->
        CloudyDialog(
            title = "清空最近播放",
            subtitle = "全部 $totalRecordCount 条，包含筛选外和暂未显示的记录。可以撤销。",
            onDismissRequest = { if (clearRequest === request) clearRequest = null },
            confirmLabel = "确认清空全部",
            isDanger = true,
            onConfirm = {
                if (clearRequest === request) {
                    clearRequest = null
                    batchState = batchState.exit()
                    onClearAll()
                }
            },
        ) {}
    }
}

@Composable
private fun SelectableRecentRow(
    track: TrackItem,
    selected: Boolean,
    onToggle: () -> Unit,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(CloudyCorners.Card))
            .background(if (selected) c.accentSoft else c.surface)
            .toggleable(value = selected, role = Role.Checkbox) { onToggle() }
            .padding(horizontal = 10.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(
            imageVector = if (selected) Icons.Rounded.CheckBox else Icons.Rounded.CheckBoxOutlineBlank,
            contentDescription = null,
            tint = if (selected) c.accentInk else c.inkSecondary,
            modifier = Modifier.size(22.dp),
        )
        Spacer(Modifier.width(10.dp))
        CoverArt(
            coverUri = track.coverUri,
            size = 44.dp,
            cornerRadius = 11.dp,
            seed = track.title + track.artist,
        )
        Spacer(Modifier.width(12.dp))
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = track.title,
                style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.SemiBold),
                color = c.inkPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Spacer(Modifier.height(2.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                track.listBadge(LocalInstalledSources.current)?.let { badge ->
                    QualityBadge(label = badge)
                    Spacer(Modifier.width(6.dp))
                }
                Text(
                    text = track.artist,
                    style = MaterialTheme.typography.bodyMedium,
                    color = c.inkSecondary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun BatchActionItem(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    label: String,
    enabled: Boolean,
    isDanger: Boolean = false,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    val tint = when {
        !enabled -> c.inkMuted
        isDanger -> c.dangerInk
        else -> c.inkPrimary
    }
    Column(
        modifier = Modifier
            .heightIn(min = 48.dp)
            .clip(RoundedCornerShape(CloudyCorners.Small))
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .padding(horizontal = 8.dp, vertical = 6.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Icon(imageVector = icon, contentDescription = null, tint = tint, modifier = Modifier.size(20.dp))
        Spacer(Modifier.height(2.dp))
        Text(text = label, fontSize = 11.sp, fontWeight = FontWeight.Medium, color = tint)
    }
}
