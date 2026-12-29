package com.markio520.cloudymusic.ui.screens

import android.content.ContentResolver
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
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
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.AppOverlay
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.MainViewModel
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator as Coordinator

class CloudActions internal constructor(
    private val vm: MainViewModel,
    private val repo: CloudyRepository,
    private val scope: CoroutineScope,
    private val device: CloudDevice?,
) {
    private val session = repo.cloud
    private val connection = session.connectionVersion
    private val writes = Dispatchers.IO.limitedParallelism(1)
    var prefs by mutableStateOf(CloudSyncScopePrefs())
        private set
    var confirmed by mutableStateOf(false)
        private set
    var status by mutableStateOf(AutoSyncStatus())
        private set
    var conflicts by mutableStateOf(emptyList<ConflictCopyRecord>())
        private set
    var blocked by mutableStateOf(emptyList<Pair<String, String>>())
        private set
    var history by mutableStateOf(emptyList<CloudSong>())
        internal set
    var continuation by mutableStateOf<RemoteContinuationInfo?>(null)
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
        blocked = withContext(writes) { session.blocked() }
        prefs = data.first.first
        status = data.first.second
        conflicts = data.first.third
        confirmed = data.second
    }

    private fun runTask(block: suspend () -> Unit) {
        if (busy || connection != session.connectionVersion) return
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
                withContext(writes) { session.updateScope(next, connection) }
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

    fun restartSync() = vm.syncNow(restart = true)

    suspend fun playbackTouched() = withContext(writes) { session.playbackTouched() }

    suspend fun networkIsBack() {
        withContext(writes) { session.networkIsBack() }
        refresh()
    }

    private var automatic: Job? = null

    fun autoSync() {
        if (automatic?.isActive == true || device == null || vm.ui.value.isSyncing) return
        val requested = prefs
        automatic = scope.launch {
            val result = repo.syncWithCloud(
                automaticFor = device, requestedScope = requested, owner = CloudyRepository.Binding(device, connection),
            )
            if (connection != session.connectionVersion || device != vm.ui.value.cloudDevice) return@launch
            refresh()
            if (result.code == "unauthorized" || result.code == "credential_error") vm.refreshCloudProfile()
            // With full storage the sync reports a failure but still received changes.
            if (result.data?.let { it.pulled != 0 || it.importsChanged } == true) vm.refreshLibrary()
            if (result.ok) {
                if (prefs.syncLyricOffsets) vm.reloadCloudPreferences()
            }
        }
    }

    fun confirm(next: CloudSyncScopePrefs) {
        if (device == null) return
        runTask {
            withContext(writes) { session.confirm(device, next, connection) }
            preview = null
            refresh()
            if (connection == session.connectionVersion && device == vm.ui.value.cloudDevice) {
                vm.refreshLibrary()
                vm.syncNow()
            }
        }
    }

    fun findSong(song: CloudSong) {
        vm.setSearchScope(SearchScope.LOCAL)
        vm.updateSearchQuery(song.title)
        vm.openSearch()
    }

    fun dismissContinuation(info: RemoteContinuationInfo) {
        if (connection == session.connectionVersion) session.continuation.compareAndSet(info, null)
    }

    fun continuePlayback(info: RemoteContinuationInfo) = runTask {
        val currentDevice = device ?: return@runTask
        val scopeAtClick = prefs
        if (!confirmed || !scopeAtClick.syncProgress && !scopeAtClick.syncQueue) return@runTask
        val revision = vm.playback.controlRevision
        val state = vm.playbackState.value
        val controller = vm.playback.awaitConnected()
        if (controller == null) {
            vm.showMessage("暂时无法连接播放器，已保留本机队列，请重试")
            return@runTask
        }
        val packs = vm.ui.value.sourcePacks
        val sources = packs.filter { it.enabled }.flatMapTo(hashSetOf()) { it.sourceIds }
        val plan = withContext(Dispatchers.IO) {
            info.localQueue(repo.db.getAllTracks().filterNot { it.sourceMissing(sources) })?.takeIf {
                repo.canResume(it.tracks[it.index]) && repo.stillConnected(currentDevice, scopeAtClick)
            }
        }
        val now = vm.playbackState.value
        if (connection != session.connectionVersion || plan == null || !controller.isConnected ||
            currentDevice != vm.ui.value.cloudDevice || scopeAtClick != prefs ||
            packs != vm.ui.value.sourcePacks || revision != vm.playback.controlRevision || !canApplyContinuation(state, now) ||
            !session.continuation.compareAndSet(info, null)) {
            vm.showMessage("曲目或同步状态已变化，已保留本机队列，请重新同步")
            return@runTask
        }
        vm.playTracksFrom(plan.tracks, plan.index, "cloud", info.positionMs)
    }

    /** Resolve only labels, retaining duplicates and the positions of songs no longer in the library. */
    internal suspend fun previewCopy(record: ConflictCopyRecord): List<String?> = withContext(Dispatchers.IO) {
        check(connection == session.connectionVersion)
        val keys = org.json.JSONObject(record.localSnapshotJson).getJSONArray("keys")
        val rows = ArrayList<String?>(keys.length())
        for (start in 0 until keys.length() step 256) {
            ensureActive()
            val batch = (start until minOf(start + 256, keys.length())).map { keys.getString(it) }
            val tracks = repo.db.storedTracks(batch)
            for (key in batch) {
                rows += tracks[key]?.let { song ->
                    listOf(song.title.ifBlank { "未命名歌曲" }, song.artist).filter { it.isNotBlank() }.joinToString(" · ")
                }
            }
        }
        check(connection == session.connectionVersion)
        rows
    }

    fun restoreCopy(record: ConflictCopyRecord) = runTask {
        withContext(writes) { session.restoreConflict(record, connection) }
        vm.refreshLibrary()
        refresh()
        if (backupOpen) message = "已恢复为新歌单" else vm.showMessage("已恢复为新歌单")
    }

    fun discardCopy(record: ConflictCopyRecord) = runTask {
        if (!withContext(writes) { session.discardConflict(record, connection) }) throw CloudSyncFailure("无法删除这份副本，请重试")
        refresh()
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
        withContext(writes) { Coordinator.saveLocalBackup(session.filesDir, session.snapshot(library = true)) }
        refreshFiles()
        message = "已创建本地备份"
    }

    fun upload() = runTask {
        if (!confirmed) throw CloudSyncFailure("请先在私人云确认首次合并范围")
        withContext(writes) { session.publishProfile(requireNotNull(device), expected = connection) }
        message = "已更新云端个人配置"
    }

    fun previewCloud() = runTask {
        remote = null
        val current = requireNotNull(device)
        val result = CloudyCore.previewRestore(current).checked()
        if (connection != session.connectionVersion || current != vm.ui.value.cloudDevice || result.library != current.library) {
            throw CloudSyncFailure("私人云连接已改变，请重新预览")
        }
        remote = result
        if (remote?.profileFailed == true) message = "读取云端配置失败，请重试"
    }

    fun selectFile(entry: LocalBackupEntry) = runTask {
        selected = null
        snapshot = null
        snapshot = withContext(writes) { Coordinator.parseBackupSnapshot(Coordinator.readLocalBackup(session.filesDir, entry)) }
        selected = entry
    }

    fun deleteBackup(entry: LocalBackupEntry) = runTask {
        val deleted = withContext(writes) { Coordinator.deleteLocalBackup(session.filesDir, entry) }
        refreshFiles()
        message = if (deleted) "已删除这份本地备份" else "删除失败，请重试"
    }

    fun exportBackup(resolver: ContentResolver, uri: Uri, name: String) = runTask {
        withContext(writes) {
            val entry = Coordinator.listLocalBackups(session.filesDir).singleOrNull { it.fileName == name }
                ?: throw CloudSyncFailure("本地备份已改变，请重新选择")
            val json = Coordinator.exportLocalBackup(session.filesDir, entry)
            resolver.openOutputStream(uri, "wt")?.use { it.write(json.toByteArray(Charsets.UTF_8)) }
                ?: throw CloudSyncFailure("无法写入所选位置")
        }
        message = "已导出备份文件"
    }

    fun previewImport(resolver: ContentResolver, uri: Uri) = runTask {
        selected = null
        snapshot = null
        val data = withContext(writes) {
            val input = resolver.openInputStream(uri) ?: throw CloudSyncFailure("无法打开所选文件")
            try {
                input.use(Coordinator::readExternalBackup)
            } catch (e: CloudSyncFailure) {
                throw e
            } catch (_: Exception) {
                throw CloudSyncFailure("备份格式不完整、版本不支持或含敏感内容，请选择 Cloudy 导出的 JSON")
            }
        }
        // Keep only the validated preview in memory. Cancel never writes a backup or evicts an existing one.
        snapshot = data
        selected = LocalBackupEntry("", "", data.createdAtMs, 0, "外部 JSON", data.schemaVersion)
    }

    fun restore(entry: LocalBackupEntry?, selection: BackupRestoreScope) = runTask {
        val previewed = snapshot
        val previewEntry = selected
        val result = withContext(writes) {
            if (entry != null) {
                val json = if (entry.filePath.isEmpty() && previewed != null) {
                    Coordinator.serializeBackupSnapshot(previewed)
                } else Coordinator.readLocalBackup(session.filesDir, entry)
                if (entry != previewEntry || Coordinator.parseBackupSnapshot(json) != previewed) {
                    throw CloudSyncFailure("本地备份已改变，请重新预览")
                }
                session.restore(json, selection, connection)
            } else {
                val profile = remote?.profile ?: throw CloudSyncFailure("云端暂无可恢复配置")
                val current = requireNotNull(device)
                if (CloudyCore.loadProfile(current).checked().profile != profile ||
                    current != vm.ui.value.cloudDevice || current != repo.loadSavedCloudDevice()) {
                    throw CloudSyncFailure("云端配置已改变，请重新预览")
                }
                session.restoreProfile(profile, selection, connection)
            }
        }
        selected = null
        snapshot = null
        remote = null
        message = afterRestore(result.skippedSources) {
            vm.reloadCloudPreferences()
            if (entry != null && selection.restoreLibrary) vm.refreshLibrary()
            if (selection.restorePreferences) vm.playback.setFadeOnPlayPause(withContext(writes) {
                repo.db.getState("fade_on_play_pause", "true") == "true"
            })
            refreshFiles()
            refresh()
        }
    }
}

