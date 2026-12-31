@file:OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)

package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.ui.components.SheetTitleRow
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.CloudySheet
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.text.TextStyle
import androidx.compose.material3.LocalTextStyle
import com.markio520.cloudymusic.ui.components.ArtistLine
import com.markio520.cloudymusic.ui.components.SongTitleLine
import com.markio520.cloudymusic.ui.components.BadgePlacement
import androidx.activity.compose.BackHandler
import androidx.compose.material3.Checkbox
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.lazy.LazyListState
import com.markio520.cloudymusic.model.BatchSelectionState
import com.markio520.cloudymusic.ui.components.BatchActionBar
import com.markio520.cloudymusic.ui.components.BatchActionBarSpace
import com.markio520.cloudymusic.ui.components.SwipeSongRow
import com.markio520.cloudymusic.ui.components.rememberSwipeReveal
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.withTapFeedback
import com.markio520.cloudymusic.ui.components.pressScale
import com.markio520.cloudymusic.ui.components.heartBounce
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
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
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.statusBars
import androidx.compose.ui.platform.LocalDensity
import com.markio520.cloudymusic.ui.components.mistHeaderBackground
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.LiveRegionMode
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
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.discovery.SearchNormalizer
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
import com.markio520.cloudymusic.ui.MusicPage
import com.markio520.cloudymusic.ui.components.AnimatedEqBars
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.QualityBadge
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.components.TrackRowSkeleton
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import androidx.compose.foundation.layout.heightIn
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.layout.ContentScale
import coil.compose.AsyncImage
import com.markio520.cloudymusic.data.discovery.AutoSmartPlaylistType
import com.markio520.cloudymusic.model.albumsMatching
import com.markio520.cloudymusic.ui.components.BarIconButton
import com.markio520.cloudymusic.ui.components.PageTopBar
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.listBadge
import com.markio520.cloudymusic.ui.theme.CloudyType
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
    /** Tap on a result row: the results of that section and the row. */
    onTapResult: (List<TrackItem>, Int) -> Unit,
    onPlayTracks: (List<TrackItem>, Int) -> Unit,
    onOpenAlbum: (AlbumSummary) -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onPlayNext: (TrackItem) -> Unit,
    onRequestAddToPlaylist: (TrackItem) -> Unit,
    onOpenTrackActions: ((TrackItem) -> Unit)? = null,
    onOpenArtist: (String) -> Unit = {},
    onOpenAlbumDetail: ((MusicPage.Album) -> Unit)? = null,
    onOpenPlaylist: (PlaylistItem) -> Unit = {},
    onOpenFolder: (String) -> Unit = {},
    discoveryContext: DiscoveryContext,
    /** 浏览曲库 cards (design 13). */
    onBrowseArtists: () -> Unit = {},
    onBrowseAlbums: () -> Unit = {},
    onBrowseFolders: () -> Unit = {},
    onBrowseSmartPlaylists: () -> Unit = {},
    onOpenSources: () -> Unit = {},
    /** A result was opened or played, so the words that found it are worth keeping. */
    onResultUsed: () -> Unit = {},
    onBatchPlayNext: (List<TrackItem>) -> Unit = {},
    onAppendToQueue: (List<TrackItem>) -> Unit = {},
    onBatchFavorite: (List<TrackItem>) -> Unit = {},
    /** Second argument: call once the songs were added (leaves multi-select). */
    onBatchAddToPlaylist: (List<TrackItem>, () -> Unit) -> Unit = { _, _ -> },
    onBatchDownload: (List<TrackItem>) -> Unit = {},
    onAddMusic: () -> Unit = {},
) {
    val c = CloudyTheme.colors
    val focusRequester = remember { FocusRequester() }
    LaunchedEffect(Unit) {
        if (onBack != null) runCatching { focusRequester.requestFocus() }
    }

    var sortBy by rememberSaveable { mutableStateOf(SearchSortBy.RELEVANCE) }
    // 音质 is single-select (精修 batch 2): picking several used to only count the widest one anyway.
    var qualityFilter by rememberSaveable { mutableStateOf(SearchQualityFilter.ALL) }
    var sourceFilter by rememberSaveable { mutableStateOf(emptyList<SearchSourceFilter>()) }
    var typing by remember { mutableStateOf(false) }
    var editingHistory by rememberSaveable { mutableStateOf(false) }
    // The next words searched start a new list, not one still open for deleting.
    LaunchedEffect(ui.searchHistory.isEmpty()) { if (ui.searchHistory.isEmpty()) editingHistory = false }
    val focus = LocalFocusManager.current
    val q = ui.searchQuery.trim()
    var showAllTracks by rememberSaveable(q, ui.searchScope) { mutableStateOf(false) }
    var showAllPlaylists by rememberSaveable(q, ui.searchScope) { mutableStateOf(false) }
    val canSubmit = q.isNotEmpty() && !ui.isSearching
    val keyboard = LocalSoftwareKeyboardController.current
    val submit = {
        typing = false
        keyboard?.hide()
        onSearchSubmit()
    }

    val app = androidx.compose.ui.platform.LocalContext.current.applicationContext as? com.markio520.cloudymusic.CloudyApp
    val searchingLocal = q.isNotEmpty() && ui.searchScope != SearchScope.REMOTE
    val local = if (searchingLocal) {
        rememberProjection(q, SnapshotRef(discoveryContext), sortBy, qualityFilter, sourceFilter, debounceMs = 150L) {
            val matchedLyrics = app?.repository?.db?.searchLocalLyrics(q).orEmpty()
            val searchContext = if (matchedLyrics.isEmpty()) {
                discoveryContext
            } else {
                discoveryContext.copy(
                    tracks = discoveryContext.tracks.map { tr ->
                        val lrc = matchedLyrics[tr.identityKey]
                        if (lrc != null && tr.lyricsText.isBlank()) tr.copy(lyricsText = lrc) else tr
                    },
                )
            }
            val result = SmartDiscoveryEngine.searchEnhanced(
                query = q, context = searchContext, sortBy = sortBy,
                qualityFilter = qualityFilter,
                sourceFilter = sourceFilter.singleOrNull() ?: SearchSourceFilter.ALL,
            )
            val rows = if (sourceFilter.size <= 1) result.tracks else result.tracks.filter { hit ->
                (SearchSourceFilter.LOCAL in sourceFilter && hit.track.isLocal) ||
                    (SearchSourceFilter.CLOUD in sourceFilter && !hit.track.isLocal) ||
                    (SearchSourceFilter.DOWNLOADED in sourceFilter && discoveryContext.isDownloaded(hit.track))
            }
            val hits = rows.uniqueRows { it.track.identityKey }
            result.copy(tracks = hits) to hits.map { it.track }
        }
    } else null
    val remote = if (ui.searchScope == SearchScope.LOCAL || q.isEmpty()) emptyList() else {
        rememberRows(ui.remoteSearchResults.size, SnapshotRef(ui.remoteSearchResults)) {
            ui.remoteSearchResults.uniqueRows { it.identityKey }
        }
    }
    val remoteTracks = remote.orEmpty()
    val browse = if (q.isEmpty()) {
        rememberProjection(SnapshotRef(ui.localTracks), SnapshotRef(discoveryContext)) {
            searchBrowseStats(ui.localTracks, discoveryContext)
        }
    } else null
    val enabledSourcesCount = remember(ui.sourcePacks) { ui.sourcePacks.count { it.enabled } }
    val filtersActive = sortBy != SearchSortBy.RELEVANCE || qualityFilter != SearchQualityFilter.ALL || sourceFilter.isNotEmpty()
    val suggestions = if (typing && q.isNotEmpty()) {
        (ui.searchHistory.filter { it.contains(q, ignoreCase = true) } + local?.first?.suggestions.orEmpty())
            .filterNot { it.equals(q, ignoreCase = true) }.distinct().take(4)
    } else emptyList()

    // Multi-select covers every song found, local and online, in the order shown.
    val selectionState = remember(q, ui.searchScope) { mutableStateOf(BatchSelectionState()) }
    var batch by selectionState
    val localTracks = local?.second.orEmpty()
    val pending = (searchingLocal && local == null) || remote == null
    val selection = when {
        !batch.active || pending -> null
        localTracks.isEmpty() -> remoteTracks
        remoteTracks.isEmpty() -> localTracks
        else -> rememberRows(localTracks.size + remoteTracks.size, SnapshotRef(localTracks), SnapshotRef(remoteTracks)) {
            (localTracks + remoteTracks).uniqueRows { it.identityKey }
        }
    }
    val selectable = selection.orEmpty()
    LaunchedEffect(SnapshotRef(selection)) {
        if (batch.active && selection != null) batch = batch.pruneToVisible(selection).state
    }
    BackHandler(enabled = batch.active) { batch = batch.exit() }
    val enterBatch = {
        keyboard?.hide()
        onResultUsed()
        batch = batch.enter()
    }
    val resultState = rememberSaveable(q, ui.searchScope, sortBy, qualityFilter, sourceFilter, saver = LazyListState.Saver) { LazyListState() }
    val listState = when {
        batch.active -> rememberLazyListState()
        pending -> remember { LazyListState() }
        else -> resultState
    }
    val swipes = rememberSwipeReveal(listState)

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            state = listState,
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding().sideInsets()
                .imePadding(),
            contentPadding = PaddingValues(bottom = bottomContentPadding + if (batch.active) BatchActionBarSpace else 0.dp),
        ) {
            if (batch.active) {
                item(key = "batch_title") { SearchSectionTitle("选择歌曲") }
                if (selection == null) item { androidx.compose.material3.LinearProgressIndicator(Modifier.fillMaxWidth()) }
                items(selectable, key = { "pick_${it.identityKey}" }, contentType = { "pick" }) { track ->
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(
                            checked = track.identityKey in batch.selectedKeys,
                            onCheckedChange = { batch = batch.toggle(track.identityKey) },
                            modifier = Modifier.padding(start = 8.dp),
                        )
                        Box(Modifier.weight(1f)) {
                            TrackRow(
                                track = track,
                                isPlaying = track.identityKey == currentPlayingKey,
                                isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                                isFavorite = track.identityKey in ui.favoriteKeys,
                                onClick = { batch = batch.toggle(track.identityKey) },
                                onToggleFavorite = { onToggleFavorite(track) },
                                onLongClick = { batch = batch.selectRange(selectable, track.identityKey) },
                                contentPadding = PaddingValues(start = 4.dp, end = 6.dp),
                            )
                        }
                    }
                }
                return@LazyColumn
            }
            // Sticky header: page title (with the 范围 tabs + 漏斗 on it) + plain search capsule below
            // (精修 batch 2, confirmed design C). Painted with the page backdrop so it has no visible edge.
            stickyHeader(key = "search_field") {
                val statusTop = WindowInsets.statusBars.getTop(LocalDensity.current).toFloat()
                Column(Modifier.fillMaxWidth().mistHeaderBackground(c, statusTop)) {
                if (onBack != null) PageTopBar(onBack)
                // 范围 tabs sit on the title row itself (精修 batch 2, confirmed design C): 1 tap to
                // switch range instead of 3 (漏斗 -> 选范围 -> 完成), and they stay put while scrolling.
                PageTitle(
                    "搜索",
                    // 标题行高度按方案 C 稿（ctl-s-c）。
                    modifier = Modifier.padding(top = if (onBack == null) 15.dp else 0.dp),
                    trailing = {
                        SearchScopeTabs(scope = ui.searchScope, onSelect = onSelectScope)
                        Spacer(Modifier.width(2.dp))
                        SearchFilterMenu(
                            scope = ui.searchScope,
                            sortBy = sortBy,
                            onSortBy = { sortBy = it },
                            qualityFilter = qualityFilter,
                            onQualityFilter = { qualityFilter = it },
                            sourceFilter = sourceFilter,
                            onSourceFilter = { sourceFilter = it },
                            active = filtersActive,
                        )
                    },
                )
                Row(
                    modifier = Modifier.fillMaxWidth().padding(start = 20.dp, end = 20.dp, top = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Row(
                        modifier = Modifier
                            .weight(1f)
                            .heightIn(min = 48.dp)
                            .clip(CircleShape)
                            .background(c.segTrack)
                            .padding(start = 14.dp, end = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        if (ui.searchQuery.isEmpty()) {
                            Icon(CloudyIcons.Search, null, tint = c.inkMuted, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(8.dp))
                        }
                        Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                            if (ui.searchQuery.isEmpty()) {
                                Text(
                                    text = when (ui.searchScope) {
                                        SearchScope.ALL -> "歌曲、歌手、专辑或歌词"
                                        SearchScope.LOCAL -> "搜索本地曲库"
                                        SearchScope.REMOTE -> "搜索在线音源"
                                    },
                                    fontSize = CloudyType.Body,
                                    color = c.inkMuted,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            BasicTextField(
                                value = ui.searchQuery,
                                onValueChange = { typing = true; onQueryChange(it) },
                                singleLine = true,
                                textStyle = MaterialTheme.typography.bodyLarge.copy(color = c.inkPrimary, fontSize = CloudyType.Body),
                                cursorBrush = SolidColor(c.accent),
                                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                                keyboardActions = KeyboardActions(onSearch = { if (canSubmit) submit() }),
                                decorationBox = { editor ->
                                    Box(Modifier.fillMaxWidth().heightIn(min = 48.dp), contentAlignment = Alignment.CenterStart) {
                                        editor()
                                    }
                                },
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .focusRequester(focusRequester)
                                    .onFocusChanged { if (!it.isFocused) typing = false }
                                    .semantics { contentDescription = "搜索歌曲、歌手、专辑或歌词" },
                            )
                        }
                        if (ui.searchQuery.isNotEmpty()) {
                            IconButton(onClick = { onQueryChange("") }, modifier = Modifier.size(48.dp)) {
                                Icon(CloudyIcons.Close, contentDescription = "清空", tint = c.inkMuted, modifier = Modifier.size(17.dp))
                            }
                        }
                    }
                    // Online sources need an explicit search; local results update while typing.
                    // Relabeled from the generic "搜索" now that 范围 is always visible in the title row.
                    if (q.isNotEmpty() && ui.searchScope != SearchScope.LOCAL) {
                        Text(
                            text = if (ui.isSearching) "搜索中" else "搜在线",
                            fontSize = CloudyType.Action,
                            fontWeight = FontWeight.SemiBold,
                            color = if (canSubmit) c.accentInk else c.inkMuted,
                            modifier = Modifier
                                .clip(CircleShape)
                                .clickable(enabled = canSubmit, onClick = submit)
                                .padding(horizontal = 10.dp, vertical = 14.dp),
                        )
                    }
                }
                }
            }

            items(suggestions, key = { "suggestion_$it" }) { term ->
                Row(
                    Modifier.fillMaxWidth().heightIn(min = 48.dp)
                        .clickable(role = Role.Button) {
                            typing = false
                            focus.clearFocus()
                            onQueryChange(term)
                        }
                        .padding(horizontal = 22.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    Icon(CloudyIcons.Search, null, tint = c.inkSecondary, modifier = Modifier.size(18.dp))
                    Text(term, color = c.inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
            if (q.isEmpty()) {
                if (ui.libraryReady && ui.localTracks.isEmpty() && ui.searchHistory.isEmpty()) {
                    item(key = "start_search") {
                        Column(Modifier.padding(horizontal = 20.dp, vertical = 20.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                            Text(
                                if (ui.searchScope == SearchScope.REMOTE) "输入歌名或歌手，点搜索查找在线歌曲"
                                else "添加本地音乐后，可以按歌名、歌手、专辑或歌词查找",
                                style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary,
                            )
                            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                if (ui.searchScope != SearchScope.REMOTE) CloudySecondaryButton("添加音乐", onAddMusic)
                                if (ui.searchScope != SearchScope.LOCAL && enabledSourcesCount == 0) CloudySecondaryButton("管理音源", onOpenSources)
                            }
                        }
                    }
                }
                // 最近搜索: capsules placed right under the search field, each removable on its own.
                if (ui.searchHistory.isNotEmpty()) {
                    item(key = "history_header") {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(start = 20.dp, end = 12.dp, top = 10.dp),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text("最近搜索", fontSize = CloudyType.Secondary, fontWeight = FontWeight.SemiBold, color = c.inkSecondary)
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Box(
                                    Modifier.clip(CircleShape).clickable(role = Role.Button, onClick = onClearHistory)
                                        .sizeIn(minWidth = 48.dp, minHeight = 48.dp).padding(horizontal = 8.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text("清空", fontSize = CloudyType.Control, color = c.inkSecondary)
                                }
                                // 编辑/完成 (精修 batch 2, confirmed): deleting one entry is now 2 taps
                                // (编辑 first, then that row's ×) instead of always showing a × per entry.
                                Box(
                                    Modifier.clip(CircleShape)
                                        .clickable(role = Role.Button) { editingHistory = !editingHistory }
                                        .sizeIn(minWidth = 48.dp, minHeight = 48.dp).padding(horizontal = 8.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(
                                        if (editingHistory) "完成" else "编辑",
                                        fontSize = CloudyType.Control,
                                        fontWeight = if (editingHistory) FontWeight.SemiBold else FontWeight.Normal,
                                        color = if (editingHistory) c.accentInk else c.inkSecondary,
                                    )
                                }
                            }
                        }
                    }
                    item(key = "history_chips") {
                        FlowRow(
                            Modifier.fillMaxWidth().padding(horizontal = 20.dp),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            ui.searchHistory.forEach { term ->
                                HistoryChip(
                                    term = term,
                                    showRemove = editingHistory,
                                    onClick = {
                                        onQueryChange(term)
                                        if (ui.searchScope != SearchScope.LOCAL) submit()
                                    },
                                    onRemove = { onRemoveHistory(term) },
                                )
                            }
                        }
                    }
                }

                // 浏览曲库: four photo cards into the library (design 13).
                if (ui.localTracks.isNotEmpty()) {
                    item(key = "browse_library") {
                        Column(Modifier.padding(top = 4.dp)) {
                            SearchSectionTitle("浏览曲库")
                            Column(
                                modifier = Modifier.padding(horizontal = 20.dp),
                                verticalArrangement = Arrangement.spacedBy(12.dp),
                            ) {
                                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                                    BrowseCard("歌手", browse?.let { "${it.artistCount} 位" }.orEmpty(), browse?.covers?.getOrNull(0), Color(0xFF2E4A78), onBrowseArtists, Modifier.weight(1f))
                                    BrowseCard("专辑", browse?.let { "${it.albumCount} 张" }.orEmpty(), browse?.covers?.getOrNull(1), Color(0xFF2F6C8F), onBrowseAlbums, Modifier.weight(1f))
                                }
                                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                                    BrowseCard("文件夹", browse?.let { "${it.folderCount} 个" }.orEmpty(), browse?.covers?.getOrNull(2), Color(0xFFB5523F), onBrowseFolders, Modifier.weight(1f))
                                    BrowseCard("智能歌单", "${AutoSmartPlaylistType.entries.size} 个", browse?.covers?.getOrNull(3), Color(0xFF6A5ACD), onBrowseSmartPlaylists, Modifier.weight(1f))
                                }
                            }
                        }
                    }
                }

            } else {
                val localResults = local?.first
                // The old standalone "本地 + 在线 / N 个结果" banner is gone (精修 batch 2, confirmed
                // design C): the range is already visible in the title-row tabs, and each section now
                // carries its own count next to its heading instead of one line up top.

                if (ui.searchScope != SearchScope.REMOTE && localResults != null) {
                    // After editing, keep related terms reachable without pushing the song rows down.
                    val related = localResults.suggestions.filterNot { it.equals(q, ignoreCase = true) }.take(6)
                    if (!typing && related.isNotEmpty()) {
                        item(key = "search_suggestions") {
                            LazyRow(
                                contentPadding = PaddingValues(horizontal = 20.dp, vertical = 2.dp),
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                items(related, key = { it }) { term ->
                                    Box(
                                        modifier = Modifier.clip(CircleShape)
                                            .clickable(role = Role.Button) { onQueryChange(term) }
                                            .sizeIn(minWidth = 48.dp, minHeight = 48.dp),
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Text(
                                            term, fontSize = CloudyType.Secondary, color = c.inkSecondary, maxLines = 1,
                                            modifier = Modifier.clip(CircleShape).background(c.segTrack)
                                                .padding(horizontal = 11.dp, vertical = 5.dp),
                                        )
                                    }
                                }
                            }
                        }
                    }

                    // Best match: the top artist (else the top album) as one card with a play button.
                    val bestArtist = localResults.artists.firstOrNull()
                    val bestAlbum = if (bestArtist == null) localResults.albums.firstOrNull() else null
                    if (bestArtist != null || bestAlbum != null) {
                        item(key = "best_match") {
                            val name = bestArtist?.artist?.name ?: bestAlbum!!.album.title
                            val cover = bestArtist?.artist?.coverUri ?: bestAlbum!!.album.coverUri
                            val tracksOf = bestArtist?.artist?.tracks ?: bestAlbum!!.album.allTracks
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(start = 20.dp, end = 20.dp, top = 8.dp)
                                    .clip(RoundedCornerShape(CloudyCorners.Pane))
                                    .background(c.surface)
                                    .border(0.5.dp, c.hairline, RoundedCornerShape(CloudyCorners.Pane))
                                    .clickable {
                                        onResultUsed()
                                        if (bestArtist != null) onOpenArtist(bestArtist.artist.name)
                                        else if (onOpenAlbumDetail != null) onOpenAlbumDetail(MusicPage.Album(bestAlbum!!.album))
                                    }
                                    .padding(start = 14.dp, end = 9.dp, top = 14.dp, bottom = 14.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                CoverArt(coverUri = cover, size = 64.dp, cornerRadius = if (bestArtist != null) 32.dp else CloudyCorners.Card, seed = name)
                                Spacer(Modifier.width(14.dp))
                                Column(Modifier.weight(1f)) {
                                    Text(
                                        text = name,
                                        fontSize = CloudyType.Section,
                                        fontWeight = FontWeight.Bold,
                                        color = c.inkPrimary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Text(
                                        text = if (bestArtist != null) "歌手 · 本地 ${tracksOf.size} 首" else "专辑 · ${bestAlbum!!.album.albumArtist} · ${tracksOf.size} 首",
                                        fontSize = CloudyType.Secondary,
                                        color = c.inkSecondary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                }
                                Box(
                                    modifier = Modifier
                                        // 40 -> 48dp touch target (精修 batch 2, confirmed): the icon itself is unchanged.
                                        .size(48.dp)
                                        .clip(CircleShape)
                                        .clickable(enabled = tracksOf.isNotEmpty()) { onResultUsed(); onPlayTracks(tracksOf, 0) },
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Box(Modifier.size(40.dp).clip(CircleShape).background(c.accent), contentAlignment = Alignment.Center) {
                                        Icon(CloudyIcons.Play, contentDescription = "播放", tint = c.accentOnSolid, modifier = Modifier.size(20.dp))
                                    }
                                }
                            }
                        }
                    }

                    // 歌曲: first three, 「展开」 expands in place (design 14, split per 精修 batch 2: the
                    // trailing number is a plain non-clickable count, only "展开 ⌄" itself is tappable).
                    item(key = "search_tracks_header") {
                        SearchSectionTitle(
                            text = "歌曲",
                            count = localResults.tracks.size.takeIf { it > 0 }?.toString(),
                            expandLabel = if (localResults.tracks.size > 3 && !showAllTracks) "展开" else null,
                            onExpand = { showAllTracks = true },
                            // 多选只留这一个入口（长按任意一行也能进）。
                            onSelect = enterBatch.takeIf { localResults.tracks.isNotEmpty() },
                        )
                    }
                    if (localResults.tracks.isEmpty()) {
                        item(key = "search_tracks_empty") {
                            Text(
                                text = "本地曲库未找到「${localResults.query}」相关曲目",
                                fontSize = CloudyType.Secondary,
                                color = c.inkSecondary,
                                modifier = Modifier.padding(horizontal = 20.dp, vertical = 8.dp),
                            )
                            if (filtersActive) CloudySecondaryButton(
                                "重置筛选", modifier = Modifier.padding(horizontal = 20.dp),
                                onClick = { qualityFilter = SearchQualityFilter.ALL; sourceFilter = emptyList(); sortBy = SearchSortBy.RELEVANCE },
                            ) else Text(
                                "试试更短的关键词，或输入歌手名", style = MaterialTheme.typography.bodyMedium,
                                color = c.inkSecondary, modifier = Modifier.padding(horizontal = 20.dp),
                            )
                        }
                    } else {
                        val shown = if (showAllTracks) localResults.tracks.size else minOf(3, localResults.tracks.size)
                        items(shown, key = { "search_loc_${localTracks[it].identityKey}" }, contentType = { "local" }) { index ->
                            val hit = localResults.tracks[index]
                            SwipeSongRow(
                                key = "local_${hit.track.identityKey}",
                                reveal = swipes,
                                isFavorite = hit.track.identityKey in ui.favoriteKeys,
                                onPlayNext = { onPlayNext(hit.track) },
                                onAddToPlaylist = { onRequestAddToPlaylist(hit.track) },
                                onToggleFavorite = { onToggleFavorite(hit.track) },
                            ) {
                                HighlightedSearchTrackRow(
                                    hit = hit,
                                    isPlaying = hit.track.identityKey == currentPlayingKey,
                                    isActuallyPlaying = hit.track.identityKey == currentPlayingKey && isPlaying,
                                    isFavorite = hit.track.identityKey in ui.favoriteKeys,
                                    onClick = {
                                        onResultUsed()
                                        onTapResult(localTracks, index)
                                    },
                                    onToggleFavorite = { onToggleFavorite(hit.track) },
                                    onLongClick = { enterBatch(); batch = batch.toggle(hit.track.identityKey) },
                                    onMoreClick = onOpenTrackActions?.let { cb -> { cb(hit.track) } }
                                        ?: { onPlayNext(hit.track) },
                                )
                            }
                        }
                    }

                    // 专辑: 120dp cards in a row.
                    if (localResults.albums.isNotEmpty()) {
                        item(key = "search_albums") {
                            SearchSectionTitle("专辑", count = "${localResults.albums.size}")
                            LazyRow(
                                contentPadding = PaddingValues(horizontal = 20.dp),
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                items(localResults.albums, key = { "salb_${it.album.key}" }) { hit ->
                                    val alb = hit.album
                                    SearchAlbumBar(
                                        title = alb.title,
                                        subtitle = buildString {
                                            if (alb.year > 0) append("${alb.year} · ")
                                            append("${alb.trackCount} 首")
                                        },
                                        coverUri = alb.coverUri,
                                        onClick = {
                                            onResultUsed()
                                            if (onOpenAlbumDetail != null) {
                                                onOpenAlbumDetail(MusicPage.Album(alb))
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
                                        // 一屏并排两张，多了左右滑。
                                        modifier = Modifier.fillParentMaxWidth(0.4857f),
                                    )
                                }
                            }
                        }
                    }

                    // Other matching artists (the first one is the best match above).
                    val otherArtists = localResults.artists.let { it.subList(minOf(1, it.size), it.size) }
                    if (otherArtists.isNotEmpty()) {
                        item(key = "search_artists") {
                            SearchSectionTitle("歌手", count = "${localResults.artists.size}")
                            LazyRow(
                                contentPadding = PaddingValues(horizontal = 20.dp),
                                horizontalArrangement = Arrangement.spacedBy(16.dp),
                            ) {
                                items(otherArtists, key = { "sart_${it.artist.name}" }) { hit ->
                                    Column(
                                        modifier = Modifier
                                            .width(72.dp)
                                            .clickable { onResultUsed(); onOpenArtist(hit.artist.name) },
                                        horizontalAlignment = Alignment.CenterHorizontally,
                                    ) {
                                        CoverArt(coverUri = hit.artist.coverUri, size = 64.dp, cornerRadius = 32.dp, seed = hit.artist.name)
                                        Text(
                                            text = highlightAnnotated(hit.artist.name, hit.nameHighlights, c.accentInk),
                                            fontSize = CloudyType.Secondary,
                                            color = c.inkPrimary,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.padding(top = 6.dp),
                                        )
                                    }
                                }
                            }
                        }
                    }

                    // 歌单
                    if (localResults.playlists.isNotEmpty()) {
                        item(key = "search_playlists_header") {
                            val more = localResults.playlists.size > 6 && !showAllPlaylists
                            SearchSectionTitle(
                                text = "歌单",
                                count = "${localResults.playlists.size}",
                                expandLabel = if (more) "展开" else null,
                                onExpand = { showAllPlaylists = true },
                            )
                        }
                        items(if (showAllPlaylists) localResults.playlists else localResults.playlists.take(6), key = { "spl_${it.playlist.id}" }, contentType = { "playlist" }) { hit ->
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .heightIn(min = 64.dp)
                                    .clickable { onResultUsed(); onOpenPlaylist(hit.playlist) }
                                    .padding(horizontal = 20.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                CoverArt(coverUri = hit.playlist.coverUri, size = 48.dp, cornerRadius = CloudyCorners.Small, seed = hit.playlist.id)
                                Spacer(Modifier.width(12.dp))
                                Column(Modifier.weight(1f)) {
                                    Text(
                                        text = highlightAnnotated(hit.playlist.name, hit.nameHighlights, c.accentInk),
                                        fontSize = CloudyType.Body,
                                        color = c.inkPrimary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Text("${hit.playlist.trackCount} 首", fontSize = CloudyType.Secondary, color = c.inkSecondary)
                                }
                            }
                        }
                    }

                    // 文件夹
                    if (localResults.folders.isNotEmpty()) {
                        item(key = "search_folders") {
                            SearchSectionTitle("文件夹", count = "${localResults.folders.size}")
                            LazyRow(
                                contentPadding = PaddingValues(horizontal = 20.dp),
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                items(localResults.folders, key = { "sfld_${it.folderPath}" }) { hit ->
                                    Row(
                                        modifier = Modifier
                                            .clip(CircleShape)
                                            .background(c.segTrack)
                                            .clickable { onResultUsed(); onOpenFolder(hit.folderPath) }
                                            .padding(horizontal = 12.dp, vertical = 7.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        Icon(CloudyIcons.Folder, contentDescription = null, tint = c.accent, modifier = Modifier.size(15.dp))
                                        Text(
                                            text = highlightAnnotated(hit.folderName, hit.nameHighlights, c.accentInk),
                                            fontSize = CloudyType.Secondary,
                                            color = c.inkPrimary,
                                            maxLines = 1,
                                        )
                                        Text("${hit.trackCount}", fontSize = CloudyType.Small, color = c.inkMuted)
                                    }
                                }
                            }
                        }
                    }
                }

                // Online Sources Section (ONLY when scope != LOCAL — never sends requests in LOCAL mode).
                // Without enabled sources 全部 shows nothing (mock 14 has no online block), 在线音源 says why.
                if (ui.searchScope == SearchScope.REMOTE && enabledSourcesCount == 0) {
                    item(key = "remote_no_source") {
                        Row(
                            Modifier.fillMaxWidth().heightIn(min = 54.dp).padding(start = 20.dp, end = 12.dp, top = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text("没有启用的音源", fontSize = CloudyType.Body, color = c.inkSecondary, modifier = Modifier.weight(1f))
                            Text(
                                "去添加", fontSize = CloudyType.Action, fontWeight = FontWeight.SemiBold, color = c.accentInk,
                                modifier = Modifier.clip(CircleShape).clickable(onClick = onOpenSources).padding(horizontal = 10.dp, vertical = 16.dp),
                            )
                        }
                    }
                }
                if (ui.searchScope != SearchScope.LOCAL && enabledSourcesCount > 0) {
                    // 在线段标题：灰字是数量或状态（稿 2 / 2b），不能点。
                    item(key = "remote_header") {
                        SearchSectionTitle(
                            "在线",
                            count = when {
                                ui.isSearching || remote == null -> "搜索中"
                                !ui.searchError.isNullOrBlank() -> "搜索失败"
                                !ui.submitted -> "未搜索"
                                remoteTracks.isEmpty() -> "没有匹配歌曲"
                                else -> "${remoteTracks.size}"
                            },
                            // 没有本地「歌曲」段时，多选入口放在这里。
                            onSelect = enterBatch.takeIf {
                                remoteTracks.isNotEmpty() && (ui.searchScope == SearchScope.REMOTE || localResults?.tracks.isNullOrEmpty())
                            },
                        )
                    }

                    if (ui.isSearching || remote == null) {
                        items(4) { TrackRowSkeleton() }
                    }

                    if (!ui.searchError.isNullOrBlank()) {
                        item(key = "remote_error") {
                            GlassCard(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 20.dp, vertical = 6.dp),
                                cornerRadius = CloudyCorners.Pane,
                                padding = 14.dp,
                            ) {
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Text(
                                        ui.searchError, fontSize = CloudyType.Secondary, color = c.inkSecondary,
                                        modifier = Modifier.weight(1f).semantics { liveRegion = LiveRegionMode.Polite },
                                    )
                                    BarIconButton(CloudyIcons.Refresh, "重试在线搜索", submit, enabled = canSubmit, tint = c.accent)
                                }
                            }
                        }
                    } else if (remoteTracks.isNotEmpty()) {
                        itemsIndexed(remoteTracks, key = { _, t -> "search_rem_${t.identityKey}" }, contentType = { _, _ -> "remote" }) { index, track ->
                            SwipeSongRow(
                                key = "remote_${track.identityKey}",
                                reveal = swipes,
                                isFavorite = track.identityKey in ui.favoriteKeys,
                                onPlayNext = { onPlayNext(track) },
                                onAddToPlaylist = { onRequestAddToPlaylist(track) },
                                onToggleFavorite = { onToggleFavorite(track) },
                            ) {
                                TrackRow(
                                    track = track,
                                    isPlaying = track.identityKey == currentPlayingKey,
                                    isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                                    isFavorite = track.identityKey in ui.favoriteKeys,
                                    onClick = { onTapResult(remoteTracks, index) },
                                    onLongClick = { enterBatch(); batch = batch.toggle(track.identityKey) },
                                    onLongClickLabel = "多选",
                                    onToggleFavorite = { onToggleFavorite(track) },
                                    onPlayNext = { onPlayNext(track) },
                                    onAddToPlaylist = { onRequestAddToPlaylist(track) },
                                    onMoreClick = onOpenTrackActions?.let { cb -> { cb(track) } },
                                    highlight = { highlightAnnotated(it, SearchNormalizer.highlightRanges(it, q), c.accentInk) },
                                )
                            }
                        }
                    }
                }
            }
        }
        if (batch.active && selection != null) {
            val picked = remember(batch, SnapshotRef(selectable)) { batch.orderedSelected(selectable) }
            val actions = BatchActions(selectionState, picked)
            BatchActionBar(
                selectedCount = picked.size,
                totalVisibleCount = selectable.size,
                onToggleSelectAll = { batch = batch.toggleSelectAll(selectable) },
                onInvert = { batch = batch.invert(selectable) },
                onExit = actions::exit,
                onPlayNext = { actions.submit(onBatchPlayNext) },
                onAppendToQueue = { actions.submit(onAppendToQueue) },
                onAddToPlaylist = { actions.choosePlaylist(onBatchAddToPlaylist) },
                onFavorite = { actions.submit(onBatchFavorite) },
                onDownload = { actions.submit(onBatchDownload) },
                allFavorited = rememberAllFavorited(picked, ui.favoriteKeys),
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .sideInsets()
                    .padding(start = 12.dp, end = 12.dp, bottom = (bottomContentPadding - 8.dp).coerceAtLeast(8.dp)),
            )
        }
    }
}

/** Counts + a few distinct covers for the 浏览曲库 cards. */
private data class SearchBrowseStats(val artistCount: Int, val albumCount: Int, val folderCount: Int, val covers: List<String>)

private fun searchBrowseStats(tracks: List<TrackItem>, context: DiscoveryContext): SearchBrowseStats {
    val artists = tracks.flatMapTo(hashSetOf()) { SmartDiscoveryEngine.splitArtists(it.artist) }.size
    val albums = tracks.albumsMatching(tracks).size
    val folders = context.tracks.asSequence().map { context.folderOf(it) }.filter { it.isNotBlank() }.distinct().count()
    val covers = tracks.previewCovers()
    return SearchBrowseStats(artists, albums, folders, covers)
}

@Composable
private fun HistoryChip(term: String, showRemove: Boolean, onClick: () -> Unit, onRemove: () -> Unit) {
    val c = CloudyTheme.colors
    Row(
        Modifier.heightIn(min = 48.dp).drawBehind {
            // The capsule is drawn smaller than the 48dp touch area around it.
            val inset = 6.dp.toPx()
            val top = Offset(0f, inset)
            val area = Size(size.width, size.height - inset * 2)
            val round = CornerRadius(area.height / 2)
            drawRoundRect(c.surface, top, area, round)
            drawRoundRect(c.hairline, top, area, round, style = Stroke(1.dp.toPx()))
        },
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier.weight(1f, fill = false).heightIn(min = 48.dp).clip(CircleShape)
                .clickable(role = Role.Button, onClick = onClick)
                .padding(start = 14.dp, end = if (showRemove) 2.dp else 14.dp),
            contentAlignment = Alignment.Center,
        ) {
            Text(term, fontSize = CloudyType.Value, color = c.inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        // 编辑 mode only (精修 batch 2, confirmed): deleting a single entry is a deliberate 2-tap action,
        // not a stray tap away, so 5 entries fit two lines instead of three when not editing.
        if (showRemove) {
            IconButton(onClick = onRemove, modifier = Modifier.size(48.dp)) {
                Icon(CloudyIcons.Close, contentDescription = "删除搜索记录「$term」", tint = c.inkMuted, modifier = Modifier.size(15.dp))
            }
        }
    }
}

/** Short photo card: cover photo, tinted gradient, white label + count. */
@Composable
private fun BrowseCard(title: String, count: String, coverUri: String?, tint: Color, onClick: () -> Unit, modifier: Modifier = Modifier) {
    Box(
        modifier = modifier
            .pressScale()
            // 76dp, growing only when large type needs the room.
            .height(maxOf(76.dp, with(LocalDensity.current) { 44.sp.toDp() } + 18.dp))
            .shadow(10.dp, RoundedCornerShape(CloudyCorners.Pane), ambientColor = Color.Black.copy(alpha = 0.3f), spotColor = Color.Black.copy(alpha = 0.3f))
            .clip(RoundedCornerShape(CloudyCorners.Pane))
            .background(tint)
            .clickable(onClick = onClick),
    ) {
        if (!coverUri.isNullOrBlank()) {
            AsyncImage(model = coverUri, contentDescription = null, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
        }
        Box(
            Modifier
                .fillMaxSize()
                .background(
                    Brush.linearGradient(
                        0.2f to Color.Transparent,
                        0.85f to tint.copy(alpha = 0.93f),
                        start = Offset(Float.POSITIVE_INFINITY, 0f),
                        end = Offset(0f, Float.POSITIVE_INFINITY),
                    ),
                ),
        )
        Column(Modifier.align(Alignment.BottomStart).padding(start = 14.dp, bottom = 8.dp)) {
            Text(title, fontSize = CloudyType.Section, fontWeight = FontWeight.Bold, color = Color.White, maxLines = 1)
            Text(count, fontSize = CloudyType.Small, color = Color.White.copy(alpha = 0.8f), maxLines = 1)
        }
    }
}

/**
 * 段标题：[count] 是不能点的灰字（数量或状态）；黑字带箭头的「展开 ⌄」和多选方框才能点。
 */
@Composable
private fun SearchSectionTitle(
    text: String,
    count: String? = null,
    expandLabel: String? = null,
    onExpand: (() -> Unit)? = null,
    onSelect: (() -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 20.dp, end = 6.dp, top = 8.dp)
            .heightIn(min = 48.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Row(modifier = Modifier.weight(1f)) {
            Text(text = text, fontSize = CloudyType.Section, fontWeight = FontWeight.Bold, color = c.inkPrimary, modifier = Modifier.alignByBaseline())
            if (count != null) {
                Text(
                    count, fontSize = CloudyType.Control, color = c.inkSecondary,
                    modifier = Modifier.padding(start = 6.dp).alignByBaseline(),
                )
            }
        }
        if (expandLabel != null && onExpand != null) {
            Row(
                modifier = Modifier
                    .clip(CircleShape)
                    .clickable(role = Role.Button, onClick = onExpand)
                    .heightIn(min = 48.dp)
                    .padding(horizontal = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(2.dp),
            ) {
                Text(expandLabel, fontSize = CloudyType.Control, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
                Icon(CloudyIcons.ChevronDown, contentDescription = null, tint = c.inkPrimary, modifier = Modifier.size(14.dp))
            }
        }
        if (onSelect != null) {
            IconButton(onClick = onSelect, modifier = Modifier.size(48.dp)) {
                Icon(CloudyIcons.Select, contentDescription = "多选", tint = c.inkSecondary, modifier = Modifier.size(20.dp))
            }
        }
    }
}

/** 专辑横条（稿 2）：小封面 + 名称 + 首数。 */
@Composable
private fun SearchAlbumBar(title: String, subtitle: String, coverUri: String, onClick: () -> Unit, modifier: Modifier = Modifier) {
    val c = CloudyTheme.colors
    val shape = RoundedCornerShape(14.dp)
    Row(
        modifier = modifier
            .heightIn(min = 64.dp)
            .clip(shape)
            .background(c.surface)
            .border(1.dp, c.hairline, shape)
            .clickable(onClick = onClick)
            .padding(start = 8.dp, end = 12.dp, top = 8.dp, bottom = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        CoverArt(coverUri = coverUri, size = 48.dp, cornerRadius = CloudyCorners.Small, seed = title)
        Spacer(Modifier.width(10.dp))
        Column(Modifier.weight(1f)) {
            Text(title, fontSize = CloudyType.Body, color = c.inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(subtitle, fontSize = CloudyType.Secondary, color = c.inkSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

/** 全部/本地/在线 range tabs living on the title row itself (design C, 精修 batch 2 confirmed). */
@Composable
private fun SearchScopeTabs(scope: SearchScope, onSelect: (SearchScope) -> Unit) {
    val c = CloudyTheme.colors
    Row(horizontalArrangement = Arrangement.spacedBy(16.dp)) {
        SearchScope.entries.forEach { s ->
            val selected = s == scope
            val label = when (s) {
                SearchScope.ALL -> "全部"
                SearchScope.LOCAL -> "本地"
                SearchScope.REMOTE -> "在线"
            }
            Column(
                modifier = Modifier
                    .heightIn(min = 40.dp)
                    .clickable(role = Role.Button, onClick = { onSelect(s) })
                    .semantics { contentDescription = "搜索范围：$label" },
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Spacer(Modifier.height(10.dp))
                Text(
                    label,
                    fontSize = CloudyType.Action,
                    fontWeight = if (selected) FontWeight.Bold else FontWeight.Normal,
                    color = if (selected) c.inkPrimary else c.inkMuted,
                )
                Box(
                    Modifier
                        .padding(top = 3.dp, bottom = 2.dp)
                        .size(width = 18.dp, height = 3.dp)
                        .clip(RoundedCornerShape(2.dp))
                        .background(if (selected) c.accent else Color.Transparent),
                )
            }
        }
    }
}

/** Song row with match highlights (and a lyrics snippet when the match was in the lyrics). */
@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
private fun HighlightedSearchTrackRow(
    hit: TrackSearchHit,
    isPlaying: Boolean,
    isActuallyPlaying: Boolean,
    isFavorite: Boolean,
    onClick: () -> Unit,
    onLongClick: () -> Unit,
    onToggleFavorite: () -> Unit,
    onMoreClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    val track = hit.track
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 54.dp)
            .combinedClickable(onClick = onClick, onLongClick = onLongClick, onLongClickLabel = "多选")
            .padding(start = 20.dp, end = 6.dp, top = 6.dp, bottom = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(contentAlignment = Alignment.Center) {
            CoverArt(coverUri = track.coverUri, size = 42.dp, cornerRadius = CloudyCorners.Small, seed = track.title + track.artist)
            if (isPlaying) {
                Box(
                    modifier = Modifier
                        .size(42.dp)
                        .clip(RoundedCornerShape(CloudyCorners.Small))
                        .background(Color.Black.copy(alpha = 0.35f)),
                    contentAlignment = Alignment.Center,
                ) {
                    AnimatedEqBars(isPlaying = isActuallyPlaying, color = Color.White, barCount = 3, maxHeight = 14.dp)
                }
            }
        }
        Spacer(Modifier.width(12.dp))
        Column(modifier = Modifier.weight(1f)) {
            val titleStyle = LocalTextStyle.current.merge(
                TextStyle(
                    fontSize = CloudyType.Body,
                    lineHeight = 21.sp,
                    fontWeight = if (isPlaying) FontWeight.SemiBold else FontWeight.Normal,
                    color = if (isPlaying) c.accentInk else c.inkPrimary,
                ),
            )
            BadgePlacement(track.title, titleStyle, track.listBadge()) { titleBadge, artistBadge ->
                SongTitleLine(highlightAnnotated(track.title, hit.titleHighlights, c.accentInk), titleStyle, titleBadge)
                val metaAnnotated = buildAnnotatedString {
                    append(highlightAnnotated(track.artist.ifBlank { "未知歌手" }, hit.artistHighlights, c.accentInk))
                    // A badge moved down here takes the album's place.
                    if (artistBadge == null && track.album.isNotBlank()) {
                        append(" · ")
                        append(highlightAnnotated(track.album, hit.albumHighlights, c.accentInk))
                    }
                }
                ArtistLine(artistBadge) { modifier ->
                    Text(
                        text = metaAnnotated,
                        modifier = modifier,
                        fontSize = CloudyType.Secondary,
                        lineHeight = 18.sp,
                        color = c.inkSecondary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
            if (hit.matchedInLyrics && hit.lyricsSnippet.isNotBlank()) {
                Text(
                    text = "歌词：${hit.lyricsSnippet}",
                    fontSize = CloudyType.Small,
                    color = c.accentInk,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        IconButton(onClick = withTapFeedback(onToggleFavorite), modifier = Modifier.size(48.dp)) {
            Icon(
                imageVector = if (isFavorite) CloudyIcons.HeartFilled else CloudyIcons.Heart,
                contentDescription = if (isFavorite) "取消喜欢" else "喜欢",
                tint = if (isFavorite) c.heart else c.inkMuted,
                modifier = Modifier.heartBounce(isFavorite).size(20.dp),
            )
        }
        IconButton(onClick = onMoreClick, modifier = Modifier.size(48.dp)) {
            Icon(
                imageVector = CloudyIcons.MoreV,
                contentDescription = "更多操作",
                tint = c.inkMuted,
                modifier = Modifier.size(20.dp),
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

/**
 * The funnel, now beside the range tabs on the title row instead of inside the search box (精修 batch
 * 2, confirmed design C): it only manages 排序/音质/来源, which apply to local results, so it's
 * disabled and grayed out while scope is 在线 instead of showing an empty panel.
 */
@Composable
private fun SearchFilterMenu(
    scope: SearchScope,
    sortBy: SearchSortBy,
    onSortBy: (SearchSortBy) -> Unit,
    qualityFilter: SearchQualityFilter,
    onQualityFilter: (SearchQualityFilter) -> Unit,
    sourceFilter: List<SearchSourceFilter>,
    onSourceFilter: (List<SearchSourceFilter>) -> Unit,
    active: Boolean,
) {
    val c = CloudyTheme.colors
    var expanded by remember { mutableStateOf(false) }
    val enabled = scope != SearchScope.REMOTE
    Box {
        IconButton(onClick = { expanded = true }, enabled = enabled, modifier = Modifier.size(40.dp)) {
            Icon(
                CloudyIcons.Funnel,
                contentDescription = if (enabled) "筛选：排序与音质" else "筛选（仅对本地生效，在线范围下不可用）",
                tint = if (!enabled) c.inkMuted.copy(alpha = 0.35f) else if (active) c.accent else c.inkSecondary,
                modifier = Modifier.size(18.dp),
            )
        }
        if (expanded) CloudySheet(onDismiss = { expanded = false }) {
            Column(Modifier.fillMaxWidth().padding(start = 18.dp, end = 18.dp, top = 8.dp, bottom = 14.dp)) {
                SheetTitleRow(
                    "排序与筛选",
                    onDone = { expanded = false },
                    // Only 排序/音质/来源 reset here -- the search range is never touched (精修 batch 2, confirmed).
                    onReset = {
                        onQualityFilter(SearchQualityFilter.ALL)
                        onSourceFilter(emptyList())
                        onSortBy(SearchSortBy.RELEVANCE)
                    },
                )
                Column(
                    Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState()).padding(top = 8.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    // 5 options laid out directly, applied immediately on tap (was: open a submenu,
                    // pick, tap 完成 -- 4 taps down to 3; 精修 batch 2, confirmed).
                    SegmentOptions("排序", SearchSortBy.entries.map { it to it.label }, sortBy, onSortBy)
                    // 音质 is single-select now (picking several used to only count the widest one anyway).
                    SegmentOptions("音质", SearchQualityFilter.entries.map { it to it.label }, qualityFilter, onQualityFilter)
                    FilterOptions("来源 · 可多选", SearchSourceFilter.entries, { it.label }, {
                        it in sourceFilter || (it == SearchSourceFilter.ALL && sourceFilter.isEmpty())
                    }) { onSourceFilter(sourceFilter.toggleFilter(it, SearchSourceFilter.ALL)) }
                }
            }
        }
    }
}

private fun <T> List<T>.toggleFilter(option: T, all: T): List<T> = when {
    option == all -> emptyList()
    option in this -> this - option
    else -> this + option
}

@Composable
private fun <T> SegmentOptions(title: String, options: List<Pair<T, String>>, selected: T, onSelect: (T) -> Unit) {
    Column {
        MenuGroupLabel(title)
        DesktopSegmentedControl(items = options, selected = selected, onSelect = onSelect, fill = true, minHeight = 48.dp)
    }
}

/** One row of equal-width selectable cells (multi- or single-select, per [isSelected]/[select]). */
@Composable
private fun <T> FilterOptions(
    title: String, options: List<T>, label: (T) -> String, isSelected: (T) -> Boolean, select: (T) -> Unit,
) {
    val c = CloudyTheme.colors
    Column {
        MenuGroupLabel(title)
        Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            options.forEach { item ->
                val chosen = isSelected(item)
                val shape = RoundedCornerShape(CloudyCorners.Card)
                Box(
                    Modifier.weight(1f).fillMaxHeight().heightIn(min = 48.dp).clip(shape)
                        .background(if (chosen) c.accentSoft else Color.Transparent)
                        .border(1.dp, if (chosen) c.accent else c.hairline, shape)
                        .semantics { this.selected = chosen }
                        .clickable(role = Role.Button) { select(item) }.padding(horizontal = 4.dp, vertical = 8.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(label(item), fontSize = CloudyType.Secondary, textAlign = TextAlign.Center,
                        color = if (chosen) c.accentInk else c.inkPrimary)
                }
            }
        }
    }
}

@Composable
private fun MenuGroupLabel(text: String) {
    Text(
        text = text,
        fontSize = CloudyType.Small,
        fontWeight = FontWeight.SemiBold,
        color = CloudyTheme.colors.inkMuted,
        modifier = Modifier.padding(top = 2.dp, bottom = 6.dp),
    )
}
