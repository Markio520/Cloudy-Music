package com.markio520.cloudymusic

import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.rememberScrollState
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.components.LocalCoveredByPlayer
import com.markio520.cloudymusic.ui.components.rememberSystemReduceMotion
import com.markio520.cloudymusic.ui.components.navTransform
import com.markio520.cloudymusic.ui.components.MotionPolicy
import com.markio520.cloudymusic.ui.components.Motion
import com.markio520.cloudymusic.ui.components.LocalReduceMotion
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
import com.markio520.cloudymusic.model.playlistFileName
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.player.EnhancedQueueSheet
import com.markio520.cloudymusic.ui.player.PlayerMoreBottomSheet
import com.markio520.cloudymusic.ui.player.PlayerMoreSubPanel
import com.markio520.cloudymusic.ui.components.PlaylistExportBottomSheet
import com.markio520.cloudymusic.ui.components.TrackActionBottomSheet
import com.markio520.cloudymusic.ui.screens.DownloadsScreen
import com.markio520.cloudymusic.ui.screens.PlaylistImportManageScreen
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
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Snackbar
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SnackbarResult
import androidx.compose.material3.Surface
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
import androidx.compose.runtime.SideEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import androidx.core.content.ContextCompat
import androidx.core.view.WindowCompat
import androidx.lifecycle.lifecycleScope
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.data.PLAYLIST_LIMIT
import com.markio520.cloudymusic.data.SOURCE_LIMIT
import com.markio520.cloudymusic.data.readDocumentText
import com.markio520.cloudymusic.data.acceptExternalUri
import com.markio520.cloudymusic.ui.AppOverlay
import com.markio520.cloudymusic.ui.MusicPage
import com.markio520.cloudymusic.ui.screens.*
import com.markio520.cloudymusic.overlay.FloatingLyricsConfig
import com.markio520.cloudymusic.overlay.FloatingLyricsPermission
import com.markio520.cloudymusic.system.SystemShareAndShortcuts as Sharing
import kotlinx.coroutines.flow.first
import com.markio520.cloudymusic.ui.components.AddMusicSheet
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CapsuleBottomBar
import com.markio520.cloudymusic.ui.components.FloatingMiniPlayer
import com.markio520.cloudymusic.ui.components.LocalBackdrop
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
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private const val PENDING_EXPORT = "pending-export.txt"

class MainActivity : ComponentActivity() {

