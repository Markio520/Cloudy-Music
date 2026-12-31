package com.markio520.cloudymusic.ui.components

import androidx.compose.ui.platform.LocalDensity
import androidx.compose.foundation.layout.BoxWithConstraints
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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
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
import com.markio520.cloudymusic.data.ExportFormat
import com.markio520.cloudymusic.data.ExportScope
import com.markio520.cloudymusic.model.TrackItem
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
    showRemoveFromPlaylist: Boolean = false,
    showRemoveFromLibrary: Boolean = false,
    onDismiss: () -> Unit,
    onPlayNext: () -> Unit,
    onAppendToQueue: () -> Unit,
    onToggleFavorite: () -> Unit,
    onAddToPlaylist: () -> Unit,
    onDownload: () -> Unit,
    onShowDetails: () -> Unit,
    onRemoveFromPlaylist: (() -> Unit)? = null,
    onRemoveFromLibrary: (() -> Unit)? = null,
    onOpenArtist: ((String) -> Unit)? = null,
    onOpenAlbum: ((String, String) -> Unit)? = null,
    onShareInfo: ((TrackItem) -> Unit)? = null,
    /** For songs whose source is gone. */
    onFindElsewhere: (() -> Unit)? = null,
    onRemoveFromRecent: (() -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    val canOpenArtist = onOpenArtist != null && track.artist.isNotBlank()
    val canOpenAlbum = onOpenAlbum != null && track.album.isNotBlank()
    val hasRemoveGroup = onRemoveFromRecent != null || (showRemoveFromPlaylist && onRemoveFromPlaylist != null) ||
        (showRemoveFromLibrary && onRemoveFromLibrary != null)

    // Mock 27: header with the red heart, then groups play / collect & share / look up / remove (red, last).
    // Items that open a further step end with「…」.
    CloudySheet(onDismiss = onDismiss, maxHeight = 720.dp) {
        SheetTrackHeader(
            track = track,
            isFavorite = isFavorite,
            onToggleFavorite = { onToggleFavorite(); onDismiss() },
        )
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f, fill = false)
                .verticalScroll(rememberScrollState())
                .padding(start = 16.dp, end = 16.dp, bottom = 16.dp),
        ) {
            MenuCards {
                if (onFindElsewhere != null) CloudyMenuItem("搜索其他来源…", CloudyIcons.Search, onClick = { onDismiss(); onFindElsewhere() })
                CloudyMenuItem("下一首播放", CloudyIcons.PlayNext, onClick = { onPlayNext(); onDismiss() })
                CloudyMenuItem("加入播放队列末尾", CloudyIcons.QueueEnd, onClick = { onAppendToQueue(); onDismiss() })

                CloudyMenuDivider()
                CloudyMenuItem("添加到歌单…", CloudyIcons.PlaylistAdd, onClick = { onDismiss(); onAddToPlaylist() })
                if (!track.isLocal) {
                    CloudyMenuItem(
                        if (isDownloaded) "已下载" else "下载",
                        if (isDownloaded) CloudyIcons.CheckCircle else CloudyIcons.Download,
                        onClick = { onDownload(); onDismiss() },
                    )
                }
                if (onShareInfo != null) {
                    CloudyMenuItem("分享…", CloudyIcons.Share, onClick = { onDismiss(); onShareInfo(track) })
                }

                CloudyMenuDivider()
                if (canOpenAlbum) {
                    CloudyMenuItem("查看专辑", CloudyIcons.Disc, onClick = { onDismiss(); onOpenAlbum?.invoke(track.album, track.artist) })
                }
                if (canOpenArtist) {
                    CloudyMenuItem("查看歌手", CloudyIcons.Mine, onClick = { onDismiss(); onOpenArtist?.invoke(track.artist) })
                }
                CloudyMenuItem("歌曲信息", CloudyIcons.Info, onClick = { onDismiss(); onShowDetails() })

                if (hasRemoveGroup) {
                    CloudyMenuDivider()
                    if (onRemoveFromRecent != null) {
                        CloudyMenuItem("从最近播放移除", CloudyIcons.Trash, isDanger = true, onClick = { onRemoveFromRecent(); onDismiss() })
                    }
                    if (showRemoveFromPlaylist && onRemoveFromPlaylist != null) {
                        CloudyMenuItem("从歌单移除", CloudyIcons.Trash, isDanger = true, onClick = { onRemoveFromPlaylist(); onDismiss() })
                    }
                    if (showRemoveFromLibrary && onRemoveFromLibrary != null) {
                        CloudyMenuItem("从曲库移除（保留文件）", CloudyIcons.Trash, isDanger = true, onClick = { onRemoveFromLibrary(); onDismiss() })
                    }
                }
            }
        }
    }
}

