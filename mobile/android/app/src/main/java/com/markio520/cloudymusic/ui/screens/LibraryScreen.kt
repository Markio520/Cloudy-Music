@file:OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)

package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.selection.selectable
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import com.markio520.cloudymusic.ui.components.CloudySheet
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.selected
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.drag
import androidx.compose.runtime.key
import androidx.compose.runtime.LaunchedEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.semantics
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.foundation.rememberScrollState
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.rememberReorderState
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.components.staggerIn
import com.markio520.cloudymusic.ui.components.rememberStaggerGate
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.statusBars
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
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.ui.platform.LocalDensity
import com.markio520.cloudymusic.model.albumsMatching
import com.markio520.cloudymusic.model.albumGroup
import com.markio520.cloudymusic.model.UNKNOWN_ARTIST
import com.markio520.cloudymusic.model.isUnknownArtist
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.draw.clip
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.local.CategorySortFilterPrefs
import com.markio520.cloudymusic.data.discovery.SearchNormalizer
import com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine
import com.markio520.cloudymusic.data.local.LibraryManager
import com.markio520.cloudymusic.data.local.LibraryQualityFilter
import com.markio520.cloudymusic.data.stats.TrackPlayStats
import com.markio520.cloudymusic.data.local.LibrarySortField
import com.markio520.cloudymusic.model.AlbumSummary
import com.markio520.cloudymusic.model.librarySource
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.AlbumGalleryCard
import com.markio520.cloudymusic.ui.components.BarIconButton
import com.markio520.cloudymusic.ui.components.PageTopBar
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.mistHeaderBackground
import com.markio520.cloudymusic.ui.components.EmptyMusicLibrary
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.PlayAllBar
import com.markio520.cloudymusic.ui.components.SortLabel
import com.markio520.cloudymusic.ui.components.SortRow
import com.markio520.cloudymusic.ui.components.SortDivider
import com.markio520.cloudymusic.ui.components.SortSheetHeader
import com.markio520.cloudymusic.ui.components.SwipeSongRow
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.components.TrackRowSkeleton
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.avatarInitial
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType

/**
 * Where the library is shown: as the 音乐库 tab (歌曲 / 专辑 / 歌手 / 歌单), or as a single-purpose
 * browser opened from 我的 → 本地与扫描 (文件夹) / 音源管理 (来源).
 */
enum class LibraryBrowse(val title: String, val segment: String) {
    FOLDERS("按文件夹浏览", "folders"),
    SOURCES("按来源浏览", "sources"),
}

private val librarySegments = listOf("playlists" to "歌单", "songs" to "歌曲", "albums" to "专辑", "artists" to "歌手", "folders" to "文件夹")


/** One row of 音乐库 → 歌手 (design 06): name, cover used as avatar, song and album counts. */
internal data class LibraryArtist(val name: String, val tracks: List<TrackItem>, val albumCount: Int, val avatarUri: String)

/**
 * Groups [tracks] by artist. Without a stored sort for 歌手 (or when sorting by artist / title) the
 * list is by name (design 06 「按名称」); otherwise it keeps the order of [tracks].
 */
internal fun libraryArtists(tracks: List<TrackItem>, byName: Boolean, ascending: Boolean = true): List<LibraryArtist> {
    // A song by several artists shows up under each of them, as on the artist page.
    class Group(val name: String, val tracks: MutableList<TrackItem> = mutableListOf())
    val byArtist = linkedMapOf<String, Group>()
    for (track in tracks) for (name in SmartDiscoveryEngine.splitArtists(track.artist)) {
        byArtist.getOrPut(SearchNormalizer.normalize(name)) { Group(name) }.tracks += track
    }
    val groups = byArtist.values.map { group ->
        val list = group.tracks
        LibraryArtist(
            name = group.name,
            tracks = list,
            albumCount = list.asSequence().mapNotNull { it.albumGroup() }.distinct().count(),
            avatarUri = if (group.name == UNKNOWN_ARTIST) "" else list.firstOrNull { it.coverUri.isNotBlank() }?.coverUri.orEmpty(),
        )
    }
    if (!byName) return groups
    // Unknown artist always sinks to the end (design 06).
    val (unknown, known) = groups.partition { it.name == UNKNOWN_ARTIST }
    return known.sortedByName(ascending) { it.name } + unknown
}

private fun <T> List<T>.sortedByName(ascending: Boolean, name: (T) -> String): List<T> {
    val order = compareBy(LibraryManager.nameOrder(), name)
    return sortedWith(if (ascending) order else order.reversed())
}

/** Formats the library really has, most frequent first. */
internal fun libraryFormats(tracks: List<TrackItem>): List<String> =
    tracks.groupingBy { it.format.trim().uppercase() }.eachCount()
        .filterKeys { it.isNotEmpty() && it != "UNKNOWN" }
        .entries.sortedWith(compareByDescending<Map.Entry<String, Int>> { it.value }.thenBy { it.key }).map { it.key }

internal const val LETTER_BAR_MIN = 50

/** Letters with the position of their first song; empty when the order or the length has no use for them. */
internal fun letterSections(tracks: List<TrackItem>, field: LibrarySortField): List<Pair<Char, Int>> {
    if (tracks.size <= LETTER_BAR_MIN) return emptyList()
    val name: (TrackItem) -> String = when (field) {
        LibrarySortField.TITLE -> { track -> track.title }
        LibrarySortField.ARTIST -> { track -> track.artist }
        else -> return emptyList()
    }
    return groupLetters(tracks, name)
}

private inline fun <T> groupLetters(rows: List<T>, name: (T) -> String): List<Pair<Char, Int>> {
    val first = linkedMapOf<Char, Int>()
    rows.forEachIndexed { index, row -> first.putIfAbsent(LibraryManager.nameLetter(name(row)), index) }
    return first.toList()
}

private inline fun <T> collectionLetters(rows: List<T>, name: (T) -> String): List<Pair<Char, Int>> {
    if (rows.size < 12) return emptyList()
    return groupLetters(rows, name).sortedBy { if (it.first == '#') Int.MAX_VALUE else it.first.code }
        .takeIf { it.size > 1 }.orEmpty()
}

internal fun libraryGridColumns(widthDp: Int): Int = ((widthDp - 28) / 168).coerceIn(2, 6)

internal fun folderParents(path: String): List<Pair<String, String>> {
    val parents = mutableListOf("全部文件夹" to "")
    var prefix = ""
    for (part in path.split('/').dropLast(1)) {
        prefix = if (prefix.isEmpty()) part else "$prefix/$part"
        parents += part to prefix
    }
    return parents
}

