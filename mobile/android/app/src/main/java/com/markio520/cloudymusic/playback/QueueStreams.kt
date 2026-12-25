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

// The Media3 loader can ask for the next item before its transition callback.
// Share the request and its short-lived URL with that callback and subsequent range reads.
internal class QueueStreams(
    private val scope: CoroutineScope,
    /** Address of the downloaded file of an online song, null without a readable one. */
    private val downloaded: suspend (TrackItem) -> String? = { null },
    private val resolve: suspend (TrackItem) -> ResolvedStream?,
) {
    private val requests = LinkedHashMap<String, Deferred<ResolvedStream?>>(8, 0.75f, true)
    private val localFiles = HashMap<String, String>()
    private val brokenFiles = HashMap<String, String>()
    /** The source that gave the last address of a song, and those whose address did not play. */
    private val usedSources = HashMap<String, String>()
    private val skippedSources = HashMap<String, Set<String>>()

    suspend fun get(track: TrackItem): ResolvedStream? {
        if (track.rawSourceJson.isBlank()) return null
        val request = synchronized(requests) {
            requests.getOrPut(track.identityKey) {
                if (requests.size >= 8) requests.remove(requests.keys.first())
                scope.async {
                    try {
                        localFile(track) ?: resolve(track)?.takeIf { it.url.isNotBlank() }?.also {
                            synchronized(requests) { usedSources[track.identityKey] = it.sourceId }
                        }
                    } catch (e: CancellationException) {
                        throw e
                    } catch (_: Exception) {
                        null
                    }
                }
            }
        }
        val stream = try {
            request.await()
        } catch (e: CancellationException) {
            // The request was dropped, or this caller was: only the second one goes on as a cancellation.
            currentCoroutineContext().ensureActive()
            null
        }
        if (stream == null) {
            synchronized(requests) { requests.remove(track.identityKey, request) }
        }
        return stream
    }

    private suspend fun localFile(track: TrackItem): ResolvedStream? {
        val url = downloaded(track).orEmpty()
        synchronized(requests) {
            if (url.isBlank() || brokenFiles[track.identityKey] == url) {
                localFiles.remove(track.identityKey)
                return null
            }
            localFiles[track.identityKey] = url
        }
        return ResolvedStream(url, "", 0, 0, "", false)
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
        if (localFiles.remove(key) != null) requests.remove(key)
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
            if (cancel) requests.values.forEach { it.cancel() }
            requests.clear()
            localFiles.clear()
            brokenFiles.clear()
            usedSources.clear()
            skippedSources.clear()
        }
    }
}

internal fun List<TrackItem>.sameQueue(other: List<TrackItem>): Boolean =
    this === other || size == other.size && indices.all { this[it].identityKey == other[it].identityKey }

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