/** Extra bottom room a list needs while [BatchActionBar] floats over it. */
internal val BatchActionBarSpace = 200.dp

/**
 * Reusable batch selection action bar (B01).
 */
@Composable
fun BatchActionBar(
    selectedCount: Int,
    totalVisibleCount: Int,
    onToggleSelectAll: () -> Unit,
    onExit: () -> Unit,
    onPlayNext: (() -> Unit)?,
    onAppendToQueue: (() -> Unit)?,
    onAddToPlaylist: (() -> Unit)?,
    onFavorite: (() -> Unit)?,
    modifier: Modifier = Modifier,
    onDownload: (() -> Unit)? = null,
    onRemove: (() -> Unit)? = null,
    removeLabel: String = "移除",
    onMoveToPlaylist: (() -> Unit)? = null,
    allFavorited: Boolean = false,
    onInvert: (() -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    val allSelected = totalVisibleCount > 0 && selectedCount >= totalVisibleCount
    Column(
        modifier = modifier
            .fillMaxWidth()
            // Floats over the list, so it needs its own opaque base and shadow.
            .cssShadow(RoundedCornerShape(CloudyCorners.Pane), CloudyShadows.Glass)
            .clip(RoundedCornerShape(CloudyCorners.Pane))
            .background(c.background)
            .background(c.surface)
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                text = "已选 $selectedCount / $totalVisibleCount 首",
                modifier = Modifier.weight(1f),
                fontSize = CloudyType.Value,
                fontWeight = FontWeight.Bold,
                color = c.inkPrimary,
            )
            BatchSelectionButton(if (allSelected) "取消全选" else "全选", totalVisibleCount > 0, onToggleSelectAll)
            if (onInvert != null && !allSelected && selectedCount > 0) {
                BatchSelectionButton("反选", true, onInvert)
            }
            IconButton(onClick = onExit, modifier = Modifier.size(48.dp)) {
                Icon(CloudyIcons.Close, contentDescription = "退出批量选择", tint = c.inkSecondary, modifier = Modifier.size(18.dp))
            }
        }
        val enabled = selectedCount > 0
        val actions = listOfNotNull(
            onPlayNext?.let { BatchAction("下一首", CloudyIcons.PlayNext, it) },
            onAppendToQueue?.let { BatchAction("加队尾", CloudyIcons.QueueEnd, it) },
            onAddToPlaylist?.let { BatchAction("加歌单", CloudyIcons.Add, it) },
            onMoveToPlaylist?.let { BatchAction("移动到歌单", CloudyIcons.PlaylistAdd, it) },
            onFavorite?.let {
                BatchAction(if (allFavorited) "取消喜欢" else "喜欢", if (allFavorited) CloudyIcons.HeartFilled else CloudyIcons.Heart, it)
            },
            onDownload?.let { BatchAction("下载", CloudyIcons.Download, it) },
            onRemove?.let { BatchAction(removeLabel, CloudyIcons.Trash, it, danger = true) },
        )
        // Every action stays visible: one row of equal cells, four to a row when there are more
        // than six or the screen is too narrow for the labels.
        BoxWithConstraints(Modifier.fillMaxWidth()) {
            val cell = 50.dp * LocalDensity.current.fontScale
            val perRow = if (actions.size <= 6 && maxWidth >= cell * actions.size) actions.size.coerceAtLeast(1) else 4
            // With 移动到歌单 (a playlist's own page) the card is two set rows, and removal sits at the
            // far end of the second, an empty cell apart from the rest.
            val rows: List<List<BatchAction?>> = if (onMoveToPlaylist != null) {
                val (second, first) = actions.partition { it.danger || it.label in SecondRowLabels }
                val remove = second.firstOrNull { it.danger }
                val lists = second.filterNot { it.danger }
                listOf(first, lists + List((3 - lists.size).coerceAtLeast(0)) { null } + remove)
            } else actions.chunked(perRow)
            val columns = if (onMoveToPlaylist != null) 4 else perRow
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                rows.forEach { row ->
                    Row(Modifier.fillMaxWidth()) {
                        row.forEach { if (it != null) BatchCell(it, enabled, Modifier.weight(1f)) else Spacer(Modifier.weight(1f)) }
                        repeat(columns - row.size) { Spacer(Modifier.weight(1f)) }
                    }
                }
            }
        }
    }
}

