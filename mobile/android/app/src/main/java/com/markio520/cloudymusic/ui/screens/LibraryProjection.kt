package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.mapSaver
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
internal fun rememberLibraryScroll(
    segment: String, loading: Boolean, filtering: Boolean, query: String = "",
    folderPath: String = "",
): LazyListState {
    val songs = rememberLazyListState()
    val albums = rememberLazyListState()
    val artists = rememberLazyListState()
    val playlists = rememberLazyListState()
    val folders = rememberSaveable(saver = mapSaver(
        save = { states: MutableMap<String, LazyListState> ->
            states.mapValues { (_, state) -> intArrayOf(state.firstVisibleItemIndex, state.firstVisibleItemScrollOffset) }
        },
        restore = { saved ->
            saved.mapValues { (_, value) -> (value as IntArray).let { LazyListState(it[0], it[1]) } }.toMutableMap()
        },
    )) { mutableMapOf<String, LazyListState>() }
    val sources = rememberLazyListState()
    val results = if (filtering) {
        rememberSaveable(segment, query, folderPath, saver = LazyListState.Saver) { LazyListState() }
    } else null
    return when {
        loading -> remember { LazyListState() }
        results != null -> results
        segment == "songs" -> songs
        segment == "albums" -> albums
        segment == "artists" -> artists
        segment == "playlists" -> playlists
        segment == "folders" -> folders.getOrPut(folderPath) { LazyListState() }
        else -> sources
    }
}

/** Reserve enough buckets for the default load factor, including at powers of two. */
internal fun identityIndex(rows: Int) =
    HashMap<String, Int>(if (rows < (1 shl 30)) rows + (rows + 2) / 3 else Int.MAX_VALUE)

/** Keep the original list for the normal unique case. The first occurrence owns a duplicated identity. */
internal inline fun <T> List<T>.uniqueRows(
    seen: HashMap<String, Int> = identityIndex(size),
    key: (T) -> String,
): List<T> {
    var result: ArrayList<T>? = null
    forEachIndexed { index, item ->
        if (seen.putIfAbsent(key(item), 0) == null) {
            result?.add(item)
        } else if (result == null) {
            result = ArrayList(subList(0, index))
        }
    }
    return result ?: this
}

internal fun List<TrackItem>.previewCovers() =
    asSequence().map { it.coverUri }.filter { it.isNotBlank() }.distinct().take(4).toList()

@Composable
internal fun rememberAllFavorited(picked: List<TrackItem>, favorites: Set<String>): Boolean =
    remember(SnapshotRef(picked), SnapshotRef(favorites)) {
        picked.isNotEmpty() && picked.all { it.identityKey in favorites }
    }
