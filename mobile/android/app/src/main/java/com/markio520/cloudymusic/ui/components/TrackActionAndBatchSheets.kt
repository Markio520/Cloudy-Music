package com.markio520.cloudymusic.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.PlaylistAdd
import androidx.compose.material.icons.automirrored.rounded.PlaylistPlay
import androidx.compose.material.icons.automirrored.rounded.QueueMusic
import androidx.compose.material.icons.rounded.Album
import androidx.compose.material.icons.rounded.AudioFile
import androidx.compose.material.icons.rounded.AutoAwesome
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.DeleteForever
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Download
import androidx.compose.material.icons.rounded.DownloadDone
import androidx.compose.material.icons.rounded.Edit
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material.icons.rounded.Info
import androidx.compose.material.icons.rounded.Lyrics
import androidx.compose.material.icons.rounded.Person
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.RemoveCircleOutline
import androidx.compose.material.icons.rounded.Share
import androidx.compose.material.icons.rounded.ThumbDownOffAlt
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.ExportFormat
import com.markio520.cloudymusic.data.ExportScope
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.system.SystemShareAndShortcuts
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType

/**
 * Unified song action bottom sheet (U03 + Q01 + D01 + L04 + L05).
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TrackActionBottomSheet(
    track: TrackItem,
    isFavorite: Boolean,
    isDownloaded: Boolean,
    inQueue: Boolean = false,
    showRemoveFromPlaylist: Boolean = false,
    showRemoveFromLibrary: Boolean = false,
    onDismiss: () -> Unit,
    onPlayNow: () -> Unit,
    onPlayNext: () -> Unit,
    onAppendToQueue: () -> Unit,
    onToggleFavorite: () -> Unit,
    onAddToPlaylist: () -> Unit,
    onDownload: () -> Unit,
    onShowDetails: () -> Unit,
    onRemoveFromQueue: (() -> Unit)? = null,
    onRemoveFromPlaylist: (() -> Unit)? = null,
    onRemoveFromLibrary: (() -> Unit)? = null,
    onDeleteLocalFile: (() -> Unit)? = null,
    onOpenArtist: ((String) -> Unit)? = null,
    onOpenAlbum: ((String, String) -> Unit)? = null,
    onOpenSimilar: ((TrackItem) -> Unit)? = null,
    onEditTags: ((TrackItem) -> Unit)? = null,
    onShareInfo: ((TrackItem) -> Unit)? = null,
    onShareAudioFile: ((TrackItem) -> Unit)? = null,
    onBindLyrics: () -> Unit,
    onDislikeTrack: ((TrackItem) -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    val canOpenArtist = onOpenArtist != null && track.artist.isNotBlank()
    val canOpenAlbum = onOpenAlbum != null && track.album.isNotBlank()
    val canShareAudio = onShareAudioFile != null && SystemShareAndShortcuts.canShareAudioFile(track)
    val hasRemoveGroup = (inQueue && onRemoveFromQueue != null) ||
        (showRemoveFromPlaylist && onRemoveFromPlaylist != null) ||
        (showRemoveFromLibrary && onRemoveFromLibrary != null) ||
        (track.isLocal && onDeleteLocalFile != null)

    // Mock 27: header with the red heart, then groups play / collect & share / look up / remove (red, last).
    // Items that open a further step end with「…」.
    CloudyGlassSheet(onDismiss = onDismiss) {
        SheetTrackHeader(
            track = track,
            isFavorite = isFavorite,
            onToggleFavorite = { onToggleFavorite(); onDismiss() },
        )
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f, fill = false)
                .verticalScroll(rememberScrollState()),
        ) {
            SheetGroupDivider(first = true)
            SheetActionRow(CloudyIcons.Play, "立即播放", onClick = { onPlayNow(); onDismiss() })
            SheetActionRow(CloudyIcons.PlayNext, "下一首播放", onClick = { onPlayNext(); onDismiss() })
            SheetActionRow(CloudyIcons.QueueEnd, "加入播放队列末尾", onClick = { onAppendToQueue(); onDismiss() })

            SheetGroupDivider()
            SheetActionRow(CloudyIcons.PlaylistAdd, "添加到歌单…", onClick = { onDismiss(); onAddToPlaylist() })
            if (!track.isLocal) {
                SheetActionRow(
                    if (isDownloaded) Icons.Rounded.DownloadDone else CloudyIcons.Download,
                    if (isDownloaded) "已下载" else "下载",
                    onClick = { onDownload(); onDismiss() },
                )
            }
            if (onShareInfo != null) {
                SheetActionRow(CloudyIcons.Share, "分享…", onClick = { onDismiss(); onShareInfo(track) })
            }
            if (canShareAudio) {
                SheetActionRow(Icons.Rounded.AudioFile, "分享音频文件…", onClick = { onDismiss(); onShareAudioFile?.invoke(track) })
            }

            SheetGroupDivider()
            if (canOpenAlbum) {
                SheetActionRow(CloudyIcons.Disc, "查看专辑", onClick = { onDismiss(); onOpenAlbum?.invoke(track.album, track.artist) })
            }
            if (canOpenArtist) {
                SheetActionRow(CloudyIcons.Mine, "查看歌手", onClick = { onDismiss(); onOpenArtist?.invoke(track.artist) })
            }
            if (onOpenSimilar != null) {
                SheetActionRow(Icons.Rounded.AutoAwesome, "相似歌曲", onClick = { onDismiss(); onOpenSimilar(track) })
            }
            SheetActionRow(CloudyIcons.Info, "歌曲信息", onClick = { onDismiss(); onShowDetails() })
            SheetActionRow(Icons.Rounded.Lyrics, "绑定本地歌词…", onClick = { onDismiss(); onBindLyrics() })
            if (onEditTags != null) {
                SheetActionRow(Icons.Rounded.Edit, "编辑歌曲信息…", onClick = { onDismiss(); onEditTags(track) })
            }
            if (onDislikeTrack != null) {
                SheetActionRow(Icons.Rounded.ThumbDownOffAlt, "不喜欢这首歌", onClick = { onDismiss(); onDislikeTrack(track) })
            }

            if (hasRemoveGroup) {
                SheetGroupDivider()
                if (inQueue && onRemoveFromQueue != null) {
                    SheetActionRow(Icons.Rounded.RemoveCircleOutline, "从播放队列移除", onClick = { onRemoveFromQueue(); onDismiss() })
                }
                if (showRemoveFromPlaylist && onRemoveFromPlaylist != null) {
                    SheetActionRow(CloudyIcons.Trash, "从歌单移除", danger = true, onClick = { onRemoveFromPlaylist(); onDismiss() })
                }
                if (showRemoveFromLibrary && onRemoveFromLibrary != null) {
                    SheetActionRow(CloudyIcons.Trash, "从曲库移除（保留文件）", danger = true, onClick = { onRemoveFromLibrary(); onDismiss() })
                }
                if (track.isLocal && onDeleteLocalFile != null) {
                    SheetActionRow(Icons.Rounded.DeleteForever, "删除本地文件…", danger = true, onClick = { onDismiss(); onDeleteLocalFile() })
                }
            }
            Spacer(Modifier.height(16.dp))
        }
    }
}

/**
 * Reusable batch selection action bar (B01).
 */
