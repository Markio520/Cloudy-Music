package com.markio520.cloudymusic

import android.Manifest
import android.content.pm.PackageManager
import android.graphics.BitmapFactory
import android.net.Uri
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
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
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.core.view.WindowCompat
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.AppOverlay
import com.markio520.cloudymusic.ui.DiscoverSubPage
import com.markio520.cloudymusic.ui.MainTab
import com.markio520.cloudymusic.ui.MainViewModel
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.ConceptEdgeToEdgeBottomBar
import com.markio520.cloudymusic.ui.components.FloatingMiniPlayer
import com.markio520.cloudymusic.ui.player.NowPlayingScreen
import com.markio520.cloudymusic.ui.screens.DiscoverScreen
import com.markio520.cloudymusic.ui.screens.LibraryScreen
import com.markio520.cloudymusic.ui.screens.MineScreen
import com.markio520.cloudymusic.ui.screens.PlaylistDetailScreen
import com.markio520.cloudymusic.ui.screens.PrivateCloudScreen
import com.markio520.cloudymusic.ui.screens.QrScannerScreen
import com.markio520.cloudymusic.ui.screens.SearchScreen
import com.markio520.cloudymusic.ui.screens.SettingsScreen
import com.markio520.cloudymusic.ui.screens.SourcesScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CoverPaletteExtractor
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

class MainActivity : ComponentActivity() {

    private val viewModel: MainViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent {
            CloudyRoot(viewModel = viewModel)
        }
    }
}

