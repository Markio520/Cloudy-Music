package com.markio520.cloudymusic.ui.screens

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
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.automirrored.rounded.TrendingUp
import androidx.compose.material.icons.automirrored.rounded.PlaylistAdd
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.Album
import androidx.compose.material.icons.rounded.AutoAwesome
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Download
import androidx.compose.material.icons.rounded.Edit
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material.icons.rounded.Folder
import androidx.compose.material.icons.rounded.GraphicEq
import androidx.compose.material.icons.rounded.History
import androidx.compose.material.icons.rounded.HourglassEmpty
import androidx.compose.material.icons.rounded.LibraryAdd
import androidx.compose.material.icons.rounded.MusicNote
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Repeat
import androidx.compose.material.icons.rounded.SaveAlt
import androidx.compose.material.icons.rounded.Shuffle
import androidx.compose.material.icons.rounded.StarOutline
import androidx.compose.material.icons.rounded.TrendingUp
import androidx.compose.material.icons.rounded.Tune
import androidx.compose.material.icons.rounded.Verified
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.markio520.cloudymusic.data.discovery.AlbumDetailModel
import com.markio520.cloudymusic.data.discovery.ArtistDetailModel
import com.markio520.cloudymusic.data.discovery.AutoSmartPlaylistType
import com.markio520.cloudymusic.data.discovery.CustomSmartPlaylist
import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine
import com.markio520.cloudymusic.data.discovery.SmartMatchMode
import com.markio520.cloudymusic.data.discovery.SmartRule
import com.markio520.cloudymusic.data.discovery.SmartRuleField
import com.markio520.cloudymusic.data.discovery.SmartSortBy
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.AlbumGalleryCard
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.IndexedTrackRow
import com.markio520.cloudymusic.ui.components.QualityBadge
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.components.formatDuration
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.rounded.MoreHoriz
import androidx.compose.material.icons.rounded.Person
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalDensity
import coil.compose.AsyncImage
import com.markio520.cloudymusic.ui.components.BarIconButton
import com.markio520.cloudymusic.ui.components.BlurredCoverBackdrop
import com.markio520.cloudymusic.ui.components.CloudyDropdownMenu
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.DetailHeader
import com.markio520.cloudymusic.ui.components.DetailTopBar
import com.markio520.cloudymusic.ui.components.DetailTopBarHeight
import com.markio520.cloudymusic.ui.components.PlayAllBar
import com.markio520.cloudymusic.ui.components.formatTotalLength
import com.markio520.cloudymusic.ui.components.listBadge
import com.markio520.cloudymusic.ui.components.rememberCollapsedTitle
import com.markio520.cloudymusic.ui.theme.CloudyType
import java.util.UUID

// ============================================================================
// 1. SmartPlaylistsHubScreen (I01 + I02)
// ============================================================================

@Composable
fun SmartPlaylistsHubScreen(
    context: DiscoveryContext,
    customPlaylists: List<CustomSmartPlaylist>,
    onBack: () -> Unit,
    onOpenAutoPlaylist: (AutoSmartPlaylistType) -> Unit,
    onOpenCustomPlaylist: (CustomSmartPlaylist) -> Unit,
    onSaveCustomPlaylist: (CustomSmartPlaylist) -> Unit,
    onDeleteCustomPlaylist: (String) -> Unit,
    onSaveAsRegularPlaylist: (name: String, tracks: List<TrackItem>) -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val autoResolved by androidx.compose.runtime.produceState<Map<AutoSmartPlaylistType, List<TrackItem>>>(emptyMap(), context) {
        value = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.Default) {
            SmartDiscoveryEngine.resolveAllAutoSmartPlaylists(context, Int.MAX_VALUE)
        }
    }
    var editingPlaylist by remember { mutableStateOf<CustomSmartPlaylist?>(null) }
    var showCreateDialog by remember { mutableStateOf(false) }

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding(),
            contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 110.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            // Top Bar
            item(key = "header") {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    CircularIconButton(
                        icon = Icons.AutoMirrored.Rounded.ArrowBack,
                        contentDescription = "返回",
                        onClick = onBack,
                    )
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = "智能歌单",
                            style = MaterialTheme.typography.headlineMedium,
                            color = c.inkPrimary,
                        )
                        Text(
                            text = "纯本地离线实时计算，随曲库变化自动更新",
                            style = MaterialTheme.typography.labelMedium,
                            color = c.inkSecondary,
                        )
                    }
                    Surface(
                        modifier = Modifier
                            .clip(CircleShape)
                            .clickable {
                                editingPlaylist = null
                                showCreateDialog = true
                            },
                        color = c.accent,
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 13.dp, vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            Icon(
                                imageVector = Icons.Rounded.Add,
                                contentDescription = null,
                                tint = c.accentOnSolid,
                                modifier = Modifier.size(16.dp),
                            )
                            Text(
                                text = "新建规则",
                                style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
                                color = c.accentOnSolid,
                            )
                        }
                    }
                }
            }

            // Section 1: Automatic Smart Collections (12 types)
            item(key = "auto_section_header") {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(top = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Icon(
                            imageVector = Icons.Rounded.AutoAwesome,
                            contentDescription = null,
                            tint = c.accent,
                            modifier = Modifier.size(18.dp),
                        )
                        Text(
                            text = "自动智能集合",
                            style = MaterialTheme.typography.titleLarge,
                            color = c.inkPrimary,
                        )
                    }
                    Text(
                        text = "${AutoSmartPlaylistType.entries.size} 项内置",
                        style = MaterialTheme.typography.labelMedium,
                        color = c.inkMuted,
                    )
                }
            }

            val autoPairs = AutoSmartPlaylistType.entries.chunked(2)
            items(autoPairs, key = { pair -> pair.joinToString("_") { it.id } }) { pair ->
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    pair.forEach { type ->
                        val count = autoResolved[type]?.size ?: 0
                        AutoSmartPlaylistCard(
                            type = type,
                            trackCount = count,
                            onClick = { onOpenAutoPlaylist(type) },
                            modifier = Modifier.weight(1f),
                        )
                    }
                    if (pair.size == 1) {
                        Spacer(Modifier.weight(1f))
                    }
                }
            }

            // Section 2: Custom Smart Playlists
            item(key = "custom_section_header") {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(top = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Icon(
                            imageVector = Icons.Rounded.Tune,
                            contentDescription = null,
                            tint = c.accent,
                            modifier = Modifier.size(18.dp),
                        )
                        Text(
                            text = "我的自定义智能歌单",
                            style = MaterialTheme.typography.titleLarge,
                            color = c.inkPrimary,
                        )
                    }
                    Text(
                        text = "${customPlaylists.size} 个",
                        style = MaterialTheme.typography.labelMedium,
                        color = c.inkMuted,
                    )
                }
            }

            if (customPlaylists.isEmpty()) {
                item(key = "custom_empty") {
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                        EmptyStateView(
                            icon = Icons.Rounded.Tune,
                            title = "还没有自定义智能歌单",
                            subtitle = "按歌手、音质、入库时间、播放次数或关键词自由组合条件，实时筛选专属合集。",
                            actionLabel = "立即创建",
                            onAction = {
                                editingPlaylist = null
                                showCreateDialog = true
                            },
                        )
                    }
                }
            } else {
                items(customPlaylists, key = { it.id }) { custom ->
                    val matchedTracks by androidx.compose.runtime.produceState<List<TrackItem>>(emptyList(), custom, context) {
                        value = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.Default) {
                            SmartDiscoveryEngine.evaluateCustomSmartPlaylist(custom, context)
                        }
                    }
                    CustomSmartPlaylistRowCard(
                        playlist = custom,
                        matchedCount = matchedTracks.size,
                        onOpen = { onOpenCustomPlaylist(custom) },
                        onEdit = {
                            editingPlaylist = custom
                            showCreateDialog = true
                        },
                        onSaveAsRegular = {
                            onSaveAsRegularPlaylist(custom.name, matchedTracks)
                        },
                        onDelete = { onDeleteCustomPlaylist(custom.id) },
                    )
                }
            }
        }
    }

    if (showCreateDialog) {
        CustomSmartPlaylistEditorDialog(
            initial = editingPlaylist,
            context = context,
            onDismiss = { showCreateDialog = false },
            onConfirm = { saved ->
                onSaveCustomPlaylist(saved)
                showCreateDialog = false
            },
            onSaveAsRegularPlaylist = { name, tracks ->
                onSaveAsRegularPlaylist(name, tracks)
                showCreateDialog = false
            },
        )
    }
}

