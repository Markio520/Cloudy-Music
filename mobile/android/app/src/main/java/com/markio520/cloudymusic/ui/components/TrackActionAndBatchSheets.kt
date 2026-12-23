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
    val hasShareOrPrefGroup = onShareInfo != null || canShareAudio || onDislikeTrack != null
    val hasRemoveGroup = (inQueue && onRemoveFromQueue != null) ||
        (showRemoveFromPlaylist && onRemoveFromPlaylist != null) ||
        (showRemoveFromLibrary && onRemoveFromLibrary != null) ||
        (track.isLocal && onDeleteLocalFile != null)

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
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp, vertical = 6.dp),
            verticalArrangement = Arrangement.spacedBy(2.dp),
        ) {
            Text(
                text = track.title,
                fontSize = 16.sp,
                fontWeight = FontWeight.Bold,
                color = c.inkPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = listOfNotNull(
                    track.artist.takeIf { it.isNotBlank() },
                    track.album.takeIf { it.isNotBlank() },
                ).joinToString(" · "),
                fontSize = 12.5.sp,
                color = c.inkSecondary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Spacer(Modifier.height(6.dp))
            HorizontalDivider(color = c.hairline)

            // Group 1: Playback & Collection
            SheetActionItem(Icons.Rounded.PlayArrow, "立即播放") { onPlayNow(); onDismiss() }
            SheetActionItem(Icons.AutoMirrored.Rounded.PlaylistPlay, "下一首播放") { onPlayNext(); onDismiss() }
            SheetActionItem(Icons.AutoMirrored.Rounded.QueueMusic, "加入播放队尾") { onAppendToQueue(); onDismiss() }
            SheetActionItem(
                if (isFavorite) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
                if (isFavorite) "取消喜欢" else "喜欢此歌曲",
                tint = if (isFavorite) c.accent else c.inkPrimary,
            ) { onToggleFavorite(); onDismiss() }
            SheetActionItem(Icons.AutoMirrored.Rounded.PlaylistAdd, "添加到歌单") { onDismiss(); onAddToPlaylist() }
            if (!track.isLocal) {
                SheetActionItem(
                    if (isDownloaded) Icons.Rounded.DownloadDone else Icons.Rounded.Download,
                    if (isDownloaded) "已下载" else "下载歌曲",
                ) { onDownload(); onDismiss() }
            }

            // Group 2: Discovery, Info & Metadata
            HorizontalDivider(modifier = Modifier.padding(vertical = 4.dp), color = c.hairline)
            if (canOpenArtist) {
                SheetActionItem(Icons.Rounded.Person, "查看歌手 · ${track.artist}") {
                    onDismiss()
                    onOpenArtist?.invoke(track.artist)
                }
            }
            if (canOpenAlbum) {
                SheetActionItem(Icons.Rounded.Album, "查看专辑 · ${track.album}") {
                    onDismiss()
                    onOpenAlbum?.invoke(track.album, track.artist)
                }
            }
            if (onOpenSimilar != null) {
                SheetActionItem(Icons.Rounded.AutoAwesome, "相似歌曲") {
                    onDismiss()
                    onOpenSimilar(track)
                }
            }
            SheetActionItem(Icons.Rounded.Info, "歌曲详细信息") { onDismiss(); onShowDetails() }
            SheetActionItem(Icons.Rounded.AudioFile, "绑定本地歌词") { onDismiss(); onBindLyrics() }
            if (onEditTags != null) {
                SheetActionItem(Icons.Rounded.Edit, "编辑歌曲信息") {
                    onDismiss()
                    onEditTags(track)
                }
            }

            // Group 3: Sharing & Recommendation Feedback
            if (hasShareOrPrefGroup) {
                HorizontalDivider(modifier = Modifier.padding(vertical = 4.dp), color = c.hairline)
                if (onShareInfo != null) {
                    SheetActionItem(Icons.Rounded.Share, "分享歌曲信息") {
                        onDismiss()
                        onShareInfo(track)
                    }
                }
                if (canShareAudio) {
                    SheetActionItem(Icons.Rounded.AudioFile, "分享音频文件") {
                        onDismiss()
                        onShareAudioFile?.invoke(track)
                    }
                }
                if (onDislikeTrack != null) {
                    SheetActionItem(Icons.Rounded.ThumbDownOffAlt, "不喜欢这首歌", tint = c.inkSecondary) {
                        onDismiss()
                        onDislikeTrack(track)
                    }
                }
            }

            // Group 4: Remove & Delete
            if (hasRemoveGroup) {
                HorizontalDivider(modifier = Modifier.padding(vertical = 4.dp), color = c.hairline)
                if (inQueue && onRemoveFromQueue != null) {
                    SheetActionItem(Icons.Rounded.RemoveCircleOutline, "从播放队列移除") { onRemoveFromQueue(); onDismiss() }
                }
                if (showRemoveFromPlaylist && onRemoveFromPlaylist != null) {
                    SheetActionItem(Icons.Rounded.DeleteOutline, "从歌单移除", tint = c.danger) { onRemoveFromPlaylist(); onDismiss() }
                }
                if (showRemoveFromLibrary && onRemoveFromLibrary != null) {
                    SheetActionItem(Icons.Rounded.DeleteOutline, "从音乐库移除（保留文件）") { onRemoveFromLibrary(); onDismiss() }
                }
                if (track.isLocal && onDeleteLocalFile != null) {
                    SheetActionItem(Icons.Rounded.DeleteForever, "删除本地文件", tint = c.danger) { onDismiss(); onDeleteLocalFile() }
                }
            }
            Spacer(Modifier.height(10.dp))
        }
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
            .clip(RoundedCornerShape(CloudyCorners.Small))
            .clickable(onClick = onClick)
            .padding(horizontal = 8.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, contentDescription = null, tint = color, modifier = Modifier.size(20.dp))
        Spacer(Modifier.width(12.dp))
        Text(
            text = label,
            fontSize = 14.5.sp,
            color = color,
            fontWeight = FontWeight.Medium,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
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
                    fontSize = 13.5.sp,
                    fontWeight = FontWeight.Bold,
                    color = c.inkPrimary,
                )
                TextButton(onClick = onToggleSelectAll, enabled = totalVisibleCount > 0) {
                    Text(if (allSelected) "取消全选" else "全选当前结果", color = c.accent, fontSize = 12.5.sp)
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
        Text(label, fontSize = 12.5.sp, fontWeight = FontWeight.SemiBold, color = fg)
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
            Text("导出歌单「$playlistName」", fontSize = 16.sp, fontWeight = FontWeight.Bold, color = c.inkPrimary)

            Text("导出范围", fontSize = 13.sp, color = c.inkSecondary)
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
            Text("导出为文件（使用系统文件选择器保存）", fontSize = 13.sp, color = c.inkSecondary)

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
        Text(label, fontSize = 12.5.sp, color = if (selected) c.accentOnSolid else c.inkPrimary)
    }
}