    private val viewModel: MainViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        if (savedInstanceState == null) {
            handleIncomingIntent(intent)
        }
        setContent {
            CloudyRoot(viewModel = viewModel)
        }
    }

    override fun onStart() {
        super.onStart()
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
        handleIncomingIntent(intent)
    }

    private fun handleIncomingIntent(incoming: Intent?) {
        if (incoming == null) return
        // Files / shortcuts opened before first-run consent are handled once the user agrees.
        val consent = (application as CloudyApp).consent
        if (!consent.isAccepted) {
            lifecycleScope.launch {
                consent.accepted.first { it }
                handleIncomingIntent(incoming)
            }
            return
        }
        if (incoming.getBooleanExtra(com.markio520.cloudymusic.widget.EXTRA_OPEN_NOW_PLAYING, false)) {
            viewModel.openPlayerWhenRestored()
            return
        }
        val action = incoming.action ?: return
        val mime = incoming.type.orEmpty().lowercase()
        when (action) {
            Sharing.ACTION_SHORTCUT_SEARCH -> viewModel.openSearch()
            Sharing.ACTION_SHORTCUT_FAVORITES, Sharing.ACTION_SHORTCUT_RECENT,
            Sharing.ACTION_SHORTCUT_FM, Sharing.ACTION_SHORTCUT_PLAYLIST -> lifecycleScope.launch {
                val ui = viewModel.ui.first { it.libraryReady }
                viewModel.closePlayer()
                when (action) {
                    Sharing.ACTION_SHORTCUT_RECENT -> viewModel.openOverlay(AppOverlay.RECENT_PLAYS)
                    Sharing.ACTION_SHORTCUT_FAVORITES -> viewModel.openVirtualCollection(
                        "virtual_likes", "我喜欢的音乐", "${ui.favoriteTracks.size} 首红心私藏", ui.favoriteTracks,
                    )
                    Sharing.ACTION_SHORTCUT_FM -> viewModel.playPrivateFm()
                    Sharing.ACTION_SHORTCUT_PLAYLIST -> {
                        val id = incoming.getStringExtra(Sharing.EXTRA_PLAYLIST_ID)
                        ui.playlists.firstOrNull { it.id == id }?.let(viewModel::openPlaylist)
                            ?: viewModel.showMessage("找不到此歌单，可能已移除")
                    }
                }
            }
            Intent.ACTION_VIEW -> {
                val uri = incoming.data ?: return
                val path = uri.toString().lowercase()
                val isPlaylist = mime.contains("mpegurl") || mime.contains("csv") || mime.contains("json") ||
                    path.endsWith(".m3u8") || path.endsWith(".m3u") || path.endsWith(".csv") || path.endsWith(".json")
                if (isPlaylist) {
                    lifecycleScope.launch {
                        val text = withContext(Dispatchers.IO) {
                            runCatching {
                                require(acceptExternalUri(uri))
                                contentResolver.openInputStream(uri)?.use { it.readDocumentText(PLAYLIST_LIMIT) }
                            }.getOrNull()
                        }
                        if (!text.isNullOrBlank()) {
                            viewModel.setPendingReimportPlaylist(null)
                            viewModel.previewPlaylistImport(text, playlistFileName(uri.lastPathSegment.orEmpty()))
                        } else {
                            viewModel.showMessage("无法读取歌单，请检查文件权限和大小（上限 16 MB）")
                        }
                    }
                } else {
                    viewModel.handleExternalAudioUris(listOf(uri))
                }
            }
            Intent.ACTION_SEND -> {
                @Suppress("DEPRECATION")
                val uri = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                    incoming.getParcelableExtra(Intent.EXTRA_STREAM, Uri::class.java)
                } else {
                    incoming.getParcelableExtra(Intent.EXTRA_STREAM)
                }
                if (uri != null) viewModel.handleExternalAudioUris(listOf(uri))
            }
            Intent.ACTION_SEND_MULTIPLE -> {
                @Suppress("DEPRECATION")
                val uris = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                    incoming.getParcelableArrayListExtra(Intent.EXTRA_STREAM, Uri::class.java)
                } else {
                    incoming.getParcelableArrayListExtra(Intent.EXTRA_STREAM)
                }
                if (!uris.isNullOrEmpty()) viewModel.handleExternalAudioUris(uris)
            }
        }
    }
}