@Composable
private fun AutoSmartPlaylistCard(
    type: AutoSmartPlaylistType,
    trackCount: Int,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val tileTint = when (type) {
        AutoSmartPlaylistType.RECENT_ADDED,
        AutoSmartPlaylistType.LOCAL,
        AutoSmartPlaylistType.DOWNLOADED,
        -> c.tileBlue
        AutoSmartPlaylistType.LOSSLESS,
        AutoSmartPlaylistType.HI_RES,
        AutoSmartPlaylistType.TODAY_RECOMMEND,
        -> c.tileGreen
        AutoSmartPlaylistType.RECENT_FAVORITED,
        AutoSmartPlaylistType.RECENT_REPEATED,
        AutoSmartPlaylistType.MOST_PLAYED,
        -> c.accentSoft
        else -> c.tileViolet
    }
    GlassCard(
        modifier = modifier,
        cornerRadius = CloudyCorners.Card,
        padding = 13.dp,
        onClick = onClick,
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Box(
                modifier = Modifier
                    .size(34.dp)
                    .clip(RoundedCornerShape(10.dp))
                    .background(tileTint),
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    imageVector = autoSmartPlaylistIcon(type),
                    contentDescription = null,
                    tint = c.accent,
                    modifier = Modifier.size(18.dp),
                )
            }
            QualityBadge(label = type.badgeText)
        }
        Spacer(Modifier.height(10.dp))
        Text(
            text = type.title,
            style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
            color = c.inkPrimary,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Spacer(Modifier.height(2.dp))
        Text(
            text = type.subtitle,
            style = MaterialTheme.typography.labelMedium.copy(fontSize = CloudyType.Small),
            color = c.inkSecondary,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Spacer(Modifier.height(8.dp))
        Text(
            text = "$trackCount 首歌曲",
            style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
            color = if (trackCount > 0) c.accent else c.inkMuted,
        )
    }
}

@Composable
private fun CustomSmartPlaylistRowCard(
    playlist: CustomSmartPlaylist,
    matchedCount: Int,
    onOpen: () -> Unit,
    onEdit: () -> Unit,
    onSaveAsRegular: () -> Unit,
    onDelete: () -> Unit,
) {
    val c = CloudyTheme.colors
    GlassCard(
        cornerRadius = CloudyCorners.Card,
        padding = 14.dp,
        onClick = onOpen,
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(
                modifier = Modifier
                    .size(44.dp)
                    .clip(RoundedCornerShape(12.dp))
                    .background(c.accentSoft),
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    imageVector = Icons.Rounded.AutoAwesome,
                    contentDescription = null,
                    tint = c.accent,
                    modifier = Modifier.size(22.dp),
                )
            }
            Spacer(Modifier.width(12.dp))
            Column(modifier = Modifier.weight(1f)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Text(
                        text = playlist.name,
                        style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                        color = c.inkPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                    QualityBadge(label = "智能集合")
                }
                Spacer(Modifier.height(3.dp))
                Text(
                    text = "${playlist.matchMode.label} · ${playlist.rules.size} 条条件 · $matchedCount 首匹配",
                    style = MaterialTheme.typography.labelMedium,
                    color = c.inkSecondary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            IconButton(onClick = onSaveAsRegular, modifier = Modifier.size(34.dp)) {
                Icon(
                    imageVector = Icons.Rounded.SaveAlt,
                    contentDescription = "保存为普通歌单",
                    tint = c.inkSecondary,
                    modifier = Modifier.size(18.dp),
                )
            }
            IconButton(onClick = onEdit, modifier = Modifier.size(34.dp)) {
                Icon(
                    imageVector = Icons.Rounded.Edit,
                    contentDescription = "编辑规则",
                    tint = c.inkSecondary,
                    modifier = Modifier.size(18.dp),
                )
            }
            IconButton(onClick = onDelete, modifier = Modifier.size(34.dp)) {
                Icon(
                    imageVector = Icons.Rounded.DeleteOutline,
                    contentDescription = "删除智能歌单",
                    tint = c.danger,
                    modifier = Modifier.size(18.dp),
                )
            }
        }
    }
}

