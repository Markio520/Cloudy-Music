package com.markio520.cloudymusic.ui

import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.data.audio.TrackTagOverride
import com.markio520.cloudymusic.data.discovery.*
import com.markio520.cloudymusic.model.AlbumSummary
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.mediaStoreAlbumId
import com.markio520.cloudymusic.model.albumCredit
import com.markio520.cloudymusic.model.isUnknownArtist
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

sealed interface MusicPage {
    data class Artist(val name: String) : MusicPage
    data class Album(val name: String, val artist: String, val mediaAlbumId: Long? = null) : MusicPage {
        constructor(summary: AlbumSummary) : this(summary.name, summary.artist, summary.tracks.firstOrNull()?.editionId())
        constructor(detail: AlbumDetailModel) : this(detail.title, detail.albumArtist, detail.key.removePrefix("album:media:").toLongOrNull())
        constructor(track: TrackItem) : this(track.album, track.albumCredit(), track.editionId())
    }
    data class Auto(val type: AutoSmartPlaylistType) : MusicPage
    data class Custom(val id: String) : MusicPage
}

private fun TrackItem.editionId() = mediaStoreAlbumId()?.takeIf {
    albumArtist.trim().isUnknownArtist() && album.isNotBlank() && album != "未知专辑"
}

private fun String?.positiveTag() = this?.substringBefore('/')?.trim()?.toIntOrNull()?.takeIf { it > 0 }

class DiscoveryLibrary(private val app: CloudyApp, private val vm: MainViewModel, private val scope: CoroutineScope) {
    private val storage = Dispatchers.IO.limitedParallelism(1)
    private val lists = MutableStateFlow<List<CustomSmartPlaylist>>(emptyList())
    val custom = lists.asStateFlow()
    private val _loaded = MutableStateFlow(false)
    /** False until the saved lists are read; a list missing after that is really gone. */
    val loaded = _loaded.asStateFlow()
    private val tags = MutableStateFlow<Map<String, TrackTagOverride>>(emptyMap())
    private val key = "custom_smart_playlists_v1"

    init {
        scope.launch(storage) {
            lists.value = SmartDiscoveryEngine.deserializeCustomSmartPlaylists(app.repository.db.getState(key))
            _loaded.value = true
        }
        scope.launch {
            val overrides = withContext(Dispatchers.IO) { app.proAudio.tagOverrides }
            overrides.collect { tags.value = it }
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
    val context = combine(library, vm.music.stats, vm.music.daily, vm.downloadedKeys, tags) {
            ui, stats, daily, downloads, tags ->
        val recent = ui.recentEntries.associate { it.first.identityKey to it.second }
        val metadata = ui.mediaStoreExtra
        val byId = ui.localTracks.associate { track ->
            val id = track.identityKey
            val entry = stats[id]
            val tag = tags[id]
            val row = metadata.enrich(track)
            id to TrackListeningStats(
                playCount = entry?.effectivePlayCount ?: 0,
                lastPlayedAtMs = maxOf(entry?.lastPlayedAtMs ?: 0L, recent[id] ?: 0L),
                favoritedAtMs = ui.favoriteTimes[id] ?: 0L,
                recentRepeatCount = entry?.repeatCount ?: 0,
                folderPath = metadata.folderPaths[id].orEmpty(),
                discNumber = tag?.discNumber.positiveTag() ?: row.discNumber,
                trackNumber = tag?.trackNumber.positiveTag() ?: row.trackNumber,
                albumArtist = tag?.albumArtist.orEmpty().ifBlank { row.albumArtist },
                year = tag?.year.positiveTag() ?: row.year,
            )
        }
        DiscoveryContext(ui.localTracks, ui.favoriteKeys, byId, downloads, ui.playlists, daily = daily.map { it.track })
    }.runningReduce { previous, next -> next.keepingIndexOf(previous) }.flowOn(Dispatchers.Default).stateIn(scope, SharingStarted.WhileSubscribed(5000), DiscoveryContext(emptyList()))
}
