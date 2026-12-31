package com.markio520.cloudymusic.ui

import com.markio520.cloudymusic.model.tapInserts
import com.markio520.cloudymusic.model.TapSongMode
import com.markio520.cloudymusic.data.diagnosticsText
import com.markio520.cloudymusic.data.DiagnosticFacts
import com.markio520.cloudymusic.BuildConfig
import android.os.Build
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.importRecord
import com.markio520.cloudymusic.model.matchedTo
import com.markio520.cloudymusic.model.songKey
import com.markio520.cloudymusic.data.LYRICS_LIMIT
import com.markio520.cloudymusic.data.PlaylistCovers
import com.markio520.cloudymusic.ui.screens.HomeLibrary
import com.markio520.cloudymusic.ui.screens.homeLibraryFlow
import com.markio520.cloudymusic.data.UriGrants
import com.markio520.cloudymusic.data.readDocumentText
import com.markio520.cloudymusic.data.local.LibraryManager
import com.markio520.cloudymusic.data.local.ScanQueue
import com.markio520.cloudymusic.data.local.scanMessage
import com.markio520.cloudymusic.data.download.downloadCounts
import com.markio520.cloudymusic.data.download.downloadedLibrary
import com.markio520.cloudymusic.data.download.sameCompletedDownloads
import android.app.Application
import android.os.Bundle
import android.net.Uri
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.viewModelScope
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.core.AccountProfile
import com.markio520.cloudymusic.core.AuthorizedDevice
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.data.CloudyRepository.Binding
import com.markio520.cloudymusic.data.toSearchTrack
import com.markio520.cloudymusic.core.CoreResult
import com.markio520.cloudymusic.core.DeviceLimitMeta
import com.markio520.cloudymusic.core.DevicePairingInvite
import com.markio520.cloudymusic.core.PairOutcome
import com.markio520.cloudymusic.core.PendingApprovalMeta
import com.markio520.cloudymusic.core.PlaylistImportPreview
import com.markio520.cloudymusic.ui.screens.pastedImportError
import com.markio520.cloudymusic.core.SourcePackPreview
import com.markio520.cloudymusic.data.SyncSummary
import com.markio520.cloudymusic.data.local.asKeyValueStore
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.model.InstalledSourcePack
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.PlaylistRemoveUndo
import com.markio520.cloudymusic.model.PlaylistSort
import com.markio520.cloudymusic.model.arrangePlaylists
import com.markio520.cloudymusic.model.playlistFileName
import com.markio520.cloudymusic.model.extraMeta
import com.markio520.cloudymusic.model.SearchScope
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.SyncConflictNotice
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineExceptionHandler
import kotlinx.coroutines.delay
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.getAndUpdate
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.async
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.plus
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

/** A complete pairing link and nothing else: the server's address, `#`, then the code (what the server's QR code holds). */
internal fun isPairingInvite(text: String): Boolean =
    '#' in text && com.markio520.cloudymusic.ui.screens.pairingInvite(text) == text.trim()

/** Bottom-bar destinations (final design 10): 首页 / 音乐库 / [正在播放] / 搜索 / 我的. */
enum class MainTab { HOME, LIBRARY, SEARCH, MINE }

enum class AppOverlay(
    /** The page shows the mini player and leaves room for it at the bottom (design 11, 14–16, 20, 21 and lists like them). */
    val miniPlayer: Boolean = false,
) {
    NONE,
    SEARCH(miniPlayer = true),
    PLAYLIST_DETAIL(miniPlayer = true),
    SETTINGS,
    LYRICS_SETTINGS,
    DESKTOP_LYRICS_SETTINGS,
    PRIVATE_CLOUD,
    SOURCES,
    DOWNLOADS(miniPlayer = true),
    SCAN_MANAGE,
    RECENT_PLAYS(miniPlayer = true),
    PLAYLIST_IMPORT_MANAGE(miniPlayer = true),
    MUSIC_DETAIL(miniPlayer = true),
    SMART_PLAYLISTS(miniPlayer = true),
    DAILY(miniPlayer = true),
    PREFERENCES,
    STATS(miniPlayer = true),
    DUPLICATES,
    LIBRARY_FOLDERS(miniPlayer = true),
    LIBRARY_SOURCES(miniPlayer = true),
    ABOUT,
    CHANGELOG,
    LICENSES,
    LEGAL_PRIVACY,
    LEGAL_TERMS,
}

/** Import work that can be stopped. */
enum class ImportTask { READING, MATCHING }

data class VirtualCollection(
    val id: String,
    val title: String,
    val subtitle: String,
    val coverUri: String,
    val tracks: List<TrackItem>,
    val isEditablePlaylist: Boolean = false,
)

data class PendingLoginContext(
    val base: String,
    val username: String,
    val password: String,
    val limitMeta: DeviceLimitMeta? = null,
    val approvalMeta: PendingApprovalMeta? = null,
) {
    override fun toString() = "PendingLoginContext(base=$base, username=$username, password=***, limitMeta=$limitMeta, approvalMeta=$approvalMeta)"
}

/**
 * Runs [work] to its end in this scope, also when the caller goes away with its form. Then [late] gets
 * the result that nobody is waiting for any more.
 */
internal suspend fun <T> CoroutineScope.outliveForm(late: (T) -> Unit, work: suspend () -> T): T {
    val form = currentCoroutineContext()[Job]
    return async {
        work().also { if (form?.isActive == false) late(it) }
    }.await()
}

private const val PLAYLIST_UNDO_MS = 6_000L

internal const val APPROVAL_FAILURES_BEFORE_NOTICE = 3

/** 2.5 s between polls, doubling up to 30 s while the server cannot be reached. */
internal fun approvalPollDelayMs(failures: Int): Long = (2500L shl failures.coerceIn(0, 4)).coerceAtMost(30_000L)

/** Requests live ten minutes. A phone clock that is off must not end the wait early or stretch it. */
internal fun approvalWaitMs(expiresSec: Long, nowMs: Long): Long =
    (expiresSec * 1000L - nowMs).takeIf { it in 60_000L..600_000L } ?: 600_000L

data class MainUiState(
    val selectedTab: MainTab = MainTab.HOME,
    val overlayStack: List<AppOverlay> = emptyList(),
    /** One saveable-state identity per visit, including successive artist and album details. */
    internal val overlayKeys: List<String> = overlayStack.map { newOverlayKey() },
    val musicPages: List<MusicPage> = emptyList(),
    /** Contents of list pages covered by a later list page, bottom first. */
    val detailsBelow: List<Triple<PlaylistItem?, List<TrackItem>, VirtualCollection?>> = emptyList(),
    val libraryReady: Boolean = false,
    val favoriteTimes: Map<String, Long> = emptyMap(),
    val libraryQuery: String = "",
    val isPrivateFm: Boolean = false,
    val themePreference: ThemePreference = ThemePreference.SYSTEM,
    val accentPreset: AccentPreset = AccentPreset.CLASSIC_RED,
    val accentCustom: Long = AccentPreset.CUSTOM.swatchHex,
    val surfaceMaterial: SurfaceMaterial = SurfaceMaterial.LIQUID,
    val stageStyle: PlayerStageStyle = PlayerStageStyle.SCENE,
    val audioQuality: AudioQualityPreference = AudioQualityPreference.LOSSLESS_FIRST,
    val sourceFailover: Boolean = true,
    val swipeToSkip: Boolean = true,
    val tapSongMode: TapSongMode = TapSongMode.BY_CONTEXT,
    val isPlayerExpanded: Boolean = false,
    val isScanningLocal: Boolean = false,
    val scanProgress: com.markio520.cloudymusic.data.local.ScanProgress? = null,
    val localTracks: List<TrackItem> = emptyList(),
    val favoriteKeys: Set<String> = emptySet(),
    val favoriteTracks: List<TrackItem> = emptyList(),
    val recentTracks: List<TrackItem> = emptyList(),
    val playlists: List<PlaylistItem> = emptyList(),
    val activePlaylist: PlaylistItem? = null,
    val activePlaylistTracks: List<TrackItem> = emptyList(),
    val activeCollection: VirtualCollection? = null,
    // Search
    val searchQuery: String = "",
    val searchScope: SearchScope = SearchScope.ALL,
    val searchHistory: List<String> = emptyList(),
    val isSearching: Boolean = false,
    val remoteSearchResults: List<TrackItem> = emptyList(),
    /** The query [remoteSearchResults]/[submitted]/[searchError] belong to, so flipping scope and back
     *  (全部/在线) restores the fetched results instead of forcing a re-search (精修 batch 2, confirmed). */
    val remoteResultsQuery: String? = null,
    val searchError: String? = null,
    // Private Cloud
    val cloudDevice: CloudDevice? = null,
    val cloudVersion: Long = 0L,
    /** First-run 用户协议 / 隐私政策 consent given (see [com.markio520.cloudymusic.data.consent.ConsentGate]). */
    val consentAccepted: Boolean = true,
    val savingConsent: Boolean = false,
    val consentSaveFailed: Boolean = false,
    val accountProfile: AccountProfile? = null,
    val myDevices: List<AuthorizedDevice> = emptyList(),
    val removingDevices: Set<String> = emptySet(),
    val resolvingApprovals: Set<String> = emptySet(),
    val isSyncing: Boolean = false,
    val isCloudBusy: Boolean = false,
    /** Why the last pairing or login failed, shown under the button until the input changes. */
    val loginError: String? = null,
    val lastSyncAt: Long = 0L,
    val lastSyncSummary: SyncSummary? = null,
    val syncConflicts: List<SyncConflictNotice> = emptyList(),
    val dismissingConflicts: Set<Long> = emptySet(),
    val deviceInvite: DevicePairingInvite? = null,
    val firstJoinPrompt: PairOutcome? = null,
    val pendingLoginContext: PendingLoginContext? = null,
    // Declarative Sources
    val sourcePacks: List<InstalledSourcePack> = emptyList(),
    /** Packages that are left alone for a while because they keep failing. */
    val unavailableSourcePacks: Set<String> = emptySet(),
    val sourcesReady: Boolean = false,
    val sourcePreview: SourcePackPreview? = null,
    val isSourceBusy: Boolean = false,
    val checkingSources: Boolean = false,
    // Playlist Import
    val importing: Boolean = false,
    val importTask: ImportTask? = null,
    val importPlan: com.markio520.cloudymusic.model.ImportPlan? = null,
    val submitted: Boolean = false,
    val playlistImportPreview: PlaylistImportPreview? = null,
    val pendingReimportPlaylistId: String? = null,
    // Round 2 extended states (persisted in the library database / filesDir)
    val recentEntries: List<Pair<TrackItem, Long>> = emptyList(),
    val recentClearUndo: com.markio520.cloudymusic.model.RecentClearUndo<String>? = null,
    val recentRecordCount: Int = 0,
    val playlistExtraMeta: Map<String, com.markio520.cloudymusic.model.PlaylistExtraMeta> = emptyMap(),
    val playlistImportRecords: Map<String, com.markio520.cloudymusic.model.PlaylistImportRecord> = emptyMap(),
    val playlistRemoveUndo: PlaylistRemoveUndo? = null,
    val lyricsPrefs: com.markio520.cloudymusic.model.LyricsUserPrefs = com.markio520.cloudymusic.model.LyricsUserPrefs(),
    val scanConfig: com.markio520.cloudymusic.data.local.ScanConfig = com.markio520.cloudymusic.data.local.ScanConfig(),
    val mediaStoreExtra: com.markio520.cloudymusic.data.local.MediaStoreExtraMetadata = com.markio520.cloudymusic.data.local.MediaStoreExtraMetadata(emptyMap(), emptyMap(), emptyMap()),
    val categorySortFilter: Map<String, com.markio520.cloudymusic.data.local.CategorySortFilterPrefs> = emptyMap(),
    // Scene (首页 + 沉浸场景 player, design 08d) and avatar, persisted in kv_state / filesDir
    val scene: com.markio520.cloudymusic.data.scene.SceneSelection = com.markio520.cloudymusic.data.scene.SceneSelection.DEFAULT,
    val sceneUserImages: List<String> = emptyList(),
    val scenePickerOpen: Boolean = false,
    /** Last-modified stamp of `filesDir/avatar.webp`; 0 when no avatar is set (shows the nickname initial). */
    val avatarStamp: Long = 0L,
    val localNickname: String = "",
    // Toast / Banner feedback
    val snackbarMessage: String? = null,
    /** The button next to [snackbarMessage]: its label and what it does. */
    val snackbarAction: Pair<String, () -> Unit>? = null,
    val playlistSort: PlaylistSort = PlaylistSort.RECENT,
    val playlistOrder: List<String> = emptyList(),
) {
    /** Songs of the open list if their order belongs to the user. */
    val openList: List<TrackItem>?
        get() = if (activePlaylist != null) activePlaylistTracks else activeCollection?.takeIf { it.id == "virtual_likes" }?.tracks

    /** Closes every page of a playlist that is gone and forgets what could be undone in it. */
    fun withoutPlaylist(id: String): MainUiState {
        val below = detailsBelow.filterNot { it.first?.id == id }
        // Pages of the list pages, bottom first; the last one shows the active list.
        val gone = (detailsBelow.map { it.first?.id } + activePlaylist?.id).map { it == id }
        var page = 0
        val kept = overlayStack.indices.filterNot { index ->
            when (overlayStack[index]) {
                AppOverlay.PLAYLIST_DETAIL -> gone.getOrElse(page++) { false }
                AppOverlay.PLAYLIST_IMPORT_MANAGE -> activePlaylist?.id == id
                else -> false
            }
        }
        val next = copy(
            overlayStack = kept.map(overlayStack::get),
            overlayKeys = kept.map(overlayKeys::get),
            playlists = playlists.filterNot { it.id == id },
            detailsBelow = below,
            playlistRemoveUndo = playlistRemoveUndo?.takeIf { it.playlistId != id },
            pendingReimportPlaylistId = pendingReimportPlaylistId?.takeIf { it != id },
        )
        return if (activePlaylist?.id == id) next.restoreDetail() else next
    }

    val activeOverlay: AppOverlay get() = overlayStack.lastOrNull() ?: AppOverlay.NONE
    internal val pageKey: String get() = overlayKeys.lastOrNull() ?: selectedTab.name
    val canMatchOnline: Boolean get() = searchScope != SearchScope.LOCAL && sourcePacks.any { it.enabled }

    fun push(overlay: AppOverlay): MainUiState {
        if (overlay == AppOverlay.NONE) return clearOverlays()
        if (overlay == activeOverlay) return this
        return appendOverlay(overlay)
    }

    internal fun appendOverlay(overlay: AppOverlay) =
        copy(overlayStack = overlayStack + overlay, overlayKeys = overlayKeys + newOverlayKey())

    internal fun pushMusicPage(page: MusicPage): MainUiState =
        appendOverlay(AppOverlay.MUSIC_DETAIL).copy(musicPages = musicPages + page)

    fun pop(): MainUiState {
        val previous = copy(overlayStack = overlayStack.dropLast(1), overlayKeys = overlayKeys.dropLast(1))
        return when (activeOverlay) {
            AppOverlay.PLAYLIST_DETAIL -> previous.restoreDetail()
            AppOverlay.MUSIC_DETAIL -> previous.copy(musicPages = musicPages.dropLast(1))
            else -> previous
        }
    }

    /** Switching tabs drops any sub-pages opened on top of the previous tab. */
    fun selectTab(tab: MainTab): MainUiState = clearOverlays().copy(selectedTab = tab)

    /** True when the system back gesture should be consumed instead of leaving the app. */
    val canNavigateBack: Boolean get() = activeOverlay != AppOverlay.NONE || selectedTab != MainTab.HOME

    /** Back: pop the top sub-page first, then fall back from any other tab to 首页. */
    fun navigateBack(): MainUiState = when {
        activeOverlay != AppOverlay.NONE -> pop()
        selectedTab != MainTab.HOME -> selectTab(MainTab.HOME)
        else -> this
    }

    /** Whether the visible page is search, either as the tab or as a pushed sub-page. */
    val isSearchVisible: Boolean
        get() = activeOverlay == AppOverlay.SEARCH || (activeOverlay == AppOverlay.NONE && selectedTab == MainTab.SEARCH)

    fun clearOverlays() = clearDetail().copy(overlayStack = emptyList(), overlayKeys = emptyList(), musicPages = emptyList())

    /** Shows a list page. A list already open further down the stack is kept for the way back. */
    fun openDetail(playlist: PlaylistItem?, tracks: List<TrackItem>, collection: VirtualCollection?): MainUiState {
        val covered = activeOverlay != AppOverlay.PLAYLIST_DETAIL && AppOverlay.PLAYLIST_DETAIL in overlayStack
        val sameList = activePlaylist?.id == playlist?.id && activeCollection?.id == collection?.id
        val page = if (activeOverlay == AppOverlay.PLAYLIST_DETAIL && !sameList) {
            copy(overlayKeys = overlayKeys.dropLast(1) + newOverlayKey())
        } else push(AppOverlay.PLAYLIST_DETAIL)
        return page.copy(
            activePlaylist = playlist,
            activePlaylistTracks = tracks,
            activeCollection = collection,
            detailsBelow = if (covered) {
                detailsBelow + Triple(activePlaylist, activePlaylistTracks, activeCollection)
            } else detailsBelow,
        )
    }

    private fun restoreDetail(): MainUiState {
        val (playlist, tracks, collection) = detailsBelow.lastOrNull() ?: return clearDetail()
        return copy(
            activePlaylist = playlist, activePlaylistTracks = tracks, activeCollection = collection,
            detailsBelow = detailsBelow.dropLast(1),
        )
    }

    private fun clearDetail() = copy(
        activePlaylist = null, activePlaylistTracks = emptyList(), activeCollection = null, detailsBelow = emptyList(),
    )

    // Credentials may fail to save after local sync consent has already been reset.
    // In-flight actions from that connection can no longer complete on this one.
    internal fun finishCloudChange(version: Long): MainUiState {
        if (version == cloudVersion) return copy(isCloudBusy = false)
        // Keep the local device as a route to retry logout, never its previous invitation.
        return disconnected().copy(isCloudBusy = false, cloudDevice = cloudDevice, cloudVersion = version)
    }

    fun disconnected() = copy(
        cloudDevice = null, accountProfile = null, myDevices = emptyList(), deviceInvite = null,
        removingDevices = emptySet(), resolvingApprovals = emptySet(),
        pendingLoginContext = null, firstJoinPrompt = null, isSyncing = false,
        lastSyncAt = 0, lastSyncSummary = null, syncConflicts = emptyList(), dismissingConflicts = emptySet(),
    )
}

