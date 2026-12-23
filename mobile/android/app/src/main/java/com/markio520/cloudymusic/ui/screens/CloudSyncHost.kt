package com.markio520.cloudymusic.ui.screens

import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import androidx.compose.runtime.*
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.core.*
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.cloud.*
import com.markio520.cloudymusic.model.SearchScope
import com.markio520.cloudymusic.ui.AppOverlay
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.MainViewModel
import java.io.File
import kotlinx.coroutines.*
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.*
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator as Coordinator

class CloudActions internal constructor(
    private val vm: MainViewModel,
    private val repo: CloudyRepository,
    private val scope: CoroutineScope,
    private val device: CloudDevice?,
) {
    private val session = repo.cloud
    private val writes = Dispatchers.IO.limitedParallelism(1)
    var prefs by mutableStateOf(CloudSyncScopePrefs())
        private set
    var confirmed by mutableStateOf(false)
        private set
    var status by mutableStateOf(AutoSyncStatus())
        private set
    var conflicts by mutableStateOf(emptyList<ConflictCopyRecord>())
        private set
    var continuation by mutableStateOf<RemoteContinuationInfo?>(null)
        internal set
    var history by mutableStateOf(emptyList<CloudSong>())
        internal set
    var preview by mutableStateOf<FirstConnectPreview?>(null)
    var backupOpen by mutableStateOf(false)
    var busy by mutableStateOf(false)
    var message by mutableStateOf<String?>(null)
    var backups by mutableStateOf(emptyList<LocalBackupEntry>())
    var preMergeCopies by mutableStateOf(emptyList<ConflictCopyRecord>())
    var selected by mutableStateOf<LocalBackupEntry?>(null)
    var snapshot by mutableStateOf<PersonalBackupSnapshot?>(null)
    var remote by mutableStateOf<CloudRestorePreview?>(null)

    suspend fun refresh() {
        val data = withContext(writes) {
            val p = Coordinator.loadScopePrefs(repo.db)
            Triple(p, session.status(p), Coordinator.listConflictCopies(repo.db)) to session.confirmed
        }
        prefs = data.first.first
        status = data.first.second
        conflicts = data.first.third
        confirmed = data.second
    }

    private fun runTask(block: suspend () -> Unit) {
        if (busy) return
        busy = true
        message = null
        scope.launch {
            try {
                block()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                val reason = if (e is CloudSyncFailure) e.message ?: "请求未完成" else "操作未完成，请检查存储和网络后重试"
                if (backupOpen) message = reason else vm.showMessage(reason)
            } finally {
                busy = false
            }
        }
    }

    fun update(next: CloudSyncScopePrefs) {
        prefs = next
        scope.launch {
            try {
                withContext(writes) { session.updateScope(next) }
                status = withContext(writes) { session.status(next) }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                vm.showMessage("无法保存同步范围")
                refresh()
            }
        }
    }

    fun sync() {
        if (device == null) return
        if (confirmed) vm.syncNow()
        else runTask { preview = withContext(Dispatchers.IO) { session.preview(device) } }
    }

    private var automatic: Job? = null

    fun autoSync() {
        if (automatic?.isActive == true || device == null || vm.ui.value.isSyncing) return
        automatic = scope.launch {
            val result = repo.syncWithCloud()
            if (device != vm.ui.value.cloudDevice) return@launch
            refresh()
            if (result.code == "unauthorized" || result.code == "credential_error") vm.refreshCloudProfile()
            if (result.ok) {
                if (result.data?.pulled != 0) vm.refreshLibrary()
                if (prefs.syncLyricOffsets) vm.reloadCloudPreferences()
            }
        }
    }

    fun confirm(next: CloudSyncScopePrefs) {
        if (device == null) return
        runTask {
            withContext(writes) { session.confirm(device, next) }
            preview = null
            refresh()
            vm.syncNow()
        }
    }

    fun rematch(info: RemoteContinuationInfo) = findSong(info.song)

    fun findSong(song: CloudSong) {
        vm.setSearchScope(SearchScope.LOCAL)
        vm.updateSearchQuery(song.title)
        vm.openOverlay(AppOverlay.SEARCH)
    }

    fun resume(info: RemoteContinuationInfo) {
        if (device == null || device != vm.ui.value.cloudDevice) return
        runTask {
            val (track, queue) = withContext(Dispatchers.Default) {
                val local = repo.getAllTracks().filter { it.playable }
                Coordinator.matchLocalTrack(info.song, local) to info.queueSongs.mapNotNull { Coordinator.matchLocalTrack(it, local) }
            }
            if (track == null) return@runTask rematch(info)
            val start = queue.indexOfFirst { it.identityKey == track.identityKey }
            if (vm.playback.awaitConnected() == null) return@runTask vm.showMessage("请稍后再试，播放器还未就绪")
            vm.playback.playQueue(if (start >= 0) queue else listOf(track), start.coerceAtLeast(0))
            vm.playback.seekTo(info.positionMs)
            vm.openPlayer()
        }
    }

    fun restoreCopy(record: ConflictCopyRecord) = runTask {
        withContext(writes) { session.restoreConflict(record) }
        vm.refreshLibrary()
        refresh()
        if (backupOpen) message = "已恢复为新歌单" else vm.showMessage("已恢复为新歌单")
    }

    fun openBackup() {
        backupOpen = true
        runTask { refreshFiles() }
    }

    private suspend fun refreshFiles() {
        backups = withContext(writes) { Coordinator.listLocalBackups(session.filesDir) }
        preMergeCopies = withContext(writes) { session.preMergeCopies() }
    }

    fun createBackup() = runTask {
        withContext(writes) { Coordinator.saveLocalBackup(session.filesDir, session.snapshot()) }
        refreshFiles()
        message = "已创建本地备份"
    }

    fun upload() = runTask {
        if (!confirmed) throw CloudSyncFailure("请先在私人云确认首次合并范围")
        withContext(writes) { session.publishProfile(requireNotNull(device)) }
        message = "已更新云端个人配置"
    }

    fun previewCloud() = runTask {
        remote = CloudyCore.previewRestore(requireNotNull(device)).checked()
        if (remote?.profileFailed == true) message = "读取云端配置失败，请重试"
    }

    fun selectFile(entry: LocalBackupEntry) = runTask {
        snapshot = withContext(writes) { Coordinator.parseBackupSnapshot(File(entry.filePath).readText()) }
        selected = entry
    }

    fun restore(entry: LocalBackupEntry?, selection: BackupRestoreScope) = runTask {
        withContext(writes) {
            if (entry != null) {
                session.restore(File(entry.filePath).readText(), selection)
            } else {
                val profile = remote?.profile ?: throw CloudSyncFailure("云端暂无可恢复配置")
                if (CloudyCore.loadProfile(requireNotNull(device)).checked().profile != profile) {
                    throw CloudSyncFailure("云端配置已改变，请重新预览")
                }
                session.restoreProfile(profile, selection)
            }
        }
        selected = null
        snapshot = null
        remote = null
        vm.reloadCloudPreferences()
        if (selection.restorePreferences) vm.playback.setFadeOnPlayPause(withContext(writes) {
            repo.db.getState("fade_on_play_pause", "true") == "true"
        })
        refreshFiles()
        refresh()
        message = "已恢复所选配置，原配置已保存为恢复点"
    }
}

