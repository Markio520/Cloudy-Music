package com.markio520.cloudymusic

import com.markio520.cloudymusic.ui.screens.WidgetPickerSheet
import com.markio520.cloudymusic.ui.screens.SleepTimerSheet
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.rememberScrollState
import com.markio520.cloudymusic.ui.screens.UpdateProgressDialog
import com.markio520.cloudymusic.ui.UpdateStep
import com.markio520.cloudymusic.ui.DownloadNotificationRow
import com.markio520.cloudymusic.ui.AskForDownloadNotifications
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.components.LocalCoveredByPlayer
import com.markio520.cloudymusic.ui.NavigationPages
import com.markio520.cloudymusic.ui.components.MotionPolicy
import com.markio520.cloudymusic.ui.components.Motion
import com.markio520.cloudymusic.ui.components.LocalReduceMotion
import com.markio520.cloudymusic.ui.components.LocalCalmMotion
import com.markio520.cloudymusic.ui.theme.UiPrefs
import com.markio520.cloudymusic.ui.theme.MotionLevel
import com.markio520.cloudymusic.ui.theme.LocalUiPrefs
import androidx.compose.ui.MotionDurationScale
import androidx.compose.ui.platform.compositionContext
import androidx.compose.ui.platform.createLifecycleAwareWindowRecomposer
import androidx.compose.runtime.CompositionLocalProvider
import android.content.Intent
import android.content.pm.PackageManager
import android.Manifest
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.ime
import androidx.compose.ui.platform.LocalDensity
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.player.EnhancedQueueSheet
import com.markio520.cloudymusic.ui.components.AddToPlaylistFlow
import com.markio520.cloudymusic.ui.player.PlayerMoreBottomSheet
import com.markio520.cloudymusic.ui.components.PlaylistExportBottomSheet
import com.markio520.cloudymusic.ui.components.TrackActionBottomSheet
import com.markio520.cloudymusic.ui.screens.DownloadsScreen
import com.markio520.cloudymusic.ui.screens.PlaylistImportManageScreen
import com.markio520.cloudymusic.ui.screens.PlaylistImportSheet
import com.markio520.cloudymusic.ui.screens.RecentPlaysScreen
import com.markio520.cloudymusic.ui.screens.ScanManageScreen
import com.markio520.cloudymusic.ui.screens.TrackDetailSheet
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.viewModels
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Snackbar
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarResult
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.derivedStateOf
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.draw.clip
import androidx.compose.ui.Modifier
import androidx.compose.foundation.layout.size
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import androidx.core.content.ContextCompat
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.data.PLAYLIST_LIMIT
import com.markio520.cloudymusic.data.SOURCE_LIMIT
import com.markio520.cloudymusic.data.displayName
import com.markio520.cloudymusic.data.readDocument
import com.markio520.cloudymusic.data.readDocumentText
import com.markio520.cloudymusic.ui.AppOverlay
import com.markio520.cloudymusic.ui.PlaylistExportRequest
import com.markio520.cloudymusic.ui.components.LocalInstalledSources
import com.markio520.cloudymusic.data.local.LibraryManager
import com.markio520.cloudymusic.data.local.ScanStart
import com.markio520.cloudymusic.data.local.scanStart
import com.markio520.cloudymusic.ui.ImportTask
import com.markio520.cloudymusic.ui.MusicPage
import com.markio520.cloudymusic.ui.screens.*
import com.markio520.cloudymusic.overlay.FloatingLyricsConfig
import com.markio520.cloudymusic.system.OutputSwitcher
import com.markio520.cloudymusic.overlay.FloatingLyricsPermission
import com.markio520.cloudymusic.system.NotificationAccess
import com.markio520.cloudymusic.system.SystemShareAndShortcuts as Sharing
import kotlinx.coroutines.flow.first
import com.markio520.cloudymusic.ui.components.AddMusicSheet
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CapsuleBottomBar
import com.markio520.cloudymusic.ui.components.FloatingMiniPlayer
import com.markio520.cloudymusic.ui.components.LocalBackdrop
import com.markio520.cloudymusic.ui.components.LocalMessageHosts
import com.markio520.cloudymusic.ui.components.MessageHosts
import com.markio520.cloudymusic.ui.components.ActionNotice
import com.markio520.cloudymusic.ui.components.PageMessages
import com.markio520.cloudymusic.ui.components.LocalSheetBackdrop
import com.markio520.cloudymusic.ui.components.LocalSceneFallbackSink
import com.markio520.cloudymusic.ui.components.backdropSource
import com.markio520.cloudymusic.ui.components.rememberBackdrop
import com.markio520.cloudymusic.ui.MainTab
import com.markio520.cloudymusic.ui.MainViewModel
import com.markio520.cloudymusic.ui.player.NowPlayingScreen
import com.markio520.cloudymusic.ui.screens.DiscoverScreen
import com.markio520.cloudymusic.ui.screens.RECENT_ADDED_WINDOW_DAYS
import com.markio520.cloudymusic.data.discovery.AutoSmartPlaylistType
import com.markio520.cloudymusic.ui.screens.LibraryScreen
import com.markio520.cloudymusic.ui.screens.MineScreen
import com.markio520.cloudymusic.ui.screens.PlaylistDetailScreen
import com.markio520.cloudymusic.ui.screens.PrivateCloudScreen
import com.markio520.cloudymusic.ui.screens.QrScannerScreen
import com.markio520.cloudymusic.ui.screens.SearchScreen
import com.markio520.cloudymusic.ui.screens.SettingsScreen
import com.markio520.cloudymusic.ui.screens.SourcesScreen
import com.markio520.cloudymusic.data.docs.BundledDoc
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CoverPaletteExtractor
import com.markio520.cloudymusic.ui.theme.applySystemBars
import com.markio520.cloudymusic.ui.theme.systemBarLook
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** Keep one window recomposer. Even animations without a Cloudy-specific flag follow the live scale. */
@OptIn(androidx.compose.ui.InternalComposeUiApi::class, androidx.compose.ui.ExperimentalComposeUiApi::class)
private fun ComponentActivity.installMotionScale(prefs: UiPrefs) {
    val scale = object : MotionDurationScale {
        override val scaleFactor get() = prefs.animationScale
    }
    window.decorView.compositionContext = window.decorView.createLifecycleAwareWindowRecomposer(scale, lifecycle)
}

private const val PENDING_EXPORT = "pending-export.txt"
private const val PENDING_LYRICS = "pending_lyrics.lrc"

class MainActivity : ComponentActivity() {

    private val viewModel: MainViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        window.setBackgroundDrawable(android.graphics.drawable.ColorDrawable((application as CloudyApp).startTheme.windowColor()))
        enableEdgeToEdge()
        if (savedInstanceState == null) {
            // No file picker can still be waiting for it.
            java.io.File(cacheDir, PENDING_EXPORT).delete()
        }
        viewModel.external.onLaunch(intent)
        val uiPrefs = UiPrefs(applicationContext)
        installMotionScale(uiPrefs)
        setContent {
            CloudyRoot(viewModel, uiPrefs)
        }
    }

    override fun onStart() {
        super.onStart()
        (application as CloudyApp).downloadBackground.onAppVisible()
        viewModel.playback.screenVisible = true
        viewModel.downloadManager.checkDownloadedFiles()
    }

    override fun onStop() {
        viewModel.playback.screenVisible = false
        super.onStop()
    }

    override fun onResume() {
        super.onResume()
        viewModel.music.recheckDaily()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        viewModel.external.onNew(intent)
    }
}

