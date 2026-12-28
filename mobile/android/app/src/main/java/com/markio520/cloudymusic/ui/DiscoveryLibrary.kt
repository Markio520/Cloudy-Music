package com.markio520.cloudymusic.ui

import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.data.discovery.*
import com.markio520.cloudymusic.model.AlbumSummary
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.mediaStoreAlbumId
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.launch

sealed interface MusicPage {
    data class Artist(val name: String) : MusicPage
    data class Album(val name: String, val artist: String, val mediaAlbumId: Long? = null) : MusicPage {
        constructor(summary: AlbumSummary) : this(summary.name, summary.artist, summary.tracks.firstOrNull()?.mediaStoreAlbumId())
        constructor(detail: AlbumDetailModel) : this(detail.title, detail.albumArtist, detail.key.removePrefix("album:media:").toLongOrNull())
        constructor(track: TrackItem) : this(track.album, track.artist, track.mediaStoreAlbumId()?.takeIf {
            track.album.isNotBlank() && track.album != "未知专辑"
        })
    }
    data class Auto(val type: AutoSmartPlaylistType) : MusicPage
    data class Custom(val id: String) : MusicPage
}

class DiscoveryLibrary(private val app: CloudyApp, private val vm: MainViewModel, private val scope: CoroutineScope) {
    private val storage = Dispatchers.IO.limitedParallelism(1)
    private val lists = MutableStateFlow<List<CustomSmartPlaylist>>(emptyList())
    val custom = lists.asStateFlow()
    private val _loaded = MutableStateFlow(false)
    /** False until the saved lists are read; a list missing after that is really gone. */
    val loaded = _loaded.asStateFlow()
    private val key = "custom_smart_playlists_v1"

    init {
        scope.launch(storage) {
            lists.value = SmartDiscoveryEngine.deserializeCustomSmartPlaylists(app.repository.db.getState(key))
            _loaded.value = true
        }
    }

    fun save(playlist: CustomSmartPlaylist) = update(playlist.id, playlist)
    fun delete(id: String) = update(id, null)

    private fun update(id: String, playlist: CustomSmartPlaylist?) {
        scope.launch(storage) {
            val next = lists.value.filterNot { it.id == id } + listOfNotNull(playlist)
            runCatching {
                app.repository.db.putState(key, SmartDiscoveryEngine.serializeCustomSmartPlaylists(next))
                lists.value = next
            }.onFailure { vm.showMessage("智能歌单保存失败，请检查可用空间") }
        }
    }

    // Ignore unrelated changes (typing, navigation and snackbars) when rebuilding the index.
    private val library = vm.ui.distinctUntilChanged { a, b ->
        a.localTracks === b.localTracks && a.favoriteTimes === b.favoriteTimes && a.favoriteKeys === b.favoriteKeys &&
            a.recentEntries === b.recentEntries && a.playlists === b.playlists &&
            a.mediaStoreExtra === b.mediaStoreExtra
    }
    val context = combine(library, vm.music.stats, vm.music.daily, vm.downloadedKeys, app.proAudio.tagOverrides) {
            ui, stats, daily, downloads, tags ->
        val recent = ui.recentEntries.associate { it.first.identityKey to it.second }
        val metadata = ui.mediaStoreExtra
        val byId = ui.localTracks.associate { track ->
            val id = track.identityKey
            val entry = stats[id]
            val tag = tags[id]
            id to TrackListeningStats(
                playCount = entry?.effectivePlayCount ?: 0,
                lastPlayedAtMs = maxOf(entry?.lastPlayedAtMs ?: 0L, recent[id] ?: 0L),
                favoritedAtMs = ui.favoriteTimes[id] ?: 0L,
                recentRepeatCount = entry?.repeatCount ?: 0,
                folderPath = metadata.folderPaths[id].orEmpty(),
                discNumber = tag?.discNumber?.toIntOrNull() ?: 1,
                trackNumber = tag?.trackNumber?.toIntOrNull() ?: metadata.trackNumbers[id] ?: 0,
                albumArtist = tag?.albumArtist.orEmpty(),
                year = tag?.year?.toIntOrNull() ?: 0,
            )
        }
        DiscoveryContext(ui.localTracks, ui.favoriteKeys, byId, downloads, ui.playlists, daily = daily.map { it.track })
    }.runningReduce { previous, next -> next.keepingIndexOf(previous) }.flowOn(Dispatchers.Default).stateIn(scope, SharingStarted.WhileSubscribed(5000), DiscoveryContext(emptyList()))
}