@Composable
private fun CustomSmartPlaylistEditorDialog(
    initial: CustomSmartPlaylist?,
    context: DiscoveryContext,
    onDismiss: () -> Unit,
    onConfirm: (CustomSmartPlaylist) -> Unit,
    onSaveAsRegularPlaylist: (name: String, tracks: List<TrackItem>) -> Unit,
) {
    val c = CloudyTheme.colors
    var name by remember(initial) { mutableStateOf(initial?.name.orEmpty()) }
    var matchMode by remember(initial) { mutableStateOf(initial?.matchMode ?: SmartMatchMode.ALL) }
    var sortBy by remember(initial) { mutableStateOf(initial?.sortBy ?: SmartSortBy.ADDED_DESC) }
    var maxCount by remember(initial) { mutableIntStateOf(initial?.maxCount ?: 100) }
    val rules = remember(initial) {
        mutableStateListOf<SmartRule>().apply {
            if (initial != null && initial.rules.isNotEmpty()) {
                addAll(initial.rules)
            } else {
                add(SmartRule(SmartRuleField.FORMAT_QUALITY, "SQ"))
            }
        }
    }

    val draftPlaylist = CustomSmartPlaylist(
        id = remember(initial) { initial?.id ?: "smart:" + UUID.randomUUID() },
        name = name.trim().ifBlank { "未命名智能歌单" },
        matchMode = matchMode,
        rules = rules.toList(),
        sortBy = sortBy,
        maxCount = maxCount,
        createdAtMs = initial?.createdAtMs ?: context.nowMs,
    )
    val previewTracks = androidx.compose.runtime.key(draftPlaylist, context) {
        androidx.compose.runtime.produceState<List<TrackItem>>(emptyList()) {
            kotlinx.coroutines.delay(100)
            value = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.Default) {
                SmartDiscoveryEngine.evaluateCustomSmartPlaylist(draftPlaylist, context)
            }
        }.value
    }

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false),
    ) {
        Surface(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp)
                .heightIn(max = 680.dp)
                .clip(RoundedCornerShape(CloudyCorners.Dialog))
                .border(1.dp, c.glassBorder, RoundedCornerShape(CloudyCorners.Dialog)),
            color = c.surfaceElevated,
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(18.dp),
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text(
                        text = if (initial == null) "新建自定义智能歌单" else "编辑自定义智能歌单",
                        style = MaterialTheme.typography.titleLarge,
                        color = c.inkPrimary,
                    )
                    IconButton(onClick = onDismiss, modifier = Modifier.size(32.dp)) {
                        Icon(
                            imageVector = Icons.Rounded.Close,
                            contentDescription = "关闭",
                            tint = c.inkSecondary,
                        )
                    }
                }

                Spacer(Modifier.height(10.dp))

                Column(
                    modifier = Modifier
                        .weight(1f, fill = false)
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    OutlinedTextField(
                        value = name,
                        onValueChange = { name = it },
                        label = { Text("歌单名称") },
                        placeholder = { Text("例如：无损深夜单曲") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )

                    // Match Mode (ALL / ANY)
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text(
                            text = "条件匹配模式",
                            style = MaterialTheme.typography.titleMedium,
                            color = c.inkPrimary,
                        )
                        DesktopSegmentedControl(
                            items = listOf(
                                SmartMatchMode.ALL to "满足全部",
                                SmartMatchMode.ANY to "满足任一",
                            ),
                            selected = matchMode,
                            onSelect = { matchMode = it },
                        )
                    }

                    // Dynamic Rules
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text(
                            text = "筛选条件（${rules.size}）",
                            style = MaterialTheme.typography.titleMedium,
                            color = c.inkPrimary,
                        )
                        TextButton(
                            onClick = { rules.add(SmartRule(SmartRuleField.ARTIST, "")) },
                        ) {
                            Icon(
                                imageVector = Icons.Rounded.Add,
                                contentDescription = null,
                                modifier = Modifier.size(16.dp),
                            )
                            Spacer(Modifier.width(4.dp))
                            Text("添加条件")
                        }
                    }

                    rules.forEachIndexed { idx, rule ->
                        SmartRuleEditorRow(
                            rule = rule,
                            canRemove = rules.size > 1,
                            onUpdate = { updated -> rules[idx] = updated },
                            onRemove = { rules.removeAt(idx) },
                        )
                    }

                    // Sort By
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(
                            text = "排序方式",
                            style = MaterialTheme.typography.titleMedium,
                            color = c.inkPrimary,
                        )
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .horizontalScroll(rememberScrollState()),
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            SmartSortBy.entries.forEach { option ->
                                val active = sortBy == option
                                Surface(
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .border(
                                            1.dp,
                                            if (active) c.accent else c.hairline,
                                            CircleShape,
                                        )
                                        .clickable { sortBy = option },
                                    color = if (active) c.accentSoft else c.surface,
                                ) {
                                    Text(
                                        text = option.label,
                                        style = MaterialTheme.typography.labelMedium,
                                        color = if (active) c.accent else c.inkSecondary,
                                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
                                    )
                                }
                            }
                        }
                    }

                    // Max Count
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(
                            text = "曲目上限",
                            style = MaterialTheme.typography.titleMedium,
                            color = c.inkPrimary,
                        )
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .horizontalScroll(rememberScrollState()),
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            listOf(25, 50, 100, 200, 500).forEach { cap ->
                                val active = maxCount == cap
                                Surface(
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .border(
                                            1.dp,
                                            if (active) c.accent else c.hairline,
                                            CircleShape,
                                        )
                                        .clickable { maxCount = cap },
                                    color = if (active) c.accentSoft else c.surface,
                                ) {
                                    Text(
                                        text = "$cap 首",
                                        style = MaterialTheme.typography.labelMedium,
                                        color = if (active) c.accent else c.inkSecondary,
                                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
                                    )
                                }
                            }
                        }
                    }

                    // Live preview count pill
                    Surface(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(CloudyCorners.Card))
                            .border(1.dp, c.sqBorder, RoundedCornerShape(CloudyCorners.Card)),
                        color = c.accentSoft,
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Text(
                                text = "实时预览结果",
                                style = MaterialTheme.typography.labelMedium,
                                color = c.inkPrimary,
                            )
                            Text(
                                text = "当前匹配 ${previewTracks.size} 首歌曲",
                                style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                                color = c.accent,
                            )
                        }
                    }
                }

                Spacer(Modifier.height(14.dp))
                HorizontalDivider(color = c.hairline)
                Spacer(Modifier.height(12.dp))

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    TextButton(
                        onClick = { onSaveAsRegularPlaylist(draftPlaylist.name, previewTracks) },
                        enabled = previewTracks.isNotEmpty(),
                    ) {
                        Text("存为普通歌单", color = c.inkSecondary)
                    }
                    Spacer(Modifier.weight(1f))
                    TextButton(onClick = onDismiss) {
                        Text("取消", color = c.inkSecondary)
                    }
                    Surface(
                        modifier = Modifier
                            .clip(CircleShape)
                            .clickable { onConfirm(draftPlaylist) },
                        color = c.accent,
                    ) {
                        Text(
                            text = "保存",
                            style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
                            color = c.accentOnSolid,
                            modifier = Modifier.padding(horizontal = 18.dp, vertical = 9.dp),
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun SmartRuleEditorRow(
    rule: SmartRule,
    canRemove: Boolean,
    onUpdate: (SmartRule) -> Unit,
    onRemove: () -> Unit,
) {
    val c = CloudyTheme.colors
    var expanded by remember { mutableStateOf(false) }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(CloudyCorners.Small))
            .background(c.surface)
            .border(1.dp, c.hairline, RoundedCornerShape(CloudyCorners.Small))
            .padding(10.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Box {
                Surface(
                    modifier = Modifier
                        .clip(RoundedCornerShape(8.dp))
                        .border(1.dp, c.hairline, RoundedCornerShape(8.dp))
                        .clickable { expanded = true },
                    color = c.surfaceElevated,
                ) {
                    Text(
                        text = "${rule.field.label} ▾",
                        style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
                        color = c.inkPrimary,
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                    )
                }
                DropdownMenu(
                    expanded = expanded,
                    onDismissRequest = { expanded = false },
                ) {
                    SmartRuleField.entries.forEach { field ->
                        DropdownMenuItem(
                            text = { Text(field.label) },
                            onClick = {
                                onUpdate(rule.copy(field = field))
                                expanded = false
                            },
                        )
                    }
                }
            }
            if (canRemove) {
                IconButton(onClick = onRemove, modifier = Modifier.size(28.dp)) {
                    Icon(
                        imageVector = Icons.Rounded.Close,
                        contentDescription = "删除条件",
                        tint = c.inkMuted,
                        modifier = Modifier.size(16.dp),
                    )
                }
            }
        }
        OutlinedTextField(
            value = rule.value,
            onValueChange = { onUpdate(rule.copy(value = it)) },
            placeholder = { Text(rule.field.hint, fontSize = CloudyType.Secondary) },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
    }
}

// ============================================================================
// 2. SmartPlaylistDetailScreen
// ============================================================================

@Composable
fun SmartPlaylistDetailScreen(
    title: String,
    subtitle: String,
    badgeLabel: String = "智能集合",
    tracks: List<TrackItem>,
    currentTrackId: String?,
    isActuallyPlaying: Boolean,
    favoriteIds: Set<String>,
    onBack: () -> Unit,
    onPlayAll: (List<TrackItem>) -> Unit,
    onShufflePlay: (List<TrackItem>) -> Unit,
    onSaveAsRegularPlaylist: (String, List<TrackItem>) -> Unit,
    onPlayTrack: (TrackItem, List<TrackItem>) -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onPlayNext: ((TrackItem) -> Unit)? = null,
    onAddToPlaylist: ((TrackItem) -> Unit)? = null,
    onMore: (TrackItem) -> Unit,
    onEditRules: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val totalDurationMs = remember(tracks) { tracks.sumOf { it.durationMs.coerceAtLeast(0L) } }
    val heroCover = remember(tracks) { tracks.firstOrNull { it.coverUri.isNotBlank() }?.coverUri.orEmpty() }

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding(),
            contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 110.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            item(key = "top_bar") {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    CircularIconButton(
                        icon = Icons.AutoMirrored.Rounded.ArrowBack,
                        contentDescription = "返回",
                        onClick = onBack,
                    )
                    if (onEditRules != null) {
                        CircularIconButton(
                            icon = Icons.Rounded.Tune,
                            contentDescription = "编辑规则",
                            onClick = onEditRules,
                        )
                    }
                }
            }

            item(key = "hero_card") {
                GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        CoverArt(
                            coverUri = heroCover,
                            size = 84.dp,
                            cornerRadius = CloudyCorners.Card,
                            seed = title,
                        )
                        Spacer(Modifier.width(14.dp))
                        Column(modifier = Modifier.weight(1f)) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                            ) {
                                Surface(
                                    shape = CircleShape,
                                    color = c.accentSoft,
                                ) {
                                    Row(
                                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                                    ) {
                                        Icon(
                                            imageVector = Icons.Rounded.AutoAwesome,
                                            contentDescription = null,
                                            tint = c.accent,
                                            modifier = Modifier.size(12.dp),
                                        )
                                        Text(
                                            text = badgeLabel,
                                            style = MaterialTheme.typography.labelSmall,
                                            color = c.accent,
                                        )
                                    }
                                }
                            }
                            Spacer(Modifier.height(6.dp))
                            Text(
                                text = title,
                                style = MaterialTheme.typography.headlineMedium,
                                color = c.inkPrimary,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                            )
                            if (subtitle.isNotBlank()) {
                                Spacer(Modifier.height(3.dp))
                                Text(
                                    text = subtitle,
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = c.inkSecondary,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            Spacer(Modifier.height(6.dp))
                            Text(
                                text = "${tracks.size} 首歌曲 · 总时长 ${formatTotalDuration(totalDurationMs)}",
                                style = MaterialTheme.typography.labelMedium,
                                color = c.inkMuted,
                            )
                        }
                    }

                    Spacer(Modifier.height(14.dp))

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        PrimaryActionPill(
                            icon = Icons.Rounded.PlayArrow,
                            label = "播放全部",
                            enabled = tracks.isNotEmpty(),
                            onClick = { onPlayAll(tracks) },
                            modifier = Modifier.weight(1f),
                        )
                        SecondaryActionPill(
                            icon = Icons.Rounded.Shuffle,
                            label = "随机",
                            enabled = tracks.isNotEmpty(),
                            onClick = { onShufflePlay(tracks) },
                        )
                        SecondaryActionPill(
                            icon = Icons.Rounded.SaveAlt,
                            label = "存为歌单",
                            enabled = tracks.isNotEmpty(),
                            onClick = { onSaveAsRegularPlaylist(title, tracks) },
                        )
                    }
                }
            }

            if (tracks.isEmpty()) {
                item(key = "empty") {
                    EmptyStateView(
                        icon = Icons.Rounded.AutoAwesome,
                        title = "暂无匹配曲目",
                        subtitle = "当前曲库中没有符合此智能集合条件的歌曲。",
                    )
                }
            } else {
                itemsIndexed(tracks, key = { _, t -> t.identityKey }) { index, track ->
                    val playing = track.identityKey == currentTrackId
                    IndexedTrackRow(
                        index = index,
                        track = track,
                        isPlaying = playing,
                        isActuallyPlaying = playing && isActuallyPlaying,
                        isFavorite = track.identityKey in favoriteIds,
                        reorderMode = false,
                        canMoveUp = false,
                        canMoveDown = false,
                        onClick = { onPlayTrack(track, tracks) },
                        onMoveUp = {},
                        onMoveDown = {},
                        onPlayNext = onPlayNext?.let { cb -> { cb(track) } },
                        onToggleFavorite = { onToggleFavorite(track) },
                        onMoreClick = { onMore(track) },
                        onAddToPlaylist = onAddToPlaylist?.let { cb -> { cb(track) } },
                        showCover = true,
                        showArtist = true,
                    )
                }
            }
        }
    }
}