@Composable
fun CloudSyncHost(viewModel: MainViewModel, ui: MainUiState): CloudActions = key(ui.cloudDevice) {
    val app = LocalContext.current.applicationContext as CloudyApp
    val owner = LocalLifecycleOwner.current
    val scope = rememberCoroutineScope()
    val actions = remember(viewModel) { CloudActions(viewModel, app.repository, scope, ui.cloudDevice) }
    val device = ui.cloudDevice
    if (device != null) {
        val session = app.repository.cloud
        LaunchedEffect(device) {
            actions.refresh()
            if (!actions.confirmed) actions.sync()
        }
        LaunchedEffect(ui.isSyncing) {
            if (!ui.isSyncing) {
                actions.refresh()
                if (actions.prefs.syncLyricOffsets) viewModel.reloadCloudPreferences()
            }
        }
        LaunchedEffect(session) { session.continuation.collect { actions.continuation = it } }
        LaunchedEffect(session) { session.history.collect { actions.history = it } }
        if (actions.confirmed && actions.prefs.autoSyncEnabled) {
            LaunchedEffect(owner, actions.prefs) {
                owner.lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) {
                    val cm = app.getSystemService(ConnectivityManager::class.java)
                    val connectivity = callbackFlow {
                        val listener = object : ConnectivityManager.NetworkCallback() {
                            override fun onAvailable(network: Network) { trySend(true) }
                            override fun onLost(network: Network) { trySend(false) }
                            override fun onCapabilitiesChanged(network: Network, caps: NetworkCapabilities) {
                                trySend(!actions.prefs.wifiOnlySync || caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI))
                            }
                        }
                        cm.registerDefaultNetworkCallback(listener)
                        trySend(cm.activeNetwork != null)
                        awaitClose { cm.unregisterNetworkCallback(listener) }
                    }.distinctUntilChanged()
                    val library = viewModel.ui.map {
                        listOf(it.playlists, it.favoriteKeys, it.activePlaylistTracks, it.recentEntries.firstOrNull(),
                            it.lyricsPrefs.trackOffsetsMs, it.themePreference, it.sourcePacks)
                    }.distinctUntilChanged()
                    val playback = viewModel.playbackState.map {
                        if (actions.prefs.syncProgress || actions.prefs.syncQueue)
                            Triple(it.currentTrack?.identityKey, it.isPlaying, it.queue.size)
                        else null
                    }.distinctUntilChanged()
                    combine(connectivity, library, playback, snapshotFlow { actions.status.nextRetryAtMs }) {
                            online, _, _, retry -> online to retry
                    }.collectLatest { (online, retry) ->
                        delay(2500)
                        actions.refresh()
                        if (!online) return@collectLatest
                        delay((retry - System.currentTimeMillis()).coerceIn(0L, 1_800_000L))
                        val caps = cm.getNetworkCapabilities(cm.activeNetwork) ?: return@collectLatest
                        if (actions.prefs.wifiOnlySync && !caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) return@collectLatest
                        if (actions.confirmed && actions.prefs.autoSyncEnabled && !viewModel.ui.value.isSyncing) {
                            actions.autoSync()
                        }
                    }
                }
            }
        }
    }
    if (ui.firstJoinPrompt == null) actions.preview?.let {
        FirstConnectMergePreviewDialog(it, {}, actions::confirm, { actions.preview = null })
    }
    if (actions.backupOpen) {
        val close = { actions.backupOpen = false }
        Dialog(onDismissRequest = close, properties = DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
            CloudBackupRestoreScreen(
                cloudConnected = device != null,
                cloudRestorePreview = actions.remote,
                localBackups = actions.backups,
                preMergeCopies = actions.preMergeCopies,
                onRestorePreMerge = actions::restoreCopy,
                selectedBackupEntry = actions.selected,
                selectedBackupPreview = actions.snapshot,
                busy = actions.busy,
                statusMessage = actions.message,
                onBack = close,
                onCreateLocalBackup = actions::createBackup,
                onSyncCloudProfileNow = actions::upload,
                onPreviewCloudRestore = actions::previewCloud,
                onSelectLocalBackup = actions::selectFile,
                onConfirmRestoreLocal = actions::restore,
                onConfirmRestoreCloud = { actions.restore(null, it) },
                onDismissPreview = { actions.selected = null; actions.snapshot = null },
            )
        }
    }
    actions
}
