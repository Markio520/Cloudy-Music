package com.markio520.cloudymusic.ui.screens

import androidx.compose.ui.text.AnnotatedString
import com.markio520.cloudymusic.model.UNKNOWN_ARTIST
import com.markio520.cloudymusic.model.isUnknownArtist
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
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.PageTopBar
import com.markio520.cloudymusic.ui.components.PlainIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import kotlinx.coroutines.CancellationException
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import com.markio520.cloudymusic.ui.rememberLoaded
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.ImportTrackRecord
import com.markio520.cloudymusic.model.ImportTrackStatus
import com.markio520.cloudymusic.model.PlaylistImportRecord
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/**
 * B03 歌单导入管理页：
 * - 展示导入来源与四类状态统计（匹配成功 / 待匹配 / 重复 / 失败）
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
    onRematchOnline: (() -> Unit)? = null,
    searchOnline: (suspend (String) -> List<TrackItem>)? = null,
    playlistTracks: List<TrackItem> = libraryTracks,
) {
    val c = CloudyTheme.colors
    var selectedFilter by rememberSaveable(record?.playlistId) { mutableStateOf<ImportTrackStatus?>(null) }
    var editingItem by remember { mutableStateOf<ImportTrackRecord?>(null) }
    val trackByKey = remember(playlistTracks) { playlistTracks.associateBy { it.identityKey } }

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
            PageTopBar(onBack) {
                if (record != null) {
                    PlainIconButton(icon = CloudyIcons.UploadFile, contentDescription = "重新导入", onClick = onReimport)
                }
            }
            PageTitle("导入管理", subtitle = playlistName.ifBlank { "歌单" })

            if (record == null) {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(bottom = bottomContentPadding),
                    contentAlignment = Alignment.Center,
                ) {
                    EmptyStateView(
                        icon = CloudyIcons.UploadFile,
                        title = "暂无导入记录",
                        actionLabel = "导入歌单文件",
                        onAction = onReimport,
                    )
                }
            } else {
                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(
                        start = 20.dp,
                        end = 20.dp,
                        top = 12.dp,
                        bottom = bottomContentPadding + 24.dp,
                    ),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    item(key = "import_summary") {
                        ImportActions(
                            record = record,
                            playlistName = playlistName,
                            onRematchPending = onRematchPending,
                            onRematchOnline = onRematchOnline,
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
                                title = "这里还没有歌曲",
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
            searchOnline = searchOnline,
            onDismiss = { editingItem = null },
            onSelectCandidate = { candidate ->
                editingItem = null
                onReplaceMatch(currentEditing.id, candidate)
            },
        )
    }
}

@Composable
private fun ImportActions(
    record: PlaylistImportRecord,
    playlistName: String,
    onRematchPending: () -> Unit,
    onRematchOnline: (() -> Unit)?,
    isMatching: Boolean,
    onStopMatching: () -> Unit,
) {
    val c = CloudyTheme.colors
    val summary = remember(record.sourceName, record.importedAt, playlistName) {
        listOfNotNull(
            record.sourceName.takeIf { it.isNotBlank() && it != playlistName },
            record.importedAt.takeIf { it > 0L }?.let {
                SimpleDateFormat("yyyy年M月d日 HH:mm", Locale.getDefault()).format(Date(it)) + " 导入"
            },
        ).joinToString(" · ")
    }
    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
        if (summary.isNotBlank()) {
            Text(summary, style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        if (isMatching || record.pendingCount > 0) {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                if (onRematchOnline != null && !isMatching) {
                    CloudySecondaryButton(label = "联网重配", modifier = Modifier.weight(1f), onClick = onRematchOnline)
                }
                CloudyPrimaryButton(
                    label = if (isMatching) "停止匹配" else if (onRematchOnline != null) "本地重配" else "一键重配",
                    modifier = Modifier.weight(1f),
                    icon = if (isMatching) CloudyIcons.Close else CloudyIcons.Refresh,
                    onClick = if (isMatching) onStopMatching else onRematchPending,
                )
            }
        }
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
                    append(item.rawArtist.takeUnless { it.isUnknownArtist() } ?: UNKNOWN_ARTIST)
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
            IconButton(onClick = onToggleLock, modifier = Modifier.size(48.dp)) {
                Icon(
                    imageVector = if (item.locked) CloudyIcons.Lock else CloudyIcons.LockOpen,
                    contentDescription = if (item.locked) "解锁匹配" else "锁定匹配",
                    tint = if (item.locked) c.accent else c.inkMuted,
                    modifier = Modifier.size(18.dp),
                )
            }
        }

        IconButton(onClick = onManualMatch, modifier = Modifier.size(48.dp)) {
            Icon(
                imageVector = CloudyIcons.Search,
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
    searchOnline: (suspend (String) -> List<TrackItem>)?,
    onDismiss: () -> Unit,
    onSelectCandidate: (TrackItem) -> Unit,
) {
    val c = CloudyTheme.colors
    var query by rememberSaveable(item.id, item.rawTitle) { mutableStateOf(item.rawTitle) }
    var searching by remember(item.id, query, searchOnline) { mutableStateOf(false) }
    var online by remember(item.id, query, searchOnline) { mutableStateOf<List<TrackItem>?>(null) }
    var failed by remember(item.id, query, searchOnline) { mutableStateOf(false) }
    if (searchOnline != null && searching) {
        LaunchedEffect(item.id, query, searchOnline) {
            failed = false
            try {
                online = searchOnline(query.trim())
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                failed = true
            } finally {
                searching = false
            }
        }
    }
    val suggested by rememberLoaded(emptyList<TrackItem>(), item, libraryTracks, suggest) { suggest(item) }
    val candidates = remember(query, item.rawTitle, libraryTracks, suggested, online) {
        val q = query.trim()
        val similar = if (q == item.rawTitle.trim()) suggested else emptyList()
        (online.orEmpty().asSequence().take(30) + similar.asSequence() + libraryTracks.asSequence().filter { it.playable }.filter {
            q.isBlank() || it.title.contains(q, ignoreCase = true) ||
                it.artist.contains(q, ignoreCase = true) ||
                it.album.contains(q, ignoreCase = true)
        }).distinctBy { it.identityKey }.take(40).toList()
    }

    CloudyDialog(
        title = "手动匹配曲目",
        subtitle = "${item.rawTitle} · ${item.rawArtist.takeUnless { it.isUnknownArtist() } ?: UNKNOWN_ARTIST}",
        onDismissRequest = onDismiss,
        confirmLabel = "关闭",
        onConfirm = onDismiss,
        dismissLabel = null,
    ) {
        CloudyTextField(
            value = query,
            onValueChange = { query = it },
            placeholder = if (searchOnline == null) "搜索曲库" else "输入歌名或歌手",
            leadingIcon = CloudyIcons.Search,
            modifier = Modifier.fillMaxWidth(),
        )
        Spacer(Modifier.height(10.dp))
        if (searchOnline != null) {
            CloudySecondaryButton(
                label = when {
                    searching -> "正在联网搜索…"
                    failed -> "搜索失败，点击重试"
                    online?.isEmpty() == true -> "无在线结果，重新搜索"
                    else -> "联网搜索"
                },
                enabled = !searching && query.isNotBlank(),
                onClick = { searching = true },
            )
            Spacer(Modifier.height(8.dp))
        }
        if (candidates.isEmpty() && !searching && online == null && !failed) {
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
                                        text = if (candidate.rawSourceJson.isNotBlank()) "在线 · ${candidate.artist}" else candidate.artist,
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
