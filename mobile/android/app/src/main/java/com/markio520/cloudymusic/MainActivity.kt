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
import com.markio520.cloudymusic.ui.components.rememberSystemReduceMotion
import com.markio520.cloudymusic.ui.components.navTransform
import com.markio520.cloudymusic.ui.components.MotionPolicy
import com.markio520.cloudymusic.ui.components.Motion
import com.markio520.cloudymusic.ui.components.LocalReduceMotion
import com.markio520.cloudymusic.ui.components.LocalCalmMotion
import com.markio520.cloudymusic.ui.theme.UiPrefs
import com.markio520.cloudymusic.ui.theme.MotionLevel
import com.markio520.cloudymusic.ui.theme.withFontScale
import androidx.compose.ui.MotionDurationScale
import androidx.compose.ui.platform.compositionContext
import androidx.compose.ui.platform.createLifecycleAwareWindowRecomposer
import android.content.Context
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.animation.AnimatedContent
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
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.draw.clip
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import androidx.core.content.ContextCompat
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.data.download.DownloadStatus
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

/**
 * 界面动画「关闭」: the windows of this activity compose with a motion scale of 0, as under the system's
 * 「移除动画」, so that animations without their own check end at once too.
 */
@OptIn(androidx.compose.ui.InternalComposeUiApi::class, androidx.compose.ui.ExperimentalComposeUiApi::class)
private fun ComponentActivity.stopAnimations() {
    val still = object : MotionDurationScale {
        override val scaleFactor get() = 0f
    }
    window.decorView.compositionContext = window.decorView.createLifecycleAwareWindowRecomposer(still, lifecycle)
}

private const val PENDING_EXPORT = "pending-export.txt"
private const val PENDING_LYRICS = "pending_lyrics.lrc"

class MainActivity : ComponentActivity() {

    private val viewModel: MainViewModel by viewModels()

