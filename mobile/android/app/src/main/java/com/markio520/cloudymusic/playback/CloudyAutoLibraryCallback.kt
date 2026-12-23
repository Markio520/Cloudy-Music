package com.markio520.cloudymusic.playback

import android.net.Uri
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.model.TrackItem

/**
 * N01: Android Auto Media3 MediaLibraryService browse tree & voice search helpers.
 * Strictly adheres to Android Auto driving-safety guidelines (read-only browse & playback).
 */
object CloudyAutoBrowseTree {

    const val ROOT_ID = "cloudy_auto_root"
    const val NODE_LOCAL = "cloudy_auto_local"
    const val NODE_FAVORITES = "cloudy_auto_favorites"
    const val NODE_RECENT = "cloudy_auto_recent"
    const val NODE_PLAYLISTS = "cloudy_auto_playlists"
    const val NODE_ARTISTS = "cloudy_auto_artists"
    const val NODE_ALBUMS = "cloudy_auto_albums"
    const val PREFIX_PLAYLIST = "cloudy_auto_pl:"
    const val PREFIX_ARTIST = "cloudy_auto_ar:"
    const val PREFIX_ALBUM = "cloudy_auto_al:"
    const val PREFIX_TRACK = "cloudy_auto_tr:"

    fun buildRootItem(): MediaItem = browsableItem(
        id = ROOT_ID,
        title = "Cloudy",
        mediaType = MediaMetadata.MEDIA_TYPE_FOLDER_MIXED,
    )

    fun getChildren(repo: CloudyRepository, parentId: String): List<MediaItem> {
        return when {
            parentId == ROOT_ID -> listOf(
                browsableItem(NODE_LOCAL, "本地音乐", MediaMetadata.MEDIA_TYPE_FOLDER_MIXED),
                browsableItem(NODE_FAVORITES, "我喜欢", MediaMetadata.MEDIA_TYPE_FOLDER_PLAYLISTS),
                browsableItem(NODE_PLAYLISTS, "歌单", MediaMetadata.MEDIA_TYPE_FOLDER_PLAYLISTS),
                browsableItem(NODE_RECENT, "最近播放", MediaMetadata.MEDIA_TYPE_FOLDER_MIXED),
                browsableItem(NODE_ARTISTS, "歌手", MediaMetadata.MEDIA_TYPE_FOLDER_ARTISTS),
                browsableItem(NODE_ALBUMS, "专辑", MediaMetadata.MEDIA_TYPE_FOLDER_ALBUMS),
            )
            parentId == NODE_LOCAL -> repo.db.getAllLocalTracks().take(200).map { playableItem(it) }
            parentId == NODE_FAVORITES -> repo.db.getFavoriteTracks().filter { it.playable }.take(200).map { playableItem(it) }
            parentId == NODE_RECENT -> repo.db.getRecentTracks(100).filter { it.playable }.map { playableItem(it) }
            parentId == NODE_PLAYLISTS -> repo.db.getPlaylists().map { pl ->
                browsableItem(
                    id = "$PREFIX_PLAYLIST${pl.id}",
                    title = pl.name,
                    subtitle = "${pl.trackCount} 首",
                    mediaType = MediaMetadata.MEDIA_TYPE_PLAYLIST,
                )
            }
            parentId == NODE_ARTISTS -> {
                repo.db.getAllLocalTracks()
                    .groupBy { it.artist.ifBlank { "未知歌手" } }
                    .entries
                    .sortedByDescending { it.value.size }
                    .take(100)
                    .map { (artist, list) ->
                        browsableItem(
                            id = "$PREFIX_ARTIST$artist",
                            title = artist,
                            subtitle = "${list.size} 首",
                            mediaType = MediaMetadata.MEDIA_TYPE_ARTIST,
                        )
                    }
            }
            parentId == NODE_ALBUMS -> {
                repo.db.getAllLocalTracks()
                    .groupBy { it.album.ifBlank { "未知专辑" } }
                    .entries
                    .sortedByDescending { it.value.size }
                    .take(100)
                    .map { (album, list) ->
                        browsableItem(
                            id = "$PREFIX_ALBUM$album",
                            title = album,
                            subtitle = "${list.firstOrNull()?.artist.orEmpty()} · ${list.size} 首",
                            mediaType = MediaMetadata.MEDIA_TYPE_ALBUM,
                        )
                    }
            }
            parentId.startsWith(PREFIX_PLAYLIST) -> {
                val plId = parentId.removePrefix(PREFIX_PLAYLIST)
                repo.db.getPlaylistTracks(plId).filter { it.playable }.take(200).map { playableItem(it) }
            }
            parentId.startsWith(PREFIX_ARTIST) -> {
                val artist = parentId.removePrefix(PREFIX_ARTIST)
                repo.db.getAllLocalTracks()
                    .filter { it.artist.ifBlank { "未知歌手" }.equals(artist, ignoreCase = true) }
                    .take(200)
                    .map { playableItem(it) }
            }
            parentId.startsWith(PREFIX_ALBUM) -> {
                val album = parentId.removePrefix(PREFIX_ALBUM)
                repo.db.getAllLocalTracks()
                    .filter { it.album.ifBlank { "未知专辑" }.equals(album, ignoreCase = true) }
                    .take(200)
                    .map { playableItem(it) }
            }
            else -> emptyList()
        }
    }

    fun searchTracks(repo: CloudyRepository, query: String): List<MediaItem> {
        val q = query.trim()
        if (q.isEmpty()) return emptyList()
        return repo.db.getAllLocalTracks()
            .filter { t ->
                t.title.contains(q, ignoreCase = true) ||
                    t.artist.contains(q, ignoreCase = true) ||
                    t.album.contains(q, ignoreCase = true)
            }
            .take(50)
            .map { playableItem(it) }
    }

    fun resolveTrackItem(repo: CloudyRepository, mediaId: String): TrackItem? {
        val key = mediaId.removePrefix(PREFIX_TRACK)
        return repo.db.getTrack(key)
    }

    private fun browsableItem(
        id: String,
        title: String,
        mediaType: Int,
        subtitle: String = "",
    ): MediaItem {
        val meta = MediaMetadata.Builder()
            .setTitle(title)
            .setSubtitle(subtitle.ifBlank { null })
            .setIsBrowsable(true)
            .setIsPlayable(false)
            .setMediaType(mediaType)
            .build()
        return MediaItem.Builder()
            .setMediaId(id)
            .setMediaMetadata(meta)
            .build()
    }

    fun playableItem(track: TrackItem): MediaItem {
        val meta = MediaMetadata.Builder()
            .setTitle(track.title)
            .setArtist(track.artist)
            .setAlbumTitle(track.album)
            .setArtworkUri(track.coverUri.takeIf { it.isNotBlank() }?.let { Uri.parse(it) })
            .setIsBrowsable(false)
            .setIsPlayable(true)
            .setMediaType(MediaMetadata.MEDIA_TYPE_MUSIC)
            .build()
        return MediaItem.Builder()
            .setMediaId("$PREFIX_TRACK${track.identityKey}")
            .setMediaMetadata(meta)
            .build()
    }
}