/** Sort label next to the count line (designs 03 / 05 / 06). */
internal fun librarySortLabel(segment: String, prefs: CategorySortFilterPrefs, byName: Boolean): String = when {
    segment == "artists" && byName -> "按名称"
    segment == "albums" && (prefs.sortField == LibrarySortField.TITLE || prefs.sortField == LibrarySortField.ALBUM) -> "按名称"
    segment == "albums" && prefs.sortField == LibrarySortField.ADDED_AT -> if (prefs.ascending) "最早添加" else "最近添加"
    else -> prefs.sortField.label
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun LibraryScreen(
    ui: MainUiState,
    currentPlayingKey: String?,
    isPlaying: Boolean,
    bottomContentPadding: Dp,
    onQueryChange: (String) -> Unit,
    onAddMusic: () -> Unit,
    onOpenPrivateCloud: () -> Unit,
    onPlayTracks: (List<TrackItem>, Int) -> Unit,
    /** Tap on a single song row (honours 设置「单击歌曲时」); 播放全部 keeps [onPlayTracks]. */
    onTapTrack: (List<TrackItem>, Int) -> Unit = onPlayTracks,
    onOpenAlbum: (AlbumSummary) -> Unit,
    onOpenArtistCollection: (String, List<TrackItem>) -> Unit,
    onOpenSourceCollection: (String, List<TrackItem>) -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onPlayNext: (TrackItem) -> Unit,
    onBatchPlayNext: (List<TrackItem>) -> Unit,
    onRequestAddToPlaylist: (TrackItem) -> Unit,
    onOpenScanManage: () -> Unit = {},
    onUpdateCategoryPrefs: (String, com.markio520.cloudymusic.data.local.CategorySortFilterPrefs) -> Unit = { _, _ -> },
    onAppendToQueue: (List<TrackItem>) -> Unit = {},
    onBatchFavorite: (List<TrackItem>) -> Unit = {},
    /** Second argument: call once the songs were added (leaves multi-select). */
    onBatchAddToPlaylist: (List<TrackItem>, () -> Unit) -> Unit = { _, _ -> },
    onBatchDownload: (List<TrackItem>) -> Unit = {},
    onBatchRemoveFromLibrary: (List<TrackItem>) -> Unit = {},
    onOpenTrackActions: (TrackItem) -> Unit = {},
    browse: LibraryBrowse? = null,
    onBack: () -> Unit = {},
    onOpenFavorites: () -> Unit = {},
    onOpenPlaylist: (com.markio520.cloudymusic.model.PlaylistItem) -> Unit = {},
    onCreatePlaylist: (String) -> Unit = {},
    onRenamePlaylist: (String, String) -> Unit = { _, _ -> },
    onDeletePlaylist: (String) -> Unit = {},
    onImportPlaylist: () -> Unit = {},
    onPinPlaylist: ((com.markio520.cloudymusic.model.PlaylistItem) -> Unit)? = null,
    onSortPlaylists: (com.markio520.cloudymusic.model.PlaylistSort) -> Unit = {},
    onMovePlaylist: (Int, Int) -> Unit = { _, _ -> },
    /** Segment to switch to once (e.g. 搜索 → 浏览曲库 → 歌手); cleared through [onSegmentRequestHandled]. */
    requestedSegment: String? = null,
    onSegmentRequestHandled: () -> Unit = {},
    /** Last computed list per segment, kept by the caller so a tab switch shows it (and its scroll position) at once. */
    listingCache: MutableMap<String, LibraryListing> = remember { mutableMapOf() },
    /** Counted plays by song, read only while the list is sorted by them. */
    playStats: StateFlow<Map<String, TrackPlayStats>>? = null,
    onScan: () -> Unit = onAddMusic,
) {
    val staggerGate = rememberStaggerGate()
    val c = CloudyTheme.colors
    // An empty library opens on 歌曲, where 添加音乐 is. Until the library is read this is "" (nothing
    // selected), so 歌单 does not flash first. Once set it stays: adding songs does not move the page.
    var chosenSegment by androidx.compose.runtime.saveable.rememberSaveable { mutableStateOf("") }
    val defaultSegment = when {
        ui.localTracks.isNotEmpty() -> "playlists"
        ui.libraryReady -> "songs"
        else -> ""
    }
    androidx.compose.runtime.LaunchedEffect(defaultSegment) { if (chosenSegment.isEmpty()) chosenSegment = defaultSegment }
    val tabSegment = chosenSegment.ifEmpty { defaultSegment }
    androidx.compose.runtime.LaunchedEffect(requestedSegment) {
        if (requestedSegment != null && librarySegments.any { it.first == requestedSegment }) {
            chosenSegment = requestedSegment
            onSegmentRequestHandled()
        }
    }
    val segTab = browse?.segment ?: tabSegment
    val playlistEdit = rememberPlaylistEditState()
    var currentFolderPath by androidx.compose.runtime.saveable.rememberSaveable { mutableStateOf("") }
    var showSortFilterSheet by rememberSaveable { mutableStateOf(false) }
    var albumGrid by androidx.compose.runtime.saveable.rememberSaveable { mutableStateOf(true) }
    val selectionState = remember(segTab) { mutableStateOf(com.markio520.cloudymusic.model.BatchSelectionState()) }
    var batchState by selectionState
    var pendingLibraryRemoval by remember(segTab) { mutableStateOf<BatchActions?>(null) }

    // Playlists have no sort/filter prefs of their own; keep the song prefs untouched for them.
    val categoryKey = if (segTab == "playlists") "songs" else segTab
    val storedPrefs = ui.categorySortFilter[categoryKey]
    val prefs = storedPrefs ?: CategorySortFilterPrefs()
    val q = ui.libraryQuery.trim()
    // Only the visible segment is computed, off the main thread. Play history matters to one sort order only.
    val recentForSort = if (prefs.sortField == LibrarySortField.RECENT_PLAYED) ui.recentEntries else emptyList()
    val stats = if (segTab != "playlists" && prefs.sortField == LibrarySortField.PLAY_COUNT && playStats != null) {
        playStats.collectAsStateWithLifecycle().value
    } else emptyMap()
    val request = LibraryRequest(
        segTab, SnapshotRef(ui.localTracks), q, storedPrefs, SnapshotRef(recentForSort),
        SnapshotRef(ui.mediaStoreExtra), SnapshotRef(stats),
    )
    val cached = listingCache[segTab]
    var listing by remember(request) { mutableStateOf(cached?.takeIf { it.request == request }) }
    LaunchedEffect(request) {
        // Drop old generations even for tabs that won't be revisited after a rescan.
        listingCache.entries.removeAll { it.value.request?.tracks != request.tracks }
        if (segTab == "playlists" || listing != null || request.tracks.value.isEmpty()) return@LaunchedEffect
        if (q.isNotEmpty() && cached?.query != q) kotlinx.coroutines.delay(150)
        val next = request.resolve(cached)
        listingCache[segTab] = next
        listing = next
    }
    val sortedTracks = listing?.tracks.orEmpty()
    val filtersActive = q.isNotEmpty() || prefs.qualityFilter != LibraryQualityFilter.ALL || prefs.formatFilter.isNotBlank()

    val folderRoot = listing?.folderRoot
    val folder = remember(SnapshotRef(folderRoot), currentFolderPath) {
        folderRoot?.let { LibraryManager.findFolder(it, currentFolderPath) }
    }
    val currentSubFolders = folder?.subFolders.orEmpty()
    val currentFolderTracks = folder?.tracks.orEmpty()
    val activeBatchTracks = if (segTab == "folders") currentFolderTracks else sortedTracks
    val batchPositions = if (segTab == "songs") listing?.positions else null
    androidx.compose.runtime.LaunchedEffect(SnapshotRef(activeBatchTracks), batchState.active, listing != null) {
        if (batchState.active && (listing != null || ui.localTracks.isEmpty())) {
            batchState = batchState.pruneToVisible(activeBatchTracks, batchPositions).state
        }
    }

    val artistsByName = libraryArtistsByName(storedPrefs)
    val albums = listing?.albums.orEmpty()
    val artists = listing?.artists.orEmpty()
    val sources = listing?.sources.orEmpty()

    // Back: leave multi-select first, then climb one folder, then leave the page.
    BackHandler(enabled = segTab == "folders" && currentFolderPath.isNotBlank()) {
        currentFolderPath = com.markio520.cloudymusic.data.local.LibraryManager.getParentFolderPath(currentFolderPath)
    }
    var showSearch by rememberSaveable { mutableStateOf(false) }
    val searching = showSearch || ui.libraryQuery.isNotEmpty()
    val playlistGroups = if (segTab == "playlists") {
        rememberRows(ui.playlists.size, SnapshotRef(ui.playlists), SnapshotRef(ui.playlistImportRecords)) {
            ui.playlists.partition { it.id !in ui.playlistImportRecords }
        }
    } else null
    val listState = rememberLibraryScroll(
        segTab, loading = if (segTab == "playlists") playlistGroups == null else listing == null,
        filtering = segTab != "playlists" && searching, query = q,
        folderPath = currentFolderPath,
    )
    val swipes = key(listState) { com.markio520.cloudymusic.ui.components.rememberSwipeReveal(listState) }
    var orderingPlaylists by remember(segTab) { mutableStateOf(false) }
    val playlistOrder = if (orderingPlaylists) {
        rememberReorderState(ui.playlists, listState, key = { "pl_${it.id}" }, onMove = onMovePlaylist)
    } else null
    BackHandler(enabled = orderingPlaylists) { orderingPlaylists = false }
    val scope = rememberCoroutineScope()
    val searchField = remember { FocusRequester() }
    fun closeSearch() {
        showSearch = false
        onQueryChange("")
    }
    BackHandler(enabled = searching && segTab != "playlists") { closeSearch() }
    // BackHandler gives the last registered handler priority. Keep the query on selection exit.
    BackHandler(enabled = batchState.active) { batchState = batchState.exit() }
    // Everything above the first song: pinned header (with search field and toolbar), filter chip.
    val rowsAbove = 1 + (if (filtersActive) 1 else 0)
    val letters = if (!batchState.active) listing?.letters.orEmpty() else emptyList()
    val albumColumns = if (albumGrid) libraryGridColumns(LocalConfiguration.current.screenWidthDp) else 1
    val playingRow = currentPlayingKey?.let { listing?.positions?.get(it) } ?: -1
    val playingHidden by remember(listState, playingRow, rowsAbove) {
        derivedStateOf {
            playingRow >= 0 && listState.layoutInfo.visibleItemsInfo.none { it.index == rowsAbove + playingRow }
        }
    }
    val showLocate = !batchState.active && playingHidden
    // Allow the last song's actions to scroll above the floating control, including over a mini player.
    val actionSpace = when {
        batchState.active -> com.markio520.cloudymusic.ui.components.BatchActionBarSpace
        showLocate -> LocateButtonSize + 4.dp
        else -> 0.dp
    }
    fun headerHeight() = listState.layoutInfo.visibleItemsInfo.firstOrNull { it.key == "lib_header" }?.size ?: 0
    // 定位 leaves some songs above the playing one, as far as the screen has room: on its side the pinned
    // header and the mini player leave so little that a fixed distance put the song behind the player.
    val coveredBelow = with(LocalDensity.current) { (bottomContentPadding + 64.dp).roundToPx() }
    fun locateOffset(): Int {
        val header = headerHeight()
        return header + (listState.layoutInfo.viewportSize.height - header - coveredBelow).coerceIn(0, header)
    }

    com.markio520.cloudymusic.ui.components.CloudyRefresh(
        refreshing = ui.isScanningLocal,
        onRefresh = onScan,
        enabled = !batchState.active && ui.libraryReady,
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            state = listState,
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding().sideInsets().imePadding(),
            contentPadding = PaddingValues(bottom = bottomContentPadding + actionSpace),
        ) {
            // Page header + segments stay on top while the list scrolls (designs 03–07).
            stickyHeader(key = "lib_header") {
                // Same backdrop as the page (colour + top mist) so the header has no visible edge (design 03).
                val statusTop = WindowInsets.statusBars.getTop(LocalDensity.current).toFloat()
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .mistHeaderBackground(c, statusTop),
                ) {
                    val headerActions: @Composable () -> Unit = {
                        // Sort/filter now has one entry only (the toolbar's 排序 label below); the funnel
                        // that used to sit here is gone, and 搜索 takes its place (design note).
                        if (segTab != "playlists" && ui.localTracks.isNotEmpty()) {
                            BarIconButton(
                                icon = CloudyIcons.Search,
                                contentDescription = if (searching) "关闭筛选" else "在曲库内筛选",
                                tint = if (searching) c.accent else c.inkPrimary,
                                onClick = {
                                    if (searching) closeSearch() else {
                                        showSearch = true
                                    }
                                },
                            )
                        }
                        if (browse == null) {
                            // 歌单段：右上 ＋ 直接导入 (1 次, was 2 次 via 新建/导入 menu); 新建仍由「我创建的」旁的小 ＋ 负责。
                            BarIconButton(
                                icon = CloudyIcons.Add,
                                contentDescription = if (segTab == "playlists") "导入歌单" else "添加音乐",
                                onClick = { if (segTab == "playlists") onImportPlaylist() else onAddMusic() },
                            )
                        }
                    }
                    if (browse != null) {
                        PageTopBar(onBack) { headerActions() }
                        PageTitle(browse.title)
                        Spacer(Modifier.height(4.dp))
                    } else {
                        Row(
                            modifier = Modifier.fillMaxWidth().padding(start = 20.dp, end = 6.dp, top = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = "音乐库",
                                style = MaterialTheme.typography.displaySmall,
                                color = c.inkPrimary,
                                modifier = Modifier.weight(1f),
                            )
                            headerActions()
                        }
                        // Five equal segments must leave room for three full-size glyphs in 文件夹.
                        val inset = if (androidx.compose.ui.platform.LocalConfiguration.current.screenWidthDp <
                            250 * LocalDensity.current.fontScale
                        ) 8.dp else 20.dp
                        DesktopSegmentedControl(
                            items = librarySegments,
                            minHeight = 40.dp,
                            selected = tabSegment,
                            onSelect = {
                                chosenSegment = it
                                batchState = batchState.exit()
                            },
                            fill = true,
                            modifier = Modifier.padding(start = inset, end = inset, top = 5.dp, bottom = 5.dp),
                        )
                    }
                    // 工具条和标题、分段一起固定（列表只能同时固定一个 sticky 头），滚动后 播放全部/随机/多选 仍是 1 下。
                    if (segTab.isNotEmpty() && segTab != "playlists" && ui.localTracks.isNotEmpty()) {
                        if (searching) {
                            CloudyTextField(
                                value = ui.libraryQuery,
                                onValueChange = onQueryChange,
                                placeholder = "筛选歌曲、歌手或专辑",
                                leadingIcon = CloudyIcons.Search,
                                modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 10.dp).focusRequester(searchField),
                            )
                            LaunchedEffect(Unit) { if (ui.libraryQuery.isEmpty()) runCatching { searchField.requestFocus() } }
                        }
                        if (segTab == "folders" && currentFolderPath.isNotBlank()) {
                            val parts = currentFolderPath.split('/')
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(start = 8.dp, end = 20.dp, top = 6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                IconButton(
                                    onClick = { currentFolderPath = LibraryManager.getParentFolderPath(currentFolderPath) },
                                    modifier = Modifier.size(48.dp),
                                ) {
                                    Icon(CloudyIcons.Back, contentDescription = "返回上级", tint = c.inkPrimary)
                                }
                                Column(Modifier.weight(1f).padding(start = 4.dp)) {
                                    Text(parts.last(), fontSize = CloudyType.Section, fontWeight = FontWeight.Bold, color = c.inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                    Row(Modifier.horizontalScroll(rememberScrollState()), verticalAlignment = Alignment.CenterVertically) {
                                        folderParents(currentFolderPath).forEachIndexed { index, (label, path) ->
                                            if (index > 0) Text(" › ", color = c.inkMuted)
                                            Text(
                                                if (index == 0) "${folder?.trackCount ?: 0} 首 · $label" else label,
                                                fontSize = CloudyType.Small, color = c.accentInk,
                                                modifier = Modifier.clickable {
                                                    batchState = batchState.exit()
                                                    currentFolderPath = path
                                                }.padding(vertical = 10.dp),
                                            )
                                        }
                                    }
                                }
                            }
                        }
                        when (segTab) {
                            // The top of the folders is only folders; inside one, 播放全部 takes its subfolders too.
                            "songs", "folders" -> if (segTab == "songs" || currentFolderPath.isNotBlank() || currentFolderTracks.isNotEmpty()) {
                                PlayAllBar(
                                    count = null,
                                    onPlayAll = {
                                        if (segTab == "songs") {
                                            if (sortedTracks.isNotEmpty()) onPlayTracks(sortedTracks, 0)
                                        } else if (folder != null) {
                                            scope.launch {
                                                val tracks = withContext(Dispatchers.Default) { LibraryManager.collectAllTracks(folder) }
                                                if (tracks.isNotEmpty()) onPlayTracks(tracks, 0)
                                            }
                                        }
                                    },
                                    enabled = if (segTab == "songs") sortedTracks.isNotEmpty() else (folder?.trackCount ?: 0) > 0,
                                    height = 52.dp,
                                    endPadding = 6.dp,
                                    onShuffle = { onPlayTracks(sortedTracks.shuffled(), 0) }.takeIf { segTab == "songs" },
                                ) {
                                    SortLabel(text = librarySortLabel(segTab, prefs, false), onClick = { showSortFilterSheet = true }, active = filtersActive)
                                    if (activeBatchTracks.isNotEmpty()) {
                                        BarIconButton(
                                            icon = CloudyIcons.Select,
                                            contentDescription = if (batchState.active) "退出多选" else "多选",
                                            tint = if (batchState.active) c.accent else c.inkSecondary,
                                            iconSize = 20.dp,
                                            onClick = {
                                                batchState = if (batchState.active) batchState.exit() else batchState.enter()
                                            },
                                        )
                                    }
                                }
                            } else {
                                // 文件夹最外层 (design note: had no toolbar at all; the sort-only funnel that used
                                // to live top-right is gone, so count + 排序 move here or sorting is lost).
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .heightIn(min = 52.dp)
                                        .padding(start = 20.dp, end = 6.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Text(
                                        text = "${currentSubFolders.size} 个文件夹",
                                        fontSize = CloudyType.Secondary,
                                        color = c.inkSecondary,
                                        modifier = Modifier.weight(1f),
                                    )
                                    SortLabel(text = librarySortLabel(segTab, prefs, false), onClick = { showSortFilterSheet = true }, active = filtersActive)
                                }
                            }
                            else -> Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .heightIn(min = 52.dp)
                                    .padding(start = 20.dp, end = 6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(
                                    text = when (segTab) {
                                        "albums" -> "${albums.size} 张专辑"
                                        "artists" -> "${artists.size} 位歌手"
                                        else -> "${sources.size} 个来源"
                                    },
                                    fontSize = CloudyType.Secondary,
                                    color = c.inkSecondary,
                                    modifier = Modifier.weight(1f),
                                )
                                SortLabel(text = librarySortLabel(segTab, prefs, artistsByName), onClick = { showSortFilterSheet = true }, active = filtersActive)
                                if (segTab == "albums") {
                                    // One icon that flips grid ⇄ list (was a two-cell switcher): shows the mode
                                    // a tap switches to, 1 tap instead of choosing between two visible cells.
                                    BarIconButton(
                                        icon = if (albumGrid) CloudyIcons.Playlist else CloudyIcons.Grid,
                                        contentDescription = if (albumGrid) "切换到列表视图" else "切换到网格视图",
                                        onClick = { albumGrid = !albumGrid },
                                        tint = c.inkSecondary,
                                        iconSize = 20.dp,
                                    )
                                }
                            }
                    }
                    }
                }
            }

            if (segTab.isEmpty()) {
                item(key = "lib_opening") { androidx.compose.material3.LinearProgressIndicator(Modifier.fillMaxWidth()) }
            } else if (segTab == "playlists") {
                if (playlistGroups == null) {
                    item { androidx.compose.material3.LinearProgressIndicator(Modifier.fillMaxWidth()) }
                } else libraryPlaylistItems(
                    groups = playlistGroups,
                    favoriteCount = ui.favoriteTracks.size,
                    edit = playlistEdit,
                    onOpenFavorites = onOpenFavorites,
                    onOpenPlaylist = onOpenPlaylist,
                    onPinPlaylist = onPinPlaylist,
                    sort = ui.playlistSort,
                    onSort = onSortPlaylists,
                    reorder = playlistOrder,
                    onReorder = { orderingPlaylists = it },
                )
            } else if (ui.localTracks.isNotEmpty()) {
                if (filtersActive) {
                    item(key = "lib_filter_chip") {
                        Row(
                            modifier = Modifier.padding(start = 20.dp, end = 20.dp, bottom = 6.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Row(
                                modifier = Modifier
                                    .clip(CircleShape)
                                    .background(c.accentSoft)
                                    .clickable {
                                        onQueryChange("")
                                        onUpdateCategoryPrefs(categoryKey, prefs.copy(qualityFilter = LibraryQualityFilter.ALL, formatFilter = ""))
                                    }
                                    .padding(start = 10.dp, end = 6.dp, top = 4.dp, bottom = 4.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(
                                    text = buildList {
                                        if (q.isNotEmpty()) add("「$q」")
                                        if (prefs.qualityFilter != LibraryQualityFilter.ALL) add(prefs.qualityFilter.label)
                                        if (prefs.formatFilter.isNotBlank()) add(prefs.formatFilter)
                                    }.joinToString(" · "),
                                    fontSize = CloudyType.Small,
                                    fontWeight = FontWeight.SemiBold,
                                    color = c.accentInk,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false),
                                )
                                Icon(CloudyIcons.Close, contentDescription = "清除筛选", tint = c.accent, modifier = Modifier.padding(start = 4.dp).size(14.dp))
                            }
                        }
                    }
                }
            }
            if (segTab == "playlists") {
                // Rendered above together with the header.
            } else if (ui.isScanningLocal && ui.localTracks.isEmpty()) {
                items(5) { TrackRowSkeleton() }
            } else if (ui.localTracks.isEmpty()) {
                item {
                    EmptyMusicLibrary(onAddMusic, onOpenPrivateCloud, onScan)
                }
            } else if (listing == null) {
                item(key = "lib_loading") { androidx.compose.material3.LinearProgressIndicator(Modifier.fillMaxWidth()) }
            } else if (sortedTracks.isEmpty()) {
                item {
                    EmptyStateView(title = "未找到匹配曲目")
                }
            } else {
                when (segTab) {
                    "albums" -> {
                        if (albums.isEmpty()) item {
                            EmptyStateView(title = "没有可识别的专辑")
                        }
                        if (albumGrid) {
                            items(
                                count = (albums.size + albumColumns - 1) / albumColumns,
                                key = { "alb_" + albums[it * albumColumns].tracks.first().identityKey },
                                contentType = { "album-grid" },
                            ) { row ->
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .staggerIn(staggerGate, row)
                                        .padding(start = 20.dp, end = if (letters.isEmpty()) 20.dp else 32.dp, top = if (row == 0) 4.dp else 0.dp, bottom = 20.dp),
                                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                                ) {
                                    val first = row * albumColumns
                                    for (i in first until minOf(albums.size, first + albumColumns)) {
                                        val album = albums[i]
                                        AlbumGalleryCard(
                                            title = album.name,
                                            subtitle = album.artist,
                                            coverUri = album.coverUri,
                                            onClick = { onOpenAlbum(album) },
                                            modifier = Modifier.weight(1f),
                                        )
                                    }
                                    repeat((first + albumColumns - albums.size).coerceAtLeast(0)) { Spacer(Modifier.weight(1f)) }
                                }
                            }
                        } else {
                            itemsIndexed(albums, key = { _, it -> "albl_${it.tracks.first().identityKey}" }, contentType = { _, _ -> "album" }) { row, album ->
                                LibraryListRow(
                                    modifier = Modifier.staggerIn(staggerGate, row).padding(end = if (letters.isEmpty()) 0.dp else LetterBarWidth),
                                    title = album.name,
                                    subtitle = "${album.artist} · ${album.tracks.size} 首",
                                    onClick = { onOpenAlbum(album) },
                                ) {
                                    CoverArt(coverUri = album.coverUri, size = 48.dp, cornerRadius = CloudyCorners.Small, seed = album.name)
                                }
                            }
                        }
                    }
                    "songs" -> {
                        itemsIndexed(sortedTracks, key = { _, t -> "lib_${t.identityKey}" }, contentType = { _, _ -> "song" }) { idx, track ->
                            val selected = track.identityKey in batchState.selectedKeys
                            Row(
                                modifier = Modifier.fillMaxWidth().staggerIn(staggerGate, idx)
                                    .background(if (batchState.active && selected) c.accent.copy(alpha = 0.07f) else Color.Transparent),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                if (batchState.active) {
                                    androidx.compose.material3.Checkbox(
                                        checked = selected,
                                        onCheckedChange = { batchState = batchState.toggle(track.identityKey) },
                                        modifier = Modifier.padding(start = 8.dp),
                                    )
                                }
                                Box(Modifier.weight(1f)) {
                                    SwipeSongRow(
                                        key = track.identityKey,
                                        reveal = swipes,
                                        isFavorite = track.identityKey in ui.favoriteKeys,
                                        onPlayNext = { onPlayNext(track) },
                                        onAddToPlaylist = { onRequestAddToPlaylist(track) },
                                        onToggleFavorite = { onToggleFavorite(track) },
                                        enabled = !batchState.active,
                                        endInset = if (letters.isNotEmpty()) LetterBarWidth else 0.dp,
                                    ) {
                                        TrackRow(
                                            track = track,
                                            isPlaying = track.identityKey == currentPlayingKey,
                                            isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                                            isFavorite = track.identityKey in ui.favoriteKeys,
                                            onClick = {
                                                if (batchState.active) batchState = batchState.toggle(track.identityKey)
                                                else onTapTrack(sortedTracks, idx)
                                            },
                                            onToggleFavorite = { onToggleFavorite(track) },
                                            onPlayNext = { onPlayNext(track) },
                                            onAddToPlaylist = { onRequestAddToPlaylist(track) },
                                            onMoreClick = { onOpenTrackActions(track) },
                                            onLongClick = {
                                                batchState = if (batchState.active) batchState.selectRange(activeBatchTracks, track.identityKey, batchPositions)
                                                else batchState.toggle(track.identityKey)
                                            },
                                            onLongClickLabel = if (batchState.active) "选到这里" else "多选",
                                            contentPadding = when {
                                                batchState.active -> PaddingValues(start = 4.dp, end = 6.dp)
                                                letters.isNotEmpty() -> PaddingValues(start = 20.dp, end = LetterBarWidth + RowActionsLetterShift)
                                                else -> com.markio520.cloudymusic.ui.components.TrackRowPadding
                                            },
                                            showRowActions = !batchState.active,
                                            verticalPadding = 3.dp,
                                        )
                                    }
                                }
                            }
                        }
                    }
                    "artists" -> {
                        // Plain list with round avatars (design 06): the artist's album cover, else the initial.
                        itemsIndexed(artists, key = { _, it -> "art_${it.name}" }, contentType = { _, _ -> "artist" }) { row, artist ->
                            LibraryListRow(
                                modifier = Modifier.staggerIn(staggerGate, row).padding(end = if (letters.isEmpty()) 0.dp else LetterBarWidth),
                                title = artist.name,
                                subtitle = buildString {
                                    append("${artist.tracks.size} 首")
                                    if (artist.albumCount > 0) append(" · ${artist.albumCount} 张专辑")
                                },
                                onClick = { onOpenArtistCollection(artist.name, artist.tracks) },
                            ) {
                                ArtistAvatar(name = artist.name, coverUri = artist.avatarUri, size = 48.dp)
                            }
                        }
                    }
                    "folders" -> {
                        // L01 Folder Hierarchy Browser
                        itemsIndexed(currentSubFolders, key = { _, it -> "folder_${it.path}" }, contentType = { _, _ -> "folder" }) { row, folder ->
                            LibraryListRow(
                                modifier = Modifier.staggerIn(staggerGate, row),
                                title = folder.name,
                                subtitle = "${folder.trackCount} 首",
                                onClick = { currentFolderPath = folder.path },
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(48.dp)
                                        .clip(RoundedCornerShape(CloudyCorners.Small))
                                        .background(c.hoverVeil),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Icon(CloudyIcons.Folder, contentDescription = null, tint = c.inkSecondary, modifier = Modifier.size(22.dp))
                                }
                            }
                        }
                        itemsIndexed(currentFolderTracks, key = { _, t -> "ftrack_${t.identityKey}" }, contentType = { _, _ -> "song" }) { idx, track ->
                            val selected = track.identityKey in batchState.selectedKeys
                            Row(
                                modifier = Modifier.fillMaxWidth()
                                    .background(if (batchState.active && selected) c.accent.copy(alpha = 0.07f) else Color.Transparent),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                if (batchState.active) {
                                    androidx.compose.material3.Checkbox(
                                        checked = selected,
                                        onCheckedChange = { batchState = batchState.toggle(track.identityKey) },
                                        modifier = Modifier.padding(start = 8.dp),
                                    )
                                }
                                Box(Modifier.weight(1f)) {
                                    SwipeSongRow(
                                        key = track.identityKey,
                                        reveal = swipes,
                                        isFavorite = track.identityKey in ui.favoriteKeys,
                                        onPlayNext = { onPlayNext(track) },
                                        onAddToPlaylist = { onRequestAddToPlaylist(track) },
                                        onToggleFavorite = { onToggleFavorite(track) },
                                        enabled = !batchState.active,
                                    ) {
                                        TrackRow(
                                            track = track,
                                            isPlaying = track.identityKey == currentPlayingKey,
                                            isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                                            isFavorite = track.identityKey in ui.favoriteKeys,
                                            onClick = {
                                                if (batchState.active) batchState = batchState.toggle(track.identityKey)
                                                else onTapTrack(currentFolderTracks, idx)
                                            },
                                            onToggleFavorite = { onToggleFavorite(track) },
                                            onPlayNext = { onPlayNext(track) },
                                            onAddToPlaylist = { onRequestAddToPlaylist(track) },
                                            onMoreClick = { onOpenTrackActions(track) },
                                            onLongClick = {
                                                batchState = if (batchState.active) batchState.selectRange(activeBatchTracks, track.identityKey)
                                                else batchState.toggle(track.identityKey)
                                            },
                                            onLongClickLabel = if (batchState.active) "选到这里" else "多选",
                                            contentPadding = if (batchState.active) PaddingValues(start = 4.dp, end = 6.dp)
                                                else com.markio520.cloudymusic.ui.components.TrackRowPadding,
                                            showRowActions = !batchState.active,
                                            verticalPadding = 3.dp,
                                        )
                                    }
                                }
                            }
                        }
                    }
                    "sources" -> {
                        items(sources, key = { "source_${it.key}" }, contentType = { "source" }) { (sourceName, tracks) ->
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
                                        Icon(CloudyIcons.Folder, contentDescription = null, tint = c.emerald, modifier = Modifier.size(20.dp))
                                    }
                                    Spacer(Modifier.width(12.dp))
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(sourceName, style = MaterialTheme.typography.titleMedium, color = c.inkPrimary)
                                        Text("${tracks.size} 首本地音频", style = MaterialTheme.typography.labelMedium, color = c.inkSecondary)
                                    }
                                    Icon(CloudyIcons.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(18.dp))
                                }
                            }
                        }
                    }
                }
            }
        }

        if (letters.isNotEmpty()) {
            LetterBar(
                letters = remember(letters) { letters.map { it.first } },
                onLetter = { index ->
                    val columns = if (segTab == "albums") albumColumns else 1
                    scope.launch { listState.scrollToItem(rowsAbove + letters[index].second / columns, -headerHeight()) }
                },
                modifier = Modifier
                    .align(Alignment.CenterEnd)
                    .statusBarsPadding()
                    .sideInsets()
                    .padding(top = 120.dp, bottom = bottomContentPadding),
            )
        }
        if (showLocate) {
            Box(
                Modifier
                    .align(Alignment.BottomEnd)
                    .sideInsets()
                    .padding(
                        end = RowActionsClearance + (if (letters.isNotEmpty()) LetterBarWidth + RowActionsLetterShift else 0.dp),
                        bottom = bottomContentPadding,
                    )
                    .size(LocateButtonSize)
                    .clip(CircleShape)
                    .background(c.surface)
                    .border(1.dp, c.hairline, CircleShape)
                    .clickable(role = Role.Button) {
                        scope.launch { listState.scrollToItem(rowsAbove + playingRow, -locateOffset()) }
                    },
                contentAlignment = Alignment.Center,
            ) {
                Icon(CloudyIcons.Locate, contentDescription = "定位正在播放", tint = c.accent, modifier = Modifier.size(22.dp))
            }
        }

        if (batchState.active && listing != null) {
            val selectedOrdered = remember(batchState, SnapshotRef(activeBatchTracks)) {
                batchState.orderedSelected(activeBatchTracks, batchPositions)
            }
            val actions = BatchActions(selectionState, selectedOrdered)
            com.markio520.cloudymusic.ui.components.BatchActionBar(
                selectedCount = selectedOrdered.size,
                totalVisibleCount = activeBatchTracks.size,
                onToggleSelectAll = { batchState = batchState.toggleSelectAll(activeBatchTracks) },
                onInvert = { batchState = batchState.invert(activeBatchTracks) },
                onExit = actions::exit,
                onPlayNext = { actions.submit(onBatchPlayNext) },
                onAppendToQueue = { actions.submit(onAppendToQueue) },
                onAddToPlaylist = { actions.choosePlaylist(onBatchAddToPlaylist) },
                onFavorite = { actions.submit(onBatchFavorite) },
                onDownload = { actions.submit(onBatchDownload) },
                onRemove = {
                    if (actions.current) pendingLibraryRemoval = actions
                },
                removeLabel = "移出曲库",
                allFavorited = rememberAllFavorited(selectedOrdered, ui.favoriteKeys),
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .sideInsets()
                    .imePadding()
                    .padding(start = 12.dp, end = 12.dp, bottom = (bottomContentPadding - 8.dp).coerceAtLeast(8.dp)),
            )
        }

        PlaylistEditDialogs(
            edit = playlistEdit,
            onCreatePlaylist = onCreatePlaylist,
            onRenamePlaylist = onRenamePlaylist,
            onDeletePlaylist = onDeletePlaylist,
        )

        pendingLibraryRemoval?.let { removing ->
            CloudyDialog(
                title = "移出 ${removing.tracks.size} 首歌曲？",
                subtitle = "只移出曲库，文件、喜欢和歌单都保留。",
                onDismissRequest = { if (pendingLibraryRemoval === removing) pendingLibraryRemoval = null },
                confirmLabel = "移出曲库",
                isDanger = true,
                onConfirm = {
                    if (pendingLibraryRemoval === removing) {
                        pendingLibraryRemoval = null
                        removing.submit(onBatchRemoveFromLibrary)
                    }
                },
            ) {}
        }

        if (showSortFilterSheet) {
            // The chosen format stays on offer even if its last song is gone.
            val formats = rememberProjection(SnapshotRef(ui.localTracks)) { libraryFormats(ui.localTracks) }.orEmpty()
                .let { found -> listOf("" to "全部") + (found + prefs.formatFilter.uppercase()).filter { it.isNotEmpty() }.distinct().map { it to it } }
            var choosingFormat by remember { mutableStateOf(false) }
            // Tall enough for the ten sort rows and the filters under them; smaller screens scroll.
            CloudySheet(onDismiss = { showSortFilterSheet = false }, maxHeight = 720.dp) {
                Column(Modifier.fillMaxWidth().padding(top = 4.dp, bottom = 14.dp)) {
                    // The direction button and the filters apply without closing; a sort field closes.
                    SortSheetHeader(
                        "排序与筛选",
                        ascending = prefs.ascending,
                        onToggle = { onUpdateCategoryPrefs(categoryKey, prefs.copy(ascending = !prefs.ascending)) },
                    )
                    Column(Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState())) {
                        LibrarySortField.entries.forEach { field ->
                            SortRow(field.label, prefs.sortField == field, onClick = {
                                showSortFilterSheet = false
                                if (prefs.sortField != field) {
                                    val ascending = field == LibrarySortField.TITLE || field == LibrarySortField.ARTIST || field == LibrarySortField.ALBUM || field == LibrarySortField.ALBUM_TRACK_ORDER
                                    onUpdateCategoryPrefs(categoryKey, prefs.copy(sortField = field, ascending = ascending))
                                }
                            })
                        }
                        SortDivider()
                        QualityFilterRow(prefs.qualityFilter) { onUpdateCategoryPrefs(categoryKey, prefs.copy(qualityFilter = it)) }
                        val chosenFormat = formats.firstOrNull { prefs.formatFilter.equals(it.first, ignoreCase = true) }?.second ?: "全部"
                        FormatFilterRow(chosenFormat) { choosingFormat = true }
                    }
                }
            }
            CloudyMenuSheet(expanded = choosingFormat, onDismissRequest = { choosingFormat = false }, title = "音频格式") {
                formats.forEach { (fmt, lbl) ->
                    CloudyMenuItem(lbl, icon = null, selected = prefs.formatFilter.equals(fmt, ignoreCase = true), checkable = true, onClick = {
                        onUpdateCategoryPrefs(categoryKey, prefs.copy(formatFilter = fmt))
                        choosingFormat = false
                    })
                }
            }
        }
    }
}

