package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.local.CategorySortFilterPrefs
import com.markio520.cloudymusic.data.local.LibrarySortField
import com.markio520.cloudymusic.data.local.MediaStoreExtraMetadata
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.screens.LibraryRequest
import com.markio520.cloudymusic.ui.screens.SnapshotRef
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Test

/** Host-only microbenchmark. Do not assert elapsed times or extrapolate them to a phone. */
class PolishPerfLibraryTest {
    private class Rows(val data: List<TrackItem>, val caller: Thread) : AbstractList<TrackItem>() {
        var reads = 0
        var callerReads = 0
        override val size get() = data.size
        override fun get(index: Int): TrackItem {
            reads++
            if (Thread.currentThread() === caller) callerReads++
            return data[index]
        }
    }

    // Android's compile SDK omits the host JVM management interfaces.
    private fun allocationCounter(): (() -> Long)? = runCatching {
        val bean = Class.forName("java.lang.management.ManagementFactory")
            .getMethod("getThreadMXBean").invoke(null)
        val type = Class.forName("com.sun.management.ThreadMXBean")
        check(type.getMethod("isThreadAllocatedMemorySupported").invoke(bean) == true) { "unsupported" }
        check(type.getMethod("isThreadAllocatedMemoryEnabled").invoke(bean) == true) { "disabled" }
        val method = type.getMethod("getThreadAllocatedBytes", java.lang.Long.TYPE)
        val read = { method.invoke(bean, Thread.currentThread().id) as Long }
        check(read() >= 0) { "counter unavailable" }
        read
    }.onFailure { println("LIB allocation counter unavailable: $it") }.getOrNull()

    @Test
    fun searchSortFilterAndReturn() = runBlocking {
        val allocated = allocationCounter()
        println("LIB jvm=${System.getProperty("java.version")} heap=${Runtime.getRuntime().maxMemory()} warmup=3 measured=7 workers=1")
        for (size in listOf(0, 1_000, 10_000, 50_000, 100_000)) {
            val rows = Rows(List(size) { i ->
                TrackItem(
                    "local:$i", "同名 Song ${i % 100}", "Artist ${i % 5}", "Album ${i % 50}",
                    uri = "file:///synthetic/$i.flac", addedAt = i.toLong(),
                    format = if (i % 2 == 0) "FLAC" else "MP3",
                )
            }, Thread.currentThread())
            val sorted = LibraryRequest(
                "songs", SnapshotRef(rows), "", CategorySortFilterPrefs(LibrarySortField.ADDED_AT),
                SnapshotRef(emptyList()), SnapshotRef(MediaStoreExtraMetadata(emptyMap(), emptyMap(), emptyMap())),
                SnapshotRef(emptyMap()),
            )
            val search = sorted.copy(query = "artist 2")
            val filter = search.copy(prefs = CategorySortFilterPrefs(ascending = true, formatFilter = " flac "))
            for ((action, request) in listOf("sort" to sorted, "search" to search, "filter" to filter)) {
                val expected = when (action) {
                    "sort" -> rows.data.indices.reversed()
                    "search" -> (2 until size step 5).reversed()
                    else -> 2 until size step 10
                }.toList()
                // The same worker runs the projection and both allocation samples.
                withContext(Dispatchers.Default) {
                    repeat(10) { round ->
                        rows.reads = 0
                        val thread = Thread.currentThread()
                        val before = allocated?.invoke()
                        val started = System.nanoTime()
                        val result = request.resolve(null)
                        val elapsed = System.nanoTime() - started
                        val bytes = when {
                            allocated == null || before == null -> -1L
                            thread !== Thread.currentThread() -> {
                                println("LIB allocation counter unavailable: worker changed")
                                -1L
                            }
                            else -> allocated() - before
                        }
                        val reads = rows.reads
                        assertEquals(expected.size, result.tracks.size)
                        assertEquals(expected.size, result.positions.size)
                        expected.forEachIndexed { index, original ->
                            val track = rows.data[original]
                            assertEquals("local:$original", track.identityKey)
                            assertSame(track, result.tracks[index])
                            assertEquals(index, result.positions.getValue(track.identityKey))
                        }
                        val hit = request.copy()
                        val startHit = System.nanoTime()
                        repeat(100) { assertSame(result, hit.resolve(result)) }
                        val hitNs = System.nanoTime() - startHit
                        assertEquals(reads, rows.reads)
                        if (round >= 3) println(
                            "LIB n=$size op=$action round=${round - 2} rows=${expected.size} ns=$elapsed bytes=$bytes " +
                                "sourceReads=$reads callerReads=${rows.callerReads} hits100ns=$hitNs hitReads=${rows.reads - reads}",
                        )
                    }
                }
                // Exercise the caller -> Default handoff separately from the timed worker.
                request.resolve(null)
                assertEquals(0, rows.callerReads)
            }
        }
    }
}