    // Before anything is drawn, so sheets and dialogs get the text size too.
    override fun attachBaseContext(newBase: Context) {
        super.attachBaseContext(newBase.withFontScale(UiPrefs(newBase).fontScale))
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        window.setBackgroundDrawable(android.graphics.drawable.ColorDrawable((application as CloudyApp).startTheme.windowColor()))
        enableEdgeToEdge()
        if (savedInstanceState == null) {
            // No file picker can still be waiting for it.
            java.io.File(cacheDir, PENDING_EXPORT).delete()
        }
        viewModel.external.onLaunch(intent)
        if (UiPrefs(this).motion == MotionLevel.OFF) stopAnimations()
        setContent {
            CloudyRoot(viewModel = viewModel)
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
private fun CloudyRoot(viewModel: MainViewModel) {
    val ui by viewModel.ui.collectAsState()
    // The position ticks ~16×/s: the root only follows everything else, position readers take [playbackNow].
    val playbackNow = viewModel.playbackState.collectAsState()
    val playback by remember { androidx.compose.runtime.derivedStateOf { playbackNow.value.copy(positionMs = 0L) } }
    val sleepTimer by viewModel.sleepTimerState.collectAsState()
    val downloadTasks by viewModel.downloadTasks.collectAsState()
    val downloadedKeys by viewModel.downloadedKeys.collectAsState()
    val context = LocalContext.current
    val daily by viewModel.music.daily.collectAsState()
    val ledger by viewModel.music.ledger.collectAsState()
    val app = context.applicationContext as CloudyApp
    var audioPanel by rememberSaveable { mutableStateOf(false) }
    // 设置 → 定时关闭 / 桌面小组件
    var settingsSheet by rememberSaveable { mutableStateOf<String?>(null) }
    var diagnostics by rememberSaveable { mutableStateOf<String?>(null) }
    var canOverlay by remember { mutableStateOf(FloatingLyricsPermission.canDrawOverlays(context)) }
    // null until read: saving an edit of the defaults would overwrite the user's settings.
    var lyrics by remember { mutableStateOf<FloatingLyricsConfig?>(null) }
    val overlayLauncher = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        canOverlay = FloatingLyricsPermission.canDrawOverlays(context)
        viewModel.showMessage(if (canOverlay) "权限已授予，可开启悬浮歌词" else "未授予悬浮窗权限，播放不受影响")
    }
    LaunchedEffect(ui.activeOverlay, ui.isPlayerExpanded) {
        if (ui.activeOverlay == AppOverlay.SETTINGS || ui.activeOverlay == AppOverlay.DESKTOP_LYRICS_SETTINGS || ui.isPlayerExpanded) {
            canOverlay = FloatingLyricsPermission.canDrawOverlays(context)
            lyrics = withContext(Dispatchers.IO) { FloatingLyricsConfig.load(app.repository.db) }
        }
    }
    val messages = remember {
        MessageHosts { message ->
            val artist = viewModel.music.dislikedArtist
            if (artist.isBlank() || message != viewModel.music.feedbackMessage) null
            else "少推这位歌手" to { viewModel.music.reduceArtist(artist) }
        }
    }

    var showAddMusic by rememberSaveable { mutableStateOf(false) }
    var showQrScanner by rememberSaveable { mutableStateOf(false) }
    val sheets = viewModel.sheets
    var trackToAddToPlaylist by sheets::trackToAdd
    var batchTracksToAdd by sheets::tracksToAdd
    val requestBatchAdd: (List<TrackItem>, () -> Unit) -> Unit = sheets::addTracks
    var actionSheetTrack by sheets::actionTrack
    var detailSheetTrack by sheets::detailTrack
    var playerMorePanel by sheets::playerPanel
    var exportRequest by sheets::export
    // The file picker can outlive this screen, so what it is for has to survive a restart.
    var pendingExport by rememberSaveable { mutableStateOf(false) }
    var pendingCoverPlaylistId by rememberSaveable { mutableStateOf<String?>(null) }
    var pendingLyricsKey by rememberSaveable { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    var queueOpen by rememberSaveable { mutableStateOf(false) }
    val currentTrack = playback.currentTrack
    var ambient by remember(currentTrack?.identityKey, currentTrack?.coverUri) {
        mutableStateOf(CoverPaletteExtractor.fallbackFor(currentTrack?.let { it.title + it.artist }.orEmpty()))
    }
    LaunchedEffect(currentTrack?.identityKey, currentTrack?.coverUri) {
        val uri = currentTrack?.coverUri?.takeIf { it.isNotBlank() } ?: return@LaunchedEffect
        CoverPaletteExtractor.load(context, uri)?.let { ambient = it }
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

    AskForDownloadNotifications(downloading = ui.consentAccepted && downloadTasks.any { it.isActive })

    // Snackbar feedback observer
    LaunchedEffect(ui.snackbarMessage, ui.snackbarAction) {
        val msg = ui.snackbarMessage ?: return@LaunchedEffect
        val action = ui.snackbarAction
            ?: ("撤销" to viewModel.music::undoFeedback).takeIf { viewModel.music.canUndo.value && viewModel.music.feedbackMessage == msg }
        val result = messages.snackbar.showSnackbar(msg, actionLabel = action?.first, duration = SnackbarDuration.Short)
        if (result == SnackbarResult.ActionPerformed) action?.second?.invoke()
        viewModel.clearSnackbar()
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
        pendingExport = false
        if (uri != null && waiting) {
            scope.launch {
                val content = withContext(Dispatchers.IO) {
                    runCatching { export.readText() }.getOrNull().also { export.delete() }
                }
                    ?: return@launch viewModel.showMessage("导出失败：内容已丢失，请重新导出")
                val res = com.markio520.cloudymusic.data.PlaylistExporter.writeExportToUri(context, uri, content)
                viewModel.showMessage(if (res.isSuccess) "歌单文件已导出保存" else "导出失败：${res.exceptionOrNull()?.message ?: "无法写入"}")
            }
        } else export.delete()
    }

    val copyM3u8: (String, List<TrackItem>) -> Unit = { name, tracks ->
        scope.launch {
            val format = com.markio520.cloudymusic.data.ExportFormat.M3U8
            if (tracks.isEmpty()) return@launch viewModel.showMessage("没有可复制的歌曲")
            val export = com.markio520.cloudymusic.data.PlaylistExporter.export(context, name, format, tracks)
            val res = export.data ?: return@launch viewModel.showMessage(export.error)
            if (com.markio520.cloudymusic.data.PlaylistExporter.fitsClipboard(res.content)) {
                val cm = context.getSystemService(android.content.Context.CLIPBOARD_SERVICE) as android.content.ClipboardManager
                cm.setPrimaryClip(android.content.ClipData.newPlainText(name, res.content))
                viewModel.showMessage("已复制完整歌单，共 ${res.count} 首")
            } else {
                Sharing.sharePlaylistFile(context, name, res.content, format.extension, format.mimeType)
                    .onSuccess { viewModel.showMessage("歌单太长，改为分享文件") }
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
    BackHandler(enabled = ui.isPlayerExpanded || showQrScanner || ui.canNavigateBack) {
        when {
            showQrScanner -> showQrScanner = false
            ui.isPlayerExpanded -> viewModel.closePlayer()
            else -> viewModel.navigateBack()
        }
    }

    val uiPrefs = remember { UiPrefs(context) }
    val motion = remember { uiPrefs.motion }
    val fontFamily = remember { uiPrefs.fontFamily() }
    val reduceMotion = rememberSystemReduceMotion() || motion == MotionLevel.OFF
    // Where the player expands from: the mini player cover.
    var playerOrigin by remember { mutableStateOf<androidx.compose.ui.geometry.Rect?>(null) }
    var miniCoverBounds by remember { mutableStateOf<androidx.compose.ui.geometry.Rect?>(null) }
    val playerDrag = remember { com.markio520.cloudymusic.ui.player.PlayerDragState() }
    CompositionLocalProvider(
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

        val currentProgress: () -> Float = remember {
            {
                val now = playbackNow.value
                now.currentTrack?.let { cur ->
                    val dur = now.durationMs.coerceAtLeast(cur.durationMs).coerceAtLeast(1L)
                    (now.positionMs.toFloat() / dur.toFloat()).coerceIn(0f, 1f)
                } ?: 0f
            }
        }
        // Once the player has fully opened, animations underneath it stop.
        var playerCovers by remember { mutableStateOf(false) }
        LaunchedEffect(ui.isPlayerExpanded) {
            if (ui.isPlayerExpanded) kotlinx.coroutines.delay(Motion.PLAYER.toLong())
            playerCovers = ui.isPlayerExpanded
        }

        val cloud = CloudSyncHost(viewModel, ui)
        val pages = androidx.compose.runtime.saveable.rememberSaveableStateHolder()
        val isPrimaryPage = ui.activeOverlay == AppOverlay.NONE
        val navigationPadding = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
        // The bottom bar, and the mini player above it while there is a song.
        val primaryBottomPadding = (if (currentTrack != null) 166.dp else 100.dp) + navigationPadding
        val keyboard = WindowInsets.ime.getBottom(LocalDensity.current) > 0
        val showsMiniPlayer: (AppOverlay) -> Boolean = { it.miniPlayer && currentTrack != null && !keyboard }
        val bottomPaddingOf: (AppOverlay) -> androidx.compose.ui.unit.Dp = {
            (if (showsMiniPlayer(it)) 96.dp else 12.dp) + navigationPadding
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
                    val discovery by viewModel.discovery.context.collectAsState()
                    SearchScreen(
                        discoveryContext = discovery,
                        onOpenArtist = viewModel::openArtist,
                        onOpenAlbumDetail = viewModel::openAlbum,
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
                onOpenPrivateCloud = { viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD) },
                onPlayTracks = viewModel::playTracks,
                onTapTrack = { t, i -> viewModel.tapSong(t, i) },
                onOpenAlbum = { viewModel.openAlbum(it.name, it.artist) },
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
        val installedSources = remember(ui.sourcePacks, ui.sourcesReady) {
            if (ui.sourcesReady) ui.sourcePacks.flatMapTo(hashSetOf()) { it.sourceIds } else null
        }
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(c.background)
                // Only the first-run consent card blurs the whole screen; stop recording it afterwards.
                .then(if (ui.consentAccepted) Modifier else Modifier.backdropSource(screenBackdrop)),
        ) {
          CompositionLocalProvider(LocalInstalledSources provides installedSources, LocalBackdrop provides null, LocalSheetBackdrop provides screenBackdrop, LocalSceneFallbackSink provides backdrop, LocalCoveredByPlayer provides playerCovers) {
            // Pages: each slot keeps the ui snapshot it was last shown with, so a page leaving the screen
            // still renders its own content while it slides out. Sub-pages slide in from the right and
            // out to the right on back; tab switches cross-fade.
            AnimatedContent(
                targetState = ui,
                contentKey = { "${it.selectedTab}/${it.overlayStack.size}/${it.activeOverlay}" },
                transitionSpec = {
                    navTransform(
                        MotionPolicy.navDirection(
                            initialState.selectedTab, initialState.overlayStack.size,
                            targetState.selectedTab, targetState.overlayStack.size,
                        ),
                        reduceMotion,
                    )
                },
                label = "pages",
                modifier = Modifier.fillMaxSize().backdropSource(backdrop),
            ) { ui ->
            val isPrimaryPage = ui.activeOverlay == AppOverlay.NONE
            val subPageBottomPadding = bottomPaddingOf(ui.activeOverlay)
            Box(Modifier.fillMaxSize().background(c.background)) {
            // Primary Tabs (首页 / 音乐库 / 搜索 / 我的)
            if (isPrimaryPage) pages.SaveableStateProvider(ui.selectedTab.name) {
                when (ui.selectedTab) {
                    MainTab.HOME -> {
                        DiscoverScreen(
                            home = viewModel.homeLibrary.collectAsState().value,
                            ui = ui,
                            currentPlayingKey = currentTrack?.identityKey,
                            isPlaying = playback.isPlaying,
                            bottomContentPadding = primaryBottomPadding,
                            sceneSource = sceneSource,
                            sceneDynamic = ui.scene.dynamic,
                            recommendedTracks = daily,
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
                            onOpenPrivateCloud = { viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD) },
                            onPlayTracks = viewModel::playTracks,
                            onTapTrack = { t, i -> viewModel.tapSong(t, i) },
                            onOpenAlbum = { viewModel.openAlbum(it.name, it.artist) },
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
                            activeDownloadCount = downloadTasks.count { it.isActive },
                            onOpenSources = { viewModel.openOverlay(AppOverlay.SOURCES) },
                            downloadedCount = downloadTasks.count { it.status == DownloadStatus.COMPLETED },
                            onOpenDownloaded = {
                                val done = downloadTasks.filter { it.status == DownloadStatus.COMPLETED }
                                val uris = done.mapNotNullTo(HashSet()) { it.targetUri.ifBlank { null } }
                                val keys = done.mapTo(HashSet()) { it.trackIdentityKey }
                                val tracks = ui.localTracks.filter { it.uri in uris || it.identityKey in keys }
                                if (tracks.isEmpty()) {
                                    viewModel.openOverlay(AppOverlay.DOWNLOADS)
                                } else {
                                    viewModel.openVirtualCollection(
                                        id = "virtual_downloaded",
                                        title = "已下载",
                                        subtitle = "${tracks.size} 首已下载到本机",
                                        tracks = tracks,
                                    )
                                }
                            },
                            listeningEvents = ledger.events,
                            avatarFile = if (ui.avatarStamp > 0L) viewModel.sceneStore.avatarFile else null,
                            onPickAvatar = { avatarPicker.launch(imageOnly) },
                            onClearAvatar = viewModel::clearAvatar,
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
                        onSaveOrder = viewModel::saveOpenOrder.takeIf { ui.openList != null },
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
                        onBatchDownload = viewModel::downloadTracks,
                        onBatchRemoveFromPlaylist = viewModel::batchRemoveFromPlaylist,
                        onOpenTrackActions = { actionSheetTrack = it },
                        playStats = viewModel.music.stats,
                    )
                }

                AppOverlay.SETTINGS -> {
                    val cacheStats by viewModel.downloadManager.cacheStats.collectAsState()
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
                        onExportDiagnostics = { diagnostics = viewModel.diagnostics() },
                        onOpenPrivateCloud = { viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD) },
                        sleepSummary = sleepTimer.summaryText.takeIf { sleepTimer.active },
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
                    )
                }

                AppOverlay.DESKTOP_LYRICS_SETTINGS -> {
                    DesktopLyricsScreen(
                        config = lyrics ?: FloatingLyricsConfig(),
                        hasOverlayPermission = canOverlay,
                        onUpdate = { config ->
                            lyrics?.let { shown ->
                                lyrics = config
                                viewModel.saveFloatingLyrics(shown, config)
                            }
                        },
                        onRequestPermission = {
                            runCatching { overlayLauncher.launch(FloatingLyricsPermission.buildPermissionIntent(context).setFlags(0)) }
                                .onFailure { viewModel.showMessage("请在系统设置中允许显示在其他应用上层") }
                        },
                        onBack = viewModel::closeOverlay,
                    )
                }

                AppOverlay.PRIVATE_CLOUD -> {
                    PrivateCloudScreen(
                        cloud = cloud,
                        ui = ui,
                        bottomContentPadding = 36.dp,
                        onBack = viewModel::closeOverlay,
                        onOpenQrScanner = openQrScanner,
                        onPair = viewModel::pairWithCloud,
                        onLogin = viewModel::loginWithPassword,
                        onResetPassword = viewModel::resetPasswordWithCode,
                        onSyncNow = viewModel::syncNow,
                        onRefreshProfile = viewModel::refreshCloudProfile,
                        onUpdateNickname = viewModel::updateNickname,
                        onSetInitialPassword = viewModel::setInitialPassword,
                        onDismissFirstJoin = viewModel::dismissFirstJoinPrompt,
                        onChangePassword = viewModel::changePassword,
                        onRenameDevice = viewModel::renameDevice,
                        onRemoveDevice = viewModel::removeDevice,
                        onGenerateDeviceInvite = viewModel::generateDeviceInvite,
                        onDismissDeviceInvite = viewModel::dismissDeviceInvite,
                        onResolveApproval = viewModel::resolveApproval,
                        onSubmitQuotaRequest = viewModel::submitQuotaRequest,
                        onCancelPendingLogin = viewModel::cancelPendingLogin,
                        onLogout = viewModel::logoutCloud,
                        onDismissConflict = viewModel::dismissConflict,
                    )
                }

                AppOverlay.SOURCES -> {
                    SourcesScreen(
                        ui = ui,
                        onBack = viewModel::closeOverlay,
                        onImportSourceFile = { sourcePackPicker.launch(arrayOf("*/*")) },
                        onPreviewSourceUrl = viewModel::previewSourceUrl,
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
                        onPlayDownloadedTrack = { task ->
                            // The queue of a tap is the finished downloads, in the order shown.
                            val found = downloadTasks.filter { it.status == DownloadStatus.COMPLETED }.mapNotNull { done ->
                                ui.localTracks.firstOrNull { it.uri == done.targetUri || it.identityKey == done.trackIdentityKey }
                                    ?.let { done.id to it }
                            }
                            val index = found.indexOfFirst { it.first == task.id }
                            if (index >= 0) viewModel.tapSong(found.map { it.second }, index)
                            else viewModel.showMessage("未能定位已下载文件，请先扫描本地曲库")
                        },
                        bottomContentPadding = subPageBottomPadding,
                        notice = { DownloadNotificationRow() },
                        startWithCache = AppOverlay.SETTINGS in ui.overlayStack,
                    )
                }

                AppOverlay.SCAN_MANAGE -> {
                    ScanManageScreen(
                        config = ui.scanConfig,
                        isScanning = ui.isScanningLocal,
                        onBack = viewModel::closeOverlay,
                        onAddScanFolder = { scanFolderPicker.launch(null) },
                        onToggleFolderEnabled = { entry, enabled -> viewModel.toggleScanFolder(entry.uri, enabled) },
                        onRemoveScanFolder = { entry -> viewModel.removeScanFolder(entry.uri) },
                        onReauthorizeFolder = { scanFolderPicker.launch(null) },
                        onAddExcludedFolders = viewModel::addExcludedFolders,
                        folderChoices = remember(ui.localTracks, ui.mediaStoreExtra) {
                            LibraryManager.folderChoices(ui.localTracks, ui.mediaStoreExtra.folderPaths)
                        },
                        progress = ui.scanProgress,
                        onStopScan = viewModel::stopScan,
                        onRemoveExcludedFolder = viewModel::removeExcludedFolder,
                        onChangeMinDurationSec = viewModel::setMinScanDurationSec,
                        onRescanAll = { requestScan(false) },
                        onIncrementalScan = { requestScan(true) },
                        trackCount = ui.localTracks.size,
                        losslessCount = remember(ui.localTracks) { ui.localTracks.count { it.qualityBadge == "SQ" || it.qualityBadge == "Hi-Res" } },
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
                        onUndoClear = viewModel::undoClearRecentPlays,
                        onDismissUndo = viewModel::dismissRecentClearUndo,
                        onBatchPlayNext = viewModel::batchPlayNext,
                        onBatchAddToPlaylist = requestBatchAdd,
                        onBatchRemove = { list -> viewModel.batchDeleteRecentPlays(list.map { it.identityKey }) },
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
                            bottomContentPadding = subPageBottomPadding,
                            onBack = viewModel::closeOverlay,
                            onReplaceMatch = { itemId, track -> viewModel.replaceImportMatch(pl.id, itemId, track) },
                            onToggleLock = { itemId -> viewModel.toggleImportLock(pl.id, itemId) },
                            onRematchPending = { viewModel.rematchPendingImportItems(pl.id) },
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
                    { viewModel.openOverlay(AppOverlay.PREFERENCES) }, { showAddMusic = true },
                    bottomContentPadding = subPageBottomPadding,
                )
                AppOverlay.STATS -> StatsRoute(viewModel, viewModel::openArtist, viewModel::openAlbum)
                AppOverlay.PREFERENCES -> PreferencesRoute(viewModel)
                AppOverlay.DUPLICATES -> SmartDuplicates(ui.localTracks, viewModel::closeOverlay, viewModel::playNow) { tracks ->
                    viewModel.removeTracksFromLibrary(tracks.map { it.identityKey })
                }
                AppOverlay.ABOUT -> {
                    val updateState by viewModel.updates.state.collectAsState()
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
                    val updateState by viewModel.updates.state.collectAsState()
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

            val miniPlayer: @Composable (TrackItem, androidx.compose.ui.unit.Dp) -> Unit = { track, bottomGap ->
                FloatingMiniPlayer(
                    track = track,
                    isPlaying = playback.isPlaying,
                    progress = currentProgress,
                    onOpenPlayer = {
                        playerOrigin = miniCoverBounds
                        viewModel.openPlayer()
                    },
                    onCoverBounds = { miniCoverBounds = it },
                    onTogglePlay = viewModel.playback::togglePlayPause,
                    onNext = viewModel.playback::skipToNext,
                    onOpenQueue = { queueOpen = true },
                    bottomGap = bottomGap,
                )
            }
            AnimatedVisibility(
                visible = isPrimaryPage && !keyboard,
                enter = slideInVertically(Motion.tween(Motion.LONG, Motion.Decelerate)) { it / 2 } + fadeIn(Motion.tween(Motion.MEDIUM)),
                exit = slideOutVertically(Motion.tween(Motion.SHORT, Motion.Accelerate)) { it / 2 } + fadeOut(Motion.tween(Motion.QUICK)),
                modifier = Modifier.align(Alignment.BottomCenter).sideInsets(),
            ) {
                CompositionLocalProvider(LocalCoveredByPlayer provides playerCovers) {
                    Column {
                        currentTrack?.let { miniPlayer(it, 6.dp) }
                        CapsuleBottomBar(selectedTab = ui.selectedTab, onSelectTab = viewModel::selectTab)
                    }
                }
            }
            AnimatedVisibility(
                visible = showsMiniPlayer(ui.activeOverlay),
                enter = slideInVertically(Motion.tween(Motion.LONG, Motion.Decelerate)) { it } + fadeIn(Motion.tween(Motion.MEDIUM)),
                exit = slideOutVertically(Motion.tween(Motion.SHORT, Motion.Accelerate)) { it } + fadeOut(Motion.tween(Motion.QUICK)),
                modifier = Modifier.align(Alignment.BottomCenter).sideInsets(),
            ) {
                // Keeps showing the last track while it slides away (currentTrack may already be null).
                val miniTrack = currentTrack ?: return@AnimatedVisibility
                Box(
                    modifier = Modifier
                        .align(Alignment.BottomCenter)
                        .fillMaxWidth()
                        .navigationBarsPadding()
                        .imePadding(),
                ) {
                    CompositionLocalProvider(LocalCoveredByPlayer provides playerCovers) { miniPlayer(miniTrack, 14.dp) }
                }
            }

            // Refined Desktop-Style Floating Pill Toast
            PageMessages(
                messages,
                Modifier.zIndex(1f)
                    .align(Alignment.BottomCenter)
                    .navigationBarsPadding()
                    .imePadding()
                    .padding(bottom = if (!isPrimaryPage) 82.dp else if (currentTrack != null) 160.dp else 94.dp, start = 24.dp, end = 24.dp),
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
            com.markio520.cloudymusic.ui.player.PlayerExpandHost(
                visible = ui.isPlayerExpanded && currentTrack != null,
                source = playerOrigin,
                drag = playerDrag,
                onClose = viewModel::closePlayer,
            ) {
                NowPlayingScreen(
                    dragState = playerDrag,
                    playback = playback,
                    position = { playbackNow.value.positionMs },
                    onOpenAlbum = {
                        viewModel.closePlayer()
                        viewModel.openAlbum(it.album, it.artist)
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
                    onCycleStageStyle = viewModel::cycleStageStyle,
                    onTogglePlay = viewModel.playback::togglePlayPause,
                    onNext = viewModel.playback::skipToNext,
                    onPrevious = { bySwipe -> viewModel.playback.skipToPrevious(restart = !bySwipe) },
                    onSeek = viewModel.playback::seekTo,
                    onCyclePlayMode = viewModel::cyclePlayMode,
                    onToggleFavorite = viewModel::toggleFavorite,
                    onAddToPlaylist = { trackToAddToPlaylist = it },
                    lyricsPrefs = ui.lyricsPrefs,
                    onOpenMore = { panel -> playerMorePanel = panel },
                    onRetryPlayback = viewModel.playback::retryCurrent,
                    onDismissError = viewModel.playback::clearError,
                    sceneSource = sceneSource,
                    sceneDynamic = ui.scene.dynamic,
                    isPrivateFm = ui.isPrivateFm &&
                        playback.playSource == com.markio520.cloudymusic.data.stats.ListeningPlaySources.FM,
                    isDownloaded = currentTrack != null && currentTrack.identityKey in downloadedKeys,
                    onDownload = viewModel::downloadTrack,
                    // In FM, dislike also drops the track from the FM queue (MusicInsights.applyFeedback).
                    onFmDislike = viewModel.music::dislike,
                    onFmReduceArtist = { viewModel.music.reduceArtist(it.artist) },
                )
            }

            // Player More Bottom Sheet (P01-P03, E01-E02, D01, L04)
            if (playerMorePanel != null && currentTrack != null) {
                PlayerMoreBottomSheet(
                    track = currentTrack,
                    playback = playback,
                    sleepTimer = sleepTimer,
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
                    onAddToPlaylist = { trackToAddToPlaylist = currentTrack },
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
                        viewModel.openAlbum(it.album, it.artist)
                    },
                    onShowDetails = { detailSheetTrack = it },
                    onShareAudio = viewModel::shareAudioFile,
                    onSetRingtone = { kind -> viewModel.setRingtone(currentTrack, kind) },
                    onOpenOutputSwitcher = if (OutputSwitcher.supported) {
                        { if (!OutputSwitcher.show(context)) viewModel.showMessage("系统没有打开面板，请在通知栏的播放卡片里切换") }
                    } else null,
                    onUpdateLyricsPrefs = viewModel::updateLyricsPrefs,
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
                    onUpdateFloatingLyrics = { config ->
                        lyrics?.let { shown ->
                            lyrics = config
                            viewModel.saveFloatingLyrics(shown, config)
                        }
                    },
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
                    state = sleepTimer,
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
                TrackActionBottomSheet(
                    track = tr,
                    isFavorite = tr.identityKey in ui.favoriteKeys,
                    isDownloaded = tr.identityKey in downloadedKeys,
                    showRemoveFromPlaylist = activePl != null && ui.activeOverlay == AppOverlay.PLAYLIST_DETAIL,
                    showRemoveFromLibrary = tr.isLocal,
                    onDismiss = { actionSheetTrack = null },
                    onPlayNext = { viewModel.playNext(tr) },
                    onAppendToQueue = { viewModel.appendToQueue(listOf(tr)) },
                    onToggleFavorite = { viewModel.toggleFavorite(tr) },
                    onAddToPlaylist = { trackToAddToPlaylist = tr },
                    onDownload = { viewModel.downloadTrack(tr) },
                    onShowDetails = { detailSheetTrack = tr },
                    onOpenArtist = viewModel::openArtist,
                    onOpenAlbum = if (ui.localTracks.any { it.album == tr.album }) viewModel::openAlbum else null,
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
                                pendingExport = true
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

            // Batch Add-to-Playlist Picker Dialog
            batchTracksToAdd?.let { list ->
                var creating by remember(list) { mutableStateOf(false) }
                var name by remember(list) { mutableStateOf("") }
                CloudyDialog(
                    title = if (creating) "新建歌单并加入（${list.size} 首）" else "批量添加到歌单（${list.size} 首）",
                    onDismissRequest = { batchTracksToAdd = null },
                    onSecondary = { creating = false },
                    onBack = { creating.also { creating = false } },
                    confirmLabel = if (creating) "新建并加入" else "关闭",
                    confirmEnabled = !creating || name.isNotBlank(),
                    dismissLabel = if (creating) "返回" else null,
                    onConfirm = {
                        if (creating) viewModel.createPlaylistWithTracks(name, list, sheets.onTracksAdded)
                        batchTracksToAdd = null
                    },
                ) {
                    if (creating) {
                        CloudyTextField(value = name, onValueChange = { name = it }, placeholder = "歌单名称")
                    } else LazyColumn(Modifier.weight(1f, fill = false), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        item(key = "bpl_new") {
                            Text(
                                "+ 新建歌单并加入", color = c.accent,
                                modifier = Modifier.fillMaxWidth().clickable { creating = true }.padding(14.dp),
                            )
                        }
                        items(ui.playlists, key = { "bpl_${it.id}" }) { pl ->
                            Text(
                                "${pl.name}（${pl.trackCount} 首）",
                                style = MaterialTheme.typography.titleMedium,
                                color = c.inkPrimary,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(12.dp))
                                    .background(c.hoverVeil)
                                    .clickable {
                                        viewModel.batchAddToPlaylist(pl.id, list, sheets.onTracksAdded)
                                        batchTracksToAdd = null
                                    }
                                    .padding(horizontal = 14.dp, vertical = 12.dp),
                            )
                        }
                    }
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
            ) {}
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
                    Text("跳过重复 ${plan.duplicates} 条 · 缺标题 ${plan.missing} 条 · 待匹配 ${plan.pending} 首",
                        style = MaterialTheme.typography.bodyMedium, color = c.warn)
                    if (plan.tracks.isEmpty()) Text("没有有效歌曲，请重新选择文件")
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
        val updateDialog by viewModel.updates.dialogOpen.collectAsState()
        val updateState by viewModel.updates.state.collectAsState()
        val runUpdateStep: (UpdateStep) -> Unit = { step ->
            when (step) {
                is UpdateStep.OpenPage -> openWebPage(step.url)
                UpdateStep.AllowInstalling, UpdateStep.Running -> Unit
            }
        }
        val allowInstalling = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) {
            if (context.packageManager.canRequestPackageInstalls()) runUpdateStep(viewModel.updates.startUpdate())
        }
        val startUpdate = {
            val step = viewModel.updates.startUpdate()
            if (step != UpdateStep.AllowInstalling) runUpdateStep(step) else runCatching {
                allowInstalling.launch(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:${context.packageName}")))
            }.onFailure { viewModel.showMessage("请在系统设置里允许 Cloudy 安装应用") }
            Unit
        }
        val available = (updateState as? com.markio520.cloudymusic.ui.UpdateUiState.Available)?.result
        if (updateDialog && available != null) {
            UpdateAvailableDialog(
                result = available,
                onLater = viewModel.updates::dismissDialog,
                onUpdate = startUpdate,
            )
        }
        val updateInstall by viewModel.updates.install.collectAsState()
        updateInstall?.let { UpdateProgressDialog(it, onClose = viewModel.updates::cancelInstall) }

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
                onAgree = viewModel::acceptConsent,
                onDisagree = { consentStep = ConsentStep.REQUIRED },
                onExit = { (context as? ComponentActivity)?.finish() },
                onReview = { consentStep = ConsentStep.WELCOME },
                onOpenTerms = { viewModel.openOverlay(AppOverlay.LEGAL_TERMS) },
                onOpenPrivacy = { viewModel.openOverlay(AppOverlay.LEGAL_PRIVACY) },
            )
        }

        // Global Add-to-Playlist Picker Dialog
        trackToAddToPlaylist?.let { track ->
            var included by remember(track) { mutableStateOf<Set<String>?>(null) }
            LaunchedEffect(track, ui.playlists) { included = viewModel.playlistMembership(track) }
            var creating by remember(track) { mutableStateOf(false) }
            var name by remember(track) { mutableStateOf("") }
            CloudyDialog(
                title = if (creating) "新建歌单并加入" else "添加到歌单",
                subtitle = "${track.title} · ${track.artist}",
                onDismissRequest = { trackToAddToPlaylist = null },
                onSecondary = { creating = false },
                onBack = { creating.also { creating = false } },
                confirmLabel = if (creating) "新建并加入" else "关闭",
                confirmEnabled = !creating || name.isNotBlank(),
                dismissLabel = if (creating) "返回" else null,
                onConfirm = {
                    if (creating) viewModel.createPlaylistWithTrack(name, track)
                    trackToAddToPlaylist = null
                },
            ) {
                if (creating) {
                    CloudyTextField(value = name, onValueChange = { name = it }, placeholder = "歌单名称")
                } else {
                    LazyColumn(Modifier.weight(1f, fill = false), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        item {
                            Text(
                                "+ 新建歌单并加入", color = c.accent,
                                modifier = Modifier.fillMaxWidth().clickable { creating = true }.padding(14.dp),
                            )
                        }
                        items(ui.playlists, key = { it.id }) { pl ->
                            Text(
                                "${pl.name}（${pl.trackCount} 首）" + if (included?.contains(pl.id) == true) " · 已添加" else "",
                                style = MaterialTheme.typography.titleMedium,
                                color = if (included?.contains(pl.id) == true) c.inkMuted else c.inkPrimary,
                                modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).background(c.hoverVeil)
                                    .clickable(enabled = included?.contains(pl.id) == false) {
                                        viewModel.addTrackToPlaylist(pl.id, track)
                                        trackToAddToPlaylist = null
                                    }.padding(horizontal = 14.dp, vertical = 12.dp),
                            )
                        }
                    }
                }
            }
        }
      }
        }
    }
}