/** 音质 and its three choices on one line. */
@Composable
private fun QualityFilterRow(chosen: LibraryQualityFilter, onChoose: (LibraryQualityFilter) -> Unit) {
    val c = CloudyTheme.colors
    Row(
        Modifier.fillMaxWidth().heightIn(min = 48.dp).padding(start = 20.dp, end = 20.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text("音质", Modifier.weight(1f), fontSize = CloudyType.Body, color = c.inkPrimary)
        LibraryQualityFilter.entries.forEach { option ->
            val active = option == chosen
            Box(
                Modifier.heightIn(min = 48.dp).selectable(active, role = Role.RadioButton) { onChoose(option) }
                    .padding(start = 18.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    if (option == LibraryQualityFilter.ALL) "全部" else option.label,
                    fontSize = CloudyType.Value,
                    fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                    color = if (active) c.accentInk else c.inkSecondary,
                )
            }
        }
    }
}

@Composable
private fun FormatFilterRow(chosen: String, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Row(
        Modifier.fillMaxWidth().heightIn(min = 48.dp).clickable(role = Role.Button, onClick = onClick).padding(horizontal = 20.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Text("音频格式", Modifier.weight(1f), fontSize = CloudyType.Body, color = c.inkPrimary)
        Text(chosen, fontSize = CloudyType.Value, color = c.inkSecondary)
        Icon(CloudyIcons.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
    }
}

private val LocateButtonSize = 48.dp
private val LetterBarWidth = 24.dp

/** Clears a row's 48dp ♡ + 48dp ⋮ (design note: 定位 used to sit right on top of ♡) from the edge. */
private val RowActionsClearance = 48.dp + 48.dp + 6.dp

/** Extra left shift for ♡ / ⋮ / 定位 as a group when the letter strip is showing, so they don't collide. */
private val RowActionsLetterShift = 24.dp

/** Letters along the right edge: tap or drag to jump. */
@Composable
private fun BoxScope.LetterBar(letters: List<Char>, onLetter: (Int) -> Unit, modifier: Modifier = Modifier) {
    val c = CloudyTheme.colors
    val haptic = LocalHapticFeedback.current
    var active by remember(letters) { androidx.compose.runtime.mutableIntStateOf(-1) }
    val jump by rememberUpdatedState(onLetter)
    Column(
        modifier
            .width(LetterBarWidth)
            .height((letters.size * 18).dp)
            .pointerInput(letters) {
                awaitEachGesture {
                    val down = awaitFirstDown()
                    fun at(y: Float) {
                        val index = (y / size.height * letters.size).toInt().coerceIn(letters.indices)
                        if (index != active) {
                            active = index
                            haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                            jump(index)
                        }
                    }
                    at(down.position.y)
                    down.consume()
                    try {
                        drag(down.id) { change -> at(change.position.y); change.consume() }
                    } finally {
                        active = -1
                    }
                }
            }
            .semantics {
                contentDescription = "按首字母跳转"
                customActions = letters.mapIndexed { index, letter -> CustomAccessibilityAction("跳到 $letter") { jump(index); true } }
            },
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        letters.forEachIndexed { index, letter ->
            Text(
                letter.toString(),
                fontSize = 11.sp,
                lineHeight = 15.sp,
                fontWeight = FontWeight.SemiBold,
                color = if (index == active) c.accentInk else c.inkMuted,
                maxLines = 1,
                modifier = Modifier.weight(1f).clearAndSetSemantics {},
            )
        }
    }
    letters.getOrNull(active)?.let { letter ->
        Box(
            Modifier.align(Alignment.Center).size(80.dp).background(c.accent, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            Text(letter.toString(), color = c.accentOnSolid, fontSize = 34.sp, fontWeight = FontWeight.Bold)
        }
    }
}

/** What one 音乐库 segment shows; only the parts that segment needs are filled in. */
internal class LibraryListing(
    val query: String,
    val tracks: List<TrackItem>,
    val folderRoot: com.markio520.cloudymusic.data.local.FolderNode? = null,
    val albums: List<AlbumSummary> = emptyList(),
    val artists: List<LibraryArtist> = emptyList(),
    val sources: List<Map.Entry<String, List<TrackItem>>> = emptyList(),
    val letters: List<Pair<Char, Int>> = emptyList(),
    val positions: Map<String, Int> = emptyMap(),
    val request: LibraryRequest? = null,
)

internal fun libraryArtistsByName(stored: CategorySortFilterPrefs?): Boolean =
    stored == null || stored.sortField == LibrarySortField.ARTIST || stored.sortField == LibrarySortField.TITLE

/** Filters, sorts and groups the library for [segment]; heavy on large libraries, call off the main thread. */
internal fun buildLibraryListing(
    segment: String,
    localTracks: List<TrackItem>,
    query: String,
    stored: CategorySortFilterPrefs?,
    recentEntries: List<Pair<TrackItem, Long>>,
    extra: com.markio520.cloudymusic.data.local.MediaStoreExtraMetadata,
    playCounts: Map<String, Int> = emptyMap(),
    request: LibraryRequest? = null,
    checkActive: () -> Unit = {},
): LibraryListing {
    val prefs = stored ?: CategorySortFilterPrefs()
    var visited = 0
    val identities = identityIndex(localTracks.size)
    val rows = localTracks.uniqueRows(identities) {
        if (visited++ % 256 == 0) checkActive()
        it.identityKey
    }
    val unique = if (extra.albumArtists.isEmpty() && extra.discNumbers.isEmpty() &&
        extra.trackNumbers.isEmpty() && extra.years.isEmpty()) rows else rows.map(extra::enrich)
    val matching = if (query.isEmpty()) unique else unique.filter {
        if (visited++ % 256 == 0) checkActive()
        it.title.contains(query, ignoreCase = true) ||
            it.artist.contains(query, ignoreCase = true) ||
            it.albumArtist.contains(query, ignoreCase = true) ||
            it.album.contains(query, ignoreCase = true)
    }
    checkActive()
    val tracks = LibraryManager.sortAndFilterTracks(
        tracks = matching,
        prefs = prefs,
        recentPlayTimes = recentEntries.associate { (track, ts) -> track.identityKey to ts },
        trackFileSizes = extra.fileSizes,
        playCounts = playCounts,
    )
    checkActive()
    return when (segment) {
        "folders" -> LibraryListing(
            query, tracks, request = request,
            folderRoot = com.markio520.cloudymusic.data.local.LibraryManager.buildFolderTree(tracks, extra.folderPaths),
        )
        "albums" -> {
            val albums = unique.albumsMatching(tracks).let { list ->
                if (prefs.sortField == LibrarySortField.TITLE || prefs.sortField == LibrarySortField.ALBUM) {
                    list.sortedByName(prefs.ascending) { it.name }
                } else list
            }
            LibraryListing(query, tracks, request = request, albums = albums, letters = collectionLetters(albums) { it.name })
        }
        "artists" -> {
            val artists = libraryArtists(tracks, libraryArtistsByName(stored), ascending = stored == null || prefs.ascending)
            LibraryListing(query, tracks, request = request, artists = artists, letters = collectionLetters(artists) { it.name })
        }
        "sources" -> LibraryListing(query, tracks, request = request, sources = tracks.groupBy { it.librarySource() }.entries.toList())
        else -> {
            // Sorting preserves identities. Only reuse the deduplication map when no row was
            // filtered out, or the index would still contain tracks outside the current results.
            val positions = if (tracks.size == identities.size) identities else identityIndex(tracks.size)
            tracks.forEachIndexed { index, track ->
                if (index % 256 == 0) checkActive()
                positions[track.identityKey] = index
            }
            LibraryListing(query, tracks, letters = letterSections(tracks, prefs.sortField), positions = positions, request = request)
        }
    }
}

/** 64-high list row with a 48dp leading visual (designs 06 / 07 and the album list view). */
@Composable
internal fun LibraryListRow(
    title: String,
    subtitle: String?,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    trailing: @Composable () -> Unit = {},
    leading: @Composable () -> Unit,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = modifier
            .fillMaxWidth()
            .heightIn(min = 64.dp)
            .clickable(onClick = onClick)
            .padding(start = 20.dp, end = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        leading()
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(title, fontSize = CloudyType.Body, lineHeight = 21.sp, color = c.inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (!subtitle.isNullOrBlank()) {
                Text(subtitle, fontSize = CloudyType.Secondary, lineHeight = 18.sp, color = c.inkSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        trailing()
    }
}

/** Round artist avatar: an album cover of that artist, else the first letter (未知歌手 gets a person icon). */
@Composable
internal fun ArtistAvatar(name: String, coverUri: String, size: Dp) {
    val c = CloudyTheme.colors
    if (coverUri.isNotBlank() && !name.isUnknownArtist()) {
        CoverArt(coverUri = coverUri, size = size, cornerRadius = size / 2, seed = name)
        return
    }
    Box(
        modifier = Modifier
            .size(size)
            .clip(CircleShape)
            .background(c.segTrack),
        contentAlignment = Alignment.Center,
    ) {
        if (name.isUnknownArtist()) {
            Icon(CloudyIcons.Mine, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(size * 0.45f))
        } else {
            Text(
                text = remember(name) { avatarInitial(name, uppercase = true) },
                fontSize = CloudyType.Section,
                fontWeight = FontWeight.SemiBold,
                color = c.inkSecondary,
            )
        }
    }
}
