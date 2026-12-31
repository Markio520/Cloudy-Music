package com.markio520.cloudymusic.ui.screens

import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.components.staggerIn
import com.markio520.cloudymusic.ui.components.rememberStaggerGate
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.selection.toggleable
import com.markio520.cloudymusic.model.ListSort
import com.markio520.cloudymusic.model.sortedForView
import com.markio520.cloudymusic.ui.components.SwipeSongRow
import com.markio520.cloudymusic.data.stats.TrackPlayStats
import kotlinx.coroutines.flow.StateFlow
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.wrapContentHeight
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
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import kotlinx.coroutines.launch
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.Dp
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.PlaylistRemoveUndo
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.SheetCard
import com.markio520.cloudymusic.ui.components.CloudySheet
import com.markio520.cloudymusic.ui.components.SortActionRow
import com.markio520.cloudymusic.ui.components.SortDivider
import com.markio520.cloudymusic.ui.components.SortRow
import com.markio520.cloudymusic.ui.components.SortSheetHeader
import com.markio520.cloudymusic.ui.components.playingTint
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.graphics.graphicsLayer
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import com.markio520.cloudymusic.ui.components.CloudyMenuDivider
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.IndexedTrackRow
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.components.cssShadow
import com.markio520.cloudymusic.ui.components.CloudyShadows
import com.markio520.cloudymusic.ui.VirtualCollection
import androidx.compose.foundation.lazy.LazyListState
import com.markio520.cloudymusic.ui.components.BarIconButton
import com.markio520.cloudymusic.ui.components.BlurredCoverBackdrop
import com.markio520.cloudymusic.ui.components.ReorderHandle
import com.markio520.cloudymusic.ui.components.rememberReorderState
import com.markio520.cloudymusic.ui.components.reorderRow
import com.markio520.cloudymusic.ui.components.CoverMosaic
import com.markio520.cloudymusic.ui.components.DetailHeader
import com.markio520.cloudymusic.ui.components.DetailTopBar
import com.markio520.cloudymusic.ui.components.DetailTopBarHeight
import com.markio520.cloudymusic.ui.components.PlayAllBar
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.components.formatTotalLength
import com.markio520.cloudymusic.ui.components.rememberCollapsedTitle
import com.markio520.cloudymusic.ui.theme.CloudyType

internal fun playlistTransferTargets(sourceId: String, playlists: List<PlaylistItem>): List<PlaylistItem> {
    if (sourceId.isBlank() || playlists.none { it.id == sourceId }) return emptyList()
    return playlists.filter { it.id.isNotBlank() && it.id != sourceId }.distinctBy { it.id }
}

/** 「添加歌曲」 belongs to every playlist of the user: in the empty state while it is empty, else in the action bar. */
internal enum class AddEntry { NONE, EMPTY, BAR }

internal fun addEntry(isEditable: Boolean, songs: Int, reordering: Boolean): AddEntry = when {
    !isEditable || reordering -> AddEntry.NONE
    songs == 0 -> AddEntry.EMPTY
    else -> AddEntry.BAR
}

/** The picked songs in the order they were picked, without those the playlist already has. */
internal fun songsToAdd(choices: List<TrackItem>, picked: Collection<String>, present: Set<String>): List<TrackItem> {
    return songsToAdd(choices.associateBy { it.identityKey }, picked, present)
}

internal fun songsToAdd(byKey: Map<String, TrackItem>, picked: Collection<String>, present: Set<String>): List<TrackItem> {
    return picked.asSequence().distinct().filter { it !in present }.mapNotNull(byKey::get).toList()
}

/** Songs offered by 「添加歌曲」 for the typed text; one row per song. */
internal fun filterSongChoices(choices: List<TrackItem>, query: String): List<TrackItem> {
    val q = query.trim()
    return choices.asSequence()
        .filter { q.isEmpty() || it.title.contains(q, true) || it.artist.contains(q, true) || it.album.contains(q, true) }
        .distinctBy { it.identityKey }
        .toList()
}

internal class PlaylistRows(val tracks: List<TrackItem>) {
    val keys = com.markio520.cloudymusic.ui.player.queueRowKeys(tracks)
}

internal fun playlistRows(sorted: List<TrackItem>, query: String): PlaylistRows {
    val q = query.trim()
    return PlaylistRows(if (q.isEmpty()) sorted else sorted.filter {
        it.title.contains(q, true) || it.artist.contains(q, true) || it.album.contains(q, true)
    })
}

private data class PlaylistTransfer(val moving: Boolean, val songs: List<TrackItem>)