/** A refresh failure after commit must not prompt a second restore. */
internal suspend fun afterRestore(skippedSources: Int, refresh: suspend () -> Unit): String {
    val message = if (skippedSources > 0) {
        "已恢复可用配置，跳过 ${skippedSources} 个与本机不匹配的音源"
    } else "已恢复所选配置"
    return try {
        refresh()
        message
    } catch (e: CancellationException) {
        throw e
    } catch (_: Exception) {
        "$message。页面刷新未完成，请重新打开查看"
    }
}

/** Changes with everything other devices should learn about. The position only counts while paused. */
internal data class PlaybackMark(val song: String?, val index: Int, val playing: Boolean, val queue: List<TrackItem>, val position: Long)

internal fun playbackMark(state: PlaybackUiState) = PlaybackMark(
    state.currentTrack?.identityKey, state.currentIndex, state.isPlaying, state.queue,
    if (state.isPlaying) -1L else state.positionMs,
)

internal fun canApplyContinuation(before: PlaybackUiState, now: PlaybackUiState): Boolean =
    before.queue === now.queue && before.isActive == now.isActive && before.waitingForNetwork == now.waitingForNetwork &&
        playbackMark(before) == playbackMark(now)

private const val PULL_EVERY_MS = 5 * 60_000L

@Composable
fun rememberCloudActions(viewModel: MainViewModel, ui: MainUiState): CloudActions = key(ui.cloudDevice, ui.cloudVersion) {
    val app = LocalContext.current.applicationContext as CloudyApp
    val owner = LocalLifecycleOwner.current
    val scope = rememberCoroutineScope()
    val actions = remember(viewModel) { CloudActions(viewModel, app.repository, scope, ui.cloudDevice) }
    val device = ui.cloudDevice
    // Keep saved launchers in a stable group, independent of sync and preview transitions.
    CloudBackupHost(actions, app, device)
    CloudSyncEffects(actions, app, viewModel, ui, owner)
    if (ui.firstJoinPrompt == null) actions.preview?.let {
        FirstConnectMergePreviewDialog(it, {}, actions::confirm, { actions.preview = null })
    }
    actions
}