internal suspend fun MutableStateFlow<MainUiState>.acknowledgeConflict(
    owner: Binding,
    id: Long,
    onFailure: () -> Unit,
    dismiss: suspend () -> List<SyncConflictNotice>?,
) {
    fun eligible(ui: MainUiState) = owner.device != null && owner.matches(ui.cloudDevice, ui.cloudVersion) &&
        !ui.isCloudBusy && id !in ui.dismissingConflicts && ui.syncConflicts.any { it.id == id }
    val previous = getAndUpdate { ui ->
        if (eligible(ui)) ui.copy(dismissingConflicts = ui.dismissingConflicts + id) else ui
    }
    if (!eligible(previous)) return
    var remaining: List<SyncConflictNotice>? = null
    try {
        remaining = dismiss()
    } catch (cancel: CancellationException) {
        throw cancel
    } catch (_: Exception) {
        if (owner.matches(value.cloudDevice, value.cloudVersion)) onFailure()
    } finally {
        update { ui ->
            if (!owner.matches(ui.cloudDevice, ui.cloudVersion)) ui
            else ui.copy(
                dismissingConflicts = ui.dismissingConflicts - id,
                syncConflicts = remaining ?: ui.syncConflicts,
            )
        }
    }
}

/** A single decision owns its row until the server answers. A later connection owns a new set of rows. */
internal class DeviceAction(private val owner: Binding, private val id: String, private val approval: Boolean) {
    private fun available(ui: MainUiState): Boolean {
        if (owner.device == null || !owner.matches(ui.cloudDevice, ui.cloudVersion) || ui.isCloudBusy || id.isBlank()) return false
        return if (approval) {
            id !in ui.resolvingApprovals && ui.accountProfile?.pendingApprovals.orEmpty().any { it.id == id }
        } else {
            id !in ui.removingDevices && ui.accountProfile?.allowSelfRemove != false &&
                ui.myDevices.any { it.hash == id && !it.current }
        }
    }

    fun begin(state: MutableStateFlow<MainUiState>): Boolean = available(state.getAndUpdate { ui ->
        when {
            !available(ui) -> ui
            approval -> ui.copy(resolvingApprovals = ui.resolvingApprovals + id)
            else -> ui.copy(removingDevices = ui.removingDevices + id)
        }
    })

    fun finish(state: MutableStateFlow<MainUiState>, success: Boolean) {
        state.update { ui ->
            if (!owner.matches(ui.cloudDevice, ui.cloudVersion)) return@update ui
            if (approval) {
                val profile = ui.accountProfile
                ui.copy(
                    resolvingApprovals = ui.resolvingApprovals - id,
                    accountProfile = if (!success || profile == null) profile else
                        profile.copy(pendingApprovals = profile.pendingApprovals.filterNot { it.id == id }),
                )
            } else ui.copy(
                removingDevices = ui.removingDevices - id,
                myDevices = if (success) ui.myDevices.filterNot { it.hash == id } else ui.myDevices,
            )
        }
    }
}

// Callbacks can outlive the UI that displayed them, including while a second notice
// with the same title is waiting for the next frame.
internal fun MutableStateFlow<MainUiState>.claimPlaylistUndo(expected: PlaylistRemoveUndo): Boolean =
    getAndUpdate { if (it.playlistRemoveUndo === expected) it.copy(playlistRemoveUndo = null) else it }
        .playlistRemoveUndo === expected

internal fun MutableStateFlow<MainUiState>.consumeSnackbar(message: String, action: Pair<String, () -> Unit>?): Boolean {
    val prior = getAndUpdate {
        if (it.snackbarMessage == message && it.snackbarAction === action) {
            it.copy(snackbarMessage = null, snackbarAction = null)
        } else it
    }
    return prior.snackbarMessage == message && prior.snackbarAction === action
}

private const val NAVIGATION = "navigation"

/** UI-thread ownership. An expired timer must not commit a later deletion of the same list. */
internal class PendingPlaylistDeletes {
    class Ticket(val id: String) {
        var committing = false
    }

    private val tickets = mutableMapOf<String, Ticket>()

    operator fun contains(id: String) = id in tickets

    fun begin(id: String): Ticket? =
        if (id in tickets) null else Ticket(id).also { tickets[id] = it }

    fun undo(ticket: Ticket): Boolean =
        !ticket.committing && tickets.remove(ticket.id, ticket)

    fun claim(ticket: Ticket): Boolean {
        if (tickets[ticket.id] !== ticket || ticket.committing) return false
        ticket.committing = true
        return true
    }

    fun finish(ticket: Ticket) {
        tickets.remove(ticket.id, ticket)
    }
}

class MainViewModel(application: Application, saved: SavedStateHandle) : AndroidViewModel(application) {

    private val app = application as CloudyApp
    private val repo = app.repository
    val playback = app.playback

    // Every action below writes to the library. A full disk must end in a message, not a crash.
    private val viewModelScope = (this as androidx.lifecycle.ViewModel).viewModelScope + CoroutineExceptionHandler { context, error ->
        if (error !is android.database.sqlite.SQLiteException && error !is java.io.IOException) {
            throw error
        }
        showMessage("操作没有完成，请检查手机剩余空间后重试")
    }
    val downloadManager = app.downloadManager