/** One cell of the four-across grid at the top of the ⋯ menu. */
@Composable
private fun MenuTile(label: String, icon: androidx.compose.ui.graphics.vector.ImageVector, modifier: Modifier, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Column(
        modifier
            .heightIn(min = 72.dp)
            .clickable(role = androidx.compose.ui.semantics.Role.Button, onClick = onClick)
            .padding(horizontal = 2.dp, vertical = 8.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(7.dp, Alignment.CenterVertically),
    ) {
        Icon(icon, contentDescription = null, tint = c.inkSecondary, modifier = Modifier.size(22.dp))
        Text(label, fontSize = CloudyType.Secondary, color = c.inkPrimary, textAlign = androidx.compose.ui.text.style.TextAlign.Center, maxLines = 2)
    }
}

@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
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
    /** Adds songs in the given order; runs the second argument once they are in. */
    onAddSongs: (List<TrackItem>, () -> Unit) -> Unit,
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
    onCopyM3u8: (String, List<TrackItem>) -> Unit,
    playlistMeta: com.markio520.cloudymusic.model.PlaylistExtraMeta? = null,
    hasImportRecord: Boolean = false,
    removeUndo: PlaylistRemoveUndo? = null,
    onUndoRemove: (PlaylistRemoveUndo) -> Unit = {},
    onDismissUndoRemove: (PlaylistRemoveUndo) -> Unit = {},
    onTogglePinPlaylist: ((String, Boolean) -> Unit)? = null,
    onEditDescription: ((String, String) -> Unit)? = null,
    onPickCustomCover: ((String) -> Unit)? = null,
    onResetCover: ((String) -> Unit)? = null,
    /** Makes the given order the saved one; null when the order of the list is not the user's. */
    onSaveOrder: ((List<TrackItem>) -> Unit)? = null,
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
    /** Counted plays by song, read only while the list is sorted by them. */
    playStats: StateFlow<Map<String, TrackPlayStats>>? = null,
) {
    val staggerGate = rememberStaggerGate()
    val density = androidx.compose.ui.platform.LocalDensity.current
    val c = CloudyTheme.colors
    val isEditable = playlist != null
    val title = playlist?.name ?: collection?.title ?: "歌单详情"
    val header = rememberRows(tracks.size, SnapshotRef(tracks)) {
        tracks.previewCovers() to tracks.sumOf { it.durationMs.coerceAtLeast(0L) }
    }
    val headerCovers = header?.first.orEmpty()
    val totalLength = header?.second ?: 0L
    val coverUri = playlistMeta?.customCoverUri?.takeIf { it.isNotBlank() }
        ?: playlist?.coverUri?.ifBlank { headerCovers.firstOrNull().orEmpty() }
        ?: collection?.coverUri.orEmpty()
    val subtitle = collection?.subtitle ?: "${tracks.size} 首"

    var showSearch by rememberSaveable { mutableStateOf(false) }
    var filterQuery by rememberSaveable { mutableStateOf("") }
    var reorderMode by rememberSaveable { mutableStateOf(false) }
    val selectionState = remember(playlist?.id, collection?.id) { mutableStateOf(com.markio520.cloudymusic.model.BatchSelectionState()) }
    var batchState by selectionState
    var transfer by remember(playlist?.id, SnapshotRef(tracks), filterQuery) { mutableStateOf<PlaylistTransfer?>(null) }
    var showDescDialog by rememberSaveable { mutableStateOf(false) }
    var descText by rememberSaveable(playlistMeta?.description) { mutableStateOf(playlistMeta?.description.orEmpty()) }
    var adding by rememberSaveable(playlist?.id) { mutableStateOf(false) }
    // Set below, once the list state exists.
    var leaveReorder: () -> Unit = { reorderMode = false }
    // The top arrow and system Back both leave selection/reordering before closing the filter.
    val leaveModeOrPage = {
        when {
            batchState.active -> batchState = batchState.exit()
            reorderMode -> leaveReorder()
            showSearch -> {
                showSearch = false
                filterQuery = ""
            }
            else -> onBack()
        }
    }
    androidx.activity.compose.BackHandler(enabled = showSearch || reorderMode || batchState.active, onBack = leaveModeOrPage)
    var showMoreMenu by rememberSaveable { mutableStateOf(false) }
    var showRenameDialog by rememberSaveable { mutableStateOf(false) }
    var renameText by rememberSaveable(title) { mutableStateOf(title) }
    var showDeleteConfirm by rememberSaveable { mutableStateOf(false) }
    var dedupCount by remember(playlist?.id) { androidx.compose.runtime.mutableIntStateOf(0) }

    var sort by rememberSaveable(playlist?.id, collection?.id) { mutableStateOf(ListSort.SAVED) }
    var descending by rememberSaveable(playlist?.id, collection?.id) { mutableStateOf(false) }
    var choosingSort by rememberSaveable { mutableStateOf(false) }
    val stats = if (sort == ListSort.PLAY_COUNT && playStats != null) playStats.collectAsStateWithLifecycle().value else emptyMap()
    // Changing the query must not restart sorting, and a pending sort must not expose the old order to Save.
    val sorted = if (sort == ListSort.SAVED && !descending) tracks else {
        rememberRows(maxOf(tracks.size, stats.size), SnapshotRef(tracks), sort, descending, SnapshotRef(stats)) {
            tracks.sortedForView(sort, descending, stats.mapValues { it.value.effectivePlayCount })
        }
    }
    val rows = sorted?.let {
        rememberRows(it.size, SnapshotRef(it), filterQuery.trim()) { playlistRows(it, filterQuery) }
    }
    val visibleTracks = rows?.tracks.orEmpty()
    val rowKeys = rows?.keys.orEmpty()
    val selectedOrdered = remember(batchState, rows) { batchState.orderedSelected(visibleTracks) }
    androidx.compose.runtime.LaunchedEffect(rows, batchState.active) {
        if (batchState.active && rows != null) batchState = batchState.pruneToVisible(visibleTracks).state
    }

    val normalState = rememberSaveable(playlist?.id, collection?.id, saver = LazyListState.Saver) { LazyListState() }
    val filteredState = if (showSearch) {
        rememberSaveable(playlist?.id, collection?.id, filterQuery.trim(), saver = LazyListState.Saver) { LazyListState() }
    } else null
    // A pending projection has only a header. Never let it clamp a restored filtered position.
    val listState = if (rows == null) remember { LazyListState() } else filteredState ?: normalState
    val scope = rememberCoroutineScope()
    leaveReorder = {
        // The header returns above the first song; keep it in view if the list was at its top.
        if (listState.firstVisibleItemIndex == 0 && listState.firstVisibleItemScrollOffset == 0) listState.requestScrollToItem(0)
        reorderMode = false
    }
    val playingIndex = remember(rows, currentPlayingKey) {
        if (currentPlayingKey == null) -1 else visibleTracks.indexOfFirst { it.identityKey == currentPlayingKey }
    }
    val hasUndo = removeUndo != null && removeUndo.playlistId == playlist?.id
    val swipes = com.markio520.cloudymusic.ui.components.rememberSwipeReveal(listState)
    val reorder = if (reorderMode && filterQuery.isBlank() && rows != null) {
        val orderRows = remember(rows) { rowKeys.zip(visibleTracks) }
        rememberReorderState(orderRows, listState, key = { it.first }) { from, to -> onMoveTrack?.invoke(from, to) }
    } else null
    val collapsed = rememberCollapsedTitle(listState, headerItems = if (showSearch) 2 else 1, thresholdPx = 120)
    val metaLine = if (playlist != null) {
        buildString {
            append("${tracks.size} 首")
            if (totalLength > 0L) append(" · ${formatTotalLength(totalLength)}")
            if (playlistMeta?.pinned == true) append(" · 已置顶")
        }
    } else subtitle
    val canReorder = tracks.size >= 2 && onMoveTrack != null && (isEditable || onSaveOrder != null)
    // The play bar is hidden while reordering or multi-selecting, else it stays pinned under the top bar.
    val showPlayBar = visibleTracks.isNotEmpty() && !reorderMode && !batchState.active
    // Search, header, undo and the gap above the bar come before it.
    val playBarIndex = (if (showSearch) 1 else 0) + 1 + (if (hasUndo) 1 else 0) + 1
    val playBarStuck by remember(listState, playBarIndex) {
        androidx.compose.runtime.derivedStateOf { listState.firstVisibleItemIndex >= playBarIndex }
    }
    val backdropAlpha by androidx.compose.animation.core.animateFloatAsState(
        if (collapsed || reorderMode) 0f else 1f,
        com.markio520.cloudymusic.ui.components.Motion.tween(com.markio520.cloudymusic.ui.components.Motion.MEDIUM),
        label = "playlistBackdrop",
    )

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        BlurredCoverBackdrop(coverUri = coverUri.ifBlank { headerCovers.firstOrNull().orEmpty() }, height = 344.dp, alpha = 0.55f,
            modifier = Modifier.graphicsLayer { alpha = backdropAlpha })

        LazyColumn(
            state = listState,
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding().sideInsets()
                // Padding, not contentPadding: the pinned play bar sticks right under the top bar.
                .padding(top = DetailTopBarHeight)
                .imePadding(),
            contentPadding = PaddingValues(
                bottom = bottomContentPadding + if (batchState.active) com.markio520.cloudymusic.ui.components.BatchActionBarSpace else 0.dp,
            ),
        ) {
            // Inline Search Field (when active)
            if (showSearch) {
                item(key = "pd_search") {
                    val searchField = remember { FocusRequester() }
                    androidx.compose.runtime.LaunchedEffect(Unit) {
                        if (filterQuery.isEmpty()) searchField.requestFocus()
                    }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 20.dp, vertical = 6.dp)
                            .heightIn(min = 40.dp)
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
                                decorationBox = { editor ->
                                    Box(Modifier.fillMaxWidth().heightIn(min = 48.dp), contentAlignment = Alignment.CenterStart) {
                                        editor()
                                    }
                                },
                                modifier = Modifier.fillMaxWidth().focusRequester(searchField)
                                    .semantics { contentDescription = "筛选歌单内歌曲" },
                            )
                        }
                        if (filterQuery.isNotEmpty()) {
                            IconButton(onClick = { filterQuery = "" }, modifier = Modifier.size(48.dp)) {
                                Icon(CloudyIcons.Close, contentDescription = "清空", tint = c.inkMuted, modifier = Modifier.size(16.dp))
                            }
                        }
                    }
                }
            }

            // Header (design 15): cover mosaic 132 + title 20 + meta + folded description.
            if (!reorderMode) item(key = "pd_header") {
                    DetailHeader(
                        title = title,
                        onTitleClick = if (isEditable && onRenamePlaylist != null) ({
                            renameText = title
                            showRenameDialog = true
                        }) else null,
                        onCoverClick = if (playlist != null && onPickCustomCover != null) ({ onPickCustomCover(playlist.id) }) else null,
                        cover = { coverSize ->
                            val custom = playlistMeta?.customCoverUri?.takeIf { it.isNotBlank() }
                            if (custom != null || headerCovers.size < 4) {
                                CoverArt(coverUri = custom ?: coverUri, size = coverSize, cornerRadius = 0.dp, seed = title)
                            } else {
                                CoverMosaic(covers = headerCovers, size = coverSize, cornerRadius = 0.dp, seed = title)
                            }
                        },
                        meta = metaLine,
                        description = playlistMeta?.description,
                    )
                }

            if (hasUndo) {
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
                            color = c.accentInk,
                            modifier = Modifier
                                .clip(CircleShape)
                                .clickable(role = androidx.compose.ui.semantics.Role.Button) { onUndoRemove(removeUndo) }
                                .heightIn(min = 48.dp)
                                .wrapContentHeight()
                                .padding(horizontal = 14.dp),
                        )
                        Spacer(Modifier.width(4.dp))
                        IconButton(onClick = { onDismissUndoRemove(removeUndo) }, modifier = Modifier.size(48.dp)) {
                            Icon(CloudyIcons.Close, contentDescription = "关闭", tint = c.inkMuted, modifier = Modifier.size(16.dp))
                        }
                    }
                }
            }

            val addEntry = addEntry(isEditable, tracks.size, reorderMode)
            // One action bar: ▶ 播放全部 and 随机播放 left, small icons right; 调序 / 多选 live in ⋯ (design 15).
            // Hidden while reordering or multi-selecting, so it never collides with 下载选中的.
            if (showPlayBar) {
                item(key = "pd_play_gap") { Spacer(Modifier.height(16.dp)) }
                stickyHeader(key = "pd_play_all") {
                    PlayAllBar(
                        count = if (filterQuery.isBlank()) null else visibleTracks.size,
                        label = if (filterQuery.isBlank()) "播放全部" else "播放结果",
                        onPlayAll = { onPlayTracks(visibleTracks, 0) },
                        onShuffle = { onPlayTracks(visibleTracks.shuffled(), 0) },
                        height = 48.dp,
                        modifier = if (playBarStuck) Modifier.background(c.background).drawBehind {
                            val y = size.height - 0.5.dp.toPx()
                            drawLine(c.hairline, androidx.compose.ui.geometry.Offset(0f, y), androidx.compose.ui.geometry.Offset(size.width, y), 1.dp.toPx())
                        } else Modifier,
                    ) {
                        if (addEntry == AddEntry.BAR) {
                            BarIconButton(
                                icon = CloudyIcons.Add,
                                contentDescription = "添加歌曲",
                                tint = c.inkSecondary,
                                onClick = { adding = true },
                            )
                        }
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
                item(key = "pd_play_tail") { Spacer(Modifier.height(6.dp)) }
            }
            if (rows == null) {
                items(3) { com.markio520.cloudymusic.ui.components.TrackRowSkeleton() }
            } else if (visibleTracks.isEmpty()) {
                item(key = "pd_empty") {
                    EmptyStateView(
                        title = if (filterQuery.isNotBlank()) "未找到匹配曲目" else "列表暂无歌曲",
                        actionLabel = if (addEntry == AddEntry.EMPTY) "添加歌曲" else null,
                        onAction = if (addEntry == AddEntry.EMPTY) ({ adding = true }) else null,
                    )
                }
            } else {
                if (reorder != null) itemsIndexed(reorder.items, key = { _, row -> row.first }, contentType = { _, _ -> "reorder" }) { idx, (key, track) ->
                    val dragged = reorder.draggedKey == key
                    val draggedLook = if (dragged) {
                        Modifier
                            .cssShadow(androidx.compose.ui.graphics.RectangleShape, CloudyShadows.Tile)
                            .background(if (c.isDark) c.surface.compositeOver(c.background) else androidx.compose.ui.graphics.Color.White)
                    } else Modifier
                    Row(
                        reorderRow(reorder, key, draggedAlpha = 1f).then(draggedLook).playingTint(track.identityKey == currentPlayingKey, c.accent),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        IndexedTrackRow(
                            index = idx,
                            track = track,
                            isPlaying = track.identityKey == currentPlayingKey,
                            isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                            isFavorite = track.identityKey in favoriteKeys,
                            enabled = false,
                            onClick = {},
                            showCover = true,
                            showArtist = true,
                            modifier = Modifier.weight(1f),
                            tinted = false,
                        )
                        ReorderHandle(reorder, key, Modifier.padding(end = 8.dp))
                    }
                } else itemsIndexed(visibleTracks, key = { idx, _ -> rowKeys[idx] }, contentType = { _, _ -> "song" }) { idx, track ->
                    val checked = track.identityKey in batchState.selectedKeys
                    Row(
                        modifier = Modifier.fillMaxWidth().staggerIn(staggerGate, idx)
                            .background(if (checked && batchState.active) c.accent.copy(alpha = 0.05f) else androidx.compose.ui.graphics.Color.Transparent),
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
                            val rowPadding = if (batchState.active) PaddingValues(start = 4.dp, end = 6.dp) else PaddingValues(start = 20.dp) // ⋮ sits at the edge
                            val onRowClick = {
                                if (batchState.active) batchState = batchState.toggle(track.identityKey)
                                else onPlayRow(visibleTracks, idx)
                            }
                            SwipeSongRow(
                                key = rowKeys[idx],
                                reveal = swipes,
                                isFavorite = track.identityKey in favoriteKeys,
                                onPlayNext = { onPlayNext(track) },
                                onAddToPlaylist = { onRequestAddToPlaylist(track) },
                                onToggleFavorite = { onToggleFavorite(track) },
                                enabled = !batchState.active,
                            ) {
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
                                    onLongClickLabel = if (batchState.active) "选到这里" else "多选",
                                    onLongClick = {
                                        batchState = if (batchState.active) batchState.selectRange(visibleTracks, track.identityKey)
                                        else batchState.toggle(track.identityKey)
                                    },
                                    // Multi-select collapses ♡/⋮ so a tap near the checkbox never mis-hits them.
                                    showRowActions = !batchState.active,
                                    verticalPadding = 3.dp,
                                )
                            }
                        }
                    }
                }
            }
        }

        if (batchState.active && rows != null) {
            val actions = BatchActions(selectionState, selectedOrdered)
            com.markio520.cloudymusic.ui.components.BatchActionBar(
                selectedCount = selectedOrdered.size,
                totalVisibleCount = visibleTracks.size,
                onToggleSelectAll = { batchState = batchState.toggleSelectAll(visibleTracks) },
                onInvert = { batchState = batchState.invert(visibleTracks) },
                onExit = actions::exit,
                onPlayNext = { actions.submit(onBatchPlayNext) },
                onAppendToQueue = { actions.submit(onAppendAllToQueue) },
                onAddToPlaylist = { actions.choosePlaylist(onBatchAddToPlaylist) },
                onMoveToPlaylist = if (playlist != null && onMoveToPlaylist != null) {
                    { if (actions.current) transfer = PlaylistTransfer(moving = true, songs = selectedOrdered) }
                } else null,
                allFavorited = rememberAllFavorited(selectedOrdered, favoriteKeys),
                onFavorite = { actions.submit(onBatchFavorite) },
                onDownload = onBatchDownload?.let { cb ->
                    { actions.submit(cb) }
                },
                onRemove = if (playlist != null && onBatchRemoveFromPlaylist != null) {
                    { actions.submit { onBatchRemoveFromPlaylist(playlist.id, it) } }
                } else null,
                removeLabel = "移出歌单",
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .sideInsets()
                    .imePadding()
                    .padding(start = 12.dp, end = 12.dp, bottom = (bottomContentPadding - 8.dp).coerceAtLeast(8.dp)),
            )
        }

        DetailTopBar(
            title = if (reorderMode) "调整顺序" else title,
            collapsed = collapsed || reorderMode,
            onBack = leaveModeOrPage,
        ) {
            if (playingIndex >= 0) {
                BarIconButton(CloudyIcons.Locate, "定位正在播放", {
                    // Rows above the first song; the pinned play bar covers the top of the list.
                    val before = (if (showSearch) 1 else 0) + (if (reorderMode) 0 else 1) +
                        (if (hasUndo) 1 else 0) + (if (showPlayBar) 3 else 0)
                    val pinned = if (showPlayBar) with(density) { 48.dp.roundToPx() } else 0
                    scope.launch { listState.scrollToItem(before + playingIndex, -pinned) }
                })
            }
            if (reorderMode) {
                // Reachable regardless of scroll position; the drag handle stays per-row, 三条杠 unchanged.
                Box(
                    Modifier
                        .clip(CircleShape)
                        .clickable(role = androidx.compose.ui.semantics.Role.Button) { leaveReorder() }
                        .heightIn(min = 48.dp)
                        .padding(start = 4.dp, end = 8.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Box(
                        Modifier
                            .clip(CircleShape)
                            .background(if (c.isDark) c.accent else c.accentInk)
                            .heightIn(min = 36.dp)
                            .padding(horizontal = 18.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(
                            text = "完成",
                            fontSize = CloudyType.Action,
                            fontWeight = FontWeight.SemiBold,
                            color = if (c.isDark) c.accentOnSolid else androidx.compose.ui.graphics.Color.White,
                        )
                    }
                }
            } else {
                BarIconButton(
                    icon = CloudyIcons.Search,
                    contentDescription = "搜索歌单内歌曲",
                    onClick = {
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
                    // Flattened (design 精修 batch 2): four common actions across the top, then grouped rows;
                    // 删除歌单 is last, and only 复制 M3U8 文本 stays nested, inside the 导出歌单 panel.
                    CloudyMenuSheet(expanded = showMoreMenu, onDismissRequest = { showMoreMenu = false }, title = "歌单操作", maxHeight = 720.dp) {
                        @Composable
                        fun action(label: String, icon: androidx.compose.ui.graphics.vector.ImageVector, value: String? = null, opensMore: Boolean = value != null, perform: () -> Unit) {
                            CloudyMenuItem(label, icon, value = value, opensMore = opensMore, onClick = { showMoreMenu = false; perform() })
                        }

                        val tiles = buildList<Triple<String, androidx.compose.ui.graphics.vector.ImageVector, () -> Unit>> {
                            if (batchState.active || visibleTracks.isNotEmpty()) {
                                add(Triple(if (batchState.active) "退出多选" else "多选", CloudyIcons.Select) {
                                    batchState = if (batchState.active) batchState.exit() else batchState.enter()
                                })
                            }
                            if (canReorder) add(Triple("调整顺序", CloudyIcons.Reorder) {
                                filterQuery = ""
                                showSearch = false
                                batchState = batchState.exit()
                                // Drag positions are positions of the saved order, so that is what has to be shown.
                                sort = ListSort.SAVED
                                descending = false
                                reorderMode = true
                            })
                            if (onAppendAllToQueue != null && visibleTracks.isNotEmpty()) {
                                add(Triple(if (filterQuery.isBlank()) "加入队尾" else "筛选结果加入队尾", CloudyIcons.QueueEnd) {
                                    onAppendAllToQueue(visibleTracks)
                                })
                            }
                            if (playlist != null && onTogglePinPlaylist != null) {
                                val pinned = playlistMeta?.pinned == true
                                add(Triple(if (pinned) "取消置顶" else "置顶", CloudyIcons.PushPin) {
                                    onTogglePinPlaylist(playlist.id, !pinned)
                                })
                            }
                        }
                        if (tiles.isNotEmpty()) {
                            SheetCard(listOf({
                                Row(Modifier.fillMaxWidth()) {
                                    tiles.forEach { (label, icon, perform) ->
                                        MenuTile(label, icon, Modifier.weight(1f)) { showMoreMenu = false; perform() }
                                    }
                                }
                            }))
                        }

                        if (tracks.size >= 2) {
                            val order = sort.label + if (descending) " · 倒序" else ""
                            action("排序", CloudyIcons.Sort, order) { choosingSort = true }
                        }
                        CloudyMenuDivider()
                        if (playlist != null && onRenamePlaylist != null) action("重命名歌单", CloudyIcons.Edit) {
                            renameText = title
                            showRenameDialog = true
                        }
                        if (playlist != null && onEditDescription != null) action("编辑简介", CloudyIcons.TextLines) {
                            descText = playlistMeta?.description.orEmpty()
                            showDescDialog = true
                        }
                        if (playlist != null && onPickCustomCover != null) {
                            val canResetCover = onResetCover != null && !playlistMeta?.customCoverUri.isNullOrBlank()
                            CloudyMenuItem(
                                label = "更换封面",
                                icon = CloudyIcons.Picture,
                                onClick = { showMoreMenu = false; onPickCustomCover(playlist.id) },
                                trailing = if (canResetCover) ({
                                    Text(
                                        text = "恢复默认封面",
                                        fontSize = CloudyType.Secondary,
                                        fontWeight = FontWeight.SemiBold,
                                        color = c.accentInk,
                                        modifier = Modifier
                                            .clip(CircleShape)
                                            .clickable(role = androidx.compose.ui.semantics.Role.Button) {
                                                showMoreMenu = false
                                                onResetCover?.invoke(playlist.id)
                                            }
                                            .heightIn(min = 36.dp).wrapContentHeight()
                                            .padding(horizontal = 10.dp, vertical = 6.dp),
                                    )
                                }) else null,
                            )
                        }
                        CloudyMenuDivider()
                        if (playlist != null && onDuplicatePlaylist != null) action("复制歌单", CloudyIcons.Copy) {
                            onDuplicatePlaylist(playlist.id, "${playlist.name} 副本")
                        }
                        if (playlist != null && onMergePlaylist != null && tracks.isNotEmpty()) {
                            action("合并到其他歌单", CloudyIcons.PlaylistAdd) {
                                transfer = PlaylistTransfer(moving = false, songs = tracks)
                            }
                        }
                        if (playlist != null && onDeduplicatePlaylist != null && tracks.size >= 2) {
                            // Not the trash can used for 删除.
                            action("清理重复歌曲", CloudyIcons.Dedup) {
                                val repeats = com.markio520.cloudymusic.model.deduplicateTracks(tracks).removed.size
                                if (repeats > 0) dedupCount = repeats else onExportedNotice("歌单内没有重复歌曲")
                            }
                        }
                        if (hasImportRecord && onOpenImportManage != null) {
                            action("管理导入记录", CloudyIcons.Folder, perform = onOpenImportManage)
                        }
                        if (onRequestExportSheet != null && rows != null && tracks.isNotEmpty()) {
                            action("导出歌单", CloudyIcons.Share, opensMore = true) {
                                onRequestExportSheet(title, tracks, visibleTracks, selectedOrdered)
                            }
                        }
                        if (playlist != null && onDeletePlaylist != null) {
                            CloudyMenuDivider()
                            CloudyMenuItem("删除歌单", CloudyIcons.Trash, isDanger = true, onClick = {
                                showMoreMenu = false
                                showDeleteConfirm = true
                            })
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
                    item { Text("没有其他歌单", fontSize = CloudyType.Secondary, lineHeight = 19.sp, color = c.inkSecondary) }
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
                        Text("重新选择目标", color = c.accentInk, modifier = Modifier.clickable { targetId = null }
                            .heightIn(min = 48.dp).wrapContentHeight().padding(vertical = 12.dp))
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

    if (choosingSort) {
        // Picking applies and closes (the chosen row only closes); the direction button applies and stays.
        CloudySheet(onDismiss = { choosingSort = false }) {
            Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(top = 4.dp, bottom = 14.dp)) {
                SortSheetHeader("排序", ascending = !descending, onToggle = { descending = !descending })
                ListSort.entries.forEach { option ->
                    SortRow(option.label, sort == option, onClick = {
                        // Picking by plays is asking for the most played.
                        if (sort != option) descending = option == ListSort.PLAY_COUNT
                        sort = option
                        choosingSort = false
                    })
                }
                if ((sort != ListSort.SAVED || descending) && filterQuery.isBlank() && onSaveOrder != null) {
                    SortDivider()
                    SortActionRow("按此顺序保存") {
                        // Not while the new order is still being worked out: it would save the old one.
                        if (rows != null) {
                            onSaveOrder(visibleTracks)
                            sort = ListSort.SAVED
                            descending = false
                            choosingSort = false
                        }
                    }
                }
            }
        }
    }
    if (adding) {
        AddSongsPage(
            title = "添加到「$title」",
            choices = choices,
            existing = tracks,
            bottomContentPadding = bottomContentPadding,
            onAdd = { songs -> onAddSongs(songs) { adding = false } },
            onClose = { adding = false },
        )
    }
}

/** Full page to pick several library songs at once; everything picked is added in one go. */
@Composable
private fun AddSongsPage(
    title: String,
    choices: List<TrackItem>,
    existing: List<TrackItem>,
    bottomContentPadding: Dp,
    onAdd: (List<TrackItem>) -> Unit,
    onClose: () -> Unit,
) {
    val c = CloudyTheme.colors
    var query by rememberSaveable { mutableStateOf("") }
    var picked by rememberSaveable { mutableStateOf(emptyList<String>()) }
    val index = rememberRows(choices.size + existing.size, SnapshotRef(choices), SnapshotRef(existing)) {
        choices.associateBy { it.identityKey } to existing.mapTo(hashSetOf()) { it.identityKey }
    }
    val present = index?.second.orEmpty()
    val results = rememberRows(choices.size, SnapshotRef(choices), query.trim()) { filterSongChoices(choices, query) }
    val matches = if (index == null) emptyList() else results.orEmpty()
    val songs = remember(SnapshotRef(index), picked) { songsToAdd(index?.first.orEmpty(), picked, present) }
    androidx.activity.compose.BackHandler(onBack = onClose)
    Column(
        Modifier
            .fillMaxSize()
            .background(c.background)
            // Keeps taps away from the playlist below.
            .clickable(interactionSource = null, indication = null) {}
            .statusBarsPadding()
            .sideInsets()
            .imePadding(),
    ) {
        Row(Modifier.fillMaxWidth().height(DetailTopBarHeight).padding(horizontal = 8.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onClose) { Icon(CloudyIcons.Close, contentDescription = "取消", tint = c.inkPrimary) }
            Text(title, Modifier.weight(1f), style = MaterialTheme.typography.titleMedium, color = c.inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
            androidx.compose.material3.TextButton(onClick = { onAdd(songs) }, enabled = songs.isNotEmpty()) {
                Text(if (songs.isEmpty()) "添加" else "添加 ${songs.size}", fontSize = CloudyType.Action, fontWeight = FontWeight.SemiBold,
                    color = if (songs.isEmpty()) c.inkMuted else c.accentInk)
            }
        }
        CloudyTextField(
            value = query,
            onValueChange = { query = it },
            placeholder = "搜索曲库",
            leadingIcon = CloudyIcons.Search,
            modifier = Modifier.padding(horizontal = 20.dp, vertical = 6.dp),
        )
        if (results != null && index != null && matches.isEmpty()) EmptyStateView(title = if (choices.isEmpty()) "曲库为空" else "未找到匹配曲目")
        LazyColumn(Modifier.weight(1f), contentPadding = PaddingValues(bottom = bottomContentPadding)) {
            itemsIndexed(matches, key = { _, song -> song.identityKey }) { _, song ->
                val added = song.identityKey in present
                val checked = added || song.identityKey in picked
                Row(
                    Modifier
                        .fillMaxWidth()
                        .toggleable(checked, enabled = !added, role = androidx.compose.ui.semantics.Role.Checkbox) {
                            picked = if (it) picked + song.identityKey else picked - song.identityKey
                        }
                        .padding(start = 10.dp, end = 20.dp, top = 6.dp, bottom = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    androidx.compose.material3.Checkbox(checked = checked, onCheckedChange = null, enabled = !added, modifier = Modifier.padding(10.dp))
                    CoverArt(song.coverUri, 42.dp, cornerRadius = 8.dp, seed = song.identityKey)
                    Column(Modifier.weight(1f).padding(start = 12.dp)) {
                        Text(song.title, fontSize = CloudyType.Body, color = if (added) c.inkMuted else c.inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        // The album tells apart versions that share a name; a single named after itself adds nothing.
                        val line = listOf(song.artist, song.album.takeIf { it != song.title }.orEmpty()).filter { it.isNotBlank() }.joinToString(" · ")
                        Text(line, fontSize = CloudyType.Secondary, color = c.inkSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                    if (added) Text("已添加", fontSize = CloudyType.Secondary, color = c.inkMuted)
                }
            }
        }
    }
}
