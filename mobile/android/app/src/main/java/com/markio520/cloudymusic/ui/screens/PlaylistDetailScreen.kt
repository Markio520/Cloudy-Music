package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.automirrored.rounded.PlaylistAdd
import androidx.compose.material.icons.automirrored.rounded.Sort
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Edit
import androidx.compose.material.icons.rounded.MoreHoriz
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyDropdownMenu
import com.markio520.cloudymusic.ui.components.CloudyMenuDivider
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.IndexedTrackRow
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.VirtualCollection

internal fun playlistTransferTargets(sourceId: String, playlists: List<PlaylistItem>): List<PlaylistItem> {
    if (sourceId.isBlank() || playlists.none { it.id == sourceId }) return emptyList()
    return playlists.filter { it.id.isNotBlank() && it.id != sourceId }.distinctBy { it.id }
}

private data class PlaylistTransfer(val moving: Boolean, val songs: List<TrackItem>)

@Composable
fun PlaylistDetailScreen(
    playlist: PlaylistItem?,
    collection: VirtualCollection?,
    tracks: List<TrackItem>,
    favoriteKeys: Set<String>,
    cloudConnected: Boolean,
    currentPlayingKey: String?,
    isPlaying: Boolean,
    bottomContentPadding: Dp,
    onBack: () -> Unit,
    choices: List<TrackItem>,
    onAddSong: (TrackItem) -> Unit,
    onPlayRow: (List<TrackItem>, Int) -> Unit,
    onPlayTracks: (List<TrackItem>, Int) -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onPlayNext: (TrackItem) -> Unit,
    onRequestAddToPlaylist: (TrackItem) -> Unit,
    onRemoveFromPlaylist: ((String, TrackItem) -> Unit)?,
    onMoveTrack: ((Int, Int) -> Unit)?,
    onRenamePlaylist: ((String, String) -> Unit)?,
    onDeletePlaylist: ((String) -> Unit)?,
    onExportedNotice: (String) -> Unit,
    playlistMeta: com.markio520.cloudymusic.model.PlaylistExtraMeta? = null,
    hasImportRecord: Boolean = false,
    removeUndo: com.markio520.cloudymusic.model.PlaylistRemoveUndo? = null,
    onUndoRemove: () -> Unit = {},
    onDismissUndoRemove: () -> Unit = {},
    onTogglePinPlaylist: ((String, Boolean) -> Unit)? = null,
    onEditDescription: ((String, String) -> Unit)? = null,
    onPickCustomCover: ((String) -> Unit)? = null,
    onDuplicatePlaylist: ((String, String) -> Unit)? = null,
    onDeduplicatePlaylist: ((String) -> Unit)? = null,
    onOpenImportManage: (() -> Unit)? = null,
    onAppendAllToQueue: ((List<TrackItem>) -> Unit)? = null,
    onRequestExportSheet: ((String, List<TrackItem>, List<TrackItem>, List<TrackItem>) -> Unit)? = null,
    onBatchFavorite: ((List<TrackItem>) -> Unit)? = null,
    onBatchAddToPlaylist: ((List<TrackItem>) -> Unit)? = null,
    onBatchDownload: ((List<TrackItem>) -> Unit)? = null,
    onBatchRemoveFromPlaylist: ((String, List<TrackItem>) -> Unit)? = null,
    onOpenTrackActions: ((TrackItem) -> Unit)? = null,
    playlists: List<PlaylistItem> = emptyList(),
    onMergePlaylist: ((String, String) -> Unit)? = null,
    onMoveToPlaylist: ((String, String, List<TrackItem>) -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    val clipboard = LocalClipboardManager.current
    val isEditable = playlist != null
    val title = playlist?.name ?: collection?.title ?: "歌单详情"
    val coverUri = playlistMeta?.customCoverUri?.takeIf { it.isNotBlank() }
        ?: playlist?.coverUri?.ifBlank { tracks.firstOrNull { it.coverUri.isNotBlank() }?.coverUri.orEmpty() }
        ?: collection?.coverUri.orEmpty()
    val subtitle = if (playlist != null) {
        buildString {
            append("${tracks.size} 首 · ${if (cloudConnected) "私人云双向同步" else "仅本机保存"}")
            if (playlistMeta?.pinned == true) append(" · 已置顶")
        }
    } else {
        collection?.subtitle ?: "${tracks.size} 首曲目"
    }

    var showSearch by remember { mutableStateOf(false) }
    var filterQuery by remember { mutableStateOf("") }
    var reorderMode by remember { mutableStateOf(false) }
    var batchState by remember(playlist?.id, collection?.id) { mutableStateOf(com.markio520.cloudymusic.model.BatchSelectionState()) }
    var transfer by remember(playlist?.id, tracks, filterQuery) { mutableStateOf<PlaylistTransfer?>(null) }
    var showDescDialog by remember { mutableStateOf(false) }
    var descText by remember(playlistMeta?.description) { mutableStateOf(playlistMeta?.description.orEmpty()) }
    var adding by remember(playlist?.id) { mutableStateOf(false) }
    val copyable = remember(tracks) { tracks.filter { it.uri.isNotBlank() } }
    androidx.activity.compose.BackHandler(enabled = reorderMode) { reorderMode = false }
    if (adding) {
        CloudyDialog(title = "添加到「$title」", onDismissRequest = { adding = false },
            confirmLabel = "关闭", onConfirm = { adding = false }) {
            if (choices.isEmpty()) Text("请先在音乐库添加歌曲", color = c.inkSecondary)
            LazyColumn(Modifier.weight(1f, fill = false)) {
                itemsIndexed(choices) { _, song ->
                    Text("${song.title} · ${song.artist}", color = c.inkPrimary,
                        modifier = Modifier.fillMaxWidth().clickable {
                            adding = false
                            onAddSong(song)
                        }.padding(14.dp))
                }
            }
        }
    }
    var showMoreMenu by remember { mutableStateOf(false) }
    var showRenameDialog by remember { mutableStateOf(false) }
    var renameText by remember(title) { mutableStateOf(title) }
    var showDeleteConfirm by remember { mutableStateOf(false) }

    val visibleTracks = remember(tracks, filterQuery) {
        val q = filterQuery.trim()
        if (q.isEmpty()) tracks else {
            tracks.filter {
                it.title.contains(q, ignoreCase = true) ||
                    it.artist.contains(q, ignoreCase = true) ||
                    it.album.contains(q, ignoreCase = true)
            }
        }
    }

    androidx.compose.runtime.LaunchedEffect(visibleTracks, batchState.active) {
        if (batchState.active) {
            batchState = batchState.pruneToVisible(visibleTracks).state
        }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding().imePadding(),
            contentPadding = PaddingValues(bottom = bottomContentPadding),
        ) {
            // Top Bar: Back + Search + More
            item {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 18.dp, vertical = 10.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    CircularIconButton(
                        icon = Icons.AutoMirrored.Rounded.ArrowBack,
                        contentDescription = "返回",
                        onClick = { if (reorderMode) reorderMode = false else onBack() },
                    )
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        CircularIconButton(
                            icon = Icons.Rounded.Search,
                            contentDescription = "搜索歌单内歌曲",
                            onClick = {
                                reorderMode = false
                                showSearch = !showSearch
                                if (!showSearch) filterQuery = ""
                            },
                        )
                        Box {
                            CircularIconButton(
                                icon = Icons.Rounded.MoreHoriz,
                                contentDescription = "更多",
                                onClick = { showMoreMenu = true },
                            )
                            CloudyDropdownMenu(expanded = showMoreMenu, onDismissRequest = { showMoreMenu = false }) {
                                if (isEditable && onRenamePlaylist != null) {
                                    CloudyMenuItem(
                                        label = "重命名歌单",
                                        icon = Icons.Rounded.Edit,
                                        onClick = {
                                            showMoreMenu = false
                                            renameText = title
                                            showRenameDialog = true
                                        },
                                    )
                                }
                                if (playlist != null && onTogglePinPlaylist != null) {
                                    CloudyMenuItem(
                                        label = if (playlistMeta?.pinned == true) "取消置顶" else "置顶歌单",
                                        icon = Icons.Rounded.Edit,
                                        onClick = {
                                            showMoreMenu = false
                                            onTogglePinPlaylist(playlist.id, playlistMeta?.pinned != true)
                                        },
                                    )
                                }
                                if (playlist != null && onEditDescription != null) {
                                    CloudyMenuItem(
                                        label = "编辑歌单简介",
                                        icon = Icons.Rounded.Edit,
                                        onClick = {
                                            showMoreMenu = false
                                            descText = playlistMeta?.description.orEmpty()
                                            showDescDialog = true
                                        },
                                    )
                                }
                                if (playlist != null && onPickCustomCover != null) {
                                    CloudyMenuItem(
                                        label = "自定义歌单封面",
                                        icon = Icons.Rounded.Edit,
                                        onClick = {
                                            showMoreMenu = false
                                            onPickCustomCover(playlist.id)
                                        },
                                    )
                                }
                                if (playlist != null && onDuplicatePlaylist != null) {
                                    CloudyMenuItem(
                                        label = "复制歌单",
                                        icon = Icons.Rounded.ContentCopy,
                                        onClick = {
                                            showMoreMenu = false
                                            onDuplicatePlaylist(playlist.id, "${playlist.name} 副本")
                                        },
                                    )
                                }
                                if (playlist != null && onMergePlaylist != null && tracks.isNotEmpty()) {
                                    CloudyMenuItem(
                                        label = "合并到其他歌单",
                                        icon = Icons.AutoMirrored.Rounded.PlaylistAdd,
                                        onClick = {
                                            showMoreMenu = false
                                            transfer = PlaylistTransfer(moving = false, songs = tracks)
                                        },
                                    )
                                }
                                if (playlist != null && onDeduplicatePlaylist != null && tracks.size >= 2) {
                                    CloudyMenuItem(
                                        label = "清理重复歌曲",
                                        icon = Icons.Rounded.DeleteOutline,
                                        onClick = {
                                            showMoreMenu = false
                                            onDeduplicatePlaylist(playlist.id)
                                        },
                                    )
                                }
                                if (isEditable && hasImportRecord && onOpenImportManage != null) {
                                    CloudyMenuItem(
                                        label = "管理导入记录",
                                        icon = Icons.Rounded.Edit,
                                        onClick = {
                                            showMoreMenu = false
                                            onOpenImportManage()
                                        },
                                    )
                                }
                                if (onAppendAllToQueue != null && visibleTracks.isNotEmpty()) {
                                    CloudyMenuItem(
                                        label = "将歌单加入播放队尾",
                                        icon = Icons.Rounded.PlayArrow,
                                        onClick = {
                                            showMoreMenu = false
                                            onAppendAllToQueue(visibleTracks)
                                        },
                                    )
                                }
                                if (onRequestExportSheet != null && tracks.isNotEmpty()) {
                                    CloudyMenuItem(
                                        label = "导出歌单 (M3U8/CSV/JSON)",
                                        icon = Icons.Rounded.ContentCopy,
                                        onClick = {
                                            showMoreMenu = false
                                            onRequestExportSheet(
                                                title,
                                                tracks,
                                                visibleTracks,
                                                batchState.orderedSelected(visibleTracks),
                                            )
                                        },
                                    )
                                }
                                CloudyMenuItem(
                                    label = "复制完整歌单为 M3U8 文本",
                                    enabled = copyable.isNotEmpty(),
                                    icon = Icons.Rounded.ContentCopy,
                                    onClick = {
                                        showMoreMenu = false
                                        val m3u = buildString {
                                            appendLine("#EXTM3U")
                                            appendLine("#PLAYLIST:$title")
                                            copyable.forEach { t ->
                                                appendLine("#EXTINF:${t.durationMs / 1000L},${t.artist} - ${t.title}")
                                                appendLine(t.uri)
                                            }
                                        }
                                        clipboard.setText(AnnotatedString(m3u))
                                        onExportedNotice("已复制完整歌单中的 ${copyable.size} 首，跳过 ${tracks.size - copyable.size} 首无可用地址的歌曲")
                                    },
                                )
                                if (isEditable && onDeletePlaylist != null) {
                                    CloudyMenuDivider()
                                    CloudyMenuItem(
                                        label = "删除歌单",
                                        icon = Icons.Rounded.DeleteOutline,
                                        isDanger = true,
                                        onClick = {
                                            showMoreMenu = false
                                            showDeleteConfirm = true
                                        },
                                    )
                                }
                            }
                        }
                    }
                }
            }

            // Inline Search Field (when active)
            if (showSearch) {
                item {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 18.dp, vertical = 6.dp)
                            .height(40.dp)
                            .clip(CircleShape)
                            .background(c.surface)
                            .border(1.dp, c.hairline, CircleShape)
                            .padding(horizontal = 14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(Icons.Rounded.Search, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(8.dp))
                        Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                            if (filterQuery.isEmpty()) {
                                Text("在当前列表内筛选...", fontSize = 13.sp, color = c.inkMuted)
                            }
                            BasicTextField(
                                value = filterQuery,
                                onValueChange = { filterQuery = it },
                                singleLine = true,
                                textStyle = MaterialTheme.typography.bodyLarge.copy(color = c.inkPrimary),
                                cursorBrush = SolidColor(c.accent),
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                        if (filterQuery.isNotEmpty()) {
                            IconButton(onClick = { filterQuery = "" }, modifier = Modifier.size(26.dp)) {
                                Icon(Icons.Rounded.Close, contentDescription = "清空", tint = c.inkMuted, modifier = Modifier.size(15.dp))
                            }
                        }
                    }
                }
            }

            // Hero Header: Cover Art + Title + Sync/Count Meta
            item {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 18.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    CoverArt(coverUri = coverUri, size = 102.dp, cornerRadius = CloudyCorners.Pane)
                    Spacer(Modifier.width(16.dp))
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = title,
                            fontSize = 20.sp,
                            fontWeight = FontWeight.ExtraBold,
                            lineHeight = 26.sp,
                            letterSpacing = (-0.3).sp,
                            color = c.inkPrimary,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Spacer(Modifier.height(6.dp))
                        Text(
                            text = subtitle,
                            style = MaterialTheme.typography.labelMedium,
                            color = c.inkSecondary,
                        )
                        if (!playlistMeta?.description.isNullOrBlank()) {
                            Spacer(Modifier.height(4.dp))
                            Text(
                                text = playlistMeta?.description.orEmpty(),
                                fontSize = 12.sp,
                                color = c.inkMuted,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }
            }

            if (removeUndo != null && removeUndo.playlistId == playlist?.id) {
                item {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 18.dp, vertical = 4.dp)
                            .clip(CircleShape)
                            .background(c.accent.copy(alpha = 0.14f))
                            .padding(horizontal = 14.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text(
                            text = "已移除「${removeUndo.removedTrack.title}」",
                            fontSize = 12.5.sp,
                            color = c.inkPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text(
                                text = "撤销",
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.Bold,
                                color = c.accent,
                                modifier = Modifier.clickable(onClick = onUndoRemove).padding(horizontal = 6.dp),
                            )
                            Text(
                                text = "关闭",
                                fontSize = 12.sp,
                                color = c.inkMuted,
                                modifier = Modifier.clickable(onClick = onDismissUndoRemove).padding(horizontal = 4.dp),
                            )
                        }
                    }
                }
            }

            // Action Capsules: Solid Accent 「播放全部」 + 「调序」
            if (tracks.isEmpty() && isEditable) item {
                Text("添加歌曲", color = c.accent, modifier = Modifier.fillMaxWidth()
                    .clickable { adding = true }.padding(18.dp))
            }
            if (visibleTracks.isNotEmpty()) item {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .horizontalScroll(rememberScrollState())
                        .padding(horizontal = 18.dp, vertical = 10.dp),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Row(
                        modifier = Modifier
                            .height(38.dp)
                            .clip(CircleShape)
                            .background(c.accent)
                            .clickable(enabled = visibleTracks.isNotEmpty()) { onPlayTracks(visibleTracks, 0) }
                            .padding(horizontal = 20.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(Icons.Rounded.PlayArrow, contentDescription = null, tint = c.accentOnSolid, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(5.dp))
                        Text(
                            text = if (filterQuery.isBlank()) "播放全部" else "播放结果（${visibleTracks.size}）",
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.Bold,
                            color = c.accentOnSolid,
                        )
                    }

                    if (tracks.size >= 2 && isEditable && onMoveTrack != null) {
                        Row(
                            modifier = Modifier
                                .height(38.dp)
                                .clip(CircleShape)
                                .background(if (reorderMode) c.accentSoft else c.surface)
                                .border(1.dp, if (reorderMode) c.accent else c.hairline, CircleShape)
                                .clickable {
                                    filterQuery = ""
                                    showSearch = false
                                    batchState = batchState.exit()
                                    reorderMode = !reorderMode
                                }
                                .padding(horizontal = 15.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(
                                Icons.AutoMirrored.Rounded.Sort,
                                contentDescription = null,
                                tint = if (reorderMode) c.accent else c.inkPrimary,
                                modifier = Modifier.size(16.dp),
                            )
                            Spacer(Modifier.width(5.dp))
                            Text(
                                text = if (reorderMode) "完成调序" else "调序",
                                fontSize = 13.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = if (reorderMode) c.accent else c.inkPrimary,
                            )
                        }
                    }
                    if (!reorderMode) {
                        Row(
                            modifier = Modifier
                                .height(38.dp)
                                .clip(CircleShape)
                                .background(if (batchState.active) c.accentSoft else c.surface)
                                .border(1.dp, if (batchState.active) c.accent else c.hairline, CircleShape)
                                .clickable {
                                    batchState = if (batchState.active) batchState.exit() else batchState.enter()
                                }
                                .padding(horizontal = 14.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = if (batchState.active) "退出批量" else "批量",
                                fontSize = 13.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = if (batchState.active) c.accent else c.inkPrimary,
                            )
                        }
                    }
                }
            }
            if (batchState.active && visibleTracks.isNotEmpty()) {
                item {
                    val selectedOrdered = batchState.orderedSelected(visibleTracks)
                    Box(Modifier.padding(horizontal = 18.dp, vertical = 4.dp)) {
                        com.markio520.cloudymusic.ui.components.BatchActionBar(
                            selectedCount = selectedOrdered.size,
                            totalVisibleCount = visibleTracks.size,
                            onToggleSelectAll = { batchState = batchState.toggleSelectAll(visibleTracks) },
                            onExit = { batchState = batchState.exit() },
                            onPlayNext = {
                                selectedOrdered.asReversed().forEach(onPlayNext)
                                batchState = batchState.exit()
                            },
                            onAppendToQueue = {
                                onAppendAllToQueue?.invoke(selectedOrdered)
                                batchState = batchState.exit()
                            },
                            onAddToPlaylist = {
                                onBatchAddToPlaylist?.invoke(selectedOrdered)
                                batchState = batchState.exit()
                            },
                            onMoveToPlaylist = if (playlist != null && onMoveToPlaylist != null) {
                                { transfer = PlaylistTransfer(moving = true, songs = selectedOrdered) }
                            } else null,
                            allFavorited = selectedOrdered.isNotEmpty() && selectedOrdered.all { it.identityKey in favoriteKeys },
                            onFavorite = {
                                onBatchFavorite?.invoke(selectedOrdered)
                                batchState = batchState.exit()
                            },
                            onDownload = onBatchDownload?.let { cb ->
                                { cb(selectedOrdered); batchState = batchState.exit() }
                            },
                            onRemove = if (playlist != null && onBatchRemoveFromPlaylist != null) {
                                { onBatchRemoveFromPlaylist(playlist.id, selectedOrdered); batchState = batchState.exit() }
                            } else null,
                            removeLabel = "移出歌单",
                        )
                    }
                }
            }

            if (visibleTracks.isEmpty()) {
                item {
                    EmptyStateView(
                        title = if (filterQuery.isNotBlank()) "未找到匹配曲目" else "列表暂无歌曲",
                        subtitle = when {
                            filterQuery.isNotBlank() -> "换个关键词试试吧。"
                            isEditable -> "点添加歌曲，从本机曲库选择。"
                            collection?.id == "virtual_likes" -> "点歌曲旁的爱心即可收藏。"
                            collection?.id == "virtual_recent" -> "播放过的歌曲会出现在这里。"
                            else -> "去发现页或音乐库听听喜欢的歌。"
                        },
                    )
                }
            } else {
                itemsIndexed(visibleTracks, key = { idx, t -> "pl_${idx}_${t.identityKey}" }) { idx, track ->
                    val checked = track.identityKey in batchState.selectedKeys
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        if (batchState.active) {
                            androidx.compose.material3.Checkbox(
                                checked = checked,
                                onCheckedChange = { batchState = batchState.toggle(track.identityKey) },
                            )
                        }
                        Box(modifier = Modifier.weight(1f)) {
                            IndexedTrackRow(
                                index = idx,
                                track = track,
                                isPlaying = track.identityKey == currentPlayingKey,
                                isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                                isFavorite = track.identityKey in favoriteKeys,
                                reorderMode = reorderMode && filterQuery.isBlank(),
                                canMoveUp = idx > 0,
                                canMoveDown = idx < visibleTracks.lastIndex,
                                onClick = {
                                    if (batchState.active) batchState = batchState.toggle(track.identityKey)
                                    else onPlayRow(visibleTracks, idx)
                                },
                                onMoveUp = { onMoveTrack?.invoke(idx, idx - 1) },
                                onMoveDown = { onMoveTrack?.invoke(idx, idx + 1) },
                                onPlayNext = { onPlayNext(track) },
                                onToggleFavorite = { onToggleFavorite(track) },
                                onAddToPlaylist = { onRequestAddToPlaylist(track) },
                                onRemove = if (playlist != null && onRemoveFromPlaylist != null) {
                                    { onRemoveFromPlaylist(playlist.id, track) }
                                } else null,
                                onMoreClick = onOpenTrackActions?.let { cb -> { cb(track) } },
                            )
                        }
                    }
                }
            }
        }
    }

    val pending = transfer
    if (pending != null && playlist != null) {
        val targets = remember(playlist.id, playlists) { playlistTransferTargets(playlist.id, playlists) }
        var targetId by remember(targets) { mutableStateOf<String?>(null) }
        val target = targets.firstOrNull { it.id == targetId }
        val count = pending.songs.size
        CloudyDialog(
            title = if (pending.moving) "移动选中的 $count 首歌曲" else "合并整张歌单 · $count 首",
            onDismissRequest = { transfer = null },
            confirmLabel = if (pending.moving) "确认移动" else "确认合并",
            confirmEnabled = target != null && count > 0,
            onConfirm = {
                if (transfer === pending && target != null && count > 0) {
                    transfer = null
                    if (pending.moving) {
                        onMoveToPlaylist?.invoke(playlist.id, target.id, pending.songs)
                        batchState = batchState.exit()
                    } else {
                        onMergePlaylist?.invoke(playlist.id, target.id)
                    }
                }
            },
        ) {
            LazyColumn(Modifier.weight(1f, fill = false)) {
                if (targets.isEmpty()) {
                    item { Text("没有可选的目标歌单，请先在「我的」创建另一张歌单。", color = c.inkSecondary) }
                } else if (target == null) {
                    item { Text("选择目标歌单", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary) }
                    itemsIndexed(targets, key = { _, item -> item.id }) { _, item ->
                        Row(
                            Modifier.fillMaxWidth().clickable { targetId = item.id }.padding(vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            CoverArt(coverUri = item.coverUri, size = 40.dp, cornerRadius = 10.dp, seed = item.name)
                            Text(item.name, modifier = Modifier.weight(1f), maxLines = 2, overflow = TextOverflow.Ellipsis, color = c.inkPrimary)
                            Text("${item.trackCount} 首", color = c.inkMuted, style = MaterialTheme.typography.bodySmall)
                        }
                    }
                } else {
                    item {
                        Text(
                            text = if (pending.moving) {
                                "将选中的 $count 首歌曲移到「${target.name}」，并从「$title」移出。目标歌单已有的歌曲只保留一份，原音频文件不受影响。"
                            } else {
                                "将「$title」全部 $count 首歌曲加入「${target.name}」。跳过已有歌曲，保留原歌单及其中的歌曲。"
                            },
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkPrimary,
                        )
                        Text("重新选择目标", color = c.accent, modifier = Modifier.clickable { targetId = null }.padding(vertical = 12.dp))
                    }
                }
            }
        }
    }

    if (showRenameDialog && playlist != null && onRenamePlaylist != null) {
        CloudyDialog(
            title = "重命名歌单",
            onDismissRequest = { showRenameDialog = false },
            confirmLabel = "保存",
            confirmEnabled = renameText.isNotBlank(),
            onConfirm = {
                if (renameText.isNotBlank()) {
                    onRenamePlaylist(playlist.id, renameText)
                    showRenameDialog = false
                }
            },
        ) {
            CloudyTextField(
                value = renameText,
                onValueChange = { renameText = it },
                placeholder = "输入新名称",
            )
        }
    }

    if (showDescDialog && playlist != null && onEditDescription != null) {
        CloudyDialog(
            title = "编辑歌单简介",
            onDismissRequest = { showDescDialog = false },
            confirmLabel = "保存",
            onConfirm = {
                onEditDescription(playlist.id, descText.trim())
                showDescDialog = false
            },
        ) {
            CloudyTextField(
                value = descText,
                onValueChange = { descText = it },
                placeholder = "输入歌单简介（可选）",
            )
        }
    }

    if (showDeleteConfirm && playlist != null && onDeletePlaylist != null) {
        CloudyDialog(
            title = "确认删除歌单",
            onDismissRequest = { showDeleteConfirm = false },
            confirmLabel = "删除",
            isDanger = true,
            onConfirm = {
                showDeleteConfirm = false
                onDeletePlaylist(playlist.id)
            },
        ) {
            Text(
                text = "确定删除歌单「${playlist.name}」吗？手机上的本地音频文件不会被删除。",
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
            )
        }
    }
}
