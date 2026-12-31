@file:OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)

package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.ui.components.GroupRow
import com.markio520.cloudymusic.ui.components.SheetCard
import com.markio520.cloudymusic.ui.components.CloudyTextField
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.IntrinsicSize
import com.markio520.cloudymusic.ui.components.DetailHeader
import com.markio520.cloudymusic.ui.components.PlayAllBar
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySheet
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.withTapFeedback
import com.markio520.cloudymusic.ui.components.heartBounce
import androidx.compose.foundation.background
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
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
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
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.discovery.AlbumDetailModel
import com.markio520.cloudymusic.data.discovery.ArtistDetailModel
import com.markio520.cloudymusic.data.discovery.AutoSmartPlaylistType
import com.markio520.cloudymusic.data.discovery.CustomSmartPlaylist
import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine
import com.markio520.cloudymusic.ui.rememberLoaded
import com.markio520.cloudymusic.data.discovery.SmartMatchMode
import com.markio520.cloudymusic.data.discovery.SmartRule
import com.markio520.cloudymusic.data.discovery.SmartRuleField
import com.markio520.cloudymusic.data.discovery.SmartSortBy
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.AlbumGalleryCard
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.PageTopBar
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.IndexedTrackRow
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.components.formatDuration
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import com.markio520.cloudymusic.ui.components.BarIconButton
import com.markio520.cloudymusic.ui.components.BlurredCoverBackdrop
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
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
import com.markio520.cloudymusic.ui.components.SortSheetHeader
import com.markio520.cloudymusic.ui.components.SortRow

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
    bottomContentPadding: androidx.compose.ui.unit.Dp = 110.dp,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val autoResolved by rememberLoaded<Map<AutoSmartPlaylistType, List<TrackItem>>>(emptyMap(), SnapshotRef(context)) {
        kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.Default) {
            SmartDiscoveryEngine.resolveAllAutoSmartPlaylists(context, Int.MAX_VALUE)
        }
    }
    var editingPlaylist by remember { mutableStateOf<CustomSmartPlaylist?>(null) }
    var showCreateDialog by remember { mutableStateOf(false) }
    var deletingPlaylist by remember { mutableStateOf<CustomSmartPlaylist?>(null) }
    // Three small cells to a row; two when large type on a narrow screen would cut the names.
    val widthDp = LocalConfiguration.current.screenWidthDp
    val columns = if (widthDp < 300 * LocalDensity.current.fontScale) 2 else maxOf(3, libraryGridColumns(widthDp))

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding().sideInsets(),
            contentPadding = PaddingValues(bottom = bottomContentPadding),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            item(key = "header") {
                Column {
                    PageTopBar(onBack) {
                        BarIconButton(
                            icon = CloudyIcons.Add,
                            contentDescription = "新建规则",
                            onClick = {
                                editingPlaylist = null
                                showCreateDialog = true
                            },
                        )
                    }
                    PageTitle("智能歌单")
                }
            }

            // The user's own lists come first.
            item(key = "custom_section_header") { HubSectionTitle("我的") }
            if (customPlaylists.isEmpty()) {
                item(key = "custom_empty") {
                    EmptyStateView(
                        icon = CloudyIcons.Sliders,
                        title = "还没有自定义智能歌单",
                        actionLabel = "立即创建",
                        onAction = {
                            editingPlaylist = null
                            showCreateDialog = true
                        },
                    )
                }
            } else {
                items(customPlaylists, key = { "custom_${it.id}" }, contentType = { "smart" }) { custom ->
                    val matchedTracks = rememberProjection(custom, SnapshotRef(context)) {
                        SmartDiscoveryEngine.evaluateCustomSmartPlaylist(custom, context)
                    }
                    CustomSmartPlaylistRowCard(
                        playlist = custom,
                        matchedCount = matchedTracks?.size,
                        onOpen = { onOpenCustomPlaylist(custom) },
                        onEdit = {
                            editingPlaylist = custom
                            showCreateDialog = true
                        },
                        onSaveAsRegular = {
                            if (matchedTracks != null) onSaveAsRegularPlaylist(custom.name, matchedTracks)
                        },
                        onDelete = { deletingPlaylist = custom },
                    )
                }
            }

            item(key = "auto_section_header") { HubSectionTitle("内置") }
            val autoRows = AutoSmartPlaylistType.entries.chunked(columns)
            items(autoRows, key = { row -> row.joinToString("_") { it.id } }) { row ->
                Row(
                    modifier = Modifier.fillMaxWidth().height(IntrinsicSize.Max).padding(horizontal = 20.dp),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    row.forEach { type ->
                        AutoSmartPlaylistCard(
                            type = type,
                            trackCount = autoResolved[type]?.size ?: 0,
                            onClick = { onOpenAutoPlaylist(type) },
                            modifier = Modifier.weight(1f).fillMaxHeight(),
                        )
                    }
                    repeat(columns - row.size) {
                        Spacer(Modifier.weight(1f))
                    }
                }
            }
        }
    }

    deletingPlaylist?.let { target ->
        com.markio520.cloudymusic.ui.components.CloudyDialog(
            title = "删除智能歌单「${target.name}」？",
            subtitle = "歌曲仍保留在曲库中。",
            onDismissRequest = { deletingPlaylist = null },
            confirmLabel = "删除",
            isDanger = true,
            onConfirm = {
                deletingPlaylist = null
                onDeleteCustomPlaylist(target.id)
            },
        ) {}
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
        padding = 10.dp,
        onClick = onClick,
    ) {
        Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
            Box(
                modifier = Modifier
                    .size(40.dp)
                    .clip(RoundedCornerShape(11.dp))
                    .background(tileTint),
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    imageVector = autoSmartPlaylistIcon(type),
                    contentDescription = null,
                    tint = c.accent,
                    modifier = Modifier.size(20.dp),
                )
            }
            Spacer(Modifier.height(8.dp))
            Text(
                text = type.title,
                fontSize = CloudyType.Control,
                fontWeight = FontWeight.Bold,
                color = c.inkPrimary,
                textAlign = TextAlign.Center,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = "$trackCount 首",
                fontSize = CloudyType.Small,
                color = c.inkSecondary,
                maxLines = 1,
            )
        }
    }
}