@Composable
private fun CloudSyncEffects(
    actions: CloudActions, app: CloudyApp, viewModel: MainViewModel, ui: MainUiState,
    owner: androidx.lifecycle.LifecycleOwner,
) {
    val device = ui.cloudDevice
    // No refresh / auto-sync before first-run consent.
    if (device != null && ui.consentAccepted) {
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
        LaunchedEffect(session) {
            viewModel.playbackState.map(::playbackMark).distinctUntilChanged().runningFold(
                null as Pair<PlaybackMark?, PlaybackMark>?,
            ) { last, next -> last?.second to next }.collect { change ->
                val (last, next) = change ?: return@collect
                // Reading the saved queue at start is not something the user did.
                if (last != null && (last.song != null || next.playing)) actions.playbackTouched()
            }
        }
        LaunchedEffect(session) { session.history.collect { actions.history = it } }
        LaunchedEffect(session) { session.continuation.collect { actions.continuation = it } }
        if (actions.confirmed && actions.prefs.autoSyncEnabled) {
            LaunchedEffect(owner, actions.prefs) {
                owner.lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) {
                    val network = app.repository.network
                    fun usable() = network.now().let { it.online && (it.wifi || !actions.prefs.wifiOnlySync) }
                    val connectivity = network.state.map {
                        if (it.online && (it.wifi || !actions.prefs.wifiOnlySync)) it.network else null
                    }.distinctUntilChanged()
                    launch {
                        connectivity.drop(1).filterNotNull().collect { actions.networkIsBack() }
                    }
                    // Changes of other devices only come when asked for.
                    val clock = flow {
                        while (true) {
                            // A failed system callback registration must not freeze the offline state.
                            network.now()
                            emit(Unit)
                            delay(PULL_EVERY_MS)
                        }
                    }
                    val library = viewModel.ui.map {
                        listOf(it.playlists, it.favoriteKeys, it.activePlaylistTracks, it.recentEntries.firstOrNull(),
                            it.lyricsPrefs.trackOffsetsMs, it.themePreference, it.sourcePacks)
                    }.distinctUntilChanged()
                    val playback = viewModel.playbackState.map {
                        if (actions.prefs.syncProgress || actions.prefs.syncQueue) playbackMark(it) else null
                    }.distinctUntilChanged()
                    combine(connectivity, library, playback, snapshotFlow { actions.status.nextRetryAtMs }, clock) {
                            online, _, _, retry, _ -> online to retry
                    }.collectLatest { (online, _) ->
                        delay(2500)
                        actions.refresh()
                        if (online == null || actions.status.isStopped) return@collectLatest
                        delay((actions.status.nextRetryAtMs - System.currentTimeMillis()).coerceIn(0L, 1_800_000L))
                        if (!usable() || actions.status.isStopped) return@collectLatest
                        if (actions.confirmed && actions.prefs.autoSyncEnabled && !viewModel.ui.value.isSyncing) {
                            actions.autoSync()
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun CloudBackupHost(actions: CloudActions, app: CloudyApp, device: CloudDevice?) {
    var exporting by rememberSaveable { mutableStateOf<String?>(null) }
    val createDocument = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/json")) { uri ->
        val name = exporting
        exporting = null
        if (uri != null && name != null) {
            actions.backupOpen = true
            actions.exportBackup(app.contentResolver, uri, name)
        }
    }
    val openDocument = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) {
            actions.backupOpen = true
            actions.previewImport(app.contentResolver, uri)
        }
    }
    if (actions.backupOpen) {
        val close = {
            if (!actions.busy) {
                actions.backupOpen = false
                actions.selected = null
                actions.snapshot = null
            }
        }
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
                onImportBackup = { openDocument.launch(arrayOf("application/json", "text/plain", "application/octet-stream")) },
                onExportBackup = {
                    exporting = it.fileName
                    createDocument.launch(it.fileName)
                },
                onDeleteBackup = actions::deleteBackup,
                onSyncCloudProfileNow = actions::upload,
                onPreviewCloudRestore = actions::previewCloud,
                onSelectLocalBackup = actions::selectFile,
                onConfirmRestoreLocal = actions::restore,
                onConfirmRestoreCloud = { actions.restore(null, it) },
                onDismissPreview = {
                    if (!actions.busy) {
                        actions.selected = null
                        actions.snapshot = null
                    }
                },
            )
        }
    }
}
