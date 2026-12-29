package com.markio520.cloudymusic.model

import com.markio520.cloudymusic.core.LibrarySong
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.core.ImportManifest
import com.markio520.cloudymusic.core.PlaylistImportEntry
import com.markio520.cloudymusic.core.PlaylistImportPreview
import com.markio520.cloudymusic.core.PlaylistMatch
import com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine

internal fun playlistFileName(displayName: String): String =
    displayName.substringBeforeLast('.').trim()
        .takeUnless { it.isBlank() || ':' in it || '/' in it || '\\' in it || it.all(Char::isDigit) }
        ?: "导入歌单"

/** One line of the imported file and what became of it. [track] is the song or placeholder it stands for. */
data class ImportRow(val entry: PlaylistImportEntry, val status: ImportTrackStatus, val track: TrackItem? = null)

/** [rows] follow the file line by line; [tracks] are the distinct songs that go into the playlist. */
data class ImportPlan(
    val tracks: List<TrackItem>,
    val duplicates: Int,
    val missing: Int,
    val rows: List<ImportRow> = tracks.mapIndexed { i, track ->
        ImportRow(
            PlaylistImportEntry(
                i + 1, track.title, listOf(track.artist).filterNot { it.isUnknownArtist() },
                track.album, track.durationMs, track.sourceId, track.sourceKey,
            ),
            if (track.playable) ImportTrackStatus.MATCHED else ImportTrackStatus.PENDING,
            track,
        )
    },
) {
    val pending get() = tracks.count { !it.playable }
}

internal const val UNKNOWN_ARTIST = "未知歌手"
internal fun String.isUnknownArtist(): Boolean = isBlank() || this == UNKNOWN_ARTIST || this == "未知艺术家" || this == "<unknown>"
private const val ARTIST_JOINER = " / "

/** Same rule as Fold in the desktop importer: full-width forms, letter case and spaces do not matter. */
internal fun foldTitle(raw: String): String = buildString {
    for (c in raw) when {
        c.isWhitespace() || c == '\u3000' -> Unit
        c in '！'..'～' -> append((c - 0xfee0).lowercaseChar())
        else -> append(c.lowercaseChar())
    }
}

/** This row as the line of a file, to look for it again. */
internal fun ImportTrackRecord.toEntry() = PlaylistImportEntry(
    0, rawTitle, artists().filterNot { it.isUnknownArtist() }, rawAlbum, durationMs, rawSourceId, rawSourceKey, path = rawPath,
)

internal fun TrackItem.toLibrarySong(path: String) = LibrarySong(sourceId, sourceKey, title, artist, album, durationMs, path)

/** The one song a line certainly stands for; anything less is up to the user. */
internal fun PlaylistMatch.certain(library: List<TrackItem>): TrackItem? =
    if (status == "matched") tracks.firstOrNull()?.let(library::getOrNull) else null

/** Identifies the same line in two imports of one playlist: its source key, or title, artists and album. */
internal fun importRowKey(title: String, artists: List<String>, album: String, sourceId: String, sourceKey: String): List<String> =
    if (sourceId.isNotBlank() && sourceKey.isNotBlank()) listOf(sourceId, sourceKey)
    else listOf(foldTitle(title), artists.joinToString(ARTIST_JOINER) { foldTitle(it) }, foldTitle(album))

internal fun ImportTrackRecord.rowKey(): List<String> =
    importRowKey(rawTitle, artists(), rawAlbum, rawSourceId, rawSourceKey)

private fun ImportTrackRecord.artists() = rawArtist.split(ARTIST_JOINER).filter { it.isNotBlank() }

/** Stands for the row in a playlist until it has a song. */
internal fun PlaylistImportEntry.placeholder(): TrackItem {
    val key = importRowKey(title, artists, album, sourceId, sourceKey)
    val stableId = java.util.UUID.nameUUIDFromBytes(key.joinToString("\u001f").toByteArray())
    return TrackItem(
        identityKey = "import:$stableId",
        title = title.trim(), artist = artists.joinToString(ARTIST_JOINER).ifBlank { UNKNOWN_ARTIST },
        album = album, durationMs = durationMs, sourceId = sourceId.ifBlank { "import" },
        sourceKey = sourceKey.ifBlank { "imp-$stableId" },
    )
}

/** This row as the other devices know it. */
private fun ImportTrackRecord.entry(): PlaylistImportEntry =
    origin ?: PlaylistImportEntry(0, rawTitle, artists(), rawAlbum, durationMs, rawSourceId, rawSourceKey)

/** The rows for the other devices. A line without a title is only of use here. */
internal fun PlaylistImportRecord.manifest() = ImportManifest(
    format, platform, originId, syncRev, syncHash,
    items.filter { it.rawTitle.isNotBlank() }.mapIndexed { i, item -> item.entry().copy(pos = i + 1) },
)