// ============================================================================
// 3. ArtistDetailScreen (I03)
// ============================================================================

private enum class ArtistDetailTab(val label: String) {
    ALL_TRACKS("歌曲"),
    ALBUMS("专辑"),
    FAVORITES("收藏"),
    PLAY_STATS("常听"),
}

@Composable
fun ArtistDetailScreen(
    artist: ArtistDetailModel,
    currentTrackId: String?,
    isActuallyPlaying: Boolean,
    favoriteIds: Set<String>,
    onBack: () -> Unit,
    onPlayAll: (List<TrackItem>) -> Unit,
    onShufflePlay: (List<TrackItem>) -> Unit,
    onAddAllToPlaylist: (List<TrackItem>) -> Unit,
    onPlayTrack: (TrackItem, List<TrackItem>) -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onOpenAlbum: (AlbumDetailModel) -> Unit,
    onPlayNext: ((TrackItem) -> Unit)? = null,
    onAddToPlaylist: ((TrackItem) -> Unit)? = null,
    onMore: (TrackItem) -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    var selectedTab by remember(artist.name) { mutableStateOf(ArtistDetailTab.ALL_TRACKS) }
    var showMenu by remember { mutableStateOf(false) }
    val listState = rememberLazyListState()
    val collapsed = rememberCollapsedTitle(listState, headerItems = 1, thresholdPx = 420)
    val hasPhoto = artist.coverUri.isNotBlank()
    val statusTop = with(LocalDensity.current) { WindowInsets.statusBars.getTop(this).toDp() }

    @Composable
    fun Rows(list: List<TrackItem>, prefix: String) {
        list.forEach { track ->
            androidx.compose.runtime.key("${prefix}_${track.identityKey}") {
                val playing = track.identityKey == currentTrackId
                TrackRow(
                    track = track,
                    isPlaying = playing,
                    isActuallyPlaying = playing && isActuallyPlaying,
                    isFavorite = track.identityKey in favoriteIds,
                    onClick = { onPlayTrack(track, list) },
                    onToggleFavorite = { onToggleFavorite(track) },
                    onPlayNext = onPlayNext?.let { cb -> { cb(track) } },
                    onMoreClick = { onMore(track) },
                    onAddToPlaylist = onAddToPlaylist?.let { cb -> { cb(track) } },
                )
            }
        }
    }

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        LazyColumn(
            state = listState,
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(bottom = 110.dp),
        ) {
            // Full-width photo header (design 17): representative cover, name 24, meta, 52dp play button.
            item(key = "artist_hero") {
                Box(Modifier.fillMaxWidth()) {
                    if (hasPhoto) {
                        Box(
                            Modifier
                                .fillMaxWidth()
                                .height(340.dp + statusTop),
                        ) {
                            AsyncImage(
                                model = artist.coverUri,
                                contentDescription = null,
                                contentScale = ContentScale.Crop,
                                modifier = Modifier.fillMaxSize(),
                            )
                            Box(
                                Modifier
                                    .fillMaxSize()
                                    .background(
                                        Brush.verticalGradient(
                                            0f to Color.Black.copy(alpha = 0.35f),
                                            0.3f to Color.Transparent,
                                            0.55f to Color.Transparent,
                                            1f to c.background,
                                        ),
                                    ),
                            )
                        }
                    } else {
                        TopMistWash()
                    }
                    Column(
                        Modifier
                            .fillMaxWidth()
                            .padding(top = statusTop + DetailTopBarHeight + if (hasPhoto) 200.dp else 40.dp)
                            .padding(horizontal = 20.dp),
                    ) {
                        Text("歌手", fontSize = CloudyType.Secondary, fontWeight = FontWeight.SemiBold, letterSpacing = 0.5.sp, color = c.inkSecondary)
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text(
                                text = artist.name,
                                fontSize = CloudyType.PageTitle,
                                lineHeight = 34.sp,
                                fontWeight = FontWeight.Bold,
                                letterSpacing = (-0.4).sp,
                                color = c.inkPrimary,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f),
                            )
                            Box(
                                modifier = Modifier
                                    .size(52.dp)
                                    .shadow(10.dp, CircleShape, spotColor = c.accent, ambientColor = c.accent)
                                    .clip(CircleShape)
                                    .background(c.accent)
                                    .clickable(enabled = artist.tracks.isNotEmpty()) { onPlayAll(artist.tracks) },
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(Icons.Rounded.PlayArrow, contentDescription = "播放全部", tint = c.accentOnSolid, modifier = Modifier.size(28.dp))
                            }
                        }
                        Text(
                            text = buildString {
                                append("本地 ${artist.tracks.size} 首")
                                if (artist.albums.isNotEmpty()) append(" · ${artist.albums.size} 张专辑")
                                if (artist.favoriteTracks.isNotEmpty()) append(" · 收藏 ${artist.favoriteTracks.size} 首")
                            },
                            fontSize = CloudyType.Secondary,
                            color = c.inkSecondary,
                        )
                    }
                }
            }

            item(key = "artist_tabs") {
                DesktopSegmentedControl(
                    items = ArtistDetailTab.entries.map { it to it.label },
                    selected = selectedTab,
                    onSelect = { selectedTab = it },
                    fill = true,
                    modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 18.dp, bottom = 8.dp),
                )
            }

            when (selectedTab) {
                ArtistDetailTab.ALL_TRACKS -> {
                    if (artist.tracks.isEmpty()) {
                        item(key = "empty_all") {
                            EmptyStateView(
                                icon = Icons.Rounded.MusicNote,
                                title = "暂无歌曲",
                                subtitle = "当前曲库中未找到该歌手的歌曲。",
                            )
                        }
                    } else {
                        items(artist.tracks, key = { "all_${it.identityKey}" }) { track ->
                            val playing = track.identityKey == currentTrackId
                            TrackRow(
                                track = track,
                                isPlaying = playing,
                                isActuallyPlaying = playing && isActuallyPlaying,
                                isFavorite = track.identityKey in favoriteIds,
                                onClick = { onPlayTrack(track, artist.tracks) },
                                onToggleFavorite = { onToggleFavorite(track) },
                                onPlayNext = onPlayNext?.let { cb -> { cb(track) } },
                                onMoreClick = { onMore(track) },
                                onAddToPlaylist = onAddToPlaylist?.let { cb -> { cb(track) } },
                            )
                        }
                    }
                }

                ArtistDetailTab.ALBUMS -> {
                    if (artist.albums.isEmpty()) {
                        item(key = "empty_albums") {
                            EmptyStateView(
                                icon = Icons.Rounded.Album,
                                title = "暂无专辑",
                                subtitle = "该歌手的歌曲暂未包含专辑信息。",
                            )
                        }
                    } else {
                        val rows = artist.albums.chunked(2)
                        items(rows, key = { row -> row.joinToString("_") { it.key } }) { row ->
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(start = 20.dp, end = 20.dp, top = 8.dp, bottom = 12.dp),
                                horizontalArrangement = Arrangement.spacedBy(12.dp),
                            ) {
                                row.forEach { album ->
                                    val sub = buildString {
                                        if (album.year > 0) append("${album.year} · ")
                                        append("${album.trackCount} 首")
                                    }
                                    AlbumGalleryCard(
                                        title = album.title,
                                        subtitle = sub,
                                        coverUri = album.coverUri,
                                        onClick = { onOpenAlbum(album) },
                                        modifier = Modifier.weight(1f),
                                    )
                                }
                                if (row.size == 1) {
                                    Spacer(Modifier.weight(1f))
                                }
                            }
                        }
                    }
                }

                ArtistDetailTab.FAVORITES -> {
                    if (artist.favoriteTracks.isEmpty()) {
                        item(key = "empty_favs") {
                            EmptyStateView(
                                icon = Icons.Rounded.FavoriteBorder,
                                title = "暂无收藏歌曲",
                                subtitle = "点击歌曲右侧红心即可加入我的收藏。",
                            )
                        }
                    } else {
                        item(key = "fav_rows") { Column { Rows(artist.favoriteTracks, "fav") } }
                    }
                }

                ArtistDetailTab.PLAY_STATS -> {
                    if (artist.recentTracks.isEmpty() && artist.mostPlayedTracks.isEmpty()) {
                        item(key = "empty_stats") {
                            EmptyStateView(
                                icon = Icons.Rounded.History,
                                title = "暂无播放记录",
                                subtitle = "聆听该歌手的歌曲后，这里会展示最近与最常播放。",
                            )
                        }
                    } else {
                        if (artist.recentTracks.isNotEmpty()) {
                            item(key = "recent_rows") {
                                Column {
                                    DetailSectionTitle("最近播放")
                                    Rows(artist.recentTracks.take(10), "rec")
                                }
                            }
                        }
                        if (artist.mostPlayedTracks.isNotEmpty()) {
                            item(key = "most_rows") {
                                Column {
                                    DetailSectionTitle("最常播放")
                                    Rows(artist.mostPlayedTracks.take(10), "most")
                                }
                            }
                        }
                    }
                }
            }
        }

        DetailTopBar(
            title = artist.name,
            collapsed = collapsed,
            onBack = onBack,
            tint = if (hasPhoto) Color.White else c.inkPrimary,
        ) {
            Box {
                BarIconButton(
                    icon = Icons.Rounded.MoreHoriz,
                    contentDescription = "更多",
                    tint = if (hasPhoto && !collapsed) Color.White else c.inkPrimary,
                    onClick = { showMenu = true },
                )
                CloudyDropdownMenu(expanded = showMenu, onDismissRequest = { showMenu = false }) {
                    CloudyMenuItem(label = "随机播放", icon = Icons.Rounded.Shuffle, enabled = artist.tracks.isNotEmpty(), onClick = {
                        showMenu = false
                        onShufflePlay(artist.tracks)
                    })
                    CloudyMenuItem(label = "全部加入歌单…", icon = Icons.AutoMirrored.Rounded.PlaylistAdd, enabled = artist.tracks.isNotEmpty(), onClick = {
                        showMenu = false
                        onAddAllToPlaylist(artist.tracks)
                    })
                }
            }
        }
    }
}

