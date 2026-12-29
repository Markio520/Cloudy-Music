package com.markio520.cloudymusic.ui.screens

import androidx.compose.ui.text.AnnotatedString
import com.markio520.cloudymusic.ui.components.ArtistLine
import com.markio520.cloudymusic.ui.components.SongTitleLine
import com.markio520.cloudymusic.ui.components.BadgePlacement
import com.markio520.cloudymusic.ui.components.CloudyIcons
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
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
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import com.markio520.cloudymusic.ui.icons.Icons
import com.markio520.cloudymusic.ui.icons.rounded.FindReplace
import com.markio520.cloudymusic.ui.icons.rounded.Lock
import com.markio520.cloudymusic.ui.icons.rounded.LockOpen
import com.markio520.cloudymusic.ui.icons.rounded.UploadFile
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import com.markio520.cloudymusic.ui.rememberLoaded
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.ImportTrackRecord
import com.markio520.cloudymusic.model.ImportTrackStatus
import com.markio520.cloudymusic.model.PlaylistImportRecord
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.QualityBadge
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/**
 * B03 歌单导入管理页：
 * - 展示导入来源、格式与四类状态统计（匹配成功 / 待匹配 / 重复 / 失败）
 * - 支持按状态筛选导入条目
 * - 支持单条手动搜索候选并替换匹配
 * - 支持锁定 / 解锁已确认匹配（重新导入时受保护不覆盖）
 * - 支持一键重新匹配未完成条目与重新导入入口
 */
@Composable
fun PlaylistImportManageScreen(
    playlistName: String,
    record: PlaylistImportRecord?,
    libraryTracks: List<TrackItem>,
    bottomContentPadding: Dp,
    onBack: () -> Unit,
    onReplaceMatch: (recordItemId: String, candidate: TrackItem) -> Unit,
    onToggleLock: (recordItemId: String) -> Unit,
    onRematchPending: () -> Unit,
    isMatching: Boolean,
    onStopMatching: () -> Unit,
    onReimport: () -> Unit,
    /** Songs a row may stand for, the most similar first. */
    suggest: suspend (ImportTrackRecord) -> List<TrackItem>,
) {
    val c = CloudyTheme.colors
    var selectedFilter by rememberSaveable(record?.playlistId) { mutableStateOf<ImportTrackStatus?>(null) }
    var editingItem by remember { mutableStateOf<ImportTrackRecord?>(null) }
    val trackByKey = remember(libraryTracks) { libraryTracks.associateBy { it.identityKey } }

    val filteredItems = remember(record, selectedFilter) {
        val all = record?.items.orEmpty()
        if (selectedFilter == null) all else all.filter { it.status == selectedFilter }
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
            // 顶部导航栏
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CircularIconButton(
                    icon = CloudyIcons.Back,
                    contentDescription = "返回",
                    onClick = onBack,
                )
                Spacer(Modifier.width(12.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = "导入管理",
                        style = MaterialTheme.typography.titleLarge,
                        color = c.inkPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = playlistName.ifBlank { "歌单" },
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                CloudySecondaryButton(
                    label = "重新导入",
                    icon = Icons.Rounded.UploadFile,
                    onClick = onReimport,
                )
            }

            if (record == null) {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(bottom = bottomContentPadding),
                    contentAlignment = Alignment.Center,
                ) {
                    EmptyStateView(
                        icon = Icons.Rounded.UploadFile,
                        title = "暂无导入记录",
                        actionLabel = "导入歌单文件",
                        onAction = onReimport,
                    )
                }
            } else {
                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(
                        start = 16.dp,
                        end = 16.dp,
                        top = 4.dp,
                        bottom = bottomContentPadding + 24.dp,
                    ),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    // 导入摘要卡片
                    item(key = "import_summary") {
                        ImportSummaryCard(
                            record = record,
                            selectedFilter = selectedFilter,
                            onSelectFilter = { status ->
                                selectedFilter = if (selectedFilter == status) null else status
                            },
                            onRematchPending = onRematchPending,
                            isMatching = isMatching,
                            onStopMatching = onStopMatching,
                        )
                    }

                    // 状态筛选栏
                    item(key = "import_filters") {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .horizontalScroll(rememberScrollState()),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            FilterPill(
                                label = "全部 (${record.items.size})",
                                selected = selectedFilter == null,
                                onClick = { selectedFilter = null },
                            )
                            FilterPill(
                                label = "匹配成功 (${record.matchedCount})",
                                selected = selectedFilter == ImportTrackStatus.MATCHED,
                                onClick = { selectedFilter = ImportTrackStatus.MATCHED },
                            )
                            FilterPill(
                                label = "待匹配 (${record.pendingCount})",
                                selected = selectedFilter == ImportTrackStatus.PENDING,
                                onClick = { selectedFilter = ImportTrackStatus.PENDING },
                            )
                            FilterPill(
                                label = "重复 (${record.duplicateCount})",
                                selected = selectedFilter == ImportTrackStatus.DUPLICATE,
                                onClick = { selectedFilter = ImportTrackStatus.DUPLICATE },
                            )
                            FilterPill(
                                label = "失败 (${record.failedCount})",
                                selected = selectedFilter == ImportTrackStatus.FAILED,
                                onClick = { selectedFilter = ImportTrackStatus.FAILED },
                            )
                        }
                    }

                    if (filteredItems.isEmpty()) {
                        item(key = "import_empty_filter") {
                            EmptyStateView(
                                icon = CloudyIcons.Search,
                                title = "当前状态下无条目",
                                actionLabel = "查看全部",
                                onAction = { selectedFilter = null },
                            )
                        }
                    } else {
                        items(
                            items = filteredItems,
                            key = { it.id },
                        ) { item ->
                            val matchedTrack = item.matchedIdentityKey?.let { trackByKey[it] }
                            ImportRecordItemRow(
                                item = item,
                                matchedTrack = matchedTrack,
                                onToggleLock = { onToggleLock(item.id) },
                                onManualMatch = { editingItem = item },
                            )
                        }
                    }
                }
            }
        }
    }

    // 手动搜索候选并替换匹配弹窗
    val currentEditing = editingItem
    if (currentEditing != null) {
        ManualMatchCandidateDialog(
            item = currentEditing,
            libraryTracks = libraryTracks,
            suggest = suggest,
            onDismiss = { editingItem = null },
            onSelectCandidate = { candidate ->
                editingItem = null
                onReplaceMatch(currentEditing.id, candidate)
            },
        )
    }
}