private val SecondRowLabels = setOf("加歌单", "移动到歌单")

private class BatchAction(val label: String, val icon: ImageVector, val onClick: () -> Unit, val danger: Boolean = false)

@Composable
internal fun BatchSelectionButton(label: String, enabled: Boolean, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Box(
        modifier = Modifier
            .widthIn(min = 48.dp)
            .heightIn(min = 48.dp)
            .clip(CircleShape)
            .clickable(enabled = enabled, role = androidx.compose.ui.semantics.Role.Button, onClick = onClick)
            .padding(horizontal = 4.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(label, color = if (enabled) c.accentInk else c.inkMuted, fontSize = CloudyType.Secondary)
    }
}

@Composable
private fun BatchCell(action: BatchAction, enabled: Boolean, modifier: Modifier) {
    val c = CloudyTheme.colors
    val ink = when {
        !enabled -> c.inkMuted
        action.danger -> c.dangerInk
        else -> c.inkPrimary
    }
    Column(
        modifier = modifier
            .heightIn(min = 52.dp)
            .clip(RoundedCornerShape(12.dp))
            .clickable(enabled = enabled, role = androidx.compose.ui.semantics.Role.Button, onClick = action.onClick)
            .padding(vertical = 4.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(4.dp, Alignment.CenterVertically),
    ) {
        Icon(action.icon, contentDescription = null, tint = ink, modifier = Modifier.size(20.dp))
        Text(action.label, fontSize = CloudyType.Small, color = ink, textAlign = androidx.compose.ui.text.style.TextAlign.Center, maxLines = 2)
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

    CloudySheet(onDismiss = onDismiss) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 10.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text("导出歌单「$playlistName」", Modifier.padding(start = 4.dp), fontSize = CloudyType.DialogTitle, fontWeight = FontWeight.Bold, color = c.inkPrimary)

            Text("导出范围", Modifier.padding(start = 4.dp), fontSize = CloudyType.Secondary, color = c.inkSecondary)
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

            Text("导出为文件", Modifier.padding(start = 4.dp), fontSize = CloudyType.Secondary, color = c.inkSecondary)
            MenuCards {
                ExportFormat.entries.forEach { fmt ->
                    CloudyMenuItem("导出为 ${fmt.label} 文件 (.${fmt.extension})", CloudyIcons.Download, onClick = {
                        onDismiss()
                        onExportFile(fmt, scope)
                    })
                }
                CloudyMenuDivider()
                CloudyMenuItem("分享歌单文件（CSV）", CloudyIcons.Share, onClick = { onDismiss(); onShare(scope) })
                CloudyMenuItem("复制完整歌单为 M3U8 文本", CloudyIcons.Copy, onClick = {
                    onDismiss()
                    onCopyM3u8Text()
                })
            }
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
