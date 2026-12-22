package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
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
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.PlaylistAdd
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.FileOpen
import androidx.compose.material.icons.rounded.FolderOpen
import androidx.compose.material.icons.rounded.KeyboardArrowDown
import androidx.compose.material.icons.rounded.Person
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.UploadFile
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.AlbumSummary
import com.markio520.cloudymusic.model.SearchScope
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.components.AlbumGalleryCard
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyDropdownMenu
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.components.TrackRowSkeleton
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme

@Composable
fun LibraryScreen(
    ui: MainUiState,
    currentPlayingKey: String?,
    isPlaying: Boolean,
    bottomContentPadding: Dp,
    onOpenDiscover: () -> Unit,
    onOpenSearch: () -> Unit,
    onPlayPrivateFm: () -> Unit,
    onQueryChange: (String) -> Unit,
    onCycleSearchScope: () -> Unit,
    onSearchSubmit: () -> Unit,
    onScanLocal: () -> Unit,
    onImportSafAudio: () -> Unit,
    onImportSafFolder: () -> Unit,
    onImportPlaylistFile: () -> Unit,
    onCreatePlaylist: (String) -> Unit,
    onPlayTracks: (List<TrackItem>, Int) -> Unit,
    onOpenAlbum: (AlbumSummary) -> Unit,
    onOpenArtistCollection: (String, List<TrackItem>) -> Unit,
    onOpenFolderCollection: (String, List<TrackItem>) -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onPlayNext: (TrackItem) -> Unit,
    onRequestAddToPlaylist: (TrackItem) -> Unit,
    onOpenSources: () -> Unit,
) {
    val c = CloudyTheme.colors
    var segTab by remember { mutableIntStateOf(0) } // 0: 专辑 1: 歌曲 2: 歌手 3: 目录
    var sortByName by remember { mutableStateOf(false) }
    var showPlusMenu by remember { mutableStateOf(false) }
    var showCreatePlaylistDialog by remember { mutableStateOf(false) }
    var newPlaylistName by remember { mutableStateOf("") }

    val q = ui.searchQuery.trim()
    val localMatches = remember(q, ui.localTracks) {
        if (q.isEmpty()) emptyList() else {
            ui.localTracks.filter {
                it.title.contains(q, ignoreCase = true) ||
                    it.artist.contains(q, ignoreCase = true) ||
                    it.album.contains(q, ignoreCase = true)
            }
        }
    }

    val sortedTracks = remember(ui.localTracks, sortByName) {
        if (sortByName) ui.localTracks.sortedBy { it.title.lowercase() } else ui.localTracks
    }

    val albums = remember(sortedTracks, sortByName) {
        sortedTracks
            .groupBy { it.album.ifBlank { "未知专辑" } }
            .entries
            .map { (albumName, tracks) ->
                AlbumSummary(
                    name = albumName,
                    artist = tracks.firstOrNull()?.artist ?: "未知艺术家",
                    coverUri = tracks.firstOrNull { it.coverUri.isNotBlank() }?.coverUri.orEmpty(),
                    qualityBadge = tracks.firstOrNull()?.qualityBadge ?: "SQ",
                    tracks = tracks,
                )
            }
            .let { list -> if (sortByName) list.sortedBy { it.name.lowercase() } else list }
    }

    val artists = remember(sortedTracks) {
        sortedTracks
            .groupBy { it.artist.ifBlank { "未知艺术家" } }
            .entries
            .sortedByDescending { it.value.size }
    }

    val folders = remember(ui.localTracks) {
        ui.localTracks.groupBy { track ->
            when {
                track.uri.startsWith("content://com.android.externalstorage") -> "SAF 手动导入音频"
                track.qualityBadge == "Hi-Res" || track.qualityBadge == "SQ" -> "本机无损目录"
                else -> "本机音频曲库"
            }
        }.entries.toList()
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
            // Top Nav: 发现 / 音乐库 (active) / 私人FM + Circular '+' Quick Action
            item {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(start = 18.dp, end = 18.dp, top = 12.dp, bottom = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Row(
                        verticalAlignment = Alignment.Bottom,
                        horizontalArrangement = Arrangement.spacedBy(18.dp),
                    ) {
                        Text(
                            text = "发现",
                            fontSize = 15.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = c.inkSecondary,
                            modifier = Modifier
                                .clickable(
                                    interactionSource = remember { MutableInteractionSource() },
                                    indication = null,
                                    onClick = onOpenDiscover,
                                )
                                .padding(bottom = 1.dp),
                        )
                        Text(
                            text = "音乐库",
                            fontSize = 22.sp,
                            fontWeight = FontWeight.ExtraBold,
                            letterSpacing = (-0.4).sp,
                            color = c.inkPrimary,
                        )
                        Text(
                            text = "私人FM",
                            fontSize = 15.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = c.inkSecondary,
                            modifier = Modifier
                                .clickable(
                                    interactionSource = remember { MutableInteractionSource() },
                                    indication = null,
                                    onClick = onPlayPrivateFm,
                                )
                                .padding(bottom = 1.dp),
                        )
                    }
                    Box {
                        CircularIconButton(
                            icon = Icons.Rounded.Add,
                            contentDescription = "扫描与导入",
                            onClick = { showPlusMenu = true },
                        )
                        CloudyDropdownMenu(expanded = showPlusMenu, onDismissRequest = { showPlusMenu = false }) {
                            CloudyMenuItem(
                                label = "扫描本机音乐",
                                icon = Icons.Rounded.Refresh,
                                onClick = {
                                    showPlusMenu = false
                                    onScanLocal()
                                },
                            )
                            CloudyMenuItem(
                                label = "导入本地文件夹",
                                icon = Icons.Rounded.FolderOpen,
                                onClick = {
                                    showPlusMenu = false
                                    onImportSafFolder()
                                },
                            )
                            CloudyMenuItem(
                                label = "SAF 选取音频文件",
                                icon = Icons.Rounded.FileOpen,
                                onClick = {
                                    showPlusMenu = false
                                    onImportSafAudio()
                                },
                            )
                            CloudyMenuItem(
                                label = "导入歌单文件",
                                icon = Icons.Rounded.UploadFile,
                                onClick = {
                                    showPlusMenu = false
                                    onImportPlaylistFile()
                                },
                            )
                            CloudyMenuItem(
                                label = "新建歌单",
                                icon = Icons.AutoMirrored.Rounded.PlaylistAdd,
                                onClick = {
                                    showPlusMenu = false
                                    showCreatePlaylistDialog = true
                                },
                            )
                        }
                    }
                }
            }

            // Capsule Search Bar (tapping opens dedicated SearchScreen)
            item {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 18.dp, vertical = 4.dp)
                        .height(44.dp)
                        .clip(CircleShape)
                        .background(c.surface)
                        .border(1.dp, c.hairline, CircleShape)
                        .clickable(onClick = onOpenSearch)
                        .padding(start = 14.dp, end = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(
                        imageVector = Icons.Rounded.Search,
                        contentDescription = "搜索",
                        tint = c.inkMuted,
                        modifier = Modifier.size(18.dp),
                    )
                    Spacer(Modifier.width(8.dp))
                    Text(
                        text = ui.searchQuery.ifBlank { "搜索歌曲、歌手、专辑或音源..." },
                        fontSize = 13.sp,
                        color = if (ui.searchQuery.isBlank()) c.inkMuted else c.inkPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f),
                    )
                    Box(
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(c.hoverVeil)
                            .clickable(onClick = onCycleSearchScope)
                            .padding(horizontal = 10.dp, vertical = 5.dp),
                    ) {
                        Text(
                            text = ui.searchScope.label,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = c.inkSecondary,
                        )
                    }
                }
                Spacer(Modifier.height(10.dp))
            }

            if (q.isNotEmpty()) {
                // Unified Search Results (Local + Declarative Sources)
                if (ui.searchScope != SearchScope.REMOTE) {
                    item {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 18.dp, vertical = 8.dp),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = "本地匹配 (${localMatches.size})",
                                style = MaterialTheme.typography.titleMedium,
                                color = c.inkSecondary,
                            )
                            if (ui.searchScope != SearchScope.LOCAL) {
                                Surface(
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .clickable(onClick = onSearchSubmit),
                                    color = c.accentSoft,
                                ) {
                                    Text(
                                        text = if (ui.isSearching) "检索音源中..." else "搜声明式音源",
                                        style = MaterialTheme.typography.labelMedium,
                                        color = c.accent,
                                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 5.dp),
                                    )
                                }
                            }
                        }
                    }
                    itemsIndexed(localMatches, key = { _, t -> "sl_${t.identityKey}" }) { idx, track ->
                        Box(modifier = Modifier.padding(horizontal = 10.dp)) {
                            TrackRow(
                                track = track,
                                isPlaying = track.identityKey == currentPlayingKey,
                                isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                                isFavorite = track.identityKey in ui.favoriteKeys,
                                onClick = { onPlayTracks(localMatches, idx) },
                                onToggleFavorite = { onToggleFavorite(track) },
                                onPlayNext = { onPlayNext(track) },
                                onAddToPlaylist = { onRequestAddToPlaylist(track) },
                            )
                        }
                    }
                }

                if (ui.searchScope != SearchScope.LOCAL) {
                    if (ui.isSearching) {
                        items(4) { TrackRowSkeleton() }
                    }
                    if (!ui.searchError.isNullOrBlank()) {
                        item {
                            GlassCard(modifier = Modifier.padding(horizontal = 18.dp, vertical = 8.dp)) {
                                Text(ui.searchError, style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
                                Spacer(Modifier.height(8.dp))
                                Text(
                                    text = "前往「声明式音源管理」导入 →",
                                    style = MaterialTheme.typography.labelMedium,
                                    color = c.accent,
                                    modifier = Modifier.clickable(onClick = onOpenSources),
                                )
                            }
                        }
                    }
                    if (ui.remoteSearchResults.isNotEmpty()) {
                        item {
                            Text(
                                text = "声明式音源结果 (${ui.remoteSearchResults.size})",
                                style = MaterialTheme.typography.titleMedium,
                                color = c.inkSecondary,
                                modifier = Modifier.padding(horizontal = 18.dp, vertical = 8.dp),
                            )
                        }
                        itemsIndexed(ui.remoteSearchResults, key = { _, t -> "sr_${t.identityKey}" }) { idx, track ->
                            Box(modifier = Modifier.padding(horizontal = 10.dp)) {
                                TrackRow(
                                    track = track,
                                    isPlaying = track.identityKey == currentPlayingKey,
                                    isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                                    isFavorite = track.identityKey in ui.favoriteKeys,
                                    onClick = { onPlayTracks(ui.remoteSearchResults, idx) },
                                    onToggleFavorite = { onToggleFavorite(track) },
                                    onPlayNext = { onPlayNext(track) },
                                    onAddToPlaylist = { onRequestAddToPlaylist(track) },
                                )
                            }
                        }
                    }
                }
            } else {
                // Desktop-exact 30dp Segmented Control: 专辑 / 歌曲 / 歌手 / 目录 + Sort
                item {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 18.dp, vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        DesktopSegmentedControl(
                            items = listOf(0 to "专辑", 1 to "歌曲", 2 to "歌手", 3 to "目录"),
                            selected = segTab,
                            onSelect = { segTab = it },
                        )
                        Row(
                            modifier = Modifier
                                .clip(CircleShape)
                                .clickable { sortByName = !sortByName }
                                .padding(horizontal = 6.dp, vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = if (sortByName) "按名称" else "最近添加",
                                fontSize = 11.5.sp,
                                fontWeight = FontWeight.Medium,
                                color = c.inkSecondary,
                            )
                            Icon(
                                imageVector = Icons.Rounded.KeyboardArrowDown,
                                contentDescription = null,
                                tint = c.inkSecondary,
                                modifier = Modifier.size(15.dp),
                            )
                        }
                    }
                    Spacer(Modifier.height(10.dp))
                }

                if (ui.isScanningLocal && ui.localTracks.isEmpty()) {
                    items(5) { TrackRowSkeleton() }
                } else if (ui.localTracks.isEmpty()) {
                    item {
                        EmptyStateView(
                            icon = Icons.Rounded.FolderOpen,
                            title = "音乐库还没有本地音频",
                            subtitle = "授权扫描手机本地音乐，或直接选择本地文件夹递归导入 FLAC / WAV / MP3 / AAC。",
                            actionLabel = "扫描本机音乐",
                            onAction = onScanLocal,
                            secondaryActionLabel = "导入文件夹",
                            onSecondaryAction = onImportSafFolder,
                        )
                    }
                } else {
                    when (segTab) {
                        0 -> {
                            // 2×2 High-Aesthetic Album Gallery Grid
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
                        1 -> {
                            itemsIndexed(sortedTracks, key = { _, t -> "lib_${t.identityKey}" }) { idx, track ->
                                Box(modifier = Modifier.padding(horizontal = 10.dp)) {
                                    TrackRow(
                                        track = track,
                                        isPlaying = track.identityKey == currentPlayingKey,
                                        isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                                        isFavorite = track.identityKey in ui.favoriteKeys,
                                        onClick = { onPlayTracks(sortedTracks, idx) },
                                        onToggleFavorite = { onToggleFavorite(track) },
                                        onPlayNext = { onPlayNext(track) },
                                        onAddToPlaylist = { onRequestAddToPlaylist(track) },
                                    )
                                }
                            }
                        }
                        2 -> {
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
                        3 -> {
                            items(folders, key = { "dir_${it.key}" }) { (folderName, tracks) ->
                                GlassCard(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(horizontal = 18.dp, vertical = 5.dp),
                                    cornerRadius = CloudyCorners.Card,
                                    padding = 14.dp,
                                    onClick = { onOpenFolderCollection(folderName, tracks) },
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
                                            Text(folderName, style = MaterialTheme.typography.titleMedium, color = c.inkPrimary)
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
        }
    }

    if (showCreatePlaylistDialog) {
        CloudyDialog(
            title = "新建歌单",
            onDismissRequest = { showCreatePlaylistDialog = false },
            confirmLabel = "创建",
            confirmEnabled = newPlaylistName.isNotBlank(),
            onConfirm = {
                if (newPlaylistName.isNotBlank()) {
                    onCreatePlaylist(newPlaylistName)
                    newPlaylistName = ""
                    showCreatePlaylistDialog = false
                }
            },
        ) {
            CloudyTextField(
                value = newPlaylistName,
                onValueChange = { newPlaylistName = it },
                placeholder = "输入歌单名称",
            )
        }
    }
}
