package com.markio520.cloudymusic.model

import com.markio520.cloudymusic.core.PlaylistImportPreview

internal fun playlistFileName(displayName: String): String =
    displayName.substringBeforeLast('.').trim()
        .takeUnless { it.isBlank() || ':' in it || '/' in it || '\\' in it || it.all(Char::isDigit) }
        ?: "导入歌单"

data class ImportPlan(val tracks: List<TrackItem>, val duplicates: Int, val missing: Int) {
    val pending get() = tracks.count { !it.playable }
}

internal fun PlaylistImportPreview.planImport(library: List<TrackItem>): ImportPlan {
    val available = library.filter { it.playable }.groupBy { it.title.trim().lowercase() }
    val seen = mutableSetOf<List<String>>()
    val songs = linkedMapOf<String, TrackItem>()
    var missing = 0
    for (entry in entries) {
        val title = entry.title.trim()
        if (title.isBlank()) { missing++; continue }
        val key = if (entry.sourceId.isNotBlank() && entry.sourceKey.isNotBlank())
            listOf(entry.sourceId, entry.sourceKey)
        else listOf(title.lowercase(),entry.artists.joinToString().lowercase(),entry.album.lowercase())
        if (!seen.add(key)) continue
        val candidates = available[title.lowercase()].orEmpty().filter { track ->
            entry.artists.isEmpty() || entry.artists.any { track.artist.contains(it, true) }
        }
        val stableId = java.util.UUID.nameUUIDFromBytes(key.joinToString("\u001f").toByteArray())
        val track = candidates.firstOrNull { entry.album.isNotBlank() && it.album.equals(entry.album,true) }
            ?: candidates.singleOrNull()
            ?: TrackItem(
                identityKey = "import:$stableId",
                title = title, artist = entry.artists.joinToString(" / ").ifBlank { "未知艺术家" },
                album = entry.album, sourceId = entry.sourceId.ifBlank { "import" },
                sourceKey = entry.sourceKey.ifBlank { "imp-$stableId" },
            )
        songs.putIfAbsent(track.identityKey, track)
    }
    return ImportPlan(songs.values.toList(), entries.size - missing - songs.size, missing)
}

// Local album art can carry the MediaStore album id. Never group unknown albums together.
private fun TrackItem.albumGroup(): String? {
    if (album.isBlank() || album == "未知专辑") return null
    if (coverUri.startsWith("content://media/") && coverUri.contains("/albumart/")) return coverUri
    val mediaId = coverUri.substringAfter("#cloudy-audio-cover:", "").toLongOrNull()
    if (mediaId != null && mediaId > 0 && coverUri.startsWith("content://media/")) return "media:$mediaId"
    return listOf(album.trim(), artist.trim()).joinToString("\u001f").lowercase()
}

internal fun List<TrackItem>.albumsMatching(matches: List<TrackItem>): List<AlbumSummary> {
    val groups = groupBy { it.albumGroup() }
    return matches.mapNotNull { it.albumGroup() }.distinct().mapNotNull { key ->
        val songs = groups[key] ?: return@mapNotNull null
        val first = songs.first()
        AlbumSummary(first.album, if (songs.any { it.artist != first.artist }) "合辑" else first.artist,
            songs.firstOrNull { it.coverUri.isNotBlank() }?.coverUri.orEmpty(), first.qualityBadge, songs)
    }
}