/**
 * The record after a newer list of rows came from another device. Which songs are in the playlist is not
 * decided here, [songs] is what it has. What the user did with a row on this phone stays with the row,
 * and rows that were matched by hand stay as long as their song does.
 */
internal fun ImportManifest.record(
    playlist: PlaylistItem,
    old: PlaylistImportRecord?,
    songs: List<TrackItem>,
    cloudSong: (TrackItem) -> CloudSong,
): PlaylistImportRecord {
    val rows = entries.map { it.copy(pos = 0, path = "", raw = "", alternates = emptyList()) }
    val before = old?.items.orEmpty().mapTo(mutableListOf()) { it.entry() to it }
    val free = songs.toMutableList()
    fun take(match: (TrackItem) -> Boolean): TrackItem? = free.firstOrNull(match)?.also { free.remove(it) }
    for ((_, item) in before) item.songKey?.let { key -> take { it.identityKey == key } }
    val kept = rows.map { e -> before.indexOfFirst { it.first == e }.takeIf { it >= 0 }?.let { before.removeAt(it).second } }
    val left = before.map { it.second }.filter { item ->
        (item.locked || item.manuallyAdded) && songs.any { it.identityKey == item.songKey }
    }
    // Songs of rows that are gone can stand for the new ones.
    for ((_, item) in before) if (item !in left) songs.firstOrNull { it.identityKey == item.songKey }?.let(free::add)
    val seen = hashSetOf<List<String>>()
    val items = rows.mapIndexed { i, e ->
        val first = seen.add(importRowKey(e.title, e.artists, e.album, e.sourceId, e.sourceKey))
        kept[i] ?: run {
            val placeholder = e.placeholder()
            val byKey = if (!first || e.sourceKey.isBlank()) null else
                take { song -> cloudSong(song).let { it.source == e.sourceId && it.key == e.sourceKey } }
            val song = if (!first) null else byKey ?: take { it.identityKey == placeholder.identityKey }
                ?: take { foldTitle(it.title) == foldTitle(e.title) && (e.artists.isEmpty() || e.artists.any { name -> it.artist.contains(name, true) }) }
            val row = ImportTrackRecord(
                id = newImportRowId(),
                rawTitle = e.title.trim(), rawArtist = e.artists.joinToString(ARTIST_JOINER), rawAlbum = e.album,
                durationMs = e.durationMs, rawSourceId = e.sourceId, rawSourceKey = e.sourceKey,
                status = when {
                    !first -> ImportTrackStatus.DUPLICATE
                    song?.playable == true -> ImportTrackStatus.MATCHED
                    else -> ImportTrackStatus.PENDING
                },
                matchedIdentityKey = song?.takeIf { it.playable }?.identityKey,
                placeholderKey = song?.takeIf { !it.playable }?.identityKey,
            )
            // Sent back as it came, or the devices would never agree on one content.
            if (row.entry() == e) row else row.copy(origin = e)
        }
    } + left
    return PlaylistImportRecord(
        playlistId = playlist.id, sourceName = old?.sourceName ?: playlist.name, format = kind,
        importedAt = old?.importedAt ?: System.currentTimeMillis(), totalRawRows = items.size,
        matchedCount = 0, pendingCount = 0, duplicateCount = 0, failedCount = 0, items = items,
        platform = platform, originId = originId, syncRev = rev, syncHash = hash,
    ).recalculateCounts()
}

/** [matches] has the shared core's answer for each entry, with places in [library]. */
internal fun PlaylistImportPreview.planImport(library: List<TrackItem>, matches: List<PlaylistMatch>): ImportPlan {
    val repeated = repeatedPositions.flatMapTo(hashSetOf()) { it.drop(1) }
    val songs = linkedMapOf<String, TrackItem>()
    val rows = entries.mapIndexed { i, entry ->
        val title = entry.title.trim()
        if (title.isBlank()) return@mapIndexed ImportRow(entry, ImportTrackStatus.FAILED)
        if (entry.pos in repeated) return@mapIndexed ImportRow(entry, ImportTrackStatus.DUPLICATE)
        val track = matches.getOrNull(i)?.certain(library) ?: entry.placeholder()
        when {
            songs.putIfAbsent(track.identityKey, track) != null -> ImportRow(entry, ImportTrackStatus.DUPLICATE)
            track.playable -> ImportRow(entry, ImportTrackStatus.MATCHED, track)
            else -> ImportRow(entry, ImportTrackStatus.PENDING, track)
        }
    }
    return ImportPlan(
        songs.values.toList(),
        rows.count { it.status == ImportTrackStatus.DUPLICATE },
        rows.count { it.status == ImportTrackStatus.FAILED },
        rows,
    )
}