@Composable
private fun HubSectionTitle(text: String) {
    Text(
        text = text,
        style = MaterialTheme.typography.titleLarge,
        color = CloudyTheme.colors.inkPrimary,
        modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 4.dp),
    )
}

@Composable
private fun CustomSmartPlaylistRowCard(
    playlist: CustomSmartPlaylist,
    matchedCount: Int?,
    onOpen: () -> Unit,
    onEdit: () -> Unit,
    onSaveAsRegular: () -> Unit,
    onDelete: () -> Unit,
) {
    val c = CloudyTheme.colors
    var menu by remember { mutableStateOf(false) }
    GlassCard(
        modifier = Modifier.padding(horizontal = 20.dp),
        cornerRadius = CloudyCorners.Card,
        padding = 10.dp,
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
                    imageVector = CloudyIcons.Sliders,
                    contentDescription = null,
                    tint = c.accent,
                    modifier = Modifier.size(22.dp),
                )
            }
            Spacer(Modifier.width(12.dp))
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = playlist.name,
                    style = MaterialTheme.typography.titleMedium,
                    color = c.inkPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = matchedCount?.let { "$it 首" } ?: "正在匹配",
                    style = MaterialTheme.typography.bodyMedium,
                    color = c.inkSecondary,
                    maxLines = 1,
                )
            }
            BarIconButton(icon = CloudyIcons.MoreV, contentDescription = "智能歌单操作", tint = c.inkSecondary, onClick = { menu = true })
        }
    }
    CloudyMenuSheet(expanded = menu, onDismissRequest = { menu = false }, title = playlist.name) {
        CloudyMenuItem("编辑规则", CloudyIcons.Edit, onClick = { menu = false; onEdit() })
        CloudyMenuItem("存为普通歌单", CloudyIcons.PlaylistAdd, enabled = matchedCount != null, onClick = { menu = false; onSaveAsRegular() })
        CloudyMenuItem("删除智能歌单…", CloudyIcons.Trash, isDanger = true, onClick = { menu = false; onDelete() })
    }
}

