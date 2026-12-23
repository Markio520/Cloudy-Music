package com.markio520.cloudymusic.ui.screens

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.automirrored.rounded.PlaylistAdd
import androidx.compose.material.icons.automirrored.rounded.QueueMusic
import androidx.compose.material.icons.rounded.CheckBox
import androidx.compose.material.icons.rounded.CheckBoxOutlineBlank
import androidx.compose.material.icons.rounded.Checklist
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.History
import androidx.compose.material.icons.rounded.Replay
import androidx.compose.material.icons.rounded.Search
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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.BatchSelectionState
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.groupRecentPlaysByDate
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.QualityBadge
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme

/**
 * B05 最近播放管理页：
 * - 顶部搜索过滤播放历史
 * - 按本地日期分组（「今天」「昨天」「yyyy年M月d日」），不伪造播放次数或听歌时长
 * - 支持单条删除、清空全部（二次确认，筛选状态下明确标注清空范围与总数）、清空后撤销横幅
 * - 支持点击重播、添加到歌单、以及遵循可见范围规则的批量操作
 */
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
    onBatchAddToPlaylist: ((List<TrackItem>) -> Unit)? = null,
    onBatchRemove: ((List<TrackItem>) -> Unit)? = null,
    onOpenTrackActions: ((TrackItem) -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    var searchQuery by remember { mutableStateOf("") }
    var showClearConfirm by remember { mutableStateOf(false) }
    var batchState by remember { mutableStateOf(BatchSelectionState()) }
    var pruneNotice by remember { mutableStateOf<String?>(null) }

    val filteredItems = remember(recentItems, searchQuery) {
        val q = searchQuery.trim()
        if (q.isBlank()) {
            recentItems
        } else {
            recentItems.filter { (track, _) ->
                track.title.contains(q, ignoreCase = true) ||
                    track.artist.contains(q, ignoreCase = true) ||
                    track.album.contains(q, ignoreCase = true)
            }
        }
    }

    val groups = remember(filteredItems) { groupRecentPlaysByDate(filteredItems) }
    val visibleTracks = remember(groups) { groups.flatMap { g -> g.items.map { it.first } } }

    // 切换搜索筛选后自动剔除隐藏项的选中状态
    LaunchedEffect(visibleTracks, batchState.active) {
        if (batchState.active) {
            val pruned = batchState.pruneToVisible(visibleTracks)
            if (pruned.prunedCount > 0) {
                batchState = pruned.state
                pruneNotice = pruned.notice
            }
        }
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
                .statusBarsPadding(),
        ) {
            // 顶部栏
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CircularIconButton(
                    icon = if (batchState.active) Icons.Rounded.Close else Icons.AutoMirrored.Rounded.ArrowBack,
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
                Spacer(Modifier.width(12.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = if (batchState.active) "已选 ${batchState.count} 首" else "最近播放",
                        style = MaterialTheme.typography.titleLarge,
                        color = c.inkPrimary,
                    )
                    Text(
                        text = if (searchQuery.isNotBlank()) {
                            "筛选结果 ${filteredItems.size} / 共 ${recentItems.size} 条"
                        } else {
                            "共 ${recentItems.size} 条播放记录"
                        },
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                    )
                }

                if (recentItems.isNotEmpty() && !batchState.active) {
                    CircularIconButton(
                        icon = Icons.Rounded.Checklist,
                        contentDescription = "批量管理",
                        onClick = { batchState = batchState.enter() },
                    )
                    Spacer(Modifier.width(8.dp))
                    CircularIconButton(
                        icon = Icons.Rounded.DeleteOutline,
                        contentDescription = "清空全部",
                        tint = c.danger,
                        onClick = { showClearConfirm = true },
                    )
                } else if (batchState.active) {
                    val allSelected = batchState.isAllVisibleSelected(visibleTracks)
                    Text(
                        text = if (allSelected) "取消全选" else "全选当前(${visibleTracks.size})",
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = c.accent,
                        modifier = Modifier
                            .clip(CircleShape)
                            .clickable { batchState = batchState.toggleSelectAll(visibleTracks) }
                            .padding(horizontal = 10.dp, vertical = 6.dp),
                    )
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
                    placeholder = "搜索最近播放的歌曲、歌手或专辑",
                    leadingIcon = Icons.Rounded.Search,
                    modifier = Modifier.weight(1f),
                )
                if (searchQuery.isNotBlank()) {
                    Spacer(Modifier.width(6.dp))
                    CircularIconButton(
                        icon = Icons.Rounded.Close,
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
                        color = c.accent,
                        modifier = Modifier.weight(1f),
                    )
                    Icon(
                        imageVector = Icons.Rounded.Close,
                        contentDescription = "关闭提示",
                        tint = c.accent,
                        modifier = Modifier
                            .size(16.dp)
                            .clickable { pruneNotice = null },
                    )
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
                        text = "已清空 $undoClearedCount 条记录（保留期间新播放）",
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkPrimary,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = "撤销",
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Bold,
                        color = c.accent,
                        modifier = Modifier
                            .clip(CircleShape)
                            .clickable { onUndoClear?.invoke() }
                            .padding(horizontal = 10.dp, vertical = 4.dp),
                    )
                    if (onDismissUndo != null) {
                        IconButton(onClick = onDismissUndo, modifier = Modifier.size(28.dp)) {
                            Icon(
                                imageVector = Icons.Rounded.Close,
                                contentDescription = "关闭",
                                tint = c.inkMuted,
                                modifier = Modifier.size(16.dp),
                            )
                        }
                    }
                }
            }

            // 列表主体
            if (groups.isEmpty()) {
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .padding(bottom = bottomContentPadding),
                    contentAlignment = Alignment.Center,
                ) {
                    EmptyStateView(
                        icon = Icons.Rounded.History,
                        title = if (searchQuery.isNotBlank()) "未找到匹配的播放记录" else "还没有最近播放记录",
                        subtitle = if (searchQuery.isNotBlank()) {
                            "尝试更换关键词或清除搜索条件。"
                        } else {
                            "播放任意歌曲后，将按本地日期自动记录在这里。"
                        },
                        actionLabel = if (searchQuery.isNotBlank()) "清除搜索" else null,
                        onAction = if (searchQuery.isNotBlank()) ({ searchQuery = "" }) else null,
                    )
                }
            } else {
                LazyColumn(
                    modifier = Modifier.weight(1f),
                    contentPadding = PaddingValues(
                        start = 12.dp,
                        end = 12.dp,
                        top = 6.dp,
                        bottom = if (batchState.active) 16.dp else bottomContentPadding + 24.dp,
                    ),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    groups.forEach { group ->
                        item(key = "header_${group.dateLabel}") {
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

                        items(
                            items = group.items,
                            key = { (track, playedAt) -> "${group.dateLabel}_${track.identityKey}_$playedAt" },
                        ) { (track, _) ->
                            if (batchState.active) {
                                SelectableRecentRow(
                                    track = track,
                                    selected = batchState.isSelected(track.identityKey),
                                    onToggle = { batchState = batchState.toggle(track.identityKey) },
                                )
                            } else {
                                val indexInVisible = visibleTracks.indexOfFirst { it.identityKey == track.identityKey }
                                TrackRow(
                                    track = track,
                                    isPlaying = currentPlayingKey == track.identityKey,
                                    isActuallyPlaying = currentPlayingKey == track.identityKey && isPlaying,
                                    isFavorite = track.identityKey in favoriteKeys,
                                    onClick = {
                                        if (indexInVisible >= 0) {
                                            onPlayTrack(visibleTracks, indexInVisible)
                                        } else {
                                            onPlayTrack(listOf(track), 0)
                                        }
                                    },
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
            if (batchState.active) {
                val orderedSelected = batchState.orderedSelected(visibleTracks)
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
                            onClick = {
                                onBatchPlayNext(orderedSelected)
                                batchState = batchState.exit()
                            },
                        )
                    }
                    if (onBatchAddToPlaylist != null) {
                        BatchActionItem(
                            icon = Icons.AutoMirrored.Rounded.PlaylistAdd,
                            label = "加入歌单",
                            enabled = hasSelected,
                            onClick = {
                                onBatchAddToPlaylist(orderedSelected)
                                batchState = batchState.exit()
                            },
                        )
                    }
                    if (onBatchRemove != null) {
                        BatchActionItem(
                            icon = Icons.Rounded.DeleteOutline,
                            label = "删除记录",
                            enabled = hasSelected,
                            isDanger = true,
                            onClick = {
                                onBatchRemove(orderedSelected)
                                batchState = batchState.exit()
                            },
                        )
                    }
                }
            }
        }
    }

    if (showClearConfirm) {
        val confirmMessage = if (searchQuery.isNotBlank()) {
            "当前处于搜索筛选状态（显示 ${filteredItems.size} 条），此操作将清空全部 ${recentItems.size} 条最近播放记录，而不仅限筛选结果。清空后可通过顶部横幅撤销。"
        } else {
            "确认清空全部 ${recentItems.size} 条最近播放记录？清空后可通过顶部横幅撤销。"
        }
        CloudyDialog(
            title = "清空最近播放",
            onDismissRequest = { showClearConfirm = false },
            confirmLabel = "确认清空全部",
            isDanger = true,
            onConfirm = {
                showClearConfirm = false
                batchState = batchState.exit()
                onClearAll()
            },
        ) {
            Text(
                text = confirmMessage,
                style = MaterialTheme.typography.bodyLarge,
                color = c.inkSecondary,
            )
        }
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
            .background(if (selected) c.accentSoft else c.surface.copy(alpha = 0.45f))
            .clickable(onClick = onToggle)
            .padding(horizontal = 10.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(
            imageVector = if (selected) Icons.Rounded.CheckBox else Icons.Rounded.CheckBoxOutlineBlank,
            contentDescription = if (selected) "已选中" else "未选中",
            tint = if (selected) c.accent else c.inkMuted,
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
                QualityBadge(label = track.qualityBadge)
                Spacer(Modifier.width(6.dp))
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
        isDanger -> c.danger
        else -> c.inkPrimary
    }
    Column(
        modifier = Modifier
            .clip(RoundedCornerShape(CloudyCorners.Small))
            .clickable(enabled = enabled, onClick = onClick)
            .padding(horizontal = 14.dp, vertical = 6.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Icon(imageVector = icon, contentDescription = label, tint = tint, modifier = Modifier.size(20.dp))
        Spacer(Modifier.height(2.dp))
        Text(text = label, fontSize = 11.sp, fontWeight = FontWeight.Medium, color = tint)
    }
}
