package com.markio520.cloudymusic.playback

import com.markio520.cloudymusic.core.ResolvedStream
import com.markio520.cloudymusic.model.TrackItem
import java.security.MessageDigest
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Deferred
import kotlinx.coroutines.async
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive

internal const val STREAM_SCHEME = "cloudy-stream"
internal const val STREAM_URL_TTL_MS = 15 * 60_000L

// The Media3 loader can ask for the next item before its transition callback.
// Share the request and its short-lived URL with that callback and subsequent range reads.
internal class QueueStreams(
    private val scope: CoroutineScope,
    /** Address of the downloaded file of an online song, null without a readable one. */
    private val downloaded: suspend (TrackItem) -> String? = { null },
    private val elapsedMs: () -> Long = { System.nanoTime() / 1_000_000L },
    private val resolve: suspend (TrackItem) -> ResolvedStream?,
) {
    private data class Lookup(val stream: ResolvedStream, val resolvedAtMs: Long? = null)
    private val requests = LinkedHashMap<String, Deferred<Lookup?>>(8, 0.75f, true)
    private val localFiles = HashMap<String, String>()
    private val brokenFiles = HashMap<String, String>()
    /** The source that gave the last address of a song, and those whose address did not play. */
    private val usedSources = HashMap<String, String>()
    private val skippedSources = HashMap<String, Set<String>>()

    suspend fun get(track: TrackItem): ResolvedStream? {
        if (track.rawSourceJson.isBlank()) return null
        val key = track.identityKey
        while (true) {
            val request = requestFor(track)
            val result = try {
                request.await()
            } catch (e: CancellationException) {
                // Dropping a lookup does not cancel the loader that was waiting for it.
                currentCoroutineContext().ensureActive()
                null
            }
            val expired = result?.resolvedAtMs?.let { elapsedMs() - it >= STREAM_URL_TTL_MS } == true
            // A retired loader must never evict a replacement or publish stale fallback state.
            synchronized(requests) {
                if (requests[key] === request) {
                    localFiles.remove(key)
                    usedSources.remove(key)
                    when {
                        result == null || expired -> requests.remove(key)
                        result.resolvedAtMs == null -> localFiles[key] = result.stream.url
                        else -> usedSources[key] = result.stream.sourceId
                    }
                }
            }
            if (!expired) return result?.stream
            currentCoroutineContext().ensureActive()
        }
    }

    private fun requestFor(track: TrackItem): Deferred<Lookup?> =
        synchronized(requests) {
            requests.getOrPut(track.identityKey) {
                if (requests.size >= 8) {
                    val eldest = requests.keys.first()
                    requests.remove(eldest)
                    localFiles.remove(eldest)
                    usedSources.remove(eldest)
                }
                scope.async {
                    try {
                        val file = downloaded(track).orEmpty()
                        if (file.isNotBlank() && synchronized(requests) { brokenFiles[track.identityKey] != file }) {
                            Lookup(ResolvedStream(file, "", 0, 0, "", false))
                        } else {
                            resolve(track)?.takeIf { it.url.isNotBlank() }?.let { Lookup(it, elapsedMs()) }
                        }
                    } catch (e: CancellationException) {
                        throw e
                    } catch (_: Exception) {
                        null
                    }
                }
            }
        }

    /** The song failed to play. True when that was its downloaded file: the next request goes online. */
    fun skipLocalFile(key: String): Boolean = synchronized(requests) {
        val url = localFiles.remove(key) ?: return false
        brokenFiles[key] = url
        requests.remove(key)
        true
    }

    /** The file was deleted: the next request goes online, without waiting for it to fail. */
    fun forgetLocalFile(key: String) = synchronized(requests) {
        localFiles.remove(key)
        requests.remove(key)
        Unit
    }

    /** A newly written file can have the same URI as a previous broken copy. */
    fun fileDownloaded(key: String) = synchronized(requests) {
        requests.remove(key)
        localFiles.remove(key)
        brokenFiles.remove(key)
        usedSources.remove(key)
        Unit
    }

    /** The file a song that was already requested plays from, null when it streams. */
    fun localFileOf(key: String): String? = synchronized(requests) { localFiles[key] }

    fun skippedSources(key: String): Set<String> = synchronized(requests) { skippedSources[key].orEmpty() }

    /** The address did not play: the next request leaves its source out. False when no source is known. */
    fun skipSource(key: String): Boolean = synchronized(requests) {
        val source = usedSources.remove(key)?.takeIf { it.isNotBlank() } ?: return false
        skippedSources[key] = skippedSources[key].orEmpty() + source
        requests.remove(key)
        true
    }

    fun forgetSkippedSources(key: String) = synchronized(requests) {
        if (skippedSources.remove(key) != null) requests.remove(key)
        Unit
    }

    fun invalidate(key: String) {
        synchronized(requests) { requests.remove(key) }
    }

    fun clear(cancel: Boolean = false) {
        synchronized(requests) {
            val retired = if (cancel) requests.values.toList() else emptyList()
            requests.clear()
            localFiles.clear()
            brokenFiles.clear()
            usedSources.clear()
            skippedSources.clear()
            retired.forEach { it.cancel() }
        }
    }
}

internal fun List<TrackItem>.sameQueue(other: List<TrackItem>): Boolean =
    this === other || size == other.size && indices.all { this[it].identityKey == other[it].identityKey }

/** A continuation may point at the same library row after relinking its local file. */
internal fun List<TrackItem>.samePlaybackMedia(other: List<TrackItem>): Boolean =
    this === other || size == other.size && indices.all { i ->
        val old = this[i]
        val next = other[i]
        old.identityKey == next.identityKey && old.uri == next.uri && old.rawSourceJson == next.rawSourceJson &&
            old.startMs == next.startMs && old.endMs == next.endMs && old.sourceId == next.sourceId &&
            old.sourceKey == next.sourceKey
    }

// Keep the relative shuffled order, placing "play next" insertions in order behind
// the previous item in the unshuffled queue.
internal fun insertNext(shuffled: IntArray, index: Int, count: Int = 1): IntArray {
    val result = IntArray(shuffled.size + count)
    var at = 0
    for (old in shuffled) {
        result[at++] = if (old < index) old else old + count
        if (old == index - 1) repeat(count) { result[at++] = index + it }
    }
    return result
}

// Store the permutation separately from last_queue. Checking the exact sequence
// of IDs prevents a stale or partially written snapshot reordering a new queue.
internal object SavedShuffle {
    const val KEY = "last_shuffle_order_v1"

    private fun queueId(keys: List<String>): String {
        val digest = MessageDigest.getInstance("SHA-256")
        return digest.digest(keys.joinToString("\n").toByteArray()).joinToString("") {
            (it.toInt() and 255).toString(16).padStart(2, '0')
        }
    }

    fun encode(keys: List<String>, order: IntArray): String =
        if (keys.isEmpty()) "" else queueId(keys) + ":" + order.joinToString(",")

    fun decode(keys: List<String>, raw: String): IntArray? {
        if (keys.isEmpty() || raw.isBlank() || raw.substringBefore(':') != queueId(keys)) return null
        val parts = raw.substringAfter(':', "").split(',')
        if (parts.size != keys.size) return null
        val seen = BooleanArray(parts.size)
        return IntArray(parts.size) { i ->
            val index = parts[i].toIntOrNull() ?: return null
            if (index !in seen.indices || seen[index]) return null
            seen[index] = true
            index
        }
    }
}