@Composable
private fun DetailSectionTitle(text: String) {
    Text(
        text = text,
        fontSize = CloudyType.Section,
        fontWeight = FontWeight.Bold,
        color = CloudyTheme.colors.inkPrimary,
        modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 16.dp, bottom = 6.dp),
    )
}

// ============================================================================
// 4. AlbumDetailScreen (I04)
// ============================================================================

@Composable
fun AlbumDetailScreen(
    album: AlbumDetailModel,
    currentTrackId: String?,
    isActuallyPlaying: Boolean,
    favoriteIds: Set<String>,
    isAlbumFavorited: Boolean = false,
    onBack: () -> Unit,
    onOpenArtist: (String) -> Unit,
    onPlayAlbum: (List<TrackItem>) -> Unit,
    onToggleFavoriteAlbum: (AlbumDetailModel) -> Unit,
    onDownloadAlbum: (AlbumDetailModel) -> Unit,
    onPlayTrack: (TrackItem, List<TrackItem>) -> Unit,
    onToggleFavoriteTrack: (TrackItem) -> Unit,
    onOpenRelatedAlbum: (AlbumDetailModel) -> Unit,
    onPlayNext: ((TrackItem) -> Unit)? = null,
    onAddToPlaylist: ((TrackItem) -> Unit)? = null,
    onMore: (TrackItem) -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val allTracks = remember(album) { album.allTracks }
    val multiDisc = album.discGroups.size > 1
    val listState = rememberLazyListState()
    val collapsed = rememberCollapsedTitle(listState, headerItems = 1, thresholdPx = 120)
    var showMenu by remember { mutableStateOf(false) }
    val artistLinked = !album.isUnknown && !album.isCompilation
    val bestBadge = remember(allTracks) {
        val badges = allTracks.mapNotNull { it.listBadge() }
        when {
            "Hi-Res" in badges -> "Hi-Res"
            "SQ" in badges -> "SQ"
            else -> null
        }
    }

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        BlurredCoverBackdrop(coverUri = album.coverUri, height = 364.dp, alpha = 0.7f)

        LazyColumn(
            state = listState,
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding(),
            contentPadding = PaddingValues(top = DetailTopBarHeight, bottom = 110.dp),
        ) {
            // Header (design 16): cover 132, title 20, album artist in accent, year · count · length · quality.
            item(key = "album_hero") {
                DetailHeader(
                    title = album.title,
                    cover = {
                        CoverArt(
                            coverUri = album.coverUri,
                            size = 132.dp,
                            cornerRadius = 0.dp,
                            seed = album.title + album.albumArtist,
                        )
                    },
                    accentLine = album.albumArtist,
                    onAccentLineClick = if (artistLinked) ({ onOpenArtist(album.albumArtist) }) else null,
                    meta = buildList {
                        if (album.isCompilation) add("合辑")
                        if (album.year > 0) add("${album.year}")
                        add("${album.trackCount} 首")
                        if (album.totalDurationMs > 0L) add(formatTotalLength(album.totalDurationMs))
                        if (bestBadge != null) add(bestBadge)
                    }.joinToString(" · "),
                    modifier = Modifier.padding(top = 4.dp),
                )
            }

            item(key = "album_actions") {
                PlayAllBar(
                    count = null,
                    onPlayAll = { onPlayAlbum(allTracks) },
                    enabled = allTracks.isNotEmpty(),
                    modifier = Modifier.padding(top = 16.dp, bottom = 10.dp),
                ) {
                    BarIconButton(
                        icon = Icons.Rounded.Shuffle,
                        contentDescription = "随机播放",
                        tint = c.inkSecondary,
                        enabled = allTracks.isNotEmpty(),
                        onClick = { onPlayAlbum(allTracks.shuffled()) },
                    )
                    BarIconButton(
                        icon = Icons.Rounded.Download,
                        contentDescription = "下载整张专辑",
                        tint = c.inkSecondary,
                        enabled = allTracks.isNotEmpty(),
                        onClick = { onDownloadAlbum(album) },
                    )
                    BarIconButton(
                        icon = if (isAlbumFavorited) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
                        contentDescription = if (isAlbumFavorited) "取消收藏专辑" else "收藏专辑",
                        tint = if (isAlbumFavorited) c.heart else c.inkSecondary,
                        enabled = allTracks.isNotEmpty(),
                        onClick = { onToggleFavoriteAlbum(album) },
                    )
                }
            }

            // Disc Groups & Tracks
            if (allTracks.isEmpty()) {
                item(key = "album_empty") {
                    EmptyStateView(
                        icon = Icons.Rounded.Album,
                        title = "专辑暂无曲目",
                        subtitle = "未找到属于该专辑的可展示歌曲。",
                    )
                }
            } else {
                album.discGroups.entries.sortedBy { it.key }.forEach { (discNum, discTracks) ->
                    if (multiDisc) {
                        item(key = "disc_header_$discNum") {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(start = 20.dp, end = 20.dp, top = 10.dp, bottom = 4.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                            ) {
                                Icon(
                                    imageVector = Icons.Rounded.Album,
                                    contentDescription = null,
                                    tint = c.accent,
                                    modifier = Modifier.size(16.dp),
                                )
                                Text(
                                    text = "Disc $discNum",
                                    fontSize = CloudyType.Action,
                                    fontWeight = FontWeight.Bold,
                                    color = c.inkPrimary,
                                )
                                Text(
                                    text = "${discTracks.size} 首",
                                    fontSize = CloudyType.Secondary,
                                    color = c.inkMuted,
                                )
                            }
                        }
                    }

                    itemsIndexed(discTracks, key = { _, t -> "disc_${discNum}_${t.identityKey}" }) { index, track ->
                        val playing = track.identityKey == currentTrackId
                        IndexedTrackRow(
                            index = index,
                            track = track,
                            isPlaying = playing,
                            isActuallyPlaying = playing && isActuallyPlaying,
                            isFavorite = track.identityKey in favoriteIds,
                            reorderMode = false,
                            canMoveUp = false,
                            canMoveDown = false,
                            onClick = { onPlayTrack(track, allTracks) },
                            onMoveUp = {},
                            onMoveDown = {},
                            onPlayNext = onPlayNext?.let { cb -> { cb(track) } },
                            onToggleFavorite = { onToggleFavoriteTrack(track) },
                            onMoreClick = { onMore(track) },
                            onAddToPlaylist = onAddToPlaylist?.let { cb -> { cb(track) } },
                            showArtist = album.isCompilation,
                        )
                    }
                }
            }

            // Related Albums Horizontal Shelf
            if (album.relatedAlbums.isNotEmpty()) {
                item(key = "related_header") {
                    DetailSectionTitle("相关专辑")
                }
                item(key = "related_row") {
                    LazyRow(
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        contentPadding = PaddingValues(horizontal = 20.dp),
                    ) {
                        items(album.relatedAlbums, key = { it.key }) { related ->
                            AlbumGalleryCard(
                                title = related.title,
                                subtitle = related.albumArtist,
                                coverUri = related.coverUri,
                                onClick = { onOpenRelatedAlbum(related) },
                                modifier = Modifier.width(136.dp),
                            )
                        }
                    }
                }
            }
        }

        DetailTopBar(title = album.title, collapsed = collapsed, onBack = onBack) {
            Box {
                BarIconButton(icon = Icons.Rounded.MoreHoriz, contentDescription = "更多", onClick = { showMenu = true })
                CloudyDropdownMenu(expanded = showMenu, onDismissRequest = { showMenu = false }) {
                    CloudyMenuItem(label = "随机播放", icon = Icons.Rounded.Shuffle, enabled = allTracks.isNotEmpty(), onClick = {
                        showMenu = false
                        onPlayAlbum(allTracks.shuffled())
                    })
                    if (artistLinked) {
                        CloudyMenuItem(label = "查看歌手「${album.albumArtist}」", icon = Icons.Rounded.Person, onClick = {
                            showMenu = false
                            onOpenArtist(album.albumArtist)
                        })
                    }
                    CloudyMenuItem(label = if (isAlbumFavorited) "取消收藏专辑" else "收藏整张专辑", icon = Icons.Rounded.FavoriteBorder, enabled = allTracks.isNotEmpty(), onClick = {
                        showMenu = false
                        onToggleFavoriteAlbum(album)
                    })
                    CloudyMenuItem(label = "下载整张专辑", icon = Icons.Rounded.Download, enabled = allTracks.isNotEmpty(), onClick = {
                        showMenu = false
                        onDownloadAlbum(album)
                    })
                }
            }
        }
    }
}