@Composable
private fun CloudyRoot(viewModel: MainViewModel) {
    val ui by viewModel.ui.collectAsState()
    // The position ticks ~16×/s: the root only follows everything else, position readers take [playbackNow].
    val playbackNow = viewModel.playbackState.collectAsState()
    val playback by remember { androidx.compose.runtime.derivedStateOf { playbackNow.value.copy(positionMs = 0L) } }
    val sleepTimer by viewModel.sleepTimerState.collectAsState()
    val audioEffects by viewModel.audioEffectState.collectAsState()
    val downloadTasks by viewModel.downloadTasks.collectAsState()
    val downloadedKeys by viewModel.downloadedKeys.collectAsState()
    val context = LocalContext.current
    val daily by viewModel.music.daily.collectAsState()
    val ledger by viewModel.music.ledger.collectAsState()
    val app = context.applicationContext as CloudyApp
    var audioPanel by rememberSaveable { mutableStateOf(false) }
    var canOverlay by remember { mutableStateOf(FloatingLyricsPermission.canDrawOverlays(context)) }
    // null until read: saving an edit of the defaults would overwrite the user's settings.
    var lyrics by remember { mutableStateOf<FloatingLyricsConfig?>(null) }
    val overlayLauncher = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        canOverlay = FloatingLyricsPermission.canDrawOverlays(context)
        viewModel.showMessage(if (canOverlay) "权限已授予，可开启悬浮歌词" else "未授予悬浮窗权限，播放不受影响")
    }
    LaunchedEffect(ui.activeOverlay, ui.isPlayerExpanded) {
        if (ui.activeOverlay == AppOverlay.SETTINGS || ui.isPlayerExpanded) {
            canOverlay = FloatingLyricsPermission.canDrawOverlays(context)
            lyrics = withContext(Dispatchers.IO) { FloatingLyricsConfig.load(app.repository.db) }
        }
    }
    val snackbarHostState = remember { SnackbarHostState() }

    var showAddMusic by rememberSaveable { mutableStateOf(false) }
    var showQrScanner by remember { mutableStateOf(false) }
    var trackToAddToPlaylist by remember { mutableStateOf<TrackItem?>(null) }
    var batchTracksToAdd by remember { mutableStateOf<List<TrackItem>?>(null) }
    var batchAdded by remember { mutableStateOf({}) }
    // Multi-select stays on until the songs really were added.
    val requestBatchAdd: (List<TrackItem>, () -> Unit) -> Unit = { list, added ->
        batchTracksToAdd = list
        batchAdded = added
    }
    var actionSheetTrack by remember { mutableStateOf<TrackItem?>(null) }
    var detailSheetTrack by remember { mutableStateOf<TrackItem?>(null) }
    var playerMorePanel by remember { mutableStateOf<PlayerMoreSubPanel?>(null) }
    var exportRequest by remember { mutableStateOf<Triple<String, List<TrackItem>, Pair<List<TrackItem>, List<TrackItem>>>?>(null) }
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
    LaunchedEffect(playback.queue.isEmpty(), playback.canUndoQueueClear) {
        if (playback.queue.isEmpty() && !playback.canUndoQueueClear) {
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

    fun denied(permission: String, message: String) {
        val canAsk = (context as? ComponentActivity)?.shouldShowRequestPermissionRationale(permission) == true
        scope.launch {
            val result = snackbarHostState.showSnackbar(
                message, actionLabel = if (canAsk) null else "应用设置", duration = SnackbarDuration.Long,
            )
            if (result == SnackbarResult.ActionPerformed) {
                context.startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:${context.packageName}")))
            }
        }
    }

    val notificationPermission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (!granted && Build.VERSION.SDK_INT >= 33) {
            denied(Manifest.permission.POST_NOTIFICATIONS, "未授予通知权限")
        }
    }
    var notificationRequested by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(playback.isPlaying) {
        if (Build.VERSION.SDK_INT >= 33 && playback.isPlaying && !notificationRequested && ui.consentAccepted) {
            val asked = withContext(Dispatchers.IO) {
                context.getSharedPreferences("permissions", android.content.Context.MODE_PRIVATE)
                    .getBoolean("notifications", false)
            }
            notificationRequested = true
            if (!asked && ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
                notificationPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
                withContext(Dispatchers.IO) {
                    context.getSharedPreferences("permissions", android.content.Context.MODE_PRIVATE)
                        .edit().putBoolean("notifications", true).apply()
                }
            }
        }
    }

    // Snackbar feedback observer
    LaunchedEffect(ui.snackbarMessage, ui.snackbarUndo) {
        val msg = ui.snackbarMessage ?: return@LaunchedEffect
        val undoAction = ui.snackbarUndo
        val undo = undoAction != null || viewModel.music.canUndo.value && viewModel.music.feedbackMessage == msg
        val result = snackbarHostState.showSnackbar(
            msg, actionLabel = if (undo) "撤销" else null, duration = SnackbarDuration.Short,
        )
        if (undo && result == androidx.compose.material3.SnackbarResult.ActionPerformed) {
            if (undoAction != null) undoAction() else viewModel.music.undoFeedback()
        }
        viewModel.clearSnackbar()
    }
    LaunchedEffect(playback.errorMessage) {
        val err = playback.errorMessage ?: return@LaunchedEffect
        // The open player shows the same error in its own banner. The error itself stays until a retry
        // works, the song changes or the banner is closed, so 重试 is still there later.
        if (!viewModel.ui.value.isPlayerExpanded) snackbarHostState.showSnackbar(err)
    }

    // Scoped Storage audio permission launcher
    val audioPermission = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
        Manifest.permission.READ_MEDIA_AUDIO
    } else {
        Manifest.permission.READ_EXTERNAL_STORAGE
    }
    val audioPermLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { granted ->
        if (granted) viewModel.scanLocalMusic() else denied(audioPermission, "扫描音乐需要音频权限，也可以手动选择文件")
    }
    val requestScanLocal = {
        if (ContextCompat.checkSelfPermission(context, audioPermission) == PackageManager.PERMISSION_GRANTED) {
            viewModel.scanLocalMusic()
        } else {
            audioPermLauncher.launch(audioPermission)
        }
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
        if (treeUri != null) viewModel.importSafFolder(treeUri)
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
            runCatching {
                context.contentResolver.takePersistableUriPermission(uri, Intent.FLAG_GRANT_READ_URI_PERMISSION)
            }
            viewModel.updatePlaylistMeta(plId, customCoverUri = uri.toString())
            viewModel.showMessage("已更新歌单封面")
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

    val exportFileCreator = rememberLauncherForActivityResult(
        ActivityResultContracts.CreateDocument("*/*"),
    ) { uri ->
        val export = java.io.File(context.cacheDir, PENDING_EXPORT)
        val waiting = pendingExport
        pendingExport = false
        if (uri != null && waiting) {
            scope.launch {
                val content = withContext(Dispatchers.IO) { runCatching { export.readText() }.getOrNull() }
                    ?: return@launch viewModel.showMessage("导出失败：内容已丢失，请重新导出")
                val res = com.markio520.cloudymusic.data.PlaylistExporter.writeExportToUri(context, uri, content)
                viewModel.showMessage(if (res.isSuccess) "歌单文件已导出保存" else "导出失败：${res.exceptionOrNull()?.message ?: "无法写入"}")
            }
        }
    }

    fun readDocument(uri: Uri, limit: Int = PLAYLIST_LIMIT, onRead: (String) -> Unit) {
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
    val playlistImportPicker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri == null) {
            viewModel.setPendingReimportPlaylist(null)
            return@rememberLauncherForActivityResult
        }
        readDocument(uri) { text ->
            scope.launch {
                val name = withContext(Dispatchers.IO) {
                    runCatching {
                        context.contentResolver.query(uri, arrayOf(android.provider.OpenableColumns.DISPLAY_NAME), null, null, null)
                            ?.use { if (it.moveToFirst()) it.getString(0) else null }
                    }.getOrNull()
                }
                viewModel.previewPlaylistImport(text, playlistFileName(name.orEmpty()))
            }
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

    val reduceMotion = rememberSystemReduceMotion()
    // Where the player expands from: the bottom-bar disc or the mini player cover, whichever was tapped.
    var playerOrigin by remember { mutableStateOf<androidx.compose.ui.geometry.Rect?>(null) }
    var discBounds by remember { mutableStateOf<androidx.compose.ui.geometry.Rect?>(null) }
    var miniCoverBounds by remember { mutableStateOf<androidx.compose.ui.geometry.Rect?>(null) }
    val playerDrag = remember { com.markio520.cloudymusic.ui.player.PlayerDragState() }
    CompositionLocalProvider(LocalReduceMotion provides reduceMotion) {
    CloudyMusicTheme(
        preference = ui.themePreference,
        accentPreset = ui.accentPreset,
        material = ui.surfaceMaterial,
        coverAccentLight = currentTrack?.let { ambient.accentLight },
        coverAccentDark = currentTrack?.let { ambient.accentDark },
    ) {
        val c = CloudyTheme.colors
        val view = LocalView.current
        val darkSystemChrome = c.isDark || ui.isPlayerExpanded || showQrScanner
        // 首页 draws its scene under the status bar: icons stay white there in both themes.
        val sceneUnderStatusBar = ui.selectedTab == MainTab.HOME && ui.activeOverlay == AppOverlay.NONE
        SideEffect {
            val window = (context as? ComponentActivity)?.window ?: return@SideEffect
            val insetsController = WindowCompat.getInsetsController(window, view)
            insetsController.isAppearanceLightStatusBars = !(darkSystemChrome || sceneUnderStatusBar)
            insetsController.isAppearanceLightNavigationBars = !darkSystemChrome
        }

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
        val primaryBottomPadding = 100.dp + WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
        val keyboard = WindowInsets.ime.getBottom(LocalDensity.current) > 0
        val subPageBottomPadding = (if (currentTrack != null && !keyboard) 96.dp else 12.dp) +
            WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()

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
                        bottomContentPadding = if (onBack == null) primaryBottomPadding else subPageBottomPadding,
                        onBack = onBack,
                        onQueryChange = viewModel::updateSearchQuery,
                        onSelectScope = viewModel::setSearchScope,
                        onSearchSubmit = viewModel::executeRemoteSearch,
                        onPlayNow = viewModel::playNow,
                        onClearHistory = viewModel::clearSearchHistory,
                        onRemoveHistory = viewModel::removeSearchHistory,
                        onPlayTracks = viewModel::playTracks,
                        onTapTrack = { t, i -> viewModel.tapSong(t, i) { viewModel.playTracks(t, i) } },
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
                ui = ui,
                currentPlayingKey = currentTrack?.identityKey,
                isPlaying = playback.isPlaying,
                bottomContentPadding = subPageBottomPadding,
                onQueryChange = viewModel::updateLibraryQuery,
                onAddMusic = { showAddMusic = true },
                onOpenPrivateCloud = { viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD) },
                onPlayTracks = viewModel::playTracks,
                onTapTrack = { t, i -> viewModel.tapSong(t, i) { viewModel.playTracks(t, i) } },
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
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(c.background)
                // Only the first-run consent card blurs the whole screen; stop recording it afterwards.
                .then(if (ui.consentAccepted) Modifier else Modifier.backdropSource(screenBackdrop)),
        ) {
          CompositionLocalProvider(LocalBackdrop provides null, LocalSheetBackdrop provides screenBackdrop, LocalSceneFallbackSink provides backdrop, LocalCoveredByPlayer provides playerCovers) {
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
            Box(Modifier.fillMaxSize().background(c.background)) {
            // Primary Tabs (首页 / 音乐库 / 搜索 / 我的)
            if (isPrimaryPage) pages.SaveableStateProvider(ui.selectedTab.name) {
                when (ui.selectedTab) {
                    MainTab.HOME -> {
                        DiscoverScreen(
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
                            onPlayRecent = { t, i -> viewModel.tapSong(t, i) { viewModel.playTracks(t, i) } },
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
                            ui = ui,
                            currentPlayingKey = currentTrack?.identityKey,
                            isPlaying = playback.isPlaying,
                            bottomContentPadding = primaryBottomPadding,
                            onQueryChange = viewModel::updateLibraryQuery,
                            onAddMusic = { showAddMusic = true },
                            onOpenPrivateCloud = { viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD) },
                            onPlayTracks = viewModel::playTracks,
                            onTapTrack = { t, i -> viewModel.tapSong(t, i) { viewModel.playTracks(t, i) } },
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
                            onImportPlaylistFile = {
                                viewModel.setPendingReimportPlaylist(null)
                                playlistImportPicker.launch(arrayOf("*/*"))
                            },
                            onPinPlaylist = pinPlaylist,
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
                        onAddSong = { viewModel.addTrackToPlaylist(ui.activePlaylist!!.id, it) },
                        choices = ui.localTracks,
                        onRenamePlaylist = viewModel::renamePlaylist,
                        onDeletePlaylist = viewModel::deletePlaylist,
                        onExportedNotice = viewModel::showMessage,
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
                            exportRequest = Triple(name, full, filtered to selected)
                        },
                        onBatchFavorite = viewModel::batchSmartToggleFavorite,
                        onBatchAddToPlaylist = requestBatchAdd,
                        onBatchDownload = viewModel::downloadTracks,
                        onBatchRemoveFromPlaylist = viewModel::batchRemoveFromPlaylist,
                        onOpenTrackActions = { actionSheetTrack = it },
                    )
                }

                AppOverlay.SETTINGS -> {
                    val cacheStats by viewModel.downloadManager.cacheStats.collectAsState()
                    val settingsScope = rememberCoroutineScope()
                    LaunchedEffect(Unit) { viewModel.downloadManager.scanCacheStats() }
                    SettingsScreen(
                        cacheBytes = cacheStats.totalCacheBytes,
                        onClearCache = {
                            settingsScope.launch {
                                viewModel.downloadManager.clearAllCache()
                                viewModel.showMessage("缓存已清除")
                            }
                        },
                        onOpenProAudio = { audioPanel = true },
                        onOpenAbout = { viewModel.openOverlay(AppOverlay.ABOUT) },
                        ui = ui,
                        onBack = viewModel::closeOverlay,
                        onSelectTheme = viewModel::setThemePreference,
                        onSelectAccent = viewModel::setAccentPreset,
                        onSelectMaterial = viewModel::setSurfaceMaterial,
                        onSelectStageStyle = viewModel::setStageStyle,
                        onToggleSwipeToSkip = viewModel::setSwipeToSkip,
                        onSetTapSongInserts = viewModel::setTapSongInserts,
                        onOpenPrivateCloud = { viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD) },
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
                            val found = ui.localTracks.firstOrNull { it.uri == task.targetUri || it.identityKey == task.trackIdentityKey }
                            if (found != null) viewModel.playNow(found)
                            else viewModel.showMessage("未能定位已下载文件，请先扫描本地曲库")
                        },
                        bottomContentPadding = subPageBottomPadding,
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
                        onAddExcludedFolder = viewModel::addExcludedFolder,
                        onRemoveExcludedFolder = viewModel::removeExcludedFolder,
                        onChangeMinDurationSec = viewModel::setMinScanDurationSec,
                        onRescanAll = { viewModel.rescanManagedFolders(incremental = false) },
                        onIncrementalScan = { viewModel.rescanManagedFolders(incremental = true) },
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
                        onPlayTrack = { t, i -> viewModel.tapSong(t, i) { viewModel.playTracks(t, i) } },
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
                            onReimport = {
                                viewModel.setPendingReimportPlaylist(pl.id)
                                playlistImportPicker.launch(arrayOf("*/*"))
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
                AppOverlay.DUPLICATES -> SmartDuplicates(ui.localTracks, viewModel::closeOverlay) { tracks ->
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
          CompositionLocalProvider(LocalBackdrop provides backdrop, LocalSheetBackdrop provides screenBackdrop) {

            LaunchedEffect(currentTrack != null, isPrimaryPage) {
                val hints = context.getSharedPreferences("hints", android.content.Context.MODE_PRIVATE)
                if (currentTrack != null && isPrimaryPage && !hints.getBoolean("capsule", false)) {
                    viewModel.showMessage("点封面展开播放页，长按可播放或暂停")
                    hints.edit().putBoolean("capsule", true).apply()
                }
            }
            AnimatedVisibility(
                visible = isPrimaryPage,
                enter = slideInVertically(Motion.tween(Motion.LONG, Motion.Decelerate)) { it / 2 } + fadeIn(Motion.tween(Motion.MEDIUM)),
                exit = slideOutVertically(Motion.tween(Motion.SHORT, Motion.Accelerate)) { it / 2 } + fadeOut(Motion.tween(Motion.QUICK)),
                modifier = Modifier.align(Alignment.BottomCenter).sideInsets(),
            ) {
                CompositionLocalProvider(LocalCoveredByPlayer provides playerCovers) {
                CapsuleBottomBar(
                    selectedTab = ui.selectedTab,
                    currentTrack = currentTrack,
                    isPlaying = playback.isPlaying,
                    progress = currentProgress,
                    onSelectTab = viewModel::selectTab,
                    onTogglePlay = viewModel.playback::togglePlayPause,
                    onOpenPlayer = {
                        if (currentTrack == null) showAddMusic = true else {
                            playerOrigin = discBounds
                            viewModel.openPlayer()
                        }
                    },
                    onDiscBounds = { discBounds = it },
                )
                }
            }
            AnimatedVisibility(
                visible = !isPrimaryPage && currentTrack != null && !keyboard && when (ui.activeOverlay) {
                // Sub-pages that show the mini player in the design (11, 14–16, 20, 21) plus list pages like them.
                AppOverlay.SEARCH, AppOverlay.PLAYLIST_DETAIL, AppOverlay.STATS, AppOverlay.DAILY,
                AppOverlay.DOWNLOADS, AppOverlay.RECENT_PLAYS, AppOverlay.PLAYLIST_IMPORT_MANAGE,
                AppOverlay.LIBRARY_FOLDERS, AppOverlay.LIBRARY_SOURCES, AppOverlay.MUSIC_DETAIL -> true
                else -> false
            },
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
                    CompositionLocalProvider(LocalCoveredByPlayer provides playerCovers) {
                    FloatingMiniPlayer(
                        track = miniTrack,
                        isPlaying = playback.isPlaying,
                        progress = currentProgress,
                        onOpenPlayer = {
                            playerOrigin = miniCoverBounds
                            viewModel.openPlayer()
                        },
                        onCoverBounds = { miniCoverBounds = it },
                        onTogglePlay = viewModel.playback::togglePlayPause,
                        onOpenQueue = {
                            queueOpen = true
                        },
                    )
                    }
                }
            }

            // Refined Desktop-Style Floating Pill Toast
            SnackbarHost(
                hostState = snackbarHostState,
                modifier = Modifier.zIndex(1f)
                    .align(Alignment.BottomCenter)
                    .navigationBarsPadding()
                    .imePadding()
                    .padding(bottom = if (isPrimaryPage) 94.dp else 82.dp, start = 24.dp, end = 24.dp),
            ) { data ->
                if (data.visuals.actionLabel != null) {
                    Snackbar(snackbarData = data)
                } else Surface(
                    shape = CircleShape,
                    color = if (c.isDark) Color(0xF025252C) else Color(0xF5FFFFFF),
                    shadowElevation = 12.dp,
                    modifier = Modifier.border(1.dp, c.hairline, CircleShape),
                ) {
                    Text(
                        text = data.visuals.message,
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkPrimary,
                        modifier = Modifier.padding(horizontal = 18.dp, vertical = 10.dp),
                    )
                }
            }

            if (queueOpen) EnhancedQueueSheet(
                playback = playback,
                onDismiss = { queueOpen = false },
                onSelectIndex = { idx ->
                    viewModel.playback.selectQueueIndex(idx)
                    queueOpen = false
                },
                onRemoveIndex = viewModel.playback::removeFromQueue,
                onMoveItem = viewModel::moveQueueItem,
                onRemoveBatch = viewModel::removeQueueItems,
                onClearAll = {
                    viewModel.clearQueueWithUndo(notify = false)
                    scope.launch {
                        val res = snackbarHostState.showSnackbar(
                            message = "已清空播放队列",
                            actionLabel = "撤销",
                            duration = SnackbarDuration.Long,
                        )
                        if (res == SnackbarResult.ActionPerformed) {
                            viewModel.undoLastQueueClear()
                        }
                    }
                },
                onClearOthers = viewModel::clearOtherQueueTracks,
                onClearPlayed = viewModel::clearPlayedQueueTracks,
                onUndoClear = viewModel::undoLastQueueClear,
                onSaveAsPlaylist = viewModel::saveQueueAsPlaylist,
            )

            // Full-Screen Immersive `onDark` Now Playing Overlay
            // Expands out of the disc / mini player; drag down (or back) shrinks it back into it.
            com.markio520.cloudymusic.ui.player.PlayerExpandHost(
                visible = ui.isPlayerExpanded && currentTrack != null,
                source = playerOrigin,
                drag = playerDrag,
                onClose = viewModel::closePlayer,
            ) {
                NowPlayingScreen(
                    dragState = playerDrag,
                    playback = playbackNow.value,
                    isFavorite = currentTrack != null && currentTrack.identityKey in ui.favoriteKeys,
                    defaultStage = ui.stageStyle,
                    swipeToSkip = ui.swipeToSkip,
                    ambient = ambient,
                    onQueueChange = { queueOpen = it },
                    onDismiss = viewModel::closePlayer,
                    onCycleStageStyle = viewModel::cycleStageStyle,
                    onTogglePlay = viewModel.playback::togglePlayPause,
                    onNext = viewModel.playback::skipToNext,
                    onPrevious = viewModel.playback::skipToPrevious,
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
                    audioEffects = audioEffects,
                    lyricsPrefs = ui.lyricsPrefs,
                    isDownloaded = currentTrack.identityKey in downloadedKeys,
                    initialPanel = playerMorePanel!!,
                    onDismiss = { playerMorePanel = null },
                    onSelectPlayMode = viewModel::setPlayMode,
                    onStartSleepMinutes = viewModel.playback::startSleepTimerMinutes,
                    onStartSleepAfterCurrent = viewModel.playback::startSleepTimerAfterCurrentTrack,
                    onStartSleepAfterTracks = viewModel.playback::startSleepTimerAfterTracks,
                    onToggleSleepFade = viewModel.playback::setSleepTimerFadeOut,
                    onCancelSleepTimer = viewModel.playback::cancelSleepTimer,
                    onSetSpeed = viewModel.playback::setPlaybackSpeed,
                    onResetSpeed = viewModel.playback::resetPlaybackSpeed,
                    onBindLocalLyrics = {
                        pendingLyricsKey = currentTrack.identityKey
                        localLyricsPicker.launch(arrayOf("text/*", "application/octet-stream", "*/*"))
                    },
                    onUnbindLocalLyrics = { viewModel.unbindLocalLyrics(currentTrack) },
                    onAdjustLyricOffset = { delta -> viewModel.adjustTrackLyricOffset(currentTrack.identityKey, delta) },
                    onResetLyricOffset = { viewModel.resetTrackLyricOffset(currentTrack.identityKey) },
                    onSetLyricFontScale = viewModel::setLyricFontScale,
                    onSetLyricDisplayMode = viewModel::setLyricDisplayMode,
                    onRefetchLyrics = { viewModel.refetchTrackLyrics(currentTrack) },
                    onCopyLyricsFeedback = viewModel::showMessage,
                    feedback = ui.snackbarMessage,
                    onToggleEqEnabled = viewModel.playback.audioEffects::setEnabled,
                    onSelectEqPreset = viewModel.playback.audioEffects::selectPreset,
                    onSetEqBand = viewModel.playback.audioEffects::setBandLevel,
                    onSetBassBoost = viewModel.playback.audioEffects::setBassBoostStrength,
                    onSetChannelBalance = viewModel.playback.audioEffects::setChannelBalance,
                    onResetEq = viewModel.playback.audioEffects::resetToDefault,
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
            exportRequest?.let { (name, full, pair) ->
                val (filtered, selected) = pair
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
                            val res = com.markio520.cloudymusic.data.PlaylistExporter.generateExport(name, fmt, targetTracks)
                            if (res.count == 0) {
                                viewModel.showMessage("所选范围内没有可导出的有效歌曲")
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
                            val export = withContext(Dispatchers.Default) {
                                val safe = tracks.map { it.copy(uri = "", sourceKey = "", rawSourceJson = "") }
                                com.markio520.cloudymusic.data.PlaylistExporter.generateExport(name, fmt, safe)
                            }
                            if (export.count == 0) viewModel.showMessage("没有可分享的歌曲")
                            else Sharing.sharePlaylistFile(context, name, export.content, fmt.extension, fmt.mimeType)
                                .onFailure { viewModel.showMessage("无法分享歌单文件") }
                        }
                    },
                    onCopyM3u8Text = {
                        scope.launch {
                            val res = com.markio520.cloudymusic.data.PlaylistExporter.generateExport(
                                name,
                                com.markio520.cloudymusic.data.ExportFormat.M3U8,
                                full,
                            )
                            val cm = context.getSystemService(android.content.Context.CLIPBOARD_SERVICE) as android.content.ClipboardManager
                            cm.setPrimaryClip(android.content.ClipData.newPlainText(name, res.content))
                            viewModel.showMessage("已复制完整歌单，共 ${res.count} 首")
                        }
                    },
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
                    confirmLabel = if (creating) "新建并加入" else "关闭",
                    confirmEnabled = !creating || name.isNotBlank(),
                    dismissLabel = if (creating) "返回" else null,
                    onConfirm = {
                        if (creating) viewModel.createPlaylistWithTracks(name, list, batchAdded)
                        batchTracksToAdd = null
                    },
                ) {
                    if (creating) {
                        CloudyTextField(value = name, onValueChange = { name = it }, placeholder = "歌单名称")
                    } else LazyColumn(Modifier.weight(1f, fill = false).heightIn(max = 360.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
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
                                        viewModel.batchAddToPlaylist(pl.id, list, batchAdded)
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
                onScan = requestScanLocal,
                onFolder = { safFolderPicker.launch(null) },
                onAudio = { safAudioPicker.launch(arrayOf("audio/*")) },
                onPlaylist = {
                    viewModel.setPendingReimportPlaylist(null)
                    playlistImportPicker.launch(arrayOf("*/*"))
                },
                onCloud = { viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD) },
            )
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
        val available = (updateState as? com.markio520.cloudymusic.ui.UpdateUiState.Available)?.result
        if (updateDialog && available != null) {
            UpdateAvailableDialog(
                result = available,
                onLater = viewModel.updates::dismissDialog,
                onUpdate = { viewModel.updates.startUpdate()?.let(::openWebPage) },
            )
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
                    LazyColumn(Modifier.weight(1f, fill = false).heightIn(max = 400.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        item {
                            Text(
                                "+ 新建歌单并加入", color = c.accent,
                                modifier = Modifier.fillMaxWidth().clickable { creating = true }.padding(14.dp),
                            )
                        }
                        items(ui.playlists, key = { it.id }) { pl ->
                            Text(
                                "${pl.name}（${pl.trackCount} 首）" + if (included?.contains(pl.id) == true) " · 已添加" else "",
                                style = MaterialTheme.typography.titleMedium, color = c.inkPrimary,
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
