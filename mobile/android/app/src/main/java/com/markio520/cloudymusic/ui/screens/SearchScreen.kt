package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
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
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Extension
import androidx.compose.material.icons.rounded.History
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.TravelExplore
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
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
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.components.TrackRowSkeleton
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SearchScreen(
    ui: MainUiState,
    currentPlayingKey: String?,
    isPlaying: Boolean,
    bottomContentPadding: Dp,
    onBack: () -> Unit,
    onQueryChange: (String) -> Unit,
    onSelectScope: (SearchScope) -> Unit,
    onSearchSubmit: () -> Unit,
    onClearHistory: () -> Unit,
    onPlayTracks: (List<TrackItem>, Int) -> Unit,
    onOpenAlbum: (AlbumSummary) -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onPlayNext: (TrackItem) -> Unit,
    onRequestAddToPlaylist: (TrackItem) -> Unit,
    onOpenSources: () -> Unit,
) {
    val c = CloudyTheme.colors
    val focusRequester = remember { FocusRequester() }
    LaunchedEffect(Unit) {
        runCatching { focusRequester.requestFocus() }
    }

    val q = ui.searchQuery.trim()
    val localMatches = remember(q, ui.localTracks) {
        if (q.isEmpty()) emptyList() else {
            ui.localTracks.filter {
                it.title.contains(q, ignoreCase = true) ||
                    it.artist.contains(q, ignoreCase = true) ||
                    it.album.contains(q, ignoreCase = true) ||
                    it.qualityBadge.equals(q, ignoreCase = true)
            }
        }
    }
    val matchingAlbums = remember(localMatches) {
        localMatches
            .groupBy { it.album.ifBlank { "未知专辑" } }
            .entries
            .map { (name, list) ->
                AlbumSummary(
                    name = name,
                    artist = list.firstOrNull()?.artist ?: "未知艺术家",
                    coverUri = list.firstOrNull { it.coverUri.isNotBlank() }?.coverUri.orEmpty(),
                    qualityBadge = list.firstOrNull()?.qualityBadge ?: "SQ",
                    tracks = list,
                )
            }
            .take(6)
    }

    val suggestedTags = remember(ui.localTracks) {
        val tags = linkedSetOf<String>()
        if (ui.localTracks.any { it.qualityBadge == "Hi-Res" }) tags.add("Hi-Res")
        if (ui.localTracks.any { it.qualityBadge == "SQ" }) tags.add("SQ")
        ui.localTracks.map { it.artist }.filter { it.isNotBlank() }.groupingBy { it }.eachCount()
            .entries.sortedByDescending { it.value }.take(4).forEach { tags.add(it.key) }
        ui.localTracks.map { it.album }.filter { it.isNotBlank() }.distinct().take(3).forEach { tags.add(it) }
        tags.toList()
    }
    val enabledSourcesCount = remember(ui.sourcePacks) { ui.sourcePacks.count { it.enabled } }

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
            // Dedicated Search Top Bar: Back + Frosted Capsule Search Input
            item {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(start = 16.dp, end = 16.dp, top = 10.dp, bottom = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    CircularIconButton(
                        icon = Icons.AutoMirrored.Rounded.ArrowBack,
                        contentDescription = "返回",
                        onClick = onBack,
                    )
                    Row(
                        modifier = Modifier
                            .weight(1f)
                            .height(42.dp)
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
                            if (ui.searchQuery.isEmpty()) {
                                Text(
                                    text = "搜索歌曲、歌手、专辑或音源...",
                                    fontSize = 13.5.sp,
                                    color = c.inkMuted,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            BasicTextField(
                                value = ui.searchQuery,
                                onValueChange = onQueryChange,
                                singleLine = true,
                                textStyle = MaterialTheme.typography.bodyLarge.copy(color = c.inkPrimary),
                                cursorBrush = SolidColor(c.accent),
                                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                                keyboardActions = KeyboardActions(onSearch = { onSearchSubmit() }),
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .focusRequester(focusRequester),
                            )
                        }
                        if (ui.searchQuery.isNotEmpty()) {
                            IconButton(onClick = { onQueryChange("") }, modifier = Modifier.size(28.dp)) {
                                Icon(Icons.Rounded.Close, contentDescription = "清空", tint = c.inkMuted, modifier = Modifier.size(16.dp))
                            }
                        }
                    }
                    Text(
                        text = "搜索",
                        fontSize = 14.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = if (q.isNotEmpty()) c.accent else c.inkMuted,
                        modifier = Modifier
                            .clip(CircleShape)
                            .clickable(enabled = q.isNotEmpty(), onClick = onSearchSubmit)
                            .padding(horizontal = 6.dp, vertical = 6.dp),
                    )
                }
            }

            // Scope Segmented Switcher
            item {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 18.dp, vertical = 2.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    DesktopSegmentedControl(
                        items = listOf(
                            SearchScope.ALL to "全部源",
                            SearchScope.LOCAL to "仅本地",
                            SearchScope.REMOTE to "声明式源",
                        ),
                        selected = ui.searchScope,
                        onSelect = onSelectScope,
                    )
                    if (q.isNotEmpty() && ui.searchScope != SearchScope.LOCAL) {
                        Text(
                            text = if (ui.isSearching) "检索中..." else "检索音源",
                            fontSize = 12.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = c.accent,
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(c.accentSoft)
                                .clickable(enabled = !ui.isSearching, onClick = onSearchSubmit)
                                .padding(horizontal = 11.dp, vertical = 5.dp),
                        )
                    }
                }
                Spacer(Modifier.height(10.dp))
            }

            if (q.isEmpty()) {
                // Recent Search History
                if (ui.searchHistory.isNotEmpty()) {
                    item {
                        Column(modifier = Modifier.padding(horizontal = 18.dp, vertical = 4.dp)) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text("最近搜索", fontSize = 14.5.sp, fontWeight = FontWeight.Bold, color = c.inkPrimary)
                                IconButton(onClick = onClearHistory, modifier = Modifier.size(30.dp)) {
                                    Icon(Icons.Rounded.DeleteOutline, contentDescription = "清空搜索历史", tint = c.inkMuted, modifier = Modifier.size(18.dp))
                                }
                            }
                            Spacer(Modifier.height(6.dp))
                            FlowRow(
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                ui.searchHistory.forEach { term ->
                                    Row(
                                        modifier = Modifier
                                            .clip(CircleShape)
                                            .background(c.surface)
                                            .border(1.dp, c.hairline, CircleShape)
                                            .clickable {
                                                onQueryChange(term)
                                                onSearchSubmit()
                                            }
                                            .padding(horizontal = 12.dp, vertical = 7.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                    ) {
                                        Icon(Icons.Rounded.History, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(13.dp))
                                        Spacer(Modifier.width(5.dp))
                                        Text(term, fontSize = 12.5.sp, color = c.inkPrimary, maxLines = 1)
                                    }
                                }
                            }
                            Spacer(Modifier.height(14.dp))
                        }
                    }
                }

                // Suggested Quick Discovery Chips from Local Library
                if (suggestedTags.isNotEmpty()) {
                    item {
                        Column(modifier = Modifier.padding(horizontal = 18.dp, vertical = 4.dp)) {
                            Text("曲库快捷筛选", fontSize = 14.5.sp, fontWeight = FontWeight.Bold, color = c.inkPrimary)
                            Spacer(Modifier.height(10.dp))
                            FlowRow(
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                suggestedTags.forEach { tag ->
                                    val isBadge = tag == "Hi-Res" || tag == "SQ"
                                    Box(
                                        modifier = Modifier
                                            .clip(CircleShape)
                                            .background(if (isBadge) c.accentSoft else c.surface)
                                            .border(1.dp, if (isBadge) c.sqBorder else c.hairline, CircleShape)
                                            .clickable { onQueryChange(tag) }
                                            .padding(horizontal = 13.dp, vertical = 7.dp),
                                    ) {
                                        Text(
                                            text = tag,
                                            fontSize = 12.5.sp,
                                            fontWeight = if (isBadge) FontWeight.SemiBold else FontWeight.Medium,
                                            color = if (isBadge) c.accent else c.inkPrimary,
                                        )
                                    }
                                }
                            }
                            Spacer(Modifier.height(16.dp))
                        }
                    }
                }

                // Source Scope Overview Card
                item {
                    GlassCard(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 18.dp, vertical = 4.dp),
                        cornerRadius = CloudyCorners.Pane,
                        padding = 14.dp,
                        onClick = onOpenSources,
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Box(
                                modifier = Modifier
                                    .size(38.dp)
                                    .clip(RoundedCornerShape(12.dp))
                                    .background(c.accentSoft),
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(Icons.Rounded.Extension, contentDescription = null, tint = c.accent, modifier = Modifier.size(19.dp))
                            }
                            Spacer(Modifier.width(12.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Text("全站联合搜索已就绪", fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.inkPrimary)
                                Text(
                                    "本机 ${ui.localTracks.size} 首音频 · $enabledSourcesCount 个已启用声明式源",
                                    style = MaterialTheme.typography.labelMedium,
                                    color = c.inkSecondary,
                                )
                            }
                            Icon(Icons.Rounded.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(18.dp))
                        }
                    }
                }
            } else {
                // Active Search Results
                if (ui.searchScope != SearchScope.REMOTE && matchingAlbums.isNotEmpty()) {
                    item {
                        Text(
                            text = "相关专辑",
                            fontSize = 14.5.sp,
                            fontWeight = FontWeight.Bold,
                            color = c.inkPrimary,
                            modifier = Modifier.padding(horizontal = 18.dp, vertical = 6.dp),
                        )
                        LazyRow(
                            contentPadding = PaddingValues(horizontal = 18.dp),
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            items(matchingAlbums, key = { "salb_${it.name}" }) { album ->
                                AlbumGalleryCard(
                                    title = album.name,
                                    subtitle = album.artist,
                                    coverUri = album.coverUri,
                                    qualityBadge = null,
                                    showPlayOverlay = true,
                                    onClick = { onOpenAlbum(album) },
                                    onPlayClick = { onPlayTracks(album.tracks, 0) },
                                    modifier = Modifier.width(114.dp),
                                )
                            }
                        }
                        Spacer(Modifier.height(12.dp))
                    }
                }

                if (ui.searchScope != SearchScope.REMOTE) {
                    item {
                        Text(
                            text = "本地曲库 (${localMatches.size})",
                            fontSize = 14.5.sp,
                            fontWeight = FontWeight.Bold,
                            color = c.inkPrimary,
                            modifier = Modifier.padding(horizontal = 18.dp, vertical = 6.dp),
                        )
                    }
                    if (localMatches.isEmpty()) {
                        item {
                            Text(
                                text = "本地曲库未找到「$q」相关曲目",
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.inkSecondary,
                                modifier = Modifier.padding(horizontal = 18.dp, vertical = 8.dp),
                            )
                        }
                    } else {
                        itemsIndexed(localMatches, key = { _, t -> "search_loc_${t.identityKey}" }) { idx, track ->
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
                }

                if (ui.searchScope != SearchScope.LOCAL) {
                    item {
                        Spacer(Modifier.height(8.dp))
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 18.dp, vertical = 6.dp),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = "声明式音源 (${ui.remoteSearchResults.size})",
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.Bold,
                                color = c.inkPrimary,
                            )
                            if (ui.remoteSearchResults.isEmpty() && !ui.isSearching && ui.searchError.isNullOrBlank()) {
                                CloudyPrimaryButton(
                                    label = "搜索音源",
                                    icon = Icons.Rounded.TravelExplore,
                                    onClick = onSearchSubmit,
                                )
                            }
                        }
                    }

                    if (ui.isSearching) {
                        items(4) { TrackRowSkeleton() }
                    }

                    if (!ui.searchError.isNullOrBlank()) {
                        item {
                            GlassCard(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 18.dp, vertical = 6.dp),
                                cornerRadius = CloudyCorners.Pane,
                                padding = 14.dp,
                            ) {
                                Text(ui.searchError, style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
                                Spacer(Modifier.height(8.dp))
                                Text(
                                    text = "前往「声明式音源管理」导入并启用 →",
                                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
                                    color = c.accent,
                                    modifier = Modifier.clickable(onClick = onOpenSources),
                                )
                            }
                        }
                    } else if (ui.remoteSearchResults.isNotEmpty()) {
                        itemsIndexed(ui.remoteSearchResults, key = { _, t -> "search_rem_${t.identityKey}" }) { idx, track ->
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
                    } else if (ui.searchScope == SearchScope.REMOTE && !ui.isSearching) {
                        item {
                            EmptyStateView(
                                icon = Icons.Rounded.TravelExplore,
                                title = "搜索已启用的声明式音源",
                                subtitle = "点击上方「搜索音源」按钮或键盘搜索键，在已签名声明式音源中检索「$q」。",
                                actionLabel = "立即检索",
                                onAction = onSearchSubmit,
                            )
                        }
                    }
                }
            }
        }
    }
}
