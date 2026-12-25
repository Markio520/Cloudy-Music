package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.data.discovery.AutoSmartPlaylistType
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import com.markio520.cloudymusic.data.discovery.*
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.MainViewModel
import com.markio520.cloudymusic.ui.MusicPage
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

@Composable
fun SmartHub(vm: MainViewModel, bottomContentPadding: androidx.compose.ui.unit.Dp) {
    val context by vm.discovery.context.collectAsState()
    val custom by vm.discovery.custom.collectAsState()
    SmartPlaylistsHubScreen(
        context, custom, vm::closeOverlay,
        onOpenAutoPlaylist = { vm.openMusicPage(MusicPage.Auto(it)) },
        onOpenCustomPlaylist = { vm.openMusicPage(MusicPage.Custom(it.id)) },
        onSaveCustomPlaylist = vm.discovery::save,
        onDeleteCustomPlaylist = vm.discovery::delete,
        onSaveAsRegularPlaylist = vm::saveTracksAsPlaylist,
        bottomContentPadding = bottomContentPadding,
    )
}

@Composable
fun MusicDetail(
    vm: MainViewModel, page: MusicPage, current: String?, playing: Boolean,
    onMore: (TrackItem) -> Unit, onAdd: (TrackItem) -> Unit, onAddAll: (List<TrackItem>) -> Unit,
    bottomContentPadding: androidx.compose.ui.unit.Dp,
) {
    val context by vm.discovery.context.collectAsState()
    // The 最近播放 list keeps the queue like the other places showing recent plays.
    val recent = (page as? MusicPage.Auto)?.type == AutoSmartPlaylistType.RECENT_PLAYED
    val play: (TrackItem, List<TrackItem>) -> Unit = { track, list -> vm.tapSong(list, list.indexOf(track), keepsQueue = recent) }
    val shuffle: (List<TrackItem>) -> Unit = { vm.playTracks(it.shuffled(), 0) }
    val playAll: (List<TrackItem>) -> Unit = { vm.playTracks(it, 0) }
    val album: (AlbumDetailModel) -> Unit = { vm.openAlbum(it.title, it.albumArtist) }
    key(page) {
        when (page) {
            is MusicPage.Artist -> {
                val data by produceState<ArtistDetailModel?>(null, context) {
                    value = withContext(Dispatchers.Default) { SmartDiscoveryEngine.buildArtistDetail(page.name, context) }
                }
                data?.let {
                    ArtistDetailScreen(
                        it, current, playing, context.favoriteIds, vm::closeOverlay, playAll, shuffle, onAddAll,
                        play, vm::toggleFavorite, album, vm::playNext, onAdd, onMore,
                        bottomContentPadding = bottomContentPadding,
                    )
                } ?: MusicLoading()
            }
            is MusicPage.Album -> {
                val data by produceState<AlbumDetailModel?>(null, context) {
                    if (context.tracks.isEmpty()) {
                        if (vm.ui.value.libraryReady && vm.ui.value.localTracks.isEmpty()) {
                            vm.showMessage("本机暂无此专辑的歌曲")
                            vm.closeOverlay()
                        }
                        return@produceState
                    }
                    value = withContext(Dispatchers.Default) {
                        SmartDiscoveryEngine.buildAlbumDetailByTitleAndArtist(page.name, page.artist, context)
                    }
                    if (value == null) {
                        vm.showMessage("本机没有匹配的专辑")
                        vm.closeOverlay()
                    }
                }
                data?.let { detail ->
                    AlbumDetailScreen(
                        detail, current, playing, context.favoriteIds,
                        isAlbumFavorited = detail.allTracks.all { context.isFavorite(it) },
                        onBack = vm::closeOverlay, onOpenArtist = vm::openArtist, onPlayAlbum = playAll,
                        onToggleFavoriteAlbum = { vm.batchSmartToggleFavorite(it.allTracks) },
                        onDownloadAlbum = { vm.downloadTracks(it.allTracks) },
                        onPlayTrack = play, onToggleFavoriteTrack = vm::toggleFavorite,
                        onOpenRelatedAlbum = album, onPlayNext = vm::playNext, onAddToPlaylist = onAdd, onMore = onMore,
                        bottomContentPadding = bottomContentPadding,
                    )
                } ?: MusicLoading()
            }
            is MusicPage.Auto, is MusicPage.Custom -> {
                val auto = (page as? MusicPage.Auto)?.type
                val saved by vm.discovery.custom.collectAsState()
                val loaded by vm.discovery.loaded.collectAsState()
                val custom = (page as? MusicPage.Custom)?.let { open -> saved.firstOrNull { it.id == open.id } }
                if (auto == null && custom == null) {
                    if (loaded) LaunchedEffect(Unit) { vm.closeOverlay() }
                    MusicLoading()
                } else {
                    var editing by rememberSaveable { mutableStateOf(false) }
                    val tracks by produceState<List<TrackItem>?>(null, context, custom) {
                        value = withContext(Dispatchers.Default) {
                            if (auto != null) SmartDiscoveryEngine.resolveAutoSmartPlaylist(auto, context, Int.MAX_VALUE)
                            else SmartDiscoveryEngine.evaluateCustomSmartPlaylist(requireNotNull(custom), context)
                        }
                    }
                    tracks?.let {
                        SmartPlaylistDetailScreen(
                            title = auto?.title ?: custom!!.name,
                            subtitle = auto?.subtitle ?: "动态匹配 · " + custom!!.matchMode.label,
                            tracks = it, currentTrackId = current, isActuallyPlaying = playing,
                            favoriteIds = context.favoriteIds, onBack = vm::closeOverlay, onPlayAll = playAll,
                            onShufflePlay = shuffle, onSaveAsRegularPlaylist = vm::saveTracksAsPlaylist,
                            onPlayTrack = play, onToggleFavorite = vm::toggleFavorite,
                            onPlayNext = vm::playNext, onAddToPlaylist = onAdd, onMore = onMore,
                            onEditRules = if (custom != null) ({ editing = true }) else null,
                            bottomContentPadding = bottomContentPadding,
                        )
                    } ?: MusicLoading()
                    if (editing && custom != null) CustomSmartPlaylistEditorDialog(
                        initial = custom,
                        context = context,
                        onDismiss = { editing = false },
                        onConfirm = {
                            vm.discovery.save(it)
                            editing = false
                        },
                        onSaveAsRegularPlaylist = { name, list ->
                            vm.saveTracksAsPlaylist(name, list)
                            editing = false
                        },
                    )
                }
            }
        }
    }
}

@Composable
private fun MusicLoading() {
    Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background), contentAlignment = Alignment.Center) {
        CircularProgressIndicator()
    }
}