    val playbackState: StateFlow<PlaybackUiState> = playback.state
    val sleepTimerState = playback.sleepTimerState
    val audioEffectState = playback.audioEffectState
    val downloadTasks = downloadManager.tasks
    // Byte and speed updates only concern the downloads page. Counts are the
    // only values that can affect the rest of the app.
    internal val downloadCounts = downloadTasks.map { it.downloadCounts() }
        .flowOn(Dispatchers.Default)
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), downloadTasks.value.downloadCounts())
    val downloadedKeys = downloadManager.downloadedTrackKeys

    private val _ui = MutableStateFlow(
        MainUiState(consentAccepted = app.consent.isAccepted, themePreference = app.startTheme.load())
            .restoreNavigation(saved.get<Bundle>(NAVIGATION)?.getString(NAVIGATION)),
    )
    val ui: StateFlow<MainUiState> = _ui.asStateFlow()

    val sceneStore = com.markio520.cloudymusic.data.scene.SceneStore(repo.db.asKeyValueStore(), app.filesDir)

    val music = MusicInsights(app, this, viewModelScope)
    val homeLibrary: StateFlow<HomeLibrary> = homeLibraryFlow(
        _ui.map { it.localTracks },
        flow { while (true) { emit(java.time.LocalDate.now()); delay(60_000) } },
    ).flowOn(Dispatchers.Default).stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), HomeLibrary())
    val discovery = DiscoveryLibrary(app, this, viewModelScope)
    val updates = AppUpdates(app, viewModelScope)
    val external = ExternalOpener(app, this, viewModelScope, saved)

    /** Sheets of the page root and what they are about; kept here so a theme or language change does not close them. */
    val sheets = RootSheets()

    private var approvalPollJob: Job? = null
    private var inviteJob: Job? = null
    private var syncJob: Job? = null
    private var profileJob: Job? = null
    private var searchJob: Job? = null
    private var refreshJob: Job? = null
    private var playlistJob: Job? = null
    private var recentRead: Job? = null
    private var favoriteRead: Job? = null
    private var createJob: Job? = null
    /** Playlists that are gone from the pages but can still be brought back. */
    private val deletedPlaylists = PendingPlaylistDeletes()
    private var reorderJob: Job? = null
    private var importJob: Job? = null
    private val libraryReads = Mutex()
    private val recentChanges = Mutex()
    @Volatile private var mediaStoreRead = false
    private val preferences = Dispatchers.IO.limitedParallelism(1)
    private val settingsLoaded: Job

    init {
        saved.setSavedStateProvider(NAVIGATION) { Bundle().apply { putString(NAVIGATION, _ui.value.saveNavigation()) } }
        downloadManager.setOnLocalLibraryChangedListener {
            mediaStoreRead = false
            refreshLibrary()
        }
        viewModelScope.launch { playback.recentUpdates.collect { refreshRecents() } }
        viewModelScope.launch { downloadManager.notices.collect { showMessage(it) } }
        viewModelScope.launch {
            playbackState.map { it.playSource }.distinctUntilChanged().collect { source ->
                val fm = source == com.markio520.cloudymusic.data.stats.ListeningPlaySources.FM
                _ui.update { if (it.isPrivateFm == fm) it else it.copy(isPrivateFm = fm) }
            }
        }
        viewModelScope.launch {
            playback.favoriteUpdates.collect { (key, liked) ->
                _ui.update { st ->
                    val nextKeys = if (liked) st.favoriteKeys + key else st.favoriteKeys - key
                    st.copy(favoriteKeys = nextKeys)
                }
                refreshFavorites()
            }
        }
        viewModelScope.launch {
            // The heart in the notification and the widgets.
            _ui.map { it.favoriteKeys }.distinctUntilChanged().collect { playback.refreshFavorite() }
        }
        viewModelScope.launch {
            combine(sceneStore.selection, sceneStore.userImages) { sel, imgs -> sel to imgs }.collect { (sel, imgs) ->
                _ui.update { it.copy(scene = sel, sceneUserImages = imgs) }
            }
        }
        viewModelScope.launch {
            withContext(preferences) {
                sceneStore.load()
                val stamp = if (sceneStore.hasAvatar()) sceneStore.avatarFile.lastModified().coerceAtLeast(1L) else 0L
                val nickname = repo.db.getState("local_nickname")
                _ui.update { it.copy(avatarStamp = stamp, localNickname = nickname) }
            }
        }
        settingsLoaded = viewModelScope.launch {
            withContext(preferences) {
                app.proAudio.ensureLoaded()
                val savedDevice = repo.loadSavedCloudDevice()
                if (savedDevice == null) repo.takeCredentialError()?.let(::showMessage)
                val importRecords = repo.loadPlaylistImportRecords()
                if (importRecords == null || importRecords.dropped) showMessage("部分导入明细无法读取，歌单和喜欢的歌曲不受影响")
                val lyricsPrefs = repo.loadLyricsPrefs()
                val scanCfg = com.markio520.cloudymusic.data.local.LibraryManager.loadScanConfig(repo.db)
                val arrangement = repo.loadPlaylistArrangement()
                val catKeys = listOf("albums", "songs", "artists", "folders", "sources")
                val catPrefs = catKeys.associateWith {
                    com.markio520.cloudymusic.data.local.LibraryManager.loadCategorySortFilter(repo.db, it)
                }
                _ui.update {
                    it.copy(
                        themePreference = repo.getThemePreference().also(app.startTheme::save),
                        accentPreset = repo.getAccentPreset(), accentCustom = repo.getCustomAccent(), sourceFailover = repo.getSourceFailover(),
                        surfaceMaterial = repo.getSurfaceMaterial(),
                        stageStyle = repo.getPlayerStageStyle(),
                        audioQuality = repo.getAudioQualityPreference(),
                        swipeToSkip = repo.getSwipeToSkip(),
                        tapSongMode = repo.getTapSongMode(),
                        searchHistory = repo.getSearchHistory(),
                        cloudDevice = savedDevice,
                        cloudVersion = repo.cloud.connectionVersion,
                        lastSyncAt = repo.getLastSyncTimestamp(),
                        playlistImportRecords = importRecords?.records.orEmpty(),
                        lyricsPrefs = lyricsPrefs,
                        scanConfig = scanCfg,
                        categorySortFilter = catPrefs,
                        playlistSort = arrangement.first,
                        playlistOrder = arrangement.second,
                    )
                }
            }
        }
        // Library (incl. the MediaStore query), source packs, private cloud and the playback service only
        // start once the user has accepted 用户协议 / 隐私政策.
        viewModelScope.launch {
            app.consent.accepted.first { it }
            playback.connect()
            settingsLoaded.join()
            refreshLibrary(reloadImports = false)
            refreshSourcePacks()
            external.pruneCopies()
            releaseUnusedGrants()
            if (_ui.value.cloudDevice != null) {
                refreshCloudProfile()
            }
        }
    }

    /** 「同意并继续」. */
    fun acceptConsent() {
        if (_ui.value.savingConsent || _ui.value.consentAccepted) return
        _ui.update { it.copy(savingConsent = true, consentSaveFailed = false) }
        viewModelScope.launch {
            try {
                withContext(Dispatchers.IO) { app.consent.accept() }
                _ui.update { it.copy(consentAccepted = true, savingConsent = false) }
            } catch (_: java.io.IOException) {
                _ui.update { it.copy(savingConsent = false, consentSaveFailed = true) }
            }
        }
    }

    suspend fun diagnostics(): String {
        val owner = cloudOwner()
        val lastSync = if (owner.device == null) 0L else withContext(Dispatchers.IO) {
            try {
                repo.getLastSyncTimestamp()
            } catch (_: android.database.sqlite.SQLiteException) {
                0L
            }
        }
        val st = _ui.value
        return diagnosticsText(
            DiagnosticFacts(
                appVersion = "${BuildConfig.VERSION_NAME} (${BuildConfig.VERSION_CODE})",
                androidVersion = Build.VERSION.RELEASE,
                device = "${Build.MANUFACTURER} ${Build.MODEL}",
                tracks = st.localTracks,
                playlistCount = st.playlists.size,
                sourcePackCount = st.sourcePacks.size,
                cloudConnected = st.cloudDevice != null,
                lastSyncAt = if (owner.matches(st.cloudDevice, repo.cloud.connectionVersion)) lastSync else 0L,
                playback = playback.state.value,
                downloads = downloadTasks.value,
            ),
        )
    }

    // --- Navigation ---

    fun selectTab(tab: MainTab) {
        _ui.update { it.selectTab(tab) }
    }

    fun navigateBack() = goBack { it.navigateBack() }

    private fun goBack(step: (MainUiState) -> MainUiState) {
        val covered = _ui.value.detailsBelow.size
        _ui.update(step)
        // A list page that comes back may have changed while it was covered.
        if (_ui.value.detailsBelow.size < covered && _ui.value.activeOverlay != AppOverlay.NONE) {
            refreshPlaylists()
            refreshFavorites()
            refreshRecents()
        }
    }

    fun openSearch() = selectTab(MainTab.SEARCH)

    fun openOverlay(overlay: AppOverlay) {
        _ui.update { it.push(overlay) }
    }

    fun openMusicPage(page: MusicPage) {
        _ui.update {
            if (it.activeOverlay == AppOverlay.MUSIC_DETAIL && it.musicPages.lastOrNull() == page) it
            else it.pushMusicPage(page)
        }
    }

    fun openArtist(name: String) = openMusicPage(MusicPage.Artist(name))
    fun openAlbum(name: String, artist: String) = openMusicPage(MusicPage.Album(name, artist))

    fun closeOverlay() = goBack { it.pop() }

    fun openPlayer() {
        if (playbackState.value.currentTrack != null) {
            _ui.update { it.copy(isPlayerExpanded = true) }
        } else {
            selectTab(MainTab.LIBRARY)
        }
    }

    /** From the widget the process may have just started: the saved queue has to be restored first. */
    fun openPlayerWhenRestored() {
        viewModelScope.launch {
            playback.awaitRestored()
            openPlayer()
        }
    }

    fun closePlayer() {
        _ui.update { it.copy(isPlayerExpanded = false) }
    }

    // --- Theme, Material & Preferences ---

    fun setThemePreference(pref: ThemePreference) {
        viewModelScope.launch(preferences) {
            repo.setThemePreference(pref)
            app.startTheme.save(pref)
        }
        _ui.update { it.copy(themePreference = pref) }
    }

    fun setAccentPreset(preset: AccentPreset) {
        viewModelScope.launch(preferences) {
            repo.setAccentPreset(preset)
            com.markio520.cloudymusic.widget.CloudyWidgetUpdater.refreshTheme(app)
        }
        _ui.update { it.copy(accentPreset = preset) }
    }

    fun setCustomAccent(argb: Long) {
        _ui.update { it.copy(accentPreset = AccentPreset.CUSTOM, accentCustom = argb) }
        viewModelScope.launch(preferences) {
            try {
                repo.selectCustomAccent(argb)
                com.markio520.cloudymusic.widget.CloudyWidgetUpdater.refreshTheme(app)
            } catch (e: CancellationException) { throw e }
            catch (_: Exception) {
                val saved = repo.getCustomAccent()
                val preset = repo.getAccentPreset()
                _ui.update {
                    if (it.accentCustom != argb) it else it.copy(
                        accentCustom = saved,
                        accentPreset = if (it.accentPreset == AccentPreset.CUSTOM) preset else it.accentPreset,
                    )
                }
                showMessage("自定义主题色未保存，请检查存储空间")
            }
        }
    }

    fun setSourceFailover(on: Boolean) {
        viewModelScope.launch {
            withContext(preferences) { repo.setSourceFailover(on) }
            playback.invalidateResolvedStreams()
        }
        _ui.update { it.copy(sourceFailover = on) }
    }

    fun setSurfaceMaterial(material: SurfaceMaterial) {
        viewModelScope.launch(preferences) { repo.setSurfaceMaterial(material) }
        _ui.update { it.copy(surfaceMaterial = material) }
    }

    fun setStageStyle(style: PlayerStageStyle) {
        viewModelScope.launch(preferences) { repo.setPlayerStageStyle(style) }
        _ui.update { it.copy(stageStyle = style) }
    }

    // --- Scene (换场景) & avatar ---

    fun openScenePicker() {
        _ui.update { it.copy(scenePickerOpen = true) }
    }

    fun closeScenePicker() {
        _ui.update { it.copy(scenePickerOpen = false) }
    }

    fun selectScene(selection: com.markio520.cloudymusic.data.scene.SceneSelection) {
        viewModelScope.launch(preferences) { sceneStore.select(selection) }
    }

    fun setSceneDynamic(enabled: Boolean) {
        viewModelScope.launch(preferences) { sceneStore.setDynamic(enabled) }
    }

    fun sceneUserFile(id: String): java.io.File = sceneStore.userFile(id)

    /** Copies a picked image into private storage as WebP (≤2400px long edge) and selects it. */
    fun importSceneImage(uri: Uri) {
        viewModelScope.launch(preferences) {
            runCatching {
                sceneStore.addUserImage { tmp -> com.markio520.cloudymusic.data.scene.SceneImageImport.writeWebp(app, uri, tmp) }
            }.onFailure { e ->
                if (e is CancellationException) throw e
                showMessage("无法读取这张图片，请换一张试试")
            }
        }
    }

    fun deleteSceneImage(id: String) {
        viewModelScope.launch(preferences) { sceneStore.deleteUserImage(id) }
    }

    fun setLocalNickname(value: String) {
        viewModelScope.launch(preferences) {
            val name = value.trim()
            try {
                repo.db.putState("local_nickname", name)
                _ui.update { it.copy(localNickname = name) }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                showMessage("本地昵称未能保存，请重试")
            }
        }
    }

    fun importAvatar(uri: Uri) {
        viewModelScope.launch(preferences) {
            runCatching {
                sceneStore.saveAvatar { tmp -> com.markio520.cloudymusic.data.scene.SceneImageImport.writeWebp(app, uri, tmp, maxEdge = 512) }
                _ui.update { it.copy(avatarStamp = sceneStore.avatarFile.lastModified().coerceAtLeast(1L)) }
            }.onFailure { e ->
                if (e is CancellationException) throw e
                showMessage("无法读取这张图片，请换一张试试")
            }
        }
    }

    fun clearAvatar() {
        viewModelScope.launch(preferences) {
            val previous = runCatching { sceneStore.avatarFile.readBytes() }.getOrNull()
            sceneStore.clearAvatar()
            _ui.update { it.copy(avatarStamp = 0L) }
            if (previous != null) showUndoable("已移除头像") {
                viewModelScope.launch(preferences) {
                    runCatching { sceneStore.saveAvatar { it.writeBytes(previous) } }
                        .onSuccess { _ui.update { it.copy(avatarStamp = sceneStore.avatarFile.lastModified().coerceAtLeast(1L)) } }
                        .onFailure { showMessage("未能恢复头像") }
                }
            }
        }
    }

    fun setAudioQualityPreference(pref: AudioQualityPreference) {
        viewModelScope.launch {
            withContext(preferences) { repo.setAudioQualityPreference(pref) }
            playback.invalidateResolvedStreams()
        }
        _ui.update { it.copy(audioQuality = pref) }
    }

    /** [config] is an edit of [shown]. Only the changed settings are written over the saved ones. */
    fun saveFloatingLyrics(
        shown: com.markio520.cloudymusic.overlay.FloatingLyricsConfig,
        config: com.markio520.cloudymusic.overlay.FloatingLyricsConfig,
    ) {
        viewModelScope.launch(preferences) {
            val current = com.markio520.cloudymusic.overlay.FloatingLyricsConfig.load(repo.db)
            val next = current.withEdit(shown, config)
            com.markio520.cloudymusic.overlay.FloatingLyricsConfig.save(repo.db, next)
            if (!com.markio520.cloudymusic.overlay.FloatingLyricsPermission.syncService(app, next)) {
                showMessage("悬浮歌词未能启动，请检查系统权限")
            }
        }
    }

    fun setSwipeToSkip(enabled: Boolean) {
        viewModelScope.launch(preferences) { repo.setSwipeToSkip(enabled) }
        _ui.update { it.copy(swipeToSkip = enabled) }
    }

    fun setTapSongMode(mode: TapSongMode) {
        viewModelScope.launch(preferences) { repo.setTapSongMode(mode) }
        _ui.update { it.copy(tapSongMode = mode) }
    }

    fun consumeSnackbar(message: String, action: Pair<String, () -> Unit>?): Boolean =
        _ui.consumeSnackbar(message, action)

    fun showMessage(msg: String) {
        _ui.update { it.copy(snackbarMessage = msg, snackbarAction = null) }
    }

    private fun showUndoable(msg: String, undo: () -> Unit) = showAction(msg, "撤销", undo)

    fun showAction(msg: String, label: String, action: () -> Unit) {
        _ui.update { it.copy(snackbarMessage = msg, snackbarAction = label to action) }
    }

    // --- Play mode: every switch says which mode is now on ---

    fun cyclePlayMode() = setPlayMode(playbackState.value.playMode.next())

    fun setPlayMode(mode: PlayMode) {
        playback.setPlayMode(mode)
        showMessage(mode.label)
    }

    // --- Private FM ---

    fun playPrivateFm() {
        music.playFm { _ui.update { it.copy(isPlayerExpanded = true) } }
    }

    // --- Local Library ---

    fun onTagsSaved(track: TrackItem, fileWritten: Boolean) {
        if (fileWritten) mediaStoreRead = false
        playback.onTagsChanged(track)
        fun List<TrackItem>.withEdit() = map { if (it.identityKey == track.identityKey) track else it }
        _ui.update { ui ->
            val current = ui.activeCollection
            ui.copy(
                activeCollection = current?.copy(tracks = current.tracks.withEdit()),
                remoteSearchResults = ui.remoteSearchResults.withEdit(),
            )
        }
        refreshLibrary()
        showMessage(if (fileWritten) "已写入原文件并更新曲库" else "已在 Cloudy 保存，原文件未修改")
    }

    private data class PlaylistsSnapshot(
        val playlists: List<PlaylistItem>,
        val extraMeta: Map<String, com.markio520.cloudymusic.model.PlaylistExtraMeta>,
        val open: PlaylistItem?,
        val current: PlaylistItem?,
        val songs: List<TrackItem>,
    )

    private data class FavoritesSnapshot(
        val times: Map<String, Long>,
        val tracks: List<TrackItem>,
    )

    private data class RecentsSnapshot(
        val recent: List<TrackItem>,
        val entries: List<Pair<TrackItem, Long>>,
        val count: Int,
    )

    /** Reads the whole library. Playing a song or tapping a heart uses the two narrower reads below. */
    fun refreshLibrary(reloadImports: Boolean = true) {
        refreshJob?.cancel()
        refreshJob = viewModelScope.launch {
            reorderJob?.join()
            libraryReads.withLock {
                val local = withContext(Dispatchers.IO) {
                    val read = app.proAudio.applyTagOverrides(repo.getLocalTracks())
                    // Keep the same list when nothing changed: search and recommendations rebuild on a new one.
                    _ui.value.localTracks.takeIf { it == read } ?: read
                }
                val device = _ui.value.cloudDevice
                val connection = repo.cloud.connectionVersion
                val conflicts = if (device == null) emptyList() else repo.getConflictNotices()
                val imports = if (reloadImports) withContext(Dispatchers.IO) { repo.loadPlaylistImportRecords() }?.records else null
                // The MediaStore details only change with a scan, which clears them.
                val msExtra = _ui.value.mediaStoreExtra.takeIf { mediaStoreRead } ?: readMediaStoreExtra()
                val playlistsSnap = fetchPlaylistsSnapshot()
                val favoritesSnap = fetchFavoritesSnapshot()
                val recentsSnap = fetchRecentsSnapshot()
                _ui.update {
                    val col = it.activeCollection
                    val updatedCollection = when (col?.id) {
                        "virtual_local" -> col.copy(tracks = local, subtitle = "${local.size} 首本地音频")
                        "virtual_likes" -> col.copy(tracks = favoritesSnap.tracks, subtitle = "${favoritesSnap.tracks.size} 首红心私藏")
                        "virtual_recent" -> col.copy(tracks = recentsSnap.recent, subtitle = "${recentsSnap.recent.size} 首聆听足迹")
                        else -> col
                    }
                    it.copy(
                        localTracks = local,
                        libraryReady = true,
                        mediaStoreExtra = msExtra,
                        syncConflicts = if (it.cloudDevice == device && repo.cloud.connectionVersion == connection) {
                            conflicts
                        } else it.syncConflicts,
                        playlistImportRecords = imports ?: it.playlistImportRecords,
                        playlists = playlistsSnap.playlists,
                        playlistExtraMeta = playlistsSnap.extraMeta,
                        activePlaylist = if (it.activePlaylist == playlistsSnap.open) playlistsSnap.current else it.activePlaylist,
                        activePlaylistTracks = if (it.activePlaylist == playlistsSnap.open) playlistsSnap.songs else it.activePlaylistTracks,
                        favoriteTimes = favoritesSnap.times,
                        favoriteKeys = favoritesSnap.times.keys,
                        favoriteTracks = favoritesSnap.tracks,
                        recentTracks = recentsSnap.recent,
                        recentEntries = recentsSnap.entries,
                        recentRecordCount = recentsSnap.count,
                        activeCollection = updatedCollection,
                    )
                }
            }
        }
    }

    /** After a change to playlists: their list and the open one. The songs of the library are not read. */
    private fun refreshPlaylists() {
        playlistJob?.cancel()
        playlistJob = viewModelScope.launch {
            reorderJob?.join()
            libraryReads.withLock { readPlaylists() }
        }
    }

    private suspend fun fetchPlaylistsSnapshot(): PlaylistsSnapshot {
        val all = repo.getPlaylists()
        val playlists = arranged(all.filterNot { it.id in deletedPlaylists })
        val open = _ui.value.activePlaylist
        val current = open?.let { cur -> playlists.firstOrNull { it.id == cur.id } ?: cur }
        val songs = current?.let { playlistWithTags(it.id) }.orEmpty()
        return PlaylistsSnapshot(
            playlists = playlists,
            extraMeta = all.associate { pl -> pl.id to pl.extraMeta() },
            open = open,
            current = current,
            songs = songs,
        )
    }

    private suspend fun readPlaylists() {
        val snap = fetchPlaylistsSnapshot()
        _ui.update {
            it.copy(
                playlists = snap.playlists,
                playlistExtraMeta = snap.extraMeta,
                activePlaylist = if (it.activePlaylist == snap.open) snap.current else it.activePlaylist,
                activePlaylistTracks = if (it.activePlaylist == snap.open) snap.songs else it.activePlaylistTracks,
            )
        }
    }

    private fun arranged(playlists: List<PlaylistItem>) =
        arrangePlaylists(playlists, _ui.value.playlistSort, _ui.value.playlistOrder)

    /** Adding a song that was taken out of the library brings it back there as well. */
    private suspend fun refreshAfterAdding(tracks: List<TrackItem>) {
        val library = _ui.value.localTracks
        val restored = withContext(Dispatchers.Default) {
            val pending = tracks.mapNotNullTo(hashSetOf()) { if (it.sourceId == "local") it.identityKey else null }
            if (pending.isEmpty()) return@withContext false
            for (track in library) if (pending.remove(track.identityKey) && pending.isEmpty()) break
            pending.isNotEmpty()
        }
        if (restored) refreshLibrary() else refreshPlaylists()
    }

    private suspend fun readMediaStoreExtra() = runCatching {
        withContext(Dispatchers.IO) { com.markio520.cloudymusic.data.local.LibraryManager.queryMediaStoreExtraMetadata(app) }
    }.onSuccess { mediaStoreRead = true }.getOrDefault(_ui.value.mediaStoreExtra)

    private fun refreshRecents() {
        recentRead?.cancel()
        recentRead = viewModelScope.launch { libraryReads.withLock { readRecents() } }
    }

    private fun refreshFavorites() {
        favoriteRead?.cancel()
        favoriteRead = viewModelScope.launch { libraryReads.withLock { readFavorites() } }
    }

    private suspend fun fetchRecentsSnapshot(): RecentsSnapshot {
        val (entries, count) = withContext(Dispatchers.IO) {
            val rows = repo.getRecentTracksWithTimestamps()
            val entries = app.proAudio.applyTagOverrides(rows.map { it.first }).zip(rows.map { it.second })
            entries to repo.db.recentPlayCount()
        }
        val recent = entries.take(60).map { it.first }
        return RecentsSnapshot(recent = recent, entries = entries, count = count)
    }

    private suspend fun readRecents() {
        val snap = fetchRecentsSnapshot()
        _ui.update {
            val col = it.activeCollection
            it.copy(
                recentTracks = snap.recent,
                recentEntries = snap.entries,
                recentRecordCount = snap.count,
                activeCollection = if (col?.id == "virtual_recent") {
                    col.copy(tracks = snap.recent, subtitle = "${snap.recent.size} 首聆听足迹")
                } else col,
            )
        }
    }

    private suspend fun fetchFavoritesSnapshot(): FavoritesSnapshot {
        val (favs, times) = withContext(Dispatchers.IO) {
            val rows = repo.getFavoriteTracksWithTimes()
            val tracks = app.proAudio.applyTagOverrides(rows.map { it.first })
            val timeMap = LinkedHashMap<String, Long>(rows.size)
            for (i in rows.indices) {
                timeMap[tracks[i].identityKey] = rows[i].second
            }
            tracks to timeMap
        }
        return FavoritesSnapshot(times = times, tracks = favs)
    }

    private suspend fun readFavorites() {
        val snap = fetchFavoritesSnapshot()
        _ui.update {
            val col = it.activeCollection
            it.copy(
                favoriteTimes = snap.times,
                favoriteKeys = snap.times.keys,
                favoriteTracks = snap.tracks,
                activeCollection = if (col?.id == "virtual_likes") {
                    col.copy(tracks = snap.tracks, subtitle = "${snap.tracks.size} 首红心私藏")
                } else col,
            )
        }
    }

    fun importSafAudio(uris: List<Uri>) {
        if (uris.isEmpty()) return
        viewModelScope.launch {
            val added = repo.importSafAudio(uris)
            refreshLibrary()
            showMessage("已导入 ${added.size} 首本地音频")
        }
    }

    suspend fun openDownloads(taskId: String? = null, selection: Set<String>? = null) {
        val before = _ui.value
        val revision = playback.controlRevision
        val tasks = downloadTasks.value
        val found = withContext(Dispatchers.Default) {
            if (selection == null) downloadedLibrary(tasks, before.localTracks, taskId)
            else {
                val selected = tasks.filter { it.hasCompletedFile && it.id in selection }
                downloadedLibrary(selected, before.localTracks, selected.firstOrNull()?.id)
            }
        }
        var checked = tasks
        while (checked !== downloadTasks.value) {
            checked = downloadTasks.value
            if (!withContext(Dispatchers.Default) { tasks.sameCompletedDownloads(checked) }) return
        }
        val now = _ui.value
        if (before.selectedTab != now.selectedTab || before.overlayStack !== now.overlayStack ||
            now.localTracks !== before.localTracks || now.isPlayerExpanded != before.isPlayerExpanded) return
        if (selection != null) {
            if (revision != playback.controlRevision) return
            if (found.tracks.isEmpty()) showMessage("未能定位已下载文件，请先扫描本地曲库")
            else playTracksFrom(found.tracks, 0, "local")
        } else if (taskId != null) {
            if (revision != playback.controlRevision) return
            if (found.index >= 0) tapSong(found.tracks, found.index)
            else showMessage("未能定位已下载文件，请先扫描本地曲库")
        } else if (found.tracks.isEmpty()) {
            openOverlay(AppOverlay.DOWNLOADS)
        } else {
            openVirtualCollection(
                id = "virtual_downloaded", title = "已下载",
                subtitle = "${found.tracks.size} 首已下载到本机", tracks = found.tracks,
            )
        }
    }

    fun playNow(track: TrackItem) {
        if (_ui.value.isSearchVisible &&
            playbackState.value.playSource != com.markio520.cloudymusic.data.stats.ListeningPlaySources.FM
        ) playback.setPlaySource("search")
        playback.insert(track, true, ::showMessage)
    }

    fun playNext(track: TrackItem) = playback.insert(track, false, ::showMessage)

    suspend fun playlistMembership(tracks: List<TrackItem>) = try {
        repo.playlistMembership(tracks)
    } catch (e: CancellationException) {
        throw e
    } catch (_: Exception) {
        showMessage("读取歌单失败，请重试")
        null
    }

    fun updatePlaylistMembership(
        tracks: List<TrackItem>, add: Set<String>, remove: Set<String>, onSaved: () -> Unit = {},
    ) {
        if (tracks.isEmpty() || (add.isEmpty() && remove.isEmpty())) return
        viewModelScope.launch {
            try {
                repo.updatePlaylistMembership(tracks, add, remove)
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                refreshPlaylists()
                showMessage("未能保存更改，请检查歌单后重试")
                return@launch
            }
            onSaved()
            if (add.isEmpty()) refreshPlaylists() else refreshAfterAdding(tracks)
            showMessage("已更新 ${add.size + remove.size} 个歌单")
        }
    }

    /**
     * A tap on one song row, see [tapInserts]. Inserting plays just that song now and keeps the queue;
     * otherwise [replace] runs, which normally makes the list the new queue. [keepsQueue] marks search results
     * and 最近播放.
     */
    fun tapSong(
        tracks: List<TrackItem>,
        index: Int,
        keepsQueue: Boolean = false,
        replace: () -> Unit = { playRow(tracks, index) },
    ) {
        val track = tracks.getOrNull(index) ?: return
        if (!tapInserts(_ui.value.tapSongMode, keepsQueue)) return replace()
        if (!track.playable) return showMessage(track.notPlayableReason)
        playNow(track)
    }

    fun playRow(tracks: List<TrackItem>, index: Int) {
        if (tracks.getOrNull(index)?.playable != true) {
            tracks.getOrNull(index)?.let { showMessage(it.notPlayableReason) }
            return
        }
        playTracks(tracks, index)
    }

    fun playTracks(tracks: List<TrackItem>, index: Int) {
        val ui = _ui.value
        val source = when (ui.activeOverlay) {
            AppOverlay.SEARCH -> "search"
            AppOverlay.NONE -> if (ui.selectedTab == MainTab.SEARCH) "search" else "local"
            AppOverlay.RECENT_PLAYS -> "recent"
            AppOverlay.PLAYLIST_DETAIL -> if (ui.activeCollection?.id == "virtual_likes") "liked" else "playlist"
            AppOverlay.MUSIC_DETAIL -> when (ui.musicPages.lastOrNull()) {
                is MusicPage.Artist -> "artist"
                is MusicPage.Album -> "album"
                else -> "playlist"
            }
            else -> "local"
        }
        playTracksFrom(tracks, index, source)
    }

    fun playTracksFrom(tracks: List<TrackItem>, index: Int, source: String, startPositionMs: Long? = null) {
        if (tracks.isEmpty()) return
        val available = tracks.filter { it.playable }
        if (available.isEmpty()) return showMessage("这些歌都放不了，播放队列没有变")
        val skipped = if (available.size != tracks.size) "已跳过 ${tracks.size - available.size} 首放不了的歌曲" else ""
        if (skipped.isNotEmpty()) showMessage(skipped)
        playback.playQueue(available, tracks.take(index.coerceAtLeast(0)).count { it.playable }, startPositionMs, source = source) {
            val undoId = playbackState.value.queueUndo?.id
            showUndoable(listOf("已替换播放列表", skipped).filter { it.isNotEmpty() }.joinToString("，")) {
                if (undoId != null && playbackState.value.queueUndo?.id == undoId) undoLastQueueChange()
                else showMessage("播放队列已变化，无法撤销这次替换")
            }
        }
    }

    fun toggleFavorite(track: TrackItem) {
        viewModelScope.launch {
            val liked = repo.toggleFavorite(track)
            refreshFavorites()
            showMessage(if (liked) "已加入「我喜欢的音乐」" else "已取消喜欢")
        }
    }

    fun createPlaylist(name: String) {
        createOnce {
            val pl = repo.createPlaylist(name)
            refreshPlaylists()
            showMessage("已创建歌单「${pl.name}」")
        }
    }

    fun renamePlaylist(id: String, newName: String) {
        viewModelScope.launch {
            repo.renamePlaylist(id, newName)
            refreshPlaylists()
            showMessage("歌单已重命名")
        }
    }

    /** A second tap while a playlist is being created does nothing. */
    private fun createOnce(block: suspend () -> Unit) {
        if (createJob?.isActive == true) return
        createJob = viewModelScope.launch {
            try {
                block()
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                showMessage("未能新建歌单，请重试")
            }
        }
    }

    /**
     * The playlist leaves the pages at once. It is deleted, here and for the other devices, only when the
     * time to undo is over, so undoing has nothing to repair.
     */
    fun deletePlaylist(id: String) {
        val ticket = deletedPlaylists.begin(id) ?: return
        _ui.update { it.withoutPlaylist(id) }
        refreshPlaylists()
        viewModelScope.launch {
            try {
                delay(PLAYLIST_UNDO_MS)
            } finally {
                // Also when the app is closed in the meantime.
                if (deletedPlaylists.claim(ticket)) withContext(kotlinx.coroutines.NonCancellable) {
                    try {
                        repo.deletePlaylist(id)
                        PlaylistCovers.delete(app, id)
                        _ui.update { it.copy(playlistImportRecords = it.playlistImportRecords - id) }
                    } catch (e: CancellationException) {
                        throw e
                    } catch (_: Exception) {
                        showMessage("删除未完成，请检查存储空间后重试")
                    } finally {
                        deletedPlaylists.finish(ticket)
                        refreshPlaylists()
                    }
                }
            }
        }
        showUndoable("已删除歌单") {
            if (deletedPlaylists.undo(ticket)) refreshPlaylists() else showMessage("撤销时间已过")
        }
    }

    private suspend fun playlistWithTags(id: String) = withContext(Dispatchers.IO) {
        app.proAudio.applyTagOverrides(repo.getPlaylistTracks(id))
    }

    fun openPlaylist(playlist: PlaylistItem) {
        viewModelScope.launch {
            val tracks = playlistWithTags(playlist.id)
            _ui.update { it.openDetail(playlist, tracks, null) }
        }
    }

    fun openVirtualCollection(
        id: String,
        title: String,
        subtitle: String,
        tracks: List<TrackItem>,
        coverUri: String = tracks.firstOrNull { it.coverUri.isNotBlank() }?.coverUri.orEmpty(),
    ) {
        _ui.update {
            it.openDetail(
                null,
                emptyList(),
                VirtualCollection(
                    id = id,
                    title = title,
                    subtitle = subtitle,
                    coverUri = coverUri,
                    tracks = tracks,
                    isEditablePlaylist = false,
                ),
            )
        }
    }

    fun createPlaylistWithTrack(name: String, track: TrackItem) = createPlaylistWithTracks(name, listOf(track))

    fun createPlaylistWithTracks(name: String, tracks: List<TrackItem>, onAdded: () -> Unit = {}) {
        if (name.isBlank() || tracks.isEmpty()) return
        createOnce {
            val playlist = repo.createPopulatedPlaylist(name.trim(), tracks)
            refreshAfterAdding(tracks)
            onAdded()
            showMessage("已新建并加入「${playlist.name}」")
        }
    }

    fun addTrackToPlaylist(playlistId: String, track: TrackItem) {
        viewModelScope.launch {
            try {
                val added = repo.addTrackToPlaylist(playlistId, track)
                if (added) refreshAfterAdding(listOf(track))
                showMessage(if (added) "已添加到歌单" else "已添加，无需重复操作")
            } catch (e: CancellationException) { throw e }
            catch (_: Exception) { showMessage("添加失败，请重试") }
        }
    }

    fun removeTrackFromPlaylist(playlistId: String, track: TrackItem) {
        viewModelScope.launch {
            val (before, removed) = removeSongs(playlistId, listOf(track)) ?: return@launch
            val idx = before.indexOf(track.identityKey)
            val undo = PlaylistRemoveUndo(
                playlistId, removed.single(), idx, before.getOrNull(idx - 1), before.getOrNull(idx + 1),
            )
            _ui.update { it.copy(playlistRemoveUndo = undo) }
            showMessage("已从歌单移除「${track.title}」")
        }
    }

    fun undoPlaylistTrackRemove(undo: PlaylistRemoveUndo) {
        if (!_ui.claimPlaylistUndo(undo)) return
        viewModelScope.launch {
            runCatching {
                repo.undoPlaylistRemoval(undo.playlistId, listOf(undo.removedTrack)) { current ->
                    com.markio520.cloudymusic.model.restoreRemovedTrackOrder(current, undo)
                }
            }.onSuccess {
                refreshPlaylists()
                showMessage("已恢复「${undo.removedTrack.title}」")
            }.onFailure { e ->
                if (e is CancellationException) throw e
                refreshPlaylists()
                showMessage("未能撤销移除，歌单可能已被删除")
            }
        }
    }

    fun dismissPlaylistRemoveUndo(undo: PlaylistRemoveUndo) {
        _ui.claimPlaylistUndo(undo)
    }

    fun moveActivePlaylistTrack(fromIndex: Int, toIndex: Int) {
        val songs = _ui.value.openList ?: return
        if (fromIndex !in songs.indices || toIndex !in songs.indices || fromIndex == toIndex) return
        saveOpenOrder(songs.toMutableList().apply { add(toIndex, removeAt(fromIndex)) })
    }

    /**
     * Makes [songs] the order of the open playlist, or of 我喜欢的音乐; overwrites whatever manual order
     * was saved before. [announce] shows a snackbar with an 撤销 that restores the prior order — the
     * sort panel's「按此顺序保存」wants that; silent internal callers (e.g. a drag in 调整顺序, which is
     * already undoable per-move) do not.
     */
    fun saveOpenOrder(songs: List<TrackItem>, announce: Boolean = false) {
        val playlist = _ui.value.activePlaylist
        val favorites = _ui.value.activeCollection?.id == "virtual_likes"
        if (playlist == null && !favorites) return
        val priorOrder = (if (playlist != null) _ui.value.activePlaylistTracks else _ui.value.favoriteTracks).orEmpty()
        val keys = songs.map { it.identityKey }
        _ui.update {
            if (playlist != null) it.copy(activePlaylistTracks = songs)
            else it.copy(favoriteTracks = songs, activeCollection = it.activeCollection?.copy(tracks = songs))
        }
        refreshJob?.cancel()
        playlistJob?.cancel()
        val previous = reorderJob
        reorderJob = viewModelScope.launch {
            previous?.join()
            try {
                if (playlist != null) repo.reorderPlaylistTracks(playlist.id, keys) else repo.reorderFavorites(keys)
                if (announce) showUndoable("已保存播放顺序") { restoreOrder(playlist?.id, priorOrder) }
            } catch (e: CancellationException) { throw e }
            catch (_: Exception) {
                refreshPlaylists()
                refreshFavorites()
                showMessage("顺序没有保存，请重试")
            }
        }
    }

    /**
     * 撤销 of 「按此顺序保存」 for the list it was made on ([playlistId] null is 我喜欢的音乐), which need not be
     * the one open now. Songs removed since stay removed; songs added since go to the end.
     */
    private fun restoreOrder(playlistId: String?, prior: List<TrackItem>) {
        val open = if (playlistId != null) _ui.value.activePlaylist?.id == playlistId
        else _ui.value.activePlaylist == null && _ui.value.activeCollection?.id == "virtual_likes"
        if (open) {
            val at = prior.withIndex().associate { it.value.identityKey to it.index }
            val current = (if (playlistId != null) _ui.value.activePlaylistTracks else _ui.value.favoriteTracks).orEmpty()
            saveOpenOrder(current.sortedBy { at[it.identityKey] ?: Int.MAX_VALUE })
            return
        }
        val keys = prior.map { it.identityKey }
        val previous = reorderJob
        reorderJob = viewModelScope.launch {
            previous?.join()
            try {
                if (playlistId != null) repo.reorderPlaylistTracks(playlistId, keys) else repo.reorderFavorites(keys)
            } catch (e: CancellationException) { throw e }
            catch (_: Exception) { showMessage("顺序没有保存，请重试") }
            refreshPlaylists()
            refreshFavorites()
        }
    }

    fun setPlaylistSort(sort: PlaylistSort) {
        // Manual order starts from what is on screen.
        val order = if (sort == PlaylistSort.MANUAL && _ui.value.playlistOrder.isEmpty()) _ui.value.playlists.map { it.id } else _ui.value.playlistOrder
        savePlaylistArrangement(sort, order)
    }

    fun movePlaylist(fromIndex: Int, toIndex: Int) {
        val ids = _ui.value.playlists.map { it.id }.toMutableList()
        if (fromIndex !in ids.indices || toIndex !in ids.indices || fromIndex == toIndex) return
        savePlaylistArrangement(PlaylistSort.MANUAL, ids.apply { add(toIndex, removeAt(fromIndex)) })
    }

    private fun savePlaylistArrangement(sort: PlaylistSort, order: List<String>) {
        _ui.update { it.copy(playlistSort = sort, playlistOrder = order, playlists = arrangePlaylists(it.playlists, sort, order)) }
        viewModelScope.launch(preferences) {
            try {
                repo.savePlaylistArrangement(sort, order)
            } catch (e: CancellationException) { throw e }
            catch (_: Exception) {
                val (savedSort, savedOrder) = repo.loadPlaylistArrangement()
                _ui.update {
                    if (it.playlistSort != sort || it.playlistOrder != order) it else it.copy(
                        playlistSort = savedSort, playlistOrder = savedOrder,
                        playlists = arrangePlaylists(it.playlists, savedSort, savedOrder),
                    )
                }
                showMessage("歌单顺序未保存，请检查存储空间")
            }
        }
    }

    // --- Playlist Import ---

    /** Reading a file and matching it again never overlap, and both can be stopped from the page. */
    private fun startImportTask(task: ImportTask, work: suspend () -> Unit) {
        if (_ui.value.importTask != null || _ui.value.importing) return
        _ui.update { it.copy(importTask = task) }
        importJob = viewModelScope.launch {
            try {
                work()
            } catch (e: CancellationException) { throw e }
            catch (_: Exception) {
                showMessage(if (task == ImportTask.READING) "无法读取歌单，请重新选择文件" else "没能重新匹配，请重试")
            } finally {
                _ui.update { it.copy(importTask = null) }
            }
        }
    }

    fun cancelImportTask() {
        importJob?.cancel()
        _ui.update { it.copy(pendingReimportPlaylistId = null) }
    }

    fun previewPlaylistFile(bytes: ByteArray, fileName: String) = startImportTask(ImportTask.READING) {
        val res = repo.previewPlaylistFile(bytes, fileName, playlistFileName(fileName))
        val preview = res.data
        if (res.ok && preview != null) {
            val plan = repo.planImport(preview)
            _ui.update { it.copy(playlistImportPreview = preview, importPlan = plan) }
        } else {
            showMessage(res.error.ifBlank { "无法解析歌单内容" })
        }
    }

    /** Share text or a song list the user pasted. */
    fun previewPlaylistText(text: String) = startImportTask(ImportTask.READING) {
        val res = repo.previewPlaylistText(text)
        val preview = res.data
        if (res.ok && preview != null && preview.entries.isNotEmpty()) {
            val plan = repo.planImport(preview)
            _ui.update { it.copy(playlistImportPreview = preview, importPlan = plan) }
        } else {
            showMessage(pastedImportError(text, res.error))
        }
    }

    fun setPendingReimportPlaylist(playlistId: String?) {
        _ui.update { it.copy(pendingReimportPlaylistId = playlistId) }
    }

    fun confirmPlaylistImport(name: String) {
        val preview = _ui.value.playlistImportPreview
        val plan = _ui.value.importPlan ?: return
        if (plan.tracks.isEmpty() || _ui.value.importing) return
        val reimportPlaylistId = _ui.value.pendingReimportPlaylistId
        _ui.update { it.copy(importing = true) }
        viewModelScope.launch {
            try {
                val existingRecord = reimportPlaylistId?.let { _ui.value.playlistImportRecords[it] }
                if (reimportPlaylistId != null && existingRecord != null) {
                    val rec = plan.importRecord(
                        reimportPlaylistId, preview, existingRecord.sourceName, System.currentTimeMillis(), existingRecord,
                    )
                    val done = repo.reimportPlaylist(existingRecord, plan, rec)
                    _ui.update {
                        it.copy(
                            playlistImportPreview = null,
                            importPlan = null,
                            pendingReimportPlaylistId = null,
                            playlistImportRecords = it.playlistImportRecords + (reimportPlaylistId to done.record),
                        )
                    }
                    refreshPlaylists()
                    val skipped = if (done.skipped > 0) "，移出过的 ${done.skipped} 首没有加回" else ""
                    showMessage("已重新导入并合并歌单（保留手动添加与已锁定曲目），共 ${done.total} 首$skipped")
                    return@launch
                }

                var record: com.markio520.cloudymusic.model.PlaylistImportRecord? = null
                val pl = repo.commitPlaylistImport(name.trim().ifBlank { "导入歌单" }, plan) { created ->
                    plan.importRecord(created.id, preview, created.name, System.currentTimeMillis()).also { record = it }
                }
                _ui.update {
                    it.copy(
                        playlistImportPreview = null,
                        importPlan = null,
                        pendingReimportPlaylistId = null,
                        playlistImportRecords = record?.let { rec -> it.playlistImportRecords + (pl.id to rec) } ?: it.playlistImportRecords,
                    )
                }
                refreshPlaylists()
                showMessage("已生成「${pl.name}」，加入 ${pl.trackCount} 首，跳过重复 ${plan.duplicates} 首，缺标题 ${plan.missing} 条，其中 ${plan.pending} 首待匹配")
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                showMessage("生成失败，未做任何改动，请重试")
            } finally {
                _ui.update { it.copy(importing = false) }
            }
        }
    }

    fun dismissPlaylistImport() {
        _ui.update {
            if (it.importing) it
            else it.copy(playlistImportPreview = null, importPlan = null, pendingReimportPlaylistId = null)
        }
    }

    // --- Search (Local + Declarative Sources) ---

    fun updateLibraryQuery(q: String) {
        _ui.update { it.copy(libraryQuery = q) }
    }

    fun updateSearchQuery(q: String) {
        if (_ui.value.searchQuery == q) return
        searchJob?.cancel()
        _ui.update { it.copy(searchQuery = q, submitted = false, searchError = null, isSearching = false, remoteSearchResults = emptyList(), remoteResultsQuery = null) }
    }

    /** Looks for the same song in the sources that are installed now. */
    fun findElsewhere(track: TrackItem) {
        openSearch()
        setSearchScope(SearchScope.ALL)
        updateSearchQuery(listOf(track.title, track.artist).filter { it.isNotBlank() }.joinToString(" "))
        executeRemoteSearch()
    }

    fun setSearchScope(scope: SearchScope) {
        if (_ui.value.searchScope == scope) return
        searchJob?.cancel()
        // Switching scope away and back (e.g. 在线 -> 本地 -> 在线) restores the online results already
        // fetched for the current words instead of clearing them and forcing another round-trip.
        val keepRemote = _ui.value.searchQuery.trim().let { it.isNotEmpty() && it == _ui.value.remoteResultsQuery }
        _ui.update {
            if (keepRemote) it.copy(searchScope = scope, isSearching = false)
            else it.copy(searchScope = scope, submitted = false, remoteSearchResults = emptyList(), remoteResultsQuery = null, isSearching = false, searchError = null)
        }
    }

    fun removeSearchHistory(term: String) {
        viewModelScope.launch(preferences) {
            val remaining = repo.removeSearchHistory(term)
            _ui.update { it.copy(searchHistory = remaining) }
        }
    }

    fun clearSearchHistory() {
        viewModelScope.launch(preferences) {
            val previous = repo.getSearchHistory()
            repo.clearSearchHistory()
            _ui.update { it.copy(searchHistory = emptyList()) }
            if (previous.isNotEmpty()) showUndoable("已清空搜索记录") {
                viewModelScope.launch(preferences) {
                    // Oldest first; searches made since then stay on top.
                    (repo.getSearchHistory() + previous).asReversed().forEach { repo.addSearchHistory(it) }
                    _ui.update { it.copy(searchHistory = repo.getSearchHistory()) }
                }
            }
        }
    }

    private fun recordSearchQuery(q: String) {
        viewModelScope.launch(preferences) {
            val updated = repo.addSearchHistory(q)
            _ui.update { it.copy(searchHistory = updated) }
        }
    }

    /** Keeps the current words in the history. Called when a result is used, not on every pause in typing. */
    fun rememberSearch() {
        _ui.value.searchQuery.trim().takeIf { it.isNotEmpty() }?.let(::recordSearchQuery)
    }

    fun executeRemoteSearch() {
        val q = _ui.value.searchQuery.trim()
        if (q.isEmpty()) return
        recordSearchQuery(q)
        if (_ui.value.searchScope == SearchScope.LOCAL || _ui.value.sourcePacks.none { it.enabled }) return
        searchJob?.cancel()
        searchJob = viewModelScope.launch {
            _ui.update { it.copy(isSearching = true, submitted = true, remoteSearchResults = emptyList(), remoteResultsQuery = null, searchError = null) }
            val res = repo.searchDeclarativeSources(q)
            if (!isActive || _ui.value.searchQuery.trim() != q) return@launch
            if (res.ok && res.data != null) {
                val mapped = app.proAudio.applyTagOverrides(res.data!!.map { it.toSearchTrack() })
                _ui.update { it.copy(isSearching = false, remoteSearchResults = mapped, remoteResultsQuery = q) }
            } else {
                _ui.update { it.copy(isSearching = false, searchError = res.error, remoteResultsQuery = q) }
            }
        }
    }

    // --- Private Cloud & Family Auth ---

    private fun cloudOwner() = Binding(_ui.value.cloudDevice, repo.cloud.connectionVersion)

    private fun Binding.isCurrent() = matches(_ui.value.cloudDevice, repo.cloud.connectionVersion)

    private fun beginLogin(work: suspend () -> Unit) {
        if (_ui.value.isCloudBusy) return
        cancelPendingLogin()
        _ui.update { it.copy(isCloudBusy = true, loginError = null) }
        viewModelScope.launch {
            try {
                settingsLoaded.join()
                work()
            } finally {
                _ui.update { it.finishCloudChange(repo.cloud.connectionVersion) }
            }
        }
    }

    private fun stopCloudRequests() {
        profileJob?.cancel()
        syncJob?.cancel()
        inviteJob?.cancel()
    }

    private fun connected(device: CloudDevice, pair: PairOutcome? = null) {
        stopCloudRequests()
        _ui.update {
            val clean = it.disconnected()
            val page = if (pair == null) clean else clean.push(AppOverlay.PRIVATE_CLOUD)
            page.copy(
                cloudDevice = device,
                cloudVersion = repo.cloud.connectionVersion,
                firstJoinPrompt = pair?.takeIf { out -> out.firstJoin && out.canSetPassword && !out.hasPassword },
            )
        }
        refreshCloudProfile()
        refreshLibrary()
    }

    fun pairWithCloud(invite: String) {
        if (!isPairingInvite(invite)) {
            showMessage("请输入完整配对链接，或填写服务器地址和配对码")
            return
        }
        beginLogin {
            val res = repo.pairWithCloud(invite)
            if (res.ok && res.data != null) {
                val out = res.data!!
                connected(out.device, out)
                showMessage("私人云配对成功")
            } else if (res.deviceLimit != null) {
                _ui.update {
                    it.push(AppOverlay.PRIVATE_CLOUD).copy(
                        pendingLoginContext = PendingLoginContext(
                            base = "",
                            username = "",
                            password = "",
                            limitMeta = res.deviceLimit,
                        ),
                    )
                }
            } else {
                loginFailed(res.error, "配对失败", "配对失败。请检查地址和配对码，配对码 5 分钟内有效。")
            }
        }
    }

    fun loginWithPassword(base: String, username: String, password: String) {
        val cleanBase = base.trim().trimEnd('/')
        if (cleanBase.isBlank() || username.isBlank() || password.length < 8) {
            showMessage("请填写完整服务器地址、用户名与至少 8 位密码")
            return
        }
        beginLogin {
            val res = repo.loginWithPassword(cleanBase, username.trim(), password)
            when {
                res.ok && res.data != null -> {
                    connected(res.data!!)
                    showMessage("账号登录成功")
                }
                res.deviceLimit != null -> {
                    _ui.update {
                        it.copy(
                            pendingLoginContext = PendingLoginContext(
                                base = cleanBase,
                                username = username.trim(),
                                password = password,
                                limitMeta = res.deviceLimit,
                            ),
                        )
                    }
                }
                res.pendingApproval != null -> {
                    val meta = res.pendingApproval!!
                    _ui.update {
                        it.copy(
                            pendingLoginContext = PendingLoginContext(
                                base = cleanBase,
                                username = username.trim(),
                                // Waiting for approval needs no password.
                                password = "",
                                approvalMeta = meta,
                            ),
                        )
                    }
                    startApprovalPolling(cleanBase, meta)
                }
                else -> loginFailed(res.error, "登录失败", "登录失败。请检查地址、用户名和密码。")
            }
        }
    }

    private fun loginFailed(reason: String, short: String, detail: String) {
        _ui.update { it.copy(loginError = reason.ifBlank { detail }) }
        showMessage(reason.ifBlank { short })
    }

    fun clearLoginError() {
        if (_ui.value.loginError != null) _ui.update { it.copy(loginError = null) }
    }

    private fun startApprovalPolling(base: String, meta: PendingApprovalMeta) {
        approvalPollJob?.cancel()
        val owner = cloudOwner()
        approvalPollJob = viewModelScope.launch {
            val giveUpAt = android.os.SystemClock.elapsedRealtime() + approvalWaitMs(meta.expires, System.currentTimeMillis())
            var failures = 0
            while (isActive) {
                delay(approvalPollDelayMs(failures))
                val res = repo.pollPendingApproval(base, meta.pollToken)
                if (!owner.isCurrent() || _ui.value.pendingLoginContext?.approvalMeta != meta) break
                if (res.code == "credential_error") {
                    showMessage(res.error)
                    _ui.update { it.copy(pendingLoginContext = null) }
                    break
                }
                val outcome = res.data.takeIf { res.ok }
                if (outcome?.status != "approved" && android.os.SystemClock.elapsedRealtime() >= giveUpAt) {
                    _ui.update { it.copy(pendingLoginContext = null) }
                    showMessage("授权请求已过期，请重试")
                    break
                }
                if (outcome == null) {
                    if (++failures == APPROVAL_FAILURES_BEFORE_NOTICE) showMessage("暂时连不上服务器，仍在等待批准")
                    continue
                }
                failures = 0
                when (outcome.status) {
                    "approved" -> {
                        // The poll itself is read-only. Claim the still-visible
                        // request before starting any persistent write.
                        _ui.update { it.copy(isCloudBusy = true, pendingLoginContext = null) }
                        try {
                            val saved = repo.acceptApproval(base, outcome, owner.version)
                            if (saved.ok && saved.data != null) {
                                connected(saved.data!!)
                                showMessage("新设备授权已通过")
                            } else showMessage(saved.error.ifBlank { "未能保存授权，请重新登录" })
                        } finally {
                            _ui.update { it.finishCloudChange(repo.cloud.connectionVersion) }
                        }
                        break
                    }
                    "rejected", "expired" -> {
                        _ui.update { it.copy(pendingLoginContext = null) }
                        showMessage(if (outcome.status == "rejected") "授权请求已被拒绝" else "授权请求已过期，请重试")
                        break
                    }
                }
            }
        }
    }

    fun cancelPendingLogin() {
        if (_ui.value.pendingLoginContext == null) return
        approvalPollJob?.cancel()
        _ui.update { it.copy(pendingLoginContext = null) }
    }

    suspend fun submitQuotaRequest(requestedLimit: Int, reason: String): String? {
        val pending = _ui.value.pendingLoginContext
        return submitCloudChange("已提交设备提额申请，请等待管理员审批") { owner ->
            if (owner.device != null) {
                repo.requestQuotaIncrease(owner, requestedLimit, reason)
            } else if (pending != null && pending.base.isNotBlank()) {
                repo.requestQuotaWithLogin(pending.base, pending.username, pending.password, requestedLimit, reason)
            } else {
                CoreResult<Boolean>(false, error = "请先使用账号密码登录，再提交提额申请")
            }
        }
    }

    fun refreshCloudProfile() {
        val owner = cloudOwner()
        if (owner.device == null) return
        profileJob?.cancel()
        profileJob = viewModelScope.launch {
            val account = repo.fetchAccountProfile(owner)
            if (!owner.isCurrent()) return@launch
            val devices = if (account.code == "unauthorized") null
                else repo.fetchMyDevices(owner)
            if (!owner.isCurrent()) return@launch
            if (account.code == "unauthorized" || devices?.code == "unauthorized") {
                syncJob?.cancel()
                inviteJob?.cancel()
                val cleared = repo.clearCloudDeviceLocal(owner)
                if (cleared.code == "superseded" || _ui.value.cloudDevice != owner.device) return@launch
                _ui.update { it.disconnected().copy(cloudVersion = repo.cloud.connectionVersion) }
                showMessage(if (cleared.ok) "本机授权已失效或被撤销，请重新配对" else cleared.error)
                return@launch
            }
            if (account.code == "credential_error" || devices?.code == "credential_error") {
                _ui.update { it.disconnected() }
                showMessage("无法读取登录信息，请重新登录")
                return@launch
            }
            _ui.update {
                it.copy(
                    accountProfile = account.data ?: it.accountProfile,
                    myDevices = devices?.data ?: it.myDevices,
                )
            }
        }
    }

    fun reloadCloudPreferences() {
        viewModelScope.launch(preferences) {
            _ui.update {
                it.copy(
                    themePreference = repo.getThemePreference().also(app.startTheme::save), accentPreset = repo.getAccentPreset(), accentCustom = repo.getCustomAccent(), sourceFailover = repo.getSourceFailover(),
                    surfaceMaterial = repo.getSurfaceMaterial(), stageStyle = repo.getPlayerStageStyle(),
                    audioQuality = repo.getAudioQualityPreference(), swipeToSkip = repo.getSwipeToSkip(),
                    lyricsPrefs = repo.loadLyricsPrefs(),
                )
            }
        }
        refreshSourcePacks()
    }

    fun syncNow(restart: Boolean = false) {
        val owner = cloudOwner()
        if (owner.device == null || _ui.value.isSyncing || _ui.value.isCloudBusy) return
        syncJob = viewModelScope.launch {
            _ui.update { it.copy(isSyncing = true) }
            val res = try {
                repo.syncWithCloud(restart = restart, owner = owner)
            } finally {
                if (owner.isCurrent()) _ui.update { it.copy(isSyncing = false) }
            }
            if (!owner.isCurrent() || res.code == "superseded") return@launch
            if (res.ok && res.data != null) {
                val sum = res.data!!
                _ui.update { it.copy(lastSyncAt = System.currentTimeMillis(), lastSyncSummary = sum) }
                refreshLibrary()
                refreshCloudProfile()
                showMessage("同步完成：上传 ${sum.pushed} 项，拉取 ${sum.pulled} 项")
            } else {
                if (res.code == "unauthorized") refreshCloudProfile()
                if (res.data?.let { it.pulled > 0 || it.importsChanged } == true) refreshLibrary()
                showMessage(res.error.ifBlank { "同步失败" })
            }
        }
    }

    // The form stays open on failure and renders the returned error next to its fields. When it was closed
    // during the request, the message at the bottom tells the result.
    private suspend fun submitCloudChange(
        success: String,
        refresh: Boolean = false,
        request: suspend (Binding) -> CoreResult<*>,
    ): String? {
        val owner = cloudOwner()
        return viewModelScope.outliveForm({ error: String? -> if (owner.isCurrent()) error?.let(::showMessage) }) {
            val result = withContext(Dispatchers.IO) { request(owner) }
            if (!owner.isCurrent()) return@outliveForm "私人云连接已改变，请重新操作"
            if (result.ok) {
                if (refresh) refreshCloudProfile()
                showMessage(success)
                null
            } else result.error.ifBlank { "未能保存，请稍后重试" }
        }
    }

    suspend fun updateNickname(nickname: String) =
        submitCloudChange("昵称已更新", refresh = true) { repo.updateNickname(it, nickname.trim()) }

    suspend fun setInitialPassword(username: String, password: String, nickname: String) =
        submitCloudChange("已设置个人账号密码", refresh = true) {
            repo.setInitialPassword(it, username.trim(), password, nickname.trim())
        }

    fun dismissFirstJoinPrompt() {
        _ui.update { it.copy(firstJoinPrompt = null) }
    }

    suspend fun changePassword(current: String, next: String) =
        submitCloudChange("密码已修改") { repo.changePassword(it, current, next) }

    suspend fun resetPasswordWithCode(base: String, username: String, code: String, newPassword: String) =
        submitCloudChange("密码已重置，可使用新密码登录") {
            repo.resetPasswordWithCode(base.trim(), username.trim(), code.trim(), newPassword)
        }

    suspend fun renameDevice(hash: String, name: String) =
        submitCloudChange("设备名称已更新", refresh = true) { repo.renameDevice(it, hash, name.trim()) }

    fun removeDevice(hash: String, version: Long) =
        submitDeviceAction(hash, version, approval = false, successMessage = "已移除该设备授权") {
            repo.removeDevice(it, hash)
        }

    fun resolveApproval(approvalId: String, approve: Boolean, version: Long) =
        submitDeviceAction(approvalId, version, approval = true,
            successMessage = if (approve) "已允许该设备接入" else "已拒绝该设备请求",
        ) { repo.resolveDeviceApproval(it, approvalId, approve) }

    private fun submitDeviceAction(
        id: String,
        version: Long,
        approval: Boolean,
        successMessage: String,
        request: suspend (Binding) -> CoreResult<Boolean>,
    ) {
        val owner = cloudOwner()
        if (owner.version != version) return
        val edit = DeviceAction(owner, id, approval)
        if (!edit.begin(_ui)) return
        viewModelScope.launch {
            var success = false
            try {
                val result = request(owner)
                if (!owner.isCurrent()) return@launch
                success = result.ok && result.data == true
                if (success) {
                    showMessage(successMessage)
                    refreshCloudProfile()
                } else showMessage(result.error.ifBlank { "操作未完成，请刷新后重试" })
            } finally {
                edit.finish(_ui, success)
            }
        }
    }

    fun generateDeviceInvite() {
        val owner = cloudOwner()
        if (owner.device == null || inviteJob?.isActive == true) return
        inviteJob = viewModelScope.launch {
            val res = repo.createDeviceInvite(owner)
            if (!owner.isCurrent()) return@launch
            if (res.ok && res.data != null) {
                _ui.update { it.copy(deviceInvite = res.data) }
            } else showMessage(res.error)
        }
    }

    fun dismissDeviceInvite() {
        inviteJob?.cancel()
        _ui.update { it.copy(deviceInvite = null) }
    }

    suspend fun logoutCloud(): String? = viewModelScope.outliveForm({ error: String? -> error?.let(::showMessage) }) {
        if (_ui.value.isCloudBusy) return@outliveForm "正在处理私人云连接，请稍后重试"
        val owner = cloudOwner()
        if (owner.device == null) return@outliveForm null
        stopCloudRequests()
        cancelPendingLogin()
        _ui.update { it.copy(isSyncing = false, isCloudBusy = true) }
        try {
            val result = repo.logoutCloud(owner)
            if (result.code == "superseded" || _ui.value.cloudDevice != owner.device) return@outliveForm null
            if (result.code == "credential_error") result.error.ifBlank { "未能清除本机登录信息" }
            else {
                _ui.update { it.disconnected() }
                showMessage(if (result.ok) "已退出私人云并释放本机设备名额"
                    else "已在本机断开连接，服务器上的设备名额尚未释放")
                null
            }
        } finally {
            _ui.update { it.finishCloudChange(repo.cloud.connectionVersion) }
        }
    }

    fun dismissConflict(id: Long, displayedVersion: Long) {
        val owner = cloudOwner()
        if (owner.version != displayedVersion) return
        viewModelScope.launch {
            _ui.acknowledgeConflict(owner, id, onFailure = {
                if (owner.isCurrent()) showMessage("未能关闭通知，请检查存储空间后重试")
            }) {
                // Serialize with the library's notice read without loading every song again.
                libraryReads.withLock {
                    repo.dismissConflictNotice(id, owner)?.takeIf { owner.isCurrent() }
                }
            }
        }
    }

    // --- Declarative Sources ---

    fun refreshSourcePacks() {
        viewModelScope.launch {
            val packs = repo.getSourcePacks()
            val usable = packs.filter { it.enabled }.flatMapTo(hashSetOf()) { it.sourceIds }
            val lost = _ui.value.sourcePacks.filter { it.enabled }.flatMap { it.sourceIds }.any { it !in usable }
            // A running search or request still asks the source that was just removed.
            if (lost) {
                searchJob?.cancel()
                playback.onSourcesLost()
            } else if (_ui.value.sourcePacks != packs) playback.invalidateResolvedStreams()
            _ui.update {
                it.copy(
                    sourcePacks = packs,
                    sourcesReady = true,
                    isSearching = it.isSearching && !lost,
                    remoteSearchResults = if (lost) it.remoteSearchResults.filter { song -> song.sourceId in usable } else it.remoteSearchResults,
                )
            }
        }
    }

    fun refreshSourceStatus() {
        viewModelScope.launch {
            if (_ui.value.checkingSources) return@launch
            _ui.update { it.copy(checkingSources = true) }
            try {
                val unavailable = repo.unavailableSourcePacks()
                _ui.update { it.copy(unavailableSourcePacks = unavailable) }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                showMessage("音源检查失败，请稍后重试")
            } finally {
                _ui.update { it.copy(checkingSources = false) }
            }
        }
    }

    fun previewSourceUrl(url: String) = previewSource { repo.previewSourceUrl(url.trim()) }

    fun previewSourceContent(content: String) = previewSource { repo.previewSourceContent(content) }

    private fun previewSource(load: suspend () -> CoreResult<SourcePackPreview>) {
        if (_ui.value.isSourceBusy) return
        _ui.update { it.copy(isSourceBusy = true) }
        viewModelScope.launch {
            try {
                val res = load()
                if (res.ok && res.data != null) {
                    _ui.update { it.copy(sourcePreview = res.data) }
                } else showMessage(res.error.ifBlank { "音源包验签失败" })
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                showMessage("无法验证音源包，请稍后重试")
            } finally {
                _ui.update { it.copy(isSourceBusy = false) }
            }
        }
    }

    fun confirmInstallSourcePack() {
        val preview = _ui.value.sourcePreview ?: return
        if (_ui.value.isSourceBusy) return
        _ui.update { it.copy(isSourceBusy = true) }
        viewModelScope.launch {
            try {
                repo.installSourcePack(preview)
                _ui.update { it.copy(sourcePreview = null) }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                showMessage("音源包安装失败，请稍后重试")
                return@launch
            } finally {
                _ui.update { it.copy(isSourceBusy = false) }
            }
            refreshSourcePacks()
            showMessage("已安装音源「${preview.id}」")
        }
    }

    fun dismissSourcePreview() {
        _ui.update { it.copy(sourcePreview = null) }
    }

    fun toggleSourcePack(id: String, enabled: Boolean) {
        viewModelScope.launch {
            repo.setSourcePackEnabled(id, enabled)
            refreshSourcePacks()
        }
    }

    fun deleteSourcePack(id: String) {
        viewModelScope.launch {
            repo.deleteSourcePack(id)
            refreshSourcePacks()
            showMessage("已卸载音源包")
        }
    }

    override fun onCleared() {
        audioChanges?.let { runCatching { app.contentResolver.unregisterContentObserver(it) } }
        downloadManager.setOnLocalLibraryChangedListener(null)
        approvalPollJob?.cancel()
        super.onCleared()
    }

    // =========================================================================
    // Round 2 Extended Operations (P01-P05, Q01-Q04, D01-D05, L01-L05, B01-B05, E01-E03, S01)
    // =========================================================================

    fun refreshExtendedMetadata() = refreshRecents()

    // --- Q01-Q04 Queue Operations ---

    fun appendToQueue(tracks: List<TrackItem>) {
        playback.appendToQueue(tracks) { showMessage(it) }
    }

    fun moveQueueItem(from: Int, to: Int) {
        playback.moveQueueItem(from, to)
    }

    fun clearQueueWithUndo() {
        _ui.update { it.copy(isPlayerExpanded = false) }
        playback.clearQueueWithUndo {}
    }

    fun undoLastQueueChange() {
        playback.undoLastQueueChange { showMessage(it) }
    }

    fun clearOtherQueueTracks() {
        playback.clearOtherTracks { }
    }

    fun clearPlayedQueueTracks() {
        playback.clearPlayedTracks { }
    }

    fun removeQueueRows(rows: Set<Int>) = playback.removeFromQueue(rows)

    fun saveQueueAsPlaylist(name: String) {
        saveTracksAsPlaylist(name, playbackState.value.queue)
    }

    fun saveTracksAsPlaylist(name: String, queue: List<TrackItem>) {
        if (queue.isEmpty()) {
            showMessage("没有可保存的歌曲")
            return
        }
        createOnce {
            val pl = repo.createPopulatedPlaylist(name.trim().ifBlank { "我的队列" }, queue)
            refreshAfterAdding(queue)
            showMessage("已保存为歌单「${pl.name}」（共 ${pl.trackCount} 首）")
        }
    }

    // --- D01-D05 Download Operations ---

    fun downloadTrack(track: TrackItem) {
        viewModelScope.launch {
            val res = downloadManager.enqueueTrack(track)
            showMessage(res.message)
        }
    }

    fun downloadTracks(tracks: List<TrackItem>) {
        if (tracks.isEmpty()) return
        viewModelScope.launch {
            val summary = downloadManager.enqueueTracks(tracks)
            showMessage(summary.toUserMessage())
        }
    }

    /**
     * Same as [downloadTracks], but still starts right away without a confirm dialog and instead offers
     * an 撤销 on the toast that cancels whatever of this batch is still queued or downloading (歌单详情's
     * 下载全部).
     */
    fun downloadAllUndoable(tracks: List<TrackItem>) {
        if (tracks.isEmpty()) return
        viewModelScope.launch {
            val summary = downloadManager.enqueueTracks(tracks)
            // Only what this tap added: songs that were already downloading or paused are not its to cancel.
            val added = summary.enqueuedIds
            if (summary.enqueuedCount > 0) {
                showUndoable(summary.toUserMessage()) {
                    val ids = downloadManager.tasks.value.filter { it.id in added && it.isActive }.map { it.id }
                    if (ids.isNotEmpty()) downloadManager.cancelTasks(ids)
                }
            } else {
                showMessage(summary.toUserMessage())
            }
        }
    }

    fun setDownloadFolderTree(uri: Uri) {
        val label = uri.lastPathSegment?.substringAfterLast(':')?.ifBlank { "自定义目录" } ?: "自定义目录"
        downloadManager.setDownloadTreeUri(uri, label)
    }

    // --- L02-L05 Local Library Management ---

    fun updateCategorySortFilter(categoryKey: String, prefs: com.markio520.cloudymusic.data.local.CategorySortFilterPrefs) {
        viewModelScope.launch(preferences) {
            com.markio520.cloudymusic.data.local.LibraryManager.saveCategorySortFilter(repo.db, categoryKey, prefs)
        }
        _ui.update { it.copy(categorySortFilter = it.categorySortFilter + (categoryKey to prefs)) }
    }

    fun addScanFolder(uri: Uri) {
        viewModelScope.launch {
            val displayName = uri.lastPathSegment?.substringAfterLast(':')?.ifBlank { "已选文件夹" } ?: "已选文件夹"
            val folders = withContext(preferences) {
                try {
                    app.contentResolver.takePersistableUriPermission(uri, android.content.Intent.FLAG_GRANT_READ_URI_PERMISSION)
                } catch (_: SecurityException) {
                    return@withContext null
                } catch (_: IllegalArgumentException) {
                    return@withContext null
                }
                val store = repo.db.asKeyValueStore()
                val known = LibraryManager.loadScanConfig(store).folders.firstOrNull { it.uri == uri.toString() }
                LibraryManager.addOrUpdateScanFolder(
                    store,
                    known?.copy(displayName = displayName, permissionValid = true)
                        ?: com.markio520.cloudymusic.data.local.ScanFolderEntry(uri.toString(), displayName),
                )
            } ?: return@launch showMessage("未能保留读取权限，请重新选择音乐文件夹")
            _ui.update { it.copy(scanConfig = it.scanConfig.copy(folders = folders)) }
            if (folders.any { it.uri == uri.toString() && it.enabled }) scans.request(incremental = true)
            else showMessage("已恢复读取权限，文件夹仍处于停用状态")
        }
    }

    fun toggleScanFolder(uri: String, enabled: Boolean) {
        viewModelScope.launch(preferences) {
            val next = com.markio520.cloudymusic.data.local.LibraryManager.toggleScanFolderEnabled(
                repo.db.asKeyValueStore(), uri, enabled,
            )
            _ui.update { it.copy(scanConfig = it.scanConfig.copy(folders = next)) }
        }
    }

    fun removeScanFolder(uri: String) {
        viewModelScope.launch {
            // A running scan may just be reading this folder.
            val interrupted = scans.isRunning
            scans.stop()
            val name = _ui.value.scanConfig.folders.firstOrNull { it.uri == uri }?.displayName.orEmpty()
            val (folders, removed) = withContext(preferences) { repo.removeScanFolder(uri) }
            _ui.update { it.copy(scanConfig = it.scanConfig.copy(folders = folders)) }
            refreshLibrary()
            releaseUnusedGrants()
            playback.onTracksRemoved(removed)
            showMessage(if (removed.isNotEmpty()) "已移除「$name」和其中 ${removed.size} 首歌" else "已移除「$name」")
            if (interrupted) scans.request(incremental = true)
        }
    }

    private suspend fun releaseUnusedGrants() = withContext(Dispatchers.IO) {
        runCatching { UriGrants.releaseUnused(app, repo.db, app.proAudio.tagOverrides.value.values.map { it.customCoverUri }) }
    }

    fun addExcludedFolders(paths: Collection<String>) {
        if (paths.all { it.isBlank() }) return
        viewModelScope.launch(preferences) {
            val store = repo.db.asKeyValueStore()
            paths.forEach { LibraryManager.addExcludedFolder(store, it) }
            val next = LibraryManager.loadScanConfig(store).excludedFolders
            _ui.update { it.copy(scanConfig = it.scanConfig.copy(excludedFolders = next)) }
            withContext(Dispatchers.Main) { scans.requestSoon() }
        }
    }

    fun removeExcludedFolder(path: String) {
        viewModelScope.launch(preferences) {
            val next = com.markio520.cloudymusic.data.local.LibraryManager.removeExcludedFolder(
                repo.db.asKeyValueStore(), path,
            )
            _ui.update { it.copy(scanConfig = it.scanConfig.copy(excludedFolders = next)) }
            withContext(Dispatchers.Main) { scans.requestSoon() }
        }
    }

    fun setMinScanDurationSec(sec: Int) {
        viewModelScope.launch(preferences) {
            val clamped = sec.coerceIn(0, 600)
            com.markio520.cloudymusic.data.local.LibraryManager.saveMinDurationSec(repo.db, clamped)
            _ui.update { it.copy(scanConfig = it.scanConfig.copy(minDurationSec = clamped)) }
            withContext(Dispatchers.Main) { scans.requestSoon() }
        }
    }

    fun setMinScanFileSizeKb(kb: Int) {
        viewModelScope.launch(preferences) {
            val size = kb.coerceAtLeast(0)
            LibraryManager.saveMinFileSizeKb(repo.db.asKeyValueStore(), size)
            _ui.update { it.copy(scanConfig = it.scanConfig.copy(minFileSizeKb = size)) }
            withContext(Dispatchers.Main) { scans.requestSoon() }
        }
    }

    private val scans = ScanQueue(viewModelScope) { incremental ->
        _ui.update { it.copy(isScanningLocal = true, scanProgress = null) }
        try {
            val result = repo.rescanManagedFolders(incremental) { progress ->
                _ui.update { it.copy(scanProgress = progress) }
                // What the system library knows can be played while the files are still being read.
                if (progress.done == 0 && progress.total > 0) refreshLibrary()
            }
            _ui.update { it.copy(scanConfig = result.config, mediaStoreExtra = result.extra) }
            mediaStoreRead = true
            playback.onTracksRemoved(result.removedKeys)
            showMessage(scanMessage(result))
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            showMessage("扫描没有完成，请稍后重试")
        } finally {
            _ui.update { it.copy(isScanningLocal = false, scanProgress = null) }
            refreshLibrary()
        }
    }

    // Coalesce bulk inserts/deletes with pending rule changes. Never start a first scan
    // or launch a permission prompt in response to a background provider notification.
    private val audioChanges = com.markio520.cloudymusic.data.local.observeExternalAudio(app.contentResolver) {
        if (_ui.value.scanConfig.lastStats != null &&
            com.markio520.cloudymusic.data.local.LocalAudioScanner.hasAudioPermission(app)) {
            scans.requestSoon()
        }
    }

    fun rescanManagedFolders(incremental: Boolean) = scans.request(incremental)

    fun stopScan() = scans.stop()

    fun removeTracksFromLibrary(keys: Collection<String>) {
        if (keys.isEmpty()) return
        viewModelScope.launch {
            val removed = try {
                repo.takeFromLibrary(keys)
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                showMessage("未能移出曲库，请稍后重试")
                return@launch
            }
            if (removed.isEmpty()) {
                showMessage("所选歌曲已不在曲库中")
                return@launch
            }
            playback.onTracksRemoved(removed.mapTo(hashSetOf()) { it.identityKey })
            refreshLibrary()
            showUndoable("已移出曲库 ${removed.size} 首，文件还在") { restoreLibraryTracks(removed) }
        }
    }

    private fun restoreLibraryTracks(removed: List<TrackItem>) {
        viewModelScope.launch {
            try {
                repo.restoreToLibrary(removed)
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                showAction("未能放回曲库，请检查存储空间", "重试") { restoreLibraryTracks(removed) }
                return@launch
            }
            refreshLibrary()
            showMessage("已放回曲库")
        }
    }

    // --- B01-B05 Batch, Playlist Meta, Import Manage, Recent Plays ---

    fun batchToggleFavorite(tracks: List<TrackItem>, liked: Boolean) {
        if (tracks.isEmpty()) return
        viewModelScope.launch {
            val changed = try {
                repo.setFavoriteBatch(tracks, liked)
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                showMessage("未能更新喜欢的歌曲，请重试")
                return@launch
            }
            refreshFavorites()
            showMessage(if (liked) "已喜欢 $changed 首" else "已取消喜欢 $changed 首")
        }
    }

    fun batchSmartToggleFavorite(tracks: List<TrackItem>) {
        if (tracks.isEmpty()) return
        val favKeys = _ui.value.favoriteKeys
        val allFavorited = tracks.all { it.identityKey in favKeys }
        batchToggleFavorite(tracks, liked = !allFavorited)
    }

    fun batchAddToPlaylist(playlistId: String, tracks: List<TrackItem>, onAdded: () -> Unit = {}) {
        if (tracks.isEmpty()) return
        viewModelScope.launch {
            val (added, existing) = try {
                repo.addTracksToPlaylist(playlistId, tracks)
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                refreshPlaylists()
                showMessage("未能添加歌曲，请检查目标歌单和存储空间后重试")
                return@launch
            }
            onAdded()
            refreshAfterAdding(tracks)
            val msg = if (existing > 0) "已添加 $added 首，跳过已存在 $existing 首" else "已添加 $added 首到歌单"
            showMessage(msg)
        }
    }

    private suspend fun removeSongs(playlistId: String, tracks: List<TrackItem>) = try {
        val change = repo.removeTracksFromPlaylist(playlistId, tracks)
        refreshPlaylists()
        if (change.removed.isEmpty()) showMessage("所选歌曲已不在歌单中")
        change.takeIf { it.removed.isNotEmpty() }
    } catch (e: CancellationException) {
        throw e
    } catch (_: Exception) {
        showMessage("未能移除歌曲，请检查存储空间后重试")
        null
    }

    fun batchRemoveFromPlaylist(playlistId: String, tracks: List<TrackItem>) {
        if (tracks.isEmpty()) return
        viewModelScope.launch {
            val (before, removed) = removeSongs(playlistId, tracks) ?: return@launch
            showUndoable("已从歌单移除 ${removed.size} 首") { undoBatchRemove(playlistId, removed, before) }
        }
    }

    private fun undoBatchRemove(playlistId: String, tracks: List<TrackItem>, before: List<String>) {
        viewModelScope.launch {
            runCatching {
                repo.undoPlaylistRemoval(playlistId, tracks) { current ->
                    com.markio520.cloudymusic.model.restoreRemovedOrder(current, before, tracks.map { it.identityKey })
                }
            }.onSuccess {
                refreshPlaylists()
                showMessage("已恢复 ${tracks.size} 首")
            }.onFailure { e ->
                if (e is CancellationException) throw e
                refreshPlaylists()
                showMessage("未能撤销移除，歌单可能已被删除")
            }
        }
    }

    fun updatePlaylistMeta(playlistId: String, description: String? = null, pinned: Boolean? = null) =
        changePlaylistMeta(playlistId) { current ->
            current.copy(
                description = description ?: current.description,
                pinned = pinned ?: current.pinned,
                pinnedAt = if (pinned == true && !current.pinned) System.currentTimeMillis()
                else if (pinned == false) 0L else current.pinnedAt,
            )
        }

    private fun changePlaylistMeta(
        playlistId: String,
        change: (com.markio520.cloudymusic.model.PlaylistExtraMeta) -> com.markio520.cloudymusic.model.PlaylistExtraMeta,
    ) {
        viewModelScope.launch(preferences) {
            val current = _ui.value.playlistExtraMeta[playlistId]
                ?: com.markio520.cloudymusic.model.PlaylistExtraMeta(playlistId)
            repo.savePlaylistExtraMeta(change(current))
            libraryReads.withLock { readPlaylists() }
        }
    }

    /** Keeps its own copy of the picture, so the original may move or go. */
    fun setPlaylistCover(playlistId: String, uri: Uri) {
        viewModelScope.launch {
            val cover = withContext(Dispatchers.IO) { runCatching { PlaylistCovers.save(app, playlistId, uri) }.getOrNull() }
                ?: return@launch showMessage("这张图片打不开，请换一张")
            changePlaylistMeta(playlistId) { it.copy(customCoverUri = cover) }
            showMessage("已更新歌单封面")
        }
    }

    fun resetPlaylistCover(playlistId: String) {
        changePlaylistMeta(playlistId) { it.copy(customCoverUri = "") }
        viewModelScope.launch(Dispatchers.IO) { PlaylistCovers.delete(app, playlistId) }
        showMessage("已恢复默认封面")
    }

    fun duplicatePlaylist(sourceId: String, newName: String) {
        viewModelScope.launch {
            val pl = repo.duplicatePlaylist(sourceId, newName)
            refreshPlaylists()
            showMessage("已复制歌单「${pl.name}」（共 ${pl.trackCount} 首）")
        }
    }

    fun mergePlaylists(sourceId: String, targetId: String) = transfer(sourceId, targetId, null)

    private fun transfer(sourceId: String, targetId: String, move: List<TrackItem>?) {
        if (sourceId == targetId || move?.isEmpty() == true) return
        viewModelScope.launch {
            val added = try {
                repo.transferPlaylist(sourceId, targetId, move)
            } catch (cancel: CancellationException) {
                throw cancel
            } catch (_: Exception) {
                return@launch showMessage("歌单操作失败，已保留原歌单")
            }
            refreshPlaylists()
            when {
                added == null -> showMessage("歌单内容已变化，请重新选择")
                move == null -> showMessage("已合并 $added 首歌曲到目标歌单")
                else -> showMessage("已移动 ${move.size} 首歌曲（目标新增 $added 首）")
            }
        }
    }

    fun deduplicatePlaylist(playlistId: String) {
        viewModelScope.launch {
            val tracks = repo.getPlaylistTracks(playlistId)
            val result = com.markio520.cloudymusic.model.deduplicateTracks(tracks)
            if (result.removed.isEmpty()) {
                showMessage("歌单内没有重复歌曲")
                return@launch
            }
            val (before, removed) = removeSongs(playlistId, result.removed) ?: return@launch
            showUndoable("已清理 ${removed.size} 首重复歌曲") { undoBatchRemove(playlistId, removed, before) }
        }
    }

    fun moveTracksToOtherPlaylist(sourcePlaylistId: String, targetPlaylistId: String, tracks: List<TrackItem>) {
        transfer(sourcePlaylistId, targetPlaylistId, tracks)
    }

    fun replaceImportMatch(playlistId: String, itemId: String, replacement: TrackItem) {
        viewModelScope.launch {
            val rec = _ui.value.playlistImportRecords[playlistId] ?: return@launch
            val old = rec.items.firstOrNull { it.id == itemId } ?: return@launch
            val next = rec.copy(
                items = rec.items.map { if (it.id == itemId) it.matchedTo(replacement, locked = true) else it },
            ).recalculateCounts()
            try {
                repo.replaceImportedSongs(next, listOf(old.songKey to replacement))
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                // Another device may have deleted the playlist, or the storage is full.
                showMessage("没能保存匹配，请重试")
                return@launch
            }
            _ui.update { it.copy(playlistImportRecords = it.playlistImportRecords + (playlistId to next)) }
            refreshPlaylists()
            showMessage("已匹配并锁定「${replacement.title}」")
        }
    }

    fun toggleImportLock(playlistId: String, itemId: String) {
        viewModelScope.launch(preferences) {
            val rec = _ui.value.playlistImportRecords[playlistId] ?: return@launch
            val nextItems = rec.items.map { if (it.id == itemId) it.copy(locked = !it.locked) else it }
            val nextRec = rec.copy(items = nextItems)
            repo.savePlaylistImportRecord(nextRec)
            _ui.update { it.copy(playlistImportRecords = it.playlistImportRecords + (playlistId to nextRec)) }
        }
    }

    suspend fun importCandidates(item: com.markio520.cloudymusic.model.ImportTrackRecord): List<TrackItem> = try {
        repo.matchCandidates(item)
    } catch (e: CancellationException) {
        throw e
    } catch (_: Exception) {
        emptyList()
    }

    suspend fun onlineImportCandidates(query: String): List<TrackItem> =
        if (_ui.value.canMatchOnline) repo.searchImportSources(query) else emptyList()

    fun rematchPendingImportItems(playlistId: String, online: Boolean = false) = startImportTask(ImportTask.MATCHING) {
        val rec = _ui.value.playlistImportRecords[playlistId] ?: return@startImportTask
        val (found, similar) = repo.matchPending(rec, if (online) ::onlineImportCandidates else null)
        if (found.isEmpty()) return@startImportTask showMessage(
            if (similar > 0) "$similar 条有相近的歌，请逐条选择"
            else if (online) "未找到新的可匹配歌曲" else "未找到新的可匹配本地歌曲",
        )
        withContext(kotlinx.coroutines.NonCancellable) {
            // A row may have been locked or matched by hand while the search ran.
            val latest = _ui.value.playlistImportRecords[playlistId] ?: return@withContext
            val swaps = mutableListOf<Pair<String?, TrackItem>>()
            val next = latest.copy(
                items = latest.items.map { item ->
                    val song = found[item.id].takeIf { item.status == com.markio520.cloudymusic.model.ImportTrackStatus.PENDING && !item.locked }
                        ?: return@map item
                    swaps += item.songKey to song
                    item.matchedTo(song)
                },
            ).recalculateCounts()
            repo.replaceImportedSongs(next, swaps)
            _ui.update { it.copy(playlistImportRecords = it.playlistImportRecords + (playlistId to next)) }
            refreshPlaylists()
            showMessage("重新匹配成功 ${swaps.size} 首" + if (similar > 0) "，$similar 条有相近的歌，请逐条选择" else "")
        }
    }

    private fun changeRecents(failure: String, change: suspend () -> String?) {
        viewModelScope.launch {
            recentChanges.withLock {
                val result = try {
                    change() ?: return@withLock
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Exception) {
                    showMessage(failure)
                    return@withLock
                }
                refreshRecents()
                showMessage(result)
            }
        }
    }

    fun deleteRecentPlay(identityKey: String) = batchDeleteRecentPlays(listOf(identityKey))

    fun batchDeleteRecentPlays(keys: Collection<String>) {
        if (keys.isEmpty()) return
        changeRecents("未能移除播放记录，请重试") {
            val count = repo.deleteRecentPlays(keys)
            if (count == 0) "播放记录已不在列表中" else "已移除 $count 条播放记录"
        }
    }

    fun batchPlayNext(tracks: List<TrackItem>) {
        if (tracks.isEmpty()) return
        playback.insertAllNext(tracks, ::showMessage)
    }

    fun clearAllRecentPlays() {
        changeRecents("未能清空最近播放，请重试") {
            val undo = repo.clearRecentPlays()
            if (undo.clearedItems.isEmpty()) return@changeRecents "最近播放已为空"
            _ui.update { it.copy(recentClearUndo = undo) }
            "已清空 ${undo.clearedItems.size} 条最近播放记录"
        }
    }

    fun undoClearRecentPlays(undo: com.markio520.cloudymusic.model.RecentClearUndo<String>) {
        changeRecents("未能恢复最近播放，请重试") {
            if (_ui.value.recentClearUndo !== undo) return@changeRecents null
            repo.restoreRecentPlays(undo)
            dismissRecentClearUndo(undo)
            "已恢复最近播放记录"
        }
    }

    fun dismissRecentClearUndo(undo: com.markio520.cloudymusic.model.RecentClearUndo<String>) {
        _ui.update { if (it.recentClearUndo === undo) it.copy(recentClearUndo = null) else it }
    }

    // --- E01 Lyrics Management ---

    fun adjustTrackLyricOffset(identityKey: String, deltaMs: Long) {
        val next = _ui.value.lyricsPrefs.adjustOffset(identityKey, deltaMs)
        persistLyricsPrefs(next)
    }

    fun setLyricsCentered(centered: Boolean) {
        persistLyricsPrefs(_ui.value.lyricsPrefs.copy(centered = centered))
    }

    fun setLyricFontScale(scale: Float) {
        persistLyricsPrefs(_ui.value.lyricsPrefs.withFontScale(scale))
    }

    fun setLyricDisplayMode(mode: com.markio520.cloudymusic.model.LyricDisplayMode) {
        persistLyricsPrefs(_ui.value.lyricsPrefs.withDisplayMode(mode))
    }

    fun setKaraokeStyle(style: com.markio520.cloudymusic.model.KaraokeStyle) {
        persistLyricsPrefs(_ui.value.lyricsPrefs.withKaraokeStyle(style))
    }

    fun bindLocalLyricsFile(identityKey: String, uri: Uri) {
        viewModelScope.launch {
            // After the process was recreated this can arrive before the saved preferences are read.
            settingsLoaded.join()
            val content = withContext(Dispatchers.IO) {
                runCatching {
                    app.contentResolver.openInputStream(uri)?.use { it.readDocumentText(LYRICS_LIMIT) }
                }.getOrNull().orEmpty()
            }
            if (content.isBlank()) {
                showMessage("歌词不可读或超过 2 MB")
                return@launch
            }
            val target = playback.state.value.queue.firstOrNull { it.identityKey == identityKey }
            if (target != null) withContext(Dispatchers.IO) { repo.db.storeTrackLyrics(target, content) }
            else repo.updateTrackLyrics(identityKey, content)
            withContext(Dispatchers.IO) { repo.setPickedLyrics(identityKey, "") }
            persistLyricsPrefs(_ui.value.lyricsPrefs.bindLocalLyrics(identityKey, uri.toString()))
            playback.reloadCurrentLyrics()
            refreshLibrary()
            showMessage("已绑定本地歌词并即时生效")
        }
    }

    fun unbindLocalLyrics(track: TrackItem) {
        viewModelScope.launch {
            repo.updateTrackLyrics(track.identityKey, "")
            withContext(Dispatchers.IO) { repo.setPickedLyrics(track.identityKey, "") }
            persistLyricsPrefs(_ui.value.lyricsPrefs.unbindLocalLyrics(track.identityKey))
            playback.reloadCurrentLyrics()
            refreshLibrary()
            showMessage("已解除本地歌词绑定")
        }
    }

    fun refetchTrackLyrics(track: TrackItem) {
        viewModelScope.launch {
            if (track.rawSourceJson.isBlank()) {
                showMessage("本地歌曲请通过「绑定本地歌词」选择 .lrc 文件")
                return@launch
            }
            val lrc = repo.fetchDeclarativeLyrics(track).orEmpty()
            if (lrc.isNotBlank()) {
                withContext(Dispatchers.IO) { repo.db.storeTrackLyrics(track, lrc) }
                withContext(Dispatchers.IO) { repo.setPickedLyrics(track.identityKey, "") }
                playback.reloadCurrentLyrics()
                refreshLibrary()
                showMessage("已重新获取并保存歌词")
            } else {
                showMessage("未从已启用音源找到可用歌词")
            }
        }
    }

    fun updateLyricsPrefs(change: (com.markio520.cloudymusic.model.LyricsUserPrefs) -> com.markio520.cloudymusic.model.LyricsUserPrefs) {
        persistLyricsPrefs(change(_ui.value.lyricsPrefs))
    }

    suspend fun lyricVersions(track: TrackItem, query: String): List<com.markio520.cloudymusic.data.LyricVersion> =
        com.markio520.cloudymusic.data.findLyricVersions(app, repo, track, audioFileOf(track), query)

    suspend fun pickedLyrics(identityKey: String): String = withContext(Dispatchers.IO) { repo.pickedLyrics(identityKey) }

    /** Shows [text] for [track] from now on; blank goes back to what the song itself has. */
    fun pickLyrics(track: TrackItem, text: String) {
        viewModelScope.launch {
            withContext(Dispatchers.IO) {
                if (!track.isLocal && repo.db.getTrack(track.identityKey) == null) repo.db.upsertTracks(listOf(track))
                repo.setPickedLyrics(track.identityKey, text)
            }
            if (playback.state.value.currentTrack?.identityKey != track.identityKey) return@launch
            if (text.isBlank()) playback.restoreCurrentLyrics() else playback.reloadCurrentLyrics()
            showMessage(if (text.isBlank()) "已恢复默认歌词" else "已换用这个歌词版本")
        }
    }

    /** The file on this phone that holds [track]: its own, or the downloaded one. Null when there is none. */
    suspend fun audioFileOf(track: TrackItem): String? = downloadManager.downloadedFile(track.identityKey)
        ?: track.uri.takeIf { com.markio520.cloudymusic.system.SystemShareAndShortcuts.canShareAudioFile(track) }

    fun shareAudioFile(track: TrackItem) {
        viewModelScope.launch {
            val file = audioFileOf(track)
            val shared = file != null &&
                com.markio520.cloudymusic.system.SystemShareAndShortcuts.shareAudioFile(app, track.copy(uri = file)).isSuccess
            if (!shared) showMessage("无法分享这首歌的文件")
        }
    }

    fun setRingtone(track: TrackItem, kind: com.markio520.cloudymusic.system.RingtoneKind) {
        if (android.os.Build.VERSION.SDK_INT < android.os.Build.VERSION_CODES.Q) return
        viewModelScope.launch {
            val file = audioFileOf(track)
            val done = file != null && withContext(Dispatchers.IO) {
                com.markio520.cloudymusic.system.Ringtones.set(app, file, track.title, track.artist, kind)
            }.isSuccess
            showMessage(if (done) "已设为${kind.label}" else "设置${kind.label}失败")
        }
    }

    private fun persistLyricsPrefs(next: com.markio520.cloudymusic.model.LyricsUserPrefs) {
        _ui.update { it.copy(lyricsPrefs = next) }
        viewModelScope.launch(preferences) { repo.saveLyricsPrefs(next) }
    }

    /** Plays songs another app handed over and shows the player. */
    fun playExternal(tracks: List<TrackItem>) {
        playTracksFrom(tracks, 0, "local")
        _ui.update { it.copy(isPlayerExpanded = true) }
    }
}
