package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import androidx.compose.ui.text.AnnotatedString
import com.markio520.cloudymusic.ui.components.ArtistLine
import com.markio520.cloudymusic.ui.components.SongTitleLine
import com.markio520.cloudymusic.ui.components.BadgePlacement
import com.markio520.cloudymusic.ui.components.CloudyIcons
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.imePadding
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
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.model.RecentPlayGroup
import com.markio520.cloudymusic.model.BatchSelectionState
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.groupRecentPlaysByDate
import com.markio520.cloudymusic.ui.components.BatchSelectionButton
import com.markio520.cloudymusic.ui.components.BatchActionBar
import com.markio520.cloudymusic.ui.components.BarIconButton
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.PageTopBar
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.LocalInstalledSources
import com.markio520.cloudymusic.ui.components.listBadge
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlinx.coroutines.launch

internal class RecentRows(val groups: List<RecentPlayGroup>) {
    val tracks = groups.flatMap { group -> group.items.asSequence().map { it.first } }
    val keys = com.markio520.cloudymusic.ui.player.queueRowKeys(tracks)
    val offsets = IntArray(groups.size).also { starts ->
        for (i in 1 until groups.size) starts[i] = starts[i - 1] + groups[i - 1].items.size
    }

    /** Each date contributes a heading before its songs. Repeated rows target the most recent occurrence. */
    fun listIndexOf(key: String?): Int {
        if (key == null) return -1
        val index = tracks.indexOfFirst { it.identityKey == key }
        return if (index < 0) -1 else index + offsets.indexOfLast { it <= index } + 1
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
    onAppendToQueue: ((List<TrackItem>) -> Unit)? = null,
    onBatchFavorite: ((List<TrackItem>) -> Unit)? = null,
    onBatchDownload: ((List<TrackItem>) -> Unit)? = null,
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
    val playingRow = remember(rows, currentPlayingKey) { rows?.listIndexOf(currentPlayingKey) ?: -1 }
    val scope = rememberCoroutineScope()

    // 切换搜索筛选后自动剔除隐藏项的选中状态；计算中不清掉仍可能命中的选择。
    LaunchedEffect(rows, batchState.active) {
        if (!batchState.active) {
            pruneNotice = null
        } else if (rows != null) {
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
                .statusBarsPadding().sideInsets().imePadding(),
        ) {
            if (!batchState.active) PageTopBar(onBack) {
                if (playingRow >= 0) BarIconButton(
                    icon = CloudyIcons.Locate,
                    contentDescription = "定位正在播放",
                    onClick = { scope.launch { listState.scrollToItem(playingRow) } },
                )
                if (totalRecordCount > 0) {
                    if (recentItems.isNotEmpty()) BarIconButton(
                        icon = CloudyIcons.Checklist,
                        contentDescription = "批量管理",
                        onClick = { batchState = batchState.enter() },
                    )
                    // Clearing everything sits behind …, away from a stray tap; it still asks first.
                    var overflow by remember { mutableStateOf(false) }
                    BarIconButton(icon = CloudyIcons.MoreV, contentDescription = "更多", onClick = { overflow = true })
                    CloudyMenuSheet(expanded = overflow, onDismissRequest = { overflow = false }) {
                        CloudyMenuItem("清空全部…", CloudyIcons.Trash, isDanger = true, onClick = {
                            overflow = false
                            clearRequest = Any()
                        })
                    }
                }
            }

            val picked = if (rows == null) batchState.count else orderedSelected.size
            PageTitle(
                title = if (batchState.active) "已选 $picked 首" else "最近播放",
                subtitle = if (searchQuery.isNotBlank() || totalRecordCount != recentItems.size) {
                    "${visibleTracks.size} / $totalRecordCount"
                } else {
                    "${recentItems.size} 首"
                },
                modifier = Modifier.padding(bottom = 10.dp),
            )

            // 顶部搜索框
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 20.dp, vertical = 4.dp),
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
                    BarIconButton(
                        icon = CloudyIcons.Close,
                        contentDescription = "清除搜索",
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
                        imageVector = CloudyIcons.Restore,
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
                        icon = CloudyIcons.Clock,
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
                                    onLongClickLabel = "多选",
                                    onLongClick = { batchState = batchState.toggle(track.identityKey) },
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
                BatchActionBar(
                    selectedCount = orderedSelected.size,
                    totalVisibleCount = visibleTracks.size,
                    onToggleSelectAll = { batchState = batchState.toggleSelectAll(visibleTracks) },
                    onInvert = { batchState = batchState.invert(visibleTracks) },
                    onExit = { actions.exit(); pruneNotice = null },
                    onPlayNext = onBatchPlayNext?.let { next -> { actions.submit(next) } },
                    onAppendToQueue = onAppendToQueue?.let { append -> { actions.submit(append) } },
                    onAddToPlaylist = onBatchAddToPlaylist?.let { add -> { actions.choosePlaylist(add) } },
                    onFavorite = onBatchFavorite?.let { favorite -> { actions.submit(favorite) } },
                    allFavorited = rememberAllFavorited(orderedSelected, favoriteKeys),
                    onDownload = onBatchDownload?.let { download -> { actions.submit(download) } },
                    onRemove = onBatchRemove?.let { remove -> { actions.submit(remove) } },
                    removeLabel = "从最近播放移除",
                    modifier = Modifier.padding(start = 12.dp, end = 12.dp, bottom = (bottomContentPadding - 8.dp).coerceAtLeast(8.dp)),
                )
            }
        }
    }

    clearRequest?.let { request ->
        CloudyDialog(
            title = "清空最近播放",
            subtitle = "全部 $totalRecordCount 条，包含筛选外和暂未显示的记录。可以撤销。",
            onDismissRequest = { if (clearRequest === request) clearRequest = null },
            confirmLabel = "清空",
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
            imageVector = if (selected) CloudyIcons.Select else CloudyIcons.Square,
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
        Box(modifier = Modifier.weight(1f)) {
            val titleStyle = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
            BadgePlacement(track.title, titleStyle, track.listBadge(LocalInstalledSources.current)) { titleBadge, artistBadge ->
                SongTitleLine(AnnotatedString(track.title), titleStyle, titleBadge)
                Spacer(Modifier.height(2.dp))
                ArtistLine(artistBadge) { modifier ->
                    Text(
                        text = track.artist,
                        modifier = modifier,
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        }
    }
}