@Composable
internal fun CustomSmartPlaylistEditorDialog(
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
    val previewTracks by rememberLoaded<List<TrackItem>>(emptyList(), draftPlaylist, SnapshotRef(context)) {
        kotlinx.coroutines.delay(100)
        kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.Default) {
            SmartDiscoveryEngine.evaluateCustomSmartPlaylist(draftPlaylist, context)
        }
    }

    var choosingSort by remember { mutableStateOf(false) }
    var choosingCap by remember { mutableStateOf(false) }
    CloudySheet(onDismiss = onDismiss) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 18.dp, end = 18.dp, bottom = 10.dp),
        ) {
            Text(
                text = if (initial == null) "新建智能歌单" else "编辑智能歌单",
                fontSize = CloudyType.DialogTitle,
                fontWeight = FontWeight.Bold,
                color = c.inkPrimary,
            )
            Spacer(Modifier.height(12.dp))

            Column(
                modifier = Modifier
                    .weight(1f, fill = false)
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                CloudyTextField(
                    value = name,
                    onValueChange = { name = it },
                    placeholder = "歌单名称（例如：无损深夜单曲）",
                    label = "歌单名称",
                )
                // 「条件」is dropped where large type leaves no room for it.
                val narrowLabels = LocalConfiguration.current.screenWidthDp < 220 * LocalDensity.current.fontScale
                DesktopSegmentedControl(
                    items = SmartMatchMode.entries.map { it to if (narrowLabels) it.label.removeSuffix("条件") else it.label },
                    selected = matchMode,
                    onSelect = { matchMode = it },
                    fill = true,
                    minHeight = 54.dp,
                )
                // One condition to a line, then the line that adds another.
                SheetCard(
                    rules.mapIndexed { idx, rule ->
                        @Composable {
                            SmartRuleEditorRow(
                                rule = rule,
                                canRemove = rules.size > 1,
                                onUpdate = { updated -> rules[idx] = updated },
                                onRemove = { rules.removeAt(idx) },
                            )
                        }
                    } + @Composable {
                        GroupRow(
                            title = "添加条件",
                            titleColor = c.accentInk,
                            leading = { Icon(CloudyIcons.Add, null, tint = c.accentInk, modifier = Modifier.size(18.dp)) },
                            chevron = false,
                            onClick = { rules.add(SmartRule(SmartRuleField.ARTIST, "")) },
                        )
                    },
                )
                SheetCard(
                    listOf(
                        { GroupRow("排序方式", value = sortBy.label, onClick = { choosingSort = true }) },
                        { GroupRow("曲目上限", value = "$maxCount 首", onClick = { choosingCap = true }) },
                    ),
                )
                Text(
                    text = "当前匹配 ${previewTracks.size} 首",
                    fontSize = CloudyType.Secondary,
                    color = c.inkSecondary,
                    textAlign = TextAlign.Center,
                    modifier = Modifier.fillMaxWidth(),
                )
            }

            Spacer(Modifier.height(10.dp))
            CloudyPrimaryButton(
                label = "保存", modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp), onClick = { onConfirm(draftPlaylist) },
            )
            TextButton(
                enabled = previewTracks.isNotEmpty(),
                onClick = { onSaveAsRegularPlaylist(draftPlaylist.name, previewTracks) },
                modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp),
            ) {
                Text(
                    "存为普通歌单",
                    color = if (previewTracks.isNotEmpty()) c.accentInk else c.inkMuted,
                    fontWeight = FontWeight.SemiBold,
                )
            }
        }
    }
    if (choosingSort) CloudySheet(onDismiss = { choosingSort = false }) {
        Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(top = 4.dp, bottom = 14.dp)) {
            SortSheetHeader("排序方式")
            SmartSortBy.entries.forEach { option ->
                SortRow(option.label, sortBy == option, onClick = {
                    sortBy = option
                    choosingSort = false
                })
            }
        }
    }
    CloudyMenuSheet(expanded = choosingCap, onDismissRequest = { choosingCap = false }, title = "曲目上限") {
        listOf(25, 50, 100, 200, 500).forEach { cap ->
            CloudyMenuItem("$cap 首", icon = null, selected = maxCount == cap, checkable = true, onClick = {
                maxCount = cap
                choosingCap = false
            })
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

    Row(
        modifier = Modifier.fillMaxWidth().heightIn(min = 52.dp).padding(start = 6.dp, end = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier
                .width(112.dp)
                .heightIn(min = 48.dp)
                .clip(RoundedCornerShape(CloudyCorners.Small))
                .clickable(onClickLabel = "选择条件字段") { expanded = true }
                .padding(horizontal = 10.dp),
            contentAlignment = Alignment.CenterStart,
        ) {
            Text("${rule.field.label} ▾", fontSize = CloudyType.Value, color = c.inkSecondary)
        }
        BasicTextField(
            value = rule.value,
            onValueChange = { onUpdate(rule.copy(value = it)) },
            singleLine = true,
            textStyle = MaterialTheme.typography.bodyLarge.copy(color = c.inkPrimary),
            cursorBrush = SolidColor(c.accent),
            modifier = Modifier.weight(1f).semantics { contentDescription = "${rule.field.label}的值" },
            decorationBox = { editor ->
                Box(Modifier.fillMaxWidth().heightIn(min = 48.dp), contentAlignment = Alignment.CenterStart) {
                    if (rule.value.isEmpty()) {
                        Text(rule.field.hint, fontSize = CloudyType.Secondary, color = c.inkMuted, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    }
                    editor()
                }
            },
        )
        if (canRemove) {
            IconButton(onClick = onRemove, modifier = Modifier.size(48.dp)) {
                Icon(CloudyIcons.Close, contentDescription = "删除条件", tint = c.inkMuted, modifier = Modifier.size(16.dp))
            }
        }
    }
    CloudyMenuSheet(expanded = expanded, onDismissRequest = { expanded = false }) {
        SmartRuleField.entries.forEach { field ->
            CloudyMenuItem(
                label = field.label,
                icon = CloudyIcons.Sliders,
                selected = field == rule.field,
                onClick = {
                    onUpdate(rule.copy(field = field))
                    expanded = false
                },
            )
        }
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
    bottomContentPadding: androidx.compose.ui.unit.Dp = 110.dp,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val header = rememberRows(tracks.size, SnapshotRef(tracks)) {
        tracks.sumOf { it.durationMs.coerceAtLeast(0L) } to tracks.firstOrNull { it.coverUri.isNotBlank() }?.coverUri
    }
    val totalDurationMs = header?.first
    val heroCover = header?.second.orEmpty()

    // Like the playlist / artist / album pages: a fixed bar that takes the title once the header is gone.
    val listState = rememberLazyListState()
    val collapsed = rememberCollapsedTitle(listState, headerItems = 1, thresholdPx = 120)

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            state = listState,
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding().sideInsets()
                .padding(top = DetailTopBarHeight),
            contentPadding = PaddingValues(bottom = bottomContentPadding),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            item(key = "hero") {
                DetailHeader(
                    title = title,
                    cover = { coverSize -> CoverArt(coverUri = heroCover, size = coverSize, cornerRadius = 0.dp, seed = title) },
                    meta = subtitle,
                ) {
                    Text(
                        "$badgeLabel · ${tracks.size} 首" + (totalDurationMs?.takeIf { it > 0 }?.let { " · ${formatTotalDuration(it)}" } ?: ""),
                        style = MaterialTheme.typography.labelMedium,
                        color = c.inkMuted,
                        modifier = Modifier.padding(top = 6.dp),
                    )
                }
            }

            if (tracks.isNotEmpty()) item(key = "play_all") {
                PlayAllBar(count = null, onPlayAll = { onPlayAll(tracks) }, modifier = Modifier.padding(top = 8.dp)) {
                    BarIconButton(CloudyIcons.Shuffle, "随机播放", { onShufflePlay(tracks) }, tint = c.inkSecondary)
                    BarIconButton(CloudyIcons.Download, "存为歌单", { onSaveAsRegularPlaylist(title, tracks) }, tint = c.inkSecondary)
                }
            }

            if (tracks.isEmpty()) {
                item(key = "empty") {
                    EmptyStateView(
                        icon = CloudyIcons.Sparkle,
                        title = "暂无匹配曲目",
                    )
                }
            } else {
                itemsIndexed(tracks, key = { _, t -> t.identityKey }, contentType = { _, _ -> "song" }) { index, track ->
                    val playing = track.identityKey == currentTrackId
                    IndexedTrackRow(
                        index = index,
                        track = track,
                        isPlaying = playing,
                        modifier = Modifier.padding(horizontal = 16.dp),
                        isActuallyPlaying = playing && isActuallyPlaying,
                        isFavorite = track.identityKey in favoriteIds,
                        onClick = { onPlayTrack(track, tracks) },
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

        DetailTopBar(title = title, collapsed = collapsed, onBack = onBack) {
            if (onEditRules != null) BarIconButton(CloudyIcons.Sliders, "编辑规则", onEditRules)
        }
    }
}

// ============================================================================
// 3. ArtistDetailScreen (I03)
// ============================================================================

private enum class ArtistDetailTab(val label: String) {
    ALL_TRACKS("歌曲"),
    ALBUMS("专辑"),
    FAVORITES("喜欢"),
}

@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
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
    bottomContentPadding: androidx.compose.ui.unit.Dp = 110.dp,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    var selectedTab by rememberSaveable(artist.name) { mutableStateOf(ArtistDetailTab.ALL_TRACKS) }
    var showMenu by remember { mutableStateOf(false) }
    val songsState = rememberLazyListState()
    val albumsState = rememberLazyListState()
    val favoritesState = rememberLazyListState()
    fun stateFor(tab: ArtistDetailTab) = when (tab) {
        ArtistDetailTab.ALL_TRACKS -> songsState
        ArtistDetailTab.ALBUMS -> albumsState
        ArtistDetailTab.FAVORITES -> favoritesState
    }
    val listState = stateFor(selectedTab)
    val configuration = LocalConfiguration.current
    val columns = libraryGridColumns(configuration.screenWidthDp)
    val screenHeight = configuration.screenHeightDp.dp
    val statusTop = with(LocalDensity.current) { WindowInsets.statusBars.getTop(this).toDp() }
    val collapsed = rememberCollapsedTitle(listState, headerItems = 1, thresholdPx = with(LocalDensity.current) { 80.dp.roundToPx() })
    val avatar = if (configuration.screenWidthDp < 340 * LocalDensity.current.fontScale) 72.dp else 104.dp
    // Leave enough scroll range for the pinned tabs even with no favourites or just one album.
    val contentHeight = when (selectedTab) {
        ArtistDetailTab.ALL_TRACKS -> 54.dp * artist.tracks.size
        ArtistDetailTab.FAVORITES -> 54.dp * artist.favoriteTracks.size
        ArtistDetailTab.ALBUMS -> (configuration.screenWidthDp.dp / columns) * ((artist.albums.size + columns - 1) / columns)
    }
    val bottom = maxOf(bottomContentPadding, screenHeight - statusTop - DetailTopBarHeight - 60.dp - contentHeight)

    fun androidx.compose.foundation.lazy.LazyListScope.songs(list: List<TrackItem>, prefix: String) {
        items(list, key = { "${prefix}_${it.identityKey}" }, contentType = { "song" }) { track ->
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

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        LazyColumn(
            state = listState,
            modifier = Modifier.fillMaxSize().statusBarsPadding().sideInsets().padding(top = DetailTopBarHeight),
            contentPadding = PaddingValues(bottom = bottom),
        ) {
            // Round portrait beside the name, then the same play-all bar as album and playlist pages.
            item(key = "artist_hero") {
                Box(Modifier.fillMaxWidth()) {
                    // The decorative wash must not size the header in landscape.
                    TopMistWash(Modifier.matchParentSize())
                    Column(Modifier.fillMaxWidth().padding(top = 8.dp)) {
                        Row(
                            Modifier.fillMaxWidth().padding(horizontal = 20.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(16.dp),
                        ) {
                            CoverArt(coverUri = artist.coverUri, size = avatar, cornerRadius = avatar / 2, seed = artist.name)
                            Column(Modifier.weight(1f)) {
                                Text(
                                    text = artist.name,
                                    fontSize = CloudyType.DetailTitle,
                                    lineHeight = 27.sp,
                                    fontWeight = FontWeight.Bold,
                                    color = c.inkPrimary,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                Text(
                                    text = buildString {
                                        append("本地 ${artist.tracks.size} 首")
                                        if (artist.albums.isNotEmpty()) append(" · ${artist.albums.size} 张专辑")
                                        if (artist.favoriteTracks.isNotEmpty()) append(" · 喜欢 ${artist.favoriteTracks.size} 首")
                                    },
                                    fontSize = CloudyType.Secondary,
                                    color = c.inkSecondary,
                                )
                            }
                        }
                        Spacer(Modifier.height(8.dp))
                        PlayAllBar(
                            count = null,
                            onPlayAll = { onPlayAll(artist.tracks) },
                            enabled = artist.tracks.isNotEmpty(),
                        ) {
                            BarIconButton(CloudyIcons.Shuffle, "随机播放", { onShufflePlay(artist.tracks) }, enabled = artist.tracks.isNotEmpty())
                            BarIconButton(CloudyIcons.PlaylistAdd, "全部加入歌单", { onAddAllToPlaylist(artist.tracks) }, enabled = artist.tracks.isNotEmpty())
                        }
                    }
                }
            }

            stickyHeader(key = "artist_tabs") {
                DesktopSegmentedControl(
                    items = ArtistDetailTab.entries.map { it to it.label },
                    selected = selectedTab,
                    onSelect = { next ->
                        if (next != selectedTab) {
                            val target = stateFor(next)
                            if (listState.firstVisibleItemIndex == 0) {
                                target.requestScrollToItem(0, listState.firstVisibleItemScrollOffset)
                            } else if (target.firstVisibleItemIndex == 0) {
                                target.requestScrollToItem(1)
                            }
                            selectedTab = next
                        }
                    },
                    fill = true,
                    minHeight = 40.dp,
                    modifier = Modifier.background(c.background).padding(horizontal = 20.dp, vertical = 10.dp),
                )
            }

            when (selectedTab) {
                ArtistDetailTab.ALL_TRACKS -> {
                    if (artist.tracks.isEmpty()) {
                        item(key = "empty_all") {
                            EmptyStateView(
                                icon = CloudyIcons.Note,
                                title = "暂无歌曲",
                            )
                        }
                    } else {
                        songs(artist.tracks, "all")
                    }
                }

                ArtistDetailTab.ALBUMS -> {
                    if (artist.albums.isEmpty()) {
                        item(key = "empty_albums") {
                            EmptyStateView(
                                icon = CloudyIcons.Disc,
                                title = "暂无专辑",
                            )
                        }
                    } else {
                        items(
                            count = (artist.albums.size + columns - 1) / columns,
                            key = { "artist-album_" + artist.albums[it * columns].key },
                            contentType = { "album-grid" },
                        ) { row ->
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(start = 20.dp, end = 20.dp, top = 8.dp, bottom = 12.dp),
                                horizontalArrangement = Arrangement.spacedBy(12.dp),
                            ) {
                                val first = row * columns
                                for (i in first until minOf(artist.albums.size, first + columns)) {
                                    val album = artist.albums[i]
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
                                repeat((first + columns - artist.albums.size).coerceAtLeast(0)) {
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
                                icon = CloudyIcons.Heart,
                                title = "暂无喜欢的歌曲",
                            )
                        }
                    } else {
                        songs(artist.favoriteTracks, "fav")
                    }
                }

            }
        }

        DetailTopBar(
            title = artist.name,
            collapsed = collapsed,
            onBack = onBack,
            tint = c.inkPrimary,
        ) {
            Box {
                BarIconButton(
                    icon = CloudyIcons.More,
                    contentDescription = "更多",
                    tint = c.inkPrimary,
                    onClick = { showMenu = true },
                )
                CloudyMenuSheet(expanded = showMenu, onDismissRequest = { showMenu = false }) {
                    CloudyMenuItem(label = "随机播放", icon = CloudyIcons.Shuffle, enabled = artist.tracks.isNotEmpty(), onClick = {
                        showMenu = false
                        onShufflePlay(artist.tracks)
                    })
                    CloudyMenuItem(label = "全部加入歌单…", icon = CloudyIcons.PlaylistAdd, enabled = artist.tracks.isNotEmpty(), onClick = {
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
    onAddAllToPlaylist: ((List<TrackItem>) -> Unit)? = null,
    onPlayNext: ((TrackItem) -> Unit)? = null,
    onAddToPlaylist: ((TrackItem) -> Unit)? = null,
    onMore: (TrackItem) -> Unit,
    bottomContentPadding: androidx.compose.ui.unit.Dp = 110.dp,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val discs = remember(SnapshotRef(album.discGroups)) { album.discGroups.entries.sortedBy { it.key } }
    val allTracks = remember(SnapshotRef(discs)) { discs.singleOrNull()?.value ?: discs.flatMap { it.value } }
    val multiDisc = album.discGroups.size > 1
    val listState = rememberLazyListState()
    val collapsed = rememberCollapsedTitle(listState, headerItems = 1, thresholdPx = 120)
    var showMenu by remember { mutableStateOf(false) }
    val artistLinked = !album.isUnknown && !album.isCompilation
    val bestBadge = remember(SnapshotRef(allTracks)) {
        var found: String? = null
        for (track in allTracks) {
            when (track.listBadge()) {
                "Hi-Res" -> return@remember "Hi-Res"
                "SQ" -> found = "SQ"
            }
        }
        found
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
                .statusBarsPadding().sideInsets(),
            contentPadding = PaddingValues(top = DetailTopBarHeight, bottom = bottomContentPadding),
        ) {
            // Header (design 16): cover 132, title 20, album artist in accent, year · count · length · quality.
            item(key = "album_hero") {
                DetailHeader(
                    title = album.title,
                    cover = { coverSize ->
                        CoverArt(
                            coverUri = album.coverUri,
                            size = coverSize,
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
                        icon = CloudyIcons.Shuffle,
                        contentDescription = "随机播放",
                        tint = c.inkSecondary,
                        enabled = allTracks.isNotEmpty(),
                        onClick = { onPlayAlbum(allTracks.shuffled()) },
                    )
                    BarIconButton(
                        icon = CloudyIcons.Download,
                        contentDescription = "下载整张专辑",
                        tint = c.inkSecondary,
                        enabled = allTracks.isNotEmpty(),
                        onClick = { onDownloadAlbum(album) },
                    )
                    BarIconButton(
                        icon = if (isAlbumFavorited) CloudyIcons.HeartFilled else CloudyIcons.Heart,
                        contentDescription = if (isAlbumFavorited) "取消收藏专辑" else "收藏专辑",
                        tint = if (isAlbumFavorited) c.heart else c.inkSecondary,
                        enabled = allTracks.isNotEmpty(),
                        modifier = Modifier.heartBounce(isAlbumFavorited),
                        onClick = withTapFeedback { onToggleFavoriteAlbum(album) },
                    )
                }
            }

            // Disc Groups & Tracks
            if (allTracks.isEmpty()) {
                item(key = "album_empty") {
                    EmptyStateView(
                        icon = CloudyIcons.Disc,
                        title = "专辑暂无曲目",
                    )
                }
            } else {
                discs.forEach { (discNum, discTracks) ->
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
                                    imageVector = CloudyIcons.Disc,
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

                    itemsIndexed(discTracks, key = { _, t -> "disc_${discNum}_${t.identityKey}" }, contentType = { _, _ -> "song" }) { index, track ->
                        val playing = track.identityKey == currentTrackId
                        IndexedTrackRow(
                            index = if (track.trackNumber > 0) track.trackNumber - 1 else index,
                            track = track,
                            isPlaying = playing,
                            isActuallyPlaying = playing && isActuallyPlaying,
                            isFavorite = track.identityKey in favoriteIds,
                            onClick = { onPlayTrack(track, allTracks) },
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
                BarIconButton(icon = CloudyIcons.More, contentDescription = "更多", onClick = { showMenu = true })
                CloudyMenuSheet(expanded = showMenu, onDismissRequest = { showMenu = false }) {
                    CloudyMenuItem(label = "随机播放", icon = CloudyIcons.Shuffle, enabled = allTracks.isNotEmpty(), onClick = {
                        showMenu = false
                        onPlayAlbum(allTracks.shuffled())
                    })
                    if (artistLinked) {
                        CloudyMenuItem(label = "查看歌手「${album.albumArtist}」", icon = CloudyIcons.Mine, onClick = {
                            showMenu = false
                            onOpenArtist(album.albumArtist)
                        })
                    }
                    CloudyMenuItem(label = if (isAlbumFavorited) "取消收藏专辑" else "收藏整张专辑", icon = CloudyIcons.Heart, enabled = allTracks.isNotEmpty(), onClick = withTapFeedback {
                        showMenu = false
                        onToggleFavoriteAlbum(album)
                    })
                    if (onAddAllToPlaylist != null) {
                        CloudyMenuItem(label = "全部加入歌单…", icon = CloudyIcons.PlaylistAdd, enabled = allTracks.isNotEmpty(), onClick = {
                            showMenu = false
                            onAddAllToPlaylist(allTracks)
                        })
                    }
                    CloudyMenuItem(label = "下载整张专辑", icon = CloudyIcons.Download, enabled = allTracks.isNotEmpty(), onClick = {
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

private fun autoSmartPlaylistIcon(type: AutoSmartPlaylistType): ImageVector = when (type) {
    AutoSmartPlaylistType.RECENT_ADDED -> CloudyIcons.PlaylistAdd
    AutoSmartPlaylistType.RECENT_PLAYED -> CloudyIcons.Clock
    AutoSmartPlaylistType.MOST_PLAYED -> CloudyIcons.TrendingUp
    AutoSmartPlaylistType.RECENT_FAVORITED -> CloudyIcons.HeartFilled
    AutoSmartPlaylistType.LONG_UNPLAYED -> CloudyIcons.HourglassEmpty
    AutoSmartPlaylistType.NEVER_PLAYED -> CloudyIcons.Star
    AutoSmartPlaylistType.LOSSLESS -> CloudyIcons.Wave
    AutoSmartPlaylistType.HI_RES -> CloudyIcons.Shield
    AutoSmartPlaylistType.DOWNLOADED -> CloudyIcons.Download
    AutoSmartPlaylistType.LOCAL -> CloudyIcons.Folder
    AutoSmartPlaylistType.RECENT_REPEATED -> CloudyIcons.Repeat
    AutoSmartPlaylistType.TODAY_RECOMMEND -> CloudyIcons.Sparkle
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
