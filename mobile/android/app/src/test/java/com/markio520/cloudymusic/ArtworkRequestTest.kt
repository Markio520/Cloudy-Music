package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.local.ArtworkRequests
import com.markio520.cloudymusic.data.local.MissingArtwork
import com.markio520.cloudymusic.data.local.artworkDimensions
import com.markio520.cloudymusic.data.local.artworkSide
import com.markio520.cloudymusic.ui.components.swipeNeedsSettle
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ArtworkRequestTest {
    @Test
    fun identicalConcurrentRowsUseOneReadAndOnlyShareTheSameSizeAndRevision() = runBlocking {
        val requests = ArtworkRequests<Any>()
        val release = CompletableDeferred<Unit>()
        var reads = 0
        val tasks = List(32) {
            async(start = CoroutineStart.UNDISPATCHED) {
                requests.load("content://song;v=1", 128) {
                    reads++
                    release.await()
                    Any()
                }
            }
        }
        assertEquals(1, reads)
        val large = requests.load("content://song;v=1", 768) { Any() }
        val edited = requests.load("content://song;v=2", 128) { Any() }
        release.complete(Unit)
        val pixels = tasks.awaitAll()
        assertTrue(pixels.all { it === pixels.first() && it !== large && it !== edited })
        assertEquals(1, reads)
        println("same revision + size, 32 overlapping requests, reads=$reads, pixel identities=${pixels.distinct().size}")
    }

    @Test
    fun theThirdReadWaitsAndLeavingTheViewportRemovesQueuedWork() = runBlocking {
        val requests = ArtworkRequests<Int>()
        val release = CompletableDeferred<Unit>()
        val reads = mutableListOf<Int>()
        val tasks = List(16) { id ->
            async(start = CoroutineStart.UNDISPATCHED) {
                requests.load("song$id", 128) {
                    reads += id
                    release.await()
                    id
                }
            }
        }
        assertEquals(listOf(0, 1), reads)
        tasks.drop(2).forEach { it.cancelAndJoin() }
        release.complete(Unit)
        assertEquals(listOf(0, 1), tasks.take(2).awaitAll())
        assertEquals(listOf(0, 1), reads)
        println("16 distinct requests, started before release=${reads.size}, cancelled before read=14")
    }

    @Test
    fun recyclingTheOwnerLetsAVisibleWaiterRetryWithoutStalePixels() = runBlocking {
        val requests = ArtworkRequests<Int>()
        val owner = async(start = CoroutineStart.UNDISPATCHED) {
            requests.load("same", 128) { awaitCancellation() }
        }
        val second = async(start = CoroutineStart.UNDISPATCHED) { requests.load("same", 128) { 2 } }
        owner.cancelAndJoin()
        assertEquals(2, second.await())
        assertEquals(3, requests.load("same", 128) { 3 })
    }

    @Test
    fun aLateReadCannotRefillTheMissingCacheAfterRescan() {
        val misses = MissingArtwork()
        val started = misses.generation
        misses.clear()
        misses.record("same", started)
        assertFalse(misses.contains("same"))
        misses.record("same")
        assertTrue(misses.contains("same"))
    }

    @Test
    fun sizeUsesBothAxesWithoutUpscalingOrIntegerOverflow() {
        assertEquals(320, artworkSide(42, 240))
        assertEquals(128, artworkSide(null, 42))
        assertEquals(768, artworkSide(null, null))
        assertEquals(128 to 128, artworkDimensions(16000, 16000, 128))
        assertEquals(64 to 31, artworkDimensions(64, 31, 128))
        assertEquals(256 to 1, artworkDimensions(Int.MAX_VALUE, 1, 128))
        assertEquals(320 to 480, artworkDimensions(2000, 3000, 320))
    }

    @Test
    fun onlyDisplacedRowsAtRestNeedAnAnimation() {
        val rows = List(10_000) { if (it % 2 == 0) 0f else -192f }
        val before = rows.size // Former guard: !dragging, for each resting row.
        val after = rows.count { swipeNeedsSettle(it, it, dragging = false) }
        assertEquals(10_000, before)
        assertEquals(0, after)
        assertTrue(swipeNeedsSettle(-32f, -192f, false))
        assertTrue(swipeNeedsSettle(-100f, 0f, false))
        assertFalse(swipeNeedsSettle(-100f, 0f, true))
        println("same-offset resting rows, former settle decisions=$before, current=$after")
    }
}
