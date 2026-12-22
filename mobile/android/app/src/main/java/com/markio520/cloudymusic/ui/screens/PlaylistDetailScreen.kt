package com.markio520.cloudymusic.ui.screens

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
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.automirrored.rounded.Sort
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Download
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
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.VirtualCollection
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
    onPlayTracks: (List<TrackItem>, Int) -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onPlayNext: (TrackItem) -> Unit,
    onRequestAddToPlaylist: (TrackItem) -> Unit,
    onRemoveFromPlaylist: ((String, TrackItem) -> Unit)?,
    onMoveTrack: ((Int, Int) -> Unit)?,
    onRenamePlaylist: ((String, String) -> Unit)?,
    onDeletePlaylist: ((String) -> Unit)?,
    onImportPlaylistFile: () -> Unit,
    onExportedNotice: (String) -> Unit,
) {
    val c = CloudyTheme.colors
    val clipboard = LocalClipboardManager.current
    val isEditable = playlist != null
    val title = playlist?.name ?: collection?.title ?: "歌单详情"
    val coverUri = playlist?.coverUri?.ifBlank { tracks.firstOrNull { it.coverUri.isNotBlank() }?.coverUri.orEmpty() }
        ?: collection?.coverUri.orEmpty()
    val subtitle = if (playlist != null) {
        "${tracks.size} 首 · ${if (cloudConnected) "私人云双向同步" else "仅本机保存"}"
    } else {
        collection?.subtitle ?: "${tracks.size} 首曲目"
    }

    var showSearch by remember { mutableStateOf(false) }
    var filterQuery by remember { mutableStateOf("") }
    var reorderMode by remember { mutableStateOf(false) }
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

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding(),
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
                        onClick = onBack,
                    )
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        CircularIconButton(
                            icon = Icons.Rounded.Search,
                            contentDescription = "搜索歌单内歌曲",
                            onClick = { showSearch = !showSearch },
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
                                CloudyMenuItem(
                                    label = "导出为 M3U8",
                                    icon = Icons.Rounded.ContentCopy,
                                    onClick = {
                                        showMoreMenu = false
                                        val m3u = buildString {
                                            appendLine("#EXTM3U")
                                            appendLine("#PLAYLIST:$title")
                                            tracks.forEach { t ->
                                                appendLine("#EXTINF:${t.durationMs / 1000L},${t.artist} - ${t.title}")
                                                appendLine(t.uri.ifBlank { "${t.artist} - ${t.title}" })
                                            }
                                        }
                                        clipboard.setText(AnnotatedString(m3u))
                                        onExportedNotice("已复制「$title」M3U8 内容（${tracks.size} 首）")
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
                    }
                }
            }

            // Action Capsules: Solid Accent 「播放全部」 + 「调序」 + 「导入」
            item {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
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
                            text = "播放全部",
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.Bold,
                            color = c.accentOnSolid,
                        )
                    }

                    if (isEditable && onMoveTrack != null) {
                        Row(
                            modifier = Modifier
                                .height(38.dp)
                                .clip(CircleShape)
                                .background(if (reorderMode) c.accentSoft else c.surface)
                                .border(1.dp, if (reorderMode) c.accent else c.hairline, CircleShape)
                                .clickable { reorderMode = !reorderMode }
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

                    Row(
                        modifier = Modifier
                            .height(38.dp)
                            .clip(CircleShape)
                            .background(c.surface)
                            .border(1.dp, c.hairline, CircleShape)
                            .clickable(onClick = onImportPlaylistFile)
                            .padding(horizontal = 15.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(Icons.Rounded.Download, contentDescription = null, tint = c.inkPrimary, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(5.dp))
                        Text(
                            text = "导入",
                            fontSize = 13.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = c.inkPrimary,
                        )
                    }
                }
            }

            if (visibleTracks.isEmpty()) {
                item {
                    EmptyStateView(
                        title = if (filterQuery.isNotBlank()) "未找到匹配曲目" else "列表暂无歌曲",
                        subtitle = if (filterQuery.isNotBlank()) "换个关键词试试吧。" else "在发现页或音乐库点击歌曲右侧「更多」即可加入歌单，或点击上方「导入」解析歌单文件。",
                    )
                }
            } else {
                itemsIndexed(visibleTracks, key = { idx, t -> "pl_${idx}_${t.identityKey}" }) { idx, track ->
                    Box(modifier = Modifier.padding(horizontal = 10.dp)) {
                        IndexedTrackRow(
                            index = idx,
                            track = track,
                            isPlaying = track.identityKey == currentPlayingKey,
                            isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                            isFavorite = track.identityKey in favoriteKeys,
                            reorderMode = reorderMode && filterQuery.isBlank(),
                            canMoveUp = idx > 0,
                            canMoveDown = idx < visibleTracks.lastIndex,
                            onClick = { onPlayTracks(visibleTracks, idx) },
                            onMoveUp = { onMoveTrack?.invoke(idx, idx - 1) },
                            onMoveDown = { onMoveTrack?.invoke(idx, idx + 1) },
                            onPlayNext = { onPlayNext(track) },
                            onToggleFavorite = { onToggleFavorite(track) },
                            onAddToPlaylist = { onRequestAddToPlaylist(track) },
                            onRemove = if (playlist != null && onRemoveFromPlaylist != null) {
                                { onRemoveFromPlaylist(playlist.id, track) }
                            } else null,
                        )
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