/**
 * The import details of [plan]. Rows locked by the user in [previous] keep their match: each one is used
 * once, by the same line of the new file. Locked rows the new file no longer has stay as well.
 */
internal fun ImportPlan.importRecord(
    playlistId: String,
    preview: PlaylistImportPreview?,
    sourceName: String,
    now: Long,
    previous: PlaylistImportRecord? = null,
): PlaylistImportRecord {
    val locked = previous?.items.orEmpty().filter { it.locked && !it.matchedIdentityKey.isNullOrBlank() }
    val exact = locked.groupByTo(hashMapOf()) { it.rowKey() }
    val kept = arrayOfNulls<ImportTrackRecord>(rows.size)
    rows.forEachIndexed { i, row ->
        val entry = row.entry
        if (row.track != null) {
            kept[i] = exact[importRowKey(entry.title, entry.artists, entry.album, entry.sourceId, entry.sourceKey)]?.removeFirstOrNull()
        }
    }
    // The other file may lack the album or the source, the song is then known by title and artists.
    val byName = exact.values.flatten().groupByTo(hashMapOf()) { importRowKey(it.rawTitle, it.artists(), "", "", "") }
    rows.forEachIndexed { i, row ->
        val entry = row.entry
        if (row.track == null || kept[i] != null) return@forEachIndexed
        val candidates = byName[importRowKey(entry.title, entry.artists, "", "", "")] ?: return@forEachIndexed
        kept[i] = candidates.firstOrNull {
            (it.rawAlbum.isBlank() || entry.album.isBlank() || foldTitle(it.rawAlbum) == foldTitle(entry.album)) &&
                (it.rawSourceKey.isBlank() || entry.sourceKey.isBlank())
        }?.also(candidates::remove)
    }
    val items = rows.mapIndexed { i, row ->
        val entry = row.entry
        val fresh = ImportTrackRecord(
            id = newImportRowId(),
            rawTitle = entry.title.trim(),
            rawArtist = entry.artists.joinToString(ARTIST_JOINER),
            rawAlbum = entry.album,
            durationMs = entry.durationMs,
            status = row.status,
            matchedIdentityKey = row.track?.identityKey?.takeIf { row.status == ImportTrackStatus.MATCHED },
            rawSourceId = entry.sourceId,
            rawSourceKey = entry.sourceKey,
            rawPath = entry.path,
            placeholderKey = row.track?.identityKey?.takeIf { row.status == ImportTrackStatus.PENDING },
        )
        kept[i] ?: fresh
    }
    val used = kept.mapNotNullTo(hashSetOf()) { it?.id }
    return PlaylistImportRecord(
        playlistId = playlistId,
        sourceName = preview?.name.orEmpty().ifBlank { sourceName },
        format = preview?.format ?: previous?.format ?: "txt",
        importedAt = now,
        totalRawRows = rows.size,
        matchedCount = 0, pendingCount = 0, duplicateCount = 0, failedCount = 0,
        items = items + locked.filter { it.id !in used },
        syncRev = previous?.syncRev ?: 0L,
        syncHash = previous?.syncHash.orEmpty(),
    ).recalculateCounts()
}

// The image revision and the optional folder fallback do not identify an album.
internal fun TrackItem.mediaStoreAlbumId(): Long? {
    if (!coverUri.startsWith("content://media/")) return null
    return coverUri.substringAfter("#cloudy-audio-cover:", "").substringBefore(";v=").substringBefore(":folder:")
        .toLongOrNull()?.takeIf { it > 0 }
}

internal fun TrackItem.albumGroup(): String? =
    SmartDiscoveryEngine.resolveAlbumKey(this).takeUnless { it == "album:unknown" }

internal fun TrackItem.albumCredit(): String =
    albumArtist.trim().takeUnless { it.isUnknownArtist() } ?: SmartDiscoveryEngine.splitArtists(artist).first()

internal fun List<TrackItem>.albumsMatching(matches: List<TrackItem>): List<AlbumSummary> {
    val groups = groupBy { it.albumGroup() }
    return matches.mapNotNull { it.albumGroup() }.distinct().mapNotNull { key ->
        val songs = groups[key]?.sortedWith(compareBy<TrackItem> { it.discNumber.coerceAtLeast(1) }
            .thenBy { it.trackNumber.takeIf { number -> number > 0 } ?: Int.MAX_VALUE }) ?: return@mapNotNull null
        val first = songs.first()
        val credit = first.albumCredit()
        val compilation = key.startsWith("album:media:") && songs.any { it.albumCredit() != credit }
        AlbumSummary(first.album, if (compilation) "合辑" else credit,
            songs.firstOrNull { it.coverUri.isNotBlank() }?.coverUri.orEmpty(), first.qualityBadge, songs)
    }
}
