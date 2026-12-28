package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import com.markio520.cloudymusic.data.local.CategorySortFilterPrefs
import com.markio520.cloudymusic.data.local.MediaStoreExtraMetadata
import com.markio520.cloudymusic.data.stats.TrackPlayStats
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext

/** View-model lists and metadata are replaced as immutable snapshots. Avoid deep equals on the UI thread. */
internal class SnapshotRef<T>(val value: T) {
    override fun equals(other: Any?) = other is SnapshotRef<*> && value === other.value
    override fun hashCode() = System.identityHashCode(value)
}

/** A pending request has no actionable rows. Never publish a previous filter's rows under a new label. */
@Composable
internal fun <T : Any> rememberProjection(vararg inputs: Any?, debounceMs: Long = 0L, build: () -> T): T? {
    var result by remember(*inputs) { mutableStateOf<T?>(null) }
    LaunchedEffect(*inputs) {
        if (debounceMs > 0) delay(debounceMs)
        result = withContext(Dispatchers.Default) { build() }
    }
    return result
}

/** Keep tiny lists synchronous, particularly while dragging or selecting, and bound main-thread work. */
@Composable
internal fun <T : Any> rememberRows(size: Int, vararg inputs: Any?, build: () -> T): T? =
    if (size <= 128) remember(*inputs) { build() } else rememberProjection(*inputs, build = build)

internal data class LibraryRequest(
    val segment: String,
    val tracks: SnapshotRef<List<TrackItem>>,
    val query: String,
    val prefs: CategorySortFilterPrefs?,
    val recent: SnapshotRef<List<Pair<TrackItem, Long>>>,
    val extra: SnapshotRef<MediaStoreExtraMetadata>,
    val stats: SnapshotRef<Map<String, TrackPlayStats>>,
) {
    suspend fun resolve(cached: LibraryListing?): LibraryListing {
        if (cached?.request == this) return cached
        return withContext(Dispatchers.Default) {
            buildLibraryListing(
                segment, tracks.value, query, prefs, recent.value, extra.value,
                stats.value.mapValues { it.value.effectivePlayCount },
                request = this@LibraryRequest,
                checkActive = { ensureActive() },
            )
        }
    }
}

/** One slot per fixed segment. A transient empty/loading list cannot clamp a restored index to zero. */
@Composable
internal fun rememberLibraryScroll(segment: String, loading: Boolean, filtering: Boolean): LazyListState {
    val songs = rememberLazyListState()
    val albums = rememberLazyListState()
    val artists = rememberLazyListState()
    val playlists = rememberLazyListState()
    val folders = rememberLazyListState()
    val sources = rememberLazyListState()
    return when {
        loading -> remember { LazyListState() }
        filtering -> remember(segment) { LazyListState() }
        segment == "songs" -> songs
        segment == "albums" -> albums
        segment == "artists" -> artists
        segment == "playlists" -> playlists
        segment == "folders" -> folders
        else -> sources
    }
}

/** Keep the original list for the normal unique case. The first occurrence owns a duplicated identity. */
internal inline fun <T> List<T>.uniqueRows(key: (T) -> String): List<T> {
    val seen = HashSet<String>(size)
    var result: ArrayList<T>? = null
    forEachIndexed { index, item ->
        if (seen.add(key(item))) {
            result?.add(item)
        } else if (result == null) {
            result = ArrayList(subList(0, index))
        }
    }
    return result ?: this
}

internal fun List<TrackItem>.previewCovers() =
    asSequence().map { it.coverUri }.filter { it.isNotBlank() }.distinct().take(4).toList()
