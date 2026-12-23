@file:OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)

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
import androidx.compose.foundation.layout.imePadding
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
import androidx.compose.material.icons.automirrored.rounded.QueueMusic
import androidx.compose.material.icons.outlined.FilterAlt
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Cloud
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material.icons.rounded.Folder
import androidx.compose.material.icons.rounded.History
import androidx.compose.material.icons.rounded.KeyboardArrowDown
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material.icons.rounded.PhoneAndroid
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.data.discovery.SearchQualityFilter
import com.markio520.cloudymusic.data.discovery.SearchSortBy
import com.markio520.cloudymusic.data.discovery.SearchSourceFilter
import com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine
import com.markio520.cloudymusic.data.discovery.TrackSearchHit
import com.markio520.cloudymusic.model.AlbumSummary
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.SearchScope
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.components.AlbumGalleryCard
import com.markio520.cloudymusic.ui.components.AnimatedEqBars
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CloudyDropdownMenu
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.QualityBadge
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
    /** Null when shown as the 搜索 tab (no back arrow, page title instead, no auto keyboard). */
    onBack: (() -> Unit)?,
    onQueryChange: (String) -> Unit,
    onSelectScope: (SearchScope) -> Unit,
    onSearchSubmit: () -> Unit,
    onClearHistory: () -> Unit,
    onRemoveHistory: (String) -> Unit,
    onManageSources: () -> Unit,
    onPlayNow: (TrackItem) -> Unit,
    onPlayTracks: (List<TrackItem>, Int) -> Unit,
    onOpenAlbum: (AlbumSummary) -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onPlayNext: (TrackItem) -> Unit,
    onRequestAddToPlaylist: (TrackItem) -> Unit,
    onOpenTrackActions: ((TrackItem) -> Unit)? = null,
    onOpenArtist: (String) -> Unit = {},
    onOpenAlbumDetail: ((String, String) -> Unit)? = null,
    onOpenPlaylist: (PlaylistItem) -> Unit = {},
    onOpenFolder: (String) -> Unit = {},
    discoveryContext: DiscoveryContext,
) {
    val c = CloudyTheme.colors
    val focusRequester = remember { FocusRequester() }
    LaunchedEffect(Unit) {
        if (onBack != null) runCatching { focusRequester.requestFocus() }
    }

    var sortBy by remember { mutableStateOf(SearchSortBy.RELEVANCE) }
    var qualityFilter by remember { mutableStateOf(SearchQualityFilter.ALL) }
    var sourceFilter by remember { mutableStateOf(SearchSourceFilter.ALL) }

    val q = ui.searchQuery.trim()
    val canSubmit = q.isNotEmpty() && !ui.isSearching
    val keyboard = LocalSoftwareKeyboardController.current
    val submit = {
        keyboard?.hide()
        onSearchSubmit()
    }

    val enhanced = androidx.compose.runtime.key(q, discoveryContext, sortBy, qualityFilter, sourceFilter, ui.searchScope) {
        androidx.compose.runtime.produceState<com.markio520.cloudymusic.data.discovery.EnhancedSearchResult?>(null) {
            if (q.isNotEmpty() && ui.searchScope != SearchScope.REMOTE) {
                kotlinx.coroutines.delay(150)
                value = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.Default) {
                    SmartDiscoveryEngine.searchEnhanced(
                        query = q, context = discoveryContext, sortBy = sortBy,
                        qualityFilter = qualityFilter, sourceFilter = sourceFilter,
                    )
                }
            }
        }.value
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
                .statusBarsPadding()
                .imePadding(),
            contentPadding = PaddingValues(bottom = bottomContentPadding),
        ) {
            if (onBack == null) {
                item {
                    Text(
                        text = "搜索",
                        style = MaterialTheme.typography.displaySmall,
                        color = c.inkPrimary,
                        modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 10.dp, bottom = 4.dp),
                    )
                }
            }
            // Sticky Search Bar (retains right-side funnel scope menu, NO permanent segmented bar)
            stickyHeader {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(c.background)
                        .padding(start = if (onBack == null) 20.dp else 8.dp, end = 8.dp, top = 6.dp, bottom = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    if (onBack != null) CircularIconButton(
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
                                    text = when (ui.searchScope) {
                                        SearchScope.ALL -> "搜索歌曲、歌手、专辑、拼音或歌词"
                                        SearchScope.LOCAL -> "搜索本地曲库（支持拼音与歌词）"
                                        SearchScope.REMOTE -> "搜索在线音源"
                                    },
                                    fontSize = 13.sp,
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
                                keyboardActions = KeyboardActions(onSearch = { if (canSubmit) submit() }),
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
                        SearchScopeMenu(ui.searchScope, onSelectScope)
                    }
                    Text(
                        text = if (ui.isSearching) "搜索中" else "搜索",
                        fontSize = 14.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = if (canSubmit) c.accent else c.inkMuted,
                        modifier = Modifier
                            .clip(CircleShape)
                            .clickable(enabled = canSubmit, onClick = submit)
                            .padding(horizontal = 6.dp, vertical = 6.dp),
                    )
                }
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
                                            .border(1.dp, c.hairline, CircleShape),
                                        verticalAlignment = Alignment.CenterVertically,
                                    ) {
                                        Row(
                                            modifier = Modifier
                                                .weight(1f, fill = false)
                                                .clickable {
                                                    onQueryChange(term)
                                                    if (ui.searchScope != SearchScope.LOCAL) submit()
                                                }
                                                .padding(start = 12.dp, top = 9.dp, bottom = 9.dp),
                                            verticalAlignment = Alignment.CenterVertically,
                                        ) {
                                            Icon(Icons.Rounded.History, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(13.dp))
                                            Spacer(Modifier.width(5.dp))
                                            Text(term, fontSize = 12.5.sp, color = c.inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                        }
                                        IconButton(onClick = { onRemoveHistory(term) }, modifier = Modifier.size(36.dp)) {
                                            Icon(Icons.Rounded.Close, contentDescription = "删除搜索记录「$term」", tint = c.inkMuted, modifier = Modifier.size(15.dp))
                                        }
                                    }
                                }
                            }
                            Spacer(Modifier.height(14.dp))
                        }
                    }
                }

                // Suggested Quick Discovery Chips from Local Library
                if (ui.searchScope != SearchScope.REMOTE && suggestedTags.isNotEmpty()) {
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

                if (ui.searchScope != SearchScope.LOCAL && enabledSourcesCount == 0) {
                    item {
                        Text(
                            "管理音源",
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.accent,
                            modifier = Modifier
                                .clickable(onClick = onManageSources)
                                .padding(horizontal = 18.dp, vertical = 8.dp),
                        )
                    }
                }
            } else {
                // Active Search Results (I05 Enhanced Local Search)
                if (ui.searchScope != SearchScope.REMOTE && enhanced != null) {
                    // Search suggestions strip
                    val suggestions = enhanced.suggestions.filterNot { it.equals(q, ignoreCase = true) }.take(6)
                    if (suggestions.isNotEmpty()) {
                        item(key = "search_suggestions") {
                            LazyRow(
                                contentPadding = PaddingValues(horizontal = 18.dp, vertical = 4.dp),
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                items(suggestions, key = { "sug_$it" }) { sug ->
                                    Box(
                                        modifier = Modifier
                                            .clip(CircleShape)
                                            .background(c.hoverVeil)
                                            .clickable { onQueryChange(sug) }
                                            .padding(horizontal = 11.dp, vertical = 5.dp),
                                    ) {
                                        Text(sug, fontSize = 12.sp, color = c.inkSecondary, maxLines = 1)
                                    }
                                }
                            }
                        }
                    }

                    // Lightweight Quality / Source Filter & Sort Bar
                    item(key = "search_filter_bar") {
                        LazyRow(
                            contentPadding = PaddingValues(horizontal = 18.dp, vertical = 6.dp),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            item {
                                EnumFilterChip(
                                    label = "排序：${sortBy.label}",
                                    active = sortBy != SearchSortBy.RELEVANCE,
                                    entries = SearchSortBy.entries,
                                    entryLabel = { it.label },
                                    selected = sortBy,
                                    onSelect = { sortBy = it },
                                )
                            }
                            item {
                                EnumFilterChip(
                                    label = qualityFilter.label,
                                    active = qualityFilter != SearchQualityFilter.ALL,
                                    entries = SearchQualityFilter.entries,
                                    entryLabel = { it.label },
                                    selected = qualityFilter,
                                    onSelect = { qualityFilter = it },
                                )
                            }
                            item {
                                EnumFilterChip(
                                    label = sourceFilter.label,
                                    active = sourceFilter != SearchSourceFilter.ALL,
                                    entries = SearchSourceFilter.entries,
                                    entryLabel = { it.label },
                                    selected = sourceFilter,
                                    onSelect = { sourceFilter = it },
                                )
                            }
                        }
                    }

                    // 1. Matching Artists
                    if (enhanced.artists.isNotEmpty()) {
                        item(key = "search_artists") {
                            SearchSectionTitle("歌手 (${enhanced.artists.size})")
                            LazyRow(
                                contentPadding = PaddingValues(horizontal = 18.dp),
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                items(enhanced.artists.take(10), key = { "sart_${it.artist.name}" }) { hit ->
                                    Row(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(CloudyCorners.Card))
                                            .background(c.surface)
                                            .border(1.dp, c.hairline, RoundedCornerShape(CloudyCorners.Card))
                                            .clickable { onOpenArtist(hit.artist.name) }
                                            .padding(horizontal = 10.dp, vertical = 8.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    ) {
                                        CoverArt(coverUri = hit.artist.coverUri, size = 34.dp, cornerRadius = 17.dp)
                                        Column {
                                            Text(
                                                text = highlightAnnotated(hit.artist.name, hit.nameHighlights, c.accent),
                                                fontSize = 13.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                color = c.inkPrimary,
                                                maxLines = 1,
                                            )
                                            Text(
                                                text = "${hit.artist.tracks.size} 首歌曲",
                                                fontSize = 11.sp,
                                                color = c.inkSecondary,
                                            )
                                        }
                                    }
                                }
                            }
                            Spacer(Modifier.height(10.dp))
                        }
                    }

                    // 2. Matching Albums
                    if (enhanced.albums.isNotEmpty()) {
                        item(key = "search_albums") {
                            SearchSectionTitle("专辑 (${enhanced.albums.size})")
                            LazyRow(
                                contentPadding = PaddingValues(horizontal = 18.dp),
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                items(enhanced.albums.take(10), key = { "salb_${it.album.key}" }) { hit ->
                                    val alb = hit.album
                                    AlbumGalleryCard(
                                        title = alb.title,
                                        subtitle = alb.albumArtist,
                                        coverUri = alb.coverUri,
                                        qualityBadge = null,
                                        showPlayOverlay = true,
                                        onClick = {
                                            if (onOpenAlbumDetail != null) {
                                                onOpenAlbumDetail(alb.title, alb.albumArtist)
                                            } else {
                                                onOpenAlbum(
                                                    AlbumSummary(
                                                        name = alb.title,
                                                        artist = alb.albumArtist,
                                                        coverUri = alb.coverUri,
                                                        qualityBadge = alb.allTracks.firstOrNull()?.qualityBadge.orEmpty(),
                                                        tracks = alb.allTracks,
                                                    ),
                                                )
                                            }
                                        },
                                        onPlayClick = { onPlayTracks(alb.allTracks, 0) },
                                        modifier = Modifier.width(114.dp),
                                    )
                                }
                            }
                            Spacer(Modifier.height(10.dp))
                        }
                    }

                    // 3. Matching Playlists
                    if (enhanced.playlists.isNotEmpty()) {
                        item(key = "search_playlists_header") {
                            SearchSectionTitle("歌单 (${enhanced.playlists.size})")
                        }
                        items(enhanced.playlists.take(6), key = { "spl_${it.playlist.id}" }) { hit ->
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 18.dp, vertical = 4.dp)
                                    .clip(RoundedCornerShape(CloudyCorners.Card))
                                    .background(c.surface)
                                    .border(1.dp, c.hairline, RoundedCornerShape(CloudyCorners.Card))
                                    .clickable { onOpenPlaylist(hit.playlist) }
                                    .padding(10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                CoverArt(coverUri = hit.playlist.coverUri, size = 40.dp, cornerRadius = 10.dp)
                                Spacer(Modifier.width(10.dp))
                                Column(Modifier.weight(1f)) {
                                    Text(
                                        text = highlightAnnotated(hit.playlist.name, hit.nameHighlights, c.accent),
                                        fontSize = 14.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = c.inkPrimary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Text("${hit.playlist.trackCount} 首歌曲", fontSize = 11.5.sp, color = c.inkSecondary)
                                }
                            }
                        }
                    }

                    // 4. Matching Folders
                    if (enhanced.folders.isNotEmpty()) {
                        item(key = "search_folders") {
                            SearchSectionTitle("文件夹 (${enhanced.folders.size})")
                            LazyRow(
                                contentPadding = PaddingValues(horizontal = 18.dp),
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                items(enhanced.folders.take(8), key = { "sfld_${it.folderPath}" }) { hit ->
                                    Row(
                                        modifier = Modifier
                                            .clip(CircleShape)
                                            .background(c.surface)
                                            .border(1.dp, c.hairline, CircleShape)
                                            .clickable { onOpenFolder(hit.folderPath) }
                                            .padding(horizontal = 12.dp, vertical = 7.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        Icon(Icons.Rounded.Folder, contentDescription = null, tint = c.accent, modifier = Modifier.size(15.dp))
                                        Text(
                                            text = highlightAnnotated(hit.folderName, hit.nameHighlights, c.accent),
                                            fontSize = 12.5.sp,
                                            color = c.inkPrimary,
                                            maxLines = 1,
                                        )
                                        Text("(${hit.trackCount})", fontSize = 11.5.sp, color = c.inkMuted)
                                    }
                                }
                            }
                            Spacer(Modifier.height(10.dp))
                        }
                    }

                    // 5. Matching Local Tracks (with highlights & lyrics snippet)
                    item(key = "search_tracks_header") {
                        SearchSectionTitle("本地曲库 (${enhanced.tracks.size})")
                    }
                    if (enhanced.tracks.isEmpty()) {
                        item {
                            Text(
                                text = "本地曲库未找到「$q」相关曲目",
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.inkSecondary,
                                modifier = Modifier.padding(horizontal = 18.dp, vertical = 8.dp),
                            )
                        }
                    } else {
                        val hitTracks = enhanced.tracks.map { it.track }
                        itemsIndexed(enhanced.tracks, key = { _, h -> "search_loc_${h.track.identityKey}" }) { idx, hit ->
                            HighlightedSearchTrackRow(
                                hit = hit,
                                isPlaying = hit.track.identityKey == currentPlayingKey,
                                isActuallyPlaying = hit.track.identityKey == currentPlayingKey && isPlaying,
                                isFavorite = hit.track.identityKey in ui.favoriteKeys,
                                onClick = {
                                    if (hitTracks.size > 1) onPlayTracks(hitTracks, idx) else onPlayNow(hit.track)
                                },
                                onToggleFavorite = { onToggleFavorite(hit.track) },
                                onMoreClick = onOpenTrackActions?.let { cb -> { cb(hit.track) } }
                                    ?: { onPlayNext(hit.track) },
                            )
                        }
                    }
                }

                // Online Sources Section (ONLY when scope != LOCAL — never sends requests in LOCAL mode)
                if (ui.searchScope != SearchScope.LOCAL) {
                    item {
                        Spacer(Modifier.height(8.dp))
                        SearchSectionTitle(
                            when {
                                enabledSourcesCount == 0 -> "在线音源未启用"
                                ui.isSearching -> "正在搜索在线音源"
                                ui.searchError != null -> "在线搜索失败"
                                !ui.submitted -> "点击搜索以查询在线音源"
                                ui.remoteSearchResults.isEmpty() -> "在线没有匹配歌曲"
                                else -> "在线音源 (${ui.remoteSearchResults.size})"
                            },
                        )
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
                            }
                        }
                    } else if (ui.remoteSearchResults.isNotEmpty()) {
                        itemsIndexed(ui.remoteSearchResults, key = { _, t -> "search_rem_${t.identityKey}" }) { _, track ->
                            Box(modifier = Modifier.padding(horizontal = 10.dp)) {
                                TrackRow(
                                    track = track,
                                    isPlaying = track.identityKey == currentPlayingKey,
                                    isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                                    isFavorite = track.identityKey in ui.favoriteKeys,
                                    onClick = { onPlayNow(track) },
                                    onToggleFavorite = { onToggleFavorite(track) },
                                    onPlayNext = { onPlayNext(track) },
                                    onAddToPlaylist = { onRequestAddToPlaylist(track) },
                                    onMoreClick = onOpenTrackActions?.let { cb -> { cb(track) } },
                                )
                            }
                        }
                    } else if (!ui.isSearching && enabledSourcesCount == 0) {
                        item {
                            Text(
                                "管理音源",
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.accent,
                                modifier = Modifier
                                    .clickable(onClick = onManageSources)
                                    .padding(horizontal = 18.dp, vertical = 8.dp),
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun SearchSectionTitle(text: String) {
    val c = CloudyTheme.colors
    Text(
        text = text,
        fontSize = 14.5.sp,
        fontWeight = FontWeight.Bold,
        color = c.inkPrimary,
        modifier = Modifier.padding(horizontal = 18.dp, vertical = 6.dp),
    )
}

@Composable
private fun HighlightedSearchTrackRow(
    hit: TrackSearchHit,
    isPlaying: Boolean,
    isActuallyPlaying: Boolean,
    isFavorite: Boolean,
    onClick: () -> Unit,
    onToggleFavorite: () -> Unit,
    onMoreClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    val track = hit.track
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 10.dp)
            .clip(RoundedCornerShape(CloudyCorners.Card))
            .background(if (isPlaying) c.accentSoft.copy(alpha = 0.5f) else Color.Transparent)
            .clickable(onClick = onClick)
            .padding(horizontal = 8.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(contentAlignment = Alignment.Center) {
            CoverArt(coverUri = track.coverUri, size = 46.dp, cornerRadius = 11.dp)
            if (isPlaying) {
                Box(
                    modifier = Modifier
                        .size(46.dp)
                        .clip(RoundedCornerShape(11.dp))
                        .background(Color.Black.copy(alpha = 0.36f)),
                    contentAlignment = Alignment.Center,
                ) {
                    AnimatedEqBars(isPlaying = isActuallyPlaying, color = Color.White, barCount = 3, maxHeight = 14.dp)
                }
            }
        }
        Spacer(Modifier.width(12.dp))
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = highlightAnnotated(track.title, hit.titleHighlights, c.accent),
                fontSize = 14.5.sp,
                fontWeight = if (isPlaying) FontWeight.Bold else FontWeight.SemiBold,
                color = if (isPlaying) c.accent else c.inkPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Spacer(Modifier.height(2.dp))
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                if (track.qualityBadge.isNotBlank()) {
                    QualityBadge(label = track.qualityBadge)
                }
                val artistText = highlightAnnotated(track.artist.ifBlank { "未知歌手" }, hit.artistHighlights, c.accent)
                val metaAnnotated = buildAnnotatedString {
                    append(artistText)
                    if (track.album.isNotBlank()) {
                        append(" · ")
                        append(highlightAnnotated(track.album, hit.albumHighlights, c.accent))
                    }
                }
                Text(
                    text = metaAnnotated,
                    fontSize = 12.sp,
                    color = c.inkSecondary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (hit.matchedInLyrics && hit.lyricsSnippet.isNotBlank()) {
                Text(
                    text = "歌词：${hit.lyricsSnippet}",
                    fontSize = 11.sp,
                    color = c.accent.copy(alpha = 0.86f),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(top = 2.dp),
                )
            }
        }
        IconButton(onClick = onToggleFavorite, modifier = Modifier.size(34.dp)) {
            Icon(
                imageVector = if (isFavorite) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
                contentDescription = if (isFavorite) "取消喜欢" else "喜欢",
                tint = if (isFavorite) c.accent else c.inkMuted,
                modifier = Modifier.size(18.dp),
            )
        }
        IconButton(onClick = onMoreClick, modifier = Modifier.size(34.dp)) {
            Icon(
                imageVector = Icons.Rounded.MoreVert,
                contentDescription = "更多操作",
                tint = c.inkMuted,
                modifier = Modifier.size(18.dp),
            )
        }
    }
}

private fun highlightAnnotated(text: String, ranges: List<IntRange>, highlightColor: Color): AnnotatedString {
    if (ranges.isEmpty() || text.isEmpty()) return AnnotatedString(text)
    return buildAnnotatedString {
        append(text)
        for (r in ranges) {
            val start = r.first.coerceIn(0, text.length)
            val end = (r.last + 1).coerceIn(start, text.length)
            if (end > start) {
                addStyle(
                    style = SpanStyle(color = highlightColor, fontWeight = FontWeight.Bold),
                    start = start,
                    end = end,
                )
            }
        }
    }
}

@Composable
private fun <T> EnumFilterChip(
    label: String,
    active: Boolean,
    entries: List<T>,
    entryLabel: (T) -> String,
    selected: T,
    onSelect: (T) -> Unit,
) {
    val c = CloudyTheme.colors
    var expanded by remember { mutableStateOf(false) }
    Box {
        Row(
            modifier = Modifier
                .clip(CircleShape)
                .background(if (active) c.accentSoft else c.surface)
                .border(1.dp, if (active) c.sqBorder else c.hairline, CircleShape)
                .clickable { expanded = true }
                .padding(horizontal = 11.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(3.dp),
        ) {
            Text(
                text = label,
                fontSize = 12.sp,
                fontWeight = if (active) FontWeight.SemiBold else FontWeight.Medium,
                color = if (active) c.accent else c.inkSecondary,
            )
            Icon(
                imageVector = Icons.Rounded.KeyboardArrowDown,
                contentDescription = null,
                tint = if (active) c.accent else c.inkMuted,
                modifier = Modifier.size(14.dp),
            )
        }
        CloudyDropdownMenu(expanded = expanded, onDismissRequest = { expanded = false }) {
            entries.forEach { item ->
                CloudyMenuItem(
                    label = entryLabel(item),
                    icon = if (item == selected) Icons.Rounded.Check else Icons.AutoMirrored.Rounded.QueueMusic,
                    selected = item == selected,
                    onClick = {
                        expanded = false
                        onSelect(item)
                    },
                )
            }
        }
    }
}

@Composable
private fun SearchScopeMenu(scope: SearchScope, onSelect: (SearchScope) -> Unit) {
    val c = CloudyTheme.colors
    var expanded by remember { mutableStateOf(false) }
    Box {
        IconButton(onClick = { expanded = true }, modifier = Modifier.size(36.dp)) {
            Icon(
                Icons.Outlined.FilterAlt,
                contentDescription = "搜索范围：${scope.label}",
                tint = if (scope == SearchScope.ALL) c.inkSecondary else c.accent,
                modifier = Modifier.size(19.dp),
            )
        }
        CloudyDropdownMenu(expanded = expanded, onDismissRequest = { expanded = false }) {
            SearchScope.entries.forEach { option ->
                CloudyMenuItem(
                    label = option.label,
                    icon = when {
                        option == scope -> Icons.Rounded.Check
                        option == SearchScope.LOCAL -> Icons.Rounded.PhoneAndroid
                        option == SearchScope.REMOTE -> Icons.Rounded.Cloud
                        else -> Icons.Rounded.Search
                    },
                    selected = option == scope,
                    onClick = {
                        expanded = false
                        onSelect(option)
                    },
                )
            }
        }
    }
}