// ============================================================================
// Shared UI Helpers
// ============================================================================

@Composable
private fun PrimaryActionPill(
    icon: ImageVector,
    label: String,
    enabled: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val bgBrush = if (enabled) {
        Brush.horizontalGradient(listOf(c.accent, c.accentBright))
    } else {
        Brush.horizontalGradient(listOf(c.surfaceElevated, c.surfaceElevated))
    }
    Row(
        modifier = modifier
            .height(40.dp)
            .clip(CircleShape)
            .background(bgBrush)
            .clickable(enabled = enabled, onClick = onClick)
            .padding(horizontal = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = if (enabled) c.accentOnSolid else c.inkMuted,
            modifier = Modifier.size(18.dp),
        )
        Spacer(Modifier.width(5.dp))
        Text(
            text = label,
            style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
            color = if (enabled) c.accentOnSolid else c.inkMuted,
            maxLines = 1,
        )
    }
}

@Composable
private fun SecondaryActionPill(
    icon: ImageVector,
    label: String,
    enabled: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = modifier
            .height(40.dp)
            .clip(CircleShape)
            .background(c.surface)
            .border(1.dp, c.hairline, CircleShape)
            .clickable(enabled = enabled, onClick = onClick)
            .padding(horizontal = 13.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = if (enabled) c.inkPrimary else c.inkMuted,
            modifier = Modifier.size(17.dp),
        )
        Spacer(Modifier.width(4.dp))
        Text(
            text = label,
            style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Medium),
            color = if (enabled) c.inkPrimary else c.inkMuted,
            maxLines = 1,
        )
    }
}

