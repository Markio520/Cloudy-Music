package com.markio520.cloudymusic.playback

import android.net.Uri
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine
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
    private const val PREFIX_LISTED = "cloudy_auto_in:"

    fun buildRootItem(): MediaItem = browsableItem(
        id = ROOT_ID,
        title = "Cloudy",
        mediaType = MediaMetadata.MEDIA_TYPE_FOLDER_MIXED,
    )

    fun getChildren(repo: CloudyRepository, parentId: String, page: Int, pageSize: Int): List<MediaItem> {
        return when {
            parentId == ROOT_ID -> listOf(
                browsableItem(NODE_LOCAL, "本地音乐", MediaMetadata.MEDIA_TYPE_FOLDER_MIXED),
                browsableItem(NODE_FAVORITES, "我喜欢", MediaMetadata.MEDIA_TYPE_FOLDER_PLAYLISTS),
                browsableItem(NODE_PLAYLISTS, "歌单", MediaMetadata.MEDIA_TYPE_FOLDER_PLAYLISTS),
                browsableItem(NODE_RECENT, "最近播放", MediaMetadata.MEDIA_TYPE_FOLDER_MIXED),
                browsableItem(NODE_ARTISTS, "歌手", MediaMetadata.MEDIA_TYPE_FOLDER_ARTISTS),
                browsableItem(NODE_ALBUMS, "专辑", MediaMetadata.MEDIA_TYPE_FOLDER_ALBUMS),
            )
            parentId == NODE_PLAYLISTS -> pageOf(repo.db.getPlaylists(), page, pageSize).map { pl ->
                browsableItem(
                    id = "$PREFIX_PLAYLIST${pl.id}",
                    title = pl.name,
                    subtitle = "${pl.trackCount} 首",
                    mediaType = MediaMetadata.MEDIA_TYPE_PLAYLIST,
                )
            }
            parentId == NODE_ARTISTS -> {
                pageOf(
                    repo.db.getAllLocalTracks()
                        .filter { it.playable }
                        .flatMap { song -> SmartDiscoveryEngine.splitArtists(song.artist).map { it to song } }
                        .groupBy({ it.first }, { it.second })
                        .entries
                        .sortedByDescending { it.value.size },
                    page,
                    pageSize,
                )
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
                pageOf(
                    repo.db.getAllLocalTracks()
                        .filter { it.playable }
                        .groupBy { SmartDiscoveryEngine.resolveAlbumKey(it) }
                        .entries
                        .sortedByDescending { it.value.size },
                    page,
                    pageSize,
                )
                    .map { (key, list) ->
                        val first = list.first()
                        browsableItem(
                            id = "$PREFIX_ALBUM$key",
                            title = first.album.ifBlank { "未知专辑" },
                            subtitle = "${first.albumCredit()} · ${list.size} 首",
                            mediaType = MediaMetadata.MEDIA_TYPE_ALBUM,
                        )
                    }
            }
            else -> pageOf(listTracks(repo, parentId), page, pageSize).map { track ->
                playableItem(track).buildUpon().setMediaId(listedId(parentId, track.identityKey)).build()
            }
        }
    }

    private fun listTracks(repo: CloudyRepository, parentId: String): List<TrackItem> = when {
        parentId == NODE_LOCAL -> repo.db.getAllLocalTracks().filter { it.playable }
        parentId == NODE_FAVORITES -> repo.db.getFavoriteTracks().filter { it.playable }
        parentId == NODE_RECENT -> repo.db.getRecentTracks(100).filter { it.playable }
        parentId.startsWith(PREFIX_PLAYLIST) ->
            repo.db.getPlaylistTracks(parentId.removePrefix(PREFIX_PLAYLIST)).filter { it.playable }
        parentId.startsWith(PREFIX_ARTIST) -> {
            val artist = parentId.removePrefix(PREFIX_ARTIST)
            repo.db.getAllLocalTracks().filter { song ->
                song.playable && SmartDiscoveryEngine.splitArtists(song.artist).any { it.equals(artist, ignoreCase = true) }
            }
        }
        parentId.startsWith(PREFIX_ALBUM) -> {
            val album = parentId.removePrefix(PREFIX_ALBUM)
            repo.db.getAllLocalTracks().filter { song ->
                song.playable && if (album.startsWith("album:")) SmartDiscoveryEngine.resolveAlbumKey(song) == album
                else song.album.ifBlank { "未知专辑" }.equals(album, ignoreCase = true)
            }.sortedWith(compareBy({ it.discNumber }, { it.trackNumber.takeIf { n -> n > 0 } ?: Int.MAX_VALUE }))
        }
        else -> emptyList()
    }

    /** Song IDs carry the list they were shown in, so a tap can play on through that list. */
    internal fun listedId(parentId: String, identityKey: String) = "$PREFIX_LISTED${parentId.length}:$parentId$identityKey"

    /** The list and song key of an ID made by [listedId], or a null list for a plain song ID. */
    internal fun parseTrackId(mediaId: String): Pair<String?, String> {
        val rest = mediaId.removePrefix(PREFIX_LISTED)
        val length = rest.substringBefore(':', "").toIntOrNull()
        val body = rest.substringAfter(':')
        if (rest === mediaId || length == null || length !in 0..body.length) return null to mediaId.removePrefix(PREFIX_TRACK)
        return body.take(length) to body.drop(length)
    }

    class Selection(val tracks: List<TrackItem>, val index: Int)

    /** Keep the requested row's identity and position when earlier entries have disappeared. */
    internal fun playableSelection(requested: List<TrackItem?>, index: Int): Selection {
        if (requested.getOrNull(index)?.playable != true) return Selection(emptyList(), 0)
        val before = requested.subList(0, index).count { it?.playable == true }
        return Selection(requested.mapNotNull { it?.takeIf(TrackItem::playable) }, before)
    }

    /** The queue for one tapped song or one voice request. Empty when nothing matches. */
    fun selection(repo: CloudyRepository, mediaId: String, query: String): Selection {
        if (query.isNotBlank()) return Selection(searchLibrary(repo, query), 0)
        val (parent, key) = parseTrackId(mediaId)
        val list = parent?.let { listTracks(repo, it) }.orEmpty()
        val index = list.indexOfFirst { it.identityKey == key }
        if (index >= 0) return Selection(list, index)
        return Selection(listOfNotNull(repo.db.getTrack(key)?.takeIf { it.playable }), 0)
    }

    fun searchTracks(repo: CloudyRepository, query: String): List<MediaItem> = searchLibrary(repo, query).map { playableItem(it) }

    private fun searchLibrary(repo: CloudyRepository, query: String): List<TrackItem> =
        if (query.isBlank()) emptyList() else searchPlayable(repo.db.getAllLocalTracks(), query)

    internal fun searchPlayable(tracks: List<TrackItem>, query: String): List<TrackItem> {
        val q = query.trim()
        if (q.isEmpty()) return emptyList()
        return tracks.asSequence().filter { it.playable }
            .filter { t ->
                t.title.contains(q, ignoreCase = true) ||
                    t.artist.contains(q, ignoreCase = true) ||
                    t.albumArtist.contains(q, ignoreCase = true) ||
                    t.album.contains(q, ignoreCase = true)
            }
            .take(50).toList()
    }

    fun resolveTrackItem(repo: CloudyRepository, mediaId: String): TrackItem? {
        return repo.db.getTrack(parseTrackId(mediaId).second)?.takeIf { it.playable }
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
        val meta = track.mediaMetadataBuilder()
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

private fun TrackItem.albumCredit(): String =
    albumArtist.ifBlank { SmartDiscoveryEngine.splitArtists(artist).first() }

/** Keep the session, Bluetooth metadata and Android Auto browse results in sync. */
internal fun TrackItem.mediaMetadataBuilder(): MediaMetadata.Builder = MediaMetadata.Builder()
    .setTitle(title)
    .setArtist(artist)
    .setAlbumTitle(album)
    .setAlbumArtist(albumCredit())
    .setTrackNumber(trackNumber.takeIf { it > 0 })
    .setDiscNumber(discNumber.takeIf { it > 0 })
    .setTotalTrackCount(totalTrackCount.takeIf { it > 0 && it >= trackNumber })
    .setRecordingYear(year.takeIf { it > 0 })
    .setArtworkUri(coverUri.takeIf { it.isNotBlank() }?.let(Uri::parse))

/** Clients that do not page ask for everything at once. The system cuts such an answer to its size limit anyway. */
private const val UNPAGED_LIMIT = 1_000

internal fun <T> pageOf(items: List<T>, page: Int, pageSize: Int): List<T> {
    if (pageSize <= 0 || pageSize == Int.MAX_VALUE) return items.take(UNPAGED_LIMIT)
    val start = page.coerceAtLeast(0).toLong() * pageSize
    if (start >= items.size) return emptyList()
    return items.subList(start.toInt(), minOf(start + pageSize, items.size.toLong()).toInt())
}