@Composable
private fun ImportSummaryCard(
    record: PlaylistImportRecord,
    selectedFilter: ImportTrackStatus?,
    onSelectFilter: (ImportTrackStatus) -> Unit,
    onRematchPending: () -> Unit,
    isMatching: Boolean,
    onStopMatching: () -> Unit,
) {
    val c = CloudyTheme.colors
    val timeText = remember(record.importedAt) {
        if (record.importedAt > 0L) {
            SimpleDateFormat("yyyy-MM-dd HH:mm", Locale.getDefault()).format(Date(record.importedAt))
        } else {
            "未知时间"
        }
    }

    GlassCard(
        modifier = Modifier.fillMaxWidth(),
        cornerRadius = CloudyCorners.Pane,
        padding = 16.dp,
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = record.sourceName.ifBlank { "导入来源" },
                    style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                    color = c.inkPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Spacer(Modifier.height(2.dp))
                Text(
                    text = "${record.format.uppercase().ifBlank { "TEXT" }} · 共 ${record.totalRawRows} 行 · $timeText",
                    style = MaterialTheme.typography.bodyMedium,
                    color = c.inkSecondary,
                )
            }
        }

        Spacer(Modifier.height(14.dp))

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            StatTile(
                label = "匹配成功",
                count = record.matchedCount,
                color = c.emerald,
                selected = selectedFilter == ImportTrackStatus.MATCHED,
                onClick = { onSelectFilter(ImportTrackStatus.MATCHED) },
                modifier = Modifier.weight(1f),
            )
            StatTile(
                label = "待匹配",
                count = record.pendingCount,
                color = c.warn,
                selected = selectedFilter == ImportTrackStatus.PENDING,
                onClick = { onSelectFilter(ImportTrackStatus.PENDING) },
                modifier = Modifier.weight(1f),
            )
            StatTile(
                label = "重复",
                count = record.duplicateCount,
                color = c.inkSecondary,
                selected = selectedFilter == ImportTrackStatus.DUPLICATE,
                onClick = { onSelectFilter(ImportTrackStatus.DUPLICATE) },
                modifier = Modifier.weight(1f),
            )
            StatTile(
                label = "失败",
                count = record.failedCount,
                color = c.danger,
                selected = selectedFilter == ImportTrackStatus.FAILED,
                onClick = { onSelectFilter(ImportTrackStatus.FAILED) },
                modifier = Modifier.weight(1f),
            )
        }

        Spacer(Modifier.height(14.dp))

        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Spacer(Modifier.weight(1f))
            CloudyPrimaryButton(
                label = if (isMatching) "停止匹配" else "一键重配",
                icon = if (isMatching) CloudyIcons.Close else CloudyIcons.Refresh,
                enabled = isMatching || record.pendingCount > 0,
                onClick = if (isMatching) onStopMatching else onRematchPending,
            )
        }
    }
}

