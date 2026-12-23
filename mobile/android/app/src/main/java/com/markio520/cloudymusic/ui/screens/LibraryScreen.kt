@file:OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)

package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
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
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.ui.platform.LocalDensity
import com.markio520.cloudymusic.model.albumsMatching
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.FolderOpen
import androidx.compose.material.icons.rounded.KeyboardArrowDown
import androidx.compose.material.icons.rounded.Person
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.AlbumSummary
import com.markio520.cloudymusic.model.librarySource
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.AlbumGalleryCard
import com.markio520.cloudymusic.ui.components.mistHeaderBackground
import com.markio520.cloudymusic.ui.components.EmptyMusicLibrary
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.components.TrackRowSkeleton
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme

/**
 * Where the library is shown: as the 音乐库 tab (歌曲 / 专辑 / 歌手 / 歌单), or as a single-purpose
 * browser opened from 我的 → 本地与扫描 (文件夹) / 音源管理 (来源).
 */
enum class LibraryBrowse(val title: String, val segment: String) {
    FOLDERS("按文件夹浏览", "folders"),
    SOURCES("按来源浏览", "sources"),
}

private val librarySegments = listOf("songs" to "歌曲", "albums" to "专辑", "artists" to "歌手", "playlists" to "歌单")

@Composable
fun LibraryScreen(
    ui: MainUiState,
    currentPlayingKey: String?,
    isPlaying: Boolean,
    bottomContentPadding: Dp,
    onQueryChange: (String) -> Unit,
    onAddMusic: () -> Unit,
    onOpenPrivateCloud: () -> Unit,
    onPlayTracks: (List<TrackItem>, Int) -> Unit,
    onOpenAlbum: (AlbumSummary) -> Unit,
    onOpenArtistCollection: (String, List<TrackItem>) -> Unit,
    onOpenSourceCollection: (String, List<TrackItem>) -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onPlayNext: (TrackItem) -> Unit,
    onRequestAddToPlaylist: (TrackItem) -> Unit,
    onOpenScanManage: () -> Unit = {},
    onUpdateCategoryPrefs: (String, com.markio520.cloudymusic.data.local.CategorySortFilterPrefs) -> Unit = { _, _ -> },
    onAppendToQueue: (List<TrackItem>) -> Unit = {},
    onBatchFavorite: (List<TrackItem>) -> Unit = {},
    onBatchAddToPlaylist: (List<TrackItem>) -> Unit = {},
    onBatchDownload: (List<TrackItem>) -> Unit = {},
    onBatchRemoveFromLibrary: (List<TrackItem>) -> Unit = {},
    onOpenTrackActions: (TrackItem) -> Unit = {},
    browse: LibraryBrowse? = null,
    onBack: () -> Unit = {},
    onOpenFavorites: () -> Unit = {},
    onOpenSmartPlaylists: () -> Unit = {},
    onOpenPlaylist: (com.markio520.cloudymusic.model.PlaylistItem) -> Unit = {},
    onCreatePlaylist: (String) -> Unit = {},
    onRenamePlaylist: (String, String) -> Unit = { _, _ -> },
    onDeletePlaylist: (String) -> Unit = {},
    onImportPlaylistFile: () -> Unit = {},
    onPinPlaylist: ((com.markio520.cloudymusic.model.PlaylistItem) -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    var tabSegment by androidx.compose.runtime.saveable.rememberSaveable { mutableStateOf("songs") }
    val segTab = browse?.segment ?: tabSegment
    val playlistEdit = rememberPlaylistEditState()
    var showPlaylistAddMenu by remember { mutableStateOf(false) }
    var currentFolderPath by androidx.compose.runtime.saveable.rememberSaveable { mutableStateOf("") }
    var showSortFilterSheet by remember { mutableStateOf(false) }
    var batchState by remember { mutableStateOf(com.markio520.cloudymusic.model.BatchSelectionState()) }

    // Playlists have no sort/filter prefs of their own; keep the song prefs untouched for them.
    val categoryKey = if (segTab == "playlists") "songs" else segTab
    val prefs = ui.categorySortFilter[categoryKey] ?: com.markio520.cloudymusic.data.local.CategorySortFilterPrefs()
    val recentTimeMap = remember(ui.recentEntries) {
        ui.recentEntries.associate { (track, ts) -> track.identityKey to ts }
    }
    val q = ui.libraryQuery.trim()
    val sortedTracks = remember(ui.localTracks, prefs, recentTimeMap, ui.mediaStoreExtra, q) {
        val matching = if (q.isEmpty()) ui.localTracks else ui.localTracks.filter {
            it.title.contains(q, ignoreCase = true) ||
                it.artist.contains(q, ignoreCase = true) ||
                it.album.contains(q, ignoreCase = true)
        }
        com.markio520.cloudymusic.data.local.LibraryManager.sortAndFilterTracks(
            tracks = matching,
            prefs = prefs,
            recentPlayTimes = recentTimeMap,
            trackFileSizes = ui.mediaStoreExtra.fileSizes,
            trackNumbers = ui.mediaStoreExtra.trackNumbers,
        )
    }

    val folderRoot = remember(sortedTracks, ui.mediaStoreExtra.folderPaths) {
        com.markio520.cloudymusic.data.local.LibraryManager.buildFolderTree(sortedTracks, ui.mediaStoreExtra.folderPaths)
    }
    val (currentSubFolders, currentFolderTracks) = remember(folderRoot, currentFolderPath) {
        com.markio520.cloudymusic.data.local.LibraryManager.getFolderContents(folderRoot, currentFolderPath)
    }
    val activeBatchTracks = if (segTab == "folders") currentFolderTracks else sortedTracks
    androidx.compose.runtime.LaunchedEffect(activeBatchTracks, batchState.active) {
        if (batchState.active) {
            batchState = batchState.pruneToVisible(activeBatchTracks).state
        }
    }

    val albums = remember(ui.localTracks, sortedTracks, prefs) {
        ui.localTracks.albumsMatching(sortedTracks)
            .let { list ->
                if (prefs.sortField == com.markio520.cloudymusic.data.local.LibrarySortField.TITLE ||
                    prefs.sortField == com.markio520.cloudymusic.data.local.LibrarySortField.ALBUM
                ) {
                    if (prefs.ascending) list.sortedBy { it.name.lowercase() } else list.sortedByDescending { it.name.lowercase() }
                } else list
            }
    }

    val artists = remember(sortedTracks, prefs) {
        val groups = sortedTracks.groupBy { it.artist.ifBlank { "未知艺术家" } }.entries.toList()
        if (prefs.sortField == com.markio520.cloudymusic.data.local.LibrarySortField.ARTIST ||
            prefs.sortField == com.markio520.cloudymusic.data.local.LibrarySortField.TITLE
        ) {
            if (prefs.ascending) groups.sortedBy { it.key.lowercase() } else groups.sortedByDescending { it.key.lowercase() }
        } else groups
    }

    val sources = remember(sortedTracks) {
        sortedTracks.groupBy { it.librarySource() }.entries.toList()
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
            // Page header: 音乐库 (tab) or a back-navigable browser title
            stickyHeader {
                // Same backdrop as the page (colour + top mist) so the header has no visible edge (design 03).
                val statusTop = WindowInsets.statusBars.getTop(LocalDensity.current).toFloat()
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .mistHeaderBackground(c, statusTop)
                        .padding(start = if (browse != null) 8.dp else 20.dp, end = 12.dp, top = 10.dp, bottom = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        if (browse != null) {
                            IconButton(onClick = onBack) {
                                Icon(Icons.AutoMirrored.Rounded.ArrowBack, contentDescription = "返回", tint = c.inkPrimary)
                            }
                        }
                        Text(
                            text = browse?.title ?: "音乐库",
                            style = if (browse != null) MaterialTheme.typography.titleLarge else MaterialTheme.typography.displaySmall,
                            color = c.inkPrimary,
                        )
                    }
                    if (browse == null) Box {
                        IconButton(onClick = {
                            if (segTab == "playlists") showPlaylistAddMenu = true else onAddMusic()
                        }) {
                            Icon(Icons.Rounded.Add, contentDescription = if (segTab == "playlists") "新建或导入歌单" else "添加音乐", tint = c.inkPrimary)
                        }
                        com.markio520.cloudymusic.ui.components.CloudyDropdownMenu(
                            expanded = showPlaylistAddMenu,
                            onDismissRequest = { showPlaylistAddMenu = false },
                        ) {
                            com.markio520.cloudymusic.ui.components.CloudyMenuItem(label = "新建歌单…", icon = Icons.Rounded.Add, onClick = {
                                showPlaylistAddMenu = false
                                playlistEdit.creating = true
                            })
                            com.markio520.cloudymusic.ui.components.CloudyMenuItem(label = "导入歌单文件…", icon = Icons.Rounded.FolderOpen, onClick = {
                                showPlaylistAddMenu = false
                                onImportPlaylistFile()
                            })
                        }
                    }
                }
            }

            if (browse == null) {
                item {
                    DesktopSegmentedControl(
                        items = librarySegments,
                        selected = tabSegment,
                        onSelect = {
                            tabSegment = it
                            batchState = batchState.exit()
                        },
                        fill = true,
                        modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 2.dp, bottom = 8.dp),
                    )
                }
            }

            if (segTab == "playlists") {
                libraryPlaylistItems(
                    playlists = ui.playlists,
                    importedIds = ui.playlistImportRecords.keys,
                    favoriteCount = ui.favoriteTracks.size,
                    edit = playlistEdit,
                    onOpenFavorites = onOpenFavorites,
                    onOpenSmartPlaylists = onOpenSmartPlaylists,
                    onOpenPlaylist = onOpenPlaylist,
                    onImportPlaylistFile = onImportPlaylistFile,
                    onPinPlaylist = onPinPlaylist,
                )
            } else             if (ui.localTracks.isNotEmpty()) {
                // Library filtering stays local and leaves global search untouched.
                item {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 18.dp, vertical = 4.dp)
                            .height(44.dp)
                            .clip(CircleShape)
                            .background(c.surface)
                            .border(1.dp, c.hairline, CircleShape)
                            .padding(start = 14.dp, end = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(
                            imageVector = Icons.Rounded.Search,
                            contentDescription = null,
                            tint = c.inkMuted,
                            modifier = Modifier.size(18.dp),
                        )
                        Spacer(Modifier.width(8.dp))
                        Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                            if (ui.libraryQuery.isEmpty()) {
                                Text("筛选歌曲、歌手或专辑", fontSize = 13.sp, color = c.inkMuted)
                            }
                            BasicTextField(
                                value = ui.libraryQuery,
                                onValueChange = onQueryChange,
                                singleLine = true,
                                textStyle = MaterialTheme.typography.bodyLarge.copy(color = c.inkPrimary),
                                cursorBrush = SolidColor(c.accent),
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                        if (ui.libraryQuery.isNotEmpty()) {
                            IconButton(onClick = { onQueryChange("") }, modifier = Modifier.size(36.dp)) {
                                Icon(Icons.Rounded.Close, contentDescription = "清空筛选", tint = c.inkMuted, modifier = Modifier.size(17.dp))
                            }
                        }
                    }
                    Spacer(Modifier.height(10.dp))
                }

                // Sort/Filter & Batch toolbar for the active segment
                item {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 18.dp, vertical = 4.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Row(
                                modifier = Modifier
                                    .clip(CircleShape)
                                    .clickable { showSortFilterSheet = true }
                                    .padding(horizontal = 8.dp, vertical = 4.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                val filterTag = buildString {
                                    append(prefs.sortField.label)
                                    append(if (prefs.ascending) "↑" else "↓")
                                    if (prefs.qualityFilter != com.markio520.cloudymusic.data.local.LibraryQualityFilter.ALL) {
                                        append(" · ${prefs.qualityFilter.label}")
                                    }
                                    if (prefs.formatFilter.isNotBlank()) {
                                        append(" · ${prefs.formatFilter}")
                                    }
                                }
                                Text(
                                    text = filterTag,
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = c.inkSecondary,
                                )
                                Icon(
                                    imageVector = Icons.Rounded.KeyboardArrowDown,
                                    contentDescription = "排序与筛选",
                                    tint = c.inkSecondary,
                                    modifier = Modifier.size(15.dp),
                                )
                            }
                            if ((segTab == "songs" || segTab == "folders") && activeBatchTracks.isNotEmpty()) {
                                Text(
                                    text = if (batchState.active) "退出批量" else "批量操作",
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = c.accent,
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .clickable {
                                            batchState = if (batchState.active) batchState.exit() else batchState.enter()
                                        }
                                        .padding(horizontal = 8.dp, vertical = 4.dp),
                                )
                            }
                        }
                        if (batchState.active) {
                            val selectedOrdered = batchState.orderedSelected(activeBatchTracks)
                            com.markio520.cloudymusic.ui.components.BatchActionBar(
                                selectedCount = selectedOrdered.size,
                                totalVisibleCount = activeBatchTracks.size,
                                onToggleSelectAll = { batchState = batchState.toggleSelectAll(activeBatchTracks) },
                                onExit = { batchState = batchState.exit() },
                                onPlayNext = {
                                    selectedOrdered.asReversed().forEach(onPlayNext)
                                    batchState = batchState.exit()
                                },
                                onAppendToQueue = {
                                    onAppendToQueue(selectedOrdered)
                                    batchState = batchState.exit()
                                },
                                onAddToPlaylist = {
                                    onBatchAddToPlaylist(selectedOrdered)
                                    batchState = batchState.exit()
                                },
                                onFavorite = {
                                    onBatchFavorite(selectedOrdered)
                                    batchState = batchState.exit()
                                },
                                onDownload = {
                                    onBatchDownload(selectedOrdered)
                                    batchState = batchState.exit()
                                },
                                onRemove = {
                                    onBatchRemoveFromLibrary(selectedOrdered)
                                    batchState = batchState.exit()
                                },
                                removeLabel = "移出曲库",
                            )
                        }
                    }
                    Spacer(Modifier.height(6.dp))
                }

            }
            if (segTab == "playlists") {
                // Rendered above together with the header.
            } else if (ui.isScanningLocal && ui.localTracks.isEmpty()) {
                items(5) { TrackRowSkeleton() }
            } else if (ui.localTracks.isEmpty()) {
                item {
                    EmptyMusicLibrary(onAddMusic, onOpenPrivateCloud)
                }
            } else if (sortedTracks.isEmpty()) {
                item {
                    EmptyStateView(title = "未找到匹配曲目", subtitle = "试试其他关键词，或清空筛选。")
                }
            } else {
                when (segTab) {
                    "albums" -> {
                        // 2×2 High-Aesthetic Album Gallery Grid
                        if (albums.isEmpty()) item {
                            EmptyStateView(title = "没有可识别的专辑", subtitle = "切换到歌曲查看当前曲目。")
                        }
                        val chunked = albums.chunked(2)
                        items(chunked) { pair ->
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 18.dp, vertical = 7.dp),
                                horizontalArrangement = Arrangement.spacedBy(12.dp),
                            ) {
                                pair.forEach { album ->
                                    AlbumGalleryCard(
                                        title = album.name,
                                        subtitle = "${album.artist} · ${album.tracks.size} 首",
                                        coverUri = album.coverUri,
                                        qualityBadge = album.qualityBadge,
                                        showPlayOverlay = true,
                                        onClick = { onOpenAlbum(album) },
                                        onPlayClick = { onPlayTracks(album.tracks, 0) },
                                        modifier = Modifier.weight(1f),
                                    )
                                }
                                if (pair.size == 1) Spacer(Modifier.weight(1f))
                            }
                        }
                    }
                    "songs" -> {
                        itemsIndexed(sortedTracks, key = { _, t -> "lib_${t.identityKey}" }) { idx, track ->
                            val selected = track.identityKey in batchState.selectedKeys
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                if (batchState.active) {
                                    androidx.compose.material3.Checkbox(
                                        checked = selected,
                                        onCheckedChange = { batchState = batchState.toggle(track.identityKey) },
                                    )
                                }
                                Box(Modifier.weight(1f)) {
                                    TrackRow(
                                        track = track,
                                        isPlaying = track.identityKey == currentPlayingKey,
                                        isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                                        isFavorite = track.identityKey in ui.favoriteKeys,
                                        onClick = {
                                            if (batchState.active) batchState = batchState.toggle(track.identityKey)
                                            else onPlayTracks(sortedTracks, idx)
                                        },
                                        onToggleFavorite = { onToggleFavorite(track) },
                                        onPlayNext = { onPlayNext(track) },
                                        onAddToPlaylist = { onRequestAddToPlaylist(track) },
                                        onMoreClick = { onOpenTrackActions(track) },
                                    )
                                }
                            }
                        }
                    }
                    "artists" -> {
                        items(artists, key = { "art_${it.key}" }) { (artist, tracks) ->
                            GlassCard(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 18.dp, vertical = 5.dp),
                                cornerRadius = CloudyCorners.Card,
                                padding = 13.dp,
                                onClick = { onOpenArtistCollection(artist, tracks) },
                            ) {
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Box(
                                        modifier = Modifier
                                            .size(40.dp)
                                            .clip(CircleShape)
                                            .background(c.accentSoft),
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Icon(Icons.Rounded.Person, contentDescription = null, tint = c.accent, modifier = Modifier.size(20.dp))
                                    }
                                    Spacer(Modifier.width(12.dp))
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(artist, style = MaterialTheme.typography.titleMedium, color = c.inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                        Text("${tracks.size} 首歌曲", style = MaterialTheme.typography.labelMedium, color = c.inkSecondary)
                                    }
                                    Icon(Icons.Rounded.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(18.dp))
                                }
                            }
                        }
                    }
                    "folders" -> {
                        // L01 Folder Hierarchy Browser
                        if (currentFolderPath.isNotBlank()) {
                            item {
                                val currentNode = com.markio520.cloudymusic.data.local.LibraryManager.findFolder(folderRoot, currentFolderPath)
                                val allInFolder = currentNode?.let {
                                    com.markio520.cloudymusic.data.local.LibraryManager.collectAllTracks(it)
                                }.orEmpty()
                                GlassCard(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(horizontal = 18.dp, vertical = 4.dp),
                                    cornerRadius = CloudyCorners.Card,
                                    padding = 12.dp,
                                ) {
                                    Row(
                                        modifier = Modifier.fillMaxWidth(),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.SpaceBetween,
                                    ) {
                                        Column(Modifier.weight(1f)) {
                                            Text(currentFolderPath, fontSize = 13.5.sp, fontWeight = FontWeight.Bold, color = c.inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                            Text("共 ${allInFolder.size} 首歌曲", fontSize = 11.5.sp, color = c.inkSecondary)
                                        }
                                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                            if (allInFolder.isNotEmpty()) {
                                                Text(
                                                    text = "播放全部",
                                                    fontSize = 12.5.sp,
                                                    fontWeight = FontWeight.SemiBold,
                                                    color = c.accent,
                                                    modifier = Modifier
                                                        .clip(CircleShape)
                                                        .clickable { onPlayTracks(allInFolder, 0) }
                                                        .padding(horizontal = 8.dp, vertical = 4.dp),
                                                )
                                            }
                                            Text(
                                                text = "返回上级",
                                                fontSize = 12.5.sp,
                                                color = c.inkSecondary,
                                                modifier = Modifier
                                                    .clip(CircleShape)
                                                    .clickable {
                                                        currentFolderPath = com.markio520.cloudymusic.data.local.LibraryManager.getParentFolderPath(currentFolderPath)
                                                    }
                                                    .padding(horizontal = 8.dp, vertical = 4.dp),
                                            )
                                        }
                                    }
                                }
                            }
                        }
                        items(currentSubFolders, key = { "folder_${it.path}" }) { folder ->
                            GlassCard(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 18.dp, vertical = 5.dp),
                                cornerRadius = CloudyCorners.Card,
                                padding = 13.dp,
                                onClick = { currentFolderPath = folder.path },
                            ) {
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Box(
                                        modifier = Modifier
                                            .size(40.dp)
                                            .clip(RoundedCornerShape(12.dp))
                                            .background(c.accentSoft),
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Icon(Icons.Rounded.FolderOpen, contentDescription = null, tint = c.accent, modifier = Modifier.size(20.dp))
                                    }
                                    Spacer(Modifier.width(12.dp))
                                    Column(Modifier.weight(1f)) {
                                        Text(folder.name, style = MaterialTheme.typography.titleMedium, color = c.inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                        Text("${folder.trackCount} 首歌曲", style = MaterialTheme.typography.labelMedium, color = c.inkSecondary)
                                    }
                                    Icon(Icons.Rounded.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(18.dp))
                                }
                            }
                        }
                        itemsIndexed(currentFolderTracks, key = { _, t -> "ftrack_${t.identityKey}" }) { idx, track ->
                            val selected = track.identityKey in batchState.selectedKeys
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                if (batchState.active) {
                                    androidx.compose.material3.Checkbox(
                                        checked = selected,
                                        onCheckedChange = { batchState = batchState.toggle(track.identityKey) },
                                    )
                                }
                                Box(Modifier.weight(1f)) {
                                    TrackRow(
                                        track = track,
                                        isPlaying = track.identityKey == currentPlayingKey,
                                        isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                                        isFavorite = track.identityKey in ui.favoriteKeys,
                                        onClick = {
                                            if (batchState.active) batchState = batchState.toggle(track.identityKey)
                                            else onPlayTracks(currentFolderTracks, idx)
                                        },
                                        onToggleFavorite = { onToggleFavorite(track) },
                                        onPlayNext = { onPlayNext(track) },
                                        onAddToPlaylist = { onRequestAddToPlaylist(track) },
                                        onMoreClick = { onOpenTrackActions(track) },
                                    )
                                }
                            }
                        }
                    }
                    "sources" -> {
                        items(sources, key = { "source_${it.key}" }) { (sourceName, tracks) ->
                            GlassCard(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 18.dp, vertical = 5.dp),
                                cornerRadius = CloudyCorners.Card,
                                padding = 14.dp,
                                onClick = { onOpenSourceCollection(sourceName, tracks) },
                            ) {
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Box(
                                        modifier = Modifier
                                            .size(40.dp)
                                            .clip(RoundedCornerShape(12.dp))
                                            .background(c.tileGreen),
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Icon(Icons.Rounded.FolderOpen, contentDescription = null, tint = c.emerald, modifier = Modifier.size(20.dp))
                                    }
                                    Spacer(Modifier.width(12.dp))
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(sourceName, style = MaterialTheme.typography.titleMedium, color = c.inkPrimary)
                                        Text("${tracks.size} 首本地音频", style = MaterialTheme.typography.labelMedium, color = c.inkSecondary)
                                    }
                                    Icon(Icons.Rounded.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(18.dp))
                                }
                            }
                        }
                    }
                }
            }
        }

        PlaylistEditDialogs(
            edit = playlistEdit,
            onCreatePlaylist = onCreatePlaylist,
            onRenamePlaylist = onRenamePlaylist,
            onDeletePlaylist = onDeletePlaylist,
        )

        if (showSortFilterSheet) {
            androidx.compose.material3.AlertDialog(
                onDismissRequest = { showSortFilterSheet = false },
                title = { Text("排序与筛选（仅当前分类生效）") },
                text = {
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Text("排序方式", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
                        com.markio520.cloudymusic.data.local.LibrarySortField.entries.chunked(2).forEach { pair ->
                            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                pair.forEach { field ->
                                    val active = prefs.sortField == field
                                    Box(
                                        modifier = Modifier
                                            .weight(1f)
                                            .clip(RoundedCornerShape(CloudyCorners.Small))
                                            .background(if (active) c.accent.copy(alpha = 0.14f) else c.hoverVeil)
                                            .clickable {
                                                val nextAsc = if (active) !prefs.ascending else (field == com.markio520.cloudymusic.data.local.LibrarySortField.TITLE || field == com.markio520.cloudymusic.data.local.LibrarySortField.ARTIST || field == com.markio520.cloudymusic.data.local.LibrarySortField.ALBUM || field == com.markio520.cloudymusic.data.local.LibrarySortField.ALBUM_TRACK_ORDER)
                                                onUpdateCategoryPrefs(categoryKey, prefs.copy(sortField = field, ascending = nextAsc))
                                            }
                                            .padding(horizontal = 10.dp, vertical = 8.dp),
                                    ) {
                                        Text(
                                            text = field.label + if (active) (if (prefs.ascending) " ↑" else " ↓") else "",
                                            fontSize = 12.sp,
                                            color = if (active) c.accent else c.inkPrimary,
                                        )
                                    }
                                }
                            }
                        }
                        Text("音质筛选", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
                        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            com.markio520.cloudymusic.data.local.LibraryQualityFilter.entries.forEach { qf ->
                                val active = prefs.qualityFilter == qf
                                Box(
                                    modifier = Modifier
                                        .weight(1f)
                                        .clip(CircleShape)
                                        .background(if (active) c.accent else c.hoverVeil)
                                        .clickable { onUpdateCategoryPrefs(categoryKey, prefs.copy(qualityFilter = qf)) }
                                        .padding(vertical = 7.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(qf.label, fontSize = 12.sp, color = if (active) androidx.compose.ui.graphics.Color.White else c.inkPrimary)
                                }
                            }
                        }
                        Text("音频格式", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
                        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            listOf("" to "全部", "FLAC" to "FLAC", "WAV" to "WAV", "MP3" to "MP3", "M4A" to "M4A").forEach { (fmt, lbl) ->
                                val active = prefs.formatFilter.equals(fmt, ignoreCase = true)
                                Box(
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .background(if (active) c.accent else c.hoverVeil)
                                        .clickable { onUpdateCategoryPrefs(categoryKey, prefs.copy(formatFilter = fmt)) }
                                        .padding(horizontal = 10.dp, vertical = 6.dp),
                                ) {
                                    Text(lbl, fontSize = 11.5.sp, color = if (active) androidx.compose.ui.graphics.Color.White else c.inkPrimary)
                                }
                            }
                        }
                    }
                },
                confirmButton = {
                    androidx.compose.material3.TextButton(onClick = { showSortFilterSheet = false }) {
                        Text("完成", color = c.accent)
                    }
                },
            )
        }
    }
}

/** Entry row used by 本地与扫描 / 音源管理 to open the folder / source browsers moved out of 音乐库. */
@Composable
fun LibraryBrowseEntry(title: String, subtitle: String, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    GlassCard(
        modifier = Modifier.fillMaxWidth(),
        cornerRadius = CloudyCorners.Pane,
        padding = 14.dp,
        onClick = onClick,
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(Icons.Rounded.FolderOpen, contentDescription = null, tint = c.accent, modifier = Modifier.size(20.dp))
            Spacer(Modifier.width(12.dp))
            Column(Modifier.weight(1f)) {
                Text(title, style = MaterialTheme.typography.bodyLarge, color = c.inkPrimary)
                Text(subtitle, style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
            }
            Icon(Icons.Rounded.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(18.dp))
        }
    }
}