@Composable
fun BatchActionBar(
    selectedCount: Int,
    totalVisibleCount: Int,
    onToggleSelectAll: () -> Unit,
    onExit: () -> Unit,
    onPlayNext: () -> Unit,
    onAppendToQueue: () -> Unit,
    onAddToPlaylist: () -> Unit,
    onFavorite: () -> Unit,
    onDownload: (() -> Unit)? = null,
    onRemove: (() -> Unit)? = null,
    removeLabel: String = "移除",
    modifier: Modifier = Modifier,
    onMoveToPlaylist: (() -> Unit)? = null,
    allFavorited: Boolean = false,
) {
    val c = CloudyTheme.colors
    val allSelected = totalVisibleCount > 0 && selectedCount >= totalVisibleCount
    Column(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(CloudyCorners.Pane))
            .background(c.surface)
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(
                    text = "已选 $selectedCount / $totalVisibleCount 首",
                    fontSize = CloudyType.Value,
                    fontWeight = FontWeight.Bold,
                    color = c.inkPrimary,
                )
                TextButton(onClick = onToggleSelectAll, enabled = totalVisibleCount > 0) {
                    Text(if (allSelected) "取消全选" else "全选当前结果", color = c.accent, fontSize = CloudyType.Secondary)
                }
            }
            IconButton(onClick = onExit, modifier = Modifier.size(32.dp)) {
                Icon(Icons.Rounded.Close, contentDescription = "退出批量选择", tint = c.inkSecondary, modifier = Modifier.size(18.dp))
            }
        }
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            val enabled = selectedCount > 0
            BatchPill("下一首", enabled, onPlayNext)
            BatchPill("加队尾", enabled, onAppendToQueue)
            BatchPill("加歌单", enabled, onAddToPlaylist)
            if (onMoveToPlaylist != null) BatchPill("移动到歌单", enabled, onMoveToPlaylist)
            BatchPill(if (allFavorited) "取消收藏" else "收藏", enabled, onFavorite)
            if (onDownload != null) BatchPill("下载", enabled, onDownload)
            if (onRemove != null) BatchPill(removeLabel, enabled, onRemove, danger = true)
        }
    }
}