@Composable
private fun CloudyRoot(viewModel: MainViewModel) {
    val ui by viewModel.ui.collectAsState()
    val playback by viewModel.playbackState.collectAsState()
    val context = LocalContext.current
    val snackbarHostState = remember { SnackbarHostState() }

    var showQrScanner by remember { mutableStateOf(false) }
    var trackToAddToPlaylist by remember { mutableStateOf<TrackItem?>(null) }
    var coverAccentLight by remember { mutableStateOf<Color?>(null) }
    var coverAccentDark by remember { mutableStateOf<Color?>(null) }

    // Extract dynamic cover accent whenever current track changes
    val currentTrack = playback.currentTrack
    LaunchedEffect(currentTrack?.identityKey, currentTrack?.coverUri) {
        if (currentTrack == null) {
            coverAccentLight = null
            coverAccentDark = null
            return@LaunchedEffect
        }
        val fallback = CoverPaletteExtractor.fallbackFor(currentTrack.title + currentTrack.artist)
        coverAccentLight = fallback.accentLight
        coverAccentDark = fallback.accentDark
        if (currentTrack.coverUri.startsWith("content://")) {
            val extracted = withContext(Dispatchers.IO) {
                runCatching {
                    context.contentResolver.openInputStream(Uri.parse(currentTrack.coverUri))?.use { stream ->
                        val opts = BitmapFactory.Options().apply { inSampleSize = 4 }
                        val bmp = BitmapFactory.decodeStream(stream, null, opts)
                        val pal = CoverPaletteExtractor.extractFromBitmap(bmp)
                        bmp?.recycle()
                        pal
                    }
                }.getOrNull()
            }
            if (extracted != null) {
                coverAccentLight = extracted.accentLight
                coverAccentDark = extracted.accentDark
            }
        }
    }

    // Snackbar feedback observer
    LaunchedEffect(ui.snackbarMessage) {
        val msg = ui.snackbarMessage ?: return@LaunchedEffect
        snackbarHostState.showSnackbar(msg)
        viewModel.clearSnackbar()
    }
    LaunchedEffect(playback.errorMessage) {
        val err = playback.errorMessage ?: return@LaunchedEffect
        snackbarHostState.showSnackbar(err)
        viewModel.playback.clearError()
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
        if (granted) viewModel.scanLocalMusic()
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
        if (granted) showQrScanner = true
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

    // SAF declarative source pack file picker
    val sourcePackPicker = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocument(),
    ) { uri ->
        if (uri != null) {
            val content = runCatching {
                context.contentResolver.openInputStream(uri)?.bufferedReader()?.use { it.readText() }
            }.getOrNull()
            if (!content.isNullOrBlank()) {
                viewModel.previewSourceContent(content)
            }
        }
    }

    // SAF playlist file picker (M3U8 / CSV / JSON / TXT)
    val playlistImportPicker = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocument(),
    ) { uri ->
        if (uri != null) {
            val text = runCatching {
                context.contentResolver.openInputStream(uri)?.bufferedReader()?.use { it.readText() }
            }.getOrNull()
            if (!text.isNullOrBlank()) {
                val name = uri.lastPathSegment?.substringAfterLast('/')?.substringBeforeLast('.') ?: "导入歌单"
                viewModel.previewPlaylistImport(text, name)
            }
        }
    }

    BackHandler(enabled = ui.isPlayerExpanded || showQrScanner || ui.activeOverlay != AppOverlay.NONE) {
        when {
            showQrScanner -> showQrScanner = false
            ui.isPlayerExpanded -> viewModel.closePlayer()
            ui.activeOverlay != AppOverlay.NONE -> viewModel.closeOverlay()
        }
    }

    CloudyMusicTheme(
        preference = ui.themePreference,
        accentPreset = ui.accentPreset,
        material = ui.surfaceMaterial,
        coverAccentLight = coverAccentLight,
        coverAccentDark = coverAccentDark,
    ) {
        val c = CloudyTheme.colors
        val view = LocalView.current
        val darkSystemChrome = c.isDark || ui.isPlayerExpanded || showQrScanner
        SideEffect {
            val window = (context as? ComponentActivity)?.window ?: return@SideEffect
            val insetsController = WindowCompat.getInsetsController(window, view)
            insetsController.isAppearanceLightStatusBars = !darkSystemChrome
            insetsController.isAppearanceLightNavigationBars = !darkSystemChrome
        }

        val currentProgress = currentTrack?.let { cur ->
            val dur = playback.durationMs.coerceAtLeast(cur.durationMs).coerceAtLeast(1L)
            (playback.positionMs.toFloat() / dur.toFloat()).coerceIn(0f, 1f)
        } ?: 0f

        val isPrimaryPage = ui.activeOverlay == AppOverlay.NONE
        val primaryBottomPadding = 96.dp
        val subPageBottomPadding = if (currentTrack != null) 96.dp else 32.dp

        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(c.background),
        ) {
            // Primary Tabs (Discover / Library / Mine)
            when (ui.selectedTab) {
                MainTab.DISCOVER -> {
                    if (ui.discoverSubPage == DiscoverSubPage.DISCOVER) {
                        DiscoverScreen(
                            ui = ui,
                            currentPlayingKey = currentTrack?.identityKey,
                            isPlaying = playback.isPlaying,
                            bottomContentPadding = primaryBottomPadding,
                            onOpenLibrary = { viewModel.selectDiscoverSubPage(DiscoverSubPage.LIBRARY) },
                            onOpenSearch = { viewModel.openOverlay(AppOverlay.SEARCH) },
                            onPlayPrivateFm = viewModel::playPrivateFm,
                            onToggleTheme = viewModel::quickToggleLightDark,
                            onPlayTracks = viewModel::playTracks,
                            onOpenDailyMore = { tracks ->
                                viewModel.openVirtualCollection(
                                    id = "virtual_daily",
                                    title = "每日推荐",
                                    subtitle = "${tracks.size} 首精选曲目",
                                    tracks = tracks,
                                )
                            },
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
                            onPlayNext = viewModel.playback::addToQueueNext,
                            onRequestAddToPlaylist = { trackToAddToPlaylist = it },
                            onScanLocal = requestScanLocal,
                            onImportSaf = { safAudioPicker.launch(arrayOf("audio/*")) },
                            onImportFolder = { safFolderPicker.launch(null) },
                            onImportPlaylist = { playlistImportPicker.launch(arrayOf("*/*")) },
                            onOpenPrivateCloud = { viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD) },
                        )
                    } else {
                        LibraryScreen(
                            ui = ui,
                            currentPlayingKey = currentTrack?.identityKey,
                            isPlaying = playback.isPlaying,
                            bottomContentPadding = primaryBottomPadding,
                            onOpenDiscover = { viewModel.selectDiscoverSubPage(DiscoverSubPage.DISCOVER) },
                            onOpenSearch = { viewModel.openOverlay(AppOverlay.SEARCH) },
                            onPlayPrivateFm = viewModel::playPrivateFm,
                            onQueryChange = viewModel::updateSearchQuery,
                            onCycleSearchScope = viewModel::cycleSearchScope,
                            onSearchSubmit = viewModel::executeRemoteSearch,
                            onScanLocal = requestScanLocal,
                            onImportSafAudio = { safAudioPicker.launch(arrayOf("audio/*")) },
                            onImportSafFolder = { safFolderPicker.launch(null) },
                            onImportPlaylistFile = { playlistImportPicker.launch(arrayOf("*/*")) },
                            onCreatePlaylist = viewModel::createPlaylist,
                            onPlayTracks = viewModel::playTracks,
                            onOpenAlbum = { album ->
                                viewModel.openVirtualCollection(
                                    id = "album_${album.name}",
                                    title = album.name,
                                    subtitle = "${album.artist} · ${album.tracks.size} 首",
                                    tracks = album.tracks,
                                    coverUri = album.coverUri,
                                )
                            },
                            onOpenArtistCollection = { artist, tracks ->
                                viewModel.openVirtualCollection(
                                    id = "artist_$artist",
                                    title = artist,
                                    subtitle = "${tracks.size} 首作品",
                                    tracks = tracks,
                                )
                            },
                            onOpenFolderCollection = { folderName, tracks ->
                                viewModel.openVirtualCollection(
                                    id = "folder_$folderName",
                                    title = folderName,
                                    subtitle = "${tracks.size} 首本地音频",
                                    tracks = tracks,
                                )
                            },
                            onToggleFavorite = viewModel::toggleFavorite,
                            onPlayNext = viewModel.playback::addToQueueNext,
                            onRequestAddToPlaylist = { trackToAddToPlaylist = it },
                            onOpenSources = { viewModel.openOverlay(AppOverlay.SOURCES) },
                        )
                    }
                }

                MainTab.MINE -> {
                    MineScreen(
                        ui = ui,
                        bottomContentPadding = primaryBottomPadding,
                        onOpenQrScanner = openQrScanner,
                        onOpenSettings = { viewModel.openOverlay(AppOverlay.SETTINGS) },
                        onOpenPrivateCloud = { viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD) },
                        onOpenSources = { viewModel.openOverlay(AppOverlay.SOURCES) },
                        onOpenFavorites = {
                            viewModel.openVirtualCollection(
                                id = "virtual_likes",
                                title = "我喜欢的音乐",
                                subtitle = "${ui.favoriteTracks.size} 首红心私藏",
                                tracks = ui.favoriteTracks,
                            )
                        },
                        onOpenRecent = {
                            viewModel.openVirtualCollection(
                                id = "virtual_recent",
                                title = "最近播放",
                                subtitle = "${ui.recentTracks.size} 首聆听足迹",
                                tracks = ui.recentTracks,
                            )
                        },
                        onOpenLocal = {
                            viewModel.openVirtualCollection(
                                id = "virtual_local",
                                title = "本地音乐",
                                subtitle = "${ui.localTracks.size} 首本地音频",
                                tracks = ui.localTracks,
                            )
                        },
                        onOpenLossless = {
                            val lossless = ui.localTracks.filter { it.qualityBadge == "SQ" || it.qualityBadge == "Hi-Res" }
                            viewModel.openVirtualCollection(
                                id = "virtual_lossless",
                                title = "无损本地曲目",
                                subtitle = "${lossless.size} 首 SQ / Hi-Res 音频",
                                tracks = lossless,
                            )
                        },
                        onOpenPlaylist = viewModel::openPlaylist,
                        onCreatePlaylist = viewModel::createPlaylist,
                        onRenamePlaylist = viewModel::renamePlaylist,
                        onDeletePlaylist = viewModel::deletePlaylist,
                        onImportPlaylistFile = { playlistImportPicker.launch(arrayOf("*/*")) },
                    )
                }
            }

            // Sub-Page Overlays (Search / Playlist Detail / Settings / Private Cloud / Sources)
            when (ui.activeOverlay) {
                AppOverlay.SEARCH -> {
                    SearchScreen(
                        ui = ui,
                        currentPlayingKey = currentTrack?.identityKey,
                        isPlaying = playback.isPlaying,
                        bottomContentPadding = subPageBottomPadding,
                        onBack = viewModel::closeOverlay,
                        onQueryChange = viewModel::updateSearchQuery,
                        onSelectScope = viewModel::setSearchScope,
                        onSearchSubmit = viewModel::executeRemoteSearch,
                        onClearHistory = viewModel::clearSearchHistory,
                        onPlayTracks = viewModel::playTracks,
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
                        onPlayNext = viewModel.playback::addToQueueNext,
                        onRequestAddToPlaylist = { trackToAddToPlaylist = it },
                        onOpenSources = { viewModel.openOverlay(AppOverlay.SOURCES) },
                    )
                }

                AppOverlay.PLAYLIST_DETAIL -> {
                    val tracks = if (ui.activePlaylist != null) ui.activePlaylistTracks else ui.activeCollection?.tracks.orEmpty()
                    PlaylistDetailScreen(
                        playlist = ui.activePlaylist,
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
                        onPlayNext = viewModel.playback::addToQueueNext,
                        onRequestAddToPlaylist = { trackToAddToPlaylist = it },
                        onRemoveFromPlaylist = viewModel::removeTrackFromPlaylist,
                        onMoveTrack = viewModel::moveActivePlaylistTrack,
                        onRenamePlaylist = viewModel::renamePlaylist,
                        onDeletePlaylist = viewModel::deletePlaylist,
                        onImportPlaylistFile = { playlistImportPicker.launch(arrayOf("*/*")) },
                        onExportedNotice = viewModel::showMessage,
                    )
                }

                AppOverlay.SETTINGS -> {
                    SettingsScreen(
                        ui = ui,
                        onBack = viewModel::closeOverlay,
                        onSelectTheme = viewModel::setThemePreference,
                        onSelectAccent = viewModel::setAccentPreset,
                        onSelectMaterial = viewModel::setSurfaceMaterial,
                        onSelectStageStyle = viewModel::setStageStyle,
                        onSelectAudioQuality = viewModel::setAudioQualityPreference,
                        onToggleSwipeDownNext = viewModel::setSwipeDownNextTrack,
                        onOpenPrivateCloud = { viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD) },
                        onOpenQrScanner = openQrScanner,
                        onOpenSources = { viewModel.openOverlay(AppOverlay.SOURCES) },
                    )
                }

                AppOverlay.PRIVATE_CLOUD -> {
                    PrivateCloudScreen(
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
                        onToggleSourcePack = viewModel::toggleSourcePack,
                        onDeleteSourcePack = viewModel::deleteSourcePack,
                    )
                }

                AppOverlay.NONE -> Unit
            }

            // Bottom Navigation:
            // - Primary pages: Kugou Concept Full-Width Edge-to-Edge Glass Bottom Bar (发现 - 唱片 - 我的)
            // - Playlist Detail sub-page: Desktop-origin Floating Mini Player Capsule
            if (isPrimaryPage) {
                ConceptEdgeToEdgeBottomBar(
                    selectedTab = ui.selectedTab,
                    currentTrack = currentTrack,
                    isPlaying = playback.isPlaying,
                    progress = currentProgress,
                    onSelectTab = viewModel::selectTab,
                    onOpenPlayer = viewModel::openPlayer,
                    modifier = Modifier.align(Alignment.BottomCenter),
                )
            } else if ((ui.activeOverlay == AppOverlay.PLAYLIST_DETAIL || ui.activeOverlay == AppOverlay.SEARCH) && currentTrack != null) {
                Box(
                    modifier = Modifier
                        .align(Alignment.BottomCenter)
                        .fillMaxWidth()
                        .navigationBarsPadding(),
                ) {
                    FloatingMiniPlayer(
                        track = currentTrack,
                        isPlaying = playback.isPlaying,
                        progress = currentProgress,
                        onOpenPlayer = viewModel::openPlayer,
                        onTogglePlay = viewModel.playback::togglePlayPause,
                        onOpenQueue = viewModel::openPlayer,
                    )
                }
            }

            // Refined Desktop-Style Floating Pill Toast
            SnackbarHost(
                hostState = snackbarHostState,
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .navigationBarsPadding()
                    .padding(bottom = if (isPrimaryPage) 78.dp else 82.dp, start = 24.dp, end = 24.dp),
            ) { data ->
                Surface(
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

            // Full-Screen Immersive `onDark` Now Playing Overlay
            AnimatedVisibility(
                visible = ui.isPlayerExpanded && currentTrack != null,
                enter = slideInVertically(initialOffsetY = { it }) + fadeIn(),
                exit = slideOutVertically(targetOffsetY = { it }) + fadeOut(),
            ) {
                NowPlayingScreen(
                    playback = playback,
                    isFavorite = currentTrack != null && currentTrack.identityKey in ui.favoriteKeys,
                    stageStyle = ui.stageStyle,
                    swipeDownNextTrack = ui.swipeDownNextTrack,
                    cloudConnected = ui.cloudDevice != null,
                    onDismiss = viewModel::closePlayer,
                    onCycleStageStyle = viewModel::cycleStageStyle,
                    onSelectStageStyle = viewModel::setStageStyle,
                    onTogglePlay = viewModel.playback::togglePlayPause,
                    onNext = viewModel.playback::skipToNext,
                    onPrevious = viewModel.playback::skipToPrevious,
                    onSeek = viewModel.playback::seekTo,
                    onCyclePlayMode = viewModel.playback::cyclePlayMode,
                    onToggleFavorite = viewModel::toggleFavorite,
                    onAddToPlaylist = { trackToAddToPlaylist = it },
                    onOpenPrivateCloud = {
                        viewModel.closePlayer()
                        viewModel.openOverlay(AppOverlay.PRIVATE_CLOUD)
                    },
                    onSelectQueueIndex = { idx -> viewModel.playTracks(playback.queue, idx) },
                    onRemoveQueueIndex = viewModel.playback::removeFromQueue,
                    onAmbientExtracted = { pal ->
                        coverAccentLight = pal.accentLight
                        coverAccentDark = pal.accentDark
                    },
                )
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

        // Global Playlist Import Preview Dialog
        ui.playlistImportPreview?.let { preview ->
            CloudyDialog(
                title = "确认导入歌单",
                subtitle = "${preview.format.uppercase()} · 共 ${preview.entries.size} 首曲目",
                onDismissRequest = viewModel::dismissPlaylistImport,
                confirmLabel = "导入到曲库",
                onConfirm = viewModel::confirmPlaylistImport,
            ) {
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text("歌单名称：${preview.name}", style = MaterialTheme.typography.titleMedium, color = c.inkPrimary)
                    if (preview.duplicateCount > 0 || preview.missingCount > 0) {
                        Text(
                            "重复项 ${preview.duplicateCount} 条，缺标题 ${preview.missingCount} 条",
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.warn,
                        )
                    }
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

        // Global Add-to-Playlist Picker Dialog
        trackToAddToPlaylist?.let { targetTrack ->
            CloudyDialog(
                title = "添加到歌单",
                subtitle = "${targetTrack.title} · ${targetTrack.artist}",
                onDismissRequest = { trackToAddToPlaylist = null },
                confirmLabel = "关闭",
                dismissLabel = null,
                onConfirm = { trackToAddToPlaylist = null },
            ) {
                if (ui.playlists.isEmpty()) {
                    Text(
                        "你还没有创建歌单，可在「我的」页面点击「+」新建或导入歌单。",
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                    )
                } else {
                    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        ui.playlists.forEach { pl ->
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(12.dp))
                                    .background(c.hoverVeil)
                                    .clickable {
                                        viewModel.addTrackToPlaylist(pl.id, targetTrack)
                                        trackToAddToPlaylist = null
                                    }
                                    .padding(horizontal = 14.dp, vertical = 12.dp),
                            ) {
                                Text("${pl.name}（${pl.trackCount} 首）", style = MaterialTheme.typography.titleMedium, color = c.inkPrimary)
                            }
                        }
                    }
                }
            }
        }
    }
}