@Composable
private fun CloudyRoot(viewModel: MainViewModel, uiPrefs: UiPrefs) {
    val ui by viewModel.ui.collectAsStateWithLifecycle()
    // Low-frequency playback state and ~16Hz progress are split so progress ticks never churn CloudyRoot.
    val playbackState = viewModel.playbackState.collectAsStateWithLifecycle()
    val playback by playbackState
    val playbackProgress = viewModel.playback.progress.collectAsStateWithLifecycle()
    val downloadCounts by viewModel.downloadCounts.collectAsStateWithLifecycle()
    val downloadedKeys by viewModel.downloadedKeys.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val app = context.applicationContext as CloudyApp
    var audioPanel by rememberSaveable { mutableStateOf(false) }
    // 设置 → 定时关闭 / 桌面小组件
    var settingsSheet by rememberSaveable { mutableStateOf<String?>(null) }
    var diagnostics by rememberSaveable { mutableStateOf<String?>(null) }
    var canOverlay by remember { mutableStateOf(FloatingLyricsPermission.canDrawOverlays(context)) }
    // null until read: saving an edit of the defaults would overwrite the user's settings.
    var lyrics by remember { mutableStateOf<FloatingLyricsConfig?>(null) }
    val scope = rememberCoroutineScope()
    val overlayLauncher = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        canOverlay = FloatingLyricsPermission.canDrawOverlays(context)
        if (!canOverlay) {
            viewModel.showMessage("未授予悬浮窗权限，播放不受影响")
        } else scope.launch {
            val saved = withContext(Dispatchers.IO) { FloatingLyricsConfig.load(app.repository.db) }
            val enabled = saved.copy(enabled = true, locked = saved.locked && FloatingLyricsPermission.canLock(context))
            lyrics = enabled
            viewModel.saveFloatingLyrics(saved, enabled)
        }
    }
    fun offerUnlockNotifications() {
        viewModel.showAction("锁定后需通过通知解锁，请先允许悬浮歌词通知", "去设置") {
            runCatching { context.startActivity(FloatingLyricsPermission.notificationSettings(context)) }
                .onFailure { viewModel.showMessage("请在系统设置中开启悬浮歌词通知") }
        }
    }
    fun saveLyricsEdit(shown: FloatingLyricsConfig, edited: FloatingLyricsConfig) {
        lyrics = edited
        viewModel.saveFloatingLyrics(shown, edited)
    }
    val unlockPermission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (granted && FloatingLyricsPermission.canLock(context)) {
            lyrics?.let { saveLyricsEdit(it, it.copy(locked = true)) }
        } else offerUnlockNotifications()
    }
    fun updateFloatingLyrics(edited: FloatingLyricsConfig) {
        val shown = lyrics ?: return
        if (edited.locked && !shown.locked && !FloatingLyricsPermission.canLock(context)) {
            if (Build.VERSION.SDK_INT >= 33 && NotificationAccess.current(context) == NotificationAccess.CAN_ASK) {
                unlockPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
            } else offerUnlockNotifications()
            return
        }
        saveLyricsEdit(shown, edited)
    }
    LaunchedEffect(ui.activeOverlay, ui.isPlayerExpanded) {
        if (ui.activeOverlay == AppOverlay.SETTINGS || ui.activeOverlay == AppOverlay.DESKTOP_LYRICS_SETTINGS || ui.isPlayerExpanded) {
            canOverlay = FloatingLyricsPermission.canDrawOverlays(context)
            lyrics = withContext(Dispatchers.IO) { FloatingLyricsConfig.load(app.repository.db) }
        }
    }
    val messages = remember { MessageHosts() }

    var showAddMusic by rememberSaveable { mutableStateOf(false) }
    var showQrScanner by rememberSaveable { mutableStateOf(false) }
    val sheets = viewModel.sheets
    var trackToAddToPlaylist by sheets::trackToAdd
    val requestBatchAdd: (List<TrackItem>, () -> Unit) -> Unit = sheets::addTracks
    var actionSheetTrack by sheets::actionTrack
    var detailSheetTrack by sheets::detailTrack
    var playerMorePanel by sheets::playerPanel
    var exportRequest by sheets::export
    // The file picker can outlive this screen, so what it is for has to survive a restart.
    var pendingExport by rememberSaveable { mutableStateOf<String?>(null) }
    var pendingCoverPlaylistId by rememberSaveable { mutableStateOf<String?>(null) }
    var pendingLyricsKey by rememberSaveable { mutableStateOf<String?>(null) }
    var queueOpen by rememberSaveable { mutableStateOf(false) }
    val currentTrack = playback.currentTrack
    // Hold the last palette until this cover resolves. A new key cancels any stale load.
    var ambient by remember {
        mutableStateOf(CoverPaletteExtractor.fallbackFor(""))
    }
    LaunchedEffect(currentTrack?.identityKey, currentTrack?.coverUri) {
        val track = currentTrack ?: return@LaunchedEffect
        val uri = track.coverUri.takeIf { it.isNotBlank() }
        ambient = uri?.let { CoverPaletteExtractor.load(context, it) }
            ?: CoverPaletteExtractor.fallbackFor(track.title + track.artist)
    }
    LaunchedEffect(playback.queue.isEmpty(), playback.queueUndo == null) {
        if (playback.queue.isEmpty() && playback.queueUndo == null) {
            queueOpen = false
        }
    }
    LaunchedEffect(currentTrack == null) {
        if (currentTrack == null && ui.isPlayerExpanded) {
            viewModel.closePlayer()
        }
    }

    fun openWebPage(url: String) {
        runCatching {
            context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)).addCategory(Intent.CATEGORY_BROWSABLE))
        }.onFailure { viewModel.showMessage("没有可打开链接的浏览器") }
    }

    fun denied(permission: String, message: String, alwaysSettings: Boolean = false) {
        val canAsk = (context as? ComponentActivity)?.shouldShowRequestPermissionRationale(permission) == true
        scope.launch {
            val result = messages.snackbar.showSnackbar(
                message, actionLabel = if (canAsk && !alwaysSettings) null else "应用设置", duration = SnackbarDuration.Long,
            )
            if (result == SnackbarResult.ActionPerformed) {
                context.startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:${context.packageName}")))
            }
        }
    }

    AskForDownloadNotifications(downloading = ui.consentAccepted && downloadCounts.active > 0)

    // Snackbar feedback observer
    LaunchedEffect(ui.snackbarMessage, ui.snackbarAction) {
        val msg = ui.snackbarMessage ?: return@LaunchedEffect
        val action = ui.snackbarAction
        val second = viewModel.music.feedbackArtistAction(action?.second)?.let { (label, run) ->
            label to { if (viewModel.consumeSnackbar(msg, action)) run() }
        }
        val result = messages.snackbar.showSnackbar(ActionNotice(msg, action?.first, second))
        // Consume only this notice before its action can post a new one.
        if (viewModel.consumeSnackbar(msg, action) && result == SnackbarResult.ActionPerformed) {
            action?.second?.invoke()
        }
    }
    LaunchedEffect(playback.errorMessage) {
        val err = playback.errorMessage ?: return@LaunchedEffect
        // The open player shows the same error in its own banner. The error itself stays until a retry
        // works, the song changes or the banner is closed, so 重试 is still there later.
        if (!viewModel.ui.value.isPlayerExpanded) messages.snackbar.showSnackbar(err)
    }

    // Scoped Storage audio permission launcher
    val audioPermission = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
        Manifest.permission.READ_MEDIA_AUDIO
    } else {
        Manifest.permission.READ_EXTERNAL_STORAGE
    }
    var scanWaiting by rememberSaveable { mutableStateOf(true) }
    fun startScan(incremental: Boolean, justDenied: Boolean, ask: () -> Unit) {
        val granted = ContextCompat.checkSelfPermission(context, audioPermission) == PackageManager.PERMISSION_GRANTED
        when (scanStart(granted, justDenied, viewModel.ui.value.scanConfig.folders.any { it.enabled })) {
            ScanStart.ASK -> ask()
            ScanStart.EVERYTHING -> viewModel.rescanManagedFolders(incremental)
            ScanStart.FOLDERS_ONLY -> {
                viewModel.rescanManagedFolders(incremental)
                denied(audioPermission, "没有音频权限，只扫描选过的文件夹", alwaysSettings = true)
            }
            ScanStart.NOTHING -> denied(audioPermission, "扫描音乐需要音频权限，也可以手动选择文件", alwaysSettings = true)
        }
    }
    val audioPermLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { startScan(scanWaiting, justDenied = true) {} }
    // The one way into a scan from every button.
    val requestScan: (Boolean) -> Unit = { incremental ->
        scanWaiting = incremental
        startScan(incremental, justDenied = false) { audioPermLauncher.launch(audioPermission) }
    }

    // Camera permission launcher for QR code pairing
    val cameraPermLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { granted ->
        if (granted) showQrScanner = true else denied(Manifest.permission.CAMERA, "扫码需要相机权限，也可以粘贴配对链接")
    }
    val openQrScanner = {
        if (ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) {
            showQrScanner = true
        } else {
            cameraPermLauncher.launch(Manifest.permission.CAMERA)
        }
    }

    // SAF audio multi-picker
    val safAudioPicker = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenMultipleDocuments(),
    ) { uris ->
        if (uris.isNotEmpty()) viewModel.importSafAudio(uris)
    }

    // SAF folder tree picker (recursive folder import)
    val safFolderPicker = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocumentTree(),
    ) { treeUri ->
        if (treeUri != null) viewModel.addScanFolder(treeUri)
    }

    val downloadDirPicker = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocumentTree(),
    ) { treeUri ->
        if (treeUri != null) viewModel.setDownloadFolderTree(treeUri)
    }

    val scanFolderPicker = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocumentTree(),
    ) { treeUri ->
        if (treeUri != null) viewModel.addScanFolder(treeUri)
    }

    val excludeFolderPicker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocumentTree()) { uri ->
        if (uri != null) {
            val path = runCatching {
                com.markio520.cloudymusic.data.local.excludedTreePath(android.provider.DocumentsContract.getTreeDocumentId(uri))
            }.getOrNull()
            if (path.isNullOrBlank()) viewModel.showMessage("无法识别此目录，请输入文件夹名称或路径")
            else viewModel.addExcludedFolders(listOf(path))
        }
    }

    // Photo picker (falls back to ACTION_OPEN_DOCUMENT on API 28–32; no storage permission needed).
    val sceneImagePicker = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) viewModel.importSceneImage(uri)
    }
    val avatarPicker = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) viewModel.importAvatar(uri)
    }
    val imageOnly = androidx.activity.result.PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)
    val sceneSource = remember(ui.scene, ui.sceneUserImages, currentTrack?.coverUri) {
        com.markio520.cloudymusic.data.scene.resolveSceneSource(
            selection = ui.scene,
            userImageFile = { id -> if (id in ui.sceneUserImages) viewModel.sceneUserFile(id) else null },
            coverUri = currentTrack?.coverUri,
        )
    }

    val customCoverPicker = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocument(),
    ) { uri ->
        val plId = pendingCoverPlaylistId
        pendingCoverPlaylistId = null
        if (uri != null && plId != null) {
            viewModel.setPlaylistCover(plId, uri)
        }
    }

    val localLyricsPicker = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocument(),
    ) { uri ->
        val target = pendingLyricsKey
        pendingLyricsKey = null
        if (uri != null && target != null) {
            viewModel.bindLocalLyricsFile(target, uri)
        }
    }

    // The lyrics to save wait in a file: the system picker may outlive this process.
    val lyricsExporter = rememberLauncherForActivityResult(
        ActivityResultContracts.CreateDocument("application/octet-stream"),
    ) { uri ->
        if (uri != null) {
            scope.launch {
                val saved = withContext(Dispatchers.IO) {
                    runCatching {
                        context.contentResolver.openOutputStream(uri, "wt")!!.use { out ->
                            java.io.File(context.cacheDir, PENDING_LYRICS).inputStream().use { it.copyTo(out) }
                        }
                    }.isSuccess
                }
                viewModel.showMessage(if (saved) "歌词已导出" else "导出歌词失败")
            }
        }
    }

    val exportFileCreator = rememberLauncherForActivityResult(
        ActivityResultContracts.CreateDocument("*/*"),
    ) { uri ->
        val export = java.io.File(context.cacheDir, PENDING_EXPORT)
        val waiting = pendingExport
        pendingExport = null
        if (uri != null && waiting != null) {
            scope.launch {
                val content = withContext(Dispatchers.IO) {
                    runCatching { export.readText() }.getOrNull().also { export.delete() }
                }
                    ?: return@launch viewModel.showMessage("导出失败：内容已丢失，请重新导出")
                val res = com.markio520.cloudymusic.data.PlaylistExporter.writeExportToUri(context, uri, content)
                viewModel.showMessage(if (res.isSuccess) "已导出歌单，$waiting" else "导出失败：${res.exceptionOrNull()?.message ?: "无法写入"}")
            }
        } else export.delete()
    }

    val copyM3u8: (String, List<TrackItem>) -> Unit = { name, tracks ->
        scope.launch {
            val format = com.markio520.cloudymusic.data.ExportFormat.M3U8
            if (tracks.isEmpty()) return@launch viewModel.showMessage("没有可复制的歌曲")
            val export = com.markio520.cloudymusic.data.PlaylistExporter.export(context, name, format, tracks)
            val res = export.data ?: return@launch viewModel.showMessage(export.error)
            val summary = com.markio520.cloudymusic.data.PlaylistExporter.summary(res)
            if (com.markio520.cloudymusic.data.PlaylistExporter.fitsClipboard(res.content)) {
                val cm = context.getSystemService(android.content.Context.CLIPBOARD_SERVICE) as android.content.ClipboardManager
                cm.setPrimaryClip(android.content.ClipData.newPlainText(name, res.content))
                viewModel.showMessage("已复制歌单，$summary")
            } else {
                Sharing.sharePlaylistFile(context, name, res.content, format.extension, format.mimeType)
                    .onSuccess { viewModel.showMessage("改为分享文件，$summary") }
                    .onFailure { viewModel.showMessage("无法分享歌单文件") }
            }
        }
    }

    fun readDocument(uri: Uri, limit: Int, onRead: (String) -> Unit) {
        scope.launch {
            val text = withContext(Dispatchers.IO) {
                runCatching { context.contentResolver.openInputStream(uri)?.use { it.readDocumentText(limit) } }.getOrNull()
            }
            if (text.isNullOrBlank()) viewModel.showMessage("文件为空、不可读或超出大小限制") else onRead(text)
        }
    }
    val sourcePackPicker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) readDocument(uri, SOURCE_LIMIT, viewModel::previewSourceContent)
    }
    var showPlaylistImport by rememberSaveable { mutableStateOf(false) }
    var playlistImportText by rememberSaveable { mutableStateOf("") }
    val playlistImportPicker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri == null) {
            viewModel.setPendingReimportPlaylist(null)
            return@rememberLauncherForActivityResult
        }
        scope.launch {
            val file = withContext(Dispatchers.IO) {
                runCatching { context.contentResolver.openInputStream(uri)?.use { it.readDocument(PLAYLIST_LIMIT) } }.getOrNull()
                    ?.let { it to context.contentResolver.displayName(uri) }
            }
            if (file == null || file.first.isEmpty()) viewModel.showMessage("文件为空、不可读或超出大小限制")
            else viewModel.previewPlaylistFile(file.first, file.second)
        }
    }

    // Back order: QR scanner → player → top sub-page → other tab back to 首页 → leave the app.
    BackHandler(enabled = ui.isPlayerExpanded || showQrScanner || (ui.activeOverlay == AppOverlay.NONE && ui.canNavigateBack)) {
        when {
            showQrScanner -> showQrScanner = false
            ui.isPlayerExpanded -> viewModel.closePlayer()
            else -> viewModel.navigateBack()
        }
    }

    androidx.compose.runtime.DisposableEffect(uiPrefs, context) {
        val observer = object : android.database.ContentObserver(android.os.Handler(android.os.Looper.getMainLooper())) {
            override fun onChange(selfChange: Boolean) = uiPrefs.refreshSystemScale()
        }
        val resolver = context.contentResolver
        runCatching {
            resolver.registerContentObserver(Settings.Global.getUriFor(Settings.Global.ANIMATOR_DURATION_SCALE), false, observer)
        }
        onDispose { runCatching { resolver.unregisterContentObserver(observer) } }
    }
    val motion = uiPrefs.motion
    val fontFamily = remember(uiPrefs.fontRevision) { uiPrefs.fontFamily() }
    val systemDensity = LocalDensity.current
    val scale = uiPrefs.fontScale
    val density = remember(systemDensity, scale) {
        androidx.compose.ui.unit.Density(systemDensity.density, systemDensity.fontScale * scale)
    }
    val reduceMotion = MotionPolicy.reduceMotion(uiPrefs.animationScale)
    // Both bars can be visible during a page change. Keep their expansion origins separate.
    var playerOrigin by remember { mutableStateOf<androidx.compose.ui.geometry.Rect?>(null) }
    var discBounds by remember { mutableStateOf<androidx.compose.ui.geometry.Rect?>(null) }
    var miniCoverBounds by remember { mutableStateOf<androidx.compose.ui.geometry.Rect?>(null) }
    val playerDrag = remember { com.markio520.cloudymusic.ui.player.PlayerDragState() }
    CompositionLocalProvider(
        LocalUiPrefs provides uiPrefs, LocalDensity provides density,
        LocalReduceMotion provides reduceMotion, LocalCalmMotion provides (motion == MotionLevel.CALM),
        LocalMessageHosts provides messages,
    ) {
    CloudyMusicTheme(
        preference = ui.themePreference,
        accentPreset = ui.accentPreset,
        material = ui.surfaceMaterial,
        coverAccentLight = currentTrack?.let { ambient.accentLight },
        coverAccentDark = currentTrack?.let { ambient.accentDark },
        customAccent = androidx.compose.ui.graphics.Color(ui.accentCustom),
        fontFamily = fontFamily,
    ) {
        val c = CloudyTheme.colors
        val barLook = systemBarLook(
            darkPage = c.isDark || ui.isPlayerExpanded || showQrScanner,
            sceneUnderStatusBar = ui.selectedTab == MainTab.HOME && ui.activeOverlay == AppOverlay.NONE,
        )
        LaunchedEffect(barLook) { (context as? ComponentActivity)?.applySystemBars(barLook) }

        val currentProgress: () -> Float = remember(playbackState, playbackProgress) {
            {
                val st = playbackState.value
                st.currentTrack?.let { cur ->
                    val dur = st.durationMs.coerceAtLeast(cur.durationMs).coerceAtLeast(1L)
                    (playbackProgress.value.positionMs.toFloat() / dur.toFloat()).coerceIn(0f, 1f)
                } ?: 0f
            }
        }
        // Once the player has fully opened, animations underneath it stop.
        var playerCovers by remember { mutableStateOf(false) }
        LaunchedEffect(ui.isPlayerExpanded) {
            if (ui.isPlayerExpanded) kotlinx.coroutines.delay(Motion.PLAYER.toLong())
            playerCovers = ui.isPlayerExpanded
        }

        val cloud = rememberCloudActions(viewModel, ui)
        val isPrimaryPage = ui.activeOverlay == AppOverlay.NONE
        val navigationPadding = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
        val primaryBottomPadding = 100.dp + navigationPadding
        val bottomPaddingOf: (AppOverlay) -> androidx.compose.ui.unit.Dp = {
            (if (it.miniPlayer && currentTrack != null) 96.dp else 12.dp) + navigationPadding
        }

        val openFavorites = {
            viewModel.openVirtualCollection(
                id = "virtual_likes",
                title = "我喜欢的音乐",
                subtitle = "${ui.favoriteTracks.size} 首红心私藏",
                tracks = ui.favoriteTracks,
            )
        }
        val pinPlaylist: (com.markio520.cloudymusic.model.PlaylistItem) -> Unit = { playlist ->
            val requested = Sharing.pinPlaylistShortcut(context, playlist).getOrDefault(false)
            if (!requested) viewModel.showMessage("当前桌面不支持固定歌单快捷方式")
        }
        // 搜索 → 浏览曲库 → 歌手 / 专辑 opens that 音乐库 segment once.
        var librarySegmentRequest by remember { mutableStateOf<String?>(null) }
        val browseLibrary: (String) -> Unit = { segment ->
            librarySegmentRequest = segment
            viewModel.selectTab(MainTab.LIBRARY)
        }
        // Search is both the 搜索 tab (onBack = null) and a pushable sub-page.
        val searchPage: @Composable (ui: MainUiState, onBack: (() -> Unit)?) -> Unit = { ui, onBack ->
                    val discovery by viewModel.discovery.context.collectAsStateWithLifecycle()
                    SearchScreen(
                        discoveryContext = discovery,
                        onOpenArtist = viewModel::openArtist,
                        onOpenAlbumDetail = viewModel::openMusicPage,
                        onOpenPlaylist = viewModel::openPlaylist,
                        onOpenFolder = { path ->
                            val tracks = discovery.tracks.filter { discovery.folderOf(it) == path }
                            viewModel.openVirtualCollection("folder:$path", path, "${tracks.size} 首", tracks)
                        },
                        ui = ui,
                        currentPlayingKey = currentTrack?.identityKey,
                        isPlaying = playback.isPlaying,
                        bottomContentPadding = if (onBack == null) primaryBottomPadding else bottomPaddingOf(AppOverlay.SEARCH),
                        onBack = onBack,
                        onQueryChange = viewModel::updateSearchQuery,
                        onSelectScope = viewModel::setSearchScope,
                        onSearchSubmit = viewModel::executeRemoteSearch,
                        onTapResult = { list, i -> viewModel.tapSong(list, i, keepsQueue = true) },
                        onClearHistory = viewModel::clearSearchHistory,
                        onRemoveHistory = viewModel::removeSearchHistory,
                        onPlayTracks = viewModel::playTracks,
                        onOpenSources = { viewModel.openOverlay(AppOverlay.SOURCES) },
                        onAddMusic = { showAddMusic = true },
                        onResultUsed = viewModel::rememberSearch,
                        onOpenAlbum = { album ->
                            viewModel.openVirtualCollection(
                                id = "album_${album.name}",
                                title = album.name,
                                subtitle = "${album.artist} · ${album.tracks.size} 首",
                                tracks = album.tracks,
                                coverUri = album.coverUri,
                            )
                        },
                        onToggleFavorite = viewModel::toggleFavorite,
                        onPlayNext = viewModel::playNext,
                        onRequestAddToPlaylist = { trackToAddToPlaylist = it },
                        onOpenTrackActions = { actionSheetTrack = it },
                        onBatchPlayNext = viewModel::batchPlayNext,
                        onAppendToQueue = viewModel::appendToQueue,
                        onBatchFavorite = viewModel::batchSmartToggleFavorite,
                        onBatchAddToPlaylist = requestBatchAdd,
                        onBatchDownload = viewModel::downloadTracks,
                        onBrowseArtists = { browseLibrary("artists") },
                        onBrowseAlbums = { browseLibrary("albums") },
                        onBrowseFolders = { viewModel.openOverlay(AppOverlay.LIBRARY_FOLDERS) },
                        onBrowseSmartPlaylists = { viewModel.openOverlay(AppOverlay.SMART_PLAYLISTS) },
                    )
        }
        // Folder / source browsers moved out of 音乐库 into 本地与扫描 / 音源管理.
        val libraryListings = remember { mutableMapOf<String, com.markio520.cloudymusic.ui.screens.LibraryListing>() }
        val libraryBrowser: @Composable (MainUiState, LibraryBrowse) -> Unit = { ui, browse ->
            LibraryScreen(
                listingCache = libraryListings,
                playStats = viewModel.music.stats,
                ui = ui,
                currentPlayingKey = currentTrack?.identityKey,
                isPlaying = playback.isPlaying,
                bottomContentPadding = bottomPaddingOf(ui.activeOverlay),
                onQueryChange = viewModel::updateLibraryQuery,
                onAddMusic = { showAddMusic = true },
                onScan = { requestScan(true) },
                onOpenPrivateCloud = { viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD) },
                onPlayTracks = viewModel::playTracks,
                onTapTrack = { t, i -> viewModel.tapSong(t, i) },
                onOpenAlbum = { viewModel.openMusicPage(MusicPage.Album(it)) },
                onOpenArtistCollection = { artist, _ -> viewModel.openArtist(artist) },
                onOpenSourceCollection = { sourceName, tracks ->
                    viewModel.openVirtualCollection(
                        id = "source_$sourceName",
                        title = sourceName,
                        subtitle = "${tracks.size} 首本地音频",
                        tracks = tracks,
                    )
                },
                onToggleFavorite = viewModel::toggleFavorite,
                onPlayNext = viewModel::playNext,
                onBatchPlayNext = viewModel::batchPlayNext,
                onRequestAddToPlaylist = { trackToAddToPlaylist = it },
                onUpdateCategoryPrefs = viewModel::updateCategorySortFilter,
                onAppendToQueue = viewModel::appendToQueue,
                onBatchFavorite = viewModel::batchSmartToggleFavorite,
                onBatchAddToPlaylist = requestBatchAdd,
                onBatchDownload = viewModel::downloadTracks,
                onBatchRemoveFromLibrary = { list -> viewModel.removeTracksFromLibrary(list.map { it.identityKey }) },
                onOpenTrackActions = { actionSheetTrack = it },
                browse = browse,
                onBack = viewModel::closeOverlay,
            )
        }

        // Glass chrome (capsule nav, mini player, sheets) blurs whatever page is behind it.
        val backdrop = rememberBackdrop()
        val screenBackdrop = rememberBackdrop()
        val canBlur = remember(context) { com.markio520.cloudymusic.ui.components.supportsRenderEffectBlur(context) }
        val recordPageBackdrop = canBlur && ui.surfaceMaterial != com.markio520.cloudymusic.model.SurfaceMaterial.SOLID && !ui.isPlayerExpanded
        val installedSources = remember(ui.sourcePacks, ui.sourcesReady) {
            if (ui.sourcesReady) ui.sourcePacks.flatMapTo(hashSetOf()) { it.sourceIds } else null
        }
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(c.background)
                // Only the first-run consent card blurs the whole screen; stop recording it afterwards.
                .then(if (ui.consentAccepted) Modifier else Modifier.backdropSource(screenBackdrop, recordLayer = canBlur)),
        ) {
          CompositionLocalProvider(LocalInstalledSources provides installedSources, LocalBackdrop provides null, LocalSheetBackdrop provides screenBackdrop, LocalSceneFallbackSink provides backdrop, LocalCoveredByPlayer provides playerCovers) {
            NavigationPages(
                state = ui,
                backEnabled = !showQrScanner && !ui.isPlayerExpanded,
                onBack = { expected -> if (viewModel.ui.value.pageKey == expected) viewModel.navigateBack() },
                modifier = Modifier.fillMaxSize().backdropSource(backdrop, recordLayer = recordPageBackdrop),
            ) { ui ->
            val isPrimaryPage = ui.activeOverlay == AppOverlay.NONE
            val subPageBottomPadding = bottomPaddingOf(ui.activeOverlay)
            Box(Modifier.fillMaxSize().background(c.background)) {
            // Primary Tabs (首页 / 音乐库 / 搜索 / 我的)
            if (isPrimaryPage) {
                when (ui.selectedTab) {
                    MainTab.HOME -> {
                        DiscoverScreen(
                            home = viewModel.homeLibrary.collectAsStateWithLifecycle().value,
                            ui = ui,
                            currentPlayingKey = currentTrack?.identityKey,
                            isPlaying = playback.isPlaying,
                            bottomContentPadding = primaryBottomPadding,
                            sceneSource = sceneSource,
                            sceneDynamic = ui.scene.dynamic,
                            recommendedTracks = viewModel.music.daily.collectAsStateWithLifecycle().value,
                            avatarFile = if (ui.avatarStamp > 0L) viewModel.sceneStore.avatarFile else null,
                            onOpenMine = { viewModel.selectTab(MainTab.MINE) },
                            onPlayDaily = { tracks -> viewModel.playTracksFrom(tracks, 0, "daily") },
                            onOpenDailyList = { viewModel.openOverlay(AppOverlay.DAILY) },
                            onOpenFavorites = openFavorites,
                            onPlayPrivateFm = viewModel::playPrivateFm,
                            onOpenRecentAdded = { recent ->
                                if (recent.isEmpty()) {
                                    viewModel.openMusicPage(MusicPage.Auto(AutoSmartPlaylistType.RECENT_ADDED))
                                } else {
                                    viewModel.openVirtualCollection(
                                        id = "virtual_recent_added",
                                        title = "最近添加",
                                        subtitle = "近 ${RECENT_ADDED_WINDOW_DAYS} 天 · ${recent.size} 首",
                                        tracks = recent,
                                    )
                                }
                            },
                            onOpenLossless = { viewModel.openMusicPage(MusicPage.Auto(AutoSmartPlaylistType.LOSSLESS)) },
                            onOpenRecentPlays = {
                                viewModel.refreshExtendedMetadata()
                                viewModel.openOverlay(AppOverlay.RECENT_PLAYS)
                            },
                            onPlayRecent = { t, i -> viewModel.tapSong(t, i, keepsQueue = true) },
                            onToggleFavorite = viewModel::toggleFavorite,
                            onOpenTrackActions = { actionSheetTrack = it },
                            onAddMusic = { showAddMusic = true },
                            onOpenPrivateCloud = { viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD) },
                            onOpenScenePicker = viewModel::openScenePicker,
                            onScan = { requestScan(true) },
                        )
                    }

                    MainTab.LIBRARY -> {
                        LibraryScreen(
                            listingCache = libraryListings,
                            playStats = viewModel.music.stats,
                            ui = ui,
                            currentPlayingKey = currentTrack?.identityKey,
                            isPlaying = playback.isPlaying,
                            bottomContentPadding = primaryBottomPadding,
                            onQueryChange = viewModel::updateLibraryQuery,
                            onAddMusic = { showAddMusic = true },
                            onScan = { requestScan(true) },
                            onOpenPrivateCloud = { viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD) },
                            onPlayTracks = viewModel::playTracks,
                            onTapTrack = { t, i -> viewModel.tapSong(t, i) },
                            onOpenAlbum = { viewModel.openMusicPage(MusicPage.Album(it)) },
                            onOpenArtistCollection = { artist, _ -> viewModel.openArtist(artist) },
                            onOpenSourceCollection = { sourceName, tracks ->
                                viewModel.openVirtualCollection(
                                    id = "source_$sourceName",
                                    title = sourceName,
                                    subtitle = "${tracks.size} 首本地音频",
                                    tracks = tracks,
                                )
                            },
                            onToggleFavorite = viewModel::toggleFavorite,
                            onPlayNext = viewModel::playNext,
                            onBatchPlayNext = viewModel::batchPlayNext,
                            onRequestAddToPlaylist = { trackToAddToPlaylist = it },
                            onOpenScanManage = { viewModel.openOverlay(AppOverlay.SCAN_MANAGE) },
                            onUpdateCategoryPrefs = viewModel::updateCategorySortFilter,
                            onAppendToQueue = viewModel::appendToQueue,
                            onBatchFavorite = viewModel::batchSmartToggleFavorite,
                            onBatchAddToPlaylist = requestBatchAdd,
                            onBatchDownload = viewModel::downloadTracks,
                            onBatchRemoveFromLibrary = { list -> viewModel.removeTracksFromLibrary(list.map { it.identityKey }) },
                            onOpenTrackActions = { actionSheetTrack = it },
                            onOpenFavorites = openFavorites,
                            onOpenPlaylist = viewModel::openPlaylist,
                            onCreatePlaylist = viewModel::createPlaylist,
                            onRenamePlaylist = viewModel::renamePlaylist,
                            onDeletePlaylist = viewModel::deletePlaylist,
                            onImportPlaylist = {
                                viewModel.setPendingReimportPlaylist(null)
                                showPlaylistImport = true
                            },
                            onPinPlaylist = pinPlaylist,
                            onSortPlaylists = viewModel::setPlaylistSort,
                            onMovePlaylist = viewModel::movePlaylist,
                            requestedSegment = librarySegmentRequest,
                            onSegmentRequestHandled = { librarySegmentRequest = null },
                        )
                    }

                    MainTab.SEARCH -> searchPage(ui, null)

                    MainTab.MINE -> {
                        val showDownloads = rememberDownloadClick<Unit> { viewModel.openDownloads() }
                        MineScreen(
                            ui = ui,
                            bottomContentPadding = primaryBottomPadding,
                            onOpenQrScanner = openQrScanner,
                            onOpenSettings = { viewModel.openOverlay(AppOverlay.SETTINGS) },
                            onOpenPrivateCloud = { viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD) },
                            onOpenFavorites = openFavorites,
                            onOpenRecent = {
                                viewModel.refreshExtendedMetadata()
                                viewModel.openOverlay(AppOverlay.RECENT_PLAYS)
                            },
                            onOpenLocal = {
                                viewModel.openVirtualCollection(
                                    id = "virtual_local",
                                    title = "本地音乐",
                                    subtitle = "${ui.localTracks.size} 首本地音频",
                                    tracks = ui.localTracks,
                                )
                            },
                            onOpenDownloads = { viewModel.openOverlay(AppOverlay.DOWNLOADS) },
                            onOpenScanManage = { viewModel.openOverlay(AppOverlay.SCAN_MANAGE) },
                            onOpenListeningStats = { viewModel.openOverlay(AppOverlay.STATS) },
                            onOpenCloudBackup = cloud::openBackup,
                            activeDownloadCount = downloadCounts.active,
                            onOpenSources = { viewModel.openOverlay(AppOverlay.SOURCES) },
                            downloadedCount = downloadCounts.completed,
                            onOpenDownloaded = { showDownloads(Unit) },
                            listeningEvents = viewModel.music.ledger.collectAsStateWithLifecycle().value.events,
                            avatarFile = if (ui.avatarStamp > 0L) viewModel.sceneStore.avatarFile else null,
                            onPickAvatar = { avatarPicker.launch(imageOnly) },
                            onClearAvatar = viewModel::clearAvatar,
                            onSaveLocalNickname = viewModel::setLocalNickname,
                        )
                    }
                }

            }
            // Sub-Page Overlays (Search / Playlist Detail / Settings / Private Cloud / Sources)
            when (ui.activeOverlay) {
                AppOverlay.SEARCH -> searchPage(ui, viewModel::closeOverlay)

                AppOverlay.LIBRARY_FOLDERS, AppOverlay.LIBRARY_SOURCES -> libraryBrowser(
                    ui,
                    if (ui.activeOverlay == AppOverlay.LIBRARY_FOLDERS) LibraryBrowse.FOLDERS else LibraryBrowse.SOURCES,
                )

                AppOverlay.PLAYLIST_DETAIL -> {
                    val tracks = if (ui.activePlaylist != null) ui.activePlaylistTracks else ui.activeCollection?.tracks.orEmpty()
                    val pl = ui.activePlaylist
                    PlaylistDetailScreen(
                        playlists = ui.playlists,
                        onMergePlaylist = viewModel::mergePlaylists,
                        onMoveToPlaylist = viewModel::moveTracksToOtherPlaylist,
                        playlist = pl,
                        collection = ui.activeCollection,
                        tracks = tracks,
                        favoriteKeys = ui.favoriteKeys,
                        cloudConnected = ui.cloudDevice != null,
                        currentPlayingKey = currentTrack?.identityKey,
                        isPlaying = playback.isPlaying,
                        bottomContentPadding = subPageBottomPadding,
                        onBack = viewModel::closeOverlay,
                        onPlayTracks = viewModel::playTracks,
                        onToggleFavorite = viewModel::toggleFavorite,
                        onPlayNext = viewModel::playNext,
                        onBatchPlayNext = viewModel::batchPlayNext,
                        onRequestAddToPlaylist = { trackToAddToPlaylist = it },
                        onRemoveFromPlaylist = viewModel::removeTrackFromPlaylist,
                        onMoveTrack = viewModel::moveActivePlaylistTrack,
                        onPlayRow = { t, i -> viewModel.tapSong(t, i) },
                        onAddSongs = { songs, added -> pl?.let { viewModel.batchAddToPlaylist(it.id, songs, added) } },
                        choices = ui.localTracks,
                        onRenamePlaylist = viewModel::renamePlaylist,
                        onDeletePlaylist = viewModel::deletePlaylist,
                        onExportedNotice = viewModel::showMessage,
                        onCopyM3u8 = copyM3u8,
                        onResetCover = viewModel::resetPlaylistCover,
                        // 按此顺序保存 is the only caller of onSaveOrder (dragging in 调整顺序 goes through
                        // onMoveTrack instead), so it always gets the undo toast.
                        onSaveOrder = { songs: List<com.markio520.cloudymusic.model.TrackItem> ->
                            viewModel.saveOpenOrder(songs, announce = true)
                        }.takeIf { ui.openList != null },
                        playlistMeta = pl?.let { ui.playlistExtraMeta[it.id] },
                        hasImportRecord = pl != null && ui.playlistImportRecords.containsKey(pl.id),
                        removeUndo = ui.playlistRemoveUndo,
                        onUndoRemove = viewModel::undoPlaylistTrackRemove,
                        onDismissUndoRemove = viewModel::dismissPlaylistRemoveUndo,
                        onTogglePinPlaylist = { id, pin -> viewModel.updatePlaylistMeta(id, pinned = pin) },
                        onEditDescription = { id, desc -> viewModel.updatePlaylistMeta(id, description = desc) },
                        onPickCustomCover = { id ->
                            pendingCoverPlaylistId = id
                            customCoverPicker.launch(arrayOf("image/*"))
                        },
                        onDuplicatePlaylist = viewModel::duplicatePlaylist,
                        onDeduplicatePlaylist = viewModel::deduplicatePlaylist,
                        onOpenImportManage = { viewModel.openOverlay(AppOverlay.PLAYLIST_IMPORT_MANAGE) },
                        onAppendAllToQueue = viewModel::appendToQueue,
                        onRequestExportSheet = { name, full, filtered, selected ->
                            exportRequest = PlaylistExportRequest(name, full, filtered, selected)
                        },
                        onBatchFavorite = viewModel::batchSmartToggleFavorite,
                        onBatchAddToPlaylist = requestBatchAdd,
                        // 下载全部 keeps no confirm dialog; the toast gets an 撤销 instead (confirmed decision).
                        onBatchDownload = viewModel::downloadAllUndoable,
                        onBatchRemoveFromPlaylist = viewModel::batchRemoveFromPlaylist,
                        onOpenTrackActions = { actionSheetTrack = it },
                        playStats = viewModel.music.stats,
                    )
                }

                AppOverlay.SETTINGS -> {
                    val cacheStats by viewModel.downloadManager.cacheStats.collectAsStateWithLifecycle()
                    LaunchedEffect(Unit) { viewModel.downloadManager.scanCacheStats() }
                    SettingsScreen(
                        cacheBytes = cacheStats.totalCacheBytes,
                        onOpenStorage = { viewModel.openOverlay(AppOverlay.DOWNLOADS) },
                        onOpenProAudio = { audioPanel = true },
                        onOpenAbout = { viewModel.openOverlay(AppOverlay.ABOUT) },
                        ui = ui,
                        onBack = viewModel::closeOverlay,
                        onSelectTheme = viewModel::setThemePreference,
                        onSelectAccent = viewModel::setAccentPreset,
                        onSelectMaterial = viewModel::setSurfaceMaterial,
                        onOpenScenePicker = viewModel::openScenePicker,
                        onSelectStageStyle = viewModel::setStageStyle,
                        onToggleSwipeToSkip = viewModel::setSwipeToSkip,
                        onSetTapSongMode = viewModel::setTapSongMode,
                        fadeOnPlayPause = playback.fadeOnPlayPause,
                        onSetFadeOnPlayPause = viewModel.playback::setFadeOnPlayPause,
                        onExportDiagnostics = { scope.launch { diagnostics = viewModel.diagnostics() } },
                        onOpenPrivateCloud = { viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD) },
                        sleepTimerFlow = viewModel.sleepTimerState,
                        onOpenSleepTimer = { settingsSheet = "sleep" },
                        desktopLyricsOn = lyrics?.enabled == true,
                        onOpenDesktopLyrics = { viewModel.openOverlay(AppOverlay.DESKTOP_LYRICS_SETTINGS) },
                        onAddWidget = { settingsSheet = "widget" },
                        onPickAccent = viewModel::setCustomAccent,
                        onSetAudioQuality = viewModel::setAudioQualityPreference,
                        onSetSourceFailover = viewModel::setSourceFailover,
                        onOpenLyricsSettings = { viewModel.openOverlay(AppOverlay.LYRICS_SETTINGS) },
                        onMessage = viewModel::showMessage,
                    )
                }

                AppOverlay.LYRICS_SETTINGS -> {
                    LyricsSettingsScreen(
                        prefs = ui.lyricsPrefs,
                        onBack = viewModel::closeOverlay,
                        onSetDisplayMode = viewModel::setLyricDisplayMode,
                        onSetFontScale = viewModel::setLyricFontScale,
                        onSetCentered = viewModel::setLyricsCentered,
                        onSetKaraokeStyle = viewModel::setKaraokeStyle,
                        onSetMotionStyle = { id -> viewModel.updateLyricsPrefs { it.copy(motionStyle = id) } },
                    )
                }

                AppOverlay.DESKTOP_LYRICS_SETTINGS -> {
                    DesktopLyricsScreen(
                        config = lyrics ?: FloatingLyricsConfig(),
                        hasOverlayPermission = canOverlay,
                        onUpdate = ::updateFloatingLyrics,
                        onRequestPermission = {
                            runCatching { overlayLauncher.launch(FloatingLyricsPermission.buildPermissionIntent(context).setFlags(0)) }
                                .onFailure { viewModel.showMessage("请在系统设置中允许显示在其他应用上层") }
                        },
                        onBack = viewModel::closeOverlay,
                    )
                }

                AppOverlay.PRIVATE_CLOUD -> {
                    val displayedConnection = ui.cloudVersion
                    PrivateCloudScreen(
                        cloud = cloud,
                        ui = ui,
                        bottomContentPadding = 36.dp,
                        onBack = viewModel::closeOverlay,
                        onOpenQrScanner = openQrScanner,
                        onPair = viewModel::pairWithCloud,
                        onLogin = viewModel::loginWithPassword,
                        onClearLoginError = viewModel::clearLoginError,
                        onResetPassword = viewModel::resetPasswordWithCode,
                        onSyncNow = viewModel::syncNow,
                        onRefreshProfile = viewModel::refreshCloudProfile,
                        onUpdateNickname = viewModel::updateNickname,
                        onSetInitialPassword = viewModel::setInitialPassword,
                        onDismissFirstJoin = viewModel::dismissFirstJoinPrompt,
                        onChangePassword = viewModel::changePassword,
                        onRenameDevice = viewModel::renameDevice,
                        onRemoveDevice = { viewModel.removeDevice(it, displayedConnection) },
                        onGenerateDeviceInvite = viewModel::generateDeviceInvite,
                        onDismissDeviceInvite = viewModel::dismissDeviceInvite,
                        onResolveApproval = { id, allow -> viewModel.resolveApproval(id, allow, displayedConnection) },
                        onSubmitQuotaRequest = viewModel::submitQuotaRequest,
                        onCancelPendingLogin = viewModel::cancelPendingLogin,
                        onLogout = viewModel::logoutCloud,
                        onDismissConflict = { viewModel.dismissConflict(it, displayedConnection) },
                    )
                }

                AppOverlay.SOURCES -> {
                    SourcesScreen(
                        ui = ui,
                        onBack = viewModel::closeOverlay,
                        onImportSourceFile = { sourcePackPicker.launch(arrayOf("*/*")) },
                        onPreviewSourceUrl = viewModel::previewSourceUrl,
                        onHint = viewModel::showMessage,
                        onConfirmInstallSource = viewModel::confirmInstallSourcePack,
                        onDismissSourcePreview = viewModel::dismissSourcePreview,
                        onRefreshStatus = viewModel::refreshSourceStatus,
                        onToggleSourcePack = viewModel::toggleSourcePack,
                        onDeleteSourcePack = viewModel::deleteSourcePack,
                        onBrowseSources = { viewModel.openOverlay(AppOverlay.LIBRARY_SOURCES) },
                        onSelectSearchScope = viewModel::setSearchScope,
                        onSelectAudioQuality = viewModel::setAudioQualityPreference,
                    )
                }

                AppOverlay.DOWNLOADS -> {
                    DownloadsScreen(
                        downloadManager = viewModel.downloadManager,
                        onBack = viewModel::closeOverlay,
                        onPickDownloadFolder = { downloadDirPicker.launch(null) },
                        onPlayDownloadedTrack = { task -> viewModel.openDownloads(task.id) },
                        onPlayDownloadSelection = { ids -> viewModel.openDownloads(selection = ids) },
                        bottomContentPadding = subPageBottomPadding,
                        notice = { DownloadNotificationRow() },
                        onRemoved = { message, undo -> viewModel.showAction(message, "撤销", undo) },
                        startWithCache = AppOverlay.SETTINGS in ui.overlayStack,
                    )
                }

                AppOverlay.SCAN_MANAGE -> {
                    val tracks = ui.localTracks
                    val folders = ui.mediaStoreExtra.folderPaths
                    val summary = rememberRows(tracks.size, SnapshotRef(tracks), SnapshotRef(folders)) {
                        LibraryManager.folderChoices(tracks, folders) to tracks.count {
                            it.qualityBadge == "SQ" || it.qualityBadge == "Hi-Res"
                        }
                    }
                    ScanManageScreen(
                        config = ui.scanConfig,
                        isScanning = ui.isScanningLocal,
                        onBack = viewModel::closeOverlay,
                        onAddScanFolder = { scanFolderPicker.launch(null) },
                        onToggleFolderEnabled = { entry, enabled -> viewModel.toggleScanFolder(entry.uri, enabled) },
                        onRemoveScanFolder = { entry -> viewModel.removeScanFolder(entry.uri) },
                        onReauthorizeFolder = { scanFolderPicker.launch(null) },
                        onAddExcludedFolders = viewModel::addExcludedFolders,
                        folderChoices = summary?.first.orEmpty(),
                        progress = ui.scanProgress,
                        onStopScan = viewModel::stopScan,
                        onRemoveExcludedFolder = viewModel::removeExcludedFolder,
                        onChangeMinDurationSec = viewModel::setMinScanDurationSec,
                        onChangeMinFileSizeKb = viewModel::setMinScanFileSizeKb,
                        onPickExcludedFolder = { excludeFolderPicker.launch(null) },
                        onRescanAll = { requestScan(false) },
                        onIncrementalScan = { requestScan(true) },
                        trackCount = ui.localTracks.size,
                        losslessCount = summary?.second,
                        onOpenDuplicates = { viewModel.openOverlay(AppOverlay.DUPLICATES) },
                    )
                }

                AppOverlay.RECENT_PLAYS -> {
                    RecentPlaysScreen(
                        recentItems = ui.recentEntries,
                        favoriteKeys = ui.favoriteKeys,
                        currentPlayingKey = currentTrack?.identityKey,
                        isPlaying = playback.isPlaying,
                        bottomContentPadding = subPageBottomPadding,
                        onBack = viewModel::closeOverlay,
                        onPlayTrack = { t, i -> viewModel.tapSong(t, i, keepsQueue = true) },
                        onPlayNext = viewModel::playNext,
                        onToggleFavorite = viewModel::toggleFavorite,
                        onAddToPlaylist = { trackToAddToPlaylist = it },
                        onRemoveItem = { viewModel.deleteRecentPlay(it.identityKey) },
                        onClearAll = viewModel::clearAllRecentPlays,
                        undoBannerVisible = ui.recentClearUndo != null,
                        undoClearedCount = ui.recentClearUndo?.clearedItems?.size ?: 0,
                        totalRecordCount = ui.recentRecordCount,
                        onUndoClear = ui.recentClearUndo?.let { undo -> { viewModel.undoClearRecentPlays(undo) } },
                        onDismissUndo = ui.recentClearUndo?.let { undo -> { viewModel.dismissRecentClearUndo(undo) } },
                        onBatchPlayNext = viewModel::batchPlayNext,
                        onBatchAddToPlaylist = requestBatchAdd,
                        onBatchRemove = { list -> viewModel.batchDeleteRecentPlays(list.map { it.identityKey }) },
                        onAppendToQueue = viewModel::appendToQueue,
                        onBatchFavorite = viewModel::batchSmartToggleFavorite,
                        onBatchDownload = viewModel::downloadTracks,
                        onOpenTrackActions = { actionSheetTrack = it },
                    )
                }

                AppOverlay.PLAYLIST_IMPORT_MANAGE -> {
                    val pl = ui.activePlaylist
                    val rec = pl?.let { ui.playlistImportRecords[it.id] }
                    if (pl != null && rec != null) {
                        PlaylistImportManageScreen(
                            playlistName = pl.name,
                            record = rec,
                            libraryTracks = ui.localTracks,
                            playlistTracks = ui.activePlaylistTracks,
                            bottomContentPadding = subPageBottomPadding,
                            onBack = viewModel::closeOverlay,
                            onReplaceMatch = { itemId, track -> viewModel.replaceImportMatch(pl.id, itemId, track) },
                            onToggleLock = { itemId -> viewModel.toggleImportLock(pl.id, itemId) },
                            onRematchPending = { viewModel.rematchPendingImportItems(pl.id) },
                            onRematchOnline = if (ui.canMatchOnline) {
                                { viewModel.rematchPendingImportItems(pl.id, online = true) }
                            } else null,
                            searchOnline = if (ui.canMatchOnline) viewModel::onlineImportCandidates else null,
                            isMatching = ui.importTask == ImportTask.MATCHING,
                            onStopMatching = viewModel::cancelImportTask,
                            suggest = viewModel::importCandidates,
                            onReimport = {
                                viewModel.setPendingReimportPlaylist(pl.id)
                                showPlaylistImport = true
                            },
                        )
                    } else {
                        LaunchedEffect(Unit) { viewModel.closeOverlay() }
                    }
                }

                AppOverlay.SMART_PLAYLISTS -> SmartHub(viewModel, subPageBottomPadding)
                AppOverlay.MUSIC_DETAIL -> MusicDetail(
                    viewModel, ui.musicPages.last(), currentTrack?.identityKey, playback.isPlaying,
                    onMore = { actionSheetTrack = it }, onAdd = { trackToAddToPlaylist = it },
                    onAddAll = { requestBatchAdd(it) {} },
                    bottomContentPadding = subPageBottomPadding,
                )
                AppOverlay.DAILY -> DailyRoute(
                    viewModel, { actionSheetTrack = it }, { trackToAddToPlaylist = it },
                    { viewModel.openOverlay(AppOverlay.PREFERENCES) }, { requestScan(true) },
                    bottomContentPadding = subPageBottomPadding,
                )
                AppOverlay.STATS -> StatsRoute(viewModel, viewModel::openArtist, viewModel::openAlbum)
                AppOverlay.PREFERENCES -> PreferencesRoute(viewModel)
                AppOverlay.DUPLICATES -> SmartDuplicates(ui.localTracks, viewModel::closeOverlay, viewModel::playNow) { tracks ->
                    viewModel.removeTracksFromLibrary(tracks.map { it.identityKey })
                }
                AppOverlay.ABOUT -> {
                    val updateState by viewModel.updates.state.collectAsStateWithLifecycle()
                    AboutScreen(
                        versionName = BuildConfig.VERSION_NAME,
                        updateState = updateState,
                        onBack = viewModel::closeOverlay,
                        onCheckUpdate = viewModel.updates::onCheckTapped,
                        onOpenChangelog = { viewModel.openOverlay(AppOverlay.CHANGELOG) },
                        onOpenPrivacy = { viewModel.openOverlay(AppOverlay.LEGAL_PRIVACY) },
                        onOpenTerms = { viewModel.openOverlay(AppOverlay.LEGAL_TERMS) },
                        onOpenLicenses = { viewModel.openOverlay(AppOverlay.LICENSES) },
                        onOpenFeedback = { openWebPage(FEEDBACK_URL) },
                        onOpenWebsite = { openWebPage(WEBSITE_URL) },
                    )
                }
                AppOverlay.CHANGELOG -> {
                    val updateState by viewModel.updates.state.collectAsStateWithLifecycle()
                    ChangelogRoute(updateState, viewModel::closeOverlay)
                }
                AppOverlay.LICENSES -> LicensesRoute(viewModel::closeOverlay)
                AppOverlay.LEGAL_PRIVACY -> LegalDocRoute(BundledDoc.PRIVACY, "隐私政策", viewModel::closeOverlay)
                AppOverlay.LEGAL_TERMS -> LegalDocRoute(BundledDoc.TERMS, "用户协议", viewModel::closeOverlay)
                AppOverlay.NONE -> Unit
            }
            }
            }
          }
          CompositionLocalProvider(LocalInstalledSources provides installedSources, LocalBackdrop provides backdrop, LocalSheetBackdrop provides screenBackdrop) {

            BottomChromeOverlay(
                isPrimaryPage = isPrimaryPage,
                activeOverlay = ui.activeOverlay,
                selectedTab = ui.selectedTab,
                onSelectTab = viewModel::selectTab,
                currentTrack = currentTrack,
                hasLocalTracks = ui.localTracks.isNotEmpty(),
                isPlaying = playback.isPlaying,
                progress = currentProgress,
                playerCovers = playerCovers,
                onOpenPlayerFromNav = {
                    playerOrigin = discBounds
                    viewModel.openPlayer()
                },
                onOpenPlayerFromMini = {
                    playerOrigin = miniCoverBounds
                    viewModel.openPlayer()
                },
                onDiscBounds = { discBounds = it },
                onMiniCoverBounds = { miniCoverBounds = it },
                onTogglePlay = viewModel.playback::togglePlayPause,
                onPrevious = { viewModel.playback.skipToPrevious(restart = false) },
                onNext = viewModel.playback::skipToNext,
                onAddMusic = { showAddMusic = true },
                onShuffle = { viewModel.playTracksFrom(ui.localTracks.shuffled(), 0, "local") },
                onOpenQueue = { queueOpen = true },
                modifier = Modifier.align(Alignment.BottomCenter),
            )

            // Refined Desktop-Style Floating Pill Toast
            PageMessages(
                messages,
                Modifier.zIndex(1f)
                    .align(Alignment.BottomCenter)
                    .navigationBarsPadding()
                    .imePadding()
                    .padding(bottom = if (isPrimaryPage) 94.dp else 82.dp, start = 24.dp, end = 24.dp),
            )

            if (queueOpen) EnhancedQueueSheet(
                playback = playback,
                onDismiss = { queueOpen = false },
                onSelectIndex = { idx ->
                    viewModel.playback.selectQueueIndex(idx)
                    queueOpen = false
                },
                onRemoveIndex = viewModel.playback::removeFromQueue,
                onMoveItem = viewModel::moveQueueItem,
                onRemoveRows = viewModel::removeQueueRows,
                onClearAll = viewModel::clearQueueWithUndo,
                onClearOthers = viewModel::clearOtherQueueTracks,
                onClearPlayed = viewModel::clearPlayedQueueTracks,
                onUndo = viewModel::undoLastQueueChange,
                onSaveAsPlaylist = viewModel::saveQueueAsPlaylist,
                onCyclePlayMode = viewModel::cyclePlayMode,
            )

            // Full-Screen Immersive `onDark` Now Playing Overlay
            // Expands out of the mini player; drag down (or back) shrinks it back into it.
            var lyricOffsetBar by remember(ui.isPlayerExpanded) { mutableStateOf(false) }
            var triedLyricStyle by remember { mutableStateOf<String?>(null) }
            com.markio520.cloudymusic.ui.player.PlayerExpandHost(
                visible = ui.isPlayerExpanded && currentTrack != null,
                source = playerOrigin,
                drag = playerDrag,
                onClose = viewModel::closePlayer,
            ) {
                NowPlayingScreen(
                    dragState = playerDrag,
                    sleepTimerFlow = viewModel.sleepTimerState,
                    playback = playback,
                    position = { playbackProgress.value.positionMs },
                    bufferedPosition = { playbackProgress.value.bufferedPositionMs },
                    onFmDislike = { viewModel.music.dislike(it) },
                    onOpenAlbum = {
                        viewModel.closePlayer()
                        viewModel.openMusicPage(MusicPage.Album(it))
                    },
                    onOpenArtist = {
                        viewModel.closePlayer()
                        viewModel.openArtist(it.artist)
                    },
                    onShowDetails = { detailSheetTrack = it },
                    onLyricMessage = viewModel::showMessage,
                    offsetBar = lyricOffsetBar,
                    onAdjustOffset = { delta -> currentTrack?.let { viewModel.adjustTrackLyricOffset(it.identityKey, delta) } },
                    onCloseOffsetBar = { lyricOffsetBar = false },
                    isFavorite = currentTrack != null && currentTrack.identityKey in ui.favoriteKeys,
                    defaultStage = ui.stageStyle,
                    swipeToSkip = ui.swipeToSkip,
                    ambient = ambient,
                    onQueueChange = { queueOpen = it },
                    onDismiss = viewModel::closePlayer,
                    onTogglePlay = viewModel.playback::togglePlayPause,
                    onNext = viewModel.playback::skipToNext,
                    onPrevious = { bySwipe -> viewModel.playback.skipToPrevious(restart = !bySwipe) },
                    onSeek = viewModel.playback::seekTo,
                    onCyclePlayMode = viewModel::cyclePlayMode,
                    onToggleFavorite = viewModel::toggleFavorite,
                    onAddToPlaylist = { trackToAddToPlaylist = it },
                    lyricsPrefs = triedLyricStyle?.let { ui.lyricsPrefs.copy(motionStyle = it) } ?: ui.lyricsPrefs,
                    onOpenMore = { panel -> playerMorePanel = panel },
                    onRetryPlayback = viewModel.playback::retryCurrent,
                    onDismissError = viewModel.playback::clearError,
                    sceneSource = sceneSource,
                    sceneDynamic = ui.scene.dynamic,
                    isPrivateFm = playback.playSource == com.markio520.cloudymusic.data.stats.ListeningPlaySources.FM,
                    isDownloaded = currentTrack != null && currentTrack.identityKey in downloadedKeys,
                    onDownload = viewModel::downloadTrack,
                )
            }

            // Player More Bottom Sheet (P01-P03, E01-E02, D01, L04)
            if (playerMorePanel != null && currentTrack != null) {
                PlayerMoreBottomSheet(
                    track = currentTrack,
                    playback = playback,
                    sleepTimerFlow = viewModel.sleepTimerState,
                    lyricsPrefs = ui.lyricsPrefs,
                    isDownloaded = currentTrack.identityKey in downloadedKeys,
                    initialPanel = playerMorePanel!!,
                    onDismiss = { playerMorePanel = null },
                    onSelectPlayMode = viewModel::setPlayMode,
                    onStartSleepMinutes = viewModel.playback::startSleepTimerMinutes,
                    onStartSleepAfterCurrent = viewModel.playback::startSleepTimerAfterCurrentTrack,
                    onStartSleepAfterTracks = viewModel.playback::startSleepTimerAfterTracks,
                    onToggleSleepFade = viewModel.playback::setSleepTimerFadeOut,
                    onExtendSleepTimer = viewModel.playback::extendSleepTimer,
                    onCancelSleepTimer = viewModel.playback::cancelSleepTimer,
                    onSetSpeed = viewModel.playback::setPlaybackSpeed,
                    onResetSpeed = viewModel.playback::resetPlaybackSpeed,
                    onBindLocalLyrics = {
                        pendingLyricsKey = currentTrack.identityKey
                        localLyricsPicker.launch(arrayOf("text/*", "application/octet-stream", "*/*"))
                    },
                    onUnbindLocalLyrics = { viewModel.unbindLocalLyrics(currentTrack) },
                    onSetLyricsCentered = viewModel::setLyricsCentered,
                    onOpenOffsetBar = { lyricOffsetBar = true },
                    onOpenAudioEffects = { audioPanel = true },
                    onSetLyricFontScale = viewModel::setLyricFontScale,
                    onSetLyricDisplayMode = viewModel::setLyricDisplayMode,
                    onRefetchLyrics = { viewModel.refetchTrackLyrics(currentTrack) },
                    onCopyLyricsFeedback = viewModel::showMessage,
                    onDownloadTrack = { viewModel.downloadTrack(currentTrack) },
                    onFmReduceArtist = if (playback.playSource == com.markio520.cloudymusic.data.stats.ListeningPlaySources.FM) {
                        { viewModel.music.reduceArtist(currentTrack.artist) }
                    } else null,
                    sceneName = com.markio520.cloudymusic.ui.player.sceneLabel(ui.scene),
                    onOpenScenePicker = viewModel::openScenePicker,
                    stageStyle = ui.stageStyle,
                    onSelectStageStyle = viewModel::setStageStyle,
                    audioQuality = ui.audioQuality,
                    onSelectAudioQuality = viewModel::setAudioQualityPreference,
                    onShareTrack = {
                        if (!Sharing.shareTrackInfo(context, currentTrack)) viewModel.showMessage("无法打开分享面板")
                    },
                    onSetKaraokeStyle = viewModel::setKaraokeStyle,
                    onOpenArtist = {
                        viewModel.closePlayer()
                        viewModel.openArtist(it.artist)
                    },
                    onOpenAlbum = {
                        viewModel.closePlayer()
                        viewModel.openMusicPage(MusicPage.Album(it))
                    },
                    onShowDetails = { detailSheetTrack = it },
                    onShareAudio = viewModel::shareAudioFile,
                    onSetRingtone = { kind -> viewModel.setRingtone(currentTrack, kind) },
                    onOpenOutputSwitcher = if (OutputSwitcher.supported) {
                        { if (!OutputSwitcher.show(context)) viewModel.showMessage("系统没有打开面板，请在通知栏的播放卡片里切换") }
                    } else null,
                    onUpdateLyricsPrefs = viewModel::updateLyricsPrefs,
                    onTryLyricStyle = { triedLyricStyle = it },
                    onExportLyrics = {
                        val text = com.markio520.cloudymusic.model.lyricsToLrc(
                            playback.lyrics, playback.lyricsPlain, ui.lyricsPrefs.offsetFor(currentTrack.identityKey),
                            currentTrack.title, currentTrack.artist,
                        )
                        val name = listOf(currentTrack.artist, currentTrack.title).filter { it.isNotBlank() }
                            .joinToString(" - ").replace(Regex("[\\\\/:*?\"<>|]+"), "_").take(80).ifBlank { "lyrics" }
                        playerMorePanel = null
                        scope.launch {
                            val ready = withContext(Dispatchers.IO) {
                                runCatching { java.io.File(context.cacheDir, PENDING_LYRICS).writeText(text) }.isSuccess
                            }
                            if (!ready || runCatching { lyricsExporter.launch("$name.lrc") }.isFailure) {
                                viewModel.showMessage("无法导出歌词")
                            }
                        }
                    },
                    loadLyricVersions = { query -> viewModel.lyricVersions(currentTrack, query) },
                    loadPickedLyrics = { viewModel.pickedLyrics(currentTrack.identityKey) },
                    onPickLyrics = { viewModel.pickLyrics(currentTrack, it) },
                    floatingLyrics = lyrics ?: FloatingLyricsConfig(),
                    hasOverlayPermission = canOverlay,
                    onRequestOverlayPermission = {
                        runCatching { overlayLauncher.launch(FloatingLyricsPermission.buildPermissionIntent(context).setFlags(0)) }
                            .onFailure { viewModel.showMessage("请在系统设置中允许显示在其他应用上层") }
                    },
                    onUpdateFloatingLyrics = ::updateFloatingLyrics,
                )
            }

            // 08d 换场景 (shared by player ⋯, Settings → 外观 and the home long-press)
            if (ui.scenePickerOpen) {
                com.markio520.cloudymusic.ui.player.ScenePickerSheet(
                    selection = ui.scene,
                    userImages = ui.sceneUserImages.map { it to viewModel.sceneUserFile(it) },
                    coverUri = currentTrack?.coverUri,
                    onSelect = viewModel::selectScene,
                    onToggleDynamic = viewModel::setSceneDynamic,
                    onPickImage = { sceneImagePicker.launch(imageOnly) },
                    onDeleteUserImage = viewModel::deleteSceneImage,
                    onDismiss = viewModel::closeScenePicker,
                    coverPalette = ambient,
                )
            }

            if (audioPanel) ProAudioPanel { audioPanel = false }

            when (settingsSheet) {
                "sleep" -> SleepTimerSheet(
                    stateFlow = viewModel.sleepTimerState,
                    onDismiss = { settingsSheet = null },
                    onStartMinutes = viewModel.playback::startSleepTimerMinutes,
                    onStartAfterCurrent = viewModel.playback::startSleepTimerAfterCurrentTrack,
                    onStartAfterTracks = viewModel.playback::startSleepTimerAfterTracks,
                    onToggleFade = viewModel.playback::setSleepTimerFadeOut,
                    onExtend = viewModel.playback::extendSleepTimer,
                    onCancel = viewModel.playback::cancelSleepTimer,
                )
                "widget" -> WidgetPickerSheet(
                    onDismiss = { settingsSheet = null },
                    onUnsupported = { viewModel.showMessage("当前桌面不支持，请长按桌面添加小组件") },
                )
            }

            // Unified Track Action Sheet (Q01 + D01 + L04 + L05)
            actionSheetTrack?.let { tr ->
                val activePl = ui.activePlaylist
                val hasLocalAlbum = remember(ui.localTracks, tr.album) {
                    ui.localTracks.any { it.album == tr.album }
                }
                TrackActionBottomSheet(
                    track = tr,
                    isFavorite = tr.identityKey in ui.favoriteKeys,
                    isDownloaded = tr.identityKey in downloadedKeys,
                    showRemoveFromPlaylist = activePl != null && ui.activeOverlay == AppOverlay.PLAYLIST_DETAIL,
                    showRemoveFromLibrary = tr.isLocal && ui.activeOverlay != AppOverlay.RECENT_PLAYS,
                    onRemoveFromRecent = if (ui.activeOverlay == AppOverlay.RECENT_PLAYS) {
                        { viewModel.deleteRecentPlay(tr.identityKey) }
                    } else null,
                    onDismiss = { actionSheetTrack = null },
                    onPlayNext = { viewModel.playNext(tr) },
                    onAppendToQueue = { viewModel.appendToQueue(listOf(tr)) },
                    onToggleFavorite = { viewModel.toggleFavorite(tr) },
                    onAddToPlaylist = { trackToAddToPlaylist = tr },
                    onDownload = { viewModel.downloadTrack(tr) },
                    onShowDetails = { detailSheetTrack = tr },
                    onOpenArtist = viewModel::openArtist,
                    onOpenAlbum = if (hasLocalAlbum) {
                        { _, _ -> viewModel.openMusicPage(MusicPage.Album(tr)) }
                    } else null,
                    onShareInfo = { if (!Sharing.shareTrackInfo(context, it)) viewModel.showMessage("无法打开分享面板") },
                    onRemoveFromPlaylist = if (activePl != null) { { viewModel.removeTrackFromPlaylist(activePl.id, tr) } } else null,
                    onRemoveFromLibrary = { viewModel.removeTracksFromLibrary(listOf(tr.identityKey)) },
                    onFindElsewhere = { viewModel.findElsewhere(tr) }.takeIf { tr.sourceMissing(installedSources) },
                )
            }

            // Track Audio Detail Sheet (L04)
            detailSheetTrack?.let { tr ->
                TrackDetailSheet(
                    track = tr,
                    onTagsSaved = viewModel::onTagsSaved,
                    onOpenArtist = { artist ->
                        detailSheetTrack = null
                        viewModel.closePlayer()
                        viewModel.openArtist(artist)
                    },
                    onOpenAlbum = {
                        detailSheetTrack = null
                        viewModel.closePlayer()
                        viewModel.openMusicPage(MusicPage.Album(tr))
                    },
                    isDownloaded = tr.identityKey in downloadedKeys,
                    onDismiss = { detailSheetTrack = null },
                    onPlayTrack = {
                        viewModel.playNow(tr)
                        detailSheetTrack = null
                    },
                )
            }

            // Playlist Export Bottom Sheet (B04)
            exportRequest?.let { request ->
                val name = request.name
                val full = request.full
                val filtered = request.filtered
                val selected = request.selected
                PlaylistExportBottomSheet(
                    playlistName = name,
                    fullCount = full.size,
                    filteredCount = filtered.size,
                    selectedCount = selected.size,
                    onDismiss = { exportRequest = null },
                    onExportFile = { fmt, exportScope ->
                        val targetTracks = when (exportScope) {
                            com.markio520.cloudymusic.data.ExportScope.FULL -> full
                            com.markio520.cloudymusic.data.ExportScope.FILTERED -> filtered
                            com.markio520.cloudymusic.data.ExportScope.SELECTED -> selected
                        }
                        scope.launch {
                            val export = com.markio520.cloudymusic.data.PlaylistExporter.export(context, name, fmt, targetTracks)
                            val res = export.data
                            if (targetTracks.isEmpty()) {
                                viewModel.showMessage("所选范围内没有可导出的有效歌曲")
                            } else if (res == null) {
                                viewModel.showMessage(export.error)
                            } else {
                                val saved = withContext(Dispatchers.IO) {
                                    runCatching { java.io.File(context.cacheDir, PENDING_EXPORT).writeText(res.content) }.isSuccess
                                }
                                if (!saved) return@launch viewModel.showMessage("导出失败：手机剩余空间不足")
                                pendingExport = com.markio520.cloudymusic.data.PlaylistExporter.summary(res)
                                val fileName = com.markio520.cloudymusic.data.PlaylistExporter.suggestedFileName(name, fmt)
                                exportFileCreator.launch(fileName)
                            }
                        }
                    },
                    onShare = { range ->
                        val tracks = when (range) {
                            com.markio520.cloudymusic.data.ExportScope.FULL -> full
                            com.markio520.cloudymusic.data.ExportScope.FILTERED -> filtered
                            com.markio520.cloudymusic.data.ExportScope.SELECTED -> selected
                        }
                        scope.launch {
                            val fmt = com.markio520.cloudymusic.data.ExportFormat.CSV
                            // Without the places of the files and the keys of the sources.
                            val result = com.markio520.cloudymusic.data.PlaylistExporter.export(name, fmt, tracks.map { it.copy(sourceKey = "") })
                            val export = result.data
                            if (tracks.isEmpty()) viewModel.showMessage("没有可分享的歌曲")
                            else if (export == null) viewModel.showMessage(result.error)
                            else Sharing.sharePlaylistFile(context, name, export.content, fmt.extension, fmt.mimeType)
                                .onFailure { viewModel.showMessage("无法分享歌单文件") }
                        }
                    },
                    onCopyM3u8Text = { copyM3u8(name, full) },
                )
            }

            // Batch Add-to-Playlist Picker
            sheets.tracksToAdd?.let { request ->
                val list = request.tracks
                val first = list.firstOrNull()
                key(request) {
                    var membership by remember(ui.playlists) {
                        mutableStateOf<com.markio520.cloudymusic.data.CloudyRepository.PlaylistMembership?>(null)
                    }
                    LaunchedEffect(ui.playlists) {
                        membership = viewModel.playlistMembership(list)
                        if (membership == null) sheets.claimAddition(request)
                    }
                    AddToPlaylistFlow(
                        title = "批量添加到歌单",
                        subtitle = "${list.size} 首歌曲",
                        coverUri = first?.coverUri.orEmpty(),
                        coverSeed = first?.let { it.title + it.artist }.orEmpty(),
                        playlists = ui.playlists,
                        included = membership?.complete,
                        partial = membership?.partial.orEmpty(),
                        createTitle = "新建歌单并加入（${list.size} 首）",
                        onCreate = { name ->
                            if (sheets.claimAddition(request)) viewModel.createPlaylistWithTracks(name, list, request.onAdded)
                        },
                        onApply = { add, remove ->
                            if (sheets.claimAddition(request)) viewModel.updatePlaylistMembership(list, add, remove, request.onAdded)
                        },
                        onDismiss = { sheets.claimAddition(request) },
                    )
                }
            }

            // Full-Screen Offline QR Code Scanner
            AnimatedVisibility(
                visible = showQrScanner,
                enter = fadeIn(),
                exit = fadeOut(),
            ) {
                QrScannerScreen(
                    onScanned = { text ->
                        showQrScanner = false
                        viewModel.pairWithCloud(text)
                    },
                    onClose = { showQrScanner = false },
                )
            }
        }

        if (showAddMusic) {
            AddMusicSheet(
                onDismiss = { showAddMusic = false },
                onScan = { requestScan(true) },
                onManageScan = { viewModel.openOverlay(AppOverlay.SCAN_MANAGE) },
                onFolder = { safFolderPicker.launch(null) },
                onAudio = { safAudioPicker.launch(arrayOf("audio/*")) },
                onPlaylist = {
                    viewModel.setPendingReimportPlaylist(null)
                    showPlaylistImport = true
                },
                onCloud = { viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD) },
            )
        }

        if (showPlaylistImport) {
            // The text stays until it has turned into a preview, so a failed try loses nothing.
            PlaylistImportSheet(
                text = playlistImportText,
                onTextChange = { playlistImportText = it },
                onMatch = {
                    showPlaylistImport = false
                    viewModel.previewPlaylistText(it)
                },
                onPickFile = {
                    showPlaylistImport = false
                    playlistImportPicker.launch(arrayOf("*/*"))
                },
                onDismiss = {
                    showPlaylistImport = false
                    viewModel.setPendingReimportPlaylist(null)
                },
            )
        }
        LaunchedEffect(ui.playlistImportPreview != null) { if (ui.playlistImportPreview != null) playlistImportText = "" }

        // Only a file that takes a while to read gets a dialog, so a small one does not flash past.
        if (ui.importTask == ImportTask.READING) {
            var slow by remember { mutableStateOf(false) }
            LaunchedEffect(Unit) { kotlinx.coroutines.delay(400); slow = true }
            if (slow) CloudyDialog(
                title = "正在读取歌单", onDismissRequest = viewModel::cancelImportTask,
                confirmLabel = "取消", dismissLabel = null, onConfirm = viewModel::cancelImportTask,
                quietConfirm = true,
            ) {
                androidx.compose.material3.CircularProgressIndicator(
                    Modifier.size(28.dp).align(Alignment.CenterHorizontally), color = c.accent, strokeWidth = 3.dp,
                )
            }
        }

        // Global Playlist Import Preview Dialog
        ui.playlistImportPreview?.let { preview ->
            val plan = ui.importPlan ?: return@let
            val isReimport = ui.pendingReimportPlaylistId != null
            var title by rememberSaveable(preview.name) { mutableStateOf(preview.name.ifBlank { "导入歌单" }) }
            CloudyDialog(
                title = if (isReimport) "确认重新导入并合并" else "确认导入歌单",
                subtitle = "${preview.format.uppercase()} · 原始 ${preview.entries.size} 条 · 可加入 ${plan.tracks.size} 首",
                onDismissRequest = viewModel::dismissPlaylistImport,
                confirmLabel = if (ui.importing) "正在处理" else if (isReimport) "合并到当前歌单" else "生成歌单",
                confirmEnabled = !ui.importing && plan.tracks.isNotEmpty() && (isReimport || title.isNotBlank()),
                onConfirm = { viewModel.confirmPlaylistImport(title) },
            ) {
                Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    CloudyTextField(value = title, onValueChange = { title = it }, placeholder = "歌单名称")
                    // Only what actually happened: a count of zero says nothing.
                    val notes = listOfNotNull(
                        "跳过重复 ${plan.duplicates} 条".takeIf { plan.duplicates > 0 },
                        "缺标题 ${plan.missing} 条".takeIf { plan.missing > 0 },
                        "待匹配 ${plan.pending} 首".takeIf { plan.pending > 0 },
                    )
                    if (notes.isNotEmpty()) {
                        Text(notes.joinToString(" · "), style = MaterialTheme.typography.bodyMedium, color = c.warn)
                    }
                    if (plan.tracks.isEmpty()) Text("没有有效歌曲，请重新选择文件", style = MaterialTheme.typography.bodyMedium, color = c.warn)
                    preview.entries.take(4).forEach { e ->
                        Text(
                            "• ${e.title} - ${e.artists.joinToString("/")}",
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkSecondary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }
        }

        // 关于 → 检查更新 → 发现新版本 (preview b2)
        UpdateDialogsHost(
            updates = viewModel.updates,
            openWebPage = ::openWebPage,
            onMessage = viewModel::showMessage,
        )

        // 设置 → 导出诊断: shown in full before anything leaves the app.
        diagnostics?.let { text ->
            CloudyDialog(
                title = "导出诊断",
                onDismissRequest = { diagnostics = null },
                confirmLabel = "分享",
                onConfirm = {
                    diagnostics = null
                    if (!Sharing.shareText(context, "Cloudy 诊断", text)) viewModel.showMessage("无法打开分享面板")
                },
            ) {
                Text(
                    text,
                    style = MaterialTheme.typography.bodyMedium,
                    color = c.inkSecondary,
                    modifier = Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState()),
                )
            }
        }

        // First-run 用户协议 / 隐私政策 consent (preview c1 / c2); hidden while one of the documents is open.
        var consentStep by rememberSaveable { mutableStateOf(ConsentStep.WELCOME) }
        val readingLegal = ui.activeOverlay == AppOverlay.LEGAL_TERMS || ui.activeOverlay == AppOverlay.LEGAL_PRIVACY
        if (!ui.consentAccepted && !readingLegal) {
            ConsentDialog(
                step = consentStep,
                saving = ui.savingConsent,
                saveFailed = ui.consentSaveFailed,
                onAgree = viewModel::acceptConsent,
                onDisagree = { consentStep = ConsentStep.REQUIRED },
                onExit = { (context as? ComponentActivity)?.finish() },
                onReview = { consentStep = ConsentStep.WELCOME },
                onOpenTerms = { viewModel.openOverlay(AppOverlay.LEGAL_TERMS) },
                onOpenPrivacy = { viewModel.openOverlay(AppOverlay.LEGAL_PRIVACY) },
            )
        }

        // Global Add-to-Playlist Picker
        trackToAddToPlaylist?.let { track ->
            key(track) {
                // Null until the membership is known; nothing can be picked before that.
                var included by remember(ui.playlists) { mutableStateOf<Set<String>?>(null) }
                LaunchedEffect(ui.playlists) {
                    included = viewModel.playlistMembership(listOf(track))?.complete
                    if (included == null && trackToAddToPlaylist == track) trackToAddToPlaylist = null
                }
                AddToPlaylistFlow(
                    title = "添加到歌单",
                    subtitle = "${track.title} · ${track.artist}",
                    coverUri = track.coverUri,
                    coverSeed = track.title + track.artist,
                    playlists = ui.playlists,
                    included = included,
                    createTitle = "新建歌单并加入",
                    onCreate = { name ->
                        viewModel.createPlaylistWithTrack(name, track)
                        trackToAddToPlaylist = null
                    },
                    onApply = { add, remove ->
                        if (trackToAddToPlaylist == track) {
                            trackToAddToPlaylist = null
                            viewModel.updatePlaylistMembership(listOf(track), add, remove)
                        }
                    },
                    onDismiss = { trackToAddToPlaylist = null },
                )
            }
        }
      }
        }
    }
}