private fun autoSmartPlaylistIcon(type: AutoSmartPlaylistType): ImageVector = when (type) {
    AutoSmartPlaylistType.RECENT_ADDED -> Icons.Rounded.LibraryAdd
    AutoSmartPlaylistType.RECENT_PLAYED -> Icons.Rounded.History
    AutoSmartPlaylistType.MOST_PLAYED -> Icons.AutoMirrored.Rounded.TrendingUp
    AutoSmartPlaylistType.RECENT_FAVORITED -> Icons.Rounded.Favorite
    AutoSmartPlaylistType.LONG_UNPLAYED -> Icons.Rounded.HourglassEmpty
    AutoSmartPlaylistType.NEVER_PLAYED -> Icons.Rounded.StarOutline
    AutoSmartPlaylistType.LOSSLESS -> Icons.Rounded.GraphicEq
    AutoSmartPlaylistType.HI_RES -> Icons.Rounded.Verified
    AutoSmartPlaylistType.DOWNLOADED -> Icons.Rounded.Download
    AutoSmartPlaylistType.LOCAL -> Icons.Rounded.Folder
    AutoSmartPlaylistType.RECENT_REPEATED -> Icons.Rounded.Repeat
    AutoSmartPlaylistType.TODAY_RECOMMEND -> Icons.Rounded.AutoAwesome
}

private fun formatTotalDuration(totalMs: Long): String {
    val totalSec = (totalMs / 1000L).coerceAtLeast(0L)
    val hours = totalSec / 3600L
    val minutes = (totalSec % 3600L) / 60L
    return if (hours > 0L) {
        "${hours}小时${minutes}分钟"
    } else if (minutes > 0L) {
        "${minutes}分钟"
    } else {
        formatDuration(totalMs)
    }
}
