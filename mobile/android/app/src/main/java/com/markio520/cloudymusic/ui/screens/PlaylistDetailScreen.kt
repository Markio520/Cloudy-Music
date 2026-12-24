package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.components.staggerIn
import com.markio520.cloudymusic.ui.components.rememberStaggerGate
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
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
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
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
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.outlined.CheckBox
import androidx.compose.material.icons.rounded.Download
import androidx.compose.material.icons.rounded.Shuffle
import com.markio520.cloudymusic.ui.components.BarIconButton
import com.markio520.cloudymusic.ui.components.BlurredCoverBackdrop
import com.markio520.cloudymusic.ui.components.CoverMosaic
import com.markio520.cloudymusic.ui.components.DetailHeader
import com.markio520.cloudymusic.ui.components.DetailTopBar
import com.markio520.cloudymusic.ui.components.DetailTopBarHeight
import com.markio520.cloudymusic.ui.components.PlayAllBar
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.components.TrackRowPadding
import com.markio520.cloudymusic.ui.components.formatTotalLength
import com.markio520.cloudymusic.ui.components.rememberCollapsedTitle
import com.markio520.cloudymusic.ui.theme.CloudyType

internal fun playlistTransferTargets(sourceId: String, playlists: List<PlaylistItem>): List<PlaylistItem> {
    if (sourceId.isBlank() || playlists.none { it.id == sourceId }) return emptyList()
    return playlists.filter { it.id.isNotBlank() && it.id != sourceId }.distinctBy { it.id }
}