@Composable
private fun StatTile(
    label: String,
    count: Int,
    color: Color,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val shape = RoundedCornerShape(CloudyCorners.Card)
    Column(
        modifier = modifier
            .clip(shape)
            .background(if (selected) color.copy(alpha = 0.16f) else c.surfaceElevated)
            .border(1.dp, if (selected) color.copy(alpha = 0.55f) else c.hairline, shape)
            .clickable(onClick = onClick)
            .padding(vertical = 10.dp, horizontal = 6.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text(
            text = count.toString(),
            fontSize = 18.sp,
            fontWeight = FontWeight.Bold,
            color = color,
        )
        Spacer(Modifier.height(2.dp))
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall,
            color = c.inkSecondary,
            maxLines = 1,
        )
    }
}

@Composable
private fun FilterPill(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    Box(
        modifier = Modifier
            .clip(CircleShape)
            .background(if (selected) c.accent else c.surface)
            .border(1.dp, if (selected) c.accent else c.hairline, CircleShape)
            .clickable(onClick = onClick)
            .padding(horizontal = 12.dp, vertical = 6.dp),
    ) {
        Text(
            text = label,
            fontSize = 12.sp,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
            color = if (selected) c.accentOnSolid else c.inkSecondary,
            maxLines = 1,
        )
    }
}

@Composable
private fun ImportRecordItemRow(
    item: ImportTrackRecord,
    matchedTrack: TrackItem?,
    onToggleLock: () -> Unit,
    onManualMatch: () -> Unit,
) {
    val c = CloudyTheme.colors
    val statusColor = when (item.status) {
        ImportTrackStatus.MATCHED -> c.emerald
        ImportTrackStatus.PENDING -> c.warn
        ImportTrackStatus.DUPLICATE -> c.inkSecondary
        ImportTrackStatus.FAILED -> c.danger
    }
    val shape = RoundedCornerShape(CloudyCorners.Card)

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(c.surface)
            .border(1.dp, c.hairline, shape)
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = item.rawTitle.ifBlank { "未命名曲目" },
                    style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.SemiBold),
                    color = c.inkPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false),
                )
                Box(
                    modifier = Modifier
                        .clip(RoundedCornerShape(6.dp))
                        .background(statusColor.copy(alpha = 0.14f))
                        .padding(horizontal = 6.dp, vertical = 2.dp),
                ) {
                    Text(
                        text = item.status.label,
                        fontSize = 10.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = statusColor,
                    )
                }
                if (item.locked) {
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(6.dp))
                            .background(c.accentSoft)
                            .padding(horizontal = 6.dp, vertical = 2.dp),
                    ) {
                        Text(
                            text = "已锁定",
                            fontSize = 10.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = c.accentInk,
                        )
                    }
                }
            }
            Spacer(Modifier.height(3.dp))
            Text(
                text = buildString {
                    append(item.rawArtist.ifBlank { "未知艺术家" })
                    if (item.rawAlbum.isNotBlank()) {
                        append(" · ")
                        append(item.rawAlbum)
                    }
                },
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (matchedTrack != null) {
                Spacer(Modifier.height(3.dp))
                Text(
                    text = "已匹配：${matchedTrack.title} - ${matchedTrack.artist}",
                    style = MaterialTheme.typography.labelMedium,
                    color = c.emerald,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }

        if (!item.matchedIdentityKey.isNullOrBlank() || item.locked) {
            IconButton(onClick = onToggleLock, modifier = Modifier.size(36.dp)) {
                Icon(
                    imageVector = if (item.locked) Icons.Rounded.Lock else Icons.Rounded.LockOpen,
                    contentDescription = if (item.locked) "解锁匹配" else "锁定匹配",
                    tint = if (item.locked) c.accent else c.inkMuted,
                    modifier = Modifier.size(18.dp),
                )
            }
        }

        IconButton(onClick = onManualMatch, modifier = Modifier.size(36.dp)) {
            Icon(
                imageVector = Icons.Rounded.FindReplace,
                contentDescription = "手动替换匹配",
                tint = c.inkSecondary,
                modifier = Modifier.size(19.dp),
            )
        }
    }
}