@Composable
private fun BatchPill(label: String, enabled: Boolean, onClick: () -> Unit, danger: Boolean = false) {
    val c = CloudyTheme.colors
    val bg = when {
        !enabled -> c.hoverVeil.copy(alpha = 0.4f)
        danger -> c.danger.copy(alpha = 0.14f)
        else -> c.accent.copy(alpha = 0.14f)
    }
    val fg = when {
        !enabled -> c.inkMuted
        danger -> c.danger
        else -> c.accent
    }
    Box(
        modifier = Modifier
            .clip(CircleShape)
            .background(bg)
            .clickable(enabled = enabled, onClick = onClick)
            .padding(horizontal = 12.dp, vertical = 7.dp),
    ) {
        Text(label, fontSize = CloudyType.Secondary, fontWeight = FontWeight.SemiBold, color = fg)
    }
}

/**
 * Playlist export bottom sheet (B04: real file export M3U8/CSV/JSON + copy M3U8 text + scope selection).
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PlaylistExportBottomSheet(
    playlistName: String,
    fullCount: Int,
    filteredCount: Int,
    selectedCount: Int,
    onDismiss: () -> Unit,
    onExportFile: (ExportFormat, ExportScope) -> Unit,
    onShare: (ExportScope) -> Unit,
    onCopyM3u8Text: () -> Unit,
) {
    val c = CloudyTheme.colors
    var scope by remember(selectedCount, filteredCount, fullCount) {
        mutableStateOf(
            when {
                selectedCount > 0 -> ExportScope.SELECTED
                filteredCount < fullCount -> ExportScope.FILTERED
                else -> ExportScope.FULL
            },
        )
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        containerColor = c.surfaceElevated.copy(alpha = 1f),
        shape = RoundedCornerShape(topStart = CloudyCorners.Dialog, topEnd = CloudyCorners.Dialog),
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(horizontal = 20.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text("导出歌单「$playlistName」", fontSize = CloudyType.Section, fontWeight = FontWeight.Bold, color = c.inkPrimary)

            Text("导出范围", fontSize = CloudyType.Control, color = c.inkSecondary)
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .horizontalScroll(rememberScrollState()),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                ScopeOptionChip("完整歌单 ($fullCount)", scope == ExportScope.FULL) { scope = ExportScope.FULL }
                if (filteredCount != fullCount) {
                    ScopeOptionChip("筛选结果 ($filteredCount)", scope == ExportScope.FILTERED) { scope = ExportScope.FILTERED }
                }
                if (selectedCount > 0) {
                    ScopeOptionChip("所选歌曲 ($selectedCount)", scope == ExportScope.SELECTED) { scope = ExportScope.SELECTED }
                }
            }

            HorizontalDivider(color = c.hairline)
            Text("导出为文件（使用系统文件选择器保存）", fontSize = CloudyType.Control, color = c.inkSecondary)

            ExportFormat.entries.forEach { fmt ->
                SheetActionItem(Icons.Rounded.Download, "导出为 ${fmt.label} 文件 (.${fmt.extension})") {
                    onDismiss()
                    onExportFile(fmt, scope)
                }
            }

            HorizontalDivider(color = c.hairline)
            SheetActionItem(Icons.Rounded.Share, "分享歌单文件（CSV）") { onDismiss(); onShare(scope) }
            SheetActionItem(Icons.Rounded.ContentCopy, "复制完整歌单为 M3U8 文本") {
                onDismiss()
                onCopyM3u8Text()
            }
            Spacer(Modifier.height(10.dp))
        }
    }
}

@Composable
private fun ScopeOptionChip(label: String, selected: Boolean, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Box(
        modifier = Modifier
            .clip(CircleShape)
            .background(if (selected) c.accent else c.hoverVeil)
            .clickable(onClick = onClick)
            .padding(horizontal = 12.dp, vertical = 7.dp),
    ) {
        Text(label, fontSize = CloudyType.Secondary, color = if (selected) c.accentOnSolid else c.inkPrimary)
    }
}

@Composable
private fun SheetActionItem(
    icon: ImageVector,
    label: String,
    tint: Color? = null,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    val color = tint ?: c.inkPrimary
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 48.dp)
            .clip(RoundedCornerShape(CloudyCorners.Small))
            .clickable(onClick = onClick)
            .padding(horizontal = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, contentDescription = null, tint = tint ?: c.inkSecondary, modifier = Modifier.size(22.dp))
        Spacer(Modifier.width(16.dp))
        Text(
            text = label,
            fontSize = CloudyType.Body,
            color = color,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
