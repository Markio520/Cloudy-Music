package com.markio520.cloudymusic.ui

import android.app.Application
import android.net.Uri
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.core.AccountProfile
import com.markio520.cloudymusic.core.AuthorizedDevice
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.core.DeviceLimitMeta
import com.markio520.cloudymusic.core.DevicePairingInvite
import com.markio520.cloudymusic.core.PairOutcome
import com.markio520.cloudymusic.core.PendingApprovalMeta
import com.markio520.cloudymusic.core.PlaylistImportPreview
import com.markio520.cloudymusic.core.SourcePackPreview
import com.markio520.cloudymusic.data.SyncSummary
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.model.InstalledSourcePack
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.SearchScope
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.SyncConflictNotice
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

enum class MainTab { DISCOVER, MINE }

enum class DiscoverSubPage { DISCOVER, LIBRARY }

enum class AppOverlay { NONE, SEARCH, PLAYLIST_DETAIL, SETTINGS, PRIVATE_CLOUD, SOURCES }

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
)

data class MainUiState(
    val selectedTab: MainTab = MainTab.DISCOVER,
    val discoverSubPage: DiscoverSubPage = DiscoverSubPage.DISCOVER,
    val activeOverlay: AppOverlay = AppOverlay.NONE,
    val themePreference: ThemePreference = ThemePreference.SYSTEM,
    val accentPreset: AccentPreset = AccentPreset.CLASSIC_RED,
    val surfaceMaterial: SurfaceMaterial = SurfaceMaterial.LIQUID,
    val stageStyle: PlayerStageStyle = PlayerStageStyle.SCENE,
    val audioQuality: AudioQualityPreference = AudioQualityPreference.LOSSLESS_FIRST,
    val swipeDownNextTrack: Boolean = true,
    val isPlayerExpanded: Boolean = false,
    val isScanningLocal: Boolean = false,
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
    val searchError: String? = null,
    // Private Cloud
    val cloudDevice: CloudDevice? = null,
    val accountProfile: AccountProfile? = null,
    val myDevices: List<AuthorizedDevice> = emptyList(),
    val isSyncing: Boolean = false,
    val isCloudBusy: Boolean = false,
    val lastSyncAt: Long = 0L,
    val lastSyncSummary: SyncSummary? = null,
    val syncConflicts: List<SyncConflictNotice> = emptyList(),
    val deviceInvite: DevicePairingInvite? = null,
    val firstJoinPrompt: PairOutcome? = null,
    val pendingLoginContext: PendingLoginContext? = null,
    // Declarative Sources
    val sourcePacks: List<InstalledSourcePack> = emptyList(),
    val sourcePreview: SourcePackPreview? = null,
    val isSourceBusy: Boolean = false,
    // Playlist Import
    val playlistImportPreview: PlaylistImportPreview? = null,
    // Toast / Banner feedback
    val snackbarMessage: String? = null,
)

class MainViewModel(application: Application) : AndroidViewModel(application) {

    private val app = application as CloudyApp
    private val repo = app.repository
    val playback = app.playback

    val playbackState: StateFlow<PlaybackUiState> = playback.state

    private val _ui = MutableStateFlow(MainUiState())
    val ui: StateFlow<MainUiState> = _ui.asStateFlow()

    private var approvalPollJob: Job? = null

    init {
        playback.connect()
        viewModelScope.launch {
            val savedDevice = repo.loadSavedCloudDevice()
            _ui.update {
                it.copy(
                    themePreference = repo.getThemePreference(),
                    accentPreset = repo.getAccentPreset(),
                    surfaceMaterial = repo.getSurfaceMaterial(),
                    stageStyle = repo.getPlayerStageStyle(),
                    audioQuality = repo.getAudioQualityPreference(),
                    swipeDownNextTrack = repo.getSwipeDownNextTrack(),
                    searchHistory = repo.getSearchHistory(),
                    cloudDevice = savedDevice,
                    lastSyncAt = repo.getLastSyncTimestamp(),
                )
            }
            refreshLibrary()
            refreshSourcePacks()
            if (savedDevice != null) {
                refreshCloudProfile()
            }
        }
    }

    // --- Navigation ---

    fun selectTab(tab: MainTab) {
        _ui.update { it.copy(selectedTab = tab, activeOverlay = AppOverlay.NONE) }
    }