@Composable
private fun ManualMatchCandidateDialog(
    item: ImportTrackRecord,
    libraryTracks: List<TrackItem>,
    suggest: suspend (ImportTrackRecord) -> List<TrackItem>,
    onDismiss: () -> Unit,
    onSelectCandidate: (TrackItem) -> Unit,
) {
    val c = CloudyTheme.colors
    var query by rememberSaveable(item.id, item.rawTitle) { mutableStateOf(item.rawTitle) }
    val suggested by rememberLoaded(emptyList<TrackItem>(), item, libraryTracks, suggest) { suggest(item) }
    val candidates = remember(query, item.rawTitle, libraryTracks, suggested) {
        val q = query.trim()
        val similar = if (q == item.rawTitle.trim()) suggested else emptyList()
        (similar.asSequence() + libraryTracks.asSequence().filter { it.playable }.filter {
            q.isBlank() || it.title.contains(q, ignoreCase = true) ||
                it.artist.contains(q, ignoreCase = true) ||
                it.album.contains(q, ignoreCase = true)
        }).distinctBy { it.identityKey }.take(40).toList()
    }

    CloudyDialog(
        title = "手动匹配曲目",
        subtitle = "原始条目：${item.rawTitle} · ${item.rawArtist.ifBlank { "未知艺术家" }}",
        onDismissRequest = onDismiss,
        confirmLabel = "关闭",
        onConfirm = onDismiss,
        dismissLabel = null,
    ) {
        CloudyTextField(
            value = query,
            onValueChange = { query = it },
            placeholder = "搜索曲库",
            leadingIcon = CloudyIcons.Search,
            modifier = Modifier.fillMaxWidth(),
        )
        Spacer(Modifier.height(10.dp))
        if (candidates.isEmpty()) {
            Text(
                text = "未找到",
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
                modifier = Modifier.padding(vertical = 12.dp),
            )
        } else {
            LazyColumn(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(max = 280.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                items(candidates, key = { it.identityKey }) { candidate ->
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(CloudyCorners.Small))
                            .background(c.surfaceElevated)
                            .clickable { onSelectCandidate(candidate) }
                            .padding(horizontal = 10.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        CoverArt(
                            coverUri = candidate.coverUri,
                            size = 38.dp,
                            cornerRadius = 8.dp,
                            seed = candidate.title + candidate.artist,
                        )
                        Spacer(Modifier.width(10.dp))
                        Box(modifier = Modifier.weight(1f)) {
                            val titleStyle = MaterialTheme.typography.titleMedium.copy(color = c.inkPrimary)
                            BadgePlacement(candidate.title, titleStyle, candidate.qualityBadge) { titleBadge, artistBadge ->
                                SongTitleLine(AnnotatedString(candidate.title), titleStyle, titleBadge)
                                ArtistLine(artistBadge) { modifier ->
                                    Text(
                                        text = candidate.artist,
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
            }
        }
    }
}
