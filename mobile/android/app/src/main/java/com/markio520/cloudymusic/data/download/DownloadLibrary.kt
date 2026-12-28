package com.markio520.cloudymusic.data.download

import com.markio520.cloudymusic.model.TrackItem

internal data class DownloadCounts(val active: Int, val completed: Int)

internal fun List<DownloadTask>.downloadCounts(): DownloadCounts {
    var active = 0
    var completed = 0
    for (task in this) {
        if (task.isActive) active++
        if (task.status == DownloadStatus.COMPLETED) completed++
    }
    return DownloadCounts(active, completed)
}

internal data class DownloadSelection(val tracks: List<TrackItem>, val index: Int)

/** Progress updates for unfinished downloads must not invalidate a click on a completed row. */
internal fun List<DownloadTask>.sameCompletedDownloads(other: List<DownloadTask>): Boolean {
    if (this === other) return true
    val rows = other.asSequence().filter { it.status == DownloadStatus.COMPLETED }.iterator()
    for (task in this) {
        if (task.status != DownloadStatus.COMPLETED) continue
        if (!rows.hasNext()) return false
        val row = rows.next()
        if (task.id != row.id || task.targetUri != row.targetUri || task.trackIdentityKey != row.trackIdentityKey) return false
    }
    return !rows.hasNext()
}

/** The library page keeps library order. A tapped download follows the order of the completed tasks. */
internal fun downloadedLibrary(tasks: List<DownloadTask>, local: List<TrackItem>, taskId: String?): DownloadSelection {
    val done = tasks.filter { it.status == DownloadStatus.COMPLETED }
    val uris = done.mapNotNullTo(hashSetOf()) { it.targetUri.ifBlank { null } }
    val keys = done.mapNotNullTo(hashSetOf()) { it.trackIdentityKey.ifBlank { null } }
    if (taskId == null) return DownloadSelection(local.filter { it.uri in uris || it.identityKey in keys }, -1)
    val byUri = hashMapOf<String, TrackItem>()
    val byKey = hashMapOf<String, TrackItem>()
    for (track in local) {
        if (track.uri in uris) byUri.putIfAbsent(track.uri, track)
        if (track.identityKey in keys) byKey.putIfAbsent(track.identityKey, track)
    }
    var index = -1
    val queue = buildList {
        for (task in done) {
            // Prefer the actual saved file even when the catalog also contains its source.
            val track = byUri[task.targetUri] ?: byKey[task.trackIdentityKey] ?: continue
            if (task.id == taskId) index = size
            add(track)
        }
    }
    return DownloadSelection(queue, index)
}