    fun selectDiscoverSubPage(page: DiscoverSubPage) {
        _ui.update {
            it.copy(
                selectedTab = MainTab.DISCOVER,
                discoverSubPage = page,
                activeOverlay = AppOverlay.NONE,
            )
        }
    }

    fun openOverlay(overlay: AppOverlay) {
        _ui.update { it.copy(activeOverlay = overlay) }
    }

    fun closeOverlay() {
        _ui.update {
            it.copy(
                activeOverlay = AppOverlay.NONE,
                activePlaylist = null,
                activePlaylistTracks = emptyList(),
                activeCollection = null,
            )
        }
    }

    fun openPlayer() {
        if (playbackState.value.currentTrack != null) {
            _ui.update { it.copy(isPlayerExpanded = true) }
        } else {
            val pool = _ui.value.recentTracks.ifEmpty { _ui.value.localTracks }
            if (pool.isNotEmpty()) {
                playTracks(pool, 0)
                _ui.update { it.copy(isPlayerExpanded = true) }
            } else {
                showMessage("曲库暂无歌曲，先扫描本机音乐或通过 SAF 导入音频吧")
            }
        }
    }

    fun closePlayer() {
        _ui.update { it.copy(isPlayerExpanded = false) }
    }

    // --- Theme, Material & Preferences ---

    fun setThemePreference(pref: ThemePreference) {
        repo.setThemePreference(pref)
        _ui.update { it.copy(themePreference = pref) }
    }

    fun quickToggleLightDark(currentlyDark: Boolean) {
        setThemePreference(if (currentlyDark) ThemePreference.LIGHT else ThemePreference.DARK)
    }

    fun setAccentPreset(preset: AccentPreset) {
        repo.setAccentPreset(preset)
        _ui.update { it.copy(accentPreset = preset) }
    }

    fun setSurfaceMaterial(material: SurfaceMaterial) {
        repo.setSurfaceMaterial(material)
        _ui.update { it.copy(surfaceMaterial = material) }
    }

    fun cycleStageStyle() {
        val next = _ui.value.stageStyle.next()
        repo.setPlayerStageStyle(next)
        _ui.update { it.copy(stageStyle = next) }
    }

    fun setStageStyle(style: PlayerStageStyle) {
        repo.setPlayerStageStyle(style)
        _ui.update { it.copy(stageStyle = style) }
    }

    fun setAudioQualityPreference(pref: AudioQualityPreference) {
        repo.setAudioQualityPreference(pref)
        _ui.update { it.copy(audioQuality = pref) }
    }

    fun setSwipeDownNextTrack(enabled: Boolean) {
        repo.setSwipeDownNextTrack(enabled)
        _ui.update { it.copy(swipeDownNextTrack = enabled) }
    }

    fun clearSnackbar() {
        _ui.update { it.copy(snackbarMessage = null) }
    }

    fun showMessage(msg: String) {
        _ui.update { it.copy(snackbarMessage = msg) }
    }

    // --- Private FM ---

    fun playPrivateFm() {
        val state = _ui.value
        val combined = LinkedHashMap<String, TrackItem>()
        state.favoriteTracks.forEach { combined[it.identityKey] = it }
        state.recentTracks.forEach { combined.putIfAbsent(it.identityKey, it) }
        state.localTracks.forEach { combined.putIfAbsent(it.identityKey, it) }
        val pool = combined.values.toList()
        if (pool.isEmpty()) {
            showMessage("曲库为空，请先扫描本地音频或导入歌单即可畅听私人 FM")
            return
        }
        val fmQueue = pool.shuffled()
        playTracks(fmQueue, 0)
        _ui.update { it.copy(isPlayerExpanded = true) }
        showMessage("已开启私人 FM · 漫游 ${fmQueue.size} 首曲目")
    }

    // --- Local Library ---

    fun refreshLibrary() {
        viewModelScope.launch {
            val local = repo.getLocalTracks()
            val favKeys = repo.getFavoriteKeys()
            val favs = repo.getFavoriteTracks()
            val recent = repo.getRecentTracks()
            val playlists = repo.getPlaylists()
            val conflicts = repo.getConflictNotices()
            val activePl = _ui.value.activePlaylist
            val updatedActivePl = activePl?.let { cur -> playlists.firstOrNull { it.id == cur.id } ?: cur }
            val activePlTracks = if (updatedActivePl != null) repo.getPlaylistTracks(updatedActivePl.id) else emptyList()
            val curCol = _ui.value.activeCollection
            val updatedCol = when (curCol?.id) {
                "virtual_likes" -> curCol.copy(tracks = favs, subtitle = "${favs.size} 首红心私藏")
                "virtual_recent" -> curCol.copy(tracks = recent, subtitle = "${recent.size} 首聆听足迹")
                "virtual_local" -> curCol.copy(tracks = local, subtitle = "${local.size} 首本地音频")
                else -> curCol
            }
            _ui.update {
                it.copy(
                    localTracks = local,
                    favoriteKeys = favKeys,
                    favoriteTracks = favs,
                    recentTracks = recent,
                    playlists = playlists,
                    syncConflicts = conflicts,
                    activePlaylist = updatedActivePl,
                    activePlaylistTracks = activePlTracks,
                    activeCollection = updatedCol,
                )
            }
        }
    }