@Composable
private fun BottomChromeOverlay(
    isPrimaryPage: Boolean,
    activeOverlay: AppOverlay,
    selectedTab: MainTab,
    onSelectTab: (MainTab) -> Unit,
    currentTrack: TrackItem?,
    hasLocalTracks: Boolean,
    isPlaying: Boolean,
    progress: () -> Float,
    playerCovers: Boolean,
    onOpenPlayerFromNav: () -> Unit,
    onOpenPlayerFromMini: () -> Unit,
    onDiscBounds: (androidx.compose.ui.geometry.Rect) -> Unit,
    onMiniCoverBounds: (androidx.compose.ui.geometry.Rect) -> Unit,
    onTogglePlay: () -> Unit,
    onPrevious: () -> Unit,
    onNext: () -> Unit,
    onAddMusic: () -> Unit,
    onShuffle: () -> Unit,
    onOpenQueue: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val density = LocalDensity.current
    val ime = WindowInsets.ime
    val keyboard by remember(ime, density) {
        derivedStateOf { ime.getBottom(density) > 0 }
    }
    Box(modifier = modifier.fillMaxWidth()) {
        AnimatedVisibility(
            visible = isPrimaryPage && !keyboard,
            enter = slideInVertically(Motion.tween(Motion.LONG, Motion.Decelerate)) { it / 2 } + fadeIn(Motion.tween(Motion.MEDIUM)),
            exit = slideOutVertically(Motion.tween(Motion.SHORT, Motion.Accelerate)) { it / 2 } + fadeOut(Motion.tween(Motion.QUICK)),
            modifier = Modifier.align(Alignment.BottomCenter).sideInsets(),
        ) {
            CompositionLocalProvider(LocalCoveredByPlayer provides playerCovers) {
                CapsuleBottomBar(
                    selectedTab = selectedTab, onSelectTab = onSelectTab,
                    track = currentTrack, hasLocalTracks = hasLocalTracks,
                    isPlaying = isPlaying, progress = progress,
                    onOpenPlayer = onOpenPlayerFromNav,
                    onCoverBounds = onDiscBounds,
                    onTogglePlay = onTogglePlay,
                    onPrevious = onPrevious,
                    onNext = onNext,
                    onAddMusic = onAddMusic,
                    onShuffle = onShuffle,
                )
            }
        }
        AnimatedVisibility(
            visible = activeOverlay.miniPlayer && currentTrack != null && !keyboard,
            enter = slideInVertically(Motion.tween(Motion.LONG, Motion.Decelerate)) { it } + fadeIn(Motion.tween(Motion.MEDIUM)),
            exit = slideOutVertically(Motion.tween(Motion.SHORT, Motion.Accelerate)) { it } + fadeOut(Motion.tween(Motion.QUICK)),
            modifier = Modifier.align(Alignment.BottomCenter).sideInsets(),
        ) {
            val miniTrack = currentTrack ?: return@AnimatedVisibility
            Box(
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .fillMaxWidth()
                    .navigationBarsPadding()
                    .imePadding(),
            ) {
                CompositionLocalProvider(LocalCoveredByPlayer provides playerCovers) {
                    FloatingMiniPlayer(
                        modifier = Modifier.align(Alignment.BottomCenter),
                        track = miniTrack, isPlaying = isPlaying, progress = progress,
                        onOpenPlayer = onOpenPlayerFromMini,
                        onCoverBounds = onMiniCoverBounds,
                        onTogglePlay = onTogglePlay,
                        onNext = onNext,
                        onOpenQueue = onOpenQueue,
                    )
                }
            }
        }
    }
}