/** Songs offered by 「添加歌曲」 for the typed text; one row per song. */
internal fun filterSongChoices(choices: List<TrackItem>, query: String): List<TrackItem> {
    val q = query.trim()
    return choices.asSequence()
        .filter { q.isEmpty() || it.title.contains(q, true) || it.artist.contains(q, true) || it.album.contains(q, true) }
        .distinctBy { it.identityKey }
        .toList()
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
    onBatchPlayNext: (List<TrackItem>) -> Unit,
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
    /** Second argument: call once the songs were added (leaves multi-select). */
    onBatchAddToPlaylist: ((List<TrackItem>, () -> Unit) -> Unit)? = null,
    onBatchDownload: ((List<TrackItem>) -> Unit)? = null,
    onBatchRemoveFromPlaylist: ((String, List<TrackItem>) -> Unit)? = null,
    onOpenTrackActions: ((TrackItem) -> Unit)? = null,
    playlists: List<PlaylistItem> = emptyList(),
    onMergePlaylist: ((String, String) -> Unit)? = null,
    onMoveToPlaylist: ((String, String, List<TrackItem>) -> Unit)? = null,
) {
    val staggerGate = rememberStaggerGate()
    val c = CloudyTheme.colors
    val clipboard = LocalClipboardManager.current
    val isEditable = playlist != null
    val title = playlist?.name ?: collection?.title ?: "歌单详情"
    val coverUri = playlistMeta?.customCoverUri?.takeIf { it.isNotBlank() }
        ?: playlist?.coverUri?.ifBlank { tracks.firstOrNull { it.coverUri.isNotBlank() }?.coverUri.orEmpty() }
        ?: collection?.coverUri.orEmpty()
    val subtitle = collection?.subtitle ?: "${tracks.size} 首"

    var showSearch by remember { mutableStateOf(false) }
    var filterQuery by remember { mutableStateOf("") }
    var reorderMode by remember { mutableStateOf(false) }
    var batchState by remember(playlist?.id, collection?.id) { mutableStateOf(com.markio520.cloudymusic.model.BatchSelectionState()) }
    var transfer by remember(playlist?.id, tracks, filterQuery) { mutableStateOf<PlaylistTransfer?>(null) }
    var showDescDialog by remember { mutableStateOf(false) }
    var descText by remember(playlistMeta?.description) { mutableStateOf(playlistMeta?.description.orEmpty()) }
    var adding by remember(playlist?.id) { mutableStateOf(false) }
    val copyable = remember(tracks) { tracks.filter { it.uri.isNotBlank() } }
    // Back closes the inline filter, then (first of all) reorder mode or multi-select, before leaving the page.
    androidx.activity.compose.BackHandler(enabled = showSearch) {
        showSearch = false
        filterQuery = ""
    }
    androidx.activity.compose.BackHandler(enabled = reorderMode) { reorderMode = false }
    androidx.activity.compose.BackHandler(enabled = batchState.active) { batchState = batchState.exit() }
    if (adding) {
        CloudyDialog(title = "添加到「$title」", onDismissRequest = { adding = false },
            confirmLabel = "完成", dismissLabel = null, onConfirm = { adding = false }) {
            var addQuery by remember { mutableStateOf("") }
            val present = remember(tracks) { tracks.mapTo(hashSetOf()) { it.identityKey } }
            val matches = remember(choices, addQuery) { filterSongChoices(choices, addQuery) }
            if (choices.isEmpty()) Text("曲库为空", color = c.inkSecondary)
            else CloudyTextField(value = addQuery, onValueChange = { addQuery = it }, placeholder = "搜索曲库", leadingIcon = CloudyIcons.Search)
            LazyColumn(Modifier.weight(1f, fill = false)) {
                itemsIndexed(matches, key = { _, song -> song.identityKey }) { _, song ->
                    val added = song.identityKey in present
                    Text("${song.title} · ${song.artist}" + if (added) " · 已添加" else "", color = if (added) c.inkMuted else c.inkPrimary,
                        modifier = Modifier.fillMaxWidth().clickable(enabled = !added) { onAddSong(song) }.padding(14.dp))
                }
            }
        }
    }
    var showMoreMenu by remember { mutableStateOf(false) }
    var showRenameDialog by remember { mutableStateOf(false) }
    var renameText by remember(title) { mutableStateOf(title) }
    var showDeleteConfirm by remember { mutableStateOf(false) }
    var dedupCount by remember(playlist?.id) { mutableStateOf(0) }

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

    // Keys follow the song, not its position, so reordering or removing does not rebuild every row below.
    val rowKeys = remember(visibleTracks) { com.markio520.cloudymusic.ui.player.queueRowKeys(visibleTracks) }

    androidx.compose.runtime.LaunchedEffect(visibleTracks, batchState.active) {
        if (batchState.active) {
            batchState = batchState.pruneToVisible(visibleTracks).state
        }
    }

    val listState = rememberLazyListState()
    val collapsed = rememberCollapsedTitle(listState, headerItems = if (showSearch) 2 else 1, thresholdPx = 120)
    val headerCovers = remember(tracks) { tracks.map { it.coverUri }.filter { it.isNotBlank() }.distinct().take(4) }
    val totalLength = remember(tracks) { tracks.sumOf { it.durationMs.coerceAtLeast(0L) } }
    val metaLine = if (playlist != null) {
        buildString {
            append("${tracks.size} 首")
            if (totalLength > 0L) append(" · ${formatTotalLength(totalLength)}")
            if (playlistMeta?.pinned == true) append(" · 已置顶")
        }
    } else subtitle
    val canReorder = tracks.size >= 2 && isEditable && onMoveTrack != null

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        BlurredCoverBackdrop(coverUri = coverUri.ifBlank { headerCovers.firstOrNull().orEmpty() }, height = 344.dp, alpha = 0.55f)

        LazyColumn(
            state = listState,
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding().sideInsets()
                .imePadding(),
            contentPadding = PaddingValues(
                top = DetailTopBarHeight,
                bottom = bottomContentPadding + if (batchState.active) com.markio520.cloudymusic.ui.components.BatchActionBarSpace else 0.dp,
            ),
        ) {
            // Inline Search Field (when active)
            if (showSearch) {
                item(key = "pd_search") {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 20.dp, vertical = 6.dp)
                            .height(40.dp)
                            .clip(CircleShape)
                            .background(c.segTrack)
                            .padding(start = 14.dp, end = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(CloudyIcons.Search, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(8.dp))
                        Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                            if (filterQuery.isEmpty()) {
                                Text("在当前列表内筛选…", fontSize = CloudyType.Body, color = c.inkMuted)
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
                            IconButton(onClick = { filterQuery = "" }, modifier = Modifier.size(32.dp)) {
                                Icon(CloudyIcons.Close, contentDescription = "清空", tint = c.inkMuted, modifier = Modifier.size(16.dp))
                            }
                        }
                    }
                }
            }

            // Header (design 15): cover mosaic 132 + title 20 + meta + folded description.
            item(key = "pd_header") {
                DetailHeader(
                    title = title,
                    cover = {
                        val custom = playlistMeta?.customCoverUri?.takeIf { it.isNotBlank() }
                        if (custom != null || headerCovers.size < 4) {
                            CoverArt(coverUri = custom ?: coverUri, size = 132.dp, cornerRadius = 0.dp, seed = title)
                        } else {
                            CoverMosaic(covers = headerCovers, size = 132.dp, cornerRadius = 0.dp, seed = title)
                        }
                    },
                    meta = metaLine,
                    description = playlistMeta?.description,
                )
            }

            if (removeUndo != null && removeUndo.playlistId == playlist?.id) {
                item(key = "pd_undo") {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(start = 20.dp, end = 20.dp, top = 12.dp)
                            .clip(CircleShape)
                            .background(c.accent.copy(alpha = 0.14f))
                            .padding(start = 14.dp, end = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = "已移除「${removeUndo.removedTrack.title}」",
                            fontSize = CloudyType.Secondary,
                            color = c.inkPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )
                        Text(
                            text = "撤销",
                            fontSize = CloudyType.Secondary,
                            fontWeight = FontWeight.Bold,
                            color = c.accent,
                            modifier = Modifier
                                .clip(CircleShape)
                                .clickable(role = androidx.compose.ui.semantics.Role.Button, onClick = onUndoRemove)
                                .padding(horizontal = 14.dp, vertical = 12.dp),
                        )
                        Spacer(Modifier.width(4.dp))
                        IconButton(onClick = onDismissUndoRemove, modifier = Modifier.size(40.dp)) {
                            Icon(CloudyIcons.Close, contentDescription = "关闭", tint = c.inkMuted, modifier = Modifier.size(16.dp))
                        }
                    }
                }
            }

            if (tracks.isEmpty() && isEditable) item(key = "pd_add") {
                Text("添加歌曲", color = c.accent, fontSize = CloudyType.Body, modifier = Modifier.fillMaxWidth()
                    .clickable { adding = true }.padding(horizontal = 20.dp, vertical = 18.dp))
            }
            // One action bar: ▶ 播放全部 left, small icons right; 调序 / 多选 live in ⋯ (design 15).
            if (visibleTracks.isNotEmpty()) item(key = "pd_play_all") {
                PlayAllBar(
                    count = if (filterQuery.isBlank()) null else visibleTracks.size,
                    label = if (filterQuery.isBlank()) "播放全部" else "播放结果",
                    onPlayAll = { onPlayTracks(visibleTracks, 0) },
                    modifier = Modifier.padding(top = 16.dp, bottom = 6.dp),
                ) {
                    if (reorderMode) {
                        Text(
                            text = "完成调序",
                            fontSize = CloudyType.Action,
                            fontWeight = FontWeight.SemiBold,
                            color = c.accent,
                            modifier = Modifier
                                .clip(CircleShape)
                                .clickable { reorderMode = false }
                                .padding(horizontal = 10.dp, vertical = 8.dp),
                        )
                    } else {
                        BarIconButton(
                            icon = CloudyIcons.Shuffle,
                            contentDescription = "随机播放",
                            tint = c.inkSecondary,
                            onClick = { onPlayTracks(visibleTracks.shuffled(), 0) },
                        )
                        if (onBatchDownload != null) {
                            BarIconButton(
                                icon = CloudyIcons.Download,
                                contentDescription = "下载全部",
                                tint = c.inkSecondary,
                                onClick = { onBatchDownload(visibleTracks) },
                            )
                        }
                    }
                }
            }
            if (visibleTracks.isEmpty()) {
                item(key = "pd_empty") {
                    EmptyStateView(
                        title = if (filterQuery.isNotBlank()) "未找到匹配曲目" else "列表暂无歌曲",
                    )
                }
            } else {
                itemsIndexed(visibleTracks, key = { idx, _ -> rowKeys[idx] }) { idx, track ->
                    val checked = track.identityKey in batchState.selectedKeys
                    Row(
                        modifier = Modifier.fillMaxWidth().staggerIn(staggerGate, idx),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        if (batchState.active) {
                            androidx.compose.material3.Checkbox(
                                checked = checked,
                                onCheckedChange = { batchState = batchState.toggle(track.identityKey) },
                                modifier = Modifier.padding(start = 8.dp),
                            )
                        }
                        Box(modifier = Modifier.weight(1f)) {
                            val rowPadding = if (batchState.active) PaddingValues(start = 4.dp, end = 6.dp) else TrackRowPadding
                            val onRowClick = {
                                if (batchState.active) batchState = batchState.toggle(track.identityKey)
                                else onPlayRow(visibleTracks, idx)
                            }
                            if (reorderMode && filterQuery.isBlank()) {
                                IndexedTrackRow(
                                    index = idx,
                                    track = track,
                                    isPlaying = track.identityKey == currentPlayingKey,
                                    isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                                    isFavorite = track.identityKey in favoriteKeys,
                                    reorderMode = true,
                                    canMoveUp = idx > 0,
                                    canMoveDown = idx < visibleTracks.lastIndex,
                                    onClick = onRowClick,
                                    onMoveUp = { onMoveTrack?.invoke(idx, idx - 1) },
                                    onMoveDown = { onMoveTrack?.invoke(idx, idx + 1) },
                                    showCover = true,
                                    showArtist = true,
                                    contentPadding = rowPadding,
                                )
                            } else {
                                TrackRow(
                                    track = track,
                                    isPlaying = track.identityKey == currentPlayingKey,
                                    isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                                    isFavorite = track.identityKey in favoriteKeys,
                                    onClick = onRowClick,
                                    onToggleFavorite = { onToggleFavorite(track) },
                                    onPlayNext = { onPlayNext(track) },
                                    onAddToPlaylist = { onRequestAddToPlaylist(track) },
                                    onRemove = if (playlist != null && onRemoveFromPlaylist != null) {
                                        { onRemoveFromPlaylist(playlist.id, track) }
                                    } else null,
                                    onMoreClick = onOpenTrackActions?.let { cb -> { cb(track) } },
                                    contentPadding = rowPadding,
                                )
                            }
                        }
                    }
                }
            }
        }

        if (batchState.active && visibleTracks.isNotEmpty()) {
            val selectedOrdered = batchState.orderedSelected(visibleTracks)
            com.markio520.cloudymusic.ui.components.BatchActionBar(
                selectedCount = selectedOrdered.size,
                totalVisibleCount = visibleTracks.size,
                onToggleSelectAll = { batchState = batchState.toggleSelectAll(visibleTracks) },
                onExit = { batchState = batchState.exit() },
                onPlayNext = {
                    onBatchPlayNext(selectedOrdered)
                    batchState = batchState.exit()
                },
                onAppendToQueue = {
                    onAppendAllToQueue?.invoke(selectedOrdered)
                    batchState = batchState.exit()
                },
                onAddToPlaylist = { onBatchAddToPlaylist?.invoke(selectedOrdered) { batchState = batchState.exit() } },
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
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .sideInsets()
                    .imePadding()
                    .padding(start = 12.dp, end = 12.dp, bottom = bottomContentPadding - 8.dp),
            )
        }

        DetailTopBar(
            title = title,
            collapsed = collapsed,
            onBack = { if (reorderMode) reorderMode = false else onBack() },
        ) {
            BarIconButton(
                icon = CloudyIcons.Search,
                contentDescription = "搜索歌单内歌曲",
                onClick = {
                    reorderMode = false
                    showSearch = !showSearch
                    if (!showSearch) filterQuery = ""
                },
            )
            Box {
                BarIconButton(
                    icon = CloudyIcons.More,
                    contentDescription = "更多",
                    onClick = { showMoreMenu = true },
                )
                CloudyMenuSheet(expanded = showMoreMenu, onDismissRequest = { showMoreMenu = false }) {
                    if (canReorder) {
                        CloudyMenuItem(
                            label = if (reorderMode) "完成调序" else "调整顺序",
                            icon = Icons.AutoMirrored.Rounded.Sort,
                            onClick = {
                                showMoreMenu = false
                                filterQuery = ""
                                showSearch = false
                                batchState = batchState.exit()
                                reorderMode = !reorderMode
                            },
                        )
                    }
                    if (visibleTracks.isNotEmpty() && !reorderMode) {
                        CloudyMenuItem(
                            label = if (batchState.active) "退出多选" else "多选",
                            icon = Icons.Outlined.CheckBox,
                            onClick = {
                                showMoreMenu = false
                                batchState = if (batchState.active) batchState.exit() else batchState.enter()
                            },
                        )
                    }
                    if (isEditable && onRenamePlaylist != null) {
                        CloudyMenuItem(
                            label = "重命名歌单",
                            icon = CloudyIcons.Edit,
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
                            icon = CloudyIcons.Edit,
                            onClick = {
                                showMoreMenu = false
                                onTogglePinPlaylist(playlist.id, playlistMeta?.pinned != true)
                            },
                        )
                    }
                    if (playlist != null && onEditDescription != null) {
                        CloudyMenuItem(
                            label = "编辑歌单简介",
                            icon = CloudyIcons.Edit,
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
                            icon = CloudyIcons.Edit,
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
                            icon = CloudyIcons.PlaylistAdd,
                            onClick = {
                                showMoreMenu = false
                                transfer = PlaylistTransfer(moving = false, songs = tracks)
                            },
                        )
                    }
                    if (playlist != null && onDeduplicatePlaylist != null && tracks.size >= 2) {
                        CloudyMenuItem(
                            label = "清理重复歌曲",
                            icon = CloudyIcons.Trash,
                            onClick = {
                                showMoreMenu = false
                                val repeats = com.markio520.cloudymusic.model.deduplicateTracks(tracks).removed.size
                                if (repeats > 0) dedupCount = repeats else onExportedNotice("歌单内没有重复歌曲")
                            },
                        )
                    }
                    if (isEditable && hasImportRecord && onOpenImportManage != null) {
                        CloudyMenuItem(
                            label = "管理导入记录",
                            icon = CloudyIcons.Edit,
                            onClick = {
                                showMoreMenu = false
                                onOpenImportManage()
                            },
                        )
                    }
                    if (onAppendAllToQueue != null && visibleTracks.isNotEmpty()) {
                        CloudyMenuItem(
                            label = "将歌单加入播放队尾",
                            icon = CloudyIcons.Play,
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
                            icon = CloudyIcons.Trash,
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
                    item { Text("没有其他歌单", color = c.inkSecondary) }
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
                                "移到「${target.name}」"
                            } else {
                                "加入「${target.name}」"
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

    if (dedupCount > 0 && playlist != null && onDeduplicatePlaylist != null) {
        CloudyDialog(
            title = "清理 $dedupCount 首重复歌曲？",
            subtitle = "每首只保留排在最前的一条。",
            onDismissRequest = { dedupCount = 0 },
            confirmLabel = "清理",
            isDanger = true,
            onConfirm = {
                dedupCount = 0
                onDeduplicatePlaylist(playlist.id)
            },
        ) {}
    }

    if (showDeleteConfirm && playlist != null && onDeletePlaylist != null) {
        CloudyDialog(
            title = "删除歌单「${playlist.name}」？",
            subtitle = "歌单里的 ${tracks.size} 首歌仍保留在曲库中。",
            onDismissRequest = { showDeleteConfirm = false },
            confirmLabel = "删除",
            isDanger = true,
            onConfirm = {
                showDeleteConfirm = false
                onDeletePlaylist(playlist.id)
            },
        ) {}
    }
}