    fun scanLocalMusic() {
        viewModelScope.launch {
            _ui.update { it.copy(isScanningLocal = true) }
            val tracks = repo.scanLocalMusic()
            _ui.update { it.copy(isScanningLocal = false, localTracks = tracks) }
            refreshLibrary()
            showMessage("已扫描本地音乐，共 ${tracks.size} 首")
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

    fun importSafFolder(treeUri: Uri) {
        viewModelScope.launch {
            _ui.update { it.copy(isScanningLocal = true) }
            val added = repo.importSafFolder(treeUri)
            _ui.update { it.copy(isScanningLocal = false) }
            refreshLibrary()
            if (added.isNotEmpty()) {
                showMessage("已从所选文件夹导入 ${added.size} 首本地音频")
            } else {
                showMessage("所选文件夹中未发现可播放音频文件")
            }
        }
    }

    fun playTracks(tracks: List<TrackItem>, index: Int) {
        if (tracks.isEmpty()) return
        viewModelScope.launch {
            tracks.getOrNull(index)?.let { repo.upsertTrack(it) }
            playback.playQueue(tracks, index)
            delay(150)
            refreshLibrary()
        }
    }

    fun toggleFavorite(track: TrackItem) {
        viewModelScope.launch {
            val liked = repo.toggleFavorite(track)
            refreshLibrary()
            showMessage(if (liked) "已加入「我喜欢的音乐」" else "已取消红心收藏")
        }
    }

    fun createPlaylist(name: String) {
        viewModelScope.launch {
            val pl = repo.createPlaylist(name)
            refreshLibrary()
            showMessage("已创建歌单「${pl.name}」")
        }
    }

    fun renamePlaylist(id: String, newName: String) {
        viewModelScope.launch {
            repo.renamePlaylist(id, newName)
            refreshLibrary()
            showMessage("歌单已重命名")
        }
    }

    fun deletePlaylist(id: String) {
        viewModelScope.launch {
            repo.deletePlaylist(id)
            if (_ui.value.activePlaylist?.id == id) {
                _ui.update {
                    it.copy(
                        activePlaylist = null,
                        activePlaylistTracks = emptyList(),
                        activeOverlay = AppOverlay.NONE,
                    )
                }
            }
            refreshLibrary()
            showMessage("已删除歌单")
        }
    }

    fun openPlaylist(playlist: PlaylistItem) {
        viewModelScope.launch {
            val tracks = repo.getPlaylistTracks(playlist.id)
            _ui.update {
                it.copy(
                    activePlaylist = playlist,
                    activePlaylistTracks = tracks,
                    activeCollection = null,
                    activeOverlay = AppOverlay.PLAYLIST_DETAIL,
                )
            }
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
            it.copy(
                activePlaylist = null,
                activePlaylistTracks = emptyList(),
                activeCollection = VirtualCollection(
                    id = id,
                    title = title,
                    subtitle = subtitle,
                    coverUri = coverUri,
                    tracks = tracks,
                    isEditablePlaylist = false,
                ),
                activeOverlay = AppOverlay.PLAYLIST_DETAIL,
            )
        }
    }

    fun closePlaylistDetail() {
        closeOverlay()
    }

    fun addTrackToPlaylist(playlistId: String, track: TrackItem) {
        viewModelScope.launch {
            repo.addTrackToPlaylist(playlistId, track)
            refreshLibrary()
            showMessage("已添加到歌单")
        }
    }

    fun removeTrackFromPlaylist(playlistId: String, track: TrackItem) {
        viewModelScope.launch {
            repo.removeTrackFromPlaylist(playlistId, track)
            refreshLibrary()
            showMessage("已从歌单移除")
        }
    }

    fun moveActivePlaylistTrack(fromIndex: Int, toIndex: Int) {
        val pl = _ui.value.activePlaylist ?: return
        val current = _ui.value.activePlaylistTracks.toMutableList()
        if (fromIndex !in current.indices || toIndex !in current.indices || fromIndex == toIndex) return
        val moved = current.removeAt(fromIndex)
        current.add(toIndex, moved)
        _ui.update { it.copy(activePlaylistTracks = current) }
        viewModelScope.launch {
            repo.reorderPlaylistTracks(pl.id, current.map { it.identityKey })
        }
    }

    // --- Playlist Import ---

    fun previewPlaylistImport(input: String, name: String) {
        viewModelScope.launch {
            val res = repo.previewPlaylistImport(input, name)
            if (res.ok && res.data != null) {
                _ui.update { it.copy(playlistImportPreview = res.data) }
            } else {
                showMessage(res.error.ifBlank { "无法解析歌单内容" })
            }
        }
    }

    fun confirmPlaylistImport() {
        val preview = _ui.value.playlistImportPreview ?: return
        viewModelScope.launch {
            val pl = repo.commitPlaylistImport(preview)
            _ui.update { it.copy(playlistImportPreview = null) }
            refreshLibrary()
            showMessage("已导入歌单「${pl.name}」（${pl.trackCount} 首）")
        }
    }

    fun dismissPlaylistImport() {
        _ui.update { it.copy(playlistImportPreview = null) }
    }

    // --- Search (Local + Declarative Sources) ---

    fun updateSearchQuery(q: String) {
        _ui.update { it.copy(searchQuery = q, searchError = null) }
    }

    fun setSearchScope(scope: SearchScope) {
        _ui.update { it.copy(searchScope = scope, searchError = null) }
    }

    fun clearSearchHistory() {
        repo.clearSearchHistory()
        _ui.update { it.copy(searchHistory = emptyList()) }
    }

    fun recordSearchQuery(q: String) {
        val updated = repo.addSearchHistory(q)
        _ui.update { it.copy(searchHistory = updated) }
    }

    fun cycleSearchScope() {
        val next = when (_ui.value.searchScope) {
            SearchScope.ALL -> SearchScope.LOCAL
            SearchScope.LOCAL -> SearchScope.REMOTE
            SearchScope.REMOTE -> SearchScope.ALL
        }
        _ui.update { it.copy(searchScope = next, searchError = null) }
    }

    fun executeRemoteSearch() {
        val q = _ui.value.searchQuery.trim()
        if (q.isEmpty()) return
        recordSearchQuery(q)
        if (_ui.value.searchScope == SearchScope.LOCAL) return
        viewModelScope.launch {
            _ui.update { it.copy(isSearching = true, searchError = null) }
            val res = repo.searchDeclarativeSources(q)
            if (res.ok && res.data != null) {
                val mapped = res.data!!.map { r ->
                    TrackItem(
                        identityKey = "src:${r.sourceId.length}:${r.sourceId}:${r.key}",
                        title = r.title,
                        artist = r.artists.joinToString(" / ").ifBlank { "未知艺术家" },
                        album = r.album,
                        durationMs = r.durationMs,
                        coverUri = r.coverUrl,
                        sourceId = r.sourceId,
                        sourceKey = r.key,
                        format = r.codec.uppercase(),
                        bitrateKbps = r.bitrate,
                        rawSourceJson = r.rawJson,
                    )
                }
                _ui.update { it.copy(isSearching = false, remoteSearchResults = mapped) }
            } else {
                _ui.update { it.copy(isSearching = false, searchError = res.error) }
            }
        }
    }

    // --- Private Cloud & Family Auth ---

    fun pairWithCloud(invite: String) {
        if (invite.isBlank()) {
            showMessage("请输入配对链接或 6 位短期码")
            return
        }
        viewModelScope.launch {
            _ui.update { it.copy(isCloudBusy = true) }
            val res = repo.pairWithCloud(invite)
            _ui.update { it.copy(isCloudBusy = false) }
            if (res.ok && res.data != null) {
                val out = res.data!!
                _ui.update {
                    it.copy(
                        cloudDevice = out.device,
                        firstJoinPrompt = if (out.firstJoin && out.canSetPassword && !out.hasPassword) out else null,
                    )
                }
                showMessage("私人云配对成功")
                refreshCloudProfile()
                syncNow()
            } else if (res.deviceLimit != null) {
                _ui.update {
                    it.copy(
                        pendingLoginContext = PendingLoginContext(
                            base = "",
                            username = "",
                            password = "",
                            limitMeta = res.deviceLimit,
                        ),
                        activeOverlay = AppOverlay.PRIVATE_CLOUD,
                    )
                }
            } else {
                showMessage(res.error.ifBlank { "配对失败" })
            }
        }
    }

    fun loginWithPassword(base: String, username: String, password: String) {
        val cleanBase = base.trim().trimEnd('/')
        if (cleanBase.isBlank() || username.isBlank() || password.length < 8) {
            showMessage("请填写完整服务器地址、用户名与至少 8 位密码")
            return
        }
        viewModelScope.launch {
            _ui.update { it.copy(isCloudBusy = true) }
            val res = repo.loginWithPassword(cleanBase, username.trim(), password)
            _ui.update { it.copy(isCloudBusy = false) }
            when {
                res.ok && res.data != null -> {
                    _ui.update { it.copy(cloudDevice = res.data, pendingLoginContext = null) }
                    showMessage("账号登录成功")
                    refreshCloudProfile()
                    syncNow()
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
                                password = password,
                                approvalMeta = meta,
                            ),
                        )
                    }
                    startApprovalPolling(cleanBase, meta.pollToken)
                }
                else -> showMessage(res.error.ifBlank { "登录失败" })
            }
        }
    }

    private fun startApprovalPolling(base: String, pollToken: String) {
        approvalPollJob?.cancel()
        approvalPollJob = viewModelScope.launch {
            while (isActive) {
                delay(2500L)
                val res = repo.pollPendingApproval(base, pollToken)
                if (!res.ok) continue
                val outcome = res.data ?: continue
                when (outcome.status) {
                    "approved" -> {
                        val dev = repo.loadSavedCloudDevice()
                        _ui.update { it.copy(cloudDevice = dev, pendingLoginContext = null) }
                        showMessage("新设备授权已通过")
                        refreshCloudProfile()
                        syncNow()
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
        approvalPollJob?.cancel()
        _ui.update { it.copy(pendingLoginContext = null) }
    }

    fun submitQuotaRequest(requestedLimit: Int, reason: String) {
        viewModelScope.launch {
            _ui.update { it.copy(isCloudBusy = true) }
            val pending = _ui.value.pendingLoginContext
            val res = if (_ui.value.cloudDevice != null) {
                repo.requestQuotaIncrease(requestedLimit, reason)
            } else if (pending != null && pending.base.isNotBlank()) {
                repo.requestQuotaWithLogin(pending.base, pending.username, pending.password, requestedLimit, reason)
            } else {
                showMessage("请先输入账号密码或连接私人云后再提交提额申请")
                _ui.update { it.copy(isCloudBusy = false) }
                return@launch
            }
            _ui.update { it.copy(isCloudBusy = false) }
            if (res.ok) {
                _ui.update { it.copy(pendingLoginContext = null) }
                showMessage("已提交设备提额申请，请等待管理员审批")
            } else {
                showMessage(res.error.ifBlank { "提交申请失败" })
            }
        }
    }

    fun refreshCloudProfile() {
        viewModelScope.launch {
            val accRes = repo.fetchAccountProfile()
            val devRes = repo.fetchMyDevices()
            if (accRes.code == "unauthorized" || devRes.code == "unauthorized") {
                showMessage("本机授权已失效或被撤销，请重新配对")
            }
            _ui.update {
                it.copy(
                    accountProfile = if (accRes.ok) accRes.data else it.accountProfile,
                    myDevices = if (devRes.ok) devRes.data.orEmpty() else it.myDevices,
                )
            }
        }
    }

    fun syncNow() {
        if (_ui.value.isSyncing) return
        viewModelScope.launch {
            _ui.update { it.copy(isSyncing = true) }
            val res = repo.syncWithCloud()
            _ui.update { it.copy(isSyncing = false) }
            if (res.ok && res.data != null) {
                val sum = res.data!!
                _ui.update { it.copy(lastSyncAt = System.currentTimeMillis(), lastSyncSummary = sum) }
                refreshLibrary()
                refreshCloudProfile()
                showMessage("同步完成：上传 ${sum.pushed} 项，拉取 ${sum.pulled} 项")
            } else {
                showMessage(res.error.ifBlank { "同步失败" })
            }
        }
    }

    fun updateNickname(nickname: String) {
        viewModelScope.launch {
            val res = repo.updateNickname(nickname)
            if (res.ok) {
                showMessage("昵称已更新")
                refreshCloudProfile()
            } else showMessage(res.error)
        }
    }

    fun setInitialPassword(username: String, password: String, nickname: String = "") {
        viewModelScope.launch {
            val res = repo.setInitialPassword(username, password, nickname)
            if (res.ok) {
                _ui.update { it.copy(firstJoinPrompt = null) }
                showMessage("已设置个人账号密码")
                refreshCloudProfile()
            } else showMessage(res.error)
        }
    }

    fun dismissFirstJoinPrompt() {
        _ui.update { it.copy(firstJoinPrompt = null) }
    }

    fun changePassword(current: String, next: String) {
        viewModelScope.launch {
            val res = repo.changePassword(current, next)
            if (res.ok) showMessage("密码已修改") else showMessage(res.error)
        }
    }

    fun resetPasswordWithCode(base: String, username: String, code: String, newPassword: String) {
        viewModelScope.launch {
            val res = repo.resetPasswordWithCode(base, username, code, newPassword)
            if (res.ok) showMessage("密码已重置，可使用新密码登录") else showMessage(res.error)
        }
    }

    fun renameDevice(hash: String, name: String) {
        viewModelScope.launch {
            val res = repo.renameDevice(hash, name)
            if (res.ok) {
                showMessage("设备名称已更新")
                refreshCloudProfile()
            } else showMessage(res.error)
        }
    }

    fun removeDevice(hash: String) {
        viewModelScope.launch {
            val res = repo.removeDevice(hash)
            if (res.ok) {
                showMessage("已移除该设备授权")
                refreshCloudProfile()
            } else showMessage(res.error)
        }
    }

    fun generateDeviceInvite() {
        viewModelScope.launch {
            val res = repo.createDeviceInvite()
            if (res.ok && res.data != null) {
                _ui.update { it.copy(deviceInvite = res.data) }
            } else showMessage(res.error)
        }
    }

    fun dismissDeviceInvite() {
        _ui.update { it.copy(deviceInvite = null) }
    }

    fun resolveApproval(approvalId: String, approve: Boolean) {
        viewModelScope.launch {
            val res = repo.resolveDeviceApproval(approvalId, approve)
            if (res.ok) {
                showMessage(if (approve) "已允许该设备接入" else "已拒绝该设备请求")
                refreshCloudProfile()
            } else showMessage(res.error)
        }
    }

    fun logoutCloud() {
        viewModelScope.launch {
            repo.logoutCloud()
            _ui.update {
                it.copy(
                    cloudDevice = null,
                    accountProfile = null,
                    myDevices = emptyList(),
                    deviceInvite = null,
                )
            }
            showMessage("已退出私人云并释放本机设备名额")
        }
    }

    fun dismissConflict(id: Long) {
        viewModelScope.launch {
            repo.dismissConflictNotice(id)
            refreshLibrary()
        }
    }

    // --- Declarative Sources ---

    fun refreshSourcePacks() {
        viewModelScope.launch {
            _ui.update { it.copy(sourcePacks = repo.getSourcePacks()) }
        }
    }

    fun previewSourceUrl(url: String) {
        if (url.isBlank()) return
        viewModelScope.launch {
            _ui.update { it.copy(isSourceBusy = true) }
            val res = repo.previewSourceUrl(url.trim())
            _ui.update { it.copy(isSourceBusy = false) }
            if (res.ok && res.data != null) {
                _ui.update { it.copy(sourcePreview = res.data) }
            } else showMessage(res.error.ifBlank { "音源包验签失败" })
        }
    }

    fun previewSourceContent(content: String) {
        viewModelScope.launch {
            _ui.update { it.copy(isSourceBusy = true) }
            val res = repo.previewSourceContent(content)
            _ui.update { it.copy(isSourceBusy = false) }
            if (res.ok && res.data != null) {
                _ui.update { it.copy(sourcePreview = res.data) }
            } else showMessage(res.error.ifBlank { "音源包验签失败" })
        }
    }

    fun confirmInstallSourcePack() {
        val preview = _ui.value.sourcePreview ?: return
        viewModelScope.launch {
            repo.installSourcePack(preview)
            _ui.update { it.copy(sourcePreview = null) }
            refreshSourcePacks()
            showMessage("已安装声明式音源「${preview.id}」")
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
        approvalPollJob?.cancel()
        super.onCleared()
    }
}