@Composable
private fun UpdateDialogsHost(
    updates: com.markio520.cloudymusic.ui.AppUpdates,
    openWebPage: (String) -> Unit,
    onMessage: (String) -> Unit,
) {
    val context = LocalContext.current
    val updateDialog by updates.dialogOpen.collectAsStateWithLifecycle()
    val updateState by updates.state.collectAsStateWithLifecycle()
    val runUpdateStep: (UpdateStep) -> Unit = { step ->
        when (step) {
            is UpdateStep.OpenPage -> openWebPage(step.url)
            UpdateStep.AllowInstalling, UpdateStep.Running -> Unit
        }
    }
    val allowInstalling = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        if (context.packageManager.canRequestPackageInstalls()) runUpdateStep(updates.startUpdate())
    }
    val startUpdate = {
        val step = updates.startUpdate()
        if (step != UpdateStep.AllowInstalling) runUpdateStep(step) else runCatching {
            allowInstalling.launch(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:${context.packageName}")))
        }.onFailure { onMessage("请在系统设置里允许 Cloudy 安装应用") }
        Unit
    }
    val available = (updateState as? com.markio520.cloudymusic.ui.UpdateUiState.Available)?.result
    if (updateDialog && available != null) {
        UpdateAvailableDialog(
            result = available,
            onLater = updates::dismissDialog,
            onUpdate = startUpdate,
        )
    }
    val updateInstall by updates.install.collectAsStateWithLifecycle()
    updateInstall?.let { UpdateProgressDialog(it, onClose = updates::cancelInstall) }
}
